// HTTPS-прокси: принимает запросы по доменам и передаёт их сайтам.
package web

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/php"
)

var ProxyErrs []string

func isLoopback(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func proxyHandler(w http.ResponseWriter, r *http.Request) {
	if !isLoopback(r) {
		http.Error(w, core.Tr("WLH: только локальные соединения"), http.StatusForbidden)
		return
	}
	core.Mu.Lock()
	s := core.SiteByHost(r.Host)
	var name string
	var port int
	var site core.Site
	if s != nil {
		name, port, site = s.Name, s.Port, *s
	}
	core.Mu.Unlock()
	if s == nil {
		http.Error(w, core.Tr("WLH: домен не настроен"), http.StatusNotFound)
		return
	}
	if site.Server == "php" {
		php.ServePHP(w, r, site)
		return
	}
	// localhost, а не 127.0.0.1: dev-серверы (vite) часто слушают только ::1
	target := &url.URL{Scheme: "http", Host: "localhost:" + strconv.Itoa(port)}
	(&httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
			pr.Out.Host = pr.In.Host
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, fmt.Sprintf(core.Tr("WLH: «%s» не отвечает на порту %d. Запустите сайт."), name, port), http.StatusBadGateway)
		},
	}).ServeHTTP(w, r)
}

func redirectHandler(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if core.HTTPSPort != 443 {
		host += ":" + strconv.Itoa(core.HTTPSPort)
	}
	http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusMovedPermanently)
}

// macOS разрешает порты <1024 без root только на всех интерфейсах,
// поэтому слушаем всё, а не-локальные соединения отбрасывает isLoopback.
func StartProxy() {
	listen := func(port int, serve func(net.Listener) error) {
		ln, err := net.Listen("tcp", ":"+strconv.Itoa(port))
		if err != nil {
			core.Mu.Lock()
			ProxyErrs = append(ProxyErrs, fmt.Sprintf(core.Tr("Порт %d недоступен: %v"), port, err))
			core.Mu.Unlock()
			return
		}
		go serve(ln)
	}
	tlsSrv := &http.Server{Handler: http.HandlerFunc(proxyHandler), TLSConfig: &tls.Config{GetCertificate: certFor}, ErrorLog: log.New(discardHandshakeNoise{}, "", 0)}
	listen(core.HTTPSPort, func(ln net.Listener) error { return tlsSrv.ServeTLS(ln, "", "") })
	listen(core.HTTPPort, func(ln net.Listener) error {
		return http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isLoopback(r) {
				redirectHandler(w, r)
			}
		}))
	})
}

// пока CA не доверенный, браузер рвёт каждое рукопожатие — не засоряем этим терминал
type discardHandshakeNoise struct{}

func (discardHandshakeNoise) Write(b []byte) (int, error) {
	if !strings.Contains(string(b), "TLS handshake error") {
		os.Stderr.Write(b)
	}
	return len(b), nil
}

func ResolvesLocally(domain string) bool {
	if strings.HasSuffix(domain, ".localhost") {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	addrs, _ := net.DefaultResolver.LookupHost(ctx, domain)
	for _, a := range addrs {
		if ip := net.ParseIP(a); ip != nil && ip.IsLoopback() {
			return true
		}
	}
	return false
}
