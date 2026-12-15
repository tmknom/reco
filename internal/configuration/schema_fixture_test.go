package configuration

import (
	"encoding/json"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// configurationSchemaPath は、設定ファイルの JSON Schema。テストは package のディレクトリで動くため、そこからの相対パスで読む。
const configurationSchemaPath = "../../docs/spec/configuration.schema.json"

// repositoryHead は、repositories[] の要素の中身だけを書いた例を、設定ファイル全体にするために前に足す行。
const repositoryHead = "repositories:\n  - name: owner/repo\n"

// repositoryPointer と、それに続く定数は、Schema の中の repositories[] の要素と、その下の領域のマッピングの位置 (JSON Pointer)。
const (
	repositoryPointer     = "/properties/repositories/items"
	generalPointer        = repositoryPointer + "/properties/general"
	actionsPointer        = repositoryPointer + "/properties/actions"
	environmentPointer    = repositoryPointer + "/properties/environments/items"
	securityPointer       = repositoryPointer + "/properties/security"
	rulesetPointer        = repositoryPointer + "/properties/rulesets/items"
	rulePointer           = rulesetPointer + "/properties/rules/items"
	ruleParametersPointer = rulePointer + "/properties/parameters"
)

// conditionalKeywords は、値にスキーマを持ち、if のスキーマに値が従うかで、then か else のスキーマを当てるかを決めるキーワード。
var conditionalKeywords = []string{"if", "then", "else"}

// unconstrainedProperties は、Schema をまだ書いていないため、名前だけを properties に置いて値を制約しないプロパティ。
var unconstrainedProperties = []string{}

// schemaDocument は、設定ファイルの JSON Schema の文書を、JSON の値として返す。
func schemaDocument(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(configurationSchemaPath)
	if err != nil {
		t.Fatalf("read %s: %v", configurationSchemaPath, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode %s: %v", configurationSchemaPath, err)
	}
	return doc
}

// schemaNodes は、doc の根と、subschemas をたどって届くスキーマを、JSON Pointer ごとに返す。
// 真偽値のスキーマ (false など) はキーワードを持たないため、節点にしない。
func schemaNodes(doc map[string]any) map[string]map[string]any {
	nodes := map[string]map[string]any{}
	var walk func(pointer string, node map[string]any)
	walk = func(pointer string, node map[string]any) {
		nodes[pointer] = node
		for suffix, subschema := range subschemas(node) {
			if subschema, ok := subschema.(map[string]any); ok {
				walk(pointer+suffix, subschema)
			}
		}
	}
	walk("", doc)
	return nodes
}

// subschemas は、node の properties、items、conditionalKeywords、allOf の要素にあるスキーマを、node からの相対の位置ごとに返す。
// 値は、キーワードを持つスキーマ (マッピング) か、真偽値のスキーマである。
// ほかのキーワードの下は返さない。そうしたキーワードは、既知のキーワードの一覧にないためテストが失敗する。
func subschemas(node map[string]any) map[string]any {
	found := map[string]any{}
	if properties, ok := node["properties"].(map[string]any); ok {
		for key, subschema := range properties {
			found["/properties/"+key] = subschema
		}
	}
	for _, keyword := range slices.Concat([]string{"items"}, conditionalKeywords) {
		if subschema, ok := node[keyword]; ok {
			found["/"+keyword] = subschema
		}
	}
	if branches, ok := node["allOf"].([]any); ok {
		for i, subschema := range branches {
			found["/allOf/"+strconv.Itoa(i)] = subschema
		}
	}
	return found
}

// ruleBranchPointer は、ルールの要素のスキーマの allOf のうち、ルール型 ruleType の parameters を決める枝の位置。
// 枝は setting.RulesetRuleTypes() の並びに置く。
func ruleBranchPointer(ruleType setting.RulesetRuleType) string {
	return rulePointer + "/allOf/" + strconv.Itoa(slices.Index(setting.RulesetRuleTypes(), ruleType))
}

// appliedInPlace は、pointer のスキーマが、位置を変えずに親と同じ値に重ねて当てるもの (conditionalKeywords の値と allOf の要素) かを返す。
// 重ねて当てるスキーマは、親の値の型とキーの集合を決めない。
func appliedInPlace(pointer string) bool {
	return slices.Contains(conditionalKeywords, path.Base(pointer)) || path.Base(path.Dir(pointer)) == "allOf"
}

// underCondition は、pointer のスキーマが if の下のプロパティかを返す。if の下のプロパティは、値が従うかを調べるだけで、値を拒否しない。
func underCondition(pointer string) bool {
	return strings.Contains(pointer, "/if/")
}
