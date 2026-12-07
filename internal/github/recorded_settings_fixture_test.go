package github

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// settingRecorder は、設定の領域ごとの観測値で、設定ごとの観測結果を ResultBuilder に渡すもの。
type settingRecorder interface {
	recordSettings(b *observation.ResultBuilder)
}

// recordedResult は、recorder の設定の領域 area だけを読んだ観測結果を返す。
// General は範囲によらず読むため、area が General でなければ General の設定を observedGeneral で埋める。
func recordedResult(area setting.Area, recorder settingRecorder) observation.Result {
	b := observation.NewResultBuilder(1296269, observation.ScopeOf(nil).WithAreas(area))
	if area != setting.AreaGeneral {
		observedGeneral().recordSettings(b)
	}
	recorder.recordSettings(b)
	return b.Build()
}

// recordedSettings は、recorder が渡した設定の領域 area の設定ごとの観測結果を、Key ごとに返す。
func recordedSettings(area setting.Area, recorder settingRecorder) map[setting.Key]observation.SettingObservation[setting.Value] {
	return settingsOfArea(recordedResult(area, recorder), area)
}

// settingsOfArea は、観測結果 observed の、設定の領域 area の設定ごとの観測結果を、Key ごとに返す。
func settingsOfArea(observed observation.Result, area setting.Area) map[setting.Key]observation.SettingObservation[setting.Value] {
	settings := map[setting.Key]observation.SettingObservation[setting.Value]{}
	for _, key := range setting.RepositorySettingUnits() {
		if key.Area() == area {
			settings[key] = observed.Setting(setting.RepositorySettingUnit(key))
		}
	}
	return settings
}

// observedGeneral は、どの設定も観測値の General である。真偽値は偽、文字列は空にし、ケースごとに読む値だけを書き換えて使う。
func observedGeneral() general {
	return general{
		SquashMergeCommitDefault: observation.Observed(setting.SquashMergeCommitDefault{
			Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages,
		}),
		MergeCommitDefault: observation.Observed(setting.MergeCommitDefault{
			Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle,
		}),
		WebCommitSignoffRequired:  observation.Observed(false),
		Topics:                    observation.Observed([]string{}),
		IsTemplate:                observation.Observed(false),
		HasPullRequests:           observation.Observed(false),
		PullRequestCreationPolicy: observation.Observed(setting.PullRequestCreationPolicyAll),
	}
}
