package runtimes

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Programator63/WLH/internal/core"
)

func TestFormula(t *testing.T) {
	for f, kind := range map[string]string{"php@8.3": "php", "node": "node", "postgresql@17": "postgres", "mysql@8.4": "mysql", "redis": "redis"} {
		if !formulaRe.MatchString(f) || FormulaKind(f) != kind {
			t.Errorf("%s: ожидался тип %s", f, kind)
		}
	}
	for _, bad := range []string{"", "php; rm -rf ~", "../php", "php@", "wget", "php@8.3/bin"} { // имя уходит в команду и в путь
		if formulaRe.MatchString(bad) || Installed(bad) {
			t.Errorf("%q не должно проходить проверку", bad)
		}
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
	oldDir, oldDist := core.DataDir, nodeDist
	core.DataDir, nodeDist = t.TempDir(), srv.URL+"/"
	defer func() { core.DataDir, nodeDist = oldDir, oldDist }()

	if err := InstallOwn("node@26"); err != nil {
		t.Fatal(err)
	}
	if !core.Exists(filepath.Join(OwnDir("node@26"), "bin/node")) || RtVersion("node@26") != "26.1.0" || !Installed("node@26") {
		t.Fatalf("среда не установлена: версия %q", RtVersion("node@26"))
	}
	sums = strings.Repeat("0", 64) + "  " + name + "\n"
	if err := InstallOwn("node@26"); err == nil {
		t.Error("чужая контрольная сумма должна быть ошибкой")
	}
	if RtVersion("node@26") != "26.1.0" {
		t.Error("неудачная установка стёрла рабочую среду")
	}
	if _, _, err := resolve("node@99"); err == nil {
		t.Error("несуществующая версия должна быть ошибкой")
	}
}
