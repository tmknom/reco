package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// PlannedChangeNote は、変更予定に添える変更予定の注記。
type PlannedChangeNote struct {
	Kind settingdef.PlannedChangeNoteKind
	// ReferringUnits は、参照先を削除する変更予定の注記でだけ持ち、変更計画の実行のあとも名前を持ち続ける管理設定の管理の単位を、計画の並びで持つ。
	// 遷移から決まる注記では nil。
	ReferringUnits []setting.Unit
}

// notesOf は、不一致の変更予定 s に添える変更予定の注記を、遷移から決まる注記、参照先の削除から決まる注記の順に返す。なければ nil を返す。
// 注記は計画時の観測値からの変更の事実のため、観測値のない比較不能な変更予定と、変更予定でない一致には添えない。適用可能性にはよらない。
// settings は s と同じリポジトリの管理設定の計画で、適用可能性を判断し終えたもの、observed は計画時の観測結果、d は設定の定義である。
func notesOf(s SettingPlan, settings []SettingPlan, observed observation.Result, d settingdef.Definitions) []PlannedChangeNote {
	if s.Judgment.Result() != Mismatch {
		return nil
	}
	return append(transitionNotes(s, d), stillReferencedNotes(s, settings, observed, d)...)
}

// transitionNotes は、不一致の変更予定 s に、設定の定義 d の遷移の注記の事実のうち、計画時の観測値と期待値が遷移の条件を満たすものを、事実の並びで返す。
func transitionNotes(s SettingPlan, d settingdef.Definitions) []PlannedChangeNote {
	observed, _ := s.Observed.Value()
	var notes []PlannedChangeNote
	for _, n := range d.TransitionNotesOf(s.Unit.Key()) {
		if n.Applies(observed, s.Desired) {
			notes = append(notes, PlannedChangeNote{Kind: n.Kind()})
		}
	}
	return notes
}

// stillReferencedNotes は、不一致の変更予定 s が Environment の削除のとき、注記の種類を持つ参照の事実ごとに、
// 削除する Environment の名前を変更計画の実行のあとも持ち続ける管理設定が settings に一件以上あれば、それらを挙げた注記を、事実の並びで返す。
// 注記の種類を持てるのは Environment の参照だけで (settingdef.ReferenceToEnvironments)、ほかの参照先を reco は削除しない。
// Environments の一覧は Environment の削除のときだけ引く。削除を宣言したリポジトリでは一覧を読んでいるが、ほかの計画では読んでいないことがあるため。
func stillReferencedNotes(s SettingPlan, settings []SettingPlan, observed observation.Result, d settingdef.Definitions) []PlannedChangeNote {
	if !s.IsEnvironmentDeletion() {
		return nil
	}
	deleted := observedEnvironmentNames(s.Unit.Environment(), observed)
	var notes []PlannedChangeNote
	for _, r := range d.References {
		kind, ok := r.NoteWhenTargetDeleted()
		if !ok {
			continue
		}
		var referring []setting.Unit
		for _, other := range settings {
			if other.Unit.Key() == r.Setting() && keepsReferring(other, r, deleted) {
				referring = append(referring, other.Unit)
			}
		}
		if len(referring) > 0 {
			notes = append(notes, PlannedChangeNote{Kind: kind, ReferringUnits: referring})
		}
	}
	return notes
}

// keepsReferring は、管理設定の計画 p が、変更計画の実行のあとも、参照 r で名前 deleted のどれかを持ち続けるかを返す。
// 計画時の観測値が名前を持ち、同じ変更計画がその名前を外さないときに持ち続ける。外すのは、適用可能な不一致で、期待値が名前を持たないときである。
// 観測値のない管理設定は、名前を持つかを確かめられないため、持ち続けるとしない (Environments の設計の適用可能性と副作用)。
func keepsReferring(p SettingPlan, r settingdef.Reference, deleted []string) bool {
	observed, ok := p.Observed.Value()
	if !ok || !refersTo(r, observed, deleted) {
		return false
	}
	// 一致は適用可能性を持たず、適用可能でないため、名前を外さない。
	applicability, _ := p.Judgment.Applicability()
	return !applicability.IsApplicable() || refersTo(r, p.Desired, deleted)
}

// refersTo は、値 v が参照 r で名前 names のどれかを持つかを返す。存在しない値は名前を持たない。
// 名前は、Ruleset の適用可能性が同じ変更計画の削除する Environment の名前を除くときと同じく、綴りの完全一致で比べる。
func refersTo(r settingdef.Reference, v setting.Value, names []string) bool {
	if v.Equal(setting.Absent()) {
		return false
	}
	for _, name := range r.Names(v) {
		if slices.Contains(names, name) {
			return true
		}
	}
	return false
}
