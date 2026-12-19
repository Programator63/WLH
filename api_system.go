// API программы: установка сред, обновление, сертификат и выбор папки.
package main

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
)

func systemRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/php-ini", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Content string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, errors.New(tr("Некорректные данные")))
			return
		}
		if _, err := iniLines(in.Content); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		if err := os.WriteFile(filepath.Join(dataDir, "php.ini"), []byte(in.Content), 0o600); err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/runtimes-refresh", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		first := !ownFresh
		ownFresh = true
		mu.Unlock()
		if first {
			go refreshOwn()
		}
		reply(w, http.StatusOK, struct{}{})
	})
	// расширение PHP (redis, xdebug…) ставит pecl той версии PHP, для которой его просят; есть он у PHP из Homebrew
	// какие расширения подключены у версии PHP: спрашиваем у неё самой
	mux.HandleFunc("GET /api/load", func(w http.ResponseWriter, r *http.Request) { reply(w, http.StatusOK, sysLoad()) })
	mux.HandleFunc("GET /api/php-ext", func(w http.ResponseWriter, r *http.Request) {
		f := r.URL.Query().Get("formula")
		mu.Lock()
		ok, bin := slices.Contains(formulae, f) && formulaKind(f) == "php", filepath.Join(optDir(f), "bin", "php")
		mu.Unlock()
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
			if b, err := fetch("https://pecl.php.net/rest/p/packages.xml"); err == nil {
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
		reply(w, http.StatusOK, map[string]any{"exts": exts, "available": avail})
	})
	mux.HandleFunc("POST /api/php-ext", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Formula, Ext string }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
		mu.Lock()
		defer mu.Unlock()
		pecl := filepath.Join(optDir(in.Formula), "bin", "pecl")
		if !slices.Contains(formulae, in.Formula) || formulaKind(in.Formula) != "php" || !exists(pecl) || !extRe.MatchString(in.Ext) { // имя уходит в команду
			fail(w, http.StatusBadRequest, errors.New(tr("Укажите версию PHP из Homebrew и название расширения латиницей, например redis")))
			return
		}
		if brewBusy != "" {
			fail(w, http.StatusConflict, errors.New(tr("Дождитесь конца установки ")+brewBusy))
			return
		}
		brewBusy, brewLog = in.Ext, []string{"$ pecl install " + in.Ext}
		cmd := exec.Command(pecl, "install", in.Ext)
		cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(pecl)+":"+filepath.Dir(brewBin)+":"+os.Getenv("PATH"))
		cmd.Stdin = strings.NewReader(strings.Repeat("\n", 30)) // на вопросы сборки — ответы по умолчанию
		go streamInstall(cmd, in.Formula+" · "+in.Ext, tr("Расширение установлено"), tr("Расширение не установилось"))
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/install", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Formula string }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
		mu.Lock()
		defer mu.Unlock()
		if !slices.Contains(formulae, in.Formula) { // только из списка: имя уходит в команду и в адрес загрузки
			fail(w, http.StatusBadRequest, errors.New(tr("Такой среды нет в списке")))
			return
		}
		if brewBusy != "" {
			fail(w, http.StatusConflict, errors.New(tr("Дождитесь конца установки ")+brewBusy))
			return
		}
		if slices.Contains(own, in.Formula) { // своя сборка, без Homebrew
			brewBusy, brewLog = in.Formula, []string{}
			go func() {
				err := installOwn(in.Formula)
				if err != nil {
					installLog("%s", tr("— установка не удалась: ")+err.Error())
				} else {
					installLog("%s", tr("— готово"))
				}
				mu.Lock()
				brewBusy = ""
				noticeDone(tr("Среда")+" · "+in.Formula, tr("Среда установлена"), tr("Среда не установилась"), "", "", err)
				mu.Unlock()
			}()
			reply(w, http.StatusOK, struct{}{})
			return
		}
		brewBusy, brewLog = in.Formula, []string{"$ brew install " + in.Formula}
		cmd := exec.Command(brewBin, "install", in.Formula)
		cmd.Env = append(os.Environ(), "HOMEBREW_NO_ENV_HINTS=1", "HOMEBREW_NO_COLOR=1", "HOMEBREW_NO_INSTALL_CLEANUP=1")
		go streamInstall(cmd, tr("Среда")+" · "+in.Formula, tr("Среда установлена"), tr("Среда не установилась"))
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/check-update", func(w http.ResponseWriter, _ *http.Request) {
		if err := checkUpdate(); err != nil {
			fail(w, http.StatusBadGateway, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		url, busy := latestAt, updating
		updating = url != "" && !busy
		mu.Unlock()
		if url == "" || busy {
			fail(w, http.StatusConflict, errors.New(tr("Обновления нет или оно уже ставится")))
			return
		}
		err := installUpdate(url, stopAll)
		if err != nil {
			mu.Lock()
			updating = false
			mu.Unlock()
			fail(w, http.StatusBadGateway, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/trust", func(w http.ResponseWriter, _ *http.Request) {
		home, _ := os.UserHomeDir()
		// доверие только для текущего пользователя; macOS сам спросит пароль
		if _, err := run("security", "add-trusted-cert", "-r", "trustRoot", "-k", filepath.Join(home, "Library/Keychains/login.keychain-db"), filepath.Join(dataDir, "ca.crt")); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/pick-folder", func(w http.ResponseWriter, _ *http.Request) {
		dir, err := run("osascript", "-e", "POSIX path of (choose folder)")
		if err != nil {
			fail(w, http.StatusBadRequest, errors.New(tr("Папка не выбрана")))
			return
		}
		reply(w, http.StatusOK, map[string]string{"dir": strings.TrimSuffix(dir, "/")})
	})
	// картинку для логотипа выбирает системное окно: поле выбора файла в окне программы его не открывает
	mux.HandleFunc("POST /api/pick-image", func(w http.ResponseWriter, _ *http.Request) {
		path, err := run("osascript", "-e", `POSIX path of (choose file of type {"public.png", "public.jpeg", "org.webmproject.webp"})`)
		if err != nil {
			fail(w, http.StatusBadRequest, errors.New(tr("Файл не выбран")))
			return
		}
		b, err := os.ReadFile(strings.TrimSpace(path))
		if err != nil || len(b) > 20<<20 {
			fail(w, http.StatusBadRequest, errors.New(tr("Не получилось прочитать картинку. Подойдёт PNG, JPEG или WebP.")))
			return
		}
		reply(w, http.StatusOK, map[string]string{"url": "data:" + http.DetectContentType(b) + ";base64," + base64.StdEncoding.EncodeToString(b)})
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
			mu.Lock()
			if brewLog = append(brewLog, sc.Text()); len(brewLog) > 200 {
				brewLog = brewLog[len(brewLog)-200:]
			}
			if failRe.MatchString(sc.Text()) {
				last = strings.TrimSpace(sc.Text())
			}
			mu.Unlock()
		}
		err = cmd.Wait()
	}
	pr.Close()
	mu.Lock()
	if err != nil {
		brewLog = append(brewLog, tr("— установка не удалась: ")+err.Error())
	} else {
		brewLog = append(brewLog, tr("— готово"))
	}
	brewBusy = ""
	noticeDone(src, okTitle, badTitle, last, "", err)
	mu.Unlock()
}
