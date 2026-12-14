package changeplanview

import (
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestApplicabilityOf は、適用可能性を照合結果から導かず、計画の判断のとおりに出すことを確かめる。
// 適用不能だけが理由と、default の表示の Applicability: の行と同じ文を持つ。
//
//trace:checks FR-007 FR-014 QR-002
func TestApplicabilityOf(t *testing.T) {
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want func(s changeplan.SettingPlan) map[string]any
	}{
		{
			name: "an applicable mismatch has only the state",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.HasWiki), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: func(changeplan.SettingPlan) map[string]any { return map[string]any{"state": "applicable"} },
		},
		{
			name: "an applicable planned change that is not comparable has only the state",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)),
				Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll), Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
			},
			want: func(changeplan.SettingPlan) map[string]any { return map[string]any{"state": "applicable"} },
		},
		{
			name: "a mismatch that is not applicable has the reason and the message of the display",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), Observed: observation.Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled)),
				Desired: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled), Judgment: changeplan.MismatchJudgment(changeplan.NotApplicableUnsatisfiedPrerequisite(
					settingdef.RejectedWithout(setting.DependabotSecurityUpdates, setting.DependabotAlerts, settingdef.RequiresValue(setting.BoolValue(true)), http.StatusUnprocessableEntity),
				)),
			},
			want: func(s changeplan.SettingPlan) map[string]any {
				return map[string]any{
					"state": "not_applicable", "reason": "prerequisite_not_satisfied", "related_settings": []any{map[string]any{"key": "security.dependabot_alerts"}},
					"message": notApplicableReasonText(s, applicabilityOfPlan(s)),
				}
			},
		},
		{
			name: "a planned change that is not comparable and not applicable has the reason and the message of the display",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
				Judgment: changeplan.NotComparableJudgment(unresolvedConditionOf(setting.SHAPinningRequired)),
			},
			want: func(s changeplan.SettingPlan) map[string]any {
				return map[string]any{
					"state": "not_applicable", "reason": "not_used_by_upper_setting", "related_settings": []any{map[string]any{"key": "actions.permissions.enabled"}},
					"message": notApplicableReasonText(s, applicabilityOfPlan(s)),
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jsonValue(t, applicabilityOf(tc.s, applicabilityOfPlan(tc.s)))

			if want := tc.want(tc.s); !reflect.DeepEqual(got, any(want)) {
				t.Errorf("applicabilityOf() = %v, want %v", got, want)
			}
			if err := strictRepositoryPlan(t).Validate(repositoryPlanJSON(t, tc.s)); err != nil {
				t.Errorf("the repository plan does not conform to the schema: %v", err)
			}
		})
	}
}

