package changeplanjson

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplandisplay"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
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
				Desired: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled), Judgment: changeplan.MismatchJudgment(changeplan.NotApplicable(changeplan.NotApplicableDependabotAlertsDisabled)),
			},
			want: func(s changeplan.SettingPlan) map[string]any {
				return map[string]any{"state": "not_applicable", "reason": "dependabot_alerts_disabled", "message": changeplandisplay.NotApplicableReasonText(s, applicabilityOfPlan(s))}
			},
		},
		{
			name: "a planned change that is not comparable and not applicable has the reason and the message of the display",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
				Judgment: changeplan.NotComparableJudgment(changeplan.NotApplicable(changeplan.NotApplicableActionsDisabled)),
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

//trace:checks FR-007 FR-014 QR-002
func TestNotApplicableReasonWord(t *testing.T) {
	cases := []struct {
		reason changeplan.NotApplicableReason
		want   string
	}{
		{reason: changeplan.NotApplicableActionsDisabled, want: "actions_disabled"},
		{reason: changeplan.NotApplicablePublicRepository, want: "public_repository"},
		{reason: changeplan.NotApplicableExistenceUnknown, want: "existence_unknown"},
		{reason: changeplan.NotApplicableDependabotAlertsDisabled, want: "dependabot_alerts_disabled"},
		{reason: changeplan.NotApplicablePrivateRepository, want: "private_repository"},
		{reason: changeplan.NotApplicableSecretScanningDisabled, want: "secret_scanning_disabled"},
		{reason: changeplan.NotApplicableNoMergeMethodEnabled, want: "no_merge_method_enabled"},
		{reason: changeplan.NotApplicableUninterpretedParts, want: "uninterpreted_parts"},
		{reason: changeplan.NotApplicableAboveMaximumAllowed, want: "above_maximum_allowed"},
		{reason: changeplan.NotApplicableNoReviewers, want: "no_reviewers"},
		{reason: changeplan.NotApplicableMergeMethodDisabled, want: "merge_method_disabled"},
		{reason: changeplan.NotApplicableUnknownValue, want: "unknown_value"},
		{reason: changeplan.NotApplicableNotReturned, want: "not_returned"},
		{reason: changeplan.NotApplicableSecretScanningUnknown, want: "secret_scanning_unknown"},
		{reason: changeplan.NotApplicableSecretScanningNotReturned, want: "secret_scanning_not_returned"},
		{reason: changeplan.NotApplicableDefaultSetupNotConfigured, want: "default_setup_not_configured"},
		{reason: changeplan.NotApplicableDefaultSetupResumable, want: "default_setup_resumable"},
		{reason: changeplan.NotApplicableDeploymentEnvironmentsAbsent, want: "deployment_environments_absent"},
		{reason: changeplan.NotApplicableDeclaredBranchAbsent, want: "declared_branch_absent"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			if got := notApplicableReasonWord(tc.reason); got != tc.want {
				t.Errorf("notApplicableReasonWord(%d) = %q, want %q", tc.reason, got, tc.want)
			}
		})
	}
}

func TestNotApplicableReasonWord_UndefinedReasonPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("notApplicableReasonWord() did not panic")
		}
	}()
	notApplicableReasonWord(changeplan.NotApplicableReason(0))
}
