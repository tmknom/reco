package changeplanjson

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// TestPlannedChangeOf は、識別の名前を key と別のフィールドに置き、副作用と注記がなくても空の配列を持つことを確かめる。
// 名前に . を含む Environment で、表示の名前 (environments.prod.eu.wait_timer) を key にする誤りを検出する。
//
//trace:checks FR-007 FR-014 QR-002
func TestPlannedChangeOf(t *testing.T) {
	s := changeplan.SettingPlan{
		Unit:     setting.Unit{Key: setting.EnvironmentWaitTimer, Environment: mustEnvironmentName(t, "prod.eu")},
		Observed: github.Observed(setting.WaitTimerValue(5)), Desired: setting.WaitTimerValue(10),
		Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}

	got := jsonValue(t, plannedChangeOf(s, applicabilityOfPlan(s)))

	want := decodeJSON(t, `{
		"key": "environments.wait_timer", "environment": "prod.eu",
		"current": {"value": 5}, "desired": {"value": 10}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": []
	}`)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plannedChangeOf() = %v, want %v", got, want)
	}
	if err := strictRepositoryPlan(t).Validate(repositoryPlanJSON(t, s)); err != nil {
		t.Errorf("the repository plan does not conform to the schema: %v", err)
	}
}

// TestPlannedChangeOf_KindDerivedByReceiver は、JSON 表示仕様が受け手に示す変更の種類の導き方で、作成、値の変更、削除が導けることを確かめる。
// 存在を判定できない変更予定は、どの種類に導かれても適用不能として出る。
//
//trace:checks FR-007 FR-014 QR-002
func TestPlannedChangeOf_KindDerivedByReceiver(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	region := mustVariableName(t, "REGION")
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "creating an environment is a creation",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Observed: github.Observed(setting.Absent()), Desired: setting.Present(),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "creation",
		},
		{
			name: "creating a variable is a creation",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.RepositoryVariable, Variable: region}, Observed: github.Observed(setting.Absent()), Desired: setting.VariableValue("eu"),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "creation",
		},
		{
			name: "changing a variable is a value change",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.RepositoryVariable, Variable: region}, Observed: github.Observed(setting.VariableValue("us")), Desired: setting.VariableValue("eu"),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "value change",
		},
		{
			name: "deleting a variable is a deletion",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.RepositoryVariable, Variable: region}, Observed: github.Observed(setting.VariableValue("us")), Desired: setting.Absent(),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "deletion",
		},
		{
			name: "changing a setting is a value change",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.HasWiki}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: "value change",
		},
		{
			name: "declaring an environment whose existence is unknown is a value change that is not applicable",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Observed: github.Unavailable[setting.Value](github.UnavailableExistenceUnknown), Desired: setting.Present(),
				Judgment: changeplan.NotComparableJudgment(changeplan.NotApplicable(changeplan.NotApplicableExistenceUnknown)),
			},
			want: "value change",
		},
		{
			name: "declaring the absence of an environment whose existence is unknown is a deletion that is not applicable",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Observed: github.Unavailable[setting.Value](github.UnavailableExistenceUnknown), Desired: setting.Absent(),
				Judgment: changeplan.NotComparableJudgment(changeplan.NotApplicable(changeplan.NotApplicableExistenceUnknown)),
			},
			want: "deletion",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			change := jsonValue(t, plannedChangeOf(tc.s, applicabilityOfPlan(tc.s))).(map[string]any)

			if got := derivedKind(change); got != tc.want {
				t.Errorf("derived kind of %v = %q, want %q", change, got, tc.want)
			}
			if err := strictRepositoryPlan(t).Validate(repositoryPlanJSON(t, tc.s)); err != nil {
				t.Errorf("the repository plan does not conform to the schema: %v", err)
			}
		})
	}
}

// derivedKind は、JSON 表示仕様の導き方で、変更予定 change の変更の種類を返す。
func derivedKind(change map[string]any) string {
	current, desired := change["current"].(map[string]any), change["desired"].(map[string]any)
	switch {
	case desired["existence"] == "absent":
		return "deletion"
	case current["existence"] == "absent" && desired["existence"] == "present":
		return "creation"
	}
	return "value change"
}
