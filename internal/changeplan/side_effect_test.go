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

//trace:checks FR-007 INV-001
func TestSideEffects(t *testing.T) {
	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: false, PatternsAllowed: []string{"example/*"}}
	policyValue := setting.AllowedActionsPolicyValue
	notInUse := func(policy setting.AllowedActionsPolicy) observation.Result {
		return observationtest.ResultOf(observationtest.ActionsAllowing(observation.Observed(policy), observation.Observed(false)))
	}
	selectedActions := observationtest.ActionsSelecting(observation.Observed(criteria), observation.Observed(false))
	selected := observationtest.ResultOf(selectedActions)
	selectedOnPrivateRepository := observationtest.ResultOf(selectedActions, observationtest.DefaultSetupUnavailable(observation.RepositoryVisibility(repository.VisibilityPrivate)))
	disabled := observationtest.ResultOf(observationtest.ActionsDisabled())
	unknownPolicy := observationtest.ResultOf(observationtest.ActionsAllowing(observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableUnknownValue), observation.Observed(false)))
	notReturnedPolicy := observationtest.ResultOf(observationtest.ActionsAllowing(observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableNotReturned), observation.Observed(false)))
	// policyPlan は、observed を計画時に観測して期待値を desired とした、照合した Actions 許可ポリシーを作る。
	policyPlan := func(observed observation.Result, desired setting.AllowedActionsPolicy) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.AllowedActions), observed.Setting(setting.RepositorySettingUnit(setting.AllowedActions)), policyValue(desired))
	}
	cases := []struct {
		name       string
		reconciled reconciledSetting
		observed   observation.Result
		want       []SideEffect
	}{
		{
			name:       "selected to all discards the observed criteria",
			reconciled: policyPlan(selected, setting.AllowedActionsAll),
			observed:   selected,
			want:       []SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Observed(setting.SelectedActionsCriteriaValue(criteria))}},
		},
		{
			name:       "selected to local_only discards the observed criteria",
			reconciled: policyPlan(selected, setting.AllowedActionsLocalOnly),
			observed:   selected,
			want:       []SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Observed(setting.SelectedActionsCriteriaValue(criteria))}},
		},
		{
			name:       "disabled to all may discard the criteria that cannot be observed",
			reconciled: policyPlan(disabled, setting.AllowedActionsAll),
			observed:   disabled,
			want:       []SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))}},
		},
		{
			name:       "unknown policy to all has no side effect because the change is not applicable",
			reconciled: policyPlan(unknownPolicy, setting.AllowedActionsAll),
			observed:   unknownPolicy,
			want:       nil,
		},
		{
			name:       "policy not returned to all has no side effect because the change is not applicable",
			reconciled: policyPlan(notReturnedPolicy, setting.AllowedActionsAll),
			observed:   notReturnedPolicy,
			want:       nil,
		},
		{
			name:       "all to local_only has no side effect because no criteria exist",
			reconciled: policyPlan(notInUse(setting.AllowedActionsAll), setting.AllowedActionsLocalOnly),
			observed:   notInUse(setting.AllowedActionsAll),
			want:       nil,
		},
		{
			name:       "disabled to selected has no side effect because the declared criteria replace them",
			reconciled: policyPlan(disabled, setting.AllowedActionsSelected),
			observed:   disabled,
			want:       nil,
		},
		{
			// 非公開リポジトリにして、Default setup の副作用 (TestSideEffects_ActionsEnabled) と切り分ける
			name:       "disabling actions with selected policy has no side effect because GitHub keeps the criteria",
			reconciled: newReconciledSetting(setting.RepositorySettingUnit(setting.ActionsEnabled), selected.Setting(setting.RepositorySettingUnit(setting.ActionsEnabled)), setting.BoolValue(false)),
			observed:   selectedOnPrivateRepository,
			want:       nil,
		},
		{
			name:       "criteria change has no side effect",
			reconciled: newReconciledSetting(setting.RepositorySettingUnit(setting.SelectedActions), selected.Setting(setting.RepositorySettingUnit(setting.SelectedActions)), setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{})),
			observed:   selected,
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

