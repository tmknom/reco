package jsonresult

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/tmknom/reco/internal/jsonoutputtest"
)

// schemaPath は、公開する JSON Schema。テストは package のディレクトリで動くため、そこからの相対パスで読む。
const schemaPath = "../../../docs/spec/json-output.schema.json"

// TestSchema_EnumerationsMatchGo は、共通の枠の列挙のすべての値が、スキーマの既知の値と一致することを確かめる。
// 列挙かスキーマの片方だけに値を足したら失敗させる。
//
//trace:checks FR-014 QR-002
func TestSchema_EnumerationsMatchGo(t *testing.T) {
	data, err := json.Marshal(jsonoutputtest.Document(t, schemaPath))
	if err != nil {
		t.Fatal(err)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatalf("decode the schema: %v", err)
	}
	cases := []struct {
		definition string
		// open は、開いた列挙として、既知の値の enum を anyOf の先頭に持つか。
		open bool
		want []string
	}{
		{definition: "status", want: stringsOf(Statuses())},
		{definition: "error_code", want: stringsOf(ErrorCodes())},
		{definition: "cause", open: true, want: stringsOf(Causes())},
	}
	for _, tc := range cases {
		t.Run(tc.definition, func(t *testing.T) {
			definition := schema.Defs[tc.definition]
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

// stringsOf は、文字列の列挙の値 values を文字列にする。
func stringsOf[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = string(v)
	}
	return out
}
