package changeplan

import (
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

const twoRepositoriesSource = `repositories:
  - name: owner/first
    general:
      allow_auto_merge: true
  - name: owner/second
    general:
      allow_auto_merge: true
      delete_branch_on_merge: true
`

func TestRepositoryPlan_Count(t *testing.T) {
	r := RepositoryPlan{Settings: []SettingPlan{{Judgment: MismatchJudgment(Applicable())}, {Judgment: MatchJudgment()}, {Judgment: MismatchJudgment(Applicable())}, {Judgment: NotComparableJudgment(Applicable())}}}
	if got := r.Count(Mismatch); got != 2 {
		t.Errorf("Count(Mismatch) = %d, want 2", got)
	}
}

// TestSettingPlan_IsPlannedChange は、変更予定を不一致と比較不能の管理設定とする定義を確かめる。
//
//trace:checks FR-008
func TestSettingPlan_IsPlannedChange(t *testing.T) {
	cases := []struct {
		name   string
		result ReconciliationResult
		want   bool
	}{
		{name: "match is not a planned change", result: Match, want: false},
		{name: "mismatch is a planned change", result: Mismatch, want: true},
		{name: "not comparable is a planned change", result: NotComparable, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (SettingPlan{Judgment: judgmentOf(tc.result)}).IsPlannedChange(); got != tc.want {
				t.Errorf("IsPlannedChange() = %v, want %v", got, tc.want)
			}
		})
	}

	// 照合結果を設定し損ねた計画を、変更不要として黙って消すことも、変更予定として表示に流すこともしないため
	t.Run("plan without a reconciliation result panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("IsPlannedChange() did not panic")
			}
		}()
		SettingPlan{}.IsPlannedChange()
	})
}