//trace:checks FR-007 FR-010 INV-001
func TestSideEffects_DependabotAlerts(t *testing.T) {
	observationOf := func(alerts bool, updates setting.DependabotSecurityUpdatesState) observation.Result {
		return observationtest.ResultOf(
			observationtest.Setting(setting.DependabotAlerts, setting.BoolValue(alerts)),
			observationtest.Setting(setting.DependabotSecurityUpdates, setting.DependabotSecurityUpdatesValue(updates)),
		)
	}
	updatesValue := func(state setting.DependabotSecurityUpdatesState) observation.SettingObservation[setting.Value] {
		return observation.Observed(setting.DependabotSecurityUpdatesValue(state))
	}
	unknownUpdates := observationtest.ResultOf(
		observationtest.Setting(setting.DependabotAlerts, setting.BoolValue(true)),
		observationtest.Unavailable(setting.DependabotSecurityUpdates, observation.UnverifiableUnknownValue),
	)
	graphDisabled := SideEffect{Kind: settingdef.SideEffectDependencyGraphDisabled}
	cases := []struct {
		name     string
		observed observation.Result
		desired  bool
		// declaresUpdates は、同じリポジトリで dependabot_security_updates を false と宣言するか。
		declaresUpdates bool
		want            []SideEffect
		wantUnaffected  []SettingExpectedUnaffected
	}{
		{
			name:     "enabling alerts enables the dependency graph",
			observed: observationOf(false, setting.DependabotSecurityUpdatesDisabled),
			desired:  true,
			want:     []SideEffect{{Kind: settingdef.SideEffectDependencyGraphEnabled}},
		},
		{
			name:     "disabling alerts disables the dependency graph and the undeclared enabled security updates",
			observed: observationOf(true, setting.DependabotSecurityUpdatesEnabled),
			want:     []SideEffect{graphDisabled, {Kind: settingdef.SideEffectDependabotSecurityUpdatesDisabled, Observed: updatesValue(setting.DependabotSecurityUpdatesEnabled)}},
		},
		{
			name:           "disabling alerts keeps the undeclared disabled security updates as a setting expected unaffected",
			observed:       observationOf(true, setting.DependabotSecurityUpdatesDisabled),
			want:           []SideEffect{graphDisabled},
			wantUnaffected: []SettingExpectedUnaffected{{Key: setting.DependabotSecurityUpdates, Observed: updatesValue(setting.DependabotSecurityUpdatesDisabled)}},
		},
		{
			name:     "disabling alerts may disable the undeclared security updates of an unknown value",
			observed: unknownUpdates,
			want:     []SideEffect{graphDisabled, {Kind: settingdef.SideEffectDependabotSecurityUpdatesDisabled, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)}},
		},
		{
			name:            "disabling alerts leaves declared security updates to the plan",
			observed:        observationOf(true, setting.DependabotSecurityUpdatesEnabled),
			declaresUpdates: true,
			want:            []SideEffect{graphDisabled},
		},
		{
			name:     "matched enabled alerts have neither",
			observed: observationOf(true, setting.DependabotSecurityUpdatesEnabled),
			desired:  true,
		},
		{
			name:     "matched disabled alerts have neither because nothing is updated",
			observed: observationOf(false, setting.DependabotSecurityUpdatesDisabled),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reconciled := newReconciledSetting(setting.RepositorySettingUnit(setting.DependabotAlerts), tc.observed.Setting(setting.RepositorySettingUnit(setting.DependabotAlerts)), setting.BoolValue(tc.desired))
			settings := []reconciledSetting{reconciled}
			if tc.declaresUpdates {
				settings = append(settings, newReconciledSetting(setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), tc.observed.Setting(setting.RepositorySettingUnit(setting.DependabotSecurityUpdates)), setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled)))
			}
			got, unaffected := sideEffects(reconciled, tc.observed, settings, settingdef.All())
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(unaffected, tc.wantUnaffected) {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, %+v", got, unaffected, tc.want, tc.wantUnaffected)
			}
		})
	}
}

