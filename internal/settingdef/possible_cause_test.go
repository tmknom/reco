package settingdef

import (
	"slices"
	"testing"
)

// TestPossibleCauseKinds は、PossibleCauseKinds が possible_cause.go で宣言したすべての種類を宣言の並びで返すことを確かめる。
// 種類は型を書いた最初の定数から iota + 1 で続けて宣言するため、宣言の i 番目 (0 から数える) の値は i + 1 になる。
func TestPossibleCauseKinds(t *testing.T) {
	var want []PossibleCauseKind
	for i := range declaredConstantCount(t, "possible_cause.go", "PossibleCauseKind") {
		want = append(want, PossibleCauseKind(i+1))
	}
	if got := PossibleCauseKinds(); !slices.Equal(got, want) {
		t.Errorf("PossibleCauseKinds() = %v, want %v", got, want)
	}
}
