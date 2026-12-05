package setting

import (
	"slices"
	"testing"
)

func TestUnitConstructors_HoldTheNamesOfTheShape(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	region := mustVariableName(t, "REGION")
	protect := mustRulesetName(t, "protect")
	cases := []struct {
		name            string
		unit            Unit
		wantKey         Key
		wantEnvironment EnvironmentName
		wantVariable    VariableName
		wantRuleset     RulesetName
	}{
		{name: "repository setting has only its key", unit: RepositorySettingUnit(AllowAutoMerge), wantKey: AllowAutoMerge},
		{name: "environment has the environment name", unit: EnvironmentUnit(production), wantKey: EnvironmentResource, wantEnvironment: production},
		{name: "setting in an environment has the environment name", unit: EnvironmentSettingUnit(EnvironmentWaitTimer, production), wantKey: EnvironmentWaitTimer, wantEnvironment: production},
		{name: "repository variable has the variable name", unit: RepositoryVariableUnit(region), wantKey: RepositoryVariable, wantVariable: region},
		{name: "environment variable has both names", unit: EnvironmentVariableUnit(production, region), wantKey: EnvironmentVariable, wantEnvironment: production, wantVariable: region},
		{name: "ruleset has the ruleset name", unit: RulesetUnit(protect), wantKey: RulesetResource, wantRuleset: protect},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.unit.Key(); got != tc.wantKey {
				t.Errorf("Key() = %q, want %q", got, tc.wantKey)
			}
			if got := tc.unit.Environment(); got != tc.wantEnvironment {
				t.Errorf("Environment() = %v, want %v", got, tc.wantEnvironment)
			}
			if got := tc.unit.Variable(); got != tc.wantVariable {
				t.Errorf("Variable() = %v, want %v", got, tc.wantVariable)
			}
			if got := tc.unit.Ruleset(); got != tc.wantRuleset {
				t.Errorf("Ruleset() = %v, want %v", got, tc.wantRuleset)
			}
		})
	}
}

func TestRepositorySettingUnit_AcceptsUndefinedKey(t *testing.T) {
	const undefined Key = "general.unknown"
	if got := RepositorySettingUnit(undefined).Key(); got != undefined {
		t.Errorf("Key() = %q, want %q", got, undefined)
	}
}

// 期待値は実装の条件式を写さず、リポジトリ設定の管理の単位の一覧から導く。定義済みの Key のうち一覧にあるものだけが通る。
func TestRepositorySettingUnit_PanicsExactlyOnKeysWithName(t *testing.T) {
	for _, key := range Keys() {
		t.Run(string(key), func(t *testing.T) {
			wantPanic := !slices.Contains(RepositorySettingUnits(), key)
			defer func() {
				if panicked := recover() != nil; panicked != wantPanic {
					t.Errorf("RepositorySettingUnit(%q) panicked = %t, want %t", key, panicked, wantPanic)
				}
			}()
			_ = RepositorySettingUnit(key)
		})
	}
}

func TestEnvironmentSettingUnit_PanicsOnKeyOutsideEnvironmentSettings(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	cases := []struct {
		name string
		key  Key
	}{
		{name: "environment itself", key: EnvironmentResource},
		{name: "repository setting", key: AllowAutoMerge},
		{name: "environment variable", key: EnvironmentVariable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("EnvironmentSettingUnit() did not panic")
				}
			}()
			_ = EnvironmentSettingUnit(tc.key, production)
		})
	}
}

func TestUnitConstructors_PanicOnZeroName(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	region := mustVariableName(t, "REGION")
	cases := []struct {
		name      string
		construct func() Unit
	}{
		{name: "environment", construct: func() Unit { return EnvironmentUnit(EnvironmentName{}) }},
		{name: "setting in an environment", construct: func() Unit { return EnvironmentSettingUnit(EnvironmentWaitTimer, EnvironmentName{}) }},
		{name: "repository variable", construct: func() Unit { return RepositoryVariableUnit(VariableName{}) }},
		{name: "environment variable without an environment name", construct: func() Unit { return EnvironmentVariableUnit(EnvironmentName{}, region) }},
		{name: "environment variable without a variable name", construct: func() Unit { return EnvironmentVariableUnit(production, VariableName{}) }},
		{name: "ruleset", construct: func() Unit { return RulesetUnit(RulesetName{}) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("constructor did not panic")
				}
			}()
			_ = tc.construct()
		})
	}
}

func TestUnit_String(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	cases := []struct {
		name string
		unit Unit
		want string
	}{
		{name: "repository setting is its key", unit: RepositorySettingUnit(AllowAutoMerge), want: "general.allow_auto_merge"},
		{name: "environment existence is the environment path", unit: EnvironmentUnit(production), want: "environments.production"},
		{name: "setting in an environment follows the environment path", unit: EnvironmentSettingUnit(EnvironmentDeploymentBranchPolicy, production), want: "environments.production.deployment_branch_policy"},
		{name: "reviewer set follows the environment path", unit: EnvironmentSettingUnit(EnvironmentReviewerSet, production), want: "environments.production.reviewers"},
		{name: "prevent self-review follows the environment path", unit: EnvironmentSettingUnit(EnvironmentPreventSelfReview, production), want: "environments.production.prevent_self_review"},
		{name: "wait timer follows the environment path", unit: EnvironmentSettingUnit(EnvironmentWaitTimer, production), want: "environments.production.wait_timer"},
		{name: "admin bypass follows the environment path", unit: EnvironmentSettingUnit(EnvironmentAdminBypass, production), want: "environments.production.can_admins_bypass"},
		{name: "repository variable follows the variables path", unit: RepositoryVariableUnit(mustVariableName(t, "GO_VERSION")), want: "actions.variables.GO_VERSION"},
		{name: "environment variable follows the environment path", unit: EnvironmentVariableUnit(production, mustVariableName(t, "REGION")), want: "environments.production.variables.REGION"},
		{name: "ruleset follows the rulesets path with the declared spelling", unit: RulesetUnit(mustRulesetName(t, "Protect main")), want: "rulesets.Protect main"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.unit.String(); got != tc.want {
				t.Errorf("String() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUnit_Same(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	region := mustVariableName(t, "REGION")
	base := EnvironmentVariableUnit(production, region)
	cases := []struct {
		name  string
		other Unit
		want  bool
	}{
		{name: "identical unit is the same", other: base, want: true},
		{name: "environment name differing only in case is the same", other: EnvironmentVariableUnit(mustEnvironmentName(t, "Production"), region), want: true},
		{name: "different environment name is another unit", other: EnvironmentVariableUnit(mustEnvironmentName(t, "staging"), region), want: false},
		{name: "different variable name is another unit", other: EnvironmentVariableUnit(production, mustVariableName(t, "ZONE")), want: false},
		{name: "different key is another unit", other: RepositoryVariableUnit(region), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := base.Same(tc.other); got != tc.want {
				t.Errorf("Same(%v) = %t, want %t", tc.other, got, tc.want)
			}
		})
	}
}

func TestUnit_SameRuleset(t *testing.T) {
	base := RulesetUnit(mustRulesetName(t, "protect"))
	cases := []struct {
		name  string
		other Unit
		want  bool
	}{
		{name: "ruleset name differing only in case is the same", other: RulesetUnit(mustRulesetName(t, "Protect")), want: true},
		{name: "different ruleset name is another unit", other: RulesetUnit(mustRulesetName(t, "release")), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := base.Same(tc.other); got != tc.want {
				t.Errorf("Same(%v) = %t, want %t", tc.other, got, tc.want)
			}
		})
	}
}
