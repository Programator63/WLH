// API программы: установка сред, обновление, сертификат и выбор папки.
package api

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/macos"
	"github.com/Programator63/WLH/internal/php"
	"github.com/Programator63/WLH/internal/runtimes"
	"github.com/Programator63/WLH/internal/sites"
	"github.com/Programator63/WLH/internal/update"
)

func systemRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/php-ini", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Content string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Некорректные данные")))
			return
		}
		if _, err := php.IniLines(in.Content); err != nil {
			core.Fail(w, http.StatusBadRequest, err)
			return
		}
		if err := os.WriteFile(filepath.Join(core.DataDir, "php.ini"), []byte(in.Content), 0o600); err != nil {
			core.Fail(w, http.StatusInternalServerError, err)
			return
		}
		core.Reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/runtimes-refresh", func(w http.ResponseWriter, _ *http.Request) {
		core.Mu.Lock()
		first := !runtimes.OwnFresh
		runtimes.OwnFresh = true
		core.Mu.Unlock()
		if first {
			go runtimes.RefreshOwn()
		}
		core.Reply(w, http.StatusOK, struct{}{})
	})
	// расширение PHP (redis, xdebug…) ставит pecl той версии PHP, для которой его просят; есть он у PHP из Homebrew
	// какие расширения подключены у версии PHP: спрашиваем у неё самой
	mux.HandleFunc("GET /api/load", func(w http.ResponseWriter, r *http.Request) { core.Reply(w, http.StatusOK, macos.SysLoad()) })
	mux.HandleFunc("GET /api/php-ext", func(w http.ResponseWriter, r *http.Request) {
		f := r.URL.Query().Get("formula")
		core.Mu.Lock()
		ok, bin := slices.Contains(runtimes.Formulae, f) && runtimes.FormulaKind(f) == "php", filepath.Join(runtimes.OptDir(f), "bin", "php")
		core.Mu.Unlock()
		exts := []string{}
		if out, err := exec.Command(bin, "-m").Output(); ok && err == nil {
			for _, l := range strings.Split(string(out), "\n") {
				if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "[") && !slices.Contains(exts, l) {
					exts = append(exts, l)
				}
			}
		}
		slices.SortFunc(exts, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
		// что можно доставить: каталог PECL без уже подключённого. Не ответил — список пуст, имя вводят вручную.
		peclOnce.Do(func() {
			if b, err := runtimes.Fetch("https://pecl.php.net/rest/p/packages.xml"); err == nil {
				for _, m := range regexp.MustCompile(`<p>([A-Za-z][A-Za-z0-9_]{1,30})</p>`).FindAllSubmatch(b, -1) {
					peclAll = append(peclAll, strings.ToLower(string(m[1])))
				}
			}
		})
		avail := []string{}
		for _, name := range peclAll {
			if !slices.ContainsFunc(exts, func(e string) bool { return strings.EqualFold(e, name) }) {
				avail = append(avail, name)
			}
		}
		core.Reply(w, http.StatusOK, map[string]any{"exts": exts, "available": avail})
	})
	mux.HandleFunc("POST /api/php-ext", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Formula, Ext string }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
		core.Mu.Lock()
		defer core.Mu.Unlock()
		pecl := filepath.Join(runtimes.OptDir(in.Formula), "bin", "pecl")
		if !slices.Contains(runtimes.Formulae, in.Formula) || runtimes.FormulaKind(in.Formula) != "php" || !core.Exists(pecl) || !extRe.MatchString(in.Ext) { // имя уходит в команду
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Укажите версию PHP из Homebrew и название расширения латиницей, например redis")))
			return
		}
		if runtimes.BrewBusy != "" {
			core.Fail(w, http.StatusConflict, errors.New(core.Tr("Дождитесь конца установки ")+runtimes.BrewBusy))
			return
		}
		runtimes.BrewBusy, runtimes.BrewLog = in.Ext, []string{"$ pecl install " + in.Ext}
		cmd := exec.Command(pecl, "install", in.Ext)
		cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(pecl)+":"+filepath.Dir(runtimes.BrewBin)+":"+os.Getenv("PATH"))
		cmd.Stdin = strings.NewReader(strings.Repeat("\n", 30)) // на вопросы сборки — ответы по умолчанию
		go streamInstall(cmd, in.Formula+" · "+in.Ext, core.Tr("Расширение установлено"), core.Tr("Расширение не установилось"))
		core.Reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/install", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Formula string }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
		core.Mu.Lock()
		defer core.Mu.Unlock()
		if !slices.Contains(runtimes.Formulae, in.Formula) { // только из списка: имя уходит в команду и в адрес загрузки
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Такой среды нет в списке")))
			return
		}
		if runtimes.BrewBusy != "" {
			core.Fail(w, http.StatusConflict, errors.New(core.Tr("Дождитесь конца установки ")+runtimes.BrewBusy))
			return
		}
		if slices.Contains(runtimes.Own, in.Formula) { // своя сборка, без Homebrew
			runtimes.BrewBusy, runtimes.BrewLog = in.Formula, []string{}
			go func() {
				err := runtimes.InstallOwn(in.Formula)
				if err != nil {
					runtimes.InstallLog("%s", core.Tr("— установка не удалась: ")+err.Error())
				} else {
					runtimes.InstallLog("%s", core.Tr("— готово"))
				}
				core.Mu.Lock()
				runtimes.BrewBusy = ""
				core.NoticeDone(core.Tr("Среда")+" · "+in.Formula, core.Tr("Среда установлена"), core.Tr("Среда не установилась"), "", "", err)
				core.Mu.Unlock()
			}()
			core.Reply(w, http.StatusOK, struct{}{})
			return
		}
		runtimes.BrewBusy, runtimes.BrewLog = in.Formula, []string{"$ brew install " + in.Formula}
		cmd := exec.Command(runtimes.BrewBin, "install", in.Formula)
		cmd.Env = append(os.Environ(), "HOMEBREW_NO_ENV_HINTS=1", "HOMEBREW_NO_COLOR=1", "HOMEBREW_NO_INSTALL_CLEANUP=1")
		go streamInstall(cmd, core.Tr("Среда")+" · "+in.Formula, core.Tr("Среда установлена"), core.Tr("Среда не установилась"))
		core.Reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/check-update", func(w http.ResponseWriter, _ *http.Request) {
		if err := update.Check(); err != nil {
			core.Fail(w, http.StatusBadGateway, err)
			return
		}
		core.Reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, _ *http.Request) {
		core.Mu.Lock()
		url, busy := update.LatestAt, update.Updating
		update.Updating = url != "" && !busy
		core.Mu.Unlock()
		if url == "" || busy {
			core.Fail(w, http.StatusConflict, errors.New(core.Tr("Обновления нет или оно уже ставится")))
			return
		}
		err := update.Install(url, core.StopAll)
		if err != nil {
			core.Mu.Lock()
			update.Updating = false
			core.Mu.Unlock()
			core.Fail(w, http.StatusBadGateway, err)
			return
		}
		core.Reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/trust", func(w http.ResponseWriter, _ *http.Request) {
		home, _ := os.UserHomeDir()
		// доверие только для текущего пользователя; macOS сам спросит пароль
		if _, err := core.Run("security", "add-trusted-cert", "-r", "trustRoot", "-k", filepath.Join(home, "Library/Keychains/login.keychain-db"), filepath.Join(core.DataDir, "ca.crt")); err != nil {
			core.Fail(w, http.StatusBadRequest, err)
			return
		}
		core.Reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/pick-folder", func(w http.ResponseWriter, _ *http.Request) {
		dir, err := core.Run("osascript", "-e", "POSIX path of (choose folder)")
		if err != nil {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Папка не выбрана")))
			return
		}
		core.Reply(w, http.StatusOK, map[string]string{"dir": strings.TrimSuffix(dir, "/")})
	})
	// картинку для логотипа выбирает системное окно: поле выбора файла в окне программы его не открывает
	mux.HandleFunc("POST /api/pick-image", func(w http.ResponseWriter, _ *http.Request) {
		path, err := core.Run("osascript", "-e", `POSIX path of (choose file of type {"public.png", "public.jpeg", "org.webmproject.webp"})`)
		if err != nil {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Файл не выбран")))
			return
		}
		b, err := os.ReadFile(strings.TrimSpace(path))
		if err != nil || len(b) > 20<<20 {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Не получилось прочитать картинку. Подойдёт PNG, JPEG или WebP.")))
			return
		}
		core.Reply(w, http.StatusOK, map[string]string{"url": "data:" + http.DetectContentType(b) + ";base64," + base64.StdEncoding.EncodeToString(b)})
	})

}

