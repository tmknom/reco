package changeplanview

import (
	"strconv"
	"strings"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// ValueText は、key の設定の値 v を、変更計画の表示と変更結果の表示に使う1行の表記で返す。
// 表示仕様は変更予定の現在値と、変更対象外の設定の予期しない変化の値に同じ表記を使う。
// GitHub が返した reco の検証していない文字列は引用して、改行や制御文字が変更計画の行を偽装しないようにする。
// setting.Value は種類の判別子を公開していないため、observationview.EncodeValue と同じく key で分岐する。
// 存在する Ruleset の値は1行の表記を持たず、変更計画の表示は値の差から行を組み立てるため止まる。
func ValueText(key setting.Key, v setting.Value) string {
	switch key {
	case setting.DeleteBranchOnMerge, setting.AllowAutoMerge, setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge,
		setting.AllowUpdateBranch, setting.HasIssues, setting.HasProjects, setting.HasWiki, setting.WebCommitSignoffRequired, setting.IsTemplate,
		setting.HasPullRequests, setting.ActionsEnabled, setting.SHAPinningRequired, setting.CanApprovePullRequestReviews, setting.DependabotAlerts,
		setting.SecretScanningEnabled, setting.RepositoryPushProtection, setting.PrivateVulnerabilityReportingEnabled,
		setting.EnvironmentPreventSelfReview, setting.EnvironmentAdminBypass:
		return strconv.FormatBool(v.Bool())
	case setting.DependabotSecurityUpdates:
		if v.DependabotSecurityUpdates() == setting.DependabotSecurityUpdatesPaused {
			return "true (paused by GitHub)"
		}
		return strconv.FormatBool(v.DependabotSecurityUpdates().Enabled())
	case setting.SquashMergeCommit:
		d := v.SquashMergeCommitDefault()
		return "title: " + string(d.Title) + ", message: " + string(d.Message)
	case setting.MergeCommit:
		d := v.MergeCommitDefault()
		return "title: " + string(d.Title) + ", message: " + string(d.Message)
	case setting.Description, setting.Homepage:
		// 未設定は "" と示す
		return strconv.Quote(v.FreeForm())
	case setting.Topics:
		return quotedStringsText(v.Topics())
	case setting.PullRequestCreation:
		return string(v.PullRequestCreationPolicy())
	case setting.DefaultBranch:
		// 名前の / や # も、変更計画の1行のまま区別できるよう引用する
		return strconv.Quote(v.DefaultBranch())
	case setting.AllowedActions:
		return string(v.AllowedActionsPolicy())
	case setting.SelectedActions:
		c := v.SelectedActionsCriteria()
		return "github_owned_allowed: " + strconv.FormatBool(c.GitHubOwnedAllowed) +
			", verified_allowed: " + strconv.FormatBool(c.VerifiedAllowed) +
			", patterns_allowed: " + quotedStringsText(c.PatternsAllowed)
	case setting.DefaultWorkflowPermissions:
		return string(v.PermissionLevel())
	case setting.ActionsAccessLevel:
		return string(v.AccessLevel())
	case setting.ForkPullRequestApproval:
		return string(v.ForkPullRequestApprovalPolicy())
	case setting.PrivateForkPullRequestWorkflows:
		c := v.PrivateForkPullRequestWorkflowConditions()
		return "run_workflows_from_fork_pull_requests: " + strconv.FormatBool(c.RunWorkflowsFromForkPullRequests) +
			", send_write_tokens_to_workflows: " + strconv.FormatBool(c.SendWriteTokensToWorkflows) +
			", send_secrets_and_variables: " + strconv.FormatBool(c.SendSecretsAndVariables) +
			", require_approval_for_fork_pr_workflows: " + strconv.FormatBool(c.RequireApprovalForForkPullRequestWorkflows)
	case setting.RetentionDays:
		return strconv.Itoa(v.RetentionDays())
	case setting.OIDCSubject:
		return oidcSubjectText(v.OIDCSubjectCustomization())
	case setting.DefaultSetupState:
		return string(v.CodeScanningDefaultSetupState())
	case setting.DefaultSetupLanguages:
		return quotedStringsText(v.CodeScanningLanguages())
	case setting.DefaultSetupQuerySuite:
		return string(v.CodeScanningQuerySuite())
	case setting.DefaultSetupThreatModel:
		return string(v.CodeScanningThreatModel())
	case setting.EnvironmentDeploymentBranchPolicy:
		policy := v.DeploymentBranchPolicy()
		if policy.Mode() == setting.DeploymentBranchPolicySelected {
			return string(policy.Mode()) + " " + DeploymentPatternsText(policy.Patterns())
		}
		return string(policy.Mode())
	case setting.EnvironmentReviewerSet:
		return reviewerSetText(v.ReviewerSet())
	case setting.EnvironmentWaitTimer:
		// 単位を添えて、分の数だと表示から分かるようにする
		if v.WaitTimer() == 1 {
			return "1 minute"
		}
		return strconv.Itoa(v.WaitTimer()) + " minutes"
	case setting.RepositoryVariable, setting.EnvironmentVariable:
		if v.Equal(setting.Absent()) {
			return "absent"
		}
		// 引用符で、存在の present と absent と見分けられる
		return strconv.Quote(v.VariableValue())
	case setting.EnvironmentResource:
		return existenceText(v)
	case setting.RulesetResource:
		if v.Equal(setting.Absent()) {
			return "absent"
		}
		return invariant.Violated[string]("changeplanview: ruleset value has no one-line format")
	}
	return invariant.UnhandledCase[string](key)
}

// ItemValueText は、設定グループの省略できる項目 item の値 v を、ValueText と同じ表記で返す。
func ItemValueText(item setting.OptionalItem, v setting.Value) string {
	switch item {
	case setting.OIDCSubjectUseImmutableSubject:
		return strconv.FormatBool(v.Bool())
	}
	return invariant.UnhandledCase[string](item)
}

// DeploymentPatternsText は、デプロイ元制限の個別パターンを [branch "a", tag "b"] の表記で返す。
// 名前は任意の文字を含み得るため引用し、一つのパターンが複数の行に見えないようにする。
func DeploymentPatternsText(patterns []setting.DeploymentPattern) string {
	formatted := make([]string, len(patterns))
	for i, pattern := range patterns {
		formatted[i] = string(pattern.Type) + " " + strconv.Quote(pattern.Name)
	}
	return "[" + strings.Join(formatted, ", ") + "]"
}

// reviewerSetText は、担当者を [User 583231 (octocat), Team 42] の表記で、並びのまま返す。login は持つ担当者にだけ添える。
// 担当者のいない保護ルールは、空集合の [] と見分けられるよう注記を添える。
func reviewerSetText(s setting.ReviewerSet) string {
	reviewers := s.Reviewers()
	formatted := make([]string, len(reviewers))
	for i, reviewer := range reviewers {
		formatted[i] = string(reviewer.Type) + " " + strconv.FormatInt(reviewer.ID, 10)
		if login, ok := s.Login(reviewer); ok {
			formatted[i] += " (" + login + ")"
		}
	}
	text := "[" + strings.Join(formatted, ", ") + "]"
	if s.IsRuleWithoutReviewers() {
		return text + " (protection rule without reviewers)"
	}
	return text
}

// oidcSubjectText は、OIDC トークンの subject クレームのカスタマイズの表記を返す。
// use_default が真のとき key を示さない。GitHub は use_default が真のとき key を保存しないため。省略した項目は示さない。
func oidcSubjectText(c setting.OIDCSubjectCustomization) string {
	var b strings.Builder
	b.WriteString("use_default: " + strconv.FormatBool(c.UseDefault))
	if !c.UseDefault {
		b.WriteString(", include_claim_keys: " + quotedStringsText(c.IncludeClaimKeys))
	}
	if c.UseImmutableSubject != nil {
		b.WriteString(", use_immutable_subject: " + strconv.FormatBool(*c.UseImmutableSubject))
	}
	return b.String()
}

// existenceText は、値を持たない種類のリポジトリリソース (Environment) の存在を present か absent で返す。
func existenceText(v setting.Value) string {
	if v.Equal(setting.Absent()) {
		return "absent"
	}
	if !v.Equal(setting.Present()) {
		return invariant.Violated[string]("changeplanview: environment value is neither present nor absent")
	}
	return "present"
}
