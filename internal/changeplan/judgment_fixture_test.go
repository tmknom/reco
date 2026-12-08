package changeplan

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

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

// unresolvedConditionOf は、設定の定義の、lower を下位とする上位の設定の状態の取得条件が成り立たないことによる適用不能の判断を返す。
func unresolvedConditionOf(lower setting.Key) Applicability {
	c, _ := settingdef.All().UpperStateRetrievalOf(lower)
	return NotApplicableUnresolvedCondition(c)
}

// unchangeableConditionOf は、設定の定義の、key に当たる公開範囲の取得条件による適用不能の判断を返す。
func unchangeableConditionOf(key setting.Key) Applicability {
	c, _ := settingdef.All().VisibilityRetrievalOf(key)
	return NotApplicableUnchangeable(c)
}

// unverifiableValue は、解釈しなかったものを伴わない、値を確かめられない理由 reason による適用不能の判断を返す。
func unverifiableValue(reason observation.UnverifiableReason) Applicability {
	return NotApplicableUnverifiableValue(reason, nil)
}

// resumedDefaultSetup は、設定の定義の、Actions を無効にすると Default setup を未構成として扱う副作用の受ける設定が、Actions を有効にすると戻り得ることによる適用不能の判断を返す。
func resumedDefaultSetup() Applicability {
	return NotApplicableResumedValue(settingdef.All().ValueSideEffectsOn(setting.DefaultSetupState)[0])
}
