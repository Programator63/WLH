// HTTP API раздела «Почта».
package mail

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/smtp"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Programator63/WLH/internal/core"
)

func Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/mail", func(w http.ResponseWriter, _ *http.Request) {
		mailMu.Lock()
		list := make([]mailItem, len(mailList))
		for i, it := range mailList {
			list[i] = *it
		}
		mailMu.Unlock()
		core.Reply(w, http.StatusOK, list)
	})
	// open читает письмо с диска; ok=false — ответ уже отправлен
	open := func(w http.ResponseWriter, r *http.Request) (*mailFull, []byte, bool) {
		id := r.PathValue("id")
		raw, err := os.ReadFile(mailFile(id))
		if !mailIDRe.MatchString(id) || err != nil {
			core.Fail(w, http.StatusNotFound, errors.New(core.Tr("Письмо не найдено")))
			return nil, nil, false
		}
		return parseMail(id, raw), raw, true
	}
	// письмо — чужое содержимое: без скриптов и без доступа к API программы
	guard := func(w http.ResponseWriter) {
		w.Header().Set("Content-Security-Policy", "sandbox allow-popups allow-popups-to-escape-sandbox; default-src 'none'; img-src * data:; style-src * 'unsafe-inline'; font-src * data:")
		w.Header().Set("X-Content-Type-Options", "nosniff")
	}
	mux.HandleFunc("GET /api/mail/{id}", func(w http.ResponseWriter, r *http.Request) {
		m, _, ok := open(w, r)
		if !ok {
			return
		}
		os.WriteFile(mailSeen(m.ID), nil, 0o600)
		mailMu.Lock()
		for _, it := range mailList {
			if it.ID == m.ID {
				it.Seen = true
			}
		}
		mailMu.Unlock()
		m.Seen = true
		if m.Parts == nil {
			m.Parts = []mailPart{}
		}
		core.Reply(w, http.StatusOK, m)
	})
	mux.HandleFunc("GET /api/mail/{id}/html", func(w http.ResponseWriter, r *http.Request) {
		m, _, ok := open(w, r)
		if !ok {
			return
		}
		html := m.html
		for i, p := range m.Parts { // картинки, вложенные в письмо
			if p.cid != "" {
				html = strings.ReplaceAll(html, "cid:"+p.cid, "/api/mail/"+m.ID+"/part/"+strconv.Itoa(i))
			}
		}
		guard(w)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<base target="_blank">`+html)
	})
	mux.HandleFunc("GET /api/mail/{id}/raw", func(w http.ResponseWriter, r *http.Request) {
		if _, raw, ok := open(w, r); ok {
			guard(w)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write(raw)
		}
	})
	mux.HandleFunc("GET /api/mail/{id}/part/{n}", func(w http.ResponseWriter, r *http.Request) {
		m, _, ok := open(w, r)
		if !ok {
			return
		}
		n, err := strconv.Atoi(r.PathValue("n"))
		if err != nil || n < 0 || n >= len(m.Parts) {
			core.Fail(w, http.StatusNotFound, errors.New(core.Tr("Письмо не найдено")))
			return
		}
		p := m.Parts[n]
		guard(w)
		if strings.HasPrefix(p.Type, "image/") && p.Type != "image/svg+xml" {
			w.Header().Set("Content-Type", p.Type)
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": p.Name}))
		}
		w.Write(p.data)
	})
	mux.HandleFunc("DELETE /api/mail/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		mailMu.Lock()
		mailList = slices.DeleteFunc(mailList, func(it *mailItem) bool {
			if id != "all" && it.ID != id {
				return false
			}
			os.Remove(mailFile(it.ID))
			os.Remove(mailSeen(it.ID))
			return true
		})
		mailMu.Unlock()
		core.Reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/mail/settings", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Port       int
			Off        bool
			User, Pass string
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Некорректные данные")))
			return
		}
		if in.Port < 1024 || in.Port > 65535 || in.Port == core.UIPort || in.Port == core.HTTPPort || in.Port == core.HTTPSPort {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Порт почты — от 1024 до 65535 и не тот, что занят самой WLH")))
			return
		}
		if (in.User == "") != (in.Pass == "") || strings.ContainsAny(in.User+in.Pass, " \t\r\n\x00") {
			core.Fail(w, http.StatusBadRequest, errors.New(core.Tr("Логин и пароль почты задаются вместе и без пробелов; оставьте оба пустыми, чтобы подходил любой")))
			return
		}
		mailMu.Lock()
		mailCfg.Port, mailCfg.Off, mailCfg.User, mailCfg.Pass = in.Port, in.Off, in.User, in.Pass
		b, _ := json.Marshal(mailCfg)
		os.WriteFile(filepath.Join(core.DataDir, "mail.json"), b, 0o600)
		startMail()
		mailMu.Unlock()
		core.Reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/mail/test", func(w http.ResponseWriter, _ *http.Request) {
		mailMu.Lock()
		port, on := mailCfg.Port, mailLn != nil
		var auth smtp.Auth
		if mailCfg.User != "" {
			auth = smtp.PlainAuth("", mailCfg.User, mailCfg.Pass, "127.0.0.1")
		}
		mailMu.Unlock()
		if !on {
			core.Fail(w, http.StatusConflict, errors.New(core.Tr("Почта не принимается: включите её или смените порт")))
			return
		}
		subj, hello, body := core.Tr("Тестовое письмо WLH"), core.Tr("Почта работает"), core.Tr("Это письмо WLH отправила сама себе. Так же сюда попадёт всё, что отправят ваши сайты.")
		msg := "From: WLH <wlh@localhost>\r\nTo: you@localhost\r\nSubject: " + mime.QEncoding.Encode("utf-8", subj) +
			"\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=wlh\r\n\r\n" +
			"--wlh\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + hello + "\r\n\r\n" + body + "\r\n" +
			"--wlh\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" +
			`<div style="font:16px/1.5 -apple-system,sans-serif;max-width:480px;margin:40px auto;padding:0 20px;color:#111"><p style="font:11px monospace;letter-spacing:.12em;color:#E8202A">● WLH</p><h1 style="font-weight:500">` +
			hello + `</h1><p style="color:#555">` + body + "</p></div>\r\n--wlh--\r\n"
		if err := smtp.SendMail("127.0.0.1:"+strconv.Itoa(port), auth, "wlh@localhost", []string{"you@localhost"}, []byte(msg)); err != nil {
			core.Fail(w, http.StatusBadGateway, err)
			return
		}
		core.Reply(w, http.StatusOK, struct{}{})
	})
}

// State — сводка для общего состояния: по ней интерфейс понимает, что список пора перечитать.
func State() map[string]any {
	mailMu.Lock()
	defer mailMu.Unlock()
	unread, last := 0, ""
	for _, it := range mailList {
		if !it.Seen {
			unread++
		}
	}
	if len(mailList) > 0 {
		last = mailList[0].ID
	}
	return map[string]any{"user": mailCfg.User, "pass": mailCfg.Pass, "port": mailCfg.Port, "on": !mailCfg.Off, "error": mailErr, "total": len(mailList), "unread": unread, "last": last}
}
