// Package setting は、どの設定や設定の領域を指すかの識別と、設定の値を持つ。
package setting

import (
	"slices"
	"strings"

	"github.com/tmknom/reco/internal/invariant"
)

// Key は設定の識別。リポジトリ設定では、値を表示にそのまま使い、管理の単位 (RepositorySettingUnits) では YAML 設定仕様のキーのパスと一致する。
// リポジトリリソースに関わる管理の単位では、Key は形だけを表し、名前との組 (Unit) で一つに定まる。
type Key string

const (
	DeleteBranchOnMerge Key = "general.delete_branch_on_merge"
	AllowAutoMerge      Key = "general.allow_auto_merge"
	AllowSquashMerge    Key = "general.allow_squash_merge"
	AllowMergeCommit    Key = "general.allow_merge_commit"
	AllowRebaseMerge    Key = "general.allow_rebase_merge"
	AllowUpdateBranch   Key = "general.allow_update_branch"
	// SquashMergeCommit は、squash merge のマージメッセージ。タイトルと本文の設定グループを一つの Key で表す。
	SquashMergeCommit Key = "general.squash_merge_commit"
	// MergeCommit は、merge commit のマージメッセージ。タイトルと本文の設定グループを一つの Key で表す。マージ方式の AllowMergeCommit とは別の設定である。
	MergeCommit Key = "general.merge_commit"
	HasIssues   Key = "general.has_issues"
	HasProjects Key = "general.has_projects"
	HasWiki     Key = "general.has_wiki"
	// WebCommitSignoffRequired は、Web 画面からのコミットに作成者のサインオフを求める設定。コミットの署名を求める設定とは別の設定である。
	WebCommitSignoffRequired Key = "general.web_commit_signoff_required"
	Description              Key = "general.description"
	Homepage                 Key = "general.homepage"
	Topics                   Key = "general.topics"
	IsTemplate               Key = "general.is_template"
	HasPullRequests          Key = "general.has_pull_requests"
	// PullRequestCreation は、Pull Request の作成制限。値は PullRequestCreationPolicy で表す。
	PullRequestCreation          Key = "general.pull_request_creation_policy"
	DefaultBranch                Key = "general.default_branch"
	ActionsEnabled               Key = "actions.permissions.enabled"
	AllowedActions               Key = "actions.permissions.allowed_actions"
	SelectedActions              Key = "actions.permissions.selected_actions"
	SHAPinningRequired           Key = "actions.permissions.sha_pinning_required"
	DefaultWorkflowPermissions   Key = "actions.workflow_permissions.default_workflow_permissions"
	CanApprovePullRequestReviews Key = "actions.workflow_permissions.can_approve_pull_request_reviews"
	ActionsAccessLevel           Key = "actions.access.access_level"
	// ForkPullRequestApproval は、Fork Pull Request ワークフローの承認ポリシー。
	ForkPullRequestApproval Key = "actions.fork_pr_contributor_approval.approval_policy"
	// PrivateForkPullRequestWorkflows は、非公開リポジトリの Fork Pull Request ワークフローの実行条件。4項目の設定グループを一つの Key で表す。
	PrivateForkPullRequestWorkflows Key = "actions.fork_pr_workflows_private_repos"
	// RetentionDays は、チェック、ワークフローの実行、コミットのステータス、Artifact、Log の保持日数。上限は設定ではなく、Key を持たない。
	RetentionDays Key = "actions.artifact_and_log_retention.days"
	// OIDCSubject は、OIDC トークンの subject クレームのカスタマイズ。3項目の設定グループを一つの Key で表す。
	OIDCSubject Key = "actions.oidc_subject"
	// RepositoryVariable は、Repository Variable そのもの (期待値は存在し、値を伴うことか、存在しないこと) の形。
	RepositoryVariable        Key = "actions.variables"
	DependabotAlerts          Key = "security.dependabot_alerts"
	DependabotSecurityUpdates Key = "security.dependabot_security_updates"
	SecretScanningEnabled     Key = "security.secret_scanning"
	// RepositoryPushProtection は、リポジトリに設定する push protection で、利用者が自分のアカウントに設定する push protection ではない。
	RepositoryPushProtection             Key = "security.secret_scanning_push_protection"
	PrivateVulnerabilityReportingEnabled Key = "security.private_vulnerability_reporting"
	DefaultSetupState                    Key = "security.code_scanning_default_setup.state"
	DefaultSetupLanguages                Key = "security.code_scanning_default_setup.languages"
	DefaultSetupQuerySuite               Key = "security.code_scanning_default_setup.query_suite"
	DefaultSetupThreatModel              Key = "security.code_scanning_default_setup.threat_model"
	// EnvironmentResource は、Environment そのもの (期待値は存在することか、存在しないこと) の形。
	EnvironmentResource Key = "environments"
	// EnvironmentDeploymentBranchPolicy は、Environment の中のデプロイ元制限の形。
	EnvironmentDeploymentBranchPolicy Key = "environments.deployment_branch_policy"
	// EnvironmentReviewerSet は、Environment の中の担当者の集合の形。
	EnvironmentReviewerSet Key = "environments.reviewers"
	// EnvironmentPreventSelfReview は、Environment の中の自己承認の禁止の形。
	EnvironmentPreventSelfReview Key = "environments.prevent_self_review"
	// EnvironmentWaitTimer は、Environment の中のデプロイの待機時間の形。
	EnvironmentWaitTimer Key = "environments.wait_timer"
	// EnvironmentAdminBypass は、Environment の中の管理者による迂回の形。
	EnvironmentAdminBypass Key = "environments.can_admins_bypass"
	// EnvironmentVariable は、Environment に属する Environment Variable そのもの (期待値は存在し、値を伴うことか、存在しないこと) の形。
	EnvironmentVariable Key = "environments.variables"
	// RulesetResource は、Ruleset そのもの (期待値は存在し、値を伴うことか、存在しないこと) の形。
	RulesetResource Key = "rulesets"
)

