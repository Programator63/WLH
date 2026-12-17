// Интерфейс и его языки. Исходный язык — русский: строка в коде служит ключом, переводы лежат в ui/lang/<код>.json.
// Новый язык — это новый файл в ui/lang: он сам появится в настройках.
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
)

//go:embed ui
var uiFiles embed.FS

var (
	dicts = map[string]map[string]string{"ru": {"_name": "Русский"}} // после запуска не меняется
	lang  atomic.Value                                               // код текущего языка
)

func init() { lang.Store("ru") }

// tr переводит строку на текущий язык; строка без перевода остаётся русской.
func tr(s string) string {
	if v, ok := dicts[lang.Load().(string)][s]; ok {
		return v
	}
	return s
}

// loadLangs читает переводы и выбирает язык: сохранённый в настройках, иначе язык системы, иначе английский.
func loadLangs() {
	files, _ := fs.Glob(uiFiles, "ui/lang/*.json")
	for _, f := range files {
		b, _ := uiFiles.ReadFile(f)
		d := map[string]string{}
		if err := json.Unmarshal(b, &d); err != nil {
			log.Fatal(f, ": ", err)
		}
		dicts[strings.TrimSuffix(path.Base(f), ".json")] = d
	}
	code := "en"
	if b, err := os.ReadFile(filepath.Join(dataDir, "lang")); err == nil {
		code = strings.TrimSpace(string(b))
	} else if out, err := run("defaults", "read", "-g", "AppleLanguages"); err == nil {
		code = regexp.MustCompile(`[a-z]{2}`).FindString(out) // первый язык системы: ( "ru-RU", "en-US" )
	}
	if dicts[code] == nil {
		code = "en"
	}
	lang.Store(code)
}

func setLang(code string) error {
	if dicts[code] == nil {
		return errors.New(tr("Такого языка нет"))
	}
	lang.Store(code)
	relabelMenu()
	return os.WriteFile(filepath.Join(dataDir, "lang"), []byte(code), 0o600)
}

// uiRoutes отдаёт файлы интерфейса и /lang.js — текущий язык со словарём.
func uiRoutes(mux *http.ServeMux) {
	ui, _ := fs.Sub(uiFiles, "ui")
	files := http.FileServer(http.FS(ui))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store") // окно приложения не должно показывать интерфейс прошлой версии
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /lang.js", func(w http.ResponseWriter, _ *http.Request) {
		code := lang.Load().(string)
		names := [][2]string{}
		for _, c := range slices.Sorted(maps.Keys(dicts)) {
			names = append(names, [2]string{c, dicts[c]["_name"]})
		}
		n, _ := json.Marshal(names)
		d, _ := json.Marshal(dicts[code])
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprintf(w, "const LANG = %q, LANGS = %s, DICT = %s;\n", code, n, d)
	})
	mux.HandleFunc("POST /api/lang", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Lang string }
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			fail(w, http.StatusBadRequest, errors.New(tr("Некорректные данные")))
			return
		}
		if err := setLang(in.Lang); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	})
}
