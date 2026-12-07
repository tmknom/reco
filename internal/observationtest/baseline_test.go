package observationtest

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestBaseline は、何も指定しない観測結果を組め、一覧は空で、設定できる値の範囲は引けないことを確かめる。
// 基準の値の表に Key が足りなければ、ResultIn の Build が止まる。
func TestBaseline(t *testing.T) {
	observed := ResultIn(observation.EntireScope())
	t.Run("an unspecified maximum allowed has no baseline and stops when read", func(t *testing.T) {
		assertStops(t, func() { _ = observed.MaximumAllowed(setting.RepositorySettingUnit(setting.RetentionDays)) })
	})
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
