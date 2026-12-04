package changeplanjson

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/jsonoutputtest"
)

// TestSchema_EnumerationsMatchGo は、変更計画の列挙のすべての値の JSON の語が、スキーマの既知の値と一致することを確かめる。
// 列挙かスキーマの片方だけに値を足すか、二つの値を同じ語に写したら失敗させる。
//
//trace:checks FR-007 FR-014 QR-002
func TestSchema_EnumerationsMatchGo(t *testing.T) {
	defs := schemaDefinitions(t)
	cases := []struct {
		definition string
		// open は、開いた列挙として、既知の値の enum を anyOf の先頭に持つか。
		open bool
		want []string
	}{
		{definition: "not_applicable_reason", open: true, want: wordsOf(changeplan.NotApplicableReasons(), notApplicableReasonWord)},
		{definition: "known_side_effect_kind", want: wordsOf(changeplan.SideEffectKinds(), sideEffectKindWord)},
		{definition: "note_kind", open: true, want: wordsOf(changeplan.PlannedChangeNotes(), plannedChangeNoteWord)},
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

// TestSchema_SideEffectSettingsMatchGo は、副作用の種類ごとに、スキーマの枝が求める設定のキーが、その種類の及ぶ reco の観測する設定と一致することを確かめる。
// 観測しない設定に及ぶ種類と、一緒に消える変数と Secret の種類は、スキーマが設定を持たせない。
//
//trace:checks FR-007 FR-014 QR-002
func TestSchema_SideEffectSettingsMatchGo(t *testing.T) {
	branches := schemaDefinitions(t)["side_effect"].OneOf
	for _, kind := range changeplan.SideEffectKinds() {
		word := sideEffectKindWord(kind)
		t.Run(word, func(t *testing.T) {
			i := slices.IndexFunc(branches, func(branch *jsonschema.Schema) bool { return acceptsKind(branch, word) })
			if i < 0 {
				t.Fatalf("got no branch of side_effect for %s", word)
			}
			s := branches[i].Properties["setting"]
			key, observed := kind.ObservedSetting()
			if !observed {
				if s == nil || s.Not == nil {
					t.Errorf("the branch for %s allows a setting, want none", word)
				}
				return
			}
			if s == nil || s.Properties["key"] == nil || s.Properties["key"].Const == nil {
				t.Fatalf("the branch for %s has no setting key", word)
			}
			if got := fmt.Sprint(*s.Properties["key"].Const); got != string(key) {
				t.Errorf("setting key of the branch for %s = %q, want %q", word, got, key)
			}
		})
	}
}

// acceptsKind は、side_effect の枝 branch が、副作用の種類 word を名指しで受け入れるかを返す。知らない種類を受け入れる枝は名指ししないため含めない。
func acceptsKind(branch *jsonschema.Schema, word string) bool {
	kind := branch.Properties["kind"]
	if kind == nil {
		return false
	}
	if kind.Const != nil {
		return fmt.Sprint(*kind.Const) == word
	}
	return slices.ContainsFunc(kind.Enum, func(v any) bool { return fmt.Sprint(v) == word })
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
