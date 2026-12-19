// Уведомления о событиях в фоне: падение сайта, конец установки, новая версия.
// Каждое видно в окне программы (справа сверху) и уходит в Центр уведомлений macOS.
package core

import "time"

type Notice struct {
	ID    int64  `json:"id"`    // время в миллисекундах: интерфейс показывает те, что новее уже виденных
	Kind  string `json:"kind"`  // ok | bad | info
	Src   string `json:"src"`   // откуда: «Сайт · shop», «Среда · php@8.4», «WLH»
	Title string `json:"title"` // что случилось
	Text  string `json:"text"`  // подробность: обычно последняя строка вывода
	Site  string `json:"site"`  // id сайта или базы, чьи логи стоит открыть; пусто — открывать нечего
}

var Notices []Notice

// OnNotice показывает уведомление вне окна программы; его задаёт пакет с окном macOS.
var OnNotice = func(title, text string) {}

// Notify добавляет уведомление. Вызывается под mu.
func Notify(kind, src, title, text, site string) {
	id := time.Now().UnixMilli()
	if n := len(Notices); n > 0 && Notices[n-1].ID >= id {
		id = Notices[n-1].ID + 1
	}
	if Notices = append(Notices, Notice{id, kind, src, title, text, site}); len(Notices) > 20 {
		Notices = Notices[len(Notices)-20:]
	}
	go OnNotice(src+" — "+title, text)
}

// NoticeDone сообщает о конце долгой работы: удачном или нет. Вызывается под mu.
func NoticeDone(src, okTitle, badTitle, detail, site string, err error) {
	if err == nil {
		Notify("ok", src, okTitle, "", site)
		return
	}
	if detail == "" {
		detail = err.Error()
	}
	Notify("bad", src, badTitle, detail, site)
}
