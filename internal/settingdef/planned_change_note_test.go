package settingdef

import (
	"slices"
	"testing"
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
