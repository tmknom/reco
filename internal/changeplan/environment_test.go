package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestObservedEnvironmentNames は、宣言の名前と同じと判定した Environment を、GitHub 上の綴りで返すことを確かめる。
func TestObservedEnvironmentNames(t *testing.T) {
	observed := observationtest.ResultOf(observationtest.Environments(
		observation.Environment{ID: 1, Name: "staging", Protection: unprotected()}, observation.Environment{ID: 2, Name: "Legacy", Protection: unprotected()},
	))
	if got, want := observedEnvironmentNames(mustEnvironmentName(t, "legacy"), observed), []string{"Legacy"}; !reflect.DeepEqual(got, want) {
		t.Errorf("observedEnvironmentNames() = %v, want %v", got, want)
	}
}

//trace:checks FR-007
func TestIsEnvironmentCreation(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	absent := observation.Observed(setting.Absent())
	cases := []struct {
		name string
		unit setting.Unit
		want bool
	}{
		{name: "creation of an environment is an environment creation", unit: setting.EnvironmentUnit(production), want: true},
		{
			name: "creation of a variable in an environment is not an environment creation",
			unit: setting.EnvironmentVariableUnit(production, mustVariableName(t, "REGION")),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isEnvironmentCreation(tc.unit, Mismatch, absent); got != tc.want {
				t.Errorf("isEnvironmentCreation() = %t, want %t", got, tc.want)
			}
		})
	}
}

//trace:checks FR-007 INV-001
func TestIsEnvironmentDeletion(t *testing.T) {
	environment := setting.EnvironmentUnit(mustEnvironmentName(t, "production"))
	cases := []struct {
		name    string
		unit    setting.Unit
		result  ReconciliationResult
		desired setting.Value
		want    bool
	}{
		{name: "mismatch of an existing environment declared absent is an environment deletion", unit: environment, result: Mismatch, desired: setting.Absent(), want: true},
		{name: "creation of an environment is not an environment deletion", unit: environment, result: Mismatch, desired: setting.Present()},
		{name: "absent environment declared absent is a match, not an environment deletion", unit: environment, result: Match, desired: setting.Absent()},
		{name: "deletion of a ruleset is not an environment deletion", unit: rulesetUnit(t, "protect"), result: Mismatch, desired: setting.Absent()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isEnvironmentDeletion(tc.unit, tc.result, tc.desired); got != tc.want {
				t.Errorf("isEnvironmentDeletion() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestRepositoryPlan_EnvironmentChangeOfModeMismatchPanicsWithoutMatchedExistence は、存在する Environment の方式の不一致を、
// 同じ名前の存在の計画が一致でなければ論理的な設定変更にせず panic することを確かめる。
// 作成の計画と組むと、存在しない Environment の ID を基準にした方式の変更になるため。
//
//trace:checks INV-004
func TestRepositoryPlan_EnvironmentChangeOfModeMismatchPanicsWithoutMatchedExistence(t *testing.T) {
	staging := mustEnvironmentName(t, "staging")
	creation := SettingPlan{Unit: setting.EnvironmentUnit(staging), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Judgment: MismatchJudgment(Applicable())}
	all := setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll))
	protected := setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches))
	modeChange := SettingPlan{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, staging), Observed: observation.Observed(all), Desired: protected, Judgment: MismatchJudgment(Applicable())}
	r := RepositoryPlan{Target: mustReference(t, "owner/repo"), RepositoryID: 1, Settings: []SettingPlan{creation, modeChange}}
	defer func() {
		if recover() == nil {
			t.Error("environmentChangeOf() did not panic")
		}
	}()
	_, _ = r.environmentChangeOf(modeChange)
}

// TestEnvironmentDeletionOf は、Environment の削除の変更予定を、存在しないことを期待状態にし、存在しないことを送る削除の更新操作一つにして、
// 計画時の存在、ID、削除で失われるものを一つの基準に載せることを確かめる。承認のあとに作り直されたか変わった Environment を消さないため。
//
//trace:checks INV-001 INV-004 FR-011
func TestEnvironmentDeletionOf(t *testing.T) {
	legacy := mustEnvironmentName(t, "legacy")
	unit := setting.EnvironmentUnit(legacy)
	loss := &EnvironmentDeletionLoss{DeletedValue: setting.EnvironmentDeletedValue{WaitTimer: 30}, Variables: []observation.Variable{{Name: "REGION", Value: "eu"}}}
	deletion := SettingPlan{
		Unit: unit, Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7),
		Judgment: MismatchJudgment(Applicable()), EnvironmentDeletionLoss: loss,
	}

	got := environmentDeletionOf(deletion)
	want := LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: unit, Desired: setting.Absent()}},
		Operations: []UpdateOperation{{
			Endpoint: settingdef.EnvironmentDeletionEndpoint(legacy), SentValues: []settingdef.SentValue{settingdef.SendValue(unit, setting.Absent())},
			PreconditionBases: []PreconditionBasis{{
				Unit: unit, AnticipatedValue: AnticipateValue(setting.Present()), EnvironmentIdentityBasis: ObservedEnvironmentIdentityBasis(7), AnticipatedEnvironmentDeletionLoss: loss,
			}},
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("environmentDeletionOf() =\n%+v\nwant\n%+v", got, want)
	}
}

