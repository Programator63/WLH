// Среды: версии PHP, Node.js и СУБД. PHP, Node.js и PostgreSQL WLH скачивает сам в свою папку и от системы не зависит;
// MySQL и Redis готовыми сборками для macOS никто не выпускает — они ставятся через Homebrew, если он есть.
package runtimes

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/Programator63/WLH/internal/core"
)

var (
	BrewBin   string // пусто — Homebrew не найден
	formulaRe = regexp.MustCompile(`^(php|node|composer|postgresql|mysql|redis)(@[0-9.]+)?$`)
	Formulae  []string // что можно поставить; заполняется в фоне
	BrewBusy  string   // среда, которая ставится сейчас
	BrewLog   []string

	// Свои среды. Это запасной список: полный — все версии, что есть у издателей, — подгружает refreshOwn, когда открывают «Среды».
	Own = []string{"composer", "php@8.5", "php@8.4", "php@8.3", "php@8.2", "php@8.1", "node@26", "node@24", "node@22",
		"postgresql@19", "postgresql@18", "postgresql@17", "postgresql@16", "postgresql@15"}
	// откуда берутся сборки; в тестах подменяются
	phpIndex = "https://dl.static-php.dev/static-php-cli/bulk/"
	nodeDist = "https://nodejs.org/dist/"
	pgRepo   = "https://github.com/theseus-rs/postgresql-binaries/"
	composer = "https://getcomposer.org"
)

func FindBrew() {
	for _, p := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if _, err := os.Stat(p); err == nil {
			BrewBin = p
			// приложение, запущенное не из терминала, не видит Homebrew в PATH — добавляем сами
			os.Setenv("PATH", filepath.Dir(p)+":"+filepath.Join(filepath.Dir(filepath.Dir(p)), "sbin")+":"+os.Getenv("PATH"))
			return
		}
	}
}

func OwnDir(formula string) string { return filepath.Join(core.DataDir, "runtimes", formula) }

// OptDir — папка установленной среды: своя, а если её нет — из Homebrew (так продолжают работать среды, поставленные раньше).
func OptDir(formula string) string {
	if _, err := os.Stat(OwnDir(formula)); err == nil || BrewBin == "" {
		return OwnDir(formula)
	}
	return filepath.Join(filepath.Dir(filepath.Dir(BrewBin)), "opt", formula)
}

func Installed(formula string) bool {
	if !formulaRe.MatchString(formula) {
		return false
	}
	_, err := os.Stat(OptDir(formula))
	return err == nil
}

// RtVersion — точная версия установленной среды; пусто — не установлена.
func RtVersion(formula string) string {
	if b, err := os.ReadFile(filepath.Join(OwnDir(formula), "VERSION")); err == nil {
		return strings.TrimSpace(string(b))
	}
	if link, err := os.Readlink(OptDir(formula)); err == nil {
		return filepath.Base(link)
	}
	return ""
}

// FormulaKind: php, node или ключ из engines.
func FormulaKind(formula string) string {
	name, _, _ := strings.Cut(formula, "@")
	if name == "postgresql" {
		return "postgres"
	}
	return name
}

// LoadFormulae собирает список сред: свои, плюс то, что есть только в Homebrew или уже поставлено через него.
var loadMu sync.Mutex // списки собираются по очереди: Homebrew отвечает секунды, и поздний ответ не должен затереть свежий список

func LoadFormulae() {
	loadMu.Lock()
	defer loadMu.Unlock()
	core.Mu.Lock()
	list := slices.Clone(Own)
	Formulae = slices.Clone(Own) // свои среды видны сразу, Homebrew отвечает секунды
	core.Mu.Unlock()
	if BrewBin != "" {
		out, _ := exec.Command(BrewBin, "search", "/^(mysql|redis)(@[0-9.]+)?$/").Output()
		for _, f := range strings.Fields(string(out)) {
			if formulaRe.MatchString(f) {
				list = append(list, f)
			}
		}
		ents, _ := os.ReadDir(filepath.Join(filepath.Dir(filepath.Dir(BrewBin)), "opt"))
		for _, e := range ents {
			if formulaRe.MatchString(e.Name()) && !slices.Contains(list, e.Name()) {
				list = append(list, e.Name())
			}
		}
	}
	core.Mu.Lock()
	Formulae = list
	core.Mu.Unlock()
}
