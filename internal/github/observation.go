package github

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// ObservationResult は、一回の観測で確認できた、リポジトリ指定が指す実体の ID と、読み取った設定の領域の設定ごとの、設定の観測結果である。
// 設定できる値の範囲を GitHub が設定と同じ応答で返す領域については、その範囲も含む。
// リポジトリリソースを読み取った設定の領域については、リポジトリリソースの観測結果も含む。
type ObservationResult struct {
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

// Setting は、管理の単位 unit の設定の観測結果を返す。取得条件を持たない設定は、常に観測値になる。
// o は unit の設定の領域を読み取った観測の結果に限り、読み取らなかった領域の値は補わずに nil 参照で止まる。
// unit が Environment の中の設定か変数なら、その Environment を観測の範囲に含めた観測に限り、含めなかった Environment の値は補わずに止まる。
// unit が Ruleset なら、その名前を観測の範囲に含めた観測に限り、値を読まなかった Ruleset の値は補わずに止まる。
func (o ObservationResult) Setting(unit setting.Unit) SettingObservation[setting.Value] {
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
			return invariant.Violated[SettingObservation[setting.Value]]("github: observed oidc subject has no use_immutable_subject")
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

// Observe は、reference のリポジトリを観測の範囲 scope で観測する。General は範囲によらず常に読み取る。
// 読み取り要求は範囲を組み立てた順によらず、設計で定めた固定の順に送る。
// 範囲の外の Environment は、存在と一覧の要素の値だけを持ち、個別パターンと変数を読んでいない状態になる。
// 削除で失われるものまで読む範囲の Environment には、Environment の一覧を読む観測なら、変数と Secret の一覧も読む。
// 範囲の外の Ruleset は、存在と ID と名前だけを持ち、値を読んでいない状態になる。
// どの種類の一覧も、リポジトリリソースの範囲によらず、その設定の領域が範囲にあれば読む。
// 範囲がブランチを名指せば、それが観測したデフォルトブランチと違うときに限り、リポジトリの取得の直後にその存在を読む。
// 失敗は、すべて *ObservationError で返す。
func (c *Client) Observe(ctx context.Context, reference repository.Reference, scope ObservationScope) (ObservationResult, error) {
	o, err := c.observe(ctx, reference, scope)
	if err != nil {
		return ObservationResult{}, &ObservationError{Repository: reference, Err: err}
	}
	return o, nil
}

func (c *Client) observe(ctx context.Context, reference repository.Reference, scope ObservationScope) (ObservationResult, error) {
	o, attributes, err := c.observeRepository(ctx, reference)
	if err != nil {
		return ObservationResult{}, fmt.Errorf("fetch repository %s: %w", reference, err)
	}
	// 取得は成功しているため fetch の失敗としては示さない
	if attributes.archived {
		return ObservationResult{}, fmt.Errorf("repository %s: %w", reference, ErrArchivedRepository)
	}
	if scope.branch != "" && scope.branch != o.General.DefaultBranch {
		existence, err := c.observeNamedBranch(ctx, reference, scope.branch)
		if err != nil {
			return ObservationResult{}, err
		}
		o.NamedBranch = &existence
	}
	// Secret scanning はリポジトリの応答から読むため、ほかの要求より先に判定し、失敗は同じ取得の失敗として包む
	if scope.includesArea(setting.AreaSecretScanning) {
		ss, err := decodeSecretScanning(attributes.private, attributes.securityAndAnalysis)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch repository %s: %w", reference, err)
		}
		o.SecretScanning = &ss
	}
	if scope.includesArea(setting.AreaActionsPermissions) {
		ap, err := c.observeActionsPermissions(ctx, reference)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch actions permissions %s: %w", reference, err)
		}
		ap.SelectedActions, err = c.observeSelectedActions(ctx, reference, ap.AllowedActions)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch selected actions %s: %w", reference, err)
		}
		o.ActionsPermissions = &ap
	}
	if scope.includesArea(setting.AreaWorkflowPermissions) {
		wp, err := c.observeWorkflowPermissions(ctx, reference)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch workflow permissions %s: %w", reference, err)
		}
		o.WorkflowPermissions = &wp
	}
	if scope.includesArea(setting.AreaActionsAccess) {
		aa, err := c.observeActionsAccess(ctx, reference, attributes.private)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch actions access %s: %w", reference, err)
		}
		o.ActionsAccess = &aa
	}
	if scope.includesArea(setting.AreaForkPullRequestApproval) {
		approval, err := c.observeForkPullRequestApproval(ctx, reference, attributes.private)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch fork pull request approval %s: %w", reference, err)
		}
		o.ForkPullRequestApproval = &approval
	}
	if scope.includesArea(setting.AreaPrivateForkPullRequestWorkflows) {
		workflows, err := c.observePrivateForkPullRequestWorkflows(ctx, reference, attributes.private)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch private fork pull request workflows %s: %w", reference, err)
		}
		o.PrivateForkPullRequestWorkflows = &workflows
	}
	if scope.includesArea(setting.AreaRetention) {
		retention, err := c.observeRetention(ctx, reference)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch retention %s: %w", reference, err)
		}
		o.Retention = &retention
	}
	if scope.includesArea(setting.AreaOIDCSubject) {
		oidcSubject, err := c.observeOIDCSubject(ctx, reference)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch oidc subject %s: %w", reference, err)
		}
		o.OIDCSubject = &oidcSubject
	}
	if scope.includesArea(setting.AreaRepositoryVariables) {
		variables, err := c.observeRepositoryVariables(ctx, reference)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch repository variables %s: %w", reference, err)
		}
		o.RepositoryVariables = &variables
	}
	// Environment Variables は属する先の Environment を同じ観測で確かめてから読むため、Environments の領域も読む
	if scope.includesArea(setting.AreaEnvironments) || scope.includesArea(setting.AreaEnvironmentVariables) {
		environments, err := c.observeEnvironments(ctx, reference, scope)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch environments %s: %w", reference, err)
		}
		o.Environments = &environments
	}
	if scope.includesArea(setting.AreaEnvironmentVariables) {
		if err := c.observeEnvironmentVariables(ctx, reference, o.Environments.Existing, scope); err != nil {
			return ObservationResult{}, fmt.Errorf("fetch environment variables %s: %w", reference, err)
		}
	}
	if o.Environments != nil {
		if err := c.observeEnvironmentDeletionLosses(ctx, reference, o.Environments.Existing, scope); err != nil {
			return ObservationResult{}, fmt.Errorf("fetch environments %s: %w", reference, err)
		}
	}
	if scope.includesArea(setting.AreaDependabot) {
		dependabot, err := c.observeDependabot(ctx, reference, attributes.admin)
		if err != nil {
			return ObservationResult{}, err
		}
		o.Dependabot = &dependabot
	}
	if scope.includesArea(setting.AreaPrivateVulnerabilityReporting) {
		privateVulnerabilityReporting, err := c.observePrivateVulnerabilityReporting(ctx, reference, attributes.private)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch private vulnerability reporting %s: %w", reference, err)
		}
		o.PrivateVulnerabilityReporting = &privateVulnerabilityReporting
	}
	if scope.includesArea(setting.AreaCodeScanningDefaultSetup) {
		defaultSetup, err := c.observeCodeScanningDefaultSetup(ctx, reference, attributes.private)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch code scanning default setup %s: %w", reference, err)
		}
		o.CodeScanningDefaultSetup = &defaultSetup
	}
	if scope.includesArea(setting.AreaRulesets) {
		rulesets, err := c.observeRulesets(ctx, reference, attributes.private, scope)
		if err != nil {
			return ObservationResult{}, fmt.Errorf("fetch rulesets %s: %w", reference, err)
		}
		o.Rulesets = &rulesets
	}
	return o, nil
}

// observeRepository はリポジトリを読み取り、観測結果と、観測結果に変換しない値を返す。
func (c *Client) observeRepository(ctx context.Context, reference repository.Reference) (ObservationResult, repositoryAttributes, error) {
	_, body, err := c.send(ctx, http.MethodGet, c.repositoryURL(reference), nil, http.StatusOK)
	if err != nil {
		return ObservationResult{}, repositoryAttributes{}, err
	}
	return decodeRepository(body)
}

// valueObservation は、設定ごとの型の観測結果を、設定の値の観測結果に写す。観測不能は同じ理由のまま写す。
func valueObservation[T any](o SettingObservation[T], toValue func(T) setting.Value) SettingObservation[setting.Value] {
	if v, ok := o.Value(); ok {
		return Observed(toValue(v))
	}
	return Unavailable[setting.Value](o.UnavailableReason())
}
