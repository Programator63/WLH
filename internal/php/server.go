// Встроенный сервер для сайтов на PHP: файлы WLH отдаёт сам, а скрипты передаёт в PHP-FPM по FastCGI.
// У каждого сайта свой процесс PHP-FPM со своим конфигом, поэтому версия PHP и настройки у сайтов не пересекаются.
package php

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Programator63/WLH/internal/core"
)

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
		if core.Exists(filepath.Join(full, "index.php")) {
			return "", path.Join(up, "index.php"), "", 0
		}
		if listing || core.Exists(filepath.Join(full, "index.html")) {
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
	if i := strings.Index(up, ".php/"); i >= 0 && core.Exists(filepath.Join(root, filepath.FromSlash(up[:i+4]))) {
		return "", up[:i+4], up[i+4:], 0 // /index.php/users/5
	}
	if front && core.Exists(filepath.Join(root, "index.php")) {
		return "", "/index.php", "", 0
	}
	return "", "", "", http.StatusNotFound
}

// ServePHP отвечает на запрос к сайту на встроенном сервере.
func ServePHP(w http.ResponseWriter, r *http.Request, s core.Site) {
	root := filepath.Join(s.Dir, s.DocRoot)
	file, script, pathInfo, code := route(root, r.URL.Path, s.Front, s.Listing)
	logReq := func(status int) {
		core.Mu.Lock()
		if p := core.Procs[s.ID]; p != nil {
			p.Add(fmt.Sprintf("%s %s → %d", r.Method, r.URL.RequestURI(), status))
		}
		core.Mu.Unlock()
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
		status, err := fcgi(FPMSock(s.ID), env, r.Body, w, func(line string) {
			core.Mu.Lock()
			if p := core.Procs[s.ID]; p != nil {
				p.Add(line)
			}
			core.Mu.Unlock()
		})
		if err != nil {
			status = http.StatusBadGateway
			http.Error(w, fmt.Sprintf(core.Tr("WLH: PHP сайта «%s» не отвечает. Запустите сайт."), s.Name), status)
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
