package changeplanjson

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// TestCurrentOf は、計画時の観測結果を、値、観測不能の理由、存在の別のフィールドで持ち、失われる値を Environment の削除だけに持たせることを確かめる。
//
//trace:checks FR-007 FR-014 QR-002
func TestCurrentOf(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	region := mustVariableName(t, "REGION")
	environment := setting.Unit{Key: setting.EnvironmentResource, Environment: production}
	deletedValue := setting.EnvironmentDeletedValue{
		DeploymentBranchPolicy: setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicyAll},
		ReviewerSet:            setting.ReviewerSetOf(nil),
		PreventSelfReview:      false,
		WaitTimer:              0,
		AdminBypass:            true,
	}
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "a variable to create is absent",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.RepositoryVariable, Variable: region}, Observed: github.Observed(setting.Absent()), Desired: setting.VariableValue("eu"),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
			},
			want: `{"existence": "absent"}`,
		},
		{
			name: "a variable to delete is present with the value it loses",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.RepositoryVariable, Variable: region}, Observed: github.Observed(setting.VariableValue("us")), Desired: setting.Absent(),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
			},
			want: `{"existence": "present", "value": "us"}`,
		},
		{
			name: "an environment to delete is present with the settings it loses",
			s: changeplan.SettingPlan{
				Unit: environment, Observed: github.Observed(setting.Present()), Desired: setting.Absent(),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
				EnvironmentDeletionLoss: &changeplan.EnvironmentDeletionLoss{DeletedValue: deletedValue},
			},
			want: `{"existence": "present", "settings": {"deployment_branch_policy": {"mode": "all"}, "reviewers": [], "prevent_self_review": false, "wait_timer": 0, "can_admins_bypass": true}}`,
		},
		{
			name: "an environment to delete whose lost settings reco cannot show is present without settings",
			s: changeplan.SettingPlan{
				Unit: environment, Observed: github.Observed(setting.Present()), Desired: setting.Absent(),
				Result: changeplan.Mismatch, Applicability: changeplan.NotApplicable(changeplan.NotApplicableUnknownValue),
			},
			want: `{"existence": "present"}`,
		},
		{
			name: "a ruleset with uninterpreted parts is present with the reason",
			s: changeplan.SettingPlan{
				Unit: rulesetUnit(t, "main"), Observed: github.Unavailable[setting.Value](github.UnavailableUninterpretedParts), Desired: setting.Absent(),
				Result: changeplan.NotComparable, Applicability: changeplan.NotApplicable(changeplan.NotApplicableUninterpretedParts),
				UninterpretedParts: []github.UninterpretedPart{{Kind: github.UninterpretedRuleType, Name: "workflows"}},
			},
			want: `{"existence": "present", "unavailable_reason": "uninterpreted_parts"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jsonValue(t, currentOf(tc.s))

			if want := decodeJSON(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("currentOf() = %v, want %v", got, want)
			}
			if err := strictRepositoryPlan(t).Validate(repositoryPlanJSON(t, tc.s)); err != nil {
				t.Errorf("the repository plan does not conform to the schema: %v", err)
			}
		})
	}
}

// TestCurrentOf_SettingsHaveEveryEnvironmentSetting は、失われる値のキーが、Environment の中の設定の宣言のキーと一致することを確かめる。
// Environment の中の設定を足して、失われる値に足し忘れたら失敗させる。
func TestCurrentOf_SettingsHaveEveryEnvironmentSetting(t *testing.T) {
	s := environmentDeletion(t, setting.EnvironmentDeletedValue{
		DeploymentBranchPolicy: setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicyAll},
		ReviewerSet:            setting.ReviewerSetOf(nil),
	})

	settings := jsonValue(t, currentOf(s)).(map[string]any)["settings"].(map[string]any)

	got := slices.Sorted(maps.Keys(settings))
	var want []string
	for _, key := range setting.EnvironmentSettingUnits() {
		want = append(want, key.DeclaredKeyName())
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("keys of settings = %v, want %v", got, want)
	}
}

// TestCurrentOf_SettingsAreInTheDeclarationShape は、失われる値を、表示の表記ではなく設定宣言と同じ形で持ち、担当者の login を持たないことを確かめる。
//
//trace:checks FR-007 FR-014 QR-002
func TestCurrentOf_SettingsAreInTheDeclarationShape(t *testing.T) {
	user := setting.Reviewer{Type: setting.ReviewerUser, ID: 1}
	team := setting.Reviewer{Type: setting.ReviewerTeam, ID: 2}
	s := environmentDeletion(t, setting.EnvironmentDeletedValue{
		DeploymentBranchPolicy: setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicySelected, Patterns: []setting.DeploymentPattern{
			{Type: setting.DeploymentPatternBranch, Name: "main"}, {Type: setting.DeploymentPatternTag, Name: "v*"},
		}},
		ReviewerSet:       setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{user, team}, Logins: map[setting.Reviewer]string{user: "octocat"}}),
		PreventSelfReview: true,
		WaitTimer:         30,
		AdminBypass:       false,
	})

	got := jsonValue(t, currentOf(s))

	want := decodeJSON(t, `{"existence": "present", "settings": {
		"deployment_branch_policy": {"mode": "selected", "patterns": [{"type": "branch", "name": "main"}, {"type": "tag", "name": "v*"}]},
		"reviewers": [{"type": "User", "id": 1}, {"type": "Team", "id": 2}],
		"prevent_self_review": true,
		"wait_timer": 30,
		"can_admins_bypass": false
	}}`)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("currentOf() = %v, want %v", got, want)
	}
	if err := strictRepositoryPlan(t).Validate(repositoryPlanJSON(t, s)); err != nil {
		t.Errorf("the repository plan does not conform to the schema: %v", err)
	}
}

// environmentDeletion は、失われる値 deletedValue の全体を示せる、production の Environment の削除の変更予定を返す。
func environmentDeletion(t *testing.T, deletedValue setting.EnvironmentDeletedValue) changeplan.SettingPlan {
	t.Helper()
	return changeplan.SettingPlan{
		Unit:     setting.Unit{Key: setting.EnvironmentResource, Environment: mustEnvironmentName(t, "production")},
		Observed: github.Observed(setting.Present()), Desired: setting.Absent(),
		Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
		EnvironmentDeletionLoss: &changeplan.EnvironmentDeletionLoss{DeletedValue: deletedValue},
	}
}

func rulesetUnit(t *testing.T, name string) setting.Unit {
	t.Helper()
	ruleset, err := setting.ParseRulesetName(name)
	if err != nil {
		t.Fatalf("ParseRulesetName(%q) error = %v", name, err)
	}
	return setting.Unit{Key: setting.RulesetResource, Ruleset: ruleset}
}
