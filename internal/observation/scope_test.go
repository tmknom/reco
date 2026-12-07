package observation

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestScopeOf は、管理の単位から、その設定の領域と、単位が名指すリポジトリリソースの名前を種類ごとに範囲へ入れる規則を確かめる。
//
//trace:checks FR-004
func TestScopeOf(t *testing.T) {
	// 同じ綴りの Environment と Ruleset を使い、名前を別の種類の範囲に入れないことを確かめる
	environment := mustEnvironmentName(t, "production")
	ruleset := mustRulesetName(t, "production")
	cases := []struct {
		name            string
		unit            setting.Unit
		wantArea        setting.Area
		wantEnvironment bool
		wantRuleset     bool
	}{
		{name: "a repository setting adds its area and names no resource", unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), wantArea: setting.AreaGeneral},
		{name: "a repository variable adds its area and names no resource", unit: setting.RepositoryVariableUnit(mustVariableName(t, "REGION")), wantArea: setting.AreaRepositoryVariables},
		{name: "an environment adds the environments area and its name", unit: setting.EnvironmentUnit(environment), wantArea: setting.AreaEnvironments, wantEnvironment: true},
		{name: "a setting in an environment adds the environments area and the environment name", unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, environment), wantArea: setting.AreaEnvironments, wantEnvironment: true},
		{
			name:     "an environment variable adds the environment variables area and the environment name",
			unit:     setting.EnvironmentVariableUnit(environment, mustVariableName(t, "REGION")),
			wantArea: setting.AreaEnvironmentVariables, wantEnvironment: true,
		},
		{name: "a ruleset adds the rulesets area and its name as a ruleset only", unit: setting.RulesetUnit(ruleset), wantArea: setting.AreaRulesets, wantRuleset: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := ScopeOf([]setting.Unit{tc.unit})
			for _, area := range setting.Areas() {
				if got := s.IncludesArea(area); got != (area == tc.wantArea) {
					t.Errorf("IncludesArea(%v) = %v, want %v", area, got, area == tc.wantArea)
				}
			}
			if got := s.IncludesEnvironment("Production"); got != tc.wantEnvironment {
				t.Errorf("IncludesEnvironment() = %v, want %v", got, tc.wantEnvironment)
			}
			if got := s.IncludesRuleset("Production"); got != tc.wantRuleset {
				t.Errorf("IncludesRuleset() = %v, want %v", got, tc.wantRuleset)
			}
			if s.IncludesEnvironmentDeletionLoss("Production") {
				t.Error("IncludesEnvironmentDeletionLoss() = true, want false")
			}
		})
	}
}

// TestEntireScope は、状態確認の範囲が、すべての設定の領域と一覧のすべてのリポジトリリソースを含み、Secret の一覧を読む Environment を持たないことを確かめる。
//
//trace:checks FR-004
func TestEntireScope(t *testing.T) {
	s := EntireScope()
	for _, area := range setting.Areas() {
		if !s.IncludesArea(area) {
			t.Errorf("IncludesArea(%v) = false, want true", area)
		}
	}
	if !s.IncludesEnvironment("café") || !s.IncludesRuleset("Protéct") {
		t.Error("EntireScope() does not include every repository resource")
	}
	if s.IncludesEnvironmentDeletionLoss("legacy") {
		t.Error("IncludesEnvironmentDeletionLoss() = true, want false")
	}
}

// TestScope_WithEnvironmentDeletionLosses は、削除で失われるものまで読む Environment を、
// リポジトリリソースごとの読み取りの範囲にも入れることを確かめる。削除で失われる値が個別パターンを含むため。
//
//trace:checks FR-004 INV-001
func TestScope_WithEnvironmentDeletionLosses(t *testing.T) {
	s := ScopeOf(nil).WithEnvironmentDeletionLosses(mustEnvironmentName(t, "legacy"))
	if !s.IncludesEnvironmentDeletionLoss("Legacy") {
		t.Error("IncludesEnvironmentDeletionLoss() = false, want true")
	}
	if !s.IncludesEnvironment("Legacy") {
		t.Error("IncludesEnvironment() = false, want true")
	}
}

