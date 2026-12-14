package execution

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// TestConfirmationMismatched は、不一致の確認結果が一致しなかった管理設定を必ず伴うことを確かめる。
//
//trace:checks FR-012
func TestConfirmationMismatched(t *testing.T) {
	t.Run("mismatch carries the mismatched settings in the given order", func(t *testing.T) {
		mismatched := []MismatchedSetting{
			{Unit: setting.RepositorySettingUnit(setting.AllowSquashMerge), Observed: setting.BoolValue(false)},
			{Unit: setting.RepositorySettingUnit(setting.AllowMergeCommit), Observed: setting.BoolValue(true)},
		}
		got := ConfirmationMismatched(mismatched)
		if got.outcome != DesiredStateMismatched || !reflect.DeepEqual(got.mismatched, mismatched) {
			t.Errorf("ConfirmationMismatched() = %v, %v, want %v, %v", got.outcome, got.mismatched, DesiredStateMismatched, mismatched)
		}
	})

	t.Run("mismatch without a mismatched setting panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("ConfirmationMismatched() did not panic")
			}
		}()
		ConfirmationMismatched(nil)
	})
}

// TestDesiredStateConfirmation_Readers は、区別ごとに伴うものだけを読めることを確かめる。
func TestDesiredStateConfirmation_Readers(t *testing.T) {
	unit := setting.RepositorySettingUnit(setting.AllowedActions)
	mismatched := []setting.Unit{setting.RepositorySettingUnit(setting.AllowSquashMerge), setting.RepositorySettingUnit(setting.AllowMergeCommit)}
	failure := OperationFailure{err: observation.ErrUnexpectedResponse}
	reason := observation.UpperSettingState(setting.ActionsEnabled)
	confirmation := ConfirmationMismatched([]MismatchedSetting{
		{Unit: mismatched[0], Observed: setting.BoolValue(false)},
		{Unit: mismatched[1], Observed: setting.BoolValue(true)},
	})

	t.Run("mismatch returns the mismatched settings", func(t *testing.T) {
		if confirmation.Outcome() != DesiredStateMismatched || !slices.Equal(confirmation.Mismatched(), mismatched) {
			t.Errorf("Outcome(), Mismatched() = %v, %v, want %v, %v", confirmation.Outcome(), confirmation.Mismatched(), DesiredStateMismatched, mismatched)
		}
	})

	t.Run("observation failure returns the failure of the operation", func(t *testing.T) {
		got := ConfirmationObservationFailed(failure)
		if got.Outcome() != DesiredStateObservationFailed || got.OperationFailure() != failure || got.FailureKind() != ConfirmationFailureNotConfirmed {
			t.Errorf("Outcome(), OperationFailure(), FailureKind() = %v, %v, %v, want %v, %v, %v",
				got.Outcome(), got.OperationFailure(), got.FailureKind(), DesiredStateObservationFailed, failure, ConfirmationFailureNotConfirmed)
		}
	})

	t.Run("unavailable returns the setting and the reason", func(t *testing.T) {
		got := ConfirmationUnavailable(unit, reason, setting.BoolValue(true))
		gotUnit, gotReason := got.UnavailableSetting()
		if got.Outcome() != DesiredStateUnavailable || gotUnit != unit || gotReason != reason || got.FailureKind() != ConfirmationFailureNotInEffect {
			t.Errorf("Outcome(), UnavailableSetting(), FailureKind() = %v, (%v, %v), %v, want %v, (%v, %v), %v",
				got.Outcome(), gotUnit, gotReason, got.FailureKind(), DesiredStateUnavailable, unit, reason, ConfirmationFailureNotInEffect)
		}
	})
}

