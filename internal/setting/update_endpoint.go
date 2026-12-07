package setting

import "github.com/tmknom/reco/internal/invariant"

// UpdateEndpoint は、GitHub が更新要求を受け付ける単位である更新エンドポイント。
// Environment を宛先とする更新エンドポイントは Environment ごとに別のため、その種類だけが宛先の Environment の名前を持つ。
// 名前を持つ種類と持たない種類を取り違えないよう、フィールドを公開せず UpdateEndpointOf と Environment の各コンストラクタでだけ作る。
type UpdateEndpoint struct {
	kind        updateEndpointKind
	environment EnvironmentName
}

// updateEndpointKind は、更新エンドポイントの種類。
type updateEndpointKind int

// ゼロ値を定義済みの更新エンドポイントと取り違えないよう 1 から始める。
const (
	repositoryEndpoint updateEndpointKind = iota + 1
	workflowPermissionsEndpoint
	actionsPermissionsEndpoint
	selectedActionsEndpoint
	actionsAccessEndpoint
	forkPullRequestApprovalEndpoint
	privateForkPullRequestWorkflowsEndpoint
	retentionEndpoint
	oidcSubjectEndpoint
	dependabotAlertsEndpoint
	dependabotSecurityUpdatesEndpoint
	privateVulnerabilityReportingEndpoint
	codeScanningDefaultSetupEndpoint
	topicsEndpoint
	environmentEndpoint
	deploymentPatternAdditionEndpoint
	deploymentPatternRemovalEndpoint
)

// EndpointObservedSetting は、更新エンドポイントで reco が観測する一つの設定と、その値のうち観測する部分。
// 方式だけを観測するのはデプロイ元制限だけのため、フィールドを公開せず ObservedSettings でだけ作る。
type EndpointObservedSetting struct {
	unit Unit
	part ObservedPart
}

// ObservedPart は、更新エンドポイントで reco が観測する設定の値のうち、観測する部分。
type ObservedPart int

const (
	// ObservedWholeValue は、設定の値の全体。
	ObservedWholeValue ObservedPart = iota + 1
	// ObservedDeploymentBranchPolicyMode は、デプロイ元制限の方式だけ。
	ObservedDeploymentBranchPolicyMode
)

// UpdateEndpointOf は、key の設定を変える更新要求を受け付ける更新エンドポイントを返す。
// リポジトリリソースの更新エンドポイントは宛先の名前が要るため、設定の識別だけで引くこの関数では扱わずに止まる。
func UpdateEndpointOf(key Key) UpdateEndpoint {
	switch key {
	case DeleteBranchOnMerge, AllowAutoMerge, AllowSquashMerge, AllowMergeCommit, AllowRebaseMerge, AllowUpdateBranch,
		SquashMergeCommit, MergeCommit, HasIssues, HasProjects, HasWiki, WebCommitSignoffRequired,
		Description, Homepage, IsTemplate, HasPullRequests, PullRequestCreation, DefaultBranch,
		SecretScanningEnabled, RepositoryPushProtection:
		return UpdateEndpoint{kind: repositoryEndpoint}
	case Topics:
		return UpdateEndpoint{kind: topicsEndpoint}
	case ActionsEnabled, AllowedActions, SHAPinningRequired:
		return UpdateEndpoint{kind: actionsPermissionsEndpoint}
	case SelectedActions:
		return UpdateEndpoint{kind: selectedActionsEndpoint}
	case DefaultWorkflowPermissions, CanApprovePullRequestReviews:
		return UpdateEndpoint{kind: workflowPermissionsEndpoint}
	case ActionsAccessLevel:
		return UpdateEndpoint{kind: actionsAccessEndpoint}
	case ForkPullRequestApproval:
		return UpdateEndpoint{kind: forkPullRequestApprovalEndpoint}
	case PrivateForkPullRequestWorkflows:
		return UpdateEndpoint{kind: privateForkPullRequestWorkflowsEndpoint}
	case RetentionDays:
		return UpdateEndpoint{kind: retentionEndpoint}
	case OIDCSubject:
		return UpdateEndpoint{kind: oidcSubjectEndpoint}
	case DependabotAlerts:
		return UpdateEndpoint{kind: dependabotAlertsEndpoint}
	case DependabotSecurityUpdates:
		return UpdateEndpoint{kind: dependabotSecurityUpdatesEndpoint}
	case PrivateVulnerabilityReportingEnabled:
		return UpdateEndpoint{kind: privateVulnerabilityReportingEndpoint}
	case DefaultSetupState, DefaultSetupLanguages, DefaultSetupQuerySuite, DefaultSetupThreatModel:
		return UpdateEndpoint{kind: codeScanningDefaultSetupEndpoint}
	case RepositoryVariable, EnvironmentResource, EnvironmentDeploymentBranchPolicy, EnvironmentReviewerSet, EnvironmentPreventSelfReview, EnvironmentWaitTimer, EnvironmentAdminBypass, EnvironmentVariable, RulesetResource:
		return invariant.Violated[UpdateEndpoint]("setting: no update endpoint for %s without the name of its repository resource", key)
	}
	return invariant.UnhandledCase[UpdateEndpoint](key)
}

// EnvironmentEndpoint は、宣言の名前 name の Environment を作り、そのデプロイ元制限の方式と保護設定を受け付ける更新エンドポイント (Environment の PUT) を返す。
func EnvironmentEndpoint(name EnvironmentName) UpdateEndpoint {
	return UpdateEndpoint{kind: environmentEndpoint, environment: name}
}

