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
	"github.com/tmknom/reco/internal/setting"
)

// schemaPath は、公開する JSON Schema。テストは package のディレクトリで動くため、そこからの相対パスで読む。
const schemaPath = "../../docs/spec/json-output.schema.json"

// metaSchemaPrefix は、draft 2020-12 のメタスキーマと、それが参照する語彙のメタスキーマの URI に共通する接頭辞。
const metaSchemaPrefix = "https://json-schema.org/draft/2020-12/"

func TestSchema_ConformsToMetaSchema(t *testing.T) {
	meta := metaSchema(t)
	if err := meta.Validate(readSchemaDocument(t)); err != nil {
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
	for _, s := range subschemas(decodeSchema(t, readSchemaDocument(t))) {
		if len(s.Extra) != 0 {
			t.Errorf("a subschema has unknown keywords %v", slices.Sorted(maps.Keys(s.Extra)))
		}
		if s.Format != "" || s.Pattern != "" || len(s.PatternProperties) != 0 {
			t.Errorf("a subschema uses format or a regular expression (format %q, pattern %q, patternProperties %v)", s.Format, s.Pattern, s.PatternProperties)
		}
	}
}

func TestSchema_KeysOfEachDefinitionCoverEveryKeyOnce(t *testing.T) {
	defs := decodeSchema(t, readSchemaDocument(t)).Defs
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
	defs := decodeSchema(t, readSchemaDocument(t)).Defs
	reasons := make([]string, 0, len(github.UnavailableReasons()))
	for _, reason := range github.UnavailableReasons() {
		reasons = append(reasons, UnavailableReason(reason))
	}
	cases := []struct {
		definition string
		want       []string
	}{
		{definition: "unavailable_reason", want: reasons},
		{definition: "existence", want: []string{string(ExistencePresent), string(ExistenceAbsent)}},
	}
	for _, tc := range cases {
		t.Run(tc.definition, func(t *testing.T) {
			got := make([]string, 0, len(defs[tc.definition].Enum))
			for _, v := range defs[tc.definition].Enum {
				got = append(got, fmt.Sprint(v))
			}
			if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(tc.want))) {
				t.Errorf("enum of %s = %v, want %v", tc.definition, got, tc.want)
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
			if err := publishedSchema(t, tc.root).Validate(instance); err != nil {
				t.Errorf("the published schema rejects an unknown field: %v", err)
			}
			if strictSchema(t, tc.root).Validate(instance) == nil {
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

// publishedSchema は、公開するスキーマの $defs を使い、root で読むスキーマを返す。
func publishedSchema(t *testing.T, root map[string]any) *jsonschema.Resolved {
	t.Helper()
	return resolveSchema(t, schemaDocumentWithRoot(t, root))
}

// strictSchema は、publishedSchema を、未知のフィールドを拒否する厳しい読み方にしたスキーマを返す。
// additionalProperties: false は allOf や if-then の先で定義したフィールドを未知とみなし、正しい出力も拒否するため、unevaluatedProperties: false を足す。
func strictSchema(t *testing.T, root map[string]any) *jsonschema.Resolved {
	t.Helper()
	doc := schemaDocumentWithRoot(t, root)
	rejectUnevaluatedProperties(doc)
	return resolveSchema(t, doc)
}

// validateOutput は、出力 v を rs で検証する。
func validateOutput(t *testing.T, rs *jsonschema.Resolved, v any) error {
	t.Helper()
	return rs.Validate(jsonValue(t, v))
}

func readSchemaDocument(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode %s: %v", schemaPath, err)
	}
	return doc
}

// schemaDocumentWithRoot は、公開するスキーマの $schema と $defs に、root の制約を根として足した文書を返す。
// 公開するスキーマは $defs だけを持つため、検証する定義を根から指す。
func schemaDocumentWithRoot(t *testing.T, root map[string]any) map[string]any {
	t.Helper()
	published := readSchemaDocument(t)
	doc := maps.Clone(root)
	doc["$schema"] = published["$schema"]
	doc["$defs"] = published["$defs"]
	return doc
}

// rejectUnevaluatedProperties は、v の中の "type": "object" を持つすべてのスキーマに、unevaluatedProperties: false を足す。
func rejectUnevaluatedProperties(v any) {
	switch v := v.(type) {
	case map[string]any:
		if v["type"] == "object" {
			v["unevaluatedProperties"] = false
		}
		for _, child := range v {
			rejectUnevaluatedProperties(child)
		}
	case []any:
		for _, child := range v {
			rejectUnevaluatedProperties(child)
		}
	}
}

func resolveSchema(t *testing.T, doc map[string]any) *jsonschema.Resolved {
	t.Helper()
	rs, err := decodeSchema(t, doc).Resolve(nil)
	if err != nil {
		t.Fatalf("resolve the schema: %v", err)
	}
	return rs
}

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
