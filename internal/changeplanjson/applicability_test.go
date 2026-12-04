package changeplanjson

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplandisplay"
	"github.com/tmknom/reco/internal/github"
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
				Unit: setting.Unit{Key: setting.HasWiki}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
			},
			want: func(changeplan.SettingPlan) map[string]any { return map[string]any{"state": "applicable"} },
		},
		{
			name: "an applicable planned change that is not comparable has only the state",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.AllowedActions}, Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled),
				Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll), Result: changeplan.NotComparable, Applicability: changeplan.Applicable(),
			},
			want: func(changeplan.SettingPlan) map[string]any { return map[string]any{"state": "applicable"} },
		},
		{
			name: "a mismatch that is not applicable has the reason and the message of the display",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.DependabotSecurityUpdates}, Observed: github.Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled)),
				Desired: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled), Result: changeplan.Mismatch,
				Applicability: changeplan.NotApplicable(changeplan.NotApplicableDependabotAlertsDisabled),
			},
			want: func(s changeplan.SettingPlan) map[string]any {
				return map[string]any{"state": "not_applicable", "reason": "dependabot_alerts_disabled", "message": changeplandisplay.NotApplicableReasonText(s)}
			},
		},
		{
			name: "a planned change that is not comparable and not applicable has the reason and the message of the display",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.SHAPinningRequired}, Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled), Desired: setting.BoolValue(true),
				Result: changeplan.NotComparable, Applicability: changeplan.NotApplicable(changeplan.NotApplicableActionsDisabled),
			},
			want: func(s changeplan.SettingPlan) map[string]any {
				return map[string]any{"state": "not_applicable", "reason": "actions_disabled", "message": changeplandisplay.NotApplicableReasonText(s)}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jsonValue(t, applicabilityOf(tc.s))

			if want := tc.want(tc.s); !reflect.DeepEqual(got, any(want)) {
				t.Errorf("applicabilityOf() = %v, want %v", got, want)
			}
			if err := strictRepositoryPlan(t).Validate(repositoryPlanJSON(t, tc.s)); err != nil {
				t.Errorf("the repository plan does not conform to the schema: %v", err)
			}
		})
	}
}

// TestApplicabilityOf_UnjudgedPlannedChangePanics は、適用可能性の判断を欠く変更予定を、適用可能と書かずに止まることを確かめる。
// 判断を欠く変更予定は Change Planning の不変条件が破れたときにしか生じず、適用可能と書くと確かめていない変更を受け手に適用させる。
func TestApplicabilityOf_UnjudgedPlannedChangePanics(t *testing.T) {
	unjudged := changeplan.SettingPlan{
		Unit: setting.Unit{Key: setting.HasWiki}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false), Result: changeplan.Mismatch,
	}
	defer func() {
		if recover() == nil {
			t.Error("applicabilityOf() did not panic")
		}
	}()
	applicabilityOf(unjudged)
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
		{reason: changeplan.NotApplicableDefaultSetupNotConfigured, want: "default_setup_not_configured"},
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
