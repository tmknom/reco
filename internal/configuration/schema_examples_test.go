package configuration

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"go.yaml.in/yaml/v3"
)

// このファイルのテストは、reco が受け付ける例を Schema が拒否しないことと、代表的な誤りを両方が拒否することを確かめる。
// 型と値の食い違いは例でしか見つからないため、キーごとと制約ごとに例を持たせ、例の不足をテストの失敗にする。

// TestConfigurationSchema_AcceptsExampleOfEveryKey は、Schema のすべてのプロパティに、reco と Schema の両方が受け付ける例があることを確かめる。
func TestConfigurationSchema_AcceptsExampleOfEveryKey(t *testing.T) {
	general := func(body string) string { return repositoryHead + "    general:\n" + body }
	squashMergeCommit := general("      squash_merge_commit:\n        title: PR_TITLE\n        message: PR_BODY\n")
	mergeCommit := general("      merge_commit:\n        title: PR_TITLE\n        message: PR_BODY\n")
	examples := map[string]string{
		"/properties/repositories":                                            minimal,
		repositoryPointer + "/properties/name":                                minimal,
		repositoryPointer + "/properties/general":                             minimal,
		generalPointer + "/properties/delete_branch_on_merge":                 general("      delete_branch_on_merge: true\n"),
		generalPointer + "/properties/allow_auto_merge":                       general("      allow_auto_merge: false\n"),
		generalPointer + "/properties/allow_squash_merge":                     general("      allow_squash_merge: true\n"),
		generalPointer + "/properties/allow_merge_commit":                     general("      allow_merge_commit: true\n"),
		generalPointer + "/properties/allow_rebase_merge":                     general("      allow_rebase_merge: true\n"),
		generalPointer + "/properties/allow_update_branch":                    general("      allow_update_branch: true\n"),
		generalPointer + "/properties/squash_merge_commit":                    squashMergeCommit,
		generalPointer + "/properties/squash_merge_commit/properties/title":   squashMergeCommit,
		generalPointer + "/properties/squash_merge_commit/properties/message": squashMergeCommit,
		generalPointer + "/properties/merge_commit":                           mergeCommit,
		generalPointer + "/properties/merge_commit/properties/title":          mergeCommit,
		generalPointer + "/properties/merge_commit/properties/message":        mergeCommit,
		generalPointer + "/properties/has_issues":                             general("      has_issues: true\n"),
		generalPointer + "/properties/has_projects":                           general("      has_projects: false\n"),
		generalPointer + "/properties/has_wiki":                               general("      has_wiki: false\n"),
		generalPointer + "/properties/web_commit_signoff_required":            general("      web_commit_signoff_required: true\n"),
		generalPointer + "/properties/description":                            general("      description: A tool to manage repository settings\n"),
		generalPointer + "/properties/homepage":                               general("      homepage: https://example.com\n"),
		generalPointer + "/properties/topics":                                 general("      topics: [go, cli]\n"),
		generalPointer + "/properties/is_template":                            general("      is_template: true\n"),
		generalPointer + "/properties/has_pull_requests":                      general("      has_pull_requests: true\n"),
		generalPointer + "/properties/pull_request_creation_policy":           general("      pull_request_creation_policy: collaborators_only\n"),
		generalPointer + "/properties/default_branch":                         general("      default_branch: main\n"),
	}
	doc := schemaDocument(t)
	schema := resolvedSchema(t, doc)
	nodes := schemaNodes(doc)
	constrainedProperty := func(pointer string) bool {
		_, ok := nodes[pointer]
		return ok && strings.HasSuffix(path.Dir(pointer), "/properties") && !slices.Contains(unconstrainedProperties, pointer)
	}
	for pointer := range nodes {
		if !constrainedProperty(pointer) {
			continue
		}
		t.Run("#"+pointer, func(t *testing.T) {
			src, ok := examples[pointer]
			if !ok {
				t.Fatalf("no example for the property; add a configuration file that reco accepts with this key")
			}
			if _, err := parse([]byte(src)); err != nil {
				t.Fatalf("parse() error = %v, want the example accepted", err)
			}
			if err := schema.Validate(schemaInstance(t, src)); err != nil {
				t.Errorf("the schema rejects an example that reco accepts: %v", err)
			}
		})
	}
	for _, pointer := range slices.Sorted(maps.Keys(examples)) {
		if !constrainedProperty(pointer) {
			t.Errorf("example for #%s, which is not a constrained property in the schema", pointer)
		}
	}
}

