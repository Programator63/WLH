// Зависимости проекта: composer install и npm install запускает сам WLH, своими PHP и Node.js; вывод идёт в логи сайта.
package main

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
)

var depsBusy = map[string]bool{} // сайты, у которых зависимости ставятся сейчас

// depsNeeded: чем ставить недостающие зависимости проекта — "composer", "npm" или "" (всё на месте).
func depsNeeded(dir string) string {
	if exists(filepath.Join(dir, "composer.json")) && !exists(filepath.Join(dir, "vendor", "autoload.php")) {
		return "composer"
	}
	if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil && !isDir(filepath.Join(dir, "node_modules")) {
		var pkg struct{ Dependencies, DevDependencies map[string]any }
		if json.Unmarshal(b, &pkg); len(pkg.Dependencies)+len(pkg.DevDependencies) > 0 { // без зависимостей npm папку не создаёт
			return "npm"
		}
	}
	return ""
}

// toolDir ищет папку с программой name: в среде сайта, затем в любой установленной среде вида kind. Пусто — искать в PATH.
func toolDir(s *Site, kind, name string) string {
	for _, f := range append([]string{s.Runtime}, formulae...) {
		if formulaKind(f) == kind && installed(f) && exists(filepath.Join(optDir(f), "bin", name)) {
			return filepath.Join(optDir(f), "bin")
		}
	}
	return ""
}

// composerPhar — свой Composer программы; при первом обращении ставится сам, как остальные среды.
func composerPhar() (string, error) {
	path := filepath.Join(ownDir("composer"), "composer.phar")
	if exists(path) {
		return path, nil
	}
	return path, installOwn("composer")
}

// installDeps запускает установку зависимостей сайта в фоне. Вызывается под mu.
func installDeps(s *Site) error {
	tool := depsNeeded(s.Dir)
	if s.Kind != "" || tool == "" {
		return errors.New(tr("Зависимости уже установлены"))
	}
	if depsBusy[s.ID] {
		return errors.New(tr("Зависимости уже ставятся — смотрите логи"))
	}
	kind, bin := "php", "php"
	if tool == "npm" {
		kind, bin = "node", "npm"
	}
	dir := toolDir(s, kind, bin)
	if _, err := exec.LookPath(bin); dir == "" && err != nil {
		return fmt.Errorf(tr("Не найдена программа %s — поставьте её в настройках, на вкладке «Среды»"), bin)
	}
	p := procs[s.ID]
	if p == nil {
		p = &proc{}
		procs[s.ID] = p
	}
	depsBusy[s.ID] = true
	id, siteDir, name := s.ID, s.Dir, s.Name
	go func() {
		err := runDeps(p, tool, dir, bin, siteDir)
		mu.Lock()
		last := ""                                                   // чем кончился вывод: «exit status 2» ничего не объясняет, а последняя строка Composer или npm — обычно да
		for i := len(p.log) - 1; i >= 0 && i >= len(p.log)-40; i-- { // строка, похожая на причину, полезнее самой последней («Read <ссылка>…»)
			if last == "" {
				last = p.log[i]
			}
			if failRe.MatchString(p.log[i]) {
				last = strings.TrimSpace(p.log[i])
				break
			}
		}
		if err != nil {
			p.add(tr("— установка не удалась: ") + err.Error())
		} else {
			p.add(tr("— готово"))
		}
		noticeDone(tr("Сайт")+" · "+name, tr("Зависимости установлены"), tr("Зависимости не установились"), last, id, err)
		delete(depsBusy, id)
		mu.Unlock()
	}()
	return nil
}

var failRe = regexp.MustCompile(`(?i)error|could not|cannot|failed|not found|ERR!`)

func runDeps(p *proc, tool, dir, bin, siteDir string) error {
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
	cmd.Env = append(os.Environ(), "PATH="+path, "COMPOSER_HOME="+filepath.Join(dataDir, "composer"))
	cmd.Stdout, cmd.Stderr = logWriter{p}, logWriter{p}
	mu.Lock()
	p.add("$ " + tool + " install")
	mu.Unlock()
	return cmd.Run()
}
