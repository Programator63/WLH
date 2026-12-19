// Настройки программы: где лежат данные, на каких портах она слушает и что пользователь просил запомнить.
// Всё остальное (сайты, проекты, язык, почта) хранится файлами в папке данных.
package core

import (
	"os"
	"path/filepath"
	"strconv"
)

// Задаются переменными окружения при запуске; без них — значения по умолчанию.
var (
	DataDir   string                            // LOKAL_DATA, иначе ~/.lokal; выставляет InitData
	UIPort    = envInt("LOKAL_UI_PORT", 7777)   // панель управления
	HTTPPort  = envInt("LOKAL_HTTP_PORT", 80)   // прокси: перенаправление на HTTPS
	HTTPSPort = envInt("LOKAL_HTTPS_PORT", 443) // прокси: сайты по доменам
)

func envInt(key string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return n
	}
	return def
}

// «Запомнить выбор» для /etc/hosts: пока файл есть, домены новых сайтов дописываются без вопроса.
func AutoHostsFile() string { return filepath.Join(DataDir, "autohosts") }
func AutoHosts() bool       { return Exists(AutoHostsFile()) }
