package setting

import (
	"slices"
	"strconv"

	"github.com/tmknom/reco/internal/invariant"
)

// Value は、一つの設定の値。期待値と観測値のどちらも、同じ設定についてはこの値で表す。
// リポジトリリソースそのものでは、存在すること (値を持つ種類の Variable と Ruleset では値を伴う) と存在しないことも、この値で表す。
// GitHub が付ける ID は含めない (ドメインモデルのリポジトリリソースの同一性)。
// 種別の違う設定の値を一つの並びで扱うため、値の種別を持つ。
// ゼロ値は値がないことを表す。
// 種別ごとに使わないフィールドをゼロ値に保つため、フィールドを公開せず、コンストラクタでだけ作る。
// 種別ごとの値を返すメソッド (Bool、Ruleset など) は、その種別の値にだけ呼ぶ。ほかの種別では、使わないフィールドのゼロ値を値として読ませないよう止まる。
// 二つの値が同じかどうかは Equal で判定する。許可パターンのスライスを持つため、== はコンパイルエラーになる。
type Value struct {
	kind              valueKind
	boolean           bool
	level             PermissionLevel
	policy            AllowedActionsPolicy
	criteria          SelectedActionsCriteria
	accessLevel       AccessLevel
	approvalPolicy    ForkPullRequestApprovalPolicy
	creationPolicy    PullRequestCreationPolicy
	conditions        PrivateForkPullRequestWorkflowConditions
	days              int
	minutes           int
	customization     OIDCSubjectCustomization
	squashDefault     SquashMergeCommitDefault
	mergeDefault      MergeCommitDefault
	branchPolicy      DeploymentBranchPolicy
	reviewerSet       ReviewerSet
	securityUpdates   DependabotSecurityUpdatesState
	defaultSetupState CodeScanningDefaultSetupState
	languages         []string
	querySuite        CodeScanningQuerySuite
	threatModel       CodeScanningThreatModel
	variable          string
	freeForm          string
	topics            []string
	defaultBranch     string
	ruleset           Ruleset
}

type valueKind int

const (
	kindNone valueKind = iota
	kindBool
	kindPermissionLevel
	kindAllowedActionsPolicy
	kindSelectedActionsCriteria
	kindAccessLevel
	kindForkPullRequestApprovalPolicy
	kindPullRequestCreationPolicy
	kindPrivateForkPullRequestWorkflowConditions
	kindRetentionDays
	kindWaitTimer
	kindOIDCSubjectCustomization
	kindSquashMergeCommitDefault
	kindMergeCommitDefault
	kindDeploymentBranchPolicy
	kindReviewerSet
	kindDependabotSecurityUpdates
	kindCodeScanningDefaultSetupState
	kindCodeScanningLanguages
	kindCodeScanningQuerySuite
	kindCodeScanningThreatModel
	kindVariable
	kindFreeForm
	kindTopics
	kindDefaultBranch
	kindRuleset
	kindPresent
	kindAbsent
)

// BoolValue は、真偽値の設定の値を作る。
func BoolValue(b bool) Value {
	return Value{kind: kindBool, boolean: b}
}

// PermissionLevelValue は、ワークフローの GITHUB_TOKEN の既定権限の値を作る。
func PermissionLevelValue(level PermissionLevel) Value {
	return Value{kind: kindPermissionLevel, level: level}
}

// AllowedActionsPolicyValue は、Actions 許可ポリシーの値を作る。
func AllowedActionsPolicyValue(policy AllowedActionsPolicy) Value {
	return Value{kind: kindAllowedActionsPolicy, policy: policy}
}

// SelectedActionsCriteriaValue は、選択方式の Actions 許可条件の値を作る。
// 呼び出し側があとで書き換えても値が変わらないように、許可パターンを複製して持つ。
func SelectedActionsCriteriaValue(criteria SelectedActionsCriteria) Value {
	criteria.PatternsAllowed = slices.Clone(criteria.PatternsAllowed)
	return Value{kind: kindSelectedActionsCriteria, criteria: criteria}
}

// AccessLevelValue は、リポジトリ外のワークフローからのアクセスの範囲の値を作る。
func AccessLevelValue(level AccessLevel) Value {
	return Value{kind: kindAccessLevel, accessLevel: level}
}

