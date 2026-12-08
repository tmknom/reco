package settingdef

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestDependency_Required は、設定の依存関係が前提の設定に有効であることを求めることを確かめる。
func TestDependency_Required(t *testing.T) {
	d := Dependency{Prerequisite: setting.HasIssues, Dependent: setting.HasWiki, DisabledDependent: setting.BoolValue(false)}
	if !d.Required().SatisfiedBy(setting.BoolValue(true)) || d.Required().SatisfiedBy(setting.BoolValue(false)) {
		t.Errorf("Required() is not satisfied only by true")
	}
}
