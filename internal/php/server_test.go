package php

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Programator63/WLH/internal/core"
)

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
	if _, err := IniLines("memory_limit = 512M\n; комментарий\n\ndisplay_errors=On"); err != nil {
		t.Fatal(err)
	}
	if _, err := IniLines("memory_limit"); err == nil {
		t.Error("строка без «=» должна быть ошибкой")
	}
}

// Настоящий PHP-FPM, если он есть на машине: запрос проходит через FastCGI и возвращается с настройками сайта.
func TestServePHP(t *testing.T) {
	bin := ""
	for _, p := range []string{"/opt/homebrew/opt/php/sbin/php-fpm", "/usr/local/opt/php/sbin/php-fpm"} {
		if core.Exists(p) {
			bin = p
		}
	}
	if bin == "" {
		t.Skip("нет php-fpm")
	}
	old := core.DataDir
	core.DataDir, _ = os.MkdirTemp("/tmp", "wlh") // короткий путь: у сокета предел около 100 символов
	defer func() { os.RemoveAll(core.DataDir); core.DataDir = old }()
	site := filepath.Join(core.DataDir, "site")
	os.MkdirAll(site, 0o755)
	os.WriteFile(filepath.Join(site, "index.php"), []byte(`<?php header("X-Test: 1"); http_response_code(201); echo $_SERVER["REQUEST_URI"], "|", ini_get("memory_limit"), "|", file_get_contents("php://input"), "|", $_SERVER["HTTPS"];`), 0o644)
	s := core.Site{ID: "t", Name: "t", Dir: site, Front: true, PHPIni: "memory_limit = 321M"}
	run := filepath.Dir(FPMSock(s.ID))
	os.MkdirAll(run, 0o700)
	conf := filepath.Join(run, "fpm.conf")
	os.WriteFile(conf, []byte(fpmConf(&s, run)), 0o600)
	cmd := exec.Command(bin, "-F", "-y", conf)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	for i := 0; i < 50 && !core.Exists(FPMSock(s.ID)); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	w := httptest.NewRecorder()
	ServePHP(w, httptest.NewRequest("POST", "https://t.localhost/users/5?a=1", strings.NewReader("тело")), s)
	if got := w.Body.String(); w.Code != 201 || w.Header().Get("X-Test") != "1" || got != "/users/5?a=1|321M|тело|on" {
		t.Fatalf("ответ %d %q, заголовки %v", w.Code, got, w.Header())
	}
}

func TestPHPSettings(t *testing.T) {
	core.DataDir = t.TempDir()
	os.WriteFile(filepath.Join(core.DataDir, "php.ini"), []byte("memory_limit = 1G\ndisplay_errors = On\n"), 0o600)
	got := phpSettings(&core.Site{PHPIni: "memory_limit = 2G"})
	if len(got) != 2 || got[0] != [2]string{"memory_limit", "2G"} || got[1][0] != "display_errors" {
		t.Errorf("настройка сайта должна перекрыть общую: %v", got)
	}
	// проект стоит между общим и сайтом: перекрывает общее, уступает сайту; его переменные доходят до процесса
	core.ProjConf["shop"] = core.ProjSet{Env: "APP_ENV=local\nA=proj", PHPIni: "display_errors = Off\nmemory_limit = 4G"}
	defer delete(core.ProjConf, "shop")
	got = phpSettings(&core.Site{Project: "shop", PHPIni: "memory_limit = 2G"})
	if len(got) != 2 || got[0][1] != "2G" || got[1][1] != "Off" {
		t.Errorf("настройки проекта: %v", got)
	}
	if env, err := core.EnvLines("# x\nA=1\n\nNODE_OPTIONS=--a=b"); err != nil || len(env) != 2 {
		t.Errorf("envLines: %v %v", env, err)
	}
	if _, err := core.EnvLines("1A=x"); err == nil {
		t.Error("имя с цифры должно быть ошибкой")
	}
}
