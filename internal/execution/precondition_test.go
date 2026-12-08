package execution

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestMatchesAnticipatedValue は、承認時に予定した値と更新直前の設定の観測結果が同じかの規則を確かめる。
//
//trace:checks INV-001 INV-004 FR-010
func TestMatchesAnticipatedValue(t *testing.T) {
	disabled := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))
	notInUse := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.AllowedActions))
	criteria := func(patterns ...string) setting.Value {
		return setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{PatternsAllowed: patterns})
	}
	cases := []struct {
		name        string
		anticipated changeplan.AnticipatedValue
		current     observation.SettingObservation[setting.Value]
		want        bool
	}{
		{name: "unavailable for the same reason is the same", anticipated: changeplan.AnticipateUnchanged(disabled), current: disabled, want: true},
		{name: "unavailable for another reason differs", anticipated: changeplan.AnticipateUnchanged(disabled), current: notInUse, want: false},
		{name: "observed value where unavailable was approved differs", anticipated: changeplan.AnticipateUnchanged(disabled), current: observation.Observed(criteria("a/*")), want: false},
		{name: "unavailable where a value was approved differs", anticipated: changeplan.AnticipateValue(criteria("a/*")), current: disabled, want: false},
		{name: "another observed value differs", anticipated: changeplan.AnticipateValue(criteria("a/*")), current: observation.Observed(criteria("b/*")), want: false},
		{name: "observed values differing only in the order of patterns are the same", anticipated: changeplan.AnticipateValue(criteria("a/*", "b/*")), current: observation.Observed(criteria("b/*", "a/*")), want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchesAnticipatedValue(tc.anticipated, tc.current); got != tc.want {
				t.Errorf("matchesAnticipatedValue() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestPreconditionConstructors は、関係する現在値の変化が変わっていた設定を伴い、確認不能が error のない失敗を受け付けないことを確かめる。
//
//trace:checks FR-010
func TestPreconditionConstructors(t *testing.T) {
	t.Run("current value change carries the changed setting", func(t *testing.T) {
		unit := setting.RepositorySettingUnit(setting.AllowAutoMerge)
		if got := ChangedPrecondition(unit); got.outcome != PreconditionCurrentValueChanged || got.changedSetting != unit {
			t.Errorf("ChangedPrecondition() = %v, %v, want %v, %v", got.outcome, got.changedSetting, PreconditionCurrentValueChanged, unit)
		}
	})

	// 要求の失敗の種類を示せない確認不能を記録しない
	t.Run("unconfirmed precondition without the error of the failed operation panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("UnconfirmedPrecondition() did not panic")
			}
		}()
		UnconfirmedPrecondition(OperationFailure{interrupted: true})
	})

	// 区別ごとに伴うものだけを読め、ほかの区別では読めない
	t.Run("each constructor carries only its own accompanying fact", func(t *testing.T) {
		unit := setting.RepositorySettingUnit(setting.AllowAutoMerge)
		failure := OperationFailure{err: observation.ErrUnexpectedResponse}
		cases := []struct {
			name             string
			check            PreconditionCheck
			wantOutcome      PreconditionOutcome
			wantChanged      setting.Unit
			wantAbsentBranch string
			wantFailure      OperationFailure
		}{
			{name: "held", check: HeldPrecondition(), wantOutcome: PreconditionHeld},
			{name: "identity mismatch", check: IdentityMismatchedPrecondition(), wantOutcome: PreconditionIdentityMismatch},
			{name: "current value change", check: ChangedPrecondition(unit), wantOutcome: PreconditionCurrentValueChanged, wantChanged: unit},
			{name: "absent declared branch", check: DeclaredBranchAbsentPrecondition("release"), wantOutcome: PreconditionDeclaredBranchAbsent, wantAbsentBranch: "release"},
			{name: "unconfirmed", check: UnconfirmedPrecondition(failure), wantOutcome: PreconditionUnconfirmed, wantFailure: failure},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if tc.check.Outcome() != tc.wantOutcome || tc.check.ChangedSetting() != tc.wantChanged || tc.check.AbsentBranch() != tc.wantAbsentBranch || tc.check.OperationFailure() != tc.wantFailure {
					t.Errorf("Outcome(), ChangedSetting(), AbsentBranch(), OperationFailure() = %v, %v, %q, %v, want %v, %v, %q, %v",
						tc.check.Outcome(), tc.check.ChangedSetting(), tc.check.AbsentBranch(), tc.check.OperationFailure(), tc.wantOutcome, tc.wantChanged, tc.wantAbsentBranch, tc.wantFailure)
				}
			})
		}
	})
}

