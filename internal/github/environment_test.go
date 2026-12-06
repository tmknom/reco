package github

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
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

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), ScopeOf(nil).WithAreas(setting.AreaWorkflowPermissions))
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
			scopeOfAllResources(setting.AreaEnvironments, setting.AreaActionsAccess, setting.AreaWorkflowPermissions, setting.AreaActionsPermissions))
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
		if !reflect.DeepEqual(observed.Environments, &Environments{Existing: []Environment{}}) {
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

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeOfAllResources(setting.AreaEnvironments))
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
		mainOnlyPatterns := Observed(DeploymentPatterns{
			Existing: []setting.DeploymentPattern{mainBranch, mainTag, versionTag},
			IDs:      map[setting.DeploymentPattern]DeploymentPatternID{mainBranch: 10, mainTag: 11, versionTag: 12},
		})
		noPatterns := Observed(DeploymentPatterns{Existing: []setting.DeploymentPattern{}, IDs: map[setting.DeploymentPattern]DeploymentPatternID{}})
		want := &Environments{Existing: []Environment{
			{ID: 1, Name: "open", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyAll), Protection: unprotectedEnvironment()},
			{
				ID:                         2,
				Name:                       "main-only",
				DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected),
				DeploymentPatterns:         &mainOnlyPatterns,
				Protection: EnvironmentProtection{
					WaitTimer:         Observed(15),
					ReviewerSet:       Observed(setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{{Type: setting.ReviewerUser, ID: 7}}})),
					PreventSelfReview: Observed(true),
					AdminBypass:       true,
				},
			},
			{ID: 3, Name: "guarded", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyProtectedBranches), Protection: unprotectedEnvironment()},
			{
				ID:                         4,
				Name:                       "Prod/Eu 100%",
				DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected),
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

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeOfAllResources(setting.AreaEnvironments))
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
		unknownPatterns := Unavailable[DeploymentPatterns](UnavailableUnknownValue)
		readPatterns := Observed(DeploymentPatterns{Existing: []setting.DeploymentPattern{mainBranch}, IDs: map[setting.DeploymentPattern]DeploymentPatternID{mainBranch: 20}})
		want := &Environments{Existing: []Environment{
			{ID: 1, Name: "a", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected), DeploymentPatterns: &unknownPatterns, Protection: unprotectedEnvironment()},
			{ID: 2, Name: "b", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected), DeploymentPatterns: &readPatterns, Protection: unprotectedEnvironment()},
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

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeOfAllResources(setting.AreaEnvironments))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		wantRequests := []string{repositoryPath + "?", environmentsPath + firstPage}
		if got := routes.Requests(); !reflect.DeepEqual(got, wantRequests) {
			t.Errorf("requests = %q, want %q", got, wantRequests)
		}
		want := &Environments{Existing: []Environment{
			{ID: 1, Name: "unknown-mode", DeploymentBranchPolicyMode: Unavailable[setting.DeploymentBranchPolicyMode](UnavailableNotReturned), Protection: unprotectedEnvironment()},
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

	cases := []struct {
		name         string
		routes       map[string]githubtest.Response
		want         error
		wantContains string
		wantRequests []string
	}{
		{
			name:         "403 on the environments list is forbidden",
			routes:       map[string]githubtest.Response{environmentsPath: {Status: http.StatusForbidden, Body: bodyMarker}},
			want:         ErrForbidden,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage},
		},
		{
			name:         "404 on the deployment branch policies of a selected environment is not found",
			routes:       map[string]githubtest.Response{environmentsPath: list("a"), policiesPath("a"): {Status: http.StatusNotFound, Body: bodyMarker}},
			want:         ErrNotFound,
			wantContains: `deployment branch policies of environment "a"`,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage, policiesPath("a") + firstPage},
		},
		{
			name:         "failure on a later environment's policies discards the earlier ones",
			routes:       map[string]githubtest.Response{environmentsPath: list("a", "b"), policiesPath("a"): onePattern, policiesPath("b"): {Status: http.StatusForbidden, Body: bodyMarker}},
			want:         ErrForbidden,
			wantContains: `deployment branch policies of environment "b"`,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage, policiesPath("a") + firstPage, policiesPath("b") + firstPage},
		},
		{
			name: "invalid element in the list stops before any policies request",
			routes: map[string]githubtest.Response{environmentsPath: githubtest.OK(
				`{"total_count": 2, "environments": [{"id": 1, "name": "a", "can_admins_bypass": false, "protection_rules": [], "deployment_branch_policy": {"protected_branches": false, "custom_branch_policies": true}}, {"id": 2}]}`)},
			want:         ErrUnexpectedResponse,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage},
		},
		{
			// 個別パターンの規則は TestDecodeDeploymentPatterns が確かめるため、ここでは失敗に Environment の名前を添えることだけを確かめる
			name:         "invalid pattern is unexpected response",
			routes:       map[string]githubtest.Response{environmentsPath: list("a"), policiesPath("a"): githubtest.OK(`{"total_count": 1, "branch_policies": [{"id": null, "name": "x", "type": "branch"}]}`)},
			want:         ErrUnexpectedResponse,
			wantContains: `deployment branch policies of environment "a"`,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage, policiesPath("a") + firstPage},
		},
		{
			name:         "two environments whose names differ only in letter case are unexpected response before any policies request",
			routes:       map[string]githubtest.Response{environmentsPath: list("Prod", "prod"), policiesPath("Prod"): onePattern, policiesPath("prod"): onePattern},
			want:         ErrUnexpectedResponse,
			wantContains: `duplicate environment name "prod"`,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage},
		},
		{
			name:         "selected environment named dot sends no policies request",
			routes:       map[string]githubtest.Response{environmentsPath: list("."), environmentsPath + "/./deployment-branch-policies": onePattern},
			want:         ErrUnexpectedResponse,
			wantContains: `deployment branch policies of environment "."`,
			wantRequests: []string{repositoryPath + "?", environmentsPath + firstPage},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.routes[repositoryPath] = githubtest.OK(repositoryBody)
			routes := &escapedPathRoutes{t: t, routes: tc.routes}
			c := newTestClient(t, routes.ServeHTTP)

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scopeOfAllResources(setting.AreaEnvironments))
			if !errors.Is(err, tc.want) {
				t.Fatalf("Observe() error = %v, want %v", err, tc.want)
			}
			if !reflect.DeepEqual(observed, ObservationResult{}) {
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
}

