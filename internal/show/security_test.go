package show

import (
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestWriteDependabot(t *testing.T) {
	cases := []struct {
		name       string
		dependabot observation.Dependabot
		want       string
	}{
		{
			name:       "enabled alerts and disabled security updates are shown as booleans",
			dependabot: observation.Dependabot{Alerts: true, SecurityUpdates: observation.Observed(setting.DependabotSecurityUpdatesDisabled)},
			want:       "      dependabot_alerts: true\n      dependabot_security_updates: false\n",
		},
		{
			name:       "disabled alerts and enabled security updates are shown without the paused comment",
			dependabot: observation.Dependabot{Alerts: false, SecurityUpdates: observation.Observed(setting.DependabotSecurityUpdatesEnabled)},
			want:       "      dependabot_alerts: false\n      dependabot_security_updates: true\n",
		},
		{
			name:       "paused security updates are shown as true with the paused comment",
			dependabot: observation.Dependabot{Alerts: true, SecurityUpdates: observation.Observed(setting.DependabotSecurityUpdatesPaused)},
			want:       "      dependabot_alerts: true\n      dependabot_security_updates: true # paused by GitHub (still enabled)\n",
		},
		{
			name:       "security updates of an unknown value are a comment showing the disabled and paused combination",
			dependabot: observation.Dependabot{Alerts: false, SecurityUpdates: observation.Unavailable[setting.DependabotSecurityUpdatesState](observation.UnverifiableUnknownValue)},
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
		writeDependabot(&strings.Builder{}, observation.Dependabot{Alerts: true, SecurityUpdates: observation.Observed(setting.DependabotSecurityUpdatesState(0))})
	})

	t.Run("security updates unavailable for a reason other than an unknown value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeDependabot() did not panic for security updates unavailable because the repository is private")
			}
		}()
		writeDependabot(&strings.Builder{}, observation.Dependabot{Alerts: true, SecurityUpdates: observation.Unavailable[setting.DependabotSecurityUpdatesState](observation.RepositoryVisibility(observation.VisibilityPrivate))})
	})
}

//trace:checks FR-004 QR-002
func TestWriteSecretScanning(t *testing.T) {
	cases := []struct {
		name           string
		secretScanning observation.SecretScanning
		want           string
	}{
		{
			name:           "enabled secret scanning and disabled push protection are shown as booleans",
			secretScanning: observation.SecretScanning{Enabled: observation.Observed(true), PushProtection: observation.Observed(false)},
			want:           "      secret_scanning: true\n      secret_scanning_push_protection: false\n",
		},
		{
			name: "settings unavailable for the private repository are shown as unavailable in comments",
			secretScanning: observation.SecretScanning{
				Enabled:        observation.Unavailable[bool](observation.RepositoryVisibility(observation.VisibilityPrivate)),
				PushProtection: observation.Unavailable[bool](observation.RepositoryVisibility(observation.VisibilityPrivate)),
			},
			want: "      # secret_scanning: unavailable (the repository is private)\n" +
				"      # secret_scanning_push_protection: unavailable (the repository is private)\n",
		},
		{
			name: "an unknown secret scanning value is a comment and the push protection is shown",
			secretScanning: observation.SecretScanning{
				Enabled:        observation.Unavailable[bool](observation.UnverifiableUnknownValue),
				PushProtection: observation.Observed(false),
			},
			want: "      # secret_scanning: unavailable (GitHub returned a value that reco does not know)\n" +
				"      secret_scanning_push_protection: false\n",
		},
		{
			name: "an unknown push protection value is a comment and the secret scanning is shown",
			secretScanning: observation.SecretScanning{
				Enabled:        observation.Observed(true),
				PushProtection: observation.Unavailable[bool](observation.UnverifiableUnknownValue),
			},
			want: "      secret_scanning: true\n" +
				"      # secret_scanning_push_protection: unavailable (GitHub returned a value that reco does not know)\n",
		},
		{
			name: "secret scanning not returned is a comment with the reason and the push protection is shown",
			secretScanning: observation.SecretScanning{
				Enabled:        observation.Unavailable[bool](observation.UnverifiableNotReturned),
				PushProtection: observation.Observed(true),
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
		writeSecretScanning(&strings.Builder{}, observation.SecretScanning{
			Enabled:        observation.Unavailable[bool](observation.UpperSettingState(setting.ActionsEnabled)),
			PushProtection: observation.Observed(true),
		})
	})
}

//trace:checks FR-004 QR-002
func TestWritePrivateVulnerabilityReporting(t *testing.T) {
	cases := []struct {
		name                          string
		privateVulnerabilityReporting observation.PrivateVulnerabilityReporting
		want                          string
	}{
		{
			name:                          "disabled reporting is shown as a boolean",
			privateVulnerabilityReporting: observation.PrivateVulnerabilityReporting{Enabled: observation.Observed(false)},
			want:                          "      private_vulnerability_reporting: false\n",
		},
		{
			name:                          "reporting unavailable for the private repository is shown as unavailable in a comment",
			privateVulnerabilityReporting: observation.PrivateVulnerabilityReporting{Enabled: observation.Unavailable[bool](observation.RepositoryVisibility(observation.VisibilityPrivate))},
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
		writePrivateVulnerabilityReporting(&strings.Builder{}, observation.PrivateVulnerabilityReporting{Enabled: observation.Unavailable[bool](observation.UnverifiableUnknownValue)})
	})
}