//trace:checks INV-001 INV-004 FR-010
func TestCheckPrecondition(t *testing.T) {
	operation := allowAutoMergeChange().Operations[0]
	cases := []struct {
		name        string
		observed    observation.Result
		want        PreconditionOutcome
		wantChanged setting.Key
	}{
		{
			name:     "same identity and current value hold",
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), boolSetting(setting.AllowAutoMerge, false)),
			want:     PreconditionHeld,
		},
		{
			name:     "changed value of another setting alone holds",
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), boolSetting(setting.AllowAutoMerge, false), boolSetting(setting.DeleteBranchOnMerge, true)),
			want:     PreconditionHeld,
		},
		{
			name:     "different ID alone is an identity mismatch",
			observed: observationtest.ResultOf(observationtest.RepositoryID(2), boolSetting(setting.AllowAutoMerge, false)),
			want:     PreconditionIdentityMismatch,
		},
		{
			name:        "changed current value alone is a current value change of the setting even if it equals the desired value",
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), boolSetting(setting.AllowAutoMerge, true)),
			want:        PreconditionCurrentValueChanged,
			wantChanged: setting.AllowAutoMerge,
		},
		{
			name:     "different ID and current value is an identity mismatch",
			observed: observationtest.ResultOf(observationtest.RepositoryID(2), boolSetting(setting.AllowAutoMerge, true)),
			want:     PreconditionIdentityMismatch,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkPrecondition(1, operation, tc.observed, createdEnvironmentBases{}); got.outcome != tc.want || got.changedSetting != setting.RepositorySettingUnit(tc.wantChanged) {
				t.Errorf("checkPrecondition() = %v, %q, want %v, %q", got.outcome, got.changedSetting.Key(), tc.want, tc.wantChanged)
			}
		})
	}

	// デフォルトブランチの変更は、計画時の観測値に加えて、宣言したブランチの存在を確かめる
	branchCases := []struct {
		name        string
		observed    observation.Result
		want        PreconditionOutcome
		wantChanged setting.Key
		wantBranch  string
	}{
		{
			name:     "default branch unchanged with the declared branch existing holds",
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("main")), observationtest.NamedBranch("develop", true)),
			want:     PreconditionHeld,
		},
		{
			name:     "declared branch deleted after the approval is an absent declared branch",
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("main")), observationtest.NamedBranch("develop", false)),
			want:     PreconditionDeclaredBranchAbsent, wantBranch: "develop",
		},
		{
			// 宣言したブランチと同じ名前に変わっていれば存在を読まないため、存在より先に現在値を比べる
			name:        "default branch changed to the declared branch is a current value change",
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("develop"))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: setting.DefaultBranch,
		},
	}
	for _, tc := range branchCases {
		t.Run(tc.name, func(t *testing.T) {
			got := checkPrecondition(1, defaultBranchChange("main", "develop").Operations[0], tc.observed, createdEnvironmentBases{})
			if got.outcome != tc.want || got.changedSetting != setting.RepositorySettingUnit(tc.wantChanged) || got.absentBranch != tc.wantBranch {
				t.Errorf("checkPrecondition() = %v, %q, %q, want %v, %q, %q", got.outcome, got.changedSetting.Key(), got.absentBranch, tc.want, tc.wantChanged, tc.wantBranch)
			}
		})
	}

	// 変更前提の基準が複数並ぶ変更と、承認時に予定した値が観測不能の変更。値の比べ方は TestMatchesAnticipatedValue が確かめる
	actionsCases := []struct {
		name   string
		change changeplan.LogicalChange
		// index は、確かめる更新操作の change.Operations の添字。
		index       int
		observed    observationtest.Option
		want        PreconditionOutcome
		wantChanged setting.Key
	}{
		{
			// 2つ目がすべて上書きする3項目は基準に並ばないため、GitHub が戻した値でも成立する
			name:     "second update to selected holds with the policy selected and the criteria GitHub set back",
			change:   toSelectedChange(),
			index:    1,
			observed: actionsSelecting(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{}}),
			want:     PreconditionHeld,
		},
		{
			name:        "second update to selected with the policy not selected is a current value change of allowed_actions",
			change:      toSelectedChange(),
			index:       1,
			observed:    actionsAllowing(setting.AllowedActionsLocalOnly, false),
			want:        PreconditionCurrentValueChanged,
			wantChanged: setting.AllowedActions,
		},
		{
			name:        "selected to all with criteria other than shown before approval is a current value change of selected_actions",
			change:      selectedToAllChange(),
			observed:    actionsSelecting(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"a/*", "b/*", "c/*"}}),
			want:        PreconditionCurrentValueChanged,
			wantChanged: setting.SelectedActions,
		},
		{
			name:        "selected to all with the policy no longer selected is a current value change of allowed_actions",
			change:      selectedToAllChange(),
			observed:    actionsAllowing(setting.AllowedActionsLocalOnly, false),
			want:        PreconditionCurrentValueChanged,
			wantChanged: setting.AllowedActions,
		},
		{
			name:     "enabling actions holds while actions is still disabled",
			change:   enableActionsChange(),
			observed: observationtest.ActionsDisabled(),
			want:     PreconditionHeld,
		},
	}
	for _, tc := range actionsCases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), tc.observed)
			if got := checkPrecondition(1, tc.change.Operations[tc.index], observed, createdEnvironmentBases{}); got.outcome != tc.want || got.changedSetting != setting.RepositorySettingUnit(tc.wantChanged) {
				t.Errorf("checkPrecondition() = %v, %q, want %v, %q", got.outcome, got.changedSetting.Key(), tc.want, tc.wantChanged)
			}
		})
	}

	t.Run("update operation without precondition bases panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("checkPrecondition() did not panic")
			}
		}()
		empty := changeplan.UpdateOperation{
			Endpoint:   settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			SentValues: []settingdef.SentValue{settingdef.SendValue(setting.RepositorySettingUnit(setting.AllowAutoMerge), setting.BoolValue(true))},
		}
		checkPrecondition(1, empty, observationtest.ResultOf(observationtest.RepositoryID(1)), createdEnvironmentBases{})
	})
}

