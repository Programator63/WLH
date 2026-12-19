// Разбор письма для чтения: заголовки, текст, HTML, вложения.
package mail

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strconv"
	"strings"

	"github.com/Programator63/WLH/internal/core"
)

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

// parseMail разбирает письмо: заголовки, текст, HTML и вложения. Кривое письмо показывается как текст.
func parseMail(id string, raw []byte) *mailFull {
	m := &mailFull{}
	m.ID = id
	if ns, err := strconv.ParseInt(id, 36, 64); err == nil {
		m.Date = ns / 1e6
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		m.Subject, m.Text = core.Tr("(письмо не разобрано)"), string(raw)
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
		m.Subject = core.Tr("(без темы)")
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
			name = core.Tr("вложение")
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