// TestConfirmationFailureOfConstructors は、値を比べない確認失敗が Not Confirmed の形を持ち、観測の失敗による確認失敗が error のない失敗を受け付けないことを確かめる。
//
//trace:checks FR-012
func TestConfirmationFailureOfConstructors(t *testing.T) {
	cases := []struct {
		name string
		got  DesiredStateConfirmation
	}{
		{name: "observation failure is not confirmed", got: ConfirmationObservationFailed(OperationFailure{err: observation.ErrUnexpectedResponse})},
		{name: "identity mismatch is not confirmed", got: ConfirmationIdentityMismatch()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got.failureKind != ConfirmationFailureNotConfirmed {
				t.Errorf("got failure kind %v, want ConfirmationFailureNotConfirmed", tc.got.failureKind)
			}
		})
	}

	// 要求の失敗の種類を示せない確認失敗を記録しない
	t.Run("observation failure without the error of the failed operation panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("ConfirmationObservationFailed() did not panic")
			}
		}()
		ConfirmationObservationFailed(OperationFailure{interrupted: true})
	})
}

// TestUnavailableConfirmationFailure は、観測不能の理由と期待値から、確認失敗が Not In Effect か Not Confirmed かを決めることを確かめる。
//
//trace:checks FR-012
func TestUnavailableConfirmationFailure(t *testing.T) {
	ruleset := setting.RulesetValue(setting.Ruleset{})
	cases := []struct {
		name    string
		reason  observation.UnavailableReason
		desired setting.Value
		want    ConfirmationFailureKind
	}{
		{name: "actions disabled is not in effect", reason: observation.UpperSettingState(setting.ActionsEnabled), desired: setting.BoolValue(true), want: ConfirmationFailureNotInEffect},
		{name: "not in use is not in effect", reason: observation.UpperSettingState(setting.AllowedActions), desired: setting.BoolValue(true), want: ConfirmationFailureNotInEffect},
		{name: "public repository is not in effect", reason: observation.RepositoryVisibility(repository.VisibilityPublic), desired: setting.BoolValue(true), want: ConfirmationFailureNotInEffect},
		{name: "private repository is not in effect", reason: observation.RepositoryVisibility(repository.VisibilityPrivate), desired: setting.BoolValue(true), want: ConfirmationFailureNotInEffect},
		{name: "absent environment is not in effect", reason: observation.ParentExistence(setting.EnvironmentResource), desired: setting.BoolValue(true), want: ConfirmationFailureNotInEffect},
		{name: "default setup not configured is not in effect", reason: observation.UpperSettingState(setting.DefaultSetupState), desired: setting.BoolValue(true), want: ConfirmationFailureNotInEffect},
		{name: "existence unknown is not confirmed", reason: observation.UnverifiableExistenceUnknown, desired: ruleset, want: ConfirmationFailureNotConfirmed},
		{name: "unknown value is not confirmed", reason: observation.UnverifiableUnknownValue, desired: setting.BoolValue(true), want: ConfirmationFailureNotConfirmed},
		{name: "value not returned is not confirmed", reason: observation.UnverifiableNotReturned, desired: setting.BoolValue(true), want: ConfirmationFailureNotConfirmed},
		{name: "uninterpreted parts against a ruleset value are not confirmed", reason: observation.UnverifiableUninterpretedParts, desired: ruleset, want: ConfirmationFailureNotConfirmed},
		{name: "uninterpreted parts against the absence are not in effect", reason: observation.UnverifiableUninterpretedParts, desired: setting.Absent(), want: ConfirmationFailureNotInEffect},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := unavailableConfirmationFailure(tc.reason, tc.desired); got != tc.want {
				t.Errorf("unavailableConfirmationFailure(%v) = %v, want %v", tc.reason, got, tc.want)
			}
		})
	}

	undefined := []struct {
		name   string
		reason observation.UnavailableReason
	}{
		{name: "no reason panics", reason: nil},
		{name: "undefined unverifiable reason panics", reason: observation.UnverifiableReason(0)},
	}
	for _, tc := range undefined {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("unavailableConfirmationFailure() did not panic")
				}
			}()
			unavailableConfirmationFailure(tc.reason, setting.BoolValue(true))
		})
	}
}

