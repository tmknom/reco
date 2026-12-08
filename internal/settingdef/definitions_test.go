package settingdef

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// testDefinitions は、現行の設定の関係に依存しない、引くメソッドのテスト用の事実。
func testDefinitions() Definitions {
	enabled := setting.BoolValue(true)
	return Definitions{
		Dependencies: []Dependency{{Prerequisite: setting.HasIssues, Dependent: setting.HasWiki, DisabledDependent: setting.BoolValue(false)}},
		UpdatePrerequisites: []UpdatePrerequisite{
			RejectedWithout(setting.HasWiki, setting.HasIssues, RequiresValue(enabled)),
			UnchangedWithout(setting.HasWiki, setting.HasProjects, enabled),
		},
		CombinationConstraints: []CombinationConstraint{{Members: []setting.Key{setting.HasIssues, setting.HasProjects}}},
		ValueRanges:            []ValueRange{{Setting: setting.RetentionDays, Magnitude: setting.Value.RetentionDays}},
		References:             []Reference{ReferenceToBranch(setting.DefaultBranch, setting.Value.DefaultBranch)},
		ChangeGroupings:        []ChangeGrouping{{Grouping: MergeMethodsGrouping, Members: []setting.Key{setting.HasIssues, setting.HasProjects}, Requests: GroupedInOneRequest}},
	}
}

func TestDefinitions_PrerequisitesOf(t *testing.T) {
	d := testDefinitions()
	if got := d.PrerequisitesOf(setting.HasWiki); len(got) != 2 || got[0].Prerequisite() != setting.HasIssues || got[1].Prerequisite() != setting.HasProjects {
		t.Errorf("PrerequisitesOf(%s) = %+v, want the two prerequisites in order", setting.HasWiki, got)
	}
	if got := d.PrerequisitesOf(setting.HasIssues); got != nil {
		t.Errorf("PrerequisitesOf(%s) = %+v, want nil", setting.HasIssues, got)
	}
}

func TestDefinitions_DependencyOn(t *testing.T) {
	d := testDefinitions()
	if got, ok := d.DependencyOn(setting.HasIssues); !ok || got.Dependent != setting.HasWiki {
		t.Errorf("DependencyOn(%s) = (%+v, %v), want the dependency of %s", setting.HasIssues, got, ok, setting.HasWiki)
	}
	if _, ok := d.DependencyOn(setting.HasWiki); ok {
		t.Errorf("DependencyOn(%s) found a dependency, want none", setting.HasWiki)
	}
}

func TestDefinitions_CombinationConstraintOf(t *testing.T) {
	d := testDefinitions()
	if got, ok := d.CombinationConstraintOf(setting.HasProjects); !ok || !slices.Equal(got.Members, []setting.Key{setting.HasIssues, setting.HasProjects}) {
		t.Errorf("CombinationConstraintOf(%s) = (%+v, %v), want the constraint", setting.HasProjects, got, ok)
	}
	if _, ok := d.CombinationConstraintOf(setting.HasWiki); ok {
		t.Errorf("CombinationConstraintOf(%s) found a constraint, want none", setting.HasWiki)
	}
}

func TestDefinitions_ValueRangeOf(t *testing.T) {
	d := testDefinitions()
	if got, ok := d.ValueRangeOf(setting.RetentionDays); !ok || got.Magnitude(setting.RetentionDaysValue(30)) != 30 {
		t.Errorf("ValueRangeOf(%s) = (%+v, %v), want the range", setting.RetentionDays, got, ok)
	}
	if _, ok := d.ValueRangeOf(setting.HasWiki); ok {
		t.Errorf("ValueRangeOf(%s) found a range, want none", setting.HasWiki)
	}
}

func TestDefinitions_ReferencesOf(t *testing.T) {
	d := testDefinitions()
	if got := d.ReferencesOf(setting.DefaultBranch); len(got) != 1 || got[0].Target() != ReferenceBranch {
		t.Errorf("ReferencesOf(%s) = %+v, want the branch reference", setting.DefaultBranch, got)
	}
	if got := d.ReferencesOf(setting.HasWiki); got != nil {
		t.Errorf("ReferencesOf(%s) = %+v, want nil", setting.HasWiki, got)
	}
}

