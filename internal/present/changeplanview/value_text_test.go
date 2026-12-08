package changeplanview

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-007
func TestValueText(t *testing.T) {
	immutable := func(b bool) *bool { return &b }
	cases := []struct {
		name  string
		key   setting.Key
		value setting.Value
		want  string
	}{
		{name: "boolean", key: setting.AllowAutoMerge, value: setting.BoolValue(true), want: "true"},
		{name: "permission level", key: setting.DefaultWorkflowPermissions, value: setting.PermissionLevelValue(setting.PermissionRead), want: "read"},
		{name: "allowed actions policy", key: setting.AllowedActions, value: setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected), want: "selected"},
		{name: "access level", key: setting.ActionsAccessLevel, value: setting.AccessLevelValue(setting.AccessUser), want: "user"},
		{name: "fork pull request approval policy", key: setting.ForkPullRequestApproval, value: setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors), want: "all_external_contributors"},
		{name: "pull request creation policy", key: setting.PullRequestCreation, value: setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyCollaboratorsOnly), want: "collaborators_only"},
		{name: "retention days", key: setting.RetentionDays, value: setting.RetentionDaysValue(30), want: "30"},
		{name: "zero minutes of wait timer is plural", key: setting.EnvironmentWaitTimer, value: setting.WaitTimerValue(0), want: "0 minutes"},
		{name: "one minute of wait timer is singular", key: setting.EnvironmentWaitTimer, value: setting.WaitTimerValue(1), want: "1 minute"},
		{name: "minutes of wait timer", key: setting.EnvironmentWaitTimer, value: setting.WaitTimerValue(30), want: "30 minutes"},
		{name: "disabled security updates", key: setting.DependabotSecurityUpdates, value: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled), want: "false"},
		{name: "enabled security updates", key: setting.DependabotSecurityUpdates, value: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled), want: "true"},
		{name: "paused security updates", key: setting.DependabotSecurityUpdates, value: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesPaused), want: "true (paused by GitHub)"},
		{name: "variable value is quoted with its newline escaped", key: setting.RepositoryVariable, value: setting.VariableValue("a\nb"), want: `"a\nb"`},
		{name: "variable value absent is quoted unlike the absence", key: setting.EnvironmentVariable, value: setting.VariableValue("absent"), want: `"absent"`},
		{name: "absent variable", key: setting.RepositoryVariable, value: setting.Absent(), want: "absent"},
		{name: "unset description is an empty quoted string", key: setting.Description, value: setting.FreeFormValue(""), want: `""`},
		{name: "homepage escapes control and invisible characters", key: setting.Homepage, value: setting.FreeFormValue("a\nb\x00\u200b\u3000\"c"), want: `"a\nb\x00\u200b\u3000\"c"`},
		{name: "default branch is quoted", key: setting.DefaultBranch, value: setting.DefaultBranchValue("release/v1#2\n"), want: `"release/v1#2\n"`},
		{name: "absent environment", key: setting.EnvironmentResource, value: setting.Absent(), want: "absent"},
		{name: "present environment", key: setting.EnvironmentResource, value: setting.Present(), want: "present"},
		{name: "absent ruleset", key: setting.RulesetResource, value: setting.Absent(), want: "absent"},
		{name: "squash merge message", key: setting.SquashMergeCommit, value: setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}), want: "title: COMMIT_OR_PR_TITLE, message: COMMIT_MESSAGES"},
		{name: "merge commit message", key: setting.MergeCommit, value: setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}), want: "title: MERGE_MESSAGE, message: PR_TITLE"},
		{
			name: "selected actions keep the given pattern order", key: setting.SelectedActions,
			value: setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: false, PatternsAllowed: []string{"z/*", "a/*"}}),
			want:  `github_owned_allowed: true, verified_allowed: false, patterns_allowed: ["z/*", "a/*"]`,
		},
		{name: "default setup state", key: setting.DefaultSetupState, value: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured), want: "not-configured"},
		{name: "languages keep the given order", key: setting.DefaultSetupLanguages, value: setting.CodeScanningLanguagesValue([]string{"go", "actions"}), want: `["go", "actions"]`},
		{name: "topics keep the given order", key: setting.Topics, value: setting.TopicsValue([]string{"go", "cli"}), want: `["go", "cli"]`},
		{name: "query suite", key: setting.DefaultSetupQuerySuite, value: setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended), want: "extended"},
		{name: "threat model", key: setting.DefaultSetupThreatModel, value: setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal), want: "remote_and_local"},
		{
			name: "private fork pull request workflows", key: setting.PrivateForkPullRequestWorkflows,
			value: setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendWriteTokensToWorkflows: false, SendSecretsAndVariables: true, RequireApprovalForForkPullRequestWorkflows: false}),
			want:  "run_workflows_from_fork_pull_requests: true, send_write_tokens_to_workflows: false, send_secrets_and_variables: true, require_approval_for_fork_pr_workflows: false",
		},
		{name: "all deployment branches", key: setting.EnvironmentDeploymentBranchPolicy, value: setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll)), want: "all"},
		{name: "protected deployment branches", key: setting.EnvironmentDeploymentBranchPolicy, value: setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches)), want: "protected_branches"},
		{
			name: "selected deployment branches show the patterns", key: setting.EnvironmentDeploymentBranchPolicy,
			value: setting.DeploymentBranchPolicyValue(setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{{Type: setting.DeploymentPatternBranch, Name: "main"}, {Type: setting.DeploymentPatternTag, Name: "v*"}})),
			want:  `selected [branch "main", tag "v*"]`,
		},
		{name: "reviewers", key: setting.EnvironmentReviewerSet, value: setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})), want: "[User 1]"},
		{name: "default subject shows no claim keys", key: setting.OIDCSubject, value: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true, IncludeClaimKeys: []string{"repo"}}), want: "use_default: true"},
		{name: "customized subject without claim keys shows an empty sequence", key: setting.OIDCSubject, value: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: false}), want: "use_default: false, include_claim_keys: []"},
		{name: "claim keys keep their order and are quoted", key: setting.OIDCSubject, value: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: false, IncludeClaimKeys: []string{"repo", "a\nb"}}), want: `use_default: false, include_claim_keys: ["repo", "a\nb"]`},
		{name: "false immutable subject is shown", key: setting.OIDCSubject, value: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: immutable(false)}), want: "use_default: true, use_immutable_subject: false"},
		{name: "immutable subject follows claim keys", key: setting.OIDCSubject, value: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: false, IncludeClaimKeys: []string{"context"}, UseImmutableSubject: immutable(true)}), want: `use_default: false, include_claim_keys: ["context"], use_immutable_subject: true`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValueText(tc.key, tc.value); got != tc.want {
				t.Errorf("ValueText(%s) = %q, want %q", tc.key, got, tc.want)
			}
		})
	}
}

