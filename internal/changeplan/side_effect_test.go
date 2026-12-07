package changeplan

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-007 INV-001
func TestSideEffects(t *testing.T) {
	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: false, PatternsAllowed: []string{"example/*"}}
	policyValue := setting.AllowedActionsPolicyValue
	notInUse := func(policy setting.AllowedActionsPolicy) observation.Result {
		return observation.Result{ActionsPermissions: &observation.ActionsPermissions{
			Enabled: true, AllowedActions: observation.Observed(policy), SelectedActions: observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.AllowedActions)),
		}}
	}
	selected := observation.Result{ActionsPermissions: &observation.ActionsPermissions{
		Enabled: true, AllowedActions: observation.Observed(setting.AllowedActionsSelected), SelectedActions: observation.Observed(criteria),
	}}
	selectedOnPrivateRepository := selected
	selectedOnPrivateRepository.CodeScanningDefaultSetup = &observation.CodeScanningDefaultSetup{State: observation.Unavailable[setting.CodeScanningDefaultSetupState](observation.RepositoryVisibility(observation.VisibilityPrivate))}
	disabled := observation.Result{ActionsPermissions: &observation.ActionsPermissions{
		AllowedActions:  observation.Unavailable[setting.AllowedActionsPolicy](observation.UpperSettingState(setting.ActionsEnabled)),
		SelectedActions: observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.ActionsEnabled)),
	}}
	unknownPolicy := observation.Result{ActionsPermissions: &observation.ActionsPermissions{
		Enabled: true, AllowedActions: observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableUnknownValue),
		SelectedActions: observation.Unavailable[setting.SelectedActionsCriteria](observation.UnverifiableUnknownValue),
	}}
	notReturnedPolicy := observation.Result{ActionsPermissions: &observation.ActionsPermissions{
		Enabled: true, AllowedActions: observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableNotReturned),
		SelectedActions: observation.Unavailable[setting.SelectedActionsCriteria](observation.UnverifiableNotReturned),
	}}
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
			want:       []SideEffect{{Kind: SideEffectSelectedActionsDiscarded, Observed: observation.Observed(setting.SelectedActionsCriteriaValue(criteria))}},
		},
		{
			name:       "selected to local_only discards the observed criteria",
			reconciled: policyPlan(selected, setting.AllowedActionsLocalOnly),
			observed:   selected,
			want:       []SideEffect{{Kind: SideEffectSelectedActionsDiscarded, Observed: observation.Observed(setting.SelectedActionsCriteriaValue(criteria))}},
		},
		{
			name:       "disabled to all may discard the criteria that cannot be observed",
			reconciled: policyPlan(disabled, setting.AllowedActionsAll),
			observed:   disabled,
			want:       []SideEffect{{Kind: SideEffectSelectedActionsDiscarded, Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))}},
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
			got, unaffected := sideEffects(tc.reconciled, tc.observed, []reconciledSetting{tc.reconciled})
			if !reflect.DeepEqual(got, tc.want) || unaffected != nil {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, tc.want)
			}
		})
	}
}

//trace:checks FR-007 FR-010 INV-001
func TestSideEffects_DependabotAlerts(t *testing.T) {
	observationOf := func(alerts bool, updates setting.DependabotSecurityUpdatesState) observation.Result {
		return observation.Result{Dependabot: &observation.Dependabot{Alerts: alerts, SecurityUpdates: observation.Observed(updates)}}
	}
	updatesValue := func(state setting.DependabotSecurityUpdatesState) observation.SettingObservation[setting.Value] {
		return observation.Observed(setting.DependabotSecurityUpdatesValue(state))
	}
	unknownUpdates := observation.Result{Dependabot: &observation.Dependabot{Alerts: true, SecurityUpdates: observation.Unavailable[setting.DependabotSecurityUpdatesState](observation.UnverifiableUnknownValue)}}
	graphDisabled := SideEffect{Kind: SideEffectDependencyGraphDisabled}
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
			want:     []SideEffect{{Kind: SideEffectDependencyGraphEnabled}},
		},
		{
			name:     "disabling alerts disables the dependency graph and the undeclared enabled security updates",
			observed: observationOf(true, setting.DependabotSecurityUpdatesEnabled),
			want:     []SideEffect{graphDisabled, {Kind: SideEffectDependabotSecurityUpdatesDisabled, Observed: updatesValue(setting.DependabotSecurityUpdatesEnabled)}},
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
			want:     []SideEffect{graphDisabled, {Kind: SideEffectDependabotSecurityUpdatesDisabled, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)}},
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
			got, unaffected := sideEffects(reconciled, tc.observed, settings)
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(unaffected, tc.wantUnaffected) {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, %+v", got, unaffected, tc.want, tc.wantUnaffected)
			}
		})
	}
}

