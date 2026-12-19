package sites

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDepsNeeded(t *testing.T) {
	dir := t.TempDir()
	if got := DepsNeeded(dir); got != "" {
		t.Errorf("пустая папка: %q", got)
	}
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"devDependencies":{"vite":"^7"}}`), 0o644)
	os.WriteFile(filepath.Join(dir, "composer.json"), nil, 0o644)
	os.Mkdir(filepath.Join(dir, "vendor"), 0o755) // пустая vendor — зависимостей всё ещё нет
	if got := DepsNeeded(dir); got != "composer" {
		t.Errorf("нет autoload.php: %q", got)
	}
	os.WriteFile(filepath.Join(dir, "vendor", "autoload.php"), nil, 0o644)
	if got := DepsNeeded(dir); got != "npm" {
		t.Errorf("нет node_modules: %q", got)
	}
	os.Mkdir(filepath.Join(dir, "node_modules"), 0o755)
	if got := DepsNeeded(dir); got != "" {
		t.Errorf("всё на месте: %q", got)
	}
}
