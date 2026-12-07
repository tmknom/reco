package show

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/jsonoutput"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

func TestObservationJSON_Settings(t *testing.T) {
	// 非公開のための観測不能を含む基準にし、観測値と観測不能の両方が観測結果のとおりに並ぶことを確かめる
	observed := privateObservationOfAllAreas()

	got := observationJSON(observed).Settings

	keys := make([]setting.Key, len(got))
	for i, element := range got {
		keys[i] = setting.Key(element.Key)
	}
	if want := setting.RepositorySettingUnits(); !slices.Equal(keys, want) {
		t.Fatalf("got setting keys %v, want %v", keys, want)
	}
	for _, element := range got {
		key := setting.Key(element.Key)
		if want := jsonoutput.IdentifierOf(setting.RepositorySettingUnit(key)); !reflect.DeepEqual(element.Identifier, want) {
			t.Errorf("got identifier %+v for %s, want %+v", element.Identifier, key, want)
		}
		if want := jsonoutput.ObservationOf(key, observed.Setting(setting.RepositorySettingUnit(key))); !reflect.DeepEqual(element.Observation, want) {
			t.Errorf("got observation %+v for %s, want %+v", element.Observation, key, want)
		}
	}
}

func TestObservationJSON_EnvironmentSettings(t *testing.T) {
	observed := publicObservationOfAllAreas()
	// 名前の順でない並びと大文字を含む綴りにし、並べ替えと綴りの書き換えを検出する
	observed.Environments = &observation.Environments{Existing: []observation.Environment{
		environmentWithWaitTimer("staging", 5, false),
		environmentWithWaitTimer("Production", 30, true),
	}}

	got := jsonValue(t, observationJSON(observed).Settings).([]any)

	oidcSubject := slices.IndexFunc(got, func(element any) bool {
		return element.(map[string]any)["key"] == string(setting.OIDCSubject)
	})
	want := decodeJSON(t, `[
		{"key": "environments.deployment_branch_policy", "environment": "staging", "value": {"mode": "all"}},
		{"key": "environments.reviewers", "environment": "staging", "value": []},
		{"key": "environments.prevent_self_review", "environment": "staging", "value": false},
		{"key": "environments.wait_timer", "environment": "staging", "value": 5},
		{"key": "environments.can_admins_bypass", "environment": "staging", "value": false},
		{"key": "environments.deployment_branch_policy", "environment": "Production", "value": {"mode": "all"}},
		{"key": "environments.reviewers", "environment": "Production", "value": []},
		{"key": "environments.prevent_self_review", "environment": "Production", "value": false},
		{"key": "environments.wait_timer", "environment": "Production", "value": 30},
		{"key": "environments.can_admins_bypass", "environment": "Production", "value": true},
		{"key": "security.dependabot_alerts", "value": true}
	]`).([]any)
	if oidcSubject < 0 || len(got) < oidcSubject+1+len(want) {
		t.Fatalf("got settings %v, want the environment settings after %s", got, setting.OIDCSubject)
	}
	if after := got[oidcSubject+1 : oidcSubject+1+len(want)]; !reflect.DeepEqual(after, want) {
		t.Errorf("got settings after %s %v, want %v", setting.OIDCSubject, after, want)
	}
	if wantLen := len(setting.RepositorySettingUnits()) + 10; len(got) != wantLen {
		t.Errorf("got %d settings, want %d", len(got), wantLen)
	}
}

func TestObservationJSON_CoversEveryKey(t *testing.T) {
	// Ruleset の一覧を確かめられる公開リポジトリにし、Ruleset の要素まで出ることを確かめる
	observed := publicObservationOfAllAreas()
	observed.RepositoryVariables = &observation.Variables{Existing: []observation.Variable{{Name: "GO_VERSION", Value: "1.27"}}}
	observed.Environments = &observation.Environments{Existing: []observation.Environment{environmentWithWaitTimer("staging", 0, false)}}
	observed.Rulesets = &observation.Rulesets{Existing: observation.Observed([]observation.Ruleset{observation.InterpretedRuleset(10, "main", setting.Ruleset{
		Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive,
	})})}

	got := observationJSON(observed)

	appeared := map[string]bool{}
	for _, element := range got.Settings {
		appeared[element.Key] = true
	}
	for _, group := range got.Resources {
		appeared[group.Key] = true
	}
	for _, key := range setting.Keys() {
		if !appeared[string(key)] {
			t.Errorf("got no setting or resource group for %s", key)
		}
	}
}

