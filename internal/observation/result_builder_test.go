package observation

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestResultBuilder_Build は、範囲の領域の設定をすべて渡した観測結果だけを組み、渡した観測結果をそのまま引けることを確かめる。
//
//trace:checks FR-004
func TestResultBuilder_Build(t *testing.T) {
	scope := ScopeOf([]setting.Unit{setting.RepositorySettingUnit(setting.DependabotAlerts)})

	t.Run("every setting of the areas in the scope is returned as given", func(t *testing.T) {
		b := NewResultBuilder(1, scope)
		setSettingsOf(b, setting.AreaGeneral)
		alerts := Observed(setting.BoolValue(true))
		updates := Unavailable[setting.Value](UnverifiableUnknownValue)
		b.SetSetting(setting.DependabotAlerts, alerts)
		b.SetSetting(setting.DependabotSecurityUpdates, updates)
		observed := b.Build()
		if got := observed.Setting(setting.RepositorySettingUnit(setting.DependabotAlerts)); !reflect.DeepEqual(got, alerts) {
			t.Errorf("Setting(%s) = %+v, want %+v", setting.DependabotAlerts, got, alerts)
		}
		if got := observed.Setting(setting.RepositorySettingUnit(setting.DependabotSecurityUpdates)); !reflect.DeepEqual(got, updates) {
			t.Errorf("Setting(%s) = %+v, want %+v", setting.DependabotSecurityUpdates, got, updates)
		}
	})
	t.Run("a missing setting of an area in the scope stops", func(t *testing.T) {
		b := NewResultBuilder(1, scope)
		setSettingsOf(b, setting.AreaGeneral)
		b.SetSetting(setting.DependabotAlerts, Observed(setting.BoolValue(true)))
		assertPanics(t, func() { b.Build() })
	})
	// General は範囲によらず読むため、範囲に General を含めなくても General の設定を求める
	t.Run("a missing general setting stops even when the scope names no general setting", func(t *testing.T) {
		b := NewResultBuilder(1, scope)
		setSettingsOf(b, setting.AreaDependabot)
		assertPanics(t, func() { b.Build() })
	})
	// 設定できる値の範囲を持つ設定の領域を読んだ観測結果は、上限を持つ
	t.Run("a missing maximum of a setting with a value range in the scope stops", func(t *testing.T) {
		b := NewResultBuilder(1, ScopeOf(nil).WithAreas(setting.AreaRetention))
		setSettingsOf(b, setting.AreaGeneral, setting.AreaRetention)
		assertPanics(t, func() { b.Build() })
	})
}

// TestResultBuilder_SetSetting は、範囲の外の領域の設定、同じ設定の二度目、リポジトリ設定でない Key、use_immutable_subject を持たない OIDC の subject の観測値を受け取らずに止まり、
// OIDC の subject の観測不能は受け取ることを確かめる。
//
//trace:checks FR-004
func TestResultBuilder_SetSetting(t *testing.T) {
	cases := []struct {
		name string
		key  setting.Key
	}{
		{name: "a setting of an area outside the scope stops", key: setting.DependabotAlerts},
		{name: "a repository variable stops", key: setting.RepositoryVariable},
		{name: "a setting in an environment stops", key: setting.EnvironmentWaitTimer},
	}
	// リポジトリ設定でない Key の領域は範囲に入れ、Key の形だけで止まることを確かめる
	scope := ScopeOf(nil).WithAreas(setting.AreaRepositoryVariables, setting.AreaEnvironments)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := NewResultBuilder(1, scope)
			assertPanics(t, func() { b.SetSetting(tc.key, Observed(setting.BoolValue(true))) })
		})
	}
	t.Run("the same setting twice stops", func(t *testing.T) {
		b := NewResultBuilder(1, ScopeOf(nil))
		b.SetSetting(setting.HasWiki, Observed(setting.BoolValue(true)))
		assertPanics(t, func() { b.SetSetting(setting.HasWiki, Observed(setting.BoolValue(false))) })
	})

	oidcScope := ScopeOf(nil).WithAreas(setting.AreaOIDCSubject)
	t.Run("an observed oidc subject without use_immutable_subject stops", func(t *testing.T) {
		b := NewResultBuilder(1, oidcScope)
		withoutImmutable := setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true})
		assertPanics(t, func() { b.SetSetting(setting.OIDCSubject, Observed(withoutImmutable)) })
	})
	t.Run("an unavailable oidc subject is taken without use_immutable_subject", func(t *testing.T) {
		unavailable := Unavailable[setting.Value](UnverifiableNotReturned)
		b := NewResultBuilder(1, oidcScope)
		setSettingsOf(b, setting.AreaGeneral)
		b.SetSetting(setting.OIDCSubject, unavailable)
		observed := b.Build()
		if got := observed.Setting(setting.RepositorySettingUnit(setting.OIDCSubject)); !reflect.DeepEqual(got, unavailable) {
			t.Errorf("Setting(%s) = %+v, want %+v", setting.OIDCSubject, got, unavailable)
		}
	})
}