func TestDefinitions_GroupingOf(t *testing.T) {
	d := testDefinitions()
	if got, ok := d.GroupingOf(setting.HasProjects); !ok || got.Grouping != MergeMethodsGrouping {
		t.Errorf("GroupingOf(%s) = (%+v, %v), want the grouping", setting.HasProjects, got, ok)
	}
	if _, ok := d.GroupingOf(setting.HasWiki); ok {
		t.Errorf("GroupingOf(%s) found a grouping, want none", setting.HasWiki)
	}
}

// TestAll_ReturnsNewSlices は、呼び出し側が要素を書き換えても、次の All が変わらないことを確かめる。
func TestAll_ReturnsNewSlices(t *testing.T) {
	first := All()
	first.ChangeGroupings[0].Members[0] = setting.HasWiki
	if got := All().ChangeGroupings[0].Members[0]; got == setting.HasWiki {
		t.Errorf("All() shares the members of a grouping with an earlier call")
	}
}

// TestAll_EveryDependencyHasUpdatePrerequisite は、設定の依存関係のどの組にも、同じ組の更新の前提があることを確かめる。
// 依存関係は前提の設定を無効にすると依存する設定も無効にする関係で、依存する設定の更新もその前提を要するため。
func TestAll_EveryDependencyHasUpdatePrerequisite(t *testing.T) {
	d := All()
	for _, dependency := range d.Dependencies {
		if !slices.ContainsFunc(d.PrerequisitesOf(dependency.Dependent), func(p UpdatePrerequisite) bool { return p.Prerequisite() == dependency.Prerequisite }) {
			t.Errorf("dependency of %s on %s has no update prerequisite", dependency.Dependent, dependency.Prerequisite)
		}
	}
}

// TestAll_PrerequisiteComesFirst は、前提の設定が、管理の単位の並びで依存する設定より前にあり、同じ並びに属することを確かめる。
// 実行の順序は、前提を有効にする変更を依存する設定の変更より後に移さないため、計画の並びがこれを保つ。
func TestAll_PrerequisiteComesFirst(t *testing.T) {
	d := All()
	pairs := make([][2]setting.Key, 0, len(d.Dependencies)+len(d.UpdatePrerequisites))
	for _, dependency := range d.Dependencies {
		pairs = append(pairs, [2]setting.Key{dependency.Prerequisite, dependency.Dependent})
	}
	for _, p := range d.UpdatePrerequisites {
		pairs = append(pairs, [2]setting.Key{p.Prerequisite(), p.Dependent()})
	}
	for _, pair := range pairs {
		order := setting.RepositorySettingUnits()
		if pair[1].HasEnvironmentName() {
			order = setting.EnvironmentSettingUnits()
		}
		prerequisite, dependent := slices.Index(order, pair[0]), slices.Index(order, pair[1])
		if prerequisite < 0 || dependent < 0 || prerequisite >= dependent {
			t.Errorf("prerequisite %s does not come before %s in the same order of management units", pair[0], pair[1])
		}
	}
}

// TestAll_KeysAreManagementUnits は、どの事実のキーも、管理の単位の形であることを確かめる。
func TestAll_KeysAreManagementUnits(t *testing.T) {
	d := All()
	var keys []setting.Key
	for _, dependency := range d.Dependencies {
		keys = append(keys, dependency.Prerequisite, dependency.Dependent)
	}
	for _, p := range d.UpdatePrerequisites {
		keys = append(keys, p.Prerequisite(), p.Dependent())
	}
	for _, c := range d.CombinationConstraints {
		keys = append(keys, c.Members...)
	}
	for _, r := range d.ValueRanges {
		keys = append(keys, r.Setting)
	}
	for _, r := range d.References {
		keys = append(keys, r.Setting())
	}
	for _, g := range d.ChangeGroupings {
		keys = append(keys, g.Members...)
	}
	for _, key := range keys {
		if !slices.Contains(setting.Keys(), key) {
			t.Errorf("%q is not a management unit", key)
		}
	}
}

