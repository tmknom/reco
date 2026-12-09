package changeplan

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestSettingPlan_Notes は、変更予定の注記の実在の事実が注記の判断に届くことと、注記の事実のテストにない入力の形を確かめる。
// 注記の一般規則はテスト用の事実で、注記ごとの遷移の条件は設定の定義のテストで確かめる。
//
//trace:checks FR-007
func TestSettingPlan_Notes(t *testing.T) {
	type conditions = setting.PrivateForkPullRequestWorkflowConditions
	plan := func(observed, desired conditions) SettingPlan {
		return SettingPlan{
			Unit:     setting.RepositorySettingUnit(setting.PrivateForkPullRequestWorkflows),
			Observed: observation.Observed(setting.PrivateForkPullRequestWorkflowConditionsValue(observed)),
			Desired:  setting.PrivateForkPullRequestWorkflowConditionsValue(desired),
			Judgment: judgmentOf(Mismatch),
		}
	}
	off := conditions{RunWorkflowsFromForkPullRequests: true}
	oidcDefault := setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true})
	cases := []struct {
		name string
		plan SettingPlan
		want []settingdef.PlannedChangeNoteKind
	}{
		{
			name: "enabling write tokens notes them",
			plan: plan(off, conditions{RunWorkflowsFromForkPullRequests: true, SendWriteTokensToWorkflows: true}),
			want: []settingdef.PlannedChangeNoteKind{settingdef.NoteWriteTokensSentToForkWorkflows},
		},
		{
			name: "oidc subject match notes nothing",
			plan: SettingPlan{Unit: setting.RepositorySettingUnit(setting.OIDCSubject), Observed: observation.Observed(oidcDefault), Desired: oidcDefault, Judgment: judgmentOf(Match)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.plan.Notes(); !slices.Equal(got, tc.want) {
				t.Errorf("Notes() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestNotesOf は、変更予定の注記の一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki の不一致には向きによらずデフォルトブランチの注記を、有効にする不一致にだけ OIDC の注記をこの並びで添える。
func TestNotesOf(t *testing.T) {
	definitions := settingdef.Definitions{PlannedChangeNotes: []settingdef.PlannedChangeNote{
		settingdef.NoteOnEveryChange(setting.HasWiki, settingdef.NoteDefaultBranchChanged),
		settingdef.NoteWhen(setting.HasWiki, settingdef.NoteOIDCSubjectChanged, func(_, desired setting.Value) bool { return desired.Bool() }),
	}}
	plan := func(observed, desired bool, result ReconciliationResult) SettingPlan {
		return SettingPlan{Unit: setting.RepositorySettingUnit(setting.HasWiki), Observed: observation.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired), Judgment: judgmentOf(result)}
	}
	cases := []struct {
		name string
		plan SettingPlan
		want []settingdef.PlannedChangeNoteKind
	}{
		{name: "mismatch satisfying every condition has every note in the order of the facts", plan: plan(false, true, Mismatch), want: []settingdef.PlannedChangeNoteKind{settingdef.NoteDefaultBranchChanged, settingdef.NoteOIDCSubjectChanged}},
		{name: "mismatch has only the notes whose condition holds", plan: plan(true, false, Mismatch), want: []settingdef.PlannedChangeNoteKind{settingdef.NoteDefaultBranchChanged}},
		{name: "not comparable has no note", plan: SettingPlan{Unit: setting.RepositorySettingUnit(setting.HasWiki), Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned), Desired: setting.BoolValue(true), Judgment: judgmentOf(NotComparable)}},
		{name: "setting without notes has no note", plan: SettingPlan{Unit: setting.RepositorySettingUnit(setting.HasIssues), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: judgmentOf(Mismatch)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := notesOf(tc.plan, definitions); !slices.Equal(got, tc.want) {
				t.Errorf("notesOf() = %v, want %v", got, tc.want)
			}
		})
	}
}
