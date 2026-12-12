package setting

import (
	"slices"
	"strconv"

	"github.com/tmknom/reco/internal/invariant"
)

// Ruleset は、Ruleset の値。名前は同一性の基準で、値に含めない。
// 値は、Ruleset の値を変える更新が置き換える範囲の全体で、その全体を解釈できた Ruleset にだけ作る。
type Ruleset struct {
	Target      RulesetTarget
	Enforcement RulesetEnforcement
	Conditions  RulesetConditions
	// BypassActors と Rules は受け取った順のまま持つ。順は意味を持たないが、表示に使う。
	BypassActors []BypassActor
	Rules        []RulesetRule
}

// RequiredDeploymentEnvironments は、required_deployments のルールがデプロイを求める Environment の名前を、ルールの並びのまま返す。
// required_deployments のルールを持たない値では空を返す。名前のない required_deployments と同じく、存在を確かめる名前がないため。
func (r Ruleset) RequiredDeploymentEnvironments() []string {
	for _, rule := range r.Rules {
		if rule.ruleType == RulesetRuleRequiredDeployments {
			return slices.Clone(rule.deployments.RequiredDeploymentEnvironments)
		}
	}
	return nil
}

// clone は、スライスと ref_name の条件を共有しない写しを返す。Value が持つ値を、作った側と読んだ側の書き換えから切り離すため。
func (r Ruleset) clone() Ruleset {
	if r.Conditions.RefName != nil {
		refName := RefNameCondition{Include: slices.Clone(r.Conditions.RefName.Include), Exclude: slices.Clone(r.Conditions.RefName.Exclude)}
		r.Conditions.RefName = &refName
	}
	r.BypassActors = slices.Clone(r.BypassActors)
	r.Rules = slices.Clone(r.Rules)
	return r
}

// RulesetTarget は、Ruleset が効く対象の種類。値は GitHub REST API の文字列で、表示にもそのまま使う。
// reco が解釈するのは branch と tag で、push などほかの種類は値にしない。
type RulesetTarget string

const (
	RulesetTargetBranch RulesetTarget = "branch"
	RulesetTargetTag    RulesetTarget = "tag"
)

// RulesetTargets は、Ruleset が効く対象の種類が取り得る値のすべてを、定数の宣言の並びで返す。
func RulesetTargets() []RulesetTarget {
	return []RulesetTarget{RulesetTargetBranch, RulesetTargetTag}
}

// ParseRulesetTarget は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseRulesetTarget(s string) (RulesetTarget, bool) {
	return parseEnumeration(s, RulesetTargets())
}

// RulesetEnforcement は、Ruleset の強制の状態。値は GitHub REST API の文字列で、表示にもそのまま使う。
type RulesetEnforcement string

const (
	RulesetEnforcementActive   RulesetEnforcement = "active"
	RulesetEnforcementDisabled RulesetEnforcement = "disabled"
	// RulesetEnforcementEvaluate は宣言では書けないが、観測した値として意味が定まるため値にする。
	RulesetEnforcementEvaluate RulesetEnforcement = "evaluate"
)

// RulesetEnforcements は、Ruleset の強制の状態が取り得る値のすべてを、定数の宣言の並びで返す。
func RulesetEnforcements() []RulesetEnforcement {
	return []RulesetEnforcement{RulesetEnforcementActive, RulesetEnforcementDisabled, RulesetEnforcementEvaluate}
}

// ParseRulesetEnforcement は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseRulesetEnforcement(s string) (RulesetEnforcement, bool) {
	return parseEnumeration(s, RulesetEnforcements())
}

// RulesetConditions は、Ruleset の対象の条件。
type RulesetConditions struct {
	// RefName は、ref_name を持たない条件（conditions: {}）では nil になる。空の include と exclude を持つ条件とは別の値である。
	RefName *RefNameCondition
}

// RefNameCondition は、Ruleset が効く ref を、含めるパターンと除くパターンで表す。
// パターンは受け取った順のまま、重複も残して持つ。
type RefNameCondition struct {
	Include []string
	Exclude []string
}

// BypassActor は、Ruleset のルールを迂回できる主体。
type BypassActor struct {
	ActorType BypassActorType
	// ActorID は、DeployKey では ID を持たないため 0 になる。
	ActorID    int64
	BypassMode BypassMode
}

// SameActor は、a と other が同じ主体か (actor_type と actor_id が同じか) を返す。方式は比べない。
func (a BypassActor) SameActor(other BypassActor) bool {
	return a.ActorType == other.ActorType && a.ActorID == other.ActorID
}

