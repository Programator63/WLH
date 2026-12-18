// HTTPS-прокси: принимает запросы по доменам и передаёт их сайтам.
package main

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
)

func isLoopback(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func proxyHandler(w http.ResponseWriter, r *http.Request) {
	if !isLoopback(r) {
		http.Error(w, tr("WLH: только локальные соединения"), http.StatusForbidden)
		return
	}
	mu.Lock()
	s := siteByHost(r.Host)
	var name string
	var port int
	var site Site
	if s != nil {
		name, port, site = s.Name, s.Port, *s
	}
	mu.Unlock()
	if s == nil {
		http.Error(w, tr("WLH: домен не настроен"), http.StatusNotFound)
		return
	}
	if site.Server == "php" {
		servePHP(w, r, site)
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
			http.Error(w, fmt.Sprintf(tr("WLH: «%s» не отвечает на порту %d. Запустите сайт."), name, port), http.StatusBadGateway)
		},
	}).ServeHTTP(w, r)
}

func redirectHandler(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if httpsPort != 443 {
		host += ":" + strconv.Itoa(httpsPort)
	}
	http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusMovedPermanently)
}

// macOS разрешает порты <1024 без root только на всех интерфейсах,
// поэтому слушаем всё, а не-локальные соединения отбрасывает isLoopback.
func startProxy() {
	listen := func(port int, serve func(net.Listener) error) {
		ln, err := net.Listen("tcp", ":"+strconv.Itoa(port))
		if err != nil {
			mu.Lock()
			proxyErrs = append(proxyErrs, fmt.Sprintf(tr("Порт %d недоступен: %v"), port, err))
			mu.Unlock()
			return
		}
		go serve(ln)
	}
	tlsSrv := &http.Server{Handler: http.HandlerFunc(proxyHandler), TLSConfig: &tls.Config{GetCertificate: certFor}, ErrorLog: log.New(discardHandshakeNoise{}, "", 0)}
	listen(httpsPort, func(ln net.Listener) error { return tlsSrv.ServeTLS(ln, "", "") })
	listen(httpPort, func(ln net.Listener) error {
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

func resolvesLocally(domain string) bool {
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
