package settingdef

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestDeclaredReviewersDropped は、担当者にできない ID が除かれたことを候補にする条件が、宣言した担当者が欠け、宣言していない担当者がいない不一致に限られることを確かめる。
func TestDeclaredReviewersDropped(t *testing.T) {
	ruleWithoutReviewers := setting.ReviewerSetValue(setting.ReviewerSetOfRule(&setting.RequiredReviewers{}))
	cases := []struct {
		name     string
		observed setting.Value
		desired  setting.Value
		want     bool
	}{
		{name: "a dropped declared reviewer applies", observed: userReviewers(1), desired: userReviewers(1, 2), want: true},
		{name: "a rule without reviewers left for declared reviewers applies", observed: ruleWithoutReviewers, desired: userReviewers(1), want: true},
		{name: "an added reviewer does not apply", observed: userReviewers(1, 2, 3), desired: userReviewers(1, 2), want: false},
		{name: "a replaced reviewer does not apply", observed: userReviewers(1, 3), desired: userReviewers(1, 2), want: false},
		{name: "no declared reviewers does not apply", observed: ruleWithoutReviewers, desired: userReviewers(), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := declaredReviewersDropped(tc.observed, tc.desired); got != tc.want {
				t.Errorf("declaredReviewersDropped(%v, %v) = %v, want %v", tc.observed, tc.desired, got, tc.want)
			}
		})
	}
}
