package changeplanjson

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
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
		{definition: "not_applicable_reason", open: true, want: knownNotApplicableReasonWords()},
		{definition: "known_side_effect_kind", want: wordsOf(settingdef.SideEffectKinds(), sideEffectKindWord)},
		{definition: "note_kind", open: true, want: wordsOf(settingdef.PlannedChangeNoteKinds(), plannedChangeNoteWord)},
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
	for _, kind := range settingdef.SideEffectKinds() {
		word := sideEffectKindWord(kind)
		t.Run(word, func(t *testing.T) {
			i := slices.IndexFunc(branches, func(branch *jsonschema.Schema) bool { return acceptsKind(branch, word) })
			if i < 0 {
				t.Fatalf("got no branch of side_effect for %s", word)
			}
			s := branches[i].Properties["setting"]
			key, observed := kind.ObservedSetting(settingdef.All())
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

// knownNotApplicableReasonWords は、適用不能の理由の語のすべてを返す。理由だけで決まる語に、設定の定義の事実と値を確かめられない理由から導く語を足したもの。
// 導く語は、異なる事実が同じ語になり得る (二つのマージ方式の前提、同じ公開範囲の取得条件) ため重ねずに一つにする。
// 前提の設定が取得条件の上位の設定でもある更新の前提は、成り立たなければ取得条件の理由になるため、前提の理由の語を持たない。
// Actions 許可ポリシーを上位とする取得条件は、適用不能の理由の語を持たない。
func knownNotApplicableReasonWords() []string {
	var words []string
	for _, reason := range changeplan.NotApplicableReasons() {
		if word, ok := reasonWord(reason); ok {
			words = append(words, word)
		}
	}
	definitions := settingdef.All()
	var derived []string
	for _, c := range definitions.UpperStateRetrievals {
		if c.Upper() != setting.AllowedActions {
			derived = append(derived, notApplicableReasonWord(changeplan.NotApplicableUnresolvedCondition(c)))
		}
	}
	for _, c := range definitions.VisibilityRetrievals {
		derived = append(derived, notApplicableReasonWord(changeplan.NotApplicableUnchangeable(c)))
	}
	for _, reason := range observation.UnverifiableReasons() {
		var parts []observation.UninterpretedPart
		if reason == observation.UnverifiableUninterpretedParts {
			parts = []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}}
		}
		derived = append(derived, notApplicableReasonWord(changeplan.NotApplicableUnverifiableValue(reason, parts)))
	}
	for _, e := range definitions.ValueSideEffects {
		if e.IsRestoredOnReturn() {
			derived = append(derived, notApplicableReasonWord(changeplan.NotApplicableResumedValue(e)))
		}
	}
	for _, p := range definitions.UpdatePrerequisites {
		if len(definitions.UpperStateRetrievalsUnder(p.Prerequisite())) > 0 {
			continue
		}
		derived = append(derived, unsatisfiedPrerequisiteWord(p))
		if p.Response() != settingdef.ResponseRejected {
			derived = append(derived, unverifiablePrerequisiteWord(p, observation.UnverifiableUnknownValue), unverifiablePrerequisiteWord(p, observation.UnverifiableNotReturned))
		}
	}
	for _, c := range definitions.CombinationConstraints {
		derived = append(derived, combinationNotAcceptedWord(c))
	}
	for _, r := range definitions.References {
		derived = append(derived, referenceAbsentWord(r.Target()))
	}
	slices.Sort(derived)
	return append(words, slices.Compact(derived)...)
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