func TestObservationJSON_UnavailableSettings(t *testing.T) {
	cases := []struct {
		name    string
		actions *observation.ActionsPermissions
		want    string
	}{
		{
			name: "disabled actions shows the policy, the criteria, and sha_pinning_required as actions_disabled",
			actions: &observation.ActionsPermissions{
				AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UpperSettingState(setting.ActionsEnabled)),
				SHAPinningRequired: observation.Unavailable[bool](observation.UpperSettingState(setting.ActionsEnabled)),
				SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.ActionsEnabled)),
			},
			want: `[
				{"key": "actions.permissions.enabled", "value": false},
				{"key": "actions.permissions.allowed_actions", "unavailable_reason": "actions_disabled"},
				{"key": "actions.permissions.selected_actions", "unavailable_reason": "actions_disabled"},
				{"key": "actions.permissions.sha_pinning_required", "unavailable_reason": "actions_disabled"}
			]`,
		},
		{
			name: "the all policy shows the criteria as not_in_use",
			actions: &observation.ActionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Observed(setting.AllowedActionsAll),
				SHAPinningRequired: observation.Observed(false),
				SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.AllowedActions)),
			},
			want: `[
				{"key": "actions.permissions.enabled", "value": true},
				{"key": "actions.permissions.allowed_actions", "value": "all"},
				{"key": "actions.permissions.selected_actions", "unavailable_reason": "not_in_use"},
				{"key": "actions.permissions.sha_pinning_required", "value": false}
			]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := privateObservationOfAllAreas()
			observed.ActionsPermissions = tc.actions

			settings := jsonValue(t, observationJSON(observed).Settings).([]any)

			got := slices.DeleteFunc(settings, func(element any) bool {
				return setting.Key(element.(map[string]any)["key"].(string)).Area() != setting.AreaActionsPermissions
			})
			if want := decodeJSON(t, tc.want); !reflect.DeepEqual(any(got), want) {
				t.Errorf("got actions permissions %v, want %v", got, want)
			}
		})
	}
}

//trace:checks FR-004 FR-014 QR-002
func TestObservationJSON_Resources(t *testing.T) {
	staging := environmentWithWaitTimer("staging", 0, false)
	production := environmentWithWaitTimer("Production", 0, false)
	production.Variables = &observation.Variables{Existing: []observation.Variable{{Name: "REGION", Value: "eu"}}}
	cases := []struct {
		name string
		// base は、ケースが前提にする公開範囲の基準。Ruleset の一覧を確かめられるかが公開範囲で決まるため、ケースごとに選ぶ
		base         observation.Result
		variables    *observation.Variables
		environments *observation.Environments
		rulesets     *observation.Rulesets
		want         string
	}{
		{
			name:         "empty lists are items [] in the order of variables, environments, and rulesets",
			base:         publicObservationOfAllAreas(),
			variables:    &observation.Variables{},
			environments: &observation.Environments{},
			rulesets:     &observation.Rulesets{Existing: observation.Observed([]observation.Ruleset{})},
			want: `[
				{"key": "actions.variables", "items": []},
				{"key": "environments", "items": []},
				{"key": "rulesets", "items": []}
			]`,
		},
		{
			name:         "the unavailable ruleset list has only the reason without items",
			base:         privateObservationOfAllAreas(),
			variables:    &observation.Variables{},
			environments: &observation.Environments{},
			rulesets:     &observation.Rulesets{Existing: observation.Unavailable[[]observation.Ruleset](observation.RepositoryVisibility(observation.VisibilityPrivate))},
			want: `[
				{"key": "actions.variables", "items": []},
				{"key": "environments", "items": []},
				{"key": "rulesets", "unavailable_reason": "private_repository"}
			]`,
		},
		{
			name:         "existing resources are items in the GitHub order and environment variables are grouped per environment",
			base:         publicObservationOfAllAreas(),
			variables:    &observation.Variables{Existing: []observation.Variable{{Name: "GO_VERSION", Value: "1.27"}, {Name: "APP", Value: ""}}},
			environments: &observation.Environments{Existing: []observation.Environment{staging, production}},
			rulesets: &observation.Rulesets{Existing: observation.Observed([]observation.Ruleset{
				observation.InterpretedRuleset(10, "main", setting.Ruleset{
					Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive,
					Rules: []setting.RulesetRule{setting.DeletionRule()},
				}),
				observation.UninterpretedRuleset(11, "strict-review", []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}}),
			})},
			want: `[
				{"key": "actions.variables", "items": [{"variable": "GO_VERSION", "value": "1.27"}, {"variable": "APP", "value": ""}]},
				{"key": "environments", "items": [{"environment": "staging"}, {"environment": "Production"}]},
				{"key": "environments.variables", "environment": "staging", "items": []},
				{"key": "environments.variables", "environment": "Production", "items": [{"variable": "REGION", "value": "eu"}]},
				{"key": "rulesets", "items": [
					{"ruleset": "main", "value": {"target": "branch", "enforcement": "active", "conditions": {}, "bypass_actors": [], "rules": [{"type": "deletion"}]}},
					{"ruleset": "strict-review", "unavailable_reason": "uninterpreted_parts"}
				]}
			]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := tc.base
			observed.RepositoryVariables = tc.variables
			observed.Environments = tc.environments
			observed.Rulesets = tc.rulesets

			got := jsonValue(t, observationJSON(observed).Resources)

			if want := decodeJSON(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("got resources %v, want %v", got, want)
			}
		})
	}
}

