package changeplan

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// upperSettingStateReason は、設定の観測結果 o が上位の設定の状態の取得条件による観測不能なら、その取得条件と真を返す。観測値かほかの理由なら偽を返す。
func upperSettingStateReason(o observation.SettingObservation[setting.Value]) (observation.UpperSettingStateCondition, bool) {
	if _, observed := o.Value(); observed {
		return observation.UpperSettingStateCondition{}, false
	}
	reason, ok := o.UnavailableReason().(observation.UpperSettingStateCondition)
	return reason, ok
}

// isUnavailableForVisibility は、設定の観測結果 o が、公開範囲の取得条件による観測不能かを返す。
func isUnavailableForVisibility(o observation.SettingObservation[setting.Value]) bool {
	if _, observed := o.Value(); observed {
		return false
	}
	_, ok := o.UnavailableReason().(observation.VisibilityCondition)
	return ok
}
