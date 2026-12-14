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
	UpperStateRetrievals   []RetrievalUnderUpperState
	VisibilityRetrievals   []RetrievalInVisibility
	ParentRetrievals       []RetrievalUnderParent
	ImpliedStates          []ImpliedState
	// ValueSideEffects は、明示した値を変える副作用で、設定の依存関係から導くものを含まない。両方を引くには ValueSideEffectsCausedBy か ValueSideEffectsOn を使う。
	ValueSideEffects        []ValueSideEffect
	UnobservedSideEffects   []UnobservedSideEffect
	TransitionNotes         []TransitionNote
	UnknownValueNotations   []UnknownValueNotation
	UpdateEndpointContracts []UpdateEndpointContract
	MismatchCauses          []MismatchCause
	RejectionCauses         []RejectionCause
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
		d.UpperStateRetrievals = append(d.UpperStateRetrievals, part.UpperStateRetrievals...)
		d.VisibilityRetrievals = append(d.VisibilityRetrievals, part.VisibilityRetrievals...)
		d.ParentRetrievals = append(d.ParentRetrievals, part.ParentRetrievals...)
		d.ImpliedStates = append(d.ImpliedStates, part.ImpliedStates...)
		d.ValueSideEffects = append(d.ValueSideEffects, part.ValueSideEffects...)
		d.UnobservedSideEffects = append(d.UnobservedSideEffects, part.UnobservedSideEffects...)
		d.TransitionNotes = append(d.TransitionNotes, part.TransitionNotes...)
		d.UnknownValueNotations = append(d.UnknownValueNotations, part.UnknownValueNotations...)
		d.UpdateEndpointContracts = append(d.UpdateEndpointContracts, part.UpdateEndpointContracts...)
		d.MismatchCauses = append(d.MismatchCauses, part.MismatchCauses...)
		d.RejectionCauses = append(d.RejectionCauses, part.RejectionCauses...)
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

// UpperStateRetrievalOf は、lower を下位とする上位の設定の状態の取得条件と真を返す。下位でなければ偽を返す。
func (d Definitions) UpperStateRetrievalOf(lower setting.Key) (RetrievalUnderUpperState, bool) {
	for _, c := range d.UpperStateRetrievals {
		if c.lower == lower {
			return c, true
		}
	}
	return RetrievalUnderUpperState{}, false
}

// UpperStateRetrievalExplaining は、lower から上位の連なりをたどり、上位が upper の取得条件と真を返す。連なりに upper がなければ偽を返す。
// 下位の設定は上位の観測不能の理由を引き継ぐため、理由が名指す上位の設定から、成り立たなかった取得条件を引くのに使う。
func (d Definitions) UpperStateRetrievalExplaining(lower, upper setting.Key) (RetrievalUnderUpperState, bool) {
	for c, ok := d.UpperStateRetrievalOf(lower); ok; c, ok = d.UpperStateRetrievalOf(c.upper) {
		if c.upper == upper {
			return c, true
		}
	}
	return RetrievalUnderUpperState{}, false
}

// UpperStateRetrievalsUnder は、upper を上位とする取得条件を、事実の並びで返す。なければ nil を返す。
func (d Definitions) UpperStateRetrievalsUnder(upper setting.Key) []RetrievalUnderUpperState {
	var found []RetrievalUnderUpperState
	for _, c := range d.UpperStateRetrievals {
		if c.upper == upper {
			found = append(found, c)
		}
	}
	return found
}

// LowerSettingsOf は、upper を上位とする取得条件の下位の設定を、事実の並びで返す。なければ nil を返す。下位の下位は含めない。
func (d Definitions) LowerSettingsOf(upper setting.Key) []setting.Key {
	var lowers []setting.Key
	for _, c := range d.UpperStateRetrievalsUnder(upper) {
		lowers = append(lowers, c.lower)
	}
	return lowers
}

// DescendantsOf は、key の下位の設定と、その下位 (推移的) を返す。なければ nil を返す。並びは定めない。
func (d Definitions) DescendantsOf(key setting.Key) []setting.Key {
	var descendants []setting.Key
	for _, lower := range d.LowerSettingsOf(key) {
		descendants = append(descendants, lower)
		descendants = append(descendants, d.DescendantsOf(lower)...)
	}
	return descendants
}

