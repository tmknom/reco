package observationview

import (
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestWriteDependabot(t *testing.T) {
	// dependabot は、Dependabot alerts を alerts、Dependabot security updates を securityUpdates にする。
	dependabot := func(alerts bool, securityUpdates observationtest.Option) observation.Result {
		return observationtest.ResultOf(observationtest.Setting(setting.DependabotAlerts, setting.BoolValue(alerts)), securityUpdates)
	}
	securityUpdates := func(state setting.DependabotSecurityUpdatesState) observationtest.Option {
		return observationtest.Setting(setting.DependabotSecurityUpdates, setting.DependabotSecurityUpdatesValue(state))
	}
	cases := []struct {
		name     string
		observed observation.Result
		want     string
	}{
		{
			name:     "enabled alerts and disabled security updates are shown as booleans",
			observed: dependabot(true, securityUpdates(setting.DependabotSecurityUpdatesDisabled)),
			want:     "      dependabot_alerts: true\n      dependabot_security_updates: false\n",
		},
		{
			name:     "disabled alerts and enabled security updates are shown without the paused comment",
			observed: dependabot(false, securityUpdates(setting.DependabotSecurityUpdatesEnabled)),
			want:     "      dependabot_alerts: false\n      dependabot_security_updates: true\n",
		},
		{
			name:     "paused security updates are shown as true with the paused comment",
			observed: dependabot(true, securityUpdates(setting.DependabotSecurityUpdatesPaused)),
			want:     "      dependabot_alerts: true\n      dependabot_security_updates: true # paused by GitHub (still enabled)\n",
		},
		{
			name:     "security updates of an unknown value are a comment showing the disabled and paused combination",
			observed: dependabot(false, observationtest.Unavailable(setting.DependabotSecurityUpdates, observation.UnverifiableUnknownValue)),
			want: "      dependabot_alerts: false\n" +
				"      # dependabot_security_updates: unavailable (GitHub returned enabled: false with paused: true, which reco does not know)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeDependabot(&b, tc.observed)
			if b.String() != tc.want {
				t.Errorf("writeDependabot() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}

	t.Run("security updates unavailable for a reason other than an unknown value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeDependabot() did not panic for security updates not returned")
			}
		}()
		writeDependabot(&strings.Builder{}, dependabot(true, observationtest.Unavailable(setting.DependabotSecurityUpdates, observation.UnverifiableNotReturned)))
	})
}

// 観測結果の値は未定義の値を持てないため、行を組み立てる関数を直接呼んで確かめる。
func TestSecurityUpdatesSettingLine_UndefinedValuePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("securityUpdatesSettingLine() did not panic for the observed zero value of the security updates")
		}
	}()
	securityUpdatesSettingLine(observation.Observed(setting.DependabotSecurityUpdatesState(0)))
}

// 知らない値になる応答の表記の事実を持たない設定は、GitHub が返したものを示せず、別の表記で黙って示さない。
func TestUnknownValueNotationText_WithoutNotationPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("unknownValueNotationText() did not panic for a setting without the notation")
		}
	}()
	unknownValueNotationText(setting.DependabotAlerts)
}

//trace:checks FR-004 QR-002
func TestWriteSecretScanning(t *testing.T) {
	enabled := func(value bool) observationtest.Option {
		return observationtest.Setting(setting.SecretScanningEnabled, setting.BoolValue(value))
	}
	pushProtection := func(value bool) observationtest.Option {
		return observationtest.Setting(setting.RepositoryPushProtection, setting.BoolValue(value))
	}
	private := observation.RepositoryVisibility(repository.VisibilityPrivate)
	cases := []struct {
		name           string
		secretScanning []observationtest.Option
		want           string
	}{
		{
			name:           "enabled secret scanning and disabled push protection are shown as booleans",
			secretScanning: []observationtest.Option{enabled(true), pushProtection(false)},
			want:           "      secret_scanning: true\n      secret_scanning_push_protection: false\n",
		},
		{
			name: "settings unavailable for the private repository are shown as unavailable in comments",
			secretScanning: []observationtest.Option{
				observationtest.Unavailable(setting.SecretScanningEnabled, private), observationtest.Unavailable(setting.RepositoryPushProtection, private),
			},
			want: "      # secret_scanning: unavailable (the repository is private)\n" +
				"      # secret_scanning_push_protection: unavailable (the repository is private)\n",
		},
		{
			name:           "an unknown secret scanning value is a comment and the push protection is shown",
			secretScanning: []observationtest.Option{observationtest.Unavailable(setting.SecretScanningEnabled, observation.UnverifiableUnknownValue), pushProtection(false)},
			want: "      # secret_scanning: unavailable (GitHub returned a value that reco does not know)\n" +
				"      secret_scanning_push_protection: false\n",
		},
		{
			name:           "an unknown push protection value is a comment and the secret scanning is shown",
			secretScanning: []observationtest.Option{enabled(true), observationtest.Unavailable(setting.RepositoryPushProtection, observation.UnverifiableUnknownValue)},
			want: "      secret_scanning: true\n" +
				"      # secret_scanning_push_protection: unavailable (GitHub returned a value that reco does not know)\n",
		},
		{
			name:           "secret scanning not returned is a comment with the reason and the push protection is shown",
			secretScanning: []observationtest.Option{observationtest.Unavailable(setting.SecretScanningEnabled, observation.UnverifiableNotReturned), pushProtection(true)},
			want: "      # secret_scanning: unavailable (GitHub did not return the value)\n" +
				"      secret_scanning_push_protection: true\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writeSecretScanning(&b, observationtest.ResultOf(tc.secretScanning...))
			if b.String() != tc.want {
				t.Errorf("writeSecretScanning() wrote %q, want %q", b.String(), tc.want)
			}
		})
	}

	t.Run("secret scanning unavailable for a reason other than private, an unknown value, or not returned panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("writeSecretScanning() did not panic for secret scanning with uninterpreted parts")
			}
		}()
		writeSecretScanning(&strings.Builder{}, observationtest.ResultOf(
			observationtest.Unavailable(setting.SecretScanningEnabled, observation.UnverifiableUninterpretedParts), pushProtection(true),
		))
	})
}

//trace:checks FR-004 QR-002
func TestWritePrivateVulnerabilityReporting(t *testing.T) {
	cases := []struct {
		name                          string
		privateVulnerabilityReporting observationtest.Option
		want                          string
	}{
		{
			name:                          "disabled reporting is shown as a boolean",
			privateVulnerabilityReporting: observationtest.Setting(setting.PrivateVulnerabilityReportingEnabled, setting.BoolValue(false)),
			want:                          "      private_vulnerability_reporting: false\n",
		},
		{
			name:                          "reporting unavailable for the private repository is shown as unavailable in a comment",
			privateVulnerabilityReporting: observationtest.Unavailable(setting.PrivateVulnerabilityReportingEnabled, observation.RepositoryVisibility(repository.VisibilityPrivate)),
			want:                          "      # private_vulnerability_reporting: unavailable (the repository is private)\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			writePrivateVulnerabilityReporting(&b, observationtest.ResultOf(tc.privateVulnerabilityReporting))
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
		writePrivateVulnerabilityReporting(&strings.Builder{}, observationtest.ResultOf(
			observationtest.Unavailable(setting.PrivateVulnerabilityReportingEnabled, observation.UnverifiableUnknownValue),
		))
	})
}
