package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-007 INV-001
func TestSideEffects(t *testing.T) {
	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: false, PatternsAllowed: []string{"example/*"}}
	policyValue := setting.AllowedActionsPolicyValue
	notSelected := func(policy setting.AllowedActionsPolicy) github.ObservationResult {
		return github.ObservationResult{ActionsPermissions: &github.ActionsPermissions{
			Enabled: true, AllowedActions: github.Observed(policy), SelectedActions: github.Unavailable[setting.SelectedActionsCriteria](github.UnavailableNotSelected),
		}}
	}
	selected := github.ObservationResult{ActionsPermissions: &github.ActionsPermissions{
		Enabled: true, AllowedActions: github.Observed(setting.AllowedActionsSelected), SelectedActions: github.Observed(criteria),
	}}
	disabled := github.ObservationResult{ActionsPermissions: &github.ActionsPermissions{
		AllowedActions:  github.Unavailable[setting.AllowedActionsPolicy](github.UnavailableActionsDisabled),
		SelectedActions: github.Unavailable[setting.SelectedActionsCriteria](github.UnavailableActionsDisabled),
	}}
	unknownPolicy := github.ObservationResult{ActionsPermissions: &github.ActionsPermissions{
		Enabled: true, AllowedActions: github.Unavailable[setting.AllowedActionsPolicy](github.UnavailableUnknownValue),
		SelectedActions: github.Unavailable[setting.SelectedActionsCriteria](github.UnavailableUnknownValue),
	}}
	// policyPlan は、observed を計画時に観測して期待値を desired とした Actions 許可ポリシーの計画を作る。
	policyPlan := func(observed github.ObservationResult, desired setting.AllowedActionsPolicy) SettingPlan {
		return newSettingPlan(setting.Unit{Key: setting.AllowedActions}, observed.Setting(setting.Unit{Key: setting.AllowedActions}), policyValue(desired))
	}
	cases := []struct {
		name     string
		plan     SettingPlan
		observed github.ObservationResult
		want     []SideEffect
	}{
		{
			name:     "selected to all discards the observed criteria",
			plan:     policyPlan(selected, setting.AllowedActionsAll),
			observed: selected,
			want:     []SideEffect{{Kind: SideEffectSelectedActionsDiscarded, Observed: github.Observed(setting.SelectedActionsCriteriaValue(criteria))}},
		},
		{
			name:     "selected to local_only discards the observed criteria",
			plan:     policyPlan(selected, setting.AllowedActionsLocalOnly),
			observed: selected,
			want:     []SideEffect{{Kind: SideEffectSelectedActionsDiscarded, Observed: github.Observed(setting.SelectedActionsCriteriaValue(criteria))}},
		},
		{
			name:     "disabled to all may discard the criteria that cannot be observed",
			plan:     policyPlan(disabled, setting.AllowedActionsAll),
			observed: disabled,
			want:     []SideEffect{{Kind: SideEffectSelectedActionsDiscarded, Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled)}},
		},
		{
			name:     "unknown policy to all has no side effect because the change is not applicable",
			plan:     policyPlan(unknownPolicy, setting.AllowedActionsAll),
			observed: unknownPolicy,
			want:     nil,
		},
		{
			name:     "all to local_only has no side effect because no criteria exist",
			plan:     policyPlan(notSelected(setting.AllowedActionsAll), setting.AllowedActionsLocalOnly),
			observed: notSelected(setting.AllowedActionsAll),
			want:     nil,
		},
		{
			name:     "disabled to selected has no side effect because the declared criteria replace them",
			plan:     policyPlan(disabled, setting.AllowedActionsSelected),
			observed: disabled,
			want:     nil,
		},
		{
			name:     "disabling actions with selected policy has no side effect because GitHub keeps the criteria",
			plan:     newSettingPlan(setting.Unit{Key: setting.ActionsEnabled}, selected.Setting(setting.Unit{Key: setting.ActionsEnabled}), setting.BoolValue(false)),
			observed: selected,
			want:     nil,
		},
		{
			name:     "criteria change has no side effect",
			plan:     newSettingPlan(setting.Unit{Key: setting.SelectedActions}, selected.Setting(setting.Unit{Key: setting.SelectedActions}), setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{})),
			observed: selected,
			want:     nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unaffected := sideEffects(tc.plan, tc.observed, []SettingPlan{tc.plan}, ArchiveTransitionRemainsUnarchived)
			if !reflect.DeepEqual(got, tc.want) || unaffected != nil {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, tc.want)
			}
		})
	}
}

