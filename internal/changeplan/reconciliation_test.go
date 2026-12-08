package changeplan

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

//trace:checks FR-001 FR-005
func TestReconcile(t *testing.T) {
	cases := []struct {
		name     string
		desired  configuration.DesiredState
		observed observation.Result
		want     []reconciledSetting
	}{
		{
			name:     "desired true and observed false is a mismatch",
			desired:  configuration.DesiredState{General: configuration.General{AllowAutoMerge: new(true)}},
			observed: observationtest.ResultOf(observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(false))),
			want:     []reconciledSetting{{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch}},
		},
		{
			name:     "explicit desired false and observed false is a match",
			desired:  configuration.DesiredState{General: configuration.General{AllowAutoMerge: new(false)}},
			observed: observationtest.ResultOf(observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(false))),
			want:     []reconciledSetting{{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(false), Result: Match}},
		},
		{
			name:    "omitted desired is outside the management scope",
			desired: configuration.DesiredState{},
			observed: observationtest.ResultOf(
				observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(false)),
				observationtest.Setting(setting.DeleteBranchOnMerge, setting.BoolValue(true)),
				observationtest.Setting(setting.DefaultWorkflowPermissions, setting.PermissionLevelValue(setting.PermissionWrite)),
				observationtest.Setting(setting.CanApprovePullRequestReviews, setting.BoolValue(true)),
			),
			want: nil,
		},
		{
			name: "general only is reconciled without workflow permissions observed",
			desired: configuration.DesiredState{General: configuration.General{
				AllowAutoMerge: new(true), DeleteBranchOnMerge: new(true),
			}},
			observed: observationtest.ResultOf(
				observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(false)),
				observationtest.Setting(setting.DeleteBranchOnMerge, setting.BoolValue(true)),
			),
			want: []reconciledSetting{
				{Unit: setting.RepositorySettingUnit(setting.DeleteBranchOnMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Result: Match},
				{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch},
			},
		},
		{
			name: "all six settings follow the configuration order and a match stays in the plan",
			desired: configuration.DesiredState{
				General: configuration.General{AllowAutoMerge: new(true), DeleteBranchOnMerge: new(true)},
				ActionsPermissions: configuration.ActionsPermissions{
					AllowedActions: new(setting.AllowedActionsSelected), SelectedActions: &setting.SelectedActionsCriteria{PatternsAllowed: []string{}},
				},
				WorkflowPermissions: configuration.WorkflowPermissions{
					DefaultWorkflowPermissions: new(setting.PermissionRead), CanApprovePullRequestReviews: new(false),
				},
			},
			observed: observationtest.ResultOf(
				observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(false)),
				observationtest.Setting(setting.DeleteBranchOnMerge, setting.BoolValue(true)),
				observationtest.ActionsAllowing(observation.Observed(setting.AllowedActionsAll), observation.Observed(false)),
				observationtest.Setting(setting.DefaultWorkflowPermissions, setting.PermissionLevelValue(setting.PermissionWrite)),
				observationtest.Setting(setting.CanApprovePullRequestReviews, setting.BoolValue(true)),
			),
			want: []reconciledSetting{
				{Unit: setting.RepositorySettingUnit(setting.DeleteBranchOnMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Result: Match},
				{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch},
				{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)), Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected), Result: Mismatch},
				{
					Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.AllowedActions)),
					Desired: setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{PatternsAllowed: []string{}}), Result: NotComparable,
				},
				{Unit: setting.RepositorySettingUnit(setting.DefaultWorkflowPermissions), Observed: observation.Observed(setting.PermissionLevelValue(setting.PermissionWrite)), Desired: setting.PermissionLevelValue(setting.PermissionRead), Result: Mismatch},
				{Unit: setting.RepositorySettingUnit(setting.CanApprovePullRequestReviews), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false), Result: Mismatch},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := reconcile(tc.desired, tc.observed)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("reconcile() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// 期待値と観測値の組を、Actions の設計の遷移表の行ごとに照合する。
//
//trace:checks FR-005 INV-001
func TestReconcile_ActionsPermissions(t *testing.T) {
	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: true, PatternsAllowed: []string{"a/*", "b/*"}}
	reordered := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: true, PatternsAllowed: []string{"b/*", "a/*"}}
	changed := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: false, PatternsAllowed: []string{"a/*", "b/*"}}
	policyValue := setting.AllowedActionsPolicyValue
	criteriaValue := setting.SelectedActionsCriteriaValue
	declarePolicy := func(policy setting.AllowedActionsPolicy) configuration.DesiredState {
		return configuration.DesiredState{ActionsPermissions: configuration.ActionsPermissions{AllowedActions: &policy}}
	}
	declareSelected := func(c setting.SelectedActionsCriteria) configuration.DesiredState {
		return configuration.DesiredState{ActionsPermissions: configuration.ActionsPermissions{AllowedActions: new(setting.AllowedActionsSelected), SelectedActions: &c}}
	}
	notInUse := func(policy setting.AllowedActionsPolicy) observation.Result {
		return observationtest.ResultOf(observationtest.ActionsAllowing(observation.Observed(policy), observation.Observed(false)))
	}
	selected := func(c setting.SelectedActionsCriteria) observation.Result {
		return observationtest.ResultOf(observationtest.ActionsSelecting(observation.Observed(c), observation.Observed(false)))
	}
	disabled := observationtest.ResultOf(observationtest.ActionsDisabled())
	unavailable := observation.Unavailable[setting.Value]
	declareEnabled := func(enabled bool) configuration.DesiredState {
		return configuration.DesiredState{ActionsPermissions: configuration.ActionsPermissions{Enabled: &enabled}}
	}
	cases := []struct {
		name     string
		desired  configuration.DesiredState
		observed observation.Result
		want     []reconciledSetting
	}{
		{
			name:     "enabled true on disabled actions is a mismatch, not not comparable",
			desired:  declareEnabled(true),
			observed: disabled,
			want:     []reconciledSetting{{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch}},
		},
		{
			name:     "enabled false on enabled actions is a mismatch of the enabled state alone",
			desired:  declareEnabled(false),
			observed: selected(criteria),
			want:     []reconciledSetting{{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false), Result: Mismatch}},
		},
		{
			name:     "enabled false on disabled actions is a match",
			desired:  declareEnabled(false),
			observed: disabled,
			want:     []reconciledSetting{{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(false), Result: Match}},
		},
		{
			name:     "all to local_only is a mismatch of the policy",
			desired:  declarePolicy(setting.AllowedActionsLocalOnly),
			observed: notInUse(setting.AllowedActionsAll),
			want:     []reconciledSetting{{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(policyValue(setting.AllowedActionsAll)), Desired: policyValue(setting.AllowedActionsLocalOnly), Result: Mismatch}},
		},
		{
			name:     "all to selected is a policy mismatch and criteria not comparable because they are not in use",
			desired:  declareSelected(criteria),
			observed: notInUse(setting.AllowedActionsAll),
			want: []reconciledSetting{
				{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(policyValue(setting.AllowedActionsAll)), Desired: policyValue(setting.AllowedActionsSelected), Result: Mismatch},
				{Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: unavailable(observation.UpperSettingState(setting.AllowedActions)), Desired: criteriaValue(criteria), Result: NotComparable},
			},
		},
		{
			name:     "selected with different criteria is a policy match and a criteria mismatch",
			desired:  declareSelected(criteria),
			observed: selected(changed),
			want: []reconciledSetting{
				{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(policyValue(setting.AllowedActionsSelected)), Desired: policyValue(setting.AllowedActionsSelected), Result: Match},
				{Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: observation.Observed(criteriaValue(changed)), Desired: criteriaValue(criteria), Result: Mismatch},
			},
		},
		{
			name:     "selected to all reconciles only the policy because the criteria are not declared",
			desired:  declarePolicy(setting.AllowedActionsAll),
			observed: selected(criteria),
			want:     []reconciledSetting{{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(policyValue(setting.AllowedActionsSelected)), Desired: policyValue(setting.AllowedActionsAll), Result: Mismatch}},
		},
		{
			name:     "disabled to local_only is not comparable because actions is disabled",
			desired:  declarePolicy(setting.AllowedActionsLocalOnly),
			observed: disabled,
			want:     []reconciledSetting{{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: unavailable(observation.UpperSettingState(setting.ActionsEnabled)), Desired: policyValue(setting.AllowedActionsLocalOnly), Result: NotComparable}},
		},
		{
			name:     "disabled to selected makes both not comparable because actions is disabled",
			desired:  declareSelected(criteria),
			observed: disabled,
			want: []reconciledSetting{
				{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: unavailable(observation.UpperSettingState(setting.ActionsEnabled)), Desired: policyValue(setting.AllowedActionsSelected), Result: NotComparable},
				{Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: unavailable(observation.UpperSettingState(setting.ActionsEnabled)), Desired: criteriaValue(criteria), Result: NotComparable},
			},
		},
		{
			name:     "patterns differing only in order are a match",
			desired:  declareSelected(criteria),
			observed: selected(reordered),
			want: []reconciledSetting{
				{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(policyValue(setting.AllowedActionsSelected)), Desired: policyValue(setting.AllowedActionsSelected), Result: Match},
				{Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: observation.Observed(criteriaValue(reordered)), Desired: criteriaValue(criteria), Result: Match},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := reconcile(tc.desired, tc.observed)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("reconcile() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestReconcileSetting は、一つの管理設定の期待値と設定の観測結果から、一致、不一致、比較不能のいずれかを導く規則を確かめる。
//
//trace:checks FR-006
func TestReconcileSetting(t *testing.T) {
	cases := []struct {
		name     string
		desired  setting.Value
		observed observation.SettingObservation[setting.Value]
		want     ReconciliationResult
	}{
		{name: "the observed value equal to the desired value matches", desired: setting.BoolValue(true), observed: observation.Observed(setting.BoolValue(true)), want: Match},
		{name: "the observed value different from the desired value mismatches", desired: setting.BoolValue(true), observed: observation.Observed(setting.BoolValue(false)), want: Mismatch},
		{
			name:     "an unavailable observation is not comparable",
			desired:  setting.BoolValue(true),
			observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)),
			want:     NotComparable,
		},
		{
			name:     "an omitted optional item does not make a different observed item mismatch",
			desired:  setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true}),
			observed: observation.Observed(setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(true)})),
			want:     Match,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ReconcileSetting(tc.desired, tc.observed); got != tc.want {
				t.Errorf("ReconcileSetting() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestPlanScope は、計画時の観測の範囲に、管理設定の単位から作る範囲のほか、計画の判断に要るものを加える規則を確かめる。
// 単位から範囲を作る規則は observation.ScopeOf のテストが確かめるため、ここでは加えるものだけを確かめる。
//
//trace:checks FR-004
func TestPlanScope(t *testing.T) {
	requiring := func(environments ...string) setting.Value {
		r := protectRuleset()
		r.Rules = append(r.Rules, setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: environments}))
		return setting.RulesetValue(r)
	}
	declaring := func(desired setting.Value, environments ...configuration.EnvironmentDeclaration) configuration.DesiredState {
		return configuration.DesiredState{
			Environments: environments,
			Rulesets:     []configuration.RulesetDeclaration{{Name: mustRulesetName(t, "protect"), Desired: desired}},
		}
	}
	// scopeOfManaged は、desired の管理設定の単位から作る範囲。
	scopeOfManaged := func(desired configuration.DesiredState) observation.Scope {
		var units []setting.Unit
		for _, managed := range desired.ManagedSettings() {
			units = append(units, managed.Unit)
		}
		return observation.ScopeOf(units)
	}
	legacy := mustEnvironmentName(t, "legacy")
	withAbsent := configuration.DesiredState{Environments: []configuration.EnvironmentDeclaration{{Name: legacy, Desired: setting.Absent()}, {Name: mustEnvironmentName(t, "staging"), Desired: setting.Present()}}}
	withBranch := configuration.DesiredState{General: configuration.General{DefaultBranch: new("main")}}
	cases := []struct {
		name    string
		desired configuration.DesiredState
		want    func(managed observation.Scope) observation.Scope
	}{
		{name: "ruleset without required_deployments adds nothing", desired: declaring(setting.RulesetValue(protectRuleset()))},
		{
			// その名前の Environment が存在するかを適用可能性で判断するため、environments を宣言していなくても読む
			name:    "ruleset requiring an environment adds the environments area",
			desired: declaring(requiring("staging")),
			want: func(managed observation.Scope) observation.Scope {
				return managed.WithAreas(setting.AreaEnvironments)
			},
		},
		{name: "ruleset requiring no environment adds nothing", desired: declaring(requiring())},
		{name: "ruleset declared absent adds nothing", desired: declaring(setting.Absent())},
		{
			name:    "environment declared absent is read up to what its deletion loses",
			desired: withAbsent,
			want: func(managed observation.Scope) observation.Scope {
				return managed.WithEnvironmentDeletionLosses(legacy)
			},
		},
		{
			// Actions を無効にする変更の副作用と、有効にする変更の再開する設定を判断するため、code_scanning_default_setup を宣言していなくても読む
			name:    "declared actions enabled state adds the default setup area",
			desired: configuration.DesiredState{ActionsPermissions: configuration.ActionsPermissions{Enabled: new(false)}},
			want: func(managed observation.Scope) observation.Scope {
				return managed.WithAreas(setting.AreaCodeScanningDefaultSetup)
			},
		},
		{
			name:    "declared allowed actions policy adds the default setup area",
			desired: configuration.DesiredState{ActionsPermissions: configuration.ActionsPermissions{AllowedActions: new(setting.AllowedActionsAll)}},
			want: func(managed observation.Scope) observation.Scope {
				return managed.WithAreas(setting.AreaCodeScanningDefaultSetup)
			},
		},
		{name: "sha_pinning_required alone adds nothing", desired: configuration.DesiredState{ActionsPermissions: configuration.ActionsPermissions{SHAPinningRequired: new(true)}}},
		{
			name:    "declared default branch is named",
			desired: withBranch,
			want: func(managed observation.Scope) observation.Scope {
				return managed.WithBranch("main")
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := scopeOfManaged(tc.desired)
			if tc.want != nil {
				want = tc.want(want)
			}
			if got := planScope(tc.desired, settingdef.All()); !reflect.DeepEqual(got, want) {
				t.Errorf("planScope() = %+v, want %+v", got, want)
			}
		})
	}

	// 値を変える副作用の受ける設定の領域を加える一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
	// テスト用の事実は、Issues を無効にすると Dependabot alerts が無効になり、Wiki の期待値は Issues の有効を含む。
	t.Run("cause of a side effect or a setting implying the cause adds the area of the affected setting", func(t *testing.T) {
		definitions := settingdef.Definitions{
			ValueSideEffects: []settingdef.ValueSideEffect{
				settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.HasIssues, settingdef.RequiresValue(setting.BoolValue(true)), setting.DependabotAlerts, setting.BoolValue(false)),
			},
			ImpliedStates: []settingdef.ImpliedState{{Setting: setting.HasWiki, Implied: setting.HasIssues, Value: setting.BoolValue(true)}},
		}
		cases := []struct {
			name     string
			desired  configuration.DesiredState
			wantArea bool
		}{
			{name: "cause declared", desired: configuration.DesiredState{General: configuration.General{HasIssues: new(false)}}, wantArea: true},
			{name: "setting implying the cause declared", desired: configuration.DesiredState{General: configuration.General{HasWiki: new(true)}}, wantArea: true},
			{name: "other setting declared", desired: configuration.DesiredState{General: configuration.General{HasProjects: new(true)}}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				want := scopeOfManaged(tc.desired)
				if tc.wantArea {
					want = want.WithAreas(setting.AreaDependabot)
				}
				if got := planScope(tc.desired, definitions); !reflect.DeepEqual(got, want) {
					t.Errorf("planScope() = %+v, want %+v", got, want)
				}
			})
		}
	})

	// 参照先の種類を足して範囲に足し忘れると、参照するものの存在を読まずに判断するため止まる
	t.Run("reference to an undefined target panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("withReference() did not panic")
			}
		}()
		withReference(observation.Scope{}, settingdef.Reference{}, []string{"main"})
	})
}

