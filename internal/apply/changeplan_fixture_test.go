package apply

import (
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

func newRepositoryPlan(t *testing.T, settings ...changeplan.SettingPlan) changeplan.RepositoryPlan {
	t.Helper()
	return newRepositoryPlanOf(t, "owner/repo", 1, settings...)
}

// newRepositoryPlanOf は、name の対象リポジトリを ID id と観測した、リポジトリの計画。
func newRepositoryPlanOf(t *testing.T, name string, id repository.ID, settings ...changeplan.SettingPlan) changeplan.RepositoryPlan {
	t.Helper()
	return changeplan.RepositoryPlan{Target: mustReference(t, name), RepositoryID: id, Settings: settings}
}

// protectRuleset は、全体を解釈できた Ruleset の値として、既定のブランチの削除を制限し、Repository の admin に常に迂回を許す値を返す。
// 値の変更の前後は enforcement で作り分ける。
func protectRuleset(enforcement setting.RulesetEnforcement) setting.Ruleset {
	return setting.Ruleset{
		Target:       setting.RulesetTargetBranch,
		Enforcement:  enforcement,
		Conditions:   setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~DEFAULT_BRANCH"}, Exclude: []string{}}},
		BypassActors: []setting.BypassActor{{ActorType: setting.BypassActorRepositoryRole, ActorID: 5, BypassMode: setting.BypassModeAlways}},
		Rules:        []setting.RulesetRule{setting.DeletionRule()},
	}
}

// rulesetMismatch は、計画時に observed と観測した、宣言の名前 name の Ruleset を、enforcement が active の protectRuleset にする適用可能な変更予定。
func rulesetMismatch(t *testing.T, name string, observed setting.Value) changeplan.SettingPlan {
	t.Helper()
	return changeplan.SettingPlan{
		Unit: setting.RulesetUnit(mustRulesetName(t, name)), Observed: observation.Observed(observed),
		Desired: setting.RulesetValue(protectRuleset(setting.RulesetEnforcementActive)), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}
}

// rulesetValueMismatch は、計画時に ID が id で enforcement が disabled の protectRuleset と観測した、宣言の名前 name の Ruleset を、
// enforcement が active の protectRuleset にする適用可能な値の変更予定。
func rulesetValueMismatch(t *testing.T, name string, id observation.RulesetID) changeplan.SettingPlan {
	t.Helper()
	plan := rulesetMismatch(t, name, setting.RulesetValue(protectRuleset(setting.RulesetEnforcementDisabled)))
	plan.RulesetIdentityBasis = changeplan.ObservedRulesetIdentityBasis(id)
	return plan
}

// allowAutoMergeMismatch は、allow_auto_merge を false から true にする適用可能な変更予定。
func allowAutoMergeMismatch() changeplan.SettingPlan {
	return changeplan.SettingPlan{
		Unit:     setting.RepositorySettingUnit(setting.AllowAutoMerge),
		Observed: observation.Observed(setting.BoolValue(false)),
		Desired:  setting.BoolValue(true),
		Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}
}

// deleteBranchOnMergeMismatch は、delete_branch_on_merge を false から true にする適用可能な変更予定。
func deleteBranchOnMergeMismatch() changeplan.SettingPlan {
	return changeplan.SettingPlan{
		Unit:     setting.RepositorySettingUnit(setting.DeleteBranchOnMerge),
		Observed: observation.Observed(setting.BoolValue(false)),
		Desired:  setting.BoolValue(true),
		Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}
}

// enableActionsNotComparable は、Actions が無効のリポジトリで Actions 許可ポリシーを local_only と宣言した、
// 比較不能で適用可能な変更予定。選択方式の Actions 許可条件が失われる可能性を副作用として伴う。
func enableActionsNotComparable() changeplan.SettingPlan {
	return changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)),
		Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly), Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
		SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))}},
	}
}

// shaPinningRequiredNotApplicable は、Actions が無効で観測不能だった sha_pinning_required の、理由つきの適用不能な変更予定。
func shaPinningRequiredNotApplicable() changeplan.SettingPlan {
	c, _ := settingdef.All().UpperStateRetrievalOf(setting.SHAPinningRequired)
	return changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
		Judgment: changeplan.NotComparableJudgment(changeplan.NotApplicableUnresolvedCondition(c)),
	}
}

func newPlan(t *testing.T, settings ...changeplan.SettingPlan) changeplan.Plan {
	t.Helper()
	return changeplan.Plan{Repositories: []changeplan.RepositoryPlan{newRepositoryPlan(t, settings...)}}
}