//trace:checks FR-007 FR-010 INV-001
func TestSideEffects_SecretScanning(t *testing.T) {
	public := func(enabled, pushProtection bool) observation.Result {
		return observation.Result{SecretScanning: &observation.SecretScanning{Enabled: observation.Observed(enabled), PushProtection: observation.Observed(pushProtection)}}
	}
	private := observation.Result{SecretScanning: &observation.SecretScanning{
		Enabled:        observation.Unavailable[bool](observation.RepositoryVisibility(observation.VisibilityPrivate)),
		PushProtection: observation.Unavailable[bool](observation.RepositoryVisibility(observation.VisibilityPrivate)),
	}}
	unknownPushProtection := observation.Result{SecretScanning: &observation.SecretScanning{
		Enabled: observation.Observed(true), PushProtection: observation.Unavailable[bool](observation.UnverifiableUnknownValue),
	}}
	pushProtectionNotReturned := observation.Result{SecretScanning: &observation.SecretScanning{
		Enabled: observation.Observed(true), PushProtection: observation.Unavailable[bool](observation.UnverifiableNotReturned),
	}}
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
			want:     []SideEffect{{Kind: SideEffectPushProtectionDisabled, Observed: observation.Observed(setting.BoolValue(true))}},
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
			want:     []SideEffect{{Kind: SideEffectPushProtectionDisabled, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)}},
		},
		{
			name:                   "disabling secret scanning leaves declared push protection of an unknown value to the plan",
			observed:               unknownPushProtection,
			declaresPushProtection: true,
		},
		{
			name:     "disabling secret scanning may disable the undeclared push protection not returned",
			observed: pushProtectionNotReturned,
			want:     []SideEffect{{Kind: SideEffectPushProtectionDisabled, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)}},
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
			got, unaffected := sideEffects(reconciled, tc.observed, settings)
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
		return observation.Result{Environments: &observation.Environments{Existing: []observation.Environment{{Name: "production", Protection: protection}}}}
	}
	absent := observation.Result{Environments: &observation.Environments{}}
	preventSelfReviewNotReturned := observation.EnvironmentProtection{
		WaitTimer: observation.Observed(0), ReviewerSet: observation.Observed(setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{octocat}})),
		PreventSelfReview: observation.Unavailable[bool](observation.UnverifiableNotReturned),
	}
	none := setting.ReviewerSetValue(setting.ReviewerSetOf(nil))
	one := setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{octocat}))
	preventSelfReviewDiscarded := []SideEffect{{Kind: SideEffectPreventSelfReviewDiscarded, Observed: observation.Observed(setting.BoolValue(true))}}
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
			want: []SideEffect{{Kind: SideEffectPreventSelfReviewDiscarded, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)}},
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
			got, unaffected := sideEffects(reconciled, tc.observed, settings)
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(unaffected, tc.wantUnaffected) {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, %+v", got, unaffected, tc.want, tc.wantUnaffected)
			}
		})
	}

	t.Run("prevent_self_review unavailable for a reason other than not returned panics", func(t *testing.T) {
		unknown := preventSelfReviewNotReturned
		unknown.PreventSelfReview = observation.Unavailable[bool](observation.UnverifiableUnknownValue)
		observed := observationOf(unknown)
		reconciled := newReconciledSetting(unit, observed.Setting(unit), none)
		defer func() {
			if recover() == nil {
				t.Error("sideEffects() did not panic")
			}
		}()
		_, _ = sideEffects(reconciled, observed, []reconciledSetting{reconciled})
	})
}