// TestNotApplicableReason は、語を理由と設定によらない列挙だけから決め、理由が伴う事実の設定を関わる設定の識別で示すことを確かめる。
//
//trace:checks FR-007 FR-014 QR-002
func TestNotApplicableReason(t *testing.T) {
	enabled := setting.BoolValue(true)
	repositorySetting := func(key setting.Key) changeplan.SettingPlan {
		return changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(key)}
	}
	// unsatisfied は、dependent の更新が prerequisite の有効を前提とし、それが成り立たないことによる適用不能。
	unsatisfied := func(dependent, prerequisite setting.Key) changeplan.Applicability {
		return changeplan.NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(dependent, prerequisite, settingdef.RequiresValue(enabled), http.StatusUnprocessableEntity))
	}
	secretScanning := settingdef.UnchangedWithout(setting.RepositoryPushProtection, setting.SecretScanningEnabled, enabled).OnlyWhenDesired(enabled)
	mergeMethods := settingdef.CombinationConstraint{Members: []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge}}
	uninterpreted := []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}}
	preventSelfReview := changeplan.SettingPlan{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, mustEnvironmentName(t, "production"))}
	cases := []struct {
		name        string
		s           changeplan.SettingPlan
		a           changeplan.Applicability
		want        string
		wantRelated string
	}{
		{
			name: "actions disabled is not used by the upper setting", s: repositorySetting(setting.SHAPinningRequired), a: unresolvedConditionOf(setting.SHAPinningRequired),
			want: "not_used_by_upper_setting", wantRelated: `[{"key": "actions.permissions.enabled"}]`,
		},
		{name: "public repository", s: repositorySetting(setting.ActionsAccessLevel), a: unchangeableConditionOf(setting.ActionsAccessLevel), want: "public_repository"},
		{
			name: "uninterpreted parts", s: repositorySetting(setting.HasWiki), a: changeplan.NotApplicableUnverifiableValue(observation.UnverifiableUninterpretedParts, uninterpreted),
			want: "uninterpreted_parts",
		},
		{name: "not returned deleted value", s: repositorySetting(setting.HasWiki), a: changeplan.NotApplicableUnshowableDeletedValue(observation.UnverifiableNotReturned, nil), want: "not_returned"},
		{
			name: "dependabot alerts disabled is an unsatisfied prerequisite", s: repositorySetting(setting.DependabotSecurityUpdates),
			a: unsatisfied(setting.DependabotSecurityUpdates, setting.DependabotAlerts), want: "prerequisite_not_satisfied", wantRelated: `[{"key": "security.dependabot_alerts"}]`,
		},
		{
			name: "no reviewers is an unsatisfied prerequisite in the environment of the planned change", s: preventSelfReview,
			a:    changeplan.NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(setting.EnvironmentPreventSelfReview, setting.EnvironmentReviewerSet, settingdef.RequiresReviewers(), http.StatusUnprocessableEntity)),
			want: "prerequisite_not_satisfied", wantRelated: `[{"key": "environments.reviewers", "environment": "production"}]`,
		},
		{
			name: "an unknown prerequisite", s: repositorySetting(setting.RepositoryPushProtection),
			a:    changeplan.NotApplicableUnverifiablePrerequisite(secretScanning, observation.UnverifiableUnknownValue),
			want: "prerequisite_unknown_value", wantRelated: `[{"key": "security.secret_scanning"}]`,
		},
		{
			name: "a prerequisite not returned", s: repositorySetting(setting.RepositoryPushProtection),
			a:    changeplan.NotApplicableUnverifiablePrerequisite(secretScanning, observation.UnverifiableNotReturned),
			want: "prerequisite_not_returned", wantRelated: `[{"key": "security.secret_scanning"}]`,
		},
		{
			name: "no merge method enabled is a combination not accepted with every member", s: repositorySetting(setting.AllowRebaseMerge),
			a: changeplan.NotApplicableCombination(mergeMethods, []setting.Key{setting.AllowRebaseMerge}), want: "combination_not_accepted",
			wantRelated: `[{"key": "general.allow_squash_merge"}, {"key": "general.allow_merge_commit"}, {"key": "general.allow_rebase_merge"}]`,
		},
		{name: "above maximum allowed", s: repositorySetting(setting.HasWiki), a: changeplan.NotApplicableAboveMaximum(90), want: "above_maximum_allowed"},
		{
			name: "a resumable default setup is a resumable kept value", s: repositorySetting(setting.ActionsEnabled), a: resumableDefaultSetup(),
			want: "kept_value_resumable", wantRelated: `[{"key": "security.code_scanning_default_setup.state"}]`,
		},
		{
			name: "an absent environment is an absent referenced environment", s: changeplan.SettingPlan{Unit: rulesetUnit(t, "main")},
			a: changeplan.NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"production"}), want: "referenced_environment_absent",
		},
		{
			name: "an absent branch is an absent referenced branch", s: repositorySetting(setting.DefaultBranch),
			a: changeplan.NotApplicableAbsentReference(settingdef.ReferenceBranch, []string{"develop"}), want: "referenced_branch_absent",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, related := notApplicableReason(tc.s, tc.a)
			if got != tc.want {
				t.Errorf("notApplicableReason() = %q, want %q", got, tc.want)
			}
			if tc.wantRelated == "" {
				if related != nil {
					t.Errorf("related settings = %+v, want none", related)
				}
				return
			}
			if want := decodeJSON(t, tc.wantRelated); !reflect.DeepEqual(jsonValue(t, related), want) {
				t.Errorf("related settings = %v, want %v", jsonValue(t, related), want)
			}
		})
	}
}

