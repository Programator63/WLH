// Среды: версии PHP, Node.js и СУБД. PHP, Node.js и PostgreSQL WLH скачивает сам в свою папку и от системы не зависит;
// MySQL и Redis готовыми сборками для macOS никто не выпускает — они ставятся через Homebrew, если он есть.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	brewBin   string // пусто — Homebrew не найден
	formulaRe = regexp.MustCompile(`^(php|node|composer|postgresql|mysql|redis)(@[0-9.]+)?$`)
	formulae  []string // что можно поставить; заполняется в фоне
	brewBusy  string   // среда, которая ставится сейчас
	brewLog   []string

	// Свои среды. Это запасной список: полный — все версии, что есть у издателей, — подгружает refreshOwn, когда открывают «Среды».
	own = []string{"composer", "php@8.5", "php@8.4", "php@8.3", "php@8.2", "php@8.1", "node@26", "node@24", "node@22",
		"postgresql@19", "postgresql@18", "postgresql@17", "postgresql@16", "postgresql@15"}
	// откуда берутся сборки; в тестах подменяются
	phpIndex = "https://dl.static-php.dev/static-php-cli/bulk/"
	nodeDist = "https://nodejs.org/dist/"
	pgRepo   = "https://github.com/theseus-rs/postgresql-binaries/"
	composer = "https://getcomposer.org"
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

func ownDir(formula string) string { return filepath.Join(dataDir, "runtimes", formula) }

// optDir — папка установленной среды: своя, а если её нет — из Homebrew (так продолжают работать среды, поставленные раньше).
func optDir(formula string) string {
	if _, err := os.Stat(ownDir(formula)); err == nil || brewBin == "" {
		return ownDir(formula)
	}
	return filepath.Join(filepath.Dir(filepath.Dir(brewBin)), "opt", formula)
}

func installed(formula string) bool {
	if !formulaRe.MatchString(formula) {
		return false
	}
	_, err := os.Stat(optDir(formula))
	return err == nil
}

// rtVersion — точная версия установленной среды; пусто — не установлена.
func rtVersion(formula string) string {
	if b, err := os.ReadFile(filepath.Join(ownDir(formula), "VERSION")); err == nil {
		return strings.TrimSpace(string(b))
	}
	if link, err := os.Readlink(optDir(formula)); err == nil {
		return filepath.Base(link)
	}
	return ""
}

// formulaKind: php, node или ключ из engines.
func formulaKind(formula string) string {
	name, _, _ := strings.Cut(formula, "@")
	if name == "postgresql" {
		return "postgres"
	}
	return name
}

// loadFormulae собирает список сред: свои, плюс то, что есть только в Homebrew или уже поставлено через него.
var loadMu sync.Mutex // списки собираются по очереди: Homebrew отвечает секунды, и поздний ответ не должен затереть свежий список

func loadFormulae() {
	loadMu.Lock()
	defer loadMu.Unlock()
	mu.Lock()
	list := slices.Clone(own)
	formulae = slices.Clone(own) // свои среды видны сразу, Homebrew отвечает секунды
	mu.Unlock()
	if brewBin != "" {
		out, _ := exec.Command(brewBin, "search", "/^(mysql|redis)(@[0-9.]+)?$/").Output()
		for _, f := range strings.Fields(string(out)) {
			if formulaRe.MatchString(f) {
				list = append(list, f)
			}
		}
		ents, _ := os.ReadDir(filepath.Join(filepath.Dir(filepath.Dir(brewBin)), "opt"))
		for _, e := range ents {
			if formulaRe.MatchString(e.Name()) && !slices.Contains(list, e.Name()) {
				list = append(list, e.Name())
			}
		}
	}
	mu.Lock()
	formulae = list
	mu.Unlock()
}

func installLog(format string, a ...any) {
	mu.Lock()
	if brewLog = append(brewLog, fmt.Sprintf(format, a...)); len(brewLog) > 200 {
		brewLog = brewLog[len(brewLog)-200:]
	}
	mu.Unlock()
}

var dl = &http.Client{Timeout: 20 * time.Minute}

