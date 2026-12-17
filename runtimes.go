// Среды из Homebrew: версии PHP, Node.js и СУБД.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Среды (PHP, Node, СУБД) ставит Homebrew: у него есть версии и он сам следит за зависимостями.
// shortcut: без Homebrew установка недоступна, свои сборки не скачиваем; MongoDB нет в основном репозитории — её ставят вручную.
var (
	brewBin   string // пусто — Homebrew не найден
	formulaRe = regexp.MustCompile(`^(php|node|postgresql|mysql|redis)(@[0-9.]+)?$`)
	formulae  []string // что Homebrew умеет ставить; заполняется в фоне
	brewBusy  string   // формула, которая ставится сейчас
	brewLog   []string
)

func findBrew() {
	for _, p := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if _, err := os.Stat(p); err == nil {
			brewBin = p
			// приложение, запущенное не из терминала, не видит Homebrew в PATH — добавляем сами
			os.Setenv("PATH", filepath.Dir(p)+":"+filepath.Join(filepath.Dir(filepath.Dir(p)), "sbin")+":"+os.Getenv("PATH"))
			return
		}
	}
}

// optDir — папка установленной формулы; у версий с @ программы лежат только здесь, в PATH их нет.
func optDir(formula string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(brewBin)), "opt", formula)
}

func installed(formula string) bool {
	if brewBin == "" || !formulaRe.MatchString(formula) {
		return false
	}
	_, err := os.Stat(optDir(formula))
	return err == nil
}

// formulaKind: php, node или ключ из engines.
func formulaKind(formula string) string {
	name, _, _ := strings.Cut(formula, "@")
	if name == "postgresql" {
		return "postgres"
	}
	return name
}

func loadFormulae() {
	if brewBin == "" {
		return
	}
	out, _ := exec.Command(brewBin, "search", "/"+formulaRe.String()+"/").Output()
	var list []string
	for _, f := range strings.Fields(string(out)) {
		if formulaRe.MatchString(f) {
			list = append(list, f)
		}
	}
	if len(list) == 0 { // нет сети — показываем хотя бы уже установленное
		ents, _ := os.ReadDir(optDir(""))
		for _, e := range ents {
			if formulaRe.MatchString(e.Name()) {
				list = append(list, e.Name())
			}
		}
	}
	mu.Lock()
	if len(list) > 0 {
		formulae = list
	}
	mu.Unlock()
}
