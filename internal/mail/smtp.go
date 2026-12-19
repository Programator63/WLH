// SMTP-сервер: принимает письма от сайтов.
package mail

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/Programator63/WLH/internal/core"
)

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
		mailErr = fmt.Sprintf(core.Tr("Порт %d занят другой программой — почта не принимается. Смените порт или закройте ту программу."), mailCfg.Port)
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