// まとまりのキーは、設定宣言で設定のキーをまとめるマッピングのキーで、管理の単位を宣言するキーではない。
// Key の値のパスにも同じ名前が現れ、食い違いはテストが検出する。
const (
	GeneralMappingKey                 = "general"
	ActionsMappingKey                 = "actions"
	ActionsPermissionsMappingKey      = "permissions"
	WorkflowPermissionsMappingKey     = "workflow_permissions"
	ActionsAccessMappingKey           = "access"
	ForkPullRequestApprovalMappingKey = "fork_pr_contributor_approval"
	RetentionMappingKey               = "artifact_and_log_retention"
	SecurityMappingKey                = "security"
	DefaultSetupMappingKey            = "code_scanning_default_setup"
)

// Keys は、すべての Key を定数の宣言の並びで返す。Key の値を別の形式 (JSON Schema など) にも持つとき、足し忘れをテストで検出するために使う。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func Keys() []Key {
	return []Key{DeleteBranchOnMerge, AllowAutoMerge, AllowSquashMerge, AllowMergeCommit, AllowRebaseMerge, AllowUpdateBranch, SquashMergeCommit, MergeCommit, HasIssues, HasProjects, HasWiki, WebCommitSignoffRequired, Description, Homepage, Topics, IsTemplate, HasPullRequests, PullRequestCreation, DefaultBranch, ActionsEnabled, AllowedActions, SelectedActions, SHAPinningRequired, DefaultWorkflowPermissions, CanApprovePullRequestReviews, ActionsAccessLevel, ForkPullRequestApproval, PrivateForkPullRequestWorkflows, RetentionDays, OIDCSubject, RepositoryVariable, DependabotAlerts, DependabotSecurityUpdates, SecretScanningEnabled, RepositoryPushProtection, PrivateVulnerabilityReportingEnabled, DefaultSetupState, DefaultSetupLanguages, DefaultSetupQuerySuite, DefaultSetupThreatModel, EnvironmentResource, EnvironmentDeploymentBranchPolicy, EnvironmentReviewerSet, EnvironmentPreventSelfReview, EnvironmentWaitTimer, EnvironmentAdminBypass, EnvironmentVariable, RulesetResource}
}

// RepositorySettingUnits は、リポジトリ設定の管理の単位 (reco が期待値の宣言を受け付ける設定) を YAML 設定仕様の章と表の並びで返す。
// 設定グループは一つの Key で表す。リポジトリリソースに関わる管理の単位は、宣言の名前ごとに決まるため含めない。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func RepositorySettingUnits() []Key {
	return []Key{DeleteBranchOnMerge, AllowAutoMerge, AllowSquashMerge, AllowMergeCommit, AllowRebaseMerge, AllowUpdateBranch, SquashMergeCommit, MergeCommit, HasIssues, HasProjects, HasWiki, WebCommitSignoffRequired, Description, Homepage, Topics, IsTemplate, HasPullRequests, PullRequestCreation, DefaultBranch, ActionsEnabled, AllowedActions, SelectedActions, SHAPinningRequired, DefaultWorkflowPermissions, CanApprovePullRequestReviews, ActionsAccessLevel, ForkPullRequestApproval, PrivateForkPullRequestWorkflows, RetentionDays, OIDCSubject, DependabotAlerts, DependabotSecurityUpdates, SecretScanningEnabled, RepositoryPushProtection, PrivateVulnerabilityReportingEnabled, DefaultSetupState, DefaultSetupLanguages, DefaultSetupQuerySuite, DefaultSetupThreatModel}
}

// EnvironmentSettingUnits は、Environment の中の設定の管理の単位を YAML 設定仕様の表の並びで返す。
// Environment そのものと Environment Variable は、リポジトリリソースのため含めない。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func EnvironmentSettingUnits() []Key {
	return []Key{EnvironmentDeploymentBranchPolicy, EnvironmentReviewerSet, EnvironmentPreventSelfReview, EnvironmentWaitTimer, EnvironmentAdminBypass}
}

// MergeMethods は、GitHub がすべてを無効にすることを受け付けないマージ方式の管理の単位を、YAML 設定仕様の表の並びで返す。
// 呼び出し側が要素を書き換えても共有されないよう、呼び出すたびに新しいスライスを返す。
func MergeMethods() []Key {
	return []Key{AllowSquashMerge, AllowMergeCommit, AllowRebaseMerge}
}