//trace:checks FR-007 FR-010 INV-001
func TestSideEffects_DependabotAlerts(t *testing.T) {
	observation := func(alerts bool, updates setting.DependabotSecurityUpdatesState) github.ObservationResult {
		return github.ObservationResult{Dependabot: &github.Dependabot{Alerts: github.Observed(alerts), SecurityUpdates: github.Observed(updates)}}
	}
	updatesValue := func(state setting.DependabotSecurityUpdatesState) github.SettingObservation[setting.Value] {
		return github.Observed(setting.DependabotSecurityUpdatesValue(state))
	}
	graphDisabled := SideEffect{Kind: SideEffectDependencyGraphDisabled}
	cases := []struct {
		name     string
		observed github.ObservationResult
		desired  bool
		// declaresUpdates は、同じリポジトリで dependabot_security_updates を false と宣言するか。
		declaresUpdates bool
		want            []SideEffect
		wantUnaffected  []SettingExpectedUnaffected
	}{
		{
			name:     "enabling alerts enables the dependency graph",
			observed: observation(false, setting.DependabotSecurityUpdatesDisabled),
			desired:  true,
			want:     []SideEffect{{Kind: SideEffectDependencyGraphEnabled}},
		},
		{
			name:     "disabling alerts disables the dependency graph and the undeclared enabled security updates",
			observed: observation(true, setting.DependabotSecurityUpdatesEnabled),
			want:     []SideEffect{graphDisabled, {Kind: SideEffectSecurityUpdatesDisabled, Observed: updatesValue(setting.DependabotSecurityUpdatesEnabled)}},
		},
		{
			name:           "disabling alerts keeps the undeclared disabled security updates as a setting expected unaffected",
			observed:       observation(true, setting.DependabotSecurityUpdatesDisabled),
			want:           []SideEffect{graphDisabled},
			wantUnaffected: []SettingExpectedUnaffected{{Key: setting.DependabotSecurityUpdates, Observed: updatesValue(setting.DependabotSecurityUpdatesDisabled)}},
		},
		{
			name:            "disabling alerts leaves declared security updates to the plan",
			observed:        observation(true, setting.DependabotSecurityUpdatesEnabled),
			declaresUpdates: true,
			want:            []SideEffect{graphDisabled},
		},
		{
			name:     "matched enabled alerts have neither",
			observed: observation(true, setting.DependabotSecurityUpdatesEnabled),
			desired:  true,
		},
		{
			name:     "matched disabled alerts have neither because nothing is updated",
			observed: observation(false, setting.DependabotSecurityUpdatesDisabled),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := newSettingPlan(setting.Unit{Key: setting.DependabotAlerts}, tc.observed.Setting(setting.Unit{Key: setting.DependabotAlerts}), setting.BoolValue(tc.desired))
			settings := []SettingPlan{plan}
			if tc.declaresUpdates {
				settings = append(settings, newSettingPlan(setting.Unit{Key: setting.DependabotSecurityUpdates}, tc.observed.Setting(setting.Unit{Key: setting.DependabotSecurityUpdates}), setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled)))
			}
			got, unaffected := sideEffects(plan, tc.observed, settings, ArchiveTransitionRemainsUnarchived)
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(unaffected, tc.wantUnaffected) {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, %+v", got, unaffected, tc.want, tc.wantUnaffected)
			}
		})
	}
}

