package changeplanjson

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/jsonoutput"
)

// plannedChange は、変更予定の JSON 表現。識別に、計画時の観測結果、期待値、適用可能性、副作用、注記を並べる。
type plannedChange struct {
	jsonoutput.Identifier
	Current       current       `json:"current"`
	Desired       desired       `json:"desired"`
	Applicability applicability `json:"applicability"`
	// SideEffects と Notes は、なくても nil でないスライスを持ち、[] で出す。
	SideEffects []sideEffect `json:"side_effects"`
	Notes       []note       `json:"notes"`
}

func plannedChangeOf(s changeplan.SettingPlan, a changeplan.Applicability) plannedChange {
	return plannedChange{
		Identifier:    jsonoutput.IdentifierOf(s.Unit),
		Current:       currentOf(s),
		Desired:       desiredOf(s),
		Applicability: applicabilityOf(s, a),
		SideEffects:   sideEffectsOf(s),
		Notes:         notesOf(s),
	}
}
