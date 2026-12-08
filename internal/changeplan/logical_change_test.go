package changeplan

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestUpdateOperation_CreatesEnvironment は、すべての種類について、Environment を作る二つの種類だけが Environment の作成に当たることを確かめる。
func TestUpdateOperation_CreatesEnvironment(t *testing.T) {
	creations := []UpdateOperationKind{EnvironmentCreation, EnvironmentCreationWithMode}
	for kind := SettingUpdate; kind <= DefaultSetupUpdate; kind++ {
		want := slices.Contains(creations, kind)
		t.Run(fmt.Sprintf("kind %d is a creation: %t", kind, want), func(t *testing.T) {
			if got := (UpdateOperation{Kind: kind}).CreatesEnvironment(); got != want {
				t.Errorf("CreatesEnvironment() = %t, want %t", got, want)
			}
		})
	}

	// 最後の種類の次の値で止まることは、上のループの上限が最後の種類であることも確かめる
	t.Run("undefined kind panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("CreatesEnvironment() did not panic")
			}
		}()
		(UpdateOperation{Kind: DefaultSetupUpdate + 1}).CreatesEnvironment()
	})
}

// TestUpdateOperation_Endpoint は、更新操作が更新要求を送る更新エンドポイントを、変更対象外の設定を比べるために引くかの規則と、引く更新エンドポイントを確かめる。
//
//trace:checks INV-001 FR-012
func TestUpdateOperation_Endpoint(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	cases := []struct {
		name         string
		operation    UpdateOperation
		wantEndpoint setting.UpdateEndpoint
		wantOK       bool
	}{
		{
			// 期待値は同じ更新エンドポイントの別の設定から引き、実装と同じ設定から引いた写しにしない
			name:         "setting update is sent to the endpoint of its setting",
			operation:    UpdateOperation{Kind: SettingUpdate, Unit: setting.RepositorySettingUnit(setting.DefaultWorkflowPermissions)},
			wantEndpoint: setting.UpdateEndpointOf(setting.CanApprovePullRequestReviews), wantOK: true,
		},
		{
			name:         "merge methods update is sent to the endpoint of its first merge method",
			operation:    UpdateOperation{Kind: MergeMethodsUpdate, Unit: setting.RepositorySettingUnit(setting.AllowSquashMerge)},
			wantEndpoint: setting.UpdateEndpointOf(setting.DeleteBranchOnMerge), wantOK: true,
		},
		{
			name:         "environment creation is sent to the environment endpoint",
			operation:    UpdateOperation{Kind: EnvironmentCreation, Unit: setting.EnvironmentUnit(production)},
			wantEndpoint: setting.EnvironmentEndpoint(production), wantOK: true,
		},
		{
			name:         "environment creation with mode is sent to the environment endpoint",
			operation:    UpdateOperation{Kind: EnvironmentCreationWithMode, Unit: setting.EnvironmentUnit(production)},
			wantEndpoint: setting.EnvironmentEndpoint(production), wantOK: true,
		},
		{
			name:         "mode update is sent to the environment endpoint",
			operation:    UpdateOperation{Kind: DeploymentBranchPolicyModeUpdate, Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production)},
			wantEndpoint: setting.EnvironmentEndpoint(production), wantOK: true,
		},
		{
			name:         "reviewer set update is sent to the environment endpoint",
			operation:    UpdateOperation{Kind: ReviewerSetUpdate, Unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, production)},
			wantEndpoint: setting.EnvironmentEndpoint(production), wantOK: true,
		},
		{
			name:         "prevent self-review update is sent to the environment endpoint",
			operation:    UpdateOperation{Kind: PreventSelfReviewUpdate, Unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, production)},
			wantEndpoint: setting.EnvironmentEndpoint(production), wantOK: true,
		},
		{
			name:         "wait timer update is sent to the environment endpoint",
			operation:    UpdateOperation{Kind: WaitTimerUpdate, Unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, production)},
			wantEndpoint: setting.EnvironmentEndpoint(production), wantOK: true,
		},
		{
			name:         "admin bypass update is sent to the environment endpoint",
			operation:    UpdateOperation{Kind: AdminBypassUpdate, Unit: setting.EnvironmentSettingUnit(setting.EnvironmentAdminBypass, production)},
			wantEndpoint: setting.EnvironmentEndpoint(production), wantOK: true,
		},
		{
			name:         "deployment pattern addition is sent to the pattern addition endpoint",
			operation:    UpdateOperation{Kind: DeploymentPatternAddition, Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production)},
			wantEndpoint: setting.DeploymentPatternAdditionEndpoint(production), wantOK: true,
		},
		{
			name:         "deployment pattern removal is sent to the pattern removal endpoint",
			operation:    UpdateOperation{Kind: DeploymentPatternRemoval, Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production)},
			wantEndpoint: setting.DeploymentPatternRemovalEndpoint(production), wantOK: true,
		},
		{name: "ruleset creation has no endpoint to compare", operation: UpdateOperation{Kind: RulesetCreation, Unit: rulesetUnit(t, "protect")}},
		{name: "ruleset deletion has no endpoint to compare", operation: UpdateOperation{Kind: RulesetDeletion, Unit: rulesetUnit(t, "protect")}},
		{name: "environment deletion has no endpoint to compare", operation: UpdateOperation{Kind: EnvironmentDeletion, Unit: setting.EnvironmentUnit(production)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := tc.operation.Endpoint(); got != tc.wantEndpoint || ok != tc.wantOK {
				t.Errorf("Endpoint() = %v, %t, want %v, %t", got, ok, tc.wantEndpoint, tc.wantOK)
			}
		})
	}

	t.Run("undefined kind panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("Endpoint() did not panic")
			}
		}()
		(UpdateOperation{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge)}).Endpoint()
	})
}

// TestLogicalChange_SettingsToChange は、変更対象外の設定から除く、論理的な設定変更が変える設定の範囲を確かめる。
//
//trace:checks INV-001 FR-012
func TestLogicalChange_SettingsToChange(t *testing.T) {
	cases := []struct {
		name string
		keys []setting.Key
		want []setting.Unit
	}{
		{
			name: "policy change also changes the enabled state",
			keys: []setting.Key{setting.AllowedActions},
			want: []setting.Unit{setting.RepositorySettingUnit(setting.AllowedActions), setting.RepositorySettingUnit(setting.ActionsEnabled)},
		},
		{
			name: "enabled state change changes only the enabled state",
			keys: []setting.Key{setting.ActionsEnabled},
			want: []setting.Unit{setting.RepositorySettingUnit(setting.ActionsEnabled)},
		},
		{
			name: "criteria change does not change the enabled state",
			keys: []setting.Key{setting.SelectedActions},
			want: []setting.Unit{setting.RepositorySettingUnit(setting.SelectedActions)},
		},
		{
			name: "sha_pinning_required change does not change the enabled state",
			keys: []setting.Key{setting.SHAPinningRequired},
			want: []setting.Unit{setting.RepositorySettingUnit(setting.SHAPinningRequired)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var change LogicalChange
			for _, key := range tc.keys {
				change.ManagedSettings = append(change.ManagedSettings, configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(key)})
			}
			if got := change.SettingsToChange(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("SettingsToChange() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestSettingsToChange は、論理的な設定変更が変える設定の一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki と Projects の期待値が Issues の有効を含む。
func TestSettingsToChange(t *testing.T) {
	definitions := settingdef.Definitions{ImpliedStates: []settingdef.ImpliedState{
		{Setting: setting.HasWiki, Implied: setting.HasIssues, Value: setting.BoolValue(true)},
		{Setting: setting.HasProjects, Implied: setting.HasIssues, Value: setting.BoolValue(true)},
	}}
	unit := setting.RepositorySettingUnit
	cases := []struct {
		name  string
		units []setting.Unit
		want  []setting.Unit
	}{
		{
			name: "implied settings follow the units once each", units: []setting.Unit{unit(setting.HasWiki), unit(setting.AllowAutoMerge), unit(setting.HasProjects)},
			want: []setting.Unit{unit(setting.HasWiki), unit(setting.AllowAutoMerge), unit(setting.HasProjects), unit(setting.HasIssues)},
		},
		{name: "implied setting among the units is not added again", units: []setting.Unit{unit(setting.HasIssues), unit(setting.HasWiki)}, want: []setting.Unit{unit(setting.HasIssues), unit(setting.HasWiki)}},
		{name: "units without implied states change only themselves", units: []setting.Unit{unit(setting.AllowAutoMerge)}, want: []setting.Unit{unit(setting.AllowAutoMerge)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := settingsToChange(tc.units, definitions); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("settingsToChange() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks INV-001 INV-002 INV-004 FR-008 FR-011
func TestRepositoryPlan_LogicalChanges(t *testing.T) {
	match := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Judgment: MatchJudgment()}
	mismatch := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}
	newRepositoryPlan := func(settings ...SettingPlan) RepositoryPlan {
		return RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: settings}
	}
	basis := func(key setting.Key, anticipated AnticipatedValue) PreconditionBasis {
		return PreconditionBasis{Unit: setting.RepositorySettingUnit(key), AnticipatedValue: anticipated}
	}
	// settingUpdate は、key の値 desired を送る更新操作。
	settingUpdate := func(key setting.Key, desired setting.Value, bases ...PreconditionBasis) UpdateOperation {
		return UpdateOperation{Kind: SettingUpdate, Unit: setting.RepositorySettingUnit(key), Value: desired, PreconditionBases: bases}
	}
	// settingChange は、key を desired にする期待状態と、その値を送る更新操作一つからなる論理的な設定変更。
	settingChange := func(key setting.Key, desired setting.Value, bases ...PreconditionBasis) LogicalChange {
		return LogicalChange{ManagedSettings: []configuration.ManagedSetting{{Unit: setting.RepositorySettingUnit(key), Desired: desired}}, Operations: []UpdateOperation{settingUpdate(key, desired, bases...)}}
	}

	t.Run("merge method changes are one logical change at the first one and allow_update_branch is another", func(t *testing.T) {
		squash := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowSquashMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}
		rebase := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowRebaseMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false), Judgment: MismatchJudgment(Applicable())}
		updateBranch := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowUpdateBranch), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}
		got := newRepositoryPlan(mismatch, squash, rebase, updateBranch).logicalChanges(settingdef.All())
		want := []LogicalChange{
			settingChange(setting.AllowAutoMerge, setting.BoolValue(true), basis(setting.AllowAutoMerge, AnticipateValue(setting.BoolValue(false)))),
			groupedChange(groupingOf(t, setting.AllowSquashMerge), []SettingPlan{squash, rebase}),
			settingChange(setting.AllowUpdateBranch, setting.BoolValue(true), basis(setting.AllowUpdateBranch, AnticipateValue(setting.BoolValue(false)))),
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() =\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("all matches have no logical change", func(t *testing.T) {
		if got := newRepositoryPlan(match).logicalChanges(settingdef.All()); len(got) != 0 {
			t.Errorf("logicalChanges() = %+v, want none", got)
		}
	})

	t.Run("applicable mismatch becomes a logical change relevant to its own observed value", func(t *testing.T) {
		got := newRepositoryPlan(match, mismatch).logicalChanges(settingdef.All())
		want := []LogicalChange{settingChange(setting.AllowAutoMerge, setting.BoolValue(true), basis(setting.AllowAutoMerge, AnticipateValue(setting.BoolValue(false))))}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})

	t.Run("applicable mismatches of both settings become logical changes in the plan order", func(t *testing.T) {
		deleteBranch := SettingPlan{Unit: setting.RepositorySettingUnit(setting.DeleteBranchOnMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}
		got := newRepositoryPlan(deleteBranch, mismatch).logicalChanges(settingdef.All())
		want := []LogicalChange{
			settingChange(setting.DeleteBranchOnMerge, setting.BoolValue(true), basis(setting.DeleteBranchOnMerge, AnticipateValue(setting.BoolValue(false)))),
			settingChange(setting.AllowAutoMerge, setting.BoolValue(true), basis(setting.AllowAutoMerge, AnticipateValue(setting.BoolValue(false)))),
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})

	enabling := SettingPlan{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}

	t.Run("applicable change of the enabled state becomes a logical change relevant only to its own observed value", func(t *testing.T) {
		got := newRepositoryPlan(enabling).logicalChanges(settingdef.All())
		want := []LogicalChange{settingChange(setting.ActionsEnabled, setting.BoolValue(true), basis(setting.ActionsEnabled, AnticipateValue(setting.BoolValue(false))))}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})

	criteria := setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"octo-org/*"}})
	disabled := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))
	policy := func(p setting.AllowedActionsPolicy) setting.Value { return setting.AllowedActionsPolicyValue(p) }
	policyChange := func(observed, desired setting.AllowedActionsPolicy, effects ...SideEffect) SettingPlan {
		return SettingPlan{
			Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(policy(observed)), Desired: policy(desired),
			Judgment: MismatchJudgment(Applicable()), SideEffects: effects,
		}
	}

	t.Run("applicable mismatch without side effects becomes a logical change", func(t *testing.T) {
		got := newRepositoryPlan(policyChange(setting.AllowedActionsAll, setting.AllowedActionsLocalOnly)).logicalChanges(settingdef.All())
		want := []LogicalChange{settingChange(setting.AllowedActions, policy(setting.AllowedActionsLocalOnly), basis(setting.AllowedActions, AnticipateValue(policy(setting.AllowedActionsAll))))}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})

	t.Run("mismatch with a side effect is also relevant to the lost value shown before approval", func(t *testing.T) {
		lost := SideEffect{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Observed(criteria)}
		got := newRepositoryPlan(policyChange(setting.AllowedActionsSelected, setting.AllowedActionsAll, lost)).logicalChanges(settingdef.All())
		want := []LogicalChange{settingChange(
			setting.AllowedActions, policy(setting.AllowedActionsAll),
			basis(setting.AllowedActions, AnticipateValue(policy(setting.AllowedActionsSelected))),
			basis(setting.SelectedActions, AnticipateValue(criteria)),
		)}
		want[0].SideEffectSettings = []setting.Unit{setting.RepositorySettingUnit(setting.SelectedActions)}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})

	t.Run("policy not comparable because actions is disabled is relevant to the unavailable values", func(t *testing.T) {
		enable := SettingPlan{
			Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: disabled, Desired: policy(setting.AllowedActionsLocalOnly), Judgment: NotComparableJudgment(Applicable()),
			SideEffects: []SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: disabled}},
		}
		got := newRepositoryPlan(enable).logicalChanges(settingdef.All())
		want := []LogicalChange{settingChange(setting.AllowedActions, policy(setting.AllowedActionsLocalOnly), basis(setting.AllowedActions, AnticipateUnchanged(disabled)), basis(setting.SelectedActions, AnticipateUnchanged(disabled)))}
		want[0].SideEffectSettings = []setting.Unit{setting.RepositorySettingUnit(setting.SelectedActions)}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})

	notComparableCriteria := func(reason observation.UnavailableReason) SettingPlan {
		return SettingPlan{
			Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: observation.Unavailable[setting.Value](reason),
			Desired: criteria, Judgment: NotComparableJudgment(Applicable()),
		}
	}
	// toSelected は、ポリシーを selected にする更新操作のあとに続く、選択方式の Actions 許可条件の更新操作。
	// 基準は1つ目による予定どおりの変化を反映したポリシーだけで、2つ目がすべて上書きする3項目は並ばない。
	toSelected := settingUpdate(setting.SelectedActions, criteria, basis(setting.AllowedActions, AnticipateValue(policy(setting.AllowedActionsSelected))))
	// toSelectedDesired は、ポリシーと許可条件をまとめた論理的な設定変更の期待状態で、ポリシー、許可条件の順に並ぶ。
	toSelectedDesired := []configuration.ManagedSetting{{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Desired: policy(setting.AllowedActionsSelected)}, {Unit: setting.RepositorySettingUnit(setting.SelectedActions), Desired: criteria}}
	workflow := SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.DefaultWorkflowPermissions), Observed: observation.Observed(setting.PermissionLevelValue(setting.PermissionWrite)),
		Desired: setting.PermissionLevelValue(setting.PermissionRead), Judgment: MismatchJudgment(Applicable()),
	}

	t.Run("policy to selected and the criteria not comparable become one logical change of two updates at the policy position", func(t *testing.T) {
		got := newRepositoryPlan(mismatch, policyChange(setting.AllowedActionsAll, setting.AllowedActionsSelected), notComparableCriteria(observation.UpperSettingState(setting.AllowedActions)), workflow).logicalChanges(settingdef.All())
		want := []LogicalChange{
			settingChange(setting.AllowAutoMerge, setting.BoolValue(true), basis(setting.AllowAutoMerge, AnticipateValue(setting.BoolValue(false)))),
			{ManagedSettings: toSelectedDesired, Operations: []UpdateOperation{
				settingUpdate(setting.AllowedActions, policy(setting.AllowedActionsSelected), basis(setting.AllowedActions, AnticipateValue(policy(setting.AllowedActionsAll)))),
				toSelected,
			}},
			settingChange(workflow.Unit.Key(), workflow.Desired, basis(workflow.Unit.Key(), AnticipateUnchanged(workflow.Observed))),
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})

	t.Run("policy enabling actions with selected and the criteria not comparable become one logical change of two updates", func(t *testing.T) {
		enableSelected := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: disabled, Desired: policy(setting.AllowedActionsSelected), Judgment: NotComparableJudgment(Applicable())}
		got := newRepositoryPlan(enableSelected, notComparableCriteria(observation.UpperSettingState(setting.ActionsEnabled))).logicalChanges(settingdef.All())
		want := []LogicalChange{{ManagedSettings: toSelectedDesired, Operations: []UpdateOperation{
			settingUpdate(setting.AllowedActions, policy(setting.AllowedActionsSelected), basis(setting.AllowedActions, AnticipateUnchanged(disabled))),
			toSelected,
		}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})

	// 設定宣言は selected と3項目を組で求め、有効状態とポリシーを同時に管理設定にせず、
	// 許可条件はポリシーが selected でなければ観測不能になるため、Generate からは到達しない組
	panicCases := []struct {
		name     string
		settings []SettingPlan
	}{
		{
			name:     "policy to selected without the criteria panics",
			settings: []SettingPlan{policyChange(setting.AllowedActionsAll, setting.AllowedActionsSelected)},
		},
		{
			name:     "criteria not comparable without the policy to selected panics",
			settings: []SettingPlan{notComparableCriteria(observation.UpperSettingState(setting.AllowedActions))},
		},
		{
			name: "policy already selected with the criteria not comparable panics",
			settings: []SettingPlan{
				{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(policy(setting.AllowedActionsSelected)), Desired: policy(setting.AllowedActionsSelected), Judgment: MatchJudgment()},
				notComparableCriteria(observation.UpperSettingState(setting.AllowedActions)),
			},
		},
		{
			name: "policy to selected with the criteria mismatch panics",
			settings: []SettingPlan{
				policyChange(setting.AllowedActionsAll, setting.AllowedActionsSelected),
				{Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: observation.Observed(criteria), Desired: criteria, Judgment: MismatchJudgment(Applicable())},
			},
		},
		{
			name:     "enabled state with a policy panics",
			settings: []SettingPlan{enabling, {Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: disabled, Desired: policy(setting.AllowedActionsLocalOnly), Judgment: NotComparableJudgment(Applicable())}},
		},
	}
	for _, tc := range panicCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("logicalChanges() did not panic")
				}
			}()
			_ = newRepositoryPlan(tc.settings...).logicalChanges(settingdef.All())
		})
	}

	shaPinningMismatch := SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable()),
	}
	actionsEnabled := basis(setting.ActionsEnabled, AnticipateValue(setting.BoolValue(true)))
	shaPinningChange := settingChange(setting.SHAPinningRequired, setting.BoolValue(true), basis(setting.SHAPinningRequired, AnticipateValue(setting.BoolValue(false))), actionsEnabled)

	t.Run("sha_pinning_required mismatch is relevant to its observed value and then to actions being enabled", func(t *testing.T) {
		got := newRepositoryPlan(shaPinningMismatch).logicalChanges(settingdef.All())
		if want := []LogicalChange{shaPinningChange}; !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})

	t.Run("sha_pinning_required not comparable after enabling is a separate logical change relevant only to actions being enabled", func(t *testing.T) {
		shaPinningNotComparable := SettingPlan{Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: disabled, Desired: setting.BoolValue(true), Judgment: NotComparableJudgment(Applicable())}
		got := newRepositoryPlan(enabling, shaPinningNotComparable).logicalChanges(settingdef.All())
		want := []LogicalChange{
			settingChange(setting.ActionsEnabled, setting.BoolValue(true), basis(setting.ActionsEnabled, AnticipateValue(setting.BoolValue(false)))),
			settingChange(setting.SHAPinningRequired, setting.BoolValue(true), actionsEnabled),
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})

	t.Run("policy change and sha_pinning_required mismatch are separate logical changes in the plan order", func(t *testing.T) {
		got := newRepositoryPlan(policyChange(setting.AllowedActionsAll, setting.AllowedActionsLocalOnly), shaPinningMismatch).logicalChanges(settingdef.All())
		if len(got) != 2 || !slices.Equal(got[0].Units(), []setting.Unit{setting.RepositorySettingUnit(setting.AllowedActions)}) || !reflect.DeepEqual(got[1], shaPinningChange) {
			t.Errorf("logicalChanges() = %+v, want the policy change and then %+v", got, shaPinningChange)
		}
	})
}

