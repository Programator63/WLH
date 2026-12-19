// API сайтов и баз: создание, настройки, запуск, логи, .env и пароль.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func siteRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/sites", func(w http.ResponseWriter, r *http.Request) {
		var in Site
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, errors.New(tr("Некорректные данные")))
			return
		}
		mu.Lock()
		defer mu.Unlock()
		existing := siteByID(in.ID)
		var others []*Site
		for _, s := range sites {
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
			if err := prepareDB(&in); err != nil {
				fail(w, http.StatusBadRequest, err)
				return
			}
		}
		if err := validate(&in, others); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		if existing == nil {
			in.Enabled = false
			sites = append(sites, &in)
		} else {
			in.ID, in.Enabled = existing.ID, existing.Enabled
			*existing = in
			if p := procs[existing.ID]; p != nil && p.cmd != nil { // перезапуск с новыми настройками
				done := p.done
				stopSite(existing.ID)
				go func() {
					<-done
					mu.Lock()
					if s := siteByID(in.ID); s != nil && s.Enabled {
						startSite(s)
					}
					mu.Unlock()
				}()
			}
		}
		saveSites()
		autoHost(in.Domain)
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("DELETE /api/sites/{id}", withSite(func(s *Site) (any, error) {
		stopSite(s.ID)
		for i, o := range sites {
			if o == s {
				sites = append(sites[:i], sites[i+1:]...)
				break
			}
		}
		saveSites()
		return struct{}{}, nil
	}))
	// в окне приложения ссылки не открывают браузер — открываем сами
	mux.HandleFunc("POST /api/sites/{id}/open", withSite(func(s *Site) (any, error) {
		if s.Domain == "" {
			return nil, errors.New(tr("У сайта нет домена"))
		}
		u := "https://" + s.Domain
		if httpsPort != 443 {
			u += ":" + strconv.Itoa(httpsPort)
		}
		return struct{}{}, exec.Command("open", u).Start()
	}))
	mux.HandleFunc("POST /api/sites/{id}/password", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Password string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, errors.New(tr("Некорректные данные")))
			return
		}
		withSite(func(s *Site) (any, error) {
			p := procs[s.ID]
			if err := setDBPassword(s, in.Password, p != nil && p.cmd != nil); err != nil {
				return nil, err
			}
			saveSites()
			return struct{}{}, nil
		})(w, r)
	})
	mux.HandleFunc("POST /api/sites/{id}/deps", withSite(func(s *Site) (any, error) { return struct{}{}, installDeps(s) }))
	mux.HandleFunc("GET /api/sites/{id}/env", withSite(func(s *Site) (any, error) { return readEnv(s.Dir) }))
	mux.HandleFunc("POST /api/sites/{id}/env-create", withSite(func(s *Site) (any, error) {
		if err := createEnv(s.Dir); err != nil {
			return nil, err
		}
		return readEnv(s.Dir)
	}))
	mux.HandleFunc("POST /api/sites/{id}/env", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Content string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, errors.New(tr("Файл .env слишком большой или запрос повреждён")))
			return
		}
		withSite(func(s *Site) (any, error) { return struct{}{}, writeEnv(s.Dir, in.Content) })(w, r)
	})
	mux.HandleFunc("POST /api/sites/{id}/run", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Command string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, errors.New(tr("Некорректные данные")))
			return
		}
		withSite(func(s *Site) (any, error) { return struct{}{}, runInSite(s, strings.TrimSpace(in.Command)) })(w, r)
	})
	mux.HandleFunc("POST /api/sites/{id}/run-stop", withSite(func(s *Site) (any, error) {
		if cancel := cmdBusy[s.ID]; cancel != nil {
			cancel()
		}
		return struct{}{}, nil
	}))
	mux.HandleFunc("POST /api/sites/{id}/start", setEnabled(true))
	mux.HandleFunc("POST /api/sites/{id}/stop", setEnabled(false))
	mux.HandleFunc("GET /api/sites/{id}/log", withSite(func(s *Site) (any, error) {
		lines := []string{}
		if p := procs[s.ID]; p != nil {
			lines = append(lines, p.log...)
		}
		return map[string]any{"log": lines}, nil
	}))
	mux.HandleFunc("POST /api/sites/{id}/hosts", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		s := siteByID(r.PathValue("id"))
		domain := ""
		if s != nil {
			domain = s.Domain
		}
		mu.Unlock()
		if !domainRe.MatchString(domain) { // в root-шелл попадают только [a-z0-9.-]
			fail(w, http.StatusBadRequest, errors.New(tr("У сайта нет домена")))
			return
		}
		if err := addHost(domain); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	})
	// «запомнить выбор»: дальше WLH сам дописывает домен в /etc/hosts при сохранении и запуске сайта
	mux.HandleFunc("POST /api/auto-hosts", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ On bool }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in)
		if in.On {
			os.WriteFile(autoHostsFile(), nil, 0o600)
		} else {
			os.Remove(autoHostsFile())
		}
		reply(w, http.StatusOK, struct{}{})
	})
}

func autoHostsFile() string { return filepath.Join(dataDir, "autohosts") }
func autoHosts() bool       { return exists(autoHostsFile()) }

// addHost дописывает домен в /etc/hosts; macOS показывает системный запрос пароля администратора.
func addHost(domain string) error {
	if !domainRe.MatchString(domain) { // в root-шелл попадают только [a-z0-9.-]
		return errors.New(tr("У сайта нет домена"))
	}
	_, err := run("osascript", "-e", `do shell script "echo '127.0.0.1 `+domain+`' >> /etc/hosts" with administrator privileges`)
	return err
}

// autoHost — то же без вопроса в программе, если пользователь просил запомнить выбор. Только по действию пользователя
// (сохранил или запустил сайт), не по таймеру: отказ в окне пароля не должен вызывать его снова и снова.
func autoHost(domain string) {
	if domain != "" && autoHosts() && !resolvesLocally(domain) {
		go addHost(domain)
	}
}