// TestEnvironmentsDeclaredAbsent は、削除で失われるものまで読む範囲が、存在しないことを宣言した Environment だけに限られることを確かめる。
//
//trace:checks FR-004
func TestEnvironmentsDeclaredAbsent(t *testing.T) {
	production, staging, qa := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging"), mustEnvironmentName(t, "qa")
	region := []configuration.VariableDeclaration{{Name: mustVariableName(t, "REGION"), Desired: setting.Absent()}}
	cases := []struct {
		name    string
		desired configuration.DesiredState
		want    []setting.EnvironmentName
	}{
		{
			name: "environments declared present, including one declaring only absent variables, name none",
			desired: configuration.DesiredState{Environments: []configuration.EnvironmentDeclaration{
				{Name: production, Desired: setting.Present()}, {Name: staging, Desired: setting.Present(), Variables: region},
			}},
		},
		{
			name: "only environments declared absent are named in the declared order",
			desired: configuration.DesiredState{Environments: []configuration.EnvironmentDeclaration{
				{Name: qa, Desired: setting.Absent()}, {Name: production, Desired: setting.Present()}, {Name: staging, Desired: setting.Absent()},
			}},
			want: []setting.EnvironmentName{qa, staging},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := environmentsDeclaredAbsent(tc.desired); !slices.Equal(got, tc.want) {
				t.Errorf("environmentsDeclaredAbsent() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestReconcile_Rulesets は、宣言した Ruleset を同じ名前の観測と照合し、解釈しない部分を理由に比較不能な計画にだけ解釈しなかったものを持たせることを確かめる。
//
//trace:checks FR-005 INV-001
func TestReconcile_Rulesets(t *testing.T) {
	unit := rulesetUnit(t, "protect")
	desired := setting.RulesetValue(protectRuleset())
	evaluate := protectRuleset()
	evaluate.Enforcement = setting.RulesetEnforcementEvaluate
	tag := protectRuleset()
	tag.Target = setting.RulesetTargetTag
	tag.Conditions = setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"refs/tags/v*"}, Exclude: []string{}}}
	parts := []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "required_status_checks"}}
	observed := observationtest.Rulesets
	cases := []struct {
		name     string
		rulesets observationtest.Option
		desired  setting.Value
		want     reconciledSetting
	}{
		{
			name:     "absent ruleset is a mismatch with its absence",
			rulesets: observed(observation.InterpretedRuleset(1, "release", protectRuleset())),
			desired:  desired,
			want:     reconciledSetting{Unit: unit, Observed: observation.Observed(setting.Absent()), Desired: desired, Result: Mismatch},
		},
		{
			name:     "same value under a name differing only in letter case is a match based on its ID",
			rulesets: observed(observation.InterpretedRuleset(1, "Protect", protectRuleset())),
			desired:  desired,
			want:     reconciledSetting{Unit: unit, Observed: observation.Observed(desired), RulesetIdentityBasis: ObservedRulesetIdentityBasis(1), Desired: desired, Result: Match},
		},
		{
			name:     "value that the declaration cannot write is a mismatch with the observed value and ID",
			rulesets: observed(observation.InterpretedRuleset(1, "protect", evaluate)),
			desired:  desired,
			want:     reconciledSetting{Unit: unit, Observed: observation.Observed(setting.RulesetValue(evaluate)), RulesetIdentityBasis: ObservedRulesetIdentityBasis(1), Desired: desired, Result: Mismatch},
		},
		{
			name:     "ruleset with the same name and another target is the same ruleset with a different value",
			rulesets: observed(observation.InterpretedRuleset(1, "Protect", tag)),
			desired:  desired,
			want:     reconciledSetting{Unit: unit, Observed: observation.Observed(setting.RulesetValue(tag)), RulesetIdentityBasis: ObservedRulesetIdentityBasis(1), Desired: desired, Result: Mismatch},
		},
		{
			name:     "ruleset with uninterpreted parts is not comparable and carries the parts and its ID",
			rulesets: observed(observation.UninterpretedRuleset(1, "protect", parts)),
			desired:  desired,
			want: reconciledSetting{
				Unit: unit, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUninterpretedParts), RulesetIdentityBasis: ObservedRulesetIdentityBasis(1), Desired: desired, Result: NotComparable,
				UninterpretedParts: parts,
			},
		},
		{
			name:     "private repository is not comparable without uninterpreted parts",
			rulesets: observationtest.RulesetsUnavailable(observation.RepositoryVisibility(repository.VisibilityPrivate)),
			desired:  desired,
			want:     reconciledSetting{Unit: unit, Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)), Desired: desired, Result: NotComparable},
		},
		{
			name:     "declared absence of a ruleset under a name differing only in letter case is a mismatch with the whole observed value and ID",
			rulesets: observed(observation.InterpretedRuleset(1, "Protect", evaluate)),
			desired:  setting.Absent(),
			want:     reconciledSetting{Unit: unit, Observed: observation.Observed(setting.RulesetValue(evaluate)), RulesetIdentityBasis: ObservedRulesetIdentityBasis(1), Desired: setting.Absent(), Result: Mismatch},
		},
		{
			name:     "declared absence with only another name listed is a match with absence",
			rulesets: observed(observation.InterpretedRuleset(1, "release", protectRuleset())),
			desired:  setting.Absent(),
			want:     reconciledSetting{Unit: unit, Observed: observation.Observed(setting.Absent()), Desired: setting.Absent(), Result: Match},
		},
		{
			name:     "declared absence with only a name that cannot be compared is not comparable",
			rulesets: observed(observation.InterpretedRuleset(1, "Prot\u00e9ct", protectRuleset())),
			desired:  setting.Absent(),
			want:     reconciledSetting{Unit: unit, Observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown), Desired: setting.Absent(), Result: NotComparable},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := configuration.DesiredState{Rulesets: []configuration.RulesetDeclaration{{Name: unit.Ruleset(), Desired: tc.desired}}}
			got := reconcile(state, observationtest.ResultOf(tc.rulesets))
			if want := []reconciledSetting{tc.want}; !reflect.DeepEqual(got, want) {
				t.Errorf("reconcile() = %+v, want %+v", got, want)
			}
		})
	}
}

