package setting

import (
	"reflect"
	"slices"
	"testing"
)

func TestRulesetRuleType_HasParameters(t *testing.T) {
	cases := []struct {
		ruleType RulesetRuleType
		want     bool
	}{
		{ruleType: RulesetRulePullRequest, want: true},
		{ruleType: RulesetRuleRequiredStatusChecks, want: true},
		{ruleType: RulesetRuleRequiredDeployments, want: true},
		{ruleType: RulesetRuleCodeScanning, want: true},
		{ruleType: RulesetRuleDeletion, want: false},
		{ruleType: RulesetRuleNonFastForward, want: false},
		{ruleType: RulesetRuleRequiredSignatures, want: false},
		{ruleType: RulesetRuleRequiredLinearHistory, want: false},
		{ruleType: RulesetRuleCreation, want: false},
		{ruleType: RulesetRuleUpdate, want: false},
	}
	for _, tc := range cases {
		t.Run(string(tc.ruleType), func(t *testing.T) {
			if got := tc.ruleType.HasParameters(); got != tc.want {
				t.Errorf("HasParameters() = %t, want %t", got, tc.want)
			}
		})
	}
	t.Run("undefined rule type panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("HasParameters() did not panic")
			}
		}()
		RulesetRuleType("workflows").HasParameters()
	})
}