//trace:checks FR-007 FR-010 INV-001
func TestSideEffects_SecretScanning(t *testing.T) {
	public := func(enabled, pushProtection bool) github.ObservationResult {
		return github.ObservationResult{SecretScanning: &github.SecretScanning{Enabled: github.Observed(enabled), PushProtection: github.Observed(pushProtection)}}
	}
	private := github.ObservationResult{SecretScanning: &github.SecretScanning{
		Enabled:        github.Unavailable[bool](github.UnavailablePrivateRepository),
		PushProtection: github.Unavailable[bool](github.UnavailablePrivateRepository),
	}}
	unknownPushProtection := github.ObservationResult{SecretScanning: &github.SecretScanning{
		Enabled: github.Observed(true), PushProtection: github.Unavailable[bool](github.UnavailableUnknownValue),
	}}
	archivedPushProtection := github.ObservationResult{SecretScanning: &github.SecretScanning{
		Enabled: github.Observed(true), PushProtection: github.Unavailable[bool](github.UnavailableArchivedRepository),
	}}
	cases := []struct {
		name     string
		observed github.ObservationResult
		desired  bool
		// declaresPushProtection は、同じリポジトリで secret_scanning_push_protection を false と宣言するか。
		declaresPushProtection bool
		want                   []SideEffect
		wantUnaffected         []SettingExpectedUnaffected
	}{
		{
			name:     "disabling secret scanning disables the undeclared enabled push protection",
			observed: public(true, true),
			want:     []SideEffect{{Kind: SideEffectPushProtectionDisabled, Observed: github.Observed(setting.BoolValue(true))}},
		},
		{
			name:           "disabling secret scanning keeps the undeclared disabled push protection as a setting expected unaffected",
			observed:       public(true, false),
			wantUnaffected: []SettingExpectedUnaffected{{Key: setting.RepositoryPushProtection, Observed: github.Observed(setting.BoolValue(false))}},
		},
		{
			name:                   "disabling secret scanning leaves declared push protection to the plan",
			observed:               public(true, true),
			declaresPushProtection: true,
		},
		{
			name:     "disabling secret scanning may disable the undeclared push protection of an unknown value",
			observed: unknownPushProtection,
			want:     []SideEffect{{Kind: SideEffectPushProtectionDisabled, Observed: github.Unavailable[setting.Value](github.UnavailableUnknownValue)}},
		},
		{
			name:                   "disabling secret scanning leaves declared push protection of an unknown value to the plan",
			observed:               unknownPushProtection,
			declaresPushProtection: true,
		},
		{
			name:     "disabling secret scanning may disable the undeclared push protection of an archived repository",
			observed: archivedPushProtection,
			want:     []SideEffect{{Kind: SideEffectPushProtectionDisabled, Observed: github.Unavailable[setting.Value](github.UnavailableArchivedRepository)}},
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
			plan := newSettingPlan(setting.Unit{Key: setting.SecretScanningEnabled}, tc.observed.Setting(setting.Unit{Key: setting.SecretScanningEnabled}), setting.BoolValue(tc.desired))
			settings := []SettingPlan{plan}
			if tc.declaresPushProtection {
				settings = append(settings, newSettingPlan(setting.Unit{Key: setting.RepositoryPushProtection}, tc.observed.Setting(setting.Unit{Key: setting.RepositoryPushProtection}), setting.BoolValue(false)))
			}
			got, unaffected := sideEffects(plan, tc.observed, settings, ArchiveTransitionRemainsUnarchived)
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(unaffected, tc.wantUnaffected) {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, %+v", got, unaffected, tc.want, tc.wantUnaffected)
			}
		})
	}
}