//trace:checks FR-005 INV-001
func TestReconcile_RulesetsOrder(t *testing.T) {
	value := setting.RulesetValue(protectRuleset())
	desired := configuration.DesiredState{
		Rulesets: []configuration.RulesetDeclaration{
			{Name: mustRulesetName(t, "zeta"), Desired: value},
			{Name: mustRulesetName(t, "alpha"), Desired: value},
		},
		Environments:                  []configuration.EnvironmentDeclaration{{Name: mustEnvironmentName(t, "production"), Desired: setting.Present()}},
		PrivateVulnerabilityReporting: configuration.PrivateVulnerabilityReporting{Enabled: new(true)},
	}
	observed := observationtest.ResultOf(
		observationtest.Environments(observation.Environment{Name: "production"}),
		observationtest.Setting(setting.PrivateVulnerabilityReportingEnabled, setting.BoolValue(true)),
		observationtest.Rulesets(observation.InterpretedRuleset(1, "undeclared", protectRuleset()), observation.InterpretedRuleset(2, "alpha", protectRuleset())),
	)
	var units []string
	for _, s := range reconcile(desired, observed) {
		units = append(units, s.Unit.String())
	}
	// YAML 設定仕様の章の並びで Security のあとに、宣言の並びで続き、宣言していない Ruleset は現れない
	want := []string{"environments.production", "security.private_vulnerability_reporting", "rulesets.zeta", "rulesets.alpha"}
	if !reflect.DeepEqual(units, want) {
		t.Errorf("reconcile() units = %v, want %v", units, want)
	}
}

