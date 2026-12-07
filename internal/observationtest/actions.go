package observationtest

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// ActionsDisabled は、Actions が無効な観測結果にする。許可ポリシー、選択方式の許可条件、sha_pinning_required は、Actions の有効状態を理由とする観測不能になる。
func ActionsDisabled() Option {
	byActions := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))
	return actions(false, byActions, byActions, byActions)
}

// ActionsAllowing は、Actions が有効で、許可ポリシーが policy の観測結果にする。selected のポリシーは許可条件を伴うため、ActionsSelecting で作らせるよう止まる。
// 選択方式の許可条件は、ポリシーが観測値なら許可ポリシーを理由とする観測不能に、ポリシーが観測不能なら同じ理由の観測不能になる。
func ActionsAllowing(policy observation.SettingObservation[setting.AllowedActionsPolicy], shaPinningRequired observation.SettingObservation[bool]) Option {
	p, observed := policy.Value()
	if observed && p == setting.AllowedActionsSelected {
		return invariant.Violated[Option]("observationtest: an observed selected policy is given only through ActionsSelecting")
	}
	selected := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.AllowedActions))
	if !observed {
		selected = observation.Unavailable[setting.Value](policy.UnavailableReason())
	}
	return actions(true, observation.Convert(policy, setting.AllowedActionsPolicyValue), selected, observation.Convert(shaPinningRequired, setting.BoolValue))
}

// ActionsSelecting は、Actions が有効で、許可ポリシーが selected、選択方式の許可条件が criteria の観測結果にする。
func ActionsSelecting(criteria observation.SettingObservation[setting.SelectedActionsCriteria], shaPinningRequired observation.SettingObservation[bool]) Option {
	return actions(
		true,
		observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)),
		observation.Convert(criteria, setting.SelectedActionsCriteriaValue),
		observation.Convert(shaPinningRequired, setting.BoolValue),
	)
}

// actions は、Actions の実行許可の4設定を指定する。
func actions(enabled bool, allowed, selected, shaPinningRequired observation.SettingObservation[setting.Value]) Option {
	return combined(
		withSetting(setting.ActionsEnabled, observation.Observed(setting.BoolValue(enabled))),
		withSetting(setting.AllowedActions, allowed),
		withSetting(setting.SelectedActions, selected),
		withSetting(setting.SHAPinningRequired, shaPinningRequired),
	)
}