var (
	peclOnce sync.Once
	peclAll  []string
)

var extRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,30}$`)

// streamInstall выполняет установку внешней программой: вывод построчно идёт в журнал установки, в конце — уведомление.
func streamInstall(cmd *exec.Cmd, src, okTitle, badTitle string) {
	pr, pw, _ := os.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	err := cmd.Start()
	pw.Close()
	last := ""
	if err == nil {
		sc := bufio.NewScanner(pr)
		for sc.Scan() {
			core.Mu.Lock()
			if runtimes.BrewLog = append(runtimes.BrewLog, sc.Text()); len(runtimes.BrewLog) > 200 {
				runtimes.BrewLog = runtimes.BrewLog[len(runtimes.BrewLog)-200:]
			}
			if sites.FailRe.MatchString(sc.Text()) {
				last = strings.TrimSpace(sc.Text())
			}
			core.Mu.Unlock()
		}
		err = cmd.Wait()
	}
	pr.Close()
	core.Mu.Lock()
	if err != nil {
		runtimes.BrewLog = append(runtimes.BrewLog, core.Tr("— установка не удалась: ")+err.Error())
	} else {
		runtimes.BrewLog = append(runtimes.BrewLog, core.Tr("— готово"))
	}
	runtimes.BrewBusy = ""
	core.NoticeDone(src, okTitle, badTitle, last, "", err)
	core.Mu.Unlock()
}