//trace:checks INV-003
func TestSideEffects_ReviewerSet(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	unit := setting.Unit{Key: setting.EnvironmentReviewerSet, Environment: production}
	octocat := setting.Reviewer{Type: setting.ReviewerUser, ID: 583231}
	protection := func(preventSelfReview bool, reviewers ...setting.Reviewer) github.EnvironmentProtection {
		return protectedByRule(setting.RequiredReviewers{Reviewers: reviewers}, preventSelfReview)
	}
	observation := func(protection github.EnvironmentProtection) github.ObservationResult {
		return github.ObservationResult{Environments: &github.Environments{Existing: []github.Environment{{Name: "production", Protection: protection}}}}
	}
	absent := github.ObservationResult{Environments: &github.Environments{}}
	none := setting.ReviewerSetValue(setting.ReviewerSetOf(nil))
	one := setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{octocat}))
	preventSelfReviewDiscarded := []SideEffect{{Kind: SideEffectPreventSelfReviewDiscarded, Observed: github.Observed(setting.BoolValue(true))}}
	preventSelfReviewUnaffected := []SettingExpectedUnaffected{{Key: setting.EnvironmentPreventSelfReview, Observed: github.Observed(setting.BoolValue(false))}}
	declaredPreventSelfReview := func(t *testing.T, environment string) SettingPlan {
		return SettingPlan{Unit: setting.Unit{Key: setting.EnvironmentPreventSelfReview, Environment: mustEnvironmentName(t, environment)}, Desired: setting.BoolValue(false)}
	}
	cases := []struct {
		name           string
		observed       github.ObservationResult
		desired        setting.Value
		others         func(t *testing.T) []SettingPlan
		want           []SideEffect
		wantUnaffected []SettingExpectedUnaffected
	}{
		{name: "removing every reviewer discards prevent_self_review that is true", observed: observation(protection(true, octocat)), desired: none, want: preventSelfReviewDiscarded},
		{
			name: "removing every reviewer expects prevent_self_review that is false to stay unaffected", observed: observation(protection(false, octocat)), desired: none,
			wantUnaffected: preventSelfReviewUnaffected,
		},
		{
			name: "removing every reviewer with prevent_self_review declared in the same environment is a change of a managed setting, not a side effect", observed: observation(protection(true, octocat)), desired: none,
			others: func(t *testing.T) []SettingPlan { return []SettingPlan{declaredPreventSelfReview(t, "Production")} },
		},
		{
			name: "prevent_self_review declared in another environment does not stop the side effect", observed: observation(protection(true, octocat)), desired: none,
			others: func(t *testing.T) []SettingPlan { return []SettingPlan{declaredPreventSelfReview(t, "staging")} },
			want:   preventSelfReviewDiscarded,
		},
		{name: "keeping a reviewer has no side effect when prevent_self_review is true", observed: observation(protection(true, octocat)), desired: one},
		{name: "emptying a protection rule without reviewers discards prevent_self_review that is true", observed: observation(protection(true)), desired: none, want: preventSelfReviewDiscarded},
		{name: "environment without a protection rule matches no reviewers and has no side effect", observed: observation(unprotected()), desired: none},
		{name: "absent environment has no side effect", observed: absent, desired: none},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := newSettingPlan(unit, tc.observed.Setting(unit), tc.desired)
			settings := []SettingPlan{plan}
			if tc.others != nil {
				settings = append(settings, tc.others(t)...)
			}
			got, unaffected := sideEffects(plan, tc.observed, settings, ArchiveTransitionRemainsUnarchived)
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
	unit := setting.Unit{Key: setting.EnvironmentResource, Environment: mustEnvironmentName(t, "production")}
	variables := []github.Variable{{Name: "REGION", Value: "eu"}}
	secrets := []github.EnvironmentSecret{{Name: "TOKEN", UpdatedAt: "2026-01-02T03:04:05Z"}}
	variablesDeleted, secretsDeleted := SideEffect{Kind: SideEffectEnvironmentVariablesDeleted}, SideEffect{Kind: SideEffectEnvironmentSecretsDeleted}
	deletion := func(loss *EnvironmentDeletionLoss) SettingPlan {
		return SettingPlan{Unit: unit, Observed: github.Observed(setting.Present()), Desired: setting.Absent(), Result: Mismatch, EnvironmentDeletionLoss: loss}
	}
	cases := []struct {
		name string
		plan SettingPlan
		want []SideEffect
	}{
		{name: "deletion losing only variables deletes the variables", plan: deletion(&EnvironmentDeletionLoss{Variables: variables}), want: []SideEffect{variablesDeleted}},
		{name: "deletion losing only secrets deletes the secrets", plan: deletion(&EnvironmentDeletionLoss{Secrets: secrets}), want: []SideEffect{secretsDeleted}},
		{name: "deletion losing both deletes the variables and then the secrets", plan: deletion(&EnvironmentDeletionLoss{Variables: variables, Secrets: secrets}), want: []SideEffect{variablesDeleted, secretsDeleted}},
		{name: "deletion losing neither has no side effect", plan: deletion(&EnvironmentDeletionLoss{Variables: []github.Variable{}, Secrets: []github.EnvironmentSecret{}})},
		{name: "deletion that is not applicable has no loss and no side effect", plan: deletion(nil)},
	}
	// 変数と Secret を読んだ観測を渡し、副作用を観測からではなく計画の EnvironmentDeletionLoss から決めることを確かめる
	observed := github.ObservationResult{Environments: &github.Environments{Existing: []github.Environment{
		readForDeletionLoss(github.Environment{Name: "production", Protection: unprotected()}, variables, secrets...),
	}}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unaffected := sideEffects(tc.plan, observed, []SettingPlan{tc.plan}, ArchiveTransitionRemainsUnarchived)
			if !reflect.DeepEqual(got, tc.want) || unaffected != nil {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, tc.want)
			}
		})
	}
}

