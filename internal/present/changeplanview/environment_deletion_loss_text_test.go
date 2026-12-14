package changeplanview

import (
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

func environmentDeletionPlan(t *testing.T, loss *changeplan.EnvironmentDeletionLoss, applicability changeplan.Applicability) changeplan.SettingPlan {
	t.Helper()
	return changeplan.SettingPlan{
		Unit:     setting.EnvironmentUnit(mustEnvironmentName(t, "legacy")),
		Observed: observation.Observed(setting.Present()), Desired: setting.Absent(),
		Judgment: changeplan.MismatchJudgment(applicability), EnvironmentDeletionLoss: loss,
	}
}

func TestEnvironmentDeletedValueLines(t *testing.T) {
	octocat := setting.Reviewer{Type: setting.ReviewerUser, ID: 583231}
	team := setting.Reviewer{Type: setting.ReviewerTeam, ID: 42}
	selected := setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{{Type: setting.DeploymentPatternBranch, Name: "main"}})
	cases := []struct {
		name  string
		value setting.EnvironmentDeletedValue
		want  string
	}{
		{
			name: "all five items in the decided order, with the patterns and the login of a reviewer",
			value: setting.EnvironmentDeletedValue{
				DeploymentBranchPolicy: selected,
				ReviewerSet:            setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{octocat, team}, Logins: map[setting.Reviewer]string{octocat: "octocat"}}),
				PreventSelfReview:      true, WaitTimer: 30, AdminBypass: true,
			},
			want: "    deployment_branch_policy: selected [branch \"main\"]\n    reviewers: [User 583231 (octocat), Team 42]\n    prevent_self_review: true\n    wait_timer: 30 minutes\n    can_admins_bypass: true\n",
		},
		{
			name: "an environment without protection rules still shows every item with its default value",
			value: setting.EnvironmentDeletedValue{
				DeploymentBranchPolicy: setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll),
			},
			want: "    deployment_branch_policy: all\n    reviewers: []\n    prevent_self_review: false\n    wait_timer: 0 minutes\n    can_admins_bypass: false\n",
		},
		{
			name: "protected branches mode and a protection rule without reviewers",
			value: setting.EnvironmentDeletedValue{
				DeploymentBranchPolicy: setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches),
				ReviewerSet:            setting.ReviewerSetOfRule(&setting.RequiredReviewers{}),
				AdminBypass:            true,
			},
			want: "    deployment_branch_policy: protected_branches\n    reviewers: [] (protection rule without reviewers)\n    prevent_self_review: false\n    wait_timer: 0 minutes\n    can_admins_bypass: true\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := environmentDeletionPlan(t, &changeplan.EnvironmentDeletionLoss{DeletedValue: tc.value}, changeplan.Applicable())
			if got := environmentDeletedValueLines(s); got != tc.want {
				t.Errorf("environmentDeletedValueLines() = %q, want %q", got, tc.want)
			}
		})
	}
	t.Run("a plan without the environment deletion loss returns nothing", func(t *testing.T) {
		if got := environmentDeletedValueLines(environmentDeletionPlan(t, nil, changeplan.Applicable())); got != "" {
			t.Errorf("environmentDeletedValueLines() = %q, want empty", got)
		}
	})
}