// TestPrecedingUpdateNotReflected は、後続の更新操作の直前の観測が、先行する更新操作の直前の状態のままかの規則を確かめる。
// 真のときだけ反映の遅れの可能性として観測し直すため、偽の側に倒れる形を確かめる。
//
//trace:checks INV-004 INV-005
func TestPrecedingUpdateNotReflected(t *testing.T) {
	cases := []struct {
		name     string
		change   changeplan.LogicalChange
		index    int
		observed observationtest.Option
		want     bool
	}{
		{
			name:     "first update has no preceding update even if the observation is the value before it",
			change:   toSelectedChange(),
			index:    0,
			observed: actionsAllowing(setting.AllowedActionsLocalOnly, false),
			want:     false,
		},
		{
			name:     "policy still local_only as before the first update is not reflected",
			change:   toSelectedChange(),
			index:    1,
			observed: actionsAllowing(setting.AllowedActionsLocalOnly, false),
			want:     true,
		},
		{
			name:     "actions still disabled as before the first update is not reflected",
			change:   enableSelectedChange(),
			index:    1,
			observed: observationtest.ActionsDisabled(),
			want:     true,
		},
		{
			name:     "policy selected is reflected",
			change:   toSelectedChange(),
			index:    1,
			observed: actionsSelecting(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{}}),
			want:     false,
		},
		{
			name:     "policy neither the value before the first update nor selected is not a delay",
			change:   toSelectedChange(),
			index:    1,
			observed: actionsAllowing(setting.AllowedActionsAll, false),
			want:     false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), tc.observed)
			if got := precedingUpdateNotReflected(1, tc.change.Operations[:tc.index], observed, createdEnvironmentBases{}); got != tc.want {
				t.Errorf("precedingUpdateNotReflected() = %v, want %v", got, tc.want)
			}
		})
	}

	main, feature := branchPattern("main"), branchPattern("feature/*")
	environmentCases := []struct {
		name         string
		change       changeplan.LogicalChange
		index        int
		environments observationtest.Option
		want         bool
	}{
		{
			name:         "pattern addition with the set still as before the preceding removal is not reflected",
			change:       deploymentPatternsChange(t, "staging", selectedEnvironment(7, "Staging", []setting.DeploymentPattern{main, feature}, 10, 11), selectedPolicy(main, branchPattern("release/*"))),
			index:        1,
			environments: observationtest.Environments(selectedEnvironment(7, "Staging", []setting.DeploymentPattern{main, feature}, 10, 11)),
			want:         true,
		},
		{
			name:         "pattern addition after a creation with the environment still absent is not reflected",
			change:       creationWithPatternsChange(t, "production", selectedPolicy(main)),
			index:        1,
			environments: observationtest.Environments(),
			want:         true,
		},
	}
	for _, tc := range environmentCases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), tc.environments)
			if got := precedingUpdateNotReflected(1, tc.change.Operations[:tc.index], observed, createdEnvironmentBases{}); got != tc.want {
				t.Errorf("precedingUpdateNotReflected() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestMatchesPreconditionBasis_EnvironmentExistence は、承認時に予定した Environment の存在と同一性の基準が、更新直前の観測と同じかの規則を確かめる。
//
//trace:checks INV-001 INV-004 FR-010
func TestMatchesPreconditionBasis_EnvironmentExistence(t *testing.T) {
	name := mustEnvironmentName(t, "production")
	unit := setting.EnvironmentUnit(name)
	lookup := func(existing ...observation.Environment) observation.EnvironmentObservation {
		return observation.Environments{Existing: existing}.Lookup(name)
	}
	absentBasis := changeplan.PreconditionBasis{Unit: unit, AnticipatedValue: changeplan.AnticipateValue(setting.Absent())}
	approvedBasis := changeplan.PreconditionBasis{Unit: unit, AnticipatedValue: changeplan.AnticipateValue(setting.Present()), EnvironmentIdentityBasis: changeplan.ObservedEnvironmentIdentityBasis(7)}
	createdBasis := changeplan.PreconditionBasis{Unit: unit, AnticipatedValue: changeplan.AnticipateValue(setting.Present()), EnvironmentIdentityBasis: changeplan.CreatedByPrecedingOperation()}
	approved := observedEnvironment(7, "production", setting.DeploymentBranchPolicyAll)
	undetermined := observedEnvironment(9, "prodüction", setting.DeploymentBranchPolicyAll)
	createdBase := createdEnvironmentBases{inChange: lookup(observedEnvironment(8, "production", setting.DeploymentBranchPolicySelected))}
	createdByChangeBasis := changeplan.PreconditionBasis{Unit: unit, AnticipatedValue: changeplan.AnticipateValue(setting.Present()), EnvironmentIdentityBasis: changeplan.CreatedByPrecedingChange()}
	createdByChange := createdEnvironmentsOf(observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll))
	cases := []struct {
		name    string
		basis   changeplan.PreconditionBasis
		current []observation.Environment
		created createdEnvironmentBases
		want    bool
	}{
		{name: "absent at approval and still absent is the same", basis: absentBasis, current: []observation.Environment{observedEnvironment(9, "staging", setting.DeploymentBranchPolicyAll)}, want: true},
		{name: "absent at approval and existing now differs", basis: absentBasis, current: []observation.Environment{approved}, want: false},
		{name: "absent at approval and existence unknown now differs", basis: absentBasis, current: []observation.Environment{undetermined}, want: false},
		{
			name: "existing with the same ID is the same even if the spelling and the mode differ", basis: approvedBasis,
			current: []observation.Environment{observedEnvironment(7, "PRODUCTION", setting.DeploymentBranchPolicyProtectedBranches)}, want: true,
		},
		{name: "existing with another ID differs", basis: approvedBasis, current: []observation.Environment{observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll)}, want: false},
		{name: "existing at approval and absent now differs", basis: approvedBasis, want: false},
		{name: "created without a base ID yet is as expected when it exists", basis: createdBasis, current: []observation.Environment{observedEnvironment(8, "production", setting.DeploymentBranchPolicySelected)}, want: true},
		{
			name: "created with an ID other than the base is not as expected", basis: createdBasis, created: createdBase,
			current: []observation.Environment{observedEnvironment(9, "production", setting.DeploymentBranchPolicySelected)}, want: false,
		},
		{
			name: "created with the base ID is as expected", basis: createdBasis, created: createdBase,
			current: []observation.Environment{observedEnvironment(8, "Production", setting.DeploymentBranchPolicyAll)}, want: true,
		},
		{
			name: "created by a preceding change with the ID read after its creation is as expected", basis: createdByChangeBasis, created: createdByChange,
			current: []observation.Environment{observedEnvironment(8, "Production", setting.DeploymentBranchPolicyProtectedBranches)}, want: true,
		},
		{
			// 作り直された Environment も作成直後の値を持つため、ID でだけ見分けられる
			name: "created by a preceding change and recreated with another ID is not as expected", basis: createdByChangeBasis, created: createdByChange,
			current: []observation.Environment{observedEnvironment(9, "production", setting.DeploymentBranchPolicyAll)}, want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(tc.current...))
			if got := matchesPreconditionBasis(tc.basis, observed, tc.created); got != tc.want {
				t.Errorf("matchesPreconditionBasis() = %v, want %v", got, tc.want)
			}
		})
	}

	// changeplan が作らない基準。承認の前に適用不能として止める観測不能と、同一性の基準のない存在は、更新直前の観測によらず不変条件の破れとして止める。
	// 更新直前の観測を、基準を受け付けたときに成立する側の形にして、比べた結果で隠れないことを確かめる
	panicCases := []struct {
		name    string
		basis   changeplan.PreconditionBasis
		current []observation.Environment
	}{
		{
			name:    "existence unknown at approval panics even if still unknown",
			basis:   changeplan.PreconditionBasis{Unit: unit, AnticipatedValue: changeplan.AnticipateUnchanged(observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown))},
			current: []observation.Environment{undetermined},
		},
		{name: "zero value at approval panics even if the environment exists", basis: changeplan.PreconditionBasis{Unit: unit}, current: []observation.Environment{approved}},
		{name: "existing at approval without an identity panics even if absent now", basis: changeplan.PreconditionBasis{Unit: unit, AnticipatedValue: changeplan.AnticipateValue(setting.Present())}},
		{
			// 作成した Environment の基準として受け付けると、失われるものを比べずに削除し得る
			name: "loss shown at approval without an ID panics even if the created environment exists",
			basis: func() changeplan.PreconditionBasis {
				b := createdBasis
				b.AnticipatedEnvironmentDeletionLoss = &changeplan.EnvironmentDeletionLoss{}
				return b
			}(),
			current: []observation.Environment{approved},
		},
		{
			name: "loss shown at approval with absence panics even if still absent",
			basis: func() changeplan.PreconditionBasis {
				b := absentBasis
				b.AnticipatedEnvironmentDeletionLoss = &changeplan.EnvironmentDeletionLoss{}
				return b
			}(),
		},
		{
			// 先行する論理的な設定変更が完了しなければ後続は開始しないため、基準のない形を受け付けると ID を比べずに更新し得る
			name:    "created by a preceding change that recorded no environment panics even if the environment exists",
			basis:   createdByChangeBasis,
			current: []observation.Environment{approved},
		},
	}
	for _, tc := range panicCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("matchesPreconditionBasis() did not panic")
				}
			}()
			matchesPreconditionBasis(tc.basis, observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(tc.current...)), createdEnvironmentBases{})
		})
	}
}

