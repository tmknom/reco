package observationtest

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestBaseline は、何も指定しない観測結果を組め、一覧は空で、設定できる値の範囲は基準の上限を持つことを確かめる。
// 基準の値の表に Key か上限が足りなければ、ResultIn の Build が止まる。
func TestBaseline(t *testing.T) {
	observed := ResultIn(observation.EntireScope())
	if got := observed.MaximumAllowed(setting.RepositorySettingUnit(setting.RetentionDays)); got != 400 {
		t.Errorf("MaximumAllowed() = %d, want 400", got)
	}
	if got := observed.RepositoryVariables(); len(got.Existing) != 0 {
		t.Errorf("RepositoryVariables() = %+v, want empty", got)
	}
	if got := observed.Environments(); len(got.Existing) != 0 {
		t.Errorf("Environments() = %+v, want empty", got)
	}
	if existing, ok := observed.Rulesets().Existing.Value(); !ok || len(existing) != 0 {
		t.Errorf("Rulesets().Existing = (%+v, %v), want an observed empty list", existing, ok)
	}
}
