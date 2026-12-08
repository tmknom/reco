package configuration

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestDocumentDeclaration は、各階層で要求するキーの集合 (スキーマ) と、各段階へ渡すパスを確かめる。
// 各段階が持つ規則 (マッピングやシーケンスの形、真偽値、name の形式) は、段階ごとのテストが確かめる。
//
//trace:checks FR-001
func TestDocumentDeclaration(t *testing.T) {
	repositoryDeclaration := func(name string, general General) RepositoryDeclaration {
		return RepositoryDeclaration{
			Reference:    mustReference(t, name),
			DesiredState: DesiredState{General: general},
		}
	}
	first := repositoryDeclaration("owner/repo", General{AllowAutoMerge: new(true)})
	// second は 2 件目の宣言を持つ入力。失敗のケースは 2 件目の宣言を変えて作り、パスの添字を確かめる。
	second := minimal + `  - name: owner/second
    general:
      allow_auto_merge: false
`
	// withWorkflow は、2 件目の宣言に actions.workflow_permissions を足し、その中身を entries にした入力を作る。
	withWorkflow := func(entries string) string {
		return second + "    actions:\n      workflow_permissions:\n" + entries
	}
	actionsOnly := strings.Replace(second, "    general:\n      allow_auto_merge: false\n",
		"    actions:\n      workflow_permissions:\n        default_workflow_permissions: write\n        can_approve_pull_request_reviews: true\n", 1)
	cases := []struct {
		name string
		src  string
		want Declaration
		// wantPath は error の先頭に付く、問題の箇所のパス。パスの直後の " (" まで照合し、前置きや添字の誤りを部分一致で見逃さない。
		wantPath   string
		wantReason string
	}{
		{
			name: "allow_auto_merge alone is read, leaving delete_branch_on_merge omitted",
			src:  minimal,
			want: Declaration{Repositories: []RepositoryDeclaration{first}},
		},
		{
			name: "all repository declarations are read, keeping false as an explicit expected value",
			src:  second,
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				repositoryDeclaration("owner/second", General{AllowAutoMerge: new(false)}),
			}},
		},
		{
			name: "delete_branch_on_merge alone is read, leaving allow_auto_merge omitted",
			src:  strings.Replace(second, "allow_auto_merge: false", "delete_branch_on_merge: true", 1),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				repositoryDeclaration("owner/second", General{DeleteBranchOnMerge: new(true)}),
			}},
		},
		{
			name: "both general settings are read into their own fields",
			src:  strings.Replace(second, "allow_auto_merge: false", "allow_auto_merge: true\n      delete_branch_on_merge: false", 1),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				repositoryDeclaration("owner/second", General{DeleteBranchOnMerge: new(false), AllowAutoMerge: new(true)}),
			}},
		},
		// ルート
		{
			name:       "unknown key at root is rejected",
			src:        minimal + "extra: true\n",
			wantPath:   "root",
			wantReason: `unknown key "extra"`,
		},
		{
			name:       "invalid repositories is rejected at repositories",
			src:        "repositories: []\n",
			wantPath:   "repositories",
			wantReason: "must not be empty",
		},
		{
			name: "default_workflow_permissions alone is read, leaving can_approve_pull_request_reviews omitted",
			src:  withWorkflow("        default_workflow_permissions: read\n"),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:             General{AllowAutoMerge: new(false)},
						WorkflowPermissions: WorkflowPermissions{DefaultWorkflowPermissions: new(setting.PermissionRead)},
					},
				},
			}},
		},
		{
			name: "can_approve_pull_request_reviews alone is read, leaving default_workflow_permissions omitted",
			src:  withWorkflow("        can_approve_pull_request_reviews: false\n"),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:             General{AllowAutoMerge: new(false)},
						WorkflowPermissions: WorkflowPermissions{CanApprovePullRequestReviews: new(false)},
					},
				},
			}},
		},
		{
			name: "actions without general is read, leaving every general setting omitted",
			src:  actionsOnly,
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{WorkflowPermissions: WorkflowPermissions{
						DefaultWorkflowPermissions:   new(setting.PermissionWrite),
						CanApprovePullRequestReviews: new(true),
					}},
				},
			}},
		},
		{
			name: "actions with variables alone is read, leaving the Actions permission settings omitted",
			src:  strings.Replace(second, "    general:\n      allow_auto_merge: false\n", "    actions:\n      variables:\n        - name: GO_VERSION\n          value: \"1.27\"\n", 1),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{RepositoryVariables: []VariableDeclaration{
						{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.27")},
					}},
				},
			}},
		},
		// リポジトリごとの宣言
		{
			name:       "name alone is rejected for lacking both general and actions",
			src:        strings.Replace(second, "    general:\n      allow_auto_merge: false\n", "", 1),
			wantPath:   "repositories[1]",
			wantReason: "must have at least one of general, actions, environments, security, rulesets",
		},
		{
			name:       "missing name is rejected",
			src:        strings.Replace(second, "  - name: owner/second\n", "  -\n", 1),
			wantPath:   "repositories[1]",
			wantReason: `missing key "name"`,
		},
		{
			name:       "non-string name is rejected at the name",
			src:        strings.Replace(second, "owner/second", "42", 1),
			wantPath:   "repositories[1].name",
			wantReason: "must be a string",
		},
		{
			name:       "invalid name is rejected at the name with the value",
			src:        strings.Replace(second, "owner/second", "second", 1),
			wantPath:   "repositories[1].name",
			wantReason: `exactly one "/"; got "second"`,
		},
		{
			name:       "same name as an earlier declaration is rejected at the later declaration",
			src:        strings.Replace(second, "owner/second", "owner/repo", 1),
			wantPath:   "repositories[1]",
			wantReason: `duplicate name "owner/repo"; same as repositories[0]`,
		},
		{
			name:       "name differing only in letter case is rejected as a duplicate",
			src:        strings.Replace(second, "owner/second", "Owner/REPO", 1),
			wantPath:   "repositories[1]",
			wantReason: `duplicate name "Owner/REPO"; same as repositories[0]`,
		},
		// General
		{
			name:       "unknown key in general is rejected",
			src:        second + "      has_discussions: true\n",
			wantPath:   "repositories[1].general",
			wantReason: `unknown key "has_discussions"; expected delete_branch_on_merge, allow_auto_merge, allow_squash_merge, allow_merge_commit, allow_rebase_merge, allow_update_branch`,
		},
		{
			name:       "delete_branch_on_merge without a value is rejected rather than read as omitted",
			src:        second + "      delete_branch_on_merge:\n",
			wantPath:   "repositories[1].general.delete_branch_on_merge",
			wantReason: "must not be null",
		},
		{
			name:       "invalid allow_auto_merge is rejected at allow_auto_merge",
			src:        strings.Replace(second, "allow_auto_merge: false", "allow_auto_merge: FALSE", 1),
			wantPath:   "repositories[1].general.allow_auto_merge",
			wantReason: "must be true or false",
		},
		// Actions
		{
			name: "actions.permissions alone is read into ActionsPermissions, leaving workflow_permissions omitted",
			src:  second + "    actions:\n      permissions:\n        allowed_actions: local_only\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:            General{AllowAutoMerge: new(false)},
						ActionsPermissions: ActionsPermissions{AllowedActions: new(setting.AllowedActionsLocalOnly)},
					},
				},
			}},
		},
		{
			name: "actions.permissions and actions.workflow_permissions are read into their own fields",
			src:  second + "    actions:\n      permissions:\n        allowed_actions: all\n      workflow_permissions:\n        can_approve_pull_request_reviews: true\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:             General{AllowAutoMerge: new(false)},
						ActionsPermissions:  ActionsPermissions{AllowedActions: new(setting.AllowedActionsAll)},
						WorkflowPermissions: WorkflowPermissions{CanApprovePullRequestReviews: new(true)},
					},
				},
			}},
		},
		{
			name: "enabled false is read together with actions.workflow_permissions",
			src:  second + "    actions:\n      permissions:\n        enabled: false\n      workflow_permissions:\n        can_approve_pull_request_reviews: true\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:             General{AllowAutoMerge: new(false)},
						ActionsPermissions:  ActionsPermissions{Enabled: new(false)},
						WorkflowPermissions: WorkflowPermissions{CanApprovePullRequestReviews: new(true)},
					},
				},
			}},
		},
		{
			name: "access alone is read into the actions access desired state",
			src:  second + "    actions:\n      access:\n        access_level: user\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:       General{AllowAutoMerge: new(false)},
						ActionsAccess: ActionsAccess{AccessLevel: new(setting.AccessUser)},
					},
				},
			}},
		},
		{
			name: "fork_pr_contributor_approval alone is read into the fork pull request approval desired state",
			src:  second + "    actions:\n      fork_pr_contributor_approval:\n        approval_policy: all_external_contributors\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:                 General{AllowAutoMerge: new(false)},
						ForkPullRequestApproval: ForkPullRequestApproval{ApprovalPolicy: new(setting.ForkPullRequestApprovalAllExternalContributors)},
					},
				},
			}},
		},
		{
			name: "artifact_and_log_retention alone is read into the retention desired state",
			src:  second + "    actions:\n      artifact_and_log_retention:\n        days: 30\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:   General{AllowAutoMerge: new(false)},
						Retention: Retention{Days: new(30)},
					},
				},
			}},
		},
		{
			name: "oidc_subject alone is read into the oidc subject desired state",
			src:  second + "    actions:\n      oidc_subject:\n        use_default: false\n        include_claim_keys: [repo, context]\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:     General{AllowAutoMerge: new(false)},
						OIDCSubject: OIDCSubject{Customization: &setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}}},
					},
				},
			}},
		},
		{
			name: "fork_pr_workflows_private_repos alone is read into the private fork pull request workflows desired state",
			src:  second + "    actions:\n      fork_pr_workflows_private_repos:\n        run_workflows_from_fork_pull_requests: true\n        send_write_tokens_to_workflows: false\n        send_secrets_and_variables: false\n        require_approval_for_fork_pr_workflows: true\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:                         General{AllowAutoMerge: new(false)},
						PrivateForkPullRequestWorkflows: PrivateForkPullRequestWorkflows{Conditions: &setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, RequireApprovalForForkPullRequestWorkflows: true}},
					},
				},
			}},
		},
		{
			name: "fork_pr_contributor_approval and fork_pr_workflows_private_repos together are read into their own desired states",
			src:  second + "    actions:\n      access:\n        access_level: none\n      fork_pr_contributor_approval:\n        approval_policy: first_time_contributors\n      fork_pr_workflows_private_repos:\n        run_workflows_from_fork_pull_requests: true\n        send_write_tokens_to_workflows: false\n        send_secrets_and_variables: false\n        require_approval_for_fork_pr_workflows: true\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						General:                         General{AllowAutoMerge: new(false)},
						ActionsAccess:                   ActionsAccess{AccessLevel: new(setting.AccessNone)},
						ForkPullRequestApproval:         ForkPullRequestApproval{ApprovalPolicy: new(setting.ForkPullRequestApprovalFirstTimeContributors)},
						PrivateForkPullRequestWorkflows: PrivateForkPullRequestWorkflows{Conditions: &setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, RequireApprovalForForkPullRequestWorkflows: true}},
					},
				},
			}},
		},
		{
			name:       "unknown key in actions is rejected listing every actions key in order",
			src:        second + "    actions:\n      secrets: {}\n",
			wantPath:   "repositories[1].actions",
			wantReason: `unknown key "secrets"; expected permissions, workflow_permissions, access, fork_pr_contributor_approval, fork_pr_workflows_private_repos, artifact_and_log_retention, oidc_subject, variables`,
		},
		// Environments
		{
			name: "repository with only environments is accepted",
			src:  minimal + "  - name: owner/second\n    environments:\n      - name: staging\n        deployment_branch_policy:\n          mode: protected_branches\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{Environments: []EnvironmentDeclaration{{
						Name:                   mustEnvironmentName(t, "staging"),
						Desired:                setting.Present(),
						DeploymentBranchPolicy: new(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches)),
					}}},
				},
			}},
		},
		{
			name: "same variable name in two environments and in actions.variables is accepted",
			src: minimal + "  - name: owner/second\n    actions:\n      variables:\n        - name: GO_VERSION\n          value: \"1.27\"\n" +
				"    environments:\n      - name: staging\n        variables:\n          - name: GO_VERSION\n            value: \"1.26\"\n      - name: production\n        variables:\n          - name: GO_VERSION\n            value: \"1.25\"\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{
						RepositoryVariables: []VariableDeclaration{{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.27")}},
						Environments: []EnvironmentDeclaration{
							{Name: mustEnvironmentName(t, "staging"), Desired: setting.Present(), Variables: []VariableDeclaration{{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.26")}}},
							{Name: mustEnvironmentName(t, "production"), Desired: setting.Present(), Variables: []VariableDeclaration{{Name: mustVariableName(t, "GO_VERSION"), Desired: setting.VariableValue("1.25")}}},
						},
					},
				},
			}},
		},
		{
			name:       "invalid variable in an environment is rejected at the path of the repository, the environment, and the variable",
			src:        second + "    environments:\n      - name: staging\n        variables:\n          - name: A\n            value: \"\"\n",
			wantPath:   "repositories[1].environments[0].variables[0].value",
			wantReason: "must not be an empty string",
		},
		{
			name:       "invalid environment name is rejected at the path of the repository and the item",
			src:        second + "    environments:\n      - name: staging\n      - name: café\n",
			wantPath:   "repositories[1].environments[1].name",
			wantReason: "must consist of printable ASCII characters",
		},
		// Security
		{
			name: "repository with only security is accepted",
			src:  minimal + "  - name: owner/second\n    security:\n      dependabot_alerts: true\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference:    mustReference(t, "owner/second"),
					DesiredState: DesiredState{Dependabot: Dependabot{Alerts: new(true)}},
				},
			}},
		},
		{
			name: "repository with only secret scanning settings is accepted",
			src:  minimal + "  - name: owner/second\n    security:\n      secret_scanning_push_protection: false\n",
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference:    mustReference(t, "owner/second"),
					DesiredState: DesiredState{SecretScanning: SecretScanning{PushProtection: new(false)}},
				},
			}},
		},
		{
			name:       "invalid security is rejected at the path of the repository and security",
			src:        second + "    security:\n      dependabot_alerts: false\n      dependabot_security_updates: true\n",
			wantPath:   "repositories[1].security",
			wantReason: "dependabot_alerts false cannot be declared with dependabot_security_updates true",
		},
		// Rulesets
		{
			name: "repository with only rulesets is accepted",
			src:  minimal + "  - name: owner/second\n    rulesets:\n" + indentLines(rulesetSequence("protect", "release"), "      "),
			want: Declaration{Repositories: []RepositoryDeclaration{
				first,
				{
					Reference: mustReference(t, "owner/second"),
					DesiredState: DesiredState{Rulesets: []RulesetDeclaration{
						{Name: mustRulesetName(t, "protect"), Desired: setting.RulesetValue(baseRuleset())},
						{Name: mustRulesetName(t, "release"), Desired: setting.RulesetValue(baseRuleset())},
					}},
				},
			}},
		},
		{
			name:       "invalid ruleset is rejected at the path of the repository and the ruleset",
			src:        second + "    rulesets:\n      - name: protect\n",
			wantPath:   "repositories[1].rulesets[0]",
			wantReason: `missing key "target"`,
		},
		// Actions access
		{
			name:       "unknown key in access is rejected",
			src:        second + "    actions:\n      access:\n        access_level: none\n        scope: all\n",
			wantPath:   "repositories[1].actions.access",
			wantReason: `unknown key "scope"; expected access_level`,
		},
		{
			name:       "organization access_level is rejected at actions.access.access_level",
			src:        second + "    actions:\n      access:\n        access_level: organization\n",
			wantPath:   "repositories[1].actions.access.access_level",
			wantReason: "must be none or user",
		},
		// Fork pull requests
		{
			name:       "unknown key in fork_pr_contributor_approval is rejected listing approval_policy",
			src:        second + "    actions:\n      fork_pr_contributor_approval:\n        approval_policy: first_time_contributors\n        days: 30\n",
			wantPath:   "repositories[1].actions.fork_pr_contributor_approval",
			wantReason: `unknown key "days"; expected approval_policy`,
		},
		{
			name:       "invalid fork_pr_workflows_private_repos is rejected at actions.fork_pr_workflows_private_repos",
			src:        second + "    actions:\n      fork_pr_workflows_private_repos:\n        run_workflows_from_fork_pull_requests: true\n",
			wantPath:   "repositories[1].actions.fork_pr_workflows_private_repos",
			wantReason: "missing send_write_tokens_to_workflows",
		},
		{
			name:       "undefined approval_policy is rejected at actions.fork_pr_contributor_approval.approval_policy",
			src:        second + "    actions:\n      fork_pr_contributor_approval:\n        approval_policy: everyone\n",
			wantPath:   "repositories[1].actions.fork_pr_contributor_approval.approval_policy",
			wantReason: `must be first_time_contributors_new_to_github, first_time_contributors, or all_external_contributors; got "everyone"`,
		},
		// Retention
		{
			name:       "invalid days is rejected at actions.artifact_and_log_retention.days",
			src:        second + "    actions:\n      artifact_and_log_retention:\n        days: 0\n",
			wantPath:   "repositories[1].actions.artifact_and_log_retention.days",
			wantReason: "must be a positive integer",
		},
		// OIDC subject
		{
			name:       "invalid use_default is rejected at actions.oidc_subject.use_default",
			src:        second + "    actions:\n      oidc_subject:\n        use_default: yes\n",
			wantPath:   "repositories[1].actions.oidc_subject.use_default",
			wantReason: "must be true or false",
		},
		{
			name:       "empty variables is rejected at actions.variables",
			src:        second + "    actions:\n      variables: []\n",
			wantPath:   "repositories[1].actions.variables",
			wantReason: "must not be empty",
		},
		{
			name:       "invalid permissions is rejected at actions.permissions",
			src:        second + "    actions:\n      permissions:\n        allowed_actions: selected\n",
			wantPath:   "repositories[1].actions.permissions",
			wantReason: "requires selected_actions",
		},
		{
			name:       "empty actions is rejected",
			src:        second + "    actions: {}\n",
			wantPath:   "repositories[1].actions",
			wantReason: "must not be empty",
		},
		{
			name:       "actions without a value is rejected",
			src:        second + "    actions:\n",
			wantPath:   "repositories[1].actions",
			wantReason: "must not be null",
		},
		{
			name:       "duplicate key in actions is rejected",
			src:        withWorkflow("        default_workflow_permissions: read\n      workflow_permissions:\n        default_workflow_permissions: write\n"),
			wantPath:   "repositories[1].actions",
			wantReason: `duplicate key "workflow_permissions"`,
		},
		// Workflow permissions
		{
			name:       "empty workflow_permissions is rejected",
			src:        second + "    actions:\n      workflow_permissions: {}\n",
			wantPath:   "repositories[1].actions.workflow_permissions",
			wantReason: "must not be empty",
		},
		{
			name:       "workflow_permissions without a value is rejected",
			src:        second + "    actions:\n      workflow_permissions:\n",
			wantPath:   "repositories[1].actions.workflow_permissions",
			wantReason: "must not be null",
		},
		{
			name:       "unknown key in workflow_permissions is rejected",
			src:        withWorkflow("        default_workflow_permissions: read\n        sha_pinning_required: true\n"),
			wantPath:   "repositories[1].actions.workflow_permissions",
			wantReason: `unknown key "sha_pinning_required"; expected default_workflow_permissions, can_approve_pull_request_reviews`,
		},
		{
			name:       "duplicate key in workflow_permissions is rejected",
			src:        withWorkflow("        default_workflow_permissions: read\n        default_workflow_permissions: write\n"),
			wantPath:   "repositories[1].actions.workflow_permissions",
			wantReason: `duplicate key "default_workflow_permissions"`,
		},
		{
			name:       "default_workflow_permissions without a value is rejected rather than read as omitted",
			src:        withWorkflow("        default_workflow_permissions:\n"),
			wantPath:   "repositories[1].actions.workflow_permissions.default_workflow_permissions",
			wantReason: "must not be null",
		},
		{
			name:       "undefined default_workflow_permissions is rejected listing read and write",
			src:        withWorkflow("        default_workflow_permissions: admin\n"),
			wantPath:   "repositories[1].actions.workflow_permissions.default_workflow_permissions",
			wantReason: `must be read or write; got "admin"`,
		},
		{
			name:       "can_approve_pull_request_reviews without a value is rejected rather than read as omitted",
			src:        withWorkflow("        can_approve_pull_request_reviews:\n"),
			wantPath:   "repositories[1].actions.workflow_permissions.can_approve_pull_request_reviews",
			wantReason: "must not be null",
		},
		{
			name:       "quoted can_approve_pull_request_reviews is rejected by the same rule as general settings",
			src:        withWorkflow("        can_approve_pull_request_reviews: \"true\"\n"),
			wantPath:   "repositories[1].actions.workflow_permissions.can_approve_pull_request_reviews",
			wantReason: "must be true or false",
		},
		{
			// actions と security をまたぐ規則は、両方のセクションを読んだあとに確かめる。規則そのものは TestDeclaresConfiguredDefaultSetupUnderDisabledActions が確かめる
			name:       "configured default setup with actions disabled is rejected at security",
			src:        second + "    actions:\n      permissions:\n        enabled: false\n    security:\n      code_scanning_default_setup:\n        state: configured\n",
			wantPath:   "repositories[1].security",
			wantReason: "code_scanning_default_setup cannot be declared with state configured, languages, query_suite, or threat_model while actions.permissions.enabled is false",
		},
		{
			name:       "an error in a later section is shown before the combination of actions and the default setup",
			src:        second + "    actions:\n      permissions:\n        enabled: false\n    security:\n      code_scanning_default_setup:\n        state: configured\n    rulesets: []\n",
			wantPath:   "repositories[1].rulesets",
			wantReason: "must not be empty",
		},
		{
			name:       "the default setup combination within security is rejected before the combination with actions",
			src:        second + "    actions:\n      permissions:\n        enabled: false\n    security:\n      code_scanning_default_setup:\n        state: not-configured\n        query_suite: default\n",
			wantPath:   "repositories[1].security.code_scanning_default_setup",
			wantReason: "state not-configured cannot be declared with languages, query_suite, or threat_model",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeSnippet(t, tc.src).declaration()
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("declaration() = %+v, want error", got)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("declaration() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("declaration() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("declaration() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("declaration() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDeclaresConfiguredDefaultSetupUnderDisabledActions は、Actions を無効と宣言したリポジトリで、Default setup を構成済みとする宣言
// (state: configured か3設定) だけを拒否の対象とする規則を確かめる (YAML 設定仕様の Security)。
// 拒否されないケースは、拒否される宣言 (Actions が false、state が configured) の条件を 1 つだけ変えて作る。
func TestDeclaresConfiguredDefaultSetupUnderDisabledActions(t *testing.T) {
	on, off := true, false
	configured, notConfigured := setting.CodeScanningDefaultSetupConfigured, setting.CodeScanningDefaultSetupNotConfigured
	cases := []struct {
		name    string
		desired DesiredState
		want    bool
	}{
		{name: "configured state with actions disabled is rejected", desired: DesiredState{ActionsPermissions: ActionsPermissions{Enabled: &off}, CodeScanningDefaultSetup: CodeScanningDefaultSetup{State: &configured}}, want: true},
		{name: "languages without state with actions disabled is rejected", desired: DesiredState{ActionsPermissions: ActionsPermissions{Enabled: &off}, CodeScanningDefaultSetup: CodeScanningDefaultSetup{Languages: []string{"go"}}}, want: true},
		{name: "query_suite without state with actions disabled is rejected", desired: DesiredState{ActionsPermissions: ActionsPermissions{Enabled: &off}, CodeScanningDefaultSetup: CodeScanningDefaultSetup{QuerySuite: new(setting.CodeScanningQuerySuiteDefault)}}, want: true},
		{name: "threat_model without state with actions disabled is rejected", desired: DesiredState{ActionsPermissions: ActionsPermissions{Enabled: &off}, CodeScanningDefaultSetup: CodeScanningDefaultSetup{ThreatModel: new(setting.CodeScanningThreatModelRemote)}}, want: true},
		{name: "not-configured state with actions disabled is accepted", desired: DesiredState{ActionsPermissions: ActionsPermissions{Enabled: &off}, CodeScanningDefaultSetup: CodeScanningDefaultSetup{State: &notConfigured}}},
		{name: "configured state with actions enabled is accepted", desired: DesiredState{ActionsPermissions: ActionsPermissions{Enabled: &on}, CodeScanningDefaultSetup: CodeScanningDefaultSetup{State: &configured}}},
		{name: "configured state with actions omitted is accepted", desired: DesiredState{CodeScanningDefaultSetup: CodeScanningDefaultSetup{State: &configured}}},
		{name: "actions disabled without the default setup is accepted", desired: DesiredState{ActionsPermissions: ActionsPermissions{Enabled: &off}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := declaresConfiguredDefaultSetupUnderDisabledActions(tc.desired); got != tc.want {
				t.Errorf("declaresConfiguredDefaultSetupUnderDisabledActions() = %t, want %t", got, tc.want)
			}
		})
	}
}
