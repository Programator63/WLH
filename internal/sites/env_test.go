package sites

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnv(t *testing.T) {
	dir := t.TempDir()
	if err := CreateEnv(dir); err == nil {
		t.Error("без примера .env создаваться не должен")
	}
	os.WriteFile(filepath.Join(dir, ".env.example"), []byte("APP_KEY=\n"), 0o644)
	if err := CreateEnv(dir); err != nil {
		t.Fatal(err)
	}
	if err := WriteEnv(dir, "APP_KEY=secret\n"); err != nil {
		t.Fatal(err)
	}
	if err := CreateEnv(dir); err == nil { // пример не должен затирать готовый .env
		t.Error("существующий .env не должен перезаписываться")
	}
	got, err := ReadEnv(dir)
	if err != nil || got["content"] != "APP_KEY=secret\n" || got["exists"] != true || got["example"] != ".env.example" {
		t.Errorf("readEnv: %v %v", got, err)
	}
	if st, _ := os.Stat(filepath.Join(dir, ".env")); st.Mode().Perm() != 0o600 {
		t.Errorf("права .env: %v", st.Mode().Perm())
	}
}