// TestEnvironments_Lookup は、Environment の一覧から引いた観測結果を、状態ごとに公開の読み方で読めることを確かめる。
// 名前の突き合わせの規則は TestLookupResource が確かめる。
//
//trace:checks FR-004
func TestEnvironments_Lookup(t *testing.T) {
	declared := mustEnvironmentName(t, "Production")

	tests := []struct {
		name       string
		existing   []Environment
		wantID     EnvironmentID
		wantName   string
		wantAbsent bool
		wantReason UnavailableReason
	}{
		{
			name:     "same name with different case exists with observed spelling and ID",
			existing: []Environment{{ID: 1, Name: "other"}, {ID: 2, Name: "PRODUCTION"}},
			wantID:   2,
			wantName: "PRODUCTION",
		},
		{
			name:       "only comparable different names is absent",
			existing:   []Environment{{ID: 1, Name: "staging"}, {ID: 2, Name: "prod"}},
			wantAbsent: true,
		},
		{
			name:       "only undetermined name is unavailable",
			existing:   []Environment{{ID: 1, Name: "café"}},
			wantReason: UnavailableExistenceUnknown,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Environments{Existing: tt.existing}.Lookup(declared)
			switch {
			case tt.wantAbsent:
				if !got.Absent() {
					t.Errorf("Absent() = false, want true")
				}
				if _, ok := got.Existing(); ok {
					t.Errorf("Existing() ok = true, want false")
				}
			case tt.wantReason != 0:
				if got.Absent() {
					t.Errorf("Absent() = true, want false")
				}
				if _, ok := got.Existing(); ok {
					t.Errorf("Existing() ok = true, want false")
				}
				if reason := got.UnavailableReason(); reason != tt.wantReason {
					t.Errorf("UnavailableReason() = %v, want %v", reason, tt.wantReason)
				}
			default:
				env, ok := got.Existing()
				if !ok {
					t.Fatalf("Existing() ok = false, want true")
				}
				if env.ID != tt.wantID || env.Name != tt.wantName {
					t.Errorf("Existing() = (%d, %q), want (%d, %q)", env.ID, env.Name, tt.wantID, tt.wantName)
				}
				if got.Absent() {
					t.Errorf("Absent() = true, want false")
				}
			}
		})
	}
}