//trace:checks FR-005
func TestReconcile_RepositoryVariables(t *testing.T) {
	cases := []struct {
		name         string
		observed     []observation.Variable
		desired      setting.Value
		wantObserved setting.Value
		wantResult   ReconciliationResult
	}{
		{name: "same value is a match", observed: []observation.Variable{{Name: "GO_VERSION", Value: "1.27"}}, desired: setting.VariableValue("1.27"), wantObserved: setting.VariableValue("1.27"), wantResult: Match},
		{name: "different value is a mismatch with the observed value", observed: []observation.Variable{{Name: "GO_VERSION", Value: "1.26"}}, desired: setting.VariableValue("1.27"), wantObserved: setting.VariableValue("1.26"), wantResult: Mismatch},
		{name: "declared absence of an existing variable is a mismatch with the observed value", observed: []observation.Variable{{Name: "GO_VERSION", Value: "1.26"}}, desired: setting.Absent(), wantObserved: setting.VariableValue("1.26"), wantResult: Mismatch},
		{name: "declared absence of an absent variable is a match", observed: []observation.Variable{{Name: "OTHER", Value: "x"}}, desired: setting.Absent(), wantObserved: setting.Absent(), wantResult: Match},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			unit := variableUnit(t, "GO_VERSION")
			desired := configuration.DesiredState{RepositoryVariables: []configuration.VariableDeclaration{{Name: unit.Variable(), Desired: tc.desired}}}
			observed := observationtest.ResultOf(observationtest.RepositoryVariables(tc.observed...))
			want := []reconciledSetting{{Unit: unit, Observed: observation.Observed(tc.wantObserved), Desired: tc.desired, Result: tc.wantResult}}
			if got := reconcile(desired, observed); !reflect.DeepEqual(got, want) {
				t.Errorf("reconcile() = %+v, want %+v", got, want)
			}
		})
	}
}

