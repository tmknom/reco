package observationtest

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// DefaultSetupNotConfigured は、CodeQL Default setup が未構成の観測結果にする。解析する言語、Query suite、Threat model は、状態を理由とする観測不能になる。
func DefaultSetupNotConfigured() Option {
	byState := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.DefaultSetupState))
	return defaultSetup(observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)), byState, byState, byState)
}

// DefaultSetupConfigured は、CodeQL Default setup が構成済みで、解析する言語、Query suite、Threat model がそれぞれ languages、querySuite、threatModel の観測結果にする。
func DefaultSetupConfigured(
	languages observation.SettingObservation[[]string],
	querySuite observation.SettingObservation[setting.CodeScanningQuerySuite],
	threatModel observation.SettingObservation[setting.CodeScanningThreatModel],
) Option {
	return defaultSetup(
		observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)),
		observation.Convert(languages, setting.CodeScanningLanguagesValue),
		observation.Convert(querySuite, setting.CodeScanningQuerySuiteValue),
		observation.Convert(threatModel, setting.CodeScanningThreatModelValue),
	)
}

// DefaultSetupUnavailable は、CodeQL Default setup の状態が理由 reason で観測不能な観測結果にする。4つとも同じ理由の観測不能になる。
func DefaultSetupUnavailable(reason observation.UnavailableReason) Option {
	unavailable := observation.Unavailable[setting.Value](reason)
	return defaultSetup(unavailable, unavailable, unavailable, unavailable)
}

// defaultSetup は、CodeQL Default setup の4設定を指定する。
func defaultSetup(state, languages, querySuite, threatModel observation.SettingObservation[setting.Value]) Option {
	return combined(
		withSetting(setting.DefaultSetupState, state),
		withSetting(setting.DefaultSetupLanguages, languages),
		withSetting(setting.DefaultSetupQuerySuite, querySuite),
		withSetting(setting.DefaultSetupThreatModel, threatModel),
	)
}
