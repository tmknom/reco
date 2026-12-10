package settingdef

import "github.com/tmknom/reco/internal/setting"

// Reference は参照するものの存在で、設定の期待値が名指すものが存在しないと、GitHub が更新を拒否すること。
// フィールドを公開しないのは、参照先の種類と名前の読み方の組を、ReferenceToBranch、ReferenceToEnvironments を通してしか作れなくするため。
type Reference struct {
	setting setting.Key
	target  ReferenceTarget
	names   func(setting.Value) []string
	// noteWhenTargetDeleted は、参照先を削除しても GitHub が名前を残すとき、参照先を削除する変更予定に添える注記の種類。ゼロ値は添えないこと。
	noteWhenTargetDeleted PlannedChangeNoteKind
}

// ReferenceTarget は、参照先の種類。名前の比べ方と、変更前提で存在を確かめるかは種類で決まる。
type ReferenceTarget int

// ゼロ値を定義済みの種類と取り違えないよう 1 から始める。
const (
	// ReferenceBranch は、ブランチを参照すること。存在は計画時と変更前提の観測で、GitHub の取得の一致で読む。
	ReferenceBranch ReferenceTarget = iota + 1
	// ReferenceEnvironment は、Environment を参照すること。名前は綴りの完全一致で比べ、変更前提では確かめない。
	ReferenceEnvironment
)

// ReferenceToBranch は、key の期待値が、name で読む一つのブランチを参照する事実を返す。
// reco はブランチを削除しないため、参照先を削除する変更予定に添える注記を持たない。
func ReferenceToBranch(key setting.Key, name func(setting.Value) string) Reference {
	return Reference{setting: key, target: ReferenceBranch, names: func(v setting.Value) []string { return []string{name(v)} }}
}

// ReferenceToEnvironments は、key の期待値が、names で読む Environment を参照し、参照する Environment を削除する変更予定に、
// key の管理設定が名前を持ち続けるとき種類 noteWhenDeleted の注記を添える事実を返す。
func ReferenceToEnvironments(key setting.Key, names func(setting.Value) []string, noteWhenDeleted PlannedChangeNoteKind) Reference {
	return Reference{setting: key, target: ReferenceEnvironment, names: names, noteWhenTargetDeleted: noteWhenDeleted}
}

// Setting は、参照する設定を返す。
func (r Reference) Setting() setting.Key {
	return r.setting
}

// Target は、参照先の種類を返す。
func (r Reference) Target() ReferenceTarget {
	return r.target
}

// Names は、設定の値 v が参照するものの名前を、値の並びで返す。期待値のほか、計画時の観測値にも当てる。
func (r Reference) Names(v setting.Value) []string {
	return r.names(v)
}

// NoteWhenTargetDeleted は、参照先を削除する変更予定に、この参照の設定が名前を持ち続けるとき添える注記の種類と真を返す。添えないなら偽を返す。
func (r Reference) NoteWhenTargetDeleted() (PlannedChangeNoteKind, bool) {
	return r.noteWhenTargetDeleted, r.noteWhenTargetDeleted != 0
}
