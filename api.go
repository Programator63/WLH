// HTTP API панели управления: общее состояние, защита и помощники ответов.
package main

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type siteView struct {
	Site
	Running  bool   `json:"running"`
	Resolves bool   `json:"resolves"`
	Status   string `json:"status"` // running | starting | stopped | crashed
	Error    string `json:"error"`  // последняя строка вывода упавшего процесса
	Deps     string `json:"deps"`   // чего не хватает проекту: composer | npm | ""
	DepsBusy bool   `json:"depsBusy"`
	CmdBusy  bool   `json:"cmdBusy"` // в консоли сайта идёт команда
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, err error) {
	reply(w, status, map[string]string{"error": err.Error()})
}

// withSite находит сайт из пути и вызывает fn под mu.
func withSite(fn func(s *Site) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		s := siteByID(r.PathValue("id"))
		if s == nil {
			mu.Unlock()
			fail(w, http.StatusNotFound, errors.New(tr("Сайт не найден")))
			return
		}
		out, err := fn(s)
		mu.Unlock()
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		reply(w, http.StatusOK, out)
	}
}

func setEnabled(on bool) http.HandlerFunc {
	return withSite(func(s *Site) (any, error) {
		setRunning(s, on)
		if on {
			autoHost(s.Domain)
		}
		return struct{}{}, nil
	})
}

func routes() http.Handler {
	mux := http.NewServeMux()
	uiRoutes(mux)
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		views := make([]siteView, len(sites))
		for i, s := range sites {
			p := procs[s.ID]
			v := siteView{Site: *s, Running: p != nil && p.cmd != nil, Resolves: true}
			crashed := p != nil && p.crashed
			if crashed && len(p.log) >= 2 {
				v.Error = p.log[len(p.log)-2] // последняя строка перед «— процесс завершён»
			}
			v.Status = siteStatus(v.Running, crashed, false)
			v.CmdBusy = cmdBusy[s.ID] != nil
			if v.DepsBusy = depsBusy[s.ID]; s.Kind == "" {
				v.Deps = depsNeeded(s.Dir)
			}
			views[i] = v
		}
		fresh := false
		for _, s := range sites {
			name := s.Project
			if name == "" {
				name = tr("Общий")
			}
			if colors[name] == "" {
				colors[name], fresh = pickColor(), true
			}
		}
		if fresh {
			saveColors()
		}
		cols, lgs, pcs := maps.Clone(colors), maps.Clone(logos), maps.Clone(projConf)
		type runtimeView struct {
			Formula string `json:"formula"`
			Kind    string `json:"kind"`
			Version string `json:"version"` // пусто — не установлен
			Own     bool   `json:"own"`     // WLH скачивает сам; иначе — через Homebrew
			Pecl    bool   `json:"pecl"`    // к этой версии PHP можно доставить расширение
		}
		rts := []runtimeView{}
		for _, f := range formulae {
			rts = append(rts, runtimeView{Formula: f, Kind: formulaKind(f), Version: rtVersion(f), Own: slices.Contains(own, f), Pecl: formulaKind(f) == "php" && exists(filepath.Join(optDir(f), "bin", "pecl"))})
		}
		busy, blog := brewBusy, append([]string{}, brewLog...)
		nts := append([]notice{}, notices...)
		upd, upding := latest, updating
		errs := append([]string{}, proxyErrs...)
		mu.Unlock()
		for i := range views { // DNS и проверка порта — вне блокировки
			v := &views[i]
			if v.Domain != "" {
				v.Resolves = resolvesLocally(v.Domain)
			}
			if v.Running && (v.Port == 0 || listening(v.Port)) && (v.Server != "php" || exists(fpmSock(v.ID))) {
				v.Status = "running"
			}
		}
		found := map[string]bool{}
		for k, e := range engines {
			_, err := exec.LookPath(e.Bin)
			found[k] = err == nil
		}
		reply(w, http.StatusOK, map[string]any{"autoHosts": autoHosts(), "mail": mailState(), "phpIni": globalINI(), "colors": cols, "logos": lgs, "projects": pcs, "notices": nts, "brew": brewBin != "", "runtimes": rts, "installing": busy, "installLog": blog, "engines": found, "sites": views, "proxyErrors": errs, "caTrusted": checkTrust(), "httpsPort": httpsPort, "dataDir": dataDir, "version": version, "update": upd, "updating": upding, "canUpdate": appBundle() != ""})
	})
	siteRoutes(mux)
	projectRoutes(mux)
	systemRoutes(mux)
	mailRoutes(mux)
	// API запускает команды: не пускаем чужие сайты (CSRF) и подменённый Host (DNS rebinding)
	allowed := map[string]bool{"127.0.0.1:" + strconv.Itoa(uiPort): true, "localhost:" + strconv.Itoa(uiPort): true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if !allowed[r.Host] || (origin != "" && !allowed[strings.TrimPrefix(origin, "http://")]) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
