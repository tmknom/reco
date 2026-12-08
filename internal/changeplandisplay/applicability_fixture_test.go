package changeplandisplay

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// unresolvedConditionOf は、設定の定義の、lower を下位とする上位の設定の状態の取得条件が成り立たないことによる適用不能の判断を返す。
func unresolvedConditionOf(lower setting.Key) changeplan.Applicability {
	c, _ := settingdef.All().UpperStateRetrievalOf(lower)
	return changeplan.NotApplicableUnresolvedCondition(c)
}

// unchangeableConditionOf は、設定の定義の、key に当たる公開範囲の取得条件による適用不能の判断を返す。
func unchangeableConditionOf(key setting.Key) changeplan.Applicability {
	c, _ := settingdef.All().VisibilityRetrievalOf(key)
	return changeplan.NotApplicableUnchangeable(c)
}

// unverifiableValue は、解釈しなかったものを伴わない、値を確かめられない理由 reason による適用不能の判断を返す。
func unverifiableValue(reason observation.UnverifiableReason) changeplan.Applicability {
	return changeplan.NotApplicableUnverifiableValue(reason, nil)
}

// resumedByActions は、Actions を有効にする変更予定で必ず残る値で再開する設定 keys を、並びのまま再開する設定にして返す。
func resumedByActions(keys ...setting.Key) []changeplan.ResumedSetting {
	resumed := make([]changeplan.ResumedSetting, len(keys))
	for i, key := range keys {
		resumed[i] = changeplan.ResumedSetting{Setting: key, By: setting.ActionsEnabled, Certainty: changeplan.ResumesWithKeptValue}
	}
	return resumed
}

// resumableDefaultSetup は、設定の定義の、Actions を有効にすると Default setup が戻り得ることによる適用不能の判断を返す。
func resumableDefaultSetup() changeplan.Applicability {
	return changeplan.NotApplicableResumedValue(settingdef.All().ValueSideEffectsOn(setting.DefaultSetupState)[0])
}