//trace:checks FR-012
func TestConfirmDesiredState(t *testing.T) {
	change := allowAutoMergeChange()
	cases := []struct {
		name     string
		observed observation.Result
		want     ConfirmationOutcome
	}{
		{
			name:     "desired value matches",
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), boolSetting(setting.AllowAutoMerge, true)),
			want:     DesiredStateMatched,
		},
		{
			name:     "other value is a mismatch",
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), boolSetting(setting.AllowAutoMerge, false)),
			want:     DesiredStateMismatched,
		},
		{
			name:     "different ID is not confirmed even if the value matches",
			observed: observationtest.ResultOf(observationtest.RepositoryID(2), boolSetting(setting.AllowAutoMerge, true)),
			want:     DesiredStateIdentityMismatch,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := confirmDesiredState(1, change, tc.observed); got.outcome != tc.want || got.unavailable != (unavailableManagedSetting{}) {
				t.Errorf("confirmDesiredState() = %v, %v, want %v without an unavailable setting", got.outcome, got.unavailable, tc.want)
			}
		})
	}

	selecting := func(criteria setting.SelectedActionsCriteria) observationtest.Option {
		return observationtest.ActionsSelecting(observation.Observed(criteria), observation.Observed(false))
	}
	allowingAll := observationtest.ActionsAllowing(observation.Observed(setting.AllowedActionsAll), observation.Observed(false))
	selectedCases := []struct {
		name       string
		change     changeplan.LogicalChange
		observed   observationtest.Option
		want       ConfirmationOutcome
		wantReason observation.UnavailableReason
	}{
		{
			name:     "criteria differing from the desired value only in the order of patterns match",
			change:   selectedActionsChange(),
			observed: selecting(setting.SelectedActionsCriteria{VerifiedAllowed: true, PatternsAllowed: []string{"b/*", "a/*"}}),
			want:     DesiredStateMatched,
		},
		{
			name:       "unavailable criteria are unavailable rather than a mismatch",
			change:     selectedActionsChange(),
			observed:   observationtest.ActionsDisabled(),
			want:       DesiredStateUnavailable,
			wantReason: observation.UpperSettingState(setting.ActionsEnabled),
		},
		{
			name:     "policy and criteria both desired, with criteria differing only in the order of patterns, match",
			change:   toSelectedChange(),
			observed: selecting(setting.SelectedActionsCriteria{VerifiedAllowed: true, PatternsAllowed: []string{"b/*", "a/*"}}),
			want:     DesiredStateMatched,
		},
		{
			name:     "selected policy with the criteria GitHub set back is a mismatch of the second desired value",
			change:   toSelectedChange(),
			observed: selecting(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{}}),
			want:     DesiredStateMismatched,
		},
		{
			// ドメインモデルの期待状態の確認結果。観測できた値に期待値と異なるものがあれば、観測不能が残っても不一致になる
			name:     "policy other than selected is a mismatch even though the criteria are unavailable",
			change:   toSelectedChange(),
			observed: allowingAll,
			want:     DesiredStateMismatched,
		},
		{
			// 計画が作らない並び。観測不能の設定が先に並んでも、観測できた値の不一致が優先されることを確かめる
			name: "mismatch after an unavailable desired value in the order of the desired state is still a mismatch",
			change: changeplan.LogicalChange{ManagedSettings: []configuration.ManagedSetting{
				toSelectedChange().ManagedSettings[1], toSelectedChange().ManagedSettings[0],
			}},
			observed: allowingAll,
			want:     DesiredStateMismatched,
		},
		{
			name:       "actions disabled is unavailable for both desired values with the reason",
			change:     toSelectedChange(),
			observed:   observationtest.ActionsDisabled(),
			want:       DesiredStateUnavailable,
			wantReason: observation.UpperSettingState(setting.ActionsEnabled),
		},
	}
	for _, tc := range selectedCases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), tc.observed)
			if got := confirmDesiredState(1, tc.change, observed); got.outcome != tc.want || got.unavailable.reason != tc.wantReason {
				t.Errorf("confirmDesiredState() = %v, %v, want %v, %v", got.outcome, got.unavailable.reason, tc.want, tc.wantReason)
			}
		})
	}

	// 確認結果の表示は、観測不能だった管理設定の種類から文言を選ぶため、理由と同じ管理設定を返す
	t.Run("unavailable desired values return the first unavailable setting in the order of the desired state", func(t *testing.T) {
		change := toSelectedChange()
		observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.ActionsDisabled())
		want := unavailableManagedSetting{unit: change.ManagedSettings[0].Unit, reason: observation.UpperSettingState(setting.ActionsEnabled)}
		if got := confirmDesiredState(1, change, observed); got.unavailable != want {
			t.Errorf("confirmDesiredState() unavailable setting = %v, want %v", got.unavailable, want)
		}
	})

	t.Run("logical change without a desired state panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("confirmDesiredState() did not panic")
			}
		}()
		change := allowAutoMergeChange()
		change.ManagedSettings = nil
		confirmDesiredState(1, change, observationtest.ResultOf(observationtest.RepositoryID(1)))
	})
}

