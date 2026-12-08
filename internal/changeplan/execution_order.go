package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// orderingRelation は、実行の順序を決める、前提の設定と、前提の設定に求める状態の組。
// 前提の設定の期待値がこの状態を満たさないとき、依存する設定の変更を前提の設定の変更より先に実行する。設定の依存関係と更新の前提の両方から作る。
type orderingRelation struct {
	prerequisite setting.Key
	required     settingdef.RequiredState
}

// executionOrder は、管理設定の計画 settings を論理的な設定変更の実行順に並べて返す。基本は計画の並び (変更予定の表示順) である。
// 計画の並びの管理の単位を順に取り、その設定を依存する設定とする順序の関係 (orderingRelationsOf) ごとに、同じ計画に前提の設定の計画 (同じ Environment の単位) があり、
// その期待値が求める状態を満たさないとき、移す先が依存する設定の計画より前にあれば、依存する設定の計画を移す先の直前に移す。
// 移す先は、前提の設定が属する変更予定のまとめ方のメンバーの最初の計画で、まとめなければ前提の設定の計画である。まとめた変更は最初のメンバーの位置で実行するため。
// 先に前提を崩す変更を実行すると、依存する設定の変更前提か更新の前提が成り立たなくなるため。
// 前提を成り立たせる変更は、前提の設定が管理の単位の並びで依存する設定より前にあるため (設定の定義の網羅のテスト)、計画の並びのまま先に実行する。
func executionOrder(settings []SettingPlan, definitions settingdef.Definitions) []SettingPlan {
	ordered := slices.Clone(settings)
	for _, s := range settings {
		for _, relation := range orderingRelationsOf(s, definitions) {
			prerequisite := indexOfUnit(ordered, relatedUnit(s.Unit, relation.prerequisite))
			if prerequisite < 0 || relation.required.SatisfiedBy(ordered[prerequisite].Desired) {
				continue
			}
			target := prerequisite
			if g, ok := definitions.GroupingOf(relation.prerequisite); ok {
				target = slices.IndexFunc(ordered, func(p SettingPlan) bool { return slices.Contains(g.Members, p.Unit.Key()) })
			}
			dependent := indexOfUnit(ordered, s.Unit)
			if target >= dependent {
				continue
			}
			moved := ordered[dependent]
			ordered = slices.Insert(slices.Delete(ordered, dependent, dependent+1), target, moved)
		}
	}
	return ordered
}

// moveDefaultSetupBeforeDisablingActions は、Actions を無効と宣言した計画 ordered で、Default setup の計画を Actions の有効状態の計画の直前に、表の並びのまま移す。
// Actions を先に無効にすると、Default setup の取得が未構成を返し、未構成にする変更の変更前提が成り立たなくなるため (Security の設計の論理的な設定変更と更新操作)。
// Actions を無効と宣言して一致したときも移すが、Actions の変更予定がないため実行順は変わらない。
// 変更に伴う副作用の事実を設定の定義に移すまで、設定を名指して判断する。
func moveDefaultSetupBeforeDisablingActions(ordered []SettingPlan) []SettingPlan {
	actions := slices.IndexFunc(ordered, func(s SettingPlan) bool { return s.Unit.Key() == setting.ActionsEnabled })
	if actions < 0 || ordered[actions].Desired.Bool() {
		return ordered
	}
	// 計画の並びは設定の領域の並びで、Default setup の計画は Actions の有効状態の計画より後ろにある
	var defaultSetup, rest []SettingPlan
	for _, s := range ordered[actions:] {
		if s.Unit.Key().Area() == setting.AreaCodeScanningDefaultSetup {
			defaultSetup = append(defaultSetup, s)
		} else {
			rest = append(rest, s)
		}
	}
	return slices.Concat(ordered[:actions], defaultSetup, rest)
}

// orderingRelationsOf は、計画 s の設定を依存する設定とする順序の関係を、設定の依存関係、更新の前提の順に返す。
// 設定の依存関係は、向きによらず関係にする。前提の設定を先に無効にすると、GitHub が依存する設定も無効にし、その変更前提が成り立たなくなるため。
// 更新の前提は、s の期待値への変更が前提を要るときだけ関係にする。要らない向きの変更は、前提を崩す変更より先に実行する理由がないため。
func orderingRelationsOf(s SettingPlan, definitions settingdef.Definitions) []orderingRelation {
	var relations []orderingRelation
	for _, d := range definitions.Dependencies {
		if d.Dependent == s.Unit.Key() {
			relations = append(relations, orderingRelation{prerequisite: d.Prerequisite, required: d.Required()})
		}
	}
	for _, p := range definitions.PrerequisitesOf(s.Unit.Key()) {
		if p.AppliesTo(s.Desired) {
			relations = append(relations, orderingRelation{prerequisite: p.Prerequisite(), required: p.Required()})
		}
	}
	return relations
}

// indexOfUnit は、計画 ordered のうち管理の単位 unit の計画の位置を返す。なければ -1 を返す。
func indexOfUnit(ordered []SettingPlan, unit setting.Unit) int {
	return slices.IndexFunc(ordered, func(s SettingPlan) bool { return s.Unit.Same(unit) })
}
