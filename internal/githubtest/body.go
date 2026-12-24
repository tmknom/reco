package githubtest

import (
	"encoding/json"
	"fmt"
	"strings"
)

// 応答本文は、各取得エンドポイントの応答のうち reco が読む項目を持つ。reco が読まない項目を含める型は、その型のコメントに書く。
// 値の組み合わせはテストごとに違うため、項目名だけをここに閉じ、値は各テストが構造体で書く。

// RepositoryBody は、リポジトリの取得の応答本文である。
// Private のゼロ値は公開のリポジトリを、Admin のゼロ値は admin のアクセスを持たないトークンの所有者を表す。
// 3つのマージ方式のゼロ値はどれも無効で、GitHub が取り得ない組み合わせである。マージ方式の値を読む判定や表示を確かめるテストは、値を明示する。
// マージメッセージの4項目は、空文字列のとき、検証用リポジトリで観測した組（squash merge は COMMIT_OR_PR_TITLE と COMMIT_MESSAGES、merge commit は MERGE_MESSAGE と PR_TITLE）を書く。空文字列は reco が解釈しない値で、マージメッセージを読まないテストにまで値の準備を求めないためである。
// SecretScanning と SecretScanningPushProtection は、GitHub と同じく公開で admin のアクセスを持つときだけ security_and_analysis に含め、ゼロ値は disabled を表す。
// Description と Homepage は、空文字列のとき null を書く。GitHub は未設定の説明を null で返すためである。Topics は nil のとき空の配列を書く。
// PullRequestCreationPolicy は、空文字列のとき all を書く。空文字列は reco が解釈しない値のためである。HasPullRequests のゼロ値は、Pull Request が無効の状態を表す。
// DefaultBranch は、空文字列のとき main を書く。GitHub は空文字列のデフォルトブランチを受け付けないためである。
type RepositoryBody struct {
	ID                           int64
	AllowAutoMerge               bool
	DeleteBranchOnMerge          bool
	AllowSquashMerge             bool
	AllowMergeCommit             bool
	AllowRebaseMerge             bool
	AllowUpdateBranch            bool
	SquashMergeCommitTitle       string
	SquashMergeCommitMessage     string
	MergeCommitTitle             string
	MergeCommitMessage           string
	HasIssues                    bool
	HasProjects                  bool
	HasWiki                      bool
	WebCommitSignoffRequired     bool
	Description                  string
	Homepage                     string
	Topics                       []string
	IsTemplate                   bool
	HasPullRequests              bool
	PullRequestCreationPolicy    string
	DefaultBranch                string
	Archived                     bool
	Private                      bool
	Admin                        bool
	SecretScanning               bool
	SecretScanningPushProtection bool
}

// BranchBody は、ブランチの取得の応答本文である。
type BranchBody struct {
	Name string
}

// ActionsPermissionsBody は、Actions が有効なリポジトリの Actions permissions の取得の応答本文である。
type ActionsPermissionsBody struct {
	AllowedActions     string
	SHAPinningRequired bool
}

// ActionsDisabledBody は、Actions が無効なリポジトリの Actions permissions の取得の応答本文である。
// GitHub は無効のときも sha_pinning_required を返すが、allowed_actions は返さない。
const ActionsDisabledBody = `{"enabled": false, "sha_pinning_required": false}`

// SelectedActionsBody は、Selected actions の取得の応答本文である。
type SelectedActionsBody struct {
	GitHubOwnedAllowed bool
	VerifiedAllowed    bool
	PatternsAllowed    []string
}

// WorkflowPermissionsBody は、Workflow permissions の取得の応答本文である。
type WorkflowPermissionsBody struct {
	DefaultWorkflowPermissions   string
	CanApprovePullRequestReviews bool
}

// ActionsAccessBody は、リポジトリ外のワークフローからのアクセスの取得の応答本文である。
type ActionsAccessBody struct {
	AccessLevel string
}

// AutomatedSecurityFixesBody は、Dependabot security updates の取得の応答本文である。
type AutomatedSecurityFixesBody struct {
	Enabled bool
	Paused  bool
}

// PrivateVulnerabilityReportingBody は、Private vulnerability reporting の取得の応答本文である。
type PrivateVulnerabilityReportingBody struct {
	Enabled bool
}

// CodeScanningDefaultSetupBody は、CodeQL Default setup の取得の応答本文である。
// GitHub と同じく、未構成でも4項目を返すよう、QuerySuite と ThreatModel が空なら GitHub が未構成のときに返す値を書き、reco が読まない項目も常に含める。
type CodeScanningDefaultSetupBody struct {
	State       string
	Languages   []string
	QuerySuite  string
	ThreatModel string
}

