package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"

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
// 読む範囲に含めず詳細を読まなかった Ruleset は、どちらも持たない。
// 解釈できた部分だけの値を作らないよう、フィールドを公開せずコンストラクタでだけ作る。
type Ruleset struct {
	ID RulesetID
	// Name は GitHub が返した綴りのまま持つ。
	Name          string
	value         setting.Ruleset
	interpreted   bool
	uninterpreted []UninterpretedPart
}

// InterpretedRuleset は、全体を解釈できた Ruleset の観測結果を作る。
func InterpretedRuleset(id RulesetID, name string, value setting.Ruleset) Ruleset {
	return Ruleset{ID: id, Name: name, value: value, interpreted: true}
}

// UninterpretedRuleset は、parts を解釈しなかった Ruleset の観測結果を作る。
// parts が空なら、解釈しなかったものを示せない観測不能になるため止まる。
func UninterpretedRuleset(id RulesetID, name string, parts []UninterpretedPart) Ruleset {
	if len(parts) == 0 {
		return invariant.Violated[Ruleset]("github: uninterpreted ruleset %q has no uninterpreted parts", name)
	}
	return Ruleset{ID: id, Name: name, uninterpreted: parts}
}

// unreadRuleset は、一覧で存在を確かめたが、詳細を読まなかった Ruleset の観測結果を作る。値も解釈しなかったものも持たない。
func unreadRuleset(id RulesetID, name string) Ruleset {
	return Ruleset{ID: id, Name: name}
}

// Value は値と真を返す。解釈しない部分を含むときはゼロ値と偽を返し、呼び出し側に値として読む前の確認を強いる。
// 値を読んでいない Ruleset とゼロ値では、値が空であることとも解釈しない部分を含むこととも取り違えないよう止まる（ドメインモデルの存在の観測）。
func (r Ruleset) Value() (setting.Ruleset, bool) {
	if !r.interpreted && len(r.uninterpreted) == 0 {
		return invariant.Violated[setting.Ruleset]("github: the value of ruleset %q was not read in this observation", r.Name), false
	}
	return r.value, r.interpreted
}

// UninterpretedParts は解釈しなかったものを返す。全体を解釈できた Ruleset とゼロ値では止まる。
func (r Ruleset) UninterpretedParts() []UninterpretedPart {
	if len(r.uninterpreted) == 0 {
		return invariant.Violated[[]UninterpretedPart]("github: ruleset %q has no uninterpreted parts", r.Name)
	}
	return r.uninterpreted
}

// Lookup は、同一性を判定できる名前 name の Ruleset を、一覧の全体と突き合わせて引く。
// 呼び出し側が一覧を綴りで探すと、存在する Ruleset を存在しないと判断し得るため、ここでだけ引く。
// 同じ名前の要素が二つ以上ないことは、observeRulesets が取得契約として確かめている。
// 一覧が観測不能なら、同じ理由の観測不能にする。
func (r Rulesets) Lookup(name setting.RulesetName) RulesetObservation {
	existing, ok := r.Existing.Value()
	if !ok {
		return RulesetObservation{state: resourceUnavailable, reason: r.Existing.UnavailableReason()}
	}
	undetermined := false
	for _, ruleset := range existing {
		switch name.Compare(ruleset.Name) {
		case setting.NameSame:
			return RulesetObservation{state: resourceExisting, ruleset: ruleset}
		case setting.NameUndetermined:
			undetermined = true
		case setting.NameDifferent:
		}
	}
	if undetermined {
		return RulesetObservation{state: resourceUnavailable, reason: UnavailableNameUndetermined}
	}
	return RulesetObservation{state: resourceAbsent}
}

// observeRulesets は、公開範囲が取得条件に当たれば Ruleset の要求を一つも送らずに一覧を観測不能とし、当たらなければ一覧を読む。
// 詳細は scope にある Ruleset にだけ一覧の並びで読み、ほかの Ruleset は値を読まないまま一覧の並びに残す。
// 公開と観測したあとの失敗の扱いは、Rulesets の設計の読み取り要求に従う。
func (c *Client) observeRulesets(ctx context.Context, reference repository.Reference, private bool, scope resourceScope) (Rulesets, error) {
	if reason, unavailable := rulesetsUnavailability(private); unavailable {
		return Rulesets{Existing: Unavailable[[]Ruleset](reason)}, nil
	}
	items, err := c.listSinglePage(ctx, c.rulesetsExcludingParentsURL(reference))
	if err != nil {
		return Rulesets{}, err
	}
	summaries, err := decodeRulesetSummaries(items)
	if err != nil {
		return Rulesets{}, err
	}
	existing := make([]Ruleset, len(summaries))
	for i, summary := range summaries {
		if !scope.includesRuleset(summary.name) {
			existing[i] = unreadRuleset(summary.id, summary.name)
			continue
		}
		existing[i], err = c.observeRuleset(ctx, reference, summary)
		if err != nil {
			return Rulesets{}, fmt.Errorf("ruleset %q: %w", summary.name, err)
		}
	}
	return Rulesets{Existing: Observed(existing)}, nil
}

// observeRuleset は、一覧の要素 summary の Ruleset の詳細を読み、一覧と同じ実体から読んだと確かめる。
func (c *Client) observeRuleset(ctx context.Context, reference repository.Reference, summary rulesetSummary) (Ruleset, error) {
	_, body, err := c.send(ctx, http.MethodGet, c.rulesetURL(reference, summary.id), nil, http.StatusOK)
	if err != nil {
		return Ruleset{}, err
	}
	detail, err := decodeRuleset(body)
	if err != nil {
		return Ruleset{}, err
	}
	if err := checkRulesetDetail(summary, detail); err != nil {
		return Ruleset{}, err
	}
	return detail, nil
}

// rulesetsUnavailability は、観測した公開範囲から、Rulesets の一覧が取得条件により観測不能になる理由を返す。
// 読み取り要求を送るかもこの戻り値で決め、表す理由と送る条件を食い違わせない。
// Private vulnerability reporting と同じ条件だが、別々に確かめた取得条件で片方だけが変わり得るため、共有しない。
func rulesetsUnavailability(private bool) (reason UnavailableReason, unavailable bool) {
	if private {
		return UnavailablePrivateRepository, true
	}
	return 0, false
}

// checkRulesetDetail は、詳細 detail が一覧の要素 summary と同じ実体から読んだものかを確かめる。
// ID か名前が違えば、二つの要求のあいだに作り直されたか、別の Ruleset を読んだため、値を一覧の名前に結び付けない。名前は綴りの完全一致で比べる。
func checkRulesetDetail(summary rulesetSummary, detail Ruleset) error {
	if detail.ID != summary.id || detail.Name != summary.name {
		return fmt.Errorf("%w: the ruleset differs from the one in the list", ErrUnexpectedResponse)
	}
	return nil
}