//trace:checks FR-005 INV-001
func TestReconcile_RepositoryVariablesOrder(t *testing.T) {
	desired := configuration.DesiredState{
		ActionsAccess:           configuration.ActionsAccess{AccessLevel: new(setting.AccessNone)},
		ForkPullRequestApproval: configuration.ForkPullRequestApproval{ApprovalPolicy: new(setting.ForkPullRequestApprovalFirstTimeContributors)},
		RepositoryVariables: []configuration.VariableDeclaration{
			{Name: mustVariableName(t, "ZETA"), Desired: setting.VariableValue("z")},
			{Name: mustVariableName(t, "ALPHA"), Desired: setting.VariableValue("a")},
		},
		Environments: []configuration.EnvironmentDeclaration{{Name: mustEnvironmentName(t, "production"), Desired: setting.Present()}},
	}
	observed := observationtest.ResultOf(
		observationtest.Setting(setting.ActionsAccessLevel, setting.AccessLevelValue(setting.AccessNone)),
		observationtest.Setting(setting.ForkPullRequestApproval, setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalFirstTimeContributors)),
		observationtest.RepositoryVariables(observation.Variable{Name: "ALPHA", Value: "a"}, observation.Variable{Name: "UNDECLARED", Value: "u"}),
		observationtest.Environments(observation.Environment{Name: "production"}),
	)
	var units []string
	for _, s := range reconcile(desired, observed) {
		units = append(units, s.Unit.String())
	}
	// YAML 設定仕様の章の並びで Fork pull requests と Environments のあいだに、宣言の並びで続き、宣言していない変数は現れない
	want := []string{"actions.access.access_level", "actions.fork_pr_contributor_approval.approval_policy", "actions.variables.ZETA", "actions.variables.ALPHA", "environments.production"}
	if !reflect.DeepEqual(units, want) {
		t.Errorf("reconcile() units = %v, want %v", units, want)
	}
}

