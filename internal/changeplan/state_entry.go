package changeplan

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// stateEntry は、変更予定が設定を入れる状態で、入る設定と、入る値と、入る前の設定の観測結果の組。
// 再開する設定と再開する値の判断が、どの状態に入るかを読む。
type stateEntry struct {
	key   setting.Key
	value setting.Value
	// before は、入る前の設定の観測結果。自身の不一致による入りでは計画時の観測値で、期待値が含む状態による入りでは、
	// その設定を上位とする取得条件を理由にした変更予定の観測不能である。
	before observation.SettingObservation[setting.Value]
}

// stateEntries は、管理の単位 unit の変更予定 (照合結果 result、計画時の観測結果 observed、期待値 desired) が入れる状態を、設定の定義 d の事実から返す。
// 不一致は自身の設定を期待値に入れる。比較不能は impliedStateEntries が返す状態に入れる。
// 期待値が含む状態を持つ不一致は、上位の設定がすでに求める状態にあるため (取得条件)、含む状態に入れない。
func stateEntries(unit setting.Unit, result ReconciliationResult, observed observation.SettingObservation[setting.Value], desired setting.Value, d settingdef.Definitions) []stateEntry {
	switch result {
	case Mismatch:
		return []stateEntry{{key: unit.Key(), value: desired, before: observed}}
	case NotComparable:
		return impliedStateEntries(unit, observed, d)
	case Match:
	}
	return nil
}

// impliedStateEntries は、管理の単位 unit の比較不能な変更予定 (計画時の観測結果 observed) が、期待値が含む状態によって入れる状態を返す。
// 比較不能の理由が上位の設定の状態の取得条件で、その上位の設定を含む状態の事実ごとに、上位の設定を含む値に入れる。
func impliedStateEntries(unit setting.Unit, observed observation.SettingObservation[setting.Value], d settingdef.Definitions) []stateEntry {
	reason, ok := upperSettingStateReason(observed)
	if !ok {
		return nil
	}
	var entries []stateEntry
	for _, implied := range d.ImpliedStatesOf(unit.Key()) {
		if implied.Implied == reason.Upper() {
			entries = append(entries, stateEntry{key: implied.Implied, value: implied.Value, before: observed})
		}
	}
	return entries
}

// wasOutside は、入る前の設定が状態 required を満たしていなかったかを返す。
// 期待値が含む状態による入りは、上位の設定が取得条件の求める状態になかったことを理由にした比較不能から作るため、満たしていなかったとする。
func (e stateEntry) wasOutside(required settingdef.RequiredState) bool {
	if v, ok := e.before.Value(); ok {
		return !required.SatisfiedBy(v)
	}
	return true
}

// restoredSideEffectsOf は、状態の入り entry が起こす設定を保たれる状態に戻す、起こす設定を戻すと戻る副作用を返す。
func restoredSideEffectsOf(entry stateEntry, definitions settingdef.Definitions) []settingdef.ValueSideEffect {
	var restored []settingdef.ValueSideEffect
	for _, e := range definitions.ValueSideEffectsCausedBy(entry.key) {
		if e.IsRestoredOnReturn() && e.Kept().SatisfiedBy(entry.value) && entry.wasOutside(e.Kept()) {
			restored = append(restored, e)
		}
	}
	return restored
}