func TestSideEffects_DependentWithoutObservationPanics(t *testing.T) {
	observed := github.ObservationResult{SecretScanning: &github.SecretScanning{
		Enabled: github.Observed(true), PushProtection: github.Unavailable[bool](github.UnavailablePrivateRepository),
	}}
	plan := newSettingPlan(setting.Unit{Key: setting.SecretScanningEnabled}, observed.Setting(setting.Unit{Key: setting.SecretScanningEnabled}), setting.BoolValue(false))
	defer func() {
		if recover() == nil {
			t.Error("sideEffects() did not panic for the unobserved dependent setting")
		}
	}()
	sideEffects(plan, observed, []SettingPlan{plan}, ArchiveTransitionRemainsUnarchived)
}

// アーカイブは Dependabot の2設定をそろって観測不能にするため、security updates だけがアーカイブで観測できない組は観測から生じない
func TestSideEffects_SecurityUpdatesArchivedWithObservedAlertsPanics(t *testing.T) {
	observed := github.ObservationResult{Dependabot: &github.Dependabot{
		Alerts: github.Observed(true), SecurityUpdates: github.Unavailable[setting.DependabotSecurityUpdatesState](github.UnavailableArchivedRepository),
	}}
	plan := newSettingPlan(setting.Unit{Key: setting.DependabotAlerts}, observed.Setting(setting.Unit{Key: setting.DependabotAlerts}), setting.BoolValue(false))
	defer func() {
		if recover() == nil {
			t.Error("sideEffects() did not panic for security updates unavailable as archived with observed alerts")
		}
	}()
	sideEffects(plan, observed, []SettingPlan{plan}, ArchiveTransitionRemainsUnarchived)
}

// TestSideEffects_CodeScanningDefaultSetup は、構成済みの Default setup を未構成にする変更予定だけが、
// 解析する言語、Query suite、Threat model の保存値を失わせる副作用を持つことを確かめる (Security の設計の適用可能性と副作用)。
//
//trace:checks FR-007 INV-001
func TestSideEffects_CodeScanningDefaultSetup(t *testing.T) {
	configured := github.ObservationResult{CodeScanningDefaultSetup: &github.CodeScanningDefaultSetup{
		State:       github.Observed(setting.CodeScanningDefaultSetupConfigured),
		Languages:   github.Observed([]string{"go", "actions"}),
		QuerySuite:  github.Observed(setting.CodeScanningQuerySuiteExtended),
		ThreatModel: github.Observed(setting.CodeScanningThreatModelRemoteAndLocal),
	}}
	unknownQuerySuite := github.ObservationResult{CodeScanningDefaultSetup: &github.CodeScanningDefaultSetup{
		State:       github.Observed(setting.CodeScanningDefaultSetupConfigured),
		Languages:   github.Observed([]string{"go"}),
		QuerySuite:  github.Unavailable[setting.CodeScanningQuerySuite](github.UnavailableUnknownValue),
		ThreatModel: github.Observed(setting.CodeScanningThreatModelRemote),
	}}
	notConfigured := github.ObservationResult{CodeScanningDefaultSetup: &github.CodeScanningDefaultSetup{
		State:       github.Observed(setting.CodeScanningDefaultSetupNotConfigured),
		Languages:   github.Unavailable[[]string](github.UnavailableDefaultSetupNotConfigured),
		QuerySuite:  github.Unavailable[setting.CodeScanningQuerySuite](github.UnavailableDefaultSetupNotConfigured),
		ThreatModel: github.Unavailable[setting.CodeScanningThreatModel](github.UnavailableDefaultSetupNotConfigured),
	}}
	private := github.ObservationResult{CodeScanningDefaultSetup: &github.CodeScanningDefaultSetup{
		State: github.Unavailable[setting.CodeScanningDefaultSetupState](github.UnavailablePrivateRepository),
	}}
	statePlan := func(observed github.ObservationResult, desired setting.CodeScanningDefaultSetupState) SettingPlan {
		unit := setting.Unit{Key: setting.DefaultSetupState}
		return newSettingPlan(unit, observed.Setting(unit), setting.CodeScanningDefaultSetupStateValue(desired))
	}
	cases := []struct {
		name     string
		plan     SettingPlan
		observed github.ObservationResult
		want     []SideEffect
	}{
		{
			name:     "configured to not configured discards the languages, the query suite and the threat model in this order",
			plan:     statePlan(configured, setting.CodeScanningDefaultSetupNotConfigured),
			observed: configured,
			want: []SideEffect{
				{Kind: SideEffectDefaultSetupLanguagesDiscarded, Observed: github.Observed(setting.CodeScanningLanguagesValue([]string{"go", "actions"}))},
				{Kind: SideEffectDefaultSetupQuerySuiteDiscarded, Observed: github.Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended))},
				{Kind: SideEffectDefaultSetupThreatModelDiscarded, Observed: github.Observed(setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal))},
			},
		},
		{
			name:     "unknown query suite is discarded without its value",
			plan:     statePlan(unknownQuerySuite, setting.CodeScanningDefaultSetupNotConfigured),
			observed: unknownQuerySuite,
			want: []SideEffect{
				{Kind: SideEffectDefaultSetupLanguagesDiscarded, Observed: github.Observed(setting.CodeScanningLanguagesValue([]string{"go"}))},
				{Kind: SideEffectDefaultSetupQuerySuiteDiscarded, Observed: github.Unavailable[setting.Value](github.UnavailableUnknownValue)},
				{Kind: SideEffectDefaultSetupThreatModelDiscarded, Observed: github.Observed(setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemote))},
			},
		},
		{
			name:     "not configured to configured has no side effect because nothing is stored",
			plan:     statePlan(notConfigured, setting.CodeScanningDefaultSetupConfigured),
			observed: notConfigured,
			want:     nil,
		},
		{
			name:     "state not comparable on a private repository has no side effect because the change is not applicable",
			plan:     statePlan(private, setting.CodeScanningDefaultSetupNotConfigured),
			observed: private,
			want:     nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unaffected := sideEffects(tc.plan, tc.observed, []SettingPlan{tc.plan}, ArchiveTransitionRemainsUnarchived)
			if !reflect.DeepEqual(got, tc.want) || unaffected != nil {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, nil", got, unaffected, tc.want)
			}
		})
	}
}

