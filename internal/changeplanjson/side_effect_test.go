package changeplanjson

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// TestSideEffectsOf は、副作用を計画の並びで、reco が観測する設定に及ぶ種類だけが設定の識別と計画時の観測結果を持つことを確かめる。
// Environment の削除では、消える Variable の名前と値、Secret の名前を観測の並びで持ち、Secret の更新日時を持たない。
//
//trace:checks FR-007 FR-014 QR-002
func TestSideEffectsOf(t *testing.T) {
	production := mustEnvironmentName(t, "prod.eu")
	enabled := github.Observed(setting.BoolValue(true))
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "a planned change without side effects has none",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.HasWiki}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
			},
			want: `[]`,
		},
		{
			name: "discarded selected actions have the setting and its observed value",
			s: changeplan.SettingPlan{
				Unit:     setting.Unit{Key: setting.AllowedActions},
				Observed: github.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)), Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
				SideEffects: []changeplan.SideEffect{{
					Kind:     changeplan.SideEffectSelectedActionsDiscarded,
					Observed: github.Observed(setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"octo/*"}})),
				}},
			},
			want: `[{"kind": "selected_actions_discarded", "setting": {"key": "actions.permissions.selected_actions"},
				"current": {"value": {"github_owned_allowed": true, "verified_allowed": false, "patterns_allowed": ["octo/*"]}}}]`,
		},
		{
			name: "discarded prevent_self_review is the setting of the same environment",
			s: changeplan.SettingPlan{
				Unit:     setting.Unit{Key: setting.EnvironmentReviewerSet, Environment: production},
				Observed: github.Observed(setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}}))),
				Desired:  setting.ReviewerSetValue(setting.ReviewerSetOf(nil)), Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
				SideEffects: []changeplan.SideEffect{{Kind: changeplan.SideEffectPreventSelfReviewDiscarded, Observed: enabled}},
			},
			want: `[{"kind": "prevent_self_review_discarded", "setting": {"key": "environments.prevent_self_review", "environment": "prod.eu"}, "current": {"value": true}}]`,
		},
		{
			name: "disabling dependabot alerts has the side effects in the order of the plan",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.DependabotAlerts}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
				SideEffects: []changeplan.SideEffect{
					{Kind: changeplan.SideEffectDependencyGraphDisabled},
					{Kind: changeplan.SideEffectDependabotSecurityUpdatesDisabled, Observed: github.Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled))},
				},
			},
			want: `[{"kind": "dependency_graph_disabled"}, {"kind": "dependabot_security_updates_disabled", "setting": {"key": "security.dependabot_security_updates"}, "current": {"value": true}}]`,
		},
		{
			name: "disabled push protection with an unknown value has the reason",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.SecretScanningEnabled}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
				SideEffects: []changeplan.SideEffect{{Kind: changeplan.SideEffectPushProtectionDisabled, Observed: github.Unavailable[setting.Value](github.UnavailableUnknownValue)}},
			},
			want: `[{"kind": "push_protection_disabled", "setting": {"key": "security.secret_scanning_push_protection"}, "current": {"unavailable_reason": "unknown_value"}}]`,
		},
		{
			name: "deleting an environment deletes its variables and secrets in the observed order",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Observed: github.Observed(setting.Present()), Desired: setting.Absent(),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
				EnvironmentDeletionLoss: &changeplan.EnvironmentDeletionLoss{
					DeletedValue: setting.EnvironmentDeletedValue{DeploymentBranchPolicy: setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicyAll}, ReviewerSet: setting.ReviewerSetOf(nil)},
					// 名前の順でない並びにし、並べ替えを検出する
					Variables: []github.Variable{{Name: "ZONE", Value: "a"}, {Name: "REGION", Value: ""}},
					Secrets:   []github.EnvironmentSecret{{Name: "TOKEN", UpdatedAt: "2026-01-02T00:00:00Z"}, {Name: "DEPLOY_KEY", UpdatedAt: "2026-01-01T00:00:00Z"}},
				},
				SideEffects: []changeplan.SideEffect{{Kind: changeplan.SideEffectEnvironmentVariablesDeleted}, {Kind: changeplan.SideEffectEnvironmentSecretsDeleted}},
			},
			want: `[
				{"kind": "environment_variables_deleted", "variables": [{"variable": "ZONE", "value": "a"}, {"variable": "REGION", "value": ""}]},
				{"kind": "environment_secrets_deleted", "secrets": [{"secret": "TOKEN"}, {"secret": "DEPLOY_KEY"}]}
			]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jsonValue(t, sideEffectsOf(tc.s))

			if want := decodeJSON(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("sideEffectsOf() = %v, want %v", got, want)
			}
			if err := strictRepositoryPlan(t).Validate(repositoryPlanJSON(t, tc.s)); err != nil {
				t.Errorf("the repository plan does not conform to the schema: %v", err)
			}
		})
	}
}

//trace:checks FR-007 FR-014 QR-002
func TestSideEffectKindWord(t *testing.T) {
	cases := []struct {
		kind changeplan.SideEffectKind
		want string
	}{
		{kind: changeplan.SideEffectSelectedActionsDiscarded, want: "selected_actions_discarded"},
		{kind: changeplan.SideEffectDependencyGraphEnabled, want: "dependency_graph_enabled"},
		{kind: changeplan.SideEffectDependencyGraphDisabled, want: "dependency_graph_disabled"},
		{kind: changeplan.SideEffectDependabotSecurityUpdatesDisabled, want: "dependabot_security_updates_disabled"},
		{kind: changeplan.SideEffectPushProtectionDisabled, want: "push_protection_disabled"},
		{kind: changeplan.SideEffectPreventSelfReviewDiscarded, want: "prevent_self_review_discarded"},
		{kind: changeplan.SideEffectEnvironmentVariablesDeleted, want: "environment_variables_deleted"},
		{kind: changeplan.SideEffectEnvironmentSecretsDeleted, want: "environment_secrets_deleted"},
		{kind: changeplan.SideEffectDefaultSetupLanguagesDiscarded, want: "default_setup_languages_discarded"},
		{kind: changeplan.SideEffectDefaultSetupQuerySuiteDiscarded, want: "default_setup_query_suite_discarded"},
		{kind: changeplan.SideEffectDefaultSetupThreatModelDiscarded, want: "default_setup_threat_model_discarded"},
		{kind: changeplan.SideEffectDefaultSetupTreatedAsNotConfigured, want: "default_setup_treated_as_not_configured"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			if got := sideEffectKindWord(tc.kind); got != tc.want {
				t.Errorf("sideEffectKindWord(%d) = %q, want %q", tc.kind, got, tc.want)
			}
		})
	}
}

func TestSideEffectKindWord_UndefinedKindPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("sideEffectKindWord() did not panic")
		}
	}()
	sideEffectKindWord(changeplan.SideEffectKind(0))
}
