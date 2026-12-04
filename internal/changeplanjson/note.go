package changeplanjson

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
)

// note は、変更予定の注記の JSON 表現。default の表示の Note: の文は持たず、種類だけを持つ。
type note struct {
	Kind string `json:"kind"`
}

func notesOf(s changeplan.SettingPlan) []note {
	notes := make([]note, 0)
	for _, n := range s.Notes() {
		notes = append(notes, note{Kind: plannedChangeNoteWord(n)})
	}
	return notes
}

func plannedChangeNoteWord(n changeplan.PlannedChangeNote) string {
	switch n {
	case changeplan.NoteWriteTokensSentToForkWorkflows:
		return "write_tokens_sent_to_fork_workflows"
	case changeplan.NoteSecretsAndVariablesSentToForkWorkflows:
		return "secrets_and_variables_sent_to_fork_workflows"
	case changeplan.NoteOIDCSubjectChanged:
		return "oidc_subject_changed"
	case changeplan.NoteDefaultBranchChanged:
		return "default_branch_changed"
	}
	return invariant.UnhandledCase[string](n)
}
