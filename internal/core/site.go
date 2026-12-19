// Сайты, боты и базы: описание, проверка настроек, хранение и цвета проектов.
package core

import (
	"encoding/json"
	"log"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var Sites []*Site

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

var DomainRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

func SaveSites() {
	b, _ := json.MarshalIndent(Sites, "", "  ")
	if err := os.WriteFile(filepath.Join(DataDir, "sites.json"), b, 0o600); err != nil {
		log.Println("не удалось сохранить sites.json:", err)
	}
}

func SiteByID(id string) *Site {
	for _, s := range Sites {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// SiteByHost: точное совпадение домена или поддомен (api.site.test -> site.test).
func SiteByHost(host string) *Site {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(host)
	var sub *Site
	for _, s := range Sites {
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
