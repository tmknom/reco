package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestRepositoryPlan_EnvironmentChangeOfModeMismatchPanicsWithoutMatchedExistence は、存在する Environment の方式の不一致を、
// 同じ名前の存在の計画が一致でなければ論理的な設定変更にせず panic することを確かめる。
// 作成の計画と組むと、存在しない Environment の ID を基準にした方式の変更になるため。
//
//trace:checks INV-004
func TestRepositoryPlan_EnvironmentChangeOfModeMismatchPanicsWithoutMatchedExistence(t *testing.T) {
	staging := mustEnvironmentName(t, "staging")
	creation := SettingPlan{Unit: setting.EnvironmentUnit(staging), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Judgment: MismatchJudgment(Applicable())}
	all := setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll))
	protected := setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches))
	modeChange := SettingPlan{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, staging), Observed: observation.Observed(all), Desired: protected, Judgment: MismatchJudgment(Applicable())}
	r := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: []SettingPlan{creation, modeChange}}
	defer func() {
		if recover() == nil {
			t.Error("environmentChangeOf() did not panic")
		}
	}()
	_, _ = r.environmentChangeOf(modeChange)
}

// TestEnvironmentDeletionOf は、Environment の削除の変更予定を、存在しないことを期待状態にし、値を送らない削除の更新操作一つにして、
// 計画時の存在、ID、削除で失われるものを一つの基準に載せることを確かめる。承認のあとに作り直されたか変わった Environment を消さないため。
//
//trace:checks INV-001 INV-004 FR-011
func TestEnvironmentDeletionOf(t *testing.T) {
	unit := setting.EnvironmentUnit(mustEnvironmentName(t, "legacy"))
	loss := &EnvironmentDeletionLoss{DeletedValue: setting.EnvironmentDeletedValue{WaitTimer: 30}, Variables: []observation.Variable{{Name: "REGION", Value: "eu"}}}
	deletion := SettingPlan{
		Unit: unit, Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7),
		Judgment: MismatchJudgment(Applicable()), EnvironmentDeletionLoss: loss,
	}

	got := environmentDeletionOf(deletion)
	want := LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: unit, Desired: setting.Absent()}},
		Operations: []UpdateOperation{{
			Kind: EnvironmentDeletion, Unit: unit,
			PreconditionBases: []PreconditionBasis{{
				Unit: unit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), AnticipatedEnvironmentDeletionLoss: loss,
			}},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("environmentDeletionOf() =\n%+v\nwant\n%+v", got, want)
	}

	t.Run("deletion without what it loses panics", func(t *testing.T) {
		withoutLoss := deletion
		withoutLoss.EnvironmentDeletionLoss = nil
		defer func() {
			if recover() == nil {
				t.Error("environmentDeletionOf() did not panic")
			}
		}()
		environmentDeletionOf(withoutLoss)
	})
}

// TestCreatedValueOfPanicsOnSettingOtherThanProtectionItem は、作成直後の値を持たない設定を不変条件の破れとすることを確かめる。
func TestCreatedValueOfPanicsOnSettingOtherThanProtectionItem(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("createdValueOf() did not panic")
		}
	}()
	createdValueOf(setting.EnvironmentDeploymentBranchPolicy)
}