// ForkPullRequestApprovalBody は、Fork Pull Request ワークフローの承認ポリシーの取得の応答本文である。
type ForkPullRequestApprovalBody struct {
	ApprovalPolicy string
}

// PrivateForkPullRequestWorkflowsBody は、非公開リポジトリの Fork Pull Request ワークフローの実行条件の取得の応答本文である。
type PrivateForkPullRequestWorkflowsBody struct {
	RunWorkflowsFromForkPullRequests           bool
	SendWriteTokensToWorkflows                 bool
	SendSecretsAndVariables                    bool
	RequireApprovalForForkPullRequestWorkflows bool
}

// RetentionBody は、保持期間の取得の応答本文である。
type RetentionBody struct {
	Days               int
	MaximumAllowedDays int
}

// OIDCSubjectBody は、OIDC の subject クレームのカスタマイズの取得の応答本文である。
// GitHub と同じく、IncludeClaimKeys が空なら include_claim_keys を含めず、reco が読まない sub_claim_prefix は常に含める。
type OIDCSubjectBody struct {
	UseDefault          bool
	IncludeClaimKeys    []string
	UseImmutableSubject bool
}

// EnvironmentsBody は、Environment の一覧の1ページの応答本文である。
// TotalCount は GitHub が返す全件数で、このページの要素数とは限らない。
type EnvironmentsBody struct {
	TotalCount   int
	Environments []EnvironmentBody
}

// EnvironmentBody は、Environment の一覧の要素である。
// DeploymentBranchPolicy が nil の要素は deployment_branch_policy を null で返す。nil でなければ、GitHub と同じく branch_policy の保護ルールを含める。
// WaitTimer と RequiredReviewers は、nil ならその保護ルールを含めない。
type EnvironmentBody struct {
	ID                     int64
	Name                   string
	DeploymentBranchPolicy *DeploymentBranchPolicyBody
	WaitTimer              *int
	RequiredReviewers      *RequiredReviewersBody
	CanAdminsBypass        bool
}

// DeploymentBranchPolicyBody は、Environment の deployment_branch_policy である。
type DeploymentBranchPolicyBody struct {
	ProtectedBranches    bool
	CustomBranchPolicies bool
}

// RequiredReviewersBody は、required_reviewers の保護ルールである。
type RequiredReviewersBody struct {
	PreventSelfReview bool
	Reviewers         []ReviewerBody
}

// ReviewerBody は、required_reviewers の保護ルールの担当者である。Type は User か Team。
type ReviewerBody struct {
	Type string
	ID   int64
}

// DeploymentBranchPoliciesBody は、デプロイ元パターンの一覧の1ページの応答本文である。
// TotalCount は GitHub が返す全件数で、このページの要素数とは限らない。
type DeploymentBranchPoliciesBody struct {
	TotalCount int
	Patterns   []DeploymentPatternBody
}

// DeploymentPatternBody は、デプロイ元パターンの一覧の要素と、作成の正常応答の本文である。Type は branch か tag。
type DeploymentPatternBody struct {
	ID   int64
	Name string
	Type string
}

// VariablesBody は、変数の一覧の1ページの応答本文である。
// TotalCount は GitHub が返す全件数で、このページの要素数とは限らない。
type VariablesBody struct {
	TotalCount int
	Variables  []VariableBody
}

// VariableBody は、変数の一覧の要素である。
type VariableBody struct {
	Name  string
	Value string
}

// EnvironmentSecretsBody は、Environment Secret の一覧の1ページの応答本文である。
// TotalCount は GitHub が返す全件数で、このページの要素数とは限らない。
type EnvironmentSecretsBody struct {
	TotalCount int
	Secrets    []EnvironmentSecretBody
}

// EnvironmentSecretBody は、Environment Secret の一覧の要素である。reco が読まない created_at を常に含め、created_at と updated_at は固定の日時を書く。
type EnvironmentSecretBody struct {
	Name string
}

// RulesetsBody は、Ruleset の一覧の応答本文である。GitHub と同じく total_count を持たない配列で返す。
type RulesetsBody []RulesetSummaryBody

// RulesetSummaryBody は、Ruleset の一覧の要素のうち、reco が読む項目である。
type RulesetSummaryBody struct {
	ID   int64
	Name string
}

