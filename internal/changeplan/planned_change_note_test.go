package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestNotesOf_Wiring は、変更予定の注記の実在の事実が注記の判断に届くことと、注記の事実のテストにない入力の形を確かめる。
// 注記の一般規則はテスト用の事実で、注記ごとの遷移の条件は設定の定義のテストで確かめる。
//
//trace:checks FR-007
func TestNotesOf_Wiring(t *testing.T) {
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
	deletion := SettingPlan{
		Unit: setting.EnvironmentUnit(mustEnvironmentName(t, "production")), Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), Judgment: judgmentOf(Mismatch),
	}
	requiringProduction := SettingPlan{
		Unit: rulesetUnit(t, "protect"), Observed: observation.Observed(protectRulesetRequiring("production")), Desired: protectRulesetRequiring("production"), Judgment: judgmentOf(Match),
	}
	cases := []struct {
		name     string
		plan     SettingPlan
		settings []SettingPlan
		observed observation.Result
		want     []PlannedChangeNote
	}{
		{
			name: "enabling write tokens notes them",
			plan: plan(off, conditions{RunWorkflowsFromForkPullRequests: true, SendWriteTokensToWorkflows: true}),
			want: []PlannedChangeNote{{Kind: settingdef.NoteWriteTokensSentToForkWorkflows}},
		},
		{
			name: "oidc subject match notes nothing",
			plan: SettingPlan{Unit: setting.RepositorySettingUnit(setting.OIDCSubject), Observed: observation.Observed(oidcDefault), Desired: oidcDefault, Judgment: judgmentOf(Match)},
		},
		{
			name:     "deleting an environment a declared ruleset keeps requiring notes the ruleset",
			plan:     deletion,
			settings: []SettingPlan{deletion, requiringProduction},
			observed: observationtest.ResultOf(observationtest.Environments(observation.Environment{ID: 1, Name: "production", Protection: unprotected()})),
			want:     []PlannedChangeNote{{Kind: settingdef.NoteEnvironmentStillRequiredByRulesets, ReferringUnits: []setting.Unit{requiringProduction.Unit}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := notesOf(tc.plan, tc.settings, tc.observed, settingdef.All()); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("notesOf() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestNotesOf は、変更予定の注記の一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki の不一致には向きによらずデフォルトブランチの注記を、有効にする不一致にだけ OIDC の注記をこの並びで添え、
// Environment の不一致には向きによらずデフォルトブランチの注記を添え、Ruleset が名前を持ち続ける Environment の削除に OIDC の注記を添える。
func TestNotesOf(t *testing.T) {
	definitions := settingdef.Definitions{
		TransitionNotes: []settingdef.TransitionNote{
			settingdef.NoteOnEveryChange(setting.HasWiki, settingdef.NoteDefaultBranchChanged),
			settingdef.NoteWhen(setting.HasWiki, settingdef.NoteOIDCSubjectChanged, func(_, desired setting.Value) bool { return desired.Bool() }),
			settingdef.NoteOnEveryChange(setting.EnvironmentResource, settingdef.NoteDefaultBranchChanged),
		},
		References: []settingdef.Reference{requiredDeploymentsNotingOIDC()},
	}
	plan := func(observed, desired bool, result ReconciliationResult) SettingPlan {
		return SettingPlan{Unit: setting.RepositorySettingUnit(setting.HasWiki), Observed: observation.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired), Judgment: judgmentOf(result)}
	}
	deletion := SettingPlan{
		Unit: setting.EnvironmentUnit(mustEnvironmentName(t, "legacy")), Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), Judgment: judgmentOf(Mismatch),
	}
	requiringLegacy := SettingPlan{
		Unit: rulesetUnit(t, "protect"), Observed: observation.Observed(protectRulesetRequiring("legacy")), Desired: protectRulesetRequiring("legacy"), Judgment: judgmentOf(Match),
	}
	cases := []struct {
		name     string
		plan     SettingPlan
		settings []SettingPlan
		observed observation.Result
		want     []PlannedChangeNote
	}{
		{name: "mismatch satisfying every condition has every note in the order of the facts", plan: plan(false, true, Mismatch), want: []PlannedChangeNote{{Kind: settingdef.NoteDefaultBranchChanged}, {Kind: settingdef.NoteOIDCSubjectChanged}}},
		{name: "mismatch has only the notes whose condition holds", plan: plan(true, false, Mismatch), want: []PlannedChangeNote{{Kind: settingdef.NoteDefaultBranchChanged}}},
		{name: "not comparable has no note", plan: SettingPlan{Unit: setting.RepositorySettingUnit(setting.HasWiki), Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned), Desired: setting.BoolValue(true), Judgment: judgmentOf(NotComparable)}},
		{name: "setting without notes has no note", plan: SettingPlan{Unit: setting.RepositorySettingUnit(setting.HasIssues), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: judgmentOf(Mismatch)}},
		{
			name: "deletion has the transition notes before the notes of the references it leaves", plan: deletion, settings: []SettingPlan{deletion, requiringLegacy},
			observed: observationtest.ResultOf(observationtest.Environments(observation.Environment{ID: 1, Name: "legacy", Protection: unprotected()})),
			want:     []PlannedChangeNote{{Kind: settingdef.NoteDefaultBranchChanged}, {Kind: settingdef.NoteOIDCSubjectChanged, ReferringUnits: []setting.Unit{requiringLegacy.Unit}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := notesOf(tc.plan, tc.settings, tc.observed, definitions); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("notesOf() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestStillReferencedNotes は、参照先を削除する変更予定に、計画の実行のあとも名前を持ち続ける管理設定を挙げた注記を添える一般規則を、テスト用の事実で確かめる。
// テスト用の事実は、Ruleset の required_deployments の Environment の参照に OIDC の注記を持たせ、注記を持たないデフォルトブランチの参照を並べる。
// 削除する Environment は宣言 legacy で、GitHub 上の綴りは Legacy である。
func TestStillReferencedNotes(t *testing.T) {
	definitions := settingdef.Definitions{References: []settingdef.Reference{
		settingdef.ReferenceToBranch(setting.DefaultBranch, setting.Value.DefaultBranch), requiredDeploymentsNotingOIDC(),
	}}
	observed := observationtest.ResultOf(observationtest.Environments(
		observation.Environment{ID: 1, Name: "staging", Protection: unprotected()}, observation.Environment{ID: 2, Name: "Legacy", Protection: unprotected()},
	))
	legacy := setting.EnvironmentUnit(mustEnvironmentName(t, "legacy"))
	deletion := SettingPlan{Unit: legacy, Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), Judgment: judgmentOf(Mismatch)}
	ruleset := func(name string, observed setting.Value, desired setting.Value, judgment Judgment) SettingPlan {
		return SettingPlan{Unit: rulesetUnit(t, name), Observed: observation.Observed(observed), Desired: desired, Judgment: judgment}
	}
	matching := func(name string, environments ...string) SettingPlan {
		return ruleset(name, protectRulesetRequiring(environments...), protectRulesetRequiring(environments...), judgmentOf(Match))
	}
	notApplicable := MismatchJudgment(NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"Legacy"}))
	noteOn := func(names ...string) []PlannedChangeNote {
		var units []setting.Unit
		for _, name := range names {
			units = append(units, rulesetUnit(t, name))
		}
		return []PlannedChangeNote{{Kind: settingdef.NoteOIDCSubjectChanged, ReferringUnits: units}}
	}
	cases := []struct {
		name     string
		plan     SettingPlan
		others   []SettingPlan
		observed observation.Result
		want     []PlannedChangeNote
	}{
		{name: "matching ruleset keeping the name is noted", plan: deletion, others: []SettingPlan{matching("protect", "Legacy")}, observed: observed, want: noteOn("protect")},
		{
			name: "not applicable value change leaves the observed name", plan: deletion, observed: observed, want: noteOn("protect"),
			others: []SettingPlan{ruleset("protect", protectRulesetRequiring("Legacy"), protectRulesetRequiring("staging"), notApplicable)},
		},
		{
			name: "applicable value change removing the name is not noted", plan: deletion, observed: observed,
			others: []SettingPlan{ruleset("protect", protectRulesetRequiring("Legacy"), protectRulesetRequiring("staging"), judgmentOf(Mismatch))},
		},
		{
			name: "applicable value change keeping the name is noted", plan: deletion, observed: observed, want: noteOn("protect"),
			others: []SettingPlan{ruleset("protect", protectRulesetRequiring("Legacy"), protectRulesetRequiring("Legacy", "staging"), judgmentOf(Mismatch))},
		},
		{
			name: "applicable deletion is not noted", plan: deletion, observed: observed,
			others: []SettingPlan{ruleset("protect", protectRulesetRequiring("Legacy"), setting.Absent(), judgmentOf(Mismatch))},
		},
		{
			name: "not applicable deletion leaves the observed name", plan: deletion, observed: observed, want: noteOn("protect"),
			others: []SettingPlan{ruleset("protect", protectRulesetRequiring("Legacy"), setting.Absent(), MismatchJudgment(unverifiableValue(observation.UnverifiableNotReturned)))},
		},
		{
			name: "ruleset absent on GitHub is not noted", plan: deletion, observed: observed,
			others: []SettingPlan{ruleset("protect", setting.Absent(), protectRulesetRequiring("Legacy"), notApplicable)},
		},
		{
			name: "unobserved ruleset is not noted even when the desired value keeps the name", plan: deletion, observed: observed,
			others: []SettingPlan{{
				Unit: rulesetUnit(t, "protect"), Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned), Desired: protectRulesetRequiring("Legacy"),
				Judgment: NotComparableJudgment(unverifiableValue(observation.UnverifiableNotReturned)),
			}},
		},
		{name: "name in the declared letter case differing from GitHub is not noted", plan: deletion, others: []SettingPlan{matching("protect", "legacy")}, observed: observed},
		{
			name: "reference without a note is not noted even when its value has the deleted name", plan: deletion, observed: observed,
			others: []SettingPlan{{
				Unit: setting.RepositorySettingUnit(setting.DefaultBranch), Observed: observation.Observed(setting.DefaultBranchValue("Legacy")), Desired: setting.DefaultBranchValue("Legacy"),
				Judgment: judgmentOf(Match),
			}},
		},
		{
			name: "every ruleset keeping the name is listed in one note in the plan order without one keeping only another environment", plan: deletion, observed: observed, want: noteOn("release", "protect"),
			others: []SettingPlan{matching("release", "Legacy"), matching("deploy", "staging"), matching("protect", "staging", "Legacy")},
		},
		{
			name: "not applicable environment deletion is still noted", observed: observed, want: noteOn("protect"), others: []SettingPlan{matching("protect", "Legacy")},
			plan: SettingPlan{Unit: legacy, Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), Judgment: MismatchJudgment(unverifiableValue(observation.UnverifiableNotReturned))},
		},
		{
			name: "environment creation is not noted", observed: observed, others: []SettingPlan{matching("protect", "Legacy")},
			plan: SettingPlan{Unit: legacy, Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Judgment: judgmentOf(Mismatch)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := append([]SettingPlan{tc.plan}, tc.others...)
			if got := stillReferencedNotes(tc.plan, settings, tc.observed, definitions); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("stillReferencedNotes() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// requiredDeploymentsNotingOIDC は、Ruleset の required_deployments の Environment の参照に、実在の事実と違う OIDC の注記を持たせたテスト用の事実を返す。
// 一般規則が、事実の持つ注記の種類を添えることを確かめるため、実在の種類と違うものにする。
func requiredDeploymentsNotingOIDC() settingdef.Reference {
	return settingdef.ReferenceToEnvironments(setting.RulesetResource, func(v setting.Value) []string {
		return v.Ruleset().RequiredDeploymentEnvironments()
	}, settingdef.NoteOIDCSubjectChanged)
}