// TestConfirmDesiredState_Environments は、Environment の作成と方式の変更の更新後の判定表を確かめる。
//
//trace:checks INV-004 FR-012
func TestConfirmDesiredState_Environments(t *testing.T) {
	approvedStaging := observedEnvironment(7, "Staging", setting.DeploymentBranchPolicyAll)
	undetermined := observedEnvironment(9, "prodüction", setting.DeploymentBranchPolicyAll)
	cases := []struct {
		name         string
		change       changeplan.LogicalChange
		environments observationtest.Option
		want         ConfirmationOutcome
		wantReason   observation.UnavailableReason
	}{
		{
			name:         "creation without a mode matches when the environment exists under a spelling differing only in case",
			change:       creationChange(t, "production"),
			environments: observationtest.Environments(observedEnvironment(8, "Production", setting.DeploymentBranchPolicyAll)),
			want:         DesiredStateMatched,
		},
		{
			name:         "creation is a mismatch when the environment is absent",
			change:       creationChange(t, "production"),
			environments: observationtest.Environments(approvedStaging),
			want:         DesiredStateMismatched,
		},
		{
			name:         "creation is unavailable when the existence cannot be determined",
			change:       creationChange(t, "production"),
			environments: observationtest.Environments(undetermined),
			want:         DesiredStateUnavailable,
			wantReason:   observation.UnverifiableExistenceUnknown,
		},
		{
			name:         "creation with a mode matches when the environment has the mode",
			change:       creationWithModeChange(t, "production", setting.DeploymentBranchPolicyProtectedBranches),
			environments: observationtest.Environments(observedEnvironment(8, "production", setting.DeploymentBranchPolicyProtectedBranches)),
			want:         DesiredStateMatched,
		},
		{
			name:         "creation with a mode is a mismatch when the environment has another mode",
			change:       creationWithModeChange(t, "production", setting.DeploymentBranchPolicyProtectedBranches),
			environments: observationtest.Environments(observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll)),
			want:         DesiredStateMismatched,
		},
		{
			name:         "mode change matches even if the environment was recreated with another ID",
			change:       modeChange(t, "staging", approvedStaging, setting.DeploymentBranchPolicyProtectedBranches),
			environments: observationtest.Environments(observedEnvironment(8, "staging", setting.DeploymentBranchPolicyProtectedBranches)),
			want:         DesiredStateMatched,
		},
		{
			name:         "mode change is a mismatch when the mode differs",
			change:       modeChange(t, "staging", approvedStaging, setting.DeploymentBranchPolicyProtectedBranches),
			environments: observationtest.Environments(approvedStaging),
			want:         DesiredStateMismatched,
		},
		{
			name:         "mode change is unavailable when the environment is absent",
			change:       modeChange(t, "staging", approvedStaging, setting.DeploymentBranchPolicyProtectedBranches),
			environments: observationtest.Environments(),
			want:         DesiredStateUnavailable,
			wantReason:   observation.ParentExistence(setting.EnvironmentResource),
		},
		{
			name:         "mode change is unavailable when the existence cannot be determined",
			change:       modeChange(t, "staging", approvedStaging, setting.DeploymentBranchPolicyProtectedBranches),
			environments: observationtest.Environments(observedEnvironment(9, "stagïng", setting.DeploymentBranchPolicyProtectedBranches)),
			want:         DesiredStateUnavailable,
			wantReason:   observation.UnverifiableExistenceUnknown,
		},
		{
			// 方式を送らない変更でも、デプロイ元制限の値の全体を期待状態として確かめる
			name: "pattern updates alone are a mismatch when one declared pattern is missing",
			change: deploymentPatternsChange(t, "staging", selectedEnvironment(7, "Staging", []setting.DeploymentPattern{branchPattern("feature/*")}, 11),
				selectedPolicy(branchPattern("main"), branchPattern("release/*"))),
			environments: observationtest.Environments(selectedEnvironment(7, "Staging", []setting.DeploymentPattern{branchPattern("main")}, 12)),
			want:         DesiredStateMismatched,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), tc.environments)
			if got := confirmDesiredState(1, tc.change, observed); got.outcome != tc.want || got.unavailable.reason != tc.wantReason {
				t.Errorf("confirmDesiredState() = %v, %v, want %v, %v", got.outcome, got.unavailable.reason, tc.want, tc.wantReason)
			}
		})
	}
}

