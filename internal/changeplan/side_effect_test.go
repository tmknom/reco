package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestSideEffects は、取得条件の実在の事実が、捨てる副作用と、値を保つ取得条件で副作用を示さないことの判断に届くことを確かめる。
// 捨てる副作用の一般規則はテスト用の事実で確かめる。
//
//trace:checks FR-007 INV-001
func TestSideEffects(t *testing.T) {
	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: false, PatternsAllowed: []string{"example/*"}}
	selectedActions := observationtest.ActionsSelecting(observation.Observed(criteria), observation.Observed(false))
	selected := observationtest.ResultOf(selectedActions)
	selectedOnPrivateRepository := observationtest.ResultOf(selectedActions, observationtest.DefaultSetupUnavailable(observation.RepositoryVisibility(repository.VisibilityPrivate)))
	cases := []struct {
		name       string
		reconciled reconciledSetting
		observed   observation.Result
		want       []SideEffect
	}{
		{
			name: "selected to all discards the observed criteria",
			reconciled: newReconciledSetting(setting.RepositorySettingUnit(setting.AllowedActions), selected.Setting(setting.RepositorySettingUnit(setting.AllowedActions)),
				setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)),
			observed: selected,
			want:     []SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Observed(setting.SelectedActionsCriteriaValue(criteria))}},
		},
		{
			// 値を保つ取得条件はテスト用の事実の一般規則のテストにないため、実在の事実で確かめる。
			// 非公開リポジトリにして、Default setup の副作用と切り分ける
			name:       "disabling actions with selected policy has no side effect because GitHub keeps the criteria",
			reconciled: newReconciledSetting(setting.RepositorySettingUnit(setting.ActionsEnabled), selected.Setting(setting.RepositorySettingUnit(setting.ActionsEnabled)), setting.BoolValue(false)),
			observed:   selectedOnPrivateRepository,
			want:       nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unaffected := sideEffects(tc.reconciled, tc.observed, []reconciledSetting{tc.reconciled}, settingdef.All())
			if !reflect.DeepEqual(got, tc.want) || unaffected != nil {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, tc.want)
			}
		})
	}
}

// TestSideEffects_DependabotAlerts は、観測しない設定の副作用と値を変える副作用の実在の事実が、副作用の判断に届くことを確かめる。
// どちらの一般規則もテスト用の事実で確かめる。
//
//trace:checks FR-007 FR-010 INV-001
func TestSideEffects_DependabotAlerts(t *testing.T) {
	t.Run("disabling alerts disables the dependency graph and the undeclared enabled security updates", func(t *testing.T) {
		observed := observationtest.ResultOf(
			observationtest.Setting(setting.DependabotAlerts, setting.BoolValue(true)),
			observationtest.Setting(setting.DependabotSecurityUpdates, setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled)),
		)
		reconciled := newReconciledSetting(setting.RepositorySettingUnit(setting.DependabotAlerts), observed.Setting(setting.RepositorySettingUnit(setting.DependabotAlerts)), setting.BoolValue(false))
		want := []SideEffect{
			{Kind: settingdef.SideEffectDependencyGraphDisabled},
			{Kind: settingdef.SideEffectDependabotSecurityUpdatesDisabled, Observed: observation.Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled))},
		}
		if got, unaffected := sideEffects(reconciled, observed, []reconciledSetting{reconciled}, settingdef.All()); !reflect.DeepEqual(got, want) || unaffected != nil {
			t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, want)
		}
	})
}

// TestSideEffects_ReviewerSet は、担当者をすべて外す変更予定の副作用を、同じ Environment で宣言した自己承認の禁止が止め、
// ほかの Environment の宣言は止めないことを、Environment の名前の大文字と小文字が違う固有の入力を含めて確かめる。
// 値を変える副作用の一般規則はテスト用の事実で確かめる。
//
//trace:checks INV-003
func TestSideEffects_ReviewerSet(t *testing.T) {
	unit := setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, mustEnvironmentName(t, "production"))
	octocat := setting.Reviewer{Type: setting.ReviewerUser, ID: 583231}
	observed := observationtest.ResultOf(observationtest.Environments(observation.Environment{
		Name: "production", Protection: protectedByRule(setting.RequiredReviewers{Reviewers: []setting.Reviewer{octocat}}, true),
	}))
	declaredPreventSelfReview := func(t *testing.T, environment string) reconciledSetting {
		return reconciledSetting{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, mustEnvironmentName(t, environment)), Desired: setting.BoolValue(false)}
	}
	cases := []struct {
		name        string
		environment string
		want        []SideEffect
	}{
		{name: "removing every reviewer with prevent_self_review declared in the same environment is a change of a managed setting, not a side effect", environment: "Production"},
		{
			name: "prevent_self_review declared in another environment does not stop the side effect", environment: "staging",
			want: []SideEffect{{Kind: settingdef.SideEffectPreventSelfReviewDiscarded, Observed: observation.Observed(setting.BoolValue(true))}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reconciled := newReconciledSetting(unit, observed.Setting(unit), setting.ReviewerSetValue(setting.ReviewerSetOf(nil)))
			settings := []reconciledSetting{reconciled, declaredPreventSelfReview(t, tc.environment)}
			if got, unaffected := sideEffects(reconciled, observed, settings, settingdef.All()); !reflect.DeepEqual(got, tc.want) || unaffected != nil {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, tc.want)
			}
		})
	}
}