// ForkPullRequestApprovalPolicyValue は、Fork Pull Request ワークフローの承認ポリシーの値を作る。
func ForkPullRequestApprovalPolicyValue(policy ForkPullRequestApprovalPolicy) Value {
	return Value{kind: kindForkPullRequestApprovalPolicy, approvalPolicy: policy}
}

// PullRequestCreationPolicyValue は、Pull Request の作成制限の値を作る。
func PullRequestCreationPolicyValue(policy PullRequestCreationPolicy) Value {
	return Value{kind: kindPullRequestCreationPolicy, creationPolicy: policy}
}

// PrivateForkPullRequestWorkflowConditionsValue は、非公開リポジトリの Fork Pull Request ワークフローの実行条件の値を作る。
func PrivateForkPullRequestWorkflowConditionsValue(conditions PrivateForkPullRequestWorkflowConditions) Value {
	return Value{kind: kindPrivateForkPullRequestWorkflowConditions, conditions: conditions}
}

// RetentionDaysValue は、保持日数の値を作る。範囲の外の日数も観測値としてあり得るため、範囲を確かめない。
func RetentionDaysValue(days int) Value {
	return Value{kind: kindRetentionDays, days: days}
}

// WaitTimerValue は、Environment のデプロイの待機時間を分の数で表す値を作る。
func WaitTimerValue(minutes int) Value {
	return Value{kind: kindWaitTimer, minutes: minutes}
}

// OIDCSubjectCustomizationValue は、OIDC トークンの subject クレームのカスタマイズの値を作る。
// 呼び出し側があとで書き換えても値が変わらないように、key の並びと UseImmutableSubject の指す先を複製して持つ。並びは整列しない。
func OIDCSubjectCustomizationValue(c OIDCSubjectCustomization) Value {
	return Value{kind: kindOIDCSubjectCustomization, customization: c.clone()}
}

// SquashMergeCommitDefaultValue は、squash merge のマージメッセージの値を作る。観測値は GitHub が更新で受け付けない組にもなるため、組を確かめない。
func SquashMergeCommitDefaultValue(d SquashMergeCommitDefault) Value {
	return Value{kind: kindSquashMergeCommitDefault, squashDefault: d}
}

// MergeCommitDefaultValue は、merge commit のマージメッセージの値を作る。観測値は GitHub が更新で受け付けない組にもなるため、組を確かめない。
func MergeCommitDefaultValue(d MergeCommitDefault) Value {
	return Value{kind: kindMergeCommitDefault, mergeDefault: d}
}

// DeploymentBranchPolicyValue は、Environment のデプロイ元制限の値を作る。
// 呼び出し側があとで書き換えても値が変わらないように、個別パターンを複製して持つ。
func DeploymentBranchPolicyValue(policy DeploymentBranchPolicy) Value {
	policy.Patterns = slices.Clone(policy.Patterns)
	return Value{kind: kindDeploymentBranchPolicy, branchPolicy: policy}
}

// ReviewerSetValue は、Environment の担当者の集合の値を作る。
func ReviewerSetValue(s ReviewerSet) Value {
	return Value{kind: kindReviewerSet, reviewerSet: s}
}

// DependabotSecurityUpdatesValue は、Dependabot security updates の値を作る。
// 未定義の値は Enabled が偽を返して無効と同じ値に見えるため、確かめていない値を無効として通さないよう止まる。
func DependabotSecurityUpdatesValue(state DependabotSecurityUpdatesState) Value {
	if !state.valid() {
		return invariant.Violated[Value]("setting: undefined dependabot security updates value")
	}
	return Value{kind: kindDependabotSecurityUpdates, securityUpdates: state}
}

// CodeScanningDefaultSetupStateValue は、CodeQL Default setup の状態の値を作る。
func CodeScanningDefaultSetupStateValue(state CodeScanningDefaultSetupState) Value {
	return Value{kind: kindCodeScanningDefaultSetupState, defaultSetupState: state}
}

// CodeScanningLanguagesValue は、構成済みの CodeQL Default setup が解析する言語の値を作る。
// 呼び出し側があとで書き換えても値が変わらないように、言語の並びを複製して持つ。並びは整列しない。
func CodeScanningLanguagesValue(languages []string) Value {
	return Value{kind: kindCodeScanningLanguages, languages: slices.Clone(languages)}
}

