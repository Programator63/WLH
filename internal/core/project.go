// Проекты: цвет, логотип и общее окружение, которое получает каждый сайт проекта.
package core

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var envRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// EnvLines разбирает переменные окружения сайта: «ИМЯ=значение» по одной на строку, пустые строки и # пропускаются.
func EnvLines(text string) ([]string, error) {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !envRe.MatchString(line) {
			return nil, errors.New(Tr("Переменная окружения записана неверно: ") + line)
		}
		out = append(out, line)
	}
	return out, nil
}

// Цвет проекта: при первом появлении случайный из палитры, дальше — какой выберет пользователь. Хранится в colors.json.
var (
	Colors   = map[string]string{}
	ProjConf = map[string]ProjSet{} // общее для сайтов проекта, хранится в projects.json
	Logos    = map[string]string{}  // свой логотип проекта: маленькая картинка строкой data:, хранится в logos.json
	LogoRe   = regexp.MustCompile(`^data:image/(png|jpeg|webp);base64,[A-Za-z0-9+/=]+$`)
	palette  = []string{"#FF7A1A", "#FFD21F", "#3DDC84", "#2EC5FF", "#7C6CFF", "#FF4FA3", "#00D5B0", "#B6F23C"}
	ColorRe  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// PickColor выбирает случайный цвет палитры, по возможности ещё не занятый другим проектом.
func PickColor() string {
	used := map[string]bool{}
	for _, c := range Colors {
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

// ProjSet — то, что проект даёт каждому своему сайту и базе.
type ProjSet struct {
	Env    string `json:"env"`    // переменные окружения строками KEY=VALUE
	PHPIni string `json:"phpini"` // настройки PHP строками «ключ = значение»
}

// ProjOf — настройки проекта, в котором лежит сайт. Вызывается под mu.
func ProjOf(s *Site) ProjSet {
	if s.Project == "" {
		return ProjConf[Tr("Общий")]
	}
	return ProjConf[s.Project]
}

func SaveColors() {
	if b, err := json.MarshalIndent(ProjConf, "", "  "); err == nil {
		os.WriteFile(filepath.Join(DataDir, "projects.json"), b, 0o600)
	}
	if b, err := json.Marshal(Logos); err == nil {
		os.WriteFile(filepath.Join(DataDir, "logos.json"), b, 0o600)
	}
	b, _ := json.MarshalIndent(Colors, "", "  ")
	if err := os.WriteFile(filepath.Join(DataDir, "colors.json"), b, 0o600); err != nil {
		log.Println("не удалось сохранить colors.json:", err)
	}
}