// RulesetBody は、Ruleset の取得の応答本文である。conditions は ref_name に Include と Exclude を持つ形で返す。
// Rules はルールの要素の JSON で、型ごとに形が違い、解釈しない部分を持つ要素もテストに使うため、各テストが書く。
type RulesetBody struct {
	ID           int64
	Name         string
	Target       string
	Enforcement  string
	Include      []string
	Exclude      []string
	BypassActors []BypassActorBody
	Rules        []string
}

// BypassActorBody は、Ruleset の Bypass の要素である。ActorType が DeployKey の要素は、GitHub と同じく actor_id を null で返す。
type BypassActorBody struct {
	ActorType  string
	ActorID    int64
	BypassMode string
}

// PullRequestRuleBody は、pull_request のルールの要素である。GitHub と同じく、任意の3項目を既定値で返す。
type PullRequestRuleBody struct {
	RequiredApprovingReviewCount   int
	DismissStaleReviewsOnPush      bool
	RequireCodeOwnerReview         bool
	RequireLastPushApproval        bool
	RequiredReviewThreadResolution bool
}

// DeletionRuleBody は、deletion のルールの要素である。
const DeletionRuleBody = `{"type": "deletion"}`

// JSON は応答本文を返す。
func (b RepositoryBody) JSON() string {
	securityAndAnalysis := ""
	if !b.Private && b.Admin {
		securityAndAnalysis = fmt.Sprintf(`, "security_and_analysis": {"secret_scanning": {"status": %s}, "secret_scanning_push_protection": {"status": %s}}`,
			jsonString(securityStatus(b.SecretScanning)), jsonString(securityStatus(b.SecretScanningPushProtection)))
	}
	return fmt.Sprintf(`{"id": %d, "allow_auto_merge": %t, "delete_branch_on_merge": %t, `+
		`"allow_squash_merge": %t, "allow_merge_commit": %t, "allow_rebase_merge": %t, "allow_update_branch": %t, `+
		`"squash_merge_commit_title": %s, "squash_merge_commit_message": %s, "merge_commit_title": %s, "merge_commit_message": %s, `+
		`"has_issues": %t, "has_projects": %t, "has_wiki": %t, "web_commit_signoff_required": %t, `+
		`"description": %s, "homepage": %s, "topics": %s, "is_template": %t, "has_pull_requests": %t, "pull_request_creation_policy": %s, `+
		`"default_branch": %s, "archived": %t, "private": %t, "permissions": {"admin": %t}%s}`,
		b.ID, b.AllowAutoMerge, b.DeleteBranchOnMerge, b.AllowSquashMerge, b.AllowMergeCommit, b.AllowRebaseMerge, b.AllowUpdateBranch,
		jsonString(orDefault(b.SquashMergeCommitTitle, "COMMIT_OR_PR_TITLE")), jsonString(orDefault(b.SquashMergeCommitMessage, "COMMIT_MESSAGES")),
		jsonString(orDefault(b.MergeCommitTitle, "MERGE_MESSAGE")), jsonString(orDefault(b.MergeCommitMessage, "PR_TITLE")),
		b.HasIssues, b.HasProjects, b.HasWiki, b.WebCommitSignoffRequired,
		nullableJSONString(b.Description), nullableJSONString(b.Homepage), jsonStrings(b.Topics), b.IsTemplate, b.HasPullRequests,
		jsonString(orDefault(b.PullRequestCreationPolicy, "all")), jsonString(orDefault(b.DefaultBranch, "main")), b.Archived,
		b.Private, b.Admin, securityAndAnalysis)
}

// JSON は応答本文を返す。
func (b BranchBody) JSON() string {
	return fmt.Sprintf(`{"name": %s}`, jsonString(b.Name))
}

// JSON は応答本文を返す。
func (b ActionsPermissionsBody) JSON() string {
	return fmt.Sprintf(`{"enabled": true, "allowed_actions": %s, "sha_pinning_required": %t}`, jsonString(b.AllowedActions), b.SHAPinningRequired)
}

// JSON は応答本文を返す。
func (b SelectedActionsBody) JSON() string {
	return fmt.Sprintf(`{"github_owned_allowed": %t, "verified_allowed": %t, "patterns_allowed": %s}`,
		b.GitHubOwnedAllowed, b.VerifiedAllowed, jsonStrings(b.PatternsAllowed))
}

// JSON は応答本文を返す。
func (b WorkflowPermissionsBody) JSON() string {
	return fmt.Sprintf(`{"default_workflow_permissions": %s, "can_approve_pull_request_reviews": %t}`, jsonString(b.DefaultWorkflowPermissions), b.CanApprovePullRequestReviews)
}

