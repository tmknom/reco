package settingdef

import "github.com/tmknom/reco/internal/setting"

// TransitionNote は遷移の注記の事実で、設定の不一致の変更予定のうち、遷移の条件が成り立つものに、種類の変更予定の注記を添えること。
// 条件は計画時の観測値と期待値だけで決まる。参照先を削除する変更予定に添える注記は、参照するものの存在の事実 (Reference) が持つ。
// フィールドを公開しないのは、条件を持たない注記を、条件の関数を省いた値ではなく NoteOnEveryChange で表すため。
type TransitionNote struct {
	setting setting.Key
	kind    PlannedChangeNoteKind
	applies func(observed, desired setting.Value) bool
}

// NoteOnEveryChange は、key の不一致の変更予定に、向きによらず種類 kind の注記を添える事実を返す。
func NoteOnEveryChange(key setting.Key, kind PlannedChangeNoteKind) TransitionNote {
	return TransitionNote{setting: key, kind: kind, applies: func(_, _ setting.Value) bool { return true }}
}

// NoteWhen は、key の不一致の変更予定のうち、計画時の観測値と期待値が applies を満たすものに、種類 kind の注記を添える事実を返す。
func NoteWhen(key setting.Key, kind PlannedChangeNoteKind, applies func(observed, desired setting.Value) bool) TransitionNote {
	return TransitionNote{setting: key, kind: kind, applies: applies}
}

// Setting は、注記を添える設定を返す。
func (n TransitionNote) Setting() setting.Key {
	return n.setting
}

// Kind は、注記の種類を返す。
func (n TransitionNote) Kind() PlannedChangeNoteKind {
	return n.kind
}

// Applies は、計画時の観測値 observed から期待値 desired への不一致の変更予定に、この注記を添えるかを返す。
func (n TransitionNote) Applies(observed, desired setting.Value) bool {
	return n.applies(observed, desired)
}
