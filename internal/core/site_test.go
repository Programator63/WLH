package core

import "testing"

func TestSiteByHost(t *testing.T) {
	Sites = []*Site{{ID: "1", Domain: "a.test"}, {ID: "2", Domain: "api.a.test"}, {ID: "3"}}
	defer func() { Sites = nil }()
	for host, want := range map[string]string{"a.test": "1", "A.test:443": "1", "x.a.test": "1", "api.a.test": "2", "b.test": "", "nota.test": ""} {
		got := ""
		if s := SiteByHost(host); s != nil {
			got = s.ID
		}
		if got != want {
			t.Errorf("%s: получили %q, ждали %q", host, got, want)
		}
	}
}

func TestPickColor(t *testing.T) {
	Colors = map[string]string{}
	for i := range palette { // пока есть свободные цвета, проекты не совпадают
		Colors[string(rune('a'+i))] = PickColor()
	}
	seen := map[string]bool{}
	for _, c := range Colors {
		seen[c] = true
	}
	if len(seen) != len(palette) {
		t.Fatalf("цвета повторились: %v", Colors)
	}
	if !ColorRe.MatchString(PickColor()) {
		t.Fatal("палитра закончилась — должен вернуться любой её цвет")
	}
	Colors = map[string]string{}
}
