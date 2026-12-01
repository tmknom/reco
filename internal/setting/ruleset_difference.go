package setting

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// RulesetDifference は、二つの Ruleset の値のあいだの値の差。変わる項目と、外れる要素・加わる要素からなる。
// パターン、Bypass、ルールは集合として比べるため、順序と重複の違いは差にならない。
type RulesetDifference struct {
	TargetChanged      bool
	EnforcementChanged bool
	// RefNameChanged は、ref_name の有無が変わること。ないほうの include と exclude は空集合として要素の差をとる。
	RefNameChanged bool
	// Removed は元の値の並びで、Added は相手の値の並びで、それぞれ重複を除いて持つ。
	IncludeRemoved      []string
	IncludeAdded        []string
	ExcludeRemoved      []string
	ExcludeAdded        []string
	BypassActorsRemoved []BypassActor
	BypassActorsAdded   []BypassActor
	RulesRemoved        []RulesetRule
	RulesAdded          []RulesetRule
}

// Empty は、値の差がないこと、つまり二つの値が同じ値であることを返す。
func (d RulesetDifference) Empty() bool {
	return !d.TargetChanged && !d.EnforcementChanged && !d.RefNameChanged &&
		len(d.IncludeRemoved) == 0 && len(d.IncludeAdded) == 0 &&
		len(d.ExcludeRemoved) == 0 && len(d.ExcludeAdded) == 0 &&
		len(d.BypassActorsRemoved) == 0 && len(d.BypassActorsAdded) == 0 &&
		len(d.RulesRemoved) == 0 && len(d.RulesAdded) == 0
}

// DifferenceTo は、r を other に変えるときの値の差を返す。
// 等価判定 (equal) も同じ差から導き、同じ値と判定した二つの値の表示に差の行が出る食い違いを起こさない。
func (r Ruleset) DifferenceTo(other Ruleset) RulesetDifference {
	from, to := r.Conditions.refNameOrEmpty(), other.Conditions.refNameOrEmpty()
	return RulesetDifference{
		TargetChanged:       r.Target != other.Target,
		EnforcementChanged:  r.Enforcement != other.Enforcement,
		RefNameChanged:      (r.Conditions.RefName == nil) != (other.Conditions.RefName == nil),
		IncludeRemoved:      elementsNotIn(from.Include, to.Include, identity),
		IncludeAdded:        elementsNotIn(to.Include, from.Include, identity),
		ExcludeRemoved:      elementsNotIn(from.Exclude, to.Exclude, identity),
		ExcludeAdded:        elementsNotIn(to.Exclude, from.Exclude, identity),
		BypassActorsRemoved: elementsNotIn(r.BypassActors, other.BypassActors, identity),
		BypassActorsAdded:   elementsNotIn(other.BypassActors, r.BypassActors, identity),
		RulesRemoved:        elementsNotIn(r.Rules, other.Rules, RulesetRule.comparisonKey),
		RulesAdded:          elementsNotIn(other.Rules, r.Rules, RulesetRule.comparisonKey),
	}
}

// equal は、r と other が同じ値かを返す。
func (r Ruleset) equal(other Ruleset) bool {
	return r.DifferenceTo(other).Empty()
}

// refNameOrEmpty は、ref_name のない条件を、include と exclude がどちらも空の条件として返す。要素の差をとるためだけの読み替えで、条件そのものは変えない。
func (c RulesetConditions) refNameOrEmpty() RefNameCondition {
	if c.RefName == nil {
		return RefNameCondition{}
	}
	return *c.RefName
}

// PullRequestDifference は、二つの pull_request のパラメータのあいだの差。
type PullRequestDifference struct {
	RequiredApprovingReviewCountChanged   bool
	DismissStaleReviewsOnPushChanged      bool
	RequireCodeOwnerReviewChanged         bool
	RequireLastPushApprovalChanged        bool
	RequiredReviewThreadResolutionChanged bool
	// AllowedMergeMethodsChanged は、方式を集合として比べた差である。
	AllowedMergeMethodsChanged                        bool
	RequireExtraApprovalForUnattributedChangesChanged bool
}

// Empty は、パラメータの差がないことを返す。
func (d PullRequestDifference) Empty() bool {
	return d == PullRequestDifference{}
}

// DifferenceTo は、p を other に変えるときのパラメータの差を返す。
// 差が空であることは、二つのルールを同じ値とする判定 (comparisonKey の一致) と同じでなければならない。
func (p PullRequestParameters) DifferenceTo(other PullRequestParameters) PullRequestDifference {
	return PullRequestDifference{
		RequiredApprovingReviewCountChanged:               p.RequiredApprovingReviewCount != other.RequiredApprovingReviewCount,
		DismissStaleReviewsOnPushChanged:                  p.DismissStaleReviewsOnPush != other.DismissStaleReviewsOnPush,
		RequireCodeOwnerReviewChanged:                     p.RequireCodeOwnerReview != other.RequireCodeOwnerReview,
		RequireLastPushApprovalChanged:                    p.RequireLastPushApproval != other.RequireLastPushApproval,
		RequiredReviewThreadResolutionChanged:             p.RequiredReviewThreadResolution != other.RequiredReviewThreadResolution,
		AllowedMergeMethodsChanged:                        allowedMergeMethodSetText(p.AllowedMergeMethods) != allowedMergeMethodSetText(other.AllowedMergeMethods),
		RequireExtraApprovalForUnattributedChangesChanged: p.RequireExtraApprovalForUnattributedChanges != other.RequireExtraApprovalForUnattributedChanges,
	}
}