func TestObservationJSON_DoesNotExposeUninterpretedNames(t *testing.T) {
	observed := publicObservationOfAllAreas()
	environment := environmentWithWaitTimer("staging", 0, false)
	environment.UninterpretedProtectionRules = []observation.UninterpretedPart{{Kind: observation.UninterpretedProtectionRuleType, Name: uninterpretedMarker}}
	observed.Environments = &observation.Environments{Existing: []observation.Environment{environment}}
	observed.Rulesets = &observation.Rulesets{Existing: observation.Observed([]observation.Ruleset{
		observation.UninterpretedRuleset(11, "strict-review", []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: uninterpretedMarker}}),
	})}

	var out bytes.Buffer
	if err := jsonoutput.Write(&out, observationJSON(observed)); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	if strings.Contains(out.String(), uninterpretedMarker) {
		t.Errorf("got %s, want no uninterpreted name %q", out.String(), uninterpretedMarker)
	}
	if !strings.Contains(out.String(), `"unavailable_reason": "uninterpreted_parts"`) {
		t.Errorf("got %s, want the uninterpreted_parts reason", out.String())
	}
}

// environmentWithWaitTimer は、保護ルールとして待機時間 waitTimer 分と管理者による迂回 adminBypass だけを持ち、Environment Variable のない Environment を返す。
func environmentWithWaitTimer(name string, waitTimer int, adminBypass bool) observation.Environment {
	return observation.Environment{
		Name:                       name,
		DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll),
		Protection: observation.EnvironmentProtection{
			WaitTimer: observation.Observed(waitTimer), ReviewerSet: observation.Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: observation.Observed(false), AdminBypass: adminBypass,
		},
		Variables: &observation.Variables{},
	}
}

// jsonValue は、v を JSON にして読み戻した値を返す。JSON での形 (省くフィールド、[] と省略の違い) を、Go の型によらずに比べるために使う。
func jsonValue(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	return decodeJSON(t, string(data))
}

// decodeJSON は、JSON の文字列 s を読んだ値を返す。
func decodeJSON(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("decode %s: %v", s, err)
	}
	return v
}
