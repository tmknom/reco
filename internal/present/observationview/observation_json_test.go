package observationview

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestObservationOf は、観測値と観測不能を振り分け、観測不能では理由だけから存在を示すかを決めることを確かめる。
// 値の形と、観測値の存在の有無は EncodeValue の規則で、valueSamples が確かめる。
//
//trace:checks QR-002
func TestObservationOf(t *testing.T) {
	element := jsonoutputtest.Strict(t, schemaPath, elementRoot())
	cases := []struct {
		name     string
		key      setting.Key
		observed observation.SettingObservation[setting.Value]
		want     string
	}{
		{
			name: "an observed setting has only the value", key: setting.DeleteBranchOnMerge,
			observed: observation.Observed(setting.BoolValue(true)), want: `{"value": true}`,
		},
		{
			name: "an existing variable has the existence and the value", key: setting.RepositoryVariable,
			observed: observation.Observed(setting.VariableValue("1.27")), want: `{"existence": "present", "value": "1.27"}`,
		},
		{
			name: "a ruleset with uninterpreted parts exists and has the reason", key: setting.RulesetResource,
			observed: observation.Unavailable[setting.Value](observation.UnverifiableUninterpretedParts), want: `{"existence": "present", "unavailable_reason": "uninterpreted_parts"}`,
		},
		{
			name: "a ruleset whose existence is unknown has only the reason", key: setting.RulesetResource,
			observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown), want: `{"unavailable_reason": "existence_unknown"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ObservationOf(tc.key, tc.observed)
			if !reflect.DeepEqual(jsonValue(t, got), decodeJSON(t, tc.want)) {
				t.Errorf("ObservationOf() = %#v, want %s", jsonValue(t, got), tc.want)
			}
			out := struct {
				Identifier
				Observation
			}{IdentifierOf(sampleUnit(t, tc.key)), got}
			if err := validateOutput(t, element, out); err != nil {
				t.Errorf("the output does not conform to the schema: %v", err)
			}
		})
	}
}

func TestObservationSchema_RejectsBrokenShapes(t *testing.T) {
	// 未知のフィールドの拒否に頼らず、公開するスキーマ自身が区別を守ることを確かめる
	element := jsonoutputtest.Published(t, schemaPath, elementRoot())
	cases := []struct {
		name     string
		instance string
	}{
		{name: "a value with a reason", instance: `{"key": "general.has_wiki", "value": true, "unavailable_reason": "public_repository"}`},
		{name: "an absent resource with a value", instance: `{"key": "actions.variables", "variable": "V", "existence": "absent", "value": "x"}`},
		{name: "neither a value nor a reason", instance: `{"key": "general.has_wiki"}`},
		{name: "a setting with an existence", instance: `{"key": "general.has_wiki", "existence": "present", "value": true}`},
		{name: "a null value", instance: `{"key": "general.has_wiki", "value": null}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if element.Validate(decodeJSON(t, tc.instance)) == nil {
				t.Errorf("the schema accepts %s", tc.instance)
			}
		})
	}
}