// TestMatchesAnticipatedEnvironmentDeletionLoss は、承認の前に示した削除で失われるもの（失われる値、変数の一覧、Secret の一覧）が、更新直前に引いた Environment と同じかの規則を確かめる。
// 失われる値の項目ごとの比べ方は setting の EnvironmentDeletedValue.Equal、観測不能の理由の導き方は github の Environment.DeletedValue が確かめる。
//
//trace:checks INV-001 INV-004 FR-010
func TestMatchesAnticipatedEnvironmentDeletionLoss(t *testing.T) {
	region := observation.Variable{Name: "REGION", Value: "ap-northeast-1"}
	tier := observation.Variable{Name: "TIER", Value: "1"}
	deployKey := observation.EnvironmentSecret{Name: "DEPLOY_KEY", UpdatedAt: "2026-01-01T00:00:00Z"}
	token := observation.EnvironmentSecret{Name: "TOKEN", UpdatedAt: "2026-01-02T00:00:00Z"}
	// with は、承認時の観測 deletableEnvironment を change で一か所だけ変えた現在の観測を作る
	with := func(change func(e observation.Environment) observation.Environment) observation.Environment {
		return change(deletableEnvironment(7, "production"))
	}
	// empty は、変数も Secret もない以外は deletableEnvironment と同じ観測
	empty := func() observation.Environment {
		return deletableEnvironment(7, "production").WithVariables(variables()).WithSecrets(observation.EnvironmentSecrets{})
	}
	secrets := func(existing ...observation.EnvironmentSecret) observation.EnvironmentSecrets {
		return observation.EnvironmentSecrets{Existing: existing}
	}
	cases := []struct {
		name     string
		approved observation.Environment
		current  observation.Environment
		want     bool
	}{
		{name: "same loss is the same", approved: deletableEnvironment(7, "production"), current: deletableEnvironment(7, "production"), want: true},
		{
			name: "variables and secrets differing only in order are the same", approved: deletableEnvironment(7, "production"),
			current: with(func(e observation.Environment) observation.Environment {
				return e.WithVariables(variables(tier, region)).WithSecrets(secrets(token, deployKey))
			}), want: true,
		},
		{
			name: "changed wait timer differs", approved: deletableEnvironment(7, "production"),
			current: with(func(e observation.Environment) observation.Environment {
				e.Protection.WaitTimer = observation.Observed(31)
				return e
			}), want: false,
		},
		{
			// 承認のあとに知らない種類の保護ルールが現れた Environment は、失われる値を示せないため、同じとしない
			name: "deleted value that became unavailable differs", approved: deletableEnvironment(7, "production"),
			current: with(func(e observation.Environment) observation.Environment {
				e.UninterpretedProtectionRules = []observation.UninterpretedPart{{Kind: observation.UninterpretedProtectionRuleType, Name: "custom"}}
				return e
			}),
			want: false,
		},
		{
			name: "added variable differs", approved: deletableEnvironment(7, "production"),
			current: with(func(e observation.Environment) observation.Environment {
				return e.WithVariables(variables(region, tier, observation.Variable{Name: "ZONE", Value: "a"}))
			}),
			want: false,
		},
		{name: "removed variable differs", approved: deletableEnvironment(7, "production"), current: with(func(e observation.Environment) observation.Environment { return e.WithVariables(variables(region)) }), want: false},
		{
			// 件数は同じで、予定した変数の一つが別の名前に置き換わった
			name: "variable replaced by another name differs", approved: deletableEnvironment(7, "production"),
			current: with(func(e observation.Environment) observation.Environment {
				return e.WithVariables(variables(region, observation.Variable{Name: "ZONE", Value: "1"}))
			}), want: false,
		},
		{
			name: "variable with a changed value differs", approved: deletableEnvironment(7, "production"),
			current: with(func(e observation.Environment) observation.Environment {
				return e.WithVariables(variables(region, observation.Variable{Name: "TIER", Value: "2"}))
			}), want: false,
		},
		{
			name: "variable name differing only in case is the same", approved: deletableEnvironment(7, "production"),
			current: with(func(e observation.Environment) observation.Environment {
				return e.WithVariables(variables(observation.Variable{Name: "region", Value: "ap-northeast-1"}, tier))
			}), want: true,
		},
		{
			name: "added secret differs", approved: deletableEnvironment(7, "production"),
			current: with(func(e observation.Environment) observation.Environment {
				return e.WithSecrets(secrets(deployKey, token, observation.EnvironmentSecret{Name: "NEW", UpdatedAt: "2026-01-03T00:00:00Z"}))
			}),
			want: false,
		},
		{name: "removed secret differs", approved: deletableEnvironment(7, "production"), current: with(func(e observation.Environment) observation.Environment { return e.WithSecrets(secrets(deployKey)) }), want: false},
		{
			// 件数は同じで、予定した Secret の一つが別の名前に置き換わった
			name: "secret replaced by another name differs", approved: deletableEnvironment(7, "production"),
			current: with(func(e observation.Environment) observation.Environment {
				return e.WithSecrets(secrets(deployKey, observation.EnvironmentSecret{Name: "OTHER", UpdatedAt: token.UpdatedAt}))
			}),
			want: false,
		},
		{
			// 登録し直された Secret は、値を読めなくても承認の前に示したものと同じとはいえない
			name: "secret registered again differs", approved: deletableEnvironment(7, "production"),
			current: with(func(e observation.Environment) observation.Environment {
				return e.WithSecrets(secrets(deployKey, observation.EnvironmentSecret{Name: "TOKEN", UpdatedAt: "2026-01-03T00:00:00Z"}))
			}),
			want: false,
		},
		{
			name: "secret name differing only in case differs", approved: deletableEnvironment(7, "production"),
			current: with(func(e observation.Environment) observation.Environment {
				return e.WithSecrets(secrets(observation.EnvironmentSecret{Name: "deploy_key", UpdatedAt: deployKey.UpdatedAt}, token))
			}),
			want: false,
		},
		{name: "no variables or secrets at approval and none now is the same", approved: empty(), current: empty(), want: true},
		{name: "no variables at approval and a variable now differs", approved: empty(), current: empty().WithVariables(variables(region)), want: false},
		{name: "no secrets at approval and a secret now differs", approved: empty(), current: empty().WithSecrets(secrets(deployKey)), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchesAnticipatedEnvironmentDeletionLoss(lossOf(t, tc.approved), tc.current); got != tc.want {
				t.Errorf("matchesAnticipatedEnvironmentDeletionLoss() = %v, want %v", got, tc.want)
			}
		})
	}

	// 読んでいない一覧を空として比べると、承認のあとに足された変数か Secret ごと消すため、更新直前の観測によらず観測の範囲の破れとして止める。
	// 承認時の一覧を空にし、失われる値も変えて、空として比べる実装と、失われる値の違いで一覧を引かずに偽を返す実装を失敗させる。
	// 失われる値を示せない現在の観測でも、失われる値を先に引いて偽を返さず、一覧を読んでいなければ止める
	unread := func(change func(e observation.Environment) observation.Environment) observation.Environment {
		e := observedEnvironment(7, "production", setting.DeploymentBranchPolicyAll)
		e.Protection.WaitTimer = observation.Observed(31)
		return change(e)
	}
	panicCases := []struct {
		name    string
		current observation.Environment
	}{
		{name: "current without its variables read panics", current: unread(func(e observation.Environment) observation.Environment { return e.WithSecrets(secrets()) })},
		{name: "current without its secrets read panics", current: unread(func(e observation.Environment) observation.Environment { return e.WithVariables(variables()) })},
		{
			name: "current without its lists read panics even if its deleted value cannot be shown",
			current: unread(func(e observation.Environment) observation.Environment {
				e.UninterpretedProtectionRules = []observation.UninterpretedPart{{Kind: observation.UninterpretedProtectionRuleType, Name: "custom"}}
				return e
			}),
		},
	}
	for _, tc := range panicCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("matchesAnticipatedEnvironmentDeletionLoss() did not panic")
				}
			}()
			matchesAnticipatedEnvironmentDeletionLoss(lossOf(t, empty()), tc.current)
		})
	}
}

