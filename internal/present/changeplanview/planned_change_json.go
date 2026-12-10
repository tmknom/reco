package changeplanview

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/present/observationview"
)

// plannedChange は、変更予定の JSON 表現。識別に、計画時の観測結果、期待値、適用可能性、副作用、注記、再開する設定を並べる。
type plannedChange struct {
	observationview.Identifier
	Current       current       `json:"current"`
	Desired       desired       `json:"desired"`
	Applicability applicability `json:"applicability"`
	// SideEffects、Notes、ResumedSettings は、なくても nil でないスライスを持ち、[] で出す。
	SideEffects     []sideEffect     `json:"side_effects"`
	Notes           []note           `json:"notes"`
	ResumedSettings []resumedSetting `json:"resumed_settings"`
}

func plannedChangeOf(s changeplan.SettingPlan, a changeplan.Applicability) plannedChange {
	return plannedChange{
		Identifier:      observationview.IdentifierOf(s.Unit),
		Current:         currentOf(s),
		Desired:         desiredOf(s),
		Applicability:   applicabilityOf(s, a),
		SideEffects:     sideEffectsOf(s),
		Notes:           notesOf(s),
		ResumedSettings: resumedSettingsOf(s),
	}
}