// DefaultSetupSettingsUnderState は、CodeQL Default setup の状態を上位の設定とする、解析する言語、Query suite、Threat model を返す。
// 未構成の Default setup はこの3設定を保存せず、GitHub は構成の検証の実行が終わるまでこれらの変更を取得に反映しない (Security の設計)。
func DefaultSetupSettingsUnderState() []Key {
	return []Key{DefaultSetupLanguages, DefaultSetupQuerySuite, DefaultSetupThreatModel}
}

// ConfiguresDefaultSetup は、管理の単位 key の期待値 desired が、CodeQL Default setup を構成済みにする宣言 (状態を configured とする宣言) かを返す。
func ConfiguresDefaultSetup(key Key, desired Value) bool {
	return key == DefaultSetupState && desired.CodeScanningDefaultSetupState() == CodeScanningDefaultSetupConfigured
}

// IsUnderDefaultSetupState は、k が CodeQL Default setup の状態の下位の設定 (DefaultSetupSettingsUnderState) かを返す。
func (k Key) IsUnderDefaultSetupState() bool {
	return slices.Contains(DefaultSetupSettingsUnderState(), k)
}

// CorrespondingMergeMethod は、k がマージメッセージのとき、対応するマージ方式と真を返す。
// GitHub は、対応するマージ方式が無効のあいだのマージメッセージの更新を拒否する (General の設計)。
func (k Key) CorrespondingMergeMethod() (Key, bool) {
	switch k {
	case SquashMergeCommit:
		return AllowSquashMerge, true
	case MergeCommit:
		return AllowMergeCommit, true
	default:
		return "", false
	}
}

// DeclaredKeyName は、k の設定を宣言する、設定ファイルの最も内側のキーを返す。
// Key の値は YAML 設定仕様のキーのパスを表すため、パスの最後の要素がそのキーになる。リポジトリリソースの形では、その種類を並べるキー (rulesets など) を返す。
func (k Key) DeclaredKeyName() string {
	path := string(k)
	return path[strings.LastIndex(path, ".")+1:]
}

// HasEnvironmentName は、k の形の管理の単位が Environment の名前を含むか (Environment そのもの、その中の設定、それに属するリポジトリリソースか) を返す。
func (k Key) HasEnvironmentName() bool {
	area := k.Area()
	return area == AreaEnvironments || area == AreaEnvironmentVariables
}

// HasVariableName は、k の形の管理の単位が Variable の名前を含むか (Repository Variable か Environment Variable そのものか) を返す。
func (k Key) HasVariableName() bool {
	area := k.Area()
	return area == AreaRepositoryVariables || area == AreaEnvironmentVariables
}

// HasRulesetName は、k の形の管理の単位が Ruleset の名前を含むか (Ruleset そのものか) を返す。
func (k Key) HasRulesetName() bool {
	return k == RulesetResource
}

// Area は、k が属する設定の領域を返す。
func (k Key) Area() Area {
	switch k {
	case DeleteBranchOnMerge, AllowAutoMerge, AllowSquashMerge, AllowMergeCommit, AllowRebaseMerge, AllowUpdateBranch, SquashMergeCommit, MergeCommit, HasIssues, HasProjects, HasWiki, WebCommitSignoffRequired, Description, Homepage, Topics, IsTemplate, HasPullRequests, PullRequestCreation, DefaultBranch:
		return AreaGeneral
	case ActionsEnabled, AllowedActions, SelectedActions, SHAPinningRequired:
		return AreaActionsPermissions
	case DefaultWorkflowPermissions, CanApprovePullRequestReviews:
		return AreaWorkflowPermissions
	case ActionsAccessLevel:
		return AreaActionsAccess
	case ForkPullRequestApproval:
		return AreaForkPullRequestApproval
	case PrivateForkPullRequestWorkflows:
		return AreaPrivateForkPullRequestWorkflows
	case RetentionDays:
		return AreaRetention
	case OIDCSubject:
		return AreaOIDCSubject
	case RepositoryVariable:
		return AreaRepositoryVariables
	case EnvironmentResource, EnvironmentDeploymentBranchPolicy, EnvironmentReviewerSet, EnvironmentPreventSelfReview, EnvironmentWaitTimer, EnvironmentAdminBypass:
		return AreaEnvironments
	case EnvironmentVariable:
		return AreaEnvironmentVariables
	case DependabotAlerts, DependabotSecurityUpdates:
		return AreaDependabot
	case SecretScanningEnabled, RepositoryPushProtection:
		return AreaSecretScanning
	case PrivateVulnerabilityReportingEnabled:
		return AreaPrivateVulnerabilityReporting
	case DefaultSetupState, DefaultSetupLanguages, DefaultSetupQuerySuite, DefaultSetupThreatModel:
		return AreaCodeScanningDefaultSetup
	case RulesetResource:
		return AreaRulesets
	}
	return invariant.UnhandledCase[Area](k)
}
