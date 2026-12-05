package changeplan

import (
	"reflect"
	"testing"
)

func TestJudgment(t *testing.T) {
	notApplicable := NotApplicable(NotApplicablePublicRepository)
	cases := []struct {
		name              string
		in                Judgment
		wantResult        ReconciliationResult
		wantApplicability Applicability
		wantPlannedChange bool
	}{
		{name: "match has no applicability", in: MatchJudgment(), wantResult: Match},
		{name: "mismatch has its applicability", in: MismatchJudgment(Applicable()), wantResult: Mismatch, wantApplicability: Applicable(), wantPlannedChange: true},
		{name: "not comparable has its applicability", in: NotComparableJudgment(notApplicable), wantResult: NotComparable, wantApplicability: notApplicable, wantPlannedChange: true},
		// 照合していない判断を一致として扱うと、JSON が変更予定を黙って省くため、一致と確かめた判断だけが適用可能性を持たない
		{name: "zero value has the zero applicability", in: Judgment{}, wantPlannedChange: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.Result(); got != tc.wantResult {
				t.Errorf("Result() = %d, want %d", got, tc.wantResult)
			}
			got, ok := tc.in.Applicability()
			if ok != tc.wantPlannedChange || !reflect.DeepEqual(got, tc.wantApplicability) {
				t.Errorf("Applicability() = %+v, %t, want %+v, %t", got, ok, tc.wantApplicability, tc.wantPlannedChange)
			}
		})
	}
}
