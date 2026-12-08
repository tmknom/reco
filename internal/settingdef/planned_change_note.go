package settingdef

import "github.com/tmknom/reco/internal/setting"

// PlannedChangeNote は変更予定の注記の事実で、設定の不一致の変更予定のうち、遷移の条件が成り立つものに、種類の注記を添えること。
// 条件は計画時の観測値と期待値だけで決まる。
// フィールドを公開しないのは、条件を持たない注記を、条件の関数を省いた値ではなく NoteOnEveryChange で表すため。
type PlannedChangeNote struct {
	setting setting.Key
	kind    PlannedChangeNoteKind
	applies func(observed, desired setting.Value) bool
}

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
)

// PlannedChangeNoteKinds は、すべての変更予定の注記の種類を宣言の並びで返す。種類を別の形式 (JSON の語、JSON Schema) にも持つとき、足し忘れをテストで検出するために使う。
func PlannedChangeNoteKinds() []PlannedChangeNoteKind {
	return []PlannedChangeNoteKind{
		NoteWriteTokensSentToForkWorkflows, NoteSecretsAndVariablesSentToForkWorkflows, NoteOIDCSubjectChanged, NoteDefaultBranchChanged,
	}
}

// NoteOnEveryChange は、key の不一致の変更予定に、向きによらず種類 kind の注記を添える事実を返す。
func NoteOnEveryChange(key setting.Key, kind PlannedChangeNoteKind) PlannedChangeNote {
	return PlannedChangeNote{setting: key, kind: kind, applies: func(_, _ setting.Value) bool { return true }}
}

// NoteWhen は、key の不一致の変更予定のうち、計画時の観測値と期待値が applies を満たすものに、種類 kind の注記を添える事実を返す。
func NoteWhen(key setting.Key, kind PlannedChangeNoteKind, applies func(observed, desired setting.Value) bool) PlannedChangeNote {
	return PlannedChangeNote{setting: key, kind: kind, applies: applies}
}

// Setting は、注記を添える設定を返す。
func (n PlannedChangeNote) Setting() setting.Key {
	return n.setting
}

// Kind は、注記の種類を返す。
func (n PlannedChangeNote) Kind() PlannedChangeNoteKind {
	return n.kind
}

// Applies は、計画時の観測値 observed から期待値 desired への不一致の変更予定に、この注記を添えるかを返す。
func (n PlannedChangeNote) Applies(observed, desired setting.Value) bool {
	return n.applies(observed, desired)
}