// TestScope_WithoutResourceReadsOf は、名前をリポジトリリソースごとの読み取りの範囲から外し、設定の領域は残すことを確かめる。
// 削除した Environment の存在は一覧で確かめるため、Environments の領域を外すと一覧を読まなくなる。
//
//trace:checks FR-004
func TestScope_WithoutResourceReadsOf(t *testing.T) {
	legacy := mustEnvironmentName(t, "legacy")
	staging := mustEnvironmentName(t, "staging")
	units := []setting.Unit{setting.EnvironmentUnit(legacy), setting.EnvironmentUnit(staging)}
	s := ScopeOf(units).WithEnvironmentDeletionLosses(legacy).WithoutResourceReadsOf(mustEnvironmentName(t, "LEGACY"))
	if !s.IncludesArea(setting.AreaEnvironments) {
		t.Error("IncludesArea(AreaEnvironments) = false, want true")
	}
	if s.IncludesEnvironment("legacy") {
		t.Error(`IncludesEnvironment("legacy") = true, want false`)
	}
	if s.IncludesEnvironmentDeletionLoss("legacy") {
		t.Error(`IncludesEnvironmentDeletionLoss("legacy") = true, want false`)
	}
	if !s.IncludesEnvironment("staging") {
		t.Error(`IncludesEnvironment("staging") = false, want true`)
	}
}

// TestScope_WithoutResourceReadsOfAllResources は、一覧のすべてを範囲にした範囲から名前を外そうとすると止まることを確かめる。
//
//trace:checks FR-004
func TestScope_WithoutResourceReadsOfAllResources(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("WithoutResourceReadsOf() did not panic")
		}
	}()
	_ = EntireScope().WithoutResourceReadsOf(mustEnvironmentName(t, "legacy"))
}

// TestScope_DoesNotShareSlices は、範囲を広げても元の範囲とそこから作ったほかの範囲を書き換えないことを確かめる。
//
//trace:checks FR-004
func TestScope_DoesNotShareSlices(t *testing.T) {
	base := ScopeOf([]setting.Unit{setting.RepositorySettingUnit(setting.AllowAutoMerge), setting.RepositorySettingUnit(setting.ActionsEnabled), setting.RepositorySettingUnit(setting.RetentionDays)})
	withRulesets := base.WithAreas(setting.AreaRulesets)
	withDependabot := base.WithAreas(setting.AreaDependabot)
	if base.IncludesArea(setting.AreaRulesets) || base.IncludesArea(setting.AreaDependabot) {
		t.Error("WithAreas() changed the original scope")
	}
	if !withRulesets.IncludesArea(setting.AreaRulesets) || withRulesets.IncludesArea(setting.AreaDependabot) {
		t.Error("WithAreas() changed another scope made from the same scope")
	}
	if !withDependabot.IncludesArea(setting.AreaDependabot) {
		t.Error("IncludesArea(AreaDependabot) = false, want true")
	}

	legacy := mustEnvironmentName(t, "legacy")
	staging := mustEnvironmentName(t, "staging")
	named := ScopeOf([]setting.Unit{setting.EnvironmentUnit(legacy), setting.EnvironmentUnit(staging)})
	_ = named.WithoutResourceReadsOf(legacy)
	if !named.IncludesEnvironment("legacy") {
		t.Error("WithoutResourceReadsOf() changed the original scope")
	}
}