// Environment の削除の表示は、値の行、適用不能の行、解釈しなかったもの、副作用の順に並ぶ。
//
//trace:checks FR-005 FR-007 QR-002 INV-001
func TestPlannedChangeText_EnvironmentDeletion(t *testing.T) {
	deleted := setting.EnvironmentDeletedValue{
		DeploymentBranchPolicy: setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll),
		WaitTimer:              5,
	}
	const valueLines = "    deployment_branch_policy: all\n    reviewers: []\n    prevent_self_review: false\n    wait_timer: 5 minutes\n    can_admins_bypass: false\n"
	variables := []observation.Variable{{Name: "REGION", Value: "ap-northeast-1"}, {Name: "NOTE", Value: "a\nb"}}
	secrets := []observation.EnvironmentSecret{{Name: "DEPLOY_KEY"}, {Name: "TO\nKEN"}}
	variablesEffect := changeplan.SideEffect{Kind: settingdef.SideEffectEnvironmentVariablesDeleted}
	secretsEffect := changeplan.SideEffect{Kind: settingdef.SideEffectEnvironmentSecretsDeleted}
	parts := []observation.UninterpretedPart{{Kind: observation.UninterpretedProtectionRuleType, Name: "custom"}, {Kind: observation.UninterpretedProtectionRuleType, Name: "a\"b"}}

	t.Run("deletion shows the lost values then the side effects in order", func(t *testing.T) {
		s := environmentDeletionPlan(t, &changeplan.EnvironmentDeletionLoss{DeletedValue: deleted, Variables: variables, Secrets: secrets}, changeplan.Applicable())
		s.SideEffects = []changeplan.SideEffect{variablesEffect, secretsEffect}
		want := "  environments.legacy: present -> absent\n" + valueLines +
			"    Side effect: GitHub also deletes the environment variables \"REGION\": \"ap-northeast-1\", \"NOTE\": \"a\\nb\"\n" +
			"    Side effect: GitHub also deletes the environment secrets \"DEPLOY_KEY\", \"TO\\nKEN\" (reco cannot read their values)\n"
		if got := plannedChangeText(s); got != want {
			t.Errorf("plannedChangeText() = %q, want %q", got, want)
		}
	})
	t.Run("deletion notes the rulesets that keep requiring it in the given order before the side effects", func(t *testing.T) {
		s := environmentDeletionPlan(t, &changeplan.EnvironmentDeletionLoss{DeletedValue: deleted, Variables: variables[:1]}, changeplan.Applicable())
		s.SideEffects = []changeplan.SideEffect{variablesEffect}
		s.Notes = []changeplan.PlannedChangeNote{{
			Kind: settingdef.NoteEnvironmentStillRequiredByRulesets, ReferringUnits: []setting.Unit{rulesetUnit(t, "release"), rulesetUnit(t, "protect-main")},
		}}
		want := "  environments.legacy: present -> absent\n" + valueLines +
			"    Note: Declared rulesets keep this environment's name in required_deployment_environments after the deletion: [\"release\", \"protect-main\"]\n" +
			"    Side effect: GitHub also deletes the environment variables \"REGION\": \"ap-northeast-1\"\n"
		if got := plannedChangeText(s); got != want {
			t.Errorf("plannedChangeText() = %q, want %q", got, want)
		}
	})
	t.Run("deletion with only secrets shows only the secrets side effect", func(t *testing.T) {
		s := environmentDeletionPlan(t, &changeplan.EnvironmentDeletionLoss{DeletedValue: deleted, Secrets: secrets[:1]}, changeplan.Applicable())
		s.SideEffects = []changeplan.SideEffect{secretsEffect}
		want := "  environments.legacy: present -> absent\n" + valueLines +
			"    Side effect: GitHub also deletes the environment secrets \"DEPLOY_KEY\" (reco cannot read their values)\n"
		if got := plannedChangeText(s); got != want {
			t.Errorf("plannedChangeText() = %q, want %q", got, want)
		}
	})
	t.Run("deletion of an environment without variables and secrets shows no side effect", func(t *testing.T) {
		s := environmentDeletionPlan(t, &changeplan.EnvironmentDeletionLoss{DeletedValue: deleted}, changeplan.Applicable())
		want := "  environments.legacy: present -> absent\n" + valueLines
		if got := plannedChangeText(s); got != want {
			t.Errorf("plannedChangeText() = %q, want %q", got, want)
		}
	})
	t.Run("not applicable deletion shows no value lines, the reason, then the uninterpreted parts", func(t *testing.T) {
		s := environmentDeletionPlan(t, nil, changeplan.NotApplicableUnshowableDeletedValue(observation.UnverifiableUninterpretedParts, parts))
		want := "  environments.legacy: present -> absent\n" +
			"    Applicability: not applicable (the environment on GitHub has protection rules that reco does not interpret; to delete it, delete it in the repository settings on GitHub, then remove this environment from the configuration)\n" +
			"      protection rule type: \"custom\"\n      protection rule type: \"a\\\"b\"\n"
		if got := plannedChangeText(s); got != want {
			t.Errorf("plannedChangeText() = %q, want %q", got, want)
		}
	})
	t.Run("not applicable deletion for an unknown value shows the reason without parts", func(t *testing.T) {
		s := environmentDeletionPlan(t, nil, changeplan.NotApplicableUnshowableDeletedValue(observation.UnverifiableUnknownValue, nil))
		want := "  environments.legacy: present -> absent\n" +
			"    Applicability: not applicable (the environment on GitHub has a value that reco does not know; to delete it, delete it in the repository settings on GitHub, then remove this environment from the configuration)\n"
		if got := plannedChangeText(s); got != want {
			t.Errorf("plannedChangeText() = %q, want %q", got, want)
		}
	})
	t.Run("not applicable deletion for a value not returned shows the reason to remove the environment", func(t *testing.T) {
		s := environmentDeletionPlan(t, nil, changeplan.NotApplicableUnshowableDeletedValue(observation.UnverifiableNotReturned, nil))
		want := "  environments.legacy: present -> absent\n" +
			"    Applicability: not applicable (GitHub did not return a value of the environment; to delete it, delete it in the repository settings on GitHub, then remove this environment from the configuration)\n"
		if got := plannedChangeText(s); got != want {
			t.Errorf("plannedChangeText() = %q, want %q", got, want)
		}
	})
	t.Run("deletion of an environment whose name cannot be compared shows existence unknown and the reason", func(t *testing.T) {
		s := changeplan.SettingPlan{
			Unit:     setting.EnvironmentUnit(mustEnvironmentName(t, "legacy")),
			Observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown), Desired: setting.Absent(),
			Judgment: changeplan.NotComparableJudgment(unverifiableValue(observation.UnverifiableExistenceUnknown)),
		}
		want := "  environments.legacy: (existence unknown) -> absent\n" +
			"    Applicability: not applicable (an environment on GitHub has a name reco cannot compare, such as one with non-ASCII characters; if it exists, delete it in the repository settings on GitHub, then remove this environment from the configuration)\n"
		if got := plannedChangeText(s); got != want {
			t.Errorf("plannedChangeText() = %q, want %q", got, want)
		}
	})
}