//trace:checks FR-004
func TestEnvironment_DeploymentBranchPolicy(t *testing.T) {
	mainBranch := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
	versionTag := setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: "v*"}

	readPatterns := Observed(DeploymentPatterns{Existing: []setting.DeploymentPattern{versionTag, mainBranch}})
	unknownPatterns := Unavailable[DeploymentPatterns](UnavailableUnknownValue)
	tests := []struct {
		name        string
		environment Environment
		want        SettingObservation[setting.DeploymentBranchPolicy]
	}{
		{
			name:        "mode other than selected has the mode only",
			environment: Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyProtectedBranches)},
			want:        Observed(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches)),
		},
		{
			name:        "selected with read patterns has the patterns in the read order",
			environment: Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected), DeploymentPatterns: &readPatterns},
			want:        Observed(setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{versionTag, mainBranch})),
		},
		{
			name:        "selected with unavailable patterns is unavailable with the same reason",
			environment: Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected), DeploymentPatterns: &unknownPatterns},
			want:        Unavailable[setting.DeploymentBranchPolicy](UnavailableUnknownValue),
		},
		{
			// 方式が返らなければ個別パターンは読まないため、nil でも止まらない
			name:        "not returned mode is not returned without reading patterns",
			environment: Environment{Name: "unknown-mode", DeploymentBranchPolicyMode: Unavailable[setting.DeploymentBranchPolicyMode](UnavailableNotReturned)},
			want:        Unavailable[setting.DeploymentBranchPolicy](UnavailableNotReturned),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.environment.DeploymentBranchPolicy(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("DeploymentBranchPolicy() = %+v, want %+v", got, tt.want)
			}
		})
	}

	t.Run("selected without read patterns panics instead of reading an empty set", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("DeploymentBranchPolicy() did not panic")
			}
		}()
		Environment{Name: "unread", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected)}.DeploymentBranchPolicy()
	})
}

//trace:checks FR-004
func TestEnvironment_Settings(t *testing.T) {
	reviewers := setting.ReviewerSetOf(nil)
	// 真偽値の二つの設定は違う値にし、キーと観測結果の組を取り違えたら一致しないようにする
	environment := Environment{
		Name:                       "production",
		DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyAll),
		Protection:                 EnvironmentProtection{ReviewerSet: Observed(reviewers), PreventSelfReview: Observed(true), WaitTimer: Observed(30), AdminBypass: false},
	}
	type read struct {
		environment string
		key         setting.Key
		observation SettingObservation[setting.Value]
	}
	want := []read{
		{environment: "production", key: setting.EnvironmentDeploymentBranchPolicy, observation: Observed(setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll)))},
		{environment: "production", key: setting.EnvironmentReviewerSet, observation: Observed(setting.ReviewerSetValue(reviewers))},
		{environment: "production", key: setting.EnvironmentPreventSelfReview, observation: Observed(setting.BoolValue(true))},
		{environment: "production", key: setting.EnvironmentWaitTimer, observation: Observed(setting.WaitTimerValue(30))},
		{environment: "production", key: setting.EnvironmentAdminBypass, observation: Observed(setting.BoolValue(false))},
	}
	// 使う側が読む読み取りメソッドを通して比べる
	var got []read
	for _, s := range environment.Settings() {
		got = append(got, read{environment: s.EnvironmentName(), key: s.Key(), observation: s.Observation()})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Settings() = %+v, want %+v", got, want)
	}
}

