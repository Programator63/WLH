package sites

import (
	"slices"
	"testing"

	"github.com/Programator63/WLH/internal/core"
)

// Переменные проекта доходят до процесса, а переменная сайта с тем же именем идёт позже и перекрывает её.
func TestSiteEnv(t *testing.T) {
	core.DataDir = t.TempDir()
	core.ProjConf["shop"] = core.ProjSet{Env: "APP_ENV=local\nA=proj"}
	defer delete(core.ProjConf, "shop")
	env := SiteEnv(&core.Site{Project: "shop", Kind: "redis", Env: "A=site"})
	if i, j := slices.Index(env, "A=proj"), slices.Index(env, "A=site"); i < 0 || j < i || !slices.Contains(env, "APP_ENV=local") {
		t.Errorf("переменные проекта: %v", env[len(env)-4:])
	}
}