// constraintKeywords は、値を拒否するキーワードのうち、type、enum、additionalProperties のほかのもの。
// type と additionalProperties はキーごとの例と代表的な誤りが、enum は入力検証の値との比較が確かめる。
var constraintKeywords = []string{"required", "minItems", "maxItems", "uniqueItems", "minProperties", "minLength", "pattern"}

// schemaConstraint は、Schema の位置と、そこに書いた制約のキーワード。required は必須のキーごとに別の制約とし、key にそのキーを持つ。
// 入力検証は必須のキーをキーごとに決めるため、1 つのキーだけを必須でなくした食い違いを見つけられるようにする。
type schemaConstraint struct{ pointer, keyword, key string }

// constraintExample は、制約の境界で reco が受け付ける例と、reco も Schema も拒否する例。
// 拒否する例は、その制約だけを破る。制約を外した Schema が受け付けることで、例がその制約を確かめていると分かる。
type constraintExample struct {
	accepted []string
	rejected string
}

// TestConfigurationSchema_ConstraintsMatchValidation は、Schema の制約ごとに、reco が受け付ける境界の例を Schema が拒否せず、
// reco が拒否する例を Schema も拒否することを確かめる。
func TestConfigurationSchema_ConstraintsMatchValidation(t *testing.T) {
	general := func(body string) string { return repositoryHead + "    general:\n" + body }
	topics := func(n int) string {
		names := make([]string, n)
		for i := range names {
			names[i] = fmt.Sprintf("topic-%d", i+1)
		}
		return general("      topics: [" + strings.Join(names, ", ") + "]\n")
	}
	examples := map[schemaConstraint]constraintExample{
		{"", "required", "repositories"}:             {accepted: []string{minimal}, rejected: "{}\n"},
		{"/properties/repositories", "minItems", ""}: {accepted: []string{minimal}, rejected: "repositories: []\n"},
		{repositoryPointer, "required", "name"}: {
			accepted: []string{minimal},
			rejected: "repositories:\n  - general:\n      allow_auto_merge: true\n    actions: {}\n",
		},
		{repositoryPointer, "minProperties", ""}: {accepted: []string{minimal}, rejected: "repositories:\n  - name: owner/repo\n"},
		{repositoryPointer + "/properties/name", "pattern", ""}: {
			accepted: []string{"repositories:\n  - name: Owner-1/re.po_x\n    general:\n      allow_auto_merge: true\n"},
			rejected: "repositories:\n  - name: https://github.com/owner/repo\n    general:\n      allow_auto_merge: true\n",
		},
		{generalPointer, "minProperties", ""}: {accepted: []string{minimal}, rejected: repositoryHead + "    general: {}\n"},
		{generalPointer + "/properties/squash_merge_commit", "required", "title"}: {
			accepted: []string{general("      squash_merge_commit:\n        title: PR_TITLE\n        message: BLANK\n")},
			rejected: general("      squash_merge_commit:\n        message: BLANK\n"),
		},
		{generalPointer + "/properties/squash_merge_commit", "required", "message"}: {
			accepted: []string{general("      squash_merge_commit:\n        title: PR_TITLE\n        message: BLANK\n")},
			rejected: general("      squash_merge_commit:\n        title: PR_TITLE\n"),
		},
		{generalPointer + "/properties/merge_commit", "required", "title"}: {
			accepted: []string{general("      merge_commit:\n        title: MERGE_MESSAGE\n        message: PR_TITLE\n")},
			rejected: general("      merge_commit:\n        message: PR_TITLE\n"),
		},
		{generalPointer + "/properties/merge_commit", "required", "message"}: {
			accepted: []string{general("      merge_commit:\n        title: MERGE_MESSAGE\n        message: PR_TITLE\n")},
			rejected: general("      merge_commit:\n        title: PR_TITLE\n"),
		},
		{generalPointer + "/properties/description", "pattern", ""}: {
			// 空文字列、前後の空白、制御文字でない空白類 (U+00A0)、UTF-8 で 4 バイトの文字は受け付ける
			accepted: []string{
				general("      description: \"\"\n"),
				general("      description: \" padded \"\n"),
				general("      description: \"no\\u00a0break \\U0001F600\"\n"),
			},
			rejected: general("      description: \"a\\nb\"\n"),
		},
		{generalPointer + "/properties/topics", "maxItems", ""}:    {accepted: []string{topics(20)}, rejected: topics(21)},
		{generalPointer + "/properties/topics", "uniqueItems", ""}: {accepted: []string{general("      topics: [a, b]\n")}, rejected: general("      topics: [a, a]\n")},
		{generalPointer + "/properties/topics/items", "pattern", ""}: {
			// 50 文字、数字だけ、末尾のハイフン、続くハイフンは受け付ける
			accepted: []string{
				general("      topics: [" + strings.Repeat("a", 50) + "]\n"),
				general("      topics: [\"2026\", a-, a--b]\n"),
			},
			rejected: general("      topics: [Go]\n"),
		},
		{generalPointer + "/properties/default_branch", "minLength", ""}: {
			accepted: []string{general("      default_branch: feature/x\n")},
			rejected: general("      default_branch: \"\"\n"),
		},
	}
	schema := resolvedSchema(t, schemaDocument(t))
	nodes := schemaNodes(schemaDocument(t))
	for pointer, node := range nodes {
		for _, keyword := range constraintKeywords {
			value, ok := node[keyword]
			if !ok {
				continue
			}
			keys := []string{""}
			if keyword == "required" {
				keys = nil
				for _, key := range value.([]any) {
					keys = append(keys, fmt.Sprint(key))
				}
			}
			for _, key := range keys {
				constraint := schemaConstraint{pointer, keyword, key}
				t.Run(strings.TrimSpace("#"+pointer+" "+keyword+" "+key), func(t *testing.T) {
					example, ok := examples[constraint]
					if !ok {
						t.Fatalf("no example for the constraint; add a boundary example reco accepts and an example both reject")
					}
					for _, src := range example.accepted {
						if _, err := parse([]byte(src)); err != nil {
							t.Errorf("parse(%q) error = %v, want accepted", src, err)
						}
						if err := schema.Validate(schemaInstance(t, src)); err != nil {
							t.Errorf("the schema rejects %q, which reco accepts: %v", src, err)
						}
					}
					if _, err := parse([]byte(example.rejected)); err == nil {
						t.Errorf("parse(%q) accepted, want rejected", example.rejected)
					}
					if schema.Validate(schemaInstance(t, example.rejected)) == nil {
						t.Errorf("the schema accepts %q, want rejected", example.rejected)
					}
					loosened := schemaDocument(t)
					loosenedNode := schemaNodes(loosened)[pointer]
					if key == "" {
						delete(loosenedNode, keyword)
					} else {
						loosenedNode[keyword] = slices.DeleteFunc(loosenedNode[keyword].([]any), func(k any) bool { return k == key })
					}
					if err := resolvedSchema(t, loosened).Validate(schemaInstance(t, example.rejected)); err != nil {
						t.Errorf("the schema without the constraint still rejects %q, want the example to break only this constraint: %v", example.rejected, err)
					}
				})
			}
		}
	}
	for _, constraint := range slices.SortedFunc(maps.Keys(examples), func(a, b schemaConstraint) int {
		return strings.Compare(a.pointer+" "+a.keyword+" "+a.key, b.pointer+" "+b.keyword+" "+b.key)
	}) {
		value, ok := nodes[constraint.pointer][constraint.keyword]
		if ok && constraint.key != "" {
			required, _ := value.([]any)
			ok = slices.Contains(required, any(constraint.key))
		}
		if !ok {
			t.Errorf("example for %s at #%s, which the schema does not have", strings.TrimSpace(constraint.keyword+" "+constraint.key), constraint.pointer)
		}
	}
}

