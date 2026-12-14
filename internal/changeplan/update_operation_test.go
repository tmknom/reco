package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestUpdateOperation_Unit は、更新操作を示す管理の単位が送る値の先頭の設定で、送る値のない更新操作では止まることを確かめる。
func TestUpdateOperation_Unit(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	productionUnit := setting.EnvironmentUnit(production)
	policyUnit := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production)
	creation := UpdateOperation{
		Endpoint: settingdef.EnvironmentEndpoint(production),
		SentValues: []settingdef.SentValue{
			settingdef.SendValue(productionUnit, setting.Present()),
			settingdef.SendValue(policyUnit, setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll))),
		},
	}
	if got := creation.Unit(); !got.Same(productionUnit) {
		t.Errorf("Unit() = %s, want %s", got.String(), productionUnit.String())
	}

	t.Run("operation without a value to send panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("Unit() did not panic")
			}
		}()
		(UpdateOperation{Endpoint: settingdef.EnvironmentEndpoint(production)}).Unit()
	})
}

// TestUpdateOperation_ReflectsAfterProcessing は、設定の定義の事実で、Default setup の解析する言語を送る更新操作が当たり、状態だけを送る更新操作が当たらないことを確かめる
// (Security の設計の更新方式)。規則は TestReflectsAfterProcessing が確かめる。
func TestUpdateOperation_ReflectsAfterProcessing(t *testing.T) {
	endpoint := settingdef.All().UpdateEndpointOf(setting.DefaultSetupState)
	state := settingdef.SendValue(setting.RepositorySettingUnit(setting.DefaultSetupState), setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))
	languages := settingdef.SendValue(setting.RepositorySettingUnit(setting.DefaultSetupLanguages), setting.CodeScanningLanguagesValue([]string{"go"}))
	if (UpdateOperation{Endpoint: endpoint, SentValues: []settingdef.SentValue{state}}).ReflectsAfterProcessing() {
		t.Error("ReflectsAfterProcessing() of the state alone = true, want false")
	}
	if !(UpdateOperation{Endpoint: endpoint, SentValues: []settingdef.SentValue{state, languages}}).ReflectsAfterProcessing() {
		t.Error("ReflectsAfterProcessing() of the state with languages = false, want true")
	}
}

