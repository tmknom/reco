package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// groupedChange は、同じリポジトリの管理設定の計画 settings のうち、一つの要求で送るまとめ方 grouping のメンバーの変更予定を、計画の並びで、
// 一つの更新操作からなる一つの論理的な設定変更にまとめる。
// 基準は、まとめた各変更予定の計画時の観測結果と、その副作用の設定で、宣言していないメンバーと一致したメンバーは含めない。
// まとめた要求を送る更新操作の種類を持たないまとめ方と、メンバーの変更予定がない形は、送るものが決まらないため止まる。
func groupedChange(grouping settingdef.ChangeGrouping, settings []SettingPlan) LogicalChange {
	kind, ok := groupedUpdateKind(grouping.Grouping)
	if !ok {
		return invariant.Violated[LogicalChange]("changeplan: grouping %d is not sent in one request", int(grouping.Grouping))
	}
	var desired []configuration.ManagedSetting
	var bases []PreconditionBasis
	var sideEffects []setting.Unit
	for _, s := range settings {
		if !slices.Contains(grouping.Members, s.Unit.Key()) || !s.IsPlannedChange() {
			continue
		}
		desired = append(desired, configuration.ManagedSetting{Unit: s.Unit, Desired: s.Desired})
		bases = append(bases, PreconditionBasis{Unit: s.Unit, AnticipatedValue: AnticipateUnchanged(s.Observed)})
		bases = append(bases, sideEffectBases(s)...)
		sideEffects = append(sideEffects, sideEffectSettingsOf(s)...)
	}
	if len(desired) == 0 {
		return invariant.Violated[LogicalChange]("changeplan: no change of grouping %d to bundle", int(grouping.Grouping))
	}
	return LogicalChange{
		ManagedSettings:    desired,
		Operations:         []UpdateOperation{{Kind: kind, Unit: desired[0].Unit, Settings: desired, PreconditionBases: bases}},
		SideEffectSettings: sideEffects,
	}
}

// followerOf は、順に要求を送るまとめ方の先頭のメンバーの変更予定 leader に続けて送る、後続のメンバーの比較不能な変更予定と真を返す。
// leader の期待値が後続のメンバーの更新の前提を成り立たせ、後続のメンバーが同じ計画で比較不能なときに限る。
// 後続のメンバーは、先頭のメンバーの変更のあとでなければ観測も更新もできないため、先頭の変更が成り立たせる状態を予定して続けて送る。
func followerOf(leader SettingPlan, settings []SettingPlan, definitions settingdef.Definitions) (SettingPlan, bool) {
	g, ok := definitions.GroupingOf(leader.Unit.Key())
	if !ok || g.Requests != settingdef.GroupedInSequentialRequests || g.Members[0] != leader.Unit.Key() || !leader.IsPlannedChange() {
		return SettingPlan{}, false
	}
	for _, key := range g.Members[1:] {
		follower, ok := settingPlanIn(settings, relatedUnit(leader.Unit, key))
		if ok && follower.Judgment.Result() == NotComparable && enablesPrerequisiteOf(key, leader, definitions) {
			return follower, true
		}
	}
	return SettingPlan{}, false
}

// requiresFollower は、変更予定 leader が、順に要求を送るまとめ方の先頭のメンバーで、その期待値が後続のメンバーの更新の前提を成り立たせるかを返す。
// 成り立たせる先頭の変更は、後続のメンバーの比較不能な変更予定と対でしか計画に現れない (設定宣言の組み合わせの規則と観測の取得条件)。
func requiresFollower(leader SettingPlan, definitions settingdef.Definitions) bool {
	g, ok := definitions.GroupingOf(leader.Unit.Key())
	if !ok || g.Requests != settingdef.GroupedInSequentialRequests || g.Members[0] != leader.Unit.Key() {
		return false
	}
	return slices.ContainsFunc(g.Members[1:], func(key setting.Key) bool { return enablesPrerequisiteOf(key, leader, definitions) })
}

// groupedUpdateKind は、一つの要求で送るまとめ方 g の、まとめた要求を送る更新操作の種類と真を返す。順に要求を送るまとめ方は一つの種類を持たないため偽を返す。
// 更新操作の種類は送る更新要求の形で、更新エンドポイントの契約の事実を設定の定義に移すまで、まとめ方を名指して決める。
func groupedUpdateKind(g settingdef.Grouping) (UpdateOperationKind, bool) {
	switch g {
	case settingdef.MergeMethodsGrouping:
		return MergeMethodsUpdate, true
	case settingdef.DefaultSetupGrouping:
		return DefaultSetupUpdate, true
	case settingdef.SelectedActionsGrouping:
		return 0, false
	}
	return invariant.UnhandledCase[UpdateOperationKind](g), false
}

// enablesPrerequisiteOf は、変更予定 leader の期待値が、key の設定の更新の前提のうち leader の設定を前提とするものを成り立たせるかを返す。
func enablesPrerequisiteOf(key setting.Key, leader SettingPlan, definitions settingdef.Definitions) bool {
	return slices.ContainsFunc(definitions.PrerequisitesOf(key), func(p settingdef.UpdatePrerequisite) bool {
		return p.Prerequisite() == leader.Unit.Key() && p.Required().SatisfiedBy(leader.Desired)
	})
}
