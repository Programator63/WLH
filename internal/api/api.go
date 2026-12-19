// HTTP API панели управления: общее состояние, защита и помощники ответов.
package api

import (
	"errors"
	"maps"
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/db"
	"github.com/Programator63/WLH/internal/mail"
	"github.com/Programator63/WLH/internal/php"
	"github.com/Programator63/WLH/internal/runtimes"
	"github.com/Programator63/WLH/internal/sites"
	"github.com/Programator63/WLH/internal/update"
	"github.com/Programator63/WLH/internal/web"
)

type siteView struct {
	core.Site
	Running  bool   `json:"running"`
	Resolves bool   `json:"resolves"`
	Status   string `json:"status"` // running | starting | stopped | crashed
	Error    string `json:"error"`  // последняя строка вывода упавшего процесса
	Deps     string `json:"deps"`   // чего не хватает проекту: composer | npm | ""
	DepsBusy bool   `json:"depsBusy"`
	CmdBusy  bool   `json:"cmdBusy"` // в консоли сайта идёт команда
}

// withSite находит сайт из пути и вызывает fn под mu.
func withSite(fn func(s *core.Site) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		core.Mu.Lock()
		s := core.SiteByID(r.PathValue("id"))
		if s == nil {
			core.Mu.Unlock()
			core.Fail(w, http.StatusNotFound, errors.New(core.Tr("Сайт не найден")))
			return
		}
		out, err := fn(s)
		core.Mu.Unlock()
		if err != nil {
			core.Fail(w, http.StatusBadRequest, err)
			return
		}
		core.Reply(w, http.StatusOK, out)
	}
}

func setEnabled(on bool) http.HandlerFunc {
	return withSite(func(s *core.Site) (any, error) {
		sites.SetRunning(s, on)
		if on {
			web.AutoHost(s.Domain)
		}
		return struct{}{}, nil
	})
}

func Routes() http.Handler {
	mux := http.NewServeMux()
	uiRoutes(mux)
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		core.Mu.Lock()
		views := make([]siteView, len(core.Sites))
		for i, s := range core.Sites {
			p := core.Procs[s.ID]
			v := siteView{Site: *s, Running: p != nil && p.Cmd != nil, Resolves: true}
			crashed := p != nil && p.Crashed
			if crashed && len(p.Log) >= 2 {
				v.Error = p.Log[len(p.Log)-2] // последняя строка перед «— процесс завершён»
			}
			v.Status = sites.SiteStatus(v.Running, crashed, false)
			v.CmdBusy = sites.CmdBusy[s.ID] != nil
			if v.DepsBusy = sites.DepsBusy[s.ID]; s.Kind == "" {
				v.Deps = sites.DepsNeeded(s.Dir)
			}
			views[i] = v
		}
		fresh := false
		for _, s := range core.Sites {
			name := s.Project
			if name == "" {
				name = core.Tr("Общий")
			}
			if core.Colors[name] == "" {
				core.Colors[name], fresh = core.PickColor(), true
			}
		}
		if fresh {
			core.SaveColors()
		}
		cols, lgs, pcs := maps.Clone(core.Colors), maps.Clone(core.Logos), maps.Clone(core.ProjConf)
		type runtimeView struct {
			Formula string `json:"formula"`
			Kind    string `json:"kind"`
			Version string `json:"version"` // пусто — не установлен
			Own     bool   `json:"own"`     // WLH скачивает сам; иначе — через Homebrew
			Pecl    bool   `json:"pecl"`    // к этой версии PHP можно доставить расширение
		}
		rts := []runtimeView{}
		for _, f := range runtimes.Formulae {
			rts = append(rts, runtimeView{Formula: f, Kind: runtimes.FormulaKind(f), Version: runtimes.RtVersion(f), Own: slices.Contains(runtimes.Own, f), Pecl: runtimes.FormulaKind(f) == "php" && core.Exists(filepath.Join(runtimes.OptDir(f), "bin", "pecl"))})
		}
		busy, blog := runtimes.BrewBusy, append([]string{}, runtimes.BrewLog...)
		nts := append([]core.Notice{}, core.Notices...)
		upd, upding := update.Latest, update.Updating
		errs := append([]string{}, web.ProxyErrs...)
		core.Mu.Unlock()
		for i := range views { // DNS и проверка порта — вне блокировки
			v := &views[i]
			if v.Domain != "" {
				v.Resolves = web.ResolvesLocally(v.Domain)
			}
			if v.Running && (v.Port == 0 || sites.Listening(v.Port)) && (v.Server != "php" || core.Exists(php.FPMSock(v.ID))) {
				v.Status = "running"
			}
		}
		found := map[string]bool{}
		for k, e := range db.Engines {
			_, err := exec.LookPath(e.Bin)
			found[k] = err == nil
		}
		core.Reply(w, http.StatusOK, map[string]any{"autoHosts": core.AutoHosts(), "mail": mail.State(), "phpIni": php.GlobalINI(), "colors": cols, "logos": lgs, "projects": pcs, "notices": nts, "brew": runtimes.BrewBin != "", "runtimes": rts, "installing": busy, "installLog": blog, "engines": found, "sites": views, "proxyErrors": errs, "caTrusted": web.CheckTrust(), "httpsPort": core.HTTPSPort, "dataDir": core.DataDir, "version": core.Version, "update": upd, "updating": upding, "canUpdate": update.AppBundle() != ""})
	})
	siteRoutes(mux)
	projectRoutes(mux)
	systemRoutes(mux)
	mail.Routes(mux)
	// API запускает команды: не пускаем чужие сайты (CSRF) и подменённый Host (DNS rebinding)
	allowed := map[string]bool{"127.0.0.1:" + strconv.Itoa(core.UIPort): true, "localhost:" + strconv.Itoa(core.UIPort): true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if !allowed[r.Host] || (origin != "" && !allowed[strings.TrimPrefix(origin, "http://")]) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
