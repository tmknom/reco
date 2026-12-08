package observation

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 FR-005
func TestRulesetObservation_SettingObservation(t *testing.T) {
	parts := []UninterpretedPart{{Kind: UninterpretedRuleType, Name: "workflows"}}
	cases := []struct {
		name        string
		observation RulesetObservation
		want        SettingObservation[setting.Value]
	}{
		{
			name:        "an existing interpreted ruleset is observed as its value",
			observation: existingRulesetObservation(InterpretedRuleset(1, "protect", interpretedRulesetValue())),
			want:        Observed(setting.RulesetValue(interpretedRulesetValue())),
		},
		{
			name:        "an existing ruleset with uninterpreted parts is unavailable as uninterpreted parts",
			observation: existingRulesetObservation(UninterpretedRuleset(1, "protect", parts)),
			want:        Unavailable[setting.Value](UnverifiableUninterpretedParts),
		},
		{
			name:        "an absent ruleset is observed as absent",
			observation: absentRulesetObservation(),
			want:        Observed(setting.Absent()),
		},
		{
			name:        "a private repository is unavailable as private",
			observation: unavailableRulesetObservation(RepositoryVisibility(repository.VisibilityPrivate)),
			want:        Unavailable[setting.Value](RepositoryVisibility(repository.VisibilityPrivate)),
		},
		{
			name:        "an undetermined name is unavailable as existence unknown",
			observation: unavailableRulesetObservation(UnverifiableExistenceUnknown),
			want:        Unavailable[setting.Value](UnverifiableExistenceUnknown),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.observation.SettingObservation(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("SettingObservation() = %+v, want %+v", got, tc.want)
			}
		})
	}

	panics := []struct {
		name        string
		observation RulesetObservation
	}{
		{name: "the zero value panics", observation: RulesetObservation{}},
		{name: "an existing ruleset whose value was not read panics", observation: existingRulesetObservation(UnreadRuleset(1, "protect"))},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("SettingObservation() did not panic")
				}
			}()
			tc.observation.SettingObservation()
		})
	}
}

//trace:checks FR-004
func TestRulesetObservation_UninterpretedParts(t *testing.T) {
	parts := []UninterpretedPart{{Kind: UninterpretedTarget, Name: "push"}, {Kind: UninterpretedRuleType, Name: "workflows"}}
	cases := []struct {
		name        string
		observation RulesetObservation
		want        []UninterpretedPart
	}{
		{name: "an existing ruleset with uninterpreted parts has its parts", observation: existingRulesetObservation(UninterpretedRuleset(1, "protect", parts)), want: parts},
		{name: "an existing interpreted ruleset has none", observation: existingRulesetObservation(InterpretedRuleset(1, "protect", interpretedRulesetValue()))},
		{name: "an absent ruleset has none", observation: absentRulesetObservation()},
		{name: "an unavailable ruleset has none", observation: unavailableRulesetObservation(UnverifiableExistenceUnknown)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.observation.UninterpretedParts(); !slices.Equal(got, tc.want) || (got == nil) != (tc.want == nil) {
				t.Errorf("UninterpretedParts() = %+v, want %+v", got, tc.want)
			}
		})
	}

	t.Run("an existing ruleset whose value was not read panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("UninterpretedParts() did not panic")
			}
		}()
		existingRulesetObservation(UnreadRuleset(1, "protect")).UninterpretedParts()
	})
}

//trace:checks INV-004
func TestRulesetObservation_Existing(t *testing.T) {
	parts := []UninterpretedPart{{Kind: UninterpretedRuleType, Name: "workflows"}}
	interpreted := InterpretedRuleset(42, "protect", interpretedRulesetValue())
	uninterpreted := UninterpretedRuleset(43, "protect", parts)
	cases := []struct {
		name        string
		observation RulesetObservation
		want        Ruleset
		wantOK      bool
	}{
		{name: "an existing interpreted ruleset is returned with its ID and name", observation: existingRulesetObservation(interpreted), want: interpreted, wantOK: true},
		{name: "an existing ruleset with uninterpreted parts is returned", observation: existingRulesetObservation(uninterpreted), want: uninterpreted, wantOK: true},
		{name: "an absent ruleset is not returned", observation: absentRulesetObservation()},
		{name: "an unavailable ruleset is not returned", observation: unavailableRulesetObservation(RepositoryVisibility(repository.VisibilityPrivate))},
		{name: "the zero value is not returned", observation: RulesetObservation{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tc.observation.Existing()
			if ok != tc.wantOK || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Existing() = (%+v, %v), want (%+v, %v)", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