// TestRepositoryPlan_LogicalChangesOfRepositoryVariables は、変数の変更予定が、変数ごとに一つの更新操作からなる別々の論理的な設定変更になり、計画の並びで実行されることを確かめる。
//
//trace:checks INV-005 FR-011
func TestRepositoryPlan_LogicalChangesOfRepositoryVariables(t *testing.T) {
	mismatch := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}
	creation := SettingPlan{Unit: variableUnit(t, "ZETA"), Observed: observation.Observed(setting.Absent()), Desired: setting.VariableValue("z"), Judgment: MismatchJudgment(Applicable())}
	valueChange := SettingPlan{Unit: variableUnit(t, "ALPHA"), Observed: observation.Observed(setting.VariableValue("1")), Desired: setting.VariableValue("2"), Judgment: MismatchJudgment(Applicable())}
	// 値が一致した変数は、変更予定がないため論理的な設定変更にならない
	matched := SettingPlan{Unit: variableUnit(t, "MATCHED"), Observed: observation.Observed(setting.VariableValue("m")), Desired: setting.VariableValue("m"), Judgment: MatchJudgment()}
	deletion := SettingPlan{Unit: variableUnit(t, "LEGACY"), Observed: observation.Observed(setting.VariableValue("old")), Desired: setting.Absent(), Judgment: MismatchJudgment(Applicable())}
	plan := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: []SettingPlan{mismatch, creation, deletion, matched, valueChange}}

	got := plan.logicalChanges(settingdef.All())
	// 削除も宣言の並びのまま変数ごとに一つで、期待状態は存在しないことである
	want := []LogicalChange{
		{ManagedSettings: []configuration.ManagedSetting{{Unit: mismatch.Unit, Desired: mismatch.Desired}}, Operations: []UpdateOperation{operationOf(mismatch, settingdef.All())}},
		{ManagedSettings: []configuration.ManagedSetting{{Unit: creation.Unit, Desired: creation.Desired}}, Operations: []UpdateOperation{variableOperationOf(creation, AnticipateUnchanged(creation.Observed))}},
		{ManagedSettings: []configuration.ManagedSetting{{Unit: deletion.Unit, Desired: setting.Absent()}}, Operations: []UpdateOperation{{
			Kind: RepositoryVariableDeletion, Unit: deletion.Unit, PreconditionBases: []PreconditionBasis{{Unit: deletion.Unit, AnticipatedValue: AnticipateUnchanged(deletion.Observed)}},
		}}},
		{ManagedSettings: []configuration.ManagedSetting{{Unit: valueChange.Unit, Desired: valueChange.Desired}}, Operations: []UpdateOperation{variableOperationOf(valueChange, AnticipateUnchanged(valueChange.Observed))}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("logicalChanges() = %+v, want %+v", got, want)
	}
}

// TestRepositoryPlan_LogicalChangesOfRulesets は、Ruleset の変更予定が、Ruleset ごとに一つの更新操作からなる別々の論理的な設定変更になり、計画の並びで実行されることを確かめる。
//
//trace:checks INV-001 INV-002 INV-004 FR-011
func TestRepositoryPlan_LogicalChangesOfRulesets(t *testing.T) {
	desired := setting.RulesetValue(protectRuleset())
	disabled := protectRuleset()
	disabled.Enforcement = setting.RulesetEnforcementDisabled
	mismatch := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}
	creation := SettingPlan{Unit: rulesetUnit(t, "zeta"), Observed: observation.Observed(setting.Absent()), Desired: desired, Judgment: MismatchJudgment(Applicable())}
	// 値が一致した Ruleset は、変更予定がないため論理的な設定変更にならない
	matched := SettingPlan{Unit: rulesetUnit(t, "matched"), Observed: observation.Observed(desired), Desired: desired, Judgment: MatchJudgment()}
	valueChange := SettingPlan{Unit: rulesetUnit(t, "alpha"), Observed: observation.Observed(setting.RulesetValue(disabled)), RulesetIdentityBasis: ObservedRulesetIdentityBasis(42), Desired: desired, Judgment: MismatchJudgment(Applicable())}
	deletion := SettingPlan{Unit: rulesetUnit(t, "legacy"), Observed: observation.Observed(setting.RulesetValue(disabled)), RulesetIdentityBasis: ObservedRulesetIdentityBasis(43), Desired: setting.Absent(), Judgment: MismatchJudgment(Applicable())}
	plan := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: []SettingPlan{mismatch, creation, matched, deletion, valueChange}}

	got := plan.logicalChanges(settingdef.All())
	want := []LogicalChange{
		{ManagedSettings: []configuration.ManagedSetting{{Unit: mismatch.Unit, Desired: mismatch.Desired}}, Operations: []UpdateOperation{operationOf(mismatch, settingdef.All())}},
		rulesetChangeOf(creation),
		rulesetChangeOf(deletion),
		rulesetChangeOf(valueChange),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("logicalChanges() = %+v, want %+v", got, want)
	}
}

