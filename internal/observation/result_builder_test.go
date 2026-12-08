package observation

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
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
	// 上限は設定できる値の範囲を持つ設定だけが持つ
	t.Run("a maximum of a setting without a value range stops", func(t *testing.T) {
		b := NewResultBuilder(1, ScopeOf(nil))
		assertPanics(t, func() { b.SetMaximumAllowed(setting.HasWiki, 400) })
	})
	t.Run("the same maximum twice stops", func(t *testing.T) {
		b := NewResultBuilder(1, ScopeOf(nil).WithAreas(setting.AreaRetention))
		b.SetMaximumAllowed(setting.RetentionDays, 90)
		assertPanics(t, func() { b.SetMaximumAllowed(setting.RetentionDays, 400) })
	})
}

// TestResultBuilder_UpperStateRetrieval は、上位の設定の状態の取得条件の下位の設定が、上位の観測結果と矛盾する観測結果なら組まないことを確かめる。
// 上位が求める状態を満たす観測値なら下位はその上位を理由に観測不能にならず、満たさない観測値ならその上位を理由に観測不能になり、
// 上位が観測不能なら下位は同じ理由の観測不能になる（ドメインモデルの取得条件）。
//
//trace:checks FR-004
func TestResultBuilder_UpperStateRetrieval(t *testing.T) {
	byActions := Unavailable[setting.Value](UpperSettingState(setting.ActionsEnabled))
	byPolicy := Unavailable[setting.Value](UpperSettingState(setting.AllowedActions))
	byState := Unavailable[setting.Value](UpperSettingState(setting.DefaultSetupState))
	notReturned := Unavailable[setting.Value](UnverifiableNotReturned)
	unknown := Unavailable[setting.Value](UnverifiableUnknownValue)
	private := Unavailable[setting.Value](RepositoryVisibility(repository.VisibilityPrivate))
	enabled := Observed(setting.BoolValue(true))
	disabled := Observed(setting.BoolValue(false))
	all := Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll))
	selected := Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected))
	configured := Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))
	notConfigured := Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured))
	cases := []struct {
		name  string
		given map[setting.Key]SettingObservation[setting.Value]
		valid bool
	}{
		{
			name:  "the lower settings of disabled actions unavailable by the actions state are built",
			given: actionsPermissions(disabled, byActions, byActions, byActions),
			valid: true,
		},
		{
			name:  "the lower settings of enabled actions observed or unavailable by another upper setting are built",
			given: actionsPermissions(enabled, all, byPolicy, notReturned),
			valid: true,
		},
		{
			name:  "a lower setting of a satisfied upper setting unavailable for its own reason is built",
			given: actionsPermissions(enabled, selected, unknown, enabled),
			valid: true,
		},
		{
			name:  "a lower setting of a satisfied upper setting unavailable by the upper setting stops",
			given: actionsPermissions(enabled, byActions, byActions, enabled),
		},
		{
			name:  "a lower setting of an unsatisfied upper setting observed stops",
			given: actionsPermissions(disabled, all, byPolicy, byActions),
		},
		{
			name:  "a lower setting of an unsatisfied upper setting unavailable for another reason stops",
			given: actionsPermissions(disabled, byActions, byActions, notReturned),
		},
		{
			name:  "a lower setting of an observed selected policy unavailable by the policy stops",
			given: actionsPermissions(enabled, selected, byPolicy, enabled),
		},
		{
			name:  "the lower settings of an unconfigured default setup unavailable by the state are built",
			given: defaultSetup(notConfigured, byState, byState, byState),
			valid: true,
		},
		{
			name:  "the lower settings of a configured default setup observed are built",
			given: defaultSetup(configured, Observed(setting.CodeScanningLanguagesValue([]string{"go"})), notReturned, unknown),
			valid: true,
		},
		{
			name:  "the lower settings of an unavailable upper setting with the same reason are built",
			given: defaultSetup(private, private, private, private),
			valid: true,
		},
		// 上位が知らない値なら、取得条件を判断できない下位も同じ知らない値の理由になる
		{
			name:  "the lower settings of an upper setting with an unknown value with the same reason are built",
			given: defaultSetup(unknown, unknown, unknown, unknown),
			valid: true,
		},
		{
			name:  "a lower setting of an unavailable upper setting observed stops",
			given: defaultSetup(unknown, Observed(setting.CodeScanningLanguagesValue([]string{"go"})), unknown, unknown),
		},
		{
			name:  "a lower setting of an unavailable upper setting with another reason stops",
			given: defaultSetup(private, private, byState, private),
		},
		// 下位の下位は、上位を通して上位の上位の理由を引き継ぐ
		{
			name:  "a lower setting of a lower setting unavailable with a reason other than its upper setting stops",
			given: actionsPermissions(disabled, byActions, byPolicy, byActions),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := builderWith(tc.given)
			if tc.valid {
				assertNoPanic(t, func() { b.Build() })
				return
			}
			assertPanics(t, func() { b.Build() })
		})
	}
}

