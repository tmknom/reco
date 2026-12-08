package github

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestPrivateForkPullRequestWorkflows_RecordSettings(t *testing.T) {
	conditions := setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}
	cases := []struct {
		name     string
		observed privateForkPullRequestWorkflows
		want     observation.SettingObservation[setting.Value]
	}{
		{
			name:     "conditions return the observed four items",
			observed: privateForkPullRequestWorkflows{Conditions: observation.Observed(conditions)},
			want:     observation.Observed(setting.PrivateForkPullRequestWorkflowConditionsValue(conditions)),
		},
		{
			name:     "conditions keep the unavailable reason",
			observed: privateForkPullRequestWorkflows{Conditions: observation.Unavailable[setting.PrivateForkPullRequestWorkflowConditions](observation.RepositoryVisibility(repository.VisibilityPublic))},
			want:     observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPublic)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := recordedSettings(setting.AreaPrivateForkPullRequestWorkflows, tc.observed)[setting.PrivateForkPullRequestWorkflows]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("recordSettings() %s = %+v, want %+v", setting.PrivateForkPullRequestWorkflows, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodePrivateForkPullRequestWorkflows(t *testing.T) {
	// 4項目のどの2つを取り違えても、どちらかのケースで値が入れ替わるよう、真の項目の組を2通りに選ぶ
	successes := []struct {
		name string
		body string
		want setting.PrivateForkPullRequestWorkflowConditions
	}{
		{
			name: "first and last conditions are read in place",
			body: `{"run_workflows_from_fork_pull_requests": true, "send_write_tokens_to_workflows": false, "send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": true}`,
			want: setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, RequireApprovalForForkPullRequestWorkflows: true},
		},
		{
			name: "first two conditions are read in place",
			body: `{"run_workflows_from_fork_pull_requests": true, "send_write_tokens_to_workflows": true, "send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": false}`,
			want: setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendWriteTokensToWorkflows: true},
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodePrivateForkPullRequestWorkflows([]byte(tc.body))
			if err != nil || got != tc.want {
				t.Errorf("decodePrivateForkPullRequestWorkflows() = (%+v, %v), want (%+v, nil)", got, err, tc.want)
			}
		})
	}

	failures := []struct {
		name        string
		body        string
		errContains string
	}{
		{
			name:        "missing run_workflows_from_fork_pull_requests is unexpected response",
			body:        `{"send_write_tokens_to_workflows": false, "send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": false}`,
			errContains: "missing fields: run_workflows_from_fork_pull_requests",
		},
		{
			name:        "missing send_write_tokens_to_workflows is unexpected response",
			body:        `{"run_workflows_from_fork_pull_requests": false, "send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": false}`,
			errContains: "missing fields: send_write_tokens_to_workflows",
		},
		{
			name:        "null send_secrets_and_variables is unexpected response",
			body:        `{"run_workflows_from_fork_pull_requests": false, "send_write_tokens_to_workflows": false, "send_secrets_and_variables": null, "require_approval_for_fork_pr_workflows": false}`,
			errContains: "unsupported value: send_secrets_and_variables",
		},
		{
			name:        "missing require_approval_for_fork_pr_workflows is unexpected response",
			body:        `{"run_workflows_from_fork_pull_requests": false, "send_write_tokens_to_workflows": false, "send_secrets_and_variables": false}`,
			errContains: "missing fields: require_approval_for_fork_pr_workflows",
		},
		{
			name: "every missing condition is named",
			body: `{}`,
			errContains: "missing fields: run_workflows_from_fork_pull_requests, send_write_tokens_to_workflows, " +
				"send_secrets_and_variables, require_approval_for_fork_pr_workflows",
		},
		{
			name: "non-boolean condition is unexpected response",
			body: `{"run_workflows_from_fork_pull_requests": "true", "send_write_tokens_to_workflows": false, "send_secrets_and_variables": false, "require_approval_for_fork_pr_workflows": false}`,
		},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodePrivateForkPullRequestWorkflows([]byte(tc.body))
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodePrivateForkPullRequestWorkflows() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			if !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("decodePrivateForkPullRequestWorkflows() error = %q, want it to contain %q", err, tc.errContains)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestObservePrivateForkPullRequestWorkflows(t *testing.T) {
	t.Run("private repository reads the conditions without reading the approval policy", func(t *testing.T) {
		body := githubtest.PrivateForkPullRequestWorkflowsBody{RunWorkflowsFromForkPullRequests: true, RequireApprovalForForkPullRequestWorkflows: true}.JSON()
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath:                      githubtest.OK(privateRepositoryBody),
			"GET " + privateForkPullRequestWorkflowsPath: githubtest.OK(body),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaPrivateForkPullRequestWorkflows))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		want := privateForkPullRequestWorkflows{Conditions: observation.Observed(setting.PrivateForkPullRequestWorkflowConditions{
			RunWorkflowsFromForkPullRequests: true, RequireApprovalForForkPullRequestWorkflows: true,
		})}
		if got, want := settingsOfArea(observed, setting.AreaPrivateForkPullRequestWorkflows), recordedSettings(setting.AreaPrivateForkPullRequestWorkflows, want); !reflect.DeepEqual(got, want) {
			t.Errorf("Observe() private fork pull request workflows = %+v, want %+v", got, want)
		}
		wantLines := []string{"GET " + repositoryPath, "GET " + privateForkPullRequestWorkflowsPath}
		if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("requests = %q, want %q", got, wantLines)
		}
	})

	t.Run("public repository is unavailable without the read request", func(t *testing.T) {
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath: githubtest.OK(repositoryBody),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaPrivateForkPullRequestWorkflows))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		want := privateForkPullRequestWorkflows{Conditions: observation.Unavailable[setting.PrivateForkPullRequestWorkflowConditions](observation.RepositoryVisibility(repository.VisibilityPublic))}
		if got, want := settingsOfArea(observed, setting.AreaPrivateForkPullRequestWorkflows), recordedSettings(setting.AreaPrivateForkPullRequestWorkflows, want); !reflect.DeepEqual(got, want) {
			t.Errorf("Observe() private fork pull request workflows = %+v, want %+v", got, want)
		}
		wantLines := []string{"GET " + repositoryPath}
		if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("requests = %q, want %q", got, wantLines)
		}
	})

	// 失敗の種類の判定規則は TestClassifyFailure が確かめるため、403 と 404 は承認ポリシーの取得で確かめ、ここでは公開範囲に関わる 422 などに絞る
	failures := []struct {
		name     string
		response githubtest.Response
		want     error
	}{
		{name: "422 after observing private is unprocessable", response: githubtest.Response{Status: http.StatusUnprocessableEntity}, want: observation.ErrUnprocessable},
		{name: "301 is redirect", response: githubtest.Response{Status: http.StatusMovedPermanently}, want: observation.ErrRedirect},
		{name: "missing condition is unexpected response", response: githubtest.OK(`{}`), want: observation.ErrUnexpectedResponse},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				"GET " + repositoryPath:                      githubtest.OK(privateRepositoryBody),
				"GET " + privateForkPullRequestWorkflowsPath: tc.response,
			}))
			c := New(testToken, WithBaseURL(s.URL()))

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaPrivateForkPullRequestWorkflows))
			const wantFetch = "fetch private fork pull request workflows owner/repo"
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), wantFetch) {
				t.Fatalf("Observe() error = %v, want %v from %s", err, tc.want, wantFetch)
			}
			if !reflect.DeepEqual(observed, observation.Result{}) {
				t.Errorf("Observe() = %+v, want the zero value", observed)
			}
		})
	}
}
