package sites

import "testing"

func TestSiteStatus(t *testing.T) {
	for _, c := range []struct {
		alive, crashed, listening bool
		want                      string
	}{{true, false, true, "running"}, {true, false, false, "starting"}, {true, true, false, "starting"}, {false, true, false, "crashed"}, {false, false, false, "stopped"}} {
		if got := SiteStatus(c.alive, c.crashed, c.listening); got != c.want {
			t.Errorf("%+v: получили %q", c, got)
		}
	}
}