//trace:checks FR-004
func TestEnvironment_SettingObservation(t *testing.T) {
	reviewers := setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})
	// 真偽値の二つの設定は違う値にし、取り違えたら一致しないようにする
	observed := Environment{
		Name:                       "production",
		DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyProtectedBranches),
		Protection:                 EnvironmentProtection{ReviewerSet: Observed(reviewers), PreventSelfReview: Observed(true), WaitTimer: Observed(30), AdminBypass: false},
	}
	unknownPatterns := Unavailable[DeploymentPatterns](UnavailableUnknownValue)
	unavailable := Environment{
		Name:                       "staging",
		DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected),
		DeploymentPatterns:         &unknownPatterns,
		Protection: EnvironmentProtection{
			ReviewerSet:       Unavailable[setting.ReviewerSet](UnavailableNotReturned),
			PreventSelfReview: Unavailable[bool](UnavailableNotReturned),
			WaitTimer:         Unavailable[int](UnavailableNotReturned),
			AdminBypass:       true,
		},
	}
	cases := []struct {
		name        string
		environment Environment
		key         setting.Key
		want        SettingObservation[setting.Value]
	}{
		{
			name: "deployment_branch_policy is its deployment branch policy", environment: observed, key: setting.EnvironmentDeploymentBranchPolicy,
			want: Observed(setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyProtectedBranches))),
		},
		{
			name: "unavailable deployment patterns make deployment_branch_policy unavailable with the same reason", environment: unavailable, key: setting.EnvironmentDeploymentBranchPolicy,
			want: Unavailable[setting.Value](UnavailableUnknownValue),
		},
		{name: "reviewers is its reviewer set", environment: observed, key: setting.EnvironmentReviewerSet, want: Observed(setting.ReviewerSetValue(reviewers))},
		{
			name: "unavailable reviewers are unavailable with the same reason", environment: unavailable, key: setting.EnvironmentReviewerSet,
			want: Unavailable[setting.Value](UnavailableNotReturned),
		},
		{name: "prevent_self_review is its prevent_self_review", environment: observed, key: setting.EnvironmentPreventSelfReview, want: Observed(setting.BoolValue(true))},
		{
			name: "not returned prevent_self_review is unavailable with the same reason", environment: unavailable, key: setting.EnvironmentPreventSelfReview,
			want: Unavailable[setting.Value](UnavailableNotReturned),
		},
		{name: "wait_timer is its wait timer in minutes", environment: observed, key: setting.EnvironmentWaitTimer, want: Observed(setting.WaitTimerValue(30))},
		{
			name: "not returned wait_timer is unavailable with the same reason", environment: unavailable, key: setting.EnvironmentWaitTimer,
			want: Unavailable[setting.Value](UnavailableNotReturned),
		},
		{name: "can_admins_bypass is its admin bypass", environment: observed, key: setting.EnvironmentAdminBypass, want: Observed(setting.BoolValue(false))},
		{name: "can_admins_bypass of another environment is its own admin bypass", environment: unavailable, key: setting.EnvironmentAdminBypass, want: Observed(setting.BoolValue(true))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.environment.settingObservation(tc.key); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("settingObservation(%s) = %+v, want %+v", tc.key, got, tc.want)
			}
		})
	}

	for _, key := range []setting.Key{setting.HasWiki, setting.EnvironmentResource, setting.EnvironmentVariable, setting.Key("environments.unknown")} {
		t.Run(string(key)+" is not a setting in an environment and panics", func(t *testing.T) {
			assertPanics(t, func() { observed.settingObservation(key) })
		})
	}
}