//trace:checks FR-004
func TestScope_IncludesEnvironment(t *testing.T) {
	named := func(names ...string) Scope {
		environments := make([]setting.EnvironmentName, len(names))
		for i, name := range names {
			environments[i] = mustEnvironmentName(t, name)
		}
		return Scope{environments: environments}
	}
	cases := []struct {
		name     string
		scope    Scope
		observed string
		want     bool
	}{
		{name: "all resources include any name", scope: EntireScope(), observed: "café", want: true},
		{name: "a name that differs only in ASCII case is included", scope: named("qa", "production"), observed: "Production", want: true},
		{name: "a different name is not included", scope: named("production"), observed: "staging"},
		{name: "a name whose identity cannot be determined is not included", scope: named("cafe"), observed: "café"},
		{name: "no named environment includes no name", scope: named(), observed: "production"},
		{
			// 削除で失われる値は個別パターンを含むため、管理の単位で名指さなくても読む
			name:     "an environment named only for reading what its deletion loses is included",
			scope:    ScopeOf(nil).WithEnvironmentDeletionLosses(mustEnvironmentName(t, "production")),
			observed: "Production",
			want:     true,
		},
		{
			name:     "a named ruleset does not include an environment of the same name",
			scope:    Scope{rulesets: []setting.RulesetName{mustRulesetName(t, "production")}},
			observed: "production",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.IncludesEnvironment(tc.observed); got != tc.want {
				t.Errorf("IncludesEnvironment(%q) = %v, want %v", tc.observed, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 INV-001
func TestScope_IncludesEnvironmentDeletion(t *testing.T) {
	readForDeletionLoss := func(names ...string) Scope {
		environments := make([]setting.EnvironmentName, len(names))
		for i, name := range names {
			environments[i] = mustEnvironmentName(t, name)
		}
		return ScopeOf(nil).WithEnvironmentDeletionLosses(environments...)
	}
	cases := []struct {
		name     string
		scope    Scope
		observed string
		want     bool
	}{
		{name: "a name that differs only in ASCII case is included", scope: readForDeletionLoss("qa", "legacy"), observed: "Legacy", want: true},
		{name: "a different name is not included", scope: readForDeletionLoss("legacy"), observed: "staging"},
		{name: "a name whose identity cannot be determined is not included", scope: readForDeletionLoss("cafe"), observed: "café"},
		// show は一覧のすべての Environment を読むが、Secret の要求は送らない
		{name: "all resources include no name", scope: EntireScope(), observed: "legacy"},
		{
			name:     "an environment named only for reading its settings is not included",
			scope:    Scope{environments: []setting.EnvironmentName{mustEnvironmentName(t, "legacy")}},
			observed: "legacy",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.IncludesEnvironmentDeletionLoss(tc.observed); got != tc.want {
				t.Errorf("IncludesEnvironmentDeletionLoss(%q) = %v, want %v", tc.observed, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 FR-005
func TestScope_IncludesRuleset(t *testing.T) {
	named := func(names ...string) Scope {
		rulesets := make([]setting.RulesetName, len(names))
		for i, name := range names {
			rulesets[i] = mustRulesetName(t, name)
		}
		return Scope{rulesets: rulesets}
	}
	cases := []struct {
		name     string
		scope    Scope
		observed string
		want     bool
	}{
		{name: "all resources include any name", scope: EntireScope(), observed: "Protéct", want: true},
		{name: "a name that differs only in ASCII case is included", scope: named("protect"), observed: "Protect", want: true},
		{name: "a different name is not included", scope: named("protect"), observed: "release"},
		{name: "a name whose identity cannot be determined is not included", scope: named("protect"), observed: "Protéct"},
		{name: "no named ruleset includes no name", scope: named(), observed: "protect"},
		{
			name:     "a named environment does not include a ruleset of the same name",
			scope:    Scope{environments: []setting.EnvironmentName{mustEnvironmentName(t, "protect")}},
			observed: "protect",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.IncludesRuleset(tc.observed); got != tc.want {
				t.Errorf("IncludesRuleset(%q) = %v, want %v", tc.observed, got, tc.want)
			}
		})
	}
}

// TestScope_Branch は、存在を読むブランチとして名指した名前を返し、名指さない範囲では空文字列を返すことを確かめる。
//
//trace:checks FR-004
func TestScope_Branch(t *testing.T) {
	cases := []struct {
		name  string
		scope Scope
		want  string
	}{
		{name: "named branch is returned", scope: ScopeOf(nil).WithBranch("release"), want: "release"},
		{name: "scope naming no branch returns empty", scope: ScopeOf(nil), want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.Branch(); got != tc.want {
				t.Errorf("Branch() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestScope_Covers は、観測した範囲が、使う側の求める範囲の設定の領域とリポジトリリソースとブランチのすべてを読んだかの規則を確かめる。
//
//trace:checks FR-004
func TestScope_Covers(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	legacy := mustEnvironmentName(t, "legacy")
	protect := mustRulesetName(t, "protect")
	named := ScopeOf([]setting.Unit{setting.RepositorySettingUnit(setting.AllowAutoMerge), setting.EnvironmentUnit(production), setting.RulesetUnit(protect)})
	cases := []struct {
		name     string
		observed Scope
		required Scope
		want     bool
	}{
		{name: "the same scope is covered", observed: named, required: named, want: true},
		{name: "a missing area is not covered", observed: named, required: named.WithAreas(setting.AreaDependabot)},
		{name: "all resources cover named environments and rulesets", observed: EntireScope(), required: named, want: true},
		{
			name:     "a missing environment name is not covered",
			observed: ScopeOf([]setting.Unit{setting.RepositorySettingUnit(setting.AllowAutoMerge), setting.RulesetUnit(protect)}).WithAreas(setting.AreaEnvironments),
			required: named,
		},
		{
			name:     "a missing ruleset name is not covered",
			observed: ScopeOf([]setting.Unit{setting.RepositorySettingUnit(setting.AllowAutoMerge), setting.EnvironmentUnit(production)}).WithAreas(setting.AreaRulesets),
			required: named,
		},
		{
			name:     "an environment read only for its settings does not cover reading what its deletion loses",
			observed: ScopeOf([]setting.Unit{setting.EnvironmentUnit(legacy)}),
			required: ScopeOf([]setting.Unit{setting.EnvironmentUnit(legacy)}).WithEnvironmentDeletionLosses(legacy),
		},
		{
			name:     "all resources do not cover reading what a deletion loses",
			observed: EntireScope(),
			required: ScopeOf(nil).WithAreas(setting.AreaEnvironments).WithEnvironmentDeletionLosses(legacy),
		},
		{name: "named resources do not cover all resources", observed: named.WithAreas(setting.Areas()...), required: EntireScope()},
		{name: "a scope naming no branch does not cover a named branch", observed: named, required: named.WithBranch("develop")},
		{name: "a named branch covers a scope naming no branch", observed: named.WithBranch("develop"), required: named, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.observed.Covers(tc.required); got != tc.want {
				t.Errorf("Covers() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestScope_IncludesEnvironmentList は、Environment の一覧を、Environments と Environment Variables のどちらの領域でも読むことを確かめる。
// Environment Variables は属する先の Environment を同じ観測で確かめてから読むため。
//
//trace:checks FR-004
func TestScope_IncludesEnvironmentList(t *testing.T) {
	cases := []struct {
		name  string
		scope Scope
		want  bool
	}{
		{name: "the environments area reads the list", scope: ScopeOf(nil).WithAreas(setting.AreaEnvironments), want: true},
		{name: "the environment variables area reads the list", scope: ScopeOf(nil).WithAreas(setting.AreaEnvironmentVariables), want: true},
		{name: "another area does not read the list", scope: ScopeOf(nil).WithAreas(setting.AreaGeneral, setting.AreaRepositoryVariables)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.IncludesEnvironmentList(); got != tc.want {
				t.Errorf("IncludesEnvironmentList() = %v, want %v", got, tc.want)
			}
		})
	}
}
