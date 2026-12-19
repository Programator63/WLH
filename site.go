// Сайты, боты и базы: описание, проверка настроек, хранение и цвета проектов.
package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Site struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Project string `json:"project"` // проекты — просто группы сайтов по имени
	Dir     string `json:"dir"`
	Command string `json:"command"`
	Domain  string `json:"domain"` // пусто — без домена (бот, воркер)
	Port    int    `json:"port"`   // 0 — без порта
	Enabled bool   `json:"enabled"`
	Runtime string `json:"runtime"` // среда из списка (php@8.3, node@22, postgresql@17); пусто — что найдётся в PATH
	Kind    string `json:"kind"`    // пусто — сайт или своя команда; иначе ключ из engines (база данных)
	// Server "php" — сайт отдаёт встроенный сервер WLH через PHP-FPM: команда и порт не нужны, настройки — в полях ниже.
	Server  string `json:"server"`
	DocRoot string `json:"docroot"` // папка внутри Dir, которую видно снаружи (public); пусто — сам Dir
	Front   bool   `json:"front"`   // адреса, которым не нашлось файла, отправлять на index.php (Laravel, Symfony, WordPress)
	Listing bool   `json:"listing"` // показывать список файлов в папке без index
	PHPIni  string `json:"phpini"`  // настройки PHP строками «ключ = значение»
	Env     string `json:"env"`     // переменные окружения процесса строками «ИМЯ=значение»
	// Password — пароль главного пользователя базы (postgres, root; у Redis — общий). Пусто — вход без пароля.
	// Хранится открыто в sites.json (права 600): это локальная база для разработки, пароль нужен интерфейсу для примеров подключения.
	Password string `json:"password"`
}

var domainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// validate чистит поля сайта и проверяет их; others — остальные сайты.
func validate(s *Site, others []*Site) error {
	s.Name = strings.TrimSpace(s.Name)
	s.Dir = strings.TrimSpace(s.Dir)
	s.Command = strings.TrimSpace(s.Command)
	s.Domain = strings.ToLower(strings.TrimSpace(s.Domain))
	if s.Project = strings.TrimSpace(s.Project); s.Project == "" {
		s.Project = tr("Общий")
	}
	if s.Name == "" {
		return errors.New(tr("Укажите название"))
	}
	if s.Runtime != "" && !installed(s.Runtime) {
		return fmt.Errorf(tr("%s не установлен — поставьте его в настройках, на вкладке «Среды»"), s.Runtime)
	}
	if s.Server != "" && (s.Server != "php" || s.Kind != "") {
		return errors.New(tr("Некорректные данные"))
	}
	if s.Command == "" && s.Server == "" {
		return errors.New(tr("Укажите команду запуска"))
	}
	if st, err := os.Stat(s.Dir); !filepath.IsAbs(s.Dir) || err != nil || !st.IsDir() {
		return errors.New(tr("Папка не найдена: ") + s.Dir)
	}
	if s.Server == "php" {
		if err := validatePHP(s); err != nil {
			return err
		}
	}
	if _, err := iniLines(s.PHPIni); err != nil {
		return err
	}
	if _, err := envLines(s.Env); err != nil {
		return err
	}
	if s.Port < 0 || s.Port > 65535 {
		return errors.New(tr("Порт должен быть числом 1–65535"))
	}
	// порт сайта внутренний: наружу сайт отдаёт прокси. Порты до 1024 macOS без прав администратора не даёт.
	if s.Port != 0 && (s.Port < 1024 || s.Port == uiPort || s.Port == httpPort || s.Port == httpsPort) {
		return fmt.Errorf(tr("Порт %d занять нельзя — выберите другой от 1024, например 8001. По домену сайт всё равно открывается без порта: его отдаёт WLH"), s.Port)
	}
	if s.Domain != "" {
		if !domainRe.MatchString(s.Domain) || len(s.Domain) > 253 {
			return errors.New(tr("Некорректный домен"))
		}
		if s.Port == 0 && s.Server == "" {
			return errors.New(tr("Для домена нужен порт, на котором слушает сайт"))
		}
	}
	for _, o := range others {
		if s.Domain != "" && o.Domain == s.Domain {
			return errors.New(tr("Домен уже занят другим сайтом"))
		}
		if s.Port != 0 && o.Port == s.Port {
			return errors.New(tr("Порт уже занят другим сайтом"))
		}
	}
	return nil
}

// Цвет проекта: при первом появлении случайный из палитры, дальше — какой выберет пользователь. Хранится в colors.json.
var (
	colors   = map[string]string{}
	projConf = map[string]projSet{} // общее для сайтов проекта, хранится в projects.json
	logos    = map[string]string{}  // свой логотип проекта: маленькая картинка строкой data:, хранится в logos.json
	logoRe   = regexp.MustCompile(`^data:image/(png|jpeg|webp);base64,[A-Za-z0-9+/=]+$`)
	palette  = []string{"#FF7A1A", "#FFD21F", "#3DDC84", "#2EC5FF", "#7C6CFF", "#FF4FA3", "#00D5B0", "#B6F23C"}
	colorRe  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// pickColor выбирает случайный цвет палитры, по возможности ещё не занятый другим проектом.
func pickColor() string {
	used := map[string]bool{}
	for _, c := range colors {
		used[c] = true
	}
	free := []string{}
	for _, c := range palette {
		if !used[c] {
			free = append(free, c)
		}
	}
	if len(free) == 0 {
		free = palette
	}
	b := []byte{0}
	rand.Read(b)
	return free[int(b[0])%len(free)]
}

// projSet — то, что проект даёт каждому своему сайту и базе.
type projSet struct {
	Env    string `json:"env"`    // переменные окружения строками KEY=VALUE
	PHPIni string `json:"phpini"` // настройки PHP строками «ключ = значение»
}

// projOf — настройки проекта, в котором лежит сайт. Вызывается под mu.
func projOf(s *Site) projSet {
	if s.Project == "" {
		return projConf[tr("Общий")]
	}
	return projConf[s.Project]
}

func saveColors() {
	if b, err := json.MarshalIndent(projConf, "", "  "); err == nil {
		os.WriteFile(filepath.Join(dataDir, "projects.json"), b, 0o600)
	}
	if b, err := json.Marshal(logos); err == nil {
		os.WriteFile(filepath.Join(dataDir, "logos.json"), b, 0o600)
	}
	b, _ := json.MarshalIndent(colors, "", "  ")
	if err := os.WriteFile(filepath.Join(dataDir, "colors.json"), b, 0o600); err != nil {
		log.Println("не удалось сохранить colors.json:", err)
	}
}

func saveSites() {
	b, _ := json.MarshalIndent(sites, "", "  ")
	if err := os.WriteFile(filepath.Join(dataDir, "sites.json"), b, 0o600); err != nil {
		log.Println("не удалось сохранить sites.json:", err)
	}
}

func siteByID(id string) *Site {
	for _, s := range sites {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// siteByHost: точное совпадение домена или поддомен (api.site.test -> site.test).
func siteByHost(host string) *Site {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(host)
	var sub *Site
	for _, s := range sites {
		if s.Domain == "" {
			continue
		}
		if s.Domain == host {
			return s
		}
		if strings.HasSuffix(host, "."+s.Domain) {
			sub = s
		}
	}
	return sub
}
