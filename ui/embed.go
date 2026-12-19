// Интерфейс программы: страница, стили, скрипты и переводы. Встраивается в бинарник как есть, без сборки.
package ui

import "embed"

//go:embed index.html css js lang
var Files embed.FS
