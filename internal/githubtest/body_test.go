package githubtest

import (
	"encoding/json"
	"reflect"
	"testing"
)

// 期待値の項目名は、GitHub REST API の各取得エンドポイントの応答の項目名から書く。
func TestBodies(t *testing.T) {
	cases := []struct {
		name string
		body string
		want map[string]any
	}{
		{
			name: "private repository body has id, the six general fields, the merge messages defaulting to the verification repository values, the repository features, the default branch defaulting to main, the visibility, and the admin access, without security_and_analysis",
			body: RepositoryBody{ID: 7, AllowAutoMerge: true, AllowSquashMerge: true, AllowUpdateBranch: true, Private: true, Admin: true, SecretScanning: true}.JSON(),
			want: map[string]any{
				"id": float64(7), "allow_auto_merge": true, "delete_branch_on_merge": false,
				"allow_squash_merge": true, "allow_merge_commit": false, "allow_rebase_merge": false, "allow_update_branch": true, "private": true,
				"squash_merge_commit_title": "COMMIT_OR_PR_TITLE", "squash_merge_commit_message": "COMMIT_MESSAGES",
				"merge_commit_title": "MERGE_MESSAGE", "merge_commit_message": "PR_TITLE",
				"has_issues": false, "has_projects": false, "has_wiki": false, "web_commit_signoff_required": false,
				"description": nil, "homepage": nil, "topics": []any{}, "is_template": false, "has_pull_requests": false, "pull_request_creation_policy": "all",
				"default_branch": "main", "archived": false,
				"permissions": map[string]any{"admin": true},
			},
		},
		{
			name: "public repository body without admin access has no security_and_analysis",
			body: RepositoryBody{ID: 7, AllowMergeCommit: true, SecretScanning: true}.JSON(),
			want: map[string]any{
				"id": float64(7), "allow_auto_merge": false, "delete_branch_on_merge": false,
				"allow_squash_merge": false, "allow_merge_commit": true, "allow_rebase_merge": false, "allow_update_branch": false, "private": false,
				"squash_merge_commit_title": "COMMIT_OR_PR_TITLE", "squash_merge_commit_message": "COMMIT_MESSAGES",
				"merge_commit_title": "MERGE_MESSAGE", "merge_commit_message": "PR_TITLE",
				"has_issues": false, "has_projects": false, "has_wiki": false, "web_commit_signoff_required": false,
				"description": nil, "homepage": nil, "topics": []any{}, "is_template": false, "has_pull_requests": false, "pull_request_creation_policy": "all",
				"default_branch": "main", "archived": false,
				"permissions": map[string]any{"admin": false},
			},
		},
		{
			name: "public repository body with admin access has the secret scanning statuses in security_and_analysis",
			body: RepositoryBody{ID: 7, AllowRebaseMerge: true, Admin: true, SecretScanning: true}.JSON(),
			want: map[string]any{
				"id": float64(7), "allow_auto_merge": false, "delete_branch_on_merge": false,
				"allow_squash_merge": false, "allow_merge_commit": false, "allow_rebase_merge": true, "allow_update_branch": false, "private": false,
				"squash_merge_commit_title": "COMMIT_OR_PR_TITLE", "squash_merge_commit_message": "COMMIT_MESSAGES",
				"merge_commit_title": "MERGE_MESSAGE", "merge_commit_message": "PR_TITLE",
				"has_issues": false, "has_projects": false, "has_wiki": false, "web_commit_signoff_required": false,
				"description": nil, "homepage": nil, "topics": []any{}, "is_template": false, "has_pull_requests": false, "pull_request_creation_policy": "all",
				"default_branch": "main", "archived": false,
				"permissions": map[string]any{"admin": true},
				"security_and_analysis": map[string]any{
					"secret_scanning":                 map[string]any{"status": "enabled"},
					"secret_scanning_push_protection": map[string]any{"status": "disabled"},
				},
			},
		},
		{
			name: "repository body writes the given merge messages, repository features, description, homepage, topics, template, pull request settings, default branch, and archived state",
			body: RepositoryBody{
				ID: 7, AllowSquashMerge: true,
				SquashMergeCommitTitle: "PR_TITLE", SquashMergeCommitMessage: "BLANK", MergeCommitTitle: "PR_TITLE", MergeCommitMessage: "PR_BODY",
				HasIssues: true, HasProjects: false, HasWiki: true, WebCommitSignoffRequired: true,
				Description: "a \"b\"\x00\n", Homepage: "https://example.com/", Topics: []string{"b", "a"},
				IsTemplate: true, HasPullRequests: true, PullRequestCreationPolicy: "collaborators_only",
				DefaultBranch: "release/v1", Archived: true,
			}.JSON(),
			want: map[string]any{
				"id": float64(7), "allow_auto_merge": false, "delete_branch_on_merge": false,
				"allow_squash_merge": true, "allow_merge_commit": false, "allow_rebase_merge": false, "allow_update_branch": false, "private": false,
				"squash_merge_commit_title": "PR_TITLE", "squash_merge_commit_message": "BLANK",
				"merge_commit_title": "PR_TITLE", "merge_commit_message": "PR_BODY",
				"has_issues": true, "has_projects": false, "has_wiki": true, "web_commit_signoff_required": true,
				"description": "a \"b\"\x00\n", "homepage": "https://example.com/", "topics": []any{"b", "a"},
				"is_template": true, "has_pull_requests": true, "pull_request_creation_policy": "collaborators_only",
				"default_branch": "release/v1", "archived": true,
				"permissions": map[string]any{"admin": false},
			},
		},
		{
			name: "automated security fixes body has enabled and paused",
			body: AutomatedSecurityFixesBody{Enabled: true, Paused: true}.JSON(),
			want: map[string]any{"enabled": true, "paused": true},
		},
		{
			name: "private vulnerability reporting body has enabled",
			body: PrivateVulnerabilityReportingBody{Enabled: true}.JSON(),
			want: map[string]any{"enabled": true},
		},
		{
			name: "code scanning default setup body fills default query suite and threat model with unread fields",
			body: CodeScanningDefaultSetupBody{State: "not-configured", Languages: []string{"actions", "go"}}.JSON(),
			want: map[string]any{
				"state": "not-configured", "languages": []any{"actions", "go"}, "query_suite": "default", "threat_model": "remote",
				"updated_at": nil, "schedule": nil, "runner_type": "standard", "runner_label": nil,
			},
		},
		{
			name: "code scanning default setup body keeps the written query suite and threat model",
			body: CodeScanningDefaultSetupBody{State: "configured", QuerySuite: "extended", ThreatModel: "remote_and_local"}.JSON(),
			want: map[string]any{
				"state": "configured", "languages": []any{}, "query_suite": "extended", "threat_model": "remote_and_local",
				"updated_at": nil, "schedule": nil, "runner_type": "standard", "runner_label": nil,
			},
		},
		{
			name: "fork pull request approval body has approval_policy",
			body: ForkPullRequestApprovalBody{ApprovalPolicy: "first_time_contributors"}.JSON(),
			want: map[string]any{"approval_policy": "first_time_contributors"},
		},
		{
			name: "private fork pull request workflows body has the four conditions",
			body: PrivateForkPullRequestWorkflowsBody{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}.JSON(),
			want: map[string]any{
				"run_workflows_from_fork_pull_requests": true, "send_write_tokens_to_workflows": false,
				"send_secrets_and_variables": true, "require_approval_for_fork_pr_workflows": false,
			},
		},
		{
			name: "retention body has days and maximum_allowed_days",
			body: RetentionBody{Days: 30, MaximumAllowedDays: 400}.JSON(),
			want: map[string]any{"days": float64(30), "maximum_allowed_days": float64(400)},
		},
		{
			name: "oidc subject body keeps claim keys in the written order",
			body: OIDCSubjectBody{IncludeClaimKeys: []string{"repo", "context"}, UseImmutableSubject: true}.JSON(),
			want: map[string]any{"use_default": false, "include_claim_keys": []any{"repo", "context"}, "use_immutable_subject": true, "sub_claim_prefix": "repo:owner/repo"},
		},
		{
			name: "oidc subject body without claim keys omits include_claim_keys",
			body: OIDCSubjectBody{UseDefault: true}.JSON(),
			want: map[string]any{"use_default": true, "use_immutable_subject": false, "sub_claim_prefix": "repo:owner/repo"},
		},
		{
			name: "branch body has the name",
			body: BranchBody{Name: `release/"v1"`}.JSON(),
			want: map[string]any{"name": `release/"v1"`},
		},
		{
			name: "actions permissions body is enabled with the policy and SHA pinning",
			body: ActionsPermissionsBody{AllowedActions: "selected", SHAPinningRequired: true}.JSON(),
			want: map[string]any{"enabled": true, "allowed_actions": "selected", "sha_pinning_required": true},
		},
		{
			name: "selected actions body keeps patterns in the written order",
			body: SelectedActionsBody{GitHubOwnedAllowed: true, PatternsAllowed: []string{"b/*", "a/*"}}.JSON(),
			want: map[string]any{"github_owned_allowed": true, "verified_allowed": false, "patterns_allowed": []any{"b/*", "a/*"}},
		},
		{
			name: "selected actions body without patterns has an empty array",
			body: SelectedActionsBody{VerifiedAllowed: true}.JSON(),
			want: map[string]any{"github_owned_allowed": false, "verified_allowed": true, "patterns_allowed": []any{}},
		},
		{
			name: "workflow permissions body has the default permissions and approval",
			body: WorkflowPermissionsBody{DefaultWorkflowPermissions: "write", CanApprovePullRequestReviews: true}.JSON(),
			want: map[string]any{"default_workflow_permissions": "write", "can_approve_pull_request_reviews": true},
		},
		{
			name: "actions access body has the access level",
			body: ActionsAccessBody{AccessLevel: "user"}.JSON(),
			want: map[string]any{"access_level": "user"},
		},
		{
			name: "environments body without protection rules has a null policy and an empty rule array",
			body: EnvironmentsBody{TotalCount: 3, Environments: []EnvironmentBody{{ID: 1, Name: "dev", CanAdminsBypass: true}}}.JSON(),
			want: map[string]any{"total_count": float64(3), "environments": []any{
				map[string]any{"id": float64(1), "name": "dev", "can_admins_bypass": true, "protection_rules": []any{}, "deployment_branch_policy": nil},
			}},
		},
		{
			name: "environments body with every protection rule has them in the GitHub order",
			body: EnvironmentsBody{TotalCount: 1, Environments: []EnvironmentBody{{
				ID:                     2,
				Name:                   "prod",
				DeploymentBranchPolicy: &DeploymentBranchPolicyBody{CustomBranchPolicies: true},
				WaitTimer:              new(5),
				RequiredReviewers:      &RequiredReviewersBody{PreventSelfReview: true, Reviewers: []ReviewerBody{{Type: "Team", ID: 9}}},
			}}}.JSON(),
			want: map[string]any{"total_count": float64(1), "environments": []any{
				map[string]any{
					"id":                float64(2),
					"name":              "prod",
					"can_admins_bypass": false,
					"protection_rules": []any{
						map[string]any{"type": "required_reviewers", "prevent_self_review": true, "reviewers": []any{
							map[string]any{"type": "Team", "reviewer": map[string]any{"id": float64(9)}},
						}},
						map[string]any{"type": "wait_timer", "wait_timer": float64(5)},
						map[string]any{"type": "branch_policy"},
					},
					"deployment_branch_policy": map[string]any{"protected_branches": false, "custom_branch_policies": true},
				},
			}},
		},
		{
			name: "environment body has the name as sent, including control and non-ASCII characters",
			body: EnvironmentBody{ID: 4, Name: "x\x00\x01\r\ncafé\"\\<&>"}.JSON(),
			want: map[string]any{
				"id": float64(4), "name": "x\x00\x01\r\ncafé\"\\<&>", "can_admins_bypass": false, "protection_rules": []any{}, "deployment_branch_policy": nil,
			},
		},
		{
			name: "single environment body is the element object itself",
			body: EnvironmentBody{ID: 3, Name: "stg", DeploymentBranchPolicy: &DeploymentBranchPolicyBody{ProtectedBranches: true}}.JSON(),
			want: map[string]any{
				"id":                       float64(3),
				"name":                     "stg",
				"can_admins_bypass":        false,
				"protection_rules":         []any{map[string]any{"type": "branch_policy"}},
				"deployment_branch_policy": map[string]any{"protected_branches": true, "custom_branch_policies": false},
			},
		},
		{
			name: "deployment branch policies body has the patterns with their type",
			body: DeploymentBranchPoliciesBody{TotalCount: 2, Patterns: []DeploymentPatternBody{{ID: 4, Name: "main", Type: "tag"}}}.JSON(),
			want: map[string]any{"total_count": float64(2), "branch_policies": []any{
				map[string]any{"id": float64(4), "name": "main", "type": "tag"},
			}},
		},
		{
			name: "variables body has the names and values as sent, including control and non-ASCII characters",
			body: VariablesBody{TotalCount: 2, Variables: []VariableBody{{Name: "A", Value: "x\x00\x01\r\n \u3000\"\\"}}}.JSON(),
			want: map[string]any{"total_count": float64(2), "variables": []any{
				map[string]any{"name": "A", "value": "x\x00\x01\r\n \u3000\"\\"},
			}},
		},
		{
			name: "environment secrets body has the names with created_at and updated_at, without values",
			body: EnvironmentSecretsBody{TotalCount: 3, Secrets: []EnvironmentSecretBody{{Name: "DEPLOY_KEY"}}}.JSON(),
			want: map[string]any{"total_count": float64(3), "secrets": []any{
				map[string]any{"name": "DEPLOY_KEY", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z"},
			}},
		},
		{
			name: "environment secrets body without secrets has an empty array",
			body: EnvironmentSecretsBody{}.JSON(),
			want: map[string]any{"total_count": float64(0), "secrets": []any{}},
		},
		{
			name: "single deployment pattern body is the element object itself",
			body: DeploymentPatternBody{ID: 5, Name: "release/*", Type: "branch"}.JSON(),
			want: map[string]any{"id": float64(5), "name": "release/*", "type": "branch"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got map[string]any
			if err := json.Unmarshal([]byte(tc.body), &got); err != nil {
				t.Fatalf("Unmarshal(%q) error = %v", tc.body, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// Ruleset の一覧の応答本文は配列のため、オブジェクトの本文とは別に確かめる。
func TestRulesetBodies(t *testing.T) {
	cases := []struct {
		name string
		body string
		want any
	}{
		{
			name: "rulesets body is an array of id and name without total_count",
			body: RulesetsBody{{ID: 1, Name: "protect"}, {ID: 2, Name: "tags"}}.JSON(),
			want: []any{
				map[string]any{"id": float64(1), "name": "protect"},
				map[string]any{"id": float64(2), "name": "tags"},
			},
		},
		{
			name: "empty rulesets body is an empty array",
			body: RulesetsBody{}.JSON(),
			want: []any{},
		},
		{
			name: "ruleset body has the fields, ref_name, bypass actors with null actor_id for DeployKey, and the rules as given",
			body: RulesetBody{
				ID: 1, Name: "protect", Target: "branch", Enforcement: "active",
				Include: []string{"~DEFAULT_BRANCH"},
				BypassActors: []BypassActorBody{
					{ActorType: "RepositoryRole", ActorID: 5, BypassMode: "always"},
					{ActorType: "DeployKey", BypassMode: "always"},
				},
				Rules: []string{DeletionRuleBody},
			}.JSON(),
			want: map[string]any{
				"id": float64(1), "name": "protect", "target": "branch", "enforcement": "active",
				"conditions": map[string]any{"ref_name": map[string]any{"include": []any{"~DEFAULT_BRANCH"}, "exclude": []any{}}},
				"bypass_actors": []any{
					map[string]any{"actor_type": "RepositoryRole", "actor_id": float64(5), "bypass_mode": "always"},
					map[string]any{"actor_type": "DeployKey", "actor_id": nil, "bypass_mode": "always"},
				},
				"rules": []any{map[string]any{"type": "deletion"}},
			},
		},
		{
			name: "pull_request rule body has the five parameters and the three optional parameters at their defaults",
			body: PullRequestRuleBody{RequiredApprovingReviewCount: 1, RequireCodeOwnerReview: true}.JSON(),
			want: map[string]any{"type": "pull_request", "parameters": map[string]any{
				"required_approving_review_count": float64(1), "dismiss_stale_reviews_on_push": false, "require_code_owner_review": true,
				"require_last_push_approval": false, "required_review_thread_resolution": false,
				"allowed_merge_methods": []any{"merge", "squash", "rebase"}, "require_extra_approval_for_unattributed_changes": true, "required_reviewers": []any{},
			}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got any
			if err := json.Unmarshal([]byte(tc.body), &got); err != nil {
				t.Fatalf("Unmarshal(%q) error = %v", tc.body, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
