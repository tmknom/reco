package configuration

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"go.yaml.in/yaml/v3"

	"github.com/tmknom/reco/internal/setting"
)

// このファイルのテストは、reco が受け付ける例を Schema が拒否しないことと、代表的な誤りを両方が拒否することを確かめる。
// 型と値の食い違いは例でしか見つからないため、キーごとと制約ごとに例を持たせ、例の不足をテストの失敗にする。

// TestConfigurationSchema_AcceptsExampleOfEveryKey は、Schema のすべてのプロパティに、reco と Schema の両方が受け付ける例があることを確かめる。
func TestConfigurationSchema_AcceptsExampleOfEveryKey(t *testing.T) {
	general := func(body string) string { return repositoryHead + "    general:\n" + body }
	squashMergeCommit := general("      squash_merge_commit:\n        title: PR_TITLE\n        message: PR_BODY\n")
	mergeCommit := general("      merge_commit:\n        title: PR_TITLE\n        message: PR_BODY\n")
	actions := func(body string) string { return repositoryHead + "    actions:\n" + body }
	enabled := actions("      permissions:\n        enabled: true\n")
	selectedActions := actions("      permissions:\n        allowed_actions: selected\n        selected_actions:\n          github_owned_allowed: true\n          verified_allowed: false\n          patterns_allowed: [\"actions/checkout@*\"]\n")
	workflowPermissions := actions("      workflow_permissions:\n        default_workflow_permissions: read\n        can_approve_pull_request_reviews: false\n")
	access := actions("      access:\n        access_level: user\n")
	forkApproval := actions("      fork_pr_contributor_approval:\n        approval_policy: all_external_contributors\n")
	privateForkWorkflows := actions("      fork_pr_workflows_private_repos:\n        run_workflows_from_fork_pull_requests: true\n        send_write_tokens_to_workflows: false\n        send_secrets_and_variables: false\n        require_approval_for_fork_pr_workflows: true\n")
	retention := actions("      artifact_and_log_retention:\n        days: 30\n")
	oidcSubject := actions("      oidc_subject:\n        use_default: false\n        include_claim_keys: [repo, context]\n        use_immutable_subject: true\n")
	variable := actions("      variables:\n        - name: DEPLOY_TARGET\n          value: production\n")
	absentVariable := actions("      variables:\n        - name: LEGACY_FLAG\n          state: absent\n")
	security := func(body string) string { return repositoryHead + "    security:\n" + body }
	dependabotAlerts := security("      dependabot_alerts: true\n")
	defaultSetup := security("      code_scanning_default_setup:\n        state: configured\n        languages: [go, actions]\n        query_suite: extended\n        threat_model: remote_and_local\n")
	environment := func(body string) string {
		return repositoryHead + "    environments:\n      - name: production\n" + body
	}
	presentEnvironment := environment("")
	absentEnvironment := repositoryHead + "    environments:\n      - name: legacy\n        state: absent\n"
	selectedPolicy := environment("        deployment_branch_policy:\n          mode: selected\n          patterns:\n            - type: branch\n              name: main\n")
	protection := environment("        reviewers:\n          - type: User\n            id: 1234567\n        prevent_self_review: true\n        wait_timer: 30\n        can_admins_bypass: false\n")
	environmentVariable := environment("        variables:\n          - name: REGION\n            value: ap-northeast-1\n")
	absentEnvironmentVariable := environment("        variables:\n          - name: LEGACY_FLAG\n            state: absent\n")
	ruleset := func(bypassActors, rules string) string {
		return repositoryHead + "    rulesets:\n      - name: main\n        target: branch\n        enforcement: active\n        conditions:\n          ref_name:\n            include: [\"~DEFAULT_BRANCH\"]\n            exclude: [\"refs/heads/wip/*\"]\n        bypass_actors: " + bypassActors + "\n        rules:" + rules
	}
	presentRuleset := ruleset("[{actor_type: RepositoryRole, actor_id: 5, bypass_mode: always}]", " []\n")
	absentRuleset := repositoryHead + "    rulesets:\n      - name: legacy\n        state: absent\n"
	deletionRule := ruleset("[]", "\n          - type: deletion\n")
	pullRequestRule := ruleset("[]", "\n          - type: pull_request\n            parameters:\n              required_approving_review_count: 1\n              dismiss_stale_reviews_on_push: true\n              require_code_owner_review: false\n              require_last_push_approval: false\n              required_review_thread_resolution: true\n              allowed_merge_methods: [squash, rebase]\n              require_extra_approval_for_unattributed_changes: true\n")
	statusChecksRule := ruleset("[]", "\n          - type: required_status_checks\n            parameters:\n              required_status_checks:\n                - context: test\n                  integration_id: 15368\n              strict_required_status_checks_policy: true\n              do_not_enforce_on_create: false\n")
	deploymentsRule := ruleset("[]", "\n          - type: required_deployments\n            parameters:\n              required_deployment_environments: [staging]\n")
	codeScanningRule := ruleset("[]", "\n          - type: code_scanning\n            parameters:\n              code_scanning_tools:\n                - tool: CodeQL\n                  alerts_threshold: errors\n                  security_alerts_threshold: high_or_higher\n")
	permissions := actionsPointer + "/properties/permissions"
	selectedActionsPointer := permissions + "/properties/selected_actions"
	privateForkWorkflowsPointer := actionsPointer + "/properties/fork_pr_workflows_private_repos"
	oidcSubjectPointer := actionsPointer + "/properties/oidc_subject"
	variablePointer := actionsPointer + "/properties/variables/items"
	defaultSetupPointer := securityPointer + "/properties/code_scanning_default_setup"
	policyPointer := environmentPointer + "/properties/deployment_branch_policy"
	patternPointer := policyPointer + "/properties/patterns/items"
	reviewerPointer := environmentPointer + "/properties/reviewers/items"
	environmentVariablePointer := environmentPointer + "/properties/variables/items"
	refNamePointer := rulesetPointer + "/properties/conditions/properties/ref_name"
	bypassActorPointer := rulesetPointer + "/properties/bypass_actors/items"
	pullRequestPointer := ruleBranchPointer(setting.RulesetRulePullRequest) + "/then/properties/parameters"
	statusChecksPointer := ruleBranchPointer(setting.RulesetRuleRequiredStatusChecks) + "/then/properties/parameters"
	statusCheckPointer := statusChecksPointer + "/properties/required_status_checks/items"
	deploymentsPointer := ruleBranchPointer(setting.RulesetRuleRequiredDeployments) + "/then/properties/parameters"
	codeScanningPointer := ruleBranchPointer(setting.RulesetRuleCodeScanning) + "/then/properties/parameters"
	codeScanningToolPointer := codeScanningPointer + "/properties/code_scanning_tools/items"
	examples := map[string]string{
		repositoryPointer + "/properties/rulesets":                                         presentRuleset,
		rulesetPointer + "/properties/name":                                                presentRuleset,
		rulesetPointer + "/properties/target":                                              presentRuleset,
		rulesetPointer + "/properties/enforcement":                                         presentRuleset,
		rulesetPointer + "/properties/conditions":                                          presentRuleset,
		rulesetPointer + "/properties/conditions/properties/ref_name":                      presentRuleset,
		refNamePointer + "/properties/include":                                             presentRuleset,
		refNamePointer + "/properties/exclude":                                             presentRuleset,
		rulesetPointer + "/properties/bypass_actors":                                       presentRuleset,
		bypassActorPointer + "/properties/actor_type":                                      presentRuleset,
		bypassActorPointer + "/properties/actor_id":                                        presentRuleset,
		bypassActorPointer + "/properties/bypass_mode":                                     presentRuleset,
		rulesetPointer + "/properties/rules":                                               presentRuleset,
		rulesetPointer + "/properties/state":                                               absentRuleset,
		rulePointer + "/properties/type":                                                   deletionRule,
		ruleParametersPointer:                                                              pullRequestRule,
		pullRequestPointer:                                                                 pullRequestRule,
		pullRequestPointer + "/properties/required_approving_review_count":                 pullRequestRule,
		pullRequestPointer + "/properties/dismiss_stale_reviews_on_push":                   pullRequestRule,
		pullRequestPointer + "/properties/require_code_owner_review":                       pullRequestRule,
		pullRequestPointer + "/properties/require_last_push_approval":                      pullRequestRule,
		pullRequestPointer + "/properties/required_review_thread_resolution":               pullRequestRule,
		pullRequestPointer + "/properties/allowed_merge_methods":                           pullRequestRule,
		pullRequestPointer + "/properties/require_extra_approval_for_unattributed_changes": pullRequestRule,
		statusChecksPointer:                                                                statusChecksRule,
		statusChecksPointer + "/properties/required_status_checks":                         statusChecksRule,
		statusCheckPointer + "/properties/context":                                         statusChecksRule,
		statusCheckPointer + "/properties/integration_id":                                  statusChecksRule,
		statusChecksPointer + "/properties/strict_required_status_checks_policy":           statusChecksRule,
		statusChecksPointer + "/properties/do_not_enforce_on_create":                       statusChecksRule,
		deploymentsPointer: deploymentsRule,
		deploymentsPointer + "/properties/required_deployment_environments": deploymentsRule,
		codeScanningPointer: codeScanningRule,
		codeScanningPointer + "/properties/code_scanning_tools":           codeScanningRule,
		codeScanningToolPointer + "/properties/tool":                      codeScanningRule,
		codeScanningToolPointer + "/properties/alerts_threshold":          codeScanningRule,
		codeScanningToolPointer + "/properties/security_alerts_threshold": codeScanningRule,
		repositoryPointer + "/properties/actions":                         enabled,
		permissions:                                                                                     enabled,
		permissions + "/properties/enabled":                                                             enabled,
		permissions + "/properties/allowed_actions":                                                     actions("      permissions:\n        allowed_actions: local_only\n"),
		selectedActionsPointer:                                                                          selectedActions,
		selectedActionsPointer + "/properties/github_owned_allowed":                                     selectedActions,
		selectedActionsPointer + "/properties/verified_allowed":                                         selectedActions,
		selectedActionsPointer + "/properties/patterns_allowed":                                         selectedActions,
		permissions + "/properties/sha_pinning_required":                                                actions("      permissions:\n        sha_pinning_required: true\n"),
		actionsPointer + "/properties/workflow_permissions":                                             workflowPermissions,
		actionsPointer + "/properties/workflow_permissions/properties/default_workflow_permissions":     workflowPermissions,
		actionsPointer + "/properties/workflow_permissions/properties/can_approve_pull_request_reviews": workflowPermissions,
		actionsPointer + "/properties/access":                                                           access,
		actionsPointer + "/properties/access/properties/access_level":                                   access,
		actionsPointer + "/properties/fork_pr_contributor_approval":                                     forkApproval,
		actionsPointer + "/properties/fork_pr_contributor_approval/properties/approval_policy":          forkApproval,
		privateForkWorkflowsPointer:                                                                     privateForkWorkflows,
		privateForkWorkflowsPointer + "/properties/run_workflows_from_fork_pull_requests":               privateForkWorkflows,
		privateForkWorkflowsPointer + "/properties/send_write_tokens_to_workflows":                      privateForkWorkflows,
		privateForkWorkflowsPointer + "/properties/send_secrets_and_variables":                          privateForkWorkflows,
		privateForkWorkflowsPointer + "/properties/require_approval_for_fork_pr_workflows":              privateForkWorkflows,
		actionsPointer + "/properties/artifact_and_log_retention":                                       retention,
		actionsPointer + "/properties/artifact_and_log_retention/properties/days":                       retention,
		oidcSubjectPointer: oidcSubject,
		oidcSubjectPointer + "/properties/use_default":                  oidcSubject,
		oidcSubjectPointer + "/properties/include_claim_keys":           oidcSubject,
		oidcSubjectPointer + "/properties/use_immutable_subject":        oidcSubject,
		actionsPointer + "/properties/variables":                        variable,
		variablePointer + "/properties/name":                            variable,
		variablePointer + "/properties/value":                           variable,
		variablePointer + "/properties/state":                           absentVariable,
		repositoryPointer + "/properties/security":                      dependabotAlerts,
		securityPointer + "/properties/dependabot_alerts":               dependabotAlerts,
		securityPointer + "/properties/dependabot_security_updates":     security("      dependabot_security_updates: false\n"),
		securityPointer + "/properties/secret_scanning":                 security("      secret_scanning: true\n"),
		securityPointer + "/properties/secret_scanning_push_protection": security("      secret_scanning_push_protection: true\n"),
		securityPointer + "/properties/private_vulnerability_reporting": security("      private_vulnerability_reporting: true\n"),
		defaultSetupPointer:                                                   defaultSetup,
		defaultSetupPointer + "/properties/state":                             defaultSetup,
		defaultSetupPointer + "/properties/languages":                         defaultSetup,
		defaultSetupPointer + "/properties/query_suite":                       defaultSetup,
		defaultSetupPointer + "/properties/threat_model":                      defaultSetup,
		repositoryPointer + "/properties/environments":                        presentEnvironment,
		environmentPointer + "/properties/name":                               presentEnvironment,
		environmentPointer + "/properties/state":                              absentEnvironment,
		policyPointer:                                                         selectedPolicy,
		policyPointer + "/properties/mode":                                    selectedPolicy,
		policyPointer + "/properties/patterns":                                selectedPolicy,
		patternPointer + "/properties/type":                                   selectedPolicy,
		patternPointer + "/properties/name":                                   selectedPolicy,
		environmentPointer + "/properties/reviewers":                          protection,
		reviewerPointer + "/properties/type":                                  protection,
		reviewerPointer + "/properties/id":                                    protection,
		environmentPointer + "/properties/prevent_self_review":                protection,
		environmentPointer + "/properties/wait_timer":                         protection,
		environmentPointer + "/properties/can_admins_bypass":                  protection,
		environmentPointer + "/properties/variables":                          environmentVariable,
		environmentVariablePointer + "/properties/name":                       environmentVariable,
		environmentVariablePointer + "/properties/value":                      environmentVariable,
		environmentVariablePointer + "/properties/state":                      absentEnvironmentVariable,
		"/properties/repositories":                                            minimal,
		repositoryPointer + "/properties/name":                                minimal,
		repositoryPointer + "/properties/general":                             minimal,
		generalPointer + "/properties/delete_branch_on_merge":                 general("      delete_branch_on_merge: true\n"),
		generalPointer + "/properties/allow_auto_merge":                       general("      allow_auto_merge: false\n"),
		generalPointer + "/properties/allow_squash_merge":                     general("      allow_squash_merge: true\n"),
		generalPointer + "/properties/allow_merge_commit":                     general("      allow_merge_commit: true\n"),
		generalPointer + "/properties/allow_rebase_merge":                     general("      allow_rebase_merge: true\n"),
		generalPointer + "/properties/allow_update_branch":                    general("      allow_update_branch: true\n"),
		generalPointer + "/properties/squash_merge_commit":                    squashMergeCommit,
		generalPointer + "/properties/squash_merge_commit/properties/title":   squashMergeCommit,
		generalPointer + "/properties/squash_merge_commit/properties/message": squashMergeCommit,
		generalPointer + "/properties/merge_commit":                           mergeCommit,
		generalPointer + "/properties/merge_commit/properties/title":          mergeCommit,
		generalPointer + "/properties/merge_commit/properties/message":        mergeCommit,
		generalPointer + "/properties/has_issues":                             general("      has_issues: true\n"),
		generalPointer + "/properties/has_projects":                           general("      has_projects: false\n"),
		generalPointer + "/properties/has_wiki":                               general("      has_wiki: false\n"),
		generalPointer + "/properties/web_commit_signoff_required":            general("      web_commit_signoff_required: true\n"),
		generalPointer + "/properties/description":                            general("      description: A tool to manage repository settings\n"),
		generalPointer + "/properties/homepage":                               general("      homepage: https://example.com\n"),
		generalPointer + "/properties/topics":                                 general("      topics: [go, cli]\n"),
		generalPointer + "/properties/is_template":                            general("      is_template: true\n"),
		generalPointer + "/properties/has_pull_requests":                      general("      has_pull_requests: true\n"),
		generalPointer + "/properties/pull_request_creation_policy":           general("      pull_request_creation_policy: collaborators_only\n"),
		generalPointer + "/properties/default_branch":                         general("      default_branch: main\n"),
	}
	doc := schemaDocument(t)
	schema := resolvedSchema(t, doc)
	nodes := schemaNodes(doc)
	constrainedProperty := func(pointer string) bool {
		_, ok := nodes[pointer]
		return ok && strings.HasSuffix(path.Dir(pointer), "/properties") && !slices.Contains(unconstrainedProperties, pointer) && !underCondition(pointer)
	}
	for pointer := range nodes {
		if !constrainedProperty(pointer) {
			continue
		}
		t.Run("#"+pointer, func(t *testing.T) {
			src, ok := examples[pointer]
			if !ok {
				t.Fatalf("no example for the property; add a configuration file that reco accepts with this key")
			}
			if _, err := parse([]byte(src)); err != nil {
				t.Fatalf("parse() error = %v, want the example accepted", err)
			}
			if err := schema.Validate(schemaInstance(t, src)); err != nil {
				t.Errorf("the schema rejects an example that reco accepts: %v", err)
			}
		})
	}
	for _, pointer := range slices.Sorted(maps.Keys(examples)) {
		if !constrainedProperty(pointer) {
			t.Errorf("example for #%s, which is not a constrained property in the schema", pointer)
		}
	}
}

