// Общее для всех пакетов: блокировка состояния, папка данных, запуск внешних программ, версия.
package core

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Mu защищает всё изменяемое состояние программы: сайты, процессы, проекты, уведомления, списки сред.
var Mu sync.Mutex

// Run выполняет программу и возвращает её вывод; при ошибке вывод становится текстом ошибки.
func Run(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return "", errors.New(text)
	}
	return text, nil
}

// InitData готовит папку данных и читает сохранённое: язык, сайты, проекты.
func InitData() {
	DataDir = os.Getenv("LOKAL_DATA")
	if DataDir == "" {
		home, _ := os.UserHomeDir()
		DataDir = filepath.Join(home, ".lokal")
	}
	if err := os.MkdirAll(DataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	loadLangs()
	if b, err := os.ReadFile(filepath.Join(DataDir, "sites.json")); err == nil {
		if err := json.Unmarshal(b, &Sites); err != nil {
			log.Fatal("sites.json повреждён: ", err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(DataDir, "colors.json")); err == nil {
		json.Unmarshal(b, &Colors) // повреждён — цвета просто выберутся заново
	}
	if b, err := os.ReadFile(filepath.Join(DataDir, "projects.json")); err == nil {
		json.Unmarshal(b, &ProjConf)
	}
	if b, err := os.ReadFile(filepath.Join(DataDir, "logos.json")); err == nil {
		json.Unmarshal(b, &Logos)
	}
}

var StopAll func() // останавливает все процессы и завершает программу

func Exists(p string) bool { _, err := os.Stat(p); return err == nil }

func IsDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

var Version = "dev" // подставляется при сборке: см. build.sh
