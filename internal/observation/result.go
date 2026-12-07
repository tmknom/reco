// Package observation は、GitHub について確かめられたことと確かめられなかったことを推測せずに表す、観測結果のモデルと認識の規則を持つ。
// HTTP と GitHub の応答の形を知らず、GitHub と通信する package が応答をこのモデルへ翻訳する。
package observation

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// Result は、一回の観測で確認できた、リポジトリ指定が指す実体の ID と、読み取った設定の領域の設定ごとの、設定の観測結果である。
// 設定できる値の範囲を GitHub が設定と同じ応答で返す領域については、その範囲も含む。
// リポジトリリソースを読み取った設定の領域については、リポジトリリソースの観測結果も含む。
type Result struct {
	RepositoryID repository.ID
	General      General
	// NamedBranch は、観測を使う側が名指したブランチの存在で、名指したブランチが観測したデフォルトブランチと違うときだけ持つ。
	// ほかの観測では nil になる。読んでいない存在を、存在しないことと取り違えさせないため、値型にしない。
	NamedBranch *BranchExistence
	// ActionsPermissions、WorkflowPermissions、ActionsAccess は、その設定の領域を選ばなかった観測では nil になる。
	// 読み取っていない値を false や read として読ませず、観測不能とも取り違えさせないため、値型にしない。
	ActionsPermissions  *ActionsPermissions
	WorkflowPermissions *WorkflowPermissions
	ActionsAccess       *ActionsAccess
	// ForkPullRequestApproval、PrivateForkPullRequestWorkflows、Retention は、その設定の領域を選ばなかった観測では nil になる。
	// 読み取っていない値を、公開範囲による観測不能や、0 日の保持期間として読ませないため、値型にしない。
	ForkPullRequestApproval         *ForkPullRequestApproval
	PrivateForkPullRequestWorkflows *PrivateForkPullRequestWorkflows
	Retention                       *Retention
	// OIDCSubject は、その設定の領域を選ばなかった観測では nil になる。読み取っていない値を、既定の形を使う状態として読ませないため、値型にしない。
	OIDCSubject *OIDCSubject
	// RepositoryVariables は、その設定の領域を選ばなかった観測では nil になる。Variable が一つもないことと取り違えさせないため、値型にしない。
	RepositoryVariables *Variables
	// Environments は、Environments と Environment Variables のどちらの設定の領域も選ばなかった観測では nil になる。Environment が一つもないことと取り違えさせないため、値型にしない。
	Environments *Environments
	// Dependabot は、その設定の領域を選ばなかった観測では nil になる。
	Dependabot *Dependabot
	// SecretScanning は、その設定の領域を選ばなかった観測では nil になる。非公開リポジトリの観測不能と取り違えさせないため、値型にしない。
	SecretScanning *SecretScanning
	// PrivateVulnerabilityReporting は、その設定の領域を選ばなかった観測では nil になる。非公開リポジトリの観測不能と取り違えさせないため、値型にしない。
	PrivateVulnerabilityReporting *PrivateVulnerabilityReporting
	// CodeScanningDefaultSetup は、その設定の領域を選ばなかった観測では nil になる。非公開リポジトリの観測不能と、未構成とに取り違えさせないため、値型にしない。
	CodeScanningDefaultSetup *CodeScanningDefaultSetup
	// Rulesets は、その設定の領域を選ばなかった観測では nil になる。Ruleset が一つもないことと、非公開リポジトリの観測不能と取り違えさせないため、値型にしない。
	Rulesets *Rulesets
}

// General はリポジトリ一般設定のうち、reco が観測する値である。管理範囲を知らないため、未管理設定の値も含む。
type General struct {
	AllowAutoMerge           bool
	DeleteBranchOnMerge      bool
	AllowSquashMerge         bool
	AllowMergeCommit         bool
	AllowRebaseMerge         bool
	AllowUpdateBranch        bool
	SquashMergeCommitDefault SettingObservation[setting.SquashMergeCommitDefault]
	MergeCommitDefault       SettingObservation[setting.MergeCommitDefault]
	HasIssues                bool
	HasProjects              bool
	HasWiki                  bool
	WebCommitSignoffRequired SettingObservation[bool]
	// Description と Homepage は、未設定を空文字列で持つ。GitHub が未設定を null と空文字列のどちらで返しても同じ値にする。
	Description string
	Homepage    string
	// Topics は、GitHub が返した順と重複を保つ。
	Topics                    SettingObservation[[]string]
	IsTemplate                SettingObservation[bool]
	HasPullRequests           SettingObservation[bool]
	PullRequestCreationPolicy SettingObservation[setting.PullRequestCreationPolicy]
	DefaultBranch             string
}

