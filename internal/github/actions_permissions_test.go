package github

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

//trace:checks FR-004 QR-002
func TestActionsPermissions_RecordSettings(t *testing.T) {
	// 観測値の選択方式の許可条件は、応答の並びと重複のまま運ばれることを確かめるため、順不同で重複を含める。
	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"b/*", "a/*", "b/*"}}
	byActions := observation.UpperSettingState(setting.ActionsEnabled)
	disabled := actionsPermissions{
		AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](byActions),
		SHAPinningRequired: observation.Unavailable[bool](byActions),
		SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](byActions),
	}
	cases := []struct {
		name     string
		observed actionsPermissions
		key      setting.Key
		want     observation.SettingObservation[setting.Value]
	}{
		{
			name: "enabled returns true observed for enabled actions",
			observed: actionsPermissions{
				Enabled: true, AllowedActions: observation.Observed(setting.AllowedActionsAll), SHAPinningRequired: observation.Observed(false),
				SelectedActions: observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.AllowedActions)),
			},
			key:  setting.ActionsEnabled,
			want: observation.Observed(setting.BoolValue(true)),
		},
		{
			name:     "enabled returns false observed, not unavailable, for disabled actions",
			observed: disabled,
			key:      setting.ActionsEnabled,
			want:     observation.Observed(setting.BoolValue(false)),
		},
		{
			name: "allowed_actions returns the observed policy",
			observed: actionsPermissions{
				Enabled: true, AllowedActions: observation.Observed(setting.AllowedActionsLocalOnly), SHAPinningRequired: observation.Observed(false),
				SelectedActions: observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.AllowedActions)),
			},
			key:  setting.AllowedActions,
			want: observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly)),
		},
		{
			name:     "allowed_actions keeps the unavailable reason",
			observed: disabled,
			key:      setting.AllowedActions,
			want:     observation.Unavailable[setting.Value](byActions),
		},
		{
			name: "sha_pinning_required returns the observed value",
			observed: actionsPermissions{
				Enabled: true, AllowedActions: observation.Observed(setting.AllowedActionsAll), SHAPinningRequired: observation.Observed(true),
				SelectedActions: observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.AllowedActions)),
			},
			key:  setting.SHAPinningRequired,
			want: observation.Observed(setting.BoolValue(true)),
		},
		{
			name:     "sha_pinning_required keeps the unavailable reason",
			observed: disabled,
			key:      setting.SHAPinningRequired,
			want:     observation.Unavailable[setting.Value](byActions),
		},
		{
			name: "selected_actions returns the observed criteria as is",
			observed: actionsPermissions{
				Enabled: true, AllowedActions: observation.Observed(setting.AllowedActionsSelected), SHAPinningRequired: observation.Observed(false),
				SelectedActions: observation.Observed(criteria),
			},
			key:  setting.SelectedActions,
			want: observation.Observed(setting.SelectedActionsCriteriaValue(criteria)),
		},
		{
			name: "selected_actions keeps the unavailable reason",
			observed: actionsPermissions{
				Enabled: true, AllowedActions: observation.Observed(setting.AllowedActionsAll), SHAPinningRequired: observation.Observed(false),
				SelectedActions: observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.AllowedActions)),
			},
			key:  setting.SelectedActions,
			want: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.AllowedActions)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := recordedSettings(setting.AreaActionsPermissions, tc.observed)[tc.key]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("recordSettings() %s = %+v, want %+v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodeActionsPermissions(t *testing.T) {
	successes := []struct {
		name string
		body string
		want actionsPermissions
	}{
		{
			name: "enabled selected with sha pinning required is read",
			body: actionsPermissionsBody("selected"),
			want: actionsPermissions{Enabled: true, AllowedActions: observation.Observed(setting.AllowedActionsSelected), SHAPinningRequired: observation.Observed(true)},
		},
		{
			name: "enabled all without sha pinning required is read",
			body: `{"enabled": true, "allowed_actions": "all", "sha_pinning_required": false}`,
			want: actionsPermissions{Enabled: true, AllowedActions: observation.Observed(setting.AllowedActionsAll), SHAPinningRequired: observation.Observed(false)},
		},
		{
			name: "disabled makes the policy and sha pinning unavailable",
			body: actionsDisabledBody,
			want: actionsPermissions{
				AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UpperSettingState(setting.ActionsEnabled)),
				SHAPinningRequired: observation.Unavailable[bool](observation.UpperSettingState(setting.ActionsEnabled)),
			},
		},
		{
			// 無効の判定が先に打ち切るため、知らない値も読まず、理由は Actions が無効であること
			name: "disabled ignores an included unknown allowed_actions",
			body: `{"enabled": false, "allowed_actions": "none", "sha_pinning_required": false}`,
			want: actionsPermissions{
				AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UpperSettingState(setting.ActionsEnabled)),
				SHAPinningRequired: observation.Unavailable[bool](observation.UpperSettingState(setting.ActionsEnabled)),
			},
		},
		{
			// sha_pinning_required は Actions の有効状態だけを取得条件とするため、ポリシーが知らない値でも観測値を持つ
			name: "enabled with an unknown allowed_actions makes only the policy unavailable as an unknown value",
			body: `{"enabled": true, "allowed_actions": "none", "sha_pinning_required": true}`,
			want: actionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableUnknownValue),
				SHAPinningRequired: observation.Observed(true),
			},
		},
		{
			name: "enabled without allowed_actions makes only the policy unavailable as not returned",
			body: `{"enabled": true, "sha_pinning_required": false}`,
			want: actionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableNotReturned),
				SHAPinningRequired: observation.Observed(false),
			},
		},
		{
			name: "enabled without sha_pinning_required makes only sha pinning unavailable as not returned",
			body: `{"enabled": true, "allowed_actions": "all"}`,
			want: actionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Observed(setting.AllowedActionsAll),
				SHAPinningRequired: observation.Unavailable[bool](observation.UnverifiableNotReturned),
			},
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeActionsPermissions([]byte(tc.body))
			if err != nil {
				t.Fatalf("decodeActionsPermissions() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("decodeActionsPermissions() = %+v, want %+v", got, tc.want)
			}
		})
	}

	failures := []struct {
		name        string
		body        string
		errContains []string
	}{
		{
			name:        "missing enabled is unexpected response",
			body:        `{"allowed_actions": "all", "sha_pinning_required": false}`,
			errContains: []string{"missing fields: enabled"},
		},
		{
			name:        "null enabled is unexpected response",
			body:        `{"enabled": null, "allowed_actions": "all", "sha_pinning_required": false}`,
			errContains: []string{"unsupported value: enabled"},
		},
		{
			// encoding/json は大文字と小文字だけが違うキーも enabled に読み、後の null が勝つ
			name:        "null enabled under a key differing only in case is unexpected response",
			body:        `{"enabled": true, "Enabled": null, "allowed_actions": "all", "sha_pinning_required": false}`,
			errContains: []string{"unsupported value: enabled"},
		},
		{
			name:        "enabled with a null sha_pinning_required is unexpected response",
			body:        `{"enabled": true, "allowed_actions": "all", "sha_pinning_required": null}`,
			errContains: []string{"sha_pinning_required"},
		},
		{
			name:        "enabled with a non-string allowed_actions is unexpected response",
			body:        `{"enabled": true, "allowed_actions": 1, "sha_pinning_required": false}`,
			errContains: []string{"allowed_actions"},
		},
		{name: "non-JSON body is unexpected response", body: `<html>`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeActionsPermissions([]byte(tc.body))
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeActionsPermissions() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			for _, s := range tc.errContains {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("decodeActionsPermissions() error = %q, want it to contain %q", err, s)
				}
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestSelectedActionsUnavailability(t *testing.T) {
	cases := []struct {
		name            string
		allowed         observation.SettingObservation[setting.AllowedActionsPolicy]
		wantReason      observation.UnavailableReason
		wantUnavailable bool
	}{
		{
			name:            "disabled keeps the reason of the policy",
			allowed:         observation.Unavailable[setting.AllowedActionsPolicy](observation.UpperSettingState(setting.ActionsEnabled)),
			wantReason:      observation.UpperSettingState(setting.ActionsEnabled),
			wantUnavailable: true,
		},
		{
			// ポリシーが selected かを判断できないため、取得を送らず、ポリシーと同じ理由にする
			name:            "unknown policy keeps the reason of the policy",
			allowed:         observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableUnknownValue),
			wantReason:      observation.UnverifiableUnknownValue,
			wantUnavailable: true,
		},
		{name: "all leaves selected_actions not in use", allowed: observation.Observed(setting.AllowedActionsAll), wantReason: observation.UpperSettingState(setting.AllowedActions), wantUnavailable: true},
		{name: "local_only leaves selected_actions not in use", allowed: observation.Observed(setting.AllowedActionsLocalOnly), wantReason: observation.UpperSettingState(setting.AllowedActions), wantUnavailable: true},
		{name: "selected is fetched", allowed: observation.Observed(setting.AllowedActionsSelected)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason, unavailable := selectedActionsUnavailability(tc.allowed)
			if reason != tc.wantReason || unavailable != tc.wantUnavailable {
				t.Errorf("selectedActionsUnavailability() = (%v, %t), want (%v, %t)", reason, unavailable, tc.wantReason, tc.wantUnavailable)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestDecodeSelectedActions(t *testing.T) {
	notReturned := observation.Unavailable[setting.SelectedActionsCriteria](observation.UnverifiableNotReturned)
	successes := []struct {
		name string
		body string
		want observation.SettingObservation[setting.SelectedActionsCriteria]
	}{
		{
			name: "three fields are read keeping the pattern order",
			body: selectedActionsBody,
			want: observation.Observed(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, VerifiedAllowed: false, PatternsAllowed: []string{"z/*", "a/*"}}),
		},
		{
			name: "empty patterns are an observed empty set",
			body: `{"github_owned_allowed": false, "verified_allowed": true, "patterns_allowed": []}`,
			want: observation.Observed(setting.SelectedActionsCriteria{GitHubOwnedAllowed: false, VerifiedAllowed: true, PatternsAllowed: []string{}}),
		},
		{
			name: "missing github_owned_allowed makes the criteria unavailable as not returned",
			body: `{"verified_allowed": false, "patterns_allowed": []}`,
			want: notReturned,
		},
		{
			name: "missing verified_allowed makes the criteria unavailable as not returned",
			body: `{"github_owned_allowed": true, "patterns_allowed": []}`,
			want: notReturned,
		},
		{
			name: "missing patterns_allowed makes the criteria unavailable as not returned",
			body: `{"github_owned_allowed": true, "verified_allowed": false}`,
			want: notReturned,
		},
	}
	for _, tc := range successes {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeSelectedActions([]byte(tc.body))
			if err != nil {
				t.Fatalf("decodeSelectedActions() error = %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("decodeSelectedActions() = %#v, want %#v", got, tc.want)
			}
		})
	}

	failures := []struct {
		name           string
		body           string
		errContains    string
		errNotContains string
	}{
		{
			name:        "null github_owned_allowed is unexpected response",
			body:        `{"github_owned_allowed": null, "verified_allowed": false, "patterns_allowed": []}`,
			errContains: "github_owned_allowed",
		},
		{
			name:        "null verified_allowed is unexpected response",
			body:        `{"github_owned_allowed": true, "verified_allowed": null, "patterns_allowed": []}`,
			errContains: "verified_allowed",
		},
		{
			name:        "null patterns_allowed is unexpected response",
			body:        `{"github_owned_allowed": true, "verified_allowed": false, "patterns_allowed": null}`,
			errContains: "patterns_allowed",
		},
		{
			name:           "null pattern is unexpected response without the other patterns",
			body:           `{"github_owned_allowed": true, "verified_allowed": false, "patterns_allowed": ["secret/*", null]}`,
			errContains:    "patterns_allowed",
			errNotContains: "secret/*",
		},
		{
			// 取得契約に適合しない部分を含む応答は、省略を許された値の欠落があっても観測不能にしない (GitHub API 通信の設計の取得契約)
			name:        "null pattern is unexpected response even with a missing field",
			body:        `{"verified_allowed": false, "patterns_allowed": ["a/*", null]}`,
			errContains: "patterns_allowed",
		},
		{
			name: "number pattern is unexpected response",
			body: `{"github_owned_allowed": true, "verified_allowed": false, "patterns_allowed": [1]}`,
		},
		{name: "non-JSON body is unexpected response", body: `<html>`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeSelectedActions([]byte(tc.body))
			if !errors.Is(err, observation.ErrUnexpectedResponse) {
				t.Fatalf("decodeSelectedActions() error = %v, want %v", err, observation.ErrUnexpectedResponse)
			}
			if !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("decodeSelectedActions() error = %q, want it to contain %q", err, tc.errContains)
			}
			if tc.errNotContains != "" && strings.Contains(err.Error(), tc.errNotContains) {
				t.Errorf("decodeSelectedActions() error = %q, must not contain %q", err, tc.errNotContains)
			}
		})
	}
}

// TestObserveActionsPermissionsNotReturned は、省略を許された値が返らなかった観測が、その設定だけを観測不能にし、
// 後続の設定の領域の観測を続けることを確かめる。ポリシーが返らなければ、Selected actions の取得を送らずポリシーと同じ理由にする。
//
//trace:checks FR-004 QR-002
func TestObserveActionsPermissionsNotReturned(t *testing.T) {
	cases := []struct {
		name      string
		actions   string
		selected  string
		want      actionsPermissions
		wantPaths []string
	}{
		{
			name:     "selected actions without patterns_allowed is unavailable only for the criteria",
			actions:  `{"enabled": true, "allowed_actions": "selected", "sha_pinning_required": false}`,
			selected: `{"github_owned_allowed": true, "verified_allowed": false}`,
			want: actionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Observed(setting.AllowedActionsSelected),
				SHAPinningRequired: observation.Observed(false),
				SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UnverifiableNotReturned),
			},
			wantPaths: []string{repositoryPath, actionsPermissionsPath, selectedActionsPath, workflowPermissionsPath},
		},
		{
			name:    "policy not returned skips selected actions with the reason of the policy",
			actions: `{"enabled": true, "sha_pinning_required": true}`,
			want: actionsPermissions{
				Enabled:            true,
				AllowedActions:     observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableNotReturned),
				SHAPinningRequired: observation.Observed(true),
				SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UnverifiableNotReturned),
			},
			wantPaths: []string{repositoryPath, actionsPermissionsPath, workflowPermissionsPath},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var paths []string
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				paths = append(paths, r.URL.Path)
				switch r.URL.Path {
				case repositoryPath:
					_, _ = w.Write([]byte(repositoryBody))
				case actionsPermissionsPath:
					_, _ = w.Write([]byte(tc.actions))
				case selectedActionsPath:
					_, _ = w.Write([]byte(tc.selected))
				default:
					_, _ = w.Write([]byte(workflowPermissionsBody))
				}
			})
			areas := []setting.Area{setting.AreaActionsPermissions, setting.AreaWorkflowPermissions}
			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(areas...))
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			got, want := settingsOfArea(observed, setting.AreaActionsPermissions), recordedSettings(setting.AreaActionsPermissions, tc.want)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Observe() actions permissions = %+v, want %+v", got, want)
			}
			if !slices.Equal(paths, tc.wantPaths) {
				t.Errorf("got request paths %v, want %v", paths, tc.wantPaths)
			}
		})
	}
}

