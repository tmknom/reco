package github

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// scopeNamingEnvironments は、設定の領域を areas に限り、リポジトリリソースごとの読み取りを名前 names の Environment にだけ送る範囲。
// 管理の単位から範囲を作る本体と同じく observation.ScopeOf で作るため、Environment が属する Environments の領域も範囲に入る。
func scopeNamingEnvironments(t *testing.T, areas []setting.Area, names ...string) observation.Scope {
	t.Helper()
	units := make([]setting.Unit, len(names))
	for i, name := range names {
		units[i] = setting.EnvironmentUnit(mustEnvironmentName(t, name))
	}
	return observation.ScopeOf(units).WithAreas(areas...)
}
