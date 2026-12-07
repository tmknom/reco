package github

import (
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestCheckRulesetDetail(t *testing.T) {
	summary := rulesetSummary{id: 7, name: "Protect"}
	value := setting.Ruleset{Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive}
	cases := []struct {
		name    string
		detail  observation.Ruleset
		wantErr bool
	}{
		{name: "the same id and name is the listed ruleset", detail: observation.InterpretedRuleset(7, "Protect", value)},
		{name: "an uninterpreted detail with the same id and name is the listed ruleset", detail: observation.UninterpretedRuleset(7, "Protect", []observation.UninterpretedPart{{Kind: observation.UninterpretedTarget, Name: "push"}})},
		{name: "another id is unexpected response", detail: observation.InterpretedRuleset(8, "Protect", value), wantErr: true},
		{name: "another name is unexpected response", detail: observation.InterpretedRuleset(7, "Release", value), wantErr: true},
		{name: "a name that differs only in case is unexpected response", detail: observation.InterpretedRuleset(7, "protect", value), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkRulesetDetail(summary, tc.detail)
			if tc.wantErr {
				if !errors.Is(err, observation.ErrUnexpectedResponse) {
					t.Errorf("checkRulesetDetail() error = %v, want %v", err, observation.ErrUnexpectedResponse)
				}
				return
			}
			if err != nil {
				t.Errorf("checkRulesetDetail() error = %v, want nil", err)
			}
		})
	}
}

const (
	rulesetsPath = "/repos/owner/repo/rulesets"
	rulesetsList = rulesetsPath + "?includes_parents=false&per_page=100"
)