// TestRepositoryPlan_LogicalChangesOfEnvironmentVariables は、Environment Variable の変更予定を、変数ごとに一つの更新操作からなる論理的な設定変更にし、
// 計画時に存在した Environment では Environment、変数の順に、作成する Environment では先行する論理的な設定変更が作成した Environment、変数が存在しないことの順に基準に載せることを確かめる。
//
//trace:checks INV-001 INV-004 INV-005 FR-010 FR-011
func TestRepositoryPlan_LogicalChangesOfEnvironmentVariables(t *testing.T) {
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	region, debug := mustVariableName(t, "REGION"), mustVariableName(t, "DEBUG")
	stagingExistence := SettingPlan{
		Unit: setting.EnvironmentUnit(staging), Observed: observation.Observed(setting.Present()), Desired: setting.Present(),
		EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Judgment: MatchJudgment(),
	}
	stagingEnvironment := PreconditionBasis{Unit: stagingExistence.Unit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7)}
	productionUnit := setting.EnvironmentUnit(production)
	productionCreation := SettingPlan{Unit: productionUnit, Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Judgment: MismatchJudgment(Applicable())}
	createdProduction := PreconditionBasis{Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: CreatedByPrecedingChange()}
	dev := mustEnvironmentName(t, "dev")
	devUnit := setting.EnvironmentUnit(dev)
	variablePlan := func(unit setting.Unit, observed observation.SettingObservation[setting.Value], result ReconciliationResult) SettingPlan {
		return SettingPlan{Unit: unit, Observed: observed, Desired: setting.VariableValue("eu"), Judgment: judgmentOf(result)}
	}
	variableChange := func(kind UpdateOperationKind, unit setting.Unit, bases ...PreconditionBasis) LogicalChange {
		return LogicalChange{
			ManagedSettings: []configuration.ManagedSetting{{Unit: unit, Desired: setting.VariableValue("eu")}},
			Operations:      []UpdateOperation{{Kind: kind, Unit: unit, Value: setting.VariableValue("eu"), PreconditionBases: bases}},
		}
	}
	absentVariable := observation.Observed(setting.Absent())
	cases := []struct {
		name     string
		settings []SettingPlan
		want     []LogicalChange
	}{
		{
			name:     "value change of an existing environment is based on the environment and then the planned value",
			settings: []SettingPlan{stagingExistence, variablePlan(environmentVariableUnit(staging, region), observation.Observed(setting.VariableValue("us")), Mismatch)},
			want: []LogicalChange{variableChange(EnvironmentVariableValueUpdate, environmentVariableUnit(staging, region),
				stagingEnvironment, PreconditionBasis{Unit: environmentVariableUnit(staging, region), AnticipatedValue: AnticipateValue(setting.VariableValue("us"))})},
		},
		{
			name: "variables of an environment to create follow its creation one change each and are based on the created environment and then their absence",
			settings: []SettingPlan{
				productionCreation,
				variablePlan(environmentVariableUnit(production, region), observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), NotComparable),
				variablePlan(environmentVariableUnit(production, debug), observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), NotComparable),
			},
			want: []LogicalChange{
				{
					ManagedSettings: []configuration.ManagedSetting{{Unit: productionUnit, Desired: setting.Present()}},
					Operations:      []UpdateOperation{{Kind: EnvironmentCreation, Unit: productionUnit, PreconditionBases: []PreconditionBasis{{Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Absent())}}}},
				},
				variableChange(EnvironmentVariableCreation, environmentVariableUnit(production, region), createdProduction, PreconditionBasis{Unit: environmentVariableUnit(production, region), AnticipatedValue: AnticipateUnchanged(absentVariable)}),
				variableChange(EnvironmentVariableCreation, environmentVariableUnit(production, debug), createdProduction, PreconditionBasis{Unit: environmentVariableUnit(production, debug), AnticipatedValue: AnticipateUnchanged(absentVariable)}),
			},
		},
		{
			name: "deletion in an existing environment is based on the environment and then the planned value",
			settings: []SettingPlan{stagingExistence, {
				Unit: environmentVariableUnit(staging, region), Observed: observation.Observed(setting.VariableValue("us")), Desired: setting.Absent(), Judgment: MismatchJudgment(Applicable()),
			}},
			want: []LogicalChange{{
				ManagedSettings: []configuration.ManagedSetting{{Unit: environmentVariableUnit(staging, region), Desired: setting.Absent()}},
				Operations: []UpdateOperation{{Kind: EnvironmentVariableDeletion, Unit: environmentVariableUnit(staging, region), PreconditionBases: []PreconditionBasis{
					stagingEnvironment, {Unit: environmentVariableUnit(staging, region), AnticipatedValue: AnticipateValue(setting.VariableValue("us"))},
				}}},
			}},
		},
		{
			// 作られたばかりの Environment には消す変数がないため、存在しないことを作成の期待状態に加え、作成のあとの観測で確かめる
			name: "declared absence in an environment to create joins the desired state of that creation without an update operation",
			settings: []SettingPlan{
				productionCreation,
				variablePlan(environmentVariableUnit(production, region), observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), NotComparable),
				{Unit: environmentVariableUnit(production, debug), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), Desired: setting.Absent(), Judgment: NotComparableJudgment(Applicable())},
				{Unit: devUnit, Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Judgment: MismatchJudgment(Applicable())},
				{Unit: environmentVariableUnit(dev, region), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), Desired: setting.Absent(), Judgment: NotComparableJudgment(Applicable())},
			},
			want: []LogicalChange{
				{
					ManagedSettings: []configuration.ManagedSetting{{Unit: productionUnit, Desired: setting.Present()}, {Unit: environmentVariableUnit(production, debug), Desired: setting.Absent()}},
					Operations:      []UpdateOperation{{Kind: EnvironmentCreation, Unit: productionUnit, PreconditionBases: []PreconditionBasis{{Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Absent())}}}},
				},
				variableChange(EnvironmentVariableCreation, environmentVariableUnit(production, region), createdProduction, PreconditionBasis{Unit: environmentVariableUnit(production, region), AnticipatedValue: AnticipateUnchanged(absentVariable)}),
				{
					ManagedSettings: []configuration.ManagedSetting{{Unit: devUnit, Desired: setting.Present()}, {Unit: environmentVariableUnit(dev, region), Desired: setting.Absent()}},
					Operations:      []UpdateOperation{{Kind: EnvironmentCreation, Unit: devUnit, PreconditionBases: []PreconditionBasis{{Unit: devUnit, AnticipatedValue: AnticipateValue(setting.Absent())}}}},
				},
			},
		},
		{
			name: "declared absence follows the deployment branch policy in the desired state of a creation with a mode",
			settings: []SettingPlan{
				productionCreation,
				{
					Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)),
					Desired: setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll)), Judgment: NotComparableJudgment(Applicable()),
				},
				{Unit: environmentVariableUnit(production, debug), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), Desired: setting.Absent(), Judgment: NotComparableJudgment(Applicable())},
			},
			want: []LogicalChange{{
				ManagedSettings: []configuration.ManagedSetting{
					{Unit: productionUnit, Desired: setting.Present()},
					{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Desired: setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll))},
					{Unit: environmentVariableUnit(production, debug), Desired: setting.Absent()},
				},
				Operations: []UpdateOperation{{
					Kind: EnvironmentCreationWithMode, Unit: productionUnit, Mode: setting.DeploymentBranchPolicyAll,
					PreconditionBases: []PreconditionBasis{{Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Absent())}},
				}},
			}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: tc.settings}.logicalChanges(settingdef.All())
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("logicalChanges() =\n%+v\nwant\n%+v", got, tc.want)
			}
		})
	}

	// 対にならない形は、reconcile と judge が作らないため、基準のない更新操作を返さずに panic する
	panics := []struct {
		name     string
		settings []SettingPlan
	}{
		{name: "variable without the plan of its environment panics", settings: []SettingPlan{variablePlan(environmentVariableUnit(staging, region), absentVariable, Mismatch)}},
		{
			name:     "not comparable variable of an existing environment panics",
			settings: []SettingPlan{stagingExistence, variablePlan(environmentVariableUnit(staging, region), observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), NotComparable)},
		},
		{
			name:     "mismatched variable of an environment to create panics",
			settings: []SettingPlan{productionCreation, variablePlan(environmentVariableUnit(production, region), absentVariable, Mismatch)},
		},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("logicalChanges() did not panic")
				}
			}()
			_ = RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: tc.settings}.logicalChanges(settingdef.All())
		})
	}
}

// TestRepositoryPlan_LogicalChangesOfReviewerSet は、担当者の集合の変更予定から導く論理的な設定変更と、その変更前提の基準を確かめる。
//
//trace:checks INV-001 INV-004 FR-010
func TestRepositoryPlan_LogicalChangesOfReviewerSet(t *testing.T) {
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	region := mustVariableName(t, "REGION")
	stagingExistence := SettingPlan{
		Unit: setting.EnvironmentUnit(staging), Observed: observation.Observed(setting.Present()), Desired: setting.Present(),
		EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Judgment: MatchJudgment(),
	}
	stagingEnvironment := PreconditionBasis{Unit: stagingExistence.Unit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7)}
	productionUnit := setting.EnvironmentUnit(production)
	productionCreation := SettingPlan{Unit: productionUnit, Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Judgment: MismatchJudgment(Applicable())}
	creationBasis := PreconditionBasis{Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Absent())}
	createdProduction := PreconditionBasis{Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: CreatedByPrecedingChange()}
	stagingReviewers := setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, staging)
	productionReviewers := setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, production)
	productionPolicy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production)
	stagingPolicy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, staging)
	user1 := setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}}))
	user2 := setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 2}}))
	noReviewers := setting.ReviewerSetValue(setting.ReviewerSetOf(nil))
	all := setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll))
	protected := setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches))
	absentEnvironment := observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource))
	selfReviewPrevented, selfReviewAllowed := setting.BoolValue(true), setting.BoolValue(false)
	stagingPrevent := setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, staging)
	reviewersChange := func(unit setting.Unit, desired setting.Value, bases ...PreconditionBasis) LogicalChange {
		return LogicalChange{
			ManagedSettings: []configuration.ManagedSetting{{Unit: unit, Desired: desired}},
			Operations:      []UpdateOperation{{Kind: ReviewerSetUpdate, Unit: unit, Value: desired, PreconditionBases: bases}},
		}
	}
	cases := []struct {
		name     string
		settings []SettingPlan
		want     []LogicalChange
	}{
		{
			name: "mismatch of an existing environment is one update based on the environment and then the observed reviewers",
			settings: []SettingPlan{
				stagingExistence,
				{Unit: stagingReviewers, Observed: observation.Observed(user1), Desired: user2, Judgment: MismatchJudgment(Applicable())},
			},
			want: []LogicalChange{reviewersChange(stagingReviewers, user2, stagingEnvironment, PreconditionBasis{Unit: stagingReviewers, AnticipatedValue: AnticipateValue(user1)})},
		},
		{
			name: "removing every reviewer bases the update on prevent_self_review discarded as a side effect, after the reviewers",
			settings: []SettingPlan{
				stagingExistence,
				{
					Unit: stagingReviewers, Observed: observation.Observed(user1), Desired: noReviewers, Judgment: MismatchJudgment(Applicable()),
					SideEffects: []SideEffect{{Kind: settingdef.SideEffectPreventSelfReviewDiscarded, Observed: observation.Observed(setting.BoolValue(true))}},
				},
			},
			want: []LogicalChange{{
				ManagedSettings: []configuration.ManagedSetting{{Unit: stagingReviewers, Desired: noReviewers}},
				Operations: []UpdateOperation{{
					Kind: ReviewerSetUpdate, Unit: stagingReviewers, Value: noReviewers,
					PreconditionBases: []PreconditionBasis{stagingEnvironment, {Unit: stagingReviewers, AnticipatedValue: AnticipateValue(user1)}, {Unit: stagingPrevent, AnticipatedValue: AnticipateValue(selfReviewPrevented)}},
				}},
				SideEffectSettings: []setting.Unit{stagingPrevent},
			}},
		},
		{
			name: "removing every reviewer bases the update on prevent_self_review expected to stay false",
			settings: []SettingPlan{
				stagingExistence,
				{
					Unit: stagingReviewers, Observed: observation.Observed(user1), Desired: noReviewers, Judgment: MismatchJudgment(Applicable()),
					SettingsExpectedUnaffected: []SettingExpectedUnaffected{{Key: setting.EnvironmentPreventSelfReview, Observed: observation.Observed(selfReviewAllowed)}},
				},
			},
			want: []LogicalChange{reviewersChange(stagingReviewers, noReviewers, stagingEnvironment, PreconditionBasis{Unit: stagingReviewers, AnticipatedValue: AnticipateValue(user1)}, PreconditionBasis{Unit: stagingPrevent, AnticipatedValue: AnticipateValue(selfReviewAllowed)})},
		},
		{
			name: "removing every reviewer with declared prevent_self_review false that is true is one change of both based on the declared plan",
			settings: []SettingPlan{
				stagingExistence,
				{Unit: stagingReviewers, Observed: observation.Observed(user1), Desired: noReviewers, Judgment: MismatchJudgment(Applicable())},
				{Unit: stagingPrevent, Observed: observation.Observed(selfReviewPrevented), Desired: selfReviewAllowed, Judgment: MismatchJudgment(Applicable())},
			},
			want: []LogicalChange{{
				ManagedSettings: []configuration.ManagedSetting{{Unit: stagingReviewers, Desired: noReviewers}, {Unit: stagingPrevent, Desired: selfReviewAllowed}},
				Operations: []UpdateOperation{{
					Kind: ReviewerSetUpdate, Unit: stagingReviewers, Value: noReviewers,
					PreconditionBases: []PreconditionBasis{stagingEnvironment, {Unit: stagingReviewers, AnticipatedValue: AnticipateValue(user1)}, {Unit: stagingPrevent, AnticipatedValue: AnticipateValue(selfReviewPrevented)}},
				}},
			}},
		},
		{
			name: "removing every reviewer with declared prevent_self_review false that matches is based on it without changing it",
			settings: []SettingPlan{
				stagingExistence,
				{Unit: stagingReviewers, Observed: observation.Observed(user1), Desired: noReviewers, Judgment: MismatchJudgment(Applicable())},
				{Unit: stagingPrevent, Observed: observation.Observed(selfReviewAllowed), Desired: selfReviewAllowed, Judgment: MatchJudgment()},
			},
			want: []LogicalChange{reviewersChange(stagingReviewers, noReviewers, stagingEnvironment, PreconditionBasis{Unit: stagingReviewers, AnticipatedValue: AnticipateValue(user1)}, PreconditionBasis{Unit: stagingPrevent, AnticipatedValue: AnticipateValue(selfReviewAllowed)})},
		},
		{
			name: "replacing reviewers is not based on prevent_self_review",
			settings: []SettingPlan{
				stagingExistence,
				{Unit: stagingReviewers, Observed: observation.Observed(user1), Desired: user2, Judgment: MismatchJudgment(Applicable())},
				{Unit: stagingPrevent, Observed: observation.Observed(selfReviewPrevented), Desired: selfReviewPrevented, Judgment: MatchJudgment()},
			},
			want: []LogicalChange{reviewersChange(stagingReviewers, user2, stagingEnvironment, PreconditionBasis{Unit: stagingReviewers, AnticipatedValue: AnticipateValue(user1)})},
		},
		{
			name: "reviewers of an environment to create follow its creation as another change based on the created environment and then no reviewers",
			settings: []SettingPlan{
				productionCreation,
				{Unit: productionReviewers, Observed: absentEnvironment, Desired: user1, Judgment: NotComparableJudgment(Applicable())},
			},
			want: []LogicalChange{
				{
					ManagedSettings: []configuration.ManagedSetting{{Unit: productionUnit, Desired: setting.Present()}},
					Operations:      []UpdateOperation{{Kind: EnvironmentCreation, Unit: productionUnit, PreconditionBases: []PreconditionBasis{creationBasis}}},
				},
				reviewersChange(productionReviewers, user1, createdProduction, PreconditionBasis{Unit: productionReviewers, AnticipatedValue: AnticipateValue(noReviewers)}),
			},
		},
		{
			// 作られたばかりの Environment は担当者の保護ルールを持たないため、空集合を作成の期待状態に加え、作成のあとの観測で確かめる
			name: "no reviewers in an environment to create join the desired state of the creation between the mode and the declared absence of a variable",
			settings: []SettingPlan{
				productionCreation,
				{Unit: productionPolicy, Observed: absentEnvironment, Desired: all, Judgment: NotComparableJudgment(Applicable())},
				{Unit: productionReviewers, Observed: absentEnvironment, Desired: noReviewers, Judgment: NotComparableJudgment(Applicable())},
				{Unit: environmentVariableUnit(production, region), Observed: absentEnvironment, Desired: setting.Absent(), Judgment: NotComparableJudgment(Applicable())},
			},
			want: []LogicalChange{{
				ManagedSettings: []configuration.ManagedSetting{
					{Unit: productionUnit, Desired: setting.Present()},
					{Unit: productionPolicy, Desired: all},
					{Unit: productionReviewers, Desired: noReviewers},
					{Unit: environmentVariableUnit(production, region), Desired: setting.Absent()},
				},
				Operations: []UpdateOperation{{Kind: EnvironmentCreationWithMode, Unit: productionUnit, Mode: setting.DeploymentBranchPolicyAll, PreconditionBases: []PreconditionBasis{creationBasis}}},
			}},
		},
		{
			name: "no reviewers in an environment to create without a mode join the creation without an update",
			settings: []SettingPlan{
				productionCreation,
				{Unit: productionReviewers, Observed: absentEnvironment, Desired: noReviewers, Judgment: NotComparableJudgment(Applicable())},
			},
			want: []LogicalChange{{
				ManagedSettings: []configuration.ManagedSetting{{Unit: productionUnit, Desired: setting.Present()}, {Unit: productionReviewers, Desired: noReviewers}},
				Operations:      []UpdateOperation{{Kind: EnvironmentCreation, Unit: productionUnit, PreconditionBases: []PreconditionBasis{creationBasis}}},
			}},
		},
		{
			name: "mode and reviewers of one existing environment are two changes in the plan order",
			settings: []SettingPlan{
				stagingExistence,
				{Unit: stagingPolicy, Observed: observation.Observed(all), Desired: protected, Judgment: MismatchJudgment(Applicable())},
				{Unit: stagingReviewers, Observed: observation.Observed(user1), Desired: user2, Judgment: MismatchJudgment(Applicable())},
			},
			want: []LogicalChange{
				{
					ManagedSettings: []configuration.ManagedSetting{{Unit: stagingPolicy, Desired: protected}},
					Operations: []UpdateOperation{{
						Kind: DeploymentBranchPolicyModeUpdate, Unit: stagingPolicy, Mode: setting.DeploymentBranchPolicyProtectedBranches,
						PreconditionBases: []PreconditionBasis{stagingEnvironment, {Unit: stagingPolicy, AnticipatedValue: AnticipateValue(all)}},
					}},
				},
				reviewersChange(stagingReviewers, user2, stagingEnvironment, PreconditionBasis{Unit: stagingReviewers, AnticipatedValue: AnticipateValue(user1)}),
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: tc.settings}.logicalChanges(settingdef.All())
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("logicalChanges() =\n%+v\nwant\n%+v", got, tc.want)
			}
		})
	}

	// 対にならない形は、reconcile と judge が作らないため、基準のない更新操作を返さずに panic する
	panics := []struct {
		name     string
		settings []SettingPlan
	}{
		{
			name:     "reviewers without the plan of their environment panic",
			settings: []SettingPlan{{Unit: stagingReviewers, Observed: observation.Observed(user1), Desired: user2, Judgment: MismatchJudgment(Applicable())}},
		},
		{
			name: "not comparable reviewers of an existing environment panic",
			settings: []SettingPlan{
				stagingExistence,
				{Unit: stagingReviewers, Observed: absentEnvironment, Desired: user1, Judgment: NotComparableJudgment(Applicable())},
			},
		},
		{
			name: "mismatched reviewers of an environment to create panic",
			settings: []SettingPlan{
				productionCreation,
				{Unit: productionReviewers, Observed: observation.Observed(user1), Desired: user2, Judgment: MismatchJudgment(Applicable())},
			},
		},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("logicalChanges() did not panic")
				}
			}()
			_ = RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: tc.settings}.logicalChanges(settingdef.All())
		})
	}
}

