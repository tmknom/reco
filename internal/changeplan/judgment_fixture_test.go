package changeplan

// judgmentOf は、照合結果 result の判断を返す。変更予定は適用可能と判断したものにする。照合結果のないゼロ値はゼロ値の判断にする。
// 照合結果だけを変えて計画を作るテストの helper が使う。
func judgmentOf(result ReconciliationResult) Judgment {
	switch result {
	case Match:
		return MatchJudgment()
	case Mismatch:
		return MismatchJudgment(Applicable())
	case NotComparable:
		return NotComparableJudgment(Applicable())
	}
	return Judgment{}
}