// constraintKeywords は、値を拒否するキーワードのうち、type、enum、additionalProperties のほかのもの。
var constraintKeywords = []string{"required", "minItems", "maxItems", "uniqueItems", "minProperties", "minLength", "maxLength", "pattern", "minimum", "maximum"}

// schemaConstraint は、Schema の位置と、そこに書いた制約のキーワード。required は必須のキーごとに別の制約とし、key にそのキーを持つ。
// 入力検証は必須のキーをキーごとに決めるため、1 つのキーだけを必須でなくした食い違いを見つけられるようにする。
type schemaConstraint struct{ pointer, keyword, key string }

// constraintExample は、制約の境界で reco が受け付ける例と、reco も Schema も拒否する例。
// 拒否する例は、その制約だけを破る。制約を外した Schema が受け付けることで、例がその制約を確かめていると分かる。
type constraintExample struct {
	accepted []string
	rejected string
}

// TestConfigurationSchema_ConstraintsMatchValidation は、Schema の制約ごとに、reco が受け付ける境界の例を Schema が拒否せず、
// reco が拒否する例を Schema も拒否することを確かめる。
func TestConfigurationSchema_ConstraintsMatchValidation(t *testing.T) {
	general := func(body string) string { return repositoryHead + "    general:\n" + body }
	topics := func(n int) string {
		names := make([]string, n)
		for i := range names {
			names[i] = fmt.Sprintf("topic-%d", i+1)
		}
		return general("      topics: [" + strings.Join(names, ", ") + "]\n")
	}
	actions := func(body string) string { return repositoryHead + "    actions:\n" + body }
	disabled := actions("      permissions:\n        enabled: false\n")
	selectedActions := func(body string) string {
		return actions("      permissions:\n        allowed_actions: selected\n        selected_actions:\n" + body)
	}
	patternsAllowed := func(patterns string) string {
		return selectedActions("          github_owned_allowed: false\n          verified_allowed: false\n          patterns_allowed: " + patterns + "\n")
	}
	privateForkWorkflows := func(keys ...string) string {
		body := "      fork_pr_workflows_private_repos:\n"
		for _, key := range keys {
			body += "        " + key + ": false\n"
		}
		return actions(body)
	}
	retentionDays := func(days string) string {
		return actions("      artifact_and_log_retention:\n        days: " + days + "\n")
	}
	claimKeys := func(keys string) string {
		return actions("      oidc_subject:\n        use_default: false\n        include_claim_keys: " + keys + "\n")
	}
	variable := func(item string) string { return actions("      variables:\n        - " + item + "\n") }
	security := func(body string) string { return repositoryHead + "    security:\n" + body }
	languages := func(names string) string {
		return security("      code_scanning_default_setup:\n        languages: " + names + "\n")
	}
	environmentNamed := func(name string) string { return repositoryHead + "    environments:\n      - name: " + name + "\n" }
	environment := func(body string) string { return environmentNamed("production") + body }
	patterns := func(items string) string {
		return environment("        deployment_branch_policy:\n          mode: selected\n          patterns: " + items + "\n")
	}
	reviewers := func(items string) string { return environment("        reviewers: " + items + "\n") }
	usersOf := func(ids ...int) string {
		items := make([]string, len(ids))
		for i, id := range ids {
			items[i] = fmt.Sprintf("{type: User, id: %d}", id)
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	waitTimer := func(minutes string) string { return environment("        wait_timer: " + minutes + "\n") }
	environmentVariable := func(item string) string { return environment("        variables:\n          - " + item + "\n") }
	without := func(lines []string, key string) []string {
		return slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return strings.HasPrefix(line, key+":") })
	}
	replaced := func(lines []string, line string) []string {
		key, _, _ := strings.Cut(line, ":")
		return append(without(lines, key), line)
	}
	rulesetNamed := func(name string, lines ...string) string {
		src := repositoryHead + "    rulesets:\n      - name: " + name + "\n"
		for _, line := range lines {
			src += "        " + line + "\n"
		}
		return src
	}
	rulesetValue := []string{"target: branch", "enforcement: active", "conditions: {ref_name: {include: [], exclude: []}}", "bypass_actors: []", "rules: []"}
	ruleset := rulesetNamed("main", rulesetValue...)
	absentRuleset := rulesetNamed("main", "state: absent")
	rulesetWith := func(line string) string { return rulesetNamed("main", replaced(rulesetValue, line)...) }
	refNames := func(target, include, exclude string) string {
		return rulesetNamed("main", replaced(replaced(rulesetValue, "target: "+target), "conditions: {ref_name: {include: "+include+", exclude: "+exclude+"}}")...)
	}
	rules := func(items string) string { return rulesetWith("rules: " + items) }
	flowMapping := func(lines []string) string { return "{" + strings.Join(lines, ", ") + "}" }
	pullRequestParameters := []string{
		"required_approving_review_count: 1", "dismiss_stale_reviews_on_push: true", "require_code_owner_review: false", "require_last_push_approval: false",
		"required_review_thread_resolution: true", "allowed_merge_methods: [squash]", "require_extra_approval_for_unattributed_changes: true",
	}
	pullRequest := func(parameters []string) string {
		return rules("[{type: pull_request, parameters: " + flowMapping(parameters) + "}]")
	}
	statusChecksParameters := []string{"required_status_checks: [{context: test}]", "strict_required_status_checks_policy: true", "do_not_enforce_on_create: false"}
	statusChecks := func(parameters []string) string {
		return rules("[{type: required_status_checks, parameters: " + flowMapping(parameters) + "}]")
	}
	requiredStatusChecks := func(checks string) string {
		return statusChecks(replaced(statusChecksParameters, "required_status_checks: "+checks))
	}
	deploymentEnvironments := func(names string) string {
		return rules("[{type: required_deployments, parameters: {required_deployment_environments: " + names + "}}]")
	}
	codeScanningTool := []string{"tool: CodeQL", "alerts_threshold: errors", "security_alerts_threshold: high_or_higher"}
	codeScanningTools := func(tools string) string {
		return rules("[{type: code_scanning, parameters: {code_scanning_tools: " + tools + "}}]")
	}
	permissions := actionsPointer + "/properties/permissions"
	selectedActionsPointer := permissions + "/properties/selected_actions"
	privateForkWorkflowsPointer := actionsPointer + "/properties/fork_pr_workflows_private_repos"
	oidcSubjectPointer := actionsPointer + "/properties/oidc_subject"
	variablePointer := actionsPointer + "/properties/variables/items"
	defaultSetupPointer := securityPointer + "/properties/code_scanning_default_setup"
	policyPointer := environmentPointer + "/properties/deployment_branch_policy"
	patternPointer := policyPointer + "/properties/patterns/items"
	reviewersPointer := environmentPointer + "/properties/reviewers"
	environmentVariablePointer := environmentPointer + "/properties/variables/items"
	refNamePointer := rulesetPointer + "/properties/conditions/properties/ref_name"
	bypassActorPointer := rulesetPointer + "/properties/bypass_actors/items"
	pullRequestPointer := ruleBranchPointer(setting.RulesetRulePullRequest) + "/then/properties/parameters"
	statusChecksPointer := ruleBranchPointer(setting.RulesetRuleRequiredStatusChecks) + "/then/properties/parameters"
	statusCheckPointer := statusChecksPointer + "/properties/required_status_checks/items"
	deploymentsPointer := ruleBranchPointer(setting.RulesetRuleRequiredDeployments) + "/then/properties/parameters"
	codeScanningPointer := ruleBranchPointer(setting.RulesetRuleCodeScanning) + "/then/properties/parameters"
	codeScanningToolPointer := codeScanningPointer + "/properties/code_scanning_tools/items"
	examples := map[schemaConstraint]constraintExample{
		{"", "required", "repositories"}:             {accepted: []string{minimal}, rejected: "{}\n"},
		{"/properties/repositories", "minItems", ""}: {accepted: []string{minimal}, rejected: "repositories: []\n"},
		{repositoryPointer, "required", "name"}: {
			accepted: []string{minimal},
			rejected: "repositories:\n  - general:\n      allow_auto_merge: true\n    security:\n      dependabot_alerts: true\n",
		},
		{repositoryPointer, "minProperties", ""}: {accepted: []string{minimal}, rejected: "repositories:\n  - name: owner/repo\n"},
		{repositoryPointer + "/properties/name", "pattern", ""}: {
			accepted: []string{"repositories:\n  - name: Owner-1/re.po_x\n    general:\n      allow_auto_merge: true\n"},
			rejected: "repositories:\n  - name: https://github.com/owner/repo\n    general:\n      allow_auto_merge: true\n",
		},
		{generalPointer, "minProperties", ""}: {accepted: []string{minimal}, rejected: repositoryHead + "    general: {}\n"},
		{generalPointer + "/properties/squash_merge_commit", "required", "title"}: {
			accepted: []string{general("      squash_merge_commit:\n        title: PR_TITLE\n        message: BLANK\n")},
			rejected: general("      squash_merge_commit:\n        message: BLANK\n"),
		},
		{generalPointer + "/properties/squash_merge_commit", "required", "message"}: {
			accepted: []string{general("      squash_merge_commit:\n        title: PR_TITLE\n        message: BLANK\n")},
			rejected: general("      squash_merge_commit:\n        title: PR_TITLE\n"),
		},
		{generalPointer + "/properties/merge_commit", "required", "title"}: {
			accepted: []string{general("      merge_commit:\n        title: MERGE_MESSAGE\n        message: PR_TITLE\n")},
			rejected: general("      merge_commit:\n        message: PR_TITLE\n"),
		},
		{generalPointer + "/properties/merge_commit", "required", "message"}: {
			accepted: []string{general("      merge_commit:\n        title: MERGE_MESSAGE\n        message: PR_TITLE\n")},
			rejected: general("      merge_commit:\n        title: PR_TITLE\n"),
		},
		{generalPointer + "/properties/description", "pattern", ""}: {
			// 空文字列、前後の空白、制御文字でない空白類 (U+00A0)、UTF-8 で 4 バイトの文字は受け付ける
			accepted: []string{
				general("      description: \"\"\n"),
				general("      description: \" padded \"\n"),
				general("      description: \"no\\u00a0break \\U0001F600\"\n"),
			},
			rejected: general("      description: \"a\\nb\"\n"),
		},
		{generalPointer + "/properties/topics", "maxItems", ""}:    {accepted: []string{topics(20)}, rejected: topics(21)},
		{generalPointer + "/properties/topics", "uniqueItems", ""}: {accepted: []string{general("      topics: [a, b]\n")}, rejected: general("      topics: [a, a]\n")},
		{generalPointer + "/properties/topics/items", "pattern", ""}: {
			// 50 文字、数字だけ、末尾のハイフン、続くハイフンは受け付ける
			accepted: []string{
				general("      topics: [" + strings.Repeat("a", 50) + "]\n"),
				general("      topics: [\"2026\", a-, a--b]\n"),
			},
			rejected: general("      topics: [Go]\n"),
		},
		{generalPointer + "/properties/default_branch", "minLength", ""}: {
			accepted: []string{general("      default_branch: feature/x\n")},
			rejected: general("      default_branch: \"\"\n"),
		},
		{actionsPointer, "minProperties", ""}: {accepted: []string{disabled}, rejected: repositoryHead + "    actions: {}\n"},
		{permissions, "minProperties", ""}:    {accepted: []string{disabled}, rejected: actions("      permissions: {}\n")},
		{selectedActionsPointer, "required", "github_owned_allowed"}: {
			accepted: []string{selectedActions("          github_owned_allowed: false\n          verified_allowed: false\n          patterns_allowed: []\n")},
			rejected: selectedActions("          verified_allowed: false\n          patterns_allowed: []\n"),
		},
		{selectedActionsPointer, "required", "verified_allowed"}: {
			accepted: []string{selectedActions("          github_owned_allowed: false\n          verified_allowed: false\n          patterns_allowed: []\n")},
			rejected: selectedActions("          github_owned_allowed: false\n          patterns_allowed: []\n"),
		},
		{selectedActionsPointer, "required", "patterns_allowed"}: {
			accepted: []string{selectedActions("          github_owned_allowed: false\n          verified_allowed: false\n          patterns_allowed: []\n")},
			rejected: selectedActions("          github_owned_allowed: false\n          verified_allowed: false\n"),
		},
		{selectedActionsPointer + "/properties/patterns_allowed", "uniqueItems", ""}: {
			// 大文字小文字だけが違うパターンは別の要素として受け付ける
			accepted: []string{patternsAllowed(`["actions/checkout@v7", "Actions/checkout@v7"]`)},
			rejected: patternsAllowed(`["actions/checkout@v7", "actions/checkout@v7"]`),
		},
		{selectedActionsPointer + "/properties/patterns_allowed/items", "minLength", ""}: {
			accepted: []string{patternsAllowed(`["*"]`)},
			rejected: patternsAllowed(`[""]`),
		},
		{actionsPointer + "/properties/workflow_permissions", "minProperties", ""}: {
			accepted: []string{actions("      workflow_permissions:\n        can_approve_pull_request_reviews: true\n")},
			rejected: actions("      workflow_permissions: {}\n"),
		},
		{actionsPointer + "/properties/access", "required", "access_level"}: {
			accepted: []string{actions("      access:\n        access_level: none\n")},
			rejected: actions("      access: {}\n"),
		},
		{actionsPointer + "/properties/fork_pr_contributor_approval", "required", "approval_policy"}: {
			accepted: []string{actions("      fork_pr_contributor_approval:\n        approval_policy: first_time_contributors\n")},
			rejected: actions("      fork_pr_contributor_approval: {}\n"),
		},
		{privateForkWorkflowsPointer, "required", "run_workflows_from_fork_pull_requests"}: {
			accepted: []string{privateForkWorkflows("run_workflows_from_fork_pull_requests", "send_write_tokens_to_workflows", "send_secrets_and_variables", "require_approval_for_fork_pr_workflows")},
			rejected: privateForkWorkflows("send_write_tokens_to_workflows", "send_secrets_and_variables", "require_approval_for_fork_pr_workflows"),
		},
		{privateForkWorkflowsPointer, "required", "send_write_tokens_to_workflows"}: {
			accepted: []string{privateForkWorkflows("run_workflows_from_fork_pull_requests", "send_write_tokens_to_workflows", "send_secrets_and_variables", "require_approval_for_fork_pr_workflows")},
			rejected: privateForkWorkflows("run_workflows_from_fork_pull_requests", "send_secrets_and_variables", "require_approval_for_fork_pr_workflows"),
		},
		{privateForkWorkflowsPointer, "required", "send_secrets_and_variables"}: {
			accepted: []string{privateForkWorkflows("run_workflows_from_fork_pull_requests", "send_write_tokens_to_workflows", "send_secrets_and_variables", "require_approval_for_fork_pr_workflows")},
			rejected: privateForkWorkflows("run_workflows_from_fork_pull_requests", "send_write_tokens_to_workflows", "require_approval_for_fork_pr_workflows"),
		},
		{privateForkWorkflowsPointer, "required", "require_approval_for_fork_pr_workflows"}: {
			accepted: []string{privateForkWorkflows("run_workflows_from_fork_pull_requests", "send_write_tokens_to_workflows", "send_secrets_and_variables", "require_approval_for_fork_pr_workflows")},
			rejected: privateForkWorkflows("run_workflows_from_fork_pull_requests", "send_write_tokens_to_workflows", "send_secrets_and_variables"),
		},
		{actionsPointer + "/properties/artifact_and_log_retention", "required", "days"}: {
			accepted: []string{retentionDays("1")},
			rejected: actions("      artifact_and_log_retention: {}\n"),
		},
		{actionsPointer + "/properties/artifact_and_log_retention/properties/days", "minimum", ""}: {
			// 上限はリポジトリごとに決まり、入力検証は確かめない
			accepted: []string{retentionDays("1"), retentionDays("401")},
			rejected: retentionDays("0"),
		},
		{oidcSubjectPointer, "required", "use_default"}: {
			accepted: []string{actions("      oidc_subject:\n        use_default: true\n")},
			rejected: actions("      oidc_subject:\n        use_immutable_subject: true\n"),
		},
		{oidcSubjectPointer + "/properties/include_claim_keys", "minItems", ""}: {accepted: []string{claimKeys("[repo]")}, rejected: claimKeys("[]")},
		{oidcSubjectPointer + "/properties/include_claim_keys", "uniqueItems", ""}: {
			// 大文字小文字だけが違う key は別の要素として受け付ける
			accepted: []string{claimKeys("[repo, Repo]")},
			rejected: claimKeys("[repo, repo]"),
		},
		{oidcSubjectPointer + "/properties/include_claim_keys/items", "pattern", ""}: {
			// 大文字、数字だけ、_ だけの key は受け付ける
			accepted: []string{claimKeys(`[job_workflow_ref, Repo, "2026", _]`)},
			rejected: claimKeys("[job-workflow]"),
		},
		{actionsPointer + "/properties/variables", "minItems", ""}: {accepted: []string{variable("name: A\n          value: x")}, rejected: actions("      variables: []\n")},
		{variablePointer, "required", "name"}:                      {accepted: []string{variable("name: A\n          value: x")}, rejected: variable("value: x")},
		// value は、state を書かない要素でだけ必須になる。state を書いた要素を受け付けることで、条件のない必須でないと分かる
		{variablePointer + "/if", "required", "state"}: {
			accepted: []string{variable("name: A\n          value: x"), variable("name: A\n          state: absent")},
			rejected: variable("name: A"),
		},
		{variablePointer + "/else", "required", "value"}: {
			accepted: []string{variable("name: A\n          value: x"), variable("name: A\n          state: absent")},
			rejected: variable("name: A"),
		},
		{variablePointer + "/properties/name", "pattern", ""}: {
			// _ だけの名前と、2 文字目以降の数字は受け付ける
			accepted: []string{variable("name: _\n          value: x"), variable("name: A1_B\n          value: x")},
			rejected: variable("name: deploy_target\n          value: x"),
		},
		{variablePointer + "/properties/value", "minLength", ""}: {
			accepted: []string{variable("name: A\n          value: \" \"")},
			rejected: variable("name: A\n          value: \"\""),
		},
		{securityPointer, "minProperties", ""}: {
			accepted: []string{security("      dependabot_alerts: false\n")},
			rejected: repositoryHead + "    security: {}\n",
		},
		{defaultSetupPointer, "minProperties", ""}: {
			accepted: []string{security("      code_scanning_default_setup:\n        state: not-configured\n")},
			rejected: security("      code_scanning_default_setup: {}\n"),
		},
		{defaultSetupPointer + "/properties/languages", "minItems", ""}: {accepted: []string{languages("[go]")}, rejected: languages("[]")},
		{defaultSetupPointer + "/properties/languages", "uniqueItems", ""}: {
			// 言語の名前は検証しないため、大文字小文字だけが違う名前は別の要素として受け付ける
			accepted: []string{languages("[go, Go]")},
			rejected: languages("[go, go]"),
		},
		{defaultSetupPointer + "/properties/languages/items", "minLength", ""}: {accepted: []string{languages("[c]")}, rejected: languages(`[""]`)},
		{repositoryPointer + "/properties/environments", "minItems", ""}:       {accepted: []string{environment("")}, rejected: repositoryHead + "    environments: []\n"},
		{environmentPointer, "required", "name"}: {
			accepted: []string{environment("")},
			rejected: repositoryHead + "    environments:\n      - wait_timer: 0\n",
		},
		{environmentPointer + "/properties/name", "pattern", ""}: {
			// 1 文字の名前と、途中の空白と / は受け付ける
			accepted: []string{environmentNamed("a"), environmentNamed(`"Deploy / staging"`)},
			rejected: environmentNamed(`"café"`),
		},
		{environmentPointer + "/properties/name", "maxLength", ""}: {
			accepted: []string{environmentNamed(strings.Repeat("a", 255))},
			rejected: environmentNamed(strings.Repeat("a", 256)),
		},
		{policyPointer, "required", "mode"}: {
			accepted: []string{environment("        deployment_branch_policy:\n          mode: all\n")},
			rejected: environment("        deployment_branch_policy:\n          patterns: []\n"),
		},
		{policyPointer + "/properties/patterns", "uniqueItems", ""}: {
			// type だけが違う組と、大文字小文字だけが違う名前は別の要素として受け付ける
			accepted: []string{
				patterns("[{type: branch, name: main}, {type: tag, name: main}]"),
				patterns("[{type: branch, name: main}, {type: branch, name: MAIN}]"),
			},
			rejected: patterns("[{type: branch, name: main}, {type: branch, name: main}]"),
		},
		{patternPointer, "required", "type"}: {accepted: []string{patterns("[{type: branch, name: main}]")}, rejected: patterns("[{name: main}]")},
		{patternPointer, "required", "name"}: {accepted: []string{patterns("[{type: branch, name: main}]")}, rejected: patterns("[{type: branch}]")},
		{patternPointer + "/properties/name", "pattern", ""}: {
			// / と * と、途中の ASCII 以外の空白 (U+00A0) は受け付ける
			accepted: []string{patterns(`[{type: branch, name: "release/*"}]`), patterns("[{type: branch, name: \"a\u00a0b\"}]")},
			rejected: patterns(`[{type: branch, name: "a b"}]`),
		},
		{reviewersPointer, "maxItems", ""}:                             {accepted: []string{reviewers(usersOf(1, 2, 3, 4, 5, 6))}, rejected: reviewers(usersOf(1, 2, 3, 4, 5, 6, 7))},
		{reviewersPointer, "uniqueItems", ""}:                          {accepted: []string{reviewers(usersOf(1, 2))}, rejected: reviewers(usersOf(1, 1))},
		{reviewersPointer + "/items", "required", "type"}:              {accepted: []string{reviewers(usersOf(1))}, rejected: reviewers("[{id: 1}]")},
		{reviewersPointer + "/items", "required", "id"}:                {accepted: []string{reviewers(usersOf(1))}, rejected: reviewers("[{type: User}]")},
		{reviewersPointer + "/items/properties/id", "minimum", ""}:     {accepted: []string{reviewers(usersOf(1))}, rejected: reviewers(usersOf(0))},
		{environmentPointer + "/properties/wait_timer", "minimum", ""}: {accepted: []string{waitTimer("0")}, rejected: waitTimer("-1")},
		{environmentPointer + "/properties/wait_timer", "maximum", ""}: {accepted: []string{waitTimer("43199")}, rejected: waitTimer("43200")},
		{environmentPointer + "/properties/variables", "minItems", ""}: {
			accepted: []string{environmentVariable("name: A\n            value: x")},
			rejected: environment("        variables: []\n"),
		},
		{environmentVariablePointer, "required", "name"}: {accepted: []string{environmentVariable("name: A\n            value: x")}, rejected: environmentVariable("value: x")},
		// value は、state を書かない要素でだけ必須になる。state を書いた要素を受け付けることで、条件のない必須でないと分かる
		{environmentVariablePointer + "/if", "required", "state"}: {
			accepted: []string{environmentVariable("name: A\n            value: x"), environmentVariable("name: A\n            state: absent")},
			rejected: environmentVariable("name: A"),
		},
		{environmentVariablePointer + "/else", "required", "value"}: {
			accepted: []string{environmentVariable("name: A\n            value: x"), environmentVariable("name: A\n            state: absent")},
			rejected: environmentVariable("name: A"),
		},
		{environmentVariablePointer + "/properties/name", "pattern", ""}: {
			// _ だけの名前と、2 文字目以降の数字は受け付ける
			accepted: []string{environmentVariable("name: _\n            value: x"), environmentVariable("name: A1_B\n            value: x")},
			rejected: environmentVariable("name: deploy_target\n            value: x"),
		},
		{environmentVariablePointer + "/properties/value", "minLength", ""}: {
			accepted: []string{environmentVariable("name: A\n            value: \" \"")},
			rejected: environmentVariable("name: A\n            value: \"\""),
		},
		{repositoryPointer + "/properties/rulesets", "minItems", ""}: {accepted: []string{ruleset}, rejected: repositoryHead + "    rulesets: []\n"},
		{rulesetPointer, "required", "name"}: {
			accepted: []string{ruleset},
			rejected: repositoryHead + "    rulesets:\n      - " + strings.Join(rulesetValue, "\n        ") + "\n",
		},
		// 5 つのキーは、state を書かない要素でだけ必須になる。state を書いた要素を受け付けることで、条件のない必須でないと分かる
		{rulesetPointer + "/if", "required", "state"}: {accepted: []string{ruleset, absentRuleset}, rejected: rulesetNamed("main")},
		{rulesetPointer + "/else", "required", "target"}: {
			accepted: []string{ruleset, absentRuleset},
			rejected: rulesetNamed("main", without(rulesetValue, "target")...),
		},
		{rulesetPointer + "/else", "required", "enforcement"}: {
			accepted: []string{ruleset, absentRuleset},
			rejected: rulesetNamed("main", without(rulesetValue, "enforcement")...),
		},
		{rulesetPointer + "/else", "required", "conditions"}: {
			accepted: []string{ruleset, absentRuleset},
			rejected: rulesetNamed("main", without(rulesetValue, "conditions")...),
		},
		{rulesetPointer + "/else", "required", "bypass_actors"}: {
			accepted: []string{ruleset, absentRuleset},
			rejected: rulesetNamed("main", without(rulesetValue, "bypass_actors")...),
		},
		{rulesetPointer + "/else", "required", "rules"}: {
			accepted: []string{ruleset, absentRuleset},
			rejected: rulesetNamed("main", without(rulesetValue, "rules")...),
		},
		{rulesetPointer + "/properties/name", "pattern", ""}: {
			// 1 文字の名前と、途中の空白、/、. は受け付ける
			accepted: []string{rulesetNamed("a", rulesetValue...), rulesetNamed(`"Release / v1.x"`, rulesetValue...)},
			rejected: rulesetNamed(`"café"`, rulesetValue...),
		},
		{rulesetPointer + "/properties/conditions", "required", "ref_name"}: {accepted: []string{ruleset}, rejected: rulesetWith("conditions: {}")},
		{refNamePointer, "required", "include"}:                             {accepted: []string{ruleset}, rejected: rulesetWith("conditions: {ref_name: {exclude: []}}")},
		{refNamePointer, "required", "exclude"}:                             {accepted: []string{ruleset}, rejected: rulesetWith("conditions: {ref_name: {include: []}}")},
		{refNamePointer + "/properties/include", "uniqueItems", ""}: {
			// 大文字小文字だけが違うパターンは別の要素として受け付ける
			accepted: []string{refNames("branch", "[refs/heads/main, refs/heads/MAIN]", "[]")},
			rejected: refNames("branch", "[refs/heads/main, refs/heads/main]", "[]"),
		},
		{refNamePointer + "/properties/exclude", "uniqueItems", ""}: {
			accepted: []string{refNames("branch", "[]", "[refs/heads/main, refs/heads/MAIN]")},
			rejected: refNames("branch", "[]", "[refs/heads/main, refs/heads/main]"),
		},
		{refNamePointer + "/properties/include/items", "pattern", ""}: {
			// target: branch と target: tag のどちらかで受け付けるパターンは、どれも受け付ける
			accepted: []string{
				refNames("branch", `["~DEFAULT_BRANCH", "~ALL", "refs/heads/release/*"]`, "[]"),
				refNames("tag", `["refs/tags/v*"]`, "[]"),
			},
			rejected: refNames("branch", "[main]", "[]"),
		},
		{refNamePointer + "/properties/exclude/items", "pattern", ""}: {
			accepted: []string{
				refNames("branch", "[]", `["~DEFAULT_BRANCH", "~ALL", "refs/heads/release/*"]`),
				refNames("tag", "[]", `["refs/tags/v*"]`),
			},
			rejected: refNames("branch", "[]", "[main]"),
		},
		{bypassActorPointer, "required", "actor_type"}: {
			accepted: []string{rulesetWith("bypass_actors: [{actor_type: RepositoryRole, actor_id: 5, bypass_mode: always}]"), rulesetWith("bypass_actors: [{actor_type: DeployKey, bypass_mode: always}]")},
			rejected: rulesetWith("bypass_actors: [{actor_id: 5, bypass_mode: always}]"),
		},
		{bypassActorPointer, "required", "bypass_mode"}: {
			accepted: []string{rulesetWith("bypass_actors: [{actor_type: RepositoryRole, actor_id: 5, bypass_mode: always}]")},
			rejected: rulesetWith("bypass_actors: [{actor_type: RepositoryRole, actor_id: 5}]"),
		},
		{bypassActorPointer + "/properties/actor_id", "minimum", ""}: {
			accepted: []string{rulesetWith("bypass_actors: [{actor_type: User, actor_id: 1, bypass_mode: always}]")},
			rejected: rulesetWith("bypass_actors: [{actor_type: User, actor_id: 0, bypass_mode: always}]"),
		},
		{rulePointer, "required", "type"}: {
			accepted: []string{rules("[{type: deletion}]")},
			rejected: rules("[{parameters: {required_deployment_environments: []}}]"),
		},
		{ruleBranchPointer(setting.RulesetRulePullRequest) + "/then", "required", "parameters"}: {
			accepted: []string{pullRequest(pullRequestParameters)},
			rejected: rules("[{type: pull_request}]"),
		},
		{ruleBranchPointer(setting.RulesetRuleRequiredStatusChecks) + "/then", "required", "parameters"}: {
			accepted: []string{statusChecks(statusChecksParameters)},
			rejected: rules("[{type: required_status_checks}]"),
		},
		{ruleBranchPointer(setting.RulesetRuleRequiredDeployments) + "/then", "required", "parameters"}: {
			accepted: []string{deploymentEnvironments("[]")},
			rejected: rules("[{type: required_deployments}]"),
		},
		{ruleBranchPointer(setting.RulesetRuleCodeScanning) + "/then", "required", "parameters"}: {
			accepted: []string{codeScanningTools("[" + flowMapping(codeScanningTool) + "]")},
			rejected: rules("[{type: code_scanning}]"),
		},
		{pullRequestPointer, "required", "required_approving_review_count"}: {
			accepted: []string{pullRequest(pullRequestParameters)},
			rejected: pullRequest(without(pullRequestParameters, "required_approving_review_count")),
		},
		{pullRequestPointer, "required", "dismiss_stale_reviews_on_push"}: {
			accepted: []string{pullRequest(pullRequestParameters)},
			rejected: pullRequest(without(pullRequestParameters, "dismiss_stale_reviews_on_push")),
		},
		{pullRequestPointer, "required", "require_code_owner_review"}: {
			accepted: []string{pullRequest(pullRequestParameters)},
			rejected: pullRequest(without(pullRequestParameters, "require_code_owner_review")),
		},
		{pullRequestPointer, "required", "require_last_push_approval"}: {
			accepted: []string{pullRequest(pullRequestParameters)},
			rejected: pullRequest(without(pullRequestParameters, "require_last_push_approval")),
		},
		{pullRequestPointer, "required", "required_review_thread_resolution"}: {
			accepted: []string{pullRequest(pullRequestParameters)},
			rejected: pullRequest(without(pullRequestParameters, "required_review_thread_resolution")),
		},
		{pullRequestPointer, "required", "allowed_merge_methods"}: {
			accepted: []string{pullRequest(pullRequestParameters)},
			rejected: pullRequest(without(pullRequestParameters, "allowed_merge_methods")),
		},
		{pullRequestPointer, "required", "require_extra_approval_for_unattributed_changes"}: {
			accepted: []string{pullRequest(pullRequestParameters)},
			rejected: pullRequest(without(pullRequestParameters, "require_extra_approval_for_unattributed_changes")),
		},
		{pullRequestPointer + "/properties/required_approving_review_count", "minimum", ""}: {
			accepted: []string{pullRequest(replaced(pullRequestParameters, "required_approving_review_count: 0"))},
			rejected: pullRequest(replaced(pullRequestParameters, "required_approving_review_count: -1")),
		},
		{pullRequestPointer + "/properties/required_approving_review_count", "maximum", ""}: {
			accepted: []string{pullRequest(replaced(pullRequestParameters, "required_approving_review_count: 10"))},
			rejected: pullRequest(replaced(pullRequestParameters, "required_approving_review_count: 11")),
		},
		{pullRequestPointer + "/properties/allowed_merge_methods", "minItems", ""}: {
			accepted: []string{pullRequest(replaced(pullRequestParameters, "allowed_merge_methods: [merge]"))},
			rejected: pullRequest(replaced(pullRequestParameters, "allowed_merge_methods: []")),
		},
		{pullRequestPointer + "/properties/allowed_merge_methods", "uniqueItems", ""}: {
			accepted: []string{pullRequest(replaced(pullRequestParameters, "allowed_merge_methods: [merge, squash, rebase]"))},
			rejected: pullRequest(replaced(pullRequestParameters, "allowed_merge_methods: [merge, merge]")),
		},
		{statusChecksPointer, "required", "required_status_checks"}: {
			accepted: []string{statusChecks(statusChecksParameters)},
			rejected: statusChecks(without(statusChecksParameters, "required_status_checks")),
		},
		{statusChecksPointer, "required", "strict_required_status_checks_policy"}: {
			accepted: []string{statusChecks(statusChecksParameters)},
			rejected: statusChecks(without(statusChecksParameters, "strict_required_status_checks_policy")),
		},
		{statusChecksPointer, "required", "do_not_enforce_on_create"}: {
			accepted: []string{statusChecks(statusChecksParameters)},
			rejected: statusChecks(without(statusChecksParameters, "do_not_enforce_on_create")),
		},
		{statusChecksPointer + "/properties/required_status_checks", "uniqueItems", ""}: {
			// integration_id の有無だけが違うチェックと、大文字小文字だけが違う context は別の要素として受け付ける
			accepted: []string{
				requiredStatusChecks("[{context: test}, {context: test, integration_id: 1}]"),
				requiredStatusChecks("[{context: test}, {context: Test}]"),
			},
			rejected: requiredStatusChecks("[{context: test}, {context: test}]"),
		},
		{statusCheckPointer, "required", "context"}: {
			accepted: []string{requiredStatusChecks("[{context: test}]")},
			rejected: requiredStatusChecks("[{integration_id: 1}]"),
		},
		{statusCheckPointer + "/properties/context", "minLength", ""}: {
			accepted: []string{requiredStatusChecks(`[{context: " "}]`)},
			rejected: requiredStatusChecks(`[{context: ""}]`),
		},
		{statusCheckPointer + "/properties/integration_id", "minimum", ""}: {
			accepted: []string{requiredStatusChecks("[{context: test, integration_id: 1}]")},
			rejected: requiredStatusChecks("[{context: test, integration_id: 0}]"),
		},
		{deploymentsPointer, "required", "required_deployment_environments"}: {
			accepted: []string{deploymentEnvironments("[]")},
			rejected: rules("[{type: required_deployments, parameters: {}}]"),
		},
		{deploymentsPointer + "/properties/required_deployment_environments", "uniqueItems", ""}: {
			// 大文字小文字だけが違う名前は別の要素として受け付ける
			accepted: []string{deploymentEnvironments("[staging, Staging]")},
			rejected: deploymentEnvironments("[staging, staging]"),
		},
		{deploymentsPointer + "/properties/required_deployment_environments/items", "pattern", ""}: {
			// 1 文字の名前と、途中の空白と / は受け付ける
			accepted: []string{deploymentEnvironments(`[a, "Deploy / staging"]`)},
			rejected: deploymentEnvironments(`["café"]`),
		},
		{deploymentsPointer + "/properties/required_deployment_environments/items", "maxLength", ""}: {
			accepted: []string{deploymentEnvironments("[" + strings.Repeat("a", 255) + "]")},
			rejected: deploymentEnvironments("[" + strings.Repeat("a", 256) + "]"),
		},
		{codeScanningPointer, "required", "code_scanning_tools"}: {
			accepted: []string{codeScanningTools("[" + flowMapping(codeScanningTool) + "]")},
			rejected: rules("[{type: code_scanning, parameters: {}}]"),
		},
		{codeScanningPointer + "/properties/code_scanning_tools", "minItems", ""}: {
			accepted: []string{codeScanningTools("[" + flowMapping(codeScanningTool) + "]")},
			rejected: codeScanningTools("[]"),
		},
		{codeScanningToolPointer, "required", "tool"}: {
			accepted: []string{codeScanningTools("[" + flowMapping(codeScanningTool) + "]")},
			rejected: codeScanningTools("[" + flowMapping(without(codeScanningTool, "tool")) + "]"),
		},
		{codeScanningToolPointer, "required", "alerts_threshold"}: {
			accepted: []string{codeScanningTools("[" + flowMapping(codeScanningTool) + "]")},
			rejected: codeScanningTools("[" + flowMapping(without(codeScanningTool, "alerts_threshold")) + "]"),
		},
		{codeScanningToolPointer, "required", "security_alerts_threshold"}: {
			accepted: []string{codeScanningTools("[" + flowMapping(codeScanningTool) + "]")},
			rejected: codeScanningTools("[" + flowMapping(without(codeScanningTool, "security_alerts_threshold")) + "]"),
		},
		{codeScanningToolPointer + "/properties/tool", "minLength", ""}: {
			accepted: []string{codeScanningTools("[" + flowMapping(replaced(codeScanningTool, `tool: " "`)) + "]")},
			rejected: codeScanningTools("[" + flowMapping(replaced(codeScanningTool, `tool: ""`)) + "]"),
		},
	}
	schema := resolvedSchema(t, schemaDocument(t))
	nodes := schemaNodes(schemaDocument(t))
	// ルール型の条件は、then だけを持つため、緩めると then が当たる値が増えて拒否が増える。
	// 制約を外した Schema が拒否の例を受け付けることでは確かめられないため、枝の全体を RuleBranchesMatchRuleTypes が比べる
	var ruleTypeConditions []string
	for _, ruleType := range setting.RulesetRuleTypes() {
		ruleTypeConditions = append(ruleTypeConditions, ruleBranchPointer(ruleType)+"/if")
	}
	for pointer, node := range nodes {
		if slices.Contains(ruleTypeConditions, pointer) {
			continue
		}
		for _, keyword := range constraintKeywords {
			value, ok := node[keyword]
			if !ok {
				continue
			}
			keys := []string{""}
			if keyword == "required" {
				keys = nil
				for _, key := range value.([]any) {
					keys = append(keys, fmt.Sprint(key))
				}
			}
			for _, key := range keys {
				constraint := schemaConstraint{pointer, keyword, key}
				t.Run(strings.TrimSpace("#"+pointer+" "+keyword+" "+key), func(t *testing.T) {
					example, ok := examples[constraint]
					if !ok {
						t.Fatalf("no example for the constraint; add a boundary example reco accepts and an example both reject")
					}
					for _, src := range example.accepted {
						if _, err := parse([]byte(src)); err != nil {
							t.Errorf("parse(%q) error = %v, want accepted", src, err)
						}
						if err := schema.Validate(schemaInstance(t, src)); err != nil {
							t.Errorf("the schema rejects %q, which reco accepts: %v", src, err)
						}
					}
					if _, err := parse([]byte(example.rejected)); err == nil {
						t.Errorf("parse(%q) accepted, want rejected", example.rejected)
					}
					if schema.Validate(schemaInstance(t, example.rejected)) == nil {
						t.Errorf("the schema accepts %q, want rejected", example.rejected)
					}
					loosened := schemaDocument(t)
					loosenedNode := schemaNodes(loosened)[pointer]
					if key == "" {
						delete(loosenedNode, keyword)
					} else {
						loosenedNode[keyword] = slices.DeleteFunc(loosenedNode[keyword].([]any), func(k any) bool { return k == key })
					}
					if err := resolvedSchema(t, loosened).Validate(schemaInstance(t, example.rejected)); err != nil {
						t.Errorf("the schema without the constraint still rejects %q, want the example to break only this constraint: %v", example.rejected, err)
					}
				})
			}
		}
	}
	for _, constraint := range slices.SortedFunc(maps.Keys(examples), func(a, b schemaConstraint) int {
		return strings.Compare(a.pointer+" "+a.keyword+" "+a.key, b.pointer+" "+b.keyword+" "+b.key)
	}) {
		value, ok := nodes[constraint.pointer][constraint.keyword]
		if ok && constraint.key != "" {
			required, _ := value.([]any)
			ok = slices.Contains(required, any(constraint.key))
		}
		if !ok {
			t.Errorf("example for %s at #%s, which the schema does not have", strings.TrimSpace(constraint.keyword+" "+constraint.key), constraint.pointer)
		}
	}
}

