package update

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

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