// TestConfirmDesiredState_RepositoryVariables は、変数の作成、値の変更、削除の期待状態を、一覧から引いた存在と値で確かめることを確かめる。
//
//trace:checks FR-012
func TestConfirmDesiredState_RepositoryVariables(t *testing.T) {
	cases := []struct {
		name      string
		change    changeplan.LogicalChange
		variables observationtest.Option
		want      ConfirmationOutcome
	}{
		{
			name:      "creation matches when the variable exists with the declared value",
			change:    variableCreationChange(t, "GO_VERSION", "1.27"),
			variables: observationtest.RepositoryVariables(observation.Variable{Name: "GO_VERSION", Value: "1.27"}),
			want:      DesiredStateMatched,
		},
		{
			name:      "creation is a mismatch when the variable exists with another value",
			change:    variableCreationChange(t, "GO_VERSION", "1.27"),
			variables: observationtest.RepositoryVariables(observation.Variable{Name: "GO_VERSION", Value: "1.26"}),
			want:      DesiredStateMismatched,
		},
		{
			name:      "value change is a mismatch when the variable is absent",
			change:    variableValueChange(t, "GO_VERSION", "1.26", "1.27"),
			variables: observationtest.RepositoryVariables(),
			want:      DesiredStateMismatched,
		},
		{
			name:      "deletion matches when the list lacks the variable",
			change:    variableDeletionChange(t, "GO_VERSION", "1.26"),
			variables: observationtest.RepositoryVariables(observation.Variable{Name: "OTHER", Value: "x"}),
			want:      DesiredStateMatched,
		},
		{
			// 削除の要求への成功応答だけでは、存在しないことを確かめたことにならない
			name:      "deletion is a mismatch when the list still has the variable",
			change:    variableDeletionChange(t, "GO_VERSION", "1.26"),
			variables: observationtest.RepositoryVariables(observation.Variable{Name: "GO_VERSION", Value: "1.26"}),
			want:      DesiredStateMismatched,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), tc.variables)
			if got := confirmDesiredState(1, tc.change, observed); got.outcome != tc.want || got.unavailable != (unavailableManagedSetting{}) {
				t.Errorf("confirmDesiredState() = %v, %v, want %v without an unavailable setting", got.outcome, got.unavailable, tc.want)
			}
		})
	}
}

