package observationview

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// schemaPath は、公開する JSON Schema。テストは package のディレクトリで動くため、そこからの相対パスで読む。
const schemaPath = "../../../docs/spec/json-output.schema.json"

// metaSchemaPrefix は、draft 2020-12 のメタスキーマと、それが参照する語彙のメタスキーマの URI に共通する接頭辞。
const metaSchemaPrefix = "https://json-schema.org/draft/2020-12/"

func TestSchema_ConformsToMetaSchema(t *testing.T) {
	meta := metaSchema(t)
	if err := meta.Validate(jsonoutputtest.Document(t, schemaPath)); err != nil {
		t.Errorf("the published schema does not conform to the draft 2020-12 meta-schema: %v", err)
	}

	// メタスキーマを読めていなければ、どの文書も適合してしまう
	var broken any
	if err := json.Unmarshal([]byte(`{"$defs": {"a": {"type": "strng"}}}`), &broken); err != nil {
		t.Fatal(err)
	}
	if meta.Validate(broken) == nil {
		t.Error("a schema with an undefined type conforms to the meta-schema, want rejected")
	}
}

func TestSchema_UsesOnlyKnownKeywords(t *testing.T) {
	// メタスキーマは知らないキーワード (綴りの誤り) を拒否せず、ライブラリは Extra に入れて無視する
	for _, s := range subschemas(decodeSchema(t, jsonoutputtest.Document(t, schemaPath))) {
		if len(s.Extra) != 0 {
			t.Errorf("a subschema has unknown keywords %v", slices.Sorted(maps.Keys(s.Extra)))
		}
		if s.Format != "" || s.Pattern != "" || len(s.PatternProperties) != 0 {
			t.Errorf("a subschema uses format or a regular expression (format %q, pattern %q, patternProperties %v)", s.Format, s.Pattern, s.PatternProperties)
		}
	}
}

func TestSchema_KeysOfEachDefinitionCoverEveryKeyOnce(t *testing.T) {
	defs := decodeSchema(t, jsonoutputtest.Document(t, schemaPath)).Defs
	for _, name := range []string{"identifier_fields", "observation_by_key_fields", "planned_change_by_key_fields"} {
		t.Run(name, func(t *testing.T) {
			counts := map[string]int{}
			for _, branch := range defs[name].OneOf {
				for _, key := range branch.Properties["key"].Enum {
					counts[fmt.Sprint(key)]++
				}
			}
			for _, key := range setting.Keys() {
				if counts[string(key)] != 1 {
					t.Errorf("key %q appears in %d branches, want 1", key, counts[string(key)])
				}
				delete(counts, string(key))
			}
			if len(counts) != 0 {
				t.Errorf("the branches have keys that are not setting keys: %v", slices.Sorted(maps.Keys(counts)))
			}
		})
	}
}

func TestSchema_EnumerationsMatchGo(t *testing.T) {
	defs := decodeSchema(t, jsonoutputtest.Document(t, schemaPath)).Defs
	var reasons []string
	for _, reason := range observation.UnverifiableReasons() {
		word, _ := UnavailableReason(reason)
		reasons = append(reasons, word)
	}
	// 上位の設定ごとの取得条件は、上位の設定を関わる設定で示し、同じ語になるため重ねない
	for _, condition := range observation.RetrievalConditions() {
		word, _ := UnavailableReason(condition)
		reasons = append(reasons, word)
	}
	slices.Sort(reasons)
	reasons = slices.Compact(reasons)
	keys := make([]string, 0, len(setting.Keys()))
	for _, key := range setting.Keys() {
		keys = append(keys, string(key))
	}
	cases := []struct {
		definition string
		// open は、開いた列挙として、既知の値の enum を anyOf の先頭に持つか。
		open bool
		want []string
	}{
		{definition: "known_key", want: keys},
		{definition: "unavailable_reason", open: true, want: reasons},
		{definition: "existence", want: []string{string(ExistencePresent), string(ExistenceAbsent)}},
	}
	for _, tc := range cases {
		t.Run(tc.definition, func(t *testing.T) {
			definition := defs[tc.definition]
			if tc.open {
				definition = definition.AnyOf[0]
			}
			got := make([]string, 0, len(definition.Enum))
			for _, v := range definition.Enum {
				got = append(got, fmt.Sprint(v))
			}
			if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(tc.want))) {
				t.Errorf("enum of %s = %v, want %v", tc.definition, got, tc.want)
			}
		})
	}
}