// TestImpliedChangesOf は、期待値が含む状態のうち変更予定が変えるものの一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki の期待値が、Actions の有効と Default setup の構成済みを含む。
func TestImpliedChangesOf(t *testing.T) {
	enabled := setting.BoolValue(true)
	configured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)
	definitions := settingdef.Definitions{ImpliedStates: []settingdef.ImpliedState{
		{Setting: setting.HasWiki, Implied: setting.ActionsEnabled, Value: enabled},
		{Setting: setting.HasWiki, Implied: setting.DefaultSetupState, Value: configured},
	}}
	unit := setting.RepositorySettingUnit(setting.HasWiki)
	actionsDisabled := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))
	cases := []struct {
		name string
		plan SettingPlan
		want []ImpliedChange
	}{
		{
			name: "not comparable because of an implied upper setting changes the upper setting", plan: SettingPlan{Unit: unit, Observed: actionsDisabled, Judgment: NotComparableJudgment(Applicable())},
			want: []ImpliedChange{{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Value: enabled}},
		},
		{name: "mismatch changes no implied setting because it is already in the implied state", plan: SettingPlan{Unit: unit, Observed: observation.Observed(enabled), Judgment: MismatchJudgment(Applicable())}},
		{name: "match changes nothing", plan: SettingPlan{Unit: unit, Observed: actionsDisabled, Judgment: MatchJudgment()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := impliedChangesOf(tc.plan, definitions); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("impliedChangesOf() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestSettingPlan_ImpliedChanges は、設定の定義の事実が、期待値が含む状態の判定に渡ることを確かめる。
func TestSettingPlan_ImpliedChanges(t *testing.T) {
	plan := SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)),
		Judgment: NotComparableJudgment(Applicable()),
	}
	want := []ImpliedChange{{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Value: setting.BoolValue(true)}}
	if got := plan.ImpliedChanges(); !reflect.DeepEqual(got, want) {
		t.Errorf("ImpliedChanges() = %+v, want %+v", got, want)
	}
}

// TestSettingPlan_RelatedUnit は、関わる設定を、Environment の中の設定なら変更予定と同じ Environment の中の設定として指すことを確かめる。
func TestSettingPlan_RelatedUnit(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	cases := []struct {
		name string
		unit setting.Unit
		key  setting.Key
		want setting.Unit
	}{
		{
			name: "a repository setting is identified by its key",
			unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), key: setting.ActionsEnabled,
			want: setting.RepositorySettingUnit(setting.ActionsEnabled),
		},
		{
			name: "a setting in an environment is in the environment of the planned change",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, production), key: setting.EnvironmentReviewerSet,
			want: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, production),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (SettingPlan{Unit: tc.unit}).RelatedUnit(tc.key); got != tc.want {
				t.Errorf("RelatedUnit(%s) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-007 FR-008
func TestPlan_HasPlannedChanges(t *testing.T) {
	unchanged := RepositoryPlan{Settings: []SettingPlan{{Judgment: MatchJudgment()}}}
	changed := RepositoryPlan{Settings: []SettingPlan{{Judgment: MismatchJudgment(Applicable())}}}
	cases := []struct {
		name         string
		repositories []RepositoryPlan
		want         bool
	}{
		{name: "no repository plan with a planned change has no planned change", repositories: []RepositoryPlan{unchanged, unchanged}, want: false},
		{name: "a planned change only in the second repository plan is found", repositories: []RepositoryPlan{unchanged, changed}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (Plan{Repositories: tc.repositories}).HasPlannedChanges(); got != tc.want {
				t.Errorf("HasPlannedChanges() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-008
func TestRepositoryPlan_HasPlannedChanges(t *testing.T) {
	cases := []struct {
		name     string
		settings []SettingPlan
		want     bool
	}{
		{name: "no setting has no planned change", want: false},
		{name: "only matches have no planned change", settings: []SettingPlan{{Judgment: MatchJudgment()}, {Judgment: MatchJudgment()}}, want: false},
		{name: "a planned change after a match is found", settings: []SettingPlan{{Judgment: MatchJudgment()}, {Judgment: MismatchJudgment(Applicable())}}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (RepositoryPlan{Settings: tc.settings}).HasPlannedChanges(); got != tc.want {
				t.Errorf("HasPlannedChanges() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-006 FR-007
func TestRepositoryPlan_NotApplicableChanges(t *testing.T) {
	notApplicable := SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
		Judgment: NotComparableJudgment(unresolvedConditionOf(setting.SHAPinningRequired)),
	}
	applicable := SettingPlan{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Judgment: MismatchJudgment(Applicable())}
	match := SettingPlan{Unit: setting.RepositorySettingUnit(setting.DeleteBranchOnMerge), Judgment: MatchJudgment()}
	cases := []struct {
		name     string
		settings []SettingPlan
		want     []SettingPlan
	}{
		{name: "matches and applicable changes have no not-applicable change", settings: []SettingPlan{match, applicable}, want: nil},
		{name: "only the not-applicable change is returned among the other plans", settings: []SettingPlan{applicable, notApplicable, match}, want: []SettingPlan{notApplicable}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (RepositoryPlan{Settings: tc.settings}).NotApplicableChanges(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("NotApplicableChanges() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-001 FR-005
func TestGenerate(t *testing.T) {
	t.Run("repository plans follow the given order with the repository ID of each observation", func(t *testing.T) {
		got := Generate(observedTargets(t, twoRepositoriesSource,
			[]observationtest.Option{
				observationtest.RepositoryID(1),
				observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(true)), observationtest.Setting(setting.DeleteBranchOnMerge, setting.BoolValue(true)),
			},
			[]observationtest.Option{
				observationtest.RepositoryID(2),
				observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(true)), observationtest.Setting(setting.DeleteBranchOnMerge, setting.BoolValue(true)),
			},
		))

		var targets []string
		var ids []repository.ID
		for _, r := range got.Repositories {
			targets = append(targets, r.Target.String())
			ids = append(ids, r.RepositoryID)
		}
		if want := []string{"owner/first", "owner/second"}; !slices.Equal(targets, want) {
			t.Errorf("targets = %v, want %v", targets, want)
		}
		if want := []repository.ID{1, 2}; !slices.Equal(ids, want) {
			t.Errorf("repository IDs = %v, want %v", ids, want)
		}
	})
}

// TestGenerate_MergeMethods は、無効のまま残るマージ方式が、適用不能の判断とともに管理設定の計画に入ることを確かめる。
//
//trace:checks FR-006 INV-001
func TestGenerate_MergeMethods(t *testing.T) {
	const src = `repositories:
  - name: owner/repo
    general:
      allow_squash_merge: false
      allow_merge_commit: false
`
	got := Generate(observedTargets(t, src, []observationtest.Option{
		observationtest.RepositoryID(7),
		observationtest.Setting(setting.AllowSquashMerge, setting.BoolValue(true)), observationtest.Setting(setting.AllowMergeCommit, setting.BoolValue(true)),
		observationtest.Setting(setting.AllowRebaseMerge, setting.BoolValue(false)),
	}))

	disabled := func(key setting.Key) SettingPlan {
		return SettingPlan{
			Unit: setting.RepositorySettingUnit(key), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
			Judgment: MismatchJudgment(NotApplicableCombination(
				settingdef.CombinationConstraint{Members: []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge}}, []setting.Key{setting.AllowRebaseMerge},
			)),
		}
	}
	want := []SettingPlan{disabled(setting.AllowSquashMerge), disabled(setting.AllowMergeCommit)}
	if len(got.Repositories) != 1 {
		t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
	}
	if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
		t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
	}
}

//trace:checks FR-004 FR-005
func TestGenerate_ObservedAreas(t *testing.T) {
	t.Run("environment declared absent is planned as a deletion with the variables and secrets it loses", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    environments:\n" +
			"      - name: legacy\n        state: absent\n" +
			"      - name: staging\n"
		got := Generate(observedTargets(t, src, []observationtest.Option{
			observationtest.RepositoryID(7),
			observationtest.Environments(
				readForDeletionLoss(
					observation.Environment{ID: 3, Name: "Legacy", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()},
					[]observation.Variable{{Name: "REGION", Value: "eu"}},
					observation.EnvironmentSecret{Name: "TOKEN", UpdatedAt: "2026-01-02T03:04:05Z"},
				),
				observation.Environment{ID: 2, Name: "staging", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()},
			),
		}))

		settings := got.Repositories[0].Settings
		if len(settings) != 2 || !settings[0].IsEnvironmentDeletion() || !reflect.DeepEqual(settings[0].Judgment, MismatchJudgment(Applicable())) || settings[1].Judgment.Result() != Match {
			t.Fatalf("Settings = %+v, want an applicable deletion of legacy and a match of staging", settings)
		}
		wantLoss := &EnvironmentDeletionLoss{
			DeletedValue: setting.EnvironmentDeletedValue{DeploymentBranchPolicy: setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll), ReviewerSet: setting.ReviewerSetOfRule(nil)},
			Variables:    []observation.Variable{{Name: "REGION", Value: "eu"}},
			Secrets:      []observation.EnvironmentSecret{{Name: "TOKEN", UpdatedAt: "2026-01-02T03:04:05Z"}},
		}
		if !reflect.DeepEqual(settings[0].EnvironmentDeletionLoss, wantLoss) {
			t.Errorf("EnvironmentDeletionLoss = %+v, want %+v", settings[0].EnvironmentDeletionLoss, wantLoss)
		}
		wantEffects := []SideEffect{{Kind: settingdef.SideEffectEnvironmentVariablesDeleted}, {Kind: settingdef.SideEffectEnvironmentSecretsDeleted}}
		if !reflect.DeepEqual(settings[0].SideEffects, wantEffects) {
			t.Errorf("SideEffects = %+v, want %+v", settings[0].SideEffects, wantEffects)
		}
		if want := ObservedEnvironmentIdentityBasis(3); settings[0].EnvironmentIdentityBasis != want {
			t.Errorf("EnvironmentIdentityBasis = %+v, want the observed ID %+v", settings[0].EnvironmentIdentityBasis, want)
		}
	})
}

const rulesetsSource = `repositories:
  - name: owner/repo
    general:
      allow_auto_merge: true
    rulesets:
      - name: protect
        target: branch
        enforcement: active
        conditions:
          ref_name:
            include: ["~DEFAULT_BRANCH"]
            exclude: []
        bypass_actors:
          - actor_type: RepositoryRole
            actor_id: 5
            bypass_mode: always
        rules:
          - type: deletion
`

// TestGenerate_Rulesets は、Ruleset の計画のつなぎ目として、Ruleset の判断の結果がほかの設定の論理的な設定変更の並びを決めることと、
// 観測した Ruleset の ID を同一性の基準として計画に書き写すことを確かめる。Ruleset ごとの判断は段階の関数のテストが確かめる。
//
//trace:checks INV-001 FR-004 FR-005
func TestGenerate_Rulesets(t *testing.T) {
	type planned struct {
		unit     string
		judgment Judgment
	}
	plansOf := func(p Plan) []planned {
		var plans []planned
		for _, s := range p.Repositories[0].Settings {
			plans = append(plans, planned{s.Unit.String(), s.Judgment})
		}
		return plans
	}
	observedRulesets := observationtest.Rulesets

	const requiringStagingSource = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: protect\n        target: branch\n        enforcement: active\n" +
		"        conditions:\n          ref_name:\n            include: [\"~DEFAULT_BRANCH\"]\n            exclude: []\n" +
		"        bypass_actors: []\n        rules:\n          - type: required_deployments\n            parameters:\n              required_deployment_environments: [staging, production]\n"

	t.Run("environments created by the same plan are created before the ruleset that requires them", func(t *testing.T) {
		// rulesets を environments より前に書いても、Environment の作成が先になる
		src := requiringStagingSource + "    environments:\n      - name: staging\n      - name: production\n"
		got := Generate(observedTargets(t, src, []observationtest.Option{
			observationtest.RepositoryID(7), observationtest.Environments(), observedRulesets(),
		}))

		want := []planned{
			{"environments.staging", MismatchJudgment(Applicable())},
			{"environments.production", MismatchJudgment(Applicable())},
			{"rulesets.protect", MismatchJudgment(Applicable())},
		}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Fatalf("plans = %+v, want %+v", got, want)
		}
		changes := got.Repositories[0].logicalChanges(settingdef.All())
		var endpoints []settingdef.UpdateEndpoint
		for _, c := range changes {
			for _, o := range c.Operations {
				endpoints = append(endpoints, o.Endpoint)
			}
		}
		wantEndpoints := []settingdef.UpdateEndpoint{
			settingdef.EnvironmentEndpoint(mustEnvironmentName(t, "staging")), settingdef.EnvironmentEndpoint(mustEnvironmentName(t, "production")),
			settingdef.RulesetCreationEndpoint(mustRulesetName(t, "protect")),
		}
		if !slices.EqualFunc(endpoints, wantEndpoints, settingdef.UpdateEndpoint.Same) {
			t.Errorf("operation endpoints = %v, want %v", endpoints, wantEndpoints)
		}
	})

	t.Run("environment deletion is planned with the note of the ruleset that keeps requiring it", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: protect\n        target: branch\n        enforcement: active\n" +
			"        conditions:\n          ref_name:\n            include: [\"~DEFAULT_BRANCH\"]\n            exclude: []\n" +
			"        bypass_actors: []\n        rules:\n          - type: required_deployments\n            parameters:\n              required_deployment_environments: [production]\n" +
			"    environments:\n      - name: production\n        state: absent\n"
		requiring := setting.Ruleset{
			Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive,
			Conditions: setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~DEFAULT_BRANCH"}, Exclude: []string{}}},
			Rules:      []setting.RulesetRule{setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: []string{"production"}})},
		}
		got := Generate(observedTargets(t, src, []observationtest.Option{
			observationtest.RepositoryID(7),
			observationtest.Environments(readForDeletionLoss(
				observation.Environment{ID: 3, Name: "production", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()}, nil,
			)),
			observedRulesets(observation.InterpretedRuleset(42, "protect", requiring)),
		}))

		i := slices.IndexFunc(got.Repositories[0].Settings, SettingPlan.IsEnvironmentDeletion)
		if i < 0 {
			t.Fatalf("plans = %+v, want the deletion of production", got.Repositories[0].Settings)
		}
		want := []PlannedChangeNote{{Kind: settingdef.NoteEnvironmentStillRequiredByRulesets, ReferringUnits: []setting.Unit{rulesetUnit(t, "protect")}}}
		if got := got.Repositories[0].Settings[i].Notes; !reflect.DeepEqual(got, want) {
			t.Errorf("Notes = %+v, want %+v", got, want)
		}
	})

	t.Run("observed ruleset is planned with its observed ID as the identity basis", func(t *testing.T) {
		got := Generate(observedTargets(t, rulesetsSource, []observationtest.Option{
			observationtest.RepositoryID(7), observedRulesets(observation.InterpretedRuleset(42, "protect", protectRuleset())),
		}))

		i := slices.IndexFunc(got.Repositories[0].Settings, func(s SettingPlan) bool { return s.Unit.String() == "rulesets.protect" })
		if i < 0 {
			t.Fatalf("plans = %+v, want a plan of rulesets.protect", got.Repositories[0].Settings)
		}
		if want := ObservedRulesetIdentityBasis(42); got.Repositories[0].Settings[i].RulesetIdentityBasis != want {
			t.Errorf("RulesetIdentityBasis = %+v, want the observed ID %+v", got.Repositories[0].Settings[i].RulesetIdentityBasis, want)
		}
	})
}

//trace:checks FR-004 FR-005 FR-006 FR-007
func TestGenerate_ActionsPermissions(t *testing.T) {
	source := func(permissions string) string {
		return "repositories:\n  - name: owner/repo\n    actions:\n      permissions:\n" + permissions
	}
	// notConfiguredDefaultSetup は、Default setup が未構成の観測結果。未構成では state だけを読み、残りの項目は未構成を理由に観測不能になる。
	notConfiguredDefaultSetup := observationtest.DefaultSetupNotConfigured
	// disabledActions は、Actions が無効なリポジトリの Actions permissions の観測結果。無効のときは Actions の設定の値を読まない。
	disabledActions := observationtest.ActionsDisabled

	t.Run("declared policy is judged applicable and carries the side effect", func(t *testing.T) {
		criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"example/*"}}
		got := Generate(observedTargets(t, source("        allowed_actions: all\n"), []observationtest.Option{
			observationtest.RepositoryID(7),
			observationtest.ActionsSelecting(observation.Observed(criteria), observation.Observed(false)),
			notConfiguredDefaultSetup(),
		}))

		want := []SettingPlan{{
			Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)),
			Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll), Judgment: MismatchJudgment(Applicable()),
			SideEffects: []SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Observed(setting.SelectedActionsCriteriaValue(criteria))}},
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("sha_pinning_required with enabled true on disabled actions is judged applicable with the enabling change", func(t *testing.T) {
		got := Generate(observedTargets(t, source("        enabled: true\n        sha_pinning_required: true\n"), []observationtest.Option{
			observationtest.RepositoryID(7), disabledActions(), notConfiguredDefaultSetup(),
		}))

		want := []SettingPlan{
			{
				Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable()),
				ResumedSettings: []ResumedSetting{
					{Setting: setting.AllowedActions, By: setting.ActionsEnabled, Certainty: ResumesWithKeptValue},
					{Setting: setting.SelectedActions, By: setting.ActionsEnabled, Certainty: ResumesWithKeptValue},
					{Setting: setting.DefaultSetupState, By: setting.ActionsEnabled, Certainty: ResumesIfKept},
				},
			},
			{Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true), Judgment: NotComparableJudgment(Applicable())},
		}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})
}

// observedTargets は、設定宣言 source の全リポジトリを選んだ対象に、対象ごとの観測結果の指定 options から、計画時の観測の範囲で組んだ観測結果を宣言の並びで添えて返す。
func observedTargets(t *testing.T, source string, options ...[]observationtest.Option) []ObservedTarget {
	t.Helper()
	file := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(source)}}, Name: "reco.yaml", Path: "./reco.yaml"}
	targets, err := LoadTargets(file, nil)
	if err != nil {
		t.Fatalf("LoadTargets() error = %v", err)
	}
	all := targets.All()
	if len(all) != len(options) {
		t.Fatalf("observedTargets() got %d observations for %d targets", len(options), len(all))
	}
	observed := make([]ObservedTarget, len(all))
	for i, target := range all {
		observed[i] = target.WithObservation(observationtest.ResultIn(target.PlanScope(), options[i]...))
	}
	return observed
}
