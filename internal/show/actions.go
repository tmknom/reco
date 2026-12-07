package show

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// writeActionsPermissions は actions.permissions を書く。
func writeActionsPermissions(b *strings.Builder, observed observation.Result) {
	fmt.Fprintf(b, "      permissions:\n        enabled: %t\n", repositoryValue(observed, setting.ActionsEnabled).Bool())
	allowed := observation.Convert(repositorySetting(observed, setting.AllowedActions), setting.Value.AllowedActionsPolicy)
	if policy, ok := allowed.Value(); ok {
		fmt.Fprintf(b, "        allowed_actions: %s\n", policy)
	} else {
		writeUnavailableAllowedActions(b, allowed.UnavailableReason())
	}
	selected := observation.Convert(repositorySetting(observed, setting.SelectedActions), setting.Value.SelectedActionsCriteria)
	if criteria, ok := selected.Value(); ok {
		fmt.Fprintf(b, "        selected_actions:\n          github_owned_allowed: %t\n          verified_allowed: %t\n",
			criteria.GitHubOwnedAllowed, criteria.VerifiedAllowed)
		writePatternsAllowed(b, criteria.PatternsAllowed)
	} else {
		writeUnavailableSelectedActions(b, selected.UnavailableReason(), allowed)
	}
	shaPinningRequired := observation.Convert(repositorySetting(observed, setting.SHAPinningRequired), setting.Value.Bool)
	if required, ok := shaPinningRequired.Value(); ok {
		fmt.Fprintf(b, "        sha_pinning_required: %t\n", required)
	} else {
		writeUnavailableSHAPinningRequired(b, shaPinningRequired.UnavailableReason())
	}
}

// writeUnavailableAllowedActions は、観測不能の Actions 許可ポリシーを、理由 reason に応じて書く。
// Actions が無効なら、その状態が enabled の行から分かるため、行を示さない。知らない値と、値が返らなかったときは、行をコメントにする。
// ほかの理由はこの設定に当たらず、行を黙って省かないよう止まる。
func writeUnavailableAllowedActions(b *strings.Builder, reason observation.UnavailableReason) {
	switch reason {
	case observation.UpperSettingState(setting.ActionsEnabled):
	case observation.UnverifiableUnknownValue:
		fmt.Fprintf(b, "        # allowed_actions: %s\n", unknownValueText)
	case observation.UnverifiableNotReturned:
		fmt.Fprintf(b, "        # allowed_actions: %s\n", notReturnedText)
	default:
		invariant.Violated[struct{}]("show: undefined unavailable reason %v for allowed_actions", reason)
	}
}

// writePatternsAllowed は patterns_allowed を、空なら [] で、そうでなければ一行に一つずつ書く。
func writePatternsAllowed(b *strings.Builder, patterns []string) {
	if len(patterns) == 0 {
		b.WriteString("          patterns_allowed: []\n")
		return
	}
	b.WriteString("          patterns_allowed:\n")
	for _, pattern := range patterns {
		fmt.Fprintf(b, "            - %s\n", quote(pattern))
	}
}

// writeUnavailableSelectedActions は、観測不能の選択方式の Actions 許可条件を、理由 reason と、観測したポリシー allowed に応じて書く (Actions の設計の観測)。
// Actions の無効、selected でないポリシー、ポリシーから引き継いだ理由は、ほかの行から分かるため、行を示さない。
// ポリシーを観測できていて値が返らなかったのは、この設定の取得の応答のため、行をコメントにする。
// ほかの理由はこの設定に当たらず、行を黙って省かないよう止まる。
func writeUnavailableSelectedActions(b *strings.Builder, reason observation.UnavailableReason, allowed observation.SettingObservation[setting.AllowedActionsPolicy]) {
	switch reason {
	case observation.UpperSettingState(setting.ActionsEnabled), observation.UpperSettingState(setting.AllowedActions), observation.UnverifiableUnknownValue:
	case observation.UnverifiableNotReturned:
		if _, policyObserved := allowed.Value(); policyObserved {
			fmt.Fprintf(b, "        # selected_actions: %s\n", notReturnedText)
		}
	default:
		invariant.Violated[struct{}]("show: undefined unavailable reason %v for selected_actions", reason)
	}
}

// writeUnavailableSHAPinningRequired は、観測不能の sha_pinning_required を、理由 reason に応じて書く (Actions の設計の観測)。
// Actions が無効なら、その状態が enabled の行から分かるため、行を示さない。値が返らなかったときは、行をコメントにする。
// ほかの理由はこの設定に当たらず、行を黙って省かないよう止まる。
func writeUnavailableSHAPinningRequired(b *strings.Builder, reason observation.UnavailableReason) {
	switch reason {
	case observation.UpperSettingState(setting.ActionsEnabled):
	case observation.UnverifiableNotReturned:
		fmt.Fprintf(b, "        # sha_pinning_required: %s\n", notReturnedText)
	default:
		invariant.Violated[struct{}]("show: undefined unavailable reason %v for sha_pinning_required", reason)
	}
}