// TestResultBuilder_CheckRetrievalConditionsInScope は、上位の設定の状態の取得条件の組を、範囲にある設定だけで確かめることを、テスト用の事実で確かめる。
// テスト用の事実は、範囲にある General の設定と、範囲の外の領域の Dependabot alerts を組にする。
func TestResultBuilder_CheckRetrievalConditionsInScope(t *testing.T) {
	enabled := settingdef.RequiresValue(setting.BoolValue(true))
	t.Run("a lower setting outside the scope is not checked against its upper setting", func(t *testing.T) {
		d := settingdef.Definitions{UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{settingdef.KeptOutside(setting.DependabotAlerts, setting.HasIssues, enabled)}}
		b := builderWith(map[setting.Key]SettingObservation[setting.Value]{setting.HasIssues: Observed(setting.BoolValue(false))})
		assertNoPanic(t, func() { b.checkRetrievalConditions(d) })
	})
	t.Run("a lower setting is not checked against its upper setting outside the scope", func(t *testing.T) {
		d := settingdef.Definitions{UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{settingdef.KeptOutside(setting.HasIssues, setting.DependabotAlerts, enabled)}}
		b := builderWith(map[setting.Key]SettingObservation[setting.Value]{setting.HasIssues: Unavailable[setting.Value](UnverifiableNotReturned)})
		assertNoPanic(t, func() { b.checkRetrievalConditions(d) })
	})
}

// TestResultBuilder_RetrievalConditionReason は、取得条件を理由とする観測不能が、その取得条件の事実を持つ設定か、その下位の設定にだけ付いた観測結果を組むことを確かめる。
// 公開範囲の理由は、設定か上位の連なりがその公開範囲で観測できない事実を持つ設定にだけ付く。
//
//trace:checks FR-004
func TestResultBuilder_RetrievalConditionReason(t *testing.T) {
	public := Unavailable[setting.Value](RepositoryVisibility(repository.VisibilityPublic))
	private := Unavailable[setting.Value](RepositoryVisibility(repository.VisibilityPrivate))
	enabled := Observed(setting.BoolValue(true))
	cases := []struct {
		name  string
		given map[setting.Key]SettingObservation[setting.Value]
		valid bool
	}{
		{name: "a visibility reason of a setting with the visibility retrieval condition is built", given: map[setting.Key]SettingObservation[setting.Value]{setting.ActionsAccessLevel: public}, valid: true},
		{name: "a visibility reason of the other visibility stops", given: map[setting.Key]SettingObservation[setting.Value]{setting.ActionsAccessLevel: private}},
		{name: "a visibility reason of a setting without a visibility retrieval condition stops", given: map[setting.Key]SettingObservation[setting.Value]{setting.HasWiki: private}},
		{name: "a visibility reason of the lower setting of an upper setting with the visibility retrieval condition is built", given: defaultSetup(private, private, private, private), valid: true},
		{
			name:  "an upper setting state reason of a setting outside the chain of the upper setting stops",
			given: actionsPermissions(enabled, Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)), Unavailable[setting.Value](UpperSettingState(setting.AllowedActions)), Unavailable[setting.Value](UpperSettingState(setting.DefaultSetupState))),
		},
		{name: "an upper setting state reason of a setting without an upper setting stops", given: map[setting.Key]SettingObservation[setting.Value]{setting.HasWiki: Unavailable[setting.Value](UpperSettingState(setting.ActionsEnabled))}},
		{name: "a parent existence reason of a repository setting stops", given: map[setting.Key]SettingObservation[setting.Value]{setting.HasWiki: Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource))}},
		{name: "a setting observation without a value or a reason stops", given: map[setting.Key]SettingObservation[setting.Value]{setting.HasWiki: {}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := builderWith(tc.given)
			if tc.valid {
				assertNoPanic(t, func() { b.Build() })
				return
			}
			assertPanics(t, func() { b.Build() })
		})
	}

	// Ruleset の一覧の観測不能は、Ruleset の公開範囲の取得条件で確かめる
	rulesets := []struct {
		name   string
		reason UnavailableReason
		valid  bool
	}{
		{name: "rulesets unavailable in a private repository are built", reason: RepositoryVisibility(repository.VisibilityPrivate), valid: true},
		{name: "rulesets unavailable for an unverifiable reason are built", reason: UnverifiableNotReturned, valid: true},
		{name: "rulesets unavailable in a public repository stop", reason: RepositoryVisibility(repository.VisibilityPublic)},
		{name: "rulesets unavailable by an upper setting state stop", reason: UpperSettingState(setting.ActionsEnabled)},
	}
	for _, tc := range rulesets {
		t.Run(tc.name, func(t *testing.T) {
			b := NewResultBuilder(1, ScopeOf(nil).WithAreas(setting.AreaRulesets))
			setSettingsOf(b, setting.AreaGeneral)
			b.SetRulesets(Rulesets{Existing: Unavailable[[]Ruleset](tc.reason)})
			if tc.valid {
				assertNoPanic(t, func() { b.Build() })
				return
			}
			assertPanics(t, func() { b.Build() })
		})
	}
}
