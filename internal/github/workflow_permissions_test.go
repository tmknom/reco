package github

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestWorkflowPermissions_RecordSettings は、ワークフロー権限の2設定が、それぞれ自分の観測値を渡すことを確かめる。
// 観測値ごとに2設定の値の並びを変え、別の設定の値や定数を渡す誤りを検出する。
//
//trace:checks FR-004 QR-002
func TestWorkflowPermissions_RecordSettings(t *testing.T) {
	observations := []workflowPermissions{
		{DefaultWorkflowPermissions: observation.Observed(setting.PermissionWrite)},
		{DefaultWorkflowPermissions: observation.Observed(setting.PermissionRead)},
		// 観測不能の default_workflow_permissions は同じ理由で写す
		{DefaultWorkflowPermissions: observation.Unavailable[setting.PermissionLevel](observation.UnverifiableUnknownValue), CanApprovePullRequestReviews: true},
	}
	yes, no := observation.Observed(setting.BoolValue(true)), observation.Observed(setting.BoolValue(false))
	write, read := observation.Observed(setting.PermissionLevelValue(setting.PermissionWrite)), observation.Observed(setting.PermissionLevelValue(setting.PermissionRead))
	unknown := observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue)
	cases := []struct {
		key  setting.Key
		want []observation.SettingObservation[setting.Value]
	}{
		{key: setting.DefaultWorkflowPermissions, want: []observation.SettingObservation[setting.Value]{write, read, unknown}},
		{key: setting.CanApprovePullRequestReviews, want: []observation.SettingObservation[setting.Value]{no, no, yes}},
	}
	for _, tc := range cases {
		t.Run(string(tc.key)+" returns its observed value", func(t *testing.T) {
			for i, observed := range observations {
				if got := recordedSettings(setting.AreaWorkflowPermissions, observed)[tc.key]; !reflect.DeepEqual(got, tc.want[i]) {
					t.Errorf("observations[%d].recordSettings() %s = %v, want %v", i, tc.key, got, tc.want[i])
				}
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodeWorkflowPermissions(t *testing.T) {
	successes := []struct {
		name string
		body string
		want workflowPermissions
	}{
		{
			name: "read and true are read",
			body: `{"default_workflow_permissions": "read", "can_approve_pull_request_reviews": true}`,
			want: workflowPermissions{DefaultWorkflowPermissions: observation.Observed(setting.PermissionRead), CanApprovePullRequestReviews: true},
		},
		{
			name: "write and false are read",
			body: `{"default_workflow_permissions": "write", "can_approve_pull_request_reviews": false}`,
			want: workflowPermissions{DefaultWorkflowPermissions: observation.Observed(setting.PermissionWrite), CanApprovePullRequestReviews: false},
		},
		{
			// GitHub が列挙に値を足しても、その設定だけを観測不能にし、同じ応答のほかの設定は観測値を持つ
			name: "unknown default_workflow_permissions is unavailable as an unknown value while can_approve_pull_request_reviews is read",
			body: `{"default_workflow_permissions": "admin", "can_approve_pull_request_reviews": true}`,
			want: workflowPermissions{DefaultWorkflowPermissions: observation.Unavailable[setting.PermissionLevel](observation.UnverifiableUnknownValue), CanApprovePullRequestReviews: true},
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeWorkflowPermissions([]byte(tc.body))
			if err != nil {
				t.Fatalf("decodeWorkflowPermissions() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("decodeWorkflowPermissions() = %+v, want %+v", got, tc.want)
			}
		})
	}

	failures := []struct {
		name        string
		body        string
		errContains []string
	}{
		{
			name:        "missing default_workflow_permissions is unexpected response",
			body:        `{"can_approve_pull_request_reviews": true}`,
			errContains: []string{"missing fields: default_workflow_permissions"},
		},
		{
			name:        "missing can_approve_pull_request_reviews is unexpected response",
			body:        `{"default_workflow_permissions": "read"}`,
			errContains: []string{"can_approve_pull_request_reviews"},
		},
		{
			name:        "null default_workflow_permissions is unexpected response",
			body:        `{"default_workflow_permissions": null, "can_approve_pull_request_reviews": true}`,
			errContains: []string{"unsupported value: default_workflow_permissions"},
		},
		{
			name:        "empty object names both missing fields",
			body:        `{}`,
			errContains: []string{"default_workflow_permissions", "can_approve_pull_request_reviews"},
		},
		{
			name:        "non-string default_workflow_permissions is unexpected response",
			body:        `{"default_workflow_permissions": 1, "can_approve_pull_request_reviews": true}`,
			errContains: []string{"default_workflow_permissions"},
		},
		{name: "non-JSON body is unexpected response", body: `<html>`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeWorkflowPermissions([]byte(tc.body))
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeWorkflowPermissions() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			for _, s := range tc.errContains {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("decodeWorkflowPermissions() error = %q, want it to contain %q", err, s)
				}
			}
		})
	}
}

// TestObserveWorkflowPermissionsFailure が Workflow permissions の取得の失敗を複数の種類で置くのは、その失敗を固定の種類で包む誤りを検出するため。
// 種類の判定規則は TestClassifyFailure が確かめる。
//
//trace:checks FR-003 FR-004 QR-001 QR-002
func TestObserveWorkflowPermissionsFailure(t *testing.T) {
	const bodyMarker = "BODY-MARKER"
	var redirected atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirected.Add(1)
	}))
	t.Cleanup(redirectTarget.Close)
	location := redirectTarget.URL + "/repositories/1296269/actions/permissions/workflow"

	cases := []struct {
		name     string
		workflow http.HandlerFunc
		want     error
	}{
		{
			name:     "401 is unauthorized",
			workflow: func(w http.ResponseWriter, _ *http.Request) { http.Error(w, bodyMarker, http.StatusUnauthorized) },
			want:     observation.ErrUnauthorized,
		},
		{
			name:     "403 is forbidden",
			workflow: func(w http.ResponseWriter, _ *http.Request) { http.Error(w, bodyMarker, http.StatusForbidden) },
			want:     observation.ErrForbidden,
		},
		{
			name:     "404 is not found",
			workflow: func(w http.ResponseWriter, _ *http.Request) { http.Error(w, bodyMarker, http.StatusNotFound) },
			want:     observation.ErrNotFound,
		},
		{
			name: "429 is rate limited",
			workflow: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, bodyMarker, http.StatusTooManyRequests)
			},
			want: observation.ErrRateLimited,
		},
		{
			name: "301 is redirect and is not followed",
			workflow: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, location, http.StatusMovedPermanently)
			},
			want: observation.ErrRedirect,
		},
		{
			name: "200 without can_approve_pull_request_reviews is unexpected response",
			workflow: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"default_workflow_permissions": "read"}`))
			},
			want: observation.ErrUnexpectedResponse,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == workflowPermissionsPath {
					tc.workflow(w, r)
					return
				}
				_, _ = w.Write([]byte(repositoryBody))
			})
			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaWorkflowPermissions))
			if !errors.Is(err, tc.want) {
				t.Fatalf("Observe() error = %v, want %v", err, tc.want)
			}
			if !reflect.DeepEqual(observed, observation.Result{}) {
				t.Errorf("Observe() = %+v, want the zero value without the observed General", observed)
			}
			msg := err.Error()
			if !strings.Contains(msg, "fetch workflow permissions owner/repo") {
				t.Errorf("error = %q, want it to name the workflow permissions fetch of owner/repo", msg)
			}
			for _, secret := range []string{testToken, bodyMarker, location} {
				if strings.Contains(msg, secret) {
					t.Errorf("error = %q, must not contain %q", msg, secret)
				}
			}
		})
	}
	if n := redirected.Load(); n != 0 {
		t.Errorf("redirect target received %d requests, want 0", n)
	}

	t.Run("repository failure does not send the workflow permissions GET", func(t *testing.T) {
		var paths []string
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			paths = append(paths, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		})
		_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaWorkflowPermissions))
		if !errors.Is(err, observation.ErrNotFound) || !strings.Contains(err.Error(), "fetch repository owner/repo") {
			t.Errorf("Observe() error = %v, want %v from fetch repository owner/repo", err, observation.ErrNotFound)
		}
		if len(paths) != 1 || paths[0] != repositoryPath {
			t.Errorf("got request paths %v, want only %s", paths, repositoryPath)
		}
	})
}
