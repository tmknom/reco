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

//trace:checks FR-004 QR-002
func TestDecodeCodeScanningDefaultSetup(t *testing.T) {
	notConfigured := CodeScanningDefaultSetup{
		State:       Observed(setting.CodeScanningDefaultSetupNotConfigured),
		Languages:   Unavailable[[]string](UnavailableDefaultSetupNotConfigured),
		QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UnavailableDefaultSetupNotConfigured),
		ThreatModel: Unavailable[setting.CodeScanningThreatModel](UnavailableDefaultSetupNotConfigured),
	}
	unknownState := CodeScanningDefaultSetup{
		State:       Unavailable[setting.CodeScanningDefaultSetupState](UnavailableUnknownValue),
		Languages:   Unavailable[[]string](UnavailableUnknownValue),
		QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UnavailableUnknownValue),
		ThreatModel: Unavailable[setting.CodeScanningThreatModel](UnavailableUnknownValue),
	}
	notReturnedState := CodeScanningDefaultSetup{
		State:       Unavailable[setting.CodeScanningDefaultSetupState](UnavailableNotReturned),
		Languages:   Unavailable[[]string](UnavailableNotReturned),
		QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UnavailableNotReturned),
		ThreatModel: Unavailable[setting.CodeScanningThreatModel](UnavailableNotReturned),
	}
	successes := []struct {
		name string
		body string
		want CodeScanningDefaultSetup
	}{
		{
			name: "configured setup has all four observed values with languages in the returned order",
			body: `{"state": "configured", "languages": ["go", "actions"], "query_suite": "extended", "threat_model": "remote_and_local"}`,
			want: CodeScanningDefaultSetup{
				State:       Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   Observed([]string{"go", "actions"}),
				QuerySuite:  Observed(setting.CodeScanningQuerySuiteExtended),
				ThreatModel: Observed(setting.CodeScanningThreatModelRemoteAndLocal),
			},
		},
		{
			name: "empty languages are an observed empty list",
			body: `{"state": "configured", "languages": [], "query_suite": "default", "threat_model": "remote"}`,
			want: CodeScanningDefaultSetup{
				State:       Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   Observed([]string{}),
				QuerySuite:  Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: Observed(setting.CodeScanningThreatModelRemote),
			},
		},
		{
			name: "duplicated languages are kept",
			body: `{"state": "configured", "languages": ["go", "go"], "query_suite": "default", "threat_model": "remote"}`,
			want: CodeScanningDefaultSetup{
				State:       Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   Observed([]string{"go", "go"}),
				QuerySuite:  Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: Observed(setting.CodeScanningThreatModelRemote),
			},
		},
		{
			name: "language reco does not list is observed as returned",
			body: `{"state": "configured", "languages": ["rust"], "query_suite": "default", "threat_model": "remote"}`,
			want: CodeScanningDefaultSetup{
				State:       Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   Observed([]string{"rust"}),
				QuerySuite:  Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: Observed(setting.CodeScanningThreatModelRemote),
			},
		},
		{
			name: "not configured setup leaves the three items unavailable without reading the returned values",
			body: `{"state": "not-configured", "languages": ["actions", "go"], "query_suite": "default", "threat_model": "remote"}`,
			want: notConfigured,
		},
		{
			name: "not configured setup does not require the three items",
			body: `{"state": "not-configured"}`,
			want: notConfigured,
		},
		{
			name: "unknown query suite makes only the query suite unavailable",
			body: `{"state": "configured", "languages": ["go"], "query_suite": "security-extended", "threat_model": "remote"}`,
			want: CodeScanningDefaultSetup{
				State:       Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   Observed([]string{"go"}),
				QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UnavailableUnknownValue),
				ThreatModel: Observed(setting.CodeScanningThreatModelRemote),
			},
		},
		{
			name: "unknown threat model makes only the threat model unavailable",
			body: `{"state": "configured", "languages": ["go"], "query_suite": "default", "threat_model": "local"}`,
			want: CodeScanningDefaultSetup{
				State:       Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   Observed([]string{"go"}),
				QuerySuite:  Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: Unavailable[setting.CodeScanningThreatModel](UnavailableUnknownValue),
			},
		},
		{
			name: "missing state makes all four not returned without reading the three items",
			body: `{"languages": ["go"], "query_suite": "default", "threat_model": "remote"}`,
			want: notReturnedState,
		},
		{
			name: "missing languages on a configured setup makes only languages not returned",
			body: `{"state": "configured", "query_suite": "default", "threat_model": "remote"}`,
			want: CodeScanningDefaultSetup{
				State:       Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   Unavailable[[]string](UnavailableNotReturned),
				QuerySuite:  Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: Observed(setting.CodeScanningThreatModelRemote),
			},
		},
		{
			name: "missing query suite on a configured setup makes only the query suite not returned",
			body: `{"state": "configured", "languages": ["go"], "threat_model": "remote"}`,
			want: CodeScanningDefaultSetup{
				State:       Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   Observed([]string{"go"}),
				QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UnavailableNotReturned),
				ThreatModel: Observed(setting.CodeScanningThreatModelRemote),
			},
		},
		{
			name: "missing threat model on a configured setup makes only the threat model not returned",
			body: `{"state": "configured", "languages": ["go"], "query_suite": "default"}`,
			want: CodeScanningDefaultSetup{
				State:       Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   Observed([]string{"go"}),
				QuerySuite:  Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: Unavailable[setting.CodeScanningThreatModel](UnavailableNotReturned),
			},
		},
		{
			name: "not configured setup tolerates null items",
			body: `{"state": "not-configured", "languages": null, "query_suite": null, "threat_model": null}`,
			want: notConfigured,
		},
		{
			name: "unknown state makes all four unavailable without requiring the three items",
			body: `{"state": "configuring"}`,
			want: unknownState,
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeCodeScanningDefaultSetup([]byte(tc.body))
			if err != nil {
				t.Fatalf("decodeCodeScanningDefaultSetup() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("decodeCodeScanningDefaultSetup() = %+v, want %+v", got, tc.want)
			}
		})
	}

	failures := []struct {
		name        string
		body        string
		errContains string
	}{
		{name: "null state is unexpected response", body: `{"state": null}`, errContains: "unsupported value: state"},
		{
			name:        "null languages on a configured setup is unexpected response",
			body:        `{"state": "configured", "languages": null, "query_suite": "default", "threat_model": "remote"}`,
			errContains: "unsupported value: languages",
		},
		{
			name:        "null query suite on a configured setup is unexpected response",
			body:        `{"state": "configured", "languages": [], "query_suite": null, "threat_model": "remote"}`,
			errContains: "unsupported value: query_suite",
		},
		{
			name:        "null threat model on a configured setup is unexpected response",
			body:        `{"state": "configured", "languages": [], "query_suite": "default", "threat_model": null}`,
			errContains: "unsupported value: threat_model",
		},
		{name: "non-string languages without state is unexpected response", body: `{"languages": 1}`},
		{name: "non-string threat model with an unknown state is unexpected response", body: `{"state": "configuring", "threat_model": 1}`},
		{name: "non-object body is unexpected response", body: `[]`},
		{
			name:        "null language is unexpected response",
			body:        `{"state": "configured", "languages": ["go", null], "query_suite": "default", "threat_model": "remote"}`,
			errContains: "unsupported value: languages",
		},
		{name: "non-string state is unexpected response", body: `{"state": 1}`},
		{name: "non-string query suite on a not configured setup is unexpected response", body: `{"state": "not-configured", "query_suite": 1}`},
		{
			name:        "two items of the wrong type report the first one on one line",
			body:        `{"state": "configured", "languages": "go", "query_suite": 1, "threat_model": "remote"}`,
			errContains: "languages",
		},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeCodeScanningDefaultSetup([]byte(tc.body))
			if !errors.Is(err, ErrUnexpectedResponse) {
				t.Fatalf("decodeCodeScanningDefaultSetup() error = %v, want %v", err, ErrUnexpectedResponse)
			}
			if !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("decodeCodeScanningDefaultSetup() error = %q, want it to contain %q", err, tc.errContains)
			}
			if strings.Contains(err.Error(), "\n") {
				t.Errorf("decodeCodeScanningDefaultSetup() error = %q, want one line", err)
			}
		})
	}
}

