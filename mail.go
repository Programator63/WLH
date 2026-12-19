// Почта для разработки: SMTP-сервер, который принимает любое письмо от сайтов и никуда его не отправляет.
// Письма лежат файлами .eml в <data>/mail и читаются в разделе «Почта».
package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	mailMax  = 25 << 20 // больше почтовые сервисы обычно и не принимают
	mailKeep = 300      // старые письма удаляются сами
)

type mailItem struct {
	ID      string `json:"id"`
	From    string `json:"from"`
	To      string `json:"to"`
	Subject string `json:"subject"`
	Snippet string `json:"snippet"`
	Date    int64  `json:"date"` // когда принято, мс
	Seen    bool   `json:"seen"`
	Atts    int    `json:"atts"`
}

type mailPart struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int    `json:"size"`
	cid  string
	data []byte
}

type mailFull struct {
	mailItem
	Cc      string     `json:"cc"`
	ReplyTo string     `json:"replyTo"`
	Text    string     `json:"text"`
	HasHTML bool       `json:"hasHtml"`
	Parts   []mailPart `json:"parts"`
	html    string
}

var (
	mailMu  sync.Mutex // защищает всё ниже
	mailCfg = struct {
		Port       int
		Off        bool
		User, Pass string // пусто — подходит любой логин
	}{Port: 1025}
	mailList []*mailItem // новые сверху
	mailLn   net.Listener
	mailErr  string
)

var mailIDRe = regexp.MustCompile(`^[a-z0-9]{6,16}$`)

func mailDir() string           { return filepath.Join(dataDir, "mail") }
func mailFile(id string) string { return filepath.Join(mailDir(), id+".eml") }
func mailSeen(id string) string { return filepath.Join(mailDir(), id+".seen") }

// loadMail читает настройки и письма с диска и запускает приём.
func loadMail() {
	if b, err := os.ReadFile(filepath.Join(dataDir, "mail.json")); err == nil {
		json.Unmarshal(b, &mailCfg)
	}
	os.MkdirAll(mailDir(), 0o700)
	files, _ := filepath.Glob(filepath.Join(mailDir(), "*.eml"))
	slices.Sort(files)
	mailMu.Lock()
	for _, f := range files {
		id := strings.TrimSuffix(filepath.Base(f), ".eml")
		raw, err := os.ReadFile(f)
		if err != nil || !mailIDRe.MatchString(id) {
			continue
		}
		it := parseMail(id, raw).mailItem
		it.Seen = exists(mailSeen(id))
		mailList = append([]*mailItem{&it}, mailList...)
	}
	startMail()
	mailMu.Unlock()
}

// startMail (пере)запускает приём на порту из настроек. Вызывается под mailMu.
func startMail() {
	if mailLn != nil {
		mailLn.Close()
		mailLn = nil
	}
	mailErr = ""
	if mailCfg.Off {
		return
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(mailCfg.Port))
	if err != nil {
		mailErr = fmt.Sprintf(tr("Порт %d занят другой программой — почта не принимается. Смените порт или закройте ту программу."), mailCfg.Port)
		return
	}
	mailLn = ln
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serveSMTP(c)
		}
	}()
}

// serveSMTP ведёт один сеанс: принимает любого отправителя, получателя и любой логин.
func serveSMTP(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Minute))
	r := bufio.NewReader(c)
	say := func(s string) { io.WriteString(c, s+"\r\n") }
	mailMu.Lock()
	user, pass := mailCfg.User, mailCfg.Pass
	mailMu.Unlock()
	authed := false
	say("220 WLH ESMTP")
	var rcpt []string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		up := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(up, "EHLO"):
			say("250-WLH\r\n250-SIZE " + strconv.Itoa(mailMax) + "\r\n250-8BITMIME\r\n250-SMTPUTF8\r\n250 AUTH PLAIN LOGIN")
		case strings.HasPrefix(up, "HELO"):
			say("250 WLH")
		case strings.HasPrefix(up, "AUTH"):
			f := strings.Fields(line)
			read := func(prompt string) string {
				say("334 " + prompt)
				l, _ := r.ReadString('\n')
				return strings.TrimSpace(l)
			}
			b64 := func(s string) string { d, _ := base64.StdEncoding.DecodeString(s); return string(d) }
			var u, p string
			switch {
			case len(f) > 1 && strings.EqualFold(f[1], "LOGIN"):
				if len(f) > 2 {
					u = b64(f[2])
				} else {
					u = b64(read("VXNlcm5hbWU6")) // «Username:»
				}
				p = b64(read("UGFzc3dvcmQ6")) // «Password:»
			case len(f) > 1 && strings.EqualFold(f[1], "PLAIN"):
				in := ""
				if len(f) > 2 {
					in = f[2]
				} else {
					in = read("")
				}
				if parts := strings.Split(b64(in), "\x00"); len(parts) == 3 {
					u, p = parts[1], parts[2]
				}
			default:
				say("504 Unsupported mechanism")
				continue
			}
			if user != "" && (u != user || p != pass) {
				say("535 5.7.8 Authentication failed")
				continue
			}
			authed = true
			say("235 2.7.0 OK")
		case strings.HasPrefix(up, "MAIL FROM:") && user != "" && !authed:
			say("530 5.7.0 Authentication required")
		case strings.HasPrefix(up, "MAIL FROM:"):
			rcpt = nil
			say("250 OK")
		case strings.HasPrefix(up, "RCPT TO:"):
			if f := strings.Fields(line[8:]); len(f) > 0 {
				rcpt = append(rcpt, strings.Trim(f[0], "<>"))
			}
			say("250 OK")
		case up == "DATA":
			if len(rcpt) == 0 {
				say("503 RCPT first")
				continue
			}
			say("354 End data with <CR><LF>.<CR><LF>")
			raw, err := io.ReadAll(io.LimitReader(textproto.NewReader(r).DotReader(), mailMax+1))
			if err != nil {
				return
			}
			if len(raw) > mailMax {
				say("552 Message too large")
				return
			}
			// получатели из конверта: без них не видно тех, кто стоял в скрытой копии
			if err := storeMail(append([]byte("X-WLH-Rcpt: "+strings.Join(rcpt, ", ")+"\n"), raw...)); err != nil {
				say("451 " + err.Error())
				continue
			}
			rcpt = nil
			say("250 OK: queued")
		case up == "RSET":
			rcpt = nil
			say("250 OK")
		case up == "NOOP":
			say("250 OK")
		case up == "QUIT":
			say("221 Bye")
			return
		default:
			say("500 Unknown command")
		}
	}
}

