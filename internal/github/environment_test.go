package github

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

const environmentsPath = "/repos/owner/repo/environments"

const firstPage = "?per_page=100&page=1"

//trace:checks FR-004 QR-002
func TestObserveEnvironments(t *testing.T) {
	branch, tag := string(setting.DeploymentPatternBranch), string(setting.DeploymentPatternTag)
	selected := &githubtest.DeploymentBranchPolicyBody{CustomBranchPolicies: true}
	protected := &githubtest.DeploymentBranchPolicyBody{ProtectedBranches: true}
	wait := 15
	reviewers := &githubtest.RequiredReviewersBody{PreventSelfReview: true, Reviewers: []githubtest.ReviewerBody{{Type: "User", ID: 7}}}

	t.Run("an observation without the environments area sends no list request and has no Environments", func(t *testing.T) {
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
			repositoryPath:          githubtest.OK(repositoryBody),
			workflowPermissionsPath: githubtest.OK(workflowPermissionsBody),
		}}
		c := newTestClient(t, routes.ServeHTTP)

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaWorkflowPermissions))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		if observed.Environments != nil {
			t.Errorf("Observe().Environments = %+v, want nil", observed.Environments)
		}
		want := []string{repositoryPath + "?", workflowPermissionsPath + "?"}
		if got := routes.Requests(); !reflect.DeepEqual(got, want) {
			t.Errorf("requests = %q, want %q", got, want)
		}
	})

	t.Run("environments are read after the actions access", func(t *testing.T) {
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
			repositoryPath:          githubtest.OK(privateRepositoryBody),
			actionsPermissionsPath:  githubtest.OK(actionsPermissionsBody("all")),
			workflowPermissionsPath: githubtest.OK(workflowPermissionsBody),
			actionsAccessPath:       githubtest.OK(actionsAccessBody),
			environmentsPath:        githubtest.OK(githubtest.EnvironmentsBody{}.JSON()),
		}}
		c := newTestClient(t, routes.ServeHTTP)

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"),
			observation.ScopeOf(nil).WithAreas(setting.AreaEnvironments, setting.AreaActionsAccess, setting.AreaWorkflowPermissions, setting.AreaActionsPermissions))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		want := []string{
			repositoryPath + "?",
			actionsPermissionsPath + "?",
			workflowPermissionsPath + "?",
			actionsAccessPath + "?",
			environmentsPath + firstPage,
		}
		if got := routes.Requests(); !reflect.DeepEqual(got, want) {
			t.Errorf("requests = %q, want %q", got, want)
		}
		if !reflect.DeepEqual(observed.Environments, &observation.Environments{Existing: []observation.Environment{}}) {
			t.Errorf("Observe().Environments = %+v, want a non-nil empty list", observed.Environments)
		}
	})

	t.Run("deployment patterns are read only for selected environments in the list order", func(t *testing.T) {
		list := githubtest.EnvironmentsBody{TotalCount: 4, Environments: []githubtest.EnvironmentBody{
			{ID: 1, Name: "open"},
			{ID: 2, Name: "main-only", DeploymentBranchPolicy: selected, WaitTimer: &wait, RequiredReviewers: reviewers, CanAdminsBypass: true},
			{ID: 3, Name: "guarded", DeploymentBranchPolicy: protected},
			{ID: 4, Name: "Prod/Eu 100%", DeploymentBranchPolicy: selected},
		}}
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
			repositoryPath:   githubtest.OK(repositoryBody),
			environmentsPath: githubtest.OK(list.JSON()),
			environmentsPath + "/main-only/deployment-branch-policies": githubtest.OK(githubtest.DeploymentBranchPoliciesBody{TotalCount: 3, Patterns: []githubtest.DeploymentPatternBody{
				{ID: 10, Name: "main", Type: branch},
				{ID: 11, Name: "main", Type: tag},
				{ID: 12, Name: "v*", Type: tag},
			}}.JSON()),
			environmentsPath + "/Prod%2FEu%20100%25/deployment-branch-policies": githubtest.OK(githubtest.DeploymentBranchPoliciesBody{}.JSON()),
		}}
		c := newTestClient(t, routes.ServeHTTP)

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeNamingEnvironments(t, nil, "open", "main-only", "guarded", "Prod/Eu 100%"))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		wantRequests := []string{
			repositoryPath + "?",
			environmentsPath + firstPage,
			environmentsPath + "/main-only/deployment-branch-policies" + firstPage,
			environmentsPath + "/Prod%2FEu%20100%25/deployment-branch-policies" + firstPage,
		}
		if got := routes.Requests(); !reflect.DeepEqual(got, wantRequests) {
			t.Errorf("requests = %q, want %q", got, wantRequests)
		}

		mainBranch := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
		mainTag := setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: "main"}
		versionTag := setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: "v*"}
		mainOnlyPatterns := observation.Observed(observation.DeploymentPatterns{
			Existing: []setting.DeploymentPattern{mainBranch, mainTag, versionTag},
			IDs:      map[setting.DeploymentPattern]observation.DeploymentPatternID{mainBranch: 10, mainTag: 11, versionTag: 12},
		})
		noPatterns := observation.Observed(observation.DeploymentPatterns{Existing: []setting.DeploymentPattern{}, IDs: map[setting.DeploymentPattern]observation.DeploymentPatternID{}})
		want := &observation.Environments{Existing: []observation.Environment{
			{ID: 1, Name: "open", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotectedEnvironment()},
			{
				ID:                         2,
				Name:                       "main-only",
				DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicySelected),
				DeploymentPatterns:         &mainOnlyPatterns,
				Protection: observation.EnvironmentProtection{
					WaitTimer:         observation.Observed(15),
					ReviewerSet:       observation.Observed(setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{{Type: setting.ReviewerUser, ID: 7}}})),
					PreventSelfReview: observation.Observed(true),
					AdminBypass:       true,
				},
			},
			{ID: 3, Name: "guarded", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyProtectedBranches), Protection: unprotectedEnvironment()},
			{
				ID:                         4,
				Name:                       "Prod/Eu 100%",
				DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicySelected),
				DeploymentPatterns:         &noPatterns,
				Protection:                 unprotectedEnvironment(),
			},
		}}
		if !reflect.DeepEqual(observed.Environments, want) {
			t.Errorf("Observe().Environments = %+v, want %+v", observed.Environments, want)
		}
	})

	t.Run("an unknown pattern type of one environment does not stop reading the next environment's patterns", func(t *testing.T) {
		list := githubtest.EnvironmentsBody{TotalCount: 2, Environments: []githubtest.EnvironmentBody{
			{ID: 1, Name: "a", DeploymentBranchPolicy: selected},
			{ID: 2, Name: "b", DeploymentBranchPolicy: selected},
		}}
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
			repositoryPath:   githubtest.OK(repositoryBody),
			environmentsPath: githubtest.OK(list.JSON()),
			environmentsPath + "/a/deployment-branch-policies": githubtest.OK(githubtest.DeploymentBranchPoliciesBody{TotalCount: 1, Patterns: []githubtest.DeploymentPatternBody{
				{ID: 10, Name: "abc", Type: "commit"},
			}}.JSON()),
			environmentsPath + "/b/deployment-branch-policies": githubtest.OK(githubtest.DeploymentBranchPoliciesBody{TotalCount: 1, Patterns: []githubtest.DeploymentPatternBody{
				{ID: 20, Name: "main", Type: branch},
			}}.JSON()),
		}}
		c := newTestClient(t, routes.ServeHTTP)

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeNamingEnvironments(t, nil, "a", "b"))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		wantRequests := []string{
			repositoryPath + "?",
			environmentsPath + firstPage,
			environmentsPath + "/a/deployment-branch-policies" + firstPage,
			environmentsPath + "/b/deployment-branch-policies" + firstPage,
		}
		if got := routes.Requests(); !reflect.DeepEqual(got, wantRequests) {
			t.Errorf("requests = %q, want %q", got, wantRequests)
		}
		mainBranch := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
		unknownPatterns := observation.Unavailable[observation.DeploymentPatterns](observation.UnverifiableUnknownValue)
		readPatterns := observation.Observed(observation.DeploymentPatterns{Existing: []setting.DeploymentPattern{mainBranch}, IDs: map[setting.DeploymentPattern]observation.DeploymentPatternID{mainBranch: 20}})
		want := &observation.Environments{Existing: []observation.Environment{
			{ID: 1, Name: "a", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicySelected), DeploymentPatterns: &unknownPatterns, Protection: unprotectedEnvironment()},
			{ID: 2, Name: "b", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicySelected), DeploymentPatterns: &readPatterns, Protection: unprotectedEnvironment()},
		}}
		if !reflect.DeepEqual(observed.Environments, want) {
			t.Errorf("Observe().Environments = %+v, want %+v", observed.Environments, want)
		}
	})

	t.Run("an environment whose deployment_branch_policy is not returned sends no deployment patterns request", func(t *testing.T) {
		// 方式が分からないと個別パターンの要求を送るかを決められないため、送らない。要求を送ればルートの未登録で失敗する
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
			repositoryPath: githubtest.OK(repositoryBody),
			environmentsPath: githubtest.OK(
				`{"total_count": 1, "environments": [{"id": 1, "name": "unknown-mode", "can_admins_bypass": false, "protection_rules": []}]}`),
		}}
		c := newTestClient(t, routes.ServeHTTP)

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeNamingEnvironments(t, nil, "unknown-mode"))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		wantRequests := []string{repositoryPath + "?", environmentsPath + firstPage}
		if got := routes.Requests(); !reflect.DeepEqual(got, wantRequests) {
			t.Errorf("requests = %q, want %q", got, wantRequests)
		}
		want := &observation.Environments{Existing: []observation.Environment{
			{ID: 1, Name: "unknown-mode", DeploymentBranchPolicyMode: observation.Unavailable[setting.DeploymentBranchPolicyMode](observation.UnverifiableNotReturned), Protection: unprotectedEnvironment()},
		}}
		if !reflect.DeepEqual(observed.Environments, want) {
			t.Errorf("Observe().Environments = %+v, want %+v", observed.Environments, want)
		}
	})
}

