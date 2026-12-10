package observationview

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/present/jsonresult"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestWriteShowJSON は、観測結果を、版と succeeded の終わり方を持つ show の結果として、厳しい読み方のスキーマに適合する形で書くことを確かめる。
//
//trace:checks FR-004 FR-014 QR-002
func TestWriteShowJSON(t *testing.T) {
	observed := publicObservationOfAllAreas()
	var out bytes.Buffer

	if err := WriteShowJSON(&out, observed); err != nil {
		t.Fatalf("WriteShowJSON() error = %v", err)
	}

	got := decodeJSON(t, out.String()).(map[string]any)
	if got["format_version"] != "v1alpha2" || got["status"] != "succeeded" {
		t.Errorf("got format_version %v and status %v, want v1alpha2 and succeeded", got["format_version"], got["status"])
	}
	if want := jsonValue(t, observationJSON(observed)); !reflect.DeepEqual(got["repository"], want) {
		t.Errorf("got repository %v, want %v", got["repository"], want)
	}
	if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(any(got)); err != nil {
		t.Errorf("the result does not conform to the schema: %v", err)
	}
}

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
		if want := IdentifierOf(setting.RepositorySettingUnit(key)); !reflect.DeepEqual(element.Identifier, want) {
			t.Errorf("got identifier %+v for %s, want %+v", element.Identifier, key, want)
		}
		if want := ObservationOf(key, observed.Setting(setting.RepositorySettingUnit(key))); !reflect.DeepEqual(element.Observation, want) {
			t.Errorf("got observation %+v for %s, want %+v", element.Observation, key, want)
		}
	}
}

func TestObservationJSON_EnvironmentSettings(t *testing.T) {
	// 名前の順でない並びと大文字を含む綴りにし、並べ替えと綴りの書き換えを検出する
	observed := publicObservationOfAllAreas(observationtest.Environments(
		environmentWithWaitTimer("staging", 5, false),
		environmentWithWaitTimer("Production", 30, true),
	))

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
	observed := publicObservationOfAllAreas(
		observationtest.RepositoryVariables(observation.Variable{Name: "GO_VERSION", Value: "1.27"}),
		observationtest.Environments(environmentWithWaitTimer("staging", 0, false)),
		observationtest.Rulesets(observation.InterpretedRuleset(10, "main", setting.Ruleset{
			Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive,
		})),
	)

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
		actions observationtest.Option
		want    string
	}{
		{
			name:    "disabled actions shows the policy, the criteria, and sha_pinning_required as not used by actions enabled",
			actions: observationtest.ActionsDisabled(),
			want: `[
				{"key": "actions.permissions.enabled", "value": false},
				{"key": "actions.permissions.allowed_actions", "unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}]},
				{"key": "actions.permissions.selected_actions", "unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}]},
				{"key": "actions.permissions.sha_pinning_required", "unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}]}
			]`,
		},
		{
			name:    "the all policy shows the criteria as not used by allowed actions",
			actions: observationtest.ActionsAllowing(observation.Observed(setting.AllowedActionsAll), observation.Observed(false)),
			want: `[
				{"key": "actions.permissions.enabled", "value": true},
				{"key": "actions.permissions.allowed_actions", "value": "all"},
				{"key": "actions.permissions.selected_actions", "unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.allowed_actions"}]},
				{"key": "actions.permissions.sha_pinning_required", "value": false}
			]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := privateObservationOfAllAreas(tc.actions)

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
	production := environmentWithWaitTimer("Production", 0, false).WithVariables(observation.Variables{Existing: []observation.Variable{{Name: "REGION", Value: "eu"}}})
	cases := []struct {
		name string
		// base は、ケースが前提にする公開範囲の基準。Ruleset の一覧を確かめられるかが公開範囲で決まるため、ケースごとに選ぶ
		base         func(options ...observationtest.Option) observation.Result
		variables    observationtest.Option
		environments observationtest.Option
		rulesets     observationtest.Option
		want         string
	}{
		{
			name:         "empty lists are items [] in the order of variables, environments, and rulesets",
			base:         publicObservationOfAllAreas,
			variables:    observationtest.RepositoryVariables(),
			environments: observationtest.Environments(),
			rulesets:     observationtest.Rulesets(),
			want: `[
				{"key": "actions.variables", "items": []},
				{"key": "environments", "items": []},
				{"key": "rulesets", "items": []}
			]`,
		},
		{
			name:         "the unavailable ruleset list has only the reason without items",
			base:         privateObservationOfAllAreas,
			variables:    observationtest.RepositoryVariables(),
			environments: observationtest.Environments(),
			rulesets:     observationtest.RulesetsUnavailable(observation.RepositoryVisibility(repository.VisibilityPrivate)),
			want: `[
				{"key": "actions.variables", "items": []},
				{"key": "environments", "items": []},
				{"key": "rulesets", "unavailable_reason": "private_repository"}
			]`,
		},
		{
			name:         "existing resources are items in the GitHub order and environment variables are grouped per environment",
			base:         publicObservationOfAllAreas,
			variables:    observationtest.RepositoryVariables(observation.Variable{Name: "GO_VERSION", Value: "1.27"}, observation.Variable{Name: "APP", Value: ""}),
			environments: observationtest.Environments(staging, production),
			rulesets: observationtest.Rulesets(
				observation.InterpretedRuleset(10, "main", setting.Ruleset{
					Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive,
					Rules: []setting.RulesetRule{setting.DeletionRule()},
				}),
				observation.UninterpretedRuleset(11, "strict-review", []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}}),
			),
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
			observed := tc.base(tc.variables, tc.environments, tc.rulesets)

			got := jsonValue(t, observationJSON(observed).Resources)

			if want := decodeJSON(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("got resources %v, want %v", got, want)
			}
		})
	}
}

// TestObservationJSON_ResourceGroupsHaveNoRelatedSettings は、リポジトリリソースの一覧のまとまりが観測不能になる理由に、関わる設定を伴う理由がないことを、設定の定義に対して確かめる。
// まとまりは関わる設定を出さないため (JSON 表示仕様)、上位の設定の状態の取得条件の下位にまとまりの種類を足すと、show の JSON が止まる前にここで失敗させる。
//
//trace:checks QR-002
func TestObservationJSON_ResourceGroupsHaveNoRelatedSettings(t *testing.T) {
	groups := []setting.Key{setting.RepositoryVariable, setting.EnvironmentResource, setting.EnvironmentVariable, setting.RulesetResource}
	for _, c := range settingdef.All().UpperStateRetrievals {
		if slices.Contains(groups, c.Lower()) {
			t.Errorf("the resource group %s is unavailable under the upper setting %s, which the group cannot show as a related setting", c.Lower(), c.Upper())
		}
	}
}

// uninterpretedMarker は、reco が解釈しないものの名前に使う目印の文字列。出力に現れれば、検証していない文字列を出したことになる。
const uninterpretedMarker = "uninterpreted-marker-7f3a"

func TestObservationJSON_DoesNotExposeUninterpretedNames(t *testing.T) {
	environment := environmentWithWaitTimer("staging", 0, false)
	environment.UninterpretedProtectionRules = []observation.UninterpretedPart{{Kind: observation.UninterpretedProtectionRuleType, Name: uninterpretedMarker}}
	observed := publicObservationOfAllAreas(
		observationtest.Environments(environment),
		observationtest.Rulesets(
			observation.UninterpretedRuleset(11, "strict-review", []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: uninterpretedMarker}}),
		),
	)

	var out bytes.Buffer
	if err := jsonresult.Write(&out, observationJSON(observed)); err != nil {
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
	}.WithVariables(observation.Variables{})
}