// CodeScanningQuerySuiteValue は、構成済みの CodeQL Default setup の Query suite の値を作る。
func CodeScanningQuerySuiteValue(suite CodeScanningQuerySuite) Value {
	return Value{kind: kindCodeScanningQuerySuite, querySuite: suite}
}

// CodeScanningThreatModelValue は、構成済みの CodeQL Default setup の Threat model の値を作る。
func CodeScanningThreatModelValue(model CodeScanningThreatModel) Value {
	return Value{kind: kindCodeScanningThreatModel, threatModel: model}
}

// VariableValue は、Variable が存在し、値が value であることを表す値を作る。
func VariableValue(value string) Value {
	return Value{kind: kindVariable, variable: value}
}

// FreeFormValue は、リポジトリの説明や Homepage のような、値が自由な文字列の設定の値を作る。空文字列は値がないこと (未設定) を表す。
// 観測値は宣言の入力検証を通らない文字列でもあり得るため、ここでは検証しない。
func FreeFormValue(s string) Value {
	return Value{kind: kindFreeForm, freeForm: s}
}

// TopicsValue は、Topics の名前の集合の値を作る。
// 呼び出し側があとで書き換えても値が変わらないように、名前の並びを複製して持つ。並びは整列しない。
// 観測値は宣言の入力検証を通らない名前でもあり得るため、ここでは検証しない。
func TopicsValue(topics []string) Value {
	return Value{kind: kindTopics, topics: slices.Clone(topics)}
}

// DefaultBranchValue は、デフォルトブランチの名前の値を作る。値が自由な文字列の設定と違い、空文字列は未設定を表さない。
// 観測値は宣言の入力検証を通らない名前でもあり得るため、ここでは検証しない。
func DefaultBranchValue(name string) Value {
	return Value{kind: kindDefaultBranch, defaultBranch: name}
}

// RulesetValue は、Ruleset が存在し、値が r であることを表す値を作る。
// 呼び出し側があとで書き換えても値が変わらないように、スライスと ref_name の条件を複製して持つ。
func RulesetValue(r Ruleset) Value {
	return Value{kind: kindRuleset, ruleset: r.clone()}
}

// Present は、値を持たない種類のリポジトリリソース (Environment) が存在することを表す値を作る。
func Present() Value {
	return Value{kind: kindPresent}
}

// Absent は、リポジトリリソースが存在しないことを表す値を作る。値が空文字列で存在する VariableValue("") とは別の値である。
func Absent() Value {
	return Value{kind: kindAbsent}
}

// Equal は、二つの値が設定の意味で同じ値かどうかを返す。
// 値のないゼロ値と比べようとすると止まる。同じ値として扱うと、確かめていない値が一致や変更前提の成立として黙って通るため。
// 種別ごとに使わないフィールドはゼロ値のため、種別で分岐せずに全フィールドを比べる。
// 設定グループの省略できる項目は、両方の値が持つときだけ比べる。期待値が省略した項目の違いで照合、変更前提、期待状態の確認を止めないため。
// そのため項目を省略した値との比較は推移的でなく、すべての項目を比べるのは、項目を必ず持つ観測値どうしの比較に限る。
func (v Value) Equal(other Value) bool {
	if v.kind == kindNone || other.kind == kindNone {
		return invariant.Violated[bool]("setting: no value to compare")
	}
	return v.kind == other.kind &&
		v.boolean == other.boolean &&
		v.level == other.level &&
		v.policy == other.policy &&
		v.criteria.equal(other.criteria) &&
		v.accessLevel == other.accessLevel &&
		v.approvalPolicy == other.approvalPolicy &&
		v.creationPolicy == other.creationPolicy &&
		v.conditions == other.conditions &&
		v.days == other.days &&
		v.minutes == other.minutes &&
		v.customization.equal(other.customization) &&
		v.squashDefault == other.squashDefault &&
		v.mergeDefault == other.mergeDefault &&
		v.branchPolicy.equal(other.branchPolicy) &&
		v.reviewerSet.equal(other.reviewerSet) &&
		v.securityUpdates.Enabled() == other.securityUpdates.Enabled() &&
		v.defaultSetupState == other.defaultSetupState &&
		slices.Equal(languageSet(v.languages), languageSet(other.languages)) &&
		v.querySuite == other.querySuite &&
		v.threatModel == other.threatModel &&
		v.variable == other.variable &&
		v.freeForm == other.freeForm &&
		slices.Equal(topicSet(v.topics), topicSet(other.topics)) &&
		v.defaultBranch == other.defaultBranch &&
		v.ruleset.equal(other.ruleset)
}