func fetch(url string) ([]byte, error) {
	resp, err := dl.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// archive — что скачать: адрес, ожидаемая сумма SHA-256 (пусто — источник её не публикует), сколько верхних папок отбросить и куда распаковать.
type archive struct {
	url, sum string
	strip    int
	into     string
	raw      string // не архив: сохранить файл под этим именем как есть
}

// resolve выясняет точную версию среды и адреса её сборок для этого компьютера.
func resolve(formula string) (version string, list []archive, err error) {
	name, major, _ := strings.Cut(formula, "@")
	arm := runtime.GOARCH == "arm64"
	pick := func(a, b string) string {
		if arm {
			return a
		}
		return b
	}
	switch name {
	case "php":
		b, err := fetch(phpIndex + "?format=json")
		if err != nil {
			return "", nil, err
		}
		var files []struct{ Name string }
		if err := json.Unmarshal(b, &files); err != nil {
			return "", nil, err
		}
		arch, best := pick("aarch64", "x86_64"), -1
		re := regexp.MustCompile(`^php-` + regexp.QuoteMeta(major) + `\.(\d+)-fpm-macos-` + arch + `\.tar\.gz$`)
		for _, f := range files {
			if m := re.FindStringSubmatch(f.Name); m != nil {
				if n, _ := strconv.Atoi(m[1]); n > best {
					best = n
				}
			}
		}
		if best < 0 {
			break
		}
		version = major + "." + strconv.Itoa(best)
		for _, kind := range []string{"cli", "fpm"} {
			list = append(list, archive{url: phpIndex + "php-" + version + "-" + kind + "-macos-" + arch + ".tar.gz", into: "bin"})
		}
	case "node":
		b, err := fetch(nodeDist + "index.json")
		if err != nil {
			return "", nil, err
		}
		var vs []struct{ Version string }
		if err := json.Unmarshal(b, &vs); err != nil {
			return "", nil, err
		}
		i := slices.IndexFunc(vs, func(v struct{ Version string }) bool { return strings.HasPrefix(v.Version, "v"+major+".") })
		if i < 0 {
			break
		}
		version = vs[i].Version[1:]
		file := "node-v" + version + "-darwin-" + pick("arm64", "x64") + ".tar.gz"
		sums, err := fetch(nodeDist + "v" + version + "/SHASUMS256.txt")
		if err != nil {
			return "", nil, err
		}
		list = []archive{{url: nodeDist + "v" + version + "/" + file, sum: sumFor(string(sums), file), strip: 1}}
	case "composer":
		b, err := fetch(composer + "/versions")
		if err != nil {
			return "", nil, err
		}
		var vs struct {
			Stable []struct{ Path, Version string }
		}
		if err := json.Unmarshal(b, &vs); err != nil || len(vs.Stable) == 0 {
			break
		}
		version = vs.Stable[0].Version
		url := composer + vs.Stable[0].Path
		sum, err := fetch(url + ".sha256sum")
		if err != nil {
			return "", nil, err
		}
		list = []archive{{url: url, sum: strings.Fields(string(sum) + " -")[0], raw: "composer.phar"}}
	case "postgresql":
		b, err := fetch(pgRepo + "releases.atom")
		if err != nil {
			return "", nil, err
		}
		m := regexp.MustCompile(`<title>(` + regexp.QuoteMeta(major) + `\.[0-9.]+)</title>`).FindSubmatch(b)
		if m == nil {
			break
		}
		version = string(m[1])
		file := "postgresql-" + version + "-" + pick("aarch64", "x86_64") + "-apple-darwin.tar.gz"
		url := pgRepo + "releases/download/" + version + "/" + file
		sums, err := fetch(url + ".sha256")
		if err != nil {
			return "", nil, err
		}
		list = []archive{{url: url, sum: sumFor(string(sums), file), strip: 1}}
	}
	if version == "" {
		return "", nil, fmt.Errorf(tr("Для этого компьютера нет готовой сборки %s"), formula)
	}
	for _, a := range list {
		if a.sum == "" && name != "php" { // у сборок PHP сумм нет, остальным она обязательна
			return "", nil, fmt.Errorf(tr("Не найдена контрольная сумма для %s"), filepath.Base(a.url))
		}
	}
	return version, list, nil
}

// sumFor находит в списке вида «сумма  файл» сумму нужного файла.
func sumFor(sums, file string) string {
	for _, l := range strings.Split(sums, "\n") {
		if f := strings.Fields(l); len(f) == 2 && strings.TrimPrefix(f[1], "*") == file {
			return f[0]
		}
	}
	return ""
}

// installOwn скачивает среду в папку WLH. Распаковка идёт во временную папку рядом: недокачанная среда установленной не считается.
func installOwn(formula string) error {
	version, list, err := resolve(formula)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "runtimes"), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Join(dataDir, "runtimes"), ".tmp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for i, a := range list {
		file := filepath.Join(tmp, "a"+strconv.Itoa(i)+".tar.gz")
		installLog(tr("Скачиваю %s"), a.url)
		if err := download(a, file); err != nil {
			return err
		}
		dir := filepath.Join(tmp, "out", a.into)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if a.raw != "" {
			if err := os.Rename(file, filepath.Join(dir, a.raw)); err != nil {
				return err
			}
			continue
		}
		if out, err := exec.Command("/usr/bin/tar", "-xzf", file, "-C", dir, "--strip-components", strconv.Itoa(a.strip)).CombinedOutput(); err != nil {
			return fmt.Errorf(tr("Не удалось распаковать: %s"), strings.TrimSpace(string(out)))
		}
	}
	os.WriteFile(filepath.Join(tmp, "out", "VERSION"), []byte(version+"\n"), 0o644)
	os.RemoveAll(ownDir(formula))
	return os.Rename(filepath.Join(tmp, "out"), ownDir(formula))
}

