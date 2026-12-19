package macos

import "testing"

func TestSysLoad(t *testing.T) {
	SysLoad()
	if v := SysLoad(); v.Mem <= 0 || v.Mem > 1 || v.Disk <= 0 || v.Disk > 1 || v.CPU < 0 || v.CPU > 1 || v.MemTotal == 0 {
		t.Errorf("нагрузка: %+v", v)
	}
}