// RequiredStatusChecksDifference は、二つの required_status_checks のパラメータのあいだの差。
type RequiredStatusChecksDifference struct {
	// ChecksRemoved は元のパラメータの並びで、ChecksAdded は相手のパラメータの並びで、それぞれ重複を除いて持つ。
	ChecksRemoved               []StatusCheck
	ChecksAdded                 []StatusCheck
	StrictPolicyChanged         bool
	DoNotEnforceOnCreateChanged bool
}

// Empty は、パラメータの差がないことを返す。
func (d RequiredStatusChecksDifference) Empty() bool {
	return len(d.ChecksRemoved) == 0 && len(d.ChecksAdded) == 0 && !d.StrictPolicyChanged && !d.DoNotEnforceOnCreateChanged
}

// DifferenceTo は、p を other に変えるときのパラメータの差を返す。チェックは集合として比べる。
// 差が空であることは、二つのルールを同じ値とする判定 (comparisonKey の一致) と同じでなければならない。
func (p RequiredStatusChecksParameters) DifferenceTo(other RequiredStatusChecksParameters) RequiredStatusChecksDifference {
	return RequiredStatusChecksDifference{
		ChecksRemoved:               elementsNotIn(p.RequiredStatusChecks, other.RequiredStatusChecks, identity),
		ChecksAdded:                 elementsNotIn(other.RequiredStatusChecks, p.RequiredStatusChecks, identity),
		StrictPolicyChanged:         p.StrictRequiredStatusChecksPolicy != other.StrictRequiredStatusChecksPolicy,
		DoNotEnforceOnCreateChanged: p.DoNotEnforceOnCreate != other.DoNotEnforceOnCreate,
	}
}

// RequiredDeploymentsDifference は、二つの required_deployments のパラメータのあいだの差。
type RequiredDeploymentsDifference struct {
	// EnvironmentsRemoved は元のパラメータの並びで、EnvironmentsAdded は相手のパラメータの並びで、それぞれ重複を除いて持つ。
	EnvironmentsRemoved []string
	EnvironmentsAdded   []string
}

// Empty は、パラメータの差がないことを返す。
func (d RequiredDeploymentsDifference) Empty() bool {
	return len(d.EnvironmentsRemoved) == 0 && len(d.EnvironmentsAdded) == 0
}

// DifferenceTo は、p を other に変えるときのパラメータの差を返す。名前は大文字小文字を区別した集合として比べる。
// 差が空であることは、二つのルールを同じ値とする判定 (comparisonKey の一致) と同じでなければならない。
func (p RequiredDeploymentsParameters) DifferenceTo(other RequiredDeploymentsParameters) RequiredDeploymentsDifference {
	return RequiredDeploymentsDifference{
		EnvironmentsRemoved: elementsNotIn(p.RequiredDeploymentEnvironments, other.RequiredDeploymentEnvironments, identity),
		EnvironmentsAdded:   elementsNotIn(other.RequiredDeploymentEnvironments, p.RequiredDeploymentEnvironments, identity),
	}
}

// CodeScanningDifference は、二つの code_scanning のパラメータのあいだの差。
type CodeScanningDifference struct {
	// ToolsRemoved は元のパラメータの並びで、ToolsAdded は相手のパラメータの並びで、それぞれ重複を除いて持つ。
	ToolsRemoved []CodeScanningTool
	ToolsAdded   []CodeScanningTool
}

// Empty は、パラメータの差がないことを返す。
func (d CodeScanningDifference) Empty() bool {
	return len(d.ToolsRemoved) == 0 && len(d.ToolsAdded) == 0
}

// DifferenceTo は、p を other に変えるときのパラメータの差を返す。ツールは tool と2つのしきい値の組の集合として比べる。
// 差が空であることは、二つのルールを同じ値とする判定 (comparisonKey の一致) と同じでなければならない。
func (p CodeScanningParameters) DifferenceTo(other CodeScanningParameters) CodeScanningDifference {
	return CodeScanningDifference{
		ToolsRemoved: elementsNotIn(p.CodeScanningTools, other.CodeScanningTools, identity),
		ToolsAdded:   elementsNotIn(other.CodeScanningTools, p.CodeScanningTools, identity),
	}
}

