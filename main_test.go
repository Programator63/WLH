package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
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

func TestRoute(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "files"), 0o755)
	os.MkdirAll(filepath.Join(root, "admin"), 0o755)
	for _, f := range []string{"index.php", "app.css", ".env", "admin/index.php", "api.php"} {
		os.WriteFile(filepath.Join(root, f), nil, 0o644)
	}
	for _, c := range []struct {
		path           string
		front, listing bool
		want           string
	}{
		{"/", true, false, "php /index.php"},
		{"/app.css", true, false, "file app.css"},
		{"/users/5", true, false, "php /index.php"},
		{"/users/5", false, false, "404"},
		{"/admin", true, false, "php /admin/index.php"},
		{"/api.php/v1/x", false, false, "php /api.php /v1/x"},
		{"/files", false, true, "file files"},
		{"/files", false, false, "403"},
		{"/.env", true, true, "404"},
		{"/../../etc/passwd", false, false, "404"},
	} {
		file, script, info, code := route(root, c.path, c.front, c.listing)
		got := strconv.Itoa(code)
		if file != "" {
			got = "file " + strings.TrimPrefix(file, root+"/")
		} else if script != "" {
			got = strings.TrimSpace("php " + script + " " + info)
		}
		if got != c.want {
			t.Errorf("route(%q, front=%v, listing=%v) = %q, нужно %q", c.path, c.front, c.listing, got, c.want)
		}
	}
	if _, err := iniLines("memory_limit = 512M\n; комментарий\n\ndisplay_errors=On"); err != nil {
		t.Fatal(err)
	}
	if _, err := iniLines("memory_limit"); err == nil {
		t.Error("строка без «=» должна быть ошибкой")
	}
}

// Настоящий PHP-FPM, если он есть на машине: запрос проходит через FastCGI и возвращается с настройками сайта.
func TestServePHP(t *testing.T) {
	bin := ""
	for _, p := range []string{"/opt/homebrew/opt/php/sbin/php-fpm", "/usr/local/opt/php/sbin/php-fpm"} {
		if exists(p) {
			bin = p
		}
	}
	if bin == "" {
		t.Skip("нет php-fpm")
	}
	old := dataDir
	dataDir, _ = os.MkdirTemp("/tmp", "wlh") // короткий путь: у сокета предел около 100 символов
	defer func() { os.RemoveAll(dataDir); dataDir = old }()
	site := filepath.Join(dataDir, "site")
	os.MkdirAll(site, 0o755)
	os.WriteFile(filepath.Join(site, "index.php"), []byte(`<?php header("X-Test: 1"); http_response_code(201); echo $_SERVER["REQUEST_URI"], "|", ini_get("memory_limit"), "|", file_get_contents("php://input"), "|", $_SERVER["HTTPS"];`), 0o644)
	s := Site{ID: "t", Name: "t", Dir: site, Front: true, PHPIni: "memory_limit = 321M"}
	run := filepath.Dir(fpmSock(s.ID))
	os.MkdirAll(run, 0o700)
	conf := filepath.Join(run, "fpm.conf")
	os.WriteFile(conf, []byte(fpmConf(&s, run)), 0o600)
	cmd := exec.Command(bin, "-F", "-y", conf)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	for i := 0; i < 50 && !exists(fpmSock(s.ID)); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	w := httptest.NewRecorder()
	servePHP(w, httptest.NewRequest("POST", "https://t.localhost/users/5?a=1", strings.NewReader("тело")), s)
	if got := w.Body.String(); w.Code != 201 || w.Header().Get("X-Test") != "1" || got != "/users/5?a=1|321M|тело|on" {
		t.Fatalf("ответ %d %q, заголовки %v", w.Code, got, w.Header())
	}
}