// TestRepositoryPlan_LogicalChangesOfPreventSelfReviewWaitTimerAndAdminBypass は、自己承認の禁止、デプロイの待機時間、管理者による迂回の変更予定から導く
// 論理的な設定変更と、その変更前提の基準を確かめる。
//
//trace:checks INV-001 INV-004 FR-010
func TestRepositoryPlan_LogicalChangesOfPreventSelfReviewWaitTimerAndAdminBypass(t *testing.T) {
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	stagingExistence := SettingPlan{
		Unit: setting.EnvironmentUnit(staging), Observed: observation.Observed(setting.Present()), Desired: setting.Present(),
		EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Judgment: MatchJudgment(),
	}
	stagingEnvironment := PreconditionBasis{Unit: stagingExistence.Unit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7)}
	productionUnit := setting.EnvironmentUnit(production)
	productionCreation := SettingPlan{Unit: productionUnit, Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Judgment: MismatchJudgment(Applicable())}
	creation := LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: productionUnit, Desired: setting.Present()}},
		Operations:      []UpdateOperation{{Kind: EnvironmentCreation, Unit: productionUnit, PreconditionBases: []PreconditionBasis{{Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Absent())}}}},
	}
	createdProduction := PreconditionBasis{Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: CreatedByPrecedingChange()}
	stagingReviewers := setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, staging)
	stagingPrevent := setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, staging)
	stagingWait := setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, staging)
	productionReviewers := setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, production)
	productionPrevent := setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, production)
	productionWait := setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, production)
	stagingBypass := setting.EnvironmentSettingUnit(setting.EnvironmentAdminBypass, staging)
	productionBypass := setting.EnvironmentSettingUnit(setting.EnvironmentAdminBypass, production)
	stagingVariable := environmentVariableUnit(staging, mustVariableName(t, "REGION"))
	user1 := setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}}))
	noReviewers := setting.ReviewerSetValue(setting.ReviewerSetOf(nil))
	prevented, allowed := setting.BoolValue(true), setting.BoolValue(false)
	absentEnvironment := observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource))
	change := func(kind UpdateOperationKind, unit setting.Unit, desired setting.Value, bases ...PreconditionBasis) LogicalChange {
		return LogicalChange{
			ManagedSettings: []configuration.ManagedSetting{{Unit: unit, Desired: desired}},
			Operations:      []UpdateOperation{{Kind: kind, Unit: unit, Value: desired, PreconditionBases: bases}},
		}
	}
	cases := []struct {
		name     string
		settings []SettingPlan
		want     []LogicalChange
	}{
		{
			name: "prevent_self_review mismatch of an existing environment is one update based on the environment and then its observed value",
			settings: []SettingPlan{
				stagingExistence,
				{Unit: stagingPrevent, Observed: observation.Observed(allowed), Desired: prevented, Judgment: MismatchJudgment(Applicable())},
			},
			want: []LogicalChange{change(PreventSelfReviewUpdate, stagingPrevent, prevented, stagingEnvironment, PreconditionBasis{Unit: stagingPrevent, AnticipatedValue: AnticipateValue(allowed)})},
		},
		{
			name: "wait_timer mismatch of an existing environment is one update based on the environment and then its observed value",
			settings: []SettingPlan{
				stagingExistence,
				{Unit: stagingWait, Observed: observation.Observed(setting.WaitTimerValue(0)), Desired: setting.WaitTimerValue(30), Judgment: MismatchJudgment(Applicable())},
			},
			want: []LogicalChange{change(WaitTimerUpdate, stagingWait, setting.WaitTimerValue(30), stagingEnvironment, PreconditionBasis{Unit: stagingWait, AnticipatedValue: AnticipateValue(setting.WaitTimerValue(0))})},
		},
		{
			// GitHub は担当者のいない Environment への prevent_self_review を拒むため、担当者の変更のあとに別の PUT で送る
			name: "reviewers, prevent_self_review, wait_timer, and can_admins_bypass of one environment are four changes in this order before its variables",
			settings: []SettingPlan{
				stagingExistence,
				{Unit: stagingReviewers, Observed: observation.Observed(noReviewers), Desired: user1, Judgment: MismatchJudgment(Applicable())},
				{Unit: stagingPrevent, Observed: observation.Observed(allowed), Desired: prevented, Judgment: MismatchJudgment(Applicable())},
				{Unit: stagingWait, Observed: observation.Observed(setting.WaitTimerValue(5)), Desired: setting.WaitTimerValue(0), Judgment: MismatchJudgment(Applicable())},
				{Unit: stagingBypass, Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())},
				{Unit: stagingVariable, Observed: observation.Observed(setting.Absent()), Desired: setting.VariableValue("value"), Judgment: MismatchJudgment(Applicable())},
			},
			want: []LogicalChange{
				change(ReviewerSetUpdate, stagingReviewers, user1, stagingEnvironment, PreconditionBasis{Unit: stagingReviewers, AnticipatedValue: AnticipateValue(noReviewers)}),
				change(PreventSelfReviewUpdate, stagingPrevent, prevented, stagingEnvironment, PreconditionBasis{Unit: stagingPrevent, AnticipatedValue: AnticipateValue(allowed)}),
				change(WaitTimerUpdate, stagingWait, setting.WaitTimerValue(0), stagingEnvironment, PreconditionBasis{Unit: stagingWait, AnticipatedValue: AnticipateValue(setting.WaitTimerValue(5))}),
				change(AdminBypassUpdate, stagingBypass, setting.BoolValue(true), stagingEnvironment, PreconditionBasis{Unit: stagingBypass, AnticipatedValue: AnticipateValue(setting.BoolValue(false))}),
				{
					ManagedSettings: []configuration.ManagedSetting{{Unit: stagingVariable, Desired: setting.VariableValue("value")}},
					Operations: []UpdateOperation{{
						Kind: EnvironmentVariableCreation, Unit: stagingVariable, Value: setting.VariableValue("value"),
						PreconditionBases: []PreconditionBasis{stagingEnvironment, {Unit: stagingVariable, AnticipatedValue: AnticipateValue(setting.Absent())}},
					}},
				},
			},
		},
		{
			// 作られたばかりの Environment は required_reviewers と wait_timer の保護ルールを持たないため、作成直後の値と同じ宣言は送らずに期待状態が成り立つ
			name: "prevent_self_review false and wait_timer 0 of an environment to create join the desired state of the creation without an update",
			settings: []SettingPlan{
				productionCreation,
				{Unit: productionPrevent, Observed: absentEnvironment, Desired: allowed, Judgment: NotComparableJudgment(Applicable())},
				{Unit: productionWait, Observed: absentEnvironment, Desired: setting.WaitTimerValue(0), Judgment: NotComparableJudgment(Applicable())},
			},
			want: []LogicalChange{{
				ManagedSettings: []configuration.ManagedSetting{{Unit: productionUnit, Desired: setting.Present()}, {Unit: productionPrevent, Desired: allowed}, {Unit: productionWait, Desired: setting.WaitTimerValue(0)}},
				Operations:      creation.Operations,
			}},
		},
		{
			// 作られたばかりの Environment は can_admins_bypass が true のため、true の宣言は送らずに期待状態が成り立つ
			name: "can_admins_bypass true of an environment to create joins the desired state of the creation without an update",
			settings: []SettingPlan{
				productionCreation,
				{Unit: productionBypass, Observed: absentEnvironment, Desired: setting.BoolValue(true), Judgment: NotComparableJudgment(Applicable())},
			},
			want: []LogicalChange{{
				ManagedSettings: []configuration.ManagedSetting{{Unit: productionUnit, Desired: setting.Present()}, {Unit: productionBypass, Desired: setting.BoolValue(true)}},
				Operations:      creation.Operations,
			}},
		},
		{
			name: "can_admins_bypass false of an environment to create follows its creation as another change based on the created environment and then the value of a created environment",
			settings: []SettingPlan{
				productionCreation,
				{Unit: productionBypass, Observed: absentEnvironment, Desired: setting.BoolValue(false), Judgment: NotComparableJudgment(Applicable())},
			},
			want: []LogicalChange{
				creation,
				change(AdminBypassUpdate, productionBypass, setting.BoolValue(false), createdProduction, PreconditionBasis{Unit: productionBypass, AnticipatedValue: AnticipateValue(setting.BoolValue(true))}),
			},
		},
		{
			name: "reviewers, prevent_self_review true, and wait_timer of an environment to create follow its creation as other changes based on the created environment and then the values of a created environment",
			settings: []SettingPlan{
				productionCreation,
				{Unit: productionReviewers, Observed: absentEnvironment, Desired: user1, Judgment: NotComparableJudgment(Applicable())},
				{Unit: productionPrevent, Observed: absentEnvironment, Desired: prevented, Judgment: NotComparableJudgment(Applicable())},
				{Unit: productionWait, Observed: absentEnvironment, Desired: setting.WaitTimerValue(30), Judgment: NotComparableJudgment(Applicable())},
			},
			want: []LogicalChange{
				creation,
				change(ReviewerSetUpdate, productionReviewers, user1, createdProduction, PreconditionBasis{Unit: productionReviewers, AnticipatedValue: AnticipateValue(noReviewers)}),
				change(PreventSelfReviewUpdate, productionPrevent, prevented, createdProduction, PreconditionBasis{Unit: productionPrevent, AnticipatedValue: AnticipateValue(allowed)}),
				change(WaitTimerUpdate, productionWait, setting.WaitTimerValue(30), createdProduction, PreconditionBasis{Unit: productionWait, AnticipatedValue: AnticipateValue(setting.WaitTimerValue(0))}),
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: tc.settings}.logicalChanges(settingdef.All())
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("logicalChanges() =\n%+v\nwant\n%+v", got, tc.want)
			}
		})
	}

	// 対にならない形は、reconcile と judge が作らないため、基準のない更新操作を返さずに panic する
	panics := []struct {
		name     string
		settings []SettingPlan
	}{
		{
			name:     "prevent_self_review without the plan of its environment panics",
			settings: []SettingPlan{{Unit: stagingPrevent, Observed: observation.Observed(allowed), Desired: prevented, Judgment: MismatchJudgment(Applicable())}},
		},
		{
			name: "not comparable wait_timer of an existing environment panics",
			settings: []SettingPlan{
				stagingExistence,
				{Unit: stagingWait, Observed: absentEnvironment, Desired: setting.WaitTimerValue(30), Judgment: NotComparableJudgment(Applicable())},
			},
		},
		{
			// 担当者が予定どおりにいない状態から prevent_self_review が変わることは観測から生じず、送れば GitHub が拒むため、黙って落とさない
			name: "prevent_self_review mismatch with declared no reviewers that match panics",
			settings: []SettingPlan{
				stagingExistence,
				{Unit: stagingReviewers, Observed: observation.Observed(noReviewers), Desired: noReviewers, Judgment: MatchJudgment()},
				{Unit: stagingPrevent, Observed: observation.Observed(prevented), Desired: allowed, Judgment: MismatchJudgment(Applicable())},
			},
		},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("logicalChanges() did not panic")
				}
			}()
			_ = RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: tc.settings}.logicalChanges(settingdef.All())
		})
	}
}

func TestRepositoryPlan_SettingPlanOf(t *testing.T) {
	first := SettingPlan{Unit: variableUnit(t, "FIRST"), Desired: setting.VariableValue("1")}
	second := SettingPlan{Unit: variableUnit(t, "SECOND"), Desired: setting.VariableValue("2")}
	got, ok := RepositoryPlan{Settings: []SettingPlan{first, second}}.settingPlanOf(second.Unit)
	if !ok || got.Unit != second.Unit {
		t.Errorf("settingPlanOf(%s) = %+v, %v, want the plan of the same variable name", second.Unit.String(), got, ok)
	}
}