// TestObserveRulesets は、入口から Rulesets の要求を送る条件と順序、結果とエラーの受け渡しを確かめる。
//
//trace:checks FR-004 QR-002
func TestObserveRulesets(t *testing.T) {
	deletionOnly := githubtest.RulesetBody{Target: "branch", Enforcement: "active", Rules: []string{githubtest.DeletionRuleBody}}
	detail := func(id int64, name string) githubtest.Response {
		b := deletionOnly
		b.ID, b.Name = id, name
		return githubtest.OK(b.JSON())
	}
	list := func(summaries ...githubtest.RulesetSummaryBody) githubtest.Response {
		return githubtest.OK(githubtest.RulesetsBody(summaries).JSON())
	}

	t.Run("an observation without the rulesets area sends no ruleset request and has no Rulesets", func(t *testing.T) {
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
			repositoryPath:                    githubtest.OK(repositoryBody),
			privateVulnerabilityReportingPath: githubtest.OK(githubtest.PrivateVulnerabilityReportingBody{}.JSON()),
		}}
		c := newTestClient(t, routes.ServeHTTP)

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaPrivateVulnerabilityReporting))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		if observed.Rulesets != nil {
			t.Errorf("Observe().Rulesets = %+v, want nil", observed.Rulesets)
		}
		want := []string{repositoryPath + "?", privateVulnerabilityReportingPath + "?"}
		if got := routes.Requests(); !slices.Equal(got, want) {
			t.Errorf("requests = %q, want %q", got, want)
		}
	})

	t.Run("a private repository sends no ruleset request and is unavailable as private", func(t *testing.T) {
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
			repositoryPath: githubtest.OK(privateRepositoryBody),
		}}
		c := newTestClient(t, routes.ServeHTTP)

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeNamingRulesets(t, nil, "protect"))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		want := &observation.Rulesets{Existing: observation.Unavailable[[]observation.Ruleset](observation.RepositoryVisibility(observation.VisibilityPrivate))}
		if !reflect.DeepEqual(observed.Rulesets, want) {
			t.Errorf("Observe().Rulesets = %+v, want %+v", observed.Rulesets, want)
		}
		if got, wantRequests := routes.Requests(), []string{repositoryPath + "?"}; !slices.Equal(got, wantRequests) {
			t.Errorf("requests = %q, want %q", got, wantRequests)
		}
	})

	t.Run("a public repository lists rulesets after private vulnerability reporting and reads the details in the list order", func(t *testing.T) {
		pushed := deletionOnly
		pushed.ID, pushed.Name, pushed.Target = 1, "a", "push"
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
			repositoryPath:                    githubtest.OK(repositoryBody),
			privateVulnerabilityReportingPath: githubtest.OK(githubtest.PrivateVulnerabilityReportingBody{}.JSON()),
			rulesetsPath:                      list(githubtest.RulesetSummaryBody{ID: 2, Name: "b"}, githubtest.RulesetSummaryBody{ID: 1, Name: "a"}),
			rulesetsPath + "/2":               detail(2, "b"),
			rulesetsPath + "/1":               githubtest.OK(pushed.JSON()),
		}}
		c := newTestClient(t, routes.ServeHTTP)

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeNamingRulesets(t, []setting.Area{setting.AreaPrivateVulnerabilityReporting}, "a", "b"))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		value := setting.Ruleset{
			Target:       setting.RulesetTargetBranch,
			Enforcement:  setting.RulesetEnforcementActive,
			Conditions:   setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{}, Exclude: []string{}}},
			BypassActors: []setting.BypassActor{},
			Rules:        []setting.RulesetRule{setting.DeletionRule()},
		}
		want := &observation.Rulesets{Existing: observation.Observed([]observation.Ruleset{
			observation.InterpretedRuleset(2, "b", value),
			observation.UninterpretedRuleset(1, "a", []observation.UninterpretedPart{{Kind: observation.UninterpretedTarget, Name: "push"}}),
		})}
		if !reflect.DeepEqual(observed.Rulesets, want) {
			t.Errorf("Observe().Rulesets = %+v, want %+v", observed.Rulesets, want)
		}
		wantRequests := []string{repositoryPath + "?", privateVulnerabilityReportingPath + "?", rulesetsList, rulesetsPath + "/2?", rulesetsPath + "/1?"}
		if got := routes.Requests(); !slices.Equal(got, wantRequests) {
			t.Errorf("requests = %q, want %q", got, wantRequests)
		}
	})

	t.Run("an empty list sends no detail request and is observed as no rulesets", func(t *testing.T) {
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
			repositoryPath: githubtest.OK(repositoryBody),
			rulesetsPath:   list(),
		}}
		c := newTestClient(t, routes.ServeHTTP)

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaRulesets))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		want := &observation.Rulesets{Existing: observation.Observed([]observation.Ruleset{})}
		if !reflect.DeepEqual(observed.Rulesets, want) {
			t.Errorf("Observe().Rulesets = %+v, want %+v", observed.Rulesets, want)
		}
		if got, wantRequests := routes.Requests(), []string{repositoryPath + "?", rulesetsList}; !slices.Equal(got, wantRequests) {
			t.Errorf("requests = %q, want %q", got, wantRequests)
		}
	})

	failures := []struct {
		name         string
		routes       map[string]githubtest.Response
		want         error
		wantRequests []string
	}{
		{
			name:         "names that differ only in ASCII case send no detail request",
			routes:       map[string]githubtest.Response{rulesetsPath: list(githubtest.RulesetSummaryBody{ID: 1, Name: "Protect"}, githubtest.RulesetSummaryBody{ID: 2, Name: "protect"})},
			want:         observation.ErrUnexpectedResponse,
			wantRequests: []string{rulesetsList},
		},
		{
			name:         "forbidden list on a public repository is forbidden",
			routes:       map[string]githubtest.Response{rulesetsPath: {Status: http.StatusForbidden}},
			want:         observation.ErrForbidden,
			wantRequests: []string{rulesetsList},
		},
		{
			name: "not found first detail is not found and the second detail is not sent",
			routes: map[string]githubtest.Response{
				rulesetsPath:        list(githubtest.RulesetSummaryBody{ID: 1, Name: "a"}, githubtest.RulesetSummaryBody{ID: 2, Name: "b"}),
				rulesetsPath + "/1": {Status: http.StatusNotFound},
			},
			want:         observation.ErrNotFound,
			wantRequests: []string{rulesetsList, rulesetsPath + "/1?"},
		},
		{
			name: "a detail with another id is unexpected response",
			routes: map[string]githubtest.Response{
				rulesetsPath:        list(githubtest.RulesetSummaryBody{ID: 1, Name: "a"}),
				rulesetsPath + "/1": detail(9, "a"),
			},
			want:         observation.ErrUnexpectedResponse,
			wantRequests: []string{rulesetsList, rulesetsPath + "/1?"},
		},
		{
			name: "a detail that breaks the contract is unexpected response",
			routes: map[string]githubtest.Response{
				rulesetsPath:        list(githubtest.RulesetSummaryBody{ID: 1, Name: "a"}),
				rulesetsPath + "/1": githubtest.OK(`{}`),
			},
			want:         observation.ErrUnexpectedResponse,
			wantRequests: []string{rulesetsList, rulesetsPath + "/1?"},
		},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			tc.routes[repositoryPath] = githubtest.OK(repositoryBody)
			routes := &escapedPathRoutes{t: t, routes: tc.routes}
			c := newTestClient(t, routes.ServeHTTP)

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeNamingRulesets(t, nil, "a", "b", "protect"))
			const wantFetch = "fetch rulesets owner/repo"
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), wantFetch) {
				t.Fatalf("Observe() error = %v, want %v from %s", err, tc.want, wantFetch)
			}
			if !reflect.DeepEqual(observed, observation.Result{}) {
				t.Errorf("Observe() = %+v, want the zero value", observed)
			}
			wantRequests := append([]string{repositoryPath + "?"}, tc.wantRequests...)
			if got := routes.Requests(); !slices.Equal(got, wantRequests) {
				t.Errorf("requests = %q, want %q", got, wantRequests)
			}
		})
	}

	t.Run("a failed detail names the ruleset", func(t *testing.T) {
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
			repositoryPath:      githubtest.OK(repositoryBody),
			rulesetsPath:        list(githubtest.RulesetSummaryBody{ID: 1, Name: "release/*"}),
			rulesetsPath + "/1": {Status: http.StatusNotFound},
		}}
		c := newTestClient(t, routes.ServeHTTP)

		_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeNamingRulesets(t, nil, "release/*"))
		if want := `ruleset "release/*"`; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Observe() error = %v, want it to contain %s", err, want)
		}
	})
}

// scopeNamingRulesets は、設定の領域を areas に限り、値の詳細の読み取りを名前 names の Ruleset にだけ送る範囲。
// 管理の単位から範囲を作る本体と同じく observation.ScopeOf で作るため、Ruleset が属する Rulesets の領域も範囲に入る。
func scopeNamingRulesets(t *testing.T, areas []setting.Area, names ...string) observation.Scope {
	t.Helper()
	units := make([]setting.Unit, len(names))
	for i, name := range names {
		units[i] = setting.RulesetUnit(mustRulesetName(t, name))
	}
	return observation.ScopeOf(units).WithAreas(areas...)
}
