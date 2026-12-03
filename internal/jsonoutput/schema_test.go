package jsonoutput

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

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/setting"
)

// schemaPath は、公開する JSON Schema。テストは package のディレクトリで動くため、そこからの相対パスで読む。
const schemaPath = "../../docs/spec/json-output.schema.json"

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
	for _, name := range []string{"identifier_fields", "observation_by_key_fields"} {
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
	reasons := make([]string, 0, len(github.UnavailableReasons()))
	for _, reason := range github.UnavailableReasons() {
		reasons = append(reasons, UnavailableReason(reason))
	}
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
		{definition: "status", want: stringsOf(Statuses())},
		{definition: "error_code", want: stringsOf(ErrorCodes())},
		{definition: "cause", open: true, want: stringsOf(Causes())},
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
			name:     "a failure result with an unknown cause",
			root:     nil,
			instance: `{"format_version": "v1alpha1", "status": "errored", "error": {"code": "observation_failed", "cause": "new_cause", "repository": "o/r", "message": "m"}}`,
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
			"format_version": "v1alpha1",
			"status": "succeeded",
			"repository": {
				"settings": [
					{"key": "general.delete_branch_on_merge", "value": true},
					{"key": "actions.permissions.selected_actions", "unavailable_reason": "not_in_use"},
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
		{name: "a show result with an error", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": []}, "error": {"code": "internal_error", "message": "m"}}`},
		{name: "a show result that is not succeeded", instance: `{"format_version": "v1alpha1", "status": "not_applicable", "repository": {"settings": [], "resources": []}}`},
		{name: "a show result of an unknown format version", instance: `{"format_version": "v1alpha2", "status": "succeeded", "repository": {"settings": [], "resources": []}}`},
		{name: "a show result without resources", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": []}}`},
		{name: "a setting without a value or a reason", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [{"key": "general.has_wiki"}], "resources": []}}`},
		{name: "a resource group with both items and a reason", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "rulesets", "items": [], "unavailable_reason": "private_repository"}]}}`},
		{name: "a resource group with neither items nor a reason", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "rulesets"}]}}`},
		{name: "an environment variable group without the environment", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "environments.variables", "items": []}]}}`},
		{name: "a repository variable group with an environment", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "actions.variables", "environment": "e", "items": []}]}}`},
		{name: "a known setting key as a resource group", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "general.has_wiki", "items": []}]}}`},
		{name: "a variable item without a value", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "actions.variables", "items": [{"variable": "V"}]}]}}`},
		{name: "a variable item with a reason", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "actions.variables", "items": [{"variable": "V", "value": "x", "unavailable_reason": "unknown_value"}]}]}}`},
		{name: "a variable item whose value is not a string", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "actions.variables", "items": [{"variable": "V", "value": 1}]}]}}`},
		{name: "an environment item without a name", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "environments", "items": [{}]}]}}`},
		{name: "an environment item with a value", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "environments", "items": [{"environment": "e", "value": "x"}]}]}}`},
		{name: "a ruleset item with both a value and a reason", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "rulesets", "items": [{"ruleset": "r", "value": ` + ruleset + `, "unavailable_reason": "uninterpreted_parts"}]}]}}`},
		{name: "a ruleset item with neither a value nor a reason", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "rulesets", "items": [{"ruleset": "r"}]}]}}`},
		{name: "a ruleset item with an existence", instance: `{"format_version": "v1alpha1", "status": "succeeded", "repository": {"settings": [], "resources": [{"key": "rulesets", "items": [{"ruleset": "r", "existence": "present", "value": ` + ruleset + `}]}]}}`},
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

// stringsOf は、文字列の列挙の値 values を文字列にする。
func stringsOf[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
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