// TestSideEffects_Archive は、アーカイブの遷移がアーカイブするとき、アーカイブ状態の変更予定に、アーカイブのあいだ止まる設定のうち計画時に有効なものを副作用として、
// 無効なものを副作用を示さなかった設定として添え、解除するときは何も添えないことを確かめる (General の設計の適用可能性と副作用)。
//
//trace:checks FR-007 FR-010 INV-001
func TestSideEffects_Archive(t *testing.T) {
	observation := func(alerts bool, updates setting.DependabotSecurityUpdatesState, pushProtection github.SettingObservation[bool]) github.ObservationResult {
		return github.ObservationResult{
			Dependabot:     &github.Dependabot{Alerts: github.Observed(alerts), SecurityUpdates: github.Observed(updates)},
			SecretScanning: &github.SecretScanning{Enabled: github.Observed(true), PushProtection: pushProtection},
		}
	}
	archive := newSettingPlan(setting.Unit{Key: setting.Archived}, github.Observed(setting.BoolValue(false)), setting.BoolValue(true))
	unarchive := newSettingPlan(setting.Unit{Key: setting.Archived}, github.Observed(setting.BoolValue(true)), setting.BoolValue(false))
	disablesSecretScanning := newSettingPlan(setting.Unit{Key: setting.SecretScanningEnabled}, github.Observed(setting.BoolValue(true)), setting.BoolValue(false))
	alerts := func(enabled bool) github.SettingObservation[setting.Value] {
		return github.Observed(setting.BoolValue(enabled))
	}
	updates := func(state setting.DependabotSecurityUpdatesState) github.SettingObservation[setting.Value] {
		return github.Observed(setting.DependabotSecurityUpdatesValue(state))
	}
	unknown := github.Unavailable[setting.Value](github.UnavailableUnknownValue)
	cases := []struct {
		name           string
		plan           SettingPlan
		transition     ArchiveTransition
		observed       github.ObservationResult
		settings       []SettingPlan
		want           []SideEffect
		wantUnaffected []SettingExpectedUnaffected
	}{
		{
			name:       "archiving stops every enabled setting, including paused security updates",
			plan:       archive,
			transition: ArchiveTransitionArchive,
			observed:   observation(true, setting.DependabotSecurityUpdatesPaused, github.Observed(true)),
			want: []SideEffect{
				{Kind: SideEffectDependabotAlertsStoppedWhileArchived, Observed: alerts(true)},
				{Kind: SideEffectSecurityUpdatesStoppedWhileArchived, Observed: updates(setting.DependabotSecurityUpdatesPaused)},
				{Kind: SideEffectPushProtectionStoppedWhileArchived, Observed: alerts(true)},
			},
		},
		{
			name:       "archiving keeps disabled settings as settings expected unaffected",
			plan:       archive,
			transition: ArchiveTransitionArchive,
			observed:   observation(false, setting.DependabotSecurityUpdatesDisabled, github.Observed(false)),
			wantUnaffected: []SettingExpectedUnaffected{
				{Key: setting.DependabotAlerts, Observed: alerts(false)},
				{Key: setting.DependabotSecurityUpdates, Observed: updates(setting.DependabotSecurityUpdatesDisabled)},
				{Key: setting.RepositoryPushProtection, Observed: alerts(false)},
			},
		},
		{
			name:       "archiving may stop push protection whose value reco does not know",
			plan:       archive,
			transition: ArchiveTransitionArchive,
			observed:   observation(false, setting.DependabotSecurityUpdatesDisabled, github.Unavailable[bool](github.UnavailableUnknownValue)),
			want:       []SideEffect{{Kind: SideEffectPushProtectionStoppedWhileArchived, Observed: unknown}},
			wantUnaffected: []SettingExpectedUnaffected{
				{Key: setting.DependabotAlerts, Observed: alerts(false)},
				{Key: setting.DependabotSecurityUpdates, Observed: updates(setting.DependabotSecurityUpdatesDisabled)},
			},
		},
		{
			name:       "archiving a private repository leaves push protection out",
			plan:       archive,
			transition: ArchiveTransitionArchive,
			observed:   observation(true, setting.DependabotSecurityUpdatesEnabled, github.Unavailable[bool](github.UnavailablePrivateRepository)),
			want: []SideEffect{
				{Kind: SideEffectDependabotAlertsStoppedWhileArchived, Observed: alerts(true)},
				{Kind: SideEffectSecurityUpdatesStoppedWhileArchived, Observed: updates(setting.DependabotSecurityUpdatesEnabled)},
			},
		},
		{
			name:       "archiving after disabling secret scanning leaves push protection to that change",
			plan:       archive,
			transition: ArchiveTransitionArchive,
			observed:   observation(false, setting.DependabotSecurityUpdatesDisabled, github.Observed(true)),
			settings:   []SettingPlan{disablesSecretScanning},
			wantUnaffected: []SettingExpectedUnaffected{
				{Key: setting.DependabotAlerts, Observed: alerts(false)},
				{Key: setting.DependabotSecurityUpdates, Observed: updates(setting.DependabotSecurityUpdatesDisabled)},
			},
		},
		{
			name:       "archiving with secret scanning already disabled keeps push protection as a setting expected unaffected",
			plan:       archive,
			transition: ArchiveTransitionArchive,
			observed:   observation(false, setting.DependabotSecurityUpdatesDisabled, github.Observed(false)),
			settings:   []SettingPlan{newSettingPlan(setting.Unit{Key: setting.SecretScanningEnabled}, github.Observed(setting.BoolValue(false)), setting.BoolValue(false))},
			wantUnaffected: []SettingExpectedUnaffected{
				{Key: setting.DependabotAlerts, Observed: alerts(false)},
				{Key: setting.DependabotSecurityUpdates, Observed: updates(setting.DependabotSecurityUpdatesDisabled)},
				{Key: setting.RepositoryPushProtection, Observed: alerts(false)},
			},
		},
		{
			name:       "archiving after enabling secret scanning still stops push protection",
			plan:       archive,
			transition: ArchiveTransitionArchive,
			observed:   observation(false, setting.DependabotSecurityUpdatesDisabled, github.Observed(true)),
			settings:   []SettingPlan{newSettingPlan(setting.Unit{Key: setting.SecretScanningEnabled}, github.Observed(setting.BoolValue(false)), setting.BoolValue(true))},
			want:       []SideEffect{{Kind: SideEffectPushProtectionStoppedWhileArchived, Observed: alerts(true)}},
			wantUnaffected: []SettingExpectedUnaffected{
				{Key: setting.DependabotAlerts, Observed: alerts(false)},
				{Key: setting.DependabotSecurityUpdates, Observed: updates(setting.DependabotSecurityUpdatesDisabled)},
			},
		},
		{
			name:       "unarchiving has no side effects",
			plan:       unarchive,
			transition: ArchiveTransitionUnarchive,
			observed:   github.ObservationResult{Dependabot: &github.Dependabot{Alerts: github.Unavailable[bool](github.UnavailableArchivedRepository), SecurityUpdates: github.Unavailable[setting.DependabotSecurityUpdatesState](github.UnavailableArchivedRepository)}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, unaffected := sideEffects(tc.plan, tc.observed, append([]SettingPlan{tc.plan}, tc.settings...), tc.transition)
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(unaffected, tc.wantUnaffected) {
				t.Errorf("sideEffects() = %+v, %+v, want %+v, %+v", got, unaffected, tc.want, tc.wantUnaffected)
			}
		})
	}
}

