package github

import (
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/setting"
)

// TestObserve_Environments は、観測の範囲が個別パターンと変数の両方の読み取りに効き、範囲の外の Environment を読まないまま残すつなぎ目を確かめる。
//
//trace:checks FR-004 QR-002
func TestObserve_Environments(t *testing.T) {
	selected := &githubtest.DeploymentBranchPolicyBody{CustomBranchPolicies: true}
	noPatterns := githubtest.OK(githubtest.DeploymentBranchPoliciesBody{}.JSON())
	noVariables := githubtest.OK(githubtest.VariablesBody{}.JSON())
	policiesPath := func(name string) string { return environmentsPath + "/" + name + "/deployment-branch-policies" }
	variablesPath := func(name string) string { return environmentsPath + "/" + name + "/variables" }
	list := func(environments ...githubtest.EnvironmentBody) githubtest.Response {
		return githubtest.OK(githubtest.EnvironmentsBody{TotalCount: len(environments), Environments: environments}.JSON())
	}

	cases := []struct {
		name  string
		names []string
		areas []setting.Area
		// routes は、送ってよい要求の応答。名指さない Environment の応答も置き、送れば要求の並びの比較で検出する。
		routes       map[string]githubtest.Response
		wantRequests []string
		// wantUnread は、個別パターンと変数のどちらも読まなかったはずの Environment の名前。
		wantUnread []string
	}{
		{
			name:  "deployment patterns are read only for the named selected environment of the same name",
			names: []string{"staging", "qa"},
			areas: []setting.Area{setting.AreaEnvironments},
			routes: map[string]githubtest.Response{
				environmentsPath: list(
					githubtest.EnvironmentBody{ID: 1, Name: "other", DeploymentBranchPolicy: selected},
					githubtest.EnvironmentBody{ID: 2, Name: "Staging", DeploymentBranchPolicy: selected},
					githubtest.EnvironmentBody{ID: 3, Name: "qa"},
				),
				policiesPath("other"):   noPatterns,
				policiesPath("Staging"): noPatterns,
			},
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage, policiesPath("Staging") + firstPage},
			wantUnread:   []string{"other"},
		},
		{
			name:  "an unnamed environment named dot does not fail the observation",
			names: []string{"production"},
			areas: []setting.Area{setting.AreaEnvironments, setting.AreaEnvironmentVariables},
			routes: map[string]githubtest.Response{
				environmentsPath: list(
					githubtest.EnvironmentBody{ID: 1, Name: ".", DeploymentBranchPolicy: selected},
					githubtest.EnvironmentBody{ID: 2, Name: "production", DeploymentBranchPolicy: selected},
				),
				policiesPath("production"):  noPatterns,
				variablesPath("production"): noVariables,
			},
			wantRequests: []string{
				repositoryPath + "?", environmentsPath + firstPage,
				policiesPath("production") + firstPage, variablesPath("production") + variablesFirstPage,
			},
			wantUnread: []string{"."},
		},
		{
			name:  "variables are read only from the named environments after the patterns in the list order",
			names: []string{"staging", "production"},
			areas: []setting.Area{setting.AreaEnvironmentVariables},
			routes: map[string]githubtest.Response{
				environmentsPath: list(
					githubtest.EnvironmentBody{ID: 1, Name: "production", DeploymentBranchPolicy: selected},
					githubtest.EnvironmentBody{ID: 2, Name: "other"},
					githubtest.EnvironmentBody{ID: 3, Name: "staging"},
				),
				policiesPath("production"):  noPatterns,
				variablesPath("production"): noVariables,
				variablesPath("other"):      noVariables,
				variablesPath("staging"):    noVariables,
			},
			wantRequests: []string{
				repositoryPath + "?", environmentsPath + firstPage, policiesPath("production") + firstPage,
				variablesPath("production") + variablesFirstPage, variablesPath("staging") + variablesFirstPage,
			},
			wantUnread: []string{"other"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.routes[repositoryPath] = githubtest.OK(repositoryBody)
			routes := &escapedPathRoutes{t: t, routes: tc.routes}
			c := newTestClient(t, routes.ServeHTTP)
			var units []setting.Unit
			for _, name := range tc.names {
				units = append(units, setting.Unit{Key: setting.EnvironmentResource, Environment: mustEnvironmentName(t, name)})
			}

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), ScopeOf(units).WithAreas(tc.areas...))
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			if got := routes.Requests(); !reflect.DeepEqual(got, tc.wantRequests) {
				t.Errorf("requests = %q, want %q", got, tc.wantRequests)
			}
			for _, e := range observed.Environments.Existing {
				for _, unread := range tc.wantUnread {
					if e.Name == unread && (e.DeploymentPatterns != nil || e.Variables != nil) {
						t.Errorf("environment %q = %+v, want neither patterns nor variables read", e.Name, e)
					}
				}
			}
		})
	}
}

