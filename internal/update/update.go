// Обновление программы из релизов GitHub.
package update

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Programator63/WLH/internal/core"
)

// Обновления берутся из релизов GitHub. Это единственный запрос WLH в сеть: раз в 6 часов, без данных о пользователе.
const (
	repo        = "Programator63/WLH"
	latestURL   = "https://github.com/" + repo + "/releases/latest"
	assetPrefix = "https://github.com/" + repo + "/releases/download/" // обновление качается только отсюда
	assetName   = "WLH-macos.zip"
)

var Latest string // версия последнего релиза, если она новее текущей; под mu

var LatestAt string // адрес архива этого релиза; под mu

var Updating bool // под mu

// newer сообщает, что версия a новее b. Сборка без версии («dev») не обновляется.
func newer(a, b string) bool {
	pa, pb := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		var ex, ey error
		if i < len(pa) {
			x, ex = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, ey = strconv.Atoi(pb[i])
		}
		if ex != nil || ey != nil {
			return false
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func Check() error {
	// Спрашиваем не API (у него лимит 60 запросов в час на адрес), а страницу последнего релиза:
	// она перенаправляет на …/releases/tag/<версия>.
	c := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Head(latestURL)
	if err != nil {
		return errors.New(core.Tr("Не удалось связаться с GitHub — проверьте интернет"))
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		return fmt.Errorf(core.Tr("GitHub ответил: %s"), resp.Status)
	}
	_, tag, found := strings.Cut(resp.Header.Get("Location"), "/releases/tag/")
	core.Mu.Lock()
	defer core.Mu.Unlock()
	was := Latest
	Latest, LatestAt = "", ""
	defer func() {
		if Latest != "" && Latest != was {
			core.Notify("info", "WLH", fmt.Sprintf(core.Tr("Доступна версия %s"), Latest), "", "")
		}
	}()
	if found && newer(tag, core.Version) { // newer пропускает только версии из цифр и точек; без релизов тега в адресе нет
		Latest, LatestAt = strings.TrimPrefix(tag, "v"), assetPrefix+tag+"/"+assetName
	}
	return nil
}

// AppBundle возвращает путь к WLH.app, из которого запущена программа, или "" — если она запущена не из пакета.
func AppBundle() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return ""
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe))) // WLH.app/Contents/MacOS/wlh
	if !strings.HasSuffix(app, ".app") {
		return ""
	}
	return app
}

// Install ставит новую версию на место текущей и перезапускает программу.
func Install(url string, quit func()) error {
	app := AppBundle()
	if app == "" {
		return errors.New(core.Tr("Обновление само ставится только в WLH.app. Скачайте новую версию со страницы релизов: https://github.com/") + repo + "/releases")
	}
	if err := swapApp(app, url); err != nil {
		return err
	}
	// новая копия стартует, когда эта завершится и освободит порты
	if err := exec.Command("/bin/sh", "-c", `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; open "$2"`, "sh", strconv.Itoa(os.Getpid()), app).Start(); err != nil {
		return fmt.Errorf(core.Tr("Обновление установлено, но перезапустить WLH не удалось — откройте программу заново: %w"), err)
	}
	go func() { time.Sleep(700 * time.Millisecond); quit() }() // успеть ответить интерфейсу
	return nil
}

// swapApp скачивает архив релиза и кладёт программу из него на место app.
// Прежняя копия цела до успешной замены, так что сбой на любом шаге не оставит без программы.
func swapApp(app, url string) error {
	tmp, err := os.MkdirTemp(filepath.Dir(app), ".wlh-update-") // рядом с программой: переименование в пределах одного диска
	if err != nil {
		return fmt.Errorf(core.Tr("Нет прав на запись в папку программы (%s) — перенесите WLH.app в «Программы» или обновите вручную"), filepath.Dir(app))
	}
	defer os.RemoveAll(tmp)
	c := http.Client{Timeout: 5 * time.Minute}
	resp, err := c.Get(url)
	if err != nil {
		return errors.New(core.Tr("Не удалось скачать обновление — проверьте интернет"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf(core.Tr("Не удалось скачать обновление: %s"), resp.Status)
	}
	zip := filepath.Join(tmp, assetName)
	f, err := os.Create(zip)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(resp.Body, 200<<20))
	f.Close()
	if err != nil {
		return errors.New(core.Tr("Загрузка обновления оборвалась — попробуйте ещё раз"))
	}
	if out, err := exec.Command("ditto", "-x", "-k", zip, tmp).CombinedOutput(); err != nil {
		return fmt.Errorf(core.Tr("Архив обновления повреждён: %s"), strings.TrimSpace(string(out)))
	}
	fresh := filepath.Join(tmp, "WLH.app")
	if st, err := os.Stat(filepath.Join(fresh, "Contents", "MacOS", "wlh")); err != nil || st.Mode()&0o111 == 0 {
		return errors.New(core.Tr("В архиве обновления нет программы WLH"))
	}
	old := filepath.Join(tmp, "old.app")
	if err := os.Rename(app, old); err != nil {
		return fmt.Errorf(core.Tr("Не удалось заменить программу: %w"), err)
	}
	if err := os.Rename(fresh, app); err != nil {
		os.Rename(old, app) // вернуть прежнюю
		return fmt.Errorf(core.Tr("Не удалось заменить программу: %w"), err)
	}
	return nil
}
