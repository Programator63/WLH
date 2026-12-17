// Базы данных: запуск СУБД и пароль главного пользователя.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// engines: базы данных — те же управляемые процессы, только команду и папку данных задаёт Lokal.
// Команда выполняется в папке данных; при первом запуске создаёт в ней кластер.
// shortcut: используются СУБД, уже установленные на компьютере (Homebrew); свои сборки не скачиваем.
var engines = map[string]struct{ Title, Bin, Command string }{
	"postgres": {"PostgreSQL", "postgres", `[ -f PG_VERSION ] || initdb -D . -U postgres --auth=trust -E UTF8 && exec postgres -D . -p $PORT -c listen_addresses=127.0.0.1`},
	"mysql":    {"MySQL", "mysqld", `[ -d mysql ] || mysqld --initialize-insecure --datadir="$PWD" && exec mysqld --datadir="$PWD" --port=$PORT --bind-address=127.0.0.1 --socket="$PWD/mysql.sock" --mysqlx=OFF`},
	"redis":    {"Redis", "redis-server", `exec redis-server --port $PORT --bind 127.0.0.1 --dir .`},
	"mongo":    {"MongoDB", "mongod", `exec mongod --dbpath . --port $PORT --bind_ip 127.0.0.1`},
}

// prepareDB заполняет у базы команду и папку данных (в ~/.lokal/db/<id>) и проверяет, что СУБД установлена.
func prepareDB(s *Site) error {
	e, ok := engines[s.Kind]
	if !ok {
		return errors.New(tr("Неизвестный тип базы данных"))
	}
	if s.Runtime != "" {
		if formulaKind(s.Runtime) != s.Kind || !installed(s.Runtime) {
			return fmt.Errorf(tr("%s не установлен — поставьте его в настройках, на вкладке «Среды»"), s.Runtime)
		}
	} else if _, err := exec.LookPath(e.Bin); err != nil {
		return fmt.Errorf(tr("%s не установлен: команда %s не найдена"), e.Title, e.Bin)
	}
	if s.Port == 0 {
		return errors.New(tr("Укажите порт базы данных"))
	}
	s.Command, s.Domain = e.Command, ""
	if s.Kind == "redis" && s.Password != "" {
		s.Command += " --requirepass " + s.Password // набор символов пароля ограничен passRe, кавычки не нужны
	}
	s.Dir = filepath.Join(dataDir, "db", s.ID)
	return os.MkdirAll(s.Dir, 0o700)
}

// passRe: пароль попадает в SQL, в аргументы команд и в адрес подключения, поэтому только безопасные символы.
var passRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{0,64}$`)

// dbTool запускает клиент СУБД той же версии, что и сервер базы, и подаёт ему текст на вход.
func dbTool(s *Site, env []string, stdin, name string, args ...string) error {
	if installed(s.Runtime) {
		name = filepath.Join(optDir(s.Runtime), "bin", name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = strings.NewReader(stdin)
	if out, err := cmd.CombinedOutput(); err != nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		return fmt.Errorf(tr("Не удалось сменить пароль: %s"), cmp.Or(lines[len(lines)-1], err.Error()))
	}
	return nil
}

// pgHBA включает или выключает проверку пароля для подключений по сети.
// Локальный сокет остаётся без пароля: через него WLH меняет пароль, даже если старый забыт.
func pgHBA(dir string, withPassword bool) error {
	path := filepath.Join(dir, "pg_hba.conf")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	method := "trust"
	if withPassword {
		method = "scram-sha-256"
	}
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if f := strings.Fields(l); len(f) >= 5 && f[0] == "host" {
			lines[i] = strings.Join(append(f[:len(f)-1], method), "\t")
		}
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
}

// setDBPassword меняет пароль главного пользователя в самой СУБД и запоминает его.
func setDBPassword(s *Site, pw string, running bool) error {
	if !passRe.MatchString(pw) {
		return errors.New(tr("В пароле допустимы латинские буквы, цифры и знаки _ . - (до 64 символов)"))
	}
	port := strconv.Itoa(s.Port)
	switch s.Kind {
	case "postgres":
		if !running {
			return errors.New(tr("Запустите базу, чтобы сменить пароль"))
		}
		sql := "ALTER USER postgres PASSWORD NULL;"
		if pw != "" {
			sql = "SET password_encryption = 'scram-sha-256'; ALTER USER postgres PASSWORD '" + pw + "';"
		}
		psql := func(q string) error {
			return dbTool(s, nil, q, "psql", "-h", "/tmp", "-p", port, "-U", "postgres", "-d", "postgres", "-q", "-v", "ON_ERROR_STOP=1")
		}
		if err := psql(sql); err != nil {
			return err
		}
		if err := pgHBA(s.Dir, pw != ""); err != nil {
			return fmt.Errorf(tr("Пароль задан, но не удалось включить его проверку: %w"), err)
		}
		if err := psql("SELECT pg_reload_conf();"); err != nil {
			return err
		}
	case "mysql":
		if !running {
			return errors.New(tr("Запустите базу, чтобы сменить пароль"))
		}
		if err := dbTool(s, []string{"MYSQL_PWD=" + s.Password}, "ALTER USER 'root'@'localhost' IDENTIFIED BY '"+pw+"';", "mysql", "-uroot", "-h127.0.0.1", "-P"+port); err != nil {
			return err
		}
	case "redis": // остановленной базе пароль просто попадёт в команду запуска
		if running {
			var env []string
			if s.Password != "" {
				env = []string{"REDISCLI_AUTH=" + s.Password}
			}
			if err := dbTool(s, env, "", "redis-cli", "-h", "127.0.0.1", "-p", port, "CONFIG", "SET", "requirepass", pw); err != nil {
				return err
			}
		}
	default:
		return errors.New(tr("Для этой СУБД смена пароля из WLH не поддерживается"))
	}
	s.Password = pw
	return prepareDB(s)
}