// JSON は応答本文を返す。
func (b ActionsAccessBody) JSON() string {
	return fmt.Sprintf(`{"access_level": %s}`, jsonString(b.AccessLevel))
}

// JSON は応答本文を返す。
func (b AutomatedSecurityFixesBody) JSON() string {
	return fmt.Sprintf(`{"enabled": %t, "paused": %t}`, b.Enabled, b.Paused)
}

// JSON は応答本文を返す。
func (b PrivateVulnerabilityReportingBody) JSON() string {
	return fmt.Sprintf(`{"enabled": %t}`, b.Enabled)
}

// JSON は応答本文を返す。
func (b CodeScanningDefaultSetupBody) JSON() string {
	return fmt.Sprintf(
		`{"state": %s, "languages": %s, "query_suite": %s, "threat_model": %s, "updated_at": null, "schedule": null, "runner_type": "standard", "runner_label": null}`,
		jsonString(b.State), jsonStrings(b.Languages), jsonString(orDefault(b.QuerySuite, "default")), jsonString(orDefault(b.ThreatModel, "remote")),
	)
}

// JSON は応答本文を返す。
func (b ForkPullRequestApprovalBody) JSON() string {
	return fmt.Sprintf(`{"approval_policy": %s}`, jsonString(b.ApprovalPolicy))
}

// JSON は応答本文を返す。
func (b PrivateForkPullRequestWorkflowsBody) JSON() string {
	return fmt.Sprintf(
		`{"run_workflows_from_fork_pull_requests": %t, "send_write_tokens_to_workflows": %t, "send_secrets_and_variables": %t, "require_approval_for_fork_pr_workflows": %t}`,
		b.RunWorkflowsFromForkPullRequests, b.SendWriteTokensToWorkflows, b.SendSecretsAndVariables, b.RequireApprovalForForkPullRequestWorkflows,
	)
}

// JSON は応答本文を返す。
func (b RetentionBody) JSON() string {
	return fmt.Sprintf(`{"days": %d, "maximum_allowed_days": %d}`, b.Days, b.MaximumAllowedDays)
}

// JSON は応答本文を返す。
func (b OIDCSubjectBody) JSON() string {
	keys := ""
	if len(b.IncludeClaimKeys) > 0 {
		keys = `, "include_claim_keys": ` + jsonStrings(b.IncludeClaimKeys)
	}
	return fmt.Sprintf(`{"use_default": %t, "use_immutable_subject": %t%s, "sub_claim_prefix": "repo:owner/repo"}`, b.UseDefault, b.UseImmutableSubject, keys)
}

// JSON は応答本文を返す。
func (b EnvironmentsBody) JSON() string {
	environments := make([]string, len(b.Environments))
	for i, e := range b.Environments {
		environments[i] = e.JSON()
	}
	return fmt.Sprintf(`{"total_count": %d, "environments": [%s]}`, b.TotalCount, strings.Join(environments, ", "))
}

// JSON は Environment の1件の応答本文を返す。一覧の要素と同じ形で、保護ルールは GitHub が返した並び（required_reviewers、wait_timer、branch_policy）で並べる。
func (b EnvironmentBody) JSON() string {
	var rules []string
	if r := b.RequiredReviewers; r != nil {
		reviewers := make([]string, len(r.Reviewers))
		for i, reviewer := range r.Reviewers {
			reviewers[i] = fmt.Sprintf(`{"type": %s, "reviewer": {"id": %d}}`, jsonString(reviewer.Type), reviewer.ID)
		}
		rules = append(rules, fmt.Sprintf(`{"type": "required_reviewers", "prevent_self_review": %t, "reviewers": [%s]}`,
			r.PreventSelfReview, strings.Join(reviewers, ", ")))
	}
	if b.WaitTimer != nil {
		rules = append(rules, fmt.Sprintf(`{"type": "wait_timer", "wait_timer": %d}`, *b.WaitTimer))
	}
	policy := "null"
	if p := b.DeploymentBranchPolicy; p != nil {
		rules = append(rules, `{"type": "branch_policy"}`)
		policy = fmt.Sprintf(`{"protected_branches": %t, "custom_branch_policies": %t}`, p.ProtectedBranches, p.CustomBranchPolicies)
	}
	return fmt.Sprintf(`{"id": %d, "name": %s, "can_admins_bypass": %t, "protection_rules": [%s], "deployment_branch_policy": %s}`,
		b.ID, jsonString(b.Name), b.CanAdminsBypass, strings.Join(rules, ", "), policy)
}