// TestUpdateOperation_CreatesAndDeletesEnvironment は、Environment そのものに存在することを送る更新操作だけが作成に、存在しないことを送る更新操作だけが削除に当たることを確かめる。
func TestUpdateOperation_CreatesAndDeletesEnvironment(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	productionUnit := setting.EnvironmentUnit(production)
	policyUnit := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production)
	variable := environmentVariableUnit(production, mustVariableName(t, "REGION"))
	all := setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll))
	operation := func(endpoint settingdef.UpdateEndpoint, sent ...settingdef.SentValue) UpdateOperation {
		return UpdateOperation{Endpoint: endpoint, SentValues: sent}
	}
	cases := []struct {
		name        string
		operation   UpdateOperation
		wantCreates bool
		wantDeletes bool
	}{
		{name: "sending only the existence is a creation", operation: operation(settingdef.EnvironmentEndpoint(production), settingdef.SendValue(productionUnit, setting.Present())), wantCreates: true},
		{
			name:        "sending the existence with a mode is a creation",
			operation:   operation(settingdef.EnvironmentEndpoint(production), settingdef.SendValue(productionUnit, setting.Present()), settingdef.SendValue(policyUnit, all)),
			wantCreates: true,
		},
		{name: "sending only a mode is neither", operation: operation(settingdef.EnvironmentEndpoint(production), settingdef.SendValue(policyUnit, all))},
		{
			name:      "sending a pattern is neither",
			operation: operation(settingdef.DeploymentPatternAdditionEndpoint(production), settingdef.SendDeploymentPattern(policyUnit, setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"})),
		},
		{name: "sending the absence of the environment is a deletion", operation: operation(settingdef.EnvironmentDeletionEndpoint(production), settingdef.SendValue(productionUnit, setting.Absent())), wantDeletes: true},
		{name: "sending the absence of a variable is neither", operation: operation(settingdef.VariableDeletionEndpoint(variable), settingdef.SendValue(variable, setting.Absent()))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.operation.CreatesEnvironment(); got != tc.wantCreates {
				t.Errorf("CreatesEnvironment() = %t, want %t", got, tc.wantCreates)
			}
			if got := tc.operation.DeletesEnvironment(); got != tc.wantDeletes {
				t.Errorf("DeletesEnvironment() = %t, want %t", got, tc.wantDeletes)
			}
		})
	}
}

// TestSendsNoUpdate は、Environment の中の設定の変更予定のうち、作成に吸収されるものと、同じ変更計画のほかの変更が決める値が期待値になるものだけが、
// 自分の更新操作を送らないことを確かめる。
func TestSendsNoUpdate(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	creation := reconciledSetting{Unit: setting.EnvironmentUnit(production), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Result: Mismatch}
	absentParent := observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource))
	inEnvironment := func(key setting.Key, observed observation.SettingObservation[setting.Value], desired setting.Value) reconciledSetting {
		return newReconciledSetting(setting.EnvironmentSettingUnit(key, production), observed, desired)
	}
	noReviewers := inEnvironment(setting.EnvironmentReviewerSet, observation.Observed(setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}}))), setting.ReviewerSetValue(setting.ReviewerSetOf(nil)))
	cases := []struct {
		name   string
		in     reconciledSetting
		others []reconciledSetting
		want   bool
	}{
		{name: "protection item of a created environment equal to its created value is absorbed", in: inEnvironment(setting.EnvironmentAdminBypass, absentParent, setting.BoolValue(true)), others: []reconciledSetting{creation}, want: true},
		{name: "protection item of a created environment other than its created value is sent", in: inEnvironment(setting.EnvironmentAdminBypass, absentParent, setting.BoolValue(false)), others: []reconciledSetting{creation}},
		{
			name: "prevent self review false with every reviewer declared removed is decided by the removal", in: inEnvironment(setting.EnvironmentPreventSelfReview, observation.Observed(setting.BoolValue(true)), setting.BoolValue(false)),
			others: []reconciledSetting{noReviewers}, want: true,
		},
		{
			name: "prevent self review true with every reviewer declared removed is sent", in: inEnvironment(setting.EnvironmentPreventSelfReview, observation.Observed(setting.BoolValue(false)), setting.BoolValue(true)),
			others: []reconciledSetting{noReviewers},
		},
		{name: "protection item of an existing environment is sent", in: inEnvironment(setting.EnvironmentWaitTimer, observation.Observed(setting.WaitTimerValue(5)), setting.WaitTimerValue(0))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sendsNoUpdate(tc.in, append([]reconciledSetting{tc.in}, tc.others...)); got != tc.want {
				t.Errorf("sendsNoUpdate() = %t, want %t", got, tc.want)
			}
		})
	}
}