// TestAll_SettingBelongsToOneFactOfEachKind は、一つの設定が、二つ以上の組み合わせの制約、値の範囲、まとめ方に属さないことを確かめる。
// 引くメソッドは最初の一つだけを返すため。
func TestAll_SettingBelongsToOneFactOfEachKind(t *testing.T) {
	d := All()
	kinds := map[string][][]setting.Key{}
	for _, c := range d.CombinationConstraints {
		kinds["combination constraint"] = append(kinds["combination constraint"], c.Members)
	}
	for _, r := range d.ValueRanges {
		kinds["value range"] = append(kinds["value range"], []setting.Key{r.Setting})
	}
	for _, g := range d.ChangeGroupings {
		kinds["change grouping"] = append(kinds["change grouping"], g.Members)
	}
	for kind, memberships := range kinds {
		seen := map[setting.Key]bool{}
		for _, members := range memberships {
			for _, key := range members {
				if seen[key] {
					t.Errorf("%s belongs to two facts of %s", key, kind)
				}
				seen[key] = true
			}
		}
	}
}

// TestAll_CombinationConstraintIsGroupedInOneRequest は、組み合わせの制約のメンバーが、一つの要求で送るまとめ方のメンバーと一致することを確かめる。
// 変更予定ごとに送ると、先に送る要求が組み合わせを満たさずに拒否され得るため。
func TestAll_CombinationConstraintIsGroupedInOneRequest(t *testing.T) {
	d := All()
	for _, c := range d.CombinationConstraints {
		g, ok := d.GroupingOf(c.Members[0])
		if !ok || g.Requests != GroupedInOneRequest || !slices.Equal(slices.Sorted(slices.Values(g.Members)), slices.Sorted(slices.Values(c.Members))) {
			t.Errorf("combination constraint of %v is not grouped in one request with the same members", c.Members)
		}
	}
}

// TestAll_SettingsUnderDefaultSetupStateRequireConfigured は、Default setup の状態の下位の設定のどれにも、構成済みを前提とする更新の前提があることを確かめる。
func TestAll_SettingsUnderDefaultSetupStateRequireConfigured(t *testing.T) {
	d := All()
	configured := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)
	for _, key := range setting.DefaultSetupSettingsUnderState() {
		if !slices.ContainsFunc(d.PrerequisitesOf(key), func(p UpdatePrerequisite) bool {
			return p.Prerequisite() == setting.DefaultSetupState && p.Required().SatisfiedBy(configured)
		}) {
			t.Errorf("%s has no update prerequisite on the configured default setup", key)
		}
	}
}

// TestAll_UpdatePrerequisites は、更新の前提ごとに、前提の設定と満たさないときの応答と前提が要る遷移が、設定ごとの設計の定めるものであることを確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストで、属性を書き違えると一般規則の判断が黙って変わるため置く。
func TestAll_UpdatePrerequisites(t *testing.T) {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	cases := []struct {
		dependent    setting.Key
		prerequisite setting.Key
		response     UnsatisfiedResponse
		satisfiedBy  setting.Value
		appliesTo    []setting.Value
		notAppliesTo []setting.Value
	}{
		{dependent: setting.SquashMergeCommit, prerequisite: setting.AllowSquashMerge, response: ResponseRejected, satisfiedBy: enabled},
		{dependent: setting.MergeCommit, prerequisite: setting.AllowMergeCommit, response: ResponseRejected, satisfiedBy: enabled},
		{dependent: setting.SHAPinningRequired, prerequisite: setting.ActionsEnabled, response: ResponseAcceptedChangingPrerequisite, satisfiedBy: enabled, appliesTo: []setting.Value{enabled, disabled}},
		{dependent: setting.SelectedActions, prerequisite: setting.AllowedActions, response: ResponseRejected, satisfiedBy: setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)},
		{
			dependent: setting.EnvironmentPreventSelfReview, prerequisite: setting.EnvironmentReviewerSet, response: ResponseRejected,
			satisfiedBy: setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})), appliesTo: []setting.Value{enabled, disabled},
		},
		{
			dependent: setting.DependabotSecurityUpdates, prerequisite: setting.DependabotAlerts, response: ResponseRejected, satisfiedBy: enabled,
			appliesTo: []setting.Value{setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled), setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled)},
		},
		{dependent: setting.RepositoryPushProtection, prerequisite: setting.SecretScanningEnabled, response: ResponseAcceptedUnchanged, satisfiedBy: enabled, appliesTo: []setting.Value{enabled}, notAppliesTo: []setting.Value{disabled}},
	}
	d := All()
	for _, tc := range cases {
		t.Run(string(tc.dependent), func(t *testing.T) {
			got := d.PrerequisitesOf(tc.dependent)
			if len(got) != 1 {
				t.Fatalf("PrerequisitesOf(%s) = %+v, want one", tc.dependent, got)
			}
			p := got[0]
			if p.Prerequisite() != tc.prerequisite || p.Response() != tc.response || !p.Required().SatisfiedBy(tc.satisfiedBy) {
				t.Errorf("prerequisite of %s = %+v, want %s with response %d satisfied by %v", tc.dependent, p, tc.prerequisite, tc.response, tc.satisfiedBy)
			}
			for _, v := range tc.appliesTo {
				if !p.AppliesTo(v) {
					t.Errorf("AppliesTo(%v) = false, want true", v)
				}
			}
			for _, v := range tc.notAppliesTo {
				if p.AppliesTo(v) {
					t.Errorf("AppliesTo(%v) = true, want false", v)
				}
			}
		})
	}
}

