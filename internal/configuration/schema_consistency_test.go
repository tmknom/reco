package configuration

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/tmknom/reco/internal/setting"
)

// このファイルのテストは、Schema の構造と、マッピングごとのキーの集合、列挙の値を入力検証と比べ、片方だけを直す変更を失敗させる。

// knownKeywords は、Schema が使ってよいキーワード。書かないキーワード ($id、エディター固有のもの) は設定ファイルのインターフェイス設計方針が定める。
// 綴りを誤ったキーワードは、メタスキーマも検証のライブラリも拒否せずに無視するため、一覧と比べて見つける。
// 値を拒否するキーワードは、確かめるテストごとの一覧から組み立て、どのテストも確かめないキーワードを足せないようにする。
var knownKeywords = slices.Concat(
	// 値を拒否しないキーワード。if と else は、下のスキーマのキーワードが値を拒否する
	[]string{"$schema", "title", "description", "properties", "items", "if", "else"},
	// キーごとの例と代表的な誤り (type、additionalProperties)、入力検証の値との比較 (enum) が確かめるキーワード
	[]string{"type", "additionalProperties", "enum"},
	constraintKeywords,
)

func TestConfigurationSchema_UsesDraft07AndKnownKeywords(t *testing.T) {
	doc := schemaDocument(t)
	if got, want := doc["$schema"], "http://json-schema.org/draft-07/schema#"; got != want {
		t.Errorf("$schema = %v, want %q", got, want)
	}
	for pointer, node := range schemaNodes(doc) {
		for keyword := range node {
			if !slices.Contains(knownKeywords, keyword) {
				t.Errorf("#%s uses the keyword %q, which is not a known keyword", pointer, keyword)
			}
		}
	}
}

func TestConfigurationSchema_ConformsToMetaSchema(t *testing.T) {
	meta := draft07MetaSchema(t)
	if err := meta.Validate(schemaDocument(t)); err != nil {
		t.Errorf("the configuration schema does not conform to the draft-07 meta-schema: %v", err)
	}

	// メタスキーマを読めていなければ、どの文書も適合してしまう
	var broken any
	if err := json.Unmarshal([]byte(`{"properties": {"a": {"type": "strng"}}}`), &broken); err != nil {
		t.Fatal(err)
	}
	if meta.Validate(broken) == nil {
		t.Error("a schema with an undefined type conforms to the meta-schema, want rejected")
	}
}

// TestConfigurationSchema_MappingsRejectUnknownKeys は、Schema のマッピングが、reco と同じく未知のキーを拒否することを確かめる。
func TestConfigurationSchema_MappingsRejectUnknownKeys(t *testing.T) {
	for pointer, node := range schemaNodes(schemaDocument(t)) {
		_, hasProperties := node["properties"].(map[string]any)
		isMapping := node["type"] == "object"
		switch {
		case isMapping && !hasProperties:
			t.Errorf("#%s is a mapping without properties", pointer)
		case isMapping && node["additionalProperties"] != false:
			t.Errorf("#%s is a mapping without additionalProperties: false", pointer)
		case !isMapping && hasProperties:
			t.Errorf("#%s has properties but is not of type object", pointer)
		}
	}
}

func TestConfigurationSchema_PropertiesAreDescribed(t *testing.T) {
	for pointer, node := range schemaNodes(schemaDocument(t)) {
		if !strings.HasSuffix(path.Dir(pointer), "/properties") {
			continue
		}
		if description, _ := node["description"].(string); strings.TrimSpace(description) == "" {
			t.Errorf("#%s has no description", pointer)
		}
	}
}

