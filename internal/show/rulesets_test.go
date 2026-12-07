package show

import (
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestWriteRulesets(t *testing.T) {
	const (
		unavailableLine = "        # unavailable (the ruleset contains parts that reco does not interpret)\n"
		emptyBody       = "        target: branch\n        enforcement: active\n        conditions:\n          ref_name:\n            include: []\n            exclude: []\n" +
			"        bypass_actors: []\n        rules: []\n"
	)
	active := func(conditions setting.RulesetConditions, actors []setting.BypassActor, rules []setting.RulesetRule) setting.Ruleset {
		return setting.Ruleset{Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive, Conditions: conditions, BypassActors: actors, Rules: rules}
	}
	emptyRefName := setting.RulesetConditions{RefName: &setting.RefNameCondition{}}
	// pullRequest は、p の項目で pull_request のルールを作る。p が許すマージ方式を持たなければ、3方式すべてを許す。
	pullRequest := func(p setting.PullRequestParameters) setting.RulesetRule {
		if p.AllowedMergeMethods == nil {
			p.AllowedMergeMethods = []setting.AllowedMergeMethod{setting.AllowedMergeMethodMerge, setting.AllowedMergeMethodSquash, setting.AllowedMergeMethodRebase}
		}
		return setting.PullRequestRule(p)
	}
	const allMethodsWithExtraApprovalLines = "              allowed_merge_methods:\n                - merge\n                - squash\n                - rebase\n" +
		"              require_extra_approval_for_unattributed_changes: true\n"
	observed := func(rulesets ...observation.Ruleset) observation.Rulesets {
		return observation.Rulesets{Existing: observation.Observed(rulesets)}
	}
	cases := []struct {
		name string
		in   observation.Rulesets
		want string
	}{
		{
			name: "private repository is shown as unavailable in a comment",
			in:   observation.Rulesets{Existing: observation.Unavailable[[]observation.Ruleset](observation.RepositoryVisibility(observation.VisibilityPrivate))},
			want: "    # rulesets: unavailable (the repository is private)\n",
		},
		{
			name: "no rulesets is shown as none in a comment",
			in:   observed(),
			want: "    # rulesets: none\n",
		},
		{
			name: "an interpreted ruleset is shown with all its parts and the deploy key without actor_id",
			in: observed(observation.InterpretedRuleset(1, "protect-default-branch", active(
				setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~DEFAULT_BRANCH"}}},
				[]setting.BypassActor{
					{ActorType: setting.BypassActorRepositoryRole, ActorID: 5, BypassMode: setting.BypassModeAlways},
					{ActorType: setting.BypassActorDeployKey, BypassMode: setting.BypassModeAlways},
				},
				[]setting.RulesetRule{pullRequest(setting.PullRequestParameters{RequiredApprovingReviewCount: 1, RequireExtraApprovalForUnattributedChanges: true}), setting.DeletionRule()},
			))),
			want: "    rulesets:\n" +
				"      - name: \"protect-default-branch\"\n" +
				"        target: branch\n" +
				"        enforcement: active\n" +
				"        conditions:\n" +
				"          ref_name:\n" +
				"            include:\n" +
				"              - \"~DEFAULT_BRANCH\"\n" +
				"            exclude: []\n" +
				"        bypass_actors:\n" +
				"          - actor_type: RepositoryRole\n" +
				"            actor_id: 5\n" +
				"            bypass_mode: always\n" +
				"          - actor_type: DeployKey\n" +
				"            bypass_mode: always\n" +
				"        rules:\n" +
				"          - type: pull_request\n" +
				"            parameters:\n" +
				"              required_approving_review_count: 1\n" +
				"              dismiss_stale_reviews_on_push: false\n" +
				"              require_code_owner_review: false\n" +
				"              require_last_push_approval: false\n" +
				"              required_review_thread_resolution: false\n" +
				allMethodsWithExtraApprovalLines +
				"          - type: deletion\n",
		},
		{
			name: "opposite values of the enforcement, the pull_request parameters, and the actor are shown as observed",
			in: observed(observation.InterpretedRuleset(1, "n", setting.Ruleset{
				Target:       setting.RulesetTargetBranch,
				Enforcement:  setting.RulesetEnforcementEvaluate,
				Conditions:   emptyRefName,
				BypassActors: []setting.BypassActor{{ActorType: setting.BypassActorUser, ActorID: 7, BypassMode: setting.BypassModePullRequest}},
				// 各ブール値を別々に true にして、項目の取り違えを検出する
				Rules: []setting.RulesetRule{
					pullRequest(setting.PullRequestParameters{
						RequiredApprovingReviewCount: 2, DismissStaleReviewsOnPush: true,
						AllowedMergeMethods: []setting.AllowedMergeMethod{setting.AllowedMergeMethodSquash, setting.AllowedMergeMethodSquash, setting.AllowedMergeMethodMerge},
					}),
					pullRequest(setting.PullRequestParameters{RequireCodeOwnerReview: true, RequireExtraApprovalForUnattributedChanges: true}),
					pullRequest(setting.PullRequestParameters{RequireLastPushApproval: true, RequireExtraApprovalForUnattributedChanges: true}),
					pullRequest(setting.PullRequestParameters{RequiredReviewThreadResolution: true, RequireExtraApprovalForUnattributedChanges: true}),
				},
			})),
			want: "    rulesets:\n      - name: \"n\"\n        target: branch\n        enforcement: evaluate\n" +
				"        conditions:\n          ref_name:\n            include: []\n            exclude: []\n" +
				"        bypass_actors:\n          - actor_type: User\n            actor_id: 7\n            bypass_mode: pull_request\n" +
				"        rules:\n" +
				"          - type: pull_request\n            parameters:\n              required_approving_review_count: 2\n" +
				"              dismiss_stale_reviews_on_push: true\n              require_code_owner_review: false\n" +
				"              require_last_push_approval: false\n              required_review_thread_resolution: false\n" +
				"              allowed_merge_methods:\n                - squash\n                - squash\n                - merge\n" +
				"              require_extra_approval_for_unattributed_changes: false\n" +
				"          - type: pull_request\n            parameters:\n              required_approving_review_count: 0\n" +
				"              dismiss_stale_reviews_on_push: false\n              require_code_owner_review: true\n" +
				"              require_last_push_approval: false\n              required_review_thread_resolution: false\n" + allMethodsWithExtraApprovalLines +
				"          - type: pull_request\n            parameters:\n              required_approving_review_count: 0\n" +
				"              dismiss_stale_reviews_on_push: false\n              require_code_owner_review: false\n" +
				"              require_last_push_approval: true\n              required_review_thread_resolution: false\n" + allMethodsWithExtraApprovalLines +
				"          - type: pull_request\n            parameters:\n              required_approving_review_count: 0\n" +
				"              dismiss_stale_reviews_on_push: false\n              require_code_owner_review: false\n" +
				"              require_last_push_approval: false\n              required_review_thread_resolution: true\n" + allMethodsWithExtraApprovalLines,
		},
		{
			name: "non_fast_forward and required_status_checks are shown with quoted checks in the returned order with duplicates",
			in: observed(observation.InterpretedRuleset(1, "n", active(emptyRefName, nil, []setting.RulesetRule{
				setting.NonFastForwardRule(),
				setting.RequiredStatusChecksRule(setting.RequiredStatusChecksParameters{
					RequiredStatusChecks:             []setting.StatusCheck{{Context: "test"}, {Context: "lint", IntegrationID: 15368}, {Context: "a\"b\n# x:"}, {Context: "test"}},
					StrictRequiredStatusChecksPolicy: true,
					DoNotEnforceOnCreate:             false,
				}),
				setting.RequiredStatusChecksRule(setting.RequiredStatusChecksParameters{RequiredStatusChecks: []setting.StatusCheck{}, DoNotEnforceOnCreate: true}),
			}))),
			want: "    rulesets:\n      - name: \"n\"\n        target: branch\n        enforcement: active\n" +
				"        conditions:\n          ref_name:\n            include: []\n            exclude: []\n        bypass_actors: []\n" +
				"        rules:\n" +
				"          - type: non_fast_forward\n" +
				"          - type: required_status_checks\n            parameters:\n              required_status_checks:\n" +
				"                - context: \"test\"\n" +
				"                - context: \"lint\"\n                  integration_id: 15368\n" +
				"                - context: \"a\\\"b\\n# x:\"\n" +
				"                - context: \"test\"\n" +
				"              strict_required_status_checks_policy: true\n              do_not_enforce_on_create: false\n" +
				"          - type: required_status_checks\n            parameters:\n              required_status_checks: []\n" +
				"              strict_required_status_checks_policy: false\n              do_not_enforce_on_create: true\n",
		},
		{
			name: "required_signatures and required_linear_history are shown by type only",
			in: observed(observation.InterpretedRuleset(1, "n", active(emptyRefName, nil, []setting.RulesetRule{
				setting.RequiredSignaturesRule(),
				setting.RequiredLinearHistoryRule(),
			}))),
			want: "    rulesets:\n      - name: \"n\"\n        target: branch\n        enforcement: active\n" +
				"        conditions:\n          ref_name:\n            include: []\n            exclude: []\n        bypass_actors: []\n" +
				"        rules:\n" +
				"          - type: required_signatures\n" +
				"          - type: required_linear_history\n",
		},
		{
			name: "creation and update are shown by type only",
			in: observed(observation.InterpretedRuleset(1, "n", active(emptyRefName, nil, []setting.RulesetRule{
				setting.CreationRule(),
				setting.UpdateRule(),
			}))),
			want: "    rulesets:\n      - name: \"n\"\n        target: branch\n        enforcement: active\n" +
				"        conditions:\n          ref_name:\n            include: []\n            exclude: []\n        bypass_actors: []\n" +
				"        rules:\n" +
				"          - type: creation\n" +
				"          - type: update\n",
		},
		{
			name: "required_deployments is shown with quoted environments in the returned order with duplicates",
			in: observed(observation.InterpretedRuleset(1, "n", active(emptyRefName, nil, []setting.RulesetRule{
				setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: []string{"staging", "a\"b\n", "staging"}}),
				setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: []string{}}),
			}))),
			want: "    rulesets:\n      - name: \"n\"\n        target: branch\n        enforcement: active\n" +
				"        conditions:\n          ref_name:\n            include: []\n            exclude: []\n        bypass_actors: []\n" +
				"        rules:\n" +
				"          - type: required_deployments\n            parameters:\n              required_deployment_environments:\n" +
				"                - \"staging\"\n                - \"a\\\"b\\n\"\n                - \"staging\"\n" +
				"          - type: required_deployments\n            parameters:\n              required_deployment_environments: []\n",
		},
		{
			name: "code_scanning is shown with quoted tools and their thresholds in the returned order with duplicates",
			in: observed(observation.InterpretedRuleset(1, "n", active(emptyRefName, nil, []setting.RulesetRule{
				setting.CodeScanningRule(setting.CodeScanningParameters{CodeScanningTools: []setting.CodeScanningTool{
					{Tool: "CodeQL", AlertsThreshold: setting.AlertsThresholdErrors, SecurityAlertsThreshold: setting.SecurityAlertsThresholdHighOrHigher},
					{Tool: "a\"b\n", AlertsThreshold: setting.AlertsThresholdNone, SecurityAlertsThreshold: setting.SecurityAlertsThresholdCritical},
					{Tool: "CodeQL", AlertsThreshold: setting.AlertsThresholdAll, SecurityAlertsThreshold: setting.SecurityAlertsThresholdAll},
				}}),
				setting.CodeScanningRule(setting.CodeScanningParameters{CodeScanningTools: []setting.CodeScanningTool{}}),
			}))),
			want: "    rulesets:\n      - name: \"n\"\n        target: branch\n        enforcement: active\n" +
				"        conditions:\n          ref_name:\n            include: []\n            exclude: []\n        bypass_actors: []\n" +
				"        rules:\n" +
				"          - type: code_scanning\n            parameters:\n              code_scanning_tools:\n" +
				"                - tool: \"CodeQL\"\n                  alerts_threshold: errors\n                  security_alerts_threshold: high_or_higher\n" +
				"                - tool: \"a\\\"b\\n\"\n                  alerts_threshold: none\n                  security_alerts_threshold: critical\n" +
				"                - tool: \"CodeQL\"\n                  alerts_threshold: all\n                  security_alerts_threshold: all\n" +
				"          - type: code_scanning\n            parameters:\n              code_scanning_tools: []\n",
		},
		{
			name: "conditions without ref_name is shown as an empty mapping",
			in:   observed(observation.InterpretedRuleset(1, "n", active(setting.RulesetConditions{}, nil, nil))),
			want: "    rulesets:\n      - name: \"n\"\n        target: branch\n        enforcement: active\n        conditions: {}\n        bypass_actors: []\n        rules: []\n",
		},
		{
			name: "empty include, exclude, bypass_actors, and rules are shown as empty sequences",
			in:   observed(observation.InterpretedRuleset(1, "n", active(emptyRefName, nil, nil))),
			want: "    rulesets:\n      - name: \"n\"\n" + emptyBody,
		},
		{
			name: "include and exclude patterns are shown one quoted pattern per line in the returned order",
			in: observed(observation.InterpretedRuleset(1, "n", active(
				setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"b", "a"}, Exclude: []string{"c"}}}, nil, nil))),
			want: "    rulesets:\n      - name: \"n\"\n        target: branch\n        enforcement: active\n" +
				"        conditions:\n          ref_name:\n            include:\n              - \"b\"\n              - \"a\"\n" +
				"            exclude:\n              - \"c\"\n        bypass_actors: []\n        rules: []\n",
		},
		{
			name: "an interpreted tag ruleset is shown with its target and tag patterns",
			in: observed(observation.InterpretedRuleset(1, "protect-tags", setting.Ruleset{
				Target:       setting.RulesetTargetTag,
				Enforcement:  setting.RulesetEnforcementActive,
				Conditions:   setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~ALL"}, Exclude: []string{"refs/tags/wip/*"}}},
				BypassActors: []setting.BypassActor{},
				Rules:        []setting.RulesetRule{setting.DeletionRule()},
			})),
			want: "    rulesets:\n      - name: \"protect-tags\"\n        target: tag\n        enforcement: active\n" +
				"        conditions:\n          ref_name:\n            include:\n              - \"~ALL\"\n" +
				"            exclude:\n              - \"refs/tags/wip/*\"\n        bypass_actors: []\n        rules:\n          - type: deletion\n",
		},
		{
			name: "interpreted and uninterpreted rulesets are shown in the listed order",
			in: observed(
				observation.InterpretedRuleset(1, "first", active(emptyRefName, nil, nil)),
				observation.UninterpretedRuleset(2, "second", []observation.UninterpretedPart{{Kind: observation.UninterpretedTarget, Name: "push"}}),
				observation.InterpretedRuleset(3, "third", active(emptyRefName, nil, nil)),
			),
			want: "    rulesets:\n      - name: \"first\"\n" + emptyBody +
				"      - name: \"second\"\n" + unavailableLine + "        #   target: \"push\"\n" +
				"      - name: \"third\"\n" + emptyBody,
		},
		{
			name: "every kind of uninterpreted part is shown in its line form in the given order",
			in: observed(observation.UninterpretedRuleset(1, "n", []observation.UninterpretedPart{
				{Kind: observation.UninterpretedTarget, Name: "push"},
				{Kind: observation.UninterpretedConditionsKey, Name: "ref_name.extra"},
				{Kind: observation.UninterpretedBypassActorType, Name: "Team"},
				{Kind: observation.UninterpretedBypassMode, Name: "never"},
				{Kind: observation.UninterpretedBypassActorKey, Name: "note"},
				{Kind: observation.UninterpretedRuleType, Name: "tag_name_pattern"},
				{Kind: observation.UninterpretedRuleKey, Rule: setting.RulesetRuleDeletion, Name: "extra"},
				{Kind: observation.UninterpretedRuleParameter, Rule: setting.RulesetRulePullRequest, Name: "required_reviewers"},
			})),
			want: "    rulesets:\n      - name: \"n\"\n" + unavailableLine +
				"        #   target: \"push\"\n" +
				"        #   conditions key: \"ref_name.extra\"\n" +
				"        #   bypass actor type: \"Team\"\n" +
				"        #   bypass mode: \"never\"\n" +
				"        #   bypass actor key: \"note\"\n" +
				"        #   rule type: \"tag_name_pattern\"\n" +
				"        #   deletion key: \"extra\"\n" +
				"        #   pull_request parameter: \"required_reviewers\"\n",
		},
		{
			name: "a ruleset name with a quote, a newline, and a key-like text is escaped into one line",
			in:   observed(observation.InterpretedRuleset(1, "a\"b\n# x:", active(emptyRefName, nil, nil))),
			want: "    rulesets:\n      - name: \"a\\\"b\\n# x:\"\n" + emptyBody,
		},
		{
			name: "a pattern with a quote and a newline is escaped into one line",
			in:   observed(observation.InterpretedRuleset(1, "n", active(setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"\"\n    general:"}}}, nil, nil))),
			want: "    rulesets:\n      - name: \"n\"\n        target: branch\n        enforcement: active\n" +
				"        conditions:\n          ref_name:\n            include:\n              - \"\\\"\\n    general:\"\n" +
				"            exclude: []\n        bypass_actors: []\n        rules: []\n",
		},
		{
			name: "an uninterpreted part name with a newline and a bidirectional control is escaped into one line",
			in: observed(observation.UninterpretedRuleset(1, "n", []observation.UninterpretedPart{
				{Kind: observation.UninterpretedRuleType, Name: "x\n      - name: \"y\"\u202e"},
			})),
			want: "    rulesets:\n      - name: \"n\"\n" + unavailableLine + "        #   rule type: \"x\\n      - name: \\\"y\\\"\\u202e\"\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeRulesets(&b, tc.in)
			if b.String() != tc.want {
				t.Errorf("writeRulesets() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}

	panics := []struct {
		name string
		in   observation.Rulesets
	}{
		{
			name: "rulesets unavailable for a reason other than private panics",
			in:   observation.Rulesets{Existing: observation.Unavailable[[]observation.Ruleset](observation.UpperSettingState(setting.ActionsEnabled))},
		},
		{
			name: "an undefined kind of uninterpreted part panics",
			in:   observed(observation.UninterpretedRuleset(1, "n", []observation.UninterpretedPart{{Kind: observation.UninterpretedKind(99), Name: "x"}})),
		},
		{
			// setting の外からは、ゼロ値だけが定義にないルール型のルールになる
			name: "a rule of an undefined rule type panics",
			in: observed(observation.InterpretedRuleset(1, "n", setting.Ruleset{
				Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive, Rules: []setting.RulesetRule{{}},
			})),
		},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("writeRulesets() did not panic")
				}
			}()
			writeRulesets(&strings.Builder{}, tc.in)
		})
	}
}