// TestConfigurationSchema_RejectsRepresentativeMistakes は、reco が拒否する代表的な誤りを、Schema も拒否することを確かめる。
// general の入力は、受け付ける minimal の allow_auto_merge の行だけを変える。整数の入力は、受け付ける days: 1 の値だけを変える。
func TestConfigurationSchema_RejectsRepresentativeMistakes(t *testing.T) {
	general := func(line string) string { return strings.Replace(minimal, "allow_auto_merge: true", line, 1) }
	cases := []struct {
		name string
		src  string
	}{
		{name: "unknown key is rejected", src: general("allow_auto_merg: true")},
		{name: "quoted boolean is rejected as a type mistake", src: general(`allow_auto_merge: "true"`)},
		{name: "null is rejected", src: general("allow_auto_merge: ~")},
		{name: "value outside the enumeration is rejected", src: general("pull_request_creation_policy: everyone")},
		{name: "fraction is rejected where an integer is required", src: repositoryHead + "    actions:\n      artifact_and_log_retention:\n        days: 1.5\n"},
	}
	schema := resolvedSchema(t, schemaDocument(t))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parse([]byte(tc.src)); err == nil {
				t.Fatalf("parse(%q) accepted, want rejected", tc.src)
			}
			if schema.Validate(schemaInstance(t, tc.src)) == nil {
				t.Errorf("the schema accepts %q, want rejected", tc.src)
			}
		})
	}
}

