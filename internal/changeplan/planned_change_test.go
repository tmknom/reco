package changeplan

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestIsConfirmedCreation は、確認済みの差分の作成を、存在しないと確かめたリポジトリリソースの不一致とする定義を確かめる。
//
//trace:checks FR-007
func TestIsConfirmedCreation(t *testing.T) {
	absent := observation.Observed(setting.Absent())
	disabled := protectRuleset()
	disabled.Enforcement = setting.RulesetEnforcementDisabled
	cases := []struct {
		name     string
		result   ReconciliationResult
		observed observation.SettingObservation[setting.Value]
		want     bool
	}{
		{name: "mismatch of an absent environment is a creation", result: Mismatch, observed: absent, want: true},
		{
			name:     "mismatch of an existing ruleset is a value change, not a creation",
			result:   Mismatch,
			observed: observation.Observed(setting.RulesetValue(disabled)),
		},
		{name: "variable declared absent and observed absent is not a creation", result: Match, observed: absent},
		{
			name:     "environment whose existence cannot be determined is not a creation",
			result:   NotComparable,
			observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isConfirmedCreation(tc.result, tc.observed); got != tc.want {
				t.Errorf("isConfirmedCreation() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestIsDeletion は、削除を、存在しないことを宣言したリポジトリリソースの不一致とする定義を確かめる。
//
//trace:checks FR-007 INV-001
func TestIsDeletion(t *testing.T) {
	cases := []struct {
		name    string
		result  ReconciliationResult
		desired setting.Value
		want    bool
	}{
		{name: "mismatch of an existing ruleset declared absent is a deletion", result: Mismatch, desired: setting.Absent(), want: true},
		{name: "creation of a ruleset is not a deletion", result: Mismatch, desired: setting.RulesetValue(protectRuleset())},
		{name: "absent ruleset declared absent is a match, not a deletion", result: Match, desired: setting.Absent()},
		{name: "ruleset declared absent whose existence cannot be determined is not a deletion", result: NotComparable, desired: setting.Absent()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isDeletion(tc.result, tc.desired); got != tc.want {
				t.Errorf("isDeletion() = %t, want %t", got, tc.want)
			}
		})
	}
}