// TestSideEffects_EnvironmentDeletion は、Environment の削除の変更予定に、一緒に消える変数と Secret の副作用を、
// 計画時に一つ以上を観測した種類だけ、変数、Secret の順に添えることを確かめる。
//
//trace:checks FR-007 INV-001
func TestSideEffects_EnvironmentDeletion(t *testing.T) {
	unit := setting.EnvironmentUnit(mustEnvironmentName(t, "production"))
	variables := []observation.Variable{{Name: "REGION", Value: "eu"}}
	secrets := []observation.EnvironmentSecret{{Name: "TOKEN", UpdatedAt: "2026-01-02T03:04:05Z"}}
	variablesDeleted, secretsDeleted := SideEffect{Kind: SideEffectEnvironmentVariablesDeleted}, SideEffect{Kind: SideEffectEnvironmentSecretsDeleted}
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
	observed := observation.Result{Environments: &observation.Environments{Existing: []observation.Environment{
		readForDeletionLoss(observation.Environment{Name: "production", Protection: unprotected()}, variables, secrets...),
	}}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unaffected := sideEffects(tc.reconciled, observed, []reconciledSetting{tc.reconciled})
			if !reflect.DeepEqual(got, tc.want) || unaffected != nil {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, tc.want)
			}
		})
	}
}

func TestSideEffects_DependentWithoutObservationPanics(t *testing.T) {
	observed := observation.Result{SecretScanning: &observation.SecretScanning{
		Enabled: observation.Observed(true), PushProtection: observation.Unavailable[bool](observation.RepositoryVisibility(observation.VisibilityPrivate)),
	}}
	reconciled := newReconciledSetting(setting.RepositorySettingUnit(setting.SecretScanningEnabled), observed.Setting(setting.RepositorySettingUnit(setting.SecretScanningEnabled)), setting.BoolValue(false))
	defer func() {
		if recover() == nil {
			t.Error("sideEffects() did not panic for the unobserved dependent setting")
		}
	}()
	sideEffects(reconciled, observed, []reconciledSetting{reconciled})
}

// TestSideEffects_PolicyUnavailableForAnotherReasonPanics は、Actions 許可ポリシーの観測が作らない理由の観測不能を、副作用の有無のどちらにも倒さずに止めることを確かめる。
func TestSideEffects_PolicyUnavailableForAnotherReasonPanics(t *testing.T) {
	reconciled := newReconciledSetting(setting.RepositorySettingUnit(setting.AllowedActions), observation.Unavailable[setting.Value](observation.RepositoryVisibility(observation.VisibilityPublic)), setting.AllowedActionsPolicyValue(setting.AllowedActionsAll))
	defer func() {
		if recover() == nil {
			t.Error("sideEffects() did not panic for the policy unavailable because the repository is public")
		}
	}()
	sideEffects(reconciled, observation.Result{}, []reconciledSetting{reconciled})
}

