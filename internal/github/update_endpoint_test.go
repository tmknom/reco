package github

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestUpdateEndpointObservedSettings は、更新エンドポイントごとの、reco が観測する設定の一覧の不変条件を確かめる。
//
//trace:checks INV-001 FR-012
func TestUpdateEndpointObservedSettings(t *testing.T) {
	// 更新操作を足して更新エンドポイントの一覧に足し忘れると、同じ更新エンドポイントのほかの設定を変えるときに
	// その設定を比べ漏らすため、すべての管理の単位を回して検出する。
	t.Run("every management unit is observed at its update endpoint", func(t *testing.T) {
		for _, key := range setting.RepositorySettingUnits() {
			if got := UpdateEndpointOf(key).ObservedSettings(); !slices.Contains(got, key) {
				t.Errorf("ObservedSettings() of the update endpoint of %q = %v, want it to contain %q", key, got, key)
			}
		}
	})

	// 一覧に足し忘れると、その設定を変えない更新の前後でその設定が変わっても検出できない。
	t.Run("repository endpoint observes the general settings, the merge messages and the secret scanning settings", func(t *testing.T) {
		want := []setting.Key{
			setting.DeleteBranchOnMerge, setting.AllowAutoMerge, setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge, setting.AllowUpdateBranch,
			setting.SquashMergeCommit, setting.MergeCommit,
			setting.HasIssues, setting.HasProjects, setting.HasWiki, setting.WebCommitSignoffRequired,
			setting.Description, setting.Homepage, setting.IsTemplate, setting.HasPullRequests, setting.PullRequestCreation, setting.DefaultBranch, setting.Archived,
			setting.SecretScanningEnabled, setting.RepositoryPushProtection,
		}
		if got := RepositoryEndpoint.ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	// 更新エンドポイントごとに本文なしの要求を送るため、ほかの設定を観測に含めると、更新後に比べる設定が増えて保全の確認が崩れる。
	t.Run("each enablement endpoint observes only its own setting", func(t *testing.T) {
		cases := []struct {
			endpoint UpdateEndpoint
			want     []setting.Key
		}{
			{endpoint: DependabotAlertsEndpoint, want: []setting.Key{setting.DependabotAlerts}},
			{endpoint: DependabotSecurityUpdatesEndpoint, want: []setting.Key{setting.DependabotSecurityUpdates}},
			{endpoint: PrivateVulnerabilityReportingEndpoint, want: []setting.Key{setting.PrivateVulnerabilityReportingEnabled}},
		}
		for _, tc := range cases {
			if got := tc.endpoint.ObservedSettings(); !slices.Equal(got, tc.want) {
				t.Errorf("ObservedSettings() of update endpoint %d = %v, want %v", tc.endpoint, got, tc.want)
			}
		}
	})

	// 承認ポリシーは別の更新エンドポイントのため、実行条件を変える更新の前後で比べない。
	t.Run("private fork pull request workflows endpoint observes only the execution conditions", func(t *testing.T) {
		want := []setting.Key{setting.PrivateForkPullRequestWorkflows}
		if got := PrivateForkPullRequestWorkflowsEndpoint.ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	// Topics の更新はほかの設定を変えないと確かめたため (General の設計の更新方式)、更新の前後で比べる変更対象外の設定を持たない。
	t.Run("topics endpoint observes only the topics", func(t *testing.T) {
		want := []setting.Key{setting.Topics}
		if got := TopicsEndpoint.ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	t.Run("default setup endpoint observes the four default setup settings", func(t *testing.T) {
		want := []setting.Key{setting.DefaultSetupState, setting.DefaultSetupLanguages, setting.DefaultSetupQuerySuite, setting.DefaultSetupThreatModel}
		if got := CodeScanningDefaultSetupEndpoint.ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	t.Run("oidc subject endpoint observes only the oidc subject", func(t *testing.T) {
		want := []setting.Key{setting.OIDCSubject}
		if got := OIDCSubjectEndpoint.ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	// 上限は設定ではないため、保持日数を変える更新の前後で比べる設定に含めない。
	t.Run("retention endpoint observes only the retention days", func(t *testing.T) {
		want := []setting.Key{setting.RetentionDays}
		if got := RetentionEndpoint.ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	t.Run("undefined update endpoint panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("ObservedSettings() did not panic for an undefined update endpoint")
			}
		}()
		_ = UpdateEndpoint(0).ObservedSettings()
	})
}
