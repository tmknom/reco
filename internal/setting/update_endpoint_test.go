package setting

import (
	"slices"
	"testing"
)

// TestUpdateEndpointObservedSettings は、更新エンドポイントごとの、reco が観測する設定の一覧の不変条件を確かめる。
//
//trace:checks INV-001 FR-012
func TestUpdateEndpointObservedSettings(t *testing.T) {
	// 更新操作を足して更新エンドポイントの一覧に足し忘れると、同じ更新エンドポイントのほかの設定を変えるときに
	// その設定を比べ漏らすため、すべての管理の単位を回して検出する。
	t.Run("every management unit is observed at its update endpoint", func(t *testing.T) {
		for _, key := range RepositorySettingUnits() {
			if got := UpdateEndpointOf(key).ObservedSettings(); !slices.Contains(got, wholeValueSetting(key)) {
				t.Errorf("ObservedSettings() of the update endpoint of %q = %v, want it to contain %q", key, got, key)
			}
		}
	})

	// 一覧に足し忘れると、その設定を変えない更新の前後でその設定が変わっても検出できない。
	t.Run("repository endpoint observes the general settings, the merge messages and the secret scanning settings", func(t *testing.T) {
		want := wholeValueSettings(
			DeleteBranchOnMerge, AllowAutoMerge, AllowSquashMerge, AllowMergeCommit, AllowRebaseMerge, AllowUpdateBranch,
			SquashMergeCommit, MergeCommit,
			HasIssues, HasProjects, HasWiki, WebCommitSignoffRequired,
			Description, Homepage, IsTemplate, HasPullRequests, PullRequestCreation, DefaultBranch,
			SecretScanningEnabled, RepositoryPushProtection,
		)
		if got := (UpdateEndpoint{kind: repositoryEndpoint}).ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	// 更新エンドポイントごとに本文なしの要求を送るため、ほかの設定を観測に含めると、更新後に比べる設定が増えて保全の確認が崩れる。
	t.Run("each enablement endpoint observes only its own setting", func(t *testing.T) {
		cases := []struct {
			endpoint UpdateEndpoint
			want     []EndpointObservedSetting
		}{
			{endpoint: UpdateEndpoint{kind: dependabotAlertsEndpoint}, want: wholeValueSettings(DependabotAlerts)},
			{endpoint: UpdateEndpoint{kind: dependabotSecurityUpdatesEndpoint}, want: wholeValueSettings(DependabotSecurityUpdates)},
			{endpoint: UpdateEndpoint{kind: privateVulnerabilityReportingEndpoint}, want: wholeValueSettings(PrivateVulnerabilityReportingEnabled)},
		}
		for _, tc := range cases {
			if got := tc.endpoint.ObservedSettings(); !slices.Equal(got, tc.want) {
				t.Errorf("ObservedSettings() of update endpoint %v = %v, want %v", tc.endpoint, got, tc.want)
			}
		}
	})

	// 承認ポリシーは別の更新エンドポイントのため、実行条件を変える更新の前後で比べない。
	t.Run("private fork pull request workflows endpoint observes only the execution conditions", func(t *testing.T) {
		want := wholeValueSettings(PrivateForkPullRequestWorkflows)
		if got := (UpdateEndpoint{kind: privateForkPullRequestWorkflowsEndpoint}).ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	// Topics の更新はほかの設定を変えないと確かめたため (General の設計の更新方式)、更新の前後で比べる変更対象外の設定を持たない。
	t.Run("topics endpoint observes only the topics", func(t *testing.T) {
		want := wholeValueSettings(Topics)
		if got := (UpdateEndpoint{kind: topicsEndpoint}).ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	t.Run("default setup endpoint observes the four default setup settings", func(t *testing.T) {
		want := wholeValueSettings(DefaultSetupState, DefaultSetupLanguages, DefaultSetupQuerySuite, DefaultSetupThreatModel)
		if got := (UpdateEndpoint{kind: codeScanningDefaultSetupEndpoint}).ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	t.Run("oidc subject endpoint observes only the oidc subject", func(t *testing.T) {
		want := wholeValueSettings(OIDCSubject)
		if got := (UpdateEndpoint{kind: oidcSubjectEndpoint}).ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	// 上限は設定ではないため、保持日数を変える更新の前後で比べる設定に含めない。
	t.Run("retention endpoint observes only the retention days", func(t *testing.T) {
		want := wholeValueSettings(RetentionDays)
		if got := (UpdateEndpoint{kind: retentionEndpoint}).ObservedSettings(); !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	// 個別パターンは別の更新エンドポイントの設定のため、デプロイ元制限は方式だけを比べる。並びは変更対象外の設定の変化を示す順になる
	t.Run("environment endpoint observes the mode and the protection items of the environment in this order", func(t *testing.T) {
		staging := mustEnvironmentName(t, "staging")
		in := func(key Key) Unit { return EnvironmentSettingUnit(key, staging) }
		type observed struct {
			unit Unit
			part ObservedPart
		}
		want := []observed{
			{unit: in(EnvironmentDeploymentBranchPolicy), part: ObservedDeploymentBranchPolicyMode},
			{unit: in(EnvironmentWaitTimer), part: ObservedWholeValue},
			{unit: in(EnvironmentReviewerSet), part: ObservedWholeValue},
			{unit: in(EnvironmentPreventSelfReview), part: ObservedWholeValue},
			{unit: in(EnvironmentAdminBypass), part: ObservedWholeValue},
		}
		var got []observed
		for _, s := range EnvironmentEndpoint(staging).ObservedSettings() {
			got = append(got, observed{unit: s.Unit(), part: s.Part()})
		}
		if !slices.Equal(got, want) {
			t.Errorf("ObservedSettings() = %v, want %v", got, want)
		}
	})

	t.Run("deployment pattern endpoints observe only the deployment branch policy of the environment", func(t *testing.T) {
		staging := mustEnvironmentName(t, "staging")
		want := []EndpointObservedSetting{{unit: EnvironmentSettingUnit(EnvironmentDeploymentBranchPolicy, staging), part: ObservedWholeValue}}
		for _, endpoint := range []UpdateEndpoint{DeploymentPatternAdditionEndpoint(staging), DeploymentPatternRemovalEndpoint(staging)} {
			if got := endpoint.ObservedSettings(); !slices.Equal(got, want) {
				t.Errorf("ObservedSettings() of update endpoint %v = %v, want %v", endpoint, got, want)
			}
		}
	})

	t.Run("undefined update endpoint panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("ObservedSettings() did not panic for an undefined update endpoint")
			}
		}()
		_ = UpdateEndpoint{}.ObservedSettings()
	})
}

// TestUpdateEndpointOf_RepositoryResource は、宛先の名前が要るリポジトリリソースの設定では、更新エンドポイントを引けずに止まることを確かめる。
// 名前のない更新エンドポイントを返すと、別の Environment の更新エンドポイントと同じと判定し得るため。
func TestUpdateEndpointOf_RepositoryResource(t *testing.T) {
	for _, key := range []Key{RepositoryVariable, EnvironmentResource, EnvironmentDeploymentBranchPolicy, EnvironmentReviewerSet, EnvironmentPreventSelfReview, EnvironmentWaitTimer, EnvironmentAdminBypass, EnvironmentVariable, RulesetResource} {
		t.Run(string(key)+" panics", func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("UpdateEndpointOf(%s) did not panic", key)
				}
			}()
			_ = UpdateEndpointOf(key)
		})
	}

	t.Run("undefined key panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("UpdateEndpointOf did not panic for an undefined key")
			}
		}()
		_ = UpdateEndpointOf(Key("undefined"))
	})
}

// TestUpdateEndpoint_Same は、同じ更新エンドポイントかの判定が、種類と、Environment の同一性に従うことを確かめる。
//
//trace:checks INV-001 FR-012
func TestUpdateEndpoint_Same(t *testing.T) {
	staging := mustEnvironmentName(t, "staging")
	cases := []struct {
		name string
		a, b UpdateEndpoint
		want bool
	}{
		{name: "environments whose names differ only in case are the same", a: EnvironmentEndpoint(staging), b: EnvironmentEndpoint(mustEnvironmentName(t, "Staging")), want: true},
		{name: "different environments are different", a: EnvironmentEndpoint(staging), b: EnvironmentEndpoint(mustEnvironmentName(t, "production")), want: false},
		{name: "put and pattern addition of the same environment are different", a: EnvironmentEndpoint(staging), b: DeploymentPatternAdditionEndpoint(staging), want: false},
		{name: "repository endpoint looked up from different settings is the same", a: UpdateEndpointOf(HasWiki), b: UpdateEndpointOf(SecretScanningEnabled), want: true},
		{name: "different repository endpoints are different", a: UpdateEndpointOf(HasWiki), b: UpdateEndpointOf(Topics), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.a.Same(tc.b); got != tc.want {
				t.Errorf("Same() = %t, want %t", got, tc.want)
			}
		})
	}
}

// wholeValueSetting は、リポジトリ設定 key を値の全体で観測する設定を返す。
func wholeValueSetting(key Key) EndpointObservedSetting {
	return EndpointObservedSetting{unit: RepositorySettingUnit(key), part: ObservedWholeValue}
}

// wholeValueSettings は、リポジトリ設定 keys をこの並びで値の全体で観測する設定を返す。
func wholeValueSettings(keys ...Key) []EndpointObservedSetting {
	settings := make([]EndpointObservedSetting, len(keys))
	for i, key := range keys {
		settings[i] = wholeValueSetting(key)
	}
	return settings
}