// TestSideEffects_CodeScanningDefaultSetup は、構成済みの Default setup を未構成にする変更予定だけが、
// 解析する言語、Query suite、Threat model の保存値を失わせる副作用を持つことを確かめる (Security の設計の適用可能性と副作用)。
//
//trace:checks FR-007 INV-001
func TestSideEffects_CodeScanningDefaultSetup(t *testing.T) {
	configured := observation.Result{CodeScanningDefaultSetup: &observation.CodeScanningDefaultSetup{
		State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
		Languages:   observation.Observed([]string{"go", "actions"}),
		QuerySuite:  observation.Observed(setting.CodeScanningQuerySuiteExtended),
		ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemoteAndLocal),
	}}
	unknownQuerySuite := observation.Result{CodeScanningDefaultSetup: &observation.CodeScanningDefaultSetup{
		State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
		Languages:   observation.Observed([]string{"go"}),
		QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.UnverifiableUnknownValue),
		ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemote),
	}}
	notConfigured := observation.Result{CodeScanningDefaultSetup: &observation.CodeScanningDefaultSetup{
		State:       observation.Observed(setting.CodeScanningDefaultSetupNotConfigured),
		Languages:   observation.Unavailable[[]string](observation.UpperSettingState(setting.DefaultSetupState)),
		QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.UpperSettingState(setting.DefaultSetupState)),
		ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](observation.UpperSettingState(setting.DefaultSetupState)),
	}}
	private := observation.Result{CodeScanningDefaultSetup: &observation.CodeScanningDefaultSetup{
		State: observation.Unavailable[setting.CodeScanningDefaultSetupState](observation.RepositoryVisibility(observation.VisibilityPrivate)),
	}}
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
				{Kind: SideEffectDefaultSetupLanguagesDiscarded, Observed: observation.Observed(setting.CodeScanningLanguagesValue([]string{"go", "actions"}))},
				{Kind: SideEffectDefaultSetupQuerySuiteDiscarded, Observed: observation.Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended))},
				{Kind: SideEffectDefaultSetupThreatModelDiscarded, Observed: observation.Observed(setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal))},
			},
		},
		{
			name:       "unknown query suite is discarded without its value",
			reconciled: statePlan(unknownQuerySuite, setting.CodeScanningDefaultSetupNotConfigured),
			observed:   unknownQuerySuite,
			want: []SideEffect{
				{Kind: SideEffectDefaultSetupLanguagesDiscarded, Observed: observation.Observed(setting.CodeScanningLanguagesValue([]string{"go"}))},
				{Kind: SideEffectDefaultSetupQuerySuiteDiscarded, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)},
				{Kind: SideEffectDefaultSetupThreatModelDiscarded, Observed: observation.Observed(setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemote))},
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
			got, unaffected := sideEffects(tc.reconciled, tc.observed, []reconciledSetting{tc.reconciled})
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
	observedState := func(state observation.SettingObservation[setting.CodeScanningDefaultSetupState]) observation.Result {
		return observation.Result{CodeScanningDefaultSetup: &observation.CodeScanningDefaultSetup{State: state}}
	}
	configured := observedState(observation.Observed(setting.CodeScanningDefaultSetupConfigured))
	notConfigured := observedState(observation.Observed(setting.CodeScanningDefaultSetupNotConfigured))
	unknown := observedState(observation.Unavailable[setting.CodeScanningDefaultSetupState](observation.UnverifiableUnknownValue))
	notReturned := observedState(observation.Unavailable[setting.CodeScanningDefaultSetupState](observation.UnverifiableNotReturned))
	private := observedState(observation.Unavailable[setting.CodeScanningDefaultSetupState](observation.RepositoryVisibility(observation.VisibilityPrivate)))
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
			want: []SideEffect{{Kind: SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))}},
		},
		{
			name: "disabling actions may treat the default setup of an unknown state as not configured", reconciled: enabled(true, false), observed: unknown,
			want: []SideEffect{{Kind: SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)}},
		},
		{
			name: "disabling actions may treat the default setup whose state was not returned as not configured", reconciled: enabled(true, false), observed: notReturned,
			want: []SideEffect{{Kind: SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned)}},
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
			got, unaffected := sideEffects(tc.reconciled, tc.observed, append([]reconciledSetting{tc.reconciled}, tc.declared...))
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(unaffected, tc.wantUnaffected) {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, %+v", got, unaffected, tc.want, tc.wantUnaffected)
			}
		})
	}
}