// TestReflectsAfterProcessing は、送る値に、更新エンドポイントの契約が受け付けたあとも処理を続けるとする設定が一つでもある更新操作だけが、
// GitHub が受け付けたあとの処理を終えるまで取得の結果に値を反映しない更新操作に当たることを、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki と Issues を受け付ける更新エンドポイントが、Wiki を受け付けたあとも処理を続ける。
func TestReflectsAfterProcessing(t *testing.T) {
	definitions := settingdef.Definitions{UpdateEndpointContracts: []settingdef.UpdateEndpointContract{
		{Endpoint: settingdef.EndpointRepository, Accepts: []setting.Key{setting.HasWiki, setting.HasIssues}, ProcessedAfterAcceptance: []setting.Key{setting.HasWiki}, Sends: settingdef.SentWholeValue},
	}}
	wiki := settingdef.SendValue(setting.RepositorySettingUnit(setting.HasWiki), setting.BoolValue(true))
	issues := settingdef.SendValue(setting.RepositorySettingUnit(setting.HasIssues), setting.BoolValue(true))
	cases := []struct {
		name string
		sent []settingdef.SentValue
		want bool
	}{
		{name: "the processed setting alone awaits the processing", sent: []settingdef.SentValue{wiki}, want: true},
		{name: "the processed setting after another setting awaits the processing", sent: []settingdef.SentValue{issues, wiki}, want: true},
		{name: "another setting of the same endpoint alone is reflected at once", sent: []settingdef.SentValue{issues}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			operation := UpdateOperation{Endpoint: definitions.UpdateEndpointOf(setting.HasIssues), SentValues: tc.sent}
			if got := reflectsAfterProcessing(operation, definitions); got != tc.want {
				t.Errorf("reflectsAfterProcessing() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestOperationOf は、一つの設定の値を送る更新操作の基準を、自身の基準、副作用の基準、更新の前提の基準の順に載せることを、テスト用の事実で確かめる。
// テスト用の事実は、Wiki の更新は Issues が有効でないと成功を応答して反映されず (期待値が有効のときだけ)、Projects が有効でないと拒否される。
// 参照の基準は、デフォルトブランチの期待値がブランチと Environment の両方を参照するテスト用の事実で確かめる。
// どちらの設定も、必須の項目を持たない一つの更新エンドポイントが受け付ける。送る値の規則は TestSentValuesOf が確かめる。
func TestOperationOf(t *testing.T) {
	enabled := setting.BoolValue(true)
	contracts := []settingdef.UpdateEndpointContract{
		{Endpoint: settingdef.EndpointRepository, Accepts: []setting.Key{setting.HasWiki, setting.DefaultBranch}, Sends: settingdef.SentWholeValue},
	}
	definitions := settingdef.Definitions{
		UpdatePrerequisites: []settingdef.UpdatePrerequisite{
			settingdef.UnchangedWithout(setting.HasWiki, setting.HasIssues, enabled).OnlyWhenDesired(enabled),
			settingdef.RejectedWithout(setting.HasWiki, setting.HasProjects, settingdef.RequiresValue(enabled), 422),
		},
		UpdateEndpointContracts: contracts,
	}
	wikiUnit := setting.RepositorySettingUnit(setting.HasWiki)
	plan := func(desired bool) SettingPlan {
		return SettingPlan{Unit: wikiUnit, Observed: observation.Observed(setting.BoolValue(!desired)), Desired: setting.BoolValue(desired), Judgment: MismatchJudgment(Applicable())}
	}
	own := func(observed bool) PreconditionBasis {
		return PreconditionBasis{Unit: wikiUnit, AnticipatedValue: AnticipateValue(setting.BoolValue(observed))}
	}
	cases := []struct {
		name string
		in   SettingPlan
		want []PreconditionBasis
	}{
		{
			name: "enabling anticipates the prerequisite whose response is not a rejection after its own value",
			in:   plan(true),
			want: []PreconditionBasis{own(false), {Unit: setting.RepositorySettingUnit(setting.HasIssues), AnticipatedValue: AnticipateValue(enabled)}},
		},
		{name: "disabling does not anticipate the prerequisite required only for enabling", in: plan(false), want: []PreconditionBasis{own(true)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := UpdateOperation{Endpoint: definitions.UpdateEndpointOf(setting.DefaultBranch), SentValues: []settingdef.SentValue{settingdef.SendValue(wikiUnit, tc.in.Desired)}, PreconditionBases: tc.want}
			if got := operationOf(tc.in, definitions); !reflect.DeepEqual(got, want) {
				t.Errorf("operationOf() = %+v, want %+v", got, want)
			}
		})
	}

	t.Run("branch reference anticipates the existence of the desired branch on its own basis", func(t *testing.T) {
		branchDefinitions := settingdef.Definitions{References: []settingdef.Reference{
			settingdef.ReferenceToBranch(setting.DefaultBranch, setting.Value.DefaultBranch),
			settingdef.ReferenceToEnvironments(setting.DefaultBranch, func(setting.Value) []string { return []string{"production"} }, settingdef.NoteOIDCSubjectChanged),
		}, UpdateEndpointContracts: contracts}
		unit := setting.RepositorySettingUnit(setting.DefaultBranch)
		in := SettingPlan{Unit: unit, Observed: observation.Observed(setting.DefaultBranchValue("main")), Desired: setting.DefaultBranchValue("develop"), Judgment: MismatchJudgment(Applicable())}
		want := []PreconditionBasis{{Unit: unit, AnticipatedValue: AnticipateValue(setting.DefaultBranchValue("main")), AnticipatedExistingBranch: "develop"}}
		if got := operationOf(in, branchDefinitions).PreconditionBases; !reflect.DeepEqual(got, want) {
			t.Errorf("operationOf().PreconditionBases = %+v, want %+v", got, want)
		}
	})
}

// TestAnticipatesOwnValue は、自身の基準を載せるかの一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki と Projects は Actions が有効のあいだだけ観測でき、Projects の期待値は Actions の有効を含む。
// 観測不能の理由は観測が作れる上位の設定 (Actions の有効状態と Default setup の状態) で作る。
func TestAnticipatesOwnValue(t *testing.T) {
	enabled := settingdef.RequiresValue(setting.BoolValue(true))
	definitions := settingdef.Definitions{
		UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{
			settingdef.KeptOutside(setting.HasWiki, setting.ActionsEnabled, enabled),
			settingdef.KeptOutside(setting.HasProjects, setting.ActionsEnabled, enabled),
		},
		ImpliedStates: []settingdef.ImpliedState{{Setting: setting.HasProjects, Implied: setting.ActionsEnabled, Value: setting.BoolValue(true)}},
	}
	plan := func(key setting.Key, observed observation.SettingObservation[setting.Value]) SettingPlan {
		result := Mismatch
		if _, ok := observed.Value(); !ok {
			result = NotComparable
		}
		return SettingPlan{Unit: setting.RepositorySettingUnit(key), Observed: observed, Judgment: judgmentOf(result)}
	}
	unavailable := observation.Unavailable[setting.Value]
	cases := []struct {
		name string
		in   SettingPlan
		want bool
	}{
		{name: "mismatch anticipates its own value", in: plan(setting.HasWiki, observation.Observed(setting.BoolValue(false))), want: true},
		{
			name: "not comparable because of a retrieval condition resolved by a preceding change does not anticipate its own value",
			in:   plan(setting.HasWiki, unavailable(observation.UpperSettingState(setting.ActionsEnabled))), want: false,
		},
		{
			name: "not comparable because of a retrieval condition resolved by its own desired value anticipates its own value",
			in:   plan(setting.HasProjects, unavailable(observation.UpperSettingState(setting.ActionsEnabled))), want: true,
		},
		{name: "not comparable for an unverifiable reason anticipates its own value", in: plan(setting.HasWiki, unavailable(observation.UnverifiableNotReturned)), want: true},
		{name: "not comparable because of an upper setting outside its chain anticipates its own value", in: plan(setting.HasWiki, unavailable(observation.UpperSettingState(setting.DefaultSetupState))), want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := anticipatesOwnValue(tc.in, definitions); got != tc.want {
				t.Errorf("anticipatesOwnValue() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestSentValuesOf は、送る値の一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki、Issues、Projects を受け付ける更新エンドポイントが Issues を必須の項目とし、Projects の期待値が Issues の有効を含む。
// 必須の項目を持たない更新エンドポイントは、自動マージと Squash マージと Rebase マージを受け付け、自動マージの期待値が Squash マージの有効を含む。
//
//trace:checks INV-001
func TestSentValuesOf(t *testing.T) {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	definitions := settingdef.Definitions{
		ImpliedStates: []settingdef.ImpliedState{
			{Setting: setting.HasProjects, Implied: setting.HasIssues, Value: enabled},
			{Setting: setting.AllowAutoMerge, Implied: setting.AllowSquashMerge, Value: enabled},
		},
		UpdateEndpointContracts: []settingdef.UpdateEndpointContract{
			{Endpoint: settingdef.EndpointRepository, Accepts: []setting.Key{setting.HasWiki, setting.HasIssues, setting.HasProjects}, Required: []setting.Key{setting.HasIssues}, Sends: settingdef.SentWholeValue},
			{Endpoint: settingdef.EndpointTopics, Accepts: []setting.Key{setting.AllowAutoMerge, setting.AllowSquashMerge, setting.AllowRebaseMerge}, Sends: settingdef.SentWholeValue},
		},
	}
	unit := setting.RepositorySettingUnit
	managed := func(key setting.Key, desired setting.Value) configuration.ManagedSetting {
		return configuration.ManagedSetting{Unit: unit(key), Desired: desired}
	}
	issuesAnticipated := func(v setting.Value) PreconditionBasis {
		return PreconditionBasis{Unit: unit(setting.HasIssues), AnticipatedValue: AnticipateValue(v)}
	}
	cases := []struct {
		name    string
		changed []configuration.ManagedSetting
		bases   []PreconditionBasis
		want    []settingdef.SentValue
	}{
		{
			name:    "desired values of the changed settings are sent in the plan order",
			changed: []configuration.ManagedSetting{managed(setting.AllowRebaseMerge, disabled), managed(setting.AllowSquashMerge, enabled)},
			want:    []settingdef.SentValue{settingdef.SendValue(unit(setting.AllowRebaseMerge), disabled), settingdef.SendValue(unit(setting.AllowSquashMerge), enabled)},
		},
		{
			name:    "state implied by a desired value follows the changed settings",
			changed: []configuration.ManagedSetting{managed(setting.AllowAutoMerge, enabled), managed(setting.AllowRebaseMerge, disabled)},
			want: []settingdef.SentValue{
				settingdef.SendValue(unit(setting.AllowAutoMerge), enabled), settingdef.SendValue(unit(setting.AllowRebaseMerge), disabled), settingdef.SendValue(unit(setting.AllowSquashMerge), enabled),
			},
		},
		{
			name:    "implied state already among the changed settings is not sent again",
			changed: []configuration.ManagedSetting{managed(setting.AllowSquashMerge, enabled), managed(setting.AllowAutoMerge, enabled)},
			want:    []settingdef.SentValue{settingdef.SendValue(unit(setting.AllowSquashMerge), enabled), settingdef.SendValue(unit(setting.AllowAutoMerge), enabled)},
		},
		{
			name:    "required setting not sent is sent with the value anticipated by the basis",
			changed: []configuration.ManagedSetting{managed(setting.HasWiki, disabled)},
			bases:   []PreconditionBasis{{Unit: unit(setting.HasWiki), AnticipatedValue: AnticipateValue(enabled)}, issuesAnticipated(enabled)},
			want:    []settingdef.SentValue{settingdef.SendValue(unit(setting.HasWiki), disabled), settingdef.SendValue(unit(setting.HasIssues), enabled)},
		},
		{
			// 固定の値ではなく、変更前提で確かめる値と同じ値を送る
			name:    "required setting is sent with the anticipated value even when it is disabled",
			changed: []configuration.ManagedSetting{managed(setting.HasWiki, enabled)},
			bases:   []PreconditionBasis{issuesAnticipated(disabled)},
			want:    []settingdef.SentValue{settingdef.SendValue(unit(setting.HasWiki), enabled), settingdef.SendValue(unit(setting.HasIssues), disabled)},
		},
		{
			name:    "required setting among the changed settings is not sent again",
			changed: []configuration.ManagedSetting{managed(setting.HasIssues, disabled)},
			bases:   []PreconditionBasis{issuesAnticipated(enabled)},
			want:    []settingdef.SentValue{settingdef.SendValue(unit(setting.HasIssues), disabled)},
		},
		{
			name:    "required setting implied by a desired value is sent with the implied value without a basis",
			changed: []configuration.ManagedSetting{managed(setting.HasProjects, enabled)},
			want:    []settingdef.SentValue{settingdef.SendValue(unit(setting.HasProjects), enabled), settingdef.SendValue(unit(setting.HasIssues), enabled)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			endpoint := definitions.UpdateEndpointOf(tc.changed[0].Unit.Key())
			if got := sentValuesOf(tc.changed, tc.bases, endpoint, definitions); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("sentValuesOf() = %+v, want %+v", got, tc.want)
			}
		})
	}

	// 基準のない必須の項目は、送る値を決められず、変更前提で確かめない値を送ることになるため止まる
	panics := []struct {
		name  string
		bases []PreconditionBasis
	}{
		{name: "required setting without a basis panics", bases: []PreconditionBasis{{Unit: unit(setting.HasWiki), AnticipatedValue: AnticipateValue(enabled)}}},
		{
			name:  "required setting whose basis anticipates no value panics",
			bases: []PreconditionBasis{{Unit: unit(setting.HasIssues), AnticipatedValue: AnticipateUnchanged(observation.Unavailable[setting.Value](observation.UnverifiableNotReturned))}},
		},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("sentValuesOf() did not panic")
				}
			}()
			sentValuesOf([]configuration.ManagedSetting{managed(setting.HasWiki, enabled)}, tc.bases, definitions.UpdateEndpointOf(setting.HasWiki), definitions)
		})
	}
}
