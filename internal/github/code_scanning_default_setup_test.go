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

//trace:checks FR-004 FR-005
func TestCodeScanningDefaultSetup_RecordSettings(t *testing.T) {
	byState := observation.UpperSettingState(setting.DefaultSetupState)
	private := observation.RepositoryVisibility(repository.VisibilityPrivate)
	configured := codeScanningDefaultSetup{
		State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
		Languages:   observation.Observed([]string{"go", "actions"}),
		QuerySuite:  observation.Observed(setting.CodeScanningQuerySuiteExtended),
		ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemoteAndLocal),
	}
	notConfigured := codeScanningDefaultSetup{
		State:       observation.Observed(setting.CodeScanningDefaultSetupNotConfigured),
		Languages:   observation.Unavailable[[]string](byState),
		QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](byState),
		ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](byState),
	}
	// configuredOtherwise は configured と3項目の値を変え、観測値によらない定数を渡す誤りを検出する
	configuredOtherwise := codeScanningDefaultSetup{
		State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
		Languages:   observation.Observed([]string{"python"}),
		QuerySuite:  observation.Observed(setting.CodeScanningQuerySuiteDefault),
		ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemote),
	}
	privateSetup := unavailableCodeScanningDefaultSetup(private)
	cases := []struct {
		name     string
		observed codeScanningDefaultSetup
		key      setting.Key
		want     observation.SettingObservation[setting.Value]
	}{
		{name: "observed state is a default setup state", observed: configured, key: setting.DefaultSetupState, want: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))},
		{name: "observed languages keep their order", observed: configured, key: setting.DefaultSetupLanguages, want: observation.Observed(setting.CodeScanningLanguagesValue([]string{"go", "actions"}))},
		{name: "observed query suite is a query suite", observed: configured, key: setting.DefaultSetupQuerySuite, want: observation.Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended))},
		{name: "observed threat model is a threat model", observed: configured, key: setting.DefaultSetupThreatModel, want: observation.Observed(setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal))},
		{name: "other observed languages are returned", observed: configuredOtherwise, key: setting.DefaultSetupLanguages, want: observation.Observed(setting.CodeScanningLanguagesValue([]string{"python"}))},
		{name: "other observed query suite is returned", observed: configuredOtherwise, key: setting.DefaultSetupQuerySuite, want: observation.Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteDefault))},
		{name: "other observed threat model is returned", observed: configuredOtherwise, key: setting.DefaultSetupThreatModel, want: observation.Observed(setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemote))},
		{name: "languages of a not configured setup keep the unavailable reason", observed: notConfigured, key: setting.DefaultSetupLanguages, want: observation.Unavailable[setting.Value](byState)},
		{name: "private repository keeps the unavailable reason of the state", observed: privateSetup, key: setting.DefaultSetupState, want: observation.Unavailable[setting.Value](private)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := recordedSettings(setting.AreaCodeScanningDefaultSetup, tc.observed)[tc.key]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("recordSettings() %s = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodeCodeScanningDefaultSetup(t *testing.T) {
	notConfigured := codeScanningDefaultSetup{
		State:       observation.Observed(setting.CodeScanningDefaultSetupNotConfigured),
		Languages:   observation.Unavailable[[]string](observation.UpperSettingState(setting.DefaultSetupState)),
		QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.UpperSettingState(setting.DefaultSetupState)),
		ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](observation.UpperSettingState(setting.DefaultSetupState)),
	}
	unknownState := codeScanningDefaultSetup{
		State:       observation.Unavailable[setting.CodeScanningDefaultSetupState](observation.UnverifiableUnknownValue),
		Languages:   observation.Unavailable[[]string](observation.UnverifiableUnknownValue),
		QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.UnverifiableUnknownValue),
		ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](observation.UnverifiableUnknownValue),
	}
	notReturnedState := codeScanningDefaultSetup{
		State:       observation.Unavailable[setting.CodeScanningDefaultSetupState](observation.UnverifiableNotReturned),
		Languages:   observation.Unavailable[[]string](observation.UnverifiableNotReturned),
		QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.UnverifiableNotReturned),
		ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](observation.UnverifiableNotReturned),
	}
	successes := []struct {
		name string
		body string
		want codeScanningDefaultSetup
	}{
		{
			name: "configured setup has all four observed values with languages in the returned order",
			body: `{"state": "configured", "languages": ["go", "actions"], "query_suite": "extended", "threat_model": "remote_and_local"}`,
			want: codeScanningDefaultSetup{
				State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   observation.Observed([]string{"go", "actions"}),
				QuerySuite:  observation.Observed(setting.CodeScanningQuerySuiteExtended),
				ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemoteAndLocal),
			},
		},
		{
			name: "empty languages are an observed empty list",
			body: `{"state": "configured", "languages": [], "query_suite": "default", "threat_model": "remote"}`,
			want: codeScanningDefaultSetup{
				State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   observation.Observed([]string{}),
				QuerySuite:  observation.Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemote),
			},
		},
		{
			name: "duplicated languages are kept",
			body: `{"state": "configured", "languages": ["go", "go"], "query_suite": "default", "threat_model": "remote"}`,
			want: codeScanningDefaultSetup{
				State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   observation.Observed([]string{"go", "go"}),
				QuerySuite:  observation.Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemote),
			},
		},
		{
			name: "language reco does not list is observed as returned",
			body: `{"state": "configured", "languages": ["rust"], "query_suite": "default", "threat_model": "remote"}`,
			want: codeScanningDefaultSetup{
				State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   observation.Observed([]string{"rust"}),
				QuerySuite:  observation.Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemote),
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
			want: codeScanningDefaultSetup{
				State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   observation.Observed([]string{"go"}),
				QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.UnverifiableUnknownValue),
				ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemote),
			},
		},
		{
			name: "unknown threat model makes only the threat model unavailable",
			body: `{"state": "configured", "languages": ["go"], "query_suite": "default", "threat_model": "local"}`,
			want: codeScanningDefaultSetup{
				State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   observation.Observed([]string{"go"}),
				QuerySuite:  observation.Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](observation.UnverifiableUnknownValue),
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
			want: codeScanningDefaultSetup{
				State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   observation.Unavailable[[]string](observation.UnverifiableNotReturned),
				QuerySuite:  observation.Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemote),
			},
		},
		{
			name: "missing query suite on a configured setup makes only the query suite not returned",
			body: `{"state": "configured", "languages": ["go"], "threat_model": "remote"}`,
			want: codeScanningDefaultSetup{
				State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   observation.Observed([]string{"go"}),
				QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.UnverifiableNotReturned),
				ThreatModel: observation.Observed(setting.CodeScanningThreatModelRemote),
			},
		},
		{
			name: "missing threat model on a configured setup makes only the threat model not returned",
			body: `{"state": "configured", "languages": ["go"], "query_suite": "default"}`,
			want: codeScanningDefaultSetup{
				State:       observation.Observed(setting.CodeScanningDefaultSetupConfigured),
				Languages:   observation.Observed([]string{"go"}),
				QuerySuite:  observation.Observed(setting.CodeScanningQuerySuiteDefault),
				ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](observation.UnverifiableNotReturned),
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
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeCodeScanningDefaultSetup() error = %v, want %v", err, observation.ErrUnexpectedResponse)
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
			observation.ScopeOf(nil).WithAreas(setting.AreaRulesets, setting.AreaCodeScanningDefaultSetup, setting.AreaPrivateVulnerabilityReporting))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		want := codeScanningDefaultSetup{
			State:       observation.Observed(setting.CodeScanningDefaultSetupNotConfigured),
			Languages:   observation.Unavailable[[]string](observation.UpperSettingState(setting.DefaultSetupState)),
			QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.UpperSettingState(setting.DefaultSetupState)),
			ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](observation.UpperSettingState(setting.DefaultSetupState)),
		}
		if got, want := settingsOfArea(observed, setting.AreaCodeScanningDefaultSetup), recordedSettings(setting.AreaCodeScanningDefaultSetup, want); !reflect.DeepEqual(got, want) {
			t.Errorf("Observe() code scanning default setup = %+v, want %+v", got, want)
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

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaCodeScanningDefaultSetup))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		want := codeScanningDefaultSetup{
			State:       observation.Unavailable[setting.CodeScanningDefaultSetupState](observation.RepositoryVisibility(repository.VisibilityPrivate)),
			Languages:   observation.Unavailable[[]string](observation.RepositoryVisibility(repository.VisibilityPrivate)),
			QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.RepositoryVisibility(repository.VisibilityPrivate)),
			ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](observation.RepositoryVisibility(repository.VisibilityPrivate)),
		}
		if got, want := settingsOfArea(observed, setting.AreaCodeScanningDefaultSetup), recordedSettings(setting.AreaCodeScanningDefaultSetup, want); !reflect.DeepEqual(got, want) {
			t.Errorf("Observe() code scanning default setup = %+v, want %+v", got, want)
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

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaPrivateVulnerabilityReporting))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		assertPanics(t, func() { observed.Setting(setting.RepositorySettingUnit(setting.DefaultSetupState)) })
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
		{name: "forbidden on a public repository is forbidden", response: githubtest.Response{Status: http.StatusForbidden}, want: observation.ErrForbidden},
		{name: "not found on a public repository is not found", response: githubtest.Response{Status: http.StatusNotFound}, want: observation.ErrNotFound},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				"GET " + repositoryPath:               githubtest.OK(repositoryBody),
				"GET " + codeScanningDefaultSetupPath: tc.response,
			}))
			c := New(testToken, WithBaseURL(s.URL()))

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaCodeScanningDefaultSetup))
			const wantFetch = "fetch code scanning default setup owner/repo"
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), wantFetch) {
				t.Fatalf("Observe() error = %v, want %v from %s", err, tc.want, wantFetch)
			}
			if !reflect.DeepEqual(observed, observation.Result{}) {
				t.Errorf("Observe() = %+v, want the zero value", observed)
			}
		})
	}
}