// TestRepositoryPlan_LogicalChangesOfEnvironments は、Environment の変更予定から導く更新操作の形と、その変更前提の基準を確かめる。
//
//trace:checks INV-001 INV-002 INV-003 INV-004 FR-010 FR-011
func TestRepositoryPlan_LogicalChangesOfEnvironments(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	staging := mustEnvironmentName(t, "staging")
	mismatch := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}
	all := setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll))
	protected := setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches))
	creation := SettingPlan{Unit: setting.EnvironmentUnit(production), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Judgment: MismatchJudgment(Applicable())}
	creationMode := SettingPlan{
		Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)),
		Desired: protected, Judgment: NotComparableJudgment(Applicable()),
	}
	existing := SettingPlan{
		Unit: setting.EnvironmentUnit(staging), Observed: observation.Observed(setting.Present()), Desired: setting.Present(),
		EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Judgment: MatchJudgment(),
	}
	modeChange := SettingPlan{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, staging), Observed: observation.Observed(all), Desired: protected, Judgment: MismatchJudgment(Applicable())}
	newRepositoryPlan := func(settings ...SettingPlan) RepositoryPlan {
		return RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: settings}
	}
	productionUnit := setting.EnvironmentUnit(production)
	stagingUnit := setting.EnvironmentUnit(staging)
	stagingPolicyUnit := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, staging)
	productionPolicyUnit := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production)
	allowAutoMerge := LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Desired: setting.BoolValue(true)}},
		Operations: []UpdateOperation{{
			Kind: SettingUpdate, Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Value: setting.BoolValue(true),
			PreconditionBases: []PreconditionBasis{{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), AnticipatedValue: AnticipateValue(setting.BoolValue(false))}},
		}},
	}
	// 作成の基準は存在しないことだけで、方式を宣言していても方式の基準は並ばない
	productionAbsent := []PreconditionBasis{{Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Absent())}}
	createProduction := LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: productionUnit, Desired: setting.Present()}},
		Operations:      []UpdateOperation{{Kind: EnvironmentCreation, Unit: productionUnit, PreconditionBases: productionAbsent}},
	}
	// createProductionWithMode は、デプロイ元制限を desired と宣言した作成の、期待状態と、方式を送る作成の更新操作に、operations を続けたもの。
	createProductionWithMode := func(desired setting.Value, operations ...UpdateOperation) LogicalChange {
		creation := UpdateOperation{Kind: EnvironmentCreationWithMode, Unit: productionUnit, Mode: desired.DeploymentBranchPolicy().Mode(), PreconditionBases: productionAbsent}
		return LogicalChange{
			ManagedSettings: []configuration.ManagedSetting{{Unit: productionUnit, Desired: setting.Present()}, {Unit: productionPolicyUnit, Desired: desired}},
			Operations:      append([]UpdateOperation{creation}, operations...),
		}
	}
	// stagingPolicyChange は、存在する staging のデプロイ元制限を desired にする期待状態と、それを実現する operations からなる論理的な設定変更。
	stagingPolicyChange := func(desired setting.Value, operations ...UpdateOperation) LogicalChange {
		return LogicalChange{ManagedSettings: []configuration.ManagedSetting{{Unit: stagingPolicyUnit, Desired: desired}}, Operations: operations}
	}
	stagingEnvironment := PreconditionBasis{Unit: stagingUnit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7)}
	// stagingModeUpdate は、計画時に observed だった staging の方式を desired の方式にする更新操作。
	// 方式の変更の基準は、Environment が存在し ID が同じこと、方式が計画時の観測値と同じことの順に並ぶ
	stagingModeUpdate := func(observed, desired setting.Value) UpdateOperation {
		return UpdateOperation{
			Kind: DeploymentBranchPolicyModeUpdate, Unit: stagingPolicyUnit, Mode: desired.DeploymentBranchPolicy().Mode(),
			PreconditionBases: []PreconditionBasis{stagingEnvironment, {Unit: stagingPolicyUnit, AnticipatedValue: AnticipateValue(observed)}},
		}
	}
	changeStagingMode := stagingPolicyChange(protected, stagingModeUpdate(all, protected))

	branch := func(name string) setting.DeploymentPattern {
		return setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: name}
	}
	tag := func(name string) setting.DeploymentPattern {
		return setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: name}
	}
	// selectedOf は、個別パターンを引数の並びのまま持つ selected の値。空でも空でない集合として持つ。
	selectedOf := func(patterns ...setting.DeploymentPattern) setting.Value {
		return setting.DeploymentBranchPolicyValue(
			setting.SelectedDeploymentBranchPolicy(append([]setting.DeploymentPattern{}, patterns...)),
		)
	}
	selectedMain := selectedOf(branch("main"))
	selectedPolicyPlan := func(environment setting.EnvironmentName, observed, desired setting.Value, result ReconciliationResult) SettingPlan {
		return SettingPlan{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, environment), Observed: observation.Observed(observed), Desired: desired, Judgment: judgmentOf(result)}
	}
	creationSelected := func(environment setting.EnvironmentName, desired setting.Value) SettingPlan {
		return SettingPlan{
			Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, environment), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)),
			Desired: desired, Judgment: NotComparableJudgment(Applicable()),
		}
	}
	// patternStep は、個別パターンの更新操作一つと、その更新操作の基準のデプロイ元制限の値。
	// 存在する Environment の基準は、存在と ID、デプロイ元制限の値の順に並ぶ。
	type patternStep struct {
		kind    UpdateOperationKind
		pattern setting.DeploymentPattern
		base    setting.Value
	}
	patternSteps := func(steps ...patternStep) []UpdateOperation {
		var operations []UpdateOperation
		for _, step := range steps {
			operations = append(operations, UpdateOperation{
				Kind: step.kind, Unit: stagingPolicyUnit, Pattern: step.pattern,
				PreconditionBases: []PreconditionBasis{stagingEnvironment, {Unit: stagingPolicyUnit, AnticipatedValue: AnticipateValue(step.base)}},
			})
		}
		return operations
	}
	// 作成に続く更新操作の基準は、先行する更新操作が作成して存在することと、デプロイ元制限の値の順に並ぶ。Unit は作成の綴りで作る。
	productionSteps := func(steps ...patternStep) []UpdateOperation {
		var operations []UpdateOperation
		for _, step := range steps {
			operations = append(operations, UpdateOperation{
				Kind: step.kind, Unit: productionPolicyUnit, Pattern: step.pattern,
				PreconditionBases: []PreconditionBasis{{Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: CreatedByPrecedingOperation()}, {Unit: productionPolicyUnit, AnticipatedValue: AnticipateValue(step.base)}},
			})
		}
		return operations
	}

	cases := []struct {
		name     string
		settings []SettingPlan
		want     []LogicalChange
	}{
		{
			name:     "creation without a mode is one update sending no mode and relevant only to the absence",
			settings: []SettingPlan{creation},
			want:     []LogicalChange{createProduction},
		},
		{
			name:     "creation with a mode is one logical change of one update sending the mode at the creation position",
			settings: []SettingPlan{creation, creationMode},
			want:     []LogicalChange{createProductionWithMode(protected)},
		},
		{
			name: "creation paired with the mode of the name differing only in case sends the mode",
			settings: []SettingPlan{creation, func() SettingPlan {
				s := creationMode
				s.Unit = setting.EnvironmentSettingUnit(s.Unit.Key(), mustEnvironmentName(t, "Production"))
				return s
			}()},
			want: []LogicalChange{createProductionWithMode(protected)},
		},
		{
			name:     "mode change of an existing environment is relevant to its identity and then to the observed mode",
			settings: []SettingPlan{existing, modeChange},
			want:     []LogicalChange{changeStagingMode},
		},
		{
			name:     "environment changes follow the other changes in the plan order",
			settings: []SettingPlan{mismatch, creation, creationMode, existing, modeChange},
			want:     []LogicalChange{allowAutoMerge, createProductionWithMode(protected), changeStagingMode},
		},
		{
			name:     "matched environment does not prevent the other logical changes",
			settings: []SettingPlan{mismatch, existing},
			want:     []LogicalChange{allowAutoMerge},
		},
		{
			name:     "all to selected puts the mode and then adds the declared patterns in the declared order, each relevant to the value advanced by the preceding updates",
			settings: []SettingPlan{existing, selectedPolicyPlan(staging, all, selectedOf(branch("main"), tag("v*")), Mismatch)},
			want: []LogicalChange{stagingPolicyChange(selectedOf(branch("main"), tag("v*")), append([]UpdateOperation{stagingModeUpdate(all, selectedOf(branch("main"), tag("v*")))},
				patternSteps(
					patternStep{DeploymentPatternAddition, branch("main"), selectedOf()},
					patternStep{DeploymentPatternAddition, tag("v*"), selectedOf(branch("main"))},
				)...)...)},
		},
		{
			name:     "all to selected without patterns is one mode update",
			settings: []SettingPlan{existing, selectedPolicyPlan(staging, all, selectedOf(), Mismatch)},
			want:     []LogicalChange{stagingPolicyChange(selectedOf(), stagingModeUpdate(all, selectedOf()))},
		},
		{
			name: "selected to selected removes the patterns not declared in the observed order and then adds the missing ones in the declared order without updating the mode",
			settings: []SettingPlan{existing, selectedPolicyPlan(staging,
				selectedOf(branch("b"), branch("a")), selectedOf(branch("d"), branch("a"), branch("c")), Mismatch)},
			want: []LogicalChange{stagingPolicyChange(selectedOf(branch("d"), branch("a"), branch("c")), patternSteps(
				patternStep{DeploymentPatternRemoval, branch("b"), selectedOf(branch("b"), branch("a"))},
				patternStep{DeploymentPatternAddition, branch("d"), selectedOf(branch("a"))},
				patternStep{DeploymentPatternAddition, branch("c"), selectedOf(branch("a"), branch("d"))},
			)...)},
		},
		{
			name:     "selected to no patterns removes each pattern relevant to the value without the patterns removed before",
			settings: []SettingPlan{existing, selectedPolicyPlan(staging, selectedOf(branch("a"), branch("b")), selectedOf(), Mismatch)},
			want: []LogicalChange{stagingPolicyChange(selectedOf(), patternSteps(
				patternStep{DeploymentPatternRemoval, branch("a"), selectedOf(branch("a"), branch("b"))},
				patternStep{DeploymentPatternRemoval, branch("b"), selectedOf(branch("b"))},
			)...)},
		},
		{
			name:     "patterns of the same name and another type are replaced",
			settings: []SettingPlan{existing, selectedPolicyPlan(staging, selectedOf(branch("main")), selectedOf(tag("main")), Mismatch)},
			want: []LogicalChange{stagingPolicyChange(selectedOf(tag("main")), patternSteps(
				patternStep{DeploymentPatternRemoval, branch("main"), selectedOf(branch("main"))},
				patternStep{DeploymentPatternAddition, tag("main"), selectedOf()},
			)...)},
		},
		{
			name:     "creation with patterns is one logical change of the creation followed by the additions relevant to the created environment",
			settings: []SettingPlan{creation, creationSelected(production, selectedOf(branch("main"), tag("v*")))},
			want: []LogicalChange{createProductionWithMode(selectedOf(branch("main"), tag("v*")), productionSteps(
				patternStep{DeploymentPatternAddition, branch("main"), selectedOf()},
				patternStep{DeploymentPatternAddition, tag("v*"), selectedOf(branch("main"))},
			)...)},
		},
		{
			name:     "creation with selected and no patterns is one update",
			settings: []SettingPlan{creation, creationSelected(production, selectedOf())},
			want:     []LogicalChange{createProductionWithMode(selectedOf())},
		},
		{
			name: "desired mode and additions after a creation use the spelling of the creation",
			settings: []SettingPlan{creation, func() SettingPlan {
				return creationSelected(mustEnvironmentName(t, "Production"), selectedMain)
			}()},
			want: []LogicalChange{createProductionWithMode(selectedMain, productionSteps(patternStep{DeploymentPatternAddition, branch("main"), selectedOf()})...)},
		},
		{
			name: "selected of two environments are two logical changes in the plan order",
			settings: []SettingPlan{
				existing, selectedPolicyPlan(staging, all, selectedMain, Mismatch),
				creation, creationSelected(production, selectedMain),
			},
			want: []LogicalChange{
				stagingPolicyChange(selectedMain, append([]UpdateOperation{stagingModeUpdate(all, selectedMain)}, patternSteps(patternStep{DeploymentPatternAddition, branch("main"), selectedOf()})...)...),
				createProductionWithMode(selectedMain, productionSteps(patternStep{DeploymentPatternAddition, branch("main"), selectedOf()})...),
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := newRepositoryPlan(tc.settings...).logicalChanges(settingdef.All())
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("logicalChanges() =\n%+v\nwant\n%+v", got, tc.want)
			}
		})
	}

	// reconcile と judge が作らない組
	panicCases := []struct {
		name     string
		settings []SettingPlan
	}{
		{
			name:     "mode of an absent environment without its creation panics",
			settings: []SettingPlan{creationMode},
		},
		{
			name: "mode of an absent environment following a matched existence panics",
			settings: []SettingPlan{{
				Unit: setting.EnvironmentUnit(production), Observed: observation.Observed(setting.Present()), Desired: setting.Present(),
				EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(1), Judgment: MatchJudgment(),
			}, creationMode},
		},
		{
			name:     "mode mismatch without the existence panics",
			settings: []SettingPlan{modeChange},
		},
		{
			name:     "creation followed by a mode mismatch of the same name panics",
			settings: []SettingPlan{creation, {Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Observed(all), Desired: protected, Judgment: MismatchJudgment(Applicable())}},
		},
		{
			name:     "creation followed by a matched mode of the same name panics",
			settings: []SettingPlan{creation, {Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Observed(protected), Desired: protected, Judgment: MatchJudgment()}},
		},
		{
			name: "applicable not comparable existence panics",
			settings: []SettingPlan{{
				Unit: setting.EnvironmentUnit(production), Observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown), Desired: setting.Present(),
				Judgment: NotComparableJudgment(Applicable()),
			}},
		},
		{
			name: "applicable mode not comparable for another reason panics",
			settings: []SettingPlan{creation, {
				Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production), Observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown),
				Desired: protected, Judgment: NotComparableJudgment(Applicable()),
			}},
		},
	}
	for _, tc := range panicCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("logicalChanges() did not panic")
				}
			}()
			_ = newRepositoryPlan(tc.settings...).logicalChanges(settingdef.All())
		})
	}

	t.Run("matched selected does not prevent the other logical changes", func(t *testing.T) {
		matched := selectedPolicyPlan(staging, selectedMain, selectedMain, Match)
		got := newRepositoryPlan(mismatch, existing, matched).logicalChanges(settingdef.All())
		if want := []LogicalChange{allowAutoMerge}; !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() =\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("change from selected to all stays one update relevant to the observed patterns", func(t *testing.T) {
		got := newRepositoryPlan(existing, selectedPolicyPlan(staging, selectedMain, all, Mismatch)).logicalChanges(settingdef.All())
		want := []LogicalChange{stagingPolicyChange(all, stagingModeUpdate(selectedMain, all))}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() =\n%+v\nwant\n%+v", got, want)
		}
	})
}

