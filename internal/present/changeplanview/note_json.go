package changeplanview

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/settingdef"
)

// note は、変更予定の注記の JSON 表現。default の表示の Note: の文は持たず、種類だけを持つ。
type note struct {
	Kind string `json:"kind"`
}

func notesOf(s changeplan.SettingPlan) []note {
	notes := make([]note, 0)
	for _, n := range s.Notes {
		notes = append(notes, note{Kind: plannedChangeNoteWord(n.Kind)})
	}
	return notes
}

func plannedChangeNoteWord(n settingdef.PlannedChangeNoteKind) string {
	switch n {
	case settingdef.NoteWriteTokensSentToForkWorkflows:
		return "write_tokens_sent_to_fork_workflows"
	case settingdef.NoteSecretsAndVariablesSentToForkWorkflows:
		return "secrets_and_variables_sent_to_fork_workflows"
	case settingdef.NoteOIDCSubjectChanged:
		return "oidc_subject_changed"
	case settingdef.NoteDefaultBranchChanged:
		return "default_branch_changed"
	case settingdef.NoteEnvironmentStillRequiredByRulesets:
		return "environment_still_required_by_rulesets"
	}
	return invariant.UnhandledCase[string](n)
}