// TestObserveActionsPermissionsFailure は、Actions の実行許可の読み取り要求の失敗が、種類を保ったまま
// 取得できた値を含まない観測操作の失敗になり、後続の要求を送らないことを確かめる。種類の判定規則は TestClassifyFailure が確かめる。
//
//trace:checks FR-003 FR-004 QR-001 QR-002
func TestObserveActionsPermissionsFailure(t *testing.T) {
	const bodyMarker = "BODY-MARKER"
	var redirected atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirected.Add(1)
	}))
	t.Cleanup(redirectTarget.Close)
	location := redirectTarget.URL + "/repositories/1296269/actions/permissions"

	fail := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { http.Error(w, bodyMarker, status) }
	}
	write := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
	}
	cases := []struct {
		name      string
		actions   http.HandlerFunc
		selected  http.HandlerFunc
		want      error
		wantFetch string
		wantPaths []string
	}{
		{
			name:      "403 on actions permissions is forbidden",
			actions:   fail(http.StatusForbidden),
			want:      observation.ErrForbidden,
			wantFetch: "fetch actions permissions owner/repo",
			wantPaths: []string{repositoryPath, actionsPermissionsPath},
		},
		{
			name:      "404 on actions permissions is not found",
			actions:   fail(http.StatusNotFound),
			want:      observation.ErrNotFound,
			wantFetch: "fetch actions permissions owner/repo",
			wantPaths: []string{repositoryPath, actionsPermissionsPath},
		},
		{
			name: "301 on actions permissions is redirect and is not followed",
			actions: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, location, http.StatusMovedPermanently)
			},
			want:      observation.ErrRedirect,
			wantFetch: "fetch actions permissions owner/repo",
			wantPaths: []string{repositoryPath, actionsPermissionsPath},
		},
		{
			name:      "409 on selected actions after observing selected is conflict",
			actions:   write(actionsPermissionsBody("selected")),
			selected:  fail(http.StatusConflict),
			want:      observation.ErrConflict,
			wantFetch: "fetch selected actions owner/repo",
			wantPaths: []string{repositoryPath, actionsPermissionsPath, selectedActionsPath},
		},
		{
			name:      "selected actions with a null verified_allowed is unexpected response",
			actions:   write(actionsPermissionsBody("selected")),
			selected:  write(`{"github_owned_allowed": true, "verified_allowed": null, "patterns_allowed": []}`),
			want:      observation.ErrUnexpectedResponse,
			wantFetch: "fetch selected actions owner/repo",
			wantPaths: []string{repositoryPath, actionsPermissionsPath, selectedActionsPath},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var paths []string
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				paths = append(paths, r.URL.Path)
				switch r.URL.Path {
				case repositoryPath:
					_, _ = w.Write([]byte(repositoryBody))
				case actionsPermissionsPath:
					tc.actions(w, r)
				case selectedActionsPath:
					tc.selected(w, r)
				default:
					_, _ = w.Write([]byte(workflowPermissionsBody))
				}
			})
			areas := []setting.Area{setting.AreaActionsPermissions, setting.AreaWorkflowPermissions}
			observed, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(areas...))
			if !errors.Is(err, tc.want) {
				t.Fatalf("Observe() error = %v, want %v", err, tc.want)
			}
			if !reflect.DeepEqual(observed, observation.Result{}) {
				t.Errorf("Observe() = %+v, want the zero value without the observed values", observed)
			}
			msg := err.Error()
			if !strings.Contains(msg, tc.wantFetch) {
				t.Errorf("error = %q, want it to contain %q", msg, tc.wantFetch)
			}
			for _, secret := range []string{testToken, bodyMarker, location} {
				if strings.Contains(msg, secret) {
					t.Errorf("error = %q, must not contain %q", msg, secret)
				}
			}
			if !slices.Equal(paths, tc.wantPaths) {
				t.Errorf("got request paths %v, want %v", paths, tc.wantPaths)
			}
		})
	}
	if n := redirected.Load(); n != 0 {
		t.Errorf("redirect target received %d requests, want 0", n)
	}

	t.Run("repository failure does not send the actions permissions GET", func(t *testing.T) {
		var paths []string
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			paths = append(paths, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		})
		_, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), observation.ScopeOf(nil).WithAreas(setting.AreaActionsPermissions))
		if !errors.Is(err, observation.ErrNotFound) || !strings.Contains(err.Error(), "fetch repository owner/repo") {
			t.Errorf("Observe() error = %v, want %v from fetch repository owner/repo", err, observation.ErrNotFound)
		}
		if len(paths) != 1 || paths[0] != repositoryPath {
			t.Errorf("got request paths %v, want only %s", paths, repositoryPath)
		}
	})
}
