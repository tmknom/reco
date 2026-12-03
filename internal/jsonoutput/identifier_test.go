package jsonoutput

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/setting"
)

func TestIdentifierWithNames(t *testing.T) {
	identifier := jsonoutputtest.Strict(t, schemaPath, definitionRoot("identifier"))
	cases := []struct {
		name  string
		key   setting.Key
		names ResourceNames
		want  string
	}{
		{name: "repository setting", key: setting.AllowAutoMerge, want: `{"key": "general.allow_auto_merge"}`},
		{name: "environment", key: setting.EnvironmentResource, names: ResourceNames{Environment: "production"}, want: `{"key": "environments", "environment": "production"}`},
		{
			name: "setting in an environment", key: setting.EnvironmentWaitTimer, names: ResourceNames{Environment: "production"},
			want: `{"key": "environments.wait_timer", "environment": "production"}`,
		},
		{
			name: "environment variable", key: setting.EnvironmentVariable, names: ResourceNames{Environment: "production", Variable: "REGION"},
			want: `{"key": "environments.variables", "environment": "production", "variable": "REGION"}`,
		},
		{name: "repository variable", key: setting.RepositoryVariable, names: ResourceNames{Variable: "GO_VERSION"}, want: `{"key": "actions.variables", "variable": "GO_VERSION"}`},
		{name: "ruleset", key: setting.RulesetResource, names: ResourceNames{Ruleset: "release.v1"}, want: `{"key": "rulesets", "ruleset": "release.v1"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := IdentifierWithNames(tc.key, tc.names)
			if !reflect.DeepEqual(jsonValue(t, got), decodeJSON(t, tc.want)) {
				t.Errorf("IdentifierWithNames() = %#v, want %s", jsonValue(t, got), tc.want)
			}
			if err := validateOutput(t, identifier, got); err != nil {
				t.Errorf("the output does not conform to the schema: %v", err)
			}
		})
	}
}

func TestIdentifierWithNames_NamesWithSpecialCharacters(t *testing.T) {
	// GitHub が返した名前は、区切りに見える文字、引用符、制御文字、ASCII 以外の文字を含み得る。末尾の3バイトは U+3042 の UTF-8
	const name = "a.b/c d\"e\u0001\xe3\x81\x82"
	identifier := jsonoutputtest.Strict(t, schemaPath, definitionRoot("identifier"))
	cases := []struct {
		name  string
		key   setting.Key
		names ResourceNames
		field string
	}{
		{name: "environment", key: setting.EnvironmentWaitTimer, names: ResourceNames{Environment: name}, field: "environment"},
		{name: "variable", key: setting.RepositoryVariable, names: ResourceNames{Variable: name}, field: "variable"},
		{name: "ruleset", key: setting.RulesetResource, names: ResourceNames{Ruleset: name}, field: "ruleset"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(IdentifierWithNames(tc.key, tc.names))
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			if fields["key"] != string(tc.key) || fields[tc.field] != name {
				t.Errorf("the output %s has key %q and %s %q, want %q and %q", data, fields["key"], tc.field, fields[tc.field], tc.key, name)
			}
			if err := identifier.Validate(decodeJSON(t, string(data))); err != nil {
				t.Errorf("the output does not conform to the schema: %v", err)
			}
		})
	}
}

func TestIdentifierWithNames_Panics(t *testing.T) {
	cases := []struct {
		name  string
		key   setting.Key
		names ResourceNames
	}{
		{name: "a setting in an environment without the environment name panics", key: setting.EnvironmentWaitTimer},
		{name: "a repository variable without the variable name panics", key: setting.RepositoryVariable},
		{name: "a ruleset without the ruleset name panics", key: setting.RulesetResource},
		{name: "a repository setting with an environment name panics", key: setting.AllowAutoMerge, names: ResourceNames{Environment: "production"}},
		{name: "a repository setting with a variable name panics", key: setting.AllowAutoMerge, names: ResourceNames{Variable: "REGION"}},
		{name: "a repository setting with a ruleset name panics", key: setting.AllowAutoMerge, names: ResourceNames{Ruleset: "main"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("IdentifierWithNames() did not panic")
				}
			}()
			IdentifierWithNames(tc.key, tc.names)
		})
	}
}

func TestIdentifierOf(t *testing.T) {
	environment, err := setting.ParseEnvironmentName("Prod.v2")
	if err != nil {
		t.Fatal(err)
	}
	variable, err := setting.ParseVariableName("REGION")
	if err != nil {
		t.Fatal(err)
	}
	got := IdentifierOf(setting.Unit{Key: setting.EnvironmentVariable, Environment: environment, Variable: variable})
	want := `{"key": "environments.variables", "environment": "Prod.v2", "variable": "REGION"}`
	if !reflect.DeepEqual(jsonValue(t, got), decodeJSON(t, want)) {
		t.Errorf("IdentifierOf() = %#v, want %s", jsonValue(t, got), want)
	}
}
