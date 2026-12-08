package observationview

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

func TestIdentifierOf(t *testing.T) {
	identifier := jsonoutputtest.Strict(t, schemaPath, definitionRoot("identifier"))
	production := mustParseName(t, setting.ParseEnvironmentName, "production")
	cases := []struct {
		name string
		unit setting.Unit
		want string
	}{
		{name: "repository setting", unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), want: `{"key": "general.allow_auto_merge"}`},
		{name: "environment", unit: setting.EnvironmentUnit(production), want: `{"key": "environments", "environment": "production"}`},
		{
			name: "setting in an environment", unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, production),
			want: `{"key": "environments.wait_timer", "environment": "production"}`,
		},
		{
			name: "environment variable", unit: setting.EnvironmentVariableUnit(production, mustParseName(t, setting.ParseVariableName, "REGION")),
			want: `{"key": "environments.variables", "environment": "production", "variable": "REGION"}`,
		},
		{
			name: "repository variable", unit: setting.RepositoryVariableUnit(mustParseName(t, setting.ParseVariableName, "GO_VERSION")),
			want: `{"key": "actions.variables", "variable": "GO_VERSION"}`,
		},
		{name: "ruleset", unit: setting.RulesetUnit(mustParseName(t, setting.ParseRulesetName, "release.v1")), want: `{"key": "rulesets", "ruleset": "release.v1"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := IdentifierOf(tc.unit)
			if !reflect.DeepEqual(jsonValue(t, got), decodeJSON(t, tc.want)) {
				t.Errorf("IdentifierOf() = %#v, want %s", jsonValue(t, got), tc.want)
			}
			if err := validateOutput(t, identifier, got); err != nil {
				t.Errorf("the output does not conform to the schema: %v", err)
			}
		})
	}
}

func TestEnvironmentSettingIdentifier(t *testing.T) {
	identifier := jsonoutputtest.Strict(t, schemaPath, definitionRoot("identifier"))
	observed := observation.Environment{
		Name:                       "Prod.v2",
		DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll),
		Protection: observation.EnvironmentProtection{
			WaitTimer: observation.Observed(0), ReviewerSet: observation.Observed(setting.ReviewerSetOf(nil)), PreventSelfReview: observation.Observed(false),
		},
	}
	// 変数と Ruleset の名前のフィールドを出さないことまで確かめるため、出力の全体を比べる
	got := EnvironmentSettingIdentifier(observed.Settings()[0])
	want := `{"key": "environments.deployment_branch_policy", "environment": "Prod.v2"}`
	if !reflect.DeepEqual(jsonValue(t, got), decodeJSON(t, want)) {
		t.Errorf("EnvironmentSettingIdentifier() = %#v, want %s", jsonValue(t, got), want)
	}
	if err := validateOutput(t, identifier, got); err != nil {
		t.Errorf("the output does not conform to the schema: %v", err)
	}
}

func TestEnvironmentSettingIdentifier_NameWithSpecialCharacters(t *testing.T) {
	// GitHub が返した名前は、区切りに見える文字、引用符、制御文字、ASCII 以外の文字を含み得る。末尾の3バイトは U+3042 の UTF-8
	const name = "a.b/c d\"e\u0001\xe3\x81\x82"
	identifier := jsonoutputtest.Strict(t, schemaPath, definitionRoot("identifier"))
	observed := observation.Environment{
		Name:                       name,
		DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll),
		Protection: observation.EnvironmentProtection{
			WaitTimer: observation.Observed(0), ReviewerSet: observation.Observed(setting.ReviewerSetOf(nil)), PreventSelfReview: observation.Observed(false),
		},
	}
	s := observed.Settings()[0]
	data, err := json.Marshal(EnvironmentSettingIdentifier(s))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["key"] != string(s.Key()) || fields["environment"] != name {
		t.Errorf("the output %s has key %q and environment %q, want %q and %q", data, fields["key"], fields["environment"], s.Key(), name)
	}
	if err := identifier.Validate(decodeJSON(t, string(data))); err != nil {
		t.Errorf("the output does not conform to the schema: %v", err)
	}
}
