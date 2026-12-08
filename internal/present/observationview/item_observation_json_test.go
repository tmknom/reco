package observationview

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestVariableItemObservation(t *testing.T) {
	variableItem := jsonoutputtest.Strict(t, schemaPath, definitionRoot("variable_item"))
	cases := []struct {
		name     string
		variable observation.Variable
		want     string
	}{
		{name: "a variable has its value", variable: observation.Variable{Name: "GO_VERSION", Value: "1.26"}, want: `{"value": "1.26"}`},
		{name: "an empty value is the value, not its absence", variable: observation.Variable{Name: "EMPTY", Value: ""}, want: `{"value": ""}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := VariableItemObservation(tc.variable)
			if !reflect.DeepEqual(jsonValue(t, got), decodeJSON(t, tc.want)) {
				t.Errorf("VariableItemObservation() = %v, want %s", jsonValue(t, got), tc.want)
			}
			item := struct {
				Variable string `json:"variable"`
				ItemObservation
			}{tc.variable.Name, got}
			if err := validateOutput(t, variableItem, item); err != nil {
				t.Errorf("the item does not conform to the schema: %v", err)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestRulesetItemObservation(t *testing.T) {
	// 解釈しなかったものの名前は GitHub が返した文字列で、reco が検証していないため出さない
	const marker = "uninterpreted-marker"
	rulesetItem := jsonoutputtest.Strict(t, schemaPath, definitionRoot("ruleset_item"))
	interpreted := setting.Ruleset{Target: setting.RulesetTargetTag, Enforcement: setting.RulesetEnforcementEvaluate, Rules: []setting.RulesetRule{setting.DeletionRule()}}
	cases := []struct {
		name    string
		ruleset observation.Ruleset
		want    string
	}{
		{
			name:    "an interpreted ruleset has its value",
			ruleset: observation.InterpretedRuleset(1, "main", interpreted),
			want:    `{"value": {"target": "tag", "enforcement": "evaluate", "conditions": {}, "bypass_actors": [], "rules": [{"type": "deletion"}]}}`,
		},
		{
			name:    "a ruleset with uninterpreted parts has only the reason",
			ruleset: observation.UninterpretedRuleset(2, "strict-review", []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: marker}}),
			want:    `{"unavailable_reason": "uninterpreted_parts"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RulesetItemObservation(tc.ruleset)
			if !reflect.DeepEqual(jsonValue(t, got), decodeJSON(t, tc.want)) {
				t.Errorf("RulesetItemObservation() = %v, want %s", jsonValue(t, got), tc.want)
			}
			item := struct {
				Ruleset string `json:"ruleset"`
				ItemObservation
			}{tc.ruleset.Name, got}
			if err := validateOutput(t, rulesetItem, item); err != nil {
				t.Errorf("the item does not conform to the schema: %v", err)
			}
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), marker) {
				t.Errorf("RulesetItemObservation() = %s, exposes the uninterpreted part", data)
			}
		})
	}
}
