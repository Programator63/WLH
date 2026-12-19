// Интерфейс и его языки. Исходный язык — русский: строка в коде служит ключом, переводы лежат в ui/lang/<код>.json.
// Новый язык — это новый файл в ui/lang: он сам появится в настройках.
package core

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/Programator63/WLH/ui"
)

var (
	Dicts = map[string]map[string]string{"ru": {"_name": "Русский"}} // после запуска не меняется
	Lang  atomic.Value                                               // код текущего языка
)

func init() { Lang.Store("ru") }

// OnLang вызывается после смены языка: пакет с окном перестраивает меню.
var OnLang = func() {}

// Tr переводит строку на текущий язык; строка без перевода остаётся русской.
func Tr(s string) string {
	if v, ok := Dicts[Lang.Load().(string)][s]; ok {
		return v
	}
	return s
}

// loadLangs читает переводы и выбирает язык: сохранённый в настройках, иначе язык системы, иначе английский.
func loadLangs() {
	files, _ := fs.Glob(ui.Files, "lang/*.json")
	for _, f := range files {
		b, _ := ui.Files.ReadFile(f)
		d := map[string]string{}
		if err := json.Unmarshal(b, &d); err != nil {
			log.Fatal(f, ": ", err)
		}
		Dicts[strings.TrimSuffix(path.Base(f), ".json")] = d
	}
	code := "en"
	if b, err := os.ReadFile(filepath.Join(DataDir, "lang")); err == nil {
		code = strings.TrimSpace(string(b))
	} else if out, err := Run("defaults", "read", "-g", "AppleLanguages"); err == nil {
		code = regexp.MustCompile(`[a-z]{2}`).FindString(out) // первый язык системы: ( "ru-RU", "en-US" )
	}
	if Dicts[code] == nil {
		code = "en"
	}
	Lang.Store(code)
}

func SetLang(code string) error {
	if Dicts[code] == nil {
		return errors.New(Tr("Такого языка нет"))
	}
	Lang.Store(code)
	OnLang()
	return os.WriteFile(filepath.Join(DataDir, "lang"), []byte(code), 0o600)
}