// ActorString は、主体を「種類 ID」の表記で返す。DeployKey は ID を持たないため、0 を ID として示さず種類だけを返す。
func (a BypassActor) ActorString() string {
	if a.ActorType == BypassActorDeployKey {
		return string(a.ActorType)
	}
	return string(a.ActorType) + " " + strconv.FormatInt(a.ActorID, 10)
}

// BypassActorType は、Bypass の主体の種類。値は GitHub REST API の文字列で、表示にもそのまま使う。
type BypassActorType string

const (
	BypassActorRepositoryRole BypassActorType = "RepositoryRole"
	BypassActorUser           BypassActorType = "User"
	BypassActorIntegration    BypassActorType = "Integration"
	BypassActorDeployKey      BypassActorType = "DeployKey"
)

// BypassActorTypes は、Bypass の主体の種類が取り得る値のすべてを、定数の宣言の並びで返す。
func BypassActorTypes() []BypassActorType {
	return []BypassActorType{BypassActorRepositoryRole, BypassActorUser, BypassActorIntegration, BypassActorDeployKey}
}

// ParseBypassActorType は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseBypassActorType(s string) (BypassActorType, bool) {
	return parseEnumeration(s, BypassActorTypes())
}

// BypassMode は、Bypass の方式。値は GitHub REST API の文字列で、表示にもそのまま使う。
type BypassMode string

const (
	BypassModeAlways      BypassMode = "always"
	BypassModePullRequest BypassMode = "pull_request"
	BypassModeExempt      BypassMode = "exempt"
)

// BypassModes は、Bypass の方式が取り得る値のすべてを、定数の宣言の並びで返す。
func BypassModes() []BypassMode {
	return []BypassMode{BypassModeAlways, BypassModePullRequest, BypassModeExempt}
}

// ParseBypassMode は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseBypassMode(s string) (BypassMode, bool) {
	return parseEnumeration(s, BypassModes())
}

// RulesetRule は、Ruleset のルール。型に合わないパラメータを持たないよう、フィールドを公開せずコンストラクタでだけ作る。
// パラメータのスライスは、コンストラクタとアクセサが複製し、作った後に誰も書き換えられない。そのため、ルールの並びの浅い写しで Ruleset を複製できる。
type RulesetRule struct {
	ruleType     RulesetRuleType
	pullRequest  PullRequestParameters
	statusChecks RequiredStatusChecksParameters
	deployments  RequiredDeploymentsParameters
	codeScanning CodeScanningParameters
}

// RulesetRuleType は、reco が解釈するルール型。値は GitHub REST API の文字列で、表示にもそのまま使う。
type RulesetRuleType string

const (
	RulesetRulePullRequest           RulesetRuleType = "pull_request"
	RulesetRuleDeletion              RulesetRuleType = "deletion"
	RulesetRuleRequiredStatusChecks  RulesetRuleType = "required_status_checks"
	RulesetRuleNonFastForward        RulesetRuleType = "non_fast_forward"
	RulesetRuleRequiredSignatures    RulesetRuleType = "required_signatures"
	RulesetRuleRequiredLinearHistory RulesetRuleType = "required_linear_history"
	RulesetRuleCreation              RulesetRuleType = "creation"
	RulesetRuleUpdate                RulesetRuleType = "update"
	RulesetRuleRequiredDeployments   RulesetRuleType = "required_deployments"
	RulesetRuleCodeScanning          RulesetRuleType = "code_scanning"
)

// RulesetRuleTypes は、reco が解釈するルール型のすべてを、定数の宣言の並びで返す。
func RulesetRuleTypes() []RulesetRuleType {
	return []RulesetRuleType{
		RulesetRulePullRequest, RulesetRuleDeletion, RulesetRuleRequiredStatusChecks, RulesetRuleNonFastForward,
		RulesetRuleRequiredSignatures, RulesetRuleRequiredLinearHistory, RulesetRuleCreation, RulesetRuleUpdate, RulesetRuleRequiredDeployments,
		RulesetRuleCodeScanning,
	}
}

// ParseRulesetRuleType は s が reco の解釈するルール型に完全一致するときだけ、その型と真を返す。
func ParseRulesetRuleType(s string) (RulesetRuleType, bool) {
	return parseEnumeration(s, RulesetRuleTypes())
}

