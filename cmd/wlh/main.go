// WLH (web local host) — локальный запуск сайтов, ботов и баз: процессы + HTTPS-прокси по доменам.
package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	webview "github.com/webview/webview_go"

	"github.com/Programator63/WLH/internal/api"
	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/macos"
	"github.com/Programator63/WLH/internal/mail"
	"github.com/Programator63/WLH/internal/runtimes"
	"github.com/Programator63/WLH/internal/sites"
	"github.com/Programator63/WLH/internal/update"
	"github.com/Programator63/WLH/internal/web"
)

func main() {
	core.InitData()
	mail.Load()
	runtimes.FindBrew()
	go runtimes.LoadFormulae()
	if err := web.LoadCA(); err != nil {
		log.Fatal(err)
	}
	web.StartProxy()

	core.Mu.Lock()
	for _, s := range core.Sites {
		if s.Enabled {
			sites.StartSite(s)
		}
	}
	core.Mu.Unlock()

	go func() { // сборка без версии обновления не ищет
		for core.Version != "dev" {
			update.Check()
			time.Sleep(6 * time.Hour)
		}
	}()
	core.StopAll = func() {
		core.Mu.Lock()
		for id := range core.Procs {
			sites.StopSite(id)
		}
		os.Exit(0)
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-sig; core.StopAll() }()

	addr := "127.0.0.1:" + strconv.Itoa(core.UIPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		// скорее всего, WLH уже запущен; из Finder вывода не видно, поэтому говорим окном
		if os.Getenv("LOKAL_HEADLESS") == "" {
			exec.Command("osascript", "-e", `display alert "`+core.Tr("WLH уже запущен")+`" message "`+fmt.Sprintf(core.Tr("Порт панели %d занят: другая копия WLH уже работает. Закройте её и откройте программу снова."), core.UIPort)+`"`).Run()
		}
		log.Fatal("панель управления: ", err)
	}
	go func() { log.Fatal(http.Serve(ln, api.Routes())) }()

	if os.Getenv("LOKAL_HEADLESS") != "" { // без окна: панель по адресу http://addr
		log.Println("WLH: http://" + addr)
		select {}
	}
	w := webview.New(false)
	w.SetTitle("WLH")
	macos.SetupWindow(w.Window())
	w.SetSize(1280, 800, webview.HintNone)
	w.SetSize(1100, 720, webview.HintMin) // меньше панели не помещаются
	w.Navigate("http://" + addr)
	w.Run() // до закрытия окна
	core.StopAll()
}

// окно macOS должно жить в главном потоке ОС
func init() { runtime.LockOSThread() }
