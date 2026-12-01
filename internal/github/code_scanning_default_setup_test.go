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
func TestCodeScanningDefaultSetupUnavailability(t *testing.T) {
	cases := []struct {
		name            string
		private         bool
		archived        bool
		wantReason      UnavailableReason
		wantUnavailable bool
	}{
		{name: "private repository is unavailable as private", private: true, wantReason: UnavailablePrivateRepository, wantUnavailable: true},
		{name: "public archived repository is unavailable as archived", archived: true, wantReason: UnavailableArchivedRepository, wantUnavailable: true},
		{name: "private archived repository is unavailable as private", private: true, archived: true, wantReason: UnavailablePrivateRepository, wantUnavailable: true},
		{name: "public repository that is not archived is available"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason, unavailable := codeScanningDefaultSetupUnavailability(tc.private, tc.archived)
			if reason != tc.wantReason || unavailable != tc.wantUnavailable {
				t.Errorf("codeScanningDefaultSetupUnavailability(%t, %t) = (%v, %t), want (%v, %t)", tc.private, tc.archived, reason, unavailable, tc.wantReason, tc.wantUnavailable)
			}
		})
	}
}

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
		{name: "missing state is unexpected response", body: `{"languages": [], "query_suite": "default", "threat_model": "remote"}`, errContains: "missing fields: state"},
		{name: "null state is unexpected response", body: `{"state": null}`, errContains: "missing fields: state"},
		{
			name:        "missing languages on a configured setup is unexpected response",
			body:        `{"state": "configured", "query_suite": "default", "threat_model": "remote"}`,
			errContains: "missing fields: languages",
		},
		{
			name:        "null languages on a configured setup is unexpected response",
			body:        `{"state": "configured", "languages": null, "query_suite": "default", "threat_model": "remote"}`,
			errContains: "missing fields: languages",
		},
		{
			name:        "missing query suite and threat model on a configured setup lists both",
			body:        `{"state": "configured", "languages": []}`,
			errContains: "missing fields: query_suite, threat_model",
		},
		{
			name:        "null language is unexpected response",
			body:        `{"state": "configured", "languages": ["go", null], "query_suite": "default", "threat_model": "remote"}`,
			errContains: "unsupported value: languages",
		},
		{name: "non-string state is unexpected response", body: `{"state": 1}`},
		{name: "non-string query suite on a not configured setup is unexpected response", body: `{"state": "not-configured", "query_suite": 1}`},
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
		})
	}
}

const codeScanningDefaultSetupPath = "/repos/owner/repo/code-scanning/default-setup"

//trace:checks FR-004 QR-002
func TestObserveRepositoryCodeScanningDefaultSetup(t *testing.T) {
	t.Run("default setup is read after private vulnerability reporting and before rulesets without a body", func(t *testing.T) {
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath:                    githubtest.OK(repositoryBody),
			"GET " + privateVulnerabilityReportingPath: githubtest.OK(githubtest.PrivateVulnerabilityReportingBody{Enabled: true}.JSON()),
			"GET " + codeScanningDefaultSetupPath:      githubtest.OK(githubtest.CodeScanningDefaultSetupBody{State: "not-configured", Languages: []string{"go"}}.JSON()),
			"GET " + rulesetsPath:                      githubtest.OK(`[]`),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.ObserveRepository(t.Context(), mustReference(t, "owner/repo"),
			setting.AreaRulesets, setting.AreaCodeScanningDefaultSetup, setting.AreaPrivateVulnerabilityReporting)
		if err != nil {
			t.Fatalf("ObserveRepository() error = %v", err)
		}
		want := &CodeScanningDefaultSetup{
			State:       Observed(setting.CodeScanningDefaultSetupNotConfigured),
			Languages:   Unavailable[[]string](UnavailableDefaultSetupNotConfigured),
			QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UnavailableDefaultSetupNotConfigured),
			ThreatModel: Unavailable[setting.CodeScanningThreatModel](UnavailableDefaultSetupNotConfigured),
		}
		if !reflect.DeepEqual(observed.CodeScanningDefaultSetup, want) {
			t.Errorf("ObserveRepository().CodeScanningDefaultSetup = %+v, want %+v", observed.CodeScanningDefaultSetup, want)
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

	t.Run("public archived repository is unavailable without the read request", func(t *testing.T) {
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath: githubtest.OK(githubtest.RepositoryBody{ID: 1296269, AllowAutoMerge: true, Admin: true, Archived: true}.JSON()),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.ObserveRepository(t.Context(), mustReference(t, "owner/repo"), setting.AreaCodeScanningDefaultSetup)
		if err != nil {
			t.Fatalf("ObserveRepository() error = %v", err)
		}
		want := &CodeScanningDefaultSetup{
			State:       Unavailable[setting.CodeScanningDefaultSetupState](UnavailableArchivedRepository),
			Languages:   Unavailable[[]string](UnavailableArchivedRepository),
			QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UnavailableArchivedRepository),
			ThreatModel: Unavailable[setting.CodeScanningThreatModel](UnavailableArchivedRepository),
		}
		if !reflect.DeepEqual(observed.CodeScanningDefaultSetup, want) {
			t.Errorf("ObserveRepository().CodeScanningDefaultSetup = %+v, want %+v", observed.CodeScanningDefaultSetup, want)
		}
		wantLines := []string{"GET " + repositoryPath}
		if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("requests = %q, want %q", got, wantLines)
		}
	})

	t.Run("private repository is unavailable without the read request", func(t *testing.T) {
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath: githubtest.OK(privateRepositoryBody),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.ObserveRepository(t.Context(), mustReference(t, "owner/repo"), setting.AreaCodeScanningDefaultSetup)
		if err != nil {
			t.Fatalf("ObserveRepository() error = %v", err)
		}
		want := &CodeScanningDefaultSetup{
			State:       Unavailable[setting.CodeScanningDefaultSetupState](UnavailablePrivateRepository),
			Languages:   Unavailable[[]string](UnavailablePrivateRepository),
			QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UnavailablePrivateRepository),
			ThreatModel: Unavailable[setting.CodeScanningThreatModel](UnavailablePrivateRepository),
		}
		if !reflect.DeepEqual(observed.CodeScanningDefaultSetup, want) {
			t.Errorf("ObserveRepository().CodeScanningDefaultSetup = %+v, want %+v", observed.CodeScanningDefaultSetup, want)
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

		observed, err := c.ObserveRepository(t.Context(), mustReference(t, "owner/repo"), setting.AreaPrivateVulnerabilityReporting)
		if err != nil {
			t.Fatalf("ObserveRepository() error = %v", err)
		}
		if observed.CodeScanningDefaultSetup != nil {
			t.Errorf("ObserveRepository().CodeScanningDefaultSetup = %+v, want nil", observed.CodeScanningDefaultSetup)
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

			observed, err := c.ObserveRepository(t.Context(), mustReference(t, "owner/repo"), setting.AreaCodeScanningDefaultSetup)
			const wantFetch = "fetch code scanning default setup owner/repo"
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), wantFetch) {
				t.Fatalf("ObserveRepository() error = %v, want %v from %s", err, tc.want, wantFetch)
			}
			if !reflect.DeepEqual(observed, ObservationResult{}) {
				t.Errorf("ObserveRepository() = %+v, want the zero value", observed)
			}
		})
	}
}