// TestConfirmDesiredState_RulesetValue は、Ruleset の期待状態を、ルールのパラメータのすべてで確かめることを確かめる。
// 値の変更は外部変更の確認でパラメータを比べないため、期待状態の確認が do_not_enforce_on_create も比べる。
//
//trace:checks FR-001 FR-012
func TestConfirmDesiredState_RulesetValue(t *testing.T) {
	name := mustRulesetName(t, "protect")
	unit := setting.RulesetUnit(name)
	value := func(doNotEnforceOnCreate bool) setting.Ruleset {
		return setting.Ruleset{
			Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive,
			Conditions:   setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~DEFAULT_BRANCH"}, Exclude: []string{}}},
			BypassActors: []setting.BypassActor{},
			Rules: []setting.RulesetRule{setting.RequiredStatusChecksRule(setting.RequiredStatusChecksParameters{
				RequiredStatusChecks: []setting.StatusCheck{{Context: "test"}}, StrictRequiredStatusChecksPolicy: true, DoNotEnforceOnCreate: doNotEnforceOnCreate,
			})},
		}
	}
	change := changeplan.LogicalChange{ManagedSettings: []configuration.ManagedSetting{{Unit: unit, Desired: setting.RulesetValue(value(false))}}}
	cases := []struct {
		name     string
		observed setting.Ruleset
		want     ConfirmationOutcome
	}{
		{name: "same value matches", observed: value(false), want: DesiredStateMatched},
		{name: "value whose do_not_enforce_on_create alone differs is a mismatch", observed: value(true), want: DesiredStateMismatched},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Rulesets(observation.InterpretedRuleset(42, "protect", tc.observed)))
			if got := confirmDesiredState(1, change, observed); got.outcome != tc.want {
				t.Errorf("confirmDesiredState() = %v, want %v", got.outcome, tc.want)
			}
		})
	}
}

// TestConfirmDesiredState_RulesetDeletion は、Ruleset の削除の期待状態を、更新後の観測で宣言の名前の Ruleset が存在しないと確かめたときだけ一致にすることを確かめる。
// 存在しないと確かめられない観測を、存在しないと読まない。
//
//trace:checks FR-012 QR-002
func TestConfirmDesiredState_RulesetDeletion(t *testing.T) {
	cases := []struct {
		name       string
		rulesets   []observation.Ruleset
		want       ConfirmationOutcome
		wantReason observation.UnavailableReason
		// wantFailure は、観測不能による確認失敗の形。ほかの確認結果ではゼロ値。
		wantFailure ConfirmationFailureKind
	}{
		{
			name:     "deletion matches when the list lacks the declared name",
			rulesets: []observation.Ruleset{observation.InterpretedRuleset(7, "other", protectRuleset(setting.RulesetEnforcementActive))},
			want:     DesiredStateMatched,
		},
		{
			// 削除の要求への成功応答だけでは、存在しないことを確かめたことにならない
			name:     "deletion is a mismatch when the declared name still has an interpreted value",
			rulesets: []observation.Ruleset{observation.InterpretedRuleset(42, "Protect", protectRuleset(setting.RulesetEnforcementDisabled))},
			want:     DesiredStateMismatched,
		},
		{
			name:        "deletion is not confirmed when only a name that cannot be compared exists",
			rulesets:    []observation.Ruleset{observation.InterpretedRuleset(7, "Protéct", protectRuleset(setting.RulesetEnforcementActive))},
			want:        DesiredStateUnavailable,
			wantReason:  observation.UnverifiableExistenceUnknown,
			wantFailure: ConfirmationFailureNotConfirmed,
		},
		{
			name:        "deletion is not in effect when the declared name exists with uninterpreted parts",
			rulesets:    []observation.Ruleset{observation.UninterpretedRuleset(43, "protect", []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}})},
			want:        DesiredStateUnavailable,
			wantReason:  observation.UnverifiableUninterpretedParts,
			wantFailure: ConfirmationFailureNotInEffect,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Rulesets(tc.rulesets...))

			got := confirmDesiredState(1, rulesetDeletionChange(t, "protect"), observed)

			if got.outcome != tc.want || got.unavailable.reason != tc.wantReason {
				t.Errorf("confirmDesiredState() = %v, %v, want %v with reason %v", got.outcome, got.unavailable, tc.want, tc.wantReason)
			}
			if got.failureKind != tc.wantFailure {
				t.Errorf("confirmDesiredState() failure kind = %v, want %v", got.failureKind, tc.wantFailure)
			}
		})
	}
}

