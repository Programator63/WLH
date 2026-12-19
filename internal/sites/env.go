// Файл .env сайта: чтение, запись и создание из примера.
package sites

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Programator63/WLH/internal/core"
)

var envExamples = []string{".env.example", ".env.dist", ".env.sample"}

// envExample возвращает имя файла-примера в папке сайта или "".
func envExample(dir string) string {
	for _, n := range envExamples {
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil && st.Mode().IsRegular() {
			return n
		}
	}
	return ""
}

func ReadEnv(dir string) (map[string]any, error) {
	out := map[string]any{"exists": false, "content": "", "example": envExample(dir)}
	b, err := os.ReadFile(filepath.Join(dir, ".env"))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf(core.Tr("Не удалось прочитать .env: %w"), err)
	}
	out["exists"], out["content"] = true, string(b)
	return out, nil
}

// WriteEnv пишет через временный файл: оборванная запись не оставит сайт с половиной настроек.
func WriteEnv(dir, content string) error {
	path, mode := filepath.Join(dir, ".env"), os.FileMode(0o600) // в .env лежат пароли — новый файл виден только владельцу
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	tmp := path + ".wlh-tmp"
	if err := os.WriteFile(tmp, []byte(content), mode); err != nil {
		return fmt.Errorf(core.Tr("Не удалось сохранить .env: %w"), err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf(core.Tr("Не удалось сохранить .env: %w"), err)
	}
	return nil
}

// CreateEnv копирует пример в .env и никогда не затирает существующий файл.
func CreateEnv(dir string) error {
	ex := envExample(dir)
	if ex == "" {
		return errors.New(core.Tr("В папке сайта нет .env.example"))
	}
	b, err := os.ReadFile(filepath.Join(dir, ex))
	if err != nil {
		return fmt.Errorf(core.Tr("Не удалось прочитать %s: %w"), ex, err)
	}
	f, err := os.OpenFile(filepath.Join(dir, ".env"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return errors.New(core.Tr("Файл .env уже есть"))
	}
	if err != nil {
		return fmt.Errorf(core.Tr("Не удалось создать .env: %w"), err)
	}
	defer f.Close()
	_, err = f.Write(b)
	return err
}