// TestObserve_Rulesets は、範囲にある Ruleset にだけ詳細を読み、ほかの Ruleset を値を読まないまま一覧に残すつなぎ目を確かめる。
//
//trace:checks FR-004
func TestObserve_Rulesets(t *testing.T) {
	detail := func(id int64, name string) githubtest.Response {
		b := githubtest.RulesetBody{ID: id, Name: name, Target: "branch", Enforcement: "active", Rules: []string{githubtest.DeletionRuleBody}}
		return githubtest.OK(b.JSON())
	}
	list := func(summaries ...githubtest.RulesetSummaryBody) githubtest.Response {
		return githubtest.OK(githubtest.RulesetsBody(summaries).JSON())
	}
	selected := &githubtest.DeploymentBranchPolicyBody{CustomBranchPolicies: true}
	noPatterns := githubtest.OK(githubtest.DeploymentBranchPoliciesBody{}.JSON())
	policiesPath := func(name string) string { return environmentsPath + "/" + name + "/deployment-branch-policies" }

	cases := []struct {
		name string
		// units は、範囲を作る管理の単位。
		units func(t *testing.T) []setting.Unit
		areas []setting.Area
		// routes は、送ってよい要求の応答。名指さない Ruleset の詳細も置き、送れば要求の並びの比較で検出する。
		routes       map[string]githubtest.Response
		wantRequests []string
		wantRulesets []Ruleset
	}{
		{
			name: "details are read only for the named ruleset of the same name, not for a name whose identity cannot be determined",
			units: func(t *testing.T) []setting.Unit {
				return []setting.Unit{{Key: setting.RulesetResource, Ruleset: mustRulesetName(t, "release")}, {Key: setting.RulesetResource, Ruleset: mustRulesetName(t, "protect")}}
			},
			areas: []setting.Area{setting.AreaRulesets},
			routes: map[string]githubtest.Response{
				rulesetsPath:        list(githubtest.RulesetSummaryBody{ID: 1, Name: "other"}, githubtest.RulesetSummaryBody{ID: 2, Name: "Protect"}, githubtest.RulesetSummaryBody{ID: 3, Name: "Releasé"}),
				rulesetsPath + "/1": detail(1, "other"),
				rulesetsPath + "/2": detail(2, "Protect"),
				rulesetsPath + "/3": detail(3, "Releasé"),
			},
			wantRequests: []string{repositoryPath + "?", rulesetsList, rulesetsPath + "/2?"},
			wantRulesets: []Ruleset{unreadRuleset(1, "other"), InterpretedRuleset(2, "Protect", interpretedRulesetValue()), unreadRuleset(3, "Releasé")},
		},
		{
			name:  "no named ruleset reads only the list",
			units: func(*testing.T) []setting.Unit { return nil },
			areas: []setting.Area{setting.AreaRulesets},
			routes: map[string]githubtest.Response{
				rulesetsPath:        list(githubtest.RulesetSummaryBody{ID: 1, Name: "protect"}),
				rulesetsPath + "/1": detail(1, "protect"),
			},
			wantRequests: []string{repositoryPath + "?", rulesetsList},
			wantRulesets: []Ruleset{unreadRuleset(1, "protect")},
		},
		{
			name: "environment names and ruleset names limit only their own kind",
			units: func(t *testing.T) []setting.Unit {
				return []setting.Unit{{Key: setting.EnvironmentResource, Environment: mustEnvironmentName(t, "production")}, {Key: setting.RulesetResource, Ruleset: mustRulesetName(t, "protect")}}
			},
			areas: []setting.Area{setting.AreaEnvironments, setting.AreaRulesets},
			routes: map[string]githubtest.Response{
				environmentsPath: githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 2, Environments: []githubtest.EnvironmentBody{
					{ID: 1, Name: "production", DeploymentBranchPolicy: selected},
					{ID: 2, Name: "protect", DeploymentBranchPolicy: selected},
				}}.JSON()),
				policiesPath("production"): noPatterns,
				policiesPath("protect"):    noPatterns,
				rulesetsPath:               list(githubtest.RulesetSummaryBody{ID: 1, Name: "production"}, githubtest.RulesetSummaryBody{ID: 2, Name: "protect"}),
				rulesetsPath + "/1":        detail(1, "production"),
				rulesetsPath + "/2":        detail(2, "protect"),
			},
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage, policiesPath("production") + firstPage, rulesetsList, rulesetsPath + "/2?"},
			wantRulesets: []Ruleset{unreadRuleset(1, "production"), InterpretedRuleset(2, "protect", interpretedRulesetValue())},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.routes[repositoryPath] = githubtest.OK(repositoryBody)
			routes := &escapedPathRoutes{t: t, routes: tc.routes}
			c := newTestClient(t, routes.ServeHTTP)

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), ScopeOf(tc.units(t)).WithAreas(tc.areas...))
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			if got := routes.Requests(); !reflect.DeepEqual(got, tc.wantRequests) {
				t.Errorf("requests = %q, want %q", got, tc.wantRequests)
			}
			if want := (&Rulesets{Existing: Observed(tc.wantRulesets)}); !reflect.DeepEqual(observed.Rulesets, want) {
				t.Errorf("Rulesets = %+v, want %+v", observed.Rulesets, want)
			}
		})
	}
}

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
		{name: "a repository setting adds its area and names no resource", unit: setting.Unit{Key: setting.AllowAutoMerge}, wantArea: setting.AreaGeneral},
		{name: "a repository variable adds its area and names no resource", unit: setting.Unit{Key: setting.RepositoryVariable, Variable: mustVariableName(t, "REGION")}, wantArea: setting.AreaRepositoryVariables},
		{name: "an environment adds the environments area and its name", unit: setting.Unit{Key: setting.EnvironmentResource, Environment: environment}, wantArea: setting.AreaEnvironments, wantEnvironment: true},
		{name: "a setting in an environment adds the environments area and the environment name", unit: setting.Unit{Key: setting.EnvironmentWaitTimer, Environment: environment}, wantArea: setting.AreaEnvironments, wantEnvironment: true},
		{
			name:     "an environment variable adds the environment variables area and the environment name",
			unit:     setting.Unit{Key: setting.EnvironmentVariable, Environment: environment, Variable: mustVariableName(t, "REGION")},
			wantArea: setting.AreaEnvironmentVariables, wantEnvironment: true,
		},
		{name: "a ruleset adds the rulesets area and its name as a ruleset only", unit: setting.Unit{Key: setting.RulesetResource, Ruleset: ruleset}, wantArea: setting.AreaRulesets, wantRuleset: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := ScopeOf([]setting.Unit{tc.unit})
			for _, area := range setting.Areas() {
				if got := s.includesArea(area); got != (area == tc.wantArea) {
					t.Errorf("includesArea(%v) = %v, want %v", area, got, area == tc.wantArea)
				}
			}
			if got := s.includesEnvironment("Production"); got != tc.wantEnvironment {
				t.Errorf("includesEnvironment() = %v, want %v", got, tc.wantEnvironment)
			}
			if got := s.includesRuleset("Production"); got != tc.wantRuleset {
				t.Errorf("includesRuleset() = %v, want %v", got, tc.wantRuleset)
			}
			if s.includesEnvironmentDeletionLoss("Production") {
				t.Error("includesEnvironmentDeletionLoss() = true, want false")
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
		if !s.includesArea(area) {
			t.Errorf("includesArea(%v) = false, want true", area)
		}
	}
	if !s.includesEnvironment("café") || !s.includesRuleset("Protéct") {
		t.Error("EntireScope() does not include every repository resource")
	}
	if s.includesEnvironmentDeletionLoss("legacy") {
		t.Error("includesEnvironmentDeletionLoss() = true, want false")
	}
}