// TestObserveEnvironmentsFailure は、Environments の読み取りの失敗が、種類を保ったまま
// 取得できた値を含まない観測操作の失敗になることを確かめる。種類の判定規則は TestClassifyFailure が確かめる。
//
//trace:checks FR-003 FR-004 QR-001 QR-002
func TestObserveEnvironmentsFailure(t *testing.T) {
	const bodyMarker = "BODY-MARKER"
	selected := &githubtest.DeploymentBranchPolicyBody{CustomBranchPolicies: true}
	policiesPath := func(name string) string { return environmentsPath + "/" + name + "/deployment-branch-policies" }
	list := func(names ...string) githubtest.Response {
		body := githubtest.EnvironmentsBody{TotalCount: len(names)}
		for i, name := range names {
			body.Environments = append(body.Environments, githubtest.EnvironmentBody{ID: int64(i + 1), Name: name, DeploymentBranchPolicy: selected})
		}
		return githubtest.OK(body.JSON())
	}
	onePattern := githubtest.OK(githubtest.DeploymentBranchPoliciesBody{TotalCount: 1, Patterns: []githubtest.DeploymentPatternBody{{ID: 1, Name: "main", Type: "branch"}}}.JSON())

	// environments は、個別パターンを読む範囲に名指す Environment である
	cases := []struct {
		name         string
		routes       map[string]githubtest.Response
		environments []string
		want         error
		wantContains string
		wantRequests []string
	}{
		{
			name:         "403 on the environments list is forbidden",
			routes:       map[string]githubtest.Response{environmentsPath: {Status: http.StatusForbidden, Body: bodyMarker}},
			want:         observation.ErrForbidden,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage},
		},
		{
			name:         "404 on the deployment branch policies of a selected environment is not found",
			routes:       map[string]githubtest.Response{environmentsPath: list("a"), policiesPath("a"): {Status: http.StatusNotFound, Body: bodyMarker}},
			environments: []string{"a"},
			want:         observation.ErrNotFound,
			wantContains: `deployment branch policies of environment "a"`,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage, policiesPath("a") + firstPage},
		},
		{
			name:         "failure on a later environment's policies discards the earlier ones",
			routes:       map[string]githubtest.Response{environmentsPath: list("a", "b"), policiesPath("a"): onePattern, policiesPath("b"): {Status: http.StatusForbidden, Body: bodyMarker}},
			environments: []string{"a", "b"},
			want:         observation.ErrForbidden,
			wantContains: `deployment branch policies of environment "b"`,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage, policiesPath("a") + firstPage, policiesPath("b") + firstPage},
		},
		{
			name: "invalid element in the list stops before any policies request",
			routes: map[string]githubtest.Response{environmentsPath: githubtest.OK(
				`{"total_count": 2, "environments": [{"id": 1, "name": "a", "can_admins_bypass": false, "protection_rules": [], "deployment_branch_policy": {"protected_branches": false, "custom_branch_policies": true}}, {"id": 2}]}`)},
			environments: []string{"a"},
			want:         observation.ErrUnexpectedResponse,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage},
		},
		{
			// 個別パターンの規則は TestDecodeDeploymentPatterns が確かめるため、ここでは失敗に Environment の名前を添えることだけを確かめる
			name:         "invalid pattern is unexpected response",
			routes:       map[string]githubtest.Response{environmentsPath: list("a"), policiesPath("a"): githubtest.OK(`{"total_count": 1, "branch_policies": [{"id": null, "name": "x", "type": "branch"}]}`)},
			environments: []string{"a"},
			want:         observation.ErrUnexpectedResponse,
			wantContains: `deployment branch policies of environment "a"`,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage, policiesPath("a") + firstPage},
		},
		{
			name:         "two environments whose names differ only in letter case are unexpected response before any policies request",
			routes:       map[string]githubtest.Response{environmentsPath: list("Prod", "prod"), policiesPath("Prod"): onePattern, policiesPath("prod"): onePattern},
			environments: []string{"prod"},
			want:         observation.ErrUnexpectedResponse,
			wantContains: `duplicate environment name "prod"`,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.routes[repositoryPath] = githubtest.OK(repositoryBody)
			routes := &escapedPathRoutes{t: t, routes: tc.routes}
			c := newTestClient(t, routes.ServeHTTP)

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeNamingEnvironments(t, []setting.Area{setting.AreaEnvironments}, tc.environments...))
			if !errors.Is(err, tc.want) {
				t.Fatalf("Observe() error = %v, want %v", err, tc.want)
			}
			if !reflect.DeepEqual(observed, observation.Result{}) {
				t.Errorf("Observe() = %+v, want the zero value", observed)
			}
			msg := err.Error()
			for _, s := range []string{"fetch environments owner/repo", tc.wantContains} {
				if !strings.Contains(msg, s) {
					t.Errorf("error = %q, want it to contain %q", msg, s)
				}
			}
			for _, secret := range []string{testToken, bodyMarker} {
				if strings.Contains(msg, secret) {
					t.Errorf("error = %q, must not contain %q", msg, secret)
				}
			}
			if got := routes.Requests(); !reflect.DeepEqual(got, tc.wantRequests) {
				t.Errorf("requests = %q, want %q", got, tc.wantRequests)
			}
		})
	}

	// "." は宣言の名前にできず観測の範囲で名指せないため、一覧のすべてのリポジトリリソースを範囲にして Environment の一覧を読む
	t.Run("selected environment named dot sends no policies request", func(t *testing.T) {
		routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{environmentsPath: list("."), environmentsPath + "/./deployment-branch-policies": onePattern}}
		c := newTestClient(t, routes.ServeHTTP)

		_, err := c.observeEnvironments(t.Context(), mustReference(t, "owner/repo"), observation.EntireScope())
		if !errors.Is(err, observation.ErrUnexpectedResponse) {
			t.Fatalf("observeEnvironments() error = %v, want %v", err, observation.ErrUnexpectedResponse)
		}
		if want := `deployment branch policies of environment "."`; !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
		if got, want := routes.Requests(), []string{environmentsPath + firstPage}; !reflect.DeepEqual(got, want) {
			t.Errorf("requests = %q, want %q", got, want)
		}
	})
}