// TestResultBuilder_Lists は、一覧を、その一覧を読む範囲でだけ受け取り、読む範囲で渡さなければ組まないことを確かめる。
//
//trace:checks FR-004
func TestResultBuilder_Lists(t *testing.T) {
	t.Run("a scope reading the environment list without the list stops", func(t *testing.T) {
		b := NewResultBuilder(1, ScopeOf(nil).WithAreas(setting.AreaEnvironments))
		setSettingsOf(b, setting.AreaGeneral)
		assertPanics(t, func() { b.Build() })
	})
	t.Run("a scope reading repository variables without the list stops", func(t *testing.T) {
		b := NewResultBuilder(1, ScopeOf(nil).WithAreas(setting.AreaRepositoryVariables))
		setSettingsOf(b, setting.AreaGeneral)
		assertPanics(t, func() { b.Build() })
	})
	t.Run("a scope reading rulesets without the list stops", func(t *testing.T) {
		b := NewResultBuilder(1, ScopeOf(nil).WithAreas(setting.AreaRulesets))
		setSettingsOf(b, setting.AreaGeneral)
		assertPanics(t, func() { b.Build() })
	})
	// Environment Variables は属する先の Environment を同じ観測で確かめるため、一覧を読む
	t.Run("a scope of the environment variables area only takes the environment list", func(t *testing.T) {
		observed := resultOf(ScopeOf(nil).WithAreas(setting.AreaEnvironmentVariables), func(b *ResultBuilder) {
			b.SetEnvironments(Environments{Existing: []Environment{{ID: 1, Name: "production"}}})
		})
		if got := observed.Environments(); len(got.Existing) != 1 {
			t.Errorf("Environments() = %+v, want the given list", got)
		}
	})

	outside := []struct {
		name string
		set  func(b *ResultBuilder)
	}{
		{name: "repository variables outside the scope stop", set: func(b *ResultBuilder) { b.SetRepositoryVariables(Variables{}) }},
		{name: "environments outside the scope stop", set: func(b *ResultBuilder) { b.SetEnvironments(Environments{}) }},
		{name: "rulesets outside the scope stop", set: func(b *ResultBuilder) { b.SetRulesets(Rulesets{Existing: Observed[[]Ruleset](nil)}) }},
	}
	for _, tc := range outside {
		t.Run(tc.name, func(t *testing.T) {
			b := NewResultBuilder(1, ScopeOf(nil))
			assertPanics(t, func() { tc.set(b) })
		})
	}
}

// TestResultBuilder_SetNamedBranch は、範囲が名指していないブランチの存在を受け取らずに止まることを確かめる。
// 名指したブランチを受け取ることは TestResult_NamedBranchExists が確かめる。
//
//trace:checks FR-004
func TestResultBuilder_SetNamedBranch(t *testing.T) {
	b := NewResultBuilder(1, ScopeOf(nil).WithBranch("develop"))
	assertPanics(t, func() { b.SetNamedBranch("release", true) })
}

// TestResultBuilder_SetMaximumAllowed は、範囲の領域のリポジトリ設定にだけ、設定できる値の範囲を一度だけ受け取ることを確かめる。
//
//trace:checks FR-004
func TestResultBuilder_SetMaximumAllowed(t *testing.T) {
	t.Run("a maximum of a setting in the scope is taken", func(t *testing.T) {
		observed := resultOf(ScopeOf(nil).WithAreas(setting.AreaRetention), func(b *ResultBuilder) { b.SetMaximumAllowed(setting.RetentionDays, 400) })
		if got := observed.MaximumAllowed(setting.RepositorySettingUnit(setting.RetentionDays)); got != 400 {
			t.Errorf("MaximumAllowed() = %d, want 400", got)
		}
	})
	t.Run("a maximum of a setting outside the scope stops", func(t *testing.T) {
		b := NewResultBuilder(1, ScopeOf(nil))
		assertPanics(t, func() { b.SetMaximumAllowed(setting.RetentionDays, 400) })
	})
	// リポジトリ設定でない Key の領域は範囲に入れ、Key の形だけで止まることを確かめる
	t.Run("a maximum of a setting that is not a repository setting stops", func(t *testing.T) {
		b := NewResultBuilder(1, ScopeOf(nil).WithAreas(setting.AreaEnvironments))
		assertPanics(t, func() { b.SetMaximumAllowed(setting.EnvironmentWaitTimer, 400) })
	})
	t.Run("the same maximum twice stops", func(t *testing.T) {
		b := NewResultBuilder(1, ScopeOf(nil).WithAreas(setting.AreaRetention))
		b.SetMaximumAllowed(setting.RetentionDays, 90)
		assertPanics(t, func() { b.SetMaximumAllowed(setting.RetentionDays, 400) })
	})
}

// TestResultBuilder_BuildDoesNotShareWithTheBuilder は、Build のあとに ResultBuilder へ渡した値が、返した観測結果を変えないことを確かめる。
//
//trace:checks FR-004
func TestResultBuilder_BuildDoesNotShareWithTheBuilder(t *testing.T) {
	b := NewResultBuilder(1, ScopeOf(nil))
	setSettingsOf(b, setting.AreaGeneral)
	observed := b.Build()
	// 値の範囲を持たない設定の上限は、Build のあとにも受け取れる
	b.SetMaximumAllowed(setting.HasWiki, 400)
	assertPanics(t, func() { _ = observed.MaximumAllowed(setting.RepositorySettingUnit(setting.HasWiki)) })
}
