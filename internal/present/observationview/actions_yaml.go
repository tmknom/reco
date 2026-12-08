package observationview

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// writeActionsPermissions は actions.permissions を書く。
func writeActionsPermissions(b *strings.Builder, observed observation.Result) {
	b.WriteString(mappingLine("      ", setting.ActionsPermissionsMappingKey))
	b.WriteString(boolKeyLine("        ", setting.ActionsEnabled, repositoryValue(observed, setting.ActionsEnabled).Bool()))
	allowed := observation.Convert(repositorySetting(observed, setting.AllowedActions), setting.Value.AllowedActionsPolicy)
	if policy, ok := allowed.Value(); ok {
		b.WriteString(keyLine("        ", setting.AllowedActions, string(policy)))
	} else {
		writeUnavailableAllowedActions(b, allowed.UnavailableReason())
	}
	selected := observation.Convert(repositorySetting(observed, setting.SelectedActions), setting.Value.SelectedActionsCriteria)
	if criteria, ok := selected.Value(); ok {
		b.WriteString(mappingLine("        ", setting.SelectedActions.DeclaredKeyName()))
		fmt.Fprintf(b, "          github_owned_allowed: %t\n          verified_allowed: %t\n", criteria.GitHubOwnedAllowed, criteria.VerifiedAllowed)
		writePatternsAllowed(b, criteria.PatternsAllowed)
	} else {
		writeUnavailableSelectedActions(b, selected.UnavailableReason(), allowed)
	}
	shaPinningRequired := observation.Convert(repositorySetting(observed, setting.SHAPinningRequired), setting.Value.Bool)
	if required, ok := shaPinningRequired.Value(); ok {
		b.WriteString(boolKeyLine("        ", setting.SHAPinningRequired, required))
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
		b.WriteString(commentedKeyLine("        ", setting.AllowedActions, unknownValueText))
	case observation.UnverifiableNotReturned:
		b.WriteString(commentedKeyLine("        ", setting.AllowedActions, notReturnedText))
	default:
		invariant.Violated[struct{}]("observationview: undefined unavailable reason %v for %s", reason, setting.AllowedActions)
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
			b.WriteString(commentedKeyLine("        ", setting.SelectedActions, notReturnedText))
		}
	default:
		invariant.Violated[struct{}]("observationview: undefined unavailable reason %v for %s", reason, setting.SelectedActions)
	}
}

// writeUnavailableSHAPinningRequired は、観測不能の sha_pinning_required を、理由 reason に応じて書く (Actions の設計の観測)。
// Actions が無効なら、その状態が enabled の行から分かるため、行を示さない。値が返らなかったときは、行をコメントにする。
// ほかの理由はこの設定に当たらず、行を黙って省かないよう止まる。
func writeUnavailableSHAPinningRequired(b *strings.Builder, reason observation.UnavailableReason) {
	switch reason {
	case observation.UpperSettingState(setting.ActionsEnabled):
	case observation.UnverifiableNotReturned:
		b.WriteString(commentedKeyLine("        ", setting.SHAPinningRequired, notReturnedText))
	default:
		invariant.Violated[struct{}]("observationview: undefined unavailable reason %v for %s", reason, setting.SHAPinningRequired)
	}
}

// writeWorkflowPermissions は actions.workflow_permissions を書く。
func writeWorkflowPermissions(b *strings.Builder, observed observation.Result) {
	b.WriteString(mappingLine("      ", setting.WorkflowPermissionsMappingKey))
	defaultWorkflowPermissions := observation.Convert(repositorySetting(observed, setting.DefaultWorkflowPermissions), setting.Value.PermissionLevel)
	if level, ok := defaultWorkflowPermissions.Value(); ok {
		b.WriteString(keyLine("        ", setting.DefaultWorkflowPermissions, string(level)))
	} else {
		requireUnknownValue(setting.DefaultWorkflowPermissions, defaultWorkflowPermissions.UnavailableReason())
		b.WriteString(commentedKeyLine("        ", setting.DefaultWorkflowPermissions, unknownValueText))
	}
	b.WriteString(boolKeyLine("        ", setting.CanApprovePullRequestReviews, repositoryValue(observed, setting.CanApprovePullRequestReviews).Bool()))
}

