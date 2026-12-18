package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework UserNotifications
#include <stdlib.h>
void wlhSetup(void *window);
void wlhRelabel(void);
void wlhNotify(char *title, char *body);
*/
import "C"

import (
	"strings"
	"unsafe"
)

// setupWindow оформляет окно и ставит значок в строку меню (см. tray_darwin.m).
func setupWindow(w unsafe.Pointer) { C.wlhSetup(w) }

// sysNotify показывает уведомление macOS. Без пакета .app (запуск без окна, тесты) ничего не делает.
func sysNotify(title, body string) {
	t, b := C.CString(title), C.CString(body)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(b))
	C.wlhNotify(t, b)
}

// relabelMenu перестраивает главное меню после смены языка.
func relabelMenu() { C.wlhRelabel() }

//export goTr
func goTr(s *C.char) *C.char { return C.CString(tr(C.GoString(s))) }

//export goTrayItems
func goTrayItems() *C.char {
	mu.Lock()
	defer mu.Unlock()
	var b strings.Builder
	for _, s := range sites {
		name := s.Name
		if s.Domain != "" {
			name = s.Domain
		}
		p := procs[s.ID]
		b.WriteString(s.ID + "\t" + siteStatus(p != nil && p.cmd != nil, p != nil && p.crashed, true) + "\t" + strings.NewReplacer("\t", " ", "\n", " ").Replace(name) + "\n")
	}
	return C.CString(b.String())
}

//export goTrayToggle
func goTrayToggle(id *C.char) {
	mu.Lock()
	defer mu.Unlock()
	if s := siteByID(C.GoString(id)); s != nil {
		p := procs[s.ID]
		setRunning(s, p == nil || p.cmd == nil)
	}
}

//export goTrayAll
func goTrayAll(start C.int) {
	mu.Lock()
	defer mu.Unlock()
	for _, s := range sites {
		setRunning(s, start != 0)
	}
}

//export goTrayQuit
func goTrayQuit() { go stopAll() }