// TestSideEffects_EnvironmentDeletion は、Environment の削除の変更予定に、一緒に消える変数と Secret の副作用を、
// 計画時に一つ以上を観測した種類だけ、変数、Secret の順に添えることを確かめる。
//
//trace:checks FR-007 INV-001
func TestSideEffects_EnvironmentDeletion(t *testing.T) {
	unit := setting.EnvironmentUnit(mustEnvironmentName(t, "production"))
	variables := []observation.Variable{{Name: "REGION", Value: "eu"}}
	secrets := []observation.EnvironmentSecret{{Name: "TOKEN", UpdatedAt: "2026-01-02T03:04:05Z"}}
	variablesDeleted, secretsDeleted := SideEffect{Kind: settingdef.SideEffectEnvironmentVariablesDeleted}, SideEffect{Kind: settingdef.SideEffectEnvironmentSecretsDeleted}
	deletion := func(loss *EnvironmentDeletionLoss) reconciledSetting {
		return reconciledSetting{Unit: unit, Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), Result: Mismatch, EnvironmentDeletionLoss: loss}
	}
	cases := []struct {
		name       string
		reconciled reconciledSetting
		want       []SideEffect
	}{
		{name: "deletion losing only variables deletes the variables", reconciled: deletion(&EnvironmentDeletionLoss{Variables: variables}), want: []SideEffect{variablesDeleted}},
		{name: "deletion losing only secrets deletes the secrets", reconciled: deletion(&EnvironmentDeletionLoss{Secrets: secrets}), want: []SideEffect{secretsDeleted}},
		{name: "deletion losing both deletes the variables and then the secrets", reconciled: deletion(&EnvironmentDeletionLoss{Variables: variables, Secrets: secrets}), want: []SideEffect{variablesDeleted, secretsDeleted}},
		{name: "deletion losing neither has no side effect", reconciled: deletion(&EnvironmentDeletionLoss{Variables: []observation.Variable{}, Secrets: []observation.EnvironmentSecret{}})},
		{name: "deletion that is not applicable has no loss and no side effect", reconciled: deletion(nil)},
	}
	// 変数と Secret を読んだ観測を渡し、副作用を観測からではなく計画の EnvironmentDeletionLoss から決めることを確かめる
	observed := observationtest.ResultOf(observationtest.Environments(
		readForDeletionLoss(observation.Environment{Name: "production", Protection: unprotected()}, variables, secrets...),
	))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unaffected := sideEffects(tc.reconciled, observed, []reconciledSetting{tc.reconciled}, settingdef.All())
			if !reflect.DeepEqual(got, tc.want) || unaffected != nil {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, tc.want)
			}
		})
	}
}

