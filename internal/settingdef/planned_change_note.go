package settingdef

// PlannedChangeNoteKind は、変更予定の注記の種類。宣言した変更が GitHub 上で意味する事実を表し、文言は表示が決める。
type PlannedChangeNoteKind int

// ゼロ値を定義済みの種類と取り違えないよう 1 から始める。
const (
	// NoteWriteTokensSentToForkWorkflows は、Fork からの Pull Request で起動したワークフローに、書き込み権限を持つ GITHUB_TOKEN が渡ること。
	NoteWriteTokensSentToForkWorkflows PlannedChangeNoteKind = iota + 1
	// NoteSecretsAndVariablesSentToForkWorkflows は、Fork からの Pull Request で起動したワークフローが、Secrets と Variables を使えること。
	NoteSecretsAndVariablesSentToForkWorkflows
	// NoteOIDCSubjectChanged は、OIDC トークンの subject クレームの組み立て方が変わること。
	NoteOIDCSubjectChanged
	// NoteDefaultBranchChanged は、デフォルトブランチを前提にするものが新しいブランチに移ること。
	NoteDefaultBranchChanged
	// NoteEnvironmentStillRequiredByRulesets は、削除する Environment の名前を、宣言した Ruleset が required_deployments で持ち続けること。
	NoteEnvironmentStillRequiredByRulesets
)

// PlannedChangeNoteKinds は、すべての変更予定の注記の種類を宣言の並びで返す。種類を別の形式 (JSON の語、JSON Schema) にも持つとき、足し忘れをテストで検出するために使う。
func PlannedChangeNoteKinds() []PlannedChangeNoteKind {
	return []PlannedChangeNoteKind{
		NoteWriteTokensSentToForkWorkflows, NoteSecretsAndVariablesSentToForkWorkflows, NoteOIDCSubjectChanged, NoteDefaultBranchChanged,
		NoteEnvironmentStillRequiredByRulesets,
	}
}
