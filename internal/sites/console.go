// Консоль сайта: команда из интерфейса выполняется в папке сайта с тем же окружением, что и сам сайт
// (его версия PHP или Node.js, его настройки PHP и переменные), а вывод идёт в лог сайта.
package sites

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/php"
	"github.com/Programator63/WLH/internal/runtimes"
)

var CmdBusy = map[string]context.CancelFunc{} // сайты, в консоли которых сейчас идёт команда; функция её прерывает

// SiteEnv — окружение процессов сайта: версия среды впереди PATH, свой Composer, порт, настройки PHP, переменные сайта.
func SiteEnv(s *core.Site) []string {
	env, path := os.Environ(), filepath.Join(core.DataDir, "bin")+":"+os.Getenv("PATH")
	if runtimes.Installed(s.Runtime) {
		path = runtimes.OptDir(s.Runtime) + "/bin:" + runtimes.OptDir(s.Runtime) + "/sbin:" + path
	}
	// программам без терминала цвет нужно разрешить явно; лог его понимает
	env = append(env, "PATH="+path, "FORCE_COLOR=1", "CLICOLOR_FORCE=1") // последний PATH побеждает
	if s.Port != 0 {
		env = append(env, "PORT="+itoa(s.Port))
	}
	if s.Kind == "" && s.Server == "" {
		if dir := php.ScanDir(s); dir != "" {
			env = append(env, "PHP_INI_SCAN_DIR="+dir)
		}
	}
	proj, _ := core.EnvLines(core.ProjOf(s).Env) // переменные проекта; у сайта с тем же именем — сильнее
	own, _ := core.EnvLines(s.Env)
	return append(append(env, proj...), own...)
}

// composerShim делает команду composer доступной в консоли: скрипт в <data>/bin запускает скачанный WLH composer.phar.
func composerShim() {
	phar := filepath.Join(runtimes.OwnDir("composer"), "composer.phar")
	if !core.Exists(phar) {
		return
	}
	dir := filepath.Join(core.DataDir, "bin")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "composer"), []byte("#!/bin/sh\nexec php '"+phar+"' \"$@\"\n"), 0o700)
}

// RunInSite запускает команду в папке сайта. Вызывается под mu.
func RunInSite(s *core.Site, line string) error {
	if line == "" || len(line) > 2000 {
		return errors.New(core.Tr("Введите команду"))
	}
	if CmdBusy[s.ID] != nil || DepsBusy[s.ID] {
		return errors.New(core.Tr("Дождитесь конца предыдущей команды или прервите её"))
	}
	p := core.Procs[s.ID]
	if p == nil {
		p = &core.Proc{}
		core.Procs[s.ID] = p
	}
	composerShim()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", line)
	cmd.Dir, cmd.Env = s.Dir, SiteEnv(s)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // прерывание убивает и дочерние процессы
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 3 * time.Second
	cmd.Stdout, cmd.Stderr = core.LogWriter{P: p}, core.LogWriter{P: p}
	p.Add("$ " + line)
	CmdBusy[s.ID] = cancel
	id := s.ID
	go func() {
		err := cmd.Run()
		core.Mu.Lock()
		switch {
		case ctx.Err() != nil:
			p.Add(core.Tr("— прервано"))
		case err != nil:
			p.Add(core.Tr("— команда завершилась с ошибкой: ") + err.Error())
		default:
			p.Add(core.Tr("— готово"))
		}
		delete(CmdBusy, id)
		core.Mu.Unlock()
		cancel()
	}()
	return nil
}