// TestAll_ValueRanges は、保持日数の値の範囲が、期待値の日数を上限と比べることを確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_ValueRanges(t *testing.T) {
	r, ok := All().ValueRangeOf(setting.RetentionDays)
	if !ok || r.Magnitude(setting.RetentionDaysValue(90)) != 90 {
		t.Errorf("ValueRangeOf(%s) = (%+v, %v), want the range read from the days", setting.RetentionDays, r, ok)
	}
}

// TestAll_References は、デフォルトブランチがブランチを、Ruleset が required_deployments の Environment を参照することを確かめる。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_References(t *testing.T) {
	d := All()
	branch := d.ReferencesOf(setting.DefaultBranch)
	if len(branch) != 1 || branch[0].Target() != ReferenceBranch || !slices.Equal(branch[0].Names(setting.DefaultBranchValue("develop")), []string{"develop"}) {
		t.Errorf("ReferencesOf(%s) = %+v, want the branch of the desired value", setting.DefaultBranch, branch)
	}
	environments := d.ReferencesOf(setting.RulesetResource)
	ruleset := setting.RulesetValue(setting.Ruleset{Rules: []setting.RulesetRule{setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: []string{"production", "staging"}})}})
	if len(environments) != 1 || environments[0].Target() != ReferenceEnvironment || !slices.Equal(environments[0].Names(ruleset), []string{"production", "staging"}) {
		t.Errorf("ReferencesOf(%s) = %+v, want the environments of required_deployments", setting.RulesetResource, environments)
	}
}

// TestAll_ChangeGroupings は、まとめ方ごとのメンバーと要求の送り方を確かめる。メンバーの並びは要求に入れる並びである。
// 事実の属性を設定ごとの設計の記述と照合する仕様のテストである。
func TestAll_ChangeGroupings(t *testing.T) {
	cases := []struct {
		grouping Grouping
		members  []setting.Key
		requests GroupingRequests
	}{
		{grouping: MergeMethodsGrouping, members: []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge}, requests: GroupedInOneRequest},
		{grouping: SelectedActionsGrouping, members: []setting.Key{setting.AllowedActions, setting.SelectedActions}, requests: GroupedInSequentialRequests},
		{
			grouping: DefaultSetupGrouping, requests: GroupedInOneRequest,
			members: []setting.Key{setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel},
		},
	}
	d := All()
	for _, tc := range cases {
		g, ok := d.GroupingOf(tc.members[0])
		if !ok || g.Grouping != tc.grouping || !slices.Equal(g.Members, tc.members) || g.Requests != tc.requests {
			t.Errorf("GroupingOf(%s) = (%+v, %v), want %d of %v with requests %d", tc.members[0], g, ok, tc.grouping, tc.members, tc.requests)
		}
	}
}