// storeMail кладёт письмо на диск, в список и сообщает о нём.
func storeMail(raw []byte) error {
	id := strconv.FormatInt(time.Now().UnixNano(), 36)
	if err := os.WriteFile(mailFile(id), raw, 0o600); err != nil {
		return err
	}
	it := parseMail(id, raw).mailItem
	mailMu.Lock()
	mailList = append([]*mailItem{&it}, mailList...)
	for len(mailList) > mailKeep {
		old := mailList[len(mailList)-1].ID
		os.Remove(mailFile(old))
		os.Remove(mailSeen(old))
		mailList = mailList[:len(mailList)-1]
	}
	mailMu.Unlock()
	mu.Lock()
	notify("info", tr("Почта")+" · "+it.To, it.Subject, it.From, "mail:"+id)
	mu.Unlock()
	return nil
}

var (
	mailTagRe   = regexp.MustCompile(`(?is)<(style|script|head)\b.*?</(style|script|head)>|<[^>]*>`)
	mailSpaceRe = regexp.MustCompile(`\s+`)
)

// parseMail разбирает письмо: заголовки, текст, HTML и вложения. Кривое письмо показывается как текст.
func parseMail(id string, raw []byte) *mailFull {
	m := &mailFull{}
	m.ID = id
	if ns, err := strconv.ParseInt(id, 36, 64); err == nil {
		m.Date = ns / 1e6
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		m.Subject, m.Text = tr("(письмо не разобрано)"), string(raw)
		return m
	}
	dec := mime.WordDecoder{}
	hdr := func(k string) string {
		v := msg.Header.Get(k)
		if d, err := dec.DecodeHeader(v); err == nil {
			return d
		}
		return v
	}
	m.From, m.To, m.Cc, m.ReplyTo, m.Subject = hdr("From"), hdr("To"), hdr("Cc"), hdr("Reply-To"), hdr("Subject")
	if m.To == "" {
		m.To = hdr("X-WLH-Rcpt")
	}
	if m.Subject == "" {
		m.Subject = tr("(без темы)")
	}
	var walk func(h textproto.MIMEHeader, body io.Reader, depth int)
	walk = func(h textproto.MIMEHeader, body io.Reader, depth int) {
		mt, params, _ := mime.ParseMediaType(h.Get("Content-Type"))
		if mt == "" {
			mt = "text/plain"
		}
		if strings.HasPrefix(mt, "multipart/") && depth < 8 {
			mr := multipart.NewReader(body, params["boundary"])
			for {
				p, err := mr.NextRawPart()
				if err != nil {
					return
				}
				walk(p.Header, p, depth+1)
			}
		}
		switch strings.ToLower(strings.TrimSpace(h.Get("Content-Transfer-Encoding"))) {
		case "base64":
			body = base64.NewDecoder(base64.StdEncoding, body)
		case "quoted-printable":
			body = quotedprintable.NewReader(body)
		}
		data, _ := io.ReadAll(body)
		disp, dparams, _ := mime.ParseMediaType(h.Get("Content-Disposition"))
		name := dparams["filename"]
		if name == "" {
			name = params["name"]
		}
		if d, err := dec.DecodeHeader(name); err == nil {
			name = d
		}
		if disp != "attachment" && name == "" && strings.HasPrefix(mt, "text/") {
			// shortcut: из кодировок понимаем UTF-8 и Latin-1; понадобятся windows-1251 и другие — golang.org/x/text
			if cs := strings.ToLower(params["charset"]); cs == "iso-8859-1" || cs == "latin1" {
				r := make([]rune, len(data))
				for i, b := range data {
					r[i] = rune(b)
				}
				data = []byte(string(r))
			}
			if mt == "text/html" && m.html == "" {
				m.html, m.HasHTML = string(data), true
				return
			}
			if mt == "text/plain" && m.Text == "" {
				m.Text = string(data)
				return
			}
		}
		if name == "" {
			name = tr("вложение")
		}
		m.Parts = append(m.Parts, mailPart{Name: name, Type: mt, Size: len(data), cid: strings.Trim(h.Get("Content-ID"), "<>"), data: data})
	}
	walk(textproto.MIMEHeader(msg.Header), msg.Body, 0)
	m.Atts = len(m.Parts)
	snip := m.Text
	if snip == "" {
		snip = mailTagRe.ReplaceAllString(m.html, " ")
	}
	if r := []rune(strings.TrimSpace(mailSpaceRe.ReplaceAllString(snip, " "))); len(r) > 160 {
		m.Snippet = string(r[:160])
	} else {
		m.Snippet = string(r)
	}
	return m
}

func mailRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/mail", func(w http.ResponseWriter, _ *http.Request) {
		mailMu.Lock()
		list := make([]mailItem, len(mailList))
		for i, it := range mailList {
			list[i] = *it
		}
		mailMu.Unlock()
		reply(w, http.StatusOK, list)
	})
	// open читает письмо с диска; ok=false — ответ уже отправлен
	open := func(w http.ResponseWriter, r *http.Request) (*mailFull, []byte, bool) {
		id := r.PathValue("id")
		raw, err := os.ReadFile(mailFile(id))
		if !mailIDRe.MatchString(id) || err != nil {
			fail(w, http.StatusNotFound, errors.New(tr("Письмо не найдено")))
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
		reply(w, http.StatusOK, m)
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
			fail(w, http.StatusNotFound, errors.New(tr("Письмо не найдено")))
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
		reply(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/mail/settings", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Port       int
			Off        bool
			User, Pass string
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, errors.New(tr("Некорректные данные")))
			return
		}
		if in.Port < 1024 || in.Port > 65535 || in.Port == uiPort || in.Port == httpPort || in.Port == httpsPort {
			fail(w, http.StatusBadRequest, errors.New(tr("Порт почты — от 1024 до 65535 и не тот, что занят самой WLH")))
			return
		}
		if (in.User == "") != (in.Pass == "") || strings.ContainsAny(in.User+in.Pass, " \t\r\n\x00") {
			fail(w, http.StatusBadRequest, errors.New(tr("Логин и пароль почты задаются вместе и без пробелов; оставьте оба пустыми, чтобы подходил любой")))
			return
		}
		mailMu.Lock()
		mailCfg.Port, mailCfg.Off, mailCfg.User, mailCfg.Pass = in.Port, in.Off, in.User, in.Pass
		b, _ := json.Marshal(mailCfg)
		os.WriteFile(filepath.Join(dataDir, "mail.json"), b, 0o600)
		startMail()
		mailMu.Unlock()
		reply(w, http.StatusOK, struct{}{})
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
			fail(w, http.StatusConflict, errors.New(tr("Почта не принимается: включите её или смените порт")))
			return
		}
		subj, hello, body := tr("Тестовое письмо WLH"), tr("Почта работает"), tr("Это письмо WLH отправила сама себе. Так же сюда попадёт всё, что отправят ваши сайты.")
		msg := "From: WLH <wlh@localhost>\r\nTo: you@localhost\r\nSubject: " + mime.QEncoding.Encode("utf-8", subj) +
			"\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=wlh\r\n\r\n" +
			"--wlh\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + hello + "\r\n\r\n" + body + "\r\n" +
			"--wlh\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" +
			`<div style="font:16px/1.5 -apple-system,sans-serif;max-width:480px;margin:40px auto;padding:0 20px;color:#111"><p style="font:11px monospace;letter-spacing:.12em;color:#E8202A">● WLH</p><h1 style="font-weight:500">` +
			hello + `</h1><p style="color:#555">` + body + "</p></div>\r\n--wlh--\r\n"
		if err := smtp.SendMail("127.0.0.1:"+strconv.Itoa(port), auth, "wlh@localhost", []string{"you@localhost"}, []byte(msg)); err != nil {
			fail(w, http.StatusBadGateway, err)
			return
		}
		reply(w, http.StatusOK, struct{}{})
	})
}

// mailState — сводка для общего состояния: по ней интерфейс понимает, что список пора перечитать.
func mailState() map[string]any {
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
