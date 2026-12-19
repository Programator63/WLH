// WLH (web local host) — локальный запуск сайтов, ботов и баз: процессы + HTTPS-прокси по доменам.
package main

import (
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	webview "github.com/webview/webview_go"
)

var (
	mu        sync.Mutex // защищает всё ниже
	sites     []*Site
	procs     = map[string]*proc{}
	leafs     = map[string]*tls.Certificate{}
	proxyErrs []string
	trusted   bool

	dataDir   string
	uiPort    = envInt("LOKAL_UI_PORT", 7777)
	httpPort  = envInt("LOKAL_HTTP_PORT", 80)
	httpsPort = envInt("LOKAL_HTTPS_PORT", 443)
	caCert    *x509.Certificate
	caKey     *ecdsa.PrivateKey
)

func envInt(key string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return n
	}
	return def
}

func run(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return "", errors.New(text)
	}
	return text, nil
}

var stopAll func() // останавливает все процессы и завершает программу

func main() {
	dataDir = os.Getenv("LOKAL_DATA")
	if dataDir == "" {
		home, _ := os.UserHomeDir()
		dataDir = filepath.Join(home, ".lokal")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	loadLangs()
	if b, err := os.ReadFile(filepath.Join(dataDir, "sites.json")); err == nil {
		if err := json.Unmarshal(b, &sites); err != nil {
			log.Fatal("sites.json повреждён: ", err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dataDir, "colors.json")); err == nil {
		json.Unmarshal(b, &colors) // повреждён — цвета просто выберутся заново
	}
	if b, err := os.ReadFile(filepath.Join(dataDir, "projects.json")); err == nil {
		json.Unmarshal(b, &projConf)
	}
	if b, err := os.ReadFile(filepath.Join(dataDir, "logos.json")); err == nil {
		json.Unmarshal(b, &logos)
	}
	loadMail()
	findBrew()
	go loadFormulae()
	if err := loadCA(); err != nil {
		log.Fatal(err)
	}
	startProxy()

	mu.Lock()
	for _, s := range sites {
		if s.Enabled {
			startSite(s)
		}
	}
	mu.Unlock()

	go func() { // сборка без версии обновления не ищет
		for version != "dev" {
			checkUpdate()
			time.Sleep(6 * time.Hour)
		}
	}()
	stopAll = func() {
		mu.Lock()
		for id := range procs {
			stopSite(id)
		}
		os.Exit(0)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-sig; stopAll() }()

	addr := "127.0.0.1:" + strconv.Itoa(uiPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// скорее всего, WLH уже запущен; из Finder вывода не видно, поэтому говорим окном
		if os.Getenv("LOKAL_HEADLESS") == "" {
			exec.Command("osascript", "-e", `display alert "`+tr("WLH уже запущен")+`" message "`+fmt.Sprintf(tr("Порт панели %d занят: другая копия WLH уже работает. Закройте её и откройте программу снова."), uiPort)+`"`).Run()
		}
		log.Fatal("панель управления: ", err)
	}
	go func() { log.Fatal(http.Serve(ln, routes())) }()

	if os.Getenv("LOKAL_HEADLESS") != "" { // без окна: панель по адресу http://addr
		log.Println("WLH: http://" + addr)
		select {}
	}
	w := webview.New(false)
	w.SetTitle("WLH")
	setupWindow(w.Window())
	w.SetSize(1280, 800, webview.HintNone)
	w.SetSize(1100, 720, webview.HintMin) // меньше панели не помещаются
	w.Navigate("http://" + addr)
	w.Run() // до закрытия окна
	stopAll()
}

// окно macOS должно жить в главном потоке ОС
func init() { runtime.LockOSThread() }