// HasParameters は、ルール型が parameters を持つかを返す。
func (t RulesetRuleType) HasParameters() bool {
	switch t {
	case RulesetRulePullRequest, RulesetRuleRequiredStatusChecks, RulesetRuleRequiredDeployments, RulesetRuleCodeScanning:
		return true
	case RulesetRuleDeletion, RulesetRuleNonFastForward, RulesetRuleRequiredSignatures, RulesetRuleRequiredLinearHistory,
		RulesetRuleCreation, RulesetRuleUpdate:
		return false
	}
	return invariant.UnhandledCase[bool](t)
}

// PullRequestParameters は、pull_request のルールのパラメータのうち、値に含めるもの。
// 宣言できない required_reviewers は、既定値のときだけ解釈できたとし、値に含めない。
type PullRequestParameters struct {
	RequiredApprovingReviewCount   int
	DismissStaleReviewsOnPush      bool
	RequireCodeOwnerReview         bool
	RequireLastPushApproval        bool
	RequiredReviewThreadResolution bool
	// AllowedMergeMethods は1件以上で、受け取った順のまま重複も残す。
	AllowedMergeMethods                        []AllowedMergeMethod
	RequireExtraApprovalForUnattributedChanges bool
}

// clone は、スライスを共有しない写しを返す。
func (p PullRequestParameters) clone() PullRequestParameters {
	p.AllowedMergeMethods = slices.Clone(p.AllowedMergeMethods)
	return p
}

// AllowedMergeMethod は、pull_request のルールが許すマージ方式。値は GitHub REST API の文字列で、表示にもそのまま使う。
// General のマージ方式の設定（真偽値の管理の単位）とは別の概念である。
type AllowedMergeMethod string

const (
	AllowedMergeMethodMerge  AllowedMergeMethod = "merge"
	AllowedMergeMethodSquash AllowedMergeMethod = "squash"
	AllowedMergeMethodRebase AllowedMergeMethod = "rebase"
)

// AllowedMergeMethods は、pull_request のルールが許すマージ方式が取り得る値のすべてを、定数の宣言の並びで返す。
func AllowedMergeMethods() []AllowedMergeMethod {
	return []AllowedMergeMethod{AllowedMergeMethodMerge, AllowedMergeMethodSquash, AllowedMergeMethodRebase}
}

// ParseAllowedMergeMethod は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseAllowedMergeMethod(s string) (AllowedMergeMethod, bool) {
	return parseEnumeration(s, AllowedMergeMethods())
}

// PullRequestRule は、パラメータ parameters を持つ pull_request のルールを作る。
// 方式を持たない AllowedMergeMethods と定義にない方式は、宣言も観測も作らないため、受け付けずに止まる。
// 定義にない方式を通すと、引用符で囲まずに示す表示が変更計画の行を偽装し得る。
func PullRequestRule(parameters PullRequestParameters) RulesetRule {
	if len(parameters.AllowedMergeMethods) == 0 {
		return invariant.Violated[RulesetRule]("setting: pull_request rule with empty allowed_merge_methods")
	}
	for _, m := range parameters.AllowedMergeMethods {
		if _, ok := ParseAllowedMergeMethod(string(m)); !ok {
			return invariant.Violated[RulesetRule]("setting: pull_request rule with undefined merge method %q", m)
		}
	}
	return RulesetRule{ruleType: RulesetRulePullRequest, pullRequest: parameters.clone()}
}

// RequiredStatusChecksParameters は、required_status_checks のルールのパラメータ。
type RequiredStatusChecksParameters struct {
	// RequiredStatusChecks は受け取った順のまま、重複も残して持つ。順は意味を持たないが、表示に使う。
	RequiredStatusChecks             []StatusCheck
	StrictRequiredStatusChecksPolicy bool
	DoNotEnforceOnCreate             bool
}

// clone は、スライスを共有しない写しを返す。
func (p RequiredStatusChecksParameters) clone() RequiredStatusChecksParameters {
	p.RequiredStatusChecks = slices.Clone(p.RequiredStatusChecks)
	return p
}

// StatusCheck は、必須のステータスチェック。
type StatusCheck struct {
	Context string
	// IntegrationID は、発行元を限らないチェックでは 0 になる。GitHub は 0 を ID として受け付けないため、ID と取り違えない。
	IntegrationID int64
}

