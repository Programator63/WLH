// API программы: установка сред, обновление, сертификат и выбор папки.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func systemRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/install", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Formula string }
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in)
		mu.Lock()
		defer mu.Unlock()
		if !slices.Contains(formulae, in.Formula) { // только из списка Homebrew: имя уходит в команду
			fail(w, http.StatusBadRequest, errors.New(tr("Такой среды нет в списке")))
			return
		}
		if brewBusy != "" {
			fail(w, http.StatusConflict, errors.New(tr("Дождитесь конца установки ")+brewBusy))
			return
		}
		brewBusy, brewLog = in.Formula, []string{"$ brew install " + in.Formula}
		go func() {
			cmd := exec.Command(brewBin, "install", in.Formula)
			cmd.Env = append(os.Environ(), "HOMEBREW_NO_ENV_HINTS=1", "HOMEBREW_NO_COLOR=1", "HOMEBREW_NO_INSTALL_CLEANUP=1")
			pr, pw, _ := os.Pipe()
			cmd.Stdout, cmd.Stderr = pw, pw
			err := cmd.Start()
			pw.Close()
			if err == nil {
				sc := bufio.NewScanner(pr)
				for sc.Scan() {
					mu.Lock()
					if brewLog = append(brewLog, sc.Text()); len(brewLog) > 200 {
						brewLog = brewLog[len(brewLog)-200:]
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
			mu.Unlock()
		}()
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

}