func TestSideEffectKind_ObservedSetting(t *testing.T) {
	cases := []struct {
		kind   SideEffectKind
		want   setting.Key
		wantOK bool
	}{
		{kind: SideEffectSelectedActionsDiscarded, want: setting.SelectedActions, wantOK: true},
		{kind: SideEffectDependabotSecurityUpdatesDisabled, want: setting.DependabotSecurityUpdates, wantOK: true},
		{kind: SideEffectPushProtectionDisabled, want: setting.RepositoryPushProtection, wantOK: true},
		{kind: SideEffectPreventSelfReviewDiscarded, want: setting.EnvironmentPreventSelfReview, wantOK: true},
		{kind: SideEffectDefaultSetupLanguagesDiscarded, want: setting.DefaultSetupLanguages, wantOK: true},
		{kind: SideEffectDefaultSetupQuerySuiteDiscarded, want: setting.DefaultSetupQuerySuite, wantOK: true},
		{kind: SideEffectDefaultSetupThreatModelDiscarded, want: setting.DefaultSetupThreatModel, wantOK: true},
		{kind: SideEffectDefaultSetupTreatedAsNotConfigured, want: setting.DefaultSetupState, wantOK: true},
		{kind: SideEffectDependencyGraphEnabled, wantOK: false},
		{kind: SideEffectDependencyGraphDisabled, wantOK: false},
		// 一緒に消える変数と Secret は設定の識別を持たず、変更前提では AnticipatedEnvironmentDeletionLoss で確かめる
		{kind: SideEffectEnvironmentVariablesDeleted, wantOK: false},
		{kind: SideEffectEnvironmentSecretsDeleted, wantOK: false},
	}
	for _, tc := range cases {
		if got, ok := tc.kind.ObservedSetting(); got != tc.want || ok != tc.wantOK {
			t.Errorf("%d.ObservedSetting() = %q, %t, want %q, %t", tc.kind, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestSideEffectKind_ObservedSettingOfUnknownKindPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("ObservedSetting() did not panic for an unknown kind")
		}
	}()
	SideEffectKind(0).ObservedSetting()
}

// TestDependentDisabledSideEffect は、どの設定の依存関係の依存する設定にも、その設定が無効になる副作用の種類があり、依存する設定でない設定を不変条件の破れとすることを確かめる。
// 設定の依存関係を足して副作用の種類を足し忘れたことを、計画を作る前に検出するため、設定の依存関係の一覧を走査する。
func TestDependentDisabledSideEffect(t *testing.T) {
	for _, d := range setting.Dependencies() {
		t.Run(string(d.Dependent), func(t *testing.T) {
			if key, ok := dependentDisabledSideEffect(d.Dependent).ObservedSetting(); !ok || key != d.Dependent {
				t.Errorf("dependentDisabledSideEffect(%s).ObservedSetting() = %s, %t, want %s, true", d.Dependent, key, ok, d.Dependent)
			}
		})
	}

	t.Run("setting that is not a dependent panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("dependentDisabledSideEffect() did not panic")
			}
		}()
		dependentDisabledSideEffect(setting.AllowAutoMerge)
	})
}

// TestSideEffectKinds は、SideEffectKinds が side_effect.go で宣言したすべての種類を宣言の並びで返すことを確かめる。
// 種類は型を書いた最初の定数から iota + 1 で続けて宣言するため、宣言の i 番目 (0 から数える) の値は i + 1 になる。
func TestSideEffectKinds(t *testing.T) {
	var want []SideEffectKind
	for i := range declaredConstantCount(t, "side_effect.go", "SideEffectKind") {
		want = append(want, SideEffectKind(i+1))
	}
	if got := SideEffectKinds(); !slices.Equal(got, want) {
		t.Errorf("SideEffectKinds() = %v, want %v", got, want)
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
		kind   SideEffectKind
		want   setting.Unit
		wantOK bool
	}{
		{name: "observed setting of the repository is identified without an environment", plan: repositoryPlan, kind: SideEffectDependabotSecurityUpdatesDisabled, want: setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), wantOK: true},
		{name: "setting in an environment is identified with the environment of the plan", plan: environmentPlan, kind: SideEffectPreventSelfReviewDiscarded, want: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, production), wantOK: true},
		{name: "repository setting does not take the environment of the plan", plan: environmentPlan, kind: SideEffectSelectedActionsDiscarded, want: setting.RepositorySettingUnit(setting.SelectedActions), wantOK: true},
		{name: "dependency graph is not observed", plan: repositoryPlan, kind: SideEffectDependencyGraphEnabled},
		{name: "environment variables have no setting", plan: environmentPlan, kind: SideEffectEnvironmentVariablesDeleted},
		{name: "environment secrets have no setting", plan: environmentPlan, kind: SideEffectEnvironmentSecretsDeleted},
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
