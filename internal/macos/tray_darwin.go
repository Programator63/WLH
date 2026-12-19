// Всё, что зависит от macOS: окно, значок в строке меню, системные уведомления (см. tray_darwin.m).
package macos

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

	"github.com/Programator63/WLH/internal/core"
	"github.com/Programator63/WLH/internal/sites"
)

func init() { core.OnNotice, core.OnLang = sysNotify, relabelMenu }

// SetupWindow оформляет окно и ставит значок в строку меню (см. tray_darwin.m).
func SetupWindow(w unsafe.Pointer) { C.wlhSetup(w) }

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
func goTr(s *C.char) *C.char { return C.CString(core.Tr(C.GoString(s))) }

//export goTrayItems
func goTrayItems() *C.char {
	core.Mu.Lock()
	defer core.Mu.Unlock()
	var b strings.Builder
	for _, s := range core.Sites {
		name := s.Name
		if s.Domain != "" {
			name = s.Domain
		}
		p := core.Procs[s.ID]
		b.WriteString(s.ID + "\t" + sites.SiteStatus(p != nil && p.Cmd != nil, p != nil && p.Crashed, true) + "\t" + strings.NewReplacer("\t", " ", "\n", " ").Replace(name) + "\n")
	}
	return C.CString(b.String())
}

//export goTrayToggle
func goTrayToggle(id *C.char) {
	core.Mu.Lock()
	defer core.Mu.Unlock()
	if s := core.SiteByID(C.GoString(id)); s != nil {
		p := core.Procs[s.ID]
		sites.SetRunning(s, p == nil || p.Cmd == nil)
	}
}

//export goTrayAll
func goTrayAll(start C.int) {
	core.Mu.Lock()
	defer core.Mu.Unlock()
	for _, s := range core.Sites {
		sites.SetRunning(s, start != 0)
	}
}

//export goTrayQuit
func goTrayQuit() { go core.StopAll() }