// Установка своей среды: скачать, сверить сумму, распаковать. Источник — подставной сервер.
func TestInstallOwn(t *testing.T) {
	arch := "x64"
	if runtime.GOARCH == "arm64" {
		arch = "arm64"
	}
	name := "node-v26.1.0-darwin-" + arch + ".tar.gz"
	src := t.TempDir()
	os.MkdirAll(filepath.Join(src, "node/bin"), 0o755)
	os.WriteFile(filepath.Join(src, "node/bin/node"), []byte("#!/bin/sh\n"), 0o755)
	if out, err := exec.Command("/usr/bin/tar", "-czf", filepath.Join(src, name), "-C", src, "node").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	data, _ := os.ReadFile(filepath.Join(src, name))
	sum := sha256.Sum256(data)
	sums := hex.EncodeToString(sum[:]) + "  " + name + "\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.json":
			w.Write([]byte(`[{"version":"v27.0.0"},{"version":"v26.1.0"},{"version":"v26.0.0"}]`))
		case "/v26.1.0/SHASUMS256.txt":
			w.Write([]byte(sums))
		case "/v26.1.0/" + name:
			w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	oldDir, oldDist := dataDir, nodeDist
	dataDir, nodeDist = t.TempDir(), srv.URL+"/"
	defer func() { dataDir, nodeDist = oldDir, oldDist }()

	if err := installOwn("node@26"); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(ownDir("node@26"), "bin/node")) || rtVersion("node@26") != "26.1.0" || !installed("node@26") {
		t.Fatalf("среда не установлена: версия %q", rtVersion("node@26"))
	}
	sums = strings.Repeat("0", 64) + "  " + name + "\n"
	if err := installOwn("node@26"); err == nil {
		t.Error("чужая контрольная сумма должна быть ошибкой")
	}
	if rtVersion("node@26") != "26.1.0" {
		t.Error("неудачная установка стёрла рабочую среду")
	}
	if _, _, err := resolve("node@99"); err == nil {
		t.Error("несуществующая версия должна быть ошибкой")
	}
}