// TestNotApplicableReason_EveryFactConformsToSchema は、設定の定義のどの事実による適用不能も、止まらずに語と関わる設定を出し、
// 適用可能性がスキーマに適合することを確かめる。事実を足しても、JSON の語と JSON Schema を直さずに済むことを保つため。
//
//trace:checks FR-007 FR-014 QR-002
func TestNotApplicableReason_EveryFactConformsToSchema(t *testing.T) {
	strict := jsonoutputtest.Strict(t, schemaPath, map[string]any{"$ref": "#/$defs/applicability"})
	definitions := settingdef.All()
	planOf := func(key setting.Key) changeplan.SettingPlan {
		if key.HasEnvironmentName() {
			return changeplan.SettingPlan{Unit: setting.EnvironmentSettingUnit(key, mustEnvironmentName(t, "production"))}
		}
		if key.HasRulesetName() {
			return changeplan.SettingPlan{Unit: rulesetUnit(t, "main")}
		}
		return changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(key)}
	}
	type fact struct {
		name string
		s    changeplan.SettingPlan
		a    changeplan.Applicability
	}
	var facts []fact
	for _, c := range definitions.UpperStateRetrievals {
		facts = append(facts, fact{fmt.Sprintf("retrieval of %s under %s", c.Lower(), c.Upper()), planOf(c.Lower()), changeplan.NotApplicableUnresolvedCondition(c)})
	}
	for _, c := range definitions.VisibilityRetrievals {
		facts = append(facts, fact{fmt.Sprintf("retrieval of %s in visibility", c.Setting), planOf(c.Setting), changeplan.NotApplicableUnchangeable(c)})
	}
	for _, e := range definitions.ValueSideEffects {
		if e.IsRestoredOnReturn() {
			facts = append(facts, fact{fmt.Sprintf("%s resumed by %s", e.Affected(), e.Cause()), planOf(e.Cause()), changeplan.NotApplicableResumedValue(e)})
		}
	}
	for _, p := range definitions.UpdatePrerequisites {
		name := fmt.Sprintf("%s requiring %s", p.Dependent(), p.Prerequisite())
		facts = append(facts, fact{name, planOf(p.Dependent()), changeplan.NotApplicableUnsatisfiedPrerequisite(p)})
		if p.Response() != settingdef.ResponseRejected {
			for _, reason := range []observation.UnverifiableReason{observation.UnverifiableUnknownValue, observation.UnverifiableNotReturned} {
				facts = append(facts, fact{fmt.Sprintf("%s unverifiable for %v", name, reason), planOf(p.Dependent()), changeplan.NotApplicableUnverifiablePrerequisite(p, reason)})
			}
		}
	}
	for _, c := range definitions.CombinationConstraints {
		facts = append(facts, fact{fmt.Sprintf("combination of %v", c.Members), planOf(c.Members[0]), changeplan.NotApplicableCombination(c, c.Members[1:])})
	}
	for _, r := range definitions.References {
		facts = append(facts, fact{fmt.Sprintf("reference of %s", r.Setting()), planOf(r.Setting()), changeplan.NotApplicableAbsentReference(r.Target(), []string{"x"})})
	}
	for _, f := range facts {
		t.Run(f.name, func(t *testing.T) {
			word, related := notApplicableReason(f.s, f.a)
			got := applicability{State: "not_applicable", Reason: word, RelatedSettings: related, Message: "m"}
			if err := strict.Validate(jsonValue(t, got)); err != nil {
				t.Errorf("the applicability does not conform to the schema: %v", err)
			}
		})
	}
}

// TestNotApplicableReason_WithoutWordPanics は、列挙の範囲外の値と、計画が更新の前提の理由にしない値を確かめられない理由を、ほかの語で黙って示さないことを確かめる。
func TestNotApplicableReason_WithoutWordPanics(t *testing.T) {
	cases := []struct {
		name string
		word func() string
	}{
		{name: "undefined reason", word: func() string {
			w, _ := notApplicableReason(changeplan.SettingPlan{}, changeplan.Applicability{})
			return w
		}},
		{name: "prerequisite unverifiable for uninterpreted parts, which the plan never makes the reason", word: func() string {
			return unverifiablePrerequisiteWord(observation.UnverifiableUninterpretedParts)
		}},
		{name: "prerequisite unverifiable for an undefined reason", word: func() string { return unverifiablePrerequisiteWord(0) }},
		{name: "reference to an undefined target", word: func() string { return referenceAbsentWord(0) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("word did not panic")
				}
			}()
			_ = tc.word()
		})
	}
}