func download(a archive, file string) error {
	resp, err := dl.Get(a.url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", a.url, resp.Status)
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer f.Close()
	h, buf, got, next := sha256.New(), make([]byte, 256<<10), int64(0), int64(0)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			f.Write(buf[:n])
			h.Write(buf[:n])
			if got += int64(n); got >= next {
				installLog(tr("  %d МБ из %d"), got>>20, max(resp.ContentLength, got)>>20)
				next = got + 16<<20
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if got > 1<<30 {
			return errors.New(tr("Файл слишком большой"))
		}
	}
	if sum := hex.EncodeToString(h.Sum(nil)); a.sum != "" && sum != a.sum {
		return fmt.Errorf(tr("Контрольная сумма %s не совпала — файл повреждён или подменён"), filepath.Base(a.url))
	}
	return f.Close()
}

var ownFresh bool // полный список версий уже запрошен в этом запуске

// refreshOwn спрашивает у издателей, какие версии у них есть для этого компьютера, и дополняет список своих сред.
// В сеть ходит только по просьбе интерфейса — когда открывают «Среды». Что не ответило, остаётся как было.
func refreshOwn() {
	arm := runtime.GOARCH == "arm64"
	pick := func(a, b string) string {
		if arm {
			return a
		}
		return b
	}
	var found []string
	if b, err := fetch(phpIndex + "?format=json"); err == nil {
		re := regexp.MustCompile(`"php-(\d+\.\d+)\.\d+-fpm-macos-` + pick("aarch64", "x86_64") + `\.tar\.gz"`)
		for _, m := range re.FindAllSubmatch(b, -1) {
			found = append(found, "php@"+string(m[1]))
		}
	}
	if b, err := fetch(nodeDist + "index.json"); err == nil {
		var vs []struct {
			Version string
			Files   []string
		}
		json.Unmarshal(b, &vs)
		for _, v := range vs {
			major, _, _ := strings.Cut(strings.TrimPrefix(v.Version, "v"), ".")
			if n, _ := strconv.Atoi(major); n >= 18 && !strings.Contains(v.Version, "-") && slices.Contains(v.Files, pick("osx-arm64-tar", "osx-x64-tar")) { // старше 18 — без сборок под Apple Silicon или давно без поддержки
				found = append(found, "node@"+major)
			}
		}
	}
	if b, err := fetch(pgRepo + "releases.atom"); err == nil {
		for _, m := range regexp.MustCompile(`<title>(\d+)\.[0-9.]+</title>`).FindAllSubmatch(b, -1) {
			found = append(found, "postgresql@"+string(m[1]))
		}
	}
	mu.Lock()
	for _, f := range found {
		if formulaRe.MatchString(f) && !slices.Contains(own, f) {
			own = append(own, f)
		}
	}
	mu.Unlock()
	loadFormulae()
}