// BranchExistence は、観測を使う側が名指したブランチの存在の観測結果である。
type BranchExistence struct {
	Name   string
	Exists bool
}

// ActionsPermissions は Actions の実行許可のうち、reco が観測する設定である。
// Actions の有効状態は常に観測値を持ち、ほかの設定は取得条件か、知らない値か、返らなかった値により観測不能になり得る。
type ActionsPermissions struct {
	Enabled            bool
	AllowedActions     SettingObservation[setting.AllowedActionsPolicy]
	SHAPinningRequired SettingObservation[bool]
	SelectedActions    SettingObservation[setting.SelectedActionsCriteria]
}

// WorkflowPermissions はワークフロー権限のうち、reco が観測する値である。
type WorkflowPermissions struct {
	DefaultWorkflowPermissions   SettingObservation[setting.PermissionLevel]
	CanApprovePullRequestReviews bool
}

// ActionsAccess はリポジトリ外のワークフローからのアクセスのうち、reco が観測する設定である。
type ActionsAccess struct {
	AccessLevel SettingObservation[setting.AccessLevel]
}

// ForkPullRequestApproval は Fork Pull Request ワークフローの承認のうち、reco が観測する設定である。
type ForkPullRequestApproval struct {
	ApprovalPolicy SettingObservation[setting.ForkPullRequestApprovalPolicy]
}

// PrivateForkPullRequestWorkflows は非公開リポジトリの Fork Pull Request ワークフローのうち、reco が観測する設定である。
type PrivateForkPullRequestWorkflows struct {
	Conditions SettingObservation[setting.PrivateForkPullRequestWorkflowConditions]
}

// Retention は保持日数の観測値と、同じ取得で GitHub が返す、保持日数の上限である。
// 上限は設定の値ではないため、SettingObservation にせず観測値と並べて持つ。保持日数は取得条件を持たない。
type Retention struct {
	Days               int
	MaximumAllowedDays int
}

// OIDCSubject は OIDC トークンの subject クレームのうち、reco が観測する設定である。
// subject のカスタマイズは取得条件を持たないが、公式の仕様が省略を許す use_immutable_subject が返らなければ観測不能になる。
type OIDCSubject struct {
	Customization SettingObservation[setting.OIDCSubjectCustomization]
}

// Dependabot は Dependabot の領域のうち、reco が観測する設定である。どちらも取得条件を持たない。
// SecurityUpdates は、GitHub が reco の意味を知らない組を返したときだけ観測不能になる。
type Dependabot struct {
	Alerts          bool
	SecurityUpdates SettingObservation[setting.DependabotSecurityUpdatesState]
}

// SecretScanning は Secret scanning の領域のうち、reco が観測する設定である。どちらも非公開リポジトリでは観測不能になる。
// PushProtection はリポジトリの push protection で、利用者が自分のアカウントに設定する push protection ではない。
type SecretScanning struct {
	Enabled        SettingObservation[bool]
	PushProtection SettingObservation[bool]
}

// PrivateVulnerabilityReporting は Private vulnerability reporting の領域のうち、reco が観測する設定である。非公開リポジトリでは観測不能になる。
type PrivateVulnerabilityReporting struct {
	Enabled SettingObservation[bool]
}

// CodeScanningDefaultSetup は CodeQL Default setup の領域のうち、reco が観測する設定である。非公開リポジトリでは4つとも観測不能になる。
// 解析する言語は列挙にせず、GitHub が返した順と重複を保つ（Security の設計の観測）。
type CodeScanningDefaultSetup struct {
	State       SettingObservation[setting.CodeScanningDefaultSetupState]
	Languages   SettingObservation[[]string]
	QuerySuite  SettingObservation[setting.CodeScanningQuerySuite]
	ThreatModel SettingObservation[setting.CodeScanningThreatModel]
}