// keyProbes は、Schema のマッピングの位置ごとに、その位置に未知のキー undefined_key を置いた設定ファイル。
// 入力検証が未知のキーの誤りに挙げる受け付けるキーを、その位置のキーの集合として読む。
// 例の設定ファイルに現れたキーから集合を得ると、入力検証にキーを足して例を足し忘れたときに食い違いを見つけられないため。
var keyProbes = map[string]string{
	"":                "undefined_key: true\n",
	repositoryPointer: "repositories:\n  - undefined_key: true\n",
	generalPointer:    repositoryHead + "    general:\n      undefined_key: true\n",
	generalPointer + "/properties/squash_merge_commit": repositoryHead + "    general:\n      squash_merge_commit:\n        undefined_key: true\n",
	generalPointer + "/properties/merge_commit":        repositoryHead + "    general:\n      merge_commit:\n        undefined_key: true\n",
	actionsPointer: repositoryHead + "    actions:\n      undefined_key: true\n",
	actionsPointer + "/properties/permissions":                             repositoryHead + "    actions:\n      permissions:\n        undefined_key: true\n",
	actionsPointer + "/properties/permissions/properties/selected_actions": repositoryHead + "    actions:\n      permissions:\n        allowed_actions: selected\n        selected_actions:\n          undefined_key: true\n",
	actionsPointer + "/properties/workflow_permissions":                    repositoryHead + "    actions:\n      workflow_permissions:\n        undefined_key: true\n",
	actionsPointer + "/properties/access":                                  repositoryHead + "    actions:\n      access:\n        undefined_key: true\n",
	actionsPointer + "/properties/fork_pr_contributor_approval":            repositoryHead + "    actions:\n      fork_pr_contributor_approval:\n        undefined_key: true\n",
	actionsPointer + "/properties/fork_pr_workflows_private_repos":         repositoryHead + "    actions:\n      fork_pr_workflows_private_repos:\n        undefined_key: true\n",
	actionsPointer + "/properties/artifact_and_log_retention":              repositoryHead + "    actions:\n      artifact_and_log_retention:\n        undefined_key: true\n",
	actionsPointer + "/properties/oidc_subject":                            repositoryHead + "    actions:\n      oidc_subject:\n        undefined_key: true\n",
	actionsPointer + "/properties/variables/items":                         repositoryHead + "    actions:\n      variables:\n        - undefined_key: true\n",
	securityPointer: repositoryHead + "    security:\n      undefined_key: true\n",
	securityPointer + "/properties/code_scanning_default_setup": repositoryHead + "    security:\n      code_scanning_default_setup:\n        undefined_key: true\n",
}

func TestConfigurationSchema_KeysMatchValidation(t *testing.T) {
	nodes := schemaNodes(schemaDocument(t))
	for pointer, node := range nodes {
		properties, ok := node["properties"].(map[string]any)
		if !ok {
			continue
		}
		t.Run("#"+pointer, func(t *testing.T) {
			probe, ok := keyProbes[pointer]
			if !ok {
				t.Fatalf("no probe for the mapping; add a configuration file that puts undefined_key at this position")
			}
			_, err := parse([]byte(probe))
			want := slices.Sorted(slices.Values(acceptedKeys(t, err)))
			if got := slices.Sorted(maps.Keys(properties)); !slices.Equal(got, want) {
				t.Errorf("schema keys = %v, want the keys the validation accepts %v", got, want)
			}
		})
	}
	for pointer := range keyProbes {
		if _, ok := nodes[pointer]["properties"]; !ok {
			t.Errorf("probe for #%s, which is not a mapping in the schema", pointer)
		}
	}
}

func TestConfigurationSchema_UnconstrainedPropertiesAreListed(t *testing.T) {
	nodes := schemaNodes(schemaDocument(t))
	for pointer, node := range nodes {
		// if と else の下のスキーマは、その位置の値の型を決めない
		if _, typed := node["type"]; typed || slices.Contains(conditionalKeywords, path.Base(pointer)) {
			continue
		}
		switch {
		case !slices.Contains(unconstrainedProperties, pointer):
			t.Errorf("#%s has no type and is not listed as an unconstrained property", pointer)
		case len(node) != 1 || node["description"] == nil:
			t.Errorf("#%s is listed as an unconstrained property but has keywords other than description: %v", pointer, slices.Sorted(maps.Keys(node)))
		}
	}
	for _, pointer := range unconstrainedProperties {
		node, ok := nodes[pointer]
		if !ok {
			t.Errorf("unconstrained property #%s is not in the schema", pointer)
			continue
		}
		if _, typed := node["type"]; typed {
			t.Errorf("#%s is listed as an unconstrained property but has a type; remove it from the list", pointer)
		}
	}
}

