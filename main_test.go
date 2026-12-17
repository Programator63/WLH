package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	base := Site{Name: "a", Dir: os.TempDir(), Command: "php -S 127.0.0.1:$PORT", Domain: "a.test", Port: 8001}
	check := func(name string, mutate func(*Site), others []*Site, wantErr string) {
		t.Helper()
		s := base
		mutate(&s)
		err := validate(&s, others)
		if wantErr == "" && err != nil {
			t.Errorf("%s: неожиданная ошибка: %v", name, err)
		}
		if wantErr != "" && (err == nil || !strings.Contains(err.Error(), wantErr)) {
			t.Errorf("%s: ждали ошибку с %q, получили %v", name, wantErr, err)
		}
	}
	check("ok", func(s *Site) { s.Domain = " A.Test " }, nil, "")
	check("бот без домена и порта", func(s *Site) { s.Domain, s.Port = "", 0 }, nil, "")
	// домен уходит в root-шелл (/etc/hosts) — никаких спецсимволов
	for _, d := range []string{"a.test'; rm -rf /", "a_b.test", "test", "-a.test", "a..test", "a.test\n127.0.0.1 x"} {
		check("домен "+d, func(s *Site) { s.Domain = d }, nil, "домен")
	}
	check("порт", func(s *Site) { s.Port = 70000 }, nil, "Порт")
	check("домен без порта", func(s *Site) { s.Port = 0 }, nil, "нужен порт")
	check("папка", func(s *Site) { s.Dir = "/no/such/dir" }, nil, "Папка")
	check("домен занят", func(*Site) {}, []*Site{{Domain: "a.test", Port: 1}}, "Домен уже занят")
	check("порт занят", func(*Site) {}, []*Site{{Domain: "b.test", Port: 8001}}, "Порт уже занят")
}

func TestSiteByHost(t *testing.T) {
	sites = []*Site{{ID: "1", Domain: "a.test"}, {ID: "2", Domain: "api.a.test"}, {ID: "3"}}
	defer func() { sites = nil }()
	for host, want := range map[string]string{"a.test": "1", "A.test:443": "1", "x.a.test": "1", "api.a.test": "2", "b.test": "", "nota.test": ""} {
		got := ""
		if s := siteByHost(host); s != nil {
			got = s.ID
		}
		if got != want {
			t.Errorf("%s: получили %q, ждали %q", host, got, want)
		}
	}
}

func TestSiteStatus(t *testing.T) {
	for _, c := range []struct {
		alive, crashed, listening bool
		want                      string
	}{{true, false, true, "running"}, {true, false, false, "starting"}, {true, true, false, "starting"}, {false, true, false, "crashed"}, {false, false, false, "stopped"}} {
		if got := siteStatus(c.alive, c.crashed, c.listening); got != c.want {
			t.Errorf("%+v: получили %q", c, got)
		}
	}
}

func TestPickColor(t *testing.T) {
	colors = map[string]string{}
	for i := range palette { // пока есть свободные цвета, проекты не совпадают
		colors[string(rune('a'+i))] = pickColor()
	}
	seen := map[string]bool{}
	for _, c := range colors {
		seen[c] = true
	}
	if len(seen) != len(palette) {
		t.Fatalf("цвета повторились: %v", colors)
	}
	if !colorRe.MatchString(pickColor()) {
		t.Fatal("палитра закончилась — должен вернуться любой её цвет")
	}
	colors = map[string]string{}
}

func TestFormula(t *testing.T) {
	for f, kind := range map[string]string{"php@8.3": "php", "node": "node", "postgresql@17": "postgres", "mysql@8.4": "mysql", "redis": "redis"} {
		if !formulaRe.MatchString(f) || formulaKind(f) != kind {
			t.Errorf("%s: ожидался тип %s", f, kind)
		}
	}
	for _, bad := range []string{"", "php; rm -rf ~", "../php", "php@", "wget", "php@8.3/bin"} { // имя уходит в команду и в путь
		if formulaRe.MatchString(bad) || installed(bad) {
			t.Errorf("%q не должно проходить проверку", bad)
		}
	}
}

func TestEnv(t *testing.T) {
	dir := t.TempDir()
	if err := createEnv(dir); err == nil {
		t.Error("без примера .env создаваться не должен")
	}
	os.WriteFile(filepath.Join(dir, ".env.example"), []byte("APP_KEY=\n"), 0o644)
	if err := createEnv(dir); err != nil {
		t.Fatal(err)
	}
	if err := writeEnv(dir, "APP_KEY=secret\n"); err != nil {
		t.Fatal(err)
	}
	if err := createEnv(dir); err == nil { // пример не должен затирать готовый .env
		t.Error("существующий .env не должен перезаписываться")
	}
	got, err := readEnv(dir)
	if err != nil || got["content"] != "APP_KEY=secret\n" || got["exists"] != true || got["example"] != ".env.example" {
		t.Errorf("readEnv: %v %v", got, err)
	}
	if st, _ := os.Stat(filepath.Join(dir, ".env")); st.Mode().Perm() != 0o600 {
		t.Errorf("права .env: %v", st.Mode().Perm())
	}
}

