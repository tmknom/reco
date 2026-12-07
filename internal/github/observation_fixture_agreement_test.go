package github

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/setting"
)

// TestObservationFixtureAgreement_Actions は、observationtest が Actions の実行許可の4設定の組を作る関数が、
// 同じ状態の応答を Observe でデコードした観測結果と、組のすべての設定で同じ観測結果になることを確かめる。
// 組の関数はデコードの規則の写しのため、片方だけの規則の変更をここで検出する。
//
//trace:checks FR-004 QR-002
func TestObservationFixtureAgreement_Actions(t *testing.T) {
	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"z/*", "a/*"}}
	cases := []struct {
		name     string
		actions  string
		selected string
		fixture  observationtest.Option
	}{
		{
			name:    "disabled actions",
			actions: githubtest.ActionsDisabledBody,
			fixture: observationtest.ActionsDisabled(),
		},
		{
			name:    "all policy",
			actions: githubtest.ActionsPermissionsBody{AllowedActions: "all", SHAPinningRequired: true}.JSON(),
			fixture: observationtest.ActionsAllowing(observation.Observed(setting.AllowedActionsAll), observation.Observed(true)),
		},
		{
			name:     "selected policy with the criteria",
			actions:  githubtest.ActionsPermissionsBody{AllowedActions: "selected"}.JSON(),
			selected: githubtest.SelectedActionsBody{GitHubOwnedAllowed: true, PatternsAllowed: []string{"z/*", "a/*"}}.JSON(),
			fixture:  observationtest.ActionsSelecting(observation.Observed(criteria), observation.Observed(false)),
		},
		{
			name:     "selected policy without the criteria returned",
			actions:  githubtest.ActionsPermissionsBody{AllowedActions: "selected"}.JSON(),
			selected: `{"github_owned_allowed": true, "verified_allowed": false}`,
			fixture: observationtest.ActionsSelecting(
				observation.Unavailable[setting.SelectedActionsCriteria](observation.UnverifiableNotReturned), observation.Observed(false),
			),
		},
		{
			name:    "unknown policy",
			actions: githubtest.ActionsPermissionsBody{AllowedActions: "none", SHAPinningRequired: true}.JSON(),
			fixture: observationtest.ActionsAllowing(
				observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableUnknownValue), observation.Observed(true),
			),
		},
		{
			name:    "policy not returned",
			actions: `{"enabled": true, "sha_pinning_required": false}`,
			fixture: observationtest.ActionsAllowing(
				observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableNotReturned), observation.Observed(false),
			),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name+" decodes to the observation of the fixture", func(t *testing.T) {
			routes := map[string]githubtest.Response{
				"GET " + repositoryPath:         githubtest.OK(repositoryBody),
				"GET " + actionsPermissionsPath: githubtest.OK(tc.actions),
			}
			if tc.selected != "" {
				routes["GET "+selectedActionsPath] = githubtest.OK(tc.selected)
			}
			s := githubtest.NewServer(t, githubtest.Routes(t, routes))
			c := New(testToken, WithBaseURL(s.URL()))

			scope := observation.ScopeOf(nil).WithAreas(setting.AreaActionsPermissions)
			decoded, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scope)
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			fixture := observationtest.ResultIn(scope, tc.fixture)
			if got, want := settingsOfArea(decoded, setting.AreaActionsPermissions), settingsOfArea(fixture, setting.AreaActionsPermissions); !reflect.DeepEqual(got, want) {
				t.Errorf("decoded actions permissions = %+v, want the fixture %+v", got, want)
			}
		})
	}
}

// TestObservationFixtureAgreement_DefaultSetup は、observationtest が CodeQL Default setup の4設定の組を作る関数が、
// 同じ状態の応答を Observe でデコードした観測結果と、組のすべての設定で同じ観測結果になることを確かめる。
//
//trace:checks FR-004 FR-005
func TestObservationFixtureAgreement_DefaultSetup(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		fixture observationtest.Option
	}{
		{
			name:    "not configured",
			body:    githubtest.CodeScanningDefaultSetupBody{State: "not-configured", Languages: []string{"go"}}.JSON(),
			fixture: observationtest.DefaultSetupNotConfigured(),
		},
		{
			name: "configured",
			body: githubtest.CodeScanningDefaultSetupBody{State: "configured", Languages: []string{"go", "actions"}, QuerySuite: "extended", ThreatModel: "remote_and_local"}.JSON(),
			fixture: observationtest.DefaultSetupConfigured(
				observation.Observed([]string{"go", "actions"}),
				observation.Observed(setting.CodeScanningQuerySuiteExtended),
				observation.Observed(setting.CodeScanningThreatModelRemoteAndLocal),
			),
		},
		{
			name:    "unknown state",
			body:    githubtest.CodeScanningDefaultSetupBody{State: "pending", Languages: []string{"go"}}.JSON(),
			fixture: observationtest.DefaultSetupUnavailable(observation.UnverifiableUnknownValue),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name+" decodes to the observation of the fixture", func(t *testing.T) {
			s := githubtest.NewServer(t, githubtest.Routes(t, map[string]githubtest.Response{
				"GET " + repositoryPath:               githubtest.OK(repositoryBody),
				"GET " + codeScanningDefaultSetupPath: githubtest.OK(tc.body),
			}))
			c := New(testToken, WithBaseURL(s.URL()))

			scope := observation.ScopeOf(nil).WithAreas(setting.AreaCodeScanningDefaultSetup)
			decoded, err := c.Observe(t.Context(), mustReference(t, "owner/repo"), scope)
			if err != nil {
				t.Fatalf("Observe() error = %v", err)
			}
			fixture := observationtest.ResultIn(scope, tc.fixture)
			if got, want := settingsOfArea(decoded, setting.AreaCodeScanningDefaultSetup), settingsOfArea(fixture, setting.AreaCodeScanningDefaultSetup); !reflect.DeepEqual(got, want) {
				t.Errorf("decoded default setup = %+v, want the fixture %+v", got, want)
			}
		})
	}
}
