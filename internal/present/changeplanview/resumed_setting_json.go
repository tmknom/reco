package changeplanview

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/present/observationview"
)

// resumedSetting は、再開する設定の JSON 表現。
type resumedSetting struct {
	observationview.Identifier
	Certainty string `json:"certainty"`
}

func resumedSettingsOf(s changeplan.SettingPlan) []resumedSetting {
	resumed := make([]resumedSetting, 0, len(s.ResumedSettings))
	for _, r := range s.ResumedSettings {
		resumed = append(resumed, resumedSetting{
			Identifier: observationview.IdentifierOf(s.RelatedUnit(r.Setting)),
			Certainty:  resumeCertaintyWord(r.Certainty),
		})
	}
	return resumed
}

func resumeCertaintyWord(c changeplan.ResumeCertainty) string {
	switch c {
	case changeplan.ResumesWithKeptValue:
		return "certain"
	case changeplan.ResumesIfKept:
		return "possible"
	}
	return invariant.UnhandledCase[string](c)
}