// TestSettingPlan_SideEffectSetting は、副作用が及ぶ設定のうち reco が観測するものを、変更予定と同じ Environment の名前を引き継いで識別にすることを確かめる。
func TestSettingPlan_SideEffectSetting(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	repositoryPlan := SettingPlan{Unit: setting.RepositorySettingUnit(setting.DependabotAlerts)}
	environmentPlan := SettingPlan{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, production)}
	cases := []struct {
		name   string
		plan   SettingPlan
		kind   settingdef.SideEffectKind
		want   setting.Unit
		wantOK bool
	}{
		{name: "observed setting of the repository is identified without an environment", plan: repositoryPlan, kind: settingdef.SideEffectDependabotSecurityUpdatesDisabled, want: setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), wantOK: true},
		{name: "setting in an environment is identified with the environment of the plan", plan: environmentPlan, kind: settingdef.SideEffectPreventSelfReviewDiscarded, want: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, production), wantOK: true},
		{name: "repository setting does not take the environment of the plan", plan: environmentPlan, kind: settingdef.SideEffectSelectedActionsDiscarded, want: setting.RepositorySettingUnit(setting.SelectedActions), wantOK: true},
		{name: "dependency graph is not observed", plan: repositoryPlan, kind: settingdef.SideEffectDependencyGraphEnabled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tc.plan.SideEffectSetting(SideEffect{Kind: tc.kind})
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("SideEffectSetting() = %+v, %t, want %+v, %t", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

// TestSideEffects_UnobservedSetting は、観測しない設定の副作用の一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki を有効にすると Dependency graph が有効になる。
func TestSideEffects_UnobservedSetting(t *testing.T) {
	definitions := settingdef.Definitions{UnobservedSideEffects: []settingdef.UnobservedSideEffect{
		{Kind: settingdef.SideEffectDependencyGraphEnabled, Cause: setting.HasWiki, Desired: setting.BoolValue(true)},
	}}
	wiki := setting.RepositorySettingUnit(setting.HasWiki)
	cases := []struct {
		name string
		in   reconciledSetting
		want []SideEffect
	}{
		{name: "mismatch to the desired value of the fact has the side effect", in: newReconciledSetting(wiki, observation.Observed(setting.BoolValue(false)), setting.BoolValue(true)), want: []SideEffect{{Kind: settingdef.SideEffectDependencyGraphEnabled}}},
		{name: "mismatch to another value has no side effect", in: newReconciledSetting(wiki, observation.Observed(setting.BoolValue(true)), setting.BoolValue(false))},
		{name: "not comparable has no side effect", in: newReconciledSetting(wiki, observation.Unavailable[setting.Value](observation.UnverifiableNotReturned), setting.BoolValue(true))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unaffected := sideEffects(tc.in, observation.Result{}, []reconciledSetting{tc.in}, definitions)
			if !reflect.DeepEqual(got, tc.want) || unaffected != nil {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, tc.want)
			}
		})
	}
}