// TestRepositoryPlan_LogicalChangesOfEnvironmentDeletion は、Environment の削除の変更予定が、作成と取り違えられずに削除の論理的な設定変更になり、
// 別の Environment の作成や中の設定の変更と、計画の並びで実行されることを確かめる。
//
//trace:checks INV-001 INV-004 FR-011
func TestRepositoryPlan_LogicalChangesOfEnvironmentDeletion(t *testing.T) {
	legacy, production, staging := mustEnvironmentName(t, "legacy"), mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	deletion := SettingPlan{
		Unit: setting.EnvironmentUnit(legacy), Observed: observation.Observed(setting.Present()), Desired: setting.Absent(),
		EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(3), Judgment: MismatchJudgment(Applicable()),
		EnvironmentDeletionLoss: &EnvironmentDeletionLoss{Variables: []observation.Variable{}, Secrets: []observation.EnvironmentSecret{}},
	}
	creation := SettingPlan{Unit: setting.EnvironmentUnit(production), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Judgment: MismatchJudgment(Applicable())}
	stagingExistence := SettingPlan{
		Unit: setting.EnvironmentUnit(staging), Observed: observation.Observed(setting.Present()), Desired: setting.Present(),
		EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), Judgment: MatchJudgment(),
	}
	waitTimer := SettingPlan{
		Unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, staging), Observed: observation.Observed(setting.WaitTimerValue(0)), Desired: setting.WaitTimerValue(30),
		Judgment: MismatchJudgment(Applicable()),
	}
	type step struct {
		kind UpdateOperationKind
		unit setting.Unit
	}
	cases := []struct {
		name     string
		settings []SettingPlan
		want     []step
	}{
		{
			name:     "deletion first is executed first",
			settings: []SettingPlan{deletion, creation, stagingExistence, waitTimer},
			want:     []step{{EnvironmentDeletion, deletion.Unit}, {EnvironmentCreation, creation.Unit}, {WaitTimerUpdate, waitTimer.Unit}},
		},
		{
			name:     "deletion in the middle stays in the middle",
			settings: []SettingPlan{creation, deletion, stagingExistence, waitTimer},
			want:     []step{{EnvironmentCreation, creation.Unit}, {EnvironmentDeletion, deletion.Unit}, {WaitTimerUpdate, waitTimer.Unit}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			changes := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: tc.settings}.logicalChanges(settingdef.All())
			var got []step
			for _, change := range changes {
				for _, operation := range change.Operations {
					got = append(got, step{operation.Kind, operation.Unit})
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("logicalChanges() operations =%+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestLogicalChange_ExcludedFromOutsideSettings は、変更対象外の設定から、変える設定に加えて副作用として提示した設定も除くことを確かめる。
//
//trace:checks INV-001 FR-012
func TestLogicalChange_ExcludedFromOutsideSettings(t *testing.T) {
	change := LogicalChange{
		ManagedSettings:    []configuration.ManagedSetting{{Unit: setting.RepositorySettingUnit(setting.SecretScanningEnabled)}},
		SideEffectSettings: []setting.Unit{setting.RepositorySettingUnit(setting.RepositoryPushProtection)},
	}
	want := []setting.Unit{setting.RepositorySettingUnit(setting.SecretScanningEnabled), setting.RepositorySettingUnit(setting.RepositoryPushProtection)}
	if got := change.ExcludedFromOutsideSettings(); !reflect.DeepEqual(got, want) {
		t.Errorf("ExcludedFromOutsideSettings() = %v, want %v", got, want)
	}
}

//trace:checks INV-001 INV-004 FR-010 FR-011
func TestRepositoryPlan_LogicalChangesOfSecretScanning(t *testing.T) {
	newRepositoryPlan := func(settings ...SettingPlan) RepositoryPlan {
		return RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: settings}
	}
	mismatch := func(key setting.Key, observed, desired bool) SettingPlan {
		return SettingPlan{
			Unit: setting.RepositorySettingUnit(key), Observed: observation.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired),
			Judgment: MismatchJudgment(Applicable()),
		}
	}
	keys := func(changes []LogicalChange) []setting.Key {
		var got []setting.Key
		for _, c := range changes {
			got = append(got, c.ManagedSettings[0].Unit.Key())
		}
		return got
	}
	dependabotAlertsDisabled := SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.DependabotAlerts), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
		Judgment: MismatchJudgment(Applicable()),
	}
	dependabotUpdatesDisabled := SettingPlan{
		Unit:     setting.RepositorySettingUnit(setting.DependabotSecurityUpdates),
		Observed: observation.Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled)),
		Desired:  setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled), Judgment: MismatchJudgment(Applicable()),
	}
	orders := []struct {
		name     string
		settings []SettingPlan
		want     []setting.Key
	}{
		{
			name: "disabling both pairs runs each dependent setting just before its prerequisite",
			settings: []SettingPlan{
				dependabotAlertsDisabled, dependabotUpdatesDisabled,
				mismatch(setting.SecretScanningEnabled, true, false), mismatch(setting.RepositoryPushProtection, true, false),
			},
			want: []setting.Key{setting.DependabotSecurityUpdates, setting.DependabotAlerts, setting.RepositoryPushProtection, setting.SecretScanningEnabled},
		},
		{
			name:     "a dependent setting already before its prerequisite keeps its position",
			settings: []SettingPlan{dependabotUpdatesDisabled, dependabotAlertsDisabled},
			want:     []setting.Key{setting.DependabotSecurityUpdates, setting.DependabotAlerts},
		},
	}
	for _, tc := range orders {
		t.Run(tc.name, func(t *testing.T) {
			got := newRepositoryPlan(tc.settings...).logicalChanges(settingdef.All())
			if !reflect.DeepEqual(keys(got), tc.want) {
				t.Errorf("logicalChanges() order = %v, want %v", keys(got), tc.want)
			}
		})
	}

	self := func(s SettingPlan) PreconditionBasis {
		return PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed)}
	}
	enabling := mismatch(setting.RepositoryPushProtection, false, true)
	disabling := mismatch(setting.RepositoryPushProtection, true, false)
	changes := []struct {
		name      string
		plan      SettingPlan
		wantBases []PreconditionBasis
	}{
		{
			name:      "enabling push protection is relevant to secret scanning being enabled",
			plan:      enabling,
			wantBases: []PreconditionBasis{self(enabling), {Unit: setting.RepositorySettingUnit(setting.SecretScanningEnabled), AnticipatedValue: AnticipateValue(setting.BoolValue(true))}},
		},
		{
			name:      "disabling push protection is relevant only to itself",
			plan:      disabling,
			wantBases: []PreconditionBasis{self(disabling)},
		},
	}
	for _, tc := range changes {
		t.Run(tc.name, func(t *testing.T) {
			got := newRepositoryPlan(tc.plan).logicalChanges(settingdef.All())
			want := []LogicalChange{{
				ManagedSettings: []configuration.ManagedSetting{{Unit: tc.plan.Unit, Desired: tc.plan.Desired}},
				Operations:      []UpdateOperation{{Kind: SettingUpdate, Unit: tc.plan.Unit, Value: tc.plan.Desired, PreconditionBases: tc.wantBases}},
			}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("logicalChanges() = %+v, want %+v", got, want)
			}
		})
	}

	t.Run("disabling secret scanning anticipates push protection of an unknown value to stay unavailable for the same reason", func(t *testing.T) {
		unknown := observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)
		plan := mismatch(setting.SecretScanningEnabled, true, false)
		plan.SideEffects = []SideEffect{{Kind: settingdef.SideEffectPushProtectionDisabled, Observed: unknown}}
		got := newRepositoryPlan(plan).logicalChanges(settingdef.All())
		pushProtection := setting.RepositorySettingUnit(setting.RepositoryPushProtection)
		want := []LogicalChange{{
			ManagedSettings: []configuration.ManagedSetting{{Unit: plan.Unit, Desired: plan.Desired}},
			Operations: []UpdateOperation{{
				Kind: SettingUpdate, Unit: plan.Unit, Value: plan.Desired,
				PreconditionBases: []PreconditionBasis{self(plan), {Unit: pushProtection, AnticipatedValue: AnticipateUnchanged(unknown)}},
			}},
			SideEffectSettings: []setting.Unit{pushProtection},
		}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})
}

// TestRepositoryPlan_LogicalChangesOfDefaultBranch は、デフォルトブランチの変更の変更前提が、計画時の観測値に加えて、宣言したブランチの存在を予定することを確かめる。
//
//trace:checks INV-004
func TestRepositoryPlan_LogicalChangesOfDefaultBranch(t *testing.T) {
	plan := SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.DefaultBranch), Observed: observation.Observed(setting.DefaultBranchValue("main")), Desired: setting.DefaultBranchValue("develop"),
		Judgment: MismatchJudgment(Applicable()),
	}
	got := RepositoryPlan{Settings: []SettingPlan{plan}}.logicalChanges(settingdef.All())
	want := []LogicalChange{{
		ManagedSettings: []configuration.ManagedSetting{{Unit: plan.Unit, Desired: plan.Desired}},
		Operations: []UpdateOperation{{
			Kind: SettingUpdate, Unit: plan.Unit, Value: plan.Desired,
			PreconditionBases: []PreconditionBasis{{Unit: plan.Unit, AnticipatedValue: AnticipateUnchanged(plan.Observed), AnticipatedExistingBranch: "develop"}},
		}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("logicalChanges() = %+v, want %+v", got, want)
	}
}

// TestRepositoryPlan_LogicalChangesOfMergeMessages は、マージメッセージの変更予定をそれぞれ一つの論理的な設定変更にし、
// 対応するマージ方式を無効にする変更予定があるときだけ、マージ方式をまとめた変更より先に実行することを確かめる (General の設計の論理的な設定変更と更新操作)。
//
//trace:checks FR-010 INV-001
func TestRepositoryPlan_LogicalChangesOfMergeMessages(t *testing.T) {
	squashMessage := SettingPlan{
		Unit:     setting.RepositorySettingUnit(setting.SquashMergeCommit),
		Observed: observation.Observed(setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages})),
		Desired:  setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}),
		Judgment: MismatchJudgment(Applicable()),
	}
	mergeCommitMessage := SettingPlan{
		Unit:     setting.RepositorySettingUnit(setting.MergeCommit),
		Observed: observation.Observed(setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle})),
		Desired:  setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}),
		Judgment: MismatchJudgment(Applicable()),
	}
	boolPlan := func(key setting.Key, observed, desired bool) SettingPlan {
		plan := SettingPlan{Unit: setting.RepositorySettingUnit(key), Observed: observation.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired), Judgment: MatchJudgment()}
		if observed != desired {
			plan.Judgment = MismatchJudgment(Applicable())
		}
		return plan
	}
	// keys は、論理的な設定変更を、それぞれが最初に変える管理設定で表す。マージ方式をまとめた変更は、まとめたうちで最初のマージ方式で表す。
	keys := func(changes []LogicalChange) []setting.Key {
		var got []setting.Key
		for _, c := range changes {
			got = append(got, c.ManagedSettings[0].Unit.Key())
		}
		return got
	}
	cases := []struct {
		name     string
		settings []SettingPlan
		want     []setting.Key
	}{
		{
			name:     "two merge messages are separate logical changes in the table order",
			settings: []SettingPlan{squashMessage, mergeCommitMessage},
			want:     []setting.Key{setting.SquashMergeCommit, setting.MergeCommit},
		},
		{
			name:     "enabling squash merge runs the merge methods before the squash merge message",
			settings: []SettingPlan{boolPlan(setting.AllowSquashMerge, false, true), squashMessage},
			want:     []setting.Key{setting.AllowSquashMerge, setting.SquashMergeCommit},
		},
		{
			name:     "disabling squash merge runs the squash merge message before the merge methods",
			settings: []SettingPlan{boolPlan(setting.AllowSquashMerge, true, false), squashMessage},
			want:     []setting.Key{setting.SquashMergeCommit, setting.AllowSquashMerge},
		},
		{
			name:     "squash merge declared true and matching keeps the table order",
			settings: []SettingPlan{boolPlan(setting.AllowSquashMerge, true, true), boolPlan(setting.AllowRebaseMerge, true, false), squashMessage},
			want:     []setting.Key{setting.AllowRebaseMerge, setting.SquashMergeCommit},
		},
		{
			name: "disabling merge commit moves only its message before the merge methods bundled at squash merge",
			settings: []SettingPlan{
				boolPlan(setting.AllowSquashMerge, false, true), boolPlan(setting.AllowMergeCommit, true, false), squashMessage, mergeCommitMessage,
			},
			want: []setting.Key{setting.MergeCommit, setting.AllowSquashMerge, setting.SquashMergeCommit},
		},
		{
			name: "disabling both merge methods runs both messages in the table order before the merge methods",
			settings: []SettingPlan{
				boolPlan(setting.AllowSquashMerge, true, false), boolPlan(setting.AllowMergeCommit, true, false), boolPlan(setting.AllowRebaseMerge, true, true), squashMessage, mergeCommitMessage,
			},
			want: []setting.Key{setting.SquashMergeCommit, setting.MergeCommit, setting.AllowSquashMerge},
		},
		{
			name: "disabling squash merge runs its message before the merge methods and allow_update_branch after them",
			settings: []SettingPlan{
				boolPlan(setting.AllowSquashMerge, true, false), boolPlan(setting.AllowUpdateBranch, false, true), squashMessage,
			},
			want: []setting.Key{setting.SquashMergeCommit, setting.AllowSquashMerge, setting.AllowUpdateBranch},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: tc.settings}.logicalChanges(settingdef.All())
			if !reflect.DeepEqual(keys(got), tc.want) {
				t.Errorf("logicalChanges() order = %v, want %v", keys(got), tc.want)
			}
		})
	}

	t.Run("a merge message change sends its desired value and is based only on its own observation", func(t *testing.T) {
		got := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: []SettingPlan{squashMessage}}.logicalChanges(settingdef.All())
		want := []LogicalChange{{
			ManagedSettings: []configuration.ManagedSetting{{Unit: squashMessage.Unit, Desired: squashMessage.Desired}},
			Operations: []UpdateOperation{{
				Kind: SettingUpdate, Unit: squashMessage.Unit, Value: squashMessage.Desired,
				PreconditionBases: []PreconditionBasis{{Unit: squashMessage.Unit, AnticipatedValue: AnticipateUnchanged(squashMessage.Observed)}},
			}},
		}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("logicalChanges() = %+v, want %+v", got, want)
		}
	})
}

//trace:checks FR-011 INV-001 INV-004
func TestRepositoryPlan_LogicalChangesOfDependabot(t *testing.T) {
	newRepositoryPlan := func(settings ...SettingPlan) RepositoryPlan {
		return RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: settings}
	}
	updatesValue := func(state setting.DependabotSecurityUpdatesState) setting.Value {
		return setting.DependabotSecurityUpdatesValue(state)
	}
	alerts := func(observed, desired bool, unaffected ...SettingExpectedUnaffected) SettingPlan {
		return SettingPlan{
			Unit: setting.RepositorySettingUnit(setting.DependabotAlerts), Observed: observation.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired),
			Judgment: MismatchJudgment(Applicable()), SettingsExpectedUnaffected: unaffected,
		}
	}
	updates := func(observed, desired setting.DependabotSecurityUpdatesState) SettingPlan {
		result := Mismatch
		if updatesValue(observed).Equal(updatesValue(desired)) {
			result = Match
		}
		return SettingPlan{Unit: setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), Observed: observation.Observed(updatesValue(observed)), Desired: updatesValue(desired), Judgment: judgmentOf(result)}
	}
	// changeOf は、計画 s の期待値を送る更新操作一つからなる論理的な設定変更で、基準は s の計画時の観測値と extra である。
	changeOf := func(s SettingPlan, extra ...PreconditionBasis) LogicalChange {
		bases := append([]PreconditionBasis{{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed)}}, extra...)
		return LogicalChange{
			ManagedSettings: []configuration.ManagedSetting{{Unit: s.Unit, Desired: s.Desired}},
			Operations:      []UpdateOperation{{Kind: SettingUpdate, Unit: s.Unit, Value: s.Desired, PreconditionBases: bases}},
		}
	}
	withSideEffectSettings := func(c LogicalChange, units ...setting.Unit) LogicalChange {
		c.SideEffectSettings = units
		return c
	}
	keys := func(changes []LogicalChange) []setting.Key {
		var got []setting.Key
		for _, c := range changes {
			got = append(got, c.ManagedSettings[0].Unit.Key())
		}
		return got
	}
	cases := []struct {
		name     string
		settings []SettingPlan
		want     []setting.Key
	}{
		{
			name:     "disabling both runs security updates before alerts",
			settings: []SettingPlan{alerts(true, false), updates(setting.DependabotSecurityUpdatesEnabled, setting.DependabotSecurityUpdatesDisabled)},
			want:     []setting.Key{setting.DependabotSecurityUpdates, setting.DependabotAlerts},
		},
		{
			name:     "enabling both runs alerts before security updates",
			settings: []SettingPlan{alerts(false, true), updates(setting.DependabotSecurityUpdatesDisabled, setting.DependabotSecurityUpdatesEnabled)},
			want:     []setting.Key{setting.DependabotAlerts, setting.DependabotSecurityUpdates},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := newRepositoryPlan(tc.settings...).logicalChanges(settingdef.All())
			if !reflect.DeepEqual(keys(got), tc.want) {
				t.Errorf("logicalChanges() order = %v, want %v", keys(got), tc.want)
			}
		})
	}

	t.Run("disabling alerts is relevant to the security updates shown as a side effect and to the ones not shown", func(t *testing.T) {
		paused := observation.Observed(updatesValue(setting.DependabotSecurityUpdatesPaused))
		withSideEffect := alerts(true, false)
		withSideEffect.SideEffects = []SideEffect{{Kind: settingdef.SideEffectDependencyGraphDisabled}, {Kind: settingdef.SideEffectDependabotSecurityUpdatesDisabled, Observed: paused}}
		disabled := observation.Observed(updatesValue(setting.DependabotSecurityUpdatesDisabled))
		disabledUpdates := PreconditionBasis{Unit: setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), AnticipatedValue: AnticipateUnchanged(disabled)}
		expectedUnaffected := alerts(true, false, SettingExpectedUnaffected{Key: setting.DependabotSecurityUpdates, Observed: disabled})
		expectedUnaffected.SideEffects = []SideEffect{{Kind: settingdef.SideEffectDependencyGraphDisabled}}
		for _, tc := range []struct {
			plan SettingPlan
			want LogicalChange
		}{
			{plan: withSideEffect, want: withSideEffectSettings(changeOf(withSideEffect, PreconditionBasis{Unit: setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), AnticipatedValue: AnticipateUnchanged(paused)}), setting.RepositorySettingUnit(setting.DependabotSecurityUpdates))},
			{plan: expectedUnaffected, want: changeOf(expectedUnaffected, disabledUpdates)},
		} {
			got := newRepositoryPlan(tc.plan).logicalChanges(settingdef.All())
			if !reflect.DeepEqual(got, []LogicalChange{tc.want}) {
				t.Errorf("logicalChanges() = %+v, want %+v", got, []LogicalChange{tc.want})
			}
		}
	})
}

