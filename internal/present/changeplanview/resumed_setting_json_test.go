package changeplanview

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestResumedSettingsOf は、再開する設定を計画の並びで、設定の識別と確からしさだけで持つことを確かめる。
//
//trace:checks FR-007 FR-014 QR-002
func TestResumedSettingsOf(t *testing.T) {
	enabling := func(resumed []changeplan.ResumedSetting) changeplan.SettingPlan {
		return changeplan.SettingPlan{
			Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
			Judgment: changeplan.MismatchJudgment(changeplan.Applicable()), ResumedSettings: resumed,
		}
	}
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "a planned change without resumed settings has none",
			s:    enabling(nil),
			want: `[]`,
		},
		{
			name: "resumed settings are in the order of the plan with their certainty",
			s: enabling(append(
				resumedByActions(setting.AllowedActions, setting.SHAPinningRequired),
				changeplan.ResumedSetting{Setting: setting.DefaultSetupState, By: setting.ActionsEnabled, Certainty: changeplan.ResumesIfKept},
			)),
			want: `[
				{"key": "actions.permissions.allowed_actions", "certainty": "certain"},
				{"key": "actions.permissions.sha_pinning_required", "certainty": "certain"},
				{"key": "security.code_scanning_default_setup.state", "certainty": "possible"}
			]`,
		},
		{
			// 設定の定義の事実には Environment の中の設定を再開させるものがないが、計画の一般規則は変更予定と同じ Environment の設定として添える
			name: "a resumed setting in an environment has the environment of the planned change",
			s: changeplan.SettingPlan{
				Unit:     setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, mustEnvironmentName(t, "prod.eu")),
				Observed: observation.Observed(setting.ReviewerSetValue(setting.ReviewerSetOf(nil))),
				Desired:  setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
				ResumedSettings: []changeplan.ResumedSetting{
					{Setting: setting.EnvironmentWaitTimer, By: setting.EnvironmentReviewerSet, Certainty: changeplan.ResumesWithKeptValue},
				},
			},
			want: `[{"key": "environments.wait_timer", "environment": "prod.eu", "certainty": "certain"}]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jsonValue(t, resumedSettingsOf(tc.s))

			if want := decodeJSON(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("resumedSettingsOf() = %v, want %v", got, want)
			}
			if err := strictRepositoryPlan(t).Validate(repositoryPlanJSON(t, tc.s)); err != nil {
				t.Errorf("the repository plan does not conform to the schema: %v", err)
			}
		})
	}
}

//trace:checks FR-007 FR-014 QR-002
func TestResumeCertaintyWord(t *testing.T) {
	cases := []struct {
		certainty changeplan.ResumeCertainty
		want      string
	}{
		{certainty: changeplan.ResumesWithKeptValue, want: "certain"},
		{certainty: changeplan.ResumesIfKept, want: "possible"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			if got := resumeCertaintyWord(tc.certainty); got != tc.want {
				t.Errorf("resumeCertaintyWord(%d) = %q, want %q", tc.certainty, got, tc.want)
			}
		})
	}
}

func TestResumeCertaintyWord_UndefinedCertaintyPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("resumeCertaintyWord() did not panic")
		}
	}()
	resumeCertaintyWord(changeplan.ResumeCertainty(0))
}