// DeploymentPatternAdditionEndpoint は、宣言の名前 name の Environment に個別パターンを加える更新エンドポイントを返す。
func DeploymentPatternAdditionEndpoint(name EnvironmentName) UpdateEndpoint {
	return UpdateEndpoint{kind: deploymentPatternAdditionEndpoint, environment: name}
}

// DeploymentPatternRemovalEndpoint は、宣言の名前 name の Environment から個別パターンを取り除く更新エンドポイントを返す。
func DeploymentPatternRemovalEndpoint(name EnvironmentName) UpdateEndpoint {
	return UpdateEndpoint{kind: deploymentPatternRemovalEndpoint, environment: name}
}

// Same は、e と other が同じ更新エンドポイントかを返す。宛先の Environment は、Environment の同一性と同じく大文字小文字を区別せずに比べる。
func (e UpdateEndpoint) Same(other UpdateEndpoint) bool {
	return e.kind == other.kind && e.environment.EqualFold(other.environment)
}

// ObservedSettings は、e で reco が観測する設定を返す。
// 更新要求を送らない設定も更新操作の影響を受け得るため、更新要求を持つ設定とは別に持つ。
func (e UpdateEndpoint) ObservedSettings() []EndpointObservedSetting {
	switch e.kind {
	case repositoryEndpoint:
		return wholeValuesOf(
			DeleteBranchOnMerge, AllowAutoMerge, AllowSquashMerge, AllowMergeCommit, AllowRebaseMerge, AllowUpdateBranch,
			SquashMergeCommit, MergeCommit,
			HasIssues, HasProjects, HasWiki, WebCommitSignoffRequired,
			Description, Homepage, IsTemplate, HasPullRequests, PullRequestCreation, DefaultBranch,
			SecretScanningEnabled, RepositoryPushProtection,
		)
	case workflowPermissionsEndpoint:
		return wholeValuesOf(DefaultWorkflowPermissions, CanApprovePullRequestReviews)
	case actionsPermissionsEndpoint:
		return wholeValuesOf(ActionsEnabled, AllowedActions, SHAPinningRequired)
	case selectedActionsEndpoint:
		return wholeValuesOf(SelectedActions)
	case actionsAccessEndpoint:
		return wholeValuesOf(ActionsAccessLevel)
	case forkPullRequestApprovalEndpoint:
		return wholeValuesOf(ForkPullRequestApproval)
	case privateForkPullRequestWorkflowsEndpoint:
		return wholeValuesOf(PrivateForkPullRequestWorkflows)
	case retentionEndpoint:
		return wholeValuesOf(RetentionDays)
	case oidcSubjectEndpoint:
		return wholeValuesOf(OIDCSubject)
	case dependabotAlertsEndpoint:
		return wholeValuesOf(DependabotAlerts)
	case dependabotSecurityUpdatesEndpoint:
		return wholeValuesOf(DependabotSecurityUpdates)
	case privateVulnerabilityReportingEndpoint:
		return wholeValuesOf(PrivateVulnerabilityReportingEnabled)
	case codeScanningDefaultSetupEndpoint:
		return wholeValuesOf(DefaultSetupState, DefaultSetupLanguages, DefaultSetupQuerySuite, DefaultSetupThreatModel)
	case topicsEndpoint:
		return wholeValuesOf(Topics)
	case environmentEndpoint:
		in := func(key Key) Unit { return EnvironmentSettingUnit(key, e.environment) }
		return []EndpointObservedSetting{
			{unit: in(EnvironmentDeploymentBranchPolicy), part: ObservedDeploymentBranchPolicyMode},
			{unit: in(EnvironmentWaitTimer), part: ObservedWholeValue},
			{unit: in(EnvironmentReviewerSet), part: ObservedWholeValue},
			{unit: in(EnvironmentPreventSelfReview), part: ObservedWholeValue},
			{unit: in(EnvironmentAdminBypass), part: ObservedWholeValue},
		}
	case deploymentPatternAdditionEndpoint, deploymentPatternRemovalEndpoint:
		// reco がここで観測するのは個別パターンの集合だが、個別パターンだけを観測する部分を設けず、デプロイ元制限の値の全体とする。
		// 個別パターンを送る論理的な設定変更は必ずデプロイ元制限を変えるため、変更対象外の設定として比べることがない。
		return []EndpointObservedSetting{{unit: EnvironmentSettingUnit(EnvironmentDeploymentBranchPolicy, e.environment), part: ObservedWholeValue}}
	}
	return invariant.UnhandledCase[[]EndpointObservedSetting](e.kind)
}

// Unit は、観測する設定の管理の単位を返す。
func (s EndpointObservedSetting) Unit() Unit {
	return s.unit
}

// Part は、観測する設定の値のうち、観測する部分を返す。
func (s EndpointObservedSetting) Part() ObservedPart {
	return s.part
}

// wholeValuesOf は、リポジトリ設定 keys を、この並びで値の全体を観測する設定にして返す。
func wholeValuesOf(keys ...Key) []EndpointObservedSetting {
	settings := make([]EndpointObservedSetting, len(keys))
	for i, key := range keys {
		settings[i] = EndpointObservedSetting{unit: RepositorySettingUnit(key), part: ObservedWholeValue}
	}
	return settings
}
