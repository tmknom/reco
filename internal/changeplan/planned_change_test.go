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

//trace:checks FR-007
func TestIsEnvironmentCreation(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	absent := observation.Observed(setting.Absent())
	cases := []struct {
		name string
		unit setting.Unit
		want bool
	}{
		{name: "creation of an environment is an environment creation", unit: setting.EnvironmentUnit(production), want: true},
		{
			name: "creation of a variable in an environment is not an environment creation",
			unit: setting.EnvironmentVariableUnit(production, mustVariableName(t, "REGION")),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isEnvironmentCreation(tc.unit, Mismatch, absent); got != tc.want {
				t.Errorf("isEnvironmentCreation() = %t, want %t", got, tc.want)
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

//trace:checks FR-007 INV-001
func TestIsEnvironmentDeletion(t *testing.T) {
	environment := setting.EnvironmentUnit(mustEnvironmentName(t, "production"))
	cases := []struct {
		name    string
		unit    setting.Unit
		result  ReconciliationResult
		desired setting.Value
		want    bool
	}{
		{name: "mismatch of an existing environment declared absent is an environment deletion", unit: environment, result: Mismatch, desired: setting.Absent(), want: true},
		{name: "creation of an environment is not an environment deletion", unit: environment, result: Mismatch, desired: setting.Present()},
		{name: "absent environment declared absent is a match, not an environment deletion", unit: environment, result: Match, desired: setting.Absent()},
		{name: "deletion of a ruleset is not an environment deletion", unit: rulesetUnit(t, "protect"), result: Mismatch, desired: setting.Absent()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isEnvironmentDeletion(tc.unit, tc.result, tc.desired); got != tc.want {
				t.Errorf("isEnvironmentDeletion() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestEnablesActionsByPolicy(t *testing.T) {
	cases := []struct {
		name     string
		unit     setting.Unit
		result   ReconciliationResult
		observed observation.SettingObservation[setting.Value]
		want     bool
	}{
		{
			name:     "allowed_actions unavailable because actions is disabled enables actions",
			unit:     setting.RepositorySettingUnit(setting.AllowedActions),
			result:   NotComparable,
			observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)),
			want:     true,
		},
		{
			name:     "allowed_actions with an observed policy does not enable actions",
			unit:     setting.RepositorySettingUnit(setting.AllowedActions),
			result:   Mismatch,
			observed: observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)),
			want:     false,
		},
		{
			name:     "allowed_actions unavailable for another reason does not enable actions",
			unit:     setting.RepositorySettingUnit(setting.AllowedActions),
			result:   NotComparable,
			observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.AllowedActions)),
			want:     false,
		},
		{
			name:     "selected_actions unavailable because actions is disabled does not enable actions",
			unit:     setting.RepositorySettingUnit(setting.SelectedActions),
			result:   NotComparable,
			observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)),
			want:     false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := enablesActionsByPolicy(tc.unit, tc.result, tc.observed); got != tc.want {
				t.Errorf("enablesActionsByPolicy() = %t, want %t", got, tc.want)
			}
		})
	}
}
