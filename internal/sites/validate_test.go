package sites

import (
	"os"
	"strings"
	"testing"

	"github.com/Programator63/WLH/internal/core"
)

func TestValidate(t *testing.T) {
	base := core.Site{Name: "a", Dir: os.TempDir(), Command: "php -S 127.0.0.1:$PORT", Domain: "a.test", Port: 8001}
	check := func(name string, mutate func(*core.Site), others []*core.Site, wantErr string) {
		t.Helper()
		s := base
		mutate(&s)
		err := Validate(&s, others)
		if wantErr == "" && err != nil {
			t.Errorf("%s: неожиданная ошибка: %v", name, err)
		}
		if wantErr != "" && (err == nil || !strings.Contains(err.Error(), wantErr)) {
			t.Errorf("%s: ждали ошибку с %q, получили %v", name, wantErr, err)
		}
	}
	check("ok", func(s *core.Site) { s.Domain = " A.Test " }, nil, "")
	check("бот без домена и порта", func(s *core.Site) { s.Domain, s.Port = "", 0 }, nil, "")
	// домен уходит в root-шелл (/etc/hosts) — никаких спецсимволов
	for _, d := range []string{"a.test'; rm -rf /", "a_b.test", "test", "-a.test", "a..test", "a.test\n127.0.0.1 x"} {
		check("домен "+d, func(s *core.Site) { s.Domain = d }, nil, "домен")
	}
	check("порт", func(s *core.Site) { s.Port = 70000 }, nil, "Порт")
	check("домен без порта", func(s *core.Site) { s.Port = 0 }, nil, "нужен порт")
	check("папка", func(s *core.Site) { s.Dir = "/no/such/dir" }, nil, "Папка")
	check("домен занят", func(*core.Site) {}, []*core.Site{{Domain: "a.test", Port: 1}}, "Домен уже занят")
	check("порт занят", func(*core.Site) {}, []*core.Site{{Domain: "b.test", Port: 8001}}, "Порт уже занят")
}
