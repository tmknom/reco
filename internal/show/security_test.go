package show

import (
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestWriteSecurity(t *testing.T) {
	const header = "    security:\n"
	enabledDependabot := github.Dependabot{Alerts: github.Observed(true), SecurityUpdates: github.Observed(setting.DependabotSecurityUpdatesEnabled)}
	const enabledDependabotLines = "      dependabot_alerts: true\n      dependabot_security_updates: true\n"
	enabledSecretScanning := github.SecretScanning{Enabled: github.Observed(true), PushProtection: github.Observed(true)}
	enabledSecretScanningLines := "      secret_scanning: true\n      secret_scanning_push_protection: true\n"
	disabledPrivateVulnerabilityReporting := github.PrivateVulnerabilityReporting{Enabled: github.Observed(false)}
	const disabledPrivateVulnerabilityReportingLine = "      private_vulnerability_reporting: false\n"
	notConfiguredDefaultSetup := github.CodeScanningDefaultSetup{
		State:       github.Observed(setting.CodeScanningDefaultSetupNotConfigured),
		Languages:   github.Unavailable[[]string](github.UnavailableDefaultSetupNotConfigured),
		QuerySuite:  github.Unavailable[setting.CodeScanningQuerySuite](github.UnavailableDefaultSetupNotConfigured),
		ThreatModel: github.Unavailable[setting.CodeScanningThreatModel](github.UnavailableDefaultSetupNotConfigured),
	}
	// Default setup の示し方は writeCodeScanningDefaultSetup のテストが確かめ、ここでは private_vulnerability_reporting のあとに続くことだけを確かめる
	const notConfiguredDefaultSetupLines = "      code_scanning_default_setup:\n        state: not-configured\n"
	cases := []struct {
		name                          string
		dependabot                    github.Dependabot
		secretScanning                github.SecretScanning
		privateVulnerabilityReporting github.PrivateVulnerabilityReporting
		want                          string
	}{
		{
			name:                          "enabled alerts and disabled security updates are shown as booleans",
			dependabot:                    github.Dependabot{Alerts: github.Observed(true), SecurityUpdates: github.Observed(setting.DependabotSecurityUpdatesDisabled)},
			secretScanning:                enabledSecretScanning,
			privateVulnerabilityReporting: disabledPrivateVulnerabilityReporting,
			want:                          header + "      dependabot_alerts: true\n      dependabot_security_updates: false\n" + enabledSecretScanningLines + disabledPrivateVulnerabilityReportingLine,
		},
		{
			name:                          "disabled alerts and enabled security updates are shown without the paused comment",
			dependabot:                    github.Dependabot{Alerts: github.Observed(false), SecurityUpdates: github.Observed(setting.DependabotSecurityUpdatesEnabled)},
			secretScanning:                enabledSecretScanning,
			privateVulnerabilityReporting: disabledPrivateVulnerabilityReporting,
			want:                          header + "      dependabot_alerts: false\n      dependabot_security_updates: true\n" + enabledSecretScanningLines + disabledPrivateVulnerabilityReportingLine,
		},
		{
			name:                          "paused security updates are shown as true with the paused comment",
			dependabot:                    github.Dependabot{Alerts: github.Observed(true), SecurityUpdates: github.Observed(setting.DependabotSecurityUpdatesPaused)},
			secretScanning:                enabledSecretScanning,
			privateVulnerabilityReporting: disabledPrivateVulnerabilityReporting,
			want:                          header + "      dependabot_alerts: true\n      dependabot_security_updates: true # paused by GitHub (still enabled)\n" + enabledSecretScanningLines + disabledPrivateVulnerabilityReportingLine,
		},
		{
			name:                          "enabled secret scanning and disabled push protection are shown as booleans",
			dependabot:                    enabledDependabot,
			secretScanning:                github.SecretScanning{Enabled: github.Observed(true), PushProtection: github.Observed(false)},
			privateVulnerabilityReporting: github.PrivateVulnerabilityReporting{Enabled: github.Observed(true)},
			want: header + enabledDependabotLines +
				"      secret_scanning: true\n      secret_scanning_push_protection: false\n      private_vulnerability_reporting: true\n",
		},
		{
			name:       "settings unavailable for the private repository are shown as unavailable in comments",
			dependabot: enabledDependabot,
			secretScanning: github.SecretScanning{
				Enabled:        github.Unavailable[bool](github.UnavailablePrivateRepository),
				PushProtection: github.Unavailable[bool](github.UnavailablePrivateRepository),
			},
			privateVulnerabilityReporting: github.PrivateVulnerabilityReporting{Enabled: github.Unavailable[bool](github.UnavailablePrivateRepository)},
			want: header + enabledDependabotLines +
				"      # secret_scanning: unavailable (the repository is private)\n" +
				"      # secret_scanning_push_protection: unavailable (the repository is private)\n" +
				"      # private_vulnerability_reporting: unavailable (the repository is private)\n",
		},
		{
			name: "settings unavailable for the archived repository are shown as unavailable in comments and the secret scanning is shown",
			dependabot: github.Dependabot{
				Alerts:          github.Unavailable[bool](github.UnavailableArchivedRepository),
				SecurityUpdates: github.Unavailable[setting.DependabotSecurityUpdatesState](github.UnavailableArchivedRepository),
			},
			secretScanning: github.SecretScanning{
				Enabled:        github.Observed(true),
				PushProtection: github.Unavailable[bool](github.UnavailableArchivedRepository),
			},
			privateVulnerabilityReporting: github.PrivateVulnerabilityReporting{Enabled: github.Unavailable[bool](github.UnavailableArchivedRepository)},
			want: header +
				"      # dependabot_alerts: unavailable (the repository is archived)\n" +
				"      # dependabot_security_updates: unavailable (the repository is archived)\n" +
				"      secret_scanning: true\n" +
				"      # secret_scanning_push_protection: unavailable (the repository is archived)\n" +
				"      # private_vulnerability_reporting: unavailable (the repository is archived)\n",
		},
		{
			name:       "an unknown secret scanning value is a comment and the push protection is shown",
			dependabot: enabledDependabot,
			secretScanning: github.SecretScanning{
				Enabled:        github.Unavailable[bool](github.UnavailableUnknownValue),
				PushProtection: github.Observed(false),
			},
			privateVulnerabilityReporting: disabledPrivateVulnerabilityReporting,
			want: header + enabledDependabotLines +
				"      # secret_scanning: unavailable (GitHub returned a value that reco does not know)\n" +
				"      secret_scanning_push_protection: false\n" + disabledPrivateVulnerabilityReportingLine,
		},
		{
			name:       "an unknown push protection value is a comment and the secret scanning is shown",
			dependabot: enabledDependabot,
			secretScanning: github.SecretScanning{
				Enabled:        github.Observed(true),
				PushProtection: github.Unavailable[bool](github.UnavailableUnknownValue),
			},
			privateVulnerabilityReporting: disabledPrivateVulnerabilityReporting,
			want: header + enabledDependabotLines +
				"      secret_scanning: true\n" +
				"      # secret_scanning_push_protection: unavailable (GitHub returned a value that reco does not know)\n" + disabledPrivateVulnerabilityReportingLine,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeSecurity(&b, tc.dependabot, tc.secretScanning, tc.privateVulnerabilityReporting, notConfiguredDefaultSetup)
			if want := tc.want + notConfiguredDefaultSetupLines; b.String() != want {
				t.Errorf("writeSecurity() wrote %q, want %q", b.String(), want)
			}
		})
	}

	t.Run("undefined security updates value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeSecurity() did not panic for the zero value of the security updates")
			}
		}()
		writeSecurity(&strings.Builder{}, github.Dependabot{Alerts: github.Observed(true), SecurityUpdates: github.Observed(setting.DependabotSecurityUpdatesState(0))},
			enabledSecretScanning, disabledPrivateVulnerabilityReporting, notConfiguredDefaultSetup)
	})

	t.Run("private vulnerability reporting unavailable for an unknown value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeSecurity() did not panic for private vulnerability reporting unavailable because of an unknown value")
			}
		}()
		writeSecurity(&strings.Builder{}, enabledDependabot, enabledSecretScanning,
			github.PrivateVulnerabilityReporting{Enabled: github.Unavailable[bool](github.UnavailableUnknownValue)}, notConfiguredDefaultSetup)
	})

	t.Run("secret scanning unavailable for a reason other than private, archived, or an unknown value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeSecurity() did not panic for secret scanning unavailable while GitHub Actions is disabled")
			}
		}()
		writeSecurity(&strings.Builder{}, enabledDependabot, github.SecretScanning{
			Enabled:        github.Unavailable[bool](github.UnavailableActionsDisabled),
			PushProtection: github.Observed(true),
		}, disabledPrivateVulnerabilityReporting, notConfiguredDefaultSetup)
	})
}

