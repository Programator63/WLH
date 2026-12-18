// Процессы сайтов: запуск, остановка, логи и состояние. Функции вызываются под mu.
package main

import (
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type proc struct {
	cmd      *exec.Cmd     // nil — остановлен
	done     chan struct{} // закрывается при завершении cmd
	log      []string
	stopping bool // остановку запросили мы — выход с ошибкой не считается падением
	crashed  bool
}

// встроенный сервер PHP пишет три строки на каждое соединение, а WLH раз в секунду проверяет порт — лог тонул бы в них
var noiseRe = regexp.MustCompile(`\] 127\.0\.0\.1:\d+ (Accepted|Closing|Closed without sending a request.*)$`)

func itoa(n int) string { return strconv.Itoa(n) }

func (p *proc) add(text string) {
	for _, l := range strings.Split(text, "\n") {
		if l != "" && !noiseRe.MatchString(l) {
			p.log = append(p.log, l)
		}
	}
	if n := len(p.log); n > 500 {
		p.log = p.log[n-500:]
	}
}

type logWriter struct{ p *proc }

func (w logWriter) Write(b []byte) (int, error) {
	mu.Lock()
	w.p.add(string(b))
	mu.Unlock()
	return len(b), nil
}

func startSite(s *Site) {
	p := procs[s.ID]
	if p == nil {
		p = &proc{}
		procs[s.ID] = p
	}
	if p.cmd != nil {
		return
	}
	line, cmd := s.Command, exec.Command("/bin/sh", "-c", s.Command)
	if s.Server == "php" {
		args, err := fpmCommand(s)
		if err != nil {
			p.add(tr("Ошибка запуска: ") + err.Error())
			p.crashed = true
			return
		}
		line, cmd = strings.Join(args, " "), exec.Command(args[0], args[1:]...)
	}
	cmd.Dir = s.Dir
	cmd.Env = siteEnv(s)
	// своя группа процессов, чтобы остановка убивала и дочерние (npm -> node и т.п.)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = logWriter{p}, logWriter{p}
	p.add("$ " + line)
	p.stopping, p.crashed = false, false
	if err := cmd.Start(); err != nil {
		p.add(tr("Ошибка запуска: ") + err.Error())
		p.crashed = true
		return
	}
	done, id, src := make(chan struct{}), s.ID, tr("Сайт")+" · "+s.Name
	if s.Kind != "" {
		src = tr("База") + " · " + s.Name
	}
	p.cmd, p.done = cmd, done
	go func() {
		err := cmd.Wait()
		mu.Lock()
		if err != nil {
			p.add(tr("— процесс завершён: ") + err.Error())
		} else {
			p.add(tr("— процесс завершён"))
		}
		p.crashed = err != nil && !p.stopping
		p.cmd = nil
		if p.crashed {
			last := err.Error()
			if n := len(p.log); n >= 2 {
				last = p.log[n-2]
			}
			notify("bad", src, tr("Процесс упал"), last, id)
		}
		mu.Unlock()
		close(done)
	}()
}

func stopSite(id string) {
	if p := procs[id]; p != nil && p.cmd != nil {
		p.stopping = true
		syscall.Kill(-p.cmd.Process.Pid, syscall.SIGTERM)
	}
}

// siteStatus: «работает» только когда процесс жив и порт (если он есть) принимает соединения.
func siteStatus(alive, crashed, listening bool) string {
	switch {
	case alive && listening:
		return "running"
	case alive:
		return "starting"
	case crashed:
		return "crashed"
	}
	return "stopped"
}

func listening(port int) bool {
	c, err := net.DialTimeout("tcp", "localhost:"+strconv.Itoa(port), 150*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// setRunning запускает или останавливает сайт и запоминает это до следующего запуска WLH. Вызывается под mu.
func setRunning(s *Site, on bool) {
	p := procs[s.ID]
	alive := p != nil && p.cmd != nil
	if on && !alive {
		startSite(s)
	} else if !on && alive {
		stopSite(s.ID)
	}
	s.Enabled = on
	saveSites()
}
