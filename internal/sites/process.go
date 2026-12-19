// Процессы сайтов: запуск, остановка, логи и состояние. Функции вызываются под mu.
package sites

import (
	"net"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/php"
)

func itoa(n int) string { return strconv.Itoa(n) }

func StartSite(s *core.Site) {
	p := core.Procs[s.ID]
	if p == nil {
		p = &core.Proc{}
		core.Procs[s.ID] = p
	}
	if p.Cmd != nil {
		return
	}
	line, cmd := s.Command, exec.Command("/bin/sh", "-c", s.Command)
	if s.Server == "php" {
		args, err := php.FPMCommand(s)
		if err != nil {
			p.Add(core.Tr("Ошибка запуска: ") + err.Error())
			p.Crashed = true
			return
		}
		line, cmd = strings.Join(args, " "), exec.Command(args[0], args[1:]...)
	}
	cmd.Dir = s.Dir
	cmd.Env = SiteEnv(s)
	// своя группа процессов, чтобы остановка убивала и дочерние (npm -> node и т.п.)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout, cmd.Stderr = core.LogWriter{P: p}, core.LogWriter{P: p}
	p.Add("$ " + line)
	p.Stopping, p.Crashed = false, false
	if err := cmd.Start(); err != nil {
		p.Add(core.Tr("Ошибка запуска: ") + err.Error())
		p.Crashed = true
		return
	}
	done, id, src := make(chan struct{}), s.ID, core.Tr("Сайт")+" · "+s.Name
	if s.Kind != "" {
		src = core.Tr("База") + " · " + s.Name
	}
	p.Cmd, p.Done = cmd, done
	go func() {
		err := cmd.Wait()
		core.Mu.Lock()
		if err != nil {
			p.Add(core.Tr("— процесс завершён: ") + err.Error())
		} else {
			p.Add(core.Tr("— процесс завершён"))
		}
		p.Crashed = err != nil && !p.Stopping
		p.Cmd = nil
		if p.Crashed {
			last := err.Error()
			if n := len(p.Log); n >= 2 {
				last = p.Log[n-2]
			}
			core.Notify("bad", src, core.Tr("Процесс упал"), last, id)
		}
		core.Mu.Unlock()
		close(done)
	}()
}

func StopSite(id string) {
	if p := core.Procs[id]; p != nil && p.Cmd != nil {
		p.Stopping = true
		syscall.Kill(-p.Cmd.Process.Pid, syscall.SIGTERM)
	}
}

// SiteStatus: «работает» только когда процесс жив и порт (если он есть) принимает соединения.
func SiteStatus(alive, crashed, listening bool) string {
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

func Listening(port int) bool {
	c, err := net.DialTimeout("tcp", "localhost:"+strconv.Itoa(port), 150*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// SetRunning запускает или останавливает сайт и запоминает это до следующего запуска WLH. Вызывается под mu.
func SetRunning(s *core.Site, on bool) {
	p := core.Procs[s.ID]
	alive := p != nil && p.Cmd != nil
	if on && !alive {
		StartSite(s)
	} else if !on && alive {
		StopSite(s.ID)
	}
	s.Enabled = on
	core.SaveSites()
}
