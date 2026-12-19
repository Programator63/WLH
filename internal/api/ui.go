// Файлы интерфейса и выбор языка.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/ui"
)

// uiRoutes отдаёт файлы интерфейса и /lang.js — текущий язык со словарём.
func uiRoutes(mux *http.ServeMux) {
	files := http.FileServer(http.FS(ui.Files))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store") // окно приложения не должно показывать интерфейс прошлой версии
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /lang.js", func(w http.ResponseWriter, _ *http.Request) {
		code := core.Lang.Load().(string)
		names := [][2]string{}
		for _, c := range slices.Sorted(maps.Keys(core.Dicts)) {
			names = append(names, [2]string{c, core.Dicts[c]["_name"]})
		}
		n, _ := json.Marshal(names)
		d, _ := json.Marshal(core.Dicts[code])
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "const LANG = %q, LANGS = %s, DICT = %s;\n", code, n, d)
	})
	mux.HandleFunc("POST /api/lang", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Lang string }
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Некорректные данные")))
			return
		}
		if err := core.SetLang(in.Lang); err != nil {
			core.Fail(w, http.StatusBadRequest, err)
			return
		}
		core.Reply(w, http.StatusOK, struct{}{})
	})
}
