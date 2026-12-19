// Почта для разработки: SMTP-сервер, который принимает любое письмо от сайтов и никуда его не отправляет.
// Письма лежат файлами .eml в <data>/mail и читаются в разделе «Почта».
package mail

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Programator63/WLH/internal/core"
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

func mailDir() string { return filepath.Join(core.DataDir, "mail") }

func mailFile(id string) string { return filepath.Join(mailDir(), id+".eml") }

func mailSeen(id string) string { return filepath.Join(mailDir(), id+".seen") }

// Load читает настройки и письма с диска и запускает приём.
func Load() {
	if b, err := os.ReadFile(filepath.Join(core.DataDir, "mail.json")); err == nil {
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
		it.Seen = core.Exists(mailSeen(id))
		mailList = append([]*mailItem{&it}, mailList...)
	}
	startMail()
	mailMu.Unlock()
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
	core.Mu.Lock()
	core.Notify("info", core.Tr("Почта")+" · "+it.To, it.Subject, it.From, "mail:"+id)
	core.Mu.Unlock()
	return nil
}

var (
	mailTagRe   = regexp.MustCompile(`(?is)<(style|script|head)\b.*?</(style|script|head)>|<[^>]*>`)
	mailSpaceRe = regexp.MustCompile(`\s+`)
)
