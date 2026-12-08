// Package settingdef は、設定の定義を持つ。設定の定義は、GitHub が設定のあいだに定める関係と、設定ごとの判断の事実を、
// 計画の一般規則が設定の名前を列挙せずに引ける形で一か所に置いたものである。
// 事実の種類ごとの型と、すべての設定の事実を持ち、事実を使う判断は持たない。判断は事実を引数で受け取る一般規則が持つ。
package settingdef

import "github.com/tmknom/reco/internal/setting"

// Definitions は、設定の定義の事実を種類ごとに並べたもの。並びはトップレベルのキー (general、actions、environments、security、rulesets) の順で、
// その中では設定ごとの設計の並びである。
type Definitions struct {
	Dependencies           []Dependency
	UpdatePrerequisites    []UpdatePrerequisite
	CombinationConstraints []CombinationConstraint
	ValueRanges            []ValueRange
	References             []Reference
	ChangeGroupings        []ChangeGrouping
}

// All は、すべての設定の事実を返す。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しい値を返す。
func All() Definitions {
	var d Definitions
	for _, part := range []Definitions{general(), actions(), environments(), security(), rulesets()} {
		d.Dependencies = append(d.Dependencies, part.Dependencies...)
		d.UpdatePrerequisites = append(d.UpdatePrerequisites, part.UpdatePrerequisites...)
		d.CombinationConstraints = append(d.CombinationConstraints, part.CombinationConstraints...)
		d.ValueRanges = append(d.ValueRanges, part.ValueRanges...)
		d.References = append(d.References, part.References...)
		d.ChangeGroupings = append(d.ChangeGroupings, part.ChangeGroupings...)
	}
	return d
}

// PrerequisitesOf は、dependent を依存する設定とする更新の前提を、事実の並びで返す。なければ nil を返す。
func (d Definitions) PrerequisitesOf(dependent setting.Key) []UpdatePrerequisite {
	var found []UpdatePrerequisite
	for _, p := range d.UpdatePrerequisites {
		if p.dependent == dependent {
			found = append(found, p)
		}
	}
	return found
}

// DependencyOn は、prerequisite を前提の設定とする設定の依存関係と真を返す。前提の設定でなければ偽を返す。
func (d Definitions) DependencyOn(prerequisite setting.Key) (Dependency, bool) {
	for _, dependency := range d.Dependencies {
		if dependency.Prerequisite == prerequisite {
			return dependency, true
		}
	}
	return Dependency{}, false
}

// CombinationConstraintOf は、member が属する組み合わせの制約と真を返す。属さなければ偽を返す。
func (d Definitions) CombinationConstraintOf(member setting.Key) (CombinationConstraint, bool) {
	for _, c := range d.CombinationConstraints {
		if c.has(member) {
			return c, true
		}
	}
	return CombinationConstraint{}, false
}

// ValueRangeOf は、key の設定できる値の範囲と真を返す。範囲を持たなければ偽を返す。
func (d Definitions) ValueRangeOf(key setting.Key) (ValueRange, bool) {
	for _, r := range d.ValueRanges {
		if r.Setting == key {
			return r, true
		}
	}
	return ValueRange{}, false
}

// ReferencesOf は、key が参照するものの存在の事実を、事実の並びで返す。なければ nil を返す。
func (d Definitions) ReferencesOf(key setting.Key) []Reference {
	var found []Reference
	for _, r := range d.References {
		if r.setting == key {
			found = append(found, r)
		}
	}
	return found
}

// GroupingOf は、member が属する変更予定のまとめ方と真を返す。属さなければ偽を返す。
func (d Definitions) GroupingOf(member setting.Key) (ChangeGrouping, bool) {
	for _, g := range d.ChangeGroupings {
		if g.has(member) {
			return g, true
		}
	}
	return ChangeGrouping{}, false
}