// Setting は、管理の単位 unit の設定の観測結果を返す。取得条件を持たない設定は、常に観測値になる。
// o は unit の設定の領域を読み取った観測の結果に限り、読み取らなかった領域の値は補わずに nil 参照で止まる。
// unit が Environment の中の設定か変数なら、その Environment を観測の範囲に含めた観測に限り、含めなかった Environment の値は補わずに止まる。
// unit が Ruleset なら、その名前を観測の範囲に含めた観測に限り、値を読まなかった Ruleset の値は補わずに止まる。
func (o Result) Setting(unit setting.Unit) SettingObservation[setting.Value] {
	switch unit.Key() {
	case setting.DeleteBranchOnMerge:
		return Observed(setting.BoolValue(o.General.DeleteBranchOnMerge))
	case setting.AllowAutoMerge:
		return Observed(setting.BoolValue(o.General.AllowAutoMerge))
	case setting.AllowSquashMerge:
		return Observed(setting.BoolValue(o.General.AllowSquashMerge))
	case setting.AllowMergeCommit:
		return Observed(setting.BoolValue(o.General.AllowMergeCommit))
	case setting.AllowRebaseMerge:
		return Observed(setting.BoolValue(o.General.AllowRebaseMerge))
	case setting.AllowUpdateBranch:
		return Observed(setting.BoolValue(o.General.AllowUpdateBranch))
	case setting.SquashMergeCommit:
		return valueObservation(o.General.SquashMergeCommitDefault, setting.SquashMergeCommitDefaultValue)
	case setting.MergeCommit:
		return valueObservation(o.General.MergeCommitDefault, setting.MergeCommitDefaultValue)
	case setting.HasIssues:
		return Observed(setting.BoolValue(o.General.HasIssues))
	case setting.HasProjects:
		return Observed(setting.BoolValue(o.General.HasProjects))
	case setting.HasWiki:
		return Observed(setting.BoolValue(o.General.HasWiki))
	case setting.WebCommitSignoffRequired:
		return valueObservation(o.General.WebCommitSignoffRequired, setting.BoolValue)
	case setting.Description:
		return Observed(setting.FreeFormValue(o.General.Description))
	case setting.Homepage:
		return Observed(setting.FreeFormValue(o.General.Homepage))
	case setting.Topics:
		return valueObservation(o.General.Topics, setting.TopicsValue)
	case setting.IsTemplate:
		return valueObservation(o.General.IsTemplate, setting.BoolValue)
	case setting.HasPullRequests:
		return valueObservation(o.General.HasPullRequests, setting.BoolValue)
	case setting.PullRequestCreation:
		return valueObservation(o.General.PullRequestCreationPolicy, setting.PullRequestCreationPolicyValue)
	case setting.DefaultBranch:
		return Observed(setting.DefaultBranchValue(o.General.DefaultBranch))
	case setting.ActionsEnabled:
		return Observed(setting.BoolValue(o.ActionsPermissions.Enabled))
	case setting.AllowedActions:
		return valueObservation(o.ActionsPermissions.AllowedActions, setting.AllowedActionsPolicyValue)
	case setting.SHAPinningRequired:
		return valueObservation(o.ActionsPermissions.SHAPinningRequired, setting.BoolValue)
	case setting.SelectedActions:
		return valueObservation(o.ActionsPermissions.SelectedActions, setting.SelectedActionsCriteriaValue)
	case setting.DefaultWorkflowPermissions:
		return valueObservation(o.WorkflowPermissions.DefaultWorkflowPermissions, setting.PermissionLevelValue)
	case setting.CanApprovePullRequestReviews:
		return Observed(setting.BoolValue(o.WorkflowPermissions.CanApprovePullRequestReviews))
	case setting.ActionsAccessLevel:
		return valueObservation(o.ActionsAccess.AccessLevel, setting.AccessLevelValue)
	case setting.ForkPullRequestApproval:
		return valueObservation(o.ForkPullRequestApproval.ApprovalPolicy, setting.ForkPullRequestApprovalPolicyValue)
	case setting.PrivateForkPullRequestWorkflows:
		return valueObservation(o.PrivateForkPullRequestWorkflows.Conditions, setting.PrivateForkPullRequestWorkflowConditionsValue)
	case setting.RetentionDays:
		return Observed(setting.RetentionDaysValue(o.Retention.Days))
	case setting.OIDCSubject:
		customization, ok := o.OIDCSubject.Customization.Value()
		if !ok {
			return valueObservation(o.OIDCSubject.Customization, setting.OIDCSubjectCustomizationValue)
		}
		if customization.UseImmutableSubject == nil {
			// 観測値がこの項目を持たないと、同じ値の判定が項目を比べずに一致とする
			return invariant.Violated[SettingObservation[setting.Value]]("observation: observed oidc subject has no use_immutable_subject")
		}
		return Observed(setting.OIDCSubjectCustomizationValue(customization))
	case setting.DependabotAlerts:
		return Observed(setting.BoolValue(o.Dependabot.Alerts))
	case setting.DependabotSecurityUpdates:
		return valueObservation(o.Dependabot.SecurityUpdates, setting.DependabotSecurityUpdatesValue)
	case setting.SecretScanningEnabled:
		return valueObservation(o.SecretScanning.Enabled, setting.BoolValue)
	case setting.RepositoryPushProtection:
		return valueObservation(o.SecretScanning.PushProtection, setting.BoolValue)
	case setting.PrivateVulnerabilityReportingEnabled:
		return valueObservation(o.PrivateVulnerabilityReporting.Enabled, setting.BoolValue)
	case setting.DefaultSetupState:
		return valueObservation(o.CodeScanningDefaultSetup.State, setting.CodeScanningDefaultSetupStateValue)
	case setting.DefaultSetupLanguages:
		return valueObservation(o.CodeScanningDefaultSetup.Languages, setting.CodeScanningLanguagesValue)
	case setting.DefaultSetupQuerySuite:
		return valueObservation(o.CodeScanningDefaultSetup.QuerySuite, setting.CodeScanningQuerySuiteValue)
	case setting.DefaultSetupThreatModel:
		return valueObservation(o.CodeScanningDefaultSetup.ThreatModel, setting.CodeScanningThreatModelValue)
	case setting.RepositoryVariable:
		return o.RepositoryVariables.Lookup(unit.Variable())
	case setting.EnvironmentDeploymentBranchPolicy:
		return o.Environments.Lookup(unit.Environment()).DeploymentBranchPolicy()
	case setting.EnvironmentReviewerSet:
		return o.Environments.Lookup(unit.Environment()).ReviewerSet()
	case setting.EnvironmentPreventSelfReview:
		return o.Environments.Lookup(unit.Environment()).PreventSelfReview()
	case setting.EnvironmentWaitTimer:
		return o.Environments.Lookup(unit.Environment()).WaitTimer()
	case setting.EnvironmentAdminBypass:
		return o.Environments.Lookup(unit.Environment()).AdminBypass()
	case setting.EnvironmentVariable:
		return o.Environments.Lookup(unit.Environment()).Variable(unit.Variable())
	case setting.EnvironmentResource:
		return o.Environments.Lookup(unit.Environment()).SettingObservation()
	case setting.RulesetResource:
		return o.Rulesets.Lookup(unit.Ruleset()).SettingObservation()
	}
	return invariant.UnhandledCase[SettingObservation[setting.Value]](unit.Key())
}

// NamedBranchExists は、名指したブランチ name が存在すると観測したかを返す。
// name を読んでいない観測では止まる。読んでいないブランチを存在しないとして返すと、確かめていない存在で適用可能性と変更前提を判断するため。
func (o Result) NamedBranchExists(name string) bool {
	if o.NamedBranch == nil || o.NamedBranch.Name != name {
		return invariant.Violated[bool]("observation: branch %q is not read in this observation", name)
	}
	return o.NamedBranch.Exists
}

// valueObservation は、設定ごとの型の観測結果を、設定の値の観測結果に写す。観測不能は同じ理由のまま写す。
func valueObservation[T any](o SettingObservation[T], toValue func(T) setting.Value) SettingObservation[setting.Value] {
	if v, ok := o.Value(); ok {
		return Observed(toValue(v))
	}
	return Unavailable[setting.Value](o.UnavailableReason())
}
