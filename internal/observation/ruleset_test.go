package observation

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

func TestRuleset(t *testing.T) {
	value := setting.Ruleset{Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive, Rules: []setting.RulesetRule{setting.DeletionRule()}}
	parts := []UninterpretedPart{{Kind: UninterpretedRuleType, Name: "workflows"}}

	t.Run("interpreted ruleset has its value", func(t *testing.T) {
		r := InterpretedRuleset(1, "protect", value)
		got, ok := r.Value()
		if !ok || !reflect.DeepEqual(got, value) {
			t.Errorf("Value() = (%+v, %t), want (%+v, true)", got, ok, value)
		}
		if r.ID != 1 || r.Name != "protect" {
			t.Errorf("ID, Name = %d, %q, want 1, %q", r.ID, r.Name, "protect")
		}
	})
	t.Run("uninterpreted ruleset has no value and has its parts", func(t *testing.T) {
		r := UninterpretedRuleset(2, "tags", parts)
		if got, ok := r.Value(); ok {
			t.Errorf("Value() = (%+v, true), want false", got)
		}
		if got := r.UninterpretedParts(); !slices.Equal(got, parts) {
			t.Errorf("UninterpretedParts() = %+v, want %+v", got, parts)
		}
	})
	t.Run("uninterpreted parts of an interpreted ruleset panic", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("UninterpretedParts() did not panic")
			}
		}()
		InterpretedRuleset(1, "protect", value).UninterpretedParts()
	})
	t.Run("uninterpreted parts of the zero value panic", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("UninterpretedParts() did not panic")
			}
		}()
		Ruleset{}.UninterpretedParts()
	})
	t.Run("uninterpreted ruleset without parts panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("UninterpretedRuleset() did not panic")
			}
		}()
		UninterpretedRuleset(2, "tags", nil)
	})
	// 読んでいない Ruleset の値を、解釈しない部分を含む値と取り違えて偽で返さないことを確かめる
	t.Run("value of an unread ruleset panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("Value() did not panic")
			}
		}()
		_, _ = UnreadRuleset(3, "protect").Value()
	})
	t.Run("value of the zero value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("Value() did not panic")
			}
		}()
		_, _ = Ruleset{}.Value()
	})
}

// TestRulesets_Lookup は、Ruleset に固有の引き方を確かめる。名前の突き合わせの規則は TestLookupResource が確かめる。
//
//trace:checks FR-004 FR-005
func TestRulesets_Lookup(t *testing.T) {
	declared := mustRulesetName(t, "protect")
	interpreted := InterpretedRuleset(2, "Protect", interpretedRulesetValue())
	uninterpreted := UninterpretedRuleset(2, "PROTECT", []UninterpretedPart{{Kind: UninterpretedRuleType, Name: "workflows"}})
	observed := func(rulesets ...Ruleset) Rulesets {
		return Rulesets{Existing: Observed(rulesets)}
	}

	cases := []struct {
		name     string
		rulesets Rulesets
		want     RulesetObservation
	}{
		{
			name:     "a list unavailable for a private repository is unavailable for the same reason",
			rulesets: Rulesets{Existing: Unavailable[[]Ruleset](RepositoryVisibility(repository.VisibilityPrivate))},
			want:     unavailableRulesetObservation(RepositoryVisibility(repository.VisibilityPrivate)),
		},
		{
			name:     "the same name with different case exists as the observed ruleset",
			rulesets: observed(InterpretedRuleset(1, "other", interpretedRulesetValue()), interpreted),
			want:     existingRulesetObservation(interpreted),
		},
		{
			name:     "the same name with uninterpreted parts exists as the observed ruleset",
			rulesets: observed(uninterpreted),
			want:     existingRulesetObservation(uninterpreted),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.rulesets.Lookup(declared); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Lookup(%q) = %+v, want %+v", declared, got, tc.want)
			}
		})
	}
}