// String は、表示に使う表記で値を返す。値のないゼロ値と Ruleset の値は 1 行の表記を持たず、止まる。
// fmt は %s に渡した値の String の panic を回復して出力に埋めるため、呼び出し側は String を明示的に呼ぶ。
func (v Value) String() string {
	switch v.kind {
	case kindBool:
		return strconv.FormatBool(v.boolean)
	case kindPermissionLevel:
		return string(v.level)
	case kindAllowedActionsPolicy:
		return string(v.policy)
	case kindSelectedActionsCriteria:
		return "github_owned_allowed: " + strconv.FormatBool(v.criteria.GitHubOwnedAllowed) +
			", verified_allowed: " + strconv.FormatBool(v.criteria.VerifiedAllowed) +
			", patterns_allowed: " + v.criteria.PatternsAllowedString()
	case kindAccessLevel:
		return string(v.accessLevel)
	case kindForkPullRequestApprovalPolicy:
		return string(v.approvalPolicy)
	case kindPullRequestCreationPolicy:
		return string(v.creationPolicy)
	case kindPrivateForkPullRequestWorkflowConditions:
		return "run_workflows_from_fork_pull_requests: " + strconv.FormatBool(v.conditions.RunWorkflowsFromForkPullRequests) +
			", send_write_tokens_to_workflows: " + strconv.FormatBool(v.conditions.SendWriteTokensToWorkflows) +
			", send_secrets_and_variables: " + strconv.FormatBool(v.conditions.SendSecretsAndVariables) +
			", require_approval_for_fork_pr_workflows: " + strconv.FormatBool(v.conditions.RequireApprovalForForkPullRequestWorkflows)
	case kindRetentionDays:
		return strconv.Itoa(v.days)
	case kindWaitTimer:
		// 単位を添えて、分の数だと表示から分かるようにする
		if v.minutes == 1 {
			return "1 minute"
		}
		return strconv.Itoa(v.minutes) + " minutes"
	case kindOIDCSubjectCustomization:
		return v.customization.format()
	case kindSquashMergeCommitDefault:
		return "title: " + string(v.squashDefault.Title) + ", message: " + string(v.squashDefault.Message)
	case kindMergeCommitDefault:
		return "title: " + string(v.mergeDefault.Title) + ", message: " + string(v.mergeDefault.Message)
	case kindDeploymentBranchPolicy:
		if v.branchPolicy.Mode == DeploymentBranchPolicySelected {
			return string(v.branchPolicy.Mode) + " " + v.branchPolicy.PatternsString()
		}
		return string(v.branchPolicy.Mode)
	case kindReviewerSet:
		return v.reviewerSet.String()
	case kindDependabotSecurityUpdates:
		if v.securityUpdates == DependabotSecurityUpdatesPaused {
			return "true (paused by GitHub)"
		}
		return strconv.FormatBool(v.securityUpdates.Enabled())
	case kindCodeScanningDefaultSetupState:
		return string(v.defaultSetupState)
	case kindCodeScanningLanguages:
		return languagesString(v.languages)
	case kindCodeScanningQuerySuite:
		return string(v.querySuite)
	case kindCodeScanningThreatModel:
		return string(v.threatModel)
	case kindVariable:
		// 値の改行や制御文字が変更計画の行を偽装しないよう、エスケープした1行で示す。引用符で、存在の present と absent と見分けられる
		return strconv.Quote(v.variable)
	case kindFreeForm:
		// Variable の値と同じく、改行や制御文字が変更計画の行を偽装しないよう、エスケープした1行で示す。未設定は "" と示す
		return strconv.Quote(v.freeForm)
	case kindTopics:
		return topicsString(v.topics)
	case kindDefaultBranch:
		// 名前の / や # と、観測値の改行や制御文字を、変更計画の1行のまま区別できるよう引用する
		return strconv.Quote(v.defaultBranch)
	case kindPresent:
		return "present"
	case kindAbsent:
		return "absent"
	case kindRuleset:
		// 1行の表記を持たない。変更計画の表示は値の差から行を組み立てる
		return invariant.Violated[string]("setting: ruleset value has no one-line format")
	case kindNone:
	}
	return invariant.Violated[string]("setting: no value to format")
}

