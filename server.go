// Встроенный сервер для сайтов на PHP: файлы WLH отдаёт сам, а скрипты передаёт в PHP-FPM по FastCGI.
// У каждого сайта свой процесс PHP-FPM со своим конфигом, поэтому версия PHP и настройки у сайтов не пересекаются.
package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var iniRe = regexp.MustCompile(`^([A-Za-z0-9_.]+)\s*=\s*([^\n]*)$`)

// iniLines разбирает настройки PHP вида «memory_limit = 512M»; пустые строки и комментарии (; и #) пропускает.
func iniLines(text string) ([][2]string, error) {
	var out [][2]string
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || l[0] == ';' || l[0] == '#' {
			continue
		}
		m := iniRe.FindStringSubmatch(l)
		if m == nil {
			return nil, fmt.Errorf(tr("Настройка PHP записана неверно: «%s». Нужен вид memory_limit = 512M"), l)
		}
		out = append(out, [2]string{m[1], strings.TrimSpace(m[2])})
	}
	return out, nil
}

// fpmBin — программа PHP-FPM среды: у своих сборок она в bin, у Homebrew — в sbin. Пусто — нет.
func fpmBin(formula string) string {
	for _, d := range []string{"bin", "sbin"} {
		if p := filepath.Join(optDir(formula), d, "php-fpm"); installed(formula) && exists(p) {
			return p
		}
	}
	return ""
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// validatePHP проверяет настройки сайта, который отдаёт встроенный сервер.
func validatePHP(s *Site) error {
	s.Command, s.Port = "", 0 // запуск собирает WLH, порт не нужен: PHP-FPM слушает сокет
	s.DocRoot = strings.Trim(strings.TrimSpace(s.DocRoot), "/")
	if s.Domain == "" {
		return errors.New(tr("Сайту на встроенном сервере нужен домен"))
	}
	if formulaKind(s.Runtime) != "php" || fpmBin(s.Runtime) == "" {
		return errors.New(tr("Выберите версию PHP. Если список пуст, поставьте PHP в настройках, на вкладке «Среды»"))
	}
	if strings.ContainsAny(s.DocRoot, "\"\n") || (s.DocRoot != "" && !filepath.IsLocal(s.DocRoot)) {
		return errors.New(tr("Папка сайта указана неверно: ") + s.DocRoot)
	}
	if root := filepath.Join(s.Dir, s.DocRoot); !isDir(root) {
		return errors.New(tr("Папка не найдена: ") + root)
	}
	_, err := iniLines(s.PHPIni)
	return err
}

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

func fpmSock(id string) string { return filepath.Join(dataDir, "php", id, "fpm.sock") }

// fpmConf собирает конфиг PHP-FPM сайта; run — папка для сокета и служебных файлов.
func fpmConf(s *Site, run string) string {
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

// fpmCommand пишет конфиг сайта и возвращает программу с аргументами для запуска.
func fpmCommand(s *Site) ([]string, error) {
	bin, run := fpmBin(s.Runtime), filepath.Dir(fpmSock(s.ID))
	if bin == "" {
		return nil, fmt.Errorf(tr("%s не установлен — поставьте его в настройках, на вкладке «Среды»"), s.Runtime)
	}
	if err := os.MkdirAll(run, 0o700); err != nil {
		return nil, err
	}
	os.Remove(fpmSock(s.ID)) // сокет от прошлого запуска
	conf := filepath.Join(run, "fpm.conf")
	if err := os.WriteFile(conf, []byte(fpmConf(s, run)), 0o600); err != nil {
		return nil, err
	}
	return []string{bin, "-F", "-y", conf}, nil
}

// route решает, что отдать по адресу: файл как есть (file), скрипт PHP (script и его pathInfo) или ошибку (code).
// root — папка сайта; front — отправлять несуществующие адреса на index.php; listing — показывать список файлов.
func route(root, urlPath string, front, listing bool) (file, script, pathInfo string, code int) {
	up := path.Clean("/" + urlPath)
	for _, seg := range strings.Split(up, "/") {
		if strings.HasPrefix(seg, ".") && seg != ".well-known" { // .env, .git и прочее скрытое наружу не отдаём
			return "", "", "", http.StatusNotFound
		}
	}
	full := filepath.Join(root, filepath.FromSlash(up))
	st, err := os.Stat(full)
	switch {
	case err == nil && st.IsDir():
		if exists(filepath.Join(full, "index.php")) {
			return "", path.Join(up, "index.php"), "", 0
		}
		if listing || exists(filepath.Join(full, "index.html")) {
			return full, "", "", 0
		}
		if !front {
			return "", "", "", http.StatusForbidden
		}
	case err == nil && strings.HasSuffix(up, ".php"):
		return "", up, "", 0
	case err == nil:
		return full, "", "", 0
	}
	if i := strings.Index(up, ".php/"); i >= 0 && exists(filepath.Join(root, filepath.FromSlash(up[:i+4]))) {
		return "", up[:i+4], up[i+4:], 0 // /index.php/users/5
	}
	if front && exists(filepath.Join(root, "index.php")) {
		return "", "/index.php", "", 0
	}
	return "", "", "", http.StatusNotFound
}

// servePHP отвечает на запрос к сайту на встроенном сервере.
func servePHP(w http.ResponseWriter, r *http.Request, s Site) {
	root := filepath.Join(s.Dir, s.DocRoot)
	file, script, pathInfo, code := route(root, r.URL.Path, s.Front, s.Listing)
	logReq := func(status int) {
		mu.Lock()
		if p := procs[s.ID]; p != nil {
			p.add(fmt.Sprintf("%s %s → %d", r.Method, r.URL.RequestURI(), status))
		}
		mu.Unlock()
	}
	switch {
	case code != 0:
		http.Error(w, http.StatusText(code), code)
		logReq(code)
	case file != "":
		http.ServeFile(w, r, file)
	default:
		host, port, _ := net.SplitHostPort(r.Host)
		if host == "" {
			host, port = r.Host, "443"
		}
		env := map[string]string{
			"GATEWAY_INTERFACE": "CGI/1.1", "SERVER_SOFTWARE": "WLH", "SERVER_PROTOCOL": r.Proto, "REDIRECT_STATUS": "200",
			"REQUEST_METHOD": r.Method, "REQUEST_URI": r.URL.RequestURI(), "QUERY_STRING": r.URL.RawQuery,
			"DOCUMENT_ROOT": root, "DOCUMENT_URI": script, "SCRIPT_NAME": script, "SCRIPT_FILENAME": filepath.Join(root, filepath.FromSlash(script)),
			"PATH_INFO": pathInfo, "SERVER_NAME": host, "SERVER_PORT": port, "HTTPS": "on", "REQUEST_SCHEME": "https",
			"REMOTE_ADDR": "127.0.0.1", "REMOTE_PORT": "0", "CONTENT_TYPE": r.Header.Get("Content-Type"),
		}
		if r.ContentLength > 0 {
			env["CONTENT_LENGTH"] = strconv.FormatInt(r.ContentLength, 10)
		}
		for k, v := range r.Header {
			if k != "Proxy" && k != "Content-Type" && k != "Content-Length" { // Proxy: чтобы заголовок не стал переменной HTTP_PROXY
				env["HTTP_"+strings.ToUpper(strings.ReplaceAll(k, "-", "_"))] = strings.Join(v, ", ")
			}
		}
		env["HTTP_HOST"] = r.Host
		status, err := fcgi(fpmSock(s.ID), env, r.Body, w, func(line string) {
			mu.Lock()
			if p := procs[s.ID]; p != nil {
				p.add(line)
			}
			mu.Unlock()
		})
		if err != nil {
			status = http.StatusBadGateway
			http.Error(w, fmt.Sprintf(tr("WLH: PHP сайта «%s» не отвечает. Запустите сайт."), s.Name), status)
		}
		logReq(status)
	}
}

// Протокол FastCGI: запись — заголовок из 8 байт (версия, тип, номер запроса, длина, выравнивание) и содержимое.
const (
	fcgiBegin  = 1
	fcgiEnd    = 3
	fcgiParams = 4
	fcgiStdin  = 5
	fcgiStdout = 6
	fcgiStderr = 7
)

func fcgiWrite(w io.Writer, kind byte, data []byte) error {
	for {
		n := min(len(data), 65535)
		h := [8]byte{1, kind, 0, 1}
		binary.BigEndian.PutUint16(h[4:], uint16(n))
		if _, err := w.Write(append(h[:], data[:n]...)); err != nil {
			return err
		}
		if data = data[n:]; len(data) == 0 {
			return nil
		}
	}
}

// fcgi отправляет запрос в PHP-FPM и пишет его ответ в w; строки из потока ошибок PHP уходят в logf.
// Возвращает код ответа; ошибка — только если ответ ещё не начат и вызывающий может ответить сам.
func fcgi(sock string, env map[string]string, body io.Reader, w http.ResponseWriter, logf func(string)) (int, error) {
	c, err := net.DialTimeout("unix", sock, 3*time.Second)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	out := bufio.NewWriterSize(c, 64<<10)
	fcgiWrite(out, fcgiBegin, []byte{0, 1, 0, 0, 0, 0, 0, 0}) // роль «ответчик», соединение после запроса закрывается
	var params []byte
	size := func(n int) []byte {
		if n < 128 {
			return []byte{byte(n)}
		}
		return binary.BigEndian.AppendUint32(nil, uint32(n)|1<<31)
	}
	for k, v := range env {
		params = append(append(append(append(params, size(len(k))...), size(len(v))...), k...), v...)
	}
	fcgiWrite(out, fcgiParams, params)
	fcgiWrite(out, fcgiParams, nil)
	buf := make([]byte, 32<<10)
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			if err := fcgiWrite(out, fcgiStdin, buf[:n]); err != nil {
				return 0, err
			}
		}
		if rerr != nil {
			break
		}
	}
	fcgiWrite(out, fcgiStdin, nil)
	if err := out.Flush(); err != nil {
		return 0, err
	}

	// ответ: поток stdout начинается с заголовков, как у CGI
	pr, pw := io.Pipe()
	go func() {
		in := bufio.NewReader(c)
		for {
			var h [8]byte
			if _, err := io.ReadFull(in, h[:]); err != nil {
				pw.CloseWithError(err)
				return
			}
			data := make([]byte, int(binary.BigEndian.Uint16(h[4:]))+int(h[6]))
			if _, err := io.ReadFull(in, data); err != nil {
				pw.CloseWithError(err)
				return
			}
			data = data[:len(data)-int(h[6])]
			switch h[1] {
			case fcgiStdout:
				pw.Write(data)
			case fcgiStderr:
				logf(strings.TrimSpace(string(data)))
			case fcgiEnd:
				pw.Close()
				return
			}
		}
	}()
	defer pr.Close()
	br := bufio.NewReader(pr)
	head, err := textproto.NewReader(br).ReadMIMEHeader()
	if err != nil && len(head) == 0 {
		return 0, err
	}
	status := http.StatusOK
	if v := head.Get("Status"); v != "" {
		status, _ = strconv.Atoi(strings.Fields(v)[0])
		head.Del("Status")
	} else if head.Get("Location") != "" {
		status = http.StatusFound
	}
	for k, v := range head {
		w.Header()[k] = v
	}
	w.WriteHeader(status)
	io.Copy(w, br)
	return status, nil
}

