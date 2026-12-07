package github

import (
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestOIDCSubject_RecordSettings は、観測した3項目を落とさずに渡し、観測不能を同じ理由のまま渡すことを確かめる。
//
//trace:checks FR-004 QR-002
func TestOIDCSubject_RecordSettings(t *testing.T) {
	t.Run("observation keeps all three items", func(t *testing.T) {
		customization := setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}, UseImmutableSubject: new(true)}
		got := recordedSettings(setting.AreaOIDCSubject, oidcSubject{Customization: observation.Observed(customization)})[setting.OIDCSubject]
		if want := observation.Observed(setting.OIDCSubjectCustomizationValue(customization)); !reflect.DeepEqual(got, want) {
			t.Errorf("recordSettings() %s = %+v, want %+v", setting.OIDCSubject, got, want)
		}
	})
	t.Run("not returned stays unavailable for the same reason", func(t *testing.T) {
		observed := oidcSubject{Customization: observation.Unavailable[setting.OIDCSubjectCustomization](observation.UnverifiableNotReturned)}
		got := recordedSettings(setting.AreaOIDCSubject, observed)[setting.OIDCSubject]
		if want := observation.Unavailable[setting.Value](observation.UnverifiableNotReturned); !reflect.DeepEqual(got, want) {
			t.Errorf("recordSettings() %s = %+v, want %+v", setting.OIDCSubject, got, want)
		}
	})
}

// 成功のケースは、nil と長さ 0 の並びを区別しないため、key の並びを slices.Equal で比べる。
//
//trace:checks FR-004 QR-002
func TestDecodeOIDCSubject(t *testing.T) {
	successes := []struct {
		name string
		body string
		want setting.OIDCSubjectCustomization
	}{
		{
			name: "default customization has no claim keys",
			body: `{"use_default": true, "use_immutable_subject": false, "sub_claim_prefix": "repo:owner/repo"}`,
			want: setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(false)},
		},
		{
			name: "claim keys are read in the returned order",
			body: `{"use_default": false, "include_claim_keys": ["repo", "context", "job_workflow_ref"], "use_immutable_subject": false}`,
			want: setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context", "job_workflow_ref"}, UseImmutableSubject: new(false)},
		},
		{
			name: "missing claim keys without the default is the empty sequence",
			body: `{"use_default": false, "use_immutable_subject": false}`,
			want: setting.OIDCSubjectCustomization{UseImmutableSubject: new(false)},
		},
		{
			name: "null claim keys without the default is the empty sequence",
			body: `{"use_default": false, "include_claim_keys": null, "use_immutable_subject": false}`,
			want: setting.OIDCSubjectCustomization{UseImmutableSubject: new(false)},
		},
		{
			name: "claim keys returned with the default are not held",
			body: `{"use_default": true, "include_claim_keys": ["repo"], "use_immutable_subject": false}`,
			want: setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(false)},
		},
		{
			name: "immutable subject is read as observed",
			body: `{"use_default": true, "use_immutable_subject": true}`,
			want: setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(true)},
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			observed, err := decodeOIDCSubject([]byte(tc.body))
			if err != nil {
				t.Fatalf("decodeOIDCSubject() error = %v", err)
			}
			got, ok := observed.Value()
			if !ok || got.UseDefault != tc.want.UseDefault || *got.UseImmutableSubject != *tc.want.UseImmutableSubject || !slices.Equal(got.IncludeClaimKeys, tc.want.IncludeClaimKeys) {
				t.Errorf("decodeOIDCSubject() = %+v, want observed %+v", observed, tc.want)
			}
		})
	}

	t.Run("missing use_immutable_subject makes the customization unavailable as not returned", func(t *testing.T) {
		got, err := decodeOIDCSubject([]byte(`{"use_default": false, "include_claim_keys": ["repo"]}`))
		if err != nil {
			t.Fatalf("decodeOIDCSubject() error = %v", err)
		}
		if want := observation.Unavailable[setting.OIDCSubjectCustomization](observation.UnverifiableNotReturned); !reflect.DeepEqual(got, want) {
			t.Errorf("decodeOIDCSubject() = %+v, want %+v", got, want)
		}
	})

	failures := []struct {
		name        string
		body        string
		errContains string
	}{
		{name: "null use_immutable_subject is unexpected response", body: `{"use_default": true, "use_immutable_subject": null}`, errContains: "unsupported value: use_immutable_subject"},
		{name: "null use_default is unexpected response", body: `{"use_default": null, "use_immutable_subject": false}`, errContains: "unsupported value: use_default"},
		{name: "missing use_default is unexpected response even without use_immutable_subject", body: `{}`, errContains: "missing fields: use_default"},
		{name: "non-string claim key is unexpected response", body: `{"use_default": false, "include_claim_keys": ["repo", 1], "use_immutable_subject": false}`},
		// 取得契約に適合しない部分を含む応答は、省略を許された値の欠落があっても観測不能にしない (GitHub API 通信の設計の取得契約)
		{name: "null claim key is unexpected response even without use_immutable_subject", body: `{"use_default": false, "include_claim_keys": ["repo", null]}`, errContains: "include_claim_keys"}}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeOIDCSubject([]byte(tc.body))
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeOIDCSubject() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			if !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("decodeOIDCSubject() error = %q, want it to contain %q", err, tc.errContains)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestObserveOIDCSubject(t *testing.T) {
	cases := []struct {
		name           string
		repositoryBody string
	}{
		{name: "public repository reads the oidc subject", repositoryBody: repositoryBody},
		{name: "private repository reads the oidc subject", repositoryBody: privateRepositoryBody},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				"GET " + repositoryPath:  githubtest.OK(tc.repositoryBody),
				"GET " + oidcSubjectPath: githubtest.OK(githubtest.OIDCSubjectBody{IncludeClaimKeys: []string{"repo", "context"}, UseImmutableSubject: true}.JSON()),
			}))
			c := New(testToken, WithBaseURL(s.URL()))

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaOIDCSubject))
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			want := oidcSubject{Customization: observation.Observed(setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}, UseImmutableSubject: new(true)})}
			if got, want := settingsOfArea(observed, setting.AreaOIDCSubject), recordedSettings(setting.AreaOIDCSubject, want); !reflect.DeepEqual(got, want) {
				t.Errorf("Observe() oidc subject = %+v, want %+v", got, want)
			}
			wantLines := []string{"GET " + repositoryPath, "GET " + oidcSubjectPath}
			if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
				t.Errorf("requests = %q, want %q", got, wantLines)
			}
		})
	}

	failures := []struct {
		name     string
		response githubtest.Response
		want     error
	}{
		{name: "301 is redirect", response: githubtest.Response{Status: http.StatusMovedPermanently}, want: observation.ErrRedirect},
		{name: "missing use_default is unexpected response", response: githubtest.OK(`{"use_immutable_subject": false}`), want: observation.ErrUnexpectedResponse},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				"GET " + repositoryPath:  githubtest.OK(repositoryBody),
				"GET " + oidcSubjectPath: tc.response,
			}))
			c := New(testToken, WithBaseURL(s.URL()))

			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaOIDCSubject))
			const wantFetch = "fetch oidc subject owner/repo"
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), wantFetch) {
				t.Fatalf("Observe() error = %v, want %v from %s", err, tc.want, wantFetch)
			}
			if !reflect.DeepEqual(observed, observation.Result{}) {
				t.Errorf("Observe() = %+v, want the zero value", observed)
			}
		})
	}
}