func TestConfigurationSchema_EnumerationsMatchValidation(t *testing.T) {
	squashMergeCommit := generalPointer + "/properties/squash_merge_commit/properties/"
	mergeCommit := generalPointer + "/properties/merge_commit/properties/"
	defaultSetup := securityPointer + "/properties/code_scanning_default_setup/properties/"
	want := map[string][]string{
		squashMergeCommit + "title":                                           stringsOf(setting.SquashMergeCommitTitles()),
		squashMergeCommit + "message":                                         stringsOf(setting.SquashMergeCommitMessages()),
		mergeCommit + "title":                                                 stringsOf(setting.MergeCommitTitles()),
		mergeCommit + "message":                                               stringsOf(setting.MergeCommitMessages()),
		generalPointer + "/properties/pull_request_creation_policy":           stringsOf(setting.PullRequestCreationPolicies()),
		actionsPointer + "/properties/permissions/properties/allowed_actions": stringsOf(setting.AllowedActionsPolicies()),
		actionsPointer + "/properties/workflow_permissions/properties/default_workflow_permissions": stringsOf(setting.PermissionLevels()),
		actionsPointer + "/properties/access/properties/access_level":                               stringsOf(acceptedValues(setting.AccessLevels(), declarableAccessLevel)),
		actionsPointer + "/properties/fork_pr_contributor_approval/properties/approval_policy":      stringsOf(setting.ForkPullRequestApprovalPolicies()),
		// 存在しないことの宣言は declaredAbsence が文字列の absent との一致で読み、setting に一覧を持たない
		actionsPointer + "/properties/variables/items/properties/state": {"absent"},
		defaultSetup + "state":        stringsOf(setting.CodeScanningDefaultSetupStates()),
		defaultSetup + "query_suite":  stringsOf(setting.CodeScanningQuerySuites()),
		defaultSetup + "threat_model": stringsOf(setting.CodeScanningThreatModels()),
	}
	nodes := schemaNodes(schemaDocument(t))
	for pointer, node := range nodes {
		enum, ok := node["enum"].([]any)
		if !ok {
			continue
		}
		t.Run("#"+pointer, func(t *testing.T) {
			values, ok := want[pointer]
			if !ok {
				t.Fatalf("no accepted values for the enumeration; add the values the validation accepts at this position")
			}
			got := make([]string, len(enum))
			for i, v := range enum {
				got[i] = fmt.Sprint(v)
			}
			// 仕様が列挙の値の並びを定めないため、集合として比べる
			if got, values := slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(values)); !slices.Equal(got, values) {
				t.Errorf("schema enum = %v, want the values the validation accepts %v", got, values)
			}
		})
	}
	for pointer := range want {
		if _, ok := nodes[pointer]["enum"]; !ok {
			t.Errorf("accepted values for #%s, which is not an enumeration in the schema", pointer)
		}
	}
}

// acceptedKeys は、未知のキー undefined_key の誤りが挙げる、受け付けるキーを返す。
func acceptedKeys(t *testing.T, err error) []string {
	t.Helper()
	if err == nil {
		t.Fatal("parse() accepted undefined_key, want the unknown key error")
	}
	_, keys, ok := strings.Cut(err.Error(), `unknown key "undefined_key"; expected `)
	if !ok {
		t.Fatalf("parse() error = %q, want the unknown key error of undefined_key", err)
	}
	return strings.Split(keys, ", ")
}

// draft07MetaSchema は、draft-07 のメタスキーマを返す。ライブラリの Resolve はスキーマをメタスキーマで検証しないため、テストが自分で検証する。
// メタスキーマはネットワークから読まず、ライブラリのモジュールに同梱されたものを、go.mod が固定した版のディレクトリから読む。
func draft07MetaSchema(t *testing.T) *jsonschema.Resolved {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}", "github.com/google/jsonschema-go").Output()
	if err != nil {
		t.Fatalf("locate the jsonschema-go module: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "jsonschema", "meta-schemas", "draft7", "schema.json"))
	if err != nil {
		t.Fatalf("read the draft-07 meta-schema: %v", err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("decode the draft-07 meta-schema: %v", err)
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		t.Fatalf("resolve the draft-07 meta-schema: %v", err)
	}
	return rs
}

// stringsOf は、列挙の値を文字列にする。
func stringsOf[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}
