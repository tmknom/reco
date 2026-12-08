package settingdef

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// testContractDefinitions は、現行の設定の関係に依存しない、契約を引くメソッドのテスト用の事実。
func testContractDefinitions() Definitions {
	return Definitions{UpdateEndpointContracts: []UpdateEndpointContract{
		{
			Endpoint: EndpointRepository, Accepts: []setting.Key{setting.HasWiki, setting.HasIssues},
			Observed: []ObservedSetting{{Key: setting.HasIssues, Part: ObservedWholeValue}, {Key: setting.HasWiki, Part: ObservedWholeValue}},
			Sends:    SentWholeValue,
		},
		{
			Endpoint: EndpointEnvironment, Accepts: []setting.Key{setting.EnvironmentResource, setting.EnvironmentWaitTimer, setting.EnvironmentDeploymentBranchPolicy},
			Observed: []ObservedSetting{
				{Key: setting.EnvironmentDeploymentBranchPolicy, Part: ObservedDeploymentBranchPolicyMode},
				{Key: setting.EnvironmentWaitTimer, Part: ObservedWholeValue},
			},
			Sends: SentWholeValue,
		},
		{Endpoint: EndpointRulesetDeletion, Accepts: []setting.Key{setting.RulesetResource}, Sends: SentWholeValue},
	}}
}

func TestDefinitions_UpdateEndpointOf(t *testing.T) {
	d := testContractDefinitions()
	if got := d.UpdateEndpointOf(setting.HasIssues); got != (UpdateEndpoint{kind: EndpointRepository}) {
		t.Errorf("UpdateEndpointOf(%s) = %+v, want the repository endpoint", setting.HasIssues, got)
	}

	// 名前のない更新エンドポイントを返すと、別の Environment の更新エンドポイントと同じと判定し得るため、契約が受け付けても止まる。
	cases := []struct {
		name string
		key  setting.Key
	}{
		{name: "setting in an environment needs the name", key: setting.EnvironmentWaitTimer},
		{name: "ruleset needs the name", key: setting.RulesetResource},
		{name: "setting without a contract", key: setting.Topics},
		{name: "undefined key", key: setting.Key("undefined")},
	}
	for _, tc := range cases {
		t.Run(tc.name+" panics", func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("UpdateEndpointOf(%s) did not panic", tc.key)
				}
			}()
			_ = d.UpdateEndpointOf(tc.key)
		})
	}
}

func TestDefinitions_ContractOf(t *testing.T) {
	d := testContractDefinitions()
	if got := d.ContractOf(RulesetDeletionEndpoint(mustRulesetName(t, "main"))); got.Endpoint != EndpointRulesetDeletion {
		t.Errorf("ContractOf() = %+v, want the contract of the ruleset deletion", got)
	}
	t.Run("endpoint without a contract panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("ContractOf() did not panic")
			}
		}()
		_ = d.ContractOf(RulesetCreationEndpoint(mustRulesetName(t, "main")))
	})
}

