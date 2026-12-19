package db

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Programator63/WLH/internal/core"
)

func TestDBPassword(t *testing.T) {
	for _, bad := range []string{"a b", "a'b", `a"b`, "a;b", "a$b", "пароль", strings.Repeat("a", 65)} { // пароль уходит в SQL и в команду
		if err := SetDBPassword(&core.Site{Kind: "postgres", Port: 5432}, bad, true); err == nil || !strings.Contains(err.Error(), "допустимы") {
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
