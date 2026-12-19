// Нагрузка компьютера для платы на главной: процессор, память, накопитель. Без внешних программ — прямо у ядра macOS.
package macos

/*
#include <mach/mach.h>
#include <sys/sysctl.h>

static host_t wlhHost(void) { static host_t h; if (!h) h = mach_host_self(); return h; }

static int wlhCPU(unsigned long long *busy, unsigned long long *total) {
	host_cpu_load_info_data_t c; mach_msg_type_number_t n = HOST_CPU_LOAD_INFO_COUNT;
	if (host_statistics(wlhHost(), HOST_CPU_LOAD_INFO, (host_info_t)&c, &n) != KERN_SUCCESS) return -1;
	*busy = (unsigned long long)c.cpu_ticks[CPU_STATE_USER] + c.cpu_ticks[CPU_STATE_SYSTEM] + c.cpu_ticks[CPU_STATE_NICE];
	*total = *busy + c.cpu_ticks[CPU_STATE_IDLE];
	return 0;
}

static int wlhMem(unsigned long long *used, unsigned long long *total) {
	vm_statistics64_data_t v; mach_msg_type_number_t n = HOST_VM_INFO64_COUNT; size_t len = sizeof(*total); vm_size_t page;
	if (host_statistics64(wlhHost(), HOST_VM_INFO64, (host_info64_t)&v, &n) != KERN_SUCCESS) return -1;
	if (sysctlbyname("hw.memsize", total, &len, NULL, 0) || host_page_size(wlhHost(), &page) != KERN_SUCCESS) return -1;
	*used = ((unsigned long long)v.active_count + v.wire_count + v.compressor_page_count) * page; // как «Память занята» в Мониторинге системы
	return 0;
}
*/
import "C"
import (
	"os"
	"sync"
	"syscall"
)

type sysLoadView struct {
	CPU      float64 `json:"cpu"` // доли от 0 до 1
	Mem      float64 `json:"mem"`
	Disk     float64 `json:"disk"`
	MemTotal uint64  `json:"memTotal"` // байты
}

var loadMu2 sync.Mutex

var cpuPrev [2]uint64

// SysLoad: процессор — доля занятого времени с прошлого вызова (первый вызов даёт 0).
func SysLoad() sysLoadView {
	var v sysLoadView
	var busy, total, used, all C.ulonglong
	if C.wlhCPU(&busy, &total) == 0 {
		loadMu2.Lock()
		if d := uint64(total) - cpuPrev[1]; cpuPrev[1] != 0 && d > 0 {
			v.CPU = float64(uint64(busy)-cpuPrev[0]) / float64(d)
		}
		cpuPrev = [2]uint64{uint64(busy), uint64(total)}
		loadMu2.Unlock()
	}
	if C.wlhMem(&used, &all) == 0 && all > 0 {
		v.Mem, v.MemTotal = min(1, float64(used)/float64(all)), uint64(all)
	}
	var fs syscall.Statfs_t
	if home, err := os.UserHomeDir(); err == nil && syscall.Statfs(home, &fs) == nil && fs.Blocks > 0 {
		v.Disk = 1 - float64(fs.Bavail)/float64(fs.Blocks)
	}
	return v
}
