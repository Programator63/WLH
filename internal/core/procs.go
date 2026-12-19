// Запущенные процессы сайтов и их логи. Сам запуск — в пакете sites.
package core

import (
	"os/exec"
	"regexp"
	"strings"
)

var Procs = map[string]*Proc{}

type Proc struct {
	Cmd      *exec.Cmd     // nil — остановлен
	Done     chan struct{} // закрывается при завершении cmd
	Log      []string
	Stopping bool // остановку запросили мы — выход с ошибкой не считается падением
	Crashed  bool
}

// встроенный сервер PHP пишет три строки на каждое соединение, а WLH раз в секунду проверяет порт — лог тонул бы в них
var noiseRe = regexp.MustCompile(`\] 127\.0\.0\.1:\d+ (Accepted|Closing|Closed without sending a request.*)$`)

func (p *Proc) Add(text string) {
	for _, l := range strings.Split(text, "\n") {
		if l != "" && !noiseRe.MatchString(l) {
			p.Log = append(p.Log, l)
		}
	}
	if n := len(p.Log); n > 500 {
		p.Log = p.Log[n-500:]
	}
}

type LogWriter struct{ P *Proc }

func (w LogWriter) Write(b []byte) (int, error) {
	Mu.Lock()
	w.P.Add(string(b))
	Mu.Unlock()
	return len(b), nil
}