// TestWriteSecurity_EverySettingUnavailable は、Security のどの設定も観測不能なとき (非公開でアーカイブ済みのリポジトリ)、
// 値のない security のマッピングを残さず、security ごとコメントにすることを確かめる (表示仕様のコメントにする範囲)。
//
//trace:checks FR-004 QR-002
func TestWriteSecurity_EverySettingUnavailable(t *testing.T) {
	archived := github.UnavailableArchivedRepository
	private := github.UnavailablePrivateRepository
	var b strings.Builder
	writeSecurity(&b,
		github.Dependabot{Alerts: github.Unavailable[bool](archived), SecurityUpdates: github.Unavailable[setting.DependabotSecurityUpdatesState](archived)},
		github.SecretScanning{Enabled: github.Unavailable[bool](private), PushProtection: github.Unavailable[bool](private)},
		github.PrivateVulnerabilityReporting{Enabled: github.Unavailable[bool](private)},
		github.CodeScanningDefaultSetup{
			State:       github.Unavailable[setting.CodeScanningDefaultSetupState](private),
			Languages:   github.Unavailable[[]string](private),
			QuerySuite:  github.Unavailable[setting.CodeScanningQuerySuite](private),
			ThreatModel: github.Unavailable[setting.CodeScanningThreatModel](private),
		})
	want := "    # security:\n" +
		"    #   dependabot_alerts: unavailable (the repository is archived)\n" +
		"    #   dependabot_security_updates: unavailable (the repository is archived)\n" +
		"    #   secret_scanning: unavailable (the repository is private)\n" +
		"    #   secret_scanning_push_protection: unavailable (the repository is private)\n" +
		"    #   private_vulnerability_reporting: unavailable (the repository is private)\n" +
		"    #   code_scanning_default_setup:\n" +
		"    #     state: unavailable (the repository is private)\n"
	if b.String() != want {
		t.Errorf("writeSecurity() wrote %q, want %q", b.String(), want)
	}
}