// configurationSection は、特性テストの場面のファイルにある設定ファイルの節。次の節の見出しか、ファイルの終わりまでが中身である。
var configurationSection = regexp.MustCompile(`(?ms)^-- reco\.yaml --\n(.*?)(?:^-- .+ --\n|\z)`)

// TestConfigurationSchema_AcceptsCharacterizationDeclarations は、特性テストの場面が宣言する設定ファイルを、reco と Schema の両方が受け付けることを確かめる。
func TestConfigurationSchema_AcceptsCharacterizationDeclarations(t *testing.T) {
	files, err := filepath.Glob("../../cmd/testdata/characterization/*.txt")
	if err != nil || len(files) == 0 {
		t.Fatalf("find the characterization scenarios: %v (found %d)", err, len(files))
	}
	schema := resolvedSchema(t, schemaDocument(t))
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("read %s: %v", file, err)
			}
			section := configurationSection.FindStringSubmatch(string(data))
			if section == nil {
				t.Fatal("the scenario has no reco.yaml section")
			}
			if _, err := parse([]byte(section[1])); err != nil {
				t.Fatalf("parse() error = %v, want the declaration accepted", err)
			}
			if err := schema.Validate(schemaInstance(t, section[1])); err != nil {
				t.Errorf("the schema rejects a declaration that reco accepts: %v", err)
			}
		})
	}
}

// resolvedSchema は、doc を検証に使えるスキーマにする。
func resolvedSchema(t *testing.T, doc map[string]any) *jsonschema.Resolved {
	t.Helper()
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("encode the schema: %v", err)
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("decode the schema: %v", err)
	}
	rs, err := s.Resolve(nil)
	if err != nil {
		t.Fatalf("resolve the schema: %v", err)
	}
	return rs
}

// schemaInstance は、YAML の src を、Schema で検証する JSON の値にする。エディターが YAML を JSON の値として検証するのと同じ形にするため、JSON を経る。
func schemaInstance(t *testing.T, src string) any {
	t.Helper()
	var v any
	if err := yaml.Unmarshal([]byte(src), &v); err != nil {
		t.Fatalf("decode YAML %q: %v", src, err)
	}
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode YAML %q as JSON: %v", src, err)
	}
	var instance any
	if err := json.Unmarshal(data, &instance); err != nil {
		t.Fatalf("decode JSON of %q: %v", src, err)
	}
	return instance
}