// TestConfigurationSchema_RejectsRepresentativeMistakes は、reco が拒否する代表的な誤りを、Schema も拒否することを確かめる。
// 入力はどれも、受け付ける minimal の allow_auto_merge の行だけを変える。
func TestConfigurationSchema_RejectsRepresentativeMistakes(t *testing.T) {
	cases := []struct {
		name string
		line string
	}{
		{name: "unknown key is rejected", line: "allow_auto_merg: true"},
		{name: "quoted boolean is rejected as a type mistake", line: `allow_auto_merge: "true"`},
		{name: "null is rejected", line: "allow_auto_merge: ~"},
		{name: "value outside the enumeration is rejected", line: "pull_request_creation_policy: everyone"},
	}
	schema := resolvedSchema(t, schemaDocument(t))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(minimal, "allow_auto_merge: true", tc.line, 1)
			if _, err := parse([]byte(src)); err == nil {
				t.Fatalf("parse(%q) accepted, want rejected", src)
			}
			if schema.Validate(schemaInstance(t, src)) == nil {
				t.Errorf("the schema accepts %q, want rejected", src)
			}
		})
	}
}

// configurationSection は、特性テストの場面のファイルにある設定ファイルの節。次の節の見出しか、ファイルの終わりまでが中身である。
var configurationSection = regexp.MustCompile(`(?ms)^-- reco\.yaml --\n(.*?)(?:^-- .+ --\n|\z)`)

