package settingdef

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestSentValue は、送る値が設定の値と個別パターンのどちらか一方だけを持つことを確かめる。
func TestSentValue(t *testing.T) {
	policy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, "staging"))

	t.Run("value", func(t *testing.T) {
		unit := setting.RepositorySettingUnit(setting.HasWiki)
		v := SendValue(unit, setting.BoolValue(true))
		if got := v.Unit(); got != unit {
			t.Errorf("Unit() = %v, want %v", got, unit)
		}
		if got, ok := v.Value(); !ok || !got.Equal(setting.BoolValue(true)) {
			t.Errorf("Value() = (%v, %t), want (true, true)", got, ok)
		}
		if got, ok := v.DeploymentPattern(); ok {
			t.Errorf("DeploymentPattern() = (%v, true), want false", got)
		}
	})

	t.Run("deployment pattern", func(t *testing.T) {
		pattern := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
		v := SendDeploymentPattern(policy, pattern)
		if got := v.Unit(); got != policy {
			t.Errorf("Unit() = %v, want %v", got, policy)
		}
		if got, ok := v.DeploymentPattern(); !ok || got != pattern {
			t.Errorf("DeploymentPattern() = (%v, %t), want (%v, true)", got, ok, pattern)
		}
		if got, ok := v.Value(); ok {
			t.Errorf("Value() = (%v, true), want false", got)
		}
	})
}