// TestObserveOIDCSubjectNotReturned は、use_immutable_subject が返らなかった観測が、subject のカスタマイズだけを観測不能にし、
// 後続の設定の領域の観測を続けることを確かめる。
//
//trace:checks FR-004 QR-002
func TestObserveOIDCSubjectNotReturned(t *testing.T) {
	s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET " + repositoryPath:          githubtest.OK(repositoryBody),
		"GET " + oidcSubjectPath:         githubtest.OK(`{"use_default": true}`),
		"GET " + repositoryVariablesPath: githubtest.OK(githubtest.VariablesBody{}.JSON()),
	}))
	c := New(testToken, WithBaseURL(s.URL()))

	observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaOIDCSubject, setting.AreaRepositoryVariables))
	if err != nil {
		t.Fatalf("Observe() error = %v", err)
	}
	want := oidcSubject{Customization: observation.Unavailable[setting.OIDCSubjectCustomization](observation.UnverifiableNotReturned)}
	if got, want := settingsOfArea(observed, setting.AreaOIDCSubject), recordedSettings(setting.AreaOIDCSubject, want); !reflect.DeepEqual(got, want) {
		t.Errorf("Observe() oidc subject = %+v, want %+v", got, want)
	}
	wantLines := []string{"GET " + repositoryPath, "GET " + oidcSubjectPath, "GET " + repositoryVariablesPath}
	if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
		t.Errorf("requests = %q, want %q", got, wantLines)
	}
}

// TestObserveOIDCSubjectOrder は、OIDC subject の領域が、渡した並びによらず、保持期間のあと、Repository Variables の前に読まれることを確かめる。
//
//trace:checks FR-004 QR-002
func TestObserveOIDCSubjectOrder(t *testing.T) {
	s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
		"GET " + repositoryPath:          githubtest.OK(repositoryBody),
		"GET " + retentionPath:           githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 90}.JSON()),
		"GET " + oidcSubjectPath:         githubtest.OK(githubtest.OIDCSubjectBody{UseDefault: true}.JSON()),
		"GET " + repositoryVariablesPath: githubtest.OK(githubtest.VariablesBody{}.JSON()),
	}))
	c := New(testToken, WithBaseURL(s.URL()))

	_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"),
		observation.ScopeOf(nil).WithAreas(setting.AreaRepositoryVariables, setting.AreaOIDCSubject, setting.AreaRetention))
	if err != nil {
		t.Fatalf("Observe() error = %v", err)
	}
	wantLines := []string{"GET " + repositoryPath, "GET " + retentionPath, "GET " + oidcSubjectPath, "GET " + repositoryVariablesPath}
	if got := s.RequestLines(); !reflect.DeepEqual(got, wantLines) {
		t.Errorf("requests = %q, want %q", got, wantLines)
	}
}