// TestConfigurationSchema_AcceptsCharacterizationDeclarations は、特性テストの場面が宣言する設定ファイルを、reco と Schema の両方が受け付けることを確かめる。
func TestConfigurationSchema_AcceptsCharacterizationDeclarations(t *testing.T) {
	files, err := filepath.Glob("../../cmd/testdata/characterization/*.txt")
	if err != nil || len(files) == 0 {
		t.Fatalf("find the characterization scenarios: %v (found %d)", err, len(files))
	}
	schema := resolvedSchema(t, schemaDocument(t))
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("read %s: %v", file, err)
			}
			section := configurationSection.FindStringSubmatch(string(data))
			if section == nil {
				t.Fatal("the scenario has no reco.yaml section")
			}
			if _, err := parse([]byte(section[1])); err != nil {
				t.Fatalf("parse() error = %v, want the declaration accepted", err)
			}
			if err := schema.Validate(schemaInstance(t, section[1])); err != nil {
				t.Errorf("the schema rejects a declaration that reco accepts: %v", err)
			}
		})
	}
}

// resolvedSchema は、doc を検証に使えるスキーマにする。
func resolvedSchema(t *testing.T, doc map[string]any) *jsonschema.Resolved {
	t.Helper()
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("encode the schema: %v", err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("decode the schema: %v", err)
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		t.Fatalf("resolve the schema: %v", err)
	}
	return rs
}

// schemaInstance は、YAML の src を、Schema で検証する JSON の値にする。エディターが YAML を JSON の値として検証するのと同じ形にするため、JSON を経る。
func schemaInstance(t *testing.T, src string) any {
	t.Helper()
	var v any
	if err := yaml.Unmarshal([]byte(src), &v); err != nil {
		t.Fatalf("decode YAML %q: %v", src, err)
	}
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode YAML %q as JSON: %v", src, err)
	}
	var instance any
	if err := json.Unmarshal(data, &instance); err != nil {
		t.Fatalf("decode JSON of %q: %v", src, err)
	}
	return instance
}
