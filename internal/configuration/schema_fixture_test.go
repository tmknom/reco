package configuration

import (
	"encoding/json"
	"os"
	"testing"
)

// configurationSchemaPath は、設定ファイルの JSON Schema。テストは package のディレクトリで動くため、そこからの相対パスで読む。
const configurationSchemaPath = "../../docs/spec/configuration.schema.json"

// repositoryHead は、repositories[] の要素の中身だけを書いた例を、設定ファイル全体にするために前に足す行。
const repositoryHead = "repositories:\n  - name: owner/repo\n"

// repositoryPointer と、それに続く定数は、Schema の中の repositories[] の要素と、その下の領域のマッピングの位置 (JSON Pointer)。
const (
	repositoryPointer = "/properties/repositories/items"
	generalPointer    = repositoryPointer + "/properties/general"
	actionsPointer    = repositoryPointer + "/properties/actions"
	securityPointer   = repositoryPointer + "/properties/security"
)

// conditionalKeywords は、値にスキーマを持ち、if のスキーマに値が従うかで、else のスキーマを当てるかを決めるキーワード。
var conditionalKeywords = []string{"if", "else"}

// unconstrainedProperties は、Schema をまだ書いていないため、名前だけを properties に置いて値を制約しないプロパティ。
var unconstrainedProperties = []string{
	repositoryPointer + "/properties/environments",
	repositoryPointer + "/properties/rulesets",
}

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

// schemaNodes は、doc の根と、properties、items、conditionalKeywords をたどって届くスキーマを、JSON Pointer ごとに返す。
// ほかのキーワードの下はたどらない。そうしたキーワードは、既知のキーワードの一覧にないためテストが失敗する。
func schemaNodes(doc map[string]any) map[string]map[string]any {
	nodes := map[string]map[string]any{}
	var walk func(pointer string, node map[string]any)
	walk = func(pointer string, node map[string]any) {
		nodes[pointer] = node
		if properties, ok := node["properties"].(map[string]any); ok {
			for key, child := range properties {
				if child, ok := child.(map[string]any); ok {
					walk(pointer+"/properties/"+key, child)
				}
			}
		}
		if items, ok := node["items"].(map[string]any); ok {
			walk(pointer+"/items", items)
		}
		for _, keyword := range conditionalKeywords {
			if subschema, ok := node[keyword].(map[string]any); ok {
				walk(pointer+"/"+keyword, subschema)
			}
		}
	}
	walk("", doc)
	return nodes
}
