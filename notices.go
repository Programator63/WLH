// Уведомления о событиях в фоне: падение сайта, конец установки, новая версия.
// Каждое видно в окне программы (справа сверху) и уходит в Центр уведомлений macOS.
package main

import "time"

type notice struct {
	ID    int64  `json:"id"`    // время в миллисекундах: интерфейс показывает те, что новее уже виденных
	Kind  string `json:"kind"`  // ok | bad | info
	Src   string `json:"src"`   // откуда: «Сайт · shop», «Среда · php@8.4», «WLH»
	Title string `json:"title"` // что случилось
	Text  string `json:"text"`  // подробность: обычно последняя строка вывода
	Site  string `json:"site"`  // id сайта или базы, чьи логи стоит открыть; пусто — открывать нечего
}

var notices []notice

// notify добавляет уведомление. Вызывается под mu.
func notify(kind, src, title, text, site string) {
	id := time.Now().UnixMilli()
	if n := len(notices); n > 0 && notices[n-1].ID >= id {
		id = notices[n-1].ID + 1
	}
	if notices = append(notices, notice{id, kind, src, title, text, site}); len(notices) > 20 {
		notices = notices[len(notices)-20:]
	}
	go sysNotify(src+" — "+title, text)
}

// noticeDone сообщает о конце долгой работы: удачном или нет. Вызывается под mu.
func noticeDone(src, okTitle, badTitle, detail, site string, err error) {
	if err == nil {
		notify("ok", src, okTitle, "", site)
		return
	}
	if detail == "" {
		detail = err.Error()
	}
	notify("bad", src, badTitle, detail, site)
}
