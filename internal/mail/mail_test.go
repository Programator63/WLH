package mail

import (
	"net"
	"net/smtp"
	"os"
	"strings"
	"testing"

	"github.com/Programator63/WLH/internal/core"
)

// Письмо проходит весь путь: сеанс SMTP → файл → разбор темы, текста, HTML и вложения.
func TestMail(t *testing.T) {
	old := core.DataDir
	core.DataDir = t.TempDir()
	defer func() { core.DataDir, mailList = old, nil }()
	os.MkdirAll(mailDir(), 0o700)
	srv, cli := net.Pipe()
	go serveSMTP(srv)
	c, err := smtp.NewClient(cli, "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Mail("shop@localhost"); err != nil {
		t.Fatal(err)
	}
	c.Rcpt("ann@example.com")
	c.Rcpt("hidden@example.com")
	w, err := c.Data()
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte("From: Shop <shop@localhost>\r\nTo: ann@example.com\r\nSubject: =?utf-8?B?0JfQsNC60LDQtw==?= 42\r\n" +
		"Content-Type: multipart/mixed; boundary=m\r\n\r\n--m\r\nContent-Type: multipart/alternative; boundary=a\r\n\r\n" +
		"--a\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nplain body\r\n" +
		"--a\r\nContent-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n<b>=D0=9F=D1=80=D0=B8=D0=B2=D0=B5=D1=82</b><img src=3D\"cid:pic\">\r\n--a--\r\n" +
		"--m\r\nContent-Type: image/png\r\nContent-ID: <pic>\r\nContent-Disposition: inline; filename=\"a.png\"\r\nContent-Transfer-Encoding: base64\r\n\r\naGVsbG8=\r\n--m--\r\n"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	c.Quit()
	if len(mailList) != 1 {
		t.Fatalf("писем: %d", len(mailList))
	}
	raw, _ := os.ReadFile(mailFile(mailList[0].ID))
	m := parseMail(mailList[0].ID, raw)
	if m.Subject != "Заказ 42" || m.Text != "plain body" || m.html != `<b>Привет</b><img src="cid:pic">` || m.Snippet != "plain body" {
		t.Errorf("разбор: %q %q %q %q", m.Subject, m.Text, m.html, m.Snippet)
	}
	if len(m.Parts) != 1 || m.Parts[0].Name != "a.png" || string(m.Parts[0].data) != "hello" || m.Parts[0].cid != "pic" {
		t.Errorf("вложение: %+v", m.Parts)
	}
	if !strings.Contains(string(raw), "hidden@example.com") {
		t.Error("получатели конверта не сохранены")
	}

	// с заданным логином письмо без входа не принимается, с верным — принимается
	mailCfg.User, mailCfg.Pass = "dev", "secret"
	defer func() { mailCfg.User, mailCfg.Pass = "", "" }()
	srv, cli = net.Pipe()
	go serveSMTP(srv)
	c, _ = smtp.NewClient(cli, "localhost")
	if err := c.Mail("a@b"); err == nil {
		t.Error("письмо без входа принято")
	}
	if err := c.Auth(smtp.PlainAuth("", "dev", "wrong", "localhost")); err == nil {
		t.Error("неверный пароль принят")
	}
	c.Close()
}