// TestReconcile_EnvironmentVariablesOrder は、Environment Variable の計画が、設定の領域の順ではなく、属する Environment の計画の直後に並ぶことを確かめる。
//
//trace:checks FR-005 FR-007
func TestReconcile_EnvironmentVariablesOrder(t *testing.T) {
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	protected := setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches)
	region := mustVariableName(t, "REGION")
	desired := configuration.DesiredState{
		RepositoryVariables: []configuration.VariableDeclaration{{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.27")}},
		Environments: []configuration.EnvironmentDeclaration{
			{Name: production, Desired: setting.Present(), DeploymentBranchPolicy: &protected, Variables: []configuration.VariableDeclaration{{Name: region, Desired: setting.VariableValue("eu")}}},
			{Name: staging, Desired: setting.Present(), Variables: []configuration.VariableDeclaration{{Name: region, Desired: setting.VariableValue("us")}}},
		},
		Dependabot: configuration.Dependabot{Alerts: new(true)},
	}
	observed := observationtest.ResultOf(
		observationtest.RepositoryVariables(),
		observationtest.Environments(observation.Environment{Name: "production", DeploymentBranchPolicyMode: observation.Observed(protected.Mode())}.WithVariables(observation.Variables{})),
		observationtest.Setting(setting.DependabotAlerts, setting.BoolValue(true)),
	)
	var units []string
	for _, s := range reconcile(desired, observed) {
		units = append(units, s.Unit.String())
	}
	want := []string{
		"actions.variables.GO_VERSION",
		"environments.production", "environments.production.deployment_branch_policy", "environments.production.variables.REGION",
		"environments.staging", "environments.staging.variables.REGION",
		"security.dependabot_alerts",
	}
	if !reflect.DeepEqual(units, want) {
		t.Errorf("reconcile() units = %v, want %v", units, want)
	}
}

//trace:checks FR-005
func TestReconcile_PrivateVulnerabilityReportingFollowsSecretScanning(t *testing.T) {
	desired := configuration.DesiredState{
		SecretScanning:                configuration.SecretScanning{Enabled: new(true)},
		PrivateVulnerabilityReporting: configuration.PrivateVulnerabilityReporting{Enabled: new(true)},
	}
	observed := observationtest.ResultOf(
		observationtest.Setting(setting.SecretScanningEnabled, setting.BoolValue(true)),
		observationtest.Setting(setting.RepositoryPushProtection, setting.BoolValue(true)),
		observationtest.Setting(setting.PrivateVulnerabilityReportingEnabled, setting.BoolValue(true)),
	)
	var units []string
	for _, s := range reconcile(desired, observed) {
		units = append(units, s.Unit.String())
	}
	// YAML 設定仕様の表の並びで、Secret scanning のあとに Private vulnerability reporting が続く
	want := []string{"security.secret_scanning", "security.private_vulnerability_reporting"}
	if !reflect.DeepEqual(units, want) {
		t.Errorf("reconcile() units = %v, want %v", units, want)
	}
}

//trace:checks FR-005
func TestReconcile_DependabotFollowsEnvironments(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	desired := configuration.DesiredState{
		General:      configuration.General{AllowAutoMerge: new(true)},
		Environments: []configuration.EnvironmentDeclaration{{Name: production, Desired: setting.Present()}},
		Dependabot:   configuration.Dependabot{Alerts: new(true), SecurityUpdates: new(true)},
	}
	observed := observationtest.ResultOf(
		observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(true)),
		observationtest.Environments(observation.Environment{Name: "production"}),
		observationtest.Setting(setting.DependabotAlerts, setting.BoolValue(true)),
		observationtest.Setting(setting.DependabotSecurityUpdates, setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled)),
	)
	var units []string
	for _, s := range reconcile(desired, observed) {
		units = append(units, s.Unit.String())
	}
	// YAML 設定仕様の章の並びで、Environments のあとに Security が続く
	want := []string{"general.allow_auto_merge", "environments.production", "security.dependabot_alerts", "security.dependabot_security_updates"}
	if !reflect.DeepEqual(units, want) {
		t.Errorf("reconcile() units = %v, want %v", units, want)
	}
}

