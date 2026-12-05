package changeplan

// Judgment は、管理設定の照合結果と、変更予定であればその適用可能性の組。
// フィールドを公開しないのは、変更予定は必ず適用可能性を持ち、一致は持たない組を、
// MatchJudgment、MismatchJudgment、NotComparableJudgment を通してしか作れなくするため。
type Judgment struct {
	result        ReconciliationResult
	applicability Applicability
}

// MatchJudgment は、一致の判断を返す。一致は変更予定ではないため、適用可能性を持たない。
func MatchJudgment() Judgment {
	return Judgment{result: Match}
}

// MismatchJudgment は、適用可能性 a を持つ不一致の判断を返す。
func MismatchJudgment(a Applicability) Judgment {
	return Judgment{result: Mismatch, applicability: a}
}

// NotComparableJudgment は、適用可能性 a を持つ比較不能の判断を返す。
func NotComparableJudgment(a Applicability) Judgment {
	return Judgment{result: NotComparable, applicability: a}
}

// Result は、照合結果を返す。
func (j Judgment) Result() ReconciliationResult {
	return j.result
}

// Applicability は、変更予定の適用可能性と真を返す。一致では偽を返す。
// 一致と確かめた判断だけが偽を返し、照合していないゼロ値は真を返す。ゼロ値を一致として黙って変更予定から外さないため。
func (j Judgment) Applicability() (Applicability, bool) {
	if j.result == Match {
		return Applicability{}, false
	}
	return j.applicability, true
}