// TestMatchesPreconditionBasis_EnvironmentDeletion は、Environment の削除の基準が、存在と ID に加えて、承認の前に示した削除で失われるものを比べる規則を確かめる。
// 失われるものの比べ方は TestMatchesAnticipatedEnvironmentDeletionLoss が確かめる。
//
//trace:checks INV-001 INV-004 FR-010
func TestMatchesPreconditionBasis_EnvironmentDeletion(t *testing.T) {
	basis := environmentDeletionChange(t, "production", deletableEnvironment(7, "production")).Operations[0].PreconditionBases[0]
	changed := deletableEnvironment(7, "production")
	changed.Protection.AdminBypass = false
	cases := []struct {
		name    string
		current []observation.Environment
		want    bool
	}{
		{name: "same ID and the same loss is the same", current: []observation.Environment{deletableEnvironment(7, "PRODUCTION")}, want: true},
		{name: "same ID with a different loss differs", current: []observation.Environment{changed}, want: false},
		{name: "another ID with the same loss differs", current: []observation.Environment{deletableEnvironment(8, "production")}, want: false},
		// 存在しない Environment は失われるものを引かずに不成立にする。引けば読んでいない一覧で panic する
		{name: "absent environment differs", current: []observation.Environment{deletableEnvironment(9, "staging")}, want: false},
		{name: "only an undetermined name differs", current: []observation.Environment{deletableEnvironment(7, "prodüction")}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(tc.current...))
			if got := matchesPreconditionBasis(basis, observed, createdEnvironmentBases{}); got != tc.want {
				t.Errorf("matchesPreconditionBasis() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestCheckPrecondition_ReviewerSetRemoval は、担当者をすべて外す更新操作の変更前提が、担当者の集合のあとに同じ Environment の自己承認の禁止を
// 計画時の値と比べ、変わっていた設定のうち基準の並びで最初のものを返す規則を確かめる。
//
//trace:checks INV-001 INV-004 FR-010
func TestCheckPrecondition_ReviewerSetRemoval(t *testing.T) {
	staging := observedEnvironment(7, "staging", setting.DeploymentBranchPolicyAll)
	name := mustEnvironmentName(t, "staging")
	reviewers := setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, name)
	preventSelfReview := setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, name)
	cases := []struct {
		name              string
		approved, current observation.Environment
		desired           setting.ReviewerSet
		want              PreconditionOutcome
		wantChanged       setting.Unit
	}{
		{name: "removal anticipating true holds with true", approved: withReviewers(staging, true, 1), current: withReviewers(staging, true, 1), desired: reviewerSet(), want: PreconditionHeld},
		{
			name: "removal with only prevent_self_review changed from true is a change of prevent_self_review", approved: withReviewers(staging, true, 1), current: withReviewers(staging, false, 1),
			desired: reviewerSet(), want: PreconditionCurrentValueChanged, wantChanged: preventSelfReview,
		},
		{
			name: "removal with only prevent_self_review changed from false is a change of prevent_self_review", approved: withReviewers(staging, false, 1), current: withReviewers(staging, true, 1),
			desired: reviewerSet(), want: PreconditionCurrentValueChanged, wantChanged: preventSelfReview,
		},
		{
			name: "removal with both reviewers and prevent_self_review changed is a change of reviewers", approved: withReviewers(staging, true, 1), current: withReviewers(staging, false, 2),
			desired: reviewerSet(), want: PreconditionCurrentValueChanged, wantChanged: reviewers,
		},
		{name: "update keeping reviewers does not compare prevent_self_review", approved: withReviewers(staging, true, 1), current: withReviewers(staging, false, 1), desired: reviewerSet(2), want: PreconditionHeld},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			operation := reviewersChange(t, "staging", tc.approved, tc.desired).Operations[0]
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(tc.current))
			if got := checkPrecondition(1, operation, observed, createdEnvironmentBases{}); got.outcome != tc.want || got.changedSetting != tc.wantChanged {
				t.Errorf("checkPrecondition() = %v, %v, want %v, %v", got.outcome, got.changedSetting, tc.want, tc.wantChanged)
			}
		})
	}

	// 担当者の基準が予定どおりのまま保護ルールだけがなくなる観測は作れないため、自己承認の禁止の基準を直接比べる
	t.Run("prevent_self_review anticipated false holds without the protection rule", func(t *testing.T) {
		bases := reviewersChange(t, "staging", withReviewers(staging, false, 1), reviewerSet()).Operations[0].PreconditionBases
		basis := bases[len(bases)-1]
		if basis.Unit != preventSelfReview {
			t.Fatalf("last basis = %v, want %v", basis.Unit, preventSelfReview)
		}
		if !matchesPreconditionBasis(basis, observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(staging)), createdEnvironmentBases{}) {
			t.Error("matchesPreconditionBasis() = false, want true")
		}
	})
}

// TestMatchesPreconditionBasis_Ruleset は、承認時に予定した Ruleset の存在、値の全体、ID の基準が、更新直前の観測と同じかの規則を確かめる。
// 名前で引く規則は github の Rulesets.Lookup、値の集合としての比べ方は setting の Ruleset のテストが確かめる。
//
//trace:checks INV-001 INV-004 FR-010
func TestMatchesPreconditionBasis_Ruleset(t *testing.T) {
	name := mustRulesetName(t, "protect")
	unit := setting.RulesetUnit(name)
	// pullRequestRule は、許すマージ方式が methods の pull_request のルールを作る
	pullRequestRule := func(methods ...setting.AllowedMergeMethod) setting.RulesetRule {
		return setting.PullRequestRule(setting.PullRequestParameters{RequiredApprovingReviewCount: 1, AllowedMergeMethods: methods, RequireExtraApprovalForUnattributedChanges: true})
	}
	// approvedValue は、順序の違いを作れるよう、ルールと Bypass を二つずつ持つ
	approvedValue := setting.Ruleset{
		Target:      setting.RulesetTargetBranch,
		Enforcement: setting.RulesetEnforcementDisabled,
		Conditions:  setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~DEFAULT_BRANCH"}, Exclude: []string{}}},
		BypassActors: []setting.BypassActor{
			{ActorType: setting.BypassActorRepositoryRole, ActorID: 5, BypassMode: setting.BypassModeAlways},
			{ActorType: setting.BypassActorDeployKey, BypassMode: setting.BypassModeAlways},
		},
		Rules: []setting.RulesetRule{setting.DeletionRule(), pullRequestRule(setting.AllowedMergeMethodMerge, setting.AllowedMergeMethodSquash, setting.AllowedMergeMethodRebase)},
	}
	reordered := approvedValue
	reordered.BypassActors = []setting.BypassActor{approvedValue.BypassActors[1], approvedValue.BypassActors[0]}
	reordered.Rules = []setting.RulesetRule{approvedValue.Rules[1], approvedValue.Rules[0]}
	// added は、宣言が変えない部分に、外部主体が Bypass を足した値
	added := approvedValue
	added.BypassActors = []setting.BypassActor{
		approvedValue.BypassActors[0], approvedValue.BypassActors[1], {ActorType: setting.BypassActorUser, ActorID: 1, BypassMode: setting.BypassModeAlways},
	}
	approvedBasis := changeplan.PreconditionBasis{
		Unit: unit, AnticipatedValue: changeplan.AnticipateValue(setting.RulesetValue(approvedValue)), RulesetIdentityBasis: changeplan.ObservedRulesetIdentityBasis(42),
	}
	absentBasis := changeplan.PreconditionBasis{Unit: unit, AnticipatedValue: changeplan.AnticipateValue(setting.Absent())}
	cases := []struct {
		name    string
		basis   changeplan.PreconditionBasis
		current []observation.Ruleset
		want    bool
	}{
		{name: "same ID and same value is the same", basis: approvedBasis, current: []observation.Ruleset{observation.InterpretedRuleset(42, "protect", approvedValue)}, want: true},
		{name: "value differing only in order is the same", basis: approvedBasis, current: []observation.Ruleset{observation.InterpretedRuleset(42, "protect", reordered)}, want: true},
		{name: "name differing only in case with the same ID and value is the same", basis: approvedBasis, current: []observation.Ruleset{observation.InterpretedRuleset(42, "PROTECT", approvedValue)}, want: true},
		{name: "same value with another ID differs", basis: approvedBasis, current: []observation.Ruleset{observation.InterpretedRuleset(43, "protect", approvedValue)}, want: false},
		{name: "same ID with an added bypass actor the declaration does not change differs", basis: approvedBasis, current: []observation.Ruleset{observation.InterpretedRuleset(42, "protect", added)}, want: false},
		{name: "deleted ruleset differs", basis: approvedBasis, want: false},
		{name: "same ID under another name differs", basis: approvedBasis, current: []observation.Ruleset{observation.InterpretedRuleset(42, "renamed", approvedValue)}, want: false},
		{
			name: "same ID with uninterpreted parts differs", basis: approvedBasis,
			current: []observation.Ruleset{observation.UninterpretedRuleset(42, "protect", []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}})},
			want:    false,
		},
		{name: "only an undetermined name differs", basis: approvedBasis, current: []observation.Ruleset{observation.InterpretedRuleset(42, "protëct", approvedValue)}, want: false},
		{name: "absent at approval and still absent is the same", basis: absentBasis, current: []observation.Ruleset{observation.InterpretedRuleset(7, "other", approvedValue)}, want: true},
		{name: "absent at approval and existing now differs", basis: absentBasis, current: []observation.Ruleset{observation.InterpretedRuleset(42, "protect", approvedValue)}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Rulesets(tc.current...))
			if got := matchesPreconditionBasis(tc.basis, observed, createdEnvironmentBases{}); got != tc.want {
				t.Errorf("matchesPreconditionBasis() = %v, want %v", got, tc.want)
			}
		})
	}

	// changeplan が作らない基準。承認の前に適用不能として止める観測不能と、ID の基準のない値を伴う存在は、
	// 更新直前の観測を基準を受け付けたときに成立する側の形にしても、不変条件の破れとして止める
	uninterpreted := observation.UninterpretedRuleset(42, "protect", []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}})
	panicCases := []struct {
		name    string
		basis   changeplan.PreconditionBasis
		current []observation.Ruleset
	}{
		{
			name:    "existing at approval without an identity panics even if the same ruleset exists",
			basis:   changeplan.PreconditionBasis{Unit: unit, AnticipatedValue: changeplan.AnticipateValue(setting.RulesetValue(approvedValue))},
			current: []observation.Ruleset{observation.InterpretedRuleset(42, "protect", approvedValue)},
		},
		{
			name: "uninterpreted at approval panics even if still uninterpreted with the same ID",
			basis: changeplan.PreconditionBasis{
				Unit: unit, AnticipatedValue: changeplan.AnticipateUnchanged(observation.Unavailable[setting.Value](observation.UnverifiableUninterpretedParts)), RulesetIdentityBasis: changeplan.ObservedRulesetIdentityBasis(42),
			},
			current: []observation.Ruleset{uninterpreted},
		},
	}
	for _, tc := range panicCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("matchesPreconditionBasis() did not panic")
				}
			}()
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Rulesets(tc.current...))
			matchesPreconditionBasis(tc.basis, observed, createdEnvironmentBases{})
		})
	}
}