// RequiredDeploymentsParameters は、required_deployments のルールのパラメータ。
type RequiredDeploymentsParameters struct {
	// RequiredDeploymentEnvironments は、デプロイを求める Environment の名前を、受け取った順のまま重複も残して持つ。順は意味を持たないが、表示と更新の本文に使う。
	// GitHub は Environment の名前と違い綴りの完全一致で比べるため、大文字小文字を区別した文字列で持つ。
	RequiredDeploymentEnvironments []string
}

// clone は、スライスを共有しない写しを返す。
func (p RequiredDeploymentsParameters) clone() RequiredDeploymentsParameters {
	p.RequiredDeploymentEnvironments = slices.Clone(p.RequiredDeploymentEnvironments)
	return p
}

// CodeScanningParameters は、code_scanning のルールのパラメータ。
type CodeScanningParameters struct {
	// CodeScanningTools は、結果を求めるツールを、受け取った順のまま重複も残して持つ。順は意味を持たないが、表示と更新の本文に使う。
	CodeScanningTools []CodeScanningTool
}

// clone は、スライスを共有しない写しを返す。
func (p CodeScanningParameters) clone() CodeScanningParameters {
	p.CodeScanningTools = slices.Clone(p.CodeScanningTools)
	return p
}

// CodeScanningTool は、code_scanning のルールが結果を求めるツールと、ref の更新を止める結果の重大度。
type CodeScanningTool struct {
	// Tool は、GitHub が送ったとおりに保存し、大文字小文字だけが違う名前も別のツールとして保存するため、正規化せずに持つ。
	Tool                    string
	AlertsThreshold         AlertsThreshold
	SecurityAlertsThreshold SecurityAlertsThreshold
}

// AlertsThreshold は、アラートを出す結果のうち ref の更新を止める重大度。値は GitHub REST API の文字列で、表示にもそのまま使う。
type AlertsThreshold string

const (
	AlertsThresholdNone              AlertsThreshold = "none"
	AlertsThresholdErrors            AlertsThreshold = "errors"
	AlertsThresholdErrorsAndWarnings AlertsThreshold = "errors_and_warnings"
	AlertsThresholdAll               AlertsThreshold = "all"
)

// AlertsThresholds は、アラートを出す結果のうち ref の更新を止める重大度が取り得る値のすべてを、定数の宣言の並びで返す。
func AlertsThresholds() []AlertsThreshold {
	return []AlertsThreshold{AlertsThresholdNone, AlertsThresholdErrors, AlertsThresholdErrorsAndWarnings, AlertsThresholdAll}
}

// ParseAlertsThreshold は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseAlertsThreshold(s string) (AlertsThreshold, bool) {
	return parseEnumeration(s, AlertsThresholds())
}

// SecurityAlertsThreshold は、セキュリティアラートを出す結果のうち ref の更新を止める重大度。値は GitHub REST API の文字列で、表示にもそのまま使う。
type SecurityAlertsThreshold string

const (
	SecurityAlertsThresholdNone           SecurityAlertsThreshold = "none"
	SecurityAlertsThresholdCritical       SecurityAlertsThreshold = "critical"
	SecurityAlertsThresholdHighOrHigher   SecurityAlertsThreshold = "high_or_higher"
	SecurityAlertsThresholdMediumOrHigher SecurityAlertsThreshold = "medium_or_higher"
	SecurityAlertsThresholdAll            SecurityAlertsThreshold = "all"
)

// SecurityAlertsThresholds は、セキュリティアラートを出す結果のうち ref の更新を止める重大度が取り得る値のすべてを、定数の宣言の並びで返す。
func SecurityAlertsThresholds() []SecurityAlertsThreshold {
	return []SecurityAlertsThreshold{
		SecurityAlertsThresholdNone, SecurityAlertsThresholdCritical, SecurityAlertsThresholdHighOrHigher, SecurityAlertsThresholdMediumOrHigher,
		SecurityAlertsThresholdAll,
	}
}

// ParseSecurityAlertsThreshold は s が定義された値に完全一致するときだけ、その値と真を返す。
func ParseSecurityAlertsThreshold(s string) (SecurityAlertsThreshold, bool) {
	return parseEnumeration(s, SecurityAlertsThresholds())
}

// DeletionRule は、パラメータを持たない deletion のルールを作る。
func DeletionRule() RulesetRule {
	return RulesetRule{ruleType: RulesetRuleDeletion}
}

// RequiredStatusChecksRule は、パラメータ parameters を持つ required_status_checks のルールを作る。
func RequiredStatusChecksRule(parameters RequiredStatusChecksParameters) RulesetRule {
	return RulesetRule{ruleType: RulesetRuleRequiredStatusChecks, statusChecks: parameters.clone()}
}