func TestSchema_OpenEnumerationsAcceptUnknownValues(t *testing.T) {
	cases := []struct {
		name     string
		root     map[string]any
		instance string
	}{
		{
			name:     "a setting with an unknown unavailable_reason",
			root:     elementRoot(),
			instance: `{"key": "general.has_wiki", "unavailable_reason": "new_reason"}`,
		},
		{
			name:     "a setting with an unknown key",
			root:     elementRoot(),
			instance: `{"key": "general.new_setting", "value": 1}`,
		},
		{
			name:     "an identifier with an unknown key",
			root:     definitionRoot("identifier"),
			instance: `{"key": "general.new_setting", "environment": "production"}`,
		},
		{
			name:     "a resource group with an unknown key",
			root:     definitionRoot("resource_group"),
			instance: `{"key": "new_resources", "items": [{"name": "n"}]}`,
		},
		{
			name:     "a resource group with an unknown unavailable_reason",
			root:     definitionRoot("resource_group"),
			instance: `{"key": "rulesets", "unavailable_reason": "new_reason"}`,
		},
		{
			name:     "a ruleset item with an unknown unavailable_reason",
			root:     definitionRoot("ruleset_item"),
			instance: `{"ruleset": "main", "unavailable_reason": "new_reason"}`,
		},
		{
			name:     "an applicability with an unknown reason",
			root:     definitionRoot("applicability"),
			instance: `{"state": "not_applicable", "reason": "new_reason", "message": "m"}`,
		},
		{
			name:     "a side effect of an unknown kind",
			root:     definitionRoot("side_effect"),
			instance: `{"kind": "new_kind", "setting": {"key": "general.has_wiki"}}`,
		},
		{
			name:     "a note of an unknown kind",
			root:     definitionRoot("note"),
			instance: `{"kind": "new_kind"}`,
		},
		{
			name:     "a planned change with an unknown key",
			root:     definitionRoot("planned_change"),
			instance: `{"key": "general.new_setting", "current": {"value": 1}, "desired": {"value": 2}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []}`,
		},
		{
			name:     "a logical change with an unknown reason",
			root:     definitionRoot("logical_change"),
			instance: `{"settings": [{"key": "general.has_wiki"}], "result": "failed", "reason": "new_reason"}`,
		},
		{
			name:     "a logical change with an unknown cause",
			root:     definitionRoot("logical_change"),
			instance: `{"settings": [{"key": "general.has_wiki"}], "result": "failed", "reason": "update_rejected", "cause": "new_cause"}`,
		},
		{
			name:     "a failure result with an unknown cause",
			root:     nil,
			instance: `{"format_version": "v1alpha2", "status": "errored", "error": {"code": "observation_failed", "cause": "new_cause", "repository": "o/r", "message": "m"}}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance := decodeJSON(t, tc.instance)
			if err := jsonoutputtest.Published(t, schemaPath, tc.root).Validate(instance); err != nil {
				t.Errorf("the published schema rejects an unknown value: %v", err)
			}
			if jsonoutputtest.Strict(t, schemaPath, tc.root).Validate(instance) == nil {
				t.Error("the strict reading accepts an unknown value")
			}
		})
	}
}

// TestSchema_ShowResult は、JSON 表示仕様の show の結果の例を厳しい読み方が受け入れ、公開するスキーマが結果の形の区別を守ることを確かめる。
//
//trace:checks FR-014 QR-002
func TestSchema_ShowResult(t *testing.T) {
	const ruleset = `{"target": "branch", "enforcement": "active", "conditions": {}, "bypass_actors": [], "rules": [{"type": "deletion"}]}`
	t.Run("the example of the specification is accepted by the strict reading", func(t *testing.T) {
		instance := decodeJSON(t, `{
			"format_version": "v1alpha2",
			"status": "succeeded",
			"repository": {
				"settings": [
					{"key": "general.delete_branch_on_merge", "value": true},
					{"key": "actions.permissions.selected_actions", "unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.allowed_actions"}]},
					{"key": "environments.wait_timer", "environment": "production", "value": 30}
				],
				"resources": [
					{"key": "actions.variables", "items": [{"variable": "GO_VERSION", "value": "1.26"}]},
					{"key": "environments", "items": [{"environment": "staging"}]},
					{"key": "environments.variables", "environment": "staging", "items": []},
					{"key": "rulesets", "items": [
						{"ruleset": "main", "value": `+ruleset+`},
						{"ruleset": "strict-review", "unavailable_reason": "uninterpreted_parts"}
					]}
				]
			}
		}`)
		if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(instance); err != nil {
			t.Errorf("the strict reading rejects the example: %v", err)
		}
	})

	rejected := []struct {
		name     string
		instance string
	}{
		{name: "a show result with an error", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": []}, "error": {"code": "internal_error", "message": "m"}}`},
		{name: "a show result that is not succeeded", instance: `{"format_version": "v1alpha2", "status": "not_applicable", "repository": {"settings": [], "resources": []}}`},
		{name: "a show result of an unknown format version", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": []}}`},
		{name: "a show result with repositories", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": []}, "repositories": [{"name": "o/r", "changes": []}]}`},
		{name: "a show result without resources", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": []}}`},
		{name: "a setting without a value or a reason", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [{"key": "general.has_wiki"}], "resources": []}}`},
		{name: "a resource group with both items and a reason", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "rulesets", "items": [], "unavailable_reason": "private_repository"}]}}`},
		{name: "a resource group with neither items nor a reason", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "rulesets"}]}}`},
		{name: "an environment variable group without the environment", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "environments.variables", "items": []}]}}`},
		{name: "a repository variable group with an environment", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "actions.variables", "environment": "e", "items": []}]}}`},
		{name: "a known setting key as a resource group", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "general.has_wiki", "items": []}]}}`},
		{name: "a variable item without a value", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "actions.variables", "items": [{"variable": "V"}]}]}}`},
		{name: "a variable item with a reason", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "actions.variables", "items": [{"variable": "V", "value": "x", "unavailable_reason": "unknown_value"}]}]}}`},
		{name: "a variable item whose value is not a string", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "actions.variables", "items": [{"variable": "V", "value": 1}]}]}}`},
		{name: "an environment item without a name", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "environments", "items": [{}]}]}}`},
		{name: "an environment item with a value", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "environments", "items": [{"environment": "e", "value": "x"}]}]}}`},
		{name: "a ruleset item with both a value and a reason", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "rulesets", "items": [{"ruleset": "r", "value": ` + ruleset + `, "unavailable_reason": "uninterpreted_parts"}]}]}}`},
		{name: "a ruleset item with neither a value nor a reason", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "rulesets", "items": [{"ruleset": "r"}]}]}}`},
		{name: "a ruleset item with an existence", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "rulesets", "items": [{"ruleset": "r", "existence": "present", "value": ` + ruleset + `}]}]}}`},
	}
	published := jsonoutputtest.Published(t, schemaPath, nil)
	for _, tc := range rejected {
		t.Run(tc.name+" is rejected", func(t *testing.T) {
			if published.Validate(decodeJSON(t, tc.instance)) == nil {
				t.Errorf("the schema accepts %s", tc.instance)
			}
		})
	}
}