const codeScanningDefaultSetupPath = "/repos/owner/repo/code-scanning/default-setup"

//trace:checks FR-004 QR-002
func TestObserveCodeScanningDefaultSetup(t *testing.T) {
	t.Run("default setup is read after private vulnerability reporting and before rulesets without a body", func(t *testing.T) {
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath:                    githubtest.OK(repositoryBody),
			"GET " + privateVulnerabilityReportingPath: githubtest.OK(githubtest.PrivateVulnerabilityReportingBody{Enabled: true}.JSON()),
			"GET " + codeScanningDefaultSetupPath:      githubtest.OK(githubtest.CodeScanningDefaultSetupBody{State: "not-configured", Languages: []string{"go"}}.JSON()),
			"GET " + rulesetsPath:                      githubtest.OK(`[]`),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"),
			scopeOfAllResources(setting.AreaRulesets, setting.AreaCodeScanningDefaultSetup, setting.AreaPrivateVulnerabilityReporting))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		want := &CodeScanningDefaultSetup{
			State:       Observed(setting.CodeScanningDefaultSetupNotConfigured),
			Languages:   Unavailable[[]string](UnavailableDefaultSetupNotConfigured),
			QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UnavailableDefaultSetupNotConfigured),
			ThreatModel: Unavailable[setting.CodeScanningThreatModel](UnavailableDefaultSetupNotConfigured),
		}
		if !reflect.DeepEqual(observed.CodeScanningDefaultSetup, want) {
			t.Errorf("Observe().CodeScanningDefaultSetup = %+v, want %+v", observed.CodeScanningDefaultSetup, want)
		}
		wantLines := []string{"GET " + repositoryPath, "GET " + privateVulnerabilityReportingPath, "GET " + codeScanningDefaultSetupPath, "GET " + rulesetsPath}
		if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("requests = %q, want %q", got, wantLines)
		}
		for i, r := range s.Requests() {
			if r.Body != nil {
				t.Errorf("request %d has body %v, want no body", i, r.Body)
			}
		}
	})

	t.Run("private repository is unavailable without the read request", func(t *testing.T) {
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath: githubtest.OK(privateRepositoryBody),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), ScopeOf(nil).WithAreas(setting.AreaCodeScanningDefaultSetup))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		want := &CodeScanningDefaultSetup{
			State:       Unavailable[setting.CodeScanningDefaultSetupState](UnavailablePrivateRepository),
			Languages:   Unavailable[[]string](UnavailablePrivateRepository),
			QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UnavailablePrivateRepository),
			ThreatModel: Unavailable[setting.CodeScanningThreatModel](UnavailablePrivateRepository),
		}
		if !reflect.DeepEqual(observed.CodeScanningDefaultSetup, want) {
			t.Errorf("Observe().CodeScanningDefaultSetup = %+v, want %+v", observed.CodeScanningDefaultSetup, want)
		}
		wantLines := []string{"GET " + repositoryPath}
		if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("requests = %q, want %q", got, wantLines)
		}
	})

	t.Run("observation without the area does not read default setup", func(t *testing.T) {
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath:                    githubtest.OK(repositoryBody),
			"GET " + privateVulnerabilityReportingPath: githubtest.OK(githubtest.PrivateVulnerabilityReportingBody{Enabled: true}.JSON()),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), ScopeOf(nil).WithAreas(setting.AreaPrivateVulnerabilityReporting))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		if observed.CodeScanningDefaultSetup != nil {
			t.Errorf("Observe().CodeScanningDefaultSetup = %+v, want nil", observed.CodeScanningDefaultSetup)
		}
		wantLines := []string{"GET " + repositoryPath, "GET " + privateVulnerabilityReportingPath}
		if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("requests = %q, want %q", got, wantLines)
		}
	})

	failures := []struct {
		name     string
		response githubtest.Response
		want     error
	}{
		{name: "forbidden on a public repository is forbidden", response: githubtest.Response{Status: http.StatusForbidden}, want: ErrForbidden},
		{name: "not found on a public repository is not found", response: githubtest.Response{Status: http.StatusNotFound}, want: ErrNotFound},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				"GET " + repositoryPath:               githubtest.OK(repositoryBody),
				"GET " + codeScanningDefaultSetupPath: tc.response,
			}))
			c := New(testToken, WithBaseURL(s.URL()))

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), ScopeOf(nil).WithAreas(setting.AreaCodeScanningDefaultSetup))
			const wantFetch = "fetch code scanning default setup owner/repo"
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), wantFetch) {
				t.Fatalf("Observe() error = %v, want %v from %s", err, tc.want, wantFetch)
			}
			if !reflect.DeepEqual(observed, ObservationResult{}) {
				t.Errorf("Observe() = %+v, want the zero value", observed)
			}
		})
	}
}