// ruleComparisonKey は、二つのルールが同じ値かを決める項目を、比較演算子で比べられる形にしたもの。
// パラメータのスライスは比較演算子で比べられないため、順序と重複を除いた集合の表記にして持つ。
type ruleComparisonKey struct {
	ruleType                                   RulesetRuleType
	requiredApprovingReviewCount               int
	dismissStaleReviewsOnPush                  bool
	requireCodeOwnerReview                     bool
	requireLastPushApproval                    bool
	requiredReviewThreadResolution             bool
	allowedMergeMethods                        string
	requireExtraApprovalForUnattributedChanges bool
	statusChecks                               string
	strictPolicy                               bool
	doNotEnforceOnCreate                       bool
	deploymentEnvironments                     string
	codeScanningTools                          string
}

// comparisonKey は、r の比較用のキーを返す。
func (r RulesetRule) comparisonKey() ruleComparisonKey {
	return ruleComparisonKey{
		ruleType:                                   r.ruleType,
		requiredApprovingReviewCount:               r.pullRequest.RequiredApprovingReviewCount,
		dismissStaleReviewsOnPush:                  r.pullRequest.DismissStaleReviewsOnPush,
		requireCodeOwnerReview:                     r.pullRequest.RequireCodeOwnerReview,
		requireLastPushApproval:                    r.pullRequest.RequireLastPushApproval,
		requiredReviewThreadResolution:             r.pullRequest.RequiredReviewThreadResolution,
		allowedMergeMethods:                        allowedMergeMethodSetText(r.pullRequest.AllowedMergeMethods),
		requireExtraApprovalForUnattributedChanges: r.pullRequest.RequireExtraApprovalForUnattributedChanges,
		statusChecks:                               statusCheckSetText(r.statusChecks.RequiredStatusChecks),
		strictPolicy:                               r.statusChecks.StrictRequiredStatusChecksPolicy,
		doNotEnforceOnCreate:                       r.statusChecks.DoNotEnforceOnCreate,
		deploymentEnvironments:                     stringSetText(r.deployments.RequiredDeploymentEnvironments),
		codeScanningTools:                          codeScanningToolSetText(r.codeScanning.CodeScanningTools),
	}
}

// allowedMergeMethodSetText は、許すマージ方式の集合を、並べ替えて重複を除いた一つの文字列にする。
// 要素は定義された値だけで区切りを含まないため、引用符で囲まない。
func allowedMergeMethodSetText(methods []AllowedMergeMethod) string {
	sorted := slices.Clone(methods)
	slices.Sort(sorted)
	texts := make([]string, 0, len(sorted))
	for _, m := range slices.Compact(sorted) {
		texts = append(texts, string(m))
	}
	return strings.Join(texts, ",")
}

// statusCheckSetText は、チェックの集合を、並べ替えて重複を除いた一つの文字列にする。
// context は任意の文字を含み得るため、strconv.Quote で囲み、区切りと取り違えないようにする。
func statusCheckSetText(checks []StatusCheck) string {
	sorted := slices.Clone(checks)
	slices.SortFunc(sorted, func(a, b StatusCheck) int {
		return cmp.Or(strings.Compare(a.Context, b.Context), cmp.Compare(a.IntegrationID, b.IntegrationID))
	})
	var b strings.Builder
	for _, c := range slices.Compact(sorted) {
		b.WriteString(strconv.Quote(c.Context) + ":" + strconv.FormatInt(c.IntegrationID, 10) + ",")
	}
	return b.String()
}

// codeScanningToolSetText は、ツールの集合を、並べ替えて重複を除いた一つの文字列にする。
// tool は任意の文字を含み得るため、strconv.Quote で囲み、区切りと取り違えないようにする。しきい値は定義された値だけで、区切りを含まない。
func codeScanningToolSetText(tools []CodeScanningTool) string {
	sorted := slices.Clone(tools)
	slices.SortFunc(sorted, func(a, b CodeScanningTool) int {
		return cmp.Or(strings.Compare(a.Tool, b.Tool), strings.Compare(string(a.AlertsThreshold), string(b.AlertsThreshold)),
			strings.Compare(string(a.SecurityAlertsThreshold), string(b.SecurityAlertsThreshold)))
	})
	var b strings.Builder
	for _, t := range slices.Compact(sorted) {
		b.WriteString(strconv.Quote(t.Tool) + ":" + string(t.AlertsThreshold) + ":" + string(t.SecurityAlertsThreshold) + ",")
	}
	return b.String()
}

// stringSetText は、文字列の集合を、並べ替えて重複を除いた一つの文字列にする。
// 要素は任意の文字を含み得るため、strconv.Quote で囲み、区切りと取り違えないようにする。
func stringSetText(texts []string) string {
	sorted := slices.Clone(texts)
	slices.Sort(sorted)
	var b strings.Builder
	for _, t := range slices.Compact(sorted) {
		b.WriteString(strconv.Quote(t) + ",")
	}
	return b.String()
}