// JSON は応答本文を返す。
func (b DeploymentBranchPoliciesBody) JSON() string {
	patterns := make([]string, len(b.Patterns))
	for i, p := range b.Patterns {
		patterns[i] = p.JSON()
	}
	return fmt.Sprintf(`{"total_count": %d, "branch_policies": [%s]}`, b.TotalCount, strings.Join(patterns, ", "))
}

// JSON は応答本文を返す。
func (b DeploymentPatternBody) JSON() string {
	return fmt.Sprintf(`{"id": %d, "name": %s, "type": %s}`, b.ID, jsonString(b.Name), jsonString(b.Type))
}

// JSON は応答本文を返す。
func (b VariablesBody) JSON() string {
	variables := make([]string, len(b.Variables))
	for i, v := range b.Variables {
		variables[i] = v.JSON()
	}
	return fmt.Sprintf(`{"total_count": %d, "variables": [%s]}`, b.TotalCount, strings.Join(variables, ", "))
}

// JSON は変数の1件の応答本文を返す。
func (b VariableBody) JSON() string {
	return fmt.Sprintf(`{"name": %s, "value": %s}`, jsonString(b.Name), jsonString(b.Value))
}

// JSON は応答本文を返す。
func (b EnvironmentSecretsBody) JSON() string {
	secrets := make([]string, len(b.Secrets))
	for i, s := range b.Secrets {
		secrets[i] = fmt.Sprintf(`{"name": %s, "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z"}`, jsonString(s.Name))
	}
	return fmt.Sprintf(`{"total_count": %d, "secrets": [%s]}`, b.TotalCount, strings.Join(secrets, ", "))
}

// JSON は応答本文を返す。
func (b RulesetsBody) JSON() string {
	rulesets := make([]string, len(b))
	for i, r := range b {
		rulesets[i] = fmt.Sprintf(`{"id": %d, "name": %s}`, r.ID, jsonString(r.Name))
	}
	return "[" + strings.Join(rulesets, ", ") + "]"
}

// JSON は応答本文を返す。
func (b RulesetBody) JSON() string {
	actors := make([]string, len(b.BypassActors))
	for i, a := range b.BypassActors {
		actors[i] = a.JSON()
	}
	return fmt.Sprintf(`{"id": %d, "name": %s, "target": %s, "enforcement": %s, "conditions": {"ref_name": {"include": %s, "exclude": %s}}, "bypass_actors": [%s], "rules": [%s]}`,
		b.ID, jsonString(b.Name), jsonString(b.Target), jsonString(b.Enforcement), jsonStrings(b.Include), jsonStrings(b.Exclude), strings.Join(actors, ", "), strings.Join(b.Rules, ", "))
}

// JSON は Bypass の要素を返す。
func (b BypassActorBody) JSON() string {
	id := "null"
	if b.ActorType != "DeployKey" {
		id = fmt.Sprint(b.ActorID)
	}
	return fmt.Sprintf(`{"actor_type": %s, "actor_id": %s, "bypass_mode": %s}`, jsonString(b.ActorType), id, jsonString(b.BypassMode))
}

// JSON はルールの要素を返す。
func (b PullRequestRuleBody) JSON() string {
	return fmt.Sprintf(`{"type": "pull_request", "parameters": {"required_approving_review_count": %d, "dismiss_stale_reviews_on_push": %t, `+
		`"require_code_owner_review": %t, "require_last_push_approval": %t, "required_review_thread_resolution": %t, `+
		`"allowed_merge_methods": ["merge", "squash", "rebase"], "require_extra_approval_for_unattributed_changes": true, "required_reviewers": []}}`,
		b.RequiredApprovingReviewCount, b.DismissStaleReviewsOnPush, b.RequireCodeOwnerReview, b.RequireLastPushApproval, b.RequiredReviewThreadResolution)
}

// jsonStrings は ss を JSON の文字列の配列として返す。nil も空の配列にする。
func jsonStrings(ss []string) string {
	quoted := make([]string, len(ss))
	for i, s := range ss {
		quoted[i] = jsonString(s)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// nullableJSONString は、空文字列を null に、それ以外を JSON の文字列にして返す。
func nullableJSONString(s string) string {
	if s == "" {
		return "null"
	}
	return jsonString(s)
}

// jsonString は s を JSON の文字列として返す。
func jsonString(s string) string {
	// string の Marshal は失敗しない
	data, _ := json.Marshal(s)
	return string(data)
}

// securityStatus は security_and_analysis の項目の status を返す。
func securityStatus(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}

// orDefault は s が空文字列なら fallback を、そうでなければ s を返す。
func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
