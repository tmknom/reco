package observationtest

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// TestResultOf は、指定した設定とリポジトリリソースが属する領域と General だけを読んだ観測結果を組むことを確かめる。
func TestResultOf(t *testing.T) {
	observed := ResultOf(Setting(setting.DependabotAlerts, setting.BoolValue(true)))
	if got, want := observed.Setting(setting.RepositorySettingUnit(setting.DependabotAlerts)), observation.Observed(setting.BoolValue(true)); !reflect.DeepEqual(got, want) {
		t.Errorf("Setting(%s) = %+v, want %+v", setting.DependabotAlerts, got, want)
	}
	if _, ok := observed.Setting(setting.RepositorySettingUnit(setting.DependabotSecurityUpdates)).Value(); !ok {
		t.Errorf("Setting(%s) is not observed, want the baseline", setting.DependabotSecurityUpdates)
	}
	if _, ok := observed.Setting(setting.RepositorySettingUnit(setting.HasWiki)).Value(); !ok {
		t.Errorf("Setting(%s) is not observed, want the baseline", setting.HasWiki)
	}
	assertStops(t, func() { observed.Setting(setting.RepositorySettingUnit(setting.RetentionDays)) })
	assertStops(t, func() { observed.Environments() })
}

// TestResultIn は、範囲を明示した観測結果が、指定したものの領域ではなくその範囲を覆うことを確かめる。
func TestResultIn(t *testing.T) {
	scope := observation.ScopeOf([]setting.Unit{setting.RepositorySettingUnit(setting.RetentionDays)})
	if !ResultIn(scope).Covers(scope) {
		t.Error("Covers() = false, want true")
	}
}

// TestSetting_PairedKeys は、上位の設定の状態と組で決まる設定を、組の規則を持つ関数を通さずに指定すると止まることを確かめる。
func TestSetting_PairedKeys(t *testing.T) {
	t.Run("a paired key as a setting stops", func(t *testing.T) {
		assertStops(t, func() { Setting(setting.ActionsEnabled, setting.BoolValue(true)) })
	})
	t.Run("a paired key as unavailable stops", func(t *testing.T) {
		assertStops(t, func() { Unavailable(setting.DefaultSetupState, observation.UnverifiableNotReturned) })
	})
}

// TestOptions は、指定した値が観測結果の対応する操作から引けることを確かめる。
func TestOptions(t *testing.T) {
	production := observation.Environment{ID: 1, Name: "production"}
	ruleset := observation.UnreadRuleset(2, "protect")
	variable := observation.Variable{Name: "REGION", Value: "eu"}

	t.Run("repository ID", func(t *testing.T) {
		if got := ResultOf(RepositoryID(repository.ID(7))).RepositoryID(); got != 7 {
			t.Errorf("RepositoryID() = %d, want 7", got)
		}
	})
	t.Run("unavailable setting", func(t *testing.T) {
		reason := observation.RepositoryVisibility(observation.VisibilityPrivate)
		got := ResultOf(Unavailable(setting.SecretScanningEnabled, reason)).Setting(setting.RepositorySettingUnit(setting.SecretScanningEnabled))
		if want := observation.Unavailable[setting.Value](reason); !reflect.DeepEqual(got, want) {
			t.Errorf("Setting() = %+v, want %+v", got, want)
		}
	})
	t.Run("maximum allowed", func(t *testing.T) {
		if got := ResultOf(MaximumAllowed(setting.RetentionDays, 400)).MaximumAllowed(setting.RepositorySettingUnit(setting.RetentionDays)); got != 400 {
			t.Errorf("MaximumAllowed() = %d, want 400", got)
		}
	})
	t.Run("repository variables", func(t *testing.T) {
		if got, want := ResultOf(RepositoryVariables(variable)).RepositoryVariables(), (observation.Variables{Existing: []observation.Variable{variable}}); !reflect.DeepEqual(got, want) {
			t.Errorf("RepositoryVariables() = %+v, want %+v", got, want)
		}
	})
	t.Run("environments", func(t *testing.T) {
		if got, want := ResultOf(Environments(production)).Environments(), (observation.Environments{Existing: []observation.Environment{production}}); !reflect.DeepEqual(got, want) {
			t.Errorf("Environments() = %+v, want %+v", got, want)
		}
	})
	t.Run("rulesets", func(t *testing.T) {
		if got, want := ResultOf(Rulesets(ruleset)).Rulesets(), (observation.Rulesets{Existing: observation.Observed([]observation.Ruleset{ruleset})}); !reflect.DeepEqual(got, want) {
			t.Errorf("Rulesets() = %+v, want %+v", got, want)
		}
	})
	t.Run("unavailable rulesets", func(t *testing.T) {
		reason := observation.RepositoryVisibility(observation.VisibilityPrivate)
		if got, want := ResultOf(RulesetsUnavailable(reason)).Rulesets(), (observation.Rulesets{Existing: observation.Unavailable[[]observation.Ruleset](reason)}); !reflect.DeepEqual(got, want) {
			t.Errorf("Rulesets() = %+v, want %+v", got, want)
		}
	})
	t.Run("named branch", func(t *testing.T) {
		if !ResultOf(NamedBranch("develop", true)).NamedBranchExists("develop") {
			t.Errorf("NamedBranchExists(%q) = false, want true", "develop")
		}
	})
}
