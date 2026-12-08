package configuration

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestDocumentSecurity は、security の各設定がそれぞれ独立に宣言できることと、依存する設定を有効にできない組み合わせの拒否、判定の順序を確かめる。
//
//trace:checks FR-001
func TestDocumentSecurity(t *testing.T) {
	cases := []struct {
		name                              string
		src                               string
		want                              Dependabot
		wantSecretScanning                SecretScanning
		wantPrivateVulnerabilityReporting PrivateVulnerabilityReporting
		wantCodeScanningDefaultSetup      CodeScanningDefaultSetup
		// wantPath は error の先頭に付く、問題の箇所のパス。パスの直後の " (" まで照合する。
		wantPath   string
		wantReason string
	}{
		{name: "dependabot_alerts true alone is read, leaving dependabot_security_updates omitted", src: "dependabot_alerts: true\n", want: Dependabot{Alerts: new(true)}},
		{name: "dependabot_alerts false alone is read, leaving dependabot_security_updates omitted", src: "dependabot_alerts: false\n", want: Dependabot{Alerts: new(false)}},
		{name: "dependabot_security_updates true alone is read, leaving dependabot_alerts omitted", src: "dependabot_security_updates: true\n", want: Dependabot{SecurityUpdates: new(true)}},
		{name: "dependabot_security_updates false alone is read, leaving dependabot_alerts omitted", src: "dependabot_security_updates: false\n", want: Dependabot{SecurityUpdates: new(false)}},
		{name: "alerts true with updates true is read into their own fields", src: "dependabot_alerts: true\ndependabot_security_updates: true\n", want: Dependabot{Alerts: new(true), SecurityUpdates: new(true)}},
		{name: "alerts true with updates false is read into their own fields", src: "dependabot_alerts: true\ndependabot_security_updates: false\n", want: Dependabot{Alerts: new(true), SecurityUpdates: new(false)}},
		{name: "alerts false with updates false is read into their own fields", src: "dependabot_alerts: false\ndependabot_security_updates: false\n", want: Dependabot{Alerts: new(false), SecurityUpdates: new(false)}},
		{
			name:       "alerts false with updates true is rejected at security",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\n",
			wantPath:   "P",
			wantReason: "dependabot_alerts false cannot be declared with dependabot_security_updates true",
		},
		{name: "empty security is rejected", src: "{}\n", wantPath: "P", wantReason: "must not be empty"},
		{
			name:       "unknown key is rejected",
			src:        "dependabot_alerts: true\nsecret_scanning_validity_checks: true\n",
			wantPath:   "P",
			wantReason: `unknown key "secret_scanning_validity_checks"; expected dependabot_alerts, dependabot_security_updates, secret_scanning, secret_scanning_push_protection, private_vulnerability_reporting, code_scanning_default_setup`,
		},
		{
			name:                         "code_scanning_default_setup alone is read, leaving the other settings omitted",
			src:                          "code_scanning_default_setup:\n  state: not-configured\n",
			wantCodeScanningDefaultSetup: CodeScanningDefaultSetup{State: new(setting.CodeScanningDefaultSetupNotConfigured)},
		},
		{
			name:                         "code_scanning_default_setup has no combination rule with dependabot",
			src:                          "dependabot_alerts: false\ncode_scanning_default_setup:\n  state: configured\n",
			want:                         Dependabot{Alerts: new(false)},
			wantCodeScanningDefaultSetup: CodeScanningDefaultSetup{State: new(setting.CodeScanningDefaultSetupConfigured)},
		},
		{
			name:       "invalid default setup state is rejected before the dependabot combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\ncode_scanning_default_setup:\n  state: enabled\n",
			wantPath:   "P.code_scanning_default_setup.state",
			wantReason: `must be configured or not-configured; got "enabled"`,
		},
		{
			name:       "not-configured default setup state with query_suite is rejected at the default setup",
			src:        "code_scanning_default_setup:\n  state: not-configured\n  query_suite: default\n",
			wantPath:   "P.code_scanning_default_setup",
			wantReason: "state not-configured cannot be declared with languages, query_suite, or threat_model",
		},
		{
			name:       "invalid query_suite is rejected before the default setup combination",
			src:        "code_scanning_default_setup:\n  state: not-configured\n  query_suite: Extended\n",
			wantPath:   "P.code_scanning_default_setup.query_suite",
			wantReason: `must be default or extended; got "Extended"`,
		},
		{
			name:       "the dependabot combination is rejected before the default setup combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\ncode_scanning_default_setup:\n  state: not-configured\n  languages: [go]\n",
			wantPath:   "P",
			wantReason: "dependabot_alerts false cannot be declared with dependabot_security_updates true",
		},
		{name: "secret_scanning true alone is read, leaving the push protection omitted", src: "secret_scanning: true\n", wantSecretScanning: SecretScanning{Enabled: new(true)}},
		{name: "secret_scanning false alone is read, leaving the push protection omitted", src: "secret_scanning: false\n", wantSecretScanning: SecretScanning{Enabled: new(false)}},
		{name: "push protection true alone is read, leaving secret_scanning omitted", src: "secret_scanning_push_protection: true\n", wantSecretScanning: SecretScanning{PushProtection: new(true)}},
		{name: "push protection false alone is read, leaving secret_scanning omitted", src: "secret_scanning_push_protection: false\n", wantSecretScanning: SecretScanning{PushProtection: new(false)}},
		{name: "secret_scanning true with push protection true is read into their own fields", src: "secret_scanning: true\nsecret_scanning_push_protection: true\n", wantSecretScanning: SecretScanning{Enabled: new(true), PushProtection: new(true)}},
		{name: "secret_scanning true with push protection false is read into their own fields", src: "secret_scanning: true\nsecret_scanning_push_protection: false\n", wantSecretScanning: SecretScanning{Enabled: new(true), PushProtection: new(false)}},
		{name: "secret_scanning false with push protection false is read into their own fields", src: "secret_scanning: false\nsecret_scanning_push_protection: false\n", wantSecretScanning: SecretScanning{Enabled: new(false), PushProtection: new(false)}},
		{
			name:       "secret_scanning false with push protection true is rejected at security",
			src:        "secret_scanning: false\nsecret_scanning_push_protection: true\n",
			wantPath:   "P",
			wantReason: "secret_scanning false cannot be declared with secret_scanning_push_protection true",
		},
		{
			name:               "dependabot and secret scanning settings are read together",
			src:                "dependabot_alerts: true\nsecret_scanning: true\n",
			want:               Dependabot{Alerts: new(true)},
			wantSecretScanning: SecretScanning{Enabled: new(true)},
		},
		{
			name:       "invalid secret_scanning value is rejected before the dependabot combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\nsecret_scanning: yes\n",
			wantPath:   "P.secret_scanning",
			wantReason: "must be true or false",
		},
		{
			name:       "invalid push protection value is rejected before the secret scanning combination",
			src:        "secret_scanning: false\nsecret_scanning_push_protection: \"true\"\n",
			wantPath:   "P.secret_scanning_push_protection",
			wantReason: "must be true or false",
		},
		{
			name:       "dependabot combination is rejected before the secret scanning combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\nsecret_scanning: false\nsecret_scanning_push_protection: true\n",
			wantPath:   "P",
			wantReason: "dependabot_alerts false cannot be declared with dependabot_security_updates true",
		},
		{name: "private_vulnerability_reporting true alone is read", src: "private_vulnerability_reporting: true\n", wantPrivateVulnerabilityReporting: PrivateVulnerabilityReporting{Enabled: new(true)}},
		{name: "private_vulnerability_reporting false alone is read", src: "private_vulnerability_reporting: false\n", wantPrivateVulnerabilityReporting: PrivateVulnerabilityReporting{Enabled: new(false)}},
		{
			name:                              "private_vulnerability_reporting has no combination rule with secret_scanning",
			src:                               "secret_scanning: false\nprivate_vulnerability_reporting: true\n",
			wantSecretScanning:                SecretScanning{Enabled: new(false)},
			wantPrivateVulnerabilityReporting: PrivateVulnerabilityReporting{Enabled: new(true)},
		},
		{
			name:       "invalid private_vulnerability_reporting value is rejected before the dependabot combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: true\nprivate_vulnerability_reporting: yes\n",
			wantPath:   "P.private_vulnerability_reporting",
			wantReason: "must be true or false",
		},
		{
			name:       "quoted dependabot_alerts is rejected at the value before the combination",
			src:        "dependabot_alerts: \"false\"\ndependabot_security_updates: true\n",
			wantPath:   "P.dependabot_alerts",
			wantReason: "must be true or false",
		},
		{
			name:       "quoted dependabot_security_updates is rejected at the value before the combination",
			src:        "dependabot_alerts: false\ndependabot_security_updates: \"true\"\n",
			wantPath:   "P.dependabot_security_updates",
			wantReason: "must be true or false",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			var desired DesiredState
			err := doc.security(doc.root, "P", &desired)
			if tc.wantPath != "" {
				if err == nil {
					t.Fatalf("security() = %+v, want error", desired)
				}
				if !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("security() error = %q, want it to start with %q", err, tc.wantPath+" (")
				}
				if !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("security() error = %q, want it to contain %q", err, tc.wantReason)
				}
				return
			}
			if err != nil {
				t.Fatalf("security() error = %v", err)
			}
			if !reflect.DeepEqual(desired.Dependabot, tc.want) {
				t.Errorf("security() Dependabot = %+v, want %+v", desired.Dependabot, tc.want)
			}
			if !reflect.DeepEqual(desired.SecretScanning, tc.wantSecretScanning) {
				t.Errorf("security() SecretScanning = %+v, want %+v", desired.SecretScanning, tc.wantSecretScanning)
			}
			if !reflect.DeepEqual(desired.PrivateVulnerabilityReporting, tc.wantPrivateVulnerabilityReporting) {
				t.Errorf("security() PrivateVulnerabilityReporting = %+v, want %+v", desired.PrivateVulnerabilityReporting, tc.wantPrivateVulnerabilityReporting)
			}
			if !reflect.DeepEqual(desired.CodeScanningDefaultSetup, tc.wantCodeScanningDefaultSetup) {
				t.Errorf("security() CodeScanningDefaultSetup = %+v, want %+v", desired.CodeScanningDefaultSetup, tc.wantCodeScanningDefaultSetup)
			}
		})
	}
}

