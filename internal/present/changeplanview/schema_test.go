package changeplanview

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestSchema_EnumerationsMatchGo は、変更計画の列挙のすべての値の JSON の語が、スキーマの既知の値と一致することを確かめる。
// 列挙かスキーマの片方だけに値を足すか、二つの値を同じ語に写したら失敗させる。適用不能の理由は、異なる判断が同じ語になるため、重ねずに比べる。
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
		{definition: "resume_certainty", want: wordsOf(changeplan.ResumeCertainties(), resumeCertaintyWord)},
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

// knownNotApplicableReasonWords は、適用不能の理由の語のすべてを返す。
// 語は理由と設定によらない列挙だけで決まるため、理由ごとに、伴う列挙のすべての値で一つずつ判断を作って導く。
// 伴う事実は語を変えないため、設定の定義から一つを借りる。異なる判断が同じ語になる (公開範囲の取得条件と観測不能の理由) ため重ねずに一つにする。
func knownNotApplicableReasonWords() []string {
	definitions := settingdef.All()
	prerequisite := definitions.UpdatePrerequisites[0]
	var applicabilities []changeplan.Applicability
	for _, reason := range changeplan.NotApplicableReasons() {
		switch reason {
		case changeplan.NotApplicableRetrievalConditionUnresolved:
			applicabilities = append(applicabilities, changeplan.NotApplicableUnresolvedCondition(definitions.UpperStateRetrievals[0]))
		case changeplan.NotApplicableUnchangeableCondition:
			for _, visibility := range []repository.Visibility{repository.VisibilityPublic, repository.VisibilityPrivate} {
				applicabilities = append(applicabilities, changeplan.NotApplicableUnchangeable(settingdef.RetrievalInVisibility{Setting: setting.HasWiki, UnavailableIn: visibility}))
			}
		case changeplan.NotApplicableUnverifiable, changeplan.NotApplicableDeletedValueUnshowable:
			for _, unverifiable := range observation.UnverifiableReasons() {
				var parts []observation.UninterpretedPart
				if unverifiable == observation.UnverifiableUninterpretedParts {
					parts = []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}}
				}
				applicabilities = append(applicabilities, changeplan.NotApplicableUnverifiableValue(unverifiable, parts))
			}
		case changeplan.NotApplicableResumedValueMayDiffer:
			applicabilities = append(applicabilities, changeplan.NotApplicableResumedValue(definitions.ValueSideEffectsOn(setting.DefaultSetupState)[0]))
		case changeplan.NotApplicablePrerequisiteUnsatisfied:
			applicabilities = append(applicabilities, changeplan.NotApplicableUnsatisfiedPrerequisite(prerequisite))
		case changeplan.NotApplicablePrerequisiteUnverifiable:
			for _, unverifiable := range []observation.UnverifiableReason{observation.UnverifiableUnknownValue, observation.UnverifiableNotReturned} {
				applicabilities = append(applicabilities, changeplan.NotApplicableUnverifiablePrerequisite(prerequisite, unverifiable))
			}
		case changeplan.NotApplicableCombinationNotAccepted:
			c := definitions.CombinationConstraints[0]
			applicabilities = append(applicabilities, changeplan.NotApplicableCombination(c, c.Members))
		case changeplan.NotApplicableOutOfRange:
			applicabilities = append(applicabilities, changeplan.NotApplicableAboveMaximum(90))
		case changeplan.NotApplicableReferenceAbsent:
			for _, target := range []settingdef.ReferenceTarget{settingdef.ReferenceBranch, settingdef.ReferenceEnvironment} {
				applicabilities = append(applicabilities, changeplan.NotApplicableAbsentReference(target, []string{"x"}))
			}
		}
	}
	s := changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(setting.HasWiki)}
	words := make([]string, 0, len(applicabilities))
	for _, a := range applicabilities {
		word, _ := notApplicableReason(s, a)
		words = append(words, word)
	}
	slices.Sort(words)
	return slices.Compact(words)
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