// NonFastForwardRule は、パラメータを持たない non_fast_forward のルールを作る。
func NonFastForwardRule() RulesetRule {
	return RulesetRule{ruleType: RulesetRuleNonFastForward}
}

// RequiredSignaturesRule は、パラメータを持たない required_signatures のルールを作る。
func RequiredSignaturesRule() RulesetRule {
	return RulesetRule{ruleType: RulesetRuleRequiredSignatures}
}

// RequiredLinearHistoryRule は、パラメータを持たない required_linear_history のルールを作る。
func RequiredLinearHistoryRule() RulesetRule {
	return RulesetRule{ruleType: RulesetRuleRequiredLinearHistory}
}

// CreationRule は、パラメータを持たない creation のルールを作る。
func CreationRule() RulesetRule {
	return RulesetRule{ruleType: RulesetRuleCreation}
}

// UpdateRule は、パラメータを持たない update のルールを作る。
func UpdateRule() RulesetRule {
	return RulesetRule{ruleType: RulesetRuleUpdate}
}

// RequiredDeploymentsRule は、パラメータ parameters を持つ required_deployments のルールを作る。
func RequiredDeploymentsRule(parameters RequiredDeploymentsParameters) RulesetRule {
	return RulesetRule{ruleType: RulesetRuleRequiredDeployments, deployments: parameters.clone()}
}

// CodeScanningRule は、パラメータ parameters を持つ code_scanning のルールを作る。
// 定義にないしきい値は、宣言も観測も作らないため、受け付けずに止まる。通すと、引用符で囲まずに示す表示が変更計画の行を偽装し得る。
func CodeScanningRule(parameters CodeScanningParameters) RulesetRule {
	for _, tool := range parameters.CodeScanningTools {
		if _, ok := ParseAlertsThreshold(string(tool.AlertsThreshold)); !ok {
			return invariant.Violated[RulesetRule]("setting: code_scanning rule with undefined alerts_threshold %q", tool.AlertsThreshold)
		}
		if _, ok := ParseSecurityAlertsThreshold(string(tool.SecurityAlertsThreshold)); !ok {
			return invariant.Violated[RulesetRule]("setting: code_scanning rule with undefined security_alerts_threshold %q", tool.SecurityAlertsThreshold)
		}
	}
	return RulesetRule{ruleType: RulesetRuleCodeScanning, codeScanning: parameters.clone()}
}

// Type はルール型を返す。
func (r RulesetRule) Type() RulesetRuleType {
	return r.ruleType
}

// PullRequest は pull_request のルールのパラメータの写しを返す。ほかの型のルールでは、ゼロ値をパラメータとして読ませないよう止まる。
func (r RulesetRule) PullRequest() PullRequestParameters {
	if r.ruleType != RulesetRulePullRequest {
		return invariant.Violated[PullRequestParameters]("setting: rule %q has no pull_request parameters", r.ruleType)
	}
	return r.pullRequest.clone()
}

// RequiredStatusChecks は required_status_checks のルールのパラメータの写しを返す。ほかの型のルールでは、ゼロ値をパラメータとして読ませないよう止まる。
func (r RulesetRule) RequiredStatusChecks() RequiredStatusChecksParameters {
	if r.ruleType != RulesetRuleRequiredStatusChecks {
		return invariant.Violated[RequiredStatusChecksParameters]("setting: rule %q has no required_status_checks parameters", r.ruleType)
	}
	return r.statusChecks.clone()
}

// RequiredDeployments は required_deployments のルールのパラメータの写しを返す。ほかの型のルールでは、ゼロ値をパラメータとして読ませないよう止まる。
func (r RulesetRule) RequiredDeployments() RequiredDeploymentsParameters {
	if r.ruleType != RulesetRuleRequiredDeployments {
		return invariant.Violated[RequiredDeploymentsParameters]("setting: rule %q has no required_deployments parameters", r.ruleType)
	}
	return r.deployments.clone()
}

// CodeScanning は code_scanning のルールのパラメータの写しを返す。ほかの型のルールでは、ゼロ値をパラメータとして読ませないよう止まる。
func (r RulesetRule) CodeScanning() CodeScanningParameters {
	if r.ruleType != RulesetRuleCodeScanning {
		return invariant.Violated[CodeScanningParameters]("setting: rule %q has no code_scanning parameters", r.ruleType)
	}
	return r.codeScanning.clone()
}