// writeWorkflowPermissions は actions.workflow_permissions を書く。
func writeWorkflowPermissions(b *strings.Builder, observed observation.Result) {
	b.WriteString("      workflow_permissions:\n")
	defaultWorkflowPermissions := observation.Convert(repositorySetting(observed, setting.DefaultWorkflowPermissions), setting.Value.PermissionLevel)
	if level, ok := defaultWorkflowPermissions.Value(); ok {
		fmt.Fprintf(b, "        default_workflow_permissions: %s\n", level)
	} else {
		requireUnknownValue("default_workflow_permissions", defaultWorkflowPermissions.UnavailableReason())
		fmt.Fprintf(b, "        # default_workflow_permissions: %s\n", unknownValueText)
	}
	fmt.Fprintf(b, "        can_approve_pull_request_reviews: %t\n", repositoryValue(observed, setting.CanApprovePullRequestReviews).Bool())
}

// writeActionsAccess は actions.access を書く。
// 公開と知らない値以外の理由はこの設定に当たらず、それらの文言で黙って示さないよう止まる。
func writeActionsAccess(b *strings.Builder, observed observation.Result) {
	accessLevel := observation.Convert(repositorySetting(observed, setting.ActionsAccessLevel), setting.Value.AccessLevel)
	if level, ok := accessLevel.Value(); ok {
		fmt.Fprintf(b, "      access:\n        access_level: %s\n", level)
		return
	}
	switch reason := accessLevel.UnavailableReason(); reason {
	case observation.RepositoryVisibility(observation.VisibilityPublic):
		fmt.Fprintf(b, "      # access:\n      #   access_level: %s\n", publicRepositoryText)
	case observation.UnverifiableUnknownValue:
		fmt.Fprintf(b, "      # access:\n      #   access_level: %s\n", unknownValueText)
	default:
		invariant.Violated[struct{}]("show: undefined unavailable reason %v for access_level", reason)
	}
}

// writeForkPullRequestApproval は actions.fork_pr_contributor_approval を書く。
// 観測不能なら、設定のない空のマッピングを残さないよう、まとまりごとコメントにする。
// 非公開と知らない値以外の理由はこの設定に当たらず、それらの文言で黙って示さないよう止まる。
func writeForkPullRequestApproval(b *strings.Builder, observed observation.Result) {
	approvalPolicy := observation.Convert(repositorySetting(observed, setting.ForkPullRequestApproval), setting.Value.ForkPullRequestApprovalPolicy)
	if policy, ok := approvalPolicy.Value(); ok {
		fmt.Fprintf(b, "      fork_pr_contributor_approval:\n        approval_policy: %s\n", policy)
		return
	}
	switch reason := approvalPolicy.UnavailableReason(); reason {
	case observation.RepositoryVisibility(observation.VisibilityPrivate):
		fmt.Fprintf(b, "      # fork_pr_contributor_approval:\n      #   approval_policy: %s\n", privateRepositoryText)
	case observation.UnverifiableUnknownValue:
		fmt.Fprintf(b, "      # fork_pr_contributor_approval:\n      #   approval_policy: %s\n", unknownValueText)
	default:
		invariant.Violated[struct{}]("show: undefined unavailable reason %v for approval_policy", reason)
	}
}

// writePrivateForkPullRequestWorkflows は actions.fork_pr_workflows_private_repos を書く。
// 公開以外の理由はこの設定に当たらず、その文言で黙って示さないよう止まる。
func writePrivateForkPullRequestWorkflows(b *strings.Builder, observed observation.Result) {
	workflows := observation.Convert(repositorySetting(observed, setting.PrivateForkPullRequestWorkflows), setting.Value.PrivateForkPullRequestWorkflowConditions)
	if conditions, ok := workflows.Value(); ok {
		fmt.Fprintf(b, "      fork_pr_workflows_private_repos:\n"+
			"        run_workflows_from_fork_pull_requests: %t\n        send_write_tokens_to_workflows: %t\n"+
			"        send_secrets_and_variables: %t\n        require_approval_for_fork_pr_workflows: %t\n",
			conditions.RunWorkflowsFromForkPullRequests, conditions.SendWriteTokensToWorkflows,
			conditions.SendSecretsAndVariables, conditions.RequireApprovalForForkPullRequestWorkflows)
		return
	}
	if reason := workflows.UnavailableReason(); reason != observation.RepositoryVisibility(observation.VisibilityPublic) {
		invariant.Violated[struct{}]("show: undefined unavailable reason %v for fork_pr_workflows_private_repos", reason)
	}
	fmt.Fprintf(b, "      # fork_pr_workflows_private_repos: %s\n", publicRepositoryText)
}

// writeRetention は actions.artifact_and_log_retention を書く。
// 上限は設定宣言に書けない値のため、値の位置ではなく行末のコメントに書く。
func writeRetention(b *strings.Builder, observed observation.Result) {
	fmt.Fprintf(b, "      artifact_and_log_retention:\n        days: %d # maximum allowed: %d\n",
		repositoryValue(observed, setting.RetentionDays).RetentionDays(), observed.MaximumAllowed(setting.RepositorySettingUnit(setting.RetentionDays)))
}
