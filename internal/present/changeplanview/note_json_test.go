package changeplanview

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestNotesOf は、注記の種類を、default の表示が Note: を添える変更予定に限り、同じ並びで持つことを確かめる。
//
//trace:checks FR-007 FR-014 QR-002
func TestNotesOf(t *testing.T) {
	conditions := func(run, write, secrets bool) setting.Value {
		return setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{
			RunWorkflowsFromForkPullRequests: run, SendWriteTokensToWorkflows: write, SendSecretsAndVariables: secrets, RequireApprovalForForkPullRequestWorkflows: true,
		})
	}
	cases := []struct {
		name string
		s    changeplan.SettingPlan
		want string
	}{
		{
			name: "a planned change without notes has none",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.HasWiki), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
			},
			want: `[]`,
		},
		{
			name: "sending write tokens and secrets to fork workflows has both notes in the order of the display",
			s: changeplan.SettingPlan{
				Unit: setting.RepositorySettingUnit(setting.PrivateForkPullRequestWorkflows), Observed: observation.Observed(conditions(false, false, false)), Desired: conditions(true, true, true),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
				Notes:    []changeplan.PlannedChangeNote{{Kind: settingdef.NoteWriteTokensSentToForkWorkflows}, {Kind: settingdef.NoteSecretsAndVariablesSentToForkWorkflows}},
			},
			want: `[{"kind": "write_tokens_sent_to_fork_workflows"}, {"kind": "secrets_and_variables_sent_to_fork_workflows"}]`,
		},
		{
			name: "deleting an environment that rulesets keep requiring has the kind without the ruleset names",
			s: changeplan.SettingPlan{
				Unit: setting.EnvironmentUnit(mustEnvironmentName(t, "production")), Observed: observation.Observed(setting.Present()), Desired: setting.Absent(),
				Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
				Notes: []changeplan.PlannedChangeNote{{
					Kind: settingdef.NoteEnvironmentStillRequiredByRulesets, ReferringUnits: []setting.Unit{rulesetUnit(t, "protect")},
				}},
			},
			want: `[{"kind": "environment_still_required_by_rulesets"}]`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := jsonValue(t, notesOf(tc.s))

			if want := decodeJSON(t, tc.want); !reflect.DeepEqual(got, want) {
				t.Errorf("notesOf() = %v, want %v", got, want)
			}
			if err := strictRepositoryPlan(t).Validate(repositoryPlanJSON(t, tc.s)); err != nil {
				t.Errorf("the repository plan does not conform to the schema: %v", err)
			}
		})
	}
}

//trace:checks FR-007 FR-014 QR-002
func TestPlannedChangeNoteWord(t *testing.T) {
	cases := []struct {
		note settingdef.PlannedChangeNoteKind
		want string
	}{
		{note: settingdef.NoteWriteTokensSentToForkWorkflows, want: "write_tokens_sent_to_fork_workflows"},
		{note: settingdef.NoteSecretsAndVariablesSentToForkWorkflows, want: "secrets_and_variables_sent_to_fork_workflows"},
		{note: settingdef.NoteOIDCSubjectChanged, want: "oidc_subject_changed"},
		{note: settingdef.NoteDefaultBranchChanged, want: "default_branch_changed"},
		{note: settingdef.NoteEnvironmentStillRequiredByRulesets, want: "environment_still_required_by_rulesets"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			if got := plannedChangeNoteWord(tc.note); got != tc.want {
				t.Errorf("plannedChangeNoteWord(%d) = %q, want %q", tc.note, got, tc.want)
			}
		})
	}
}

func TestPlannedChangeNoteWord_UndefinedNotePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("plannedChangeNoteWord() did not panic")
		}
	}()
	plannedChangeNoteWord(settingdef.PlannedChangeNoteKind(0))
}
