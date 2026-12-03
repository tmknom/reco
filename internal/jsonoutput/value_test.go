package jsonoutput

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/setting"
)

func TestEncodeValue(t *testing.T) {
	element := jsonoutputtest.Strict(t, schemaPath, elementRoot())
	for _, tc := range valueSamples() {
		t.Run(tc.name, func(t *testing.T) {
			existence, value := encodeValue(tc.key, tc.value)
			if existence != tc.existence {
				t.Errorf("encodeValue() existence = %q, want %q", existence, tc.existence)
			}
			if tc.json == "" {
				if value != nil {
					t.Errorf("encodeValue() value = %#v, want no value", value)
				}
			} else if got, want := jsonValue(t, value), decodeJSON(t, tc.json); !reflect.DeepEqual(got, want) {
				t.Errorf("encodeValue() value = %#v, want %#v", got, want)
			}

			out := struct {
				Identifier
				Observation
			}{IdentifierWithNames(tc.key, sampleNames(tc.key)), ObservationOf(tc.key, github.Observed(tc.value))}
			if err := validateOutput(t, element, out); err != nil {
				t.Errorf("the output does not conform to the schema: %v", err)
			}
		})
	}
}

func TestEncodeValue_EveryKey(t *testing.T) {
	sampled := map[setting.Key]bool{}
	for _, sample := range valueSamples() {
		sampled[sample.key] = true
	}
	for _, key := range setting.Keys() {
		if !sampled[key] {
			t.Errorf("key %q has no value sample", key)
		}
	}
}

//trace:checks QR-002
func TestEncodeValue_FalsyValues(t *testing.T) {
	cases := []struct {
		name  string
		key   setting.Key
		value setting.Value
	}{
		{name: "false", key: setting.AllowAutoMerge, value: setting.BoolValue(false)},
		{name: "zero", key: setting.EnvironmentWaitTimer, value: setting.WaitTimerValue(0)},
		{name: "empty string", key: setting.Homepage, value: setting.FreeFormValue("")},
		{name: "empty set", key: setting.Topics, value: setting.TopicsValue(nil)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(ObservationOf(tc.key, github.Observed(tc.value)))
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]any
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			if _, ok := fields["value"]; !ok {
				t.Errorf("the output %s has no value", data)
			}
			if bytes.Contains(data, []byte("null")) {
				t.Errorf("the output %s contains null", data)
			}
		})
	}
}

