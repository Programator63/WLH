package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Каждая строка интерфейса переведена на все языки из ui/lang, с теми же подстановками, и лишних строк в словарях нет.
func TestTranslations(t *testing.T) {
	keys := map[string]bool{}
	add := func(pattern, expr string, fix func(string) string) {
		files, _ := filepath.Glob(pattern)
		if len(files) == 0 {
			t.Fatal("нет файлов: ", pattern)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, _ := os.ReadFile(f)
			for _, m := range regexp.MustCompile(expr).FindAllStringSubmatch(string(b), -1) {
				keys[fix(m[1])] = true
			}
		}
	}
	same := func(s string) string { return s }
	unq := func(s string) string { u, _ := strconv.Unquote(s); return u }
	js := func(s string) string { return strings.ReplaceAll(s, `\'`, "'") }
	add("../cmd/wlh/*.go", `\bTr\(("(?:[^"\\]|\\.)*")\)`, unq)
	add("../internal/*/*.go", `\bTr\(("(?:[^"\\]|\\.)*")\)`, unq)
	add("../internal/macos/*.m", `T\(@"([^"]*)"\)`, same)
	add("js/*.js", `\btr\('((?:[^'\\]|\\.)*)'`, js)
	add("js/pages/*.js", `\btr\('((?:[^'\\]|\\.)*)'`, js)
	add("index.html", `>([^<>]*[А-Яа-яЁё][^<>]*)<`, strings.TrimSpace)
	add("index.html", `(?:placeholder|title|aria-label)="([^"]*[А-Яа-яЁё][^"]*)"`, same)
	if len(keys) < 200 {
		t.Fatalf("найдено только %d строк — сломался поиск", len(keys))
	}

	slots := func(s string) []string { // подстановки: %s, %d, %w, {0}
		m := regexp.MustCompile(`%[a-z]|\{\d\}`).FindAllString(s, -1)
		slices.Sort(m)
		return m
	}
	files, _ := filepath.Glob("lang/*.json")
	for _, f := range files {
		b, _ := os.ReadFile(f)
		dict := map[string]string{}
		if err := json.Unmarshal(b, &dict); err != nil {
			t.Fatal(f, ": ", err)
		}
		if dict["_name"] == "" {
			t.Errorf("%s: нет названия языка (_name)", f)
		}
		for k := range keys {
			if v, ok := dict[k]; !ok {
				t.Errorf("%s: нет перевода для %q", f, k)
			} else if !slices.Equal(slots(k), slots(v)) {
				t.Errorf("%s: в переводе %q другие подстановки: %q", f, k, v)
			}
		}
		for k := range dict {
			if k != "_name" && !keys[k] {
				t.Errorf("%s: лишняя строка %q", f, k)
			}
		}
	}
}

// Лишний открывающий тег прятал диалоги друг в друга: окно подтверждения открывалось невидимым и блокировало страницу.
func TestMarkup(t *testing.T) {
	b, _ := os.ReadFile("index.html")
	html := string(b)
	for _, tag := range []string{"dialog", "form", "main", "label", "select", "div"} {
		if open, shut := len(regexp.MustCompile("<"+tag+`[\s>]`).FindAllString(html, -1)), strings.Count(html, "</"+tag+">"); open != shut {
			t.Errorf("<%s>: открыто %d, закрыто %d", tag, open, shut)
		}
	}
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(html, -1) {
		if seen[m[1]] {
			t.Errorf("id %q встречается дважды", m[1])
		}
		seen[m[1]] = true
	}
}
