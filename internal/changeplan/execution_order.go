package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// orderingRelation は、実行の順序を決める関係。この設定の変更を、other を state から離れさせる変更より先に実行する。
// 変更に伴う副作用 (起こす設定と保たれる状態) と更新の前提 (前提の設定と求める状態) の両方から作り、どちらの語でもない名前で持つ。
type orderingRelation struct {
	other setting.Key
	state settingdef.RequiredState
}

// executionOrder は、管理設定の計画 settings を論理的な設定変更の実行順に並べて返す。基本は計画の並び (RepositoryPlan.Settings の並び) である。
// 計画の並びの管理の単位を順に取り、その設定の順序の関係 (orderingRelationsOf) ごとに、同じ計画に関係の other の計画 (同じ Environment の単位) があり、
// その期待値が state を満たさないとき、移す先がその設定の計画より前にあれば、その設定の計画を移す先の直前に移す。
// 移す先は、other が属する変更予定のまとめ方のメンバーの最初の計画で、まとめなければ other の計画である。まとめた変更は最初のメンバーの位置で実行するため。
// other を先に state から離れさせると、その設定の変更前提か更新の前提が成り立たなくなるため。
// other を state に入れる変更は、other が管理の単位の並びでその設定より前にあるため (設定の定義の網羅のテスト)、計画の並びのまま先に実行する。
func executionOrder(settings []SettingPlan, definitions settingdef.Definitions) []SettingPlan {
	ordered := slices.Clone(settings)
	for _, s := range settings {
		for _, relation := range orderingRelationsOf(s, definitions) {
			other := indexOfUnit(ordered, relatedUnit(s.Unit, relation.other))
			if other < 0 || relation.state.SatisfiedBy(ordered[other].Desired) {
				continue
			}
			target := other
			if g, ok := definitions.GroupingOf(relation.other); ok {
				target = slices.IndexFunc(ordered, func(p SettingPlan) bool { return slices.Contains(g.Members, p.Unit.Key()) })
			}
			current := indexOfUnit(ordered, s.Unit)
			if target >= current {
				continue
			}
			moved := ordered[current]
			ordered = slices.Insert(slices.Delete(ordered, current, current+1), target, moved)
		}
	}
	return ordered
}

// orderingRelationsOf は、計画 s の設定の順序の関係を、
// 変更に伴う副作用 (設定の依存関係から導いたもの、明示したもの)、更新の前提の順に返す。
// s の設定を受ける設定とする値を変える副作用は、向きによらず、起こす設定を other、保たれる状態を state にする。起こす設定を先に保たれる状態の外にすると、
// GitHub が受ける設定を副作用のあとの値にし、s の変更前提が成り立たなくなるため。
// 更新の前提は、s の期待値への変更が前提を要るときだけ、前提の設定を other、求める状態を state にする。要らない向きの変更は、前提を崩す変更より先に実行する理由がないため。
func orderingRelationsOf(s SettingPlan, definitions settingdef.Definitions) []orderingRelation {
	var relations []orderingRelation
	for _, e := range definitions.ValueSideEffectsOn(s.Unit.Key()) {
		relations = append(relations, orderingRelation{other: e.Cause(), state: e.Kept()})
	}
	for _, p := range definitions.PrerequisitesOf(s.Unit.Key()) {
		if p.AppliesTo(s.Desired) {
			relations = append(relations, orderingRelation{other: p.Prerequisite(), state: p.Required()})
		}
	}
	return relations
}

// indexOfUnit は、計画 ordered のうち管理の単位 unit の計画の位置を返す。なければ -1 を返す。
func indexOfUnit(ordered []SettingPlan, unit setting.Unit) int {
	return slices.IndexFunc(ordered, func(s SettingPlan) bool { return s.Unit.Same(unit) })
}