// TestRepositoryPlan_LogicalChangesOfCodeScanningDefaultSetup は、Default setup の変更予定が、ほかの領域の変更予定と分かれ、
// 最初の変更予定の位置で一度だけ groupedChange にまとまることを確かめる。まとめ方の規則は TestGroupedChange_DefaultSetup が確かめる。
//
//trace:checks FR-011
func TestRepositoryPlan_LogicalChangesOfCodeScanningDefaultSetup(t *testing.T) {
	configure := SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)),
		Desired: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured), Judgment: MismatchJudgment(Applicable()),
	}
	languages := SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.DefaultSetupLanguages), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.DefaultSetupState)),
		Desired: setting.CodeScanningLanguagesValue([]string{"go"}), Judgment: NotComparableJudgment(Applicable()),
	}
	autoMerge := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}
	settings := []SettingPlan{autoMerge, configure, languages}
	want := []LogicalChange{
		{ManagedSettings: []configuration.ManagedSetting{{Unit: autoMerge.Unit, Desired: autoMerge.Desired}}, Operations: []UpdateOperation{operationOf(autoMerge, settingdef.All())}},
		groupedChange(groupingOf(t, setting.DefaultSetupState), settings),
	}
	got := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: settings}.logicalChanges(settingdef.All())
	if !reflect.DeepEqual(got, want) {
		t.Errorf("logicalChanges() = %+v, want %+v", got, want)
	}
}

// TestRepositoryPlan_LogicalChangesOfActionsAndDefaultSetup は、Actions を無効にする変更予定があるときだけ、Default setup の論理的な設定変更を
// Actions の有効状態の論理的な設定変更の前に実行することを確かめる (Security の設計の論理的な設定変更と更新操作)。
//
//trace:checks FR-010 FR-012
func TestRepositoryPlan_LogicalChangesOfActionsAndDefaultSetup(t *testing.T) {
	stateValue := setting.CodeScanningDefaultSetupStateValue
	enabled := func(observed, desired bool) SettingPlan {
		return SettingPlan{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired), Judgment: MismatchJudgment(Applicable())}
	}
	state := func(observed, desired setting.CodeScanningDefaultSetupState) SettingPlan {
		return SettingPlan{Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Observed(stateValue(observed)), Desired: stateValue(desired), Judgment: MismatchJudgment(Applicable())}
	}
	keys := func(changes []LogicalChange) []setting.Key {
		var got []setting.Key
		for _, c := range changes {
			got = append(got, c.ManagedSettings[0].Unit.Key())
		}
		return got
	}
	cases := []struct {
		name     string
		settings []SettingPlan
		want     []setting.Key
	}{
		{
			name:     "disabling actions runs the default setup change before it",
			settings: []SettingPlan{enabled(true, false), state(setting.CodeScanningDefaultSetupConfigured, setting.CodeScanningDefaultSetupNotConfigured)},
			want:     []setting.Key{setting.DefaultSetupState, setting.ActionsEnabled},
		},
		{
			name:     "enabling actions keeps the plan order",
			settings: []SettingPlan{enabled(false, true), state(setting.CodeScanningDefaultSetupNotConfigured, setting.CodeScanningDefaultSetupConfigured)},
			want:     []setting.Key{setting.ActionsEnabled, setting.DefaultSetupState},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: tc.settings}.logicalChanges(settingdef.All())
			if !reflect.DeepEqual(keys(got), tc.want) {
				t.Errorf("logicalChanges() order = %v, want %v", keys(got), tc.want)
			}
		})
	}

}

// TestUpdateOperation_ReflectsAfterProcessing は、Default setup の解析する言語、Query suite、Threat model のどれかを送る更新操作だけが、
// GitHub が受け付けたあとの処理を終えるまで取得の結果に値を反映しない更新操作に当たることを確かめる (Security の設計の更新方式)。
// 状態は構成の途中でも直後に反映されるため、状態だけを送る更新操作は当たらない。
func TestUpdateOperation_ReflectsAfterProcessing(t *testing.T) {
	state := configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Desired: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)}
	languages := configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(setting.DefaultSetupLanguages), Desired: setting.CodeScanningLanguagesValue([]string{"go"})}
	querySuite := configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), Desired: setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended)}
	threatModel := configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(setting.DefaultSetupThreatModel), Desired: setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemote)}
	cases := []struct {
		name      string
		operation UpdateOperation
		want      bool
	}{
		{name: "the state alone is reflected at once", operation: UpdateOperation{Kind: DefaultSetupUpdate, Unit: state.Unit, Settings: []configuration.ManagedSetting{state}}, want: false},
		{name: "the state with languages awaits the processing", operation: UpdateOperation{Kind: DefaultSetupUpdate, Unit: state.Unit, Settings: []configuration.ManagedSetting{state, languages}}, want: true},
		{name: "the query suite alone awaits the processing", operation: UpdateOperation{Kind: DefaultSetupUpdate, Unit: querySuite.Unit, Settings: []configuration.ManagedSetting{querySuite}}, want: true},
		{name: "the threat model alone awaits the processing", operation: UpdateOperation{Kind: DefaultSetupUpdate, Unit: threatModel.Unit, Settings: []configuration.ManagedSetting{threatModel}}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.operation.ReflectsAfterProcessing(); got != tc.want {
				t.Errorf("ReflectsAfterProcessing() = %t, want %t", got, tc.want)
			}
		})
	}

	// 種類だけで当たらないことを確かめるため、当たる設定を持たせる
	for kind := SettingUpdate; kind < DefaultSetupUpdate; kind++ {
		t.Run(fmt.Sprintf("kind %d with languages is reflected at once", kind), func(t *testing.T) {
			operation := UpdateOperation{Kind: kind, Unit: languages.Unit, Settings: []configuration.ManagedSetting{languages}}
			if operation.ReflectsAfterProcessing() {
				t.Error("ReflectsAfterProcessing() = true, want false")
			}
		})
	}

	// 最後の種類の次の値で止まることは、DefaultSetupUpdate が最後の種類で、表と上のループがすべての種類を確かめていることも確かめる
	t.Run("undefined kind panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("ReflectsAfterProcessing() did not panic")
			}
		}()
		(UpdateOperation{Kind: DefaultSetupUpdate + 1}).ReflectsAfterProcessing()
	})
}

// TestPlan_ChangesToApprove は、変更計画から承認の対象を、承認を求める前に全体で導き切る規則を確かめる。
//
//trace:checks INV-002 FR-006 FR-007 FR-008 FR-009
func TestPlan_ChangesToApprove(t *testing.T) {
	zeta, alpha := mustReference(t, "owner/zeta"), mustReference(t, "owner/alpha")
	match := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Judgment: MatchJudgment()}
	mismatch := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}
	notApplicable := SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
		Judgment: NotComparableJudgment(unresolvedConditionOf(setting.SHAPinningRequired)),
	}

	t.Run("each repository plan has its logical changes at the same position, empty without planned changes", func(t *testing.T) {
		p := Plan{Repositories: []RepositoryPlan{
			{Target: zeta, RepositoryID: 1, Settings: []SettingPlan{mismatch}},
			{Target: alpha, RepositoryID: 2, Settings: []SettingPlan{match}},
			{Target: zeta, RepositoryID: 3, Settings: []SettingPlan{mismatch}},
		}}
		got, err := p.ChangesToApprove()
		if err != nil {
			t.Fatalf("ChangesToApprove() error = %v", err)
		}
		changes := p.Repositories[0].logicalChanges(settingdef.All())
		want := []RepositoryChanges{
			{Plan: p.Repositories[0], Changes: changes},
			{Plan: p.Repositories[1]},
			{Plan: p.Repositories[2], Changes: changes},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ChangesToApprove() = %+v, want %+v", got, want)
		}
	})

	// 理由の文言は変更計画の表示が持つため、error は対象と設定だけを挙げる
	notApplicableCases := []struct {
		name         string
		repositories []RepositoryPlan
		want         string
	}{
		{
			name: "not-applicable settings in two repositories are all named in the change plan order",
			repositories: []RepositoryPlan{
				{Target: zeta, Settings: []SettingPlan{mismatch, notApplicable}},
				{Target: alpha, Settings: []SettingPlan{notApplicable}},
			},
			want: "plan cannot be applied: owner/zeta: actions.permissions.sha_pinning_required is not applicable; owner/alpha: actions.permissions.sha_pinning_required is not applicable",
		},
		{
			name: "not-applicable environment is named with its environment name",
			repositories: []RepositoryPlan{{Target: zeta, Settings: []SettingPlan{{
				Unit:     setting.EnvironmentUnit(mustEnvironmentName(t, "cafe")),
				Judgment: NotComparableJudgment(unverifiableValue(observation.UnverifiableExistenceUnknown)),
			}}}},
			want: "plan cannot be applied: owner/zeta: environments.cafe is not applicable",
		},
	}
	for _, tc := range notApplicableCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Plan{Repositories: tc.repositories}.ChangesToApprove()
			if err == nil || err.Error() != tc.want {
				t.Errorf("ChangesToApprove() = %+v, %v, want %q", got, err, tc.want)
			}
			if !errors.Is(err, ErrNotApplicable) {
				t.Errorf("ChangesToApprove() error = %v, want %v", err, ErrNotApplicable)
			}
		})
	}

	// 公開のフィールドで作れる破れた形を、承認を求める前に止める
	t.Run("ruleset value change without an observed ID panics before returning the changes to approve", func(t *testing.T) {
		disabled := protectRuleset()
		disabled.Enforcement = setting.RulesetEnforcementDisabled
		withoutID := SettingPlan{
			Unit: rulesetUnit(t, "protect"), Observed: observation.Observed(setting.RulesetValue(disabled)), Desired: setting.RulesetValue(protectRuleset()),
			Judgment: MismatchJudgment(Applicable()),
		}
		defer func() {
			if recover() == nil {
				t.Error("ChangesToApprove() did not panic")
			}
		}()
		_, _ = Plan{Repositories: []RepositoryPlan{{Target: zeta, Settings: []SettingPlan{withoutID}}}}.ChangesToApprove()
	})
}

// TestPlan_HasNotApplicableChanges は、適用不能な変更予定の有無が、承認の対象を導くときに ErrNotApplicable を返すかと一致することを確かめる。
func TestPlan_HasNotApplicableChanges(t *testing.T) {
	zeta, alpha := mustReference(t, "owner/zeta"), mustReference(t, "owner/alpha")
	mismatch := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())}
	notApplicable := SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
		Judgment: NotComparableJudgment(unresolvedConditionOf(setting.SHAPinningRequired)),
	}
	cases := []struct {
		name string
		plan Plan
		want bool
	}{
		{
			name: "only applicable changes have no not-applicable change",
			plan: Plan{Repositories: []RepositoryPlan{{Target: zeta, Settings: []SettingPlan{mismatch}}, {Target: alpha, Settings: []SettingPlan{mismatch}}}},
			want: false,
		},
		{
			name: "a not-applicable change only in the second repository is found",
			plan: Plan{Repositories: []RepositoryPlan{{Target: zeta, Settings: []SettingPlan{mismatch}}, {Target: alpha, Settings: []SettingPlan{mismatch, notApplicable}}}},
			want: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.plan.HasNotApplicableChanges(); got != tc.want {
				t.Errorf("HasNotApplicableChanges() = %t, want %t", got, tc.want)
			}
			if _, err := tc.plan.ChangesToApprove(); errors.Is(err, ErrNotApplicable) != tc.want {
				t.Errorf("ChangesToApprove() error = %v, want ErrNotApplicable: %t", err, tc.want)
			}
		})
	}
}

