package observation

import (
	"fmt"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// Rulesets は、Rulesets の領域を読み取った観測の結果である。
type Rulesets struct {
	// Existing は、一覧を読めた観測では存在するすべての Ruleset を一覧の並びで持つ。
	// 非公開リポジトリでは一覧を読まず、理由を伴う観測不能になる。Ruleset が一つもないこととは異なる。
	Existing SettingObservation[[]Ruleset]
}

// RulesetID は、GitHub が Ruleset の実体に付ける ID。同じ名前で作り直すと変わる。
type RulesetID int64

// Ruleset は、存在すると確かめた一つの Ruleset の観測結果で、詳細を読んだ Ruleset では、値か、1件以上の解釈しなかったもののどちらか一方を持つ。
// 後者は、ドメインモデルの、値が解釈しない部分を含むことを理由とする観測不能に当たる。
// 観測の範囲に含めず詳細を読まなかった Ruleset は、どちらも持たない。
// 解釈できた部分だけの値を作らないよう、フィールドを公開せずコンストラクタでだけ作る。
type Ruleset struct {
	ID RulesetID
	// Name は GitHub が返した綴りのまま持つ。
	Name   string
	detail reading[rulesetDetail]
}

// rulesetDetail は、詳細を読んだ Ruleset の値か、1件以上の解釈しなかったもののどちらか一方。解釈しなかったものがなければ値を持つ。
type rulesetDetail struct {
	value         setting.Ruleset
	uninterpreted []UninterpretedPart
}

// InterpretedRuleset は、全体を解釈できた Ruleset の観測結果を作る。
func InterpretedRuleset(id RulesetID, name string, value setting.Ruleset) Ruleset {
	return Ruleset{ID: id, Name: name, detail: readingOf(rulesetDetail{value: value})}
}

// UninterpretedRuleset は、parts を解釈しなかった Ruleset の観測結果を作る。
// parts が空なら、解釈しなかったものを示せない観測不能になるため止まる。
func UninterpretedRuleset(id RulesetID, name string, parts []UninterpretedPart) Ruleset {
	if len(parts) == 0 {
		return invariant.Violated[Ruleset]("observation: uninterpreted ruleset %q has no uninterpreted parts", name)
	}
	return Ruleset{ID: id, Name: name, detail: readingOf(rulesetDetail{uninterpreted: parts})}
}

// UnreadRuleset は、一覧で存在を確かめたが、詳細を読まなかった Ruleset の観測結果を作る。値も解釈しなかったものも持たない。
func UnreadRuleset(id RulesetID, name string) Ruleset {
	return Ruleset{ID: id, Name: name}
}

// Value は値と真を返す。解釈しない部分を含むときはゼロ値と偽を返し、呼び出し側に値として読む前の確認を強いる。
// 値を読んでいない Ruleset とゼロ値では、値が空であることとも解釈しない部分を含むこととも取り違えないよう止まる（ドメインモデルの存在の観測）。
func (r Ruleset) Value() (setting.Ruleset, bool) {
	detail := r.readDetail()
	if len(detail.uninterpreted) > 0 {
		return setting.Ruleset{}, false
	}
	return detail.value, true
}

// UninterpretedParts は解釈しなかったものを返す。全体を解釈できた Ruleset では止まり、値を読んでいない Ruleset とゼロ値では Value と同じく止まる。
func (r Ruleset) UninterpretedParts() []UninterpretedPart {
	detail := r.readDetail()
	if len(detail.uninterpreted) == 0 {
		return invariant.Violated[[]UninterpretedPart]("observation: ruleset %q has no uninterpreted parts", r.Name)
	}
	return detail.uninterpreted
}

// readDetail は、読んだ詳細を返す。詳細を読んでいない Ruleset では止まる。
func (r Ruleset) readDetail() rulesetDetail {
	return r.detail.get(fmt.Sprintf("the value of ruleset %q", r.Name))
}

// Lookup は、同一性を判定できる名前 name の Ruleset を、一覧の全体と突き合わせて引く。
// 同じ名前の要素が二つ以上ないことは、一覧を読んだ GitHub Access が取得契約として確かめている。
// 一覧が観測不能なら、同じ理由の観測不能にする。
func (r Rulesets) Lookup(name setting.RulesetName) RulesetObservation {
	existing, ok := r.Existing.Value()
	if !ok {
		return RulesetObservation{resourceObservation[Ruleset]{state: resourceUnavailable, reason: r.Existing.UnavailableReason()}}
	}
	return RulesetObservation{lookupResource(existing, func(ruleset Ruleset) string { return ruleset.Name }, name.Compare)}
}
