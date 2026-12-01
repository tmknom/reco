package github

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// UpdateEndpoint は、GitHub が更新要求を受け付ける単位である更新エンドポイント。
type UpdateEndpoint int

// ゼロ値を定義済みの更新エンドポイントと取り違えないよう 1 から始める。
const (
	RepositoryEndpoint UpdateEndpoint = iota + 1
	WorkflowPermissionsEndpoint
	ActionsPermissionsEndpoint
	SelectedActionsEndpoint
	ActionsAccessEndpoint
	ForkPullRequestApprovalEndpoint
	PrivateForkPullRequestWorkflowsEndpoint
	RetentionEndpoint
	OIDCSubjectEndpoint
	DependabotAlertsEndpoint
	DependabotSecurityUpdatesEndpoint
	PrivateVulnerabilityReportingEndpoint
	CodeScanningDefaultSetupEndpoint
	TopicsEndpoint
)

// ObservedSettings は、e で reco が観測する設定を返す。
// 更新要求を送らない設定も更新操作の影響を受け得るため、更新要求を持つ設定とは別に持つ。
func (e UpdateEndpoint) ObservedSettings() []setting.Key {
	switch e {
	case RepositoryEndpoint:
		return []setting.Key{
			setting.DeleteBranchOnMerge, setting.AllowAutoMerge, setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge, setting.AllowUpdateBranch,
			setting.SquashMergeCommit, setting.MergeCommit,
			setting.HasIssues, setting.HasProjects, setting.HasWiki, setting.WebCommitSignoffRequired,
			setting.Description, setting.Homepage, setting.IsTemplate, setting.HasPullRequests, setting.PullRequestCreation, setting.DefaultBranch, setting.Archived,
			setting.SecretScanningEnabled, setting.RepositoryPushProtection,
		}
	case WorkflowPermissionsEndpoint:
		return []setting.Key{setting.DefaultWorkflowPermissions, setting.CanApprovePullRequestReviews}
	case ActionsPermissionsEndpoint:
		return []setting.Key{setting.ActionsEnabled, setting.AllowedActions, setting.SHAPinningRequired}
	case SelectedActionsEndpoint:
		return []setting.Key{setting.SelectedActions}
	case ActionsAccessEndpoint:
		return []setting.Key{setting.ActionsAccessLevel}
	case ForkPullRequestApprovalEndpoint:
		return []setting.Key{setting.ForkPullRequestApproval}
	case PrivateForkPullRequestWorkflowsEndpoint:
		return []setting.Key{setting.PrivateForkPullRequestWorkflows}
	case RetentionEndpoint:
		return []setting.Key{setting.RetentionDays}
	case OIDCSubjectEndpoint:
		return []setting.Key{setting.OIDCSubject}
	case DependabotAlertsEndpoint:
		return []setting.Key{setting.DependabotAlerts}
	case DependabotSecurityUpdatesEndpoint:
		return []setting.Key{setting.DependabotSecurityUpdates}
	case PrivateVulnerabilityReportingEndpoint:
		return []setting.Key{setting.PrivateVulnerabilityReportingEnabled}
	case CodeScanningDefaultSetupEndpoint:
		return []setting.Key{setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel}
	case TopicsEndpoint:
		return []setting.Key{setting.Topics}
	}
	return invariant.UnhandledCase[[]setting.Key](e)
}

// UpdateEndpointOf は、key の設定を変える更新要求を受け付ける更新エンドポイントを返す。
func UpdateEndpointOf(key setting.Key) UpdateEndpoint {
	return updateRequestOf(key).endpoint
}
