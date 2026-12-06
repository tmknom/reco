package show

import (
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestWriteCodeScanningDefaultSetup(t *testing.T) {
	const configuredState = "      code_scanning_default_setup:\n        state: configured\n"
	configured := func(languages []string) github.CodeScanningDefaultSetup {
		return github.CodeScanningDefaultSetup{
			State:       github.Observed(setting.CodeScanningDefaultSetupConfigured),
			Languages:   github.Observed(languages),
			QuerySuite:  github.Observed(setting.CodeScanningQuerySuiteExtended),
			ThreatModel: github.Observed(setting.CodeScanningThreatModelRemoteAndLocal),
		}
	}
	unknownQuerySuite := configured([]string{"go"})
	unknownQuerySuite.QuerySuite = github.Unavailable[setting.CodeScanningQuerySuite](github.UnavailableUnknownValue)
	unknownThreatModel := configured([]string{"go"})
	unknownThreatModel.ThreatModel = github.Unavailable[setting.CodeScanningThreatModel](github.UnavailableUnknownValue)
	languagesNotReturned := configured(nil)
	languagesNotReturned.Languages = github.Unavailable[[]string](github.UnavailableNotReturned)
	cases := []struct {
		name  string
		setup github.CodeScanningDefaultSetup
		want  string
	}{
		{
			name:  "configured state is followed by the other settings as value lines with languages one per line",
			setup: configured([]string{"actions", "go"}),
			want: configuredState +
				"        languages:\n" +
				"          - \"actions\"\n" +
				"          - \"go\"\n" +
				"        query_suite: extended\n" +
				"        threat_model: remote_and_local\n",
		},
		{
			name:  "empty languages are shown as an empty list with a comment on the two cases they can mean",
			setup: configured([]string{}),
			want: configuredState +
				"        languages: [] # none until the default setup run finishes, or none configured\n" +
				"        query_suite: extended\n" +
				"        threat_model: remote_and_local\n",
		},
		{
			name:  "language with a newline and a hash is escaped on one line",
			setup: configured([]string{"a\n# b"}),
			want: configuredState +
				"        languages:\n" +
				"          - \"a\\n# b\"\n" +
				"        query_suite: extended\n" +
				"        threat_model: remote_and_local\n",
		},
		{
			name: "not configured state is a value line without the other settings",
			setup: github.CodeScanningDefaultSetup{
				State:       github.Observed(setting.CodeScanningDefaultSetupNotConfigured),
				Languages:   github.Unavailable[[]string](github.UnavailableDefaultSetupNotConfigured),
				QuerySuite:  github.Unavailable[setting.CodeScanningQuerySuite](github.UnavailableDefaultSetupNotConfigured),
				ThreatModel: github.Unavailable[setting.CodeScanningThreatModel](github.UnavailableDefaultSetupNotConfigured),
			},
			want: "      code_scanning_default_setup:\n        state: not-configured\n",
		},
		{
			name:  "unknown query suite is shown as unavailable on its line",
			setup: unknownQuerySuite,
			want: configuredState +
				"        languages:\n" +
				"          - \"go\"\n" +
				"        # query_suite: unavailable (GitHub returned a value that reco does not know)\n" +
				"        threat_model: remote_and_local\n",
		},
		{
			name:  "unknown threat model is shown as unavailable on its line",
			setup: unknownThreatModel,
			want: configuredState +
				"        languages:\n" +
				"          - \"go\"\n" +
				"        query_suite: extended\n" +
				"        # threat_model: unavailable (GitHub returned a value that reco does not know)\n",
		},
		{
			name: "private repository comments out the whole mapping with the reason at the state",
			setup: github.CodeScanningDefaultSetup{
				State:       github.Unavailable[setting.CodeScanningDefaultSetupState](github.UnavailablePrivateRepository),
				Languages:   github.Unavailable[[]string](github.UnavailablePrivateRepository),
				QuerySuite:  github.Unavailable[setting.CodeScanningQuerySuite](github.UnavailablePrivateRepository),
				ThreatModel: github.Unavailable[setting.CodeScanningThreatModel](github.UnavailablePrivateRepository),
			},
			want: "      # code_scanning_default_setup:\n      #   state: unavailable (the repository is private)\n",
		},
		{
			name: "unknown state comments out the whole mapping without the other settings",
			setup: github.CodeScanningDefaultSetup{
				State:       github.Unavailable[setting.CodeScanningDefaultSetupState](github.UnavailableUnknownValue),
				Languages:   github.Unavailable[[]string](github.UnavailableUnknownValue),
				QuerySuite:  github.Unavailable[setting.CodeScanningQuerySuite](github.UnavailableUnknownValue),
				ThreatModel: github.Unavailable[setting.CodeScanningThreatModel](github.UnavailableUnknownValue),
			},
			want: "      # code_scanning_default_setup:\n      #   state: unavailable (GitHub returned a value that reco does not know)\n",
		},
		{
			name: "state not returned comments out the whole mapping without the other settings",
			setup: github.CodeScanningDefaultSetup{
				State:       github.Unavailable[setting.CodeScanningDefaultSetupState](github.UnavailableNotReturned),
				Languages:   github.Unavailable[[]string](github.UnavailableNotReturned),
				QuerySuite:  github.Unavailable[setting.CodeScanningQuerySuite](github.UnavailableNotReturned),
				ThreatModel: github.Unavailable[setting.CodeScanningThreatModel](github.UnavailableNotReturned),
			},
			want: "      # code_scanning_default_setup:\n      #   state: unavailable (GitHub did not return the value)\n",
		},
		{
			name:  "languages not returned on a configured setup is shown as unavailable on its line",
			setup: languagesNotReturned,
			want: configuredState +
				"        # languages: unavailable (GitHub did not return the value)\n" +
				"        query_suite: extended\n" +
				"        threat_model: remote_and_local\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeCodeScanningDefaultSetup(&b, tc.setup)
			if b.String() != tc.want {
				t.Errorf("writeCodeScanningDefaultSetup() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}

	panics := []struct {
		name  string
		setup github.CodeScanningDefaultSetup
	}{
		{
			name:  "state unavailable for a reason the observation does not give panics",
			setup: github.CodeScanningDefaultSetup{State: github.Unavailable[setting.CodeScanningDefaultSetupState](github.UnavailableActionsDisabled)},
		},
		{
			name: "query suite unavailable for a reason other than an unknown value or not returned panics",
			setup: func() github.CodeScanningDefaultSetup {
				s := configured([]string{"go"})
				s.QuerySuite = github.Unavailable[setting.CodeScanningQuerySuite](github.UnavailablePrivateRepository)
				return s
			}(),
		},
		{
			name: "threat model unavailable for a reason other than an unknown value or not returned panics",
			setup: func() github.CodeScanningDefaultSetup {
				s := configured([]string{"go"})
				s.ThreatModel = github.Unavailable[setting.CodeScanningThreatModel](github.UnavailableDefaultSetupNotConfigured)
				return s
			}(),
		},
		{
			name: "languages unavailable for a reason other than not returned panics",
			setup: func() github.CodeScanningDefaultSetup {
				s := configured(nil)
				s.Languages = github.Unavailable[[]string](github.UnavailableUnknownValue)
				return s
			}(),
		},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("writeCodeScanningDefaultSetup() did not panic")
				}
			}()
			writeCodeScanningDefaultSetup(&strings.Builder{}, tc.setup)
		})
	}
}
