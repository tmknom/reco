package changeplanjson

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// TestDesiredOf は、期待値を、設定では値だけ、リポジトリリソースでは存在と、値を持つ種類なら値で持つことを確かめる。
//
//trace:checks FR-007 FR-014 QR-002
func TestDesiredOf(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	region := mustVariableName(t, "REGION")
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "a setting has only the value",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.HasWiki}, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
			},
			want: `{"value": false}`,
		},
		{
			name: "an existing variable has the existence and the value",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.EnvironmentVariable, Environment: production, Variable: region}, Observed: github.Observed(setting.Absent()), Desired: setting.VariableValue(""),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
			},
			want: `{"existence": "present", "value": ""}`,
		},
		{
			name: "an existing environment has only the existence",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Observed: github.Observed(setting.Absent()), Desired: setting.Present(),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
			},
			want: `{"existence": "present"}`,
		},
		{
			name: "an absent variable has only the existence",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.RepositoryVariable, Variable: region}, Observed: github.Observed(setting.VariableValue("us")), Desired: setting.Absent(),
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
			},
			want: `{"existence": "absent"}`,
		},
		{
			name: "an absent variable of an absent environment has only the existence",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.EnvironmentVariable, Environment: production, Variable: region}, Observed: github.Unavailable[setting.Value](github.UnavailableEnvironmentAbsent), Desired: setting.Absent(),
				Result: changeplan.NotComparable, Applicability: changeplan.Applicable(),
			},
			want: `{"existence": "absent"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jsonValue(t, desiredOf(tc.s))

			if want := decodeJSON(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("desiredOf() = %v, want %v", got, want)
			}
			if err := strictRepositoryPlan(t).Validate(repositoryPlanJSON(t, tc.s)); err != nil {
				t.Errorf("the repository plan does not conform to the schema: %v", err)
			}
		})
	}
}

// TestDesiredOf_ImpliedSettings は、Actions が無効なリポジトリの Actions 許可ポリシーの変更予定だけが、Actions を有効にすることを期待値に含めることを確かめる。
//
//trace:checks FR-007 FR-014 QR-002
func TestDesiredOf_ImpliedSettings(t *testing.T) {
	localOnly := setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly)
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "the policy of a repository whose actions are disabled enables actions",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.AllowedActions}, Observed: github.Unavailable[setting.Value](github.UnavailableActionsDisabled), Desired: localOnly,
				Result: changeplan.NotComparable, Applicability: changeplan.Applicable(),
			},
			want: `{"value": "local_only", "implied_settings": [{"key": "actions.permissions.enabled", "value": true}]}`,
		},
		{
			name: "the policy of a repository whose actions are enabled does not imply a setting",
			s: changeplan.SettingPlan{
				Unit: setting.Unit{Key: setting.AllowedActions}, Observed: github.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)), Desired: localOnly,
				Result: changeplan.Mismatch, Applicability: changeplan.Applicable(),
			},
			want: `{"value": "local_only"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jsonValue(t, desiredOf(tc.s))

			if want := decodeJSON(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("desiredOf() = %v, want %v", got, want)
			}
			if err := strictRepositoryPlan(t).Validate(repositoryPlanJSON(t, tc.s)); err != nil {
				t.Errorf("the repository plan does not conform to the schema: %v", err)
			}
		})
	}
}