// TestCheckUpdateEndpoint は、更新操作の更新要求の宛先を承認の前に決められるかの規則を確かめる。
//
//trace:checks INV-002 INV-004 INV-005
func TestCheckUpdateEndpoint(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	squash := configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(setting.AllowSquashMerge), Desired: setting.BoolValue(true)}
	rebase := configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(setting.AllowRebaseMerge), Desired: setting.BoolValue(false)}
	autoMerge := configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Desired: setting.BoolValue(true)}
	defaultSetupState := configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Desired: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)}
	defaultSetupLanguages := configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(setting.DefaultSetupLanguages), Desired: setting.CodeScanningLanguagesValue([]string{"go"})}
	productionUnit := setting.EnvironmentUnit(production)
	loss := &EnvironmentDeletionLoss{Variables: []observation.Variable{}, Secrets: []observation.EnvironmentSecret{}}
	// environmentDeletion は、production の削除の更新操作で、基準を bases にしたもの。
	environmentDeletion := func(bases ...PreconditionBasis) UpdateOperation {
		return UpdateOperation{Kind: EnvironmentDeletion, Unit: productionUnit, PreconditionBases: bases}
	}

	passing := []struct {
		name      string
		operation UpdateOperation
	}{
		{
			name: "environment deletion based on an observed ID and what it loses passes",
			operation: environmentDeletion(PreconditionBasis{
				Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), AnticipatedEnvironmentDeletionLoss: loss,
			}),
		},
		{name: "setting update with an update endpoint passes", operation: UpdateOperation{Kind: SettingUpdate, Unit: autoMerge.Unit, Value: autoMerge.Desired}},
		{name: "merge methods update sending only merge methods passes", operation: UpdateOperation{Kind: MergeMethodsUpdate, Unit: squash.Unit, Settings: []configuration.ManagedSetting{squash, rebase}}},
		{name: "default setup update sending only default setup settings passes", operation: UpdateOperation{Kind: DefaultSetupUpdate, Unit: defaultSetupState.Unit, Settings: []configuration.ManagedSetting{defaultSetupState, defaultSetupLanguages}}},
		{name: "environment creation passes with the environment endpoint", operation: UpdateOperation{Kind: EnvironmentCreation, Unit: setting.EnvironmentUnit(production)}},
		{
			name: "ruleset deletion based on an observed ID passes without looking up an endpoint",
			operation: UpdateOperation{
				Kind: RulesetDeletion, Unit: rulesetUnit(t, "protect"),
				PreconditionBases: []PreconditionBasis{{Unit: rulesetUnit(t, "protect"), RulesetIdentityBasis: ObservedRulesetIdentityBasis(42)}},
			},
		},
		{
			name: "ruleset value update based on an observed ID passes without looking up an endpoint",
			operation: UpdateOperation{
				Kind: RulesetValueUpdate, Unit: rulesetUnit(t, "protect"), Value: setting.RulesetValue(protectRuleset()),
				PreconditionBases: []PreconditionBasis{{Unit: rulesetUnit(t, "protect"), RulesetIdentityBasis: ObservedRulesetIdentityBasis(42)}},
			},
		},
	}
	for _, tc := range passing {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("checkUpdateEndpoint() panicked: %v", r)
				}
			}()
			checkUpdateEndpoint(tc.operation, settingdef.All())
		})
	}

	panicking := []struct {
		name      string
		operation UpdateOperation
	}{
		{name: "ruleset value update without an observed ID panics", operation: UpdateOperation{Kind: RulesetValueUpdate, Unit: rulesetUnit(t, "protect"), Value: setting.RulesetValue(protectRuleset())}},
		{name: "ruleset deletion without an observed ID panics", operation: UpdateOperation{Kind: RulesetDeletion, Unit: rulesetUnit(t, "protect")}},
		// 承認のあとに作り直された Environment か、示していない値を持つ Environment を消さないため、どちらの基準も欠かせない
		{
			name:      "environment deletion without an observed ID panics",
			operation: environmentDeletion(PreconditionBasis{Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Present()), AnticipatedEnvironmentDeletionLoss: loss}),
		},
		{
			name: "environment deletion without what it loses panics",
			operation: environmentDeletion(PreconditionBasis{
				Unit: productionUnit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7),
			}),
		},
		{
			name: "environment deletion whose bases are of another environment panics",
			operation: environmentDeletion(PreconditionBasis{
				Unit:             setting.EnvironmentUnit(mustEnvironmentName(t, "staging")),
				AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), AnticipatedEnvironmentDeletionLoss: loss,
			}),
		},
		{name: "setting without an update request panics", operation: UpdateOperation{Kind: SettingUpdate, Unit: setting.RepositorySettingUnit("general.unknown")}},
		{name: "merge method updated on its own panics", operation: UpdateOperation{Kind: SettingUpdate, Unit: squash.Unit, Value: squash.Desired}},
		{name: "merge methods update without a setting to send panics", operation: UpdateOperation{Kind: MergeMethodsUpdate, Unit: squash.Unit}},
		{name: "merge methods update with a setting other than a merge method panics", operation: UpdateOperation{Kind: MergeMethodsUpdate, Unit: squash.Unit, Settings: []configuration.ManagedSetting{squash, autoMerge}}},
		{name: "default setup setting updated on its own panics", operation: UpdateOperation{Kind: SettingUpdate, Unit: defaultSetupState.Unit, Value: defaultSetupState.Desired}},
		{name: "default setup update without a setting to send panics", operation: UpdateOperation{Kind: DefaultSetupUpdate, Unit: defaultSetupState.Unit}},
		{name: "default setup update with a setting outside the default setup panics", operation: UpdateOperation{Kind: DefaultSetupUpdate, Unit: defaultSetupState.Unit, Settings: []configuration.ManagedSetting{defaultSetupState, autoMerge}}},
	}
	for _, tc := range panicking {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("checkUpdateEndpoint() did not panic")
				}
			}()
			checkUpdateEndpoint(tc.operation, settingdef.All())
		})
	}
}

// TestCheckUpdateEndpoint_ChangeGroupings は、一つの要求で送るまとめ方のメンバーをまとめた更新操作でだけ送ることを、テスト用のまとめ方で確かめる。
// テスト用の事実は、Issues と Projects を一つの要求で、Wiki と Web コミットのサインオフ必須を順に送る。
func TestCheckUpdateEndpoint_ChangeGroupings(t *testing.T) {
	definitions := settingdef.Definitions{ChangeGroupings: []settingdef.ChangeGrouping{
		{Grouping: settingdef.MergeMethodsGrouping, Members: []setting.Key{setting.HasIssues, setting.HasProjects}, Requests: settingdef.GroupedInOneRequest},
		{Grouping: settingdef.SelectedActionsGrouping, Members: []setting.Key{setting.HasWiki, setting.WebCommitSignoffRequired}, Requests: settingdef.GroupedInSequentialRequests},
	}}
	managed := func(key setting.Key) configuration.ManagedSetting {
		return configuration.ManagedSetting{Unit: setting.RepositorySettingUnit(key), Desired: setting.BoolValue(true)}
	}
	issues, projects, wiki := managed(setting.HasIssues), managed(setting.HasProjects), managed(setting.HasWiki)
	cases := []struct {
		name        string
		operation   UpdateOperation
		definitions settingdef.Definitions
		wantPanic   bool
	}{
		{name: "grouped update sending only the members passes", operation: UpdateOperation{Kind: MergeMethodsUpdate, Unit: issues.Unit, Settings: []configuration.ManagedSetting{issues, projects}}, definitions: definitions},
		{name: "member of a grouping sent in sequential requests is updated on its own", operation: UpdateOperation{Kind: SettingUpdate, Unit: wiki.Unit, Value: wiki.Desired}, definitions: definitions},
		{name: "member of a grouping sent in one request updated on its own panics", operation: UpdateOperation{Kind: SettingUpdate, Unit: issues.Unit, Value: issues.Desired}, definitions: definitions, wantPanic: true},
		{name: "grouped update sending a setting outside the grouping panics", operation: UpdateOperation{Kind: MergeMethodsUpdate, Unit: issues.Unit, Settings: []configuration.ManagedSetting{issues, wiki}}, definitions: definitions, wantPanic: true},
		{name: "grouped update without a grouping of its kind panics", operation: UpdateOperation{Kind: DefaultSetupUpdate, Unit: issues.Unit, Settings: []configuration.ManagedSetting{issues}}, definitions: definitions, wantPanic: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if panicked := recover() != nil; panicked != tc.wantPanic {
					t.Errorf("checkUpdateEndpoint() panicked = %t, want %t", panicked, tc.wantPanic)
				}
			}()
			checkUpdateEndpoint(tc.operation, tc.definitions)
		})
	}
}

// TestOperationOf は、一つの設定の値を送る更新操作の基準を、自身の基準、副作用の基準、更新の前提の基準の順に載せることを、テスト用の事実で確かめる。
// テスト用の事実は、Wiki の更新は Issues が有効でないと成功を応答して反映されず (期待値が有効のときだけ)、Projects が有効でないと拒否される。
// 参照の基準は、デフォルトブランチの期待値がブランチと Environment の両方を参照するテスト用の事実で確かめる。
func TestOperationOf(t *testing.T) {
	enabled := setting.BoolValue(true)
	definitions := settingdef.Definitions{
		UpdatePrerequisites: []settingdef.UpdatePrerequisite{
			settingdef.UnchangedWithout(setting.HasWiki, setting.HasIssues, enabled).OnlyWhenDesired(enabled),
			settingdef.RejectedWithout(setting.HasWiki, setting.HasProjects, settingdef.RequiresValue(enabled)),
		},
	}
	wikiUnit := setting.RepositorySettingUnit(setting.HasWiki)
	plan := func(desired bool) SettingPlan {
		return SettingPlan{Unit: wikiUnit, Observed: observation.Observed(setting.BoolValue(!desired)), Desired: setting.BoolValue(desired), Judgment: MismatchJudgment(Applicable())}
	}
	own := func(observed bool) PreconditionBasis {
		return PreconditionBasis{Unit: wikiUnit, AnticipatedValue: AnticipateValue(setting.BoolValue(observed))}
	}
	cases := []struct {
		name string
		in   SettingPlan
		want []PreconditionBasis
	}{
		{
			name: "enabling anticipates the prerequisite whose response is not a rejection after its own value",
			in:   plan(true),
			want: []PreconditionBasis{own(false), {Unit: setting.RepositorySettingUnit(setting.HasIssues), AnticipatedValue: AnticipateValue(enabled)}},
		},
		{name: "disabling does not anticipate the prerequisite required only for enabling", in: plan(false), want: []PreconditionBasis{own(true)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := UpdateOperation{Kind: SettingUpdate, Unit: wikiUnit, Value: tc.in.Desired, PreconditionBases: tc.want}
			if got := operationOf(tc.in, definitions); !reflect.DeepEqual(got, want) {
				t.Errorf("operationOf() = %+v, want %+v", got, want)
			}
		})
	}

	t.Run("branch reference anticipates the existence of the desired branch on its own basis", func(t *testing.T) {
		branchDefinitions := settingdef.Definitions{References: []settingdef.Reference{
			settingdef.ReferenceToBranch(setting.DefaultBranch, setting.Value.DefaultBranch),
			settingdef.ReferenceToEnvironments(setting.DefaultBranch, func(setting.Value) []string { return []string{"production"} }),
		}}
		unit := setting.RepositorySettingUnit(setting.DefaultBranch)
		in := SettingPlan{Unit: unit, Observed: observation.Observed(setting.DefaultBranchValue("main")), Desired: setting.DefaultBranchValue("develop"), Judgment: MismatchJudgment(Applicable())}
		want := []PreconditionBasis{{Unit: unit, AnticipatedValue: AnticipateValue(setting.DefaultBranchValue("main")), AnticipatedExistingBranch: "develop"}}
		if got := operationOf(in, branchDefinitions).PreconditionBases; !reflect.DeepEqual(got, want) {
			t.Errorf("operationOf().PreconditionBases = %+v, want %+v", got, want)
		}
	})
}

// TestAnticipatesOwnValue は、自身の基準を載せるかの一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki と Projects は Actions が有効のあいだだけ観測でき、Projects の期待値は Actions の有効を含む。
// 観測不能の理由は観測が作れる上位の設定 (Actions の有効状態と Default setup の状態) で作る。
func TestAnticipatesOwnValue(t *testing.T) {
	enabled := settingdef.RequiresValue(setting.BoolValue(true))
	definitions := settingdef.Definitions{
		UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{
			settingdef.KeptOutside(setting.HasWiki, setting.ActionsEnabled, enabled),
			settingdef.KeptOutside(setting.HasProjects, setting.ActionsEnabled, enabled),
		},
		ImpliedStates: []settingdef.ImpliedState{{Setting: setting.HasProjects, Implied: setting.ActionsEnabled, Value: setting.BoolValue(true)}},
	}
	plan := func(key setting.Key, observed observation.SettingObservation[setting.Value]) SettingPlan {
		result := Mismatch
		if _, ok := observed.Value(); !ok {
			result = NotComparable
		}
		return SettingPlan{Unit: setting.RepositorySettingUnit(key), Observed: observed, Judgment: judgmentOf(result)}
	}
	unavailable := observation.Unavailable[setting.Value]
	cases := []struct {
		name string
		in   SettingPlan
		want bool
	}{
		{name: "mismatch anticipates its own value", in: plan(setting.HasWiki, observation.Observed(setting.BoolValue(false))), want: true},
		{
			name: "not comparable because of a retrieval condition resolved by a preceding change does not anticipate its own value",
			in:   plan(setting.HasWiki, unavailable(observation.UpperSettingState(setting.ActionsEnabled))), want: false,
		},
		{
			name: "not comparable because of a retrieval condition resolved by its own desired value anticipates its own value",
			in:   plan(setting.HasProjects, unavailable(observation.UpperSettingState(setting.ActionsEnabled))), want: true,
		},
		{name: "not comparable for an unverifiable reason anticipates its own value", in: plan(setting.HasWiki, unavailable(observation.UnverifiableNotReturned)), want: true},
		{name: "not comparable because of an upper setting outside its chain anticipates its own value", in: plan(setting.HasWiki, unavailable(observation.UpperSettingState(setting.DefaultSetupState))), want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := anticipatesOwnValue(tc.in, definitions); got != tc.want {
				t.Errorf("anticipatesOwnValue() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestRepositoryPlan_CheckImpliedStates は、期待値が含む状態の含む側と含まれる側の計画が同じリポジトリの計画に並ぶ形を止めることを、
// 現行の設定の関係に依存しないテスト用の事実で確かめる。テスト用の事実は、Wiki の期待値が Issues の有効を含む。
func TestRepositoryPlan_CheckImpliedStates(t *testing.T) {
	definitions := settingdef.Definitions{ImpliedStates: []settingdef.ImpliedState{{Setting: setting.HasWiki, Implied: setting.HasIssues, Value: setting.BoolValue(true)}}}
	plan := func(keys ...setting.Key) RepositoryPlan {
		var settings []SettingPlan
		for _, key := range keys {
			settings = append(settings, SettingPlan{Unit: setting.RepositorySettingUnit(key), Desired: setting.BoolValue(true), Judgment: MatchJudgment()})
		}
		return RepositoryPlan{Settings: settings}
	}
	t.Run("implying setting alone passes", func(t *testing.T) {
		plan(setting.HasWiki, setting.HasProjects).checkImpliedStates(definitions)
	})
	t.Run("implied setting alone passes", func(t *testing.T) {
		plan(setting.HasIssues, setting.HasProjects).checkImpliedStates(definitions)
	})
	t.Run("implying and implied settings in the same repository plan panic", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("checkImpliedStates() did not panic")
			}
		}()
		plan(setting.HasIssues, setting.HasWiki).checkImpliedStates(definitions)
	})
}

// TestCheckBeforeApproval は、承認の前に、書き込みのあとで止まらずに実行できる形の論理的な設定変更だけを通すことを確かめる。
// 宛先の確認は TestCheckUpdateEndpoint が確かめるため、宛先を決められる更新操作だけを使う。
func TestCheckBeforeApproval(t *testing.T) {
	autoMerge := setting.RepositorySettingUnit(setting.AllowAutoMerge)
	desired := []configuration.ManagedSetting{{Unit: autoMerge, Desired: setting.BoolValue(true)}}
	operation := UpdateOperation{
		Kind: SettingUpdate, Unit: autoMerge, Value: setting.BoolValue(true),
		PreconditionBases: []PreconditionBasis{{Unit: autoMerge, AnticipatedValue: AnticipateValue(setting.BoolValue(false))}},
	}
	withoutBases := operation
	withoutBases.PreconditionBases = nil
	cases := []struct {
		name      string
		change    LogicalChange
		wantPanic bool
	}{
		{name: "change with a desired state and bases passes", change: LogicalChange{ManagedSettings: desired, Operations: []UpdateOperation{operation}}},
		{name: "change without a desired state panics", change: LogicalChange{Operations: []UpdateOperation{operation}}, wantPanic: true},
		{name: "operation without a precondition basis panics", change: LogicalChange{ManagedSettings: desired, Operations: []UpdateOperation{operation, withoutBases}}, wantPanic: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if panicked := recover() != nil; panicked != tc.wantPanic {
					t.Errorf("checkBeforeApproval() panicked = %v, want %v", panicked, tc.wantPanic)
				}
			}()
			checkBeforeApproval(tc.change, settingdef.All())
		})
	}
}
