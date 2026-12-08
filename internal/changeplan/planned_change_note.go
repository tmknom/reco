package changeplan

import "github.com/tmknom/reco/internal/settingdef"

// Notes は、この変更予定に添える変更予定の注記の種類を、設定の定義の事実の並びで返す。なければ nil を返す。
// 計画の観測値と期待値と設定の定義だけで決まるため、フィールドに持たず導く。
func (s SettingPlan) Notes() []settingdef.PlannedChangeNoteKind {
	return notesOf(s, settingdef.All())
}

// notesOf は、不一致の変更予定 s に、設定の定義 d の注記の事実のうち、計画時の観測値と期待値が遷移の条件を満たすものの種類を、事実の並びで返す。
// 注記は計画時の観測値から期待値への遷移の事実のため、観測値のない比較不能な変更予定と、変更予定でない一致には添えない。
func notesOf(s SettingPlan, d settingdef.Definitions) []settingdef.PlannedChangeNoteKind {
	if s.Judgment.Result() != Mismatch {
		return nil
	}
	observed, _ := s.Observed.Value()
	var notes []settingdef.PlannedChangeNoteKind
	for _, n := range d.PlannedChangeNotesOf(s.Unit.Key()) {
		if n.Applies(observed, s.Desired) {
			notes = append(notes, n.Kind())
		}
	}
	return notes
}