// planExamples は、JSON 表示仕様の plan の結果の例。
var planExamples = map[string]string{
	"creation, a setting of an absent environment, a deletion with side effects, and a change that is not applicable": `{
		"format_version": "v1alpha2",
		"status": "not_applicable",
		"repositories": [
			{
				"name": "example/project",
				"changes": [
					{"key": "environments", "environment": "new", "current": {"existence": "absent"}, "desired": {"existence": "present"},
						"applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []},
					{"key": "environments.wait_timer", "environment": "new", "current": {"unavailable_reason": "parent_absent"}, "desired": {"value": 2},
						"applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []},
					{"key": "environments", "environment": "old",
						"current": {"existence": "present", "settings": {"deployment_branch_policy": {"mode": "all"}, "reviewers": [], "prevent_self_review": false, "wait_timer": 0, "can_admins_bypass": true}},
						"desired": {"existence": "absent"},
						"applicability": {"state": "applicable"},
						"side_effects": [
							{"kind": "environment_variables_deleted", "variables": [{"variable": "REGION", "value": "ap-northeast-1"}]},
							{"kind": "environment_secrets_deleted", "secrets": [{"secret": "DEPLOY_KEY"}]}
						],
						"notes": [], "resumed_settings": []},
					{"key": "actions.variables", "variable": "OLD", "current": {"existence": "present", "value": "1"}, "desired": {"existence": "absent"},
						"applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []},
					{"key": "actions.permissions.sha_pinning_required",
						"current": {"unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}]}, "desired": {"value": true},
						"applicability": {"state": "not_applicable", "reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}], "message": "GitHub Actions is disabled"},
						"side_effects": [], "notes": [], "resumed_settings": []},
					{"key": "environments", "environment": "cafe", "current": {"unavailable_reason": "existence_unknown"}, "desired": {"existence": "absent"},
						"applicability": {"state": "not_applicable", "reason": "existence_unknown", "message": "m"}, "side_effects": [], "notes": [], "resumed_settings": []}
				]
			},
			{"name": "example/other", "changes": []}
		]
	}`,
	"enabling actions with a side effect, and a note": `{
		"format_version": "v1alpha2",
		"status": "succeeded",
		"repositories": [
			{
				"name": "example/project",
				"changes": [
					{"key": "actions.permissions.allowed_actions",
						"current": {"unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}]},
						"desired": {"value": "local_only", "implied_settings": [{"key": "actions.permissions.enabled", "value": true}]},
						"applicability": {"state": "applicable"},
						"side_effects": [{"kind": "selected_actions_discarded", "setting": {"key": "actions.permissions.selected_actions"},
							"current": {"unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}]}}],
						"notes": [], "resumed_settings": []},
					{"key": "actions.fork_pr_workflows_private_repos",
						"current": {"value": {"run_workflows_from_fork_pull_requests": false, "send_write_tokens_to_workflows": false, "send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": true}},
						"desired": {"value": {"run_workflows_from_fork_pull_requests": true, "send_write_tokens_to_workflows": true, "send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": true}},
						"applicability": {"state": "applicable"}, "side_effects": [], "notes": [{"kind": "write_tokens_sent_to_fork_workflows"}], "resumed_settings": []}
				]
			}
		]
	}`,
	"enabling actions with resumed settings": `{
		"format_version": "v1alpha2",
		"status": "succeeded",
		"repositories": [
			{
				"name": "example/project",
				"changes": [
					{"key": "actions.permissions.enabled", "current": {"value": false}, "desired": {"value": true},
						"applicability": {"state": "applicable"}, "side_effects": [], "notes": [],
						"resumed_settings": [
							{"key": "actions.permissions.allowed_actions", "certainty": "certain"},
							{"key": "security.code_scanning_default_setup.state", "certainty": "possible"}
						]}
				]
			}
		]
	}`,
}

