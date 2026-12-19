// Проверка настроек сайта перед сохранением.
package sites

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/php"
	"github.com/Programator63/WLH/internal/runtimes"
)

// Validate чистит поля сайта и проверяет их; others — остальные сайты.
func Validate(s *core.Site, others []*core.Site) error {
	s.Name = strings.TrimSpace(s.Name)
	s.Dir = strings.TrimSpace(s.Dir)
	s.Command = strings.TrimSpace(s.Command)
	s.Domain = strings.ToLower(strings.TrimSpace(s.Domain))
	if s.Project = strings.TrimSpace(s.Project); s.Project == "" {
		s.Project = core.Tr("Общий")
	}
	if s.Name == "" {
		return errors.New(core.Tr("Укажите название"))
	}
	if s.Runtime != "" && !runtimes.Installed(s.Runtime) {
		return fmt.Errorf(core.Tr("%s не установлен — поставьте его в настройках, на вкладке «Среды»"), s.Runtime)
	}
	if s.Server != "" && (s.Server != "php" || s.Kind != "") {
		return errors.New(core.Tr("Некорректные данные"))
	}
	if s.Command == "" && s.Server == "" {
		return errors.New(core.Tr("Укажите команду запуска"))
	}
	if st, err := os.Stat(s.Dir); !filepath.IsAbs(s.Dir) || err != nil || !st.IsDir() {
		return errors.New(core.Tr("Папка не найдена: ") + s.Dir)
	}
	if s.Server == "php" {
		if err := php.ValidatePHP(s); err != nil {
			return err
		}
	}
	if _, err := php.IniLines(s.PHPIni); err != nil {
		return err
	}
	if _, err := core.EnvLines(s.Env); err != nil {
		return err
	}
	if s.Port < 0 || s.Port > 65535 {
		return errors.New(core.Tr("Порт должен быть числом 1–65535"))
	}
	// порт сайта внутренний: наружу сайт отдаёт прокси. Порты до 1024 macOS без прав администратора не даёт.
	if s.Port != 0 && (s.Port < 1024 || s.Port == core.UIPort || s.Port == core.HTTPPort || s.Port == core.HTTPSPort) {
		return fmt.Errorf(core.Tr("Порт %d занять нельзя — выберите другой от 1024, например 8001. По домену сайт всё равно открывается без порта: его отдаёт WLH"), s.Port)
	}
	if s.Domain != "" {
		if !core.DomainRe.MatchString(s.Domain) || len(s.Domain) > 253 {
			return errors.New(core.Tr("Некорректный домен"))
		}
		if s.Port == 0 && s.Server == "" {
			return errors.New(core.Tr("Для домена нужен порт, на котором слушает сайт"))
		}
	}
	for _, o := range others {
		if s.Domain != "" && o.Domain == s.Domain {
			return errors.New(core.Tr("Домен уже занят другим сайтом"))
		}
		if s.Port != 0 && o.Port == s.Port {
			return errors.New(core.Tr("Порт уже занят другим сайтом"))
		}
	}
	return nil
}