// TestValueText_Panics は、1行の表記を持たない値を、空や既定の表記で埋めずに止まることを確かめる。
func TestValueText_Panics(t *testing.T) {
	cases := []struct {
		name  string
		key   setting.Key
		value setting.Value
	}{
		{name: "existing ruleset", key: setting.RulesetResource, value: setting.RulesetValue(setting.Ruleset{Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive})},
		{name: "environment that is neither present nor absent", key: setting.EnvironmentResource, value: setting.BoolValue(true)},
		{name: "undefined key", key: setting.Key("general.unknown"), value: setting.BoolValue(true)},
	}
	for _, tc := range cases {
		t.Run(tc.name+" panics", func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("ValueText() did not panic")
				}
			}()
			_ = ValueText(tc.key, tc.value)
		})
	}
}

func TestItemValueText(t *testing.T) {
	if got := ItemValueText(setting.OIDCSubjectUseImmutableSubject, setting.BoolValue(true)); got != "true" {
		t.Errorf("ItemValueText() = %q, want %q", got, "true")
	}

	t.Run("undefined item panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("ItemValueText() did not panic")
			}
		}()
		_ = ItemValueText(setting.OptionalItem("unknown"), setting.BoolValue(true))
	})
}

//trace:checks FR-004
func TestDeploymentPatternsText(t *testing.T) {
	cases := []struct {
		name     string
		patterns []setting.DeploymentPattern
		want     string
	}{
		{name: "empty set is shown as brackets", patterns: nil, want: `[]`},
		{
			name:     "patterns keep the given order with their type",
			patterns: []setting.DeploymentPattern{{Type: setting.DeploymentPatternTag, Name: "v*"}, {Type: setting.DeploymentPatternBranch, Name: "main"}},
			want:     `[tag "v*", branch "main"]`,
		},
		{
			name:     "newline in a name is escaped instead of breaking the line",
			patterns: []setting.DeploymentPattern{{Type: setting.DeploymentPatternBranch, Name: "a\nb"}},
			want:     `[branch "a\nb"]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeploymentPatternsText(tc.patterns); got != tc.want {
				t.Errorf("DeploymentPatternsText() = %s, want %s", got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestQuotedStringsText(t *testing.T) {
	cases := []struct {
		name  string
		texts []string
		want  string
	}{
		{name: "empty set is shown as brackets", texts: nil, want: `[]`},
		{name: "texts keep the given order", texts: []string{"z/*", "a/*"}, want: `["z/*", "a/*"]`},
		{name: "double quote is escaped", texts: []string{`a"b`}, want: `["a\"b"]`},
		{name: "backslash is escaped", texts: []string{`a\b`}, want: `["a\\b"]`},
		{name: "newline is escaped instead of breaking the line", texts: []string{"a\nb"}, want: `["a\nb"]`},
		{name: "printable non-ASCII is kept", texts: []string{"日本"}, want: `["日本"]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := quotedStringsText(tc.texts); got != tc.want {
				t.Errorf("quotedStringsText() = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestReviewerSetText は、担当者を並びのまま示し、login は持つ担当者にだけ添え、担当者のいない保護ルールに注記を添えることを確かめる。
func TestReviewerSetText(t *testing.T) {
	user := setting.Reviewer{Type: setting.ReviewerUser, ID: 583231}
	team := setting.Reviewer{Type: setting.ReviewerTeam, ID: 42}
	withLogin := setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{user, team}, Logins: map[setting.Reviewer]string{user: "octocat"}})
	cases := []struct {
		name string
		set  setting.ReviewerSet
		want string
	}{
		{name: "reviewers keep the given order", set: setting.ReviewerSetOf([]setting.Reviewer{team, user}), want: "[Team 42, User 583231]"},
		{name: "no reviewer is empty brackets", set: setting.ReviewerSetOf(nil), want: "[]"},
		{name: "protection rule without reviewers is noted", set: setting.ReviewerSetOfRule(&setting.RequiredReviewers{}), want: "[] (protection rule without reviewers)"},
		{name: "login is added only to the reviewer who has one, and a rule with reviewers has no note", set: withLogin, want: "[User 583231 (octocat), Team 42]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reviewerSetText(tc.set); got != tc.want {
				t.Errorf("reviewerSetText() = %q, want %q", got, tc.want)
			}
		})
	}
}