// TestSchema_PlanResult は、JSON 表示仕様の plan の結果の例を厳しい読み方が受け入れ、公開するスキーマが変更計画の形の区別を守ることを確かめる。
//
//trace:checks FR-007 FR-014 QR-002
func TestSchema_PlanResult(t *testing.T) {
	strictReading := jsonoutputtest.Strict(t, schemaPath, nil)
	for name, example := range planExamples {
		t.Run("the example of "+name+" is accepted by the strict reading", func(t *testing.T) {
			if err := strictReading.Validate(decodeJSON(t, example)); err != nil {
				t.Errorf("the strict reading rejects the example: %v", err)
			}
		})
	}

	// plan は、受理される最小の結果 accepted の一か所だけを変えて拒否を確かめる
	const accepted = `{"format_version": "v1alpha2", "status": "succeeded", "repositories": [{"name": "o/r", "changes": [%s]}]}`
	const change = `{"key": "general.has_wiki", "current": {"value": true}, "desired": {"value": false}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []}`
	t.Run("the minimum result is accepted by the strict reading", func(t *testing.T) {
		if err := strictReading.Validate(decodeJSON(t, fmt.Sprintf(accepted, change))); err != nil {
			t.Errorf("the strict reading rejects the minimum result: %v", err)
		}
	})
	withChange := func(c string) string { return fmt.Sprintf(accepted, c) }
	rejected := []struct {
		name     string
		instance string
	}{
		{name: "a plan result with an error", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repositories": [{"name": "o/r", "changes": []}], "error": {"code": "internal_error", "message": "m"}}`},
		{name: "a plan result with a repository", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repositories": [{"name": "o/r", "changes": []}], "repository": {"settings": [], "resources": []}}`},
		{name: "a plan result without repositories", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repositories": []}`},
		{name: "a plan result that is not approved", instance: `{"format_version": "v1alpha2", "status": "not_approved", "repositories": [{"name": "o/r", "changes": []}]}`},
		{name: "a repository without changes", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repositories": [{"name": "o/r"}]}`},
		{name: "a succeeded result with a change that is not applicable", instance: withChange(strings.Replace(change, `{"state": "applicable"}`, `{"state": "not_applicable", "reason": "public_repository", "message": "m"}`, 1))},
		{name: "a not_applicable result without a change that is not applicable", instance: strings.Replace(withChange(change), `"succeeded"`, `"not_applicable"`, 1)},
		{name: "an applicable change with a reason", instance: withChange(strings.Replace(change, `{"state": "applicable"}`, `{"state": "applicable", "reason": "public_repository"}`, 1))},
		{name: "a change that is not applicable without a reason", instance: strings.Replace(withChange(strings.Replace(change, `{"state": "applicable"}`, `{"state": "not_applicable", "message": "m"}`, 1)), `"succeeded"`, `"not_applicable"`, 1)},
		{name: "a change that is not applicable without a message", instance: strings.Replace(withChange(strings.Replace(change, `{"state": "applicable"}`, `{"state": "not_applicable", "reason": "public_repository"}`, 1)), `"succeeded"`, `"not_applicable"`, 1)},
		{name: "a current with both a value and a reason", instance: withChange(strings.Replace(change, `{"value": true}`, `{"value": true, "unavailable_reason": "public_repository"}`, 1))},
		{name: "an applicable change whose existence is unknown", instance: withChange(`{"key": "environments", "environment": "e", "current": {"unavailable_reason": "existence_unknown"}, "desired": {"existence": "absent"}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []}`)},
		{name: "settings in the current of a deleted variable", instance: withChange(`{"key": "actions.variables", "variable": "V", "current": {"existence": "present", "value": "1", "settings": {"deployment_branch_policy": {"mode": "all"}, "reviewers": [], "prevent_self_review": false, "wait_timer": 0, "can_admins_bypass": false}}, "desired": {"existence": "absent"}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []}`)},
		{name: "settings in the current of an absent environment", instance: withChange(`{"key": "environments", "environment": "e", "current": {"existence": "absent", "settings": {"deployment_branch_policy": {"mode": "all"}, "reviewers": [], "prevent_self_review": false, "wait_timer": 0, "can_admins_bypass": false}}, "desired": {"existence": "present"}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []}`)},
		{name: "a desired value of a boolean setting that is a string", instance: withChange(strings.Replace(change, `"desired": {"value": false}`, `"desired": {"value": "false"}`, 1))},
		{name: "a desired value of a setting with an existence", instance: withChange(strings.Replace(change, `"desired": {"value": false}`, `"desired": {"existence": "present", "value": false}`, 1))},
		{name: "a desired absence with a value", instance: withChange(`{"key": "actions.variables", "variable": "V", "current": {"existence": "present", "value": "1"}, "desired": {"existence": "absent", "value": "1"}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []}`)},
		{name: "a change without side effects", instance: withChange(strings.Replace(change, `, "side_effects": []`, ``, 1))},
		{name: "a change without notes", instance: withChange(strings.Replace(change, `, "notes": []`, ``, 1))},
		{name: "a change without resumed settings", instance: withChange(strings.Replace(change, `, "resumed_settings": []`, ``, 1))},
		{name: "a resumed setting without a certainty", instance: withChange(strings.Replace(change, `"resumed_settings": []`, `"resumed_settings": [{"key": "actions.permissions.allowed_actions"}]`, 1))},
		{name: "a resumed setting with an unknown certainty", instance: withChange(strings.Replace(change, `"resumed_settings": []`, `"resumed_settings": [{"key": "actions.permissions.allowed_actions", "certainty": "probable"}]`, 1))},
		{name: "a resumed setting without a key", instance: withChange(strings.Replace(change, `"resumed_settings": []`, `"resumed_settings": [{"certainty": "certain"}]`, 1))},
		{name: "deleted environment variables without the variables", instance: withChange(strings.Replace(change, `"side_effects": []`, `"side_effects": [{"kind": "environment_variables_deleted"}]`, 1))},
		{name: "deleted environment secrets with the values", instance: withChange(strings.Replace(change, `"side_effects": []`, `"side_effects": [{"kind": "environment_secrets_deleted", "secrets": [{"secret": "S"}], "variables": [{"variable": "V", "value": "1"}]}]`, 1))},
		{name: "a dependency graph side effect with a setting", instance: withChange(strings.Replace(change, `"side_effects": []`, `"side_effects": [{"kind": "dependency_graph_enabled", "setting": {"key": "security.dependabot_alerts"}}]`, 1))},
		{name: "a side effect on a setting without its observation", instance: withChange(strings.Replace(change, `"side_effects": []`, `"side_effects": [{"kind": "push_protection_disabled", "setting": {"key": "security.secret_scanning_push_protection"}}]`, 1))},
		{name: "a side effect on another setting than its kind", instance: withChange(strings.Replace(change, `"side_effects": []`, `"side_effects": [{"kind": "push_protection_disabled", "setting": {"key": "security.dependabot_alerts"}, "current": {"value": true}}]`, 1))},
		{name: "an implied setting without a value", instance: withChange(strings.Replace(change, `"desired": {"value": false}`, `"desired": {"value": false, "implied_settings": [{"key": "actions.permissions.enabled"}]}`, 1))},
	}
	published := jsonoutputtest.Published(t, schemaPath, nil)
	for _, tc := range rejected {
		t.Run(tc.name+" is rejected", func(t *testing.T) {
			if published.Validate(decodeJSON(t, tc.instance)) == nil {
				t.Errorf("the schema accepts %s", tc.instance)
			}
		})
	}
}

// TestSchema_ApplyResult は、JSON 表示仕様の apply の結果の形を厳しい読み方が受け入れ、公開するスキーマが、
// status と承認の結果と変更結果の対応、論理的な設定変更の result と reason と cause の対応を守ることを確かめる。
//
//trace:checks FR-013 FR-014 QR-002
func TestSchema_ApplyResult(t *testing.T) {
	strictReading := jsonoutputtest.Strict(t, schemaPath, nil)
	// apply は、受理される結果 accepted の一か所だけを変えて拒否を確かめる。承認が成立し、一つ目の論理的な設定変更が拒否された結果
	const accepted = `{"format_version": "v1alpha2", "status": "not_completed", "approval": {"method": "automatic", "result": "approved"},
		"repositories": [{"name": "o/r", "changes": [{"key": "general.has_wiki", "current": {"value": true}, "desired": {"value": false}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []}],
		"result": "not_completed", "logical_changes": [{"settings": [{"key": "general.has_wiki"}], "result": "failed", "reason": "update_rejected", "cause": "forbidden"}]}]}`
	acceptedResults := map[string]string{
		"a change rejected by GitHub": accepted,
		"a completed change and a repository without changes": `{"format_version": "v1alpha2", "status": "succeeded", "approval": {"method": "interactive", "result": "approved"},
			"repositories": [{"name": "o/a", "changes": [], "result": "no_change_needed", "logical_changes": []},
			{"name": "o/b", "changes": [], "result": "completed", "logical_changes": [{"settings": [{"key": "general.has_wiki"}], "result": "completed"}]}]}`,
		"a repository stopped by a preceding one and one not determined": `{"format_version": "v1alpha2", "status": "not_completed", "approval": {"method": "automatic", "result": "approved"},
			"repositories": [{"name": "o/a", "changes": [], "result": "not_determined"},
			{"name": "o/b", "changes": [], "result": "not_attempted", "logical_changes": [{"settings": [{"key": "general.has_wiki"}], "result": "not_attempted", "reason": "preceding_repository_not_completed"}]}]}`,
		"a declined approval": `{"format_version": "v1alpha2", "status": "not_approved", "approval": {"method": "interactive", "result": "not_approved", "reason": "declined"}, "repositories": [{"name": "o/r", "changes": []}]}`,
		"no change needed":    `{"format_version": "v1alpha2", "status": "succeeded", "approval": {"method": "automatic", "result": "not_requested"}, "repositories": [{"name": "o/r", "changes": []}]}`,
	}
	for name, result := range acceptedResults {
		t.Run(name+" is accepted by the strict reading", func(t *testing.T) {
			if err := strictReading.Validate(decodeJSON(t, result)); err != nil {
				t.Errorf("the strict reading rejects the result: %v", err)
			}
		})
	}

	replaced := func(old, new string) string { return strings.Replace(accepted, old, new, 1) }
	const completedChange = `{"settings": [{"key": "general.has_wiki"}], "result": "completed"}`
	const failedChange = `{"settings": [{"key": "general.has_wiki"}], "result": "failed", "reason": "update_rejected", "cause": "forbidden"}`
	// succeededWith は、承認が成立して succeeded の結果に、変更予定のないリポジトリを一つ、変更結果 repositoryResult で置く。
	// status の規則が変更結果の規則より先に拒否しないよう、リポジトリの規則だけを崩した入力を作るために使う。
	succeededWith := func(repositoryResult string) string {
		return `{"format_version": "v1alpha2", "status": "succeeded", "approval": {"method": "automatic", "result": "approved"}, "repositories": [{"name": "o/r", "changes": [], ` + repositoryResult + `}]}`
	}
	rejected := []struct {
		name     string
		instance string
	}{
		{name: "an apply result with an error", instance: replaced(`"status": "not_completed",`, `"status": "not_completed", "error": {"code": "internal_error", "message": "m"},`)},
		{name: "an apply result without an approval", instance: replaced(`"approval": {"method": "automatic", "result": "approved"},`, ``)},
		{name: "an apply result that is errored", instance: replaced(`"status": "not_completed"`, `"status": "errored"`)},
		{name: "a succeeded result with a repository not completed", instance: replaced(`"status": "not_completed"`, `"status": "succeeded"`)},
		{name: "an approved result without the change result", instance: replaced(`,
		"result": "not_completed", "logical_changes": [{"settings": [{"key": "general.has_wiki"}], "result": "failed", "reason": "update_rejected", "cause": "forbidden"}]`, ``)},
		{name: "a not approved result with a change result", instance: replaced(`"status": "not_completed", "approval": {"method": "automatic", "result": "approved"}`, `"status": "not_approved", "approval": {"method": "automatic", "result": "not_approved", "reason": "declined"}`)},
		{name: "a not approved result without a reason", instance: `{"format_version": "v1alpha2", "status": "not_approved", "approval": {"method": "interactive", "result": "not_approved"}, "repositories": [{"name": "o/r", "changes": []}]}`},
		{name: "an approved result with a reason", instance: replaced(`"result": "approved"}`, `"result": "approved", "reason": "declined"}`)},
		{name: "an approval of an unknown method", instance: replaced(`"method": "automatic"`, `"method": "scheduled"`)},
		{name: "a not requested result that is not_approved", instance: `{"format_version": "v1alpha2", "status": "not_approved", "approval": {"method": "automatic", "result": "not_requested"}, "repositories": [{"name": "o/r", "changes": []}]}`},
		{
			name: "a succeeded result not requested with a planned change",
			instance: `{"format_version": "v1alpha2", "status": "succeeded", "approval": {"method": "automatic", "result": "not_requested"},
			"repositories": [{"name": "o/r", "changes": [{"key": "general.has_wiki", "current": {"value": true}, "desired": {"value": false}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []}]}]}`,
		},
		{name: "a not determined repository with logical changes", instance: replaced(`"result": "not_completed", "logical_changes"`, `"result": "not_determined", "logical_changes"`)},
		{name: "a completed repository with a failed change", instance: succeededWith(`"result": "completed", "logical_changes": [` + failedChange + `]`)},
		{name: "a repository with no change needed and a logical change", instance: succeededWith(`"result": "no_change_needed", "logical_changes": [` + completedChange + `]`)},
		{name: "a completed repository without logical changes", instance: succeededWith(`"result": "completed"`)},
		{name: "a not completed repository whose changes all completed", instance: replaced(`"result": "not_completed", "logical_changes": [{"settings": [{"key": "general.has_wiki"}], "result": "failed", "reason": "update_rejected", "cause": "forbidden"}]`, `"result": "not_completed", "logical_changes": [`+completedChange+`]`)},
		{name: "a not_completed result whose repositories all completed", instance: strings.Replace(succeededWith(`"result": "completed", "logical_changes": [`+completedChange+`]`), `"status": "succeeded"`, `"status": "not_completed"`, 1)},
		{name: "a not approved result with logical changes but no result", instance: `{"format_version": "v1alpha2", "status": "not_approved", "approval": {"method": "interactive", "result": "not_approved", "reason": "declined"}, "repositories": [{"name": "o/r", "changes": [], "logical_changes": []}]}`},
		{name: "a not approved approval that is succeeded", instance: `{"format_version": "v1alpha2", "status": "succeeded", "approval": {"method": "interactive", "result": "not_approved", "reason": "declined"}, "repositories": [{"name": "o/r", "changes": []}]}`},
		{
			name: "a not_applicable result without a change that is not applicable",
			instance: `{"format_version": "v1alpha2", "status": "not_applicable", "approval": {"method": "automatic", "result": "not_requested"},
			"repositories": [{"name": "o/r", "changes": [{"key": "general.has_wiki", "current": {"value": true}, "desired": {"value": false}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []}]}]}`,
		},
		{name: "a stopped repository with a change of its own reason", instance: replaced(`"result": "not_completed", "logical_changes"`, `"result": "not_attempted", "logical_changes"`)},
		{name: "a failed change without a reason", instance: replaced(`, "reason": "update_rejected", "cause": "forbidden"`, ``)},
		{name: "a completed change with a reason", instance: replaced(`"result": "failed", "reason"`, `"result": "completed", "reason"`)},
		{name: "a rejected update without a cause", instance: replaced(`, "cause": "forbidden"`, ``)},
		{name: "a mismatched desired state with a cause", instance: replaced(`"reason": "update_rejected"`, `"reason": "desired_state_mismatched"`)},
		{name: "a rejected update that was not attempted", instance: replaced(`"result": "failed"`, `"result": "not_attempted"`)},
		{name: "a change stopped by a preceding change that failed", instance: replaced(`"reason": "update_rejected", "cause": "forbidden"`, `"reason": "preceding_change_not_completed"`)},
		{name: "a logical change without settings", instance: replaced(`"settings": [{"key": "general.has_wiki"}], `, ``)},
	}
	published := jsonoutputtest.Published(t, schemaPath, nil)
	for _, tc := range rejected {
		t.Run(tc.name+" is rejected", func(t *testing.T) {
			if published.Validate(decodeJSON(t, tc.instance)) == nil {
				t.Errorf("the schema accepts %s", tc.instance)
			}
		})
	}
}

// TestSchema_ValueTypesAgreeAcrossDefinitions は、キーごとの値の型が、観測結果、変更予定の今の値と期待値、副作用が及ぶ設定の観測結果で同じであることを確かめる。
// 同じ対応をスキーマの複数の定義に書くため、片方だけを直したら失敗させる。
func TestSchema_ValueTypesAgreeAcrossDefinitions(t *testing.T) {
	defs := decodeSchema(t, jsonoutputtest.Document(t, schemaPath)).Defs
	observed := valueTypesByKey(defs["observation_by_key_fields"], func(branch *jsonschema.Schema) *jsonschema.Schema { return branch.Properties["value"] })
	for _, field := range []string{"current", "desired"} {
		t.Run("planned change "+field, func(t *testing.T) {
			got := valueTypesByKey(defs["planned_change_by_key_fields"], func(branch *jsonschema.Schema) *jsonschema.Schema {
				return branch.Properties[field].Properties["value"]
			})
			if !maps.Equal(got, observed) {
				t.Errorf("value types of %s = %v, want %v", field, got, observed)
			}
		})
	}
	t.Run("side effect current", func(t *testing.T) {
		for _, branch := range defs["side_effect"].OneOf {
			s := branch.Properties["setting"]
			if s == nil || s.Properties["key"] == nil {
				continue
			}
			key := fmt.Sprint(*s.Properties["key"].Const)
			if got, want := valueType(branch.Properties["current"].Properties["value"]), observed[key]; got != want {
				t.Errorf("value type of the side effect on %s = %q, want %q", key, got, want)
			}
		}
	})
}

func TestSchema_StrictReadingRejectsUnknownFields(t *testing.T) {
	cases := []struct {
		name     string
		root     map[string]any
		instance string
	}{
		{
			name:     "identifier with an unknown field",
			root:     definitionRoot("identifier"),
			instance: `{"key": "general.has_wiki", "x": 1}`,
		},
		{
			name: "ruleset rule parameters with an unknown field",
			root: elementRoot(),
			instance: `{"key": "rulesets", "ruleset": "r", "existence": "present", "value": {"target": "branch", "enforcement": "active", "conditions": {}, "bypass_actors": [],
				"rules": [{"type": "required_deployments", "parameters": {"required_deployment_environments": [], "x": 1}}]}}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			instance := decodeJSON(t, tc.instance)
			if err := jsonoutputtest.Published(t, schemaPath, tc.root).Validate(instance); err != nil {
				t.Errorf("the published schema rejects an unknown field: %v", err)
			}
			if jsonoutputtest.Strict(t, schemaPath, tc.root).Validate(instance) == nil {
				t.Error("the strict reading accepts an unknown field")
			}
		})
	}
}

// definitionRoot は、スキーマの一つの定義 name で読む根を返す。
func definitionRoot(name string) map[string]any {
	return map[string]any{"$ref": "#/$defs/" + name}
}

// elementRoot は、設定やリポジトリリソースの識別と観測結果を並べたオブジェクト (show の設定の要素など) で読む根を返す。
func elementRoot() map[string]any {
	return map[string]any{
		"type": "object",
		"allOf": []any{
			definitionRoot("identifier_fields"),
			definitionRoot("observation_fields"),
			definitionRoot("observation_by_key_fields"),
		},
	}
}

// validateOutput は、出力 v を rs で検証する。
func validateOutput(t *testing.T, rs *jsonschema.Resolved, v any) error {
	t.Helper()
	return rs.Validate(jsonValue(t, v))
}

// decodeSchema は、スキーマの文書 doc を、定義と部分スキーマを辿れる形にする。
func decodeSchema(t *testing.T, doc map[string]any) *jsonschema.Schema {
	t.Helper()
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("decode the schema: %v", err)
	}
	return &s
}

// valueTypesByKey は、キーごとの枝を持つ定義 definition から、既知のキーごとの値の型を返す。value は枝から値のスキーマを選ぶ。
func valueTypesByKey(definition *jsonschema.Schema, value func(branch *jsonschema.Schema) *jsonschema.Schema) map[string]string {
	types := map[string]string{}
	for _, branch := range definition.OneOf {
		for _, key := range branch.Properties["key"].Enum {
			types[fmt.Sprint(key)] = valueType(value(branch))
		}
	}
	return types
}

// valueType は、値のスキーマ s を、参照する定義か、値を持たないこと (false) で表す。
func valueType(s *jsonschema.Schema) string {
	if s.Ref != "" {
		return s.Ref
	}
	if s.Not != nil {
		return "false"
	}
	return fmt.Sprintf("unnamed %+v", *s)
}

// metaSchema は、draft 2020-12 のメタスキーマを返す。ライブラリの Resolve はスキーマをメタスキーマで検証しないため、テストが自分で検証する。
// メタスキーマはネットワークから読まず、ライブラリのモジュールに同梱されたものを、go.mod が固定した版のディレクトリから読む。
func metaSchema(t *testing.T) *jsonschema.Resolved {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}", "github.com/google/jsonschema-go").Output()
	if err != nil {
		t.Fatalf("locate the jsonschema-go module: %v", err)
	}
	// メタスキーマが $ref で指す名前をパスにするため、同梱のディレクトリの外を読めないよう os.Root で開く
	dir, err := os.OpenRoot(filepath.Join(strings.TrimSpace(string(out)), "jsonschema", "meta-schemas", "draft2020-12"))
	if err != nil {
		t.Fatalf("open the meta-schema directory: %v", err)
	}
	t.Cleanup(func() {
		// 読み取り専用で開いたディレクトリのため、閉じる失敗は結果に影響しない
		_ = dir.Close()
	})
	loader := func(uri *url.URL) (*jsonschema.Schema, error) {
		name, ok := strings.CutPrefix(uri.String(), metaSchemaPrefix)
		if !ok {
			return nil, fmt.Errorf("unexpected meta-schema %s", uri)
		}
		data, err := dir.ReadFile(name + ".json")
		if err != nil {
			return nil, err
		}
		var s jsonschema.Schema
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, err
		}
		return &s, nil
	}
	root := &jsonschema.Schema{Ref: metaSchemaPrefix + "schema"}
	rs, err := root.Resolve(&jsonschema.ResolveOptions{Loader: loader})
	if err != nil {
		t.Fatalf("resolve the meta-schema: %v", err)
	}
	return rs
}

// subschemas は、s と、その中のすべての部分スキーマを返す。
func subschemas(s *jsonschema.Schema) []*jsonschema.Schema {
	if s == nil {
		return nil
	}
	children := slices.Concat(s.AllOf, s.AnyOf, s.OneOf, s.PrefixItems, s.ItemsArray, []*jsonschema.Schema{
		s.Not, s.If, s.Then, s.Else, s.Items, s.AdditionalItems, s.Contains, s.UnevaluatedItems,
		s.AdditionalProperties, s.PropertyNames, s.UnevaluatedProperties, s.ContentSchema,
	})
	for _, m := range []map[string]*jsonschema.Schema{s.Defs, s.Definitions, s.Properties, s.PatternProperties, s.DependentSchemas, s.DependencySchemas} {
		children = append(children, slices.Collect(maps.Values(m))...)
	}
	all := []*jsonschema.Schema{s}
	for _, child := range children {
		all = append(all, subschemas(child)...)
	}
	return all
}
