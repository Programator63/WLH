// Загрузка сред в папку WLH: поиск сборки, проверка контрольной суммы, распаковка.
package runtimes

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
	"time"

	"github.com/Programator63/WLH/internal/core"
)

func InstallLog(format string, a ...any) {
	core.Mu.Lock()
	if BrewLog = append(BrewLog, fmt.Sprintf(format, a...)); len(BrewLog) > 200 {
		BrewLog = BrewLog[len(BrewLog)-200:]
	}
	core.Mu.Unlock()
}

var dl = &http.Client{Timeout: 20 * time.Minute}

func Fetch(url string) ([]byte, error) {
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
		b, err := Fetch(phpIndex + "?format=json")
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
		b, err := Fetch(nodeDist + "index.json")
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
		sums, err := Fetch(nodeDist + "v" + version + "/SHASUMS256.txt")
		if err != nil {
			return "", nil, err
		}
		list = []archive{{url: nodeDist + "v" + version + "/" + file, sum: sumFor(string(sums), file), strip: 1}}
	case "composer":
		b, err := Fetch(composer + "/versions")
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
		sum, err := Fetch(url + ".sha256sum")
		if err != nil {
			return "", nil, err
		}
		list = []archive{{url: url, sum: strings.Fields(string(sum) + " -")[0], raw: "composer.phar"}}
	case "postgresql":
		b, err := Fetch(pgRepo + "releases.atom")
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
		sums, err := Fetch(url + ".sha256")
		if err != nil {
			return "", nil, err
		}
		list = []archive{{url: url, sum: sumFor(string(sums), file), strip: 1}}
	}
	if version == "" {
		return "", nil, fmt.Errorf(core.Tr("Для этого компьютера нет готовой сборки %s"), formula)
	}
	for _, a := range list {
		if a.sum == "" && name != "php" { // у сборок PHP сумм нет, остальным она обязательна
			return "", nil, fmt.Errorf(core.Tr("Не найдена контрольная сумма для %s"), filepath.Base(a.url))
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

// InstallOwn скачивает среду в папку WLH. Распаковка идёт во временную папку рядом: недокачанная среда установленной не считается.
func InstallOwn(formula string) error {
	version, list, err := resolve(formula)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(core.DataDir, "runtimes"), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Join(core.DataDir, "runtimes"), ".tmp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for i, a := range list {
		file := filepath.Join(tmp, "a"+strconv.Itoa(i)+".tar.gz")
		InstallLog(core.Tr("Скачиваю %s"), a.url)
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
			return fmt.Errorf(core.Tr("Не удалось распаковать: %s"), strings.TrimSpace(string(out)))
		}
	}
	os.WriteFile(filepath.Join(tmp, "out", "VERSION"), []byte(version+"\n"), 0o644)
	os.RemoveAll(OwnDir(formula))
	return os.Rename(filepath.Join(tmp, "out"), OwnDir(formula))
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
				InstallLog(core.Tr("  %d МБ из %d"), got>>20, max(resp.ContentLength, got)>>20)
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
			return errors.New(core.Tr("Файл слишком большой"))
		}
	}
	if sum := hex.EncodeToString(h.Sum(nil)); a.sum != "" && sum != a.sum {
		return fmt.Errorf(core.Tr("Контрольная сумма %s не совпала — файл повреждён или подменён"), filepath.Base(a.url))
	}
	return f.Close()
}

var OwnFresh bool // полный список версий уже запрошен в этом запуске

// RefreshOwn спрашивает у издателей, какие версии у них есть для этого компьютера, и дополняет список своих сред.
// В сеть ходит только по просьбе интерфейса — когда открывают «Среды». Что не ответило, остаётся как было.
func RefreshOwn() {
	arm := runtime.GOARCH == "arm64"
	pick := func(a, b string) string {
		if arm {
			return a
		}
		return b
	}
	var found []string
	if b, err := Fetch(phpIndex + "?format=json"); err == nil {
		re := regexp.MustCompile(`"php-(\d+\.\d+)\.\d+-fpm-macos-` + pick("aarch64", "x86_64") + `\.tar\.gz"`)
		for _, m := range re.FindAllSubmatch(b, -1) {
			found = append(found, "php@"+string(m[1]))
		}
	}
	if b, err := Fetch(nodeDist + "index.json"); err == nil {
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
	if b, err := Fetch(pgRepo + "releases.atom"); err == nil {
		for _, m := range regexp.MustCompile(`<title>(\d+)\.[0-9.]+</title>`).FindAllSubmatch(b, -1) {
			found = append(found, "postgresql@"+string(m[1]))
		}
	}
	core.Mu.Lock()
	for _, f := range found {
		if formulaRe.MatchString(f) && !slices.Contains(Own, f) {
			Own = append(Own, f)
		}
	}
	core.Mu.Unlock()
	LoadFormulae()
}