func TestDepsNeeded(t *testing.T) {
	dir := t.TempDir()
	if got := depsNeeded(dir); got != "" {
		t.Errorf("пустая папка: %q", got)
	}
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"devDependencies":{"vite":"^7"}}`), 0o644)
	os.WriteFile(filepath.Join(dir, "composer.json"), nil, 0o644)
	os.Mkdir(filepath.Join(dir, "vendor"), 0o755) // пустая vendor — зависимостей всё ещё нет
	if got := depsNeeded(dir); got != "composer" {
		t.Errorf("нет autoload.php: %q", got)
	}
	os.WriteFile(filepath.Join(dir, "vendor", "autoload.php"), nil, 0o644)
	if got := depsNeeded(dir); got != "npm" {
		t.Errorf("нет node_modules: %q", got)
	}
	os.Mkdir(filepath.Join(dir, "node_modules"), 0o755)
	if got := depsNeeded(dir); got != "" {
		t.Errorf("всё на месте: %q", got)
	}
}

func TestPHPSettings(t *testing.T) {
	dataDir = t.TempDir()
	os.WriteFile(filepath.Join(dataDir, "php.ini"), []byte("memory_limit = 1G\ndisplay_errors = On\n"), 0o600)
	got := phpSettings(&Site{PHPIni: "memory_limit = 2G"})
	if len(got) != 2 || got[0] != [2]string{"memory_limit", "2G"} || got[1][0] != "display_errors" {
		t.Errorf("настройка сайта должна перекрыть общую: %v", got)
	}
	// проект стоит между общим и сайтом: перекрывает общее, уступает сайту; его переменные доходят до процесса
	projConf["shop"] = projSet{Env: "APP_ENV=local\nA=proj", PHPIni: "display_errors = Off\nmemory_limit = 4G"}
	defer delete(projConf, "shop")
	got = phpSettings(&Site{Project: "shop", PHPIni: "memory_limit = 2G"})
	if len(got) != 2 || got[0][1] != "2G" || got[1][1] != "Off" {
		t.Errorf("настройки проекта: %v", got)
	}
	env := siteEnv(&Site{Project: "shop", Kind: "redis", Env: "A=site"})
	if i, j := slices.Index(env, "A=proj"), slices.Index(env, "A=site"); i < 0 || j < i || !slices.Contains(env, "APP_ENV=local") {
		t.Errorf("переменные проекта: %v", env[len(env)-4:])
	}
	if env, err := envLines("# x\nA=1\n\nNODE_OPTIONS=--a=b"); err != nil || len(env) != 2 {
		t.Errorf("envLines: %v %v", env, err)
	}
	if _, err := envLines("1A=x"); err == nil {
		t.Error("имя с цифры должно быть ошибкой")
	}
}

func TestSysLoad(t *testing.T) {
	sysLoad()
	if v := sysLoad(); v.Mem <= 0 || v.Mem > 1 || v.Disk <= 0 || v.Disk > 1 || v.CPU < 0 || v.CPU > 1 || v.MemTotal == 0 {
		t.Errorf("нагрузка: %+v", v)
	}
}

// Письмо проходит весь путь: сеанс SMTP → файл → разбор темы, текста, HTML и вложения.
func TestMail(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	defer func() { dataDir, mailList = old, nil }()
	os.MkdirAll(mailDir(), 0o700)
	srv, cli := net.Pipe()
	go serveSMTP(srv)
	c, err := smtp.NewClient(cli, "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Mail("shop@localhost"); err != nil {
		t.Fatal(err)
	}
	c.Rcpt("ann@example.com")
	c.Rcpt("hidden@example.com")
	w, err := c.Data()
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("From: Shop <shop@localhost>\r\nTo: ann@example.com\r\nSubject: =?utf-8?B?0JfQsNC60LDQtw==?= 42\r\n" +
		"Content-Type: multipart/mixed; boundary=m\r\n\r\n--m\r\nContent-Type: multipart/alternative; boundary=a\r\n\r\n" +
		"--a\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nplain body\r\n" +
		"--a\r\nContent-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n<b>=D0=9F=D1=80=D0=B8=D0=B2=D0=B5=D1=82</b><img src=3D\"cid:pic\">\r\n--a--\r\n" +
		"--m\r\nContent-Type: image/png\r\nContent-ID: <pic>\r\nContent-Disposition: inline; filename=\"a.png\"\r\nContent-Transfer-Encoding: base64\r\n\r\naGVsbG8=\r\n--m--\r\n"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	c.Quit()
	if len(mailList) != 1 {
		t.Fatalf("писем: %d", len(mailList))
	}
	raw, _ := os.ReadFile(mailFile(mailList[0].ID))
	m := parseMail(mailList[0].ID, raw)
	if m.Subject != "Заказ 42" || m.Text != "plain body" || m.html != `<b>Привет</b><img src="cid:pic">` || m.Snippet != "plain body" {
		t.Errorf("разбор: %q %q %q %q", m.Subject, m.Text, m.html, m.Snippet)
	}
	if len(m.Parts) != 1 || m.Parts[0].Name != "a.png" || string(m.Parts[0].data) != "hello" || m.Parts[0].cid != "pic" {
		t.Errorf("вложение: %+v", m.Parts)
	}
	if !strings.Contains(string(raw), "hidden@example.com") {
		t.Error("получатели конверта не сохранены")
	}

	// с заданным логином письмо без входа не принимается, с верным — принимается
	mailCfg.User, mailCfg.Pass = "dev", "secret"
	defer func() { mailCfg.User, mailCfg.Pass = "", "" }()
	srv, cli = net.Pipe()
	go serveSMTP(srv)
	c, _ = smtp.NewClient(cli, "localhost")
	if err := c.Mail("a@b"); err == nil {
		t.Error("письмо без входа принято")
	}
	if err := c.Auth(smtp.PlainAuth("", "dev", "wrong", "localhost")); err == nil {
		t.Error("неверный пароль принят")
	}
	c.Close()
}
