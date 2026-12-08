package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestRulesetChangeOf は、Ruleset の変更予定を、計画時の観測から更新エンドポイントを選んだ更新操作一つの論理的な設定変更にし、
// 計画時の観測を変更前提の基準にすることと、作成と値の変更は宣言の値を送り、削除は存在しないことを送ることを確かめる。
//
//trace:checks INV-001 INV-004 FR-010 FR-011
func TestRulesetChangeOf(t *testing.T) {
	name := mustRulesetName(t, "protect")
	unit := setting.RulesetUnit(name)
	desired := setting.RulesetValue(protectRuleset())
	disabled := protectRuleset()
	disabled.Enforcement = setting.RulesetEnforcementDisabled
	cases := []struct {
		name         string
		observed     setting.Value
		identity     RulesetIdentityBasis
		desired      setting.Value
		wantEndpoint settingdef.UpdateEndpoint
		wantSent     setting.Value
	}{
		{name: "absent ruleset is a creation based on its absence without an ID", observed: setting.Absent(), desired: desired, wantEndpoint: settingdef.RulesetCreationEndpoint(name), wantSent: desired},
		{
			name: "different value is a value update based on the planned value and ID", observed: setting.RulesetValue(disabled), identity: ObservedRulesetIdentityBasis(42), desired: desired,
			wantEndpoint: settingdef.RulesetValueUpdateEndpoint(name), wantSent: desired,
		},
		{
			name: "declared absence of an existing ruleset is a deletion based on the planned value and ID sending its absence", observed: setting.RulesetValue(disabled), identity: ObservedRulesetIdentityBasis(42),
			desired: setting.Absent(), wantEndpoint: settingdef.RulesetDeletionEndpoint(name), wantSent: setting.Absent(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := SettingPlan{Unit: unit, Observed: observation.Observed(tc.observed), Desired: tc.desired, RulesetIdentityBasis: tc.identity, Judgment: MismatchJudgment(Applicable())}
			want := LogicalChange{
				ManagedSettings: []configuration.ManagedSetting{{Unit: unit, Desired: tc.desired}},
				Operations: []UpdateOperation{{
					Endpoint: tc.wantEndpoint, SentValues: []settingdef.SentValue{settingdef.SendValue(unit, tc.wantSent)},
					PreconditionBases: []PreconditionBasis{{Unit: unit, AnticipatedValue: AnticipateValue(tc.observed), RulesetIdentityBasis: tc.identity}},
				}},
			}
			if got := rulesetChangeOf(s); !reflect.DeepEqual(got, want) {
				t.Errorf("rulesetChangeOf() = %+v, want %+v", got, want)
			}
		})
	}

	// 不一致でない計画を、作成とも値の変更とも削除とも取り違えない。
	// 値の変更と削除の ID の基準は、承認の前の検査 (checkUpdateOperation) が確かめる
	panics := []struct {
		name string
		plan SettingPlan
	}{
		{name: "matched ruleset panics", plan: SettingPlan{Unit: unit, Observed: observation.Observed(desired), Desired: desired, Judgment: MatchJudgment()}},
		{name: "absent ruleset declared absent panics", plan: SettingPlan{Unit: unit, Observed: observation.Observed(setting.Absent()), Desired: setting.Absent(), Judgment: MismatchJudgment(Applicable())}},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("rulesetChangeOf() did not panic")
				}
			}()
			rulesetChangeOf(tc.plan)
		})
	}
}

// TestUpdateOperation_AnticipatedRulesetID は、更新操作の宛先の ID を、変更前提の基準のうち更新操作の管理の単位のものから返し、基準がなければ偽を返すことを確かめる。
//
//trace:checks INV-004
func TestUpdateOperation_AnticipatedRulesetID(t *testing.T) {
	name := mustRulesetName(t, "protect")
	unit := setting.RulesetUnit(name)
	other := rulesetUnit(t, "release")
	// operation は、protect の値を変える更新操作で、基準を bases にしたもの。
	operation := func(bases ...PreconditionBasis) UpdateOperation {
		return UpdateOperation{
			Endpoint: settingdef.RulesetValueUpdateEndpoint(name), SentValues: []settingdef.SentValue{settingdef.SendValue(unit, setting.RulesetValue(protectRuleset()))}, PreconditionBases: bases,
		}
	}
	cases := []struct {
		name      string
		operation UpdateOperation
		wantID    observation.RulesetID
		wantOK    bool
	}{
		{
			name:      "ID of the basis of its own ruleset is returned",
			operation: operation(PreconditionBasis{Unit: other, RulesetIdentityBasis: ObservedRulesetIdentityBasis(7)}, PreconditionBasis{Unit: unit, RulesetIdentityBasis: ObservedRulesetIdentityBasis(42)}),
			wantID:    42, wantOK: true,
		},
		{name: "precondition basis of another ruleset has no ID", operation: operation(PreconditionBasis{Unit: other, RulesetIdentityBasis: ObservedRulesetIdentityBasis(7)})},
		{name: "precondition basis without an observed ID has no ID", operation: operation(PreconditionBasis{Unit: unit})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := tc.operation.AnticipatedRulesetID(); got != tc.wantID || ok != tc.wantOK {
				t.Errorf("AnticipatedRulesetID() = %v, %t, want %v, %t", got, ok, tc.wantID, tc.wantOK)
			}
		})
	}
}