// TestObservationScope_WithEnvironmentDeletionLosses は、削除で失われるものまで読む Environment を、
// リポジトリリソースごとの読み取りの範囲にも入れることを確かめる。削除で失われる値が個別パターンを含むため。
//
//trace:checks FR-004 INV-001
func TestObservationScope_WithEnvironmentDeletionLosses(t *testing.T) {
	s := ScopeOf(nil).WithEnvironmentDeletionLosses(mustEnvironmentName(t, "legacy"))
	if !s.includesEnvironmentDeletionLoss("Legacy") {
		t.Error("includesEnvironmentDeletionLoss() = false, want true")
	}
	if !s.includesEnvironment("Legacy") {
		t.Error("includesEnvironment() = false, want true")
	}
}

// TestObservationScope_WithoutResourceReadsOf は、名前をリポジトリリソースごとの読み取りの範囲から外し、設定の領域は残すことを確かめる。
// 削除した Environment の存在は一覧で確かめるため、Environments の領域を外すと一覧を読まなくなる。
//
//trace:checks FR-004
func TestObservationScope_WithoutResourceReadsOf(t *testing.T) {
	legacy := mustEnvironmentName(t, "legacy")
	staging := mustEnvironmentName(t, "staging")
	units := []setting.Unit{{Key: setting.EnvironmentResource, Environment: legacy}, {Key: setting.EnvironmentResource, Environment: staging}}
	s := ScopeOf(units).WithEnvironmentDeletionLosses(legacy).WithoutResourceReadsOf(mustEnvironmentName(t, "LEGACY"))
	if !s.includesArea(setting.AreaEnvironments) {
		t.Error("includesArea(AreaEnvironments) = false, want true")
	}
	if s.includesEnvironment("legacy") {
		t.Error(`includesEnvironment("legacy") = true, want false`)
	}
	if s.includesEnvironmentDeletionLoss("legacy") {
		t.Error(`includesEnvironmentDeletionLoss("legacy") = true, want false`)
	}
	if !s.includesEnvironment("staging") {
		t.Error(`includesEnvironment("staging") = false, want true`)
	}
}