func TestRulesetRule(t *testing.T) {
	t.Run("pull_request rule has its type and parameters", func(t *testing.T) {
		parameters := PullRequestParameters{
			RequiredApprovingReviewCount:               2,
			RequireCodeOwnerReview:                     true,
			AllowedMergeMethods:                        []AllowedMergeMethod{AllowedMergeMethodSquash},
			RequireExtraApprovalForUnattributedChanges: true,
		}
		rule := PullRequestRule(parameters)
		if got := rule.Type(); got != RulesetRulePullRequest {
			t.Errorf("Type() = %q, want %q", got, RulesetRulePullRequest)
		}
		if got := rule.PullRequest(); !reflect.DeepEqual(got, parameters) {
			t.Errorf("PullRequest() = %+v, want %+v", got, parameters)
		}
	})
	t.Run("pull_request rule does not share its parameters with the caller", func(t *testing.T) {
		methods := []AllowedMergeMethod{AllowedMergeMethodSquash}
		rule := PullRequestRule(PullRequestParameters{AllowedMergeMethods: methods})
		methods[0] = AllowedMergeMethodRebase
		got := rule.PullRequest()
		got.AllowedMergeMethods[0] = AllowedMergeMethodRebase
		again := rule.PullRequest()
		if again.AllowedMergeMethods[0] != AllowedMergeMethodSquash {
			t.Errorf("PullRequest() = %+v, want the parameters given at construction", again)
		}
	})
	t.Run("pull_request rule without allowed_merge_methods panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("PullRequestRule() did not panic")
			}
		}()
		PullRequestRule(PullRequestParameters{})
	})
	t.Run("pull_request rule with an undefined merge method panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("PullRequestRule() did not panic")
			}
		}()
		PullRequestRule(PullRequestParameters{AllowedMergeMethods: []AllowedMergeMethod{"squash\n    Rule deletion"}})
	})
	t.Run("deletion rule has its type", func(t *testing.T) {
		if got := DeletionRule().Type(); got != RulesetRuleDeletion {
			t.Errorf("Type() = %q, want %q", got, RulesetRuleDeletion)
		}
	})
	t.Run("required_status_checks rule has its type and parameters", func(t *testing.T) {
		parameters := RequiredStatusChecksParameters{
			RequiredStatusChecks:             []StatusCheck{{Context: "test"}, {Context: "lint", IntegrationID: 15368}},
			StrictRequiredStatusChecksPolicy: true,
			DoNotEnforceOnCreate:             true,
		}
		rule := RequiredStatusChecksRule(parameters)
		if got := rule.Type(); got != RulesetRuleRequiredStatusChecks {
			t.Errorf("Type() = %q, want %q", got, RulesetRuleRequiredStatusChecks)
		}
		if got := rule.RequiredStatusChecks(); !reflect.DeepEqual(got, parameters) {
			t.Errorf("RequiredStatusChecks() = %+v, want %+v", got, parameters)
		}
	})
	t.Run("required_status_checks rule does not share its parameters with the caller", func(t *testing.T) {
		checks := []StatusCheck{{Context: "test"}}
		rule := RequiredStatusChecksRule(RequiredStatusChecksParameters{RequiredStatusChecks: checks})
		checks[0].Context = "changed"
		got := rule.RequiredStatusChecks()
		got.RequiredStatusChecks[0].Context = "changed"
		again := rule.RequiredStatusChecks()
		if again.RequiredStatusChecks[0].Context != "test" {
			t.Errorf("RequiredStatusChecks() = %+v, want the parameters given at construction", again)
		}
	})
	t.Run("required_signatures rule has its type", func(t *testing.T) {
		if got := RequiredSignaturesRule().Type(); got != RulesetRuleRequiredSignatures {
			t.Errorf("Type() = %q, want %q", got, RulesetRuleRequiredSignatures)
		}
	})
	t.Run("required_linear_history rule has its type", func(t *testing.T) {
		if got := RequiredLinearHistoryRule().Type(); got != RulesetRuleRequiredLinearHistory {
			t.Errorf("Type() = %q, want %q", got, RulesetRuleRequiredLinearHistory)
		}
	})
	t.Run("creation rule has its type", func(t *testing.T) {
		if got := CreationRule().Type(); got != RulesetRuleCreation {
			t.Errorf("Type() = %q, want %q", got, RulesetRuleCreation)
		}
	})
	t.Run("update rule has its type", func(t *testing.T) {
		if got := UpdateRule().Type(); got != RulesetRuleUpdate {
			t.Errorf("Type() = %q, want %q", got, RulesetRuleUpdate)
		}
	})
	t.Run("required_deployments rule has its type and parameters", func(t *testing.T) {
		parameters := RequiredDeploymentsParameters{RequiredDeploymentEnvironments: []string{"staging", "production"}}
		rule := RequiredDeploymentsRule(parameters)
		if got := rule.Type(); got != RulesetRuleRequiredDeployments {
			t.Errorf("Type() = %q, want %q", got, RulesetRuleRequiredDeployments)
		}
		if got := rule.RequiredDeployments(); !reflect.DeepEqual(got, parameters) {
			t.Errorf("RequiredDeployments() = %+v, want %+v", got, parameters)
		}
	})
	t.Run("required_deployments rule does not share its parameters with the caller", func(t *testing.T) {
		environments := []string{"staging"}
		rule := RequiredDeploymentsRule(RequiredDeploymentsParameters{RequiredDeploymentEnvironments: environments})
		environments[0] = "changed"
		got := rule.RequiredDeployments()
		got.RequiredDeploymentEnvironments[0] = "changed"
		again := rule.RequiredDeployments()
		if again.RequiredDeploymentEnvironments[0] != "staging" {
			t.Errorf("RequiredDeployments() = %+v, want the parameters given at construction", again)
		}
	})
	t.Run("parameters of a rule other than pull_request panic", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("PullRequest() did not panic")
			}
		}()
		RequiredStatusChecksRule(RequiredStatusChecksParameters{}).PullRequest()
	})
	t.Run("parameters of a rule other than required_status_checks panic", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("RequiredStatusChecks() did not panic")
			}
		}()
		NonFastForwardRule().RequiredStatusChecks()
	})
	t.Run("parameters of a rule other than required_deployments panic", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("RequiredDeployments() did not panic")
			}
		}()
		DeletionRule().RequiredDeployments()
	})
	t.Run("code_scanning rule has its type and parameters", func(t *testing.T) {
		parameters := CodeScanningParameters{CodeScanningTools: []CodeScanningTool{
			{Tool: "CodeQL", AlertsThreshold: AlertsThresholdErrors, SecurityAlertsThreshold: SecurityAlertsThresholdHighOrHigher},
			{Tool: "codeql", AlertsThreshold: AlertsThresholdAll, SecurityAlertsThreshold: SecurityAlertsThresholdNone},
		}}
		rule := CodeScanningRule(parameters)
		if got := rule.Type(); got != RulesetRuleCodeScanning {
			t.Errorf("Type() = %q, want %q", got, RulesetRuleCodeScanning)
		}
		if got := rule.CodeScanning(); !reflect.DeepEqual(got, parameters) {
			t.Errorf("CodeScanning() = %+v, want %+v", got, parameters)
		}
	})
	t.Run("code_scanning rule does not share its parameters with the caller", func(t *testing.T) {
		tools := []CodeScanningTool{{Tool: "CodeQL", AlertsThreshold: AlertsThresholdErrors, SecurityAlertsThreshold: SecurityAlertsThresholdHighOrHigher}}
		rule := CodeScanningRule(CodeScanningParameters{CodeScanningTools: tools})
		tools[0].Tool = "changed"
		got := rule.CodeScanning()
		got.CodeScanningTools[0].Tool = "changed"
		again := rule.CodeScanning()
		if again.CodeScanningTools[0].Tool != "CodeQL" {
			t.Errorf("CodeScanning() = %+v, want the parameters given at construction", again)
		}
	})
	t.Run("code_scanning rule with an undefined alerts threshold panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("CodeScanningRule() did not panic")
			}
		}()
		CodeScanningRule(CodeScanningParameters{CodeScanningTools: []CodeScanningTool{
			{Tool: "CodeQL", AlertsThreshold: "errors\n    Rule deletion", SecurityAlertsThreshold: SecurityAlertsThresholdHighOrHigher},
		}})
	})
	t.Run("code_scanning rule with an undefined security alerts threshold panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("CodeScanningRule() did not panic")
			}
		}()
		CodeScanningRule(CodeScanningParameters{CodeScanningTools: []CodeScanningTool{
			{Tool: "CodeQL", AlertsThreshold: AlertsThresholdErrors, SecurityAlertsThreshold: "high"},
		}})
	})
	t.Run("parameters of a rule other than code_scanning panic", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("CodeScanning() did not panic")
			}
		}()
		DeletionRule().CodeScanning()
	})
}

