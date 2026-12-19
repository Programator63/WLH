// Настройки PHP: общие, проекта и сайта — в порядке, в котором они перекрывают друг друга.
package php

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/runtimes"
)

var iniRe = regexp.MustCompile(`^([A-Za-z0-9_.]+)\s*=\s*([^\n]*)$`)

// IniLines разбирает настройки PHP вида «memory_limit = 512M»; пустые строки и комментарии (; и #) пропускает.
func IniLines(text string) ([][2]string, error) {
	var out [][2]string
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || l[0] == ';' || l[0] == '#' {
			continue
		}
		m := iniRe.FindStringSubmatch(l)
		if m == nil {
			return nil, fmt.Errorf(core.Tr("Настройка PHP записана неверно: «%s». Нужен вид memory_limit = 512M"), l)
		}
		out = append(out, [2]string{m[1], strings.TrimSpace(m[2])})
	}
	return out, nil
}

// ValidatePHP проверяет настройки сайта, который отдаёт встроенный сервер.
func ValidatePHP(s *core.Site) error {
	s.Command, s.Port = "", 0 // запуск собирает WLH, порт не нужен: PHP-FPM слушает сокет
	s.DocRoot = strings.Trim(strings.TrimSpace(s.DocRoot), "/")
	if s.Domain == "" {
		return errors.New(core.Tr("Сайту на встроенном сервере нужен домен"))
	}
	if runtimes.FormulaKind(s.Runtime) != "php" || fpmBin(s.Runtime) == "" {
		return errors.New(core.Tr("Выберите версию PHP. Если список пуст, поставьте PHP в настройках, на вкладке «Среды»"))
	}
	if strings.ContainsAny(s.DocRoot, "\"\n") || (s.DocRoot != "" && !filepath.IsLocal(s.DocRoot)) {
		return errors.New(core.Tr("Папка сайта указана неверно: ") + s.DocRoot)
	}
	if root := filepath.Join(s.Dir, s.DocRoot); !core.IsDir(root) {
		return errors.New(core.Tr("Папка не найдена: ") + root)
	}
	_, err := IniLines(s.PHPIni)
	return err
}

// Общие настройки PHP — файл php.ini в папке данных, те же строки «ключ = значение». Действуют на все сайты;
// настройка сайта с тем же ключом сильнее.
func GlobalINI() string {
	b, _ := os.ReadFile(filepath.Join(core.DataDir, "php.ini"))
	return string(b)
}

// phpSettings — общие настройки, настройки проекта и сайта вместе: у каждого ключа одно значение, сильнее то, что ближе к сайту.
func phpSettings(s *core.Site) [][2]string {
	global, _ := IniLines(GlobalINI())
	proj, _ := IniLines(core.ProjOf(s).PHPIni)
	own, _ := IniLines(s.PHPIni)
	var out [][2]string
	for _, kv := range append(append(global, proj...), own...) {
		if i := slices.IndexFunc(out, func(o [2]string) bool { return o[0] == kv[0] }); i >= 0 {
			out[i] = kv
		} else {
			out = append(out, kv)
		}
	}
	return out
}

// ScanDir пишет настройки PHP сайта, запущенного своей командой (php -S, artisan serve), в отдельную папку
// и возвращает значение для PHP_INI_SCAN_DIR. Двоеточие впереди оставляет штатную папку настроек PHP.
func ScanDir(s *core.Site) string {
	ini := phpSettings(s)
	if len(ini) == 0 {
		return ""
	}
	dir := filepath.Join(core.DataDir, "php", s.ID, "conf.d")
	var b strings.Builder
	for _, kv := range ini {
		fmt.Fprintf(&b, "%s = %s\n", kv[0], kv[1])
	}
	if os.MkdirAll(dir, 0o700) != nil || os.WriteFile(filepath.Join(dir, "wlh.ini"), []byte(b.String()), 0o600) != nil {
		return ""
	}
	return ":" + dir
}
