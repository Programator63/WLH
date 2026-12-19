// API проектов: создание, переименование, цвет, запуск и остановка всего проекта.
package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

func projectRoutes(mux *http.ServeMux) {
	projectAction := func(start bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var in struct{ Project string }
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
				fail(w, http.StatusBadRequest, errors.New(tr("Некорректные данные")))
				return
			}
			mu.Lock()
			for _, s := range sites {
				if s.Project != in.Project {
					continue
				}
				if start {
					startSite(s)
				} else {
					stopSite(s.ID)
				}
				s.Enabled = start
			}
			saveSites()
			mu.Unlock()
			reply(w, http.StatusOK, struct{}{})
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
			fail(w, http.StatusBadRequest, errors.New(tr("Некорректные данные")))
			return
		}
		in.Name, in.Rename = strings.TrimSpace(in.Name), strings.TrimSpace(in.Rename)
		if in.Name == "" || len(in.Name) > 60 || len(in.Rename) > 60 {
			fail(w, http.StatusBadRequest, errors.New(tr("Укажите название проекта, до 60 символов")))
			return
		}
		if in.Color != "" && !colorRe.MatchString(in.Color) {
			fail(w, http.StatusBadRequest, errors.New(tr("Некорректный цвет")))
			return
		}
		if in.Logo != nil && *in.Logo != "" && !logoRe.MatchString(*in.Logo) {
			fail(w, http.StatusBadRequest, errors.New(tr("Логотип должен быть картинкой PNG, JPEG или WebP")))
			return
		}
		if in.Env != nil {
			if _, err := envLines(*in.Env); err != nil {
				fail(w, http.StatusBadRequest, err)
				return
			}
		}
		if in.PHPIni != nil {
			if _, err := iniLines(*in.PHPIni); err != nil {
				fail(w, http.StatusBadRequest, err)
				return
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if in.Rename != "" && in.Rename != in.Name {
			if colors[in.Rename] != "" {
				fail(w, http.StatusBadRequest, errors.New(tr("Проект с таким названием уже есть")))
				return
			}
			colors[in.Rename] = colors[in.Name]
			delete(colors, in.Name)
			if l, ok := logos[in.Name]; ok {
				logos[in.Rename] = l
				delete(logos, in.Name)
			}
			if c, ok := projConf[in.Name]; ok {
				projConf[in.Rename] = c
				delete(projConf, in.Name)
			}
			for _, s := range sites {
				if s.Project == in.Name {
					s.Project = in.Rename
				}
			}
			in.Name = in.Rename
			saveSites()
		}
		if in.Color != "" {
			colors[in.Name] = in.Color
		} else if colors[in.Name] == "" {
			colors[in.Name] = pickColor()
		}
		if in.Logo != nil {
			if delete(logos, in.Name); *in.Logo != "" {
				logos[in.Name] = *in.Logo
			}
		}
		if in.Env != nil || in.PHPIni != nil {
			c := projConf[in.Name]
			if in.Env != nil {
				c.Env = *in.Env
			}
			if in.PHPIni != nil {
				c.PHPIni = *in.PHPIni
			}
			projConf[in.Name] = c
		}
		saveColors()
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/project-delete", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
		mu.Lock()
		defer mu.Unlock()
		for _, s := range sites {
			if s.Project == in.Name {
				fail(w, http.StatusBadRequest, errors.New(tr("В проекте есть сайты или базы — сначала перенесите или удалите их")))
				return
			}
		}
		delete(colors, in.Name)
		delete(logos, in.Name)
		delete(projConf, in.Name)
		saveColors()
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/start-all", projectAction(true))
	mux.HandleFunc("POST /api/stop-all", projectAction(false))
}