// TestSideEffects_ValueChanged は、値を変える副作用の一般規則を、テスト用の事実で確かめる。
// テスト用の事実は、Issues を無効にすると Wiki と Private vulnerability reporting が無効になり、Environment の管理者による迂回を無効にすると同じ Environment の自己承認の禁止が無効になる。
// Private vulnerability reporting は、観測が公開範囲の理由を作れる設定として使う。
func TestSideEffects_ValueChanged(t *testing.T) {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	kept := settingdef.RequiresValue(enabled)
	kind := settingdef.SideEffectPushProtectionDisabled
	definitions := settingdef.Definitions{ValueSideEffects: []settingdef.ValueSideEffect{
		settingdef.ValueChangedOutside(kind, setting.HasIssues, kept, setting.HasWiki, disabled),
		settingdef.ValueChangedOutside(kind, setting.HasIssues, kept, setting.PrivateVulnerabilityReportingEnabled, disabled),
		settingdef.ValueChangedOutside(kind, setting.EnvironmentAdminBypass, kept, setting.EnvironmentPreventSelfReview, disabled),
	}}
	issues := func(observed, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.HasIssues), observation.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	reporting := func(observed bool) observationtest.Option {
		return observationtest.Setting(setting.PrivateVulnerabilityReportingEnabled, setting.BoolValue(observed))
	}
	resultOf := func(wiki observationtest.Option) observation.Result {
		return observationtest.ResultOf(wiki, reporting(false))
	}
	reportingUnaffected := SettingExpectedUnaffected{Key: setting.PrivateVulnerabilityReportingEnabled, Observed: observation.Observed(disabled)}
	cases := []struct {
		name           string
		in             reconciledSetting
		declared       []reconciledSetting
		observed       observation.Result
		want           []SideEffect
		wantUnaffected []SettingExpectedUnaffected
	}{
		{
			name: "affected setting observed as after the side effect is a setting expected unaffected", in: issues(true, false), observed: resultOf(observationtest.Setting(setting.HasWiki, disabled)),
			wantUnaffected: []SettingExpectedUnaffected{{Key: setting.HasWiki, Observed: observation.Observed(disabled)}, reportingUnaffected},
		},
		{
			name: "affected setting observed as another value has the side effect with the value", in: issues(true, false), observed: resultOf(observationtest.Setting(setting.HasWiki, enabled)),
			want: []SideEffect{{Kind: kind, Observed: observation.Observed(enabled)}}, wantUnaffected: []SettingExpectedUnaffected{reportingUnaffected},
		},
		{
			name: "affected setting of an unknown value may change", in: issues(true, false), observed: resultOf(observationtest.Unavailable(setting.HasWiki, observation.UnverifiableUnknownValue)),
			want: []SideEffect{{Kind: kind, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)}}, wantUnaffected: []SettingExpectedUnaffected{reportingUnaffected},
		},
		{
			name: "affected setting not returned may change", in: issues(true, false), observed: resultOf(observationtest.Unavailable(setting.HasWiki, observation.UnverifiableNotReturned)),
			want: []SideEffect{{Kind: kind, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)}}, wantUnaffected: []SettingExpectedUnaffected{reportingUnaffected},
		},
		{
			name: "affected setting unavailable for the visibility has neither", in: issues(true, false),
			observed:       observationtest.ResultOf(observationtest.Setting(setting.HasWiki, disabled), observationtest.Unavailable(setting.PrivateVulnerabilityReportingEnabled, observation.RepositoryVisibility(repository.VisibilityPrivate))),
			wantUnaffected: []SettingExpectedUnaffected{{Key: setting.HasWiki, Observed: observation.Observed(disabled)}},
		},
		{
			name: "declared affected setting is a change of a managed setting", in: issues(true, false), observed: resultOf(observationtest.Setting(setting.HasWiki, enabled)),
			declared: []reconciledSetting{newReconciledSetting(setting.RepositorySettingUnit(setting.HasWiki), observation.Observed(enabled), disabled)}, wantUnaffected: []SettingExpectedUnaffected{reportingUnaffected},
		},
		{name: "cause kept in the kept state has neither", in: issues(false, true), observed: resultOf(observationtest.Setting(setting.HasWiki, enabled))},
		{name: "not comparable cause has neither", in: newReconciledSetting(setting.RepositorySettingUnit(setting.HasIssues), observation.Unavailable[setting.Value](observation.UnverifiableNotReturned), disabled)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unaffected := sideEffects(tc.in, tc.observed, append([]reconciledSetting{tc.in}, tc.declared...), definitions)
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(unaffected, tc.wantUnaffected) {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, %+v", got, unaffected, tc.want, tc.wantUnaffected)
			}
		})
	}

	t.Run("affected setting in an environment is the setting in the same environment", func(t *testing.T) {
		production := mustEnvironmentName(t, "production")
		observed := observationtest.ResultOf(observationtest.Environments(
			observation.Environment{Name: "production", Protection: protectedByRule(setting.RequiredReviewers{}, true)},
			observation.Environment{Name: "staging", Protection: protectedByRule(setting.RequiredReviewers{}, false)},
		))
		in := newReconciledSetting(setting.EnvironmentSettingUnit(setting.EnvironmentAdminBypass, production), observation.Observed(enabled), disabled)
		want := []SideEffect{{Kind: kind, Observed: observation.Observed(enabled)}}
		if got, unaffected := sideEffects(in, observed, []reconciledSetting{in}, definitions); !reflect.DeepEqual(got, want) || unaffected != nil {
			t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, want)
		}
	})

	// 起こす設定を観測できたリポジトリの取得が作らない理由を、副作用の有無のどちらにも倒さずに止める
	absentAdminBypass := newReconciledSetting(setting.EnvironmentSettingUnit(setting.EnvironmentAdminBypass, mustEnvironmentName(t, "production")), observation.Observed(enabled), disabled)
	panics := []struct {
		name     string
		in       reconciledSetting
		observed observation.Result
	}{
		{name: "affected setting unavailable for an uninterpreted name panics", in: issues(true, false), observed: resultOf(observationtest.Unavailable(setting.HasWiki, observation.UnverifiableExistenceUnknown))},
		{name: "affected setting unavailable for a retrieval condition other than the visibility panics", in: absentAdminBypass, observed: observationtest.ResultOf(observationtest.Environments())},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.in
			defer func() {
				if recover() == nil {
					t.Error("sideEffects() did not panic")
				}
			}()
			sideEffects(in, tc.observed, []reconciledSetting{in}, definitions)
		})
	}
}