//trace:checks FR-001 FR-005
func TestReconcile_EnvironmentSettings(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	protected := setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches)
	all := setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll)
	existing := func(name string, mode setting.DeploymentBranchPolicyMode) observation.Environment {
		return observation.Environment{ID: 7, Name: name, DeploymentBranchPolicyMode: observation.Observed(mode), Protection: unprotected()}
	}
	region, debug, level := mustVariableName(t, "REGION"), mustVariableName(t, "DEBUG"), mustVariableName(t, "LEVEL")
	existence := setting.EnvironmentUnit(production)
	matchedExistence := reconciledSetting{Unit: existence, Observed: observation.Observed(setting.Present()), Desired: setting.Present(), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Result: Match}
	creation := reconciledSetting{Unit: existence, Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Result: Mismatch}
	existenceUnknown := reconciledSetting{
		Unit: existence, Observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown), Desired: setting.Present(), Result: NotComparable,
	}
	reviewersUnit := setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, production)
	user1, user2 := setting.Reviewer{Type: setting.ReviewerUser, ID: 1}, setting.Reviewer{Type: setting.ReviewerUser, ID: 2}
	declaredReviewers := setting.ReviewerSetOf([]setting.Reviewer{user1, user2})
	noReviewers := setting.ReviewerSetOf(nil)
	observedRule := setting.RequiredReviewers{Reviewers: []setting.Reviewer{user2, user1}, Logins: map[setting.Reviewer]string{user1: "octocat"}}
	withProtection := func(e observation.Environment, rule setting.RequiredReviewers) observation.Environment {
		e.Protection = protectedByRule(rule, false)
		return e
	}
	unknownRules := []observation.UninterpretedPart{{Kind: observation.UninterpretedProtectionRuleType, Name: "custom"}}
	withUnknownRule := func(e observation.Environment) observation.Environment {
		e.UninterpretedProtectionRules = unknownRules
		return e
	}
	deletionSecret := observation.EnvironmentSecret{Name: "TOKEN", UpdatedAt: "2026-01-02T03:04:05Z"}
	allDeletedValue := setting.EnvironmentDeletedValue{DeploymentBranchPolicy: all, ReviewerSet: setting.ReviewerSetOfRule(nil)}
	cases := []struct {
		name     string
		declared configuration.EnvironmentDeclaration
		// observed は、Environment の一覧の全ページを読めた観測で確認できた Environment である。
		observed []observation.Environment
		want     []reconciledSetting
	}{
		{
			name:     "existing environment declared by name only matches",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present()},
			observed: []observation.Environment{existing("production", all.Mode())},
			want:     []reconciledSetting{matchedExistence},
		},
		{
			name:     "existing environment with the declared mode matches both",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present(), DeploymentBranchPolicy: &protected},
			observed: []observation.Environment{existing("production", protected.Mode())},
			want: []reconciledSetting{
				matchedExistence,
				{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Observed(setting.DeploymentBranchPolicyValue(protected)), Desired: setting.DeploymentBranchPolicyValue(protected), Result: Match},
			},
		},
		{
			name:     "absent environment declared by name only is a creation",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present()},
			observed: []observation.Environment{existing("staging", all.Mode())},
			want:     []reconciledSetting{creation},
		},
		{
			name:     "absent environment with a mode is a creation and a not comparable mode",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present(), DeploymentBranchPolicy: &protected},
			observed: nil,
			want: []reconciledSetting{
				creation,
				{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), Desired: setting.DeploymentBranchPolicyValue(protected), Result: NotComparable},
			},
		},
		{
			name:     "environment whose existence cannot be determined is not comparable",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present(), DeploymentBranchPolicy: &protected},
			observed: []observation.Environment{existing("prodüction", all.Mode())},
			want: []reconciledSetting{
				existenceUnknown,
				{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown), Desired: setting.DeploymentBranchPolicyValue(protected), Result: NotComparable},
			},
		},
		{
			name: "variables of an existing environment are matched against its list after the mode in the declared order",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present(), DeploymentBranchPolicy: &protected, Variables: []configuration.VariableDeclaration{
				{Name: region, Desired: setting.VariableValue("eu")},
				{Name: debug, Desired: setting.VariableValue("true")},
				{Name: level, Desired: setting.VariableValue("info")},
			}},
			observed: []observation.Environment{existing("production", protected.Mode()).WithVariables(observation.Variables{Existing: []observation.Variable{{Name: "LEVEL", Value: "info"}, {Name: "REGION", Value: "us"}, {Name: "UNDECLARED", Value: "x"}}})},
			want: []reconciledSetting{
				matchedExistence,
				{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Observed(setting.DeploymentBranchPolicyValue(protected)), Desired: setting.DeploymentBranchPolicyValue(protected), Result: Match},
				{Unit: environmentVariableUnit(production, region), Observed: observation.Observed(setting.VariableValue("us")), Desired: setting.VariableValue("eu"), Result: Mismatch},
				{Unit: environmentVariableUnit(production, debug), Observed: observation.Observed(setting.Absent()), Desired: setting.VariableValue("true"), Result: Mismatch},
				{Unit: environmentVariableUnit(production, level), Observed: observation.Observed(setting.VariableValue("info")), Desired: setting.VariableValue("info"), Result: Match},
			},
		},
		{
			name:     "variable of an absent environment is not comparable because the environment is absent",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present(), Variables: []configuration.VariableDeclaration{{Name: region, Desired: setting.VariableValue("eu")}}},
			observed: nil,
			want: []reconciledSetting{
				creation,
				{Unit: environmentVariableUnit(production, region), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), Desired: setting.VariableValue("eu"), Result: NotComparable},
			},
		},
		{
			name: "declared absences in an existing environment are a mismatch for an existing variable and a match for an absent one",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present(), Variables: []configuration.VariableDeclaration{
				{Name: region, Desired: setting.Absent()},
				{Name: debug, Desired: setting.Absent()},
			}},
			observed: []observation.Environment{existing("production", all.Mode()).WithVariables(observation.Variables{Existing: []observation.Variable{{Name: "REGION", Value: "us"}}})},
			want: []reconciledSetting{
				matchedExistence,
				{Unit: environmentVariableUnit(production, region), Observed: observation.Observed(setting.VariableValue("us")), Desired: setting.Absent(), Result: Mismatch},
				{Unit: environmentVariableUnit(production, debug), Observed: observation.Observed(setting.Absent()), Desired: setting.Absent(), Result: Match},
			},
		},
		{
			name: "reviewers of an existing environment follow the mode and precede the variables and match regardless of order and logins",
			declared: configuration.EnvironmentDeclaration{
				Name: production, Desired: setting.Present(), DeploymentBranchPolicy: &protected, ReviewerSet: &declaredReviewers,
				Variables: []configuration.VariableDeclaration{{Name: region, Desired: setting.VariableValue("eu")}},
			},
			observed: []observation.Environment{withProtection(existing("production", protected.Mode()), observedRule).WithVariables(observation.Variables{Existing: []observation.Variable{{Name: "REGION", Value: "eu"}}})},
			want: []reconciledSetting{
				matchedExistence,
				{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Observed(setting.DeploymentBranchPolicyValue(protected)), Desired: setting.DeploymentBranchPolicyValue(protected), Result: Match},
				{Unit: reviewersUnit, Observed: observation.Observed(setting.ReviewerSetValue(setting.ReviewerSetOfRule(&observedRule))), Desired: setting.ReviewerSetValue(declaredReviewers), Result: Match},
				{Unit: environmentVariableUnit(production, region), Observed: observation.Observed(setting.VariableValue("eu")), Desired: setting.VariableValue("eu"), Result: Match},
			},
		},
		{
			name:     "no reviewers declared for an environment with a protection rule without reviewers mismatch",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present(), ReviewerSet: &noReviewers},
			observed: []observation.Environment{withProtection(existing("production", all.Mode()), setting.RequiredReviewers{})},
			want: []reconciledSetting{
				matchedExistence,
				{Unit: reviewersUnit, Observed: observation.Observed(setting.ReviewerSetValue(setting.ReviewerSetOfRule(&setting.RequiredReviewers{}))), Desired: setting.ReviewerSetValue(noReviewers), Result: Mismatch},
			},
		},
		{
			name:     "reviewers of an absent environment are not comparable because the environment is absent",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present(), ReviewerSet: &declaredReviewers},
			observed: nil,
			want: []reconciledSetting{
				creation,
				{Unit: reviewersUnit, Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), Desired: setting.ReviewerSetValue(declaredReviewers), Result: NotComparable},
			},
		},
		{
			// 属する先がなく読み取れなかった存在を、確かめた事実として一致にしない (ドメインモデルの存在の観測)
			name:     "declared absence in an absent environment is not comparable because the environment is absent",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present(), Variables: []configuration.VariableDeclaration{{Name: region, Desired: setting.Absent()}}},
			observed: nil,
			want: []reconciledSetting{
				creation,
				{Unit: environmentVariableUnit(production, region), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), Desired: setting.Absent(), Result: NotComparable},
			},
		},
		{
			name:     "existing environment declared absent under a name differing in letter case is a mismatch with its ID and what the deletion loses",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Absent()},
			observed: []observation.Environment{readForDeletionLoss(existing("Production", all.Mode()), []observation.Variable{{Name: "REGION", Value: "eu"}}, deletionSecret)},
			want: []reconciledSetting{{
				Unit: existence, Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Result: Mismatch,
				EnvironmentDeletionLoss: &EnvironmentDeletionLoss{DeletedValue: allDeletedValue, Variables: []observation.Variable{{Name: "REGION", Value: "eu"}}, Secrets: []observation.EnvironmentSecret{deletionSecret}},
			}},
		},
		{
			name:     "existing environment declared absent with an unknown protection rule is a mismatch with the uninterpreted parts and without what the deletion loses",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Absent()},
			observed: []observation.Environment{readForDeletionLoss(withUnknownRule(existing("production", all.Mode())), nil)},
			want: []reconciledSetting{{
				Unit: existence, Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Result: Mismatch,
				DeletedValueUnavailableReason: observation.UnverifiableUninterpretedParts, UninterpretedParts: unknownRules,
			}},
		},
		{
			// 存在の宣言の照合は、知らない種類の保護ルールで変わらない
			name:     "existing environment declared present with an unknown protection rule matches without the uninterpreted parts",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Present()},
			observed: []observation.Environment{withUnknownRule(existing("production", all.Mode()))},
			want:     []reconciledSetting{matchedExistence},
		},
		{
			name:     "absent environment declared absent matches with its absence",
			declared: configuration.EnvironmentDeclaration{Name: production, Desired: setting.Absent()},
			observed: []observation.Environment{existing("staging", all.Mode())},
			want:     []reconciledSetting{{Unit: existence, Observed: observation.Observed(setting.Absent()), Desired: setting.Absent(), Result: Match}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			desired := configuration.DesiredState{Environments: []configuration.EnvironmentDeclaration{tc.declared}}
			observed := observationtest.ResultOf(observationtest.Environments(tc.observed...))
			if got := reconcile(desired, observed); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("reconcile() =\n%+v\nwant\n%+v", got, tc.want)
			}
		})
	}
}