//trace:checks FR-004
func TestEnvironment_DeploymentPatternID(t *testing.T) {
	mainBranch := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
	mainTag := setting.DeploymentPattern{Type: setting.DeploymentPatternTag, Name: "main"}
	readPatterns := Observed(DeploymentPatterns{Existing: []setting.DeploymentPattern{mainBranch}, IDs: map[setting.DeploymentPattern]DeploymentPatternID{mainBranch: 10}})
	read := Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected), DeploymentPatterns: &readPatterns}
	unknownPatterns := Unavailable[DeploymentPatterns](UnavailableUnknownValue)
	unknown := Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected), DeploymentPatterns: &unknownPatterns}

	tests := []struct {
		name        string
		environment Environment
		pattern     setting.DeploymentPattern
		wantID      DeploymentPatternID
		wantOK      bool
	}{
		{name: "read pattern has its ID", environment: read, pattern: mainBranch, wantID: 10, wantOK: true},
		{name: "pattern not in the read patterns has no ID", environment: read, pattern: mainTag},
		{name: "mode other than selected has no ID", environment: Environment{DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyAll)}, pattern: mainBranch},
		{name: "unavailable patterns have no ID", environment: unknown, pattern: mainBranch},
		// 方式が返らなければ個別パターンは読んでいないため、止まらずに ID を持たない
		{name: "not returned mode has no ID", environment: Environment{DeploymentBranchPolicyMode: Unavailable[setting.DeploymentBranchPolicyMode](UnavailableNotReturned)}, pattern: mainBranch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, ok := tt.environment.DeploymentPatternID(tt.pattern)
			if id != tt.wantID || ok != tt.wantOK {
				t.Errorf("DeploymentPatternID() = (%d, %v), want (%d, %v)", id, ok, tt.wantID, tt.wantOK)
			}
		})
	}

	t.Run("selected without read patterns panics instead of having no ID", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("DeploymentPatternID() did not panic")
			}
		}()
		Environment{Name: "unread", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected)}.DeploymentPatternID(mainBranch)
	})
}