// TestObservationScope_WithoutResourceReadsOfAllResources は、一覧のすべてを範囲にした範囲から名前を外そうとすると止まることを確かめる。
//
//trace:checks FR-004
func TestObservationScope_WithoutResourceReadsOfAllResources(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("WithoutResourceReadsOf() did not panic")
		}
	}()
	_ = EntireScope().WithoutResourceReadsOf(mustEnvironmentName(t, "legacy"))
}

// TestObservationScope_DoesNotShareSlices は、範囲を広げても元の範囲とそこから作ったほかの範囲を書き換えないことを確かめる。
//
//trace:checks FR-004
func TestObservationScope_DoesNotShareSlices(t *testing.T) {
	base := ScopeOf([]setting.Unit{{Key: setting.AllowAutoMerge}, {Key: setting.ActionsEnabled}, {Key: setting.RetentionDays}})
	withRulesets := base.WithAreas(setting.AreaRulesets)
	withDependabot := base.WithAreas(setting.AreaDependabot)
	if base.includesArea(setting.AreaRulesets) || base.includesArea(setting.AreaDependabot) {
		t.Error("WithAreas() changed the original scope")
	}
	if !withRulesets.includesArea(setting.AreaRulesets) || withRulesets.includesArea(setting.AreaDependabot) {
		t.Error("WithAreas() changed another scope made from the same scope")
	}
	if !withDependabot.includesArea(setting.AreaDependabot) {
		t.Error("includesArea(AreaDependabot) = false, want true")
	}

	legacy := mustEnvironmentName(t, "legacy")
	staging := mustEnvironmentName(t, "staging")
	named := ScopeOf([]setting.Unit{{Key: setting.EnvironmentResource, Environment: legacy}, {Key: setting.EnvironmentResource, Environment: staging}})
	_ = named.WithoutResourceReadsOf(legacy)
	if !named.includesEnvironment("legacy") {
		t.Error("WithoutResourceReadsOf() changed the original scope")
	}
}

