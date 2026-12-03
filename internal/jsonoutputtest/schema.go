// Package jsonoutputtest は、テストが JSON 出力を JSON Schema で検証するための、スキーマの読み込みと二つの読み方を提供する。
package jsonoutputtest

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
)

// Document は、path の JSON Schema の文書を、JSON の値として返す。
func Document(t testing.TB, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return doc
}

// Published は、path の公開する JSON Schema を、root を根にして読むスキーマを返す。root が nil なら、スキーマのトップレベルで読む。
func Published(t testing.TB, path string, root map[string]any) *jsonschema.Resolved {
	t.Helper()
	return resolve(t, withRoot(t, path, root))
}

// Strict は、Published を厳しい読み方にしたスキーマを返す。未知のフィールドと、開いた列挙の知らない値を拒否する。
// 未知のフィールドの拒否に additionalProperties: false を使わないのは、同じスキーマの properties しか見ず、allOf で並べた断片と if-then の先のフィールドも未知とみなすため。
func Strict(t testing.TB, path string, root map[string]any) *jsonschema.Resolved {
	t.Helper()
	return resolve(t, strict(withRoot(t, path, root)))
}

// withRoot は、公開するスキーマの $schema と $defs に、root の制約を根として足した文書を返す。root が nil なら、公開するスキーマの文書をそのまま返す。
func withRoot(t testing.TB, path string, root map[string]any) map[string]any {
	t.Helper()
	published := Document(t, path)
	if root == nil {
		return published
	}
	doc := maps.Clone(root)
	doc["$schema"] = published["$schema"]
	doc["$defs"] = published["$defs"]
	return doc
}

func resolve(t testing.TB, doc map[string]any) *jsonschema.Resolved {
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

// strict は、v の写しの、"type": "object" を持つすべてのスキーマに unevaluatedProperties: false を足し、すべての anyOf から true を除いた値を返す。
// 開いた列挙は既知の値と true を anyOf で並べるため、true を除くと既知の値に閉じる。v を書き換えないのは、呼び出し側の根を公開する読み方でも使えるようにするため。
func strict(v any) map[string]any {
	return strictValue(v).(map[string]any)
}

func strictValue(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v)+1)
		for k, child := range v {
			out[k] = strictValue(child)
		}
		if v["type"] == "object" {
			out["unevaluatedProperties"] = false
		}
		if branches, ok := out["anyOf"].([]any); ok {
			out["anyOf"] = slices.DeleteFunc(branches, func(b any) bool { return b == true })
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, child := range v {
			out[i] = strictValue(child)
		}
		return out
	}
	return v
}