// TestCheckPrecondition_Environments は、Environment の作成、方式の変更、担当者の集合の変更の更新直前の判定表を確かめる。
// 存在の比べ方は TestMatchesPreconditionBasis_EnvironmentExistence、方式の値の比べ方は TestMatchesAnticipatedValue が確かめる。
//
//trace:checks INV-001 INV-004 FR-010
func TestCheckPrecondition_Environments(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	staging := mustEnvironmentName(t, "staging")
	existence := func(name setting.EnvironmentName) setting.Unit {
		return setting.EnvironmentUnit(name)
	}
	stagingPolicy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, staging)
	approvedStaging := observedEnvironment(7, "Staging", setting.DeploymentBranchPolicyAll)
	selected := func(id observation.EnvironmentID, patterns ...string) observation.Environment {
		e := observedEnvironment(id, "Staging", setting.DeploymentBranchPolicySelected)
		var read observation.DeploymentPatterns
		for _, p := range patterns {
			read.Existing = append(read.Existing, setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: p})
		}
		return e.WithDeploymentPatterns(observation.Observed(read))
	}
	protectedStaging := approvedStaging
	protectedStaging.Protection = observation.EnvironmentProtection{
		WaitTimer: observation.Observed(30), ReviewerSet: observation.Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: observation.Observed(false), AdminBypass: true,
	}
	main, feature := branchPattern("main"), branchPattern("feature/*")
	// 外す DELETE feature/*（基準 [main, feature/*]）、足す POST release/*（基準 [main]）の順
	replacement := deploymentPatternsChange(t, "staging", selectedEnvironment(7, "Staging", []setting.DeploymentPattern{main, feature}, 10, 11), selectedPolicy(main, branchPattern("release/*")))
	creation := creationWithPatternsChange(t, "production", selectedPolicy(main))

	cases := []struct {
		name   string
		change changeplan.LogicalChange
		// index は、確かめる更新操作の change.Operations の添字。
		index       int
		observed    observation.Result
		want        PreconditionOutcome
		wantChanged setting.Unit
	}{
		{
			name:     "creation holds when no environment of the same name exists",
			change:   creationChange(t, "production"),
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(approvedStaging)),
			want:     PreconditionHeld,
		},
		{
			name:        "creation with the environment created since approval is a change of the environment",
			change:      creationWithModeChange(t, "production", setting.DeploymentBranchPolicyProtectedBranches),
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(observedEnvironment(8, "production", setting.DeploymentBranchPolicyProtectedBranches))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: existence(production),
		},
		{
			name:        "creation with an environment of a name differing only in case is a change of the environment",
			change:      creationChange(t, "production"),
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(observedEnvironment(8, "Production", setting.DeploymentBranchPolicyAll))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: existence(production),
		},
		{
			name:        "creation with an undetermined name is a change of the environment",
			change:      creationChange(t, "production"),
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(observedEnvironment(8, "prodüction", setting.DeploymentBranchPolicyAll))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: existence(production),
		},
		{
			name:     "creation in another repository is an identity mismatch",
			change:   creationChange(t, "production"),
			observed: observationtest.ResultOf(observationtest.RepositoryID(2), observationtest.Environments()),
			want:     PreconditionIdentityMismatch,
		},
		{
			name:     "mode change holds with the same ID and mode",
			change:   modeChange(t, "staging", approvedStaging, setting.DeploymentBranchPolicyProtectedBranches),
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(approvedStaging)),
			want:     PreconditionHeld,
		},
		{
			name:   "mode change holds when only the protection changed and an undetermined name appeared",
			change: modeChange(t, "staging", approvedStaging, setting.DeploymentBranchPolicyProtectedBranches),
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(
				observedEnvironment(8, "prodüction", setting.DeploymentBranchPolicyAll), protectedStaging,
			)),
			want: PreconditionHeld,
		},
		{
			name:     "mode change holds when the patterns differ only in order",
			change:   modeChange(t, "staging", selected(7, "main", "release"), setting.DeploymentBranchPolicyProtectedBranches),
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(selected(7, "release", "main"))),
			want:     PreconditionHeld,
		},
		{
			name:        "mode change with another set of patterns is a change of the mode",
			change:      modeChange(t, "staging", selected(7, "main"), setting.DeploymentBranchPolicyProtectedBranches),
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(selected(7, "main", "release"))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: stagingPolicy,
		},
		{
			name:        "mode change with another mode is a change of the mode",
			change:      modeChange(t, "staging", approvedStaging, setting.DeploymentBranchPolicyProtectedBranches),
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(observedEnvironment(7, "Staging", setting.DeploymentBranchPolicyProtectedBranches))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: stagingPolicy,
		},
		{
			name:        "mode change of an environment recreated with another ID is a change of the environment",
			change:      modeChange(t, "staging", approvedStaging, setting.DeploymentBranchPolicyProtectedBranches),
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(observedEnvironment(8, "Staging", setting.DeploymentBranchPolicyAll))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: existence(staging),
		},
		{
			name:        "mode change of an environment recreated with another mode is reported as a change of the environment first",
			change:      modeChange(t, "staging", approvedStaging, setting.DeploymentBranchPolicyProtectedBranches),
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(observedEnvironment(8, "Staging", setting.DeploymentBranchPolicyProtectedBranches))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: existence(staging),
		},
		{
			name:        "mode change of an environment that no longer exists is a change of the environment",
			change:      modeChange(t, "staging", approvedStaging, setting.DeploymentBranchPolicyProtectedBranches),
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments()),
			want:        PreconditionCurrentValueChanged,
			wantChanged: existence(staging),
		},
		{
			name:     "pattern removal holds when only the IDs of the patterns differ",
			change:   replacement,
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(selectedEnvironment(7, "Staging", []setting.DeploymentPattern{main, feature}, 20, 21))),
			want:     PreconditionHeld,
		},
		{
			name:        "pattern addition with a pattern outside the expected set is a change of the policy",
			change:      replacement,
			index:       1,
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(selectedEnvironment(7, "Staging", []setting.DeploymentPattern{main, branchPattern("other/*")}, 10, 12))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: stagingPolicy,
		},
		{
			name:        "pattern addition to an environment recreated with another ID is a change of the environment even if the set is as expected",
			change:      replacement,
			index:       1,
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(selectedEnvironment(8, "Staging", []setting.DeploymentPattern{main}, 10))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: existence(staging),
		},
		{
			name:     "reviewers update holds with the same ID and reviewers",
			change:   reviewersChange(t, "staging", withReviewers(approvedStaging, false, 1), reviewerSet(2)),
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(withReviewers(approvedStaging, false, 1))),
			want:     PreconditionHeld,
		},
		{
			name:        "reviewers update with reviewers changed since approval is a change of the reviewers",
			change:      reviewersChange(t, "staging", withReviewers(approvedStaging, false, 1), reviewerSet(2)),
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(withReviewers(approvedStaging, false, 1, 3))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, staging),
		},
		{
			name:        "can_admins_bypass update with the value changed since approval is a change of can_admins_bypass",
			change:      protectionItemChange(t, "staging", withAdminBypass(approvedStaging, true), setting.EnvironmentAdminBypass, setting.BoolValue(false)),
			observed:    observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(withAdminBypass(approvedStaging, false))),
			want:        PreconditionCurrentValueChanged,
			wantChanged: setting.EnvironmentSettingUnit(setting.EnvironmentAdminBypass, staging),
		},
		{
			name:     "pattern addition after a creation reads only that the preceding update created the environment",
			change:   creation,
			index:    1,
			observed: observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(selectedEnvironment(8, "production", nil))),
			want:     PreconditionHeld,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := checkPrecondition(1, tc.change.Operations[tc.index], tc.observed, createdEnvironmentBases{})
			if got.outcome != tc.want || got.changedSetting != tc.wantChanged {
				t.Errorf("checkPrecondition() = %v, %+v, want %v, %+v", got.outcome, got.changedSetting, tc.want, tc.wantChanged)
			}
		})
	}
}

