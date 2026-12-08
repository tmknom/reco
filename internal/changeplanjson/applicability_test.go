package changeplanjson

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplandisplay"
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
					settingdef.RejectedWithout(setting.DependabotSecurityUpdates, setting.DependabotAlerts, settingdef.RequiresValue(setting.BoolValue(true))),
				)),
			},
			want: func(s changeplan.SettingPlan) map[string]any {
				return map[string]any{"state": "not_applicable", "reason": "dependabot_alerts_disabled", "message": changeplandisplay.NotApplicableReasonText(s, applicabilityOfPlan(s))}
			},
		},
		{
			name: "a planned change that is not comparable and not applicable has the reason and the message of the display",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
				Judgment: changeplan.NotComparableJudgment(changeplan.NotApplicableUnresolvedCondition(shaPinningCondition())),
			},
			want: func(s changeplan.SettingPlan) map[string]any {
				return map[string]any{"state": "not_applicable", "reason": "actions_disabled", "message": changeplandisplay.NotApplicableReasonText(s, applicabilityOfPlan(s))}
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

// shaPinningCondition は、設定の定義の、sha_pinning_required を Actions の有効のあいだだけ観測できる取得条件を返す。
func shaPinningCondition() settingdef.RetrievalUnderUpperState {
	c, _ := settingdef.All().UpperStateRetrievalOf(setting.SHAPinningRequired)
	return c
}

//trace:checks FR-007 FR-014 QR-002
func TestNotApplicableReasonWord(t *testing.T) {
	enabled := setting.BoolValue(true)
	// unsatisfied は、dependent の更新が prerequisite の有効を前提とし、それが成り立たないことによる適用不能。語は前提の設定から決まる。
	unsatisfied := func(dependent, prerequisite setting.Key) changeplan.Applicability {
		return changeplan.NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(dependent, prerequisite, settingdef.RequiresValue(enabled)))
	}
	secretScanning := settingdef.UnchangedWithout(setting.RepositoryPushProtection, setting.SecretScanningEnabled, enabled).OnlyWhenDesired(enabled)
	mergeMethods := settingdef.CombinationConstraint{Members: []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge}}
	definitions := settingdef.All()
	unchangeable := func(key setting.Key) changeplan.Applicability {
		c, _ := definitions.VisibilityRetrievalOf(key)
		return changeplan.NotApplicableUnchangeable(c)
	}
	languagesCondition, _ := definitions.UpperStateRetrievalOf(setting.DefaultSetupLanguages)
	cases := []struct {
		in   changeplan.Applicability
		want string
	}{
		{in: changeplan.NotApplicableUnresolvedCondition(shaPinningCondition()), want: "actions_disabled"},
		{in: unchangeable(setting.ActionsAccessLevel), want: "public_repository"},
		{in: changeplan.NotApplicableUnverifiableValue(observation.UnverifiableExistenceUnknown, nil), want: "existence_unknown"},
		{in: unsatisfied(setting.DependabotSecurityUpdates, setting.DependabotAlerts), want: "dependabot_alerts_disabled"},
		{in: unchangeable(setting.SecretScanningEnabled), want: "private_repository"},
		{in: changeplan.NotApplicableUnsatisfiedPrerequisite(secretScanning), want: "secret_scanning_disabled"},
		{in: changeplan.NotApplicableCombination(mergeMethods, []setting.Key{setting.AllowRebaseMerge}), want: "no_merge_method_enabled"},
		{
			in:   changeplan.NotApplicableUnverifiableValue(observation.UnverifiableUninterpretedParts, []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}}),
			want: "uninterpreted_parts",
		},
		{
			in:   changeplan.NotApplicableUnshowableDeletedValue(observation.UnverifiableUninterpretedParts, []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}}),
			want: "uninterpreted_parts",
		},
		{in: changeplan.NotApplicableAboveMaximum(90), want: "above_maximum_allowed"},
		{
			in:   changeplan.NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(setting.EnvironmentPreventSelfReview, setting.EnvironmentReviewerSet, settingdef.RequiresReviewers())),
			want: "no_reviewers",
		},
		{in: unsatisfied(setting.SquashMergeCommit, setting.AllowSquashMerge), want: "merge_method_disabled"},
		{in: unsatisfied(setting.MergeCommit, setting.AllowMergeCommit), want: "merge_method_disabled"},
		{in: changeplan.NotApplicableUnverifiableValue(observation.UnverifiableUnknownValue, nil), want: "unknown_value"},
		{in: changeplan.NotApplicableUnshowableDeletedValue(observation.UnverifiableNotReturned, nil), want: "not_returned"},
		{in: changeplan.NotApplicableUnverifiablePrerequisite(secretScanning, observation.UnverifiableUnknownValue), want: "secret_scanning_unknown"},
		{in: changeplan.NotApplicableUnverifiablePrerequisite(secretScanning, observation.UnverifiableNotReturned), want: "secret_scanning_not_returned"},
		{in: changeplan.NotApplicableUnresolvedCondition(languagesCondition), want: "default_setup_not_configured"},
		{in: changeplan.NotApplicableResumedValue(definitions.ValueSideEffectsOn(setting.DefaultSetupState)[0]), want: "default_setup_resumable"},
		{in: changeplan.NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"production"}), want: "deployment_environments_absent"},
		{in: changeplan.NotApplicableAbsentReference(settingdef.ReferenceBranch, []string{"develop"}), want: "declared_branch_absent"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			if got := notApplicableReasonWord(tc.in); got != tc.want {
				t.Errorf("notApplicableReasonWord(%+v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestNotApplicableReasonWord_WithoutWordPanics は、語を持たない理由、前提、組み合わせ、参照先の種類を、ほかの語で黙って示さないことを確かめる。
// 前提の設定が取得条件の上位の設定でもある前提は、成り立たなければ取得条件の理由になるため、前提の理由の語を持たない。
func TestNotApplicableReasonWord_WithoutWordPanics(t *testing.T) {
	enabled := setting.BoolValue(true)
	actionsEnabled := settingdef.PrerequisiteChangedWithout(setting.SHAPinningRequired, setting.ActionsEnabled, enabled)
	secretScanning := settingdef.UnchangedWithout(setting.RepositoryPushProtection, setting.SecretScanningEnabled, enabled)
	cases := []struct {
		name string
		word func() string
	}{
		{name: "undefined reason", word: func() string { return notApplicableReasonWord(changeplan.Applicability{}) }},
		{name: "undefined reason without its accompaniment", word: func() string { _, _ = reasonWord(0); return "" }},
		{name: "unsatisfied prerequisite of actions enabled", word: func() string {
			return notApplicableReasonWord(changeplan.NotApplicableUnsatisfiedPrerequisite(actionsEnabled))
		}},
		{name: "prerequisite other than secret scanning unverifiable", word: func() string {
			return unverifiablePrerequisiteWord(actionsEnabled, observation.UnverifiableUnknownValue)
		}},
		{name: "secret scanning unverifiable for uninterpreted parts", word: func() string {
			return unverifiablePrerequisiteWord(secretScanning, observation.UnverifiableUninterpretedParts)
		}},
		{name: "combination constraint other than merge methods", word: func() string {
			return combinationNotAcceptedWord(settingdef.CombinationConstraint{Members: []setting.Key{setting.HasIssues, setting.HasProjects}})
		}},
		{name: "reference to an undefined target", word: func() string { return referenceAbsentWord(0) }},
		{name: "resumed value of a setting other than the default setup state", word: func() string {
			e := settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.ActionsEnabled, settingdef.RequiresValue(enabled), setting.HasIssues, setting.BoolValue(false)).RestoredOnReturn()
			return notApplicableReasonWord(changeplan.NotApplicableResumedValue(e))
		}},
		{name: "resumed default setup state by a setting other than actions enabled", word: func() string {
			e := settingdef.ValueChangedOutside(settingdef.SideEffectDefaultSetupTreatedAsNotConfigured, setting.HasIssues, settingdef.RequiresValue(enabled), setting.DefaultSetupState,
				setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)).RestoredOnReturn()
			return notApplicableReasonWord(changeplan.NotApplicableResumedValue(e))
		}},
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