// TestSideEffects_Discarded は、取得条件の外で捨てる副作用の一般規則を、テスト用の事実で確かめる。
// テスト用の事実は、Actions 許可ポリシーが selected のあいだだけ Wiki を観測でき、selected でなくすると GitHub が Wiki の値を捨てる。
// ポリシーの観測不能の理由は、観測が作れる上位の設定 (Actions の有効状態) で作る。
func TestSideEffects_Discarded(t *testing.T) {
	selected := setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)
	all := setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)
	kind := settingdef.SideEffectSelectedActionsDiscarded
	definitions := settingdef.Definitions{UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{
		settingdef.DiscardedOutside(setting.HasWiki, setting.AllowedActions, settingdef.RequiresValue(selected), kind),
	}}
	policy := setting.RepositorySettingUnit(setting.AllowedActions)
	unavailablePolicy := func(reason observation.UnavailableReason) reconciledSetting {
		return newReconciledSetting(policy, observation.Unavailable[setting.Value](reason), all)
	}
	wiki := observation.Observed(setting.BoolValue(true))
	observed := observationtest.ResultOf(observationtest.Setting(setting.HasWiki, setting.BoolValue(true)))
	cases := []struct {
		name     string
		in       reconciledSetting
		declared []reconciledSetting
		want     []SideEffect
	}{
		{name: "leaving the required state discards the lower setting with its observation", in: newReconciledSetting(policy, observation.Observed(selected), all), want: []SideEffect{{Kind: kind, Observed: wiki}}},
		{name: "observed outside the required state has nothing to discard", in: newReconciledSetting(policy, observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly)), all)},
		{name: "entering the required state discards nothing", in: newReconciledSetting(policy, observation.Observed(all), selected)},
		{name: "unavailable because of the upper setting state may discard the lower setting", in: unavailablePolicy(observation.UpperSettingState(setting.ActionsEnabled)), want: []SideEffect{{Kind: kind, Observed: wiki}}},
		{name: "unknown value discards nothing because the change is not applicable", in: unavailablePolicy(observation.UnverifiableUnknownValue)},
		{name: "value not returned discards nothing because the change is not applicable", in: unavailablePolicy(observation.UnverifiableNotReturned)},
		{name: "unavailable for the visibility discards nothing because the change is not applicable", in: unavailablePolicy(observation.RepositoryVisibility(repository.VisibilityPrivate))},
		{
			name: "declared lower setting is a change of a managed setting", in: newReconciledSetting(policy, observation.Observed(selected), all),
			declared: []reconciledSetting{newReconciledSetting(setting.RepositorySettingUnit(setting.HasWiki), wiki, setting.BoolValue(false))},
		},
		{name: "match discards nothing", in: newReconciledSetting(policy, observation.Observed(all), all)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unaffected := sideEffects(tc.in, observed, append([]reconciledSetting{tc.in}, tc.declared...), definitions)
			if !reflect.DeepEqual(got, tc.want) || unaffected != nil {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, tc.want)
			}
		})
	}

	// 上位の設定の取得が作らない理由を、捨てる値の有無のどちらにも倒さずに止める
	for _, reason := range []observation.UnavailableReason{observation.UnverifiableExistenceUnknown, observation.ParentExistence(setting.EnvironmentResource)} {
		t.Run("unavailable for an unexpected reason panics", func(t *testing.T) {
			in := unavailablePolicy(reason)
			defer func() {
				if recover() == nil {
					t.Errorf("sideEffects() did not panic for %v", reason)
				}
			}()
			sideEffects(in, observed, []reconciledSetting{in}, definitions)
		})
	}
}

// TestSideEffects_Concatenation は、三つの形を持つ起こす設定の副作用を、観測しない設定、値を変える副作用、捨てる副作用の順に連結することを確かめる。
func TestSideEffects_Concatenation(t *testing.T) {
	selected := setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)
	all := setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)
	definitions := settingdef.Definitions{
		UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{
			settingdef.DiscardedOutside(setting.HasWiki, setting.AllowedActions, settingdef.RequiresValue(selected), settingdef.SideEffectSelectedActionsDiscarded),
		},
		ValueSideEffects: []settingdef.ValueSideEffect{
			settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.AllowedActions, settingdef.RequiresValue(selected), setting.HasIssues, setting.BoolValue(false)),
		},
		UnobservedSideEffects: []settingdef.UnobservedSideEffect{{Kind: settingdef.SideEffectDependencyGraphEnabled, Cause: setting.AllowedActions, Desired: all}},
	}
	observed := observationtest.ResultOf(observationtest.Setting(setting.HasWiki, setting.BoolValue(true)), observationtest.Setting(setting.HasIssues, setting.BoolValue(true)))
	in := newReconciledSetting(setting.RepositorySettingUnit(setting.AllowedActions), observation.Observed(selected), all)
	want := []SideEffect{
		{Kind: settingdef.SideEffectDependencyGraphEnabled},
		{Kind: settingdef.SideEffectPushProtectionDisabled, Observed: observation.Observed(setting.BoolValue(true))},
		{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Observed(setting.BoolValue(true))},
	}
	if got, unaffected := sideEffects(in, observed, []reconciledSetting{in}, definitions); !reflect.DeepEqual(got, want) || unaffected != nil {
		t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, want)
	}
}