// TestCheckPrecondition_RepositoryVariables は、変数の作成、値の変更、削除の変更前提を、一覧から引いた存在と値で確かめることを確かめる。
//
//trace:checks INV-001 INV-004 FR-010
func TestCheckPrecondition_RepositoryVariables(t *testing.T) {
	goVersion := setting.RepositoryVariableUnit(mustVariableName(t, "GO_VERSION"))
	cases := []struct {
		name        string
		change      changeplan.LogicalChange
		variables   observation.Variables
		want        PreconditionOutcome
		wantChanged setting.Unit
	}{
		{
			name:      "creation holds when only another variable exists",
			change:    variableCreationChange(t, "GO_VERSION", "1.27"),
			variables: variables(observation.Variable{Name: "OTHER", Value: "x"}),
			want:      PreconditionHeld,
		},
		{
			name:        "creation with the variable created since approval with the declared value is a change of the variable",
			change:      variableCreationChange(t, "GO_VERSION", "1.27"),
			variables:   variables(observation.Variable{Name: "GO_VERSION", Value: "1.27"}),
			want:        PreconditionCurrentValueChanged,
			wantChanged: goVersion,
		},
		{
			name:      "value change holds when the value is the planned value",
			change:    variableValueChange(t, "GO_VERSION", "1.26", "1.27"),
			variables: variables(observation.Variable{Name: "GO_VERSION", Value: "1.26"}),
			want:      PreconditionHeld,
		},
		{
			name:        "value change with the declared value since approval is a change of the variable",
			change:      variableValueChange(t, "GO_VERSION", "1.26", "1.27"),
			variables:   variables(observation.Variable{Name: "GO_VERSION", Value: "1.27"}),
			want:        PreconditionCurrentValueChanged,
			wantChanged: goVersion,
		},
		{
			name:        "value change with the variable deleted since approval is a change of the variable",
			change:      variableValueChange(t, "GO_VERSION", "1.26", "1.27"),
			variables:   variables(),
			want:        PreconditionCurrentValueChanged,
			wantChanged: goVersion,
		},
		{
			// 承認の前に示していない値を失わせない
			name:        "deletion with another value since approval is a change of the variable",
			change:      variableDeletionChange(t, "GO_VERSION", "1.26"),
			variables:   variables(observation.Variable{Name: "GO_VERSION", Value: "1.27"}),
			want:        PreconditionCurrentValueChanged,
			wantChanged: goVersion,
		},
		{
			name:        "deletion with the variable deleted since approval is a change of the variable",
			change:      variableDeletionChange(t, "GO_VERSION", "1.26"),
			variables:   variables(),
			want:        PreconditionCurrentValueChanged,
			wantChanged: goVersion,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.RepositoryVariables(tc.variables.Existing...))
			got := checkPrecondition(1, tc.change.Operations[0], observed, createdEnvironmentBases{})
			if got.outcome != tc.want || got.changedSetting != tc.wantChanged {
				t.Errorf("checkPrecondition() = %v, %+v, want %v, %+v", got.outcome, got.changedSetting, tc.want, tc.wantChanged)
			}
		})
	}
}