// TestConfirmDesiredState_EnvironmentDeletion は、Environment の削除の期待状態を、更新後の観測で宣言の名前の Environment が存在しないと確かめたときだけ一致にすることを確かめる。
// 成功応答だけで完了にせず、同じ名前の Environment があれば中の設定によらず不一致にし、存在しないと確かめられない観測を存在しないと読まない。
//
//trace:checks FR-012 QR-002
func TestConfirmDesiredState_EnvironmentDeletion(t *testing.T) {
	cases := []struct {
		name       string
		existing   []observation.Environment
		want       ConfirmationOutcome
		wantReason observation.UnavailableReason
	}{
		{name: "deletion matches when the list lacks the declared name", existing: []observation.Environment{observedEnvironment(8, "staging", setting.DeploymentBranchPolicyAll)}, want: DesiredStateMatched},
		{
			// 削除のあとにワークフローが作った、保護ルールのない Environment も不一致にする
			name: "deletion is a mismatch when an environment of the declared name exists", existing: []observation.Environment{observedEnvironment(9, "Production", setting.DeploymentBranchPolicyAll)},
			want: DesiredStateMismatched,
		},
		{
			name: "deletion is not confirmed when only a name that cannot be compared exists", existing: []observation.Environment{observedEnvironment(9, "prodüction", setting.DeploymentBranchPolicyAll)},
			want: DesiredStateUnavailable, wantReason: observation.UnverifiableExistenceUnknown,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(tc.existing...))

			got := confirmDesiredState(1, environmentDeletionChange(t, "production", deletableEnvironment(7, "production")), observed)

			if got.outcome != tc.want || got.unavailable.reason != tc.wantReason {
				t.Errorf("confirmDesiredState() = %v, %v, want %v with reason %v", got.outcome, got.unavailable, tc.want, tc.wantReason)
			}
		})
	}
}

// TestConfirmDesiredState_EnvironmentVariables は、Environment Variable の期待状態を、宣言の名前で引いた Environment の変数の値で確かめ、
// Environment がなければ存在しないことを理由に確認失敗にすることを確かめる。
//
//trace:checks FR-012
func TestConfirmDesiredState_EnvironmentVariables(t *testing.T) {
	staging := func(existing ...observation.Variable) []observation.Environment {
		return []observation.Environment{observedEnvironment(7, "Staging", setting.DeploymentBranchPolicyAll).WithVariables(variables(existing...))}
	}
	change := environmentVariableValueChange(t, "staging", staging(observation.Variable{Name: "REGION", Value: "us-east-1"})[0], "REGION", "us-east-1", "ap-northeast-1")
	cases := []struct {
		name       string
		existing   []observation.Environment
		want       ConfirmationOutcome
		wantReason observation.UnavailableReason
	}{
		{name: "variable with the declared value matches", existing: staging(observation.Variable{Name: "REGION", Value: "ap-northeast-1"}), want: DesiredStateMatched},
		{name: "absent environment is unavailable by its absence", existing: nil, want: DesiredStateUnavailable, wantReason: observation.ParentExistence(setting.EnvironmentResource)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(tc.existing...))
			if got := confirmDesiredState(1, change, observed); got.outcome != tc.want || got.unavailable.reason != tc.wantReason {
				t.Errorf("confirmDesiredState() = %v, %v, want %v, %v", got.outcome, got.unavailable.reason, tc.want, tc.wantReason)
			}
		})
	}
}

