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
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestActionsAccess_RecordSettings(t *testing.T) {
	cases := []struct {
		name     string
		observed actionsAccess
		want     observation.SettingObservation[setting.Value]
	}{
		{
			name:     "access_level returns the observed level",
			observed: actionsAccess{AccessLevel: observation.Observed(setting.AccessUser)},
			want:     observation.Observed(setting.AccessLevelValue(setting.AccessUser)),
		},
		{
			name:     "access_level keeps the unavailable reason",
			observed: actionsAccess{AccessLevel: observation.Unavailable[setting.AccessLevel](observation.RepositoryVisibility(repository.VisibilityPublic))},
			want:     observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPublic)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := recordedSettings(setting.AreaActionsAccess, tc.observed)[setting.ActionsAccessLevel]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("recordSettings() %s = %+v, want %+v", setting.ActionsAccessLevel, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodeActionsAccess(t *testing.T) {
	// 受け付ける値の規則は setting.ParseAccessLevel が持つため、ここでは読み取りの経路を1つの値で確かめる
	successes := []struct {
		name string
		body string
		want observation.SettingObservation[setting.AccessLevel]
	}{
		{name: "defined access_level is read", body: `{"access_level": "user"}`, want: observation.Observed(setting.AccessUser)},
		// GitHub が列挙に値を足しても、観測操作を失敗させず、この設定だけを観測不能にする
		{name: "unknown access_level is unavailable as an unknown value", body: `{"access_level": "enterprise"}`, want: observation.Unavailable[setting.AccessLevel](observation.UnverifiableUnknownValue)},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeActionsAccess([]byte(tc.body))
			if err != nil {
				t.Fatalf("decodeActionsAccess() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("decodeActionsAccess() = %+v, want %+v", got, tc.want)
			}
		})
	}

	failures := []struct {
		name        string
		body        string
		errContains string
	}{
		{name: "missing access_level is unexpected response", body: `{}`, errContains: "missing fields: access_level"},
		{name: "null access_level is unexpected response", body: `{"access_level": null}`, errContains: "unsupported value: access_level"},
		{name: "non-string access_level is unexpected response", body: `{"access_level": 1}`, errContains: "access_level"},
		{name: "non-JSON body is unexpected response", body: `<html>`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeActionsAccess([]byte(tc.body))
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeActionsAccess() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			if !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("decodeActionsAccess() error = %q, want it to contain %q", err, tc.errContains)
			}
		})
	}
}

// TestObserveActionsAccessFailure は、非公開と観測したあとのリポジトリ外のワークフローからのアクセスの取得の失敗が、
// 422 を含めて観測不能にならず、種類を保った観測操作の失敗になることを確かめる。種類の判定規則は TestClassifyFailure が確かめる。
//
//trace:checks FR-003 FR-004 QR-001 QR-002
func TestObserveActionsAccessFailure(t *testing.T) {
	const bodyMarker = "BODY-MARKER"
	var redirected atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirected.Add(1)
	}))
	t.Cleanup(redirectTarget.Close)
	location := redirectTarget.URL + "/repositories/1296269/actions/permissions/access"

	cases := []struct {
		name   string
		access http.HandlerFunc
		want   error
	}{
		{
			name: "422 after observing private is unprocessable",
			access: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, bodyMarker, http.StatusUnprocessableEntity)
			},
			want: observation.ErrUnprocessable,
		},
		{
			name: "301 is redirect and is not followed",
			access: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, location, http.StatusMovedPermanently)
			},
			want: observation.ErrRedirect,
		},
		{
			name: "200 without access_level is unexpected response",
			access: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{}`))
			},
			want: observation.ErrUnexpectedResponse,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == actionsAccessPath {
					tc.access(w, r)
					return
				}
				_, _ = w.Write([]byte(privateRepositoryBody))
			})
			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaActionsAccess))
			if !errors.Is(err, tc.want) {
				t.Fatalf("Observe() error = %v, want %v", err, tc.want)
			}
			if !reflect.DeepEqual(observed, observation.Result{}) {
				t.Errorf("Observe() = %+v, want the zero value without the observed General", observed)
			}
			msg := err.Error()
			if !strings.Contains(msg, "fetch actions access owner/repo") {
				t.Errorf("error = %q, want it to name the actions access fetch of owner/repo", msg)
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
}