// TestReconcileEnvironment は、Environment そのものの管理設定を一度だけ引いた観測から照合し、存在すれば ID の基準を持ち、
// 削除の宣言でだけ、削除で失われるものか、示せない理由 (知らない種類の保護ルールならそれも) の一方を持つことを確かめる。
//
//trace:checks FR-004 INV-001
func TestReconcileEnvironment(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	unit := setting.EnvironmentUnit(production)
	variables := []observation.Variable{{Name: "REGION", Value: "eu"}}
	secrets := []observation.EnvironmentSecret{{Name: "TOKEN", UpdatedAt: "2026-01-02T03:04:05Z"}}
	// existing は、削除で失われるものまで読んだ、削除で失われる値を示せる Environment。
	existing := readForDeletionLoss(observation.Environment{ID: 7, Name: "Production", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()}, variables, secrets...)
	unknownRules := []observation.UninterpretedPart{{Kind: observation.UninterpretedProtectionRuleType, Name: "custom"}}
	withUnknownRule := existing
	withUnknownRule.UninterpretedProtectionRules = unknownRules
	waitTimerNotReturned := existing
	waitTimerNotReturned.Protection.WaitTimer = observation.Unavailable[int](observation.UnverifiableNotReturned)
	lookup := func(environments ...observation.Environment) observation.EnvironmentObservation {
		return observation.Environments{Existing: environments}.Lookup(production)
	}
	cases := []struct {
		name    string
		desired setting.Value
		lookup  observation.EnvironmentObservation
		want    reconciledSetting
	}{
		{
			name: "existing environment declared present has only its ID", desired: setting.Present(), lookup: lookup(withUnknownRule),
			want: reconciledSetting{Unit: unit, Observed: observation.Observed(setting.Present()), Desired: setting.Present(), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Result: Match},
		},
		{
			name:    "existing environment declared absent whose deleted value can be shown has its ID and what the deletion loses without uninterpreted parts",
			desired: setting.Absent(), lookup: lookup(existing),
			want: reconciledSetting{
				Unit: unit, Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Result: Mismatch,
				EnvironmentDeletionLoss: &EnvironmentDeletionLoss{
					DeletedValue: setting.EnvironmentDeletedValue{DeploymentBranchPolicy: setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll), ReviewerSet: setting.ReviewerSetOfRule(nil)},
					Variables:    variables, Secrets: secrets,
				},
			},
		},
		{
			name:    "existing environment declared absent with an unknown protection rule has its ID and only the reason and the uninterpreted parts",
			desired: setting.Absent(), lookup: lookup(withUnknownRule),
			want: reconciledSetting{
				Unit: unit, Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Result: Mismatch,
				DeletedValueUnavailableReason: observation.UnverifiableUninterpretedParts, UninterpretedParts: unknownRules,
			},
		},
		{
			name:    "existing environment declared absent whose wait timer was not returned has its ID and only the reason",
			desired: setting.Absent(), lookup: lookup(waitTimerNotReturned),
			want: reconciledSetting{
				Unit: unit, Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Result: Mismatch,
				DeletedValueUnavailableReason: observation.UnverifiableNotReturned,
			},
		},
		{
			name: "absent environment declared absent has none", desired: setting.Absent(), lookup: lookup(),
			want: reconciledSetting{Unit: unit, Observed: observation.Observed(setting.Absent()), Desired: setting.Absent(), Result: Match},
		},
		{
			name: "environment whose existence cannot be determined has none", desired: setting.Absent(), lookup: lookup(observation.Environment{ID: 8, Name: "prodüction"}),
			want: reconciledSetting{Unit: unit, Observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown), Desired: setting.Absent(), Result: NotComparable},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := reconcileEnvironment(configuration.ManagedSetting{Unit: unit, Desired: tc.desired}, tc.lookup)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("reconcileEnvironment() =\n%+v\nwant\n%+v", got, tc.want)
			}
		})
	}
}