// TestObserveEnvironmentDeletionLosses_EntireScope は、状態確認（show）のように一覧のすべてのリポジトリリソースを読む範囲が、
// 全 Environment を読んでも、削除で失われるものの変数と Secret の要求を送らないことを確かめる。
// 状態確認の範囲はすべての設定の領域を読むため、観測の入口を通さずにこの段階を呼ぶ。
//
//trace:checks FR-004
func TestObserveEnvironmentDeletionLosses_EntireScope(t *testing.T) {
	routes := &escapedPathRoutes{t: t, routes: map[string]githubtest.Response{
		environmentsPath + "/legacy/variables": githubtest.OK(githubtest.VariablesBody{}.JSON()),
		environmentsPath + "/legacy/secrets":   githubtest.OK(environmentSecretsBody(0)),
	}}
	c := newTestClient(t, routes.ServeHTTP)
	environments := []observation.Environment{{ID: 1, Name: "legacy"}}

	if err := c.observeEnvironmentDeletionLosses(t.Context(), mustReference(t, "owner/repo"), environments, observation.EntireScope()); err != nil {
		t.Fatalf("observeEnvironmentDeletionLosses() error = %v", err)
	}
	if got := routes.Requests(); len(got) != 0 {
		t.Errorf("requests = %q, want none", got)
	}
	if secrets := environments[0].Secrets; secrets != nil {
		t.Errorf("Secrets = %+v, want nil", secrets)
	}
}
