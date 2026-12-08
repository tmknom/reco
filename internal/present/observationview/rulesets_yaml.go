package observationview

import (
	"fmt"
	"strings"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// writeRulesets は rulesets を書く。
// 非公開以外の理由は Rulesets の一覧に当たらず、非公開の文言で黙って示さないよう止まる。
func writeRulesets(b *strings.Builder, observed observation.Result) {
	r := observed.Rulesets()
	rulesets, ok := r.Existing.Value()
	if !ok {
		if reason := r.Existing.UnavailableReason(); reason != observation.RepositoryVisibility(repository.VisibilityPrivate) {
			invariant.Violated[struct{}]("observationview: undefined unavailable reason %v for %s", reason, setting.RulesetResource)
		}
		b.WriteString(commentedKeyLine("    ", setting.RulesetResource, privateRepositoryText))
		return
	}
	if len(rulesets) == 0 {
		b.WriteString(commentedKeyLine("    ", setting.RulesetResource, "none"))
		return
	}
	b.WriteString(mappingLine("    ", setting.RulesetResource.DeclaredKeyName()))
	for _, ruleset := range rulesets {
		fmt.Fprintf(b, "      - name: %s\n", quote(ruleset.Name))
		if value, ok := ruleset.Value(); ok {
			writeRulesetValue(b, value)
			continue
		}
		writeUninterpretedParts(b, ruleset.UninterpretedParts())
	}
}

// writeRulesetValue は、解釈できた Ruleset の name 以外のキーを書く。
func writeRulesetValue(b *strings.Builder, v setting.Ruleset) {
	fmt.Fprintf(b, "        target: %s\n        enforcement: %s\n", v.Target, v.Enforcement)
	if ref := v.Conditions.RefName; ref != nil {
		b.WriteString("        conditions:\n          ref_name:\n")
		writeRefNamePatterns(b, "include", ref.Include)
		writeRefNamePatterns(b, "exclude", ref.Exclude)
	} else {
		b.WriteString("        conditions: {}\n")
	}
	if len(v.BypassActors) == 0 {
		b.WriteString("        bypass_actors: []\n")
	} else {
		b.WriteString("        bypass_actors:\n")
		for _, actor := range v.BypassActors {
			fmt.Fprintf(b, "          - actor_type: %s\n", actor.ActorType)
			// DeployKey は ID を持たず、0 を ID として示さない
			if actor.ActorType != setting.BypassActorDeployKey {
				fmt.Fprintf(b, "            actor_id: %d\n", actor.ActorID)
			}
			fmt.Fprintf(b, "            bypass_mode: %s\n", actor.BypassMode)
		}
	}
	if len(v.Rules) == 0 {
		b.WriteString("        rules: []\n")
		return
	}
	b.WriteString("        rules:\n")
	for _, rule := range v.Rules {
		writeRulesetRule(b, rule)
	}
}

// writeRulesetRule はルールを一つ書く。
func writeRulesetRule(b *strings.Builder, rule setting.RulesetRule) {
	switch rule.Type() {
	case setting.RulesetRulePullRequest:
		writePullRequestRule(b, rule.PullRequest())
		return
	case setting.RulesetRuleDeletion, setting.RulesetRuleNonFastForward, setting.RulesetRuleRequiredSignatures, setting.RulesetRuleRequiredLinearHistory,
		setting.RulesetRuleCreation, setting.RulesetRuleUpdate:
		fmt.Fprintf(b, "          - type: %s\n", rule.Type())
		return
	case setting.RulesetRuleRequiredStatusChecks:
		writeRequiredStatusChecksRule(b, rule.RequiredStatusChecks())
		return
	case setting.RulesetRuleRequiredDeployments:
		writeRequiredDeploymentsRule(b, rule.RequiredDeployments())
		return
	case setting.RulesetRuleCodeScanning:
		writeCodeScanningRule(b, rule.CodeScanning())
		return
	}
	invariant.UnhandledCase[struct{}](rule.Type())
}

// writePullRequestRule は pull_request のルールを書く。許すマージ方式は返った順に重複も残して書く。
func writePullRequestRule(b *strings.Builder, p setting.PullRequestParameters) {
	fmt.Fprintf(b, "          - type: pull_request\n            parameters:\n              required_approving_review_count: %d\n              dismiss_stale_reviews_on_push: %t\n"+
		"              require_code_owner_review: %t\n              require_last_push_approval: %t\n              required_review_thread_resolution: %t\n",
		p.RequiredApprovingReviewCount, p.DismissStaleReviewsOnPush, p.RequireCodeOwnerReview, p.RequireLastPushApproval, p.RequiredReviewThreadResolution)
	b.WriteString("              allowed_merge_methods:\n")
	for _, m := range p.AllowedMergeMethods {
		fmt.Fprintf(b, "                - %s\n", m)
	}
	fmt.Fprintf(b, "              require_extra_approval_for_unattributed_changes: %t\n", p.RequireExtraApprovalForUnattributedChanges)
}

// writeRequiredStatusChecksRule は required_status_checks のルールを書く。チェックは返った順に重複も残して書き、context は名前と同じく引用符で囲む。
func writeRequiredStatusChecksRule(b *strings.Builder, p setting.RequiredStatusChecksParameters) {
	b.WriteString("          - type: required_status_checks\n            parameters:\n")
	if len(p.RequiredStatusChecks) == 0 {
		b.WriteString("              required_status_checks: []\n")
	} else {
		b.WriteString("              required_status_checks:\n")
		for _, check := range p.RequiredStatusChecks {
			fmt.Fprintf(b, "                - context: %s\n", quote(check.Context))
			// 発行元を限らないチェックは integration_id を持たず、0 を ID として示さない
			if check.IntegrationID != 0 {
				fmt.Fprintf(b, "                  integration_id: %d\n", check.IntegrationID)
			}
		}
	}
	fmt.Fprintf(b, "              strict_required_status_checks_policy: %t\n              do_not_enforce_on_create: %t\n",
		p.StrictRequiredStatusChecksPolicy, p.DoNotEnforceOnCreate)
}

// writeRequiredDeploymentsRule は required_deployments のルールを書く。名前は返った順に重複も残して書き、Ruleset の名前と同じく引用符で囲む。
// 観測の名前は宣言が受け付けない文字も含み得るため、引用符で囲んで行を偽装させない。
func writeRequiredDeploymentsRule(b *strings.Builder, p setting.RequiredDeploymentsParameters) {
	b.WriteString("          - type: required_deployments\n            parameters:\n")
	if len(p.RequiredDeploymentEnvironments) == 0 {
		b.WriteString("              required_deployment_environments: []\n")
		return
	}
	b.WriteString("              required_deployment_environments:\n")
	for _, name := range p.RequiredDeploymentEnvironments {
		fmt.Fprintf(b, "                - %s\n", quote(name))
	}
}

// writeCodeScanningRule は code_scanning のルールを書く。ツールは返った順に重複も残して書き、tool は名前と同じく引用符で囲む。
// GitHub が返した [] は宣言では書けないが、値を示すため [] のまま書く。
func writeCodeScanningRule(b *strings.Builder, p setting.CodeScanningParameters) {
	b.WriteString("          - type: code_scanning\n            parameters:\n")
	if len(p.CodeScanningTools) == 0 {
		b.WriteString("              code_scanning_tools: []\n")
		return
	}
	b.WriteString("              code_scanning_tools:\n")
	for _, t := range p.CodeScanningTools {
		fmt.Fprintf(b, "                - tool: %s\n                  alerts_threshold: %s\n                  security_alerts_threshold: %s\n",
			quote(t.Tool), t.AlertsThreshold, t.SecurityAlertsThreshold)
	}
}

// writeRefNamePatterns は ref_name の include か exclude を、空なら [] で、そうでなければ一行に一つずつ書く。
func writeRefNamePatterns(b *strings.Builder, key string, patterns []string) {
	if len(patterns) == 0 {
		fmt.Fprintf(b, "            %s: []\n", key)
		return
	}
	fmt.Fprintf(b, "            %s:\n", key)
	for _, pattern := range patterns {
		fmt.Fprintf(b, "              - %s\n", quote(pattern))
	}
}

// writeUninterpretedParts は、解釈しなかったものを YAML のコメントで一行に一つずつ書く。値として読ませない。
func writeUninterpretedParts(b *strings.Builder, parts []observation.UninterpretedPart) {
	b.WriteString("        # unavailable (the ruleset contains parts that reco does not interpret)\n")
	for _, part := range parts {
		fmt.Fprintf(b, "        #   %s\n", UninterpretedPartText(part))
	}
}