// Bool は、真偽値の設定の値を返す。
func (v Value) Bool() bool {
	v.requireKind(kindBool, "a boolean")
	return v.boolean
}

// PermissionLevel は、ワークフローの GITHUB_TOKEN の既定権限の値を返す。
func (v Value) PermissionLevel() PermissionLevel {
	v.requireKind(kindPermissionLevel, "a permission level")
	return v.level
}

// AllowedActionsPolicy は、Actions 許可ポリシーの値を返す。
func (v Value) AllowedActionsPolicy() AllowedActionsPolicy {
	v.requireKind(kindAllowedActionsPolicy, "an allowed actions policy")
	return v.policy
}

// SelectedActionsCriteria は、選択方式の Actions 許可条件の値を返す。
// 戻り値の書き換えが値に及ばないように、許可パターンは複製を返す。
func (v Value) SelectedActionsCriteria() SelectedActionsCriteria {
	v.requireKind(kindSelectedActionsCriteria, "selected actions criteria")
	criteria := v.criteria
	criteria.PatternsAllowed = slices.Clone(criteria.PatternsAllowed)
	return criteria
}

// AccessLevel は、リポジトリ外のワークフローからのアクセスの範囲の値を返す。
func (v Value) AccessLevel() AccessLevel {
	v.requireKind(kindAccessLevel, "an access level")
	return v.accessLevel
}

// ForkPullRequestApprovalPolicy は、Fork Pull Request ワークフローの承認ポリシーの値を返す。
func (v Value) ForkPullRequestApprovalPolicy() ForkPullRequestApprovalPolicy {
	v.requireKind(kindForkPullRequestApprovalPolicy, "a fork pull request approval policy")
	return v.approvalPolicy
}

// PullRequestCreationPolicy は、Pull Request の作成制限の値を返す。
func (v Value) PullRequestCreationPolicy() PullRequestCreationPolicy {
	v.requireKind(kindPullRequestCreationPolicy, "a pull request creation policy")
	return v.creationPolicy
}

// PrivateForkPullRequestWorkflowConditions は、非公開リポジトリの Fork Pull Request ワークフローの実行条件の値を返す。
func (v Value) PrivateForkPullRequestWorkflowConditions() PrivateForkPullRequestWorkflowConditions {
	v.requireKind(kindPrivateForkPullRequestWorkflowConditions, "private fork pull request workflow conditions")
	return v.conditions
}

// RetentionDays は、保持日数の値を返す。
func (v Value) RetentionDays() int {
	v.requireKind(kindRetentionDays, "retention days")
	return v.days
}

// WaitTimer は、デプロイの待機時間の分の数を返す。
func (v Value) WaitTimer() int {
	v.requireKind(kindWaitTimer, "a wait timer")
	return v.minutes
}

// OIDCSubjectCustomization は、OIDC トークンの subject クレームのカスタマイズの値を返す。
// 戻り値の書き換えが値に及ばないように、複製を返す。
func (v Value) OIDCSubjectCustomization() OIDCSubjectCustomization {
	v.requireKind(kindOIDCSubjectCustomization, "an oidc subject customization")
	return v.customization.clone()
}

// SquashMergeCommitDefault は、squash merge のマージメッセージの値を返す。
func (v Value) SquashMergeCommitDefault() SquashMergeCommitDefault {
	v.requireKind(kindSquashMergeCommitDefault, "a squash merge commit default")
	return v.squashDefault
}

// MergeCommitDefault は、merge commit のマージメッセージの値を返す。
func (v Value) MergeCommitDefault() MergeCommitDefault {
	v.requireKind(kindMergeCommitDefault, "a merge commit default")
	return v.mergeDefault
}

