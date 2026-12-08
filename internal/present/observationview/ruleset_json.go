package observationview

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// ruleset は、Ruleset の値の JSON 表現。名前は識別が持つため、値に含めない。
type ruleset struct {
	Target       string            `json:"target"`
	Enforcement  string            `json:"enforcement"`
	Conditions   rulesetConditions `json:"conditions"`
	BypassActors []bypassActor     `json:"bypass_actors"`
	Rules        []rulesetRule     `json:"rules"`
}

// rulesetConditions は、Ruleset の対象の条件の JSON 表現。ref_name を持たない条件は {} にし、空の include と exclude を持つ条件と区別する。
type rulesetConditions struct {
	RefName *refName `json:"ref_name,omitempty"`
}

// refName は、Ruleset が効く ref の条件の JSON 表現。
type refName struct {
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

// bypassActor は、Ruleset のルールを迂回できる主体の JSON 表現。
type bypassActor struct {
	ActorType string `json:"actor_type"`
	// ActorID は、DeployKey では持たない。DeployKey は ID を持たず、設定宣言でも書けないため。
	ActorID    *int64 `json:"actor_id,omitempty"`
	BypassMode string `json:"bypass_mode"`
}

// rulesetRule は、Ruleset のルールの JSON 表現。Parameters は、パラメータを持つルール型でだけ、その型のパラメータの JSON 表現を持つ。
type rulesetRule struct {
	Type       string `json:"type"`
	Parameters any    `json:"parameters,omitempty"`
}

// pullRequestParameters は、pull_request のルールのパラメータの JSON 表現。
type pullRequestParameters struct {
	RequiredApprovingReviewCount               int      `json:"required_approving_review_count"`
	DismissStaleReviewsOnPush                  bool     `json:"dismiss_stale_reviews_on_push"`
	RequireCodeOwnerReview                     bool     `json:"require_code_owner_review"`
	RequireLastPushApproval                    bool     `json:"require_last_push_approval"`
	RequiredReviewThreadResolution             bool     `json:"required_review_thread_resolution"`
	AllowedMergeMethods                        []string `json:"allowed_merge_methods"`
	RequireExtraApprovalForUnattributedChanges bool     `json:"require_extra_approval_for_unattributed_changes"`
}

// requiredStatusChecksParameters は、required_status_checks のルールのパラメータの JSON 表現。
type requiredStatusChecksParameters struct {
	RequiredStatusChecks             []statusCheck `json:"required_status_checks"`
	StrictRequiredStatusChecksPolicy bool          `json:"strict_required_status_checks_policy"`
	DoNotEnforceOnCreate             bool          `json:"do_not_enforce_on_create"`
}

// statusCheck は、必須のステータスチェックの JSON 表現。
type statusCheck struct {
	Context string `json:"context"`
	// IntegrationID は、発行元を限らないチェック (ドメインの値では 0) では持たない。設定宣言で省略する形と同じにするため。
	IntegrationID int64 `json:"integration_id,omitempty"`
}

// requiredDeploymentsParameters は、required_deployments のルールのパラメータの JSON 表現。
type requiredDeploymentsParameters struct {
	RequiredDeploymentEnvironments []string `json:"required_deployment_environments"`
}

// codeScanningParameters は、code_scanning のルールのパラメータの JSON 表現。
type codeScanningParameters struct {
	CodeScanningTools []codeScanningTool `json:"code_scanning_tools"`
}

// codeScanningTool は、code_scanning のルールが結果を求めるツールの JSON 表現。
type codeScanningTool struct {
	Tool                    string `json:"tool"`
	AlertsThreshold         string `json:"alerts_threshold"`
	SecurityAlertsThreshold string `json:"security_alerts_threshold"`
}

func encodeRuleset(r setting.Ruleset) ruleset {
	encoded := ruleset{
		Target:       string(r.Target),
		Enforcement:  string(r.Enforcement),
		BypassActors: make([]bypassActor, len(r.BypassActors)),
		Rules:        make([]rulesetRule, len(r.Rules)),
	}
	if r.Conditions.RefName != nil {
		encoded.Conditions.RefName = &refName{Include: nonNil(r.Conditions.RefName.Include), Exclude: nonNil(r.Conditions.RefName.Exclude)}
	}
	for i, actor := range r.BypassActors {
		encoded.BypassActors[i] = encodeBypassActor(actor)
	}
	for i, rule := range r.Rules {
		encoded.Rules[i] = encodeRule(rule)
	}
	return encoded
}

func encodeBypassActor(actor setting.BypassActor) bypassActor {
	encoded := bypassActor{ActorType: string(actor.ActorType), BypassMode: string(actor.BypassMode)}
	if actor.ActorType != setting.BypassActorDeployKey {
		encoded.ActorID = &actor.ActorID
	}
	return encoded
}

func encodeRule(rule setting.RulesetRule) rulesetRule {
	ruleType := string(rule.Type())
	switch rule.Type() {
	case setting.RulesetRulePullRequest:
		return rulesetRule{Type: ruleType, Parameters: encodePullRequestParameters(rule.PullRequest())}
	case setting.RulesetRuleRequiredStatusChecks:
		return rulesetRule{Type: ruleType, Parameters: encodeRequiredStatusChecksParameters(rule.RequiredStatusChecks())}
	case setting.RulesetRuleRequiredDeployments:
		parameters := requiredDeploymentsParameters{RequiredDeploymentEnvironments: nonNil(rule.RequiredDeployments().RequiredDeploymentEnvironments)}
		return rulesetRule{Type: ruleType, Parameters: parameters}
	case setting.RulesetRuleCodeScanning:
		return rulesetRule{Type: ruleType, Parameters: encodeCodeScanningParameters(rule.CodeScanning())}
	case setting.RulesetRuleDeletion, setting.RulesetRuleNonFastForward, setting.RulesetRuleRequiredSignatures, setting.RulesetRuleRequiredLinearHistory,
		setting.RulesetRuleCreation, setting.RulesetRuleUpdate:
		return rulesetRule{Type: ruleType}
	}
	return invariant.UnhandledCase[rulesetRule](rule.Type())
}

func encodePullRequestParameters(p setting.PullRequestParameters) pullRequestParameters {
	methods := make([]string, len(p.AllowedMergeMethods))
	for i, m := range p.AllowedMergeMethods {
		methods[i] = string(m)
	}
	return pullRequestParameters{
		RequiredApprovingReviewCount:               p.RequiredApprovingReviewCount,
		DismissStaleReviewsOnPush:                  p.DismissStaleReviewsOnPush,
		RequireCodeOwnerReview:                     p.RequireCodeOwnerReview,
		RequireLastPushApproval:                    p.RequireLastPushApproval,
		RequiredReviewThreadResolution:             p.RequiredReviewThreadResolution,
		AllowedMergeMethods:                        methods,
		RequireExtraApprovalForUnattributedChanges: p.RequireExtraApprovalForUnattributedChanges,
	}
}

func encodeRequiredStatusChecksParameters(p setting.RequiredStatusChecksParameters) requiredStatusChecksParameters {
	checks := make([]statusCheck, len(p.RequiredStatusChecks))
	for i, check := range p.RequiredStatusChecks {
		checks[i] = statusCheck{Context: check.Context, IntegrationID: check.IntegrationID}
	}
	return requiredStatusChecksParameters{
		RequiredStatusChecks:             checks,
		StrictRequiredStatusChecksPolicy: p.StrictRequiredStatusChecksPolicy,
		DoNotEnforceOnCreate:             p.DoNotEnforceOnCreate,
	}
}

func encodeCodeScanningParameters(p setting.CodeScanningParameters) codeScanningParameters {
	tools := make([]codeScanningTool, len(p.CodeScanningTools))
	for i, tool := range p.CodeScanningTools {
		tools[i] = codeScanningTool{Tool: tool.Tool, AlertsThreshold: string(tool.AlertsThreshold), SecurityAlertsThreshold: string(tool.SecurityAlertsThreshold)}
	}
	return codeScanningParameters{CodeScanningTools: tools}
}