// Общие настройки PHP — файл php.ini в папке данных, те же строки «ключ = значение». Действуют на все сайты;
// настройка сайта с тем же ключом сильнее.
func globalINI() string {
	b, _ := os.ReadFile(filepath.Join(dataDir, "php.ini"))
	return string(b)
}

// phpSettings — общие настройки, настройки проекта и сайта вместе: у каждого ключа одно значение, сильнее то, что ближе к сайту.
func phpSettings(s *Site) [][2]string {
	global, _ := iniLines(globalINI())
	proj, _ := iniLines(projOf(s).PHPIni)
	own, _ := iniLines(s.PHPIni)
	var out [][2]string
	for _, kv := range append(append(global, proj...), own...) {
		if i := slices.IndexFunc(out, func(o [2]string) bool { return o[0] == kv[0] }); i >= 0 {
			out[i] = kv
		} else {
			out = append(out, kv)
		}
	}
	return out
}

// phpScanDir пишет настройки PHP сайта, запущенного своей командой (php -S, artisan serve), в отдельную папку
// и возвращает значение для PHP_INI_SCAN_DIR. Двоеточие впереди оставляет штатную папку настроек PHP.
func phpScanDir(s *Site) string {
	ini := phpSettings(s)
	if len(ini) == 0 {
		return ""
	}
	dir := filepath.Join(dataDir, "php", s.ID, "conf.d")
	var b strings.Builder
	for _, kv := range ini {
		fmt.Fprintf(&b, "%s = %s\n", kv[0], kv[1])
	}
	if os.MkdirAll(dir, 0o700) != nil || os.WriteFile(filepath.Join(dir, "wlh.ini"), []byte(b.String()), 0o600) != nil {
		return ""
	}
	return ":" + dir
}

var envRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// envLines разбирает переменные окружения сайта: «ИМЯ=значение» по одной на строку, пустые строки и # пропускаются.
func envLines(text string) ([]string, error) {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !envRe.MatchString(line) {
			return nil, errors.New(tr("Переменная окружения записана неверно: ") + line)
		}
		out = append(out, line)
	}
	return out, nil
}
