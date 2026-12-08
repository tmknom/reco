package observationview

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// mergeMessage は、マージメッセージの値の JSON 表現。
type mergeMessage struct {
	Title   string `json:"title"`
	Message string `json:"message"`
}

// selectedActions は、選択方式の Actions 許可条件の値の JSON 表現。
type selectedActions struct {
	GitHubOwnedAllowed bool     `json:"github_owned_allowed"`
	VerifiedAllowed    bool     `json:"verified_allowed"`
	PatternsAllowed    []string `json:"patterns_allowed"`
}

// privateForkPullRequestWorkflows は、非公開リポジトリの Fork Pull Request ワークフローの実行条件の値の JSON 表現。
type privateForkPullRequestWorkflows struct {
	RunWorkflowsFromForkPullRequests           bool `json:"run_workflows_from_fork_pull_requests"`
	SendWriteTokensToWorkflows                 bool `json:"send_write_tokens_to_workflows"`
	SendSecretsAndVariables                    bool `json:"send_secrets_and_variables"`
	RequireApprovalForForkPullRequestWorkflows bool `json:"require_approval_for_fork_pr_workflows"`
}

// oidcSubject は、OIDC トークンの subject クレームのカスタマイズの値の JSON 表現。
type oidcSubject struct {
	UseDefault bool `json:"use_default"`
	// IncludeClaimKeys は、UseDefault が偽のときだけ持つ。omitzero は nil だけを省き、長さ 0 のスライスは [] で出す。
	IncludeClaimKeys []string `json:"include_claim_keys,omitzero"`
	// UseImmutableSubject は、この項目を省略した期待値では持たない。
	UseImmutableSubject *bool `json:"use_immutable_subject,omitempty"`
}

// EncodeValue は、key の設定の値 v を、YAML 設定仕様の設定宣言と同じ形の JSON の値にする。リポジトリリソースそのものでは、存在も返す。
// 存在しないリポジトリリソースと、値を持たない種類のリポジトリリソース (Environment) は、値を返さない。
// setting.Value は種類の判別子を公開していないため、key で分岐する。
func EncodeValue(key setting.Key, v setting.Value) (Existence, any) {
	switch key {
	case setting.DeleteBranchOnMerge, setting.AllowAutoMerge, setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge,
		setting.AllowUpdateBranch, setting.HasIssues, setting.HasProjects, setting.HasWiki, setting.WebCommitSignoffRequired, setting.IsTemplate,
		setting.HasPullRequests, setting.ActionsEnabled, setting.SHAPinningRequired, setting.CanApprovePullRequestReviews, setting.DependabotAlerts,
		setting.SecretScanningEnabled, setting.RepositoryPushProtection, setting.PrivateVulnerabilityReportingEnabled,
		setting.EnvironmentPreventSelfReview, setting.EnvironmentAdminBypass:
		return "", v.Bool()
	case setting.DependabotSecurityUpdates:
		// 一時停止は宣言できない付随情報で、設定としては有効である
		return "", v.DependabotSecurityUpdates().Enabled()
	case setting.SquashMergeCommit:
		d := v.SquashMergeCommitDefault()
		return "", mergeMessage{Title: string(d.Title), Message: string(d.Message)}
	case setting.MergeCommit:
		d := v.MergeCommitDefault()
		return "", mergeMessage{Title: string(d.Title), Message: string(d.Message)}
	case setting.Description, setting.Homepage:
		return "", v.FreeForm()
	case setting.Topics:
		return "", nonNil(v.Topics())
	case setting.PullRequestCreation:
		return "", string(v.PullRequestCreationPolicy())
	case setting.DefaultBranch:
		return "", v.DefaultBranch()
	case setting.AllowedActions:
		return "", string(v.AllowedActionsPolicy())
	case setting.SelectedActions:
		c := v.SelectedActionsCriteria()
		return "", selectedActions{GitHubOwnedAllowed: c.GitHubOwnedAllowed, VerifiedAllowed: c.VerifiedAllowed, PatternsAllowed: nonNil(c.PatternsAllowed)}
	case setting.DefaultWorkflowPermissions:
		return "", string(v.PermissionLevel())
	case setting.ActionsAccessLevel:
		return "", string(v.AccessLevel())
	case setting.ForkPullRequestApproval:
		return "", string(v.ForkPullRequestApprovalPolicy())
	case setting.PrivateForkPullRequestWorkflows:
		c := v.PrivateForkPullRequestWorkflowConditions()
		return "", privateForkPullRequestWorkflows{
			RunWorkflowsFromForkPullRequests:           c.RunWorkflowsFromForkPullRequests,
			SendWriteTokensToWorkflows:                 c.SendWriteTokensToWorkflows,
			SendSecretsAndVariables:                    c.SendSecretsAndVariables,
			RequireApprovalForForkPullRequestWorkflows: c.RequireApprovalForForkPullRequestWorkflows,
		}
	case setting.RetentionDays:
		return "", v.RetentionDays()
	case setting.OIDCSubject:
		return "", encodeOIDCSubject(v.OIDCSubjectCustomization())
	case setting.DefaultSetupState:
		return "", string(v.CodeScanningDefaultSetupState())
	case setting.DefaultSetupLanguages:
		return "", nonNil(v.CodeScanningLanguages())
	case setting.DefaultSetupQuerySuite:
		return "", string(v.CodeScanningQuerySuite())
	case setting.DefaultSetupThreatModel:
		return "", string(v.CodeScanningThreatModel())
	case setting.EnvironmentDeploymentBranchPolicy:
		return "", encodeDeploymentBranchPolicy(v.DeploymentBranchPolicy())
	case setting.EnvironmentReviewerSet:
		return "", encodeReviewers(v.ReviewerSet())
	case setting.EnvironmentWaitTimer:
		return "", v.WaitTimer()
	case setting.RepositoryVariable, setting.EnvironmentVariable:
		if v.Equal(setting.Absent()) {
			return ExistenceAbsent, nil
		}
		return ExistencePresent, v.VariableValue()
	case setting.EnvironmentResource:
		if v.Equal(setting.Absent()) {
			return ExistenceAbsent, nil
		}
		if !v.Equal(setting.Present()) {
			return invariant.Violated[Existence]("observationview: environment value is neither present nor absent"), nil
		}
		return ExistencePresent, nil
	case setting.RulesetResource:
		if v.Equal(setting.Absent()) {
			return ExistenceAbsent, nil
		}
		return ExistencePresent, encodeRuleset(v.Ruleset())
	}
	return invariant.UnhandledCase[Existence](key), nil
}

// encodeOIDCSubject は、use_default が真のとき、key を示さない。GitHub は use_default が真のとき key を保存せず、設定宣言でも書けないため。
func encodeOIDCSubject(c setting.OIDCSubjectCustomization) oidcSubject {
	subject := oidcSubject{UseDefault: c.UseDefault, UseImmutableSubject: c.UseImmutableSubject}
	if !c.UseDefault {
		subject.IncludeClaimKeys = nonNil(c.IncludeClaimKeys)
	}
	return subject
}

// nonNil は、nil のスライスを長さ 0 のスライスにする。encoding/json は nil のスライスを null で出すため。
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
