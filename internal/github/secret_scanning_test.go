package github

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 FR-005
func TestSecretScanning_RecordSettings(t *testing.T) {
	private := observation.Unavailable[bool](observation.RepositoryVisibility(repository.VisibilityPrivate))
	cases := []struct {
		name     string
		observed secretScanning
		key      setting.Key
		want     observation.SettingObservation[setting.Value]
	}{
		{
			name:     "secret_scanning returns its own observed value",
			observed: secretScanning{Enabled: observation.Observed(true), PushProtection: observation.Observed(false)},
			key:      setting.SecretScanningEnabled,
			want:     observation.Observed(setting.BoolValue(true)),
		},
		{
			name:     "push protection returns its own observed value",
			observed: secretScanning{Enabled: observation.Observed(true), PushProtection: observation.Observed(false)},
			key:      setting.RepositoryPushProtection,
			want:     observation.Observed(setting.BoolValue(false)),
		},
		{
			name:     "secret_scanning on a private repository keeps the unavailable reason",
			observed: secretScanning{Enabled: private, PushProtection: private},
			key:      setting.SecretScanningEnabled,
			want:     observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)),
		},
		{
			name:     "push protection on a private repository keeps the unavailable reason",
			observed: secretScanning{Enabled: private, PushProtection: private},
			key:      setting.RepositoryPushProtection,
			want:     observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := recordedSettings(setting.AreaSecretScanning, tc.observed)[tc.key]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("recordSettings() %s = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodeSecretScanning(t *testing.T) {
	successes := []struct {
		name                string
		private             bool
		securityAndAnalysis json.RawMessage
		want                secretScanning
	}{
		{
			name:                "public enabled secret scanning and disabled push protection are observed, ignoring the items reco does not read",
			securityAndAnalysis: json.RawMessage(repositorySecurityAndAnalysis),
			want:                secretScanning{Enabled: observation.Observed(true), PushProtection: observation.Observed(false)},
		},
		{
			name:                "public disabled secret scanning and enabled push protection are observed",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": "disabled"}, "secret_scanning_push_protection": {"status": "enabled"}}`),
			want:                secretScanning{Enabled: observation.Observed(false), PushProtection: observation.Observed(true)},
		},
		{
			name:    "private without security_and_analysis is unavailable for the private repository",
			private: true,
			want:    secretScanning{Enabled: observation.Unavailable[bool](observation.RepositoryVisibility(repository.VisibilityPrivate)), PushProtection: observation.Unavailable[bool](observation.RepositoryVisibility(repository.VisibilityPrivate))},
		},
		{
			name:                "private with values is unavailable without reading them",
			private:             true,
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": "enabled"}, "secret_scanning_push_protection": {"status": "enabled"}}`),
			want:                secretScanning{Enabled: observation.Unavailable[bool](observation.RepositoryVisibility(repository.VisibilityPrivate)), PushProtection: observation.Unavailable[bool](observation.RepositoryVisibility(repository.VisibilityPrivate))},
		},
		{
			// 二つは別々に判定し、片方が知らない値でも、もう片方は観測値を持つ
			name:                "public unknown secret scanning status makes only secret scanning unavailable as an unknown value",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": "on"}, "secret_scanning_push_protection": {"status": "enabled"}}`),
			want:                secretScanning{Enabled: observation.Unavailable[bool](observation.UnverifiableUnknownValue), PushProtection: observation.Observed(true)},
		},
		{
			name:                "public unknown push protection status makes only push protection unavailable as an unknown value",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": "disabled"}, "secret_scanning_push_protection": {"status": "Enabled"}}`),
			want:                secretScanning{Enabled: observation.Observed(false), PushProtection: observation.Unavailable[bool](observation.UnverifiableUnknownValue)},
		},
		{
			name:                "public missing secret_scanning item makes only secret scanning not returned",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning_push_protection": {"status": "enabled"}}`),
			want:                secretScanning{Enabled: observation.Unavailable[bool](observation.UnverifiableNotReturned), PushProtection: observation.Observed(true)},
		},
		{
			name:                "public secret_scanning without status makes only secret scanning not returned",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {}, "secret_scanning_push_protection": {"status": "enabled"}}`),
			want:                secretScanning{Enabled: observation.Unavailable[bool](observation.UnverifiableNotReturned), PushProtection: observation.Observed(true)},
		},
		{
			name:                "public missing push protection item makes only push protection not returned",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": "disabled"}}`),
			want:                secretScanning{Enabled: observation.Observed(false), PushProtection: observation.Unavailable[bool](observation.UnverifiableNotReturned)},
		},
		{
			name:                "public empty security_and_analysis makes both not returned",
			securityAndAnalysis: json.RawMessage(`{}`),
			want:                secretScanning{Enabled: observation.Unavailable[bool](observation.UnverifiableNotReturned), PushProtection: observation.Unavailable[bool](observation.UnverifiableNotReturned)},
		},
		{
			name:                "public unknown secret scanning status with a missing push protection item keeps each reason",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": "on"}}`),
			want:                secretScanning{Enabled: observation.Unavailable[bool](observation.UnverifiableUnknownValue), PushProtection: observation.Unavailable[bool](observation.UnverifiableNotReturned)},
		},
		{
			// 公開範囲の判定が先に打ち切るため、知らない値も読まず、理由はリポジトリが非公開であること
			name:                "private with unknown statuses is unavailable for the private repository",
			private:             true,
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": "on"}, "secret_scanning_push_protection": {"status": "on"}}`),
			want:                secretScanning{Enabled: observation.Unavailable[bool](observation.RepositoryVisibility(repository.VisibilityPrivate)), PushProtection: observation.Unavailable[bool](observation.RepositoryVisibility(repository.VisibilityPrivate))},
		},
		{
			name:                "private with a non-object security_and_analysis is unavailable without interpreting it",
			private:             true,
			securityAndAnalysis: json.RawMessage(`"text"`),
			want:                secretScanning{Enabled: observation.Unavailable[bool](observation.RepositoryVisibility(repository.VisibilityPrivate)), PushProtection: observation.Unavailable[bool](observation.RepositoryVisibility(repository.VisibilityPrivate))},
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeSecretScanning(tc.private, tc.securityAndAnalysis)
			if err != nil {
				t.Fatalf("decodeSecretScanning() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("decodeSecretScanning() = %+v, want %+v", got, tc.want)
			}
		})
	}

	failures := []struct {
		name                string
		securityAndAnalysis json.RawMessage
		errContains         string
	}{
		{name: "public without security_and_analysis is unexpected response", errContains: "missing fields: security_and_analysis"},
		{name: "public null security_and_analysis is unexpected response", securityAndAnalysis: json.RawMessage(`null`), errContains: "unsupported value: security_and_analysis"},
		{
			name:                "public null secret scanning item is unexpected response",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": null, "secret_scanning_push_protection": {"status": "enabled"}}`),
			errContains:         "unsupported value: security_and_analysis.secret_scanning",
		},
		{
			name:                "public null secret scanning status is unexpected response",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": null}, "secret_scanning_push_protection": {"status": "enabled"}}`),
			errContains:         "unsupported value: security_and_analysis.secret_scanning.status",
		},
		{
			name:                "public null push protection item is unexpected response",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": "enabled"}, "secret_scanning_push_protection": null}`),
			errContains:         "unsupported value: security_and_analysis.secret_scanning_push_protection",
		},
		{
			name:                "public null push protection status is unexpected response",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": "enabled"}, "secret_scanning_push_protection": {"status": null}}`),
			errContains:         "unsupported value: security_and_analysis.secret_scanning_push_protection.status",
		},
		{
			// 知らない値でも、もう一方の項目が取得契約に適合しなければ観測を続けない
			name:                "public unknown secret scanning status with a null push protection status is unexpected response",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": "on"}, "secret_scanning_push_protection": {"status": null}}`),
			errContains:         "unsupported value: security_and_analysis.secret_scanning_push_protection.status",
		},
		{
			name:                "public non-object secret scanning item is unexpected response",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": "enabled"}`),
		},
		{
			name:                "public non-string push protection status is unexpected response",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning_push_protection": {"status": true}}`),
		},
		{
			name:                "public non-string secret scanning status is unexpected response",
			securityAndAnalysis: json.RawMessage(`{"secret_scanning": {"status": 1}, "secret_scanning_push_protection": {"status": "enabled"}}`),
		},
		{name: "public non-object security_and_analysis is unexpected response", securityAndAnalysis: json.RawMessage(`[]`)},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeSecretScanning(false, tc.securityAndAnalysis)
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeSecretScanning() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			if !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("decodeSecretScanning() error = %q, want it to contain %q", err, tc.errContains)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestObserveSecretScanning(t *testing.T) {
	t.Run("public repository is observed from the repository response alone", func(t *testing.T) {
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath: githubtest.OK(repositoryBody),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaSecretScanning))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		want := secretScanning{Enabled: observation.Observed(true), PushProtection: observation.Observed(false)}
		if got, want := settingsOfArea(observed, setting.AreaSecretScanning), recordedSettings(setting.AreaSecretScanning, want); !reflect.DeepEqual(got, want) {
			t.Errorf("Observe() secret scanning = %+v, want %+v", got, want)
		}
		wantLines := []string{"GET " + repositoryPath}
		if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("requests = %q, want %q", got, wantLines)
		}
	})

	t.Run("private repository is unavailable for the private repository", func(t *testing.T) {
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath: githubtest.OK(privateRepositoryBody),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaSecretScanning))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		want := secretScanning{Enabled: observation.Unavailable[bool](observation.RepositoryVisibility(repository.VisibilityPrivate)), PushProtection: observation.Unavailable[bool](observation.RepositoryVisibility(repository.VisibilityPrivate))}
		if got, want := settingsOfArea(observed, setting.AreaSecretScanning), recordedSettings(setting.AreaSecretScanning, want); !reflect.DeepEqual(got, want) {
			t.Errorf("Observe() secret scanning = %+v, want %+v", got, want)
		}
	})

	// 公開リポジトリで、マージ関連のフィールドは返るが security_and_analysis だけを欠く応答。権限の足りない場合を想定した形で、実際の応答は確かめていない
	const publicWithoutSecurityAndAnalysis = `{"id": 1296269, "allow_auto_merge": true, "delete_branch_on_merge": false, "allow_squash_merge": true, "allow_merge_commit": false, "allow_rebase_merge": true, "allow_update_branch": false, "squash_merge_commit_title": "COMMIT_OR_PR_TITLE", "squash_merge_commit_message": "COMMIT_MESSAGES", "merge_commit_title": "MERGE_MESSAGE", "merge_commit_message": "PR_TITLE", "has_issues": true, "has_projects": true, "has_wiki": true, "web_commit_signoff_required": false, "description": null, "homepage": null, "default_branch": "main", "archived": false, "private": false, "permissions": {"admin": true}}`

	t.Run("public repository without security_and_analysis fails before the other read requests", func(t *testing.T) {
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath: githubtest.OK(publicWithoutSecurityAndAnalysis),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaDependabot, setting.AreaSecretScanning))
		if !errors.Is(err, observation.ErrUnexpectedResponse) {
			t.Fatalf("Observe() error = %v, want %v", err, observation.ErrUnexpectedResponse)
		}
		if want := "fetch repository owner/repo"; !strings.Contains(err.Error(), want) {
			t.Errorf("Observe() error = %q, want it to contain %q", err, want)
		}
		if !reflect.DeepEqual(observed, observation.Result{}) {
			t.Errorf("Observe() = %+v, want the zero value", observed)
		}
		wantLines := []string{"GET " + repositoryPath}
		if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
			t.Errorf("requests = %q, want %q", got, wantLines)
		}
	})

	t.Run("observation without the secret scanning area ignores missing security_and_analysis", func(t *testing.T) {
		s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
			"GET " + repositoryPath: githubtest.OK(publicWithoutSecurityAndAnalysis),
		}))
		c := New(testToken, WithBaseURL(s.URL()))

		observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil))
		if err != nil {
			t.Fatalf("Observe() error = %v", err)
		}
		assertPanics(t, func() { observed.Setting(setting.RepositorySettingUnit(setting.SecretScanningEnabled)) })
	})
}