// TestEnvironment_DeletedValue は、削除で失われる値の全体を、示せるときだけ値にし、示せないときは知らない種類の保護ルールがあればそれだけを返すことを確かめる。
//
//trace:checks FR-004 INV-001
func TestEnvironment_DeletedValue(t *testing.T) {
	mainBranch := setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "main"}
	octocat := setting.Reviewer{Type: setting.ReviewerUser, ID: 583231}
	reviewers := setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{octocat}, Logins: map[setting.Reviewer]string{octocat: "octocat"}})
	readPatterns := Observed(DeploymentPatterns{Existing: []setting.DeploymentPattern{mainBranch}})
	unknownPatterns := Unavailable[DeploymentPatterns](UnavailableUnknownValue)
	customRule := []UninterpretedPart{{Kind: UninterpretedProtectionRuleType, Name: "custom_rule"}}
	// protected は、5項目のどれもゼロ値でない、方式が selected の Environment。
	protected := Environment{
		ID: 1, Name: "legacy",
		DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected),
		DeploymentPatterns:         &readPatterns,
		Protection:                 EnvironmentProtection{WaitTimer: Observed(30), ReviewerSet: Observed(reviewers), PreventSelfReview: Observed(true), AdminBypass: true},
	}
	with := func(change func(*Environment)) Environment {
		e := protected
		change(&e)
		return e
	}

	// wantReason は示せないときの理由。示せるときはゼロ値で、理由を読むと止まることを確かめる。
	tests := []struct {
		name        string
		environment Environment
		wantValue   *setting.EnvironmentDeletedValue
		wantRules   []UninterpretedPart
		wantReason  UnavailableReason
	}{
		{
			name:        "an interpreted environment has all five items with the patterns and the reviewer logins without protection rules",
			environment: protected,
			wantValue: &setting.EnvironmentDeletedValue{
				DeploymentBranchPolicy: setting.SelectedDeploymentBranchPolicy([]setting.DeploymentPattern{mainBranch}),
				ReviewerSet:            reviewers,
				PreventSelfReview:      true,
				WaitTimer:              30,
				AdminBypass:            true,
			},
		},
		{
			name:        "an environment without protection rules has the default items",
			environment: Environment{ID: 2, Name: "open", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyAll), Protection: unprotectedEnvironment()},
			wantValue: &setting.EnvironmentDeletedValue{
				DeploymentBranchPolicy: setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll),
				ReviewerSet:            setting.ReviewerSetOfRule(nil),
			},
		},
		{
			name:        "a protection rule of an unknown type has no value and returns the protection rule",
			environment: with(func(e *Environment) { e.UninterpretedProtectionRules = customRule }),
			wantRules:   customRule,
			wantReason:  UnavailableUninterpretedParts,
		},
		{
			name: "an unknown reviewer set has neither a value nor protection rules instead of an empty set",
			environment: with(func(e *Environment) {
				e.Protection.ReviewerSet = Unavailable[setting.ReviewerSet](UnavailableUnknownValue)
			}),
			wantReason: UnavailableUnknownValue,
		},
		{
			name:        "unknown deployment patterns have neither a value nor protection rules instead of the mode only",
			environment: with(func(e *Environment) { e.DeploymentPatterns = &unknownPatterns }),
			wantReason:  UnavailableUnknownValue,
		},
		{
			name: "a not returned mode has the reason of the deployment branch policy",
			environment: with(func(e *Environment) {
				e.DeploymentBranchPolicyMode = Unavailable[setting.DeploymentBranchPolicyMode](UnavailableNotReturned)
				e.DeploymentPatterns = nil
			}),
			wantReason: UnavailableNotReturned,
		},
		{
			name: "a not returned reviewer set has its reason",
			environment: with(func(e *Environment) {
				e.Protection.ReviewerSet = Unavailable[setting.ReviewerSet](UnavailableNotReturned)
			}),
			wantReason: UnavailableNotReturned,
		},
		{
			// 自己承認の禁止を false で埋めると、失われる true を示さないため
			name:        "a not returned prevent_self_review has no value and its reason",
			environment: with(func(e *Environment) { e.Protection.PreventSelfReview = Unavailable[bool](UnavailableNotReturned) }),
			wantReason:  UnavailableNotReturned,
		},
		{
			name:        "a not returned wait timer has no value and its reason",
			environment: with(func(e *Environment) { e.Protection.WaitTimer = Unavailable[int](UnavailableNotReturned) }),
			wantReason:  UnavailableNotReturned,
		},
		{
			// 失われる値の並び（デプロイ元制限、担当者の集合、自己承認の禁止、待機時間）で最初の観測不能の理由にする
			name: "unknown deployment patterns come before a not returned reviewer set",
			environment: with(func(e *Environment) {
				e.DeploymentPatterns = &unknownPatterns
				e.Protection.ReviewerSet = Unavailable[setting.ReviewerSet](UnavailableNotReturned)
			}),
			wantReason: UnavailableUnknownValue,
		},
		{
			name: "an unknown reviewer set comes before a not returned prevent_self_review and wait timer",
			environment: with(func(e *Environment) {
				e.Protection.ReviewerSet = Unavailable[setting.ReviewerSet](UnavailableUnknownValue)
				e.Protection.PreventSelfReview = Unavailable[bool](UnavailableNotReturned)
				e.Protection.WaitTimer = Unavailable[int](UnavailableNotReturned)
			}),
			wantReason: UnavailableUnknownValue,
		},
		{
			name: "a protection rule of an unknown type is returned together with an unknown value",
			environment: with(func(e *Environment) {
				e.UninterpretedProtectionRules = customRule
				e.Protection.ReviewerSet = Unavailable[setting.ReviewerSet](UnavailableUnknownValue)
				e.DeploymentPatterns = &unknownPatterns
			}),
			wantRules:  customRule,
			wantReason: UnavailableUninterpretedParts,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.environment.DeletedValue()
			value, ok := got.Value()
			if ok != (tt.wantValue != nil) || (ok && !reflect.DeepEqual(value, *tt.wantValue)) {
				t.Errorf("DeletedValue().Value() = (%+v, %v), want %+v", value, ok, tt.wantValue)
			}
			if rules := got.UninterpretedProtectionRules(); !reflect.DeepEqual(rules, tt.wantRules) {
				t.Errorf("DeletedValue().UninterpretedProtectionRules() = %+v, want %+v", rules, tt.wantRules)
			}
			if tt.wantReason == 0 {
				return
			}
			if reason := got.UnavailableReason(); reason != tt.wantReason {
				t.Errorf("DeletedValue().UnavailableReason() = %v, want %v", reason, tt.wantReason)
			}
		})
	}

	t.Run("selected without read patterns panics instead of reading the mode only", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("DeletedValue() did not panic")
			}
		}()
		with(func(e *Environment) { e.DeploymentPatterns = nil }).DeletedValue()
	})
}