func TestDefinitions_ObservedSettingsAt(t *testing.T) {
	d := testContractDefinitions()
	staging := mustEnvironmentName(t, "staging")
	type observed struct {
		unit setting.Unit
		part ObservedPart
	}
	cases := []struct {
		name     string
		endpoint UpdateEndpoint
		want     []observed
	}{
		{
			name: "repository settings in the order of the contract", endpoint: UpdateEndpoint{kind: EndpointRepository},
			want: []observed{{unit: setting.RepositorySettingUnit(setting.HasIssues), part: ObservedWholeValue}, {unit: setting.RepositorySettingUnit(setting.HasWiki), part: ObservedWholeValue}},
		},
		{
			name: "settings in an environment are resolved with the name of the destination", endpoint: EnvironmentEndpoint(staging),
			want: []observed{
				{unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, staging), part: ObservedDeploymentBranchPolicyMode},
				{unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, staging), part: ObservedWholeValue},
			},
		},
		{name: "contract without observed settings", endpoint: RulesetDeletionEndpoint(mustRulesetName(t, "main")), want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []observed
			for _, s := range d.ObservedSettingsAt(tc.endpoint) {
				got = append(got, observed{unit: s.Unit(), part: s.Part()})
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("ObservedSettingsAt() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDefinitions_Accepts(t *testing.T) {
	d := testContractDefinitions()
	staging := mustEnvironmentName(t, "staging")
	ruleset := mustRulesetName(t, "main")
	cases := []struct {
		name     string
		endpoint UpdateEndpoint
		unit     setting.Unit
		want     bool
	}{
		{name: "accepted repository setting", endpoint: UpdateEndpoint{kind: EndpointRepository}, unit: setting.RepositorySettingUnit(setting.HasWiki), want: true},
		{name: "repository setting not in the contract", endpoint: UpdateEndpoint{kind: EndpointRepository}, unit: setting.RepositorySettingUnit(setting.Topics), want: false},
		{name: "the environment itself", endpoint: EnvironmentEndpoint(staging), unit: setting.EnvironmentUnit(staging), want: true},
		{
			name: "setting in the environment whose name differs only in case", endpoint: EnvironmentEndpoint(staging),
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, mustEnvironmentName(t, "Staging")), want: true,
		},
		{
			name: "same setting in another environment", endpoint: EnvironmentEndpoint(staging),
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, mustEnvironmentName(t, "production")), want: false,
		},
		{name: "another environment itself", endpoint: EnvironmentEndpoint(staging), unit: setting.EnvironmentUnit(mustEnvironmentName(t, "production")), want: false},
		{name: "setting in the environment not in the contract", endpoint: EnvironmentEndpoint(staging), unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, staging), want: false},
		{name: "the ruleset itself", endpoint: RulesetDeletionEndpoint(ruleset), unit: setting.RulesetUnit(ruleset), want: true},
		{name: "another ruleset", endpoint: RulesetDeletionEndpoint(ruleset), unit: setting.RulesetUnit(mustRulesetName(t, "release")), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := d.Accepts(tc.endpoint, tc.unit); got != tc.want {
				t.Errorf("Accepts(%v) = %t, want %t", tc.unit, got, tc.want)
			}
		})
	}
}

