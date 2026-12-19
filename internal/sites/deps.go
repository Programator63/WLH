// Зависимости проекта: composer install и npm install запускает сам WLH, своими PHP и Node.js; вывод идёт в логи сайта.
package sites

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/runtimes"
)

var DepsBusy = map[string]bool{} // сайты, у которых зависимости ставятся сейчас

// DepsNeeded: чем ставить недостающие зависимости проекта — "composer", "npm" или "" (всё на месте).
func DepsNeeded(dir string) string {
	if core.Exists(filepath.Join(dir, "composer.json")) && !core.Exists(filepath.Join(dir, "vendor", "autoload.php")) {
		return "composer"
	}
	if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil && !core.IsDir(filepath.Join(dir, "node_modules")) {
		var pkg struct{ Dependencies, DevDependencies map[string]any }
		if json.Unmarshal(b, &pkg); len(pkg.Dependencies)+len(pkg.DevDependencies) > 0 { // без зависимостей npm папку не создаёт
			return "npm"
		}
	}
	return ""
}

// toolDir ищет папку с программой name: в среде сайта, затем в любой установленной среде вида kind. Пусто — искать в PATH.
func toolDir(s *core.Site, kind, name string) string {
	for _, f := range append([]string{s.Runtime}, runtimes.Formulae...) {
		if runtimes.FormulaKind(f) == kind && runtimes.Installed(f) && core.Exists(filepath.Join(runtimes.OptDir(f), "bin", name)) {
			return filepath.Join(runtimes.OptDir(f), "bin")
		}
	}
	return ""
}

// composerPhar — свой Composer программы; при первом обращении ставится сам, как остальные среды.
func composerPhar() (string, error) {
	path := filepath.Join(runtimes.OwnDir("composer"), "composer.phar")
	if core.Exists(path) {
		return path, nil
	}
	return path, runtimes.InstallOwn("composer")
}

// InstallDeps запускает установку зависимостей сайта в фоне. Вызывается под mu.
func InstallDeps(s *core.Site) error {
	tool := DepsNeeded(s.Dir)
	if s.Kind != "" || tool == "" {
		return errors.New(core.Tr("Зависимости уже установлены"))
	}
	if DepsBusy[s.ID] {
		return errors.New(core.Tr("Зависимости уже ставятся — смотрите логи"))
	}
	kind, bin := "php", "php"
	if tool == "npm" {
		kind, bin = "node", "npm"
	}
	dir := toolDir(s, kind, bin)
	if _, err := exec.LookPath(bin); dir == "" && err != nil {
		return fmt.Errorf(core.Tr("Не найдена программа %s — поставьте её в настройках, на вкладке «Среды»"), bin)
	}
	p := core.Procs[s.ID]
	if p == nil {
		p = &core.Proc{}
		core.Procs[s.ID] = p
	}
	DepsBusy[s.ID] = true
	id, siteDir, name := s.ID, s.Dir, s.Name
	go func() {
		err := runDeps(p, tool, dir, bin, siteDir)
		core.Mu.Lock()
		last := ""                                                   // чем кончился вывод: «exit status 2» ничего не объясняет, а последняя строка Composer или npm — обычно да
		for i := len(p.Log) - 1; i >= 0 && i >= len(p.Log)-40; i-- { // строка, похожая на причину, полезнее самой последней («Read <ссылка>…»)
			if last == "" {
				last = p.Log[i]
			}
			if FailRe.MatchString(p.Log[i]) {
				last = strings.TrimSpace(p.Log[i])
				break
			}
		}
		if err != nil {
			p.Add(core.Tr("— установка не удалась: ") + err.Error())
		} else {
			p.Add(core.Tr("— готово"))
		}
		core.NoticeDone(core.Tr("Сайт")+" · "+name, core.Tr("Зависимости установлены"), core.Tr("Зависимости не установились"), last, id, err)
		delete(DepsBusy, id)
		core.Mu.Unlock()
	}()
	return nil
}

var FailRe = regexp.MustCompile(`(?i)error|could not|cannot|failed|not found|ERR!`)

func runDeps(p *core.Proc, tool, dir, bin, siteDir string) error {
	args := []string{"install", "--no-audit", "--no-fund"}
	if tool == "composer" {
		phar, err := composerPhar()
		if err != nil {
			return err
		}
		args = []string{phar, "install", "--no-interaction", "--no-progress", "--no-ansi"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	path := os.Getenv("PATH")
	if dir != "" {
		bin, path = filepath.Join(dir, bin), dir+":"+path
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = siteDir
	// свои кэш и настройки Composer — в папке WLH, отдельно от системного ~/.composer
	cmd.Env = append(os.Environ(), "PATH="+path, "COMPOSER_HOME="+filepath.Join(core.DataDir, "composer"))
	cmd.Stdout, cmd.Stderr = core.LogWriter{P: p}, core.LogWriter{P: p}
	core.Mu.Lock()
	p.Add("$ " + tool + " install")
	core.Mu.Unlock()
	return cmd.Run()
}
