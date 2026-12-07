package changeplan

import (
	"reflect"
	"runtime"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestEnvironmentDeletionLossOf は、存在する Environment の削除で失われる値の全体を読めたときだけ、
// 承認の前に示し変更前提で比べるもの (失われる値、変数、Secret) を計画時の観測から作り、読めないときは示せない理由と、知らない種類の保護ルールがあればそれを返すことを確かめる。
//
//trace:checks INV-001 FR-007
func TestEnvironmentDeletionLossOf(t *testing.T) {
	existing := observation.Environment{ID: 7, Name: "Production", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()}
	variables := []observation.Variable{{Name: "REGION", Value: "eu"}}
	secrets := []observation.EnvironmentSecret{{Name: "TOKEN", UpdatedAt: "2026-01-02T03:04:05Z"}}
	deletedValue := setting.EnvironmentDeletedValue{
		DeploymentBranchPolicy: setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll),
		ReviewerSet:            setting.ReviewerSetOfRule(nil),
	}
	unknownRules := []observation.UninterpretedPart{{Kind: observation.UninterpretedProtectionRuleType, Name: "custom"}}
	withUnknownRule := existing
	withUnknownRule.UninterpretedProtectionRules = unknownRules
	waitTimerNotReturned := existing
	waitTimerNotReturned.Protection.WaitTimer = observation.Unavailable[int](observation.UnverifiableNotReturned)
	cases := []struct {
		name        string
		environment observation.Environment
		want        *EnvironmentDeletionLoss
		wantReason  observation.UnavailableReason
		wantRules   []observation.UninterpretedPart
	}{
		{
			name:        "environment whose deleted value can be shown has the deleted value, variables, and secrets",
			environment: readForDeletionLoss(existing, variables, secrets...),
			want:        &EnvironmentDeletionLoss{DeletedValue: deletedValue, Variables: variables, Secrets: secrets},
		},
		{
			name:        "environment with an unknown protection rule has only the reason and the protection rule",
			environment: readForDeletionLoss(withUnknownRule, variables, secrets...),
			wantReason:  observation.UnverifiableUninterpretedParts,
			wantRules:   unknownRules,
		},
		{
			name:        "environment whose wait timer was not returned has only the reason",
			environment: readForDeletionLoss(waitTimerNotReturned, variables, secrets...),
			wantReason:  observation.UnverifiableNotReturned,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, reason, rules := environmentDeletionLossOf(tc.environment)
			if !reflect.DeepEqual(got, tc.want) || reason != tc.wantReason || !reflect.DeepEqual(rules, tc.wantRules) {
				t.Errorf("environmentDeletionLossOf() = (%+v, %v, %+v), want (%+v, %v, %+v)", got, reason, rules, tc.want, tc.wantReason, tc.wantRules)
			}
		})
	}

	// 読んでいない変数か Secret を、ない一覧として示さない。失われる値を示せるかによらず、一覧を引く前に止まる
	readVariables := observation.Variables{}
	readSecrets := observation.EnvironmentSecrets{}
	panics := []struct {
		name        string
		environment observation.Environment
	}{
		{name: "environment without its variables read panics", environment: existing.WithSecrets(readSecrets)},
		{name: "environment without its secrets read panics", environment: existing.WithVariables(readVariables)},
		{name: "environment with an unknown protection rule without its secrets read panics", environment: withUnknownRule.WithVariables(readVariables)},
		{name: "environment with an unknown protection rule without its variables read panics", environment: withUnknownRule.WithSecrets(readSecrets)},
		{name: "environment with an unknown protection rule without anything read panics", environment: withUnknownRule},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				r := recover()
				if r == nil {
					t.Fatal("environmentDeletionLossOf() did not panic")
				}
				if _, isRuntimeError := r.(runtime.Error); isRuntimeError {
					t.Errorf("environmentDeletionLossOf() stopped by a runtime error: %v", r)
				}
			}()
			environmentDeletionLossOf(tc.environment)
		})
	}
}

// TestSettingPlan_SideEffectEnvironmentDeletionLoss は、一覧を持たない副作用の種類が読む、削除で失われるものを計画から返し、持たない計画では止まることを確かめる。
func TestSettingPlan_SideEffectEnvironmentDeletionLoss(t *testing.T) {
	loss := EnvironmentDeletionLoss{
		DeletedValue: setting.EnvironmentDeletedValue{WaitTimer: 5},
		Variables:    []observation.Variable{{Name: "REGION", Value: "eu"}},
		Secrets:      []observation.EnvironmentSecret{{Name: "TOKEN"}},
	}
	plan := SettingPlan{
		Unit:     setting.EnvironmentUnit(mustEnvironmentName(t, "legacy")),
		Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), Judgment: MismatchJudgment(Applicable()),
	}

	t.Run("plan with the deletion loss returns it", func(t *testing.T) {
		withLoss := plan
		withLoss.EnvironmentDeletionLoss = &loss
		if got := withLoss.SideEffectEnvironmentDeletionLoss(); !reflect.DeepEqual(got, loss) {
			t.Errorf("SideEffectEnvironmentDeletionLoss() = %+v, want %+v", got, loss)
		}
	})
	t.Run("plan without the deletion loss panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("SideEffectEnvironmentDeletionLoss() did not panic for a plan without the environment deletion loss")
			}
		}()
		_ = plan.SideEffectEnvironmentDeletionLoss()
	})
}