// TestValueDecidedByOtherChange は、担当者を一人もいないと宣言した Environment の自己承認の禁止だけが、同じ変更計画のほかの変更 (担当者を外す変更か作成) が決める偽を取り、
// 値を決める変更の設定が担当者の集合であることを確かめる。
func TestValueDecidedByOtherChange(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	creation := reconciledSetting{Unit: setting.EnvironmentUnit(production), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Result: Mismatch}
	absentParent := observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource))
	inEnvironment := func(key setting.Key, observed observation.SettingObservation[setting.Value], desired setting.Value) reconciledSetting {
		return newReconciledSetting(setting.EnvironmentSettingUnit(key, production), observed, desired)
	}
	user1 := setting.Reviewer{Type: setting.ReviewerUser, ID: 1}
	reviewers := func(desired ...setting.Reviewer) reconciledSetting {
		return inEnvironment(setting.EnvironmentReviewerSet, observation.Observed(setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{user1}))), setting.ReviewerSetValue(setting.ReviewerSetOf(desired)))
	}
	cases := []struct {
		name   string
		in     reconciledSetting
		others []reconciledSetting
		want   setting.Value
		wantOK bool
	}{
		{
			name: "prevent self review with every reviewer declared removed takes false", in: inEnvironment(setting.EnvironmentPreventSelfReview, observation.Observed(setting.BoolValue(true)), setting.BoolValue(true)),
			others: []reconciledSetting{reviewers()}, want: setting.BoolValue(false), wantOK: true,
		},
		{name: "prevent self review with a declared reviewer is not decided", in: inEnvironment(setting.EnvironmentPreventSelfReview, observation.Observed(setting.BoolValue(false)), setting.BoolValue(true)), others: []reconciledSetting{reviewers(user1)}},
		{name: "prevent self review without declared reviewers is not decided", in: inEnvironment(setting.EnvironmentPreventSelfReview, observation.Observed(setting.BoolValue(false)), setting.BoolValue(true))},
		{name: "protection item of a created environment is not decided by another change", in: inEnvironment(setting.EnvironmentAdminBypass, absentParent, setting.BoolValue(true)), others: []reconciledSetting{creation}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, by, ok := valueDecidedByOtherChange(tc.in, append([]reconciledSetting{tc.in}, tc.others...))
			if ok != tc.wantOK || (ok && (!got.Equal(tc.want) || by != setting.EnvironmentReviewerSet)) {
				t.Errorf("valueDecidedByOtherChange() = %v, %s, %t, want %v decided by %s, %t", got, by, ok, tc.want, setting.EnvironmentReviewerSet, tc.wantOK)
			}
		})
	}
}

// TestObservedAtUpdate は、同じ変更計画が作成する Environment の保護設定の項目だけを、作成直後の値の観測値に読み替えることを確かめる。
func TestObservedAtUpdate(t *testing.T) {
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	creation := reconciledSetting{Unit: setting.EnvironmentUnit(production), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Result: Mismatch}
	observed := observationtest.ResultOf(observationtest.Environments(observation.Environment{ID: 8, Name: "staging", Protection: protectedByRule(setting.RequiredReviewers{Reviewers: []setting.Reviewer{}}, true)}))
	cases := []struct {
		name string
		unit setting.Unit
		want observation.SettingObservation[setting.Value]
	}{
		{name: "protection item of a created environment is its created value", unit: setting.EnvironmentSettingUnit(setting.EnvironmentAdminBypass, production), want: observation.Observed(setting.BoolValue(true))},
		{
			name: "setting of a created environment other than a protection item is the observation", unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, production),
			want: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)),
		},
		{name: "protection item of an existing environment is the observation", unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, staging), want: observation.Observed(setting.BoolValue(true))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observedAtUpdate(tc.unit, []reconciledSetting{creation}, observed); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("observedAtUpdate() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