// TestDocumentCodeScanningDefaultSetup は、code_scanning_default_setup が4つのキーをどれも省略できるキーとして受け付けることを確かめる (YAML 設定仕様の Security)。
//
//trace:checks FR-001
func TestDocumentCodeScanningDefaultSetup(t *testing.T) {
	cases := []struct {
		name       string
		src        string
		want       CodeScanningDefaultSetup
		wantPath   string
		wantReason string
	}{
		{name: "state alone is read", src: "state: configured\n", want: CodeScanningDefaultSetup{State: new(setting.CodeScanningDefaultSetupConfigured)}},
		{name: "languages alone are read in the declared order", src: "languages: [go, actions]\n", want: CodeScanningDefaultSetup{Languages: []string{"go", "actions"}}},
		{name: "query_suite alone is read", src: "query_suite: extended\n", want: CodeScanningDefaultSetup{QuerySuite: new(setting.CodeScanningQuerySuiteExtended)}},
		{name: "threat_model alone is read", src: "threat_model: remote_and_local\n", want: CodeScanningDefaultSetup{ThreatModel: new(setting.CodeScanningThreatModelRemoteAndLocal)}},
		{
			name: "configured state with the three settings is read",
			src:  "state: configured\nlanguages: [go]\nquery_suite: default\nthreat_model: remote\n",
			want: CodeScanningDefaultSetup{State: new(setting.CodeScanningDefaultSetupConfigured), Languages: []string{"go"}, QuerySuite: new(setting.CodeScanningQuerySuiteDefault), ThreatModel: new(setting.CodeScanningThreatModelRemote)},
		},
		{name: "empty languages are rejected", src: "state: configured\nlanguages: []\n", wantPath: "P.languages", wantReason: "must not be empty"},
		{name: "invalid threat_model is rejected at its key", src: "threat_model: local\n", wantPath: "P.threat_model", wantReason: `must be remote or remote_and_local; got "local"`},
		{name: "unknown key is rejected listing the four keys", src: "runner_type: standard\n", wantReason: `unknown key "runner_type"; expected state, languages, query_suite, threat_model`},
		{name: "empty mapping is rejected", src: "{}\n", wantReason: "must not be empty"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.codeScanningDefaultSetup(doc.root, "P")
			if tc.wantReason != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantReason) {
					t.Errorf("codeScanningDefaultSetup() error = %v, want it to contain %q", err, tc.wantReason)
				}
				if tc.wantPath != "" && (err == nil || !strings.HasPrefix(err.Error(), tc.wantPath+" (")) {
					t.Errorf("codeScanningDefaultSetup() error = %v, want it to start with %q", err, tc.wantPath+" (")
				}
				return
			}
			if err != nil {
				t.Fatalf("codeScanningDefaultSetup() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("codeScanningDefaultSetup() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDocumentLanguagesValue は、解析する言語の要素の規則を確かめる。要素の規則は patterns_allowed と同じで、空の一覧と重複を拒否し、言語の名前は検証しない (YAML 設定仕様の Security)。
//
//trace:checks FR-001
func TestDocumentLanguagesValue(t *testing.T) {
	cases := []struct {
		name     string
		src      string
		want     []string
		wantPath string
		wantErr  string
	}{
		{name: "languages are read in the declared order", src: "[go, actions]\n", want: []string{"go", "actions"}},
		{name: "a language outside GitHub's list is accepted", src: "[rust]\n", want: []string{"rust"}},
		{name: "an empty sequence is rejected", src: "[]\n", wantPath: "v", wantErr: "must not be empty"},
		{name: "a scalar is rejected as not a sequence", src: "go\n", wantPath: "v", wantErr: "must be a sequence"},
		{name: "a non-string element is rejected", src: "[1]\n", wantPath: "v[0]", wantErr: "must be a string"},
		{name: "a null element is rejected", src: "[null]\n", wantPath: "v[0]", wantErr: "must not be null"},
		{name: "an empty string is rejected", src: "[\"\"]\n", wantPath: "v[0]", wantErr: "must not be empty or have leading or trailing whitespace"},
		{name: "leading whitespace is rejected", src: "[\" go\"]\n", wantPath: "v[0]", wantErr: "must not be empty or have leading or trailing whitespace"},
		{name: "a duplicate language is rejected pointing at the first one", src: "[go, actions, go]\n", wantPath: "v[2]", wantErr: `duplicate language "go"; same as v[0]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := decodeSnippet(t, tc.src)
			got, err := doc.languagesValue(doc.root, "v")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.HasPrefix(err.Error(), tc.wantPath+" (") {
					t.Errorf("languagesValue() error = %v, want it to start with %q and contain %q", err, tc.wantPath+" (", tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("languagesValue() error = %v", err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("languagesValue() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestDeclaresSettingsUnderNotConfiguredState は、state: not-configured と状態の下位の設定のどれかの組だけを拒否の対象とする規則を確かめる。
// 拒否されないケースは、拒否される宣言の条件を 1 つだけ変えて作る。
func TestDeclaresSettingsUnderNotConfiguredState(t *testing.T) {
	notConfigured, configured := setting.CodeScanningDefaultSetupNotConfigured, setting.CodeScanningDefaultSetupConfigured
	cases := []struct {
		name  string
		setup CodeScanningDefaultSetup
		want  bool
	}{
		{name: "not-configured with languages is rejected", setup: CodeScanningDefaultSetup{State: &notConfigured, Languages: []string{"go"}}, want: true},
		{name: "not-configured with query_suite is rejected", setup: CodeScanningDefaultSetup{State: &notConfigured, QuerySuite: new(setting.CodeScanningQuerySuiteDefault)}, want: true},
		{name: "not-configured with threat_model is rejected", setup: CodeScanningDefaultSetup{State: &notConfigured, ThreatModel: new(setting.CodeScanningThreatModelRemote)}, want: true},
		{name: "not-configured alone is accepted", setup: CodeScanningDefaultSetup{State: &notConfigured}, want: false},
		{name: "configured with the three settings is accepted", setup: CodeScanningDefaultSetup{State: &configured, Languages: []string{"go"}, QuerySuite: new(setting.CodeScanningQuerySuiteDefault), ThreatModel: new(setting.CodeScanningThreatModelRemote)}, want: false},
		{name: "the three settings without state are accepted", setup: CodeScanningDefaultSetup{Languages: []string{"go"}}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := declaresSettingsUnderNotConfiguredState(DesiredState{CodeScanningDefaultSetup: tc.setup}); got != tc.want {
				t.Errorf("declaresSettingsUnderNotConfiguredState(%+v) = %t, want %t", tc.setup, got, tc.want)
			}
		})
	}
}

// TestDisablesPrerequisiteOfEnabled は、前提の設定を false、依存する設定を有効と宣言した組だけを拒否の対象とする規則を確かめる。
// 拒否されないケースは、拒否される宣言 (前提の設定が false、依存する設定が true) の条件を 1 つだけ変えて作る。
func TestDisablesPrerequisiteOfEnabled(t *testing.T) {
	on, off := true, false
	dependabot := settingdef.Dependency{
		Prerequisite: setting.DependabotAlerts, Dependent: setting.DependabotSecurityUpdates, DisabledDependent: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled),
	}
	secretScanning := settingdef.Dependency{Prerequisite: setting.SecretScanningEnabled, Dependent: setting.RepositoryPushProtection, DisabledDependent: setting.BoolValue(false)}
	cases := []struct {
		name       string
		desired    DesiredState
		dependency settingdef.Dependency
		want       bool
	}{
		{name: "disabled alerts with enabled security updates is rejected", desired: DesiredState{Dependabot: Dependabot{Alerts: &off, SecurityUpdates: &on}}, dependency: dependabot, want: true},
		{name: "disabled secret scanning with enabled push protection is rejected", desired: DesiredState{SecretScanning: SecretScanning{Enabled: &off, PushProtection: &on}}, dependency: secretScanning, want: true},
		{name: "omitted prerequisite is not rejected", desired: DesiredState{Dependabot: Dependabot{SecurityUpdates: &on}}, dependency: dependabot},
		{name: "enabled prerequisite is not rejected", desired: DesiredState{Dependabot: Dependabot{Alerts: &on, SecurityUpdates: &on}}, dependency: dependabot},
		{name: "omitted dependent is not rejected", desired: DesiredState{Dependabot: Dependabot{Alerts: &off}}, dependency: dependabot},
		{name: "disabled dependent is not rejected", desired: DesiredState{Dependabot: Dependabot{Alerts: &off, SecurityUpdates: &off}}, dependency: dependabot},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := disablesPrerequisiteOfEnabled(tc.desired, tc.dependency); got != tc.want {
				t.Errorf("disablesPrerequisiteOfEnabled() = %t, want %t", got, tc.want)
			}
		})
	}
}