//trace:checks FR-007 FR-010 INV-001
func TestSideEffects_SecretScanning(t *testing.T) {
	public := func(enabled, pushProtection bool) observation.Result {
		return observationtest.ResultOf(
			observationtest.Setting(setting.SecretScanningEnabled, setting.BoolValue(enabled)),
			observationtest.Setting(setting.RepositoryPushProtection, setting.BoolValue(pushProtection)),
		)
	}
	private := observationtest.ResultOf(
		observationtest.Unavailable(setting.SecretScanningEnabled, observation.RepositoryVisibility(repository.VisibilityPrivate)),
		observationtest.Unavailable(setting.RepositoryPushProtection, observation.RepositoryVisibility(repository.VisibilityPrivate)),
	)
	unknownPushProtection := observationtest.ResultOf(
		observationtest.Setting(setting.SecretScanningEnabled, setting.BoolValue(true)),
		observationtest.Unavailable(setting.RepositoryPushProtection, observation.UnverifiableUnknownValue),
	)
	pushProtectionNotReturned := observationtest.ResultOf(
		observationtest.Setting(setting.SecretScanningEnabled, setting.BoolValue(true)),
		observationtest.Unavailable(setting.RepositoryPushProtection, observation.UnverifiableNotReturned),
	)
	cases := []struct {
		name     string
		observed observation.Result
		desired  bool
		// declaresPushProtection は、同じリポジトリで secret_scanning_push_protection を false と宣言するか。
		declaresPushProtection bool
		want                   []SideEffect
		wantUnaffected         []SettingExpectedUnaffected
	}{
		{
			name:     "disabling secret scanning disables the undeclared enabled push protection",
			observed: public(true, true),
			want:     []SideEffect{{Kind: settingdef.SideEffectPushProtectionDisabled, Observed: observation.Observed(setting.BoolValue(true))}},
		},
		{
			name:           "disabling secret scanning keeps the undeclared disabled push protection as a setting expected unaffected",
			observed:       public(true, false),
			wantUnaffected: []SettingExpectedUnaffected{{Key: setting.RepositoryPushProtection, Observed: observation.Observed(setting.BoolValue(false))}},
		},
		{
			name:                   "disabling secret scanning leaves declared push protection to the plan",
			observed:               public(true, true),
			declaresPushProtection: true,
		},
		{
			name:     "disabling secret scanning may disable the undeclared push protection of an unknown value",
			observed: unknownPushProtection,
			want:     []SideEffect{{Kind: settingdef.SideEffectPushProtectionDisabled, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)}},
		},
		{
			name:                   "disabling secret scanning leaves declared push protection of an unknown value to the plan",
			observed:               unknownPushProtection,
			declaresPushProtection: true,
		},
		{
			name:     "disabling secret scanning may disable the undeclared push protection not returned",
			observed: pushProtectionNotReturned,
			want:     []SideEffect{{Kind: settingdef.SideEffectPushProtectionDisabled, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)}},
		},
		{
			name:     "enabling secret scanning has neither",
			observed: public(false, false),
			desired:  true,
		},
		{
			name:     "not comparable secret scanning on a private repository has neither because it is not applicable",
			observed: private,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reconciled := newReconciledSetting(setting.RepositorySettingUnit(setting.SecretScanningEnabled), tc.observed.Setting(setting.RepositorySettingUnit(setting.SecretScanningEnabled)), setting.BoolValue(tc.desired))
			settings := []reconciledSetting{reconciled}
			if tc.declaresPushProtection {
				settings = append(settings, newReconciledSetting(setting.RepositorySettingUnit(setting.RepositoryPushProtection), tc.observed.Setting(setting.RepositorySettingUnit(setting.RepositoryPushProtection)), setting.BoolValue(false)))
			}
			got, unaffected := sideEffects(reconciled, tc.observed, settings, settingdef.All())
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(unaffected, tc.wantUnaffected) {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, %+v", got, unaffected, tc.want, tc.wantUnaffected)
			}
		})
	}
}

