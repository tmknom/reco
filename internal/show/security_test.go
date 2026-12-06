package show

import (
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestWriteDependabot(t *testing.T) {
	cases := []struct {
		name       string
		dependabot github.Dependabot
		want       string
	}{
		{
			name:       "enabled alerts and disabled security updates are shown as booleans",
			dependabot: github.Dependabot{Alerts: true, SecurityUpdates: github.Observed(setting.DependabotSecurityUpdatesDisabled)},
			want:       "      dependabot_alerts: true\n      dependabot_security_updates: false\n",
		},
		{
			name:       "disabled alerts and enabled security updates are shown without the paused comment",
			dependabot: github.Dependabot{Alerts: false, SecurityUpdates: github.Observed(setting.DependabotSecurityUpdatesEnabled)},
			want:       "      dependabot_alerts: false\n      dependabot_security_updates: true\n",
		},
		{
			name:       "paused security updates are shown as true with the paused comment",
			dependabot: github.Dependabot{Alerts: true, SecurityUpdates: github.Observed(setting.DependabotSecurityUpdatesPaused)},
			want:       "      dependabot_alerts: true\n      dependabot_security_updates: true # paused by GitHub (still enabled)\n",
		},
		{
			name:       "security updates of an unknown value are a comment showing the disabled and paused combination",
			dependabot: github.Dependabot{Alerts: false, SecurityUpdates: github.Unavailable[setting.DependabotSecurityUpdatesState](github.UnavailableUnknownValue)},
			want: "      dependabot_alerts: false\n" +
				"      # dependabot_security_updates: unavailable (GitHub returned enabled: false with paused: true, which reco does not know)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeDependabot(&b, tc.dependabot)
			if b.String() != tc.want {
				t.Errorf("writeDependabot() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}

	t.Run("undefined security updates value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeDependabot() did not panic for the observed zero value of the security updates")
			}
		}()
		writeDependabot(&strings.Builder{}, github.Dependabot{Alerts: true, SecurityUpdates: github.Observed(setting.DependabotSecurityUpdatesState(0))})
	})

	t.Run("security updates unavailable for a reason other than an unknown value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeDependabot() did not panic for security updates unavailable because the repository is private")
			}
		}()
		writeDependabot(&strings.Builder{}, github.Dependabot{Alerts: true, SecurityUpdates: github.Unavailable[setting.DependabotSecurityUpdatesState](github.UnavailablePrivateRepository)})
	})
}

//trace:checks FR-004 QR-002
func TestWriteSecretScanning(t *testing.T) {
	cases := []struct {
		name           string
		secretScanning github.SecretScanning
		want           string
	}{
		{
			name:           "enabled secret scanning and disabled push protection are shown as booleans",
			secretScanning: github.SecretScanning{Enabled: github.Observed(true), PushProtection: github.Observed(false)},
			want:           "      secret_scanning: true\n      secret_scanning_push_protection: false\n",
		},
		{
			name: "settings unavailable for the private repository are shown as unavailable in comments",
			secretScanning: github.SecretScanning{
				Enabled:        github.Unavailable[bool](github.UnavailablePrivateRepository),
				PushProtection: github.Unavailable[bool](github.UnavailablePrivateRepository),
			},
			want: "      # secret_scanning: unavailable (the repository is private)\n" +
				"      # secret_scanning_push_protection: unavailable (the repository is private)\n",
		},
		{
			name: "an unknown secret scanning value is a comment and the push protection is shown",
			secretScanning: github.SecretScanning{
				Enabled:        github.Unavailable[bool](github.UnavailableUnknownValue),
				PushProtection: github.Observed(false),
			},
			want: "      # secret_scanning: unavailable (GitHub returned a value that reco does not know)\n" +
				"      secret_scanning_push_protection: false\n",
		},
		{
			name: "an unknown push protection value is a comment and the secret scanning is shown",
			secretScanning: github.SecretScanning{
				Enabled:        github.Observed(true),
				PushProtection: github.Unavailable[bool](github.UnavailableUnknownValue),
			},
			want: "      secret_scanning: true\n" +
				"      # secret_scanning_push_protection: unavailable (GitHub returned a value that reco does not know)\n",
		},
		{
			name: "secret scanning not returned is a comment with the reason and the push protection is shown",
			secretScanning: github.SecretScanning{
				Enabled:        github.Unavailable[bool](github.UnavailableNotReturned),
				PushProtection: github.Observed(true),
			},
			want: "      # secret_scanning: unavailable (GitHub did not return the value)\n" +
				"      secret_scanning_push_protection: true\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeSecretScanning(&b, tc.secretScanning)
			if b.String() != tc.want {
				t.Errorf("writeSecretScanning() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}

	t.Run("secret scanning unavailable for a reason other than private, an unknown value, or not returned panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeSecretScanning() did not panic for secret scanning unavailable while GitHub Actions is disabled")
			}
		}()
		writeSecretScanning(&strings.Builder{}, github.SecretScanning{
			Enabled:        github.Unavailable[bool](github.UnavailableActionsDisabled),
			PushProtection: github.Observed(true),
		})
	})
}

//trace:checks FR-004 QR-002
func TestWritePrivateVulnerabilityReporting(t *testing.T) {
	cases := []struct {
		name                          string
		privateVulnerabilityReporting github.PrivateVulnerabilityReporting
		want                          string
	}{
		{
			name:                          "disabled reporting is shown as a boolean",
			privateVulnerabilityReporting: github.PrivateVulnerabilityReporting{Enabled: github.Observed(false)},
			want:                          "      private_vulnerability_reporting: false\n",
		},
		{
			name:                          "reporting unavailable for the private repository is shown as unavailable in a comment",
			privateVulnerabilityReporting: github.PrivateVulnerabilityReporting{Enabled: github.Unavailable[bool](github.UnavailablePrivateRepository)},
			want:                          "      # private_vulnerability_reporting: unavailable (the repository is private)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writePrivateVulnerabilityReporting(&b, tc.privateVulnerabilityReporting)
			if b.String() != tc.want {
				t.Errorf("writePrivateVulnerabilityReporting() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}

	t.Run("private vulnerability reporting unavailable for an unknown value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writePrivateVulnerabilityReporting() did not panic for private vulnerability reporting unavailable because of an unknown value")
			}
		}()
		writePrivateVulnerabilityReporting(&strings.Builder{}, github.PrivateVulnerabilityReporting{Enabled: github.Unavailable[bool](github.UnavailableUnknownValue)})
	})
}