// TestDefinitions_CheckSentValues は、更新エンドポイントへの送る値が契約に合わなければ止まることを、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki と Issues を受け付けるリポジトリの更新エンドポイントが Issues を必須の項目とし、Environment の更新エンドポイントがデプロイ元制限の方式だけを観測する。
// 要素を加える更新エンドポイントは、二つの要素を同じ設定の二度の送信と区別して確かめるため、二つの設定を受け付ける。
// 拒否するケースは、受理されるケースから条件を一つだけ崩して作る。
//
//trace:checks INV-001
func TestDefinitions_CheckSentValues(t *testing.T) {
	d := Definitions{UpdateEndpointContracts: []UpdateEndpointContract{
		{Endpoint: EndpointRepository, Accepts: []setting.Key{setting.HasWiki, setting.HasIssues}, Required: []setting.Key{setting.HasIssues}, Sends: SentWholeValue},
		{
			Endpoint: EndpointEnvironment, Accepts: []setting.Key{setting.EnvironmentResource, setting.EnvironmentWaitTimer, setting.EnvironmentDeploymentBranchPolicy},
			Observed: []ObservedSetting{{Key: setting.EnvironmentDeploymentBranchPolicy, Part: ObservedDeploymentBranchPolicyMode}, {Key: setting.EnvironmentWaitTimer, Part: ObservedWholeValue}},
			Sends:    SentWholeValue,
		},
		{Endpoint: EndpointEnvironmentDeletion, Accepts: []setting.Key{setting.EnvironmentResource}, Sends: SentWholeValue, Deletes: true},
		{Endpoint: EndpointDeploymentPatternAddition, Accepts: []setting.Key{setting.EnvironmentDeploymentBranchPolicy, setting.EnvironmentWaitTimer}, Sends: SentElementToAdd},
	}}
	staging, production := mustEnvironmentName(t, "staging"), mustEnvironmentName(t, "production")
	repository := UpdateEndpoint{kind: EndpointRepository}
	environment, deletion, addition := EnvironmentEndpoint(staging), EnvironmentDeletionEndpoint(staging), DeploymentPatternAdditionEndpoint(staging)
	send := func(key setting.Key, enabled bool) SentValue {
		return SendValue(setting.RepositorySettingUnit(key), setting.BoolValue(enabled))
	}
	stagingUnit := setting.EnvironmentUnit(staging)
	policy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, staging)
	main := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
	modeOnly := SendValue(policy, setting.DeploymentBranchPolicyValue(setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{})))
	cases := []struct {
		name      string
		endpoint  UpdateEndpoint
		values    []SentValue
		wantPanic bool
	}{
		{name: "setting with the required setting passes", endpoint: repository, values: []SentValue{send(setting.HasWiki, true), send(setting.HasIssues, true)}},
		{name: "presence with a mode without patterns passes", endpoint: environment, values: []SentValue{SendValue(stagingUnit, setting.Present()), modeOnly}},
		{name: "setting in the environment without the environment itself passes", endpoint: environment, values: []SentValue{SendValue(setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, staging), setting.WaitTimerValue(5))}},
		{name: "absence to the deletion passes", endpoint: deletion, values: []SentValue{SendValue(stagingUnit, setting.Absent())}},
		{name: "one element to the endpoint of elements passes", endpoint: addition, values: []SentValue{SendDeploymentPattern(policy, main)}},
		{name: "no value panics", endpoint: environment, values: nil, wantPanic: true},
		{name: "setting not accepted panics", endpoint: repository, values: []SentValue{send(setting.HasWiki, true), send(setting.HasIssues, true), send(setting.AllowAutoMerge, true)}, wantPanic: true},
		{
			name: "setting of another environment panics", endpoint: environment,
			values: []SentValue{SendValue(setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, production), setting.WaitTimerValue(5))}, wantPanic: true,
		},
		{name: "the same setting twice panics", endpoint: repository, values: []SentValue{send(setting.HasWiki, true), send(setting.HasIssues, true), send(setting.HasWiki, false)}, wantPanic: true},
		{
			name: "element to the endpoint of whole values panics", endpoint: environment,
			values: []SentValue{SendDeploymentPattern(setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, staging), main)}, wantPanic: true,
		},
		{name: "whole value to the endpoint of elements panics", endpoint: addition, values: []SentValue{modeOnly}, wantPanic: true},
		{
			name: "two elements to the endpoint of elements panics", endpoint: addition,
			values: []SentValue{SendDeploymentPattern(policy, main), SendDeploymentPattern(setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, staging), main)}, wantPanic: true,
		},
		{name: "values without the required setting panic", endpoint: repository, values: []SentValue{send(setting.HasWiki, true)}, wantPanic: true},
		{name: "absence to an endpoint other than the deletion panics", endpoint: environment, values: []SentValue{SendValue(stagingUnit, setting.Absent()), modeOnly}, wantPanic: true},
		{name: "presence to the deletion panics", endpoint: deletion, values: []SentValue{SendValue(stagingUnit, setting.Present())}, wantPanic: true},
		// Environment の PUT は個別パターンを登録しないため、個別パターンを持つ値を送ると宣言の個別パターンを黙って落とす
		{
			name: "mode with patterns to the endpoint observing only the mode panics", endpoint: environment,
			values:    []SentValue{SendValue(stagingUnit, setting.Present()), SendValue(policy, setting.DeploymentBranchPolicyValue(setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{main})))},
			wantPanic: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if panicked := recover() != nil; panicked != tc.wantPanic {
					t.Errorf("CheckSentValues() panicked = %t, want %t", panicked, tc.wantPanic)
				}
			}()
			d.CheckSentValues(tc.endpoint, tc.values)
		})
	}
}
