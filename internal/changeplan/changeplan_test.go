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

// TestGenerate_DefaultBranch は、観測した宣言のデフォルトブランチの存在が、適用可能性の判断に渡ることを確かめる。
//
//trace:checks FR-005 FR-006
func TestGenerate_DefaultBranch(t *testing.T) {
	const src = `repositories:
  - name: owner/repo
    general:
      default_branch: develop
`
	got := Generate(observedTargets(t, src, []observationtest.Option{
		observationtest.RepositoryID(7), observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("main")), observationtest.NamedBranch("develop", false),
	}))

	want := []SettingPlan{{
		Unit: setting.RepositorySettingUnit(setting.DefaultBranch), Observed: observation.Observed(setting.DefaultBranchValue("main")), Desired: setting.DefaultBranchValue("develop"),
		Judgment: MismatchJudgment(NotApplicableAbsentReference(settingdef.ReferenceBranch, []string{"develop"})),
	}}
	if len(got.Repositories) != 1 {
		t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
	}
	if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
		t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
	}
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
	t.Run("observed workflow permissions are reconciled", func(t *testing.T) {
		const src = `repositories:
  - name: owner/repo
    general:
      allow_auto_merge: true
    actions:
      workflow_permissions:
        default_workflow_permissions: read
`
		got := Generate(observedTargets(t, src, []observationtest.Option{
			observationtest.RepositoryID(7), observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(false)),
			observationtest.Setting(setting.DefaultWorkflowPermissions, setting.PermissionLevelValue(setting.PermissionWrite)), observationtest.Setting(setting.CanApprovePullRequestReviews, setting.BoolValue(true)),
		}))

		want := []SettingPlan{
			{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable())},
			{
				Unit: setting.RepositorySettingUnit(setting.DefaultWorkflowPermissions), Observed: observation.Observed(setting.PermissionLevelValue(setting.PermissionWrite)), Desired: setting.PermissionLevelValue(setting.PermissionRead),
				Judgment: MismatchJudgment(Applicable()),
			},
		}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	type planned struct {
		unit     string
		judgment Judgment
	}

	t.Run("observed environments are planned with their applicability", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    environments:\n      - name: production\n        deployment_branch_policy:\n          mode: protected_branches\n      - name: staging\n"
		got := Generate(observedTargets(t, src, []observationtest.Option{
			observationtest.RepositoryID(7),
			observationtest.Environments(observation.Environment{ID: 2, Name: "Staging", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()}),
		}))

		var plans []planned
		for _, s := range got.Repositories[0].Settings {
			plans = append(plans, planned{s.Unit.String(), s.Judgment})
		}
		want := []planned{
			{"environments.production", MismatchJudgment(Applicable())},
			{"environments.production.deployment_branch_policy", NotComparableJudgment(Applicable())},
			{"environments.staging", MatchJudgment()},
		}
		if !reflect.DeepEqual(plans, want) {
			t.Errorf("plans = %+v, want %+v", plans, want)
		}
	})

	t.Run("declared environment variables are planned after each environment", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    environments:\n" +
			"      - name: production\n        variables:\n          - name: REGION\n            value: eu\n" +
			"      - name: staging\n        variables:\n          - name: REGION\n            value: us\n"
		production := observation.Environment{ID: 2, Name: "production", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()}
		got := Generate(observedTargets(t, src, []observationtest.Option{
			observationtest.RepositoryID(7),
			observationtest.Environments(production.WithVariables(observation.Variables{Existing: []observation.Variable{{Name: "REGION", Value: "us"}}})),
		}))

		var plans []planned
		for _, s := range got.Repositories[0].Settings {
			plans = append(plans, planned{s.Unit.String(), s.Judgment})
		}
		wantPlans := []planned{
			{"environments.production", MatchJudgment()},
			{"environments.production.variables.REGION", MismatchJudgment(Applicable())},
			{"environments.staging", MismatchJudgment(Applicable())},
			{"environments.staging.variables.REGION", NotComparableJudgment(Applicable())},
		}
		if !reflect.DeepEqual(plans, wantPlans) {
			t.Errorf("plans = %+v, want %+v", plans, wantPlans)
		}
	})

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
	})

	t.Run("declared repository variables are planned as a value update and a creation", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    actions:\n      variables:\n        - name: GO_VERSION\n          value: \"1.27\"\n        - name: GO_ARCH\n          value: amd64\n"
		got := Generate(observedTargets(t, src, []observationtest.Option{
			observationtest.RepositoryID(7),
			observationtest.RepositoryVariables(observation.Variable{Name: "GO_VERSION", Value: "1.26"}, observation.Variable{Name: "UNDECLARED", Value: "u"}),
		}))

		want := []SettingPlan{
			{Unit: variableUnit(t, "GO_VERSION"), Observed: observation.Observed(setting.VariableValue("1.26")), Desired: setting.VariableValue("1.27"), Judgment: MismatchJudgment(Applicable())},
			{Unit: variableUnit(t, "GO_ARCH"), Observed: observation.Observed(setting.Absent()), Desired: setting.VariableValue("amd64"), Judgment: MismatchJudgment(Applicable())},
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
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

// TestGenerate_Rulesets は、宣言した Ruleset の観測結果から、Ruleset の計画を照合と適用可能性まで生成することを確かめる。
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
	// disabledProtect は、protectRuleset の施行状態を disabled にした値を返す。
	disabledProtect := func() setting.Ruleset {
		r := protectRuleset()
		r.Enforcement = setting.RulesetEnforcementDisabled
		return r
	}

	t.Run("declared ruleset is planned with its applicability against the same name", func(t *testing.T) {
		got := Generate(observedTargets(t, rulesetsSource, []observationtest.Option{
			observationtest.RepositoryID(7), observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(true)),
			observedRulesets(observation.InterpretedRuleset(1, "Protect", disabledProtect())),
		}))

		want := []planned{
			{"general.allow_auto_merge", MatchJudgment()},
			{"rulesets.protect", MismatchJudgment(Applicable())},
		}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

	const requiringStagingSource = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: protect\n        target: branch\n        enforcement: active\n" +
		"        conditions:\n          ref_name:\n            include: [\"~DEFAULT_BRANCH\"]\n            exclude: []\n" +
		"        bypass_actors: []\n        rules:\n          - type: required_deployments\n            parameters:\n              required_deployment_environments: [staging, production]\n"

	t.Run("ruleset requiring environments is not applicable for an absent name", func(t *testing.T) {
		got := Generate(observedTargets(t, requiringStagingSource, []observationtest.Option{
			observationtest.RepositoryID(7),
			// 宣言していない Environment は観測の範囲の外のため、方式が selected でも個別パターンを持たない
			observationtest.Environments(
				observation.Environment{ID: 1, Name: "staging", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicySelected), Protection: unprotected()},
				observation.Environment{ID: 2, Name: "Production", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()},
			),
			observedRulesets(),
		}))

		want := []planned{{"rulesets.protect", MismatchJudgment(NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"production"}))}}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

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

	t.Run("declared tag ruleset matches the same tag ruleset on GitHub", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: tags\n        target: tag\n        enforcement: active\n" +
			"        conditions:\n          ref_name:\n            include: [\"~ALL\"]\n            exclude: [refs/tags/wip/*]\n" +
			"        bypass_actors: []\n        rules:\n          - type: deletion\n"
		tags := setting.Ruleset{
			Target:       setting.RulesetTargetTag,
			Enforcement:  setting.RulesetEnforcementActive,
			Conditions:   setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~ALL"}, Exclude: []string{"refs/tags/wip/*"}}},
			BypassActors: []setting.BypassActor{},
			Rules:        []setting.RulesetRule{setting.DeletionRule()},
		}
		got := Generate(observedTargets(t, src, []observationtest.Option{
			observationtest.RepositoryID(7), observedRulesets(observation.InterpretedRuleset(1, "Tags", tags)),
		}))

		want := []planned{{"rulesets.tags", MatchJudgment()}}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

	const legacyAbsentSource = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: legacy\n        state: absent\n"

	t.Run("ruleset declared absent is planned as a deletion of the same name", func(t *testing.T) {
		got := Generate(observedTargets(t, legacyAbsentSource, []observationtest.Option{
			observationtest.RepositoryID(7), observedRulesets(observation.InterpretedRuleset(1, "Legacy", disabledProtect())),
		}))

		want := []planned{{"rulesets.legacy", MismatchJudgment(Applicable())}}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

	t.Run("ruleset declared absent with an unknown enforcement is not applicable because of the uninterpreted enforcement", func(t *testing.T) {
		parts := []observation.UninterpretedPart{{Kind: observation.UninterpretedEnforcement, Name: "enforced"}}
		got := Generate(observedTargets(t, legacyAbsentSource, []observationtest.Option{
			observationtest.RepositoryID(7), observedRulesets(observation.UninterpretedRuleset(1, "Legacy", parts)),
		}))

		wantParts := []observation.UninterpretedPart{{Kind: observation.UninterpretedEnforcement, Name: "enforced"}}
		want := []planned{{"rulesets.legacy", NotComparableJudgment(NotApplicableUnverifiableValue(observation.UnverifiableUninterpretedParts, wantParts))}}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

	// 判断の理由は Rulesets の設計の適用可能性と副作用にある
	t.Run("ruleset allowing only a merge method the repository disables stays applicable without notes", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: protect\n        target: branch\n        enforcement: active\n" +
			"        conditions:\n          ref_name:\n            include: [\"~DEFAULT_BRANCH\"]\n            exclude: []\n        bypass_actors: []\n" +
			"        rules:\n          - type: pull_request\n            parameters:\n              required_approving_review_count: 0\n" +
			"              dismiss_stale_reviews_on_push: false\n              require_code_owner_review: false\n" +
			"              require_last_push_approval: false\n              required_review_thread_resolution: false\n" +
			"              allowed_merge_methods: [squash]\n              require_extra_approval_for_unattributed_changes: false\n"
		got := Generate(observedTargets(t, src, []observationtest.Option{
			observationtest.RepositoryID(7), observationtest.Setting(setting.AllowMergeCommit, setting.BoolValue(true)), observedRulesets(),
		}))

		settings := got.Repositories[0].Settings
		if len(settings) != 1 {
			t.Fatalf("settings = %+v, want only the ruleset plan", settings)
		}
		s := settings[0]
		if !reflect.DeepEqual(s.Judgment, MismatchJudgment(Applicable())) {
			t.Errorf("ruleset plan = %+v, want Mismatch and applicable", s.Judgment)
		}
		if s.SideEffects != nil || s.SettingsExpectedUnaffected != nil || s.ResumedSettings != nil {
			t.Errorf("ruleset plan has side effects %+v, expected unaffected %+v, resumed %+v, want none", s.SideEffects, s.SettingsExpectedUnaffected, s.ResumedSettings)
		}
	})

	t.Run("private repository makes the ruleset not applicable and plans the other settings", func(t *testing.T) {
		got := Generate(observedTargets(t, rulesetsSource, []observationtest.Option{
			observationtest.RepositoryID(7), observationtest.RulesetsUnavailable(observation.RepositoryVisibility(repository.VisibilityPrivate)),
		}))

		want := []planned{
			{"general.allow_auto_merge", MismatchJudgment(Applicable())},
			{"rulesets.protect", NotComparableJudgment(unchangeableConditionOf(setting.RulesetResource))},
		}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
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
	// unknownPolicy は、Actions が有効で、Actions 許可ポリシーが reco の知らない値の Actions permissions の観測結果。
	unknownPolicy := func() observationtest.Option {
		return observationtest.ActionsAllowing(observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableUnknownValue), observation.Observed(false))
	}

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

	t.Run("declared enabled false alone is reconciled and carries the side effect on the configured default setup", func(t *testing.T) {
		got := Generate(observedTargets(t, source("        enabled: false\n"), []observationtest.Option{
			observationtest.RepositoryID(7),
			observationtest.ActionsAllowing(observation.Observed(setting.AllowedActionsAll), observation.Observed(false)),
			observationtest.DefaultSetupConfigured(
				observation.Observed([]string{"go"}), observation.Observed(setting.CodeScanningQuerySuiteDefault), observation.Observed(setting.CodeScanningThreatModelRemote),
			),
		}))

		want := []SettingPlan{{
			Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false), Judgment: MismatchJudgment(Applicable()),
			SideEffects: []SideEffect{{Kind: settingdef.SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))}},
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("enabled true with a policy on disabled actions plans only the not-comparable policy", func(t *testing.T) {
		got := Generate(observedTargets(t, source("        enabled: true\n        allowed_actions: all\n"), []observationtest.Option{
			observationtest.RepositoryID(7), disabledActions(), notConfiguredDefaultSetup(),
		}))

		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if s := got.Repositories[0].Settings; len(s) != 1 || s[0].Unit.Key() != setting.AllowedActions || s[0].Judgment.Result() != NotComparable {
			t.Errorf("Settings = %+v, want only the not-comparable %s", s, setting.AllowedActions)
		}
	})

	t.Run("sha_pinning_required alone on disabled actions is judged not applicable with the reason", func(t *testing.T) {
		got := Generate(observedTargets(t, source("        sha_pinning_required: true\n"), []observationtest.Option{
			observationtest.RepositoryID(7), disabledActions(),
		}))

		want := []SettingPlan{{
			Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
			Judgment: NotComparableJudgment(unresolvedConditionOf(setting.SHAPinningRequired)),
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

	t.Run("sha_pinning_required alone with an unknown policy is judged applicable", func(t *testing.T) {
		got := Generate(observedTargets(t, source("        sha_pinning_required: true\n"), []observationtest.Option{
			observationtest.RepositoryID(7), unknownPolicy(),
		}))

		want := []SettingPlan{{
			Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable()),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("declared policy of an unknown value is judged not applicable without a side effect", func(t *testing.T) {
		got := Generate(observedTargets(t, source("        allowed_actions: all\n"), []observationtest.Option{
			observationtest.RepositoryID(7), unknownPolicy(), notConfiguredDefaultSetup(),
		}))

		want := []SettingPlan{{
			Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue),
			Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll), Judgment: NotComparableJudgment(unverifiableValue(observation.UnverifiableUnknownValue)),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})
}

const actionsAccessSource = `repositories:
  - name: owner/repo
    actions:
      access:
        access_level: none
`

//trace:checks FR-005 FR-006
func TestGenerate_ActionsAccess(t *testing.T) {
	t.Run("organization observed on a private repository is reconciled as an applicable mismatch", func(t *testing.T) {
		got := Generate(observedTargets(t, actionsAccessSource, []observationtest.Option{
			observationtest.RepositoryID(7), observationtest.Setting(setting.ActionsAccessLevel, setting.AccessLevelValue(setting.AccessOrganization)),
		}))

		want := []SettingPlan{{
			Unit: setting.RepositorySettingUnit(setting.ActionsAccessLevel), Observed: observation.Observed(setting.AccessLevelValue(setting.AccessOrganization)), Desired: setting.AccessLevelValue(setting.AccessNone),
			Judgment: MismatchJudgment(Applicable()),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})
}

const forkPullRequestApprovalSource = `repositories:
  - name: owner/repo
    actions:
      fork_pr_contributor_approval:
        approval_policy: all_external_contributors
`

//trace:checks FR-005 FR-006
func TestGenerate_ForkPullRequestApproval(t *testing.T) {
	t.Run("public repository reconciles the approval policy as an applicable mismatch", func(t *testing.T) {
		got := Generate(observedTargets(t, forkPullRequestApprovalSource, []observationtest.Option{
			observationtest.RepositoryID(7),
			observationtest.Setting(setting.ForkPullRequestApproval, setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalFirstTimeContributors)),
		}))

		want := []SettingPlan{{
			Unit:     setting.RepositorySettingUnit(setting.ForkPullRequestApproval),
			Observed: observation.Observed(setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalFirstTimeContributors)),
			Desired:  setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors),
			Judgment: MismatchJudgment(Applicable()),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("private repository is not applicable", func(t *testing.T) {
		got := Generate(observedTargets(t, forkPullRequestApprovalSource, []observationtest.Option{
			observationtest.RepositoryID(7),
			observationtest.Unavailable(setting.ForkPullRequestApproval, observation.RepositoryVisibility(repository.VisibilityPrivate)),
		}))

		want := []SettingPlan{{
			Unit:     setting.RepositorySettingUnit(setting.ForkPullRequestApproval),
			Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)),
			Desired:  setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors),
			Judgment: NotComparableJudgment(unchangeableConditionOf(setting.ForkPullRequestApproval)),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})
}

const forkPullRequestsSource = `repositories:
  - name: owner/repo
    actions:
      fork_pr_contributor_approval:
        approval_policy: all_external_contributors
      fork_pr_workflows_private_repos:
        run_workflows_from_fork_pull_requests: true
        send_write_tokens_to_workflows: false
        send_secrets_and_variables: true
        require_approval_for_fork_pr_workflows: true
`

// TestGenerate_PrivateForkPullRequestWorkflows は、承認ポリシーと実行条件を両方宣言したとき、
// 公開範囲に合う側を照合し、合わない側を適用不能にすることを確かめる。
//
//trace:checks FR-005 FR-006
func TestGenerate_PrivateForkPullRequestWorkflows(t *testing.T) {
	approval := setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors)
	conditions := setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{
		RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true, RequireApprovalForForkPullRequestWorkflows: true,
	})

	t.Run("private repository reconciles the conditions as an applicable mismatch", func(t *testing.T) {
		got := Generate(observedTargets(t, forkPullRequestsSource, []observationtest.Option{
			observationtest.RepositoryID(7),
			observationtest.Unavailable(setting.ForkPullRequestApproval, observation.RepositoryVisibility(repository.VisibilityPrivate)),
			observationtest.Setting(setting.PrivateForkPullRequestWorkflows, setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{})),
		}))

		want := []SettingPlan{
			{
				Unit: setting.RepositorySettingUnit(setting.ForkPullRequestApproval), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)),
				Desired: approval, Judgment: NotComparableJudgment(unchangeableConditionOf(setting.ForkPullRequestApproval)),
			},
			{
				Unit:     setting.RepositorySettingUnit(setting.PrivateForkPullRequestWorkflows),
				Observed: observation.Observed(setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{})),
				Desired:  conditions, Judgment: MismatchJudgment(Applicable()),
			},
		}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("public repository makes the conditions not applicable", func(t *testing.T) {
		got := Generate(observedTargets(t, forkPullRequestsSource, []observationtest.Option{
			observationtest.RepositoryID(7),
			observationtest.Setting(setting.ForkPullRequestApproval, approval),
			observationtest.Unavailable(setting.PrivateForkPullRequestWorkflows, observation.RepositoryVisibility(repository.VisibilityPublic)),
		}))

		want := []SettingPlan{
			{Unit: setting.RepositorySettingUnit(setting.ForkPullRequestApproval), Observed: observation.Observed(approval), Desired: approval, Judgment: MatchJudgment()},
			{
				Unit: setting.RepositorySettingUnit(setting.PrivateForkPullRequestWorkflows), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPublic)),
				Desired: conditions, Judgment: NotComparableJudgment(unchangeableConditionOf(setting.PrivateForkPullRequestWorkflows)),
			},
		}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})
}

const oidcSubjectSource = `repositories:
  - name: owner/repo
    actions:
      oidc_subject:
        use_default: false
        include_claim_keys:
          - repo
          - context
`

// TestGenerate_OIDCSubject は、oidc_subject の不一致の計画が適用可能になり、
// 論理的な設定変更が、省略した項目を除いた承認時に予定した値を持つ一つの更新操作になることを確かめる。
//
//trace:checks FR-005 FR-006
func TestGenerate_OIDCSubject(t *testing.T) {
	got := Generate(observedTargets(t, oidcSubjectSource, []observationtest.Option{
		observationtest.RepositoryID(7),
		observationtest.Setting(setting.OIDCSubject, setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(true)})),
	}))

	if len(got.Repositories) != 1 {
		t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
	}
	unit := setting.RepositorySettingUnit(setting.OIDCSubject)
	observed := observation.Observed(setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true}))
	desired := setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}})
	wantSettings := []SettingPlan{{Unit: unit, Observed: observed, Desired: desired, Judgment: MismatchJudgment(Applicable())}}
	if !reflect.DeepEqual(got.Repositories[0].Settings, wantSettings) {
		t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, wantSettings)
	}
	changes := got.Repositories[0].logicalChanges(settingdef.All())
	wantChanges := []LogicalChange{{
		ManagedSettings: []configuration.ManagedSetting{{Unit: unit, Desired: desired}},
		Operations: []UpdateOperation{{
			Endpoint: settingdef.All().UpdateEndpointOf(setting.OIDCSubject), SentValues: []settingdef.SentValue{settingdef.SendValue(unit, desired)},
			PreconditionBases: []PreconditionBasis{{Unit: unit, AnticipatedValue: AnticipateUnchanged(observed)}},
		}},
	}}
	if !reflect.DeepEqual(changes, wantChanges) {
		t.Errorf("logicalChanges() = %+v, want %+v", changes, wantChanges)
	}
}

const retentionSource = `repositories:
  - name: owner/repo
    actions:
      artifact_and_log_retention:
        days: 120
`

// TestGenerate_RetentionDays は、保持日数の照合と適用可能性が、同じ観測結果の上限を使うことを確かめる。
//
//trace:checks FR-005 FR-006
func TestGenerate_RetentionDays(t *testing.T) {
	got := Generate(observedTargets(t, retentionSource, []observationtest.Option{
		observationtest.RepositoryID(7),
		observationtest.Setting(setting.RetentionDays, setting.RetentionDaysValue(90)), observationtest.MaximumAllowed(setting.RetentionDays, 90),
	}))

	want := []SettingPlan{{
		Unit:     setting.RepositorySettingUnit(setting.RetentionDays),
		Observed: observation.Observed(setting.RetentionDaysValue(90)),
		Desired:  setting.RetentionDaysValue(120),
		Judgment: MismatchJudgment(NotApplicableAboveMaximum(90)),
	}}
	if len(got.Repositories) != 1 {
		t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
	}
	if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
		t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
	}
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
