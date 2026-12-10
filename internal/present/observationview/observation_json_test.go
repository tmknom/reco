package observationview

import (
	"fmt"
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
		{
			name: "a setting not used by its upper setting has the reason and the upper setting", key: setting.SHAPinningRequired,
			observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)),
			want:     `{"unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}]}`,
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

// TestObservationOf_EveryReasonConformsToSchema は、どの観測不能の理由の観測結果も、関わる設定の有無を含めてスキーマに適合することを確かめる。
// 取得条件の事実を足しても、語と JSON Schema を直さずに済むことを保つため、取得条件は設定の定義から導いた一覧のすべてを回す。
//
//trace:checks QR-002
func TestObservationOf_EveryReasonConformsToSchema(t *testing.T) {
	element := jsonoutputtest.Strict(t, schemaPath, elementRoot())
	reasons := []observation.UnavailableReason{}
	for _, reason := range observation.UnverifiableReasons() {
		reasons = append(reasons, reason)
	}
	reasons = append(reasons, observation.RetrievalConditions()...)
	for _, reason := range reasons {
		// 存在を示す理由は、存在を持てるリポジトリリソースの観測結果にだけ現れる
		key := setting.HasWiki
		if reason == observation.UnverifiableUninterpretedParts {
			key = setting.RulesetResource
		}
		t.Run(fmt.Sprintf("%v", reason), func(t *testing.T) {
			out := struct {
				Identifier
				Observation
			}{IdentifierOf(sampleUnit(t, key)), ObservationOf(key, observation.Unavailable[setting.Value](reason))}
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
		{name: "a reason that involves settings without them", instance: `{"key": "general.has_wiki", "unavailable_reason": "not_used_by_upper_setting"}`},
		{name: "a reason that involves no setting with settings", instance: `{"key": "general.has_wiki", "unavailable_reason": "public_repository", "related_settings": [{"key": "general.has_wiki"}]}`},
		{name: "a value with settings", instance: `{"key": "general.has_wiki", "value": true, "related_settings": [{"key": "general.has_wiki"}]}`},
		{name: "empty settings", instance: `{"key": "general.has_wiki", "unavailable_reason": "not_used_by_upper_setting", "related_settings": []}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if element.Validate(decodeJSON(t, tc.instance)) == nil {
				t.Errorf("the schema accepts %s", tc.instance)
			}
		})
	}
}
