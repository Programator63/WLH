// Консоль сайта: команда из интерфейса выполняется в папке сайта с тем же окружением, что и сам сайт
// (его версия PHP или Node.js, его настройки PHP и переменные), а вывод идёт в лог сайта.
package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

var cmdBusy = map[string]context.CancelFunc{} // сайты, в консоли которых сейчас идёт команда; функция её прерывает

// siteEnv — окружение процессов сайта: версия среды впереди PATH, свой Composer, порт, настройки PHP, переменные сайта.
func siteEnv(s *Site) []string {
	env, path := os.Environ(), filepath.Join(dataDir, "bin")+":"+os.Getenv("PATH")
	if installed(s.Runtime) {
		path = optDir(s.Runtime) + "/bin:" + optDir(s.Runtime) + "/sbin:" + path
	}
	// программам без терминала цвет нужно разрешить явно; лог его понимает
	env = append(env, "PATH="+path, "FORCE_COLOR=1", "CLICOLOR_FORCE=1") // последний PATH побеждает
	if s.Port != 0 {
		env = append(env, "PORT="+itoa(s.Port))
	}
	if s.Kind == "" && s.Server == "" {
		if dir := phpScanDir(s); dir != "" {
			env = append(env, "PHP_INI_SCAN_DIR="+dir)
		}
	}
	proj, _ := envLines(projOf(s).Env) // переменные проекта; у сайта с тем же именем — сильнее
	own, _ := envLines(s.Env)
	return append(append(env, proj...), own...)
}

// composerShim делает команду composer доступной в консоли: скрипт в <data>/bin запускает скачанный WLH composer.phar.
func composerShim() {
	phar := filepath.Join(ownDir("composer"), "composer.phar")
	if !exists(phar) {
		return
	}
	dir := filepath.Join(dataDir, "bin")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "composer"), []byte("#!/bin/sh\nexec php '"+phar+"' \"$@\"\n"), 0o700)
}

// runInSite запускает команду в папке сайта. Вызывается под mu.
func runInSite(s *Site, line string) error {
	if line == "" || len(line) > 2000 {
		return errors.New(tr("Введите команду"))
	}
	if cmdBusy[s.ID] != nil || depsBusy[s.ID] {
		return errors.New(tr("Дождитесь конца предыдущей команды или прервите её"))
	}
	p := procs[s.ID]
	if p == nil {
		p = &proc{}
		procs[s.ID] = p
	}
	composerShim()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", line)
	cmd.Dir, cmd.Env = s.Dir, siteEnv(s)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // прерывание убивает и дочерние процессы
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 3 * time.Second
	cmd.Stdout, cmd.Stderr = logWriter{p}, logWriter{p}
	p.add("$ " + line)
	cmdBusy[s.ID] = cancel
	id := s.ID
	go func() {
		err := cmd.Run()
		mu.Lock()
		switch {
		case ctx.Err() != nil:
			p.add(tr("— прервано"))
		case err != nil:
			p.add(tr("— команда завершилась с ошибкой: ") + err.Error())
		default:
			p.add(tr("— готово"))
		}
		delete(cmdBusy, id)
		mu.Unlock()
		cancel()
	}()
	return nil
}