func TestEncodeValue_KeepsOrderAndDuplicates(t *testing.T) {
	user := func(id int64) setting.Reviewer { return setting.Reviewer{Type: setting.ReviewerUser, ID: id} }
	cases := []struct {
		name  string
		key   setting.Key
		value setting.Value
		want  string
	}{
		{name: "topics", key: setting.Topics, value: setting.TopicsValue([]string{"b", "a", "b"}), want: `["b", "a", "b"]`},
		{name: "languages", key: setting.DefaultSetupLanguages, value: setting.CodeScanningLanguagesValue([]string{"b", "a", "b"}), want: `["b", "a", "b"]`},
		{
			name: "patterns_allowed", key: setting.SelectedActions,
			value: setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{PatternsAllowed: []string{"b", "a", "b"}}),
			want:  `{"github_owned_allowed": false, "verified_allowed": false, "patterns_allowed": ["b", "a", "b"]}`,
		},
		{
			name: "include_claim_keys", key: setting.OIDCSubject,
			value: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"b", "a", "b"}}),
			want:  `{"use_default": false, "include_claim_keys": ["b", "a", "b"]}`,
		},
		{
			name: "deployment patterns", key: setting.EnvironmentDeploymentBranchPolicy,
			value: setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicySelected, Patterns: []setting.DeploymentPattern{
				{Type: setting.DeploymentPatternBranch, Name: "b"}, {Type: setting.DeploymentPatternBranch, Name: "a"}, {Type: setting.DeploymentPatternBranch, Name: "b"},
			}}),
			want: `{"mode": "selected", "patterns": [{"type": "branch", "name": "b"}, {"type": "branch", "name": "a"}, {"type": "branch", "name": "b"}]}`,
		},
		{
			name: "reviewers", key: setting.EnvironmentReviewerSet,
			value: setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{user(2), user(1), user(2)})),
			want:  `[{"type": "User", "id": 2}, {"type": "User", "id": 1}, {"type": "User", "id": 2}]`,
		},
		{
			name: "ruleset", key: setting.RulesetResource,
			value: setting.RulesetValue(setting.Ruleset{
				Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive,
				Conditions: setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"b", "a", "b"}, Exclude: []string{"d", "c", "d"}}},
				BypassActors: []setting.BypassActor{
					{ActorType: setting.BypassActorUser, ActorID: 2, BypassMode: setting.BypassModeAlways},
					{ActorType: setting.BypassActorUser, ActorID: 1, BypassMode: setting.BypassModeAlways},
					{ActorType: setting.BypassActorUser, ActorID: 2, BypassMode: setting.BypassModeAlways},
				},
				Rules: []setting.RulesetRule{
					setting.UpdateRule(),
					setting.PullRequestRule(setting.PullRequestParameters{AllowedMergeMethods: []setting.AllowedMergeMethod{
						setting.AllowedMergeMethodSquash, setting.AllowedMergeMethodMerge, setting.AllowedMergeMethodSquash,
					}}),
					setting.RequiredStatusChecksRule(setting.RequiredStatusChecksParameters{RequiredStatusChecks: []setting.StatusCheck{{Context: "b"}, {Context: "a"}, {Context: "b"}}}),
					setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: []string{"b", "a", "b"}}),
					setting.CodeScanningRule(setting.CodeScanningParameters{CodeScanningTools: []setting.CodeScanningTool{
						{Tool: "b", AlertsThreshold: setting.AlertsThresholdAll, SecurityAlertsThreshold: setting.SecurityAlertsThresholdAll},
						{Tool: "a", AlertsThreshold: setting.AlertsThresholdAll, SecurityAlertsThreshold: setting.SecurityAlertsThresholdAll},
						{Tool: "b", AlertsThreshold: setting.AlertsThresholdAll, SecurityAlertsThreshold: setting.SecurityAlertsThresholdAll},
					}}),
					setting.UpdateRule(),
				},
			}),
			want: `{"target": "branch", "enforcement": "active", "conditions": {"ref_name": {"include": ["b", "a", "b"], "exclude": ["d", "c", "d"]}},
				"bypass_actors": [
					{"actor_type": "User", "actor_id": 2, "bypass_mode": "always"},
					{"actor_type": "User", "actor_id": 1, "bypass_mode": "always"},
					{"actor_type": "User", "actor_id": 2, "bypass_mode": "always"}
				],
				"rules": [
					{"type": "update"},
					{"type": "pull_request", "parameters": {
						"required_approving_review_count": 0, "dismiss_stale_reviews_on_push": false, "require_code_owner_review": false,
						"require_last_push_approval": false, "required_review_thread_resolution": false,
						"allowed_merge_methods": ["squash", "merge", "squash"], "require_extra_approval_for_unattributed_changes": false
					}},
					{"type": "required_status_checks", "parameters": {
						"required_status_checks": [{"context": "b"}, {"context": "a"}, {"context": "b"}],
						"strict_required_status_checks_policy": false, "do_not_enforce_on_create": false
					}},
					{"type": "required_deployments", "parameters": {"required_deployment_environments": ["b", "a", "b"]}},
					{"type": "code_scanning", "parameters": {"code_scanning_tools": [
						{"tool": "b", "alerts_threshold": "all", "security_alerts_threshold": "all"},
						{"tool": "a", "alerts_threshold": "all", "security_alerts_threshold": "all"},
						{"tool": "b", "alerts_threshold": "all", "security_alerts_threshold": "all"}
					]}},
					{"type": "update"}
				]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, value := encodeValue(tc.key, tc.value)
			if got, want := jsonValue(t, value), decodeJSON(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("encodeValue() value = %#v, want %#v", got, want)
			}
		})
	}
}

func TestEncodeValue_Panics(t *testing.T) {
	cases := []struct {
		name  string
		key   setting.Key
		value setting.Value
	}{
		{name: "an undefined key panics", key: setting.Key("general.undefined"), value: setting.BoolValue(true)},
		{name: "an environment value that is neither present nor absent panics", key: setting.EnvironmentResource, value: setting.BoolValue(true)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("encodeValue() did not panic")
				}
			}()
			encodeValue(tc.key, tc.value)
		})
	}
}
