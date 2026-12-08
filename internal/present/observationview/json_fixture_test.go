package observationview

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// valueSample は、一つのキーの値と、YAML 設定仕様の設定宣言の形から導いた JSON の表現。
type valueSample struct {
	name      string
	key       setting.Key
	value     setting.Value
	existence Existence
	// json は値の JSON。空なら値を持たない。
	json string
}

// valueSamples は、キーごとの値の標本を返す。どのキーも一つ以上の標本を持つ。
func valueSamples() []valueSample {
	immutable := true
	mutable := false
	return []valueSample{
		{name: "delete_branch_on_merge", key: setting.DeleteBranchOnMerge, value: setting.BoolValue(true), json: `true`},
		{name: "allow_auto_merge", key: setting.AllowAutoMerge, value: setting.BoolValue(false), json: `false`},
		{name: "allow_squash_merge", key: setting.AllowSquashMerge, value: setting.BoolValue(true), json: `true`},
		{name: "allow_merge_commit", key: setting.AllowMergeCommit, value: setting.BoolValue(false), json: `false`},
		{name: "allow_rebase_merge", key: setting.AllowRebaseMerge, value: setting.BoolValue(true), json: `true`},
		{name: "allow_update_branch", key: setting.AllowUpdateBranch, value: setting.BoolValue(false), json: `false`},
		{
			name: "squash_merge_commit", key: setting.SquashMergeCommit,
			value: setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}),
			json:  `{"title": "PR_TITLE", "message": "PR_BODY"}`,
		},
		{
			name: "merge_commit", key: setting.MergeCommit,
			value: setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
			json:  `{"title": "MERGE_MESSAGE", "message": "PR_TITLE"}`,
		},
		{name: "has_issues", key: setting.HasIssues, value: setting.BoolValue(true), json: `true`},
		{name: "has_projects", key: setting.HasProjects, value: setting.BoolValue(false), json: `false`},
		{name: "has_wiki", key: setting.HasWiki, value: setting.BoolValue(true), json: `true`},
		{name: "web_commit_signoff_required", key: setting.WebCommitSignoffRequired, value: setting.BoolValue(false), json: `false`},
		{name: "description", key: setting.Description, value: setting.FreeFormValue("Repository Configurator"), json: `"Repository Configurator"`},
		{name: "homepage", key: setting.Homepage, value: setting.FreeFormValue("https://example.com"), json: `"https://example.com"`},
		{name: "topics", key: setting.Topics, value: setting.TopicsValue([]string{"cli", "go"}), json: `["cli", "go"]`},
		{name: "no topics", key: setting.Topics, value: setting.TopicsValue(nil), json: `[]`},
		{name: "is_template", key: setting.IsTemplate, value: setting.BoolValue(true), json: `true`},
		{name: "has_pull_requests", key: setting.HasPullRequests, value: setting.BoolValue(false), json: `false`},
		{
			name: "pull_request_creation_policy", key: setting.PullRequestCreation,
			value: setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyCollaboratorsOnly), json: `"collaborators_only"`,
		},
		{name: "default_branch", key: setting.DefaultBranch, value: setting.DefaultBranchValue("main"), json: `"main"`},
		{name: "actions enabled", key: setting.ActionsEnabled, value: setting.BoolValue(true), json: `true`},
		{name: "allowed_actions", key: setting.AllowedActions, value: setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly), json: `"local_only"`},
		{
			name: "selected_actions", key: setting.SelectedActions,
			value: setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"actions/checkout@v7"}}),
			json:  `{"github_owned_allowed": true, "verified_allowed": false, "patterns_allowed": ["actions/checkout@v7"]}`,
		},
		{
			name: "selected_actions without patterns", key: setting.SelectedActions,
			value: setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{VerifiedAllowed: true}),
			json:  `{"github_owned_allowed": false, "verified_allowed": true, "patterns_allowed": []}`,
		},
		{name: "sha_pinning_required", key: setting.SHAPinningRequired, value: setting.BoolValue(true), json: `true`},
		{name: "default_workflow_permissions", key: setting.DefaultWorkflowPermissions, value: setting.PermissionLevelValue(setting.PermissionRead), json: `"read"`},
		{name: "can_approve_pull_request_reviews", key: setting.CanApprovePullRequestReviews, value: setting.BoolValue(false), json: `false`},
		{name: "access_level", key: setting.ActionsAccessLevel, value: setting.AccessLevelValue(setting.AccessUser), json: `"user"`},
		{
			name: "approval_policy", key: setting.ForkPullRequestApproval,
			value: setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalFirstTimeContributors), json: `"first_time_contributors"`,
		},
		{
			name: "fork_pr_workflows_private_repos", key: setting.PrivateForkPullRequestWorkflows,
			value: setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{
				RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true,
			}),
			json: `{"run_workflows_from_fork_pull_requests": true, "send_write_tokens_to_workflows": false, "send_secrets_and_variables": true, "require_approval_for_fork_pr_workflows": false}`,
		},
		{
			name: "fork_pr_workflows_private_repos with the other items", key: setting.PrivateForkPullRequestWorkflows,
			value: setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{
				SendWriteTokensToWorkflows: true, RequireApprovalForForkPullRequestWorkflows: true,
			}),
			json: `{"run_workflows_from_fork_pull_requests": false, "send_write_tokens_to_workflows": true, "send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": true}`,
		},
		{name: "retention days", key: setting.RetentionDays, value: setting.RetentionDaysValue(30), json: `30`},
		{
			name: "oidc_subject using the default", key: setting.OIDCSubject,
			value: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: &immutable}),
			json:  `{"use_default": true, "use_immutable_subject": true}`,
		},
		{
			// GitHub は use_default が真のとき key を保存しないため、値が key を持っても宣言の形と同じく示さない
			name: "oidc_subject using the default with claim keys", key: setting.OIDCSubject,
			value: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true, IncludeClaimKeys: []string{"repo"}, UseImmutableSubject: &immutable}),
			json:  `{"use_default": true, "use_immutable_subject": true}`,
		},
		{
			name: "oidc_subject with claim keys and use_immutable_subject omitted", key: setting.OIDCSubject,
			value: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}}),
			json:  `{"use_default": false, "include_claim_keys": ["repo", "context"]}`,
		},
		{
			name: "oidc_subject without claim keys", key: setting.OIDCSubject,
			value: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseImmutableSubject: &mutable}),
			json:  `{"use_default": false, "include_claim_keys": [], "use_immutable_subject": false}`,
		},
		{name: "repository variable", key: setting.RepositoryVariable, value: setting.VariableValue("1.27"), existence: ExistencePresent, json: `"1.27"`},
		{name: "repository variable with an empty value", key: setting.RepositoryVariable, value: setting.VariableValue(""), existence: ExistencePresent, json: `""`},
		{name: "absent repository variable", key: setting.RepositoryVariable, value: setting.Absent(), existence: ExistenceAbsent},
		{name: "dependabot_alerts", key: setting.DependabotAlerts, value: setting.BoolValue(true), json: `true`},
		{
			name: "enabled dependabot_security_updates", key: setting.DependabotSecurityUpdates,
			value: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled), json: `true`,
		},
		{
			name: "disabled dependabot_security_updates", key: setting.DependabotSecurityUpdates,
			value: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled), json: `false`,
		},
		{
			// 一時停止は付随情報で、設定としては有効である
			name: "paused dependabot_security_updates", key: setting.DependabotSecurityUpdates,
			value: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesPaused), json: `true`,
		},
		{name: "secret_scanning", key: setting.SecretScanningEnabled, value: setting.BoolValue(false), json: `false`},
		{name: "secret_scanning_push_protection", key: setting.RepositoryPushProtection, value: setting.BoolValue(true), json: `true`},
		{name: "private_vulnerability_reporting", key: setting.PrivateVulnerabilityReportingEnabled, value: setting.BoolValue(false), json: `false`},
		{
			name: "default setup state", key: setting.DefaultSetupState,
			value: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured), json: `"not-configured"`,
		},
		{name: "default setup languages", key: setting.DefaultSetupLanguages, value: setting.CodeScanningLanguagesValue([]string{"actions", "go"}), json: `["actions", "go"]`},
		{name: "no default setup languages", key: setting.DefaultSetupLanguages, value: setting.CodeScanningLanguagesValue(nil), json: `[]`},
		{
			name: "default setup query suite", key: setting.DefaultSetupQuerySuite,
			value: setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended), json: `"extended"`,
		},
		{
			name: "default setup threat model", key: setting.DefaultSetupThreatModel,
			value: setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal), json: `"remote_and_local"`,
		},
		{name: "existing environment", key: setting.EnvironmentResource, value: setting.Present(), existence: ExistencePresent},
		{name: "absent environment", key: setting.EnvironmentResource, value: setting.Absent(), existence: ExistenceAbsent},
		{
			name: "deployment_branch_policy for all branches", key: setting.EnvironmentDeploymentBranchPolicy,
			value: setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll)),
			json:  `{"mode": "all"}`,
		},
		{
			name: "deployment_branch_policy for selected patterns", key: setting.EnvironmentDeploymentBranchPolicy,
			value: setting.DeploymentBranchPolicyValue(setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{
				{Type: setting.DeploymentPatternBranch, Name: "main"},
				{Type: setting.DeploymentPatternTag, Name: "v*"},
			})),
			json: `{"mode": "selected", "patterns": [{"type": "branch", "name": "main"}, {"type": "tag", "name": "v*"}]}`,
		},
		{
			name: "deployment_branch_policy for no selected patterns", key: setting.EnvironmentDeploymentBranchPolicy,
			value: setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicySelected)),
			json:  `{"mode": "selected", "patterns": []}`,
		},
		{
			// login は付随情報で、宣言の形にないため示さない
			name: "reviewers", key: setting.EnvironmentReviewerSet,
			value: setting.ReviewerSetValue(setting.ReviewerSetOfRule(&setting.RequiredReviewers{
				Reviewers: []setting.Reviewer{{Type: setting.ReviewerUser, ID: 583231}, {Type: setting.ReviewerTeam, ID: 42}},
				Logins:    map[setting.Reviewer]string{{Type: setting.ReviewerUser, ID: 583231}: "octocat"},
			})),
			json: `[{"type": "User", "id": 583231}, {"type": "Team", "id": 42}]`,
		},
		{name: "no reviewers", key: setting.EnvironmentReviewerSet, value: setting.ReviewerSetValue(setting.ReviewerSetOf(nil)), json: `[]`},
		{
			// 担当者のいない保護ルールの印は、宣言の形にないため示さない
			name: "protection rule without reviewers", key: setting.EnvironmentReviewerSet,
			value: setting.ReviewerSetValue(setting.ReviewerSetOfRule(&setting.RequiredReviewers{})), json: `[]`,
		},
		{name: "prevent_self_review", key: setting.EnvironmentPreventSelfReview, value: setting.BoolValue(true), json: `true`},
		{name: "wait_timer", key: setting.EnvironmentWaitTimer, value: setting.WaitTimerValue(30), json: `30`},
		{name: "can_admins_bypass", key: setting.EnvironmentAdminBypass, value: setting.BoolValue(false), json: `false`},
		{name: "environment variable", key: setting.EnvironmentVariable, value: setting.VariableValue("ap-northeast-1"), existence: ExistencePresent, json: `"ap-northeast-1"`},
		{
			name: "ruleset", key: setting.RulesetResource,
			value: setting.RulesetValue(setting.Ruleset{
				Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive,
				Conditions:   setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~DEFAULT_BRANCH"}, Exclude: []string{}}},
				BypassActors: []setting.BypassActor{{ActorType: setting.BypassActorRepositoryRole, ActorID: 5, BypassMode: setting.BypassModeAlways}},
				Rules:        []setting.RulesetRule{setting.DeletionRule(), setting.NonFastForwardRule()},
			}),
			existence: ExistencePresent,
			json: `{"target": "branch", "enforcement": "active", "conditions": {"ref_name": {"include": ["~DEFAULT_BRANCH"], "exclude": []}},
				"bypass_actors": [{"actor_type": "RepositoryRole", "actor_id": 5, "bypass_mode": "always"}],
				"rules": [{"type": "deletion"}, {"type": "non_fast_forward"}]}`,
		},
		{
			name: "ruleset without ref_name", key: setting.RulesetResource,
			value:     setting.RulesetValue(setting.Ruleset{Target: setting.RulesetTargetTag, Enforcement: setting.RulesetEnforcementEvaluate}),
			existence: ExistencePresent,
			json:      `{"target": "tag", "enforcement": "evaluate", "conditions": {}, "bypass_actors": [], "rules": []}`,
		},
		{
			name: "ruleset with empty ref_name and a deploy key", key: setting.RulesetResource,
			value: setting.RulesetValue(setting.Ruleset{
				Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementDisabled,
				Conditions:   setting.RulesetConditions{RefName: &setting.RefNameCondition{}},
				BypassActors: []setting.BypassActor{{ActorType: setting.BypassActorDeployKey, BypassMode: setting.BypassModeAlways}},
			}),
			existence: ExistencePresent,
			json: `{"target": "branch", "enforcement": "disabled", "conditions": {"ref_name": {"include": [], "exclude": []}},
				"bypass_actors": [{"actor_type": "DeployKey", "bypass_mode": "always"}], "rules": []}`,
		},
		{
			name: "ruleset with every rule type", key: setting.RulesetResource,
			value: setting.RulesetValue(setting.Ruleset{
				Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive,
				Conditions: setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"refs/heads/release/*"}, Exclude: []string{"refs/heads/release/old"}}},
				BypassActors: []setting.BypassActor{
					{ActorType: setting.BypassActorIntegration, ActorID: 15368, BypassMode: setting.BypassModePullRequest},
					{ActorType: setting.BypassActorUser, ActorID: 583231, BypassMode: setting.BypassModeExempt},
				},
				Rules: []setting.RulesetRule{
					setting.PullRequestRule(setting.PullRequestParameters{
						RequiredApprovingReviewCount: 1, DismissStaleReviewsOnPush: true, RequireLastPushApproval: true,
						AllowedMergeMethods:                        []setting.AllowedMergeMethod{setting.AllowedMergeMethodSquash, setting.AllowedMergeMethodRebase},
						RequireExtraApprovalForUnattributedChanges: true,
					}),
					setting.RequiredStatusChecksRule(setting.RequiredStatusChecksParameters{
						RequiredStatusChecks:             []setting.StatusCheck{{Context: "test"}, {Context: "lint", IntegrationID: 15368}},
						StrictRequiredStatusChecksPolicy: true,
					}),
					setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{}),
					setting.CodeScanningRule(setting.CodeScanningParameters{}),
					setting.DeletionRule(),
					setting.NonFastForwardRule(),
					setting.RequiredSignaturesRule(),
					setting.RequiredLinearHistoryRule(),
					setting.CreationRule(),
					setting.UpdateRule(),
				},
			}),
			existence: ExistencePresent,
			json: `{"target": "branch", "enforcement": "active",
				"conditions": {"ref_name": {"include": ["refs/heads/release/*"], "exclude": ["refs/heads/release/old"]}},
				"bypass_actors": [
					{"actor_type": "Integration", "actor_id": 15368, "bypass_mode": "pull_request"},
					{"actor_type": "User", "actor_id": 583231, "bypass_mode": "exempt"}
				],
				"rules": [
					{"type": "pull_request", "parameters": {
						"required_approving_review_count": 1, "dismiss_stale_reviews_on_push": true, "require_code_owner_review": false,
						"require_last_push_approval": true, "required_review_thread_resolution": false,
						"allowed_merge_methods": ["squash", "rebase"], "require_extra_approval_for_unattributed_changes": true
					}},
					{"type": "required_status_checks", "parameters": {
						"required_status_checks": [{"context": "test"}, {"context": "lint", "integration_id": 15368}],
						"strict_required_status_checks_policy": true, "do_not_enforce_on_create": false
					}},
					{"type": "required_deployments", "parameters": {"required_deployment_environments": []}},
					{"type": "code_scanning", "parameters": {"code_scanning_tools": []}},
					{"type": "deletion"},
					{"type": "non_fast_forward"},
					{"type": "required_signatures"},
					{"type": "required_linear_history"},
					{"type": "creation"},
					{"type": "update"}
				]}`,
		},
		{
			name: "ruleset with deployments and code scanning tools", key: setting.RulesetResource,
			value: setting.RulesetValue(setting.Ruleset{
				Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive,
				Rules: []setting.RulesetRule{
					setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: []string{"staging"}}),
					setting.CodeScanningRule(setting.CodeScanningParameters{CodeScanningTools: []setting.CodeScanningTool{
						{Tool: "CodeQL", AlertsThreshold: setting.AlertsThresholdErrors, SecurityAlertsThreshold: setting.SecurityAlertsThresholdHighOrHigher},
					}}),
				},
			}),
			existence: ExistencePresent,
			json: `{"target": "branch", "enforcement": "active", "conditions": {}, "bypass_actors": [],
				"rules": [
					{"type": "required_deployments", "parameters": {"required_deployment_environments": ["staging"]}},
					{"type": "code_scanning", "parameters": {"code_scanning_tools": [{"tool": "CodeQL", "alerts_threshold": "errors", "security_alerts_threshold": "high_or_higher"}]}}
				]}`,
		},
		{name: "absent ruleset", key: setting.RulesetResource, value: setting.Absent(), existence: ExistenceAbsent},
	}
}

// sampleUnit は、key の形の管理の単位を、形が持つ名前に標本の名前を入れて返す。
func sampleUnit(t *testing.T, key setting.Key) setting.Unit {
	t.Helper()
	environment := mustParseName(t, setting.ParseEnvironmentName, "production")
	variable := mustParseName(t, setting.ParseVariableName, "REGION")
	switch {
	case key == setting.EnvironmentResource:
		return setting.EnvironmentUnit(environment)
	case key == setting.EnvironmentVariable:
		return setting.EnvironmentVariableUnit(environment, variable)
	case key == setting.RepositoryVariable:
		return setting.RepositoryVariableUnit(variable)
	case key == setting.RulesetResource:
		return setting.RulesetUnit(mustParseName(t, setting.ParseRulesetName, "main"))
	case key.HasEnvironmentName():
		return setting.EnvironmentSettingUnit(key, environment)
	default:
		return setting.RepositorySettingUnit(key)
	}
}

// mustParseName は、宣言の名前の規則を満たす s を parse で名前にする。
func mustParseName[N any](t *testing.T, parse func(string) (N, error), s string) N {
	t.Helper()
	name, err := parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return name
}