// VisibilityRetrievalOf は、key か、その上位の連なりのどれかが持つ公開範囲の取得条件と真を返す。どれも持たなければ偽を返す。
// 下位の設定は、上位の観測不能の理由を引き継ぐため、上位の公開範囲の取得条件に従う。
func (d Definitions) VisibilityRetrievalOf(key setting.Key) (RetrievalInVisibility, bool) {
	for _, c := range d.VisibilityRetrievals {
		if c.Setting == key {
			return c, true
		}
	}
	if c, ok := d.UpperStateRetrievalOf(key); ok {
		return d.VisibilityRetrievalOf(c.upper)
	}
	return RetrievalInVisibility{}, false
}

// ImpliedStatesOf は、key の期待値が含む状態を、事実の並びで返す。なければ nil を返す。
func (d Definitions) ImpliedStatesOf(key setting.Key) []ImpliedState {
	var found []ImpliedState
	for _, s := range d.ImpliedStates {
		if s.Setting == key {
			found = append(found, s)
		}
	}
	return found
}

// ValueSideEffectsCausedBy は、cause を起こす設定とする値を変える副作用を、設定の依存関係から導いたもの、明示したものの順に返す。なければ nil を返す。
func (d Definitions) ValueSideEffectsCausedBy(cause setting.Key) []ValueSideEffect {
	var found []ValueSideEffect
	for _, e := range d.valueSideEffects() {
		if e.cause == cause {
			found = append(found, e)
		}
	}
	return found
}

// ValueSideEffectsOn は、affected を受ける設定とする値を変える副作用を、設定の依存関係から導いたもの、明示したものの順に返す。なければ nil を返す。
func (d Definitions) ValueSideEffectsOn(affected setting.Key) []ValueSideEffect {
	var found []ValueSideEffect
	for _, e := range d.valueSideEffects() {
		if e.affected == affected {
			found = append(found, e)
		}
	}
	return found
}

// UnobservedSideEffectsOf は、cause を起こす設定とする観測しない設定の副作用を、事実の並びで返す。なければ nil を返す。
func (d Definitions) UnobservedSideEffectsOf(cause setting.Key) []UnobservedSideEffect {
	var found []UnobservedSideEffect
	for _, e := range d.UnobservedSideEffects {
		if e.Cause == cause {
			found = append(found, e)
		}
	}
	return found
}

// TransitionNotesOf は、key の遷移の注記の事実を、事実の並びで返す。並びは添える注記の並びである。なければ nil を返す。
func (d Definitions) TransitionNotesOf(key setting.Key) []TransitionNote {
	var found []TransitionNote
	for _, n := range d.TransitionNotes {
		if n.setting == key {
			found = append(found, n)
		}
	}
	return found
}

// UnknownValueNotationOf は、key の知らない値になる応答の表記と真を返す。持たなければ偽を返す。
func (d Definitions) UnknownValueNotationOf(key setting.Key) (UnknownValueNotation, bool) {
	for _, n := range d.UnknownValueNotations {
		if n.Setting == key {
			return n, true
		}
	}
	return UnknownValueNotation{}, false
}

// MismatchCausesOf は、key に添える不一致の候補の事実を、事実の並びで返す。なければ nil を返す。
func (d Definitions) MismatchCausesOf(key setting.Key) []MismatchCause {
	var found []MismatchCause
	for _, c := range d.MismatchCauses {
		if c.setting == key {
			found = append(found, c)
		}
	}
	return found
}

// RejectionCausesAt は、e の種類の更新エンドポイントへの拒否の候補の事実を、事実の並びで返す。なければ nil を返す。
// 更新エンドポイントの種類を読める package を限るため、種類ではなく更新エンドポイントで引く。
func (d Definitions) RejectionCausesAt(e UpdateEndpoint) []RejectionCause {
	var found []RejectionCause
	for _, c := range d.RejectionCauses {
		if c.endpoint == e.kind {
			found = append(found, c)
		}
	}
	return found
}

// valueSideEffects は、設定の依存関係から導いた副作用と明示した副作用を、この順に返す。
func (d Definitions) valueSideEffects() []ValueSideEffect {
	effects := make([]ValueSideEffect, 0, len(d.Dependencies)+len(d.ValueSideEffects))
	for _, dependency := range d.Dependencies {
		effects = append(effects, dependency.sideEffect())
	}
	return append(effects, d.ValueSideEffects...)
}
