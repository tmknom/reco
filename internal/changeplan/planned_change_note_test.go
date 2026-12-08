package changeplan

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestSettingPlan_Notes は、変更予定の注記が、実行条件の不一致のうち、書き込みトークンか Secrets と Variables の送信を
// 効いていない状態から効いている状態に変える項目にだけ、項目の並びで付くことを確かめる。
//
//trace:checks FR-007
func TestSettingPlan_Notes(t *testing.T) {
	type conditions = setting.PrivateForkPullRequestWorkflowConditions
	plan := func(observed, desired conditions, result ReconciliationResult) SettingPlan {
		return SettingPlan{
			Unit:     setting.RepositorySettingUnit(setting.PrivateForkPullRequestWorkflows),
			Observed: observation.Observed(setting.PrivateForkPullRequestWorkflowConditionsValue(observed)),
			Desired:  setting.PrivateForkPullRequestWorkflowConditionsValue(desired),
			Judgment: judgmentOf(result),
		}
	}
	off := conditions{RunWorkflowsFromForkPullRequests: true}
	cases := []struct {
		name string
		plan SettingPlan
		want []settingdef.PlannedChangeNoteKind
	}{
		{
			name: "enabling write tokens notes them",
			plan: plan(off, conditions{RunWorkflowsFromForkPullRequests: true, SendWriteTokensToWorkflows: true}, Mismatch),
			want: []settingdef.PlannedChangeNoteKind{settingdef.NoteWriteTokensSentToForkWorkflows},
		},
		{
			name: "enabling secrets and variables notes them",
			plan: plan(off, conditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}, Mismatch),
			want: []settingdef.PlannedChangeNoteKind{settingdef.NoteSecretsAndVariablesSentToForkWorkflows},
		},
		{
			// GitHub は実行を許可しないあいだ送信を false で返すが、reco はこの関係を取得契約にしないため、効いている値で比べる
			name: "enabling runs with transmissions observed as true but not in effect notes both",
			plan: plan(conditions{SendWriteTokensToWorkflows: true, SendSecretsAndVariables: true}, conditions{RunWorkflowsFromForkPullRequests: true, SendWriteTokensToWorkflows: true, SendSecretsAndVariables: true}, Mismatch),
			want: []settingdef.PlannedChangeNoteKind{settingdef.NoteWriteTokensSentToForkWorkflows, settingdef.NoteSecretsAndVariablesSentToForkWorkflows},
		},
		{
			name: "keeping write tokens enabled while changing approval notes nothing",
			plan: plan(conditions{RunWorkflowsFromForkPullRequests: true, SendWriteTokensToWorkflows: true}, conditions{RunWorkflowsFromForkPullRequests: true, SendWriteTokensToWorkflows: true, RequireApprovalForForkPullRequestWorkflows: true}, Mismatch),
		},
		{
			name: "keeping secrets and variables enabled while changing approval notes nothing",
			plan: plan(conditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}, conditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true, RequireApprovalForForkPullRequestWorkflows: true}, Mismatch),
		},
		{
			name: "disabling secrets and variables notes nothing",
			plan: plan(conditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}, off, Mismatch),
		},
		{
			name: "enabling runs without sending tokens or secrets notes nothing",
			plan: plan(conditions{}, off, Mismatch),
		},
		{
			name: "not comparable conditions on a public repository note nothing",
			plan: SettingPlan{
				Unit:     setting.RepositorySettingUnit(setting.PrivateForkPullRequestWorkflows),
				Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPublic)),
				Desired:  setting.PrivateForkPullRequestWorkflowConditionsValue(conditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}),
				Judgment: NotComparableJudgment(Applicable()),
			},
		},
		{
			name: "oidc subject mismatch in use_default notes the subject change",
			plan: oidcPlan(oidcDefault(nil), oidcKeys(nil, "repo"), Mismatch),
			want: []settingdef.PlannedChangeNoteKind{settingdef.NoteOIDCSubjectChanged},
		},
		{
			name: "oidc subject mismatch only in the declared immutable subject notes the subject change",
			plan: oidcPlan(oidcDefault(new(false)), oidcDefault(new(true)), Mismatch),
			want: []settingdef.PlannedChangeNoteKind{settingdef.NoteOIDCSubjectChanged},
		},
		{
			name: "oidc subject match notes nothing",
			plan: oidcPlan(oidcDefault(nil), oidcDefault(nil), Match),
		},
		{
			name: "default branch mismatch notes that what relies on the default branch moves",
			plan: SettingPlan{Unit: setting.RepositorySettingUnit(setting.DefaultBranch), Observed: observation.Observed(setting.DefaultBranchValue("main")), Desired: setting.DefaultBranchValue("develop"), Judgment: MismatchJudgment(Applicable())},
			want: []settingdef.PlannedChangeNoteKind{settingdef.NoteDefaultBranchChanged},
		},
		{
			name: "default branch match notes nothing",
			plan: SettingPlan{Unit: setting.RepositorySettingUnit(setting.DefaultBranch), Observed: observation.Observed(setting.DefaultBranchValue("main")), Desired: setting.DefaultBranchValue("main"), Judgment: MatchJudgment()},
		},
		{
			name: "setting other than the conditions notes nothing",
			plan: SettingPlan{Unit: setting.RepositorySettingUnit(setting.CanApprovePullRequestReviews), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())},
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

func oidcDefault(immutable *bool) setting.OIDCSubjectCustomization {
	return setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: immutable}
}

func oidcKeys(immutable *bool, keys ...string) setting.OIDCSubjectCustomization {
	return setting.OIDCSubjectCustomization{IncludeClaimKeys: keys, UseImmutableSubject: immutable}
}

func oidcPlan(observed, desired setting.OIDCSubjectCustomization, result ReconciliationResult) SettingPlan {
	return SettingPlan{
		Unit:     setting.RepositorySettingUnit(setting.OIDCSubject),
		Observed: observation.Observed(setting.OIDCSubjectCustomizationValue(observed)),
		Desired:  setting.OIDCSubjectCustomizationValue(desired),
		Judgment: judgmentOf(result),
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
