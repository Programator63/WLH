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
		var in struct{ Name, Rename, Color string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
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
		mu.Lock()
		defer mu.Unlock()
		if in.Rename != "" && in.Rename != in.Name {
			if colors[in.Rename] != "" {
				fail(w, http.StatusBadRequest, errors.New(tr("Проект с таким названием уже есть")))
				return
			}
			colors[in.Rename] = colors[in.Name]
			delete(colors, in.Name)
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
		saveColors()
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/start-all", projectAction(true))
	mux.HandleFunc("POST /api/stop-all", projectAction(false))
}
