// API сайтов и баз: создание, настройки, запуск, логи, .env и пароль.
package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/db"
	"github.com/Programator63/WLH/internal/sites"
	"github.com/Programator63/WLH/internal/web"
)

func siteRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/sites", func(w http.ResponseWriter, r *http.Request) {
		var in core.Site
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Некорректные данные")))
			return
		}
		core.Mu.Lock()
		defer core.Mu.Unlock()
		existing := core.SiteByID(in.ID)
		var others []*core.Site
		for _, s := range core.Sites {
			if s != existing {
				others = append(others, s)
			}
		}
		if existing == nil {
			id := make([]byte, 8)
			rand.Read(id)
			in.ID = hex.EncodeToString(id)
		} else {
			in.Kind = existing.Kind // тип не меняется: от него зависят данные на диске
			if in.Kind != "" {
				in.Runtime = existing.Runtime // и версия СУБД тоже
			}
		}
		in.Password = "" // пароль меняется только через /password: его надо сменить и в самой СУБД
		if existing != nil {
			in.Password = existing.Password
		}
		if in.Kind != "" {
			if err := db.PrepareDB(&in); err != nil {
				core.Fail(w, http.StatusBadRequest, err)
				return
			}
		}
		if err := sites.Validate(&in, others); err != nil {
			core.Fail(w, http.StatusBadRequest, err)
			return
		}
		if existing == nil {
			in.Enabled = false
			core.Sites = append(core.Sites, &in)
		} else {
			in.ID, in.Enabled = existing.ID, existing.Enabled
			*existing = in
			if p := core.Procs[existing.ID]; p != nil && p.Cmd != nil { // перезапуск с новыми настройками
				done := p.Done
				sites.StopSite(existing.ID)
				go func() {
					<-done
					core.Mu.Lock()
					if s := core.SiteByID(in.ID); s != nil && s.Enabled {
						sites.StartSite(s)
					}
					core.Mu.Unlock()
				}()
			}
		}
		core.SaveSites()
		web.AutoHost(in.Domain)
		core.Reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("DELETE /api/sites/{id}", withSite(func(s *core.Site) (any, error) {
		sites.StopSite(s.ID)
		for i, o := range core.Sites {
			if o == s {
				core.Sites = append(core.Sites[:i], core.Sites[i+1:]...)
				break
			}
		}
		core.SaveSites()
		return struct{}{}, nil
	}))
	// в окне приложения ссылки не открывают браузер — открываем сами
	mux.HandleFunc("POST /api/sites/{id}/open", withSite(func(s *core.Site) (any, error) {
		if s.Domain == "" {
			return nil, errors.New(core.Tr("У сайта нет домена"))
		}
		u := "https://" + s.Domain
		if core.HTTPSPort != 443 {
			u += ":" + strconv.Itoa(core.HTTPSPort)
		}
		return struct{}{}, exec.Command("open", u).Start()
	}))
	mux.HandleFunc("POST /api/sites/{id}/password", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Password string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Некорректные данные")))
			return
		}
		withSite(func(s *core.Site) (any, error) {
			p := core.Procs[s.ID]
			if err := db.SetDBPassword(s, in.Password, p != nil && p.Cmd != nil); err != nil {
				return nil, err
			}
			core.SaveSites()
			return struct{}{}, nil
		})(w, r)
	})
	mux.HandleFunc("POST /api/sites/{id}/deps", withSite(func(s *core.Site) (any, error) { return struct{}{}, sites.InstallDeps(s) }))
	mux.HandleFunc("GET /api/sites/{id}/env", withSite(func(s *core.Site) (any, error) { return sites.ReadEnv(s.Dir) }))
	mux.HandleFunc("POST /api/sites/{id}/env-create", withSite(func(s *core.Site) (any, error) {
		if err := sites.CreateEnv(s.Dir); err != nil {
			return nil, err
		}
		return sites.ReadEnv(s.Dir)
	}))
	mux.HandleFunc("POST /api/sites/{id}/env", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Content string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Файл .env слишком большой или запрос повреждён")))
			return
		}
		withSite(func(s *core.Site) (any, error) { return struct{}{}, sites.WriteEnv(s.Dir, in.Content) })(w, r)
	})
	mux.HandleFunc("POST /api/sites/{id}/run", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Command string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Некорректные данные")))
			return
		}
		withSite(func(s *core.Site) (any, error) { return struct{}{}, sites.RunInSite(s, strings.TrimSpace(in.Command)) })(w, r)
	})
	mux.HandleFunc("POST /api/sites/{id}/run-stop", withSite(func(s *core.Site) (any, error) {
		if cancel := sites.CmdBusy[s.ID]; cancel != nil {
			cancel()
		}
		return struct{}{}, nil
	}))
	mux.HandleFunc("POST /api/sites/{id}/start", setEnabled(true))
	mux.HandleFunc("POST /api/sites/{id}/stop", setEnabled(false))
	mux.HandleFunc("GET /api/sites/{id}/log", withSite(func(s *core.Site) (any, error) {
		lines := []string{}
		if p := core.Procs[s.ID]; p != nil {
			lines = append(lines, p.Log...)
		}
		return map[string]any{"log": lines}, nil
	}))
	mux.HandleFunc("POST /api/sites/{id}/hosts", func(w http.ResponseWriter, r *http.Request) {
		core.Mu.Lock()
		s := core.SiteByID(r.PathValue("id"))
		domain := ""
		if s != nil {
			domain = s.Domain
		}
		core.Mu.Unlock()
		if !core.DomainRe.MatchString(domain) { // в root-шелл попадают только [a-z0-9.-]
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("У сайта нет домена")))
			return
		}
		if err := web.AddHost(domain); err != nil {
			core.Fail(w, http.StatusBadRequest, err)
			return
		}
		core.Reply(w, http.StatusOK, struct{}{})
	})
	// «запомнить выбор»: дальше WLH сам дописывает домен в /etc/hosts при сохранении и запуске сайта
	mux.HandleFunc("POST /api/auto-hosts", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ On bool }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in)
		if in.On {
			os.WriteFile(core.AutoHostsFile(), nil, 0o600)
		} else {
			os.Remove(core.AutoHostsFile())
		}
		core.Reply(w, http.StatusOK, struct{}{})
	})
}
