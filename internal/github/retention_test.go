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

//trace:checks FR-004 QR-002
func TestDecodeRetention(t *testing.T) {
	successes := []struct {
		name string
		body string
		want observation.Retention
	}{
		{name: "days and maximum_allowed_days are read in place", body: `{"days": 30, "maximum_allowed_days": 400}`, want: observation.Retention{Days: 30, MaximumAllowedDays: 400}},
		{name: "days over the maximum is read as observed", body: `{"days": 90, "maximum_allowed_days": 30}`, want: observation.Retention{Days: 90, MaximumAllowedDays: 30}},
		{name: "maximum_allowed_days of 1 is the smallest maximum read", body: `{"days": 1, "maximum_allowed_days": 1}`, want: observation.Retention{Days: 1, MaximumAllowedDays: 1}},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeRetention([]byte(tc.body))
			if err != nil || got != tc.want {
				t.Errorf("decodeRetention() = (%+v, %v), want (%+v, nil)", got, err, tc.want)
			}
		})
	}

	failures := []struct {
		name        string
		body        string
		errContains string
	}{
		{name: "missing days is unexpected response", body: `{"maximum_allowed_days": 400}`, errContains: "missing fields: days"},
		{name: "null maximum_allowed_days is unexpected response", body: `{"days": 90, "maximum_allowed_days": null}`, errContains: "unsupported value: maximum_allowed_days"},
		{name: "every missing field is named", body: `{}`, errContains: "missing fields: days, maximum_allowed_days"},
		{name: "fractional days is unexpected response", body: `{"days": 30.5, "maximum_allowed_days": 400}`},
		{name: "maximum_allowed_days of 0 is unexpected response", body: `{"days": 30, "maximum_allowed_days": 0}`, errContains: "maximum_allowed_days"},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeRetention([]byte(tc.body))
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeRetention() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			if !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("decodeRetention() error = %q, want it to contain %q", err, tc.errContains)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestObserveRetention(t *testing.T) {
	cases := []struct {
		name           string
		repositoryBody string
	}{
		{name: "public repository reads the retention", repositoryBody: repositoryBody},
		{name: "private repository reads the retention", repositoryBody: privateRepositoryBody},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				"GET " + repositoryPath: githubtest.OK(tc.repositoryBody),
				"GET " + retentionPath:  githubtest.OK(githubtest.RetentionBody{Days: 30, MaximumAllowedDays: 400}.JSON()),
			}))
			c := New(testToken, WithBaseURL(s.URL()))

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaRetention))
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			want := &observation.Retention{Days: 30, MaximumAllowedDays: 400}
			if !reflect.DeepEqual(observed.Retention, want) {
				t.Errorf("Observe().Retention = %+v, want %+v", observed.Retention, want)
			}
			wantLines := []string{"GET " + repositoryPath, "GET " + retentionPath}
			if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
				t.Errorf("requests = %q, want %q", got, wantLines)
			}
		})
	}

	failures := []struct {
		name     string
		response githubtest.Response
		want     error
	}{
		{name: "301 is redirect", response: githubtest.Response{Status: http.StatusMovedPermanently}, want: observation.ErrRedirect},
		{name: "missing days is unexpected response", response: githubtest.OK(`{"maximum_allowed_days": 400}`), want: observation.ErrUnexpectedResponse},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				"GET " + repositoryPath: githubtest.OK(repositoryBody),
				"GET " + retentionPath:  tc.response,
			}))
			c := New(testToken, WithBaseURL(s.URL()))

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaRetention))
			const wantFetch = "fetch retention owner/repo"
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), wantFetch) {
				t.Fatalf("Observe() error = %v, want %v from %s", err, tc.want, wantFetch)
			}
			if !reflect.DeepEqual(observed, observation.Result{}) {
				t.Errorf("Observe() = %+v, want the zero value", observed)
			}
		})
	}
}
