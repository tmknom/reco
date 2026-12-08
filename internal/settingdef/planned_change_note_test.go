package settingdef

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestPlannedChangeNoteKinds は、PlannedChangeNoteKinds が planned_change_note.go で宣言したすべての種類を宣言の並びで返すことを確かめる。
// 種類は型を書いた最初の定数から iota + 1 で続けて宣言するため、宣言の i 番目 (0 から数える) の値は i + 1 になる。
func TestPlannedChangeNoteKinds(t *testing.T) {
	var want []PlannedChangeNoteKind
	for i := range declaredConstantCount(t, "planned_change_note.go", "PlannedChangeNoteKind") {
		want = append(want, PlannedChangeNoteKind(i+1))
	}
	if got := PlannedChangeNoteKinds(); !slices.Equal(got, want) {
		t.Errorf("PlannedChangeNoteKinds() = %v, want %v", got, want)
	}
}

func TestPlannedChangeNote_Applies(t *testing.T) {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	conditional := NoteWhen(setting.HasWiki, NoteOIDCSubjectChanged, func(observed, desired setting.Value) bool { return !observed.Bool() && desired.Bool() })
	cases := []struct {
		name     string
		note     PlannedChangeNote
		observed setting.Value
		desired  setting.Value
		want     bool
	}{
		{name: "a note on every change applies to any transition", note: NoteOnEveryChange(setting.HasWiki, NoteDefaultBranchChanged), observed: enabled, desired: disabled, want: true},
		{name: "a conditional note applies when the condition holds", note: conditional, observed: disabled, desired: enabled, want: true},
		{name: "a conditional note does not apply when the condition fails", note: conditional, observed: enabled, desired: disabled, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.note.Applies(tc.observed, tc.desired); got != tc.want {
				t.Errorf("Applies(%v, %v) = %v, want %v", tc.observed, tc.desired, got, tc.want)
			}
		})
	}
}