func TestRuleset_RequiredDeploymentEnvironments(t *testing.T) {
	deployments := func(environments ...string) RulesetRule {
		return RequiredDeploymentsRule(RequiredDeploymentsParameters{RequiredDeploymentEnvironments: environments})
	}
	cases := []struct {
		name    string
		ruleset Ruleset
		want    []string
	}{
		{name: "ruleset without required_deployments has no environments", ruleset: newTestRuleset(withRules(DeletionRule()))},
		{name: "required_deployments returns its environments in the given order", ruleset: newTestRuleset(withRules(DeletionRule(), deployments("production", "staging"))), want: []string{"production", "staging"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.ruleset.RequiredDeploymentEnvironments(); !slices.Equal(got, tc.want) {
				t.Errorf("RequiredDeploymentEnvironments() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBypassActor_SameActor(t *testing.T) {
	admin := BypassActor{ActorType: BypassActorRepositoryRole, ActorID: 5, BypassMode: BypassModeAlways}
	cases := []struct {
		name  string
		other BypassActor
		want  bool
	}{
		{name: "same type and ID with a different mode is the same actor", other: BypassActor{ActorType: BypassActorRepositoryRole, ActorID: 5, BypassMode: BypassModePullRequest}, want: true},
		{name: "different ID is another actor", other: BypassActor{ActorType: BypassActorRepositoryRole, ActorID: 2, BypassMode: BypassModeAlways}, want: false},
		{name: "different type is another actor", other: BypassActor{ActorType: BypassActorUser, ActorID: 5, BypassMode: BypassModeAlways}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := admin.SameActor(tc.other); got != tc.want {
				t.Errorf("SameActor(%+v) = %t, want %t", tc.other, got, tc.want)
			}
		})
	}
}

func TestBypassActor_ActorString(t *testing.T) {
	cases := []struct {
		name  string
		actor BypassActor
		want  string
	}{
		{name: "actor with an ID shows the type and the ID", actor: BypassActor{ActorType: BypassActorRepositoryRole, ActorID: 5, BypassMode: BypassModeAlways}, want: "RepositoryRole 5"},
		{name: "deploy key shows only the type because it has no ID", actor: BypassActor{ActorType: BypassActorDeployKey, BypassMode: BypassModeAlways}, want: "DeployKey"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.actor.ActorString(); got != tc.want {
				t.Errorf("ActorString() = %q, want %q", got, tc.want)
			}
		})
	}
}
