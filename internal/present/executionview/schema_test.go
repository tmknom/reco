package executionview

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/tmknom/reco/internal/execution"
	"github.com/tmknom/reco/internal/jsonoutputtest"
)

// schemaPath は、公開する JSON Schema。テストは package のディレクトリで動くため、そこからの相対パスで読む。
const schemaPath = "../../../docs/spec/json-output.schema.json"

// TestSchema_EnumerationsMatchGo は、apply の列挙のすべての値の JSON の語が、スキーマの既知の値と一致することを確かめる。
// 列挙かスキーマの片方だけに値を足すか、二つの値を同じ語に写したら失敗させる。
//
//trace:checks FR-013 FR-014 QR-002
func TestSchema_EnumerationsMatchGo(t *testing.T) {
	defs := schemaDefinitions(t)
	cases := []struct {
		name   string
		schema *jsonschema.Schema
		want   []string
	}{
		{name: "approval.method", schema: defs["approval"].Properties["method"], want: wordsOf(approvalMethods, ApprovalMethodWord)},
		{name: "approval.result", schema: defs["approval"].Properties["result"], want: wordsOf(approvalResults, approvalResultWord)},
		{name: "approval.reason", schema: defs["approval"].Properties["reason"], want: wordsOf(notApprovedReasons, notApprovedReasonWord)},
		{
			name: "apply_repository.result", schema: defs["apply_repository"].Properties["result"],
			want: append(wordsOf(execution.RepositoryResults(), repositoryResultWord), resultNotDetermined),
		},
		{name: "logical_change.result", schema: defs["logical_change"].Properties["result"], want: wordsOf(execution.ChangeResults(), changeResultWord)},
		{name: "logical_change_reason", schema: defs["logical_change_reason"].AnyOf[0], want: wordsOf(execution.BlockingEventKinds(), blockingReasonWord)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := make([]string, 0, len(tc.schema.Enum))
			for _, v := range tc.schema.Enum {
				got = append(got, fmt.Sprint(v))
			}
			if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(tc.want))) {
				t.Errorf("enum of %s = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

func wordsOf[T any](values []T, word func(T) string) []string {
	words := make([]string, len(values))
	for i, v := range values {
		words[i] = word(v)
	}
	return words
}

func schemaDefinitions(t *testing.T) map[string]*jsonschema.Schema {
	t.Helper()
	data, err := json.Marshal(jsonoutputtest.Document(t, schemaPath))
	if err != nil {
		t.Fatal(err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("decode the schema: %v", err)
	}
	return s.Defs
}