// WithItemsDeclaredIn は、declared が省略した設定グループの項目を v から除いた値を返す。省略した項目を変更計画に示さず、変更前提でも比べないようにするため。
// 種別ごとに使わないフィールドはゼロ値のため、種別で分岐しない。省略しても GitHub が値を保持する項目だけを除き、ほかの種別の値はそのまま返る。
func (v Value) WithItemsDeclaredIn(declared Value) Value {
	if declared.customization.UseImmutableSubject == nil {
		v.customization.UseImmutableSubject = nil
	}
	return v
}

// DeploymentBranchPolicy は、Environment のデプロイ元制限の値を返す。
// 戻り値の書き換えが値に及ばないように、個別パターンは複製を返す。
func (v Value) DeploymentBranchPolicy() DeploymentBranchPolicy {
	v.requireKind(kindDeploymentBranchPolicy, "a deployment branch policy")
	policy := v.branchPolicy
	policy.Patterns = slices.Clone(policy.Patterns)
	return policy
}

// ReviewerSet は、Environment の担当者の集合の値を返す。
func (v Value) ReviewerSet() ReviewerSet {
	v.requireKind(kindReviewerSet, "a reviewer set")
	return v.reviewerSet
}

// DependabotSecurityUpdates は、Dependabot security updates の値を返す。
func (v Value) DependabotSecurityUpdates() DependabotSecurityUpdatesState {
	v.requireKind(kindDependabotSecurityUpdates, "dependabot security updates")
	return v.securityUpdates
}

// CodeScanningDefaultSetupState は、CodeQL Default setup の状態の値を返す。
func (v Value) CodeScanningDefaultSetupState() CodeScanningDefaultSetupState {
	v.requireKind(kindCodeScanningDefaultSetupState, "a code scanning default setup state")
	return v.defaultSetupState
}

// CodeScanningLanguages は、CodeQL Default setup が解析する言語の値を、保った並びのまま返す。
// 戻り値の書き換えが値に及ばないように、複製を返す。
func (v Value) CodeScanningLanguages() []string {
	v.requireKind(kindCodeScanningLanguages, "code scanning languages")
	return slices.Clone(v.languages)
}

// CodeScanningQuerySuite は、CodeQL Default setup の Query suite の値を返す。
func (v Value) CodeScanningQuerySuite() CodeScanningQuerySuite {
	v.requireKind(kindCodeScanningQuerySuite, "a code scanning query suite")
	return v.querySuite
}

// CodeScanningThreatModel は、CodeQL Default setup の Threat model の値を返す。
func (v Value) CodeScanningThreatModel() CodeScanningThreatModel {
	v.requireKind(kindCodeScanningThreatModel, "a code scanning threat model")
	return v.threatModel
}

// VariableValue は、存在する Variable の値を返す。存在しない Variable では止まる。空文字列を返すと、空の値を送る更新要求に化けるため。
func (v Value) VariableValue() string {
	v.requireKind(kindVariable, "an existing variable")
	return v.variable
}

// FreeForm は、値が自由な文字列の設定の値を返す。
func (v Value) FreeForm() string {
	v.requireKind(kindFreeForm, "a free-form value")
	return v.freeForm
}

// DefaultBranch は、デフォルトブランチの名前を返す。
func (v Value) DefaultBranch() string {
	v.requireKind(kindDefaultBranch, "a default branch")
	return v.defaultBranch
}

// Topics は、Topics の名前を、保った並びのまま返す。戻り値の書き換えが値に及ばないように、複製を返す。
func (v Value) Topics() []string {
	v.requireKind(kindTopics, "topics")
	return slices.Clone(v.topics)
}

// Ruleset は、存在する Ruleset の値を返す。
// 戻り値の書き換えが値に及ばないように、複製を返す。
func (v Value) Ruleset() Ruleset {
	v.requireKind(kindRuleset, "an existing ruleset")
	return v.ruleset.clone()
}

// requireKind は、種別ごとの値を返すメソッドが、その種別 kind の値で呼ばれたことを確かめる。description は止まるときのメッセージに使う。
func (v Value) requireKind(kind valueKind, description string) {
	if v.kind != kind {
		invariant.Violated[struct{}]("setting: value is not %s", description)
	}
}