// TestConfirmDesiredState_EnvironmentCreationWithAbsentVariable は、作成にまとめた、存在しないことを宣言した変数を、作成のあとの一覧で確かめることを確かめる。
//
//trace:checks FR-012
func TestConfirmDesiredState_EnvironmentCreationWithAbsentVariable(t *testing.T) {
	change := environmentCreationWithAbsentVariableChange(t, "staging", "DEBUG")
	cases := []struct {
		name           string
		existing       []observation.Environment
		want           ConfirmationOutcome
		wantMismatched []setting.Unit
	}{
		{name: "created environment without the variable matches", existing: []observation.Environment{observedEnvironment(8, "staging", setting.DeploymentBranchPolicyAll).WithVariables(variables())}, want: DesiredStateMatched},
		{
			// 作成では先頭の期待値だけでなく、加えた変数の存在しないことも比べる
			name:           "created environment with the variable does not match by the variable",
			existing:       []observation.Environment{observedEnvironment(8, "staging", setting.DeploymentBranchPolicyAll).WithVariables(variables(observation.Variable{Name: "DEBUG", Value: "x"}))},
			want:           DesiredStateMismatched,
			wantMismatched: []setting.Unit{change.ManagedSettings[1].Unit},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(tc.existing...))
			got := confirmDesiredState(1, change, observed)
			if got.outcome != tc.want {
				t.Errorf("confirmDesiredState() = %v, want %v", got.outcome, tc.want)
			}
			if !slices.Equal(got.Mismatched(), tc.wantMismatched) {
				t.Errorf("confirmDesiredState() mismatched settings = %v, want %v", got.Mismatched(), tc.wantMismatched)
			}
		})
	}
}

// TestMismatchedManagedSettings は、期待状態のうち、期待値と異なる値を観測した管理設定を、更新後の観測値とともに期待状態の並びで返すことを確かめる。
//
//trace:checks FR-012 FR-013
func TestMismatchedManagedSettings(t *testing.T) {
	general := func(squash, mergeCommit bool) observation.Result {
		return observationtest.ResultOf(observationtest.RepositoryID(1), boolSetting(setting.AllowSquashMerge, squash), boolSetting(setting.AllowMergeCommit, mergeCommit))
	}
	cases := []struct {
		name     string
		change   changeplan.LogicalChange
		observed observation.Result
		want     []MismatchedSetting
	}{
		{name: "all matching settings return none", change: mergeMethodSwapChange(t), observed: general(true, false), want: nil},
		{
			name: "only the differing one of the bundled settings is returned with its observed value", change: mergeMethodSwapChange(t), observed: general(true, true),
			want: []MismatchedSetting{{Unit: setting.RepositorySettingUnit(setting.AllowMergeCommit), Observed: setting.BoolValue(true)}},
		},
		{
			name: "both differing settings are returned in the order of the desired state", change: mergeMethodSwapChange(t), observed: general(false, true),
			want: []MismatchedSetting{
				{Unit: setting.RepositorySettingUnit(setting.AllowSquashMerge), Observed: setting.BoolValue(false)},
				{Unit: setting.RepositorySettingUnit(setting.AllowMergeCommit), Observed: setting.BoolValue(true)},
			},
		},
		{
			// 値を確認できていない設定を、期待値と異なるとは示さないため
			name: "unavailable setting is not returned", change: toSelectedChange(),
			observed: observationtest.ResultOf(
				observationtest.RepositoryID(1), observationtest.ActionsAllowing(observation.Observed(setting.AllowedActionsAll), observation.Observed(false)),
			),
			want: []MismatchedSetting{{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mismatchedManagedSettings(tc.change, tc.observed); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("mismatchedManagedSettings() = %v, want %v", got, tc.want)
			}
		})
	}
}
