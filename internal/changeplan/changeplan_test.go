package changeplan

import (
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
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

// TestSettingPlan_EnablesActionsByPolicy は、変更予定の判断の結果と観測結果が、判定の規則に渡ることを確かめる。
func TestSettingPlan_EnablesActionsByPolicy(t *testing.T) {
	unit := setting.RepositorySettingUnit(setting.AllowedActions)
	unavailable := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))
	cases := []struct {
		name string
		plan SettingPlan
		want bool
	}{
		{name: "not comparable policy on disabled actions enables actions", plan: SettingPlan{Unit: unit, Observed: unavailable, Judgment: NotComparableJudgment(Applicable())}, want: true},
		{name: "matched policy does not enable actions", plan: SettingPlan{Unit: unit, Observed: unavailable, Judgment: MatchJudgment()}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.plan.EnablesActionsByPolicy(); got != tc.want {
				t.Errorf("EnablesActionsByPolicy() = %t, want %t", got, tc.want)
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
		Judgment: NotComparableJudgment(NotApplicable(NotApplicableActionsDisabled)),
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
			observation.Result{RepositoryID: 1, General: observation.General{AllowAutoMerge: true, DeleteBranchOnMerge: true}},
			observation.Result{RepositoryID: 2, General: observation.General{AllowAutoMerge: true, DeleteBranchOnMerge: true}},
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
	got := Generate(observedTargets(t, src, observation.Result{
		RepositoryID: 7, General: observation.General{DefaultBranch: "main"}, NamedBranch: &observation.BranchExistence{Name: "develop", Exists: false},
	}))

	want := []SettingPlan{{
		Unit: setting.RepositorySettingUnit(setting.DefaultBranch), Observed: observation.Observed(setting.DefaultBranchValue("main")), Desired: setting.DefaultBranchValue("develop"),
		Judgment: MismatchJudgment(NotApplicable(NotApplicableDeclaredBranchAbsent)),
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
	got := Generate(observedTargets(t, src, observation.Result{
		RepositoryID: 7, General: observation.General{AllowSquashMerge: true, AllowMergeCommit: true, AllowRebaseMerge: false},
	}))

	disabled := func(key setting.Key) SettingPlan {
		return SettingPlan{
			Unit: setting.RepositorySettingUnit(key), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false),
			Judgment: MismatchJudgment(NotApplicable(NotApplicableNoMergeMethodEnabled, setting.AllowRebaseMerge)),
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
		got := Generate(observedTargets(t, src, observation.Result{
			RepositoryID:        7,
			WorkflowPermissions: &observation.WorkflowPermissions{DefaultWorkflowPermissions: observation.Observed(setting.PermissionWrite), CanApprovePullRequestReviews: true},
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
		got := Generate(observedTargets(t, src, observation.Result{
			RepositoryID: 7,
			Environments: &observation.Environments{Existing: []observation.Environment{
				{ID: 2, Name: "Staging", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()},
			}},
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
		got := Generate(observedTargets(t, src, observation.Result{
			RepositoryID: 7,
			Environments: &observation.Environments{Existing: []observation.Environment{
				withVariables(
					observation.Environment{ID: 2, Name: "production", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()},
					observation.Variable{Name: "REGION", Value: "us"},
				),
			}},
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
		got := Generate(observedTargets(t, src, observation.Result{
			RepositoryID: 7,
			Environments: &observation.Environments{Existing: []observation.Environment{
				readForDeletionLoss(
					observation.Environment{ID: 3, Name: "Legacy", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()},
					[]observation.Variable{{Name: "REGION", Value: "eu"}},
					observation.EnvironmentSecret{Name: "TOKEN", UpdatedAt: "2026-01-02T03:04:05Z"},
				),
				{ID: 2, Name: "staging", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()},
			}},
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
		wantEffects := []SideEffect{{Kind: SideEffectEnvironmentVariablesDeleted}, {Kind: SideEffectEnvironmentSecretsDeleted}}
		if !reflect.DeepEqual(settings[0].SideEffects, wantEffects) {
			t.Errorf("SideEffects = %+v, want %+v", settings[0].SideEffects, wantEffects)
		}
	})

	t.Run("declared repository variables are planned as a value update and a creation", func(t *testing.T) {
		const src = "repositories:\n  - name: owner/repo\n    actions:\n      variables:\n        - name: GO_VERSION\n          value: \"1.27\"\n        - name: GO_ARCH\n          value: amd64\n"
		got := Generate(observedTargets(t, src, observation.Result{
			RepositoryID:        7,
			RepositoryVariables: &observation.Variables{Existing: []observation.Variable{{Name: "GO_VERSION", Value: "1.26"}, {Name: "UNDECLARED", Value: "u"}}},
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
	observedRulesets := func(rulesets ...observation.Ruleset) *observation.Rulesets {
		return &observation.Rulesets{Existing: observation.Observed(rulesets)}
	}
	// disabledProtect は、protectRuleset の施行状態を disabled にした値を返す。
	disabledProtect := func() setting.Ruleset {
		r := protectRuleset()
		r.Enforcement = setting.RulesetEnforcementDisabled
		return r
	}

	t.Run("declared ruleset is planned with its applicability against the same name", func(t *testing.T) {
		got := Generate(observedTargets(t, rulesetsSource, observation.Result{
			RepositoryID: 7, General: observation.General{AllowAutoMerge: true},
			Rulesets: observedRulesets(observation.InterpretedRuleset(1, "Protect", disabledProtect())),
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
		got := Generate(observedTargets(t, requiringStagingSource, observation.Result{
			RepositoryID: 7,
			// 宣言していない Environment は観測の範囲の外のため、方式が selected でも個別パターンを持たない
			Environments: &observation.Environments{Existing: []observation.Environment{
				{ID: 1, Name: "staging", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicySelected), Protection: unprotected()},
				{ID: 2, Name: "Production", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()},
			}},
			Rulesets: observedRulesets(),
		}))

		want := []planned{{"rulesets.protect", MismatchJudgment(NotApplicableEnvironmentsAbsent([]string{"production"}))}}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

	t.Run("environments created by the same plan are created before the ruleset that requires them", func(t *testing.T) {
		// rulesets を environments より前に書いても、Environment の作成が先になる
		src := requiringStagingSource + "    environments:\n      - name: staging\n      - name: production\n"
		got := Generate(observedTargets(t, src, observation.Result{
			RepositoryID: 7, Environments: &observation.Environments{Existing: []observation.Environment{}}, Rulesets: observedRulesets(),
		}))

		want := []planned{
			{"environments.staging", MismatchJudgment(Applicable())},
			{"environments.production", MismatchJudgment(Applicable())},
			{"rulesets.protect", MismatchJudgment(Applicable())},
		}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Fatalf("plans = %+v, want %+v", got, want)
		}
		changes := got.Repositories[0].logicalChanges()
		var kinds []UpdateOperationKind
		for _, c := range changes {
			for _, o := range c.Operations {
				kinds = append(kinds, o.Kind)
			}
		}
		if want := []UpdateOperationKind{EnvironmentCreation, EnvironmentCreation, RulesetCreation}; !slices.Equal(kinds, want) {
			t.Errorf("operation kinds = %v, want %v", kinds, want)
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
		got := Generate(observedTargets(t, src, observation.Result{
			RepositoryID: 7, Rulesets: observedRulesets(observation.InterpretedRuleset(1, "Tags", tags)),
		}))

		want := []planned{{"rulesets.tags", MatchJudgment()}}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

	const legacyAbsentSource = "repositories:\n  - name: owner/repo\n    rulesets:\n      - name: legacy\n        state: absent\n"

	t.Run("ruleset declared absent is planned as a deletion of the same name", func(t *testing.T) {
		got := Generate(observedTargets(t, legacyAbsentSource, observation.Result{
			RepositoryID: 7, Rulesets: observedRulesets(observation.InterpretedRuleset(1, "Legacy", disabledProtect())),
		}))

		want := []planned{{"rulesets.legacy", MismatchJudgment(Applicable())}}
		if got := plansOf(got); !reflect.DeepEqual(got, want) {
			t.Errorf("plans = %+v, want %+v", got, want)
		}
	})

	t.Run("ruleset declared absent with an unknown enforcement is not applicable because of the uninterpreted enforcement", func(t *testing.T) {
		parts := []observation.UninterpretedPart{{Kind: observation.UninterpretedEnforcement, Name: "enforced"}}
		got := Generate(observedTargets(t, legacyAbsentSource, observation.Result{
			RepositoryID: 7, Rulesets: observedRulesets(observation.UninterpretedRuleset(1, "Legacy", parts)),
		}))

		wantParts := []observation.UninterpretedPart{{Kind: observation.UninterpretedEnforcement, Name: "enforced"}}
		want := []planned{{"rulesets.legacy", NotComparableJudgment(NotApplicableUninterpreted(wantParts))}}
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
		got := Generate(observedTargets(t, src, observation.Result{
			RepositoryID: 7, General: observation.General{AllowMergeCommit: true}, Rulesets: observedRulesets(),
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
		got := Generate(observedTargets(t, rulesetsSource, observation.Result{
			RepositoryID: 7, Rulesets: &observation.Rulesets{Existing: observation.Unavailable[[]observation.Ruleset](observation.RepositoryVisibility(observation.VisibilityPrivate))},
		}))

		want := []planned{
			{"general.allow_auto_merge", MismatchJudgment(Applicable())},
			{"rulesets.protect", NotComparableJudgment(NotApplicable(NotApplicablePrivateRepository))},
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
	notConfiguredDefaultSetup := func() *observation.CodeScanningDefaultSetup {
		return &observation.CodeScanningDefaultSetup{
			State:       observation.Observed(setting.CodeScanningDefaultSetupNotConfigured),
			Languages:   observation.Unavailable[[]string](observation.UpperSettingState(setting.DefaultSetupState)),
			QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.UpperSettingState(setting.DefaultSetupState)),
			ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](observation.UpperSettingState(setting.DefaultSetupState)),
		}
	}
	// disabledActions は、Actions が無効なリポジトリの Actions permissions の観測結果。無効のときは Actions の設定の値を読まない。
	disabledActions := func() *observation.ActionsPermissions {
		return &observation.ActionsPermissions{
			AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UpperSettingState(setting.ActionsEnabled)),
			SHAPinningRequired: observation.Unavailable[bool](observation.UpperSettingState(setting.ActionsEnabled)),
			SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.ActionsEnabled)),
		}
	}
	// unknownPolicy は、Actions が有効で、Actions 許可ポリシーが reco の知らない値の Actions permissions の観測結果。
	unknownPolicy := func() *observation.ActionsPermissions {
		return &observation.ActionsPermissions{
			Enabled:            true,
			AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableUnknownValue),
			SHAPinningRequired: observation.Observed(false),
			SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UnverifiableUnknownValue),
		}
	}

	t.Run("declared policy is judged applicable and carries the side effect", func(t *testing.T) {
		criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"example/*"}}
		got := Generate(observedTargets(t, source("        allowed_actions: all\n"), observation.Result{
			RepositoryID: 7,
			ActionsPermissions: &observation.ActionsPermissions{
				Enabled: true, AllowedActions: observation.Observed(setting.AllowedActionsSelected), SHAPinningRequired: observation.Observed(false),
				SelectedActions: observation.Observed(criteria),
			},
			CodeScanningDefaultSetup: notConfiguredDefaultSetup(),
		}))

		want := []SettingPlan{{
			Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)),
			Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll), Judgment: MismatchJudgment(Applicable()),
			SideEffects: []SideEffect{{Kind: SideEffectSelectedActionsDiscarded, Observed: observation.Observed(setting.SelectedActionsCriteriaValue(criteria))}},
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("declared enabled false alone is reconciled and carries the side effect on the configured default setup", func(t *testing.T) {
		got := Generate(observedTargets(t, source("        enabled: false\n"), observation.Result{
			RepositoryID: 7,
			ActionsPermissions: &observation.ActionsPermissions{
				Enabled: true, AllowedActions: observation.Observed(setting.AllowedActionsAll), SHAPinningRequired: observation.Observed(false),
				SelectedActions: observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.AllowedActions)),
			},
			CodeScanningDefaultSetup: &observation.CodeScanningDefaultSetup{
				State: observation.Observed(setting.CodeScanningDefaultSetupConfigured), Languages: observation.Observed([]string{"go"}),
				QuerySuite: observation.Observed(setting.CodeScanningQuerySuiteDefault), ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemote),
			},
		}))

		want := []SettingPlan{{
			Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(false), Judgment: MismatchJudgment(Applicable()),
			SideEffects: []SideEffect{{Kind: SideEffectDefaultSetupTreatedAsNotConfigured, Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))}},
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("enabled true with a policy on disabled actions plans only the not-comparable policy", func(t *testing.T) {
		got := Generate(observedTargets(t, source("        enabled: true\n        allowed_actions: all\n"), observation.Result{
			RepositoryID: 7, ActionsPermissions: disabledActions(), CodeScanningDefaultSetup: notConfiguredDefaultSetup(),
		}))

		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if s := got.Repositories[0].Settings; len(s) != 1 || s[0].Unit.Key() != setting.AllowedActions || s[0].Judgment.Result() != NotComparable {
			t.Errorf("Settings = %+v, want only the not-comparable %s", s, setting.AllowedActions)
		}
	})

	t.Run("sha_pinning_required alone on disabled actions is judged not applicable with the reason", func(t *testing.T) {
		got := Generate(observedTargets(t, source("        sha_pinning_required: true\n"), observation.Result{
			RepositoryID: 7, ActionsPermissions: disabledActions(),
		}))

		want := []SettingPlan{{
			Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
			Judgment: NotComparableJudgment(NotApplicable(NotApplicableActionsDisabled)),
		}}
		if len(got.Repositories) != 1 {
			t.Fatalf("Repositories = %+v, want one repository plan", got.Repositories)
		}
		if !reflect.DeepEqual(got.Repositories[0].Settings, want) {
			t.Errorf("Settings = %+v, want %+v", got.Repositories[0].Settings, want)
		}
	})

	t.Run("sha_pinning_required with enabled true on disabled actions is judged applicable with the enabling change", func(t *testing.T) {
		got := Generate(observedTargets(t, source("        enabled: true\n        sha_pinning_required: true\n"), observation.Result{
			RepositoryID: 7, ActionsPermissions: disabledActions(), CodeScanningDefaultSetup: notConfiguredDefaultSetup(),
		}))

		want := []SettingPlan{
			{
				Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Judgment: MismatchJudgment(Applicable()),
				ResumedSettings: []setting.Key{setting.AllowedActions, setting.SelectedActions}, ResumesDefaultSetup: true,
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
		got := Generate(observedTargets(t, source("        sha_pinning_required: true\n"), observation.Result{
			RepositoryID: 7, ActionsPermissions: unknownPolicy(),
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
		got := Generate(observedTargets(t, source("        allowed_actions: all\n"), observation.Result{
			RepositoryID: 7, ActionsPermissions: unknownPolicy(), CodeScanningDefaultSetup: notConfiguredDefaultSetup(),
		}))

		want := []SettingPlan{{
			Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue),
			Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll), Judgment: NotComparableJudgment(NotApplicable(NotApplicableUnknownValue)),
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
		got := Generate(observedTargets(t, actionsAccessSource, observation.Result{
			RepositoryID: 7, ActionsAccess: &observation.ActionsAccess{AccessLevel: observation.Observed(setting.AccessOrganization)},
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
		got := Generate(observedTargets(t, forkPullRequestApprovalSource, observation.Result{
			RepositoryID:            7,
			ForkPullRequestApproval: &observation.ForkPullRequestApproval{ApprovalPolicy: observation.Observed(setting.ForkPullRequestApprovalFirstTimeContributors)},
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
		got := Generate(observedTargets(t, forkPullRequestApprovalSource, observation.Result{
			RepositoryID:            7,
			ForkPullRequestApproval: &observation.ForkPullRequestApproval{ApprovalPolicy: observation.Unavailable[setting.ForkPullRequestApprovalPolicy](observation.RepositoryVisibility(observation.VisibilityPrivate))},
		}))

		want := []SettingPlan{{
			Unit:     setting.RepositorySettingUnit(setting.ForkPullRequestApproval),
			Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(observation.VisibilityPrivate)),
			Desired:  setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors),
			Judgment: NotComparableJudgment(NotApplicable(NotApplicablePrivateRepository)),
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
		got := Generate(observedTargets(t, forkPullRequestsSource, observation.Result{
			RepositoryID:            7,
			ForkPullRequestApproval: &observation.ForkPullRequestApproval{ApprovalPolicy: observation.Unavailable[setting.ForkPullRequestApprovalPolicy](observation.RepositoryVisibility(observation.VisibilityPrivate))},
			PrivateForkPullRequestWorkflows: &observation.PrivateForkPullRequestWorkflows{
				Conditions: observation.Observed(setting.PrivateForkPullRequestWorkflowConditions{}),
			},
		}))

		want := []SettingPlan{
			{
				Unit: setting.RepositorySettingUnit(setting.ForkPullRequestApproval), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(observation.VisibilityPrivate)),
				Desired: approval, Judgment: NotComparableJudgment(NotApplicable(NotApplicablePrivateRepository)),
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
		got := Generate(observedTargets(t, forkPullRequestsSource, observation.Result{
			RepositoryID:            7,
			ForkPullRequestApproval: &observation.ForkPullRequestApproval{ApprovalPolicy: observation.Observed(setting.ForkPullRequestApprovalAllExternalContributors)},
			PrivateForkPullRequestWorkflows: &observation.PrivateForkPullRequestWorkflows{
				Conditions: observation.Unavailable[setting.PrivateForkPullRequestWorkflowConditions](observation.RepositoryVisibility(observation.VisibilityPublic)),
			},
		}))

		want := []SettingPlan{
			{Unit: setting.RepositorySettingUnit(setting.ForkPullRequestApproval), Observed: observation.Observed(approval), Desired: approval, Judgment: MatchJudgment()},
			{
				Unit: setting.RepositorySettingUnit(setting.PrivateForkPullRequestWorkflows), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(observation.VisibilityPublic)),
				Desired: conditions, Judgment: NotComparableJudgment(NotApplicable(NotApplicablePublicRepository)),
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
	got := Generate(observedTargets(t, oidcSubjectSource, observation.Result{
		RepositoryID: 7,
		OIDCSubject:  &observation.OIDCSubject{Customization: observation.Observed(setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(true)})},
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
	changes := got.Repositories[0].logicalChanges()
	wantChanges := []LogicalChange{{
		DesiredState: []configuration.ManagedSetting{{Unit: unit, Desired: desired}},
		Operations: []UpdateOperation{{
			Kind: SettingUpdate, Unit: unit, Value: desired,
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
	got := Generate(observedTargets(t, retentionSource, observation.Result{
		RepositoryID: 7, Retention: &observation.Retention{Days: 90, MaximumAllowedDays: 90},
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

// observedTargets は、設定宣言 source の全リポジトリを選んだ対象に、計画時の観測結果 observations を宣言の並びで添えて返す。
func observedTargets(t *testing.T, source string, observations ...observation.Result) []ObservedTarget {
	t.Helper()
	file := configuration.File{Dir: fstest.MapFS{"reco.yaml": {Data: []byte(source)}}, Name: "reco.yaml", Path: "./reco.yaml"}
	targets, err := LoadTargets(file, nil)
	if err != nil {
		t.Fatalf("LoadTargets() error = %v", err)
	}
	all := targets.All()
	if len(all) != len(observations) {
		t.Fatalf("observedTargets() got %d observations for %d targets", len(observations), len(all))
	}
	observed := make([]ObservedTarget, len(all))
	for i, target := range all {
		observed[i] = target.WithObservation(observations[i])
	}
	return observed
}