// writeActionsAccess は actions.access を書く。
// 公開と知らない値以外の理由はこの設定に当たらず、それらの文言で黙って示さないよう止まる。
func writeActionsAccess(b *strings.Builder, observed observation.Result) {
	accessLevel := observation.Convert(repositorySetting(observed, setting.ActionsAccessLevel), setting.Value.AccessLevel)
	if level, ok := accessLevel.Value(); ok {
		b.WriteString(mappingLine("      ", setting.ActionsAccessMappingKey))
		b.WriteString(keyLine("        ", setting.ActionsAccessLevel, string(level)))
		return
	}
	switch reason := accessLevel.UnavailableReason(); reason {
	case observation.RepositoryVisibility(repository.VisibilityPublic):
		b.WriteString(mappingLine("      # ", setting.ActionsAccessMappingKey))
		b.WriteString(keyLine("      #   ", setting.ActionsAccessLevel, publicRepositoryText))
	case observation.UnverifiableUnknownValue:
		b.WriteString(mappingLine("      # ", setting.ActionsAccessMappingKey))
		b.WriteString(keyLine("      #   ", setting.ActionsAccessLevel, unknownValueText))
	default:
		invariant.Violated[struct{}]("observationview: undefined unavailable reason %v for %s", reason, setting.ActionsAccessLevel)
	}
}

// writeForkPullRequestApproval は actions.fork_pr_contributor_approval を書く。
// 観測不能なら、設定のない空のマッピングを残さないよう、まとまりごとコメントにする。
// 非公開と知らない値以外の理由はこの設定に当たらず、それらの文言で黙って示さないよう止まる。
func writeForkPullRequestApproval(b *strings.Builder, observed observation.Result) {
	approvalPolicy := observation.Convert(repositorySetting(observed, setting.ForkPullRequestApproval), setting.Value.ForkPullRequestApprovalPolicy)
	if policy, ok := approvalPolicy.Value(); ok {
		b.WriteString(mappingLine("      ", setting.ForkPullRequestApprovalMappingKey))
		b.WriteString(keyLine("        ", setting.ForkPullRequestApproval, string(policy)))
		return
	}
	switch reason := approvalPolicy.UnavailableReason(); reason {
	case observation.RepositoryVisibility(repository.VisibilityPrivate):
		b.WriteString(mappingLine("      # ", setting.ForkPullRequestApprovalMappingKey))
		b.WriteString(keyLine("      #   ", setting.ForkPullRequestApproval, privateRepositoryText))
	case observation.UnverifiableUnknownValue:
		b.WriteString(mappingLine("      # ", setting.ForkPullRequestApprovalMappingKey))
		b.WriteString(keyLine("      #   ", setting.ForkPullRequestApproval, unknownValueText))
	default:
		invariant.Violated[struct{}]("observationview: undefined unavailable reason %v for %s", reason, setting.ForkPullRequestApproval)
	}
}

// writePrivateForkPullRequestWorkflows は actions.fork_pr_workflows_private_repos を書く。
// 公開以外の理由はこの設定に当たらず、その文言で黙って示さないよう止まる。
func writePrivateForkPullRequestWorkflows(b *strings.Builder, observed observation.Result) {
	workflows := observation.Convert(repositorySetting(observed, setting.PrivateForkPullRequestWorkflows), setting.Value.PrivateForkPullRequestWorkflowConditions)
	if conditions, ok := workflows.Value(); ok {
		b.WriteString(mappingLine("      ", setting.PrivateForkPullRequestWorkflows.DeclaredKeyName()))
		fmt.Fprintf(b, "        run_workflows_from_fork_pull_requests: %t\n        send_write_tokens_to_workflows: %t\n"+
			"        send_secrets_and_variables: %t\n        require_approval_for_fork_pr_workflows: %t\n",
			conditions.RunWorkflowsFromForkPullRequests, conditions.SendWriteTokensToWorkflows,
			conditions.SendSecretsAndVariables, conditions.RequireApprovalForForkPullRequestWorkflows)
		return
	}
	if reason := workflows.UnavailableReason(); reason != observation.RepositoryVisibility(repository.VisibilityPublic) {
		invariant.Violated[struct{}]("observationview: undefined unavailable reason %v for %s", reason, setting.PrivateForkPullRequestWorkflows)
	}
	b.WriteString(commentedKeyLine("      ", setting.PrivateForkPullRequestWorkflows, publicRepositoryText))
}

// writeRetention は actions.artifact_and_log_retention を書く。
// 上限は設定宣言に書けない値のため、値の位置ではなく行末のコメントに書く。
func writeRetention(b *strings.Builder, observed observation.Result) {
	b.WriteString(mappingLine("      ", setting.RetentionMappingKey))
	fmt.Fprintf(b, "        %s: %d # maximum allowed: %d\n", setting.RetentionDays.DeclaredKeyName(),
		repositoryValue(observed, setting.RetentionDays).RetentionDays(), observed.MaximumAllowed(setting.RepositorySettingUnit(setting.RetentionDays)))
}
