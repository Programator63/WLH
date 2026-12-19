// PHP-FPM: у каждого сайта свой процесс со своим конфигом и сокетом.
package php

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/runtimes"
)

// fpmBin — программа PHP-FPM среды: у своих сборок она в bin, у Homebrew — в sbin. Пусто — нет.
func fpmBin(formula string) string {
	for _, d := range []string{"bin", "sbin"} {
		if p := filepath.Join(runtimes.OptDir(formula), d, "php-fpm"); runtimes.Installed(formula) && core.Exists(p) {
			return p
		}
	}
	return ""
}

func FPMSock(id string) string { return filepath.Join(core.DataDir, "php", id, "fpm.sock") }

// fpmConf собирает конфиг PHP-FPM сайта; run — папка для сокета и служебных файлов.
func fpmConf(s *core.Site, run string) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	w("; Собран WLH при запуске сайта «%s». Правки здесь сотрутся — меняйте настройки сайта в программе.", s.Name)
	w("[global]\nerror_log = /dev/stderr\ndaemonize = no\npid = %s", filepath.Join(run, "fpm.pid"))
	w("[www]\nlisten = %s", filepath.Join(run, "fpm.sock"))
	w("pm = ondemand\npm.max_children = 12\npm.process_idle_timeout = 60s") // для разработки: простаивающий сайт не держит процессы
	w("catch_workers_output = yes\ndecorate_workers_output = no\nclear_env = no")
	w("php_admin_value[error_log] = /dev/stderr\nphp_admin_flag[log_errors] = on")
	for _, kv := range phpSettings(s) {
		w("php_value[%s] = %s", kv[0], kv[1])
	}
	return b.String()
}

// FPMCommand пишет конфиг сайта и возвращает программу с аргументами для запуска.
func FPMCommand(s *core.Site) ([]string, error) {
	bin, run := fpmBin(s.Runtime), filepath.Dir(FPMSock(s.ID))
	if bin == "" {
		return nil, fmt.Errorf(core.Tr("%s не установлен — поставьте его в настройках, на вкладке «Среды»"), s.Runtime)
	}
	if err := os.MkdirAll(run, 0o700); err != nil {
		return nil, err
	}
	os.Remove(FPMSock(s.ID)) // сокет от прошлого запуска
	conf := filepath.Join(run, "fpm.conf")
	if err := os.WriteFile(conf, []byte(fpmConf(s, run)), 0o600); err != nil {
		return nil, err
	}
	return []string{bin, "-F", "-y", conf}, nil
}