//trace:checks INV-003
func TestSideEffects_ReviewerSet(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	unit := setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, production)
	octocat := setting.Reviewer{Type: setting.ReviewerUser, ID: 583231}
	protection := func(preventSelfReview bool, reviewers ...setting.Reviewer) observation.EnvironmentProtection {
		return protectedByRule(setting.RequiredReviewers{Reviewers: reviewers}, preventSelfReview)
	}
	observationOf := func(protection observation.EnvironmentProtection) observation.Result {
		return observationtest.ResultOf(observationtest.Environments(observation.Environment{Name: "production", Protection: protection}))
	}
	absent := observationtest.ResultOf(observationtest.Environments())
	preventSelfReviewNotReturned := observation.EnvironmentProtection{
		WaitTimer: observation.Observed(0), ReviewerSet: observation.Observed(setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{octocat}})),
		PreventSelfReview: observation.Unavailable[bool](observation.UnverifiableNotReturned),
	}
	none := setting.ReviewerSetValue(setting.ReviewerSetOf(nil))
	one := setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{octocat}))
	preventSelfReviewDiscarded := []SideEffect{{Kind: settingdef.SideEffectPreventSelfReviewDiscarded, Observed: observation.Observed(setting.BoolValue(true))}}
	preventSelfReviewUnaffected := []SettingExpectedUnaffected{{Key: setting.EnvironmentPreventSelfReview, Observed: observation.Observed(setting.BoolValue(false))}}
	declaredPreventSelfReview := func(t *testing.T, environment string) reconciledSetting {
		return reconciledSetting{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, mustEnvironmentName(t, environment)), Desired: setting.BoolValue(false)}
	}
	cases := []struct {
		name           string
		observed       observation.Result
		desired        setting.Value
		others         func(t *testing.T) []reconciledSetting
		want           []SideEffect
		wantUnaffected []SettingExpectedUnaffected
	}{
		{name: "removing every reviewer discards prevent_self_review that is true", observed: observationOf(protection(true, octocat)), desired: none, want: preventSelfReviewDiscarded},
		{
			name: "removing every reviewer expects prevent_self_review that is false to stay unaffected", observed: observationOf(protection(false, octocat)), desired: none,
			wantUnaffected: preventSelfReviewUnaffected,
		},
		{
			name: "removing every reviewer with prevent_self_review declared in the same environment is a change of a managed setting, not a side effect", observed: observationOf(protection(true, octocat)), desired: none,
			others: func(t *testing.T) []reconciledSetting {
				return []reconciledSetting{declaredPreventSelfReview(t, "Production")}
			},
		},
		{
			name: "prevent_self_review declared in another environment does not stop the side effect", observed: observationOf(protection(true, octocat)), desired: none,
			others: func(t *testing.T) []reconciledSetting {
				return []reconciledSetting{declaredPreventSelfReview(t, "staging")}
			},
			want: preventSelfReviewDiscarded,
		},
		{
			// 値を観測できないことは、失われないことを意味しない
			name: "removing every reviewer may discard prevent_self_review that was not returned", observed: observationOf(preventSelfReviewNotReturned), desired: none,
			want: []SideEffect{{Kind: settingdef.SideEffectPreventSelfReviewDiscarded, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)}},
		},
		{name: "keeping a reviewer has no side effect when prevent_self_review is true", observed: observationOf(protection(true, octocat)), desired: one},
		{name: "emptying a protection rule without reviewers discards prevent_self_review that is true", observed: observationOf(protection(true)), desired: none, want: preventSelfReviewDiscarded},
		{name: "environment without a protection rule matches no reviewers and has no side effect", observed: observationOf(unprotected()), desired: none},
		{name: "absent environment has no side effect", observed: absent, desired: none},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reconciled := newReconciledSetting(unit, tc.observed.Setting(unit), tc.desired)
			settings := []reconciledSetting{reconciled}
			if tc.others != nil {
				settings = append(settings, tc.others(t)...)
			}
			got, unaffected := sideEffects(reconciled, tc.observed, settings, settingdef.All())
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(unaffected, tc.wantUnaffected) {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, %+v", got, unaffected, tc.want, tc.wantUnaffected)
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

// TestSideEffects_CodeScanningDefaultSetup は、構成済みの Default setup を未構成にする変更予定だけが、
// 解析する言語、Query suite、Threat model の保存値を失わせる副作用を持つことを確かめる (Security の設計の適用可能性と副作用)。
//
//trace:checks FR-007 INV-001
func TestSideEffects_CodeScanningDefaultSetup(t *testing.T) {
	configured := observationtest.ResultOf(observationtest.DefaultSetupConfigured(
		observation.Observed([]string{"go", "actions"}), observation.Observed(setting.CodeScanningQuerySuiteExtended), observation.Observed(setting.CodeScanningThreatModelRemoteAndLocal),
	))
	unknownQuerySuite := observationtest.ResultOf(observationtest.DefaultSetupConfigured(
		observation.Observed([]string{"go"}), observation.Unavailable[setting.CodeScanningQuerySuite](observation.UnverifiableUnknownValue), observation.Observed(setting.CodeScanningThreatModelRemote),
	))
	notConfigured := observationtest.ResultOf(observationtest.DefaultSetupNotConfigured())
	private := observationtest.ResultOf(observationtest.DefaultSetupUnavailable(observation.RepositoryVisibility(repository.VisibilityPrivate)))
	statePlan := func(observed observation.Result, desired setting.CodeScanningDefaultSetupState) reconciledSetting {
		unit := setting.RepositorySettingUnit(setting.DefaultSetupState)
		return newReconciledSetting(unit, observed.Setting(unit), setting.CodeScanningDefaultSetupStateValue(desired))
	}
	cases := []struct {
		name       string
		reconciled reconciledSetting
		observed   observation.Result
		want       []SideEffect
	}{
		{
			name:       "configured to not configured discards the languages, the query suite and the threat model in this order",
			reconciled: statePlan(configured, setting.CodeScanningDefaultSetupNotConfigured),
			observed:   configured,
			want: []SideEffect{
				{Kind: settingdef.SideEffectDefaultSetupLanguagesDiscarded, Observed: observation.Observed(setting.CodeScanningLanguagesValue([]string{"go", "actions"}))},
				{Kind: settingdef.SideEffectDefaultSetupQuerySuiteDiscarded, Observed: observation.Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended))},
				{Kind: settingdef.SideEffectDefaultSetupThreatModelDiscarded, Observed: observation.Observed(setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal))},
			},
		},
		{
			name:       "unknown query suite is discarded without its value",
			reconciled: statePlan(unknownQuerySuite, setting.CodeScanningDefaultSetupNotConfigured),
			observed:   unknownQuerySuite,
			want: []SideEffect{
				{Kind: settingdef.SideEffectDefaultSetupLanguagesDiscarded, Observed: observation.Observed(setting.CodeScanningLanguagesValue([]string{"go"}))},
				{Kind: settingdef.SideEffectDefaultSetupQuerySuiteDiscarded, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)},
				{Kind: settingdef.SideEffectDefaultSetupThreatModelDiscarded, Observed: observation.Observed(setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemote))},
			},
		},
		{
			name:       "not configured to configured has no side effect because nothing is stored",
			reconciled: statePlan(notConfigured, setting.CodeScanningDefaultSetupConfigured),
			observed:   notConfigured,
			want:       nil,
		},
		{
			name:       "state not comparable on a private repository has no side effect because the change is not applicable",
			reconciled: statePlan(private, setting.CodeScanningDefaultSetupNotConfigured),
			observed:   private,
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

// TestSideEffects_ActionsEnabled は、Actions を無効にする変更予定が、公開リポジトリで宣言していない Default setup の状態を、
// 構成済みか知らない値なら未構成として扱われる副作用にし、未構成なら副作用を示さなかった設定にすることを確かめる (Actions の設計の適用可能性と副作用)。
//
//trace:checks FR-007
func TestSideEffects_ActionsEnabled(t *testing.T) {
	// 状態以外の三つの設定は、ここでは読まない
	configured := observationtest.ResultOf(observationtest.DefaultSetupConfigured(observation.Observed([]string{"go"}), observation.Observed(setting.CodeScanningQuerySuiteDefault), observation.Observed(setting.CodeScanningThreatModelRemote)))
	notConfigured := observationtest.ResultOf(observationtest.DefaultSetupNotConfigured())
	unknown := observationtest.ResultOf(observationtest.DefaultSetupUnavailable(observation.UnverifiableUnknownValue))
	notReturned := observationtest.ResultOf(observationtest.DefaultSetupUnavailable(observation.UnverifiableNotReturned))
	private := observationtest.ResultOf(observationtest.DefaultSetupUnavailable(observation.RepositoryVisibility(repository.VisibilityPrivate)))
	enabled := func(observed, desired bool) reconciledSetting {
		unit := setting.RepositorySettingUnit(setting.ActionsEnabled)
		return newReconciledSetting(unit, observation.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	declaredState := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)),
		Desired: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured), Result: Mismatch,
	}
	cases := []struct {
		name           string
		reconciled     reconciledSetting
		observed       observation.Result
		declared       []reconciledSetting
		want           []SideEffect
		wantUnaffected []SettingExpectedUnaffected
	}{
		{
			name: "disabling actions treats the configured default setup as not configured", reconciled: enabled(true, false), observed: configured,
			want: []SideEffect{{Kind: settingdef.SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))}},
		},
		{
			name: "disabling actions may treat the default setup of an unknown state as not configured", reconciled: enabled(true, false), observed: unknown,
			want: []SideEffect{{Kind: settingdef.SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)}},
		},
		{
			name: "disabling actions may treat the default setup whose state was not returned as not configured", reconciled: enabled(true, false), observed: notReturned,
			want: []SideEffect{{Kind: settingdef.SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)}},
		},
		{
			name: "disabling actions keeps the not configured default setup as a setting expected unaffected", reconciled: enabled(true, false), observed: notConfigured,
			wantUnaffected: []SettingExpectedUnaffected{{Key: setting.DefaultSetupState, Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured))}},
		},
		{name: "disabling actions on a private repository has neither because reco does not observe the default setup", reconciled: enabled(true, false), observed: private},
		{name: "disabling actions leaves the declared default setup state to the plan", reconciled: enabled(true, false), observed: configured, declared: []reconciledSetting{declaredState}},
		{name: "enabling actions has neither", reconciled: enabled(false, true), observed: configured},
		{name: "matched disabled actions have neither because nothing is updated", reconciled: enabled(false, false), observed: configured},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unaffected := sideEffects(tc.reconciled, tc.observed, append([]reconciledSetting{tc.reconciled}, tc.declared...), settingdef.All())
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(unaffected, tc.wantUnaffected) {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, %+v", got, unaffected, tc.want, tc.wantUnaffected)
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