// TestCheckPrecondition_EnvironmentVariables は、Environment Variable の作成、値の変更、削除の変更前提を、
// 計画時に存在した Environment では Environment の存在と ID、変数の順に、同じ変更計画が作成した Environment では変数が存在しないことだけで確かめることを確かめる。
//
//trace:checks INV-001 INV-004 FR-010
func TestCheckPrecondition_EnvironmentVariables(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	existence := setting.EnvironmentUnit(production)
	region := setting.EnvironmentVariableUnit(production, mustVariableName(t, "REGION"))
	planned := observation.Variable{Name: "REGION", Value: "ap-northeast-1"}
	approved := observedEnvironment(7, "Production", setting.DeploymentBranchPolicyAll).WithVariables(variables(planned))
	valueChange := environmentVariableValueChange(t, "production", approved, "REGION", "ap-northeast-1", "ap-northeast-3")
	creation := createdEnvironmentVariableChange(t, "production", "REGION", "ap-northeast-1")
	deletion := environmentVariableDeletionChange(t, "production", approved, "REGION", "ap-northeast-1")
	createdProduction := createdEnvironmentsOf(observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll))
	cases := []struct {
		name     string
		change   changeplan.LogicalChange
		existing []observation.Environment
		// created は、先行する論理的な設定変更が作成した Environment。計画時に存在した Environment の変更では持たない。
		created     createdEnvironmentBases
		want        PreconditionOutcome
		wantChanged setting.Unit
	}{
		{
			name:     "value change holds when the environment and the value are as planned",
			change:   valueChange,
			existing: []observation.Environment{approved},
			want:     PreconditionHeld,
		},
		{
			name:        "value change of an environment that no longer exists is a change of the environment",
			change:      valueChange,
			existing:    nil,
			want:        PreconditionCurrentValueChanged,
			wantChanged: existence,
		},
		{
			// 作り直された Environment の変数は、計画時と同じ値でも承認した変更の相手ではない
			name:        "value change of an environment recreated with another ID is a change of the environment even if the value is as planned",
			change:      valueChange,
			existing:    []observation.Environment{observedEnvironment(8, "Production", setting.DeploymentBranchPolicyAll).WithVariables(variables(planned))},
			want:        PreconditionCurrentValueChanged,
			wantChanged: existence,
		},
		{
			name:        "value change with another value since approval is a change of the variable",
			change:      valueChange,
			existing:    []observation.Environment{observedEnvironment(7, "Production", setting.DeploymentBranchPolicyAll).WithVariables(variables(observation.Variable{Name: "REGION", Value: "us-east-1"}))},
			want:        PreconditionCurrentValueChanged,
			wantChanged: region,
		},
		{
			// 作り直された Environment の同じ名前と値の変数は、承認した削除の相手ではない
			name:        "deletion in an environment recreated with another ID is a change of the environment even if the value is as planned",
			change:      deletion,
			existing:    []observation.Environment{observedEnvironment(8, "Production", setting.DeploymentBranchPolicyAll).WithVariables(variables(planned))},
			want:        PreconditionCurrentValueChanged,
			wantChanged: existence,
		},
		{
			name:     "creation in a created environment holds when the environment exists with the ID read after its creation without the variable",
			change:   creation,
			existing: []observation.Environment{observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll).WithVariables(variables(observation.Variable{Name: "OTHER", Value: "x"}))},
			created:  createdProduction,
			want:     PreconditionHeld,
		},
		{
			name:        "creation in a created environment that does not exist is a change of the environment",
			change:      creation,
			existing:    nil,
			created:     createdProduction,
			want:        PreconditionCurrentValueChanged,
			wantChanged: existence,
		},
		{
			name:        "creation in a created environment with the variable created with the declared value is a change of the variable",
			change:      creation,
			existing:    []observation.Environment{observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll).WithVariables(variables(planned))},
			created:     createdProduction,
			want:        PreconditionCurrentValueChanged,
			wantChanged: region,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(tc.existing...))
			got := checkPrecondition(1, tc.change.Operations[0], observed, tc.created)
			if got.outcome != tc.want || got.changedSetting != tc.wantChanged {
				t.Errorf("checkPrecondition() = %v, %+v, want %v, %+v", got.outcome, got.changedSetting, tc.want, tc.wantChanged)
			}
		})
	}
}

// TestEnvironmentCreatedIn は、同じ論理的な設定変更が作成した Environment の ID の基準を、作成に続く最初の更新操作の直前の観測から引く規則を確かめる。
//
//trace:checks INV-004 FR-010
func TestEnvironmentCreatedIn(t *testing.T) {
	creation := creationWithPatternsChange(t, "production", selectedPolicy(branchPattern("main"), tagPattern("v*")))
	observedWith := func(id observation.EnvironmentID) observation.Result {
		return observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments(selectedEnvironment(id, "Production", nil)))
	}
	emptyEnvironments := observationtest.ResultOf(observationtest.RepositoryID(1), observationtest.Environments())
	t.Run("creation with one read before the update has no base yet", func(t *testing.T) {
		// 作成の直前の観測を引けば、そこにある Environment が基準になってしまうことを、存在する Environment を置いて確かめる
		before := []observation.Result{observedWith(7)}
		if got := environmentCreatedIn(creation, before); !reflect.DeepEqual(got, observation.EnvironmentObservation{}) {
			t.Errorf("environmentCreatedIn() = %+v, want the zero value", got)
		}
	})
	t.Run("creation with later reads is the environment read before the first update after the creation", func(t *testing.T) {
		before := []observation.Result{emptyEnvironments, observedWith(8), observedWith(9)}
		got, ok := environmentCreatedIn(creation, before).Existing()
		if !ok || got.ID != 8 {
			t.Errorf("environmentCreatedIn() = %+v, %v, want the environment with ID 8", got, ok)
		}
	})
	t.Run("change without a creation has no base", func(t *testing.T) {
		change := deploymentPatternsChange(t, "production", observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll), selectedPolicy(branchPattern("main")))
		before := []observation.Result{observedWith(8), observedWith(8)}
		if got := environmentCreatedIn(change, before); !reflect.DeepEqual(got, observation.EnvironmentObservation{}) {
			t.Errorf("environmentCreatedIn() = %+v, want the zero value", got)
		}
	})
	t.Run("creation with the environment not existing before the first update after it panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("environmentCreatedIn() did not panic")
			}
		}()
		environmentCreatedIn(creation, []observation.Result{emptyEnvironments, emptyEnvironments})
	})
	t.Run("change without a creation expecting a created environment panics", func(t *testing.T) {
		change := deploymentPatternsChange(t, "production", observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll), selectedPolicy(branchPattern("main")))
		change.Operations[1].PreconditionBases[0] = changeplan.PreconditionBasis{
			Unit: change.Operations[1].PreconditionBases[0].Unit, AnticipatedValue: changeplan.AnticipateValue(setting.Present()), EnvironmentIdentityBasis: changeplan.CreatedByPrecedingOperation(),
		}
		defer func() {
			if recover() == nil {
				t.Error("environmentCreatedIn() did not panic")
			}
		}()
		environmentCreatedIn(change, []observation.Result{observedWith(8)})
	})
}

// lossOf は、削除で失われるものまで読んだ観測 e から、changeplan と同じく削除で失われるものを作る。
func lossOf(t *testing.T, e observation.Environment) changeplan.EnvironmentDeletionLoss {
	t.Helper()
	deletedValue, ok := e.DeletedValue().Value()
	if !ok {
		t.Fatalf("deleted value of %q is unavailable, want an observed value", e.Name)
	}
	return changeplan.EnvironmentDeletionLoss{DeletedValue: deletedValue, Variables: e.Variables().Existing, Secrets: e.Secrets().Existing}
}

// createdEnvironmentsOf は、同じ対象リポジトリの先行する論理的な設定変更が、existing の Environment を作成したときの基準。
func createdEnvironmentsOf(existing ...observation.Environment) createdEnvironmentBases {
	return createdEnvironmentBases{byPrecedingChanges: createdEnvironments{environments: observation.Environments{Existing: existing}}}
}
