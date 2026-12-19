// API проектов: создание, переименование, цвет, запуск и остановка всего проекта.
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/php"
	"github.com/Programator63/WLH/internal/sites"
)

func projectRoutes(mux *http.ServeMux) {
	projectAction := func(start bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var in struct{ Project string }
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
				core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Некорректные данные")))
				return
			}
			core.Mu.Lock()
			for _, s := range core.Sites {
				if s.Project != in.Project {
					continue
				}
				if start {
					sites.StartSite(s)
				} else {
					sites.StopSite(s.ID)
				}
				s.Enabled = start
			}
			core.SaveSites()
			core.Mu.Unlock()
			core.Reply(w, http.StatusOK, struct{}{})
		}
	}
	// проект: создать, переименовать, перекрасить. Проекты хранятся вместе с цветами.
	mux.HandleFunc("POST /api/project", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name, Rename, Color string
			Logo                *string // nil — не трогать, пусто — убрать
			Env, PHPIni         *string // nil — не трогать
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Некорректные данные")))
			return
		}
		in.Name, in.Rename = strings.TrimSpace(in.Name), strings.TrimSpace(in.Rename)
		if in.Name == "" || len(in.Name) > 60 || len(in.Rename) > 60 {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Укажите название проекта, до 60 символов")))
			return
		}
		if in.Color != "" && !core.ColorRe.MatchString(in.Color) {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Некорректный цвет")))
			return
		}
		if in.Logo != nil && *in.Logo != "" && !core.LogoRe.MatchString(*in.Logo) {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Логотип должен быть картинкой PNG, JPEG или WebP")))
			return
		}
		if in.Env != nil {
			if _, err := core.EnvLines(*in.Env); err != nil {
				core.Fail(w, http.StatusBadRequest, err)
				return
			}
		}
		if in.PHPIni != nil {
			if _, err := php.IniLines(*in.PHPIni); err != nil {
				core.Fail(w, http.StatusBadRequest, err)
				return
			}
		}
		core.Mu.Lock()
		defer core.Mu.Unlock()
		if in.Rename != "" && in.Rename != in.Name {
			if core.Colors[in.Rename] != "" {
				core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Проект с таким названием уже есть")))
				return
			}
			core.Colors[in.Rename] = core.Colors[in.Name]
			delete(core.Colors, in.Name)
			if l, ok := core.Logos[in.Name]; ok {
				core.Logos[in.Rename] = l
				delete(core.Logos, in.Name)
			}
			if c, ok := core.ProjConf[in.Name]; ok {
				core.ProjConf[in.Rename] = c
				delete(core.ProjConf, in.Name)
			}
			for _, s := range core.Sites {
				if s.Project == in.Name {
					s.Project = in.Rename
				}
			}
			in.Name = in.Rename
			core.SaveSites()
		}
		if in.Color != "" {
			core.Colors[in.Name] = in.Color
		} else if core.Colors[in.Name] == "" {
			core.Colors[in.Name] = core.PickColor()
		}
		if in.Logo != nil {
			if delete(core.Logos, in.Name); *in.Logo != "" {
				core.Logos[in.Name] = *in.Logo
			}
		}
		if in.Env != nil || in.PHPIni != nil {
			c := core.ProjConf[in.Name]
			if in.Env != nil {
				c.Env = *in.Env
			}
			if in.PHPIni != nil {
				c.PHPIni = *in.PHPIni
			}
			core.ProjConf[in.Name] = c
		}
		core.SaveColors()
		core.Reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/project-delete", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
		core.Mu.Lock()
		defer core.Mu.Unlock()
		for _, s := range core.Sites {
			if s.Project == in.Name {
				core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("В проекте есть сайты или базы — сначала перенесите или удалите их")))
				return
			}
		}
		delete(core.Colors, in.Name)
		delete(core.Logos, in.Name)
		delete(core.ProjConf, in.Name)
		core.SaveColors()
		core.Reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/start-all", projectAction(true))
	mux.HandleFunc("POST /api/stop-all", projectAction(false))
}