func TestDBPassword(t *testing.T) {
	for _, bad := range []string{"a b", "a'b", `a"b`, "a;b", "a$b", "пароль", strings.Repeat("a", 65)} { // пароль уходит в SQL и в команду
		if err := setDBPassword(&Site{Kind: "postgres", Port: 5432}, bad, true); err == nil || !strings.Contains(err.Error(), "допустимы") {
			t.Errorf("%q: пароль должен быть отклонён, получено %v", bad, err)
		}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "pg_hba.conf"), []byte("# c\nlocal   all  all  trust\nhost    all  all  127.0.0.1/32  trust\n"), 0o600)
	pgHBA(dir, true)
	b, _ := os.ReadFile(filepath.Join(dir, "pg_hba.conf"))
	if got := string(b); !strings.Contains(got, "127.0.0.1/32\tscram-sha-256") || !strings.Contains(got, "local   all  all  trust") {
		t.Errorf("pg_hba: %q", got)
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"v1.2.0", "1.1.9", true}, {"1.10.0", "1.9.0", true}, {"1.2", "1.2.0", false}, {"1.2.0", "1.2.0", false}, {"1.0.0", "1.2.0", false}, {"v2.0.0", "dev", false}, {"latest", "1.0.0", false}} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

func TestSwapApp(t *testing.T) {
	mk := func(root, body string) string { // поддельный пакет программы
		app := filepath.Join(root, "WLH.app")
		os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755)
		os.WriteFile(filepath.Join(app, "Contents", "MacOS", "wlh"), []byte(body), 0o755)
		return app
	}
	src, dst := t.TempDir(), t.TempDir()
	mk(src, "new")
	zip := filepath.Join(src, "WLH-macos.zip")
	if out, err := exec.Command("ditto", "-c", "-k", "--keepParent", filepath.Join(src, "WLH.app"), zip).CombinedOutput(); err != nil {
		t.Skip("ditto недоступен: ", string(out))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad.zip" {
			w.Write([]byte("это не архив"))
			return
		}
		http.ServeFile(w, r, zip)
	}))
	defer srv.Close()
	app := mk(dst, "old")
	read := func() string { b, _ := os.ReadFile(filepath.Join(app, "Contents", "MacOS", "wlh")); return string(b) }

	if err := swapApp(app, srv.URL+"/bad.zip"); err == nil || read() != "old" { // битый архив не должен тронуть программу
		t.Fatalf("битый архив: err=%v, программа=%q", err, read())
	}
	if err := swapApp(app, srv.URL+"/WLH-macos.zip"); err != nil || read() != "new" {
		t.Fatalf("обновление: err=%v, программа=%q", err, read())
	}
	if left, _ := filepath.Glob(filepath.Join(dst, ".wlh-update-*")); len(left) != 0 {
		t.Errorf("остались временные файлы: %v", left)
	}
}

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
	js := func(s string) string { return strings.ReplaceAll(s, `\'`, "'") }
	add("*.go", `\btr\(("(?:[^"\\]|\\.)*")\)`, func(s string) string { u, _ := strconv.Unquote(s); return u })
	add("*.m", `T\(@"([^"]*)"\)`, same)
	add("ui/js/*.js", `\btr\('((?:[^'\\]|\\.)*)'`, js)
	add("ui/js/pages/*.js", `\btr\('((?:[^'\\]|\\.)*)'`, js)
	add("ui/index.html", `>([^<>]*[А-Яа-яЁё][^<>]*)<`, strings.TrimSpace)
	add("ui/index.html", `(?:placeholder|title|aria-label)="([^"]*[А-Яа-яЁё][^"]*)"`, same)
	if len(keys) < 200 {
		t.Fatalf("найдено только %d строк — сломался поиск", len(keys))
	}

	slots := func(s string) []string { // подстановки: %s, %d, %w, {0}
		m := regexp.MustCompile(`%[a-z]|\{\d\}`).FindAllString(s, -1)
		slices.Sort(m)
		return m
	}
	files, _ := filepath.Glob("ui/lang/*.json")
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
	b, _ := os.ReadFile("ui/index.html")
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