// TestSideEffects_ArchiveWithUnexpectedUnavailabilityPanics は、アーカイブする変更予定で、止まる設定がアーカイブしていないリポジトリで生じない理由で観測不能なら、
// 副作用がないとみなさずに止まることを確かめる。
func TestSideEffects_ArchiveWithUnexpectedUnavailabilityPanics(t *testing.T) {
	archive := newSettingPlan(setting.Unit{Key: setting.Archived}, github.Observed(setting.BoolValue(false)), setting.BoolValue(true))
	observed := github.ObservationResult{
		Dependabot:     &github.Dependabot{Alerts: github.Unavailable[bool](github.UnavailableArchivedRepository), SecurityUpdates: github.Unavailable[setting.DependabotSecurityUpdatesState](github.UnavailableArchivedRepository)},
		SecretScanning: &github.SecretScanning{Enabled: github.Observed(true), PushProtection: github.Observed(true)},
	}
	defer func() {
		if recover() == nil {
			t.Error("sideEffects() did not panic for a setting unavailable because the repository is archived")
		}
	}()
	sideEffects(archive, observed, []SettingPlan{archive}, ArchiveTransitionArchive)
}

func TestSideEffectKind_ObservedSetting(t *testing.T) {
	cases := []struct {
		kind   SideEffectKind
		want   setting.Key
		wantOK bool
	}{
		{kind: SideEffectSelectedActionsDiscarded, want: setting.SelectedActions, wantOK: true},
		{kind: SideEffectSecurityUpdatesDisabled, want: setting.DependabotSecurityUpdates, wantOK: true},
		{kind: SideEffectPushProtectionDisabled, want: setting.RepositoryPushProtection, wantOK: true},
		{kind: SideEffectPreventSelfReviewDiscarded, want: setting.EnvironmentPreventSelfReview, wantOK: true},
		{kind: SideEffectDefaultSetupLanguagesDiscarded, want: setting.DefaultSetupLanguages, wantOK: true},
		{kind: SideEffectDefaultSetupQuerySuiteDiscarded, want: setting.DefaultSetupQuerySuite, wantOK: true},
		{kind: SideEffectDefaultSetupThreatModelDiscarded, want: setting.DefaultSetupThreatModel, wantOK: true},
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

// TestStoppedWhileArchivedSideEffect は、アーカイブのあいだ止まるどの設定にも、その設定に及ぶ止まる副作用の種類があり、止まる設定でない設定を不変条件の破れとすることを確かめる。
// 止まる設定を足して副作用の種類を足し忘れたことを、計画を作る前に検出するため、止まる設定の一覧を走査する。
func TestStoppedWhileArchivedSideEffect(t *testing.T) {
	for _, key := range setting.StoppedWhileArchived() {
		t.Run(string(key), func(t *testing.T) {
			kind, _ := stoppedWhileArchivedSideEffect(key)
			if got, ok := kind.ObservedSetting(); !ok || got != key {
				t.Errorf("stoppedWhileArchivedSideEffect(%s).ObservedSetting() = %s, %t, want %s, true", key, got, ok, key)
			}
		})
	}

	t.Run("setting that is not stopped while archived panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("stoppedWhileArchivedSideEffect() did not panic")
			}
		}()
		stoppedWhileArchivedSideEffect(setting.AllowAutoMerge)
	})
}