//trace:checks FR-004
func TestObservationScope_IncludesEnvironment(t *testing.T) {
	named := func(names ...string) ObservationScope {
		environments := make([]setting.EnvironmentName, len(names))
		for i, name := range names {
			environments[i] = mustEnvironmentName(t, name)
		}
		return ObservationScope{environments: environments}
	}
	cases := []struct {
		name     string
		scope    ObservationScope
		observed string
		want     bool
	}{
		{name: "all resources include any name", scope: scopeOfAllResources(), observed: "café", want: true},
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
			scope:    ObservationScope{rulesets: []setting.RulesetName{mustRulesetName(t, "production")}},
			observed: "production",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.includesEnvironment(tc.observed); got != tc.want {
				t.Errorf("includesEnvironment(%q) = %v, want %v", tc.observed, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 INV-001
func TestObservationScope_IncludesEnvironmentDeletion(t *testing.T) {
	readForDeletionLoss := func(names ...string) ObservationScope {
		environments := make([]setting.EnvironmentName, len(names))
		for i, name := range names {
			environments[i] = mustEnvironmentName(t, name)
		}
		return ScopeOf(nil).WithEnvironmentDeletionLosses(environments...)
	}
	cases := []struct {
		name     string
		scope    ObservationScope
		observed string
		want     bool
	}{
		{name: "a name that differs only in ASCII case is included", scope: readForDeletionLoss("qa", "legacy"), observed: "Legacy", want: true},
		{name: "a different name is not included", scope: readForDeletionLoss("legacy"), observed: "staging"},
		{name: "a name whose identity cannot be determined is not included", scope: readForDeletionLoss("cafe"), observed: "café"},
		// show は一覧のすべての Environment を読むが、Secret の要求は送らない
		{name: "all resources include no name", scope: scopeOfAllResources(), observed: "legacy"},
		{
			name:     "an environment named only for reading its settings is not included",
			scope:    ObservationScope{environments: []setting.EnvironmentName{mustEnvironmentName(t, "legacy")}},
			observed: "legacy",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.includesEnvironmentDeletionLoss(tc.observed); got != tc.want {
				t.Errorf("includesEnvironmentDeletionLoss(%q) = %v, want %v", tc.observed, got, tc.want)
			}
		})
	}
}

// TestObserve_EnvironmentDeletionLosses は、削除で失われるものまで読む範囲の Environment にだけ、
// 個別パターンのあとに変数と Secret を読み、変数を二度読まないつなぎ目を確かめる。
//
//trace:checks FR-004 INV-001
func TestObserve_EnvironmentDeletionLosses(t *testing.T) {
	selected := &githubtest.DeploymentBranchPolicyBody{CustomBranchPolicies: true}
	noPatterns := githubtest.OK(githubtest.DeploymentBranchPoliciesBody{}.JSON())
	noVariables := githubtest.OK(githubtest.VariablesBody{}.JSON())
	noSecrets := githubtest.OK(environmentSecretsBody(0))
	policiesPath := func(name string) string { return environmentsPath + "/" + name + "/deployment-branch-policies" }
	variablesPath := func(name string) string { return environmentsPath + "/" + name + "/variables" }
	secretsPath := func(name string) string { return environmentsPath + "/" + name + "/secrets" }
	list := func(environments ...githubtest.EnvironmentBody) githubtest.Response {
		return githubtest.OK(githubtest.EnvironmentsBody{TotalCount: len(environments), Environments: environments}.JSON())
	}
	twoEnvironments := list(githubtest.EnvironmentBody{ID: 1, Name: "Legacy", DeploymentBranchPolicy: selected}, githubtest.EnvironmentBody{ID: 2, Name: "staging"})

	cases := []struct {
		name string
		// environments は Environment そのものの管理の単位で名指す名前で、readForDeletionLoss は削除で失われるものまで読む名前。
		environments        []string
		readForDeletionLoss []string
		areas               []setting.Area
		// routes は、送ってよい要求の応答。範囲の外の Environment の応答も置き、送れば要求の並びの比較で検出する。
		routes       map[string]githubtest.Response
		wantRequests []string
		// wantRead は、変数と Secret の両方を読んだはずの Environment の名前。ほかの Environment は Secret を読んでいないはずである。
		wantRead []string
	}{
		{
			// legacy を管理の単位で名指さず、削除で失われるものまで読む範囲から個別パターンも読むことを確かめる
			name:                "variables and secrets of the environment read for deletion follow its deployment patterns",
			environments:        []string{"staging"},
			readForDeletionLoss: []string{"legacy"},
			areas:               []setting.Area{setting.AreaEnvironments},
			routes: map[string]githubtest.Response{
				environmentsPath:         twoEnvironments,
				policiesPath("Legacy"):   noPatterns,
				variablesPath("Legacy"):  noVariables,
				secretsPath("Legacy"):    noSecrets,
				variablesPath("staging"): noVariables,
				secretsPath("staging"):   noSecrets,
			},
			wantRequests: []string{
				repositoryPath + "?", environmentsPath + firstPage, policiesPath("Legacy") + firstPage,
				variablesPath("Legacy") + variablesFirstPage, secretsPath("Legacy") + firstPage,
			},
			wantRead: []string{"Legacy"},
		},
		{
			name:                "an environment read for deletion that is not in the list gets no request",
			readForDeletionLoss: []string{"legacy"},
			areas:               []setting.Area{setting.AreaEnvironments},
			routes: map[string]githubtest.Response{
				environmentsPath:         list(githubtest.EnvironmentBody{ID: 2, Name: "staging"}),
				variablesPath("staging"): noVariables,
				secretsPath("staging"):   noSecrets,
			},
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage},
		},
		{
			name:                "variables already read for the environment variables area are not read again",
			environments:        []string{"staging"},
			readForDeletionLoss: []string{"legacy"},
			areas:               []setting.Area{setting.AreaEnvironments, setting.AreaEnvironmentVariables},
			routes: map[string]githubtest.Response{
				environmentsPath:         twoEnvironments,
				policiesPath("Legacy"):   noPatterns,
				variablesPath("Legacy"):  noVariables,
				variablesPath("staging"): noVariables,
				secretsPath("Legacy"):    noSecrets,
				secretsPath("staging"):   noSecrets,
			},
			wantRequests: []string{
				repositoryPath + "?", environmentsPath + firstPage, policiesPath("Legacy") + firstPage,
				variablesPath("Legacy") + variablesFirstPage, variablesPath("staging") + variablesFirstPage,
				secretsPath("Legacy") + firstPage,
			},
			wantRead: []string{"Legacy"},
		},
		{
			name:                "no area of environments reads no secrets",
			readForDeletionLoss: []string{"legacy"},
			areas:               nil,
			routes:              map[string]githubtest.Response{},
			wantRequests:        []string{repositoryPath + "?"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.routes[repositoryPath] = githubtest.OK(repositoryBody)
			routes := &escapedPathRoutes{t: t, routes: tc.routes}
			c := newTestClient(t, routes.ServeHTTP)
			var units []setting.Unit
			for _, name := range tc.environments {
				units = append(units, setting.Unit{Key: setting.EnvironmentResource, Environment: mustEnvironmentName(t, name)})
			}
			var readForDeletionLoss []setting.EnvironmentName
			for _, name := range tc.readForDeletionLoss {
				readForDeletionLoss = append(readForDeletionLoss, mustEnvironmentName(t, name))
			}
			scope := ScopeOf(units).WithEnvironmentDeletionLosses(readForDeletionLoss...).WithAreas(tc.areas...)

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scope)
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			if got := routes.Requests(); !reflect.DeepEqual(got, tc.wantRequests) {
				t.Errorf("requests = %q, want %q", got, tc.wantRequests)
			}
			if observed.Environments == nil {
				return
			}
			for _, e := range observed.Environments.Existing {
				read := slices.Contains(tc.wantRead, e.Name)
				if read && (e.Variables == nil || !reflect.DeepEqual(e.Secrets, &EnvironmentSecrets{Existing: []EnvironmentSecret{}})) {
					t.Errorf("environment %q = %+v, want its variables and no secrets read", e.Name, e)
				}
				if !read && e.Secrets != nil {
					t.Errorf("environment %q secrets = %+v, want nil", e.Name, e.Secrets)
				}
			}
		})
	}
}

// TestObserve_EnvironmentDeletionFailure は、削除で失われるものの読み取りの失敗が観測の失敗になり、
// どの読み取りかを示すことを確かめる。
//
//trace:checks FR-003 FR-004
func TestObserve_EnvironmentDeletionFailure(t *testing.T) {
	environments := githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 1, Environments: []githubtest.EnvironmentBody{{ID: 1, Name: "legacy"}}}.JSON())
	cases := []struct {
		name     string
		routes   map[string]githubtest.Response
		wantErr  error
		contains string
	}{
		{
			name: "404 of the secrets is not found naming the environment",
			routes: map[string]githubtest.Response{
				environmentsPath + "/legacy/variables": githubtest.OK(githubtest.VariablesBody{}.JSON()),
				environmentsPath + "/legacy/secrets":   {Status: http.StatusNotFound},
			},
			wantErr:  ErrNotFound,
			contains: `fetch environments owner/repo: secrets of environment "legacy"`,
		},
		{
			name: "403 of the variables is forbidden naming the environment and reads no secrets",
			routes: map[string]githubtest.Response{
				environmentsPath + "/legacy/variables": {Status: http.StatusForbidden},
			},
			wantErr:  ErrForbidden,
			contains: `fetch environments owner/repo: variables of environment "legacy"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.routes[repositoryPath] = githubtest.OK(repositoryBody)
			tc.routes[environmentsPath] = environments
			routes := &escapedPathRoutes{t: t, routes: tc.routes}
			c := newTestClient(t, routes.ServeHTTP)
			scope := ScopeOf(nil).WithEnvironmentDeletionLosses(mustEnvironmentName(t, "legacy")).WithAreas(setting.AreaEnvironments)

			_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scope)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Observe() error = %v, want %v", err, tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.contains) {
				t.Errorf("Observe() error = %q, want it to contain %q", err, tc.contains)
			}
		})
	}
}

// TestObserve_AllResourcesReadNoEnvironmentSecrets は、状態確認（show）のように一覧のすべてのリポジトリリソースを読む範囲が、
// 全 Environment を読んでも Secret の要求を送らないことを確かめる。
//
//trace:checks FR-004
func TestObserve_AllResourcesReadNoEnvironmentSecrets(t *testing.T) {
	routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
		repositoryPath:                         githubtest.OK(repositoryBody),
		environmentsPath:                       githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 1, Environments: []githubtest.EnvironmentBody{{ID: 1, Name: "legacy"}}}.JSON()),
		environmentsPath + "/legacy/variables": githubtest.OK(githubtest.VariablesBody{}.JSON()),
		environmentsPath + "/legacy/secrets":   githubtest.OK(environmentSecretsBody(0)),
	}}
	c := newTestClient(t, routes.ServeHTTP)

	observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeOfAllResources(setting.AreaEnvironments, setting.AreaEnvironmentVariables))
	if err != nil {
		t.Fatalf("Observe() error = %v", err)
	}
	want := []string{repositoryPath + "?", environmentsPath + firstPage, environmentsPath + "/legacy/variables" + variablesFirstPage}
	if got := routes.Requests(); !reflect.DeepEqual(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
	if secrets := observed.Environments.Existing[0].Secrets; secrets != nil {
		t.Errorf("Secrets = %+v, want nil", secrets)
	}
}

//trace:checks FR-004 FR-005
func TestObservationScope_IncludesRuleset(t *testing.T) {
	named := func(names ...string) ObservationScope {
		rulesets := make([]setting.RulesetName, len(names))
		for i, name := range names {
			rulesets[i] = mustRulesetName(t, name)
		}
		return ObservationScope{rulesets: rulesets}
	}
	cases := []struct {
		name     string
		scope    ObservationScope
		observed string
		want     bool
	}{
		{name: "all resources include any name", scope: scopeOfAllResources(), observed: "Protéct", want: true},
		{name: "a name that differs only in ASCII case is included", scope: named("protect"), observed: "Protect", want: true},
		{name: "a different name is not included", scope: named("protect"), observed: "release"},
		{name: "a name whose identity cannot be determined is not included", scope: named("protect"), observed: "Protéct"},
		{name: "no named ruleset includes no name", scope: named(), observed: "protect"},
		{
			name:     "a named environment does not include a ruleset of the same name",
			scope:    ObservationScope{environments: []setting.EnvironmentName{mustEnvironmentName(t, "protect")}},
			observed: "protect",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.scope.includesRuleset(tc.observed); got != tc.want {
				t.Errorf("includesRuleset(%q) = %v, want %v", tc.observed, got, tc.want)
			}
		})
	}
}
