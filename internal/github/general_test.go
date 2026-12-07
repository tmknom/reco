package github

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestGeneral_RecordSettingsOfBoolSettings は、General の真偽値の設定が、それぞれ自分の観測値を渡すことを確かめる。
// 観測値ごとに設定を一つだけ真にし、別の設定の値を渡す誤り（has_wiki に has_issues を渡すなど）を検出する。
//
//trace:checks FR-004
func TestGeneral_RecordSettingsOfBoolSettings(t *testing.T) {
	settings := []struct {
		key    setting.Key
		enable func(*general)
	}{
		{key: setting.DeleteBranchOnMerge, enable: func(g *general) { g.DeleteBranchOnMerge = true }},
		{key: setting.AllowAutoMerge, enable: func(g *general) { g.AllowAutoMerge = true }},
		{key: setting.AllowSquashMerge, enable: func(g *general) { g.AllowSquashMerge = true }},
		{key: setting.AllowMergeCommit, enable: func(g *general) { g.AllowMergeCommit = true }},
		{key: setting.AllowRebaseMerge, enable: func(g *general) { g.AllowRebaseMerge = true }},
		{key: setting.AllowUpdateBranch, enable: func(g *general) { g.AllowUpdateBranch = true }},
		{key: setting.HasIssues, enable: func(g *general) { g.HasIssues = true }},
		{key: setting.HasProjects, enable: func(g *general) { g.HasProjects = true }},
		{key: setting.HasWiki, enable: func(g *general) { g.HasWiki = true }},
	}
	for k, s := range settings {
		t.Run(string(s.key)+" returns its observed value", func(t *testing.T) {
			for i, enabled := range settings {
				observed := observedGeneral()
				enabled.enable(&observed)
				want := observation.Observed(setting.BoolValue(i == k))
				if got := recordedSettings(setting.AreaGeneral, observed)[s.key]; !reflect.DeepEqual(got, want) {
					t.Errorf("recordSettings() with %s enabled: %s = %v, want %v", enabled.key, s.key, got, want)
				}
			}
		})
	}
}

//trace:checks FR-004
func TestGeneral_RecordSettingsOfOptionalBoolSettings(t *testing.T) {
	cases := []struct {
		name    string
		key     setting.Key
		observe func(*general)
		want    observation.SettingObservation[setting.Value]
	}{
		{
			name: "observed web_commit_signoff_required is returned", key: setting.WebCommitSignoffRequired,
			observe: func(g *general) {
				g.WebCommitSignoffRequired, g.IsTemplate = observation.Observed(true), observation.Observed(false)
			},
			want: observation.Observed(setting.BoolValue(true)),
		},
		{
			name: "web_commit_signoff_required not returned stays unavailable", key: setting.WebCommitSignoffRequired,
			observe: func(g *general) {
				g.WebCommitSignoffRequired = observation.Unavailable[bool](observation.UnverifiableNotReturned)
			},
			want: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned),
		},
		{
			name: "observed is_template is returned", key: setting.IsTemplate,
			observe: func(g *general) {
				g.WebCommitSignoffRequired, g.IsTemplate = observation.Observed(false), observation.Observed(true)
			},
			want: observation.Observed(setting.BoolValue(true)),
		},
		{
			name: "observed has_pull_requests is returned", key: setting.HasPullRequests,
			observe: func(g *general) {
				g.IsTemplate, g.HasPullRequests = observation.Observed(true), observation.Observed(false)
			},
			want: observation.Observed(setting.BoolValue(false)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observedGeneral()
			tc.observe(&observed)
			if got := recordedSettings(setting.AreaGeneral, observed)[tc.key]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("recordSettings() %s = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestGeneral_RecordSettingsOfPullRequestCreationPolicy(t *testing.T) {
	observed := observedGeneral()
	observed.PullRequestCreationPolicy = observation.Observed(setting.PullRequestCreationPolicyCollaboratorsOnly)
	want := observation.Observed(setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyCollaboratorsOnly))
	if got := recordedSettings(setting.AreaGeneral, observed)[setting.PullRequestCreation]; !reflect.DeepEqual(got, want) {
		t.Errorf("recordSettings() %s = %v, want %v", setting.PullRequestCreation, got, want)
	}
}

// TestGeneral_RecordSettingsOfFreeFormSettings は、description と homepage が、それぞれ自分の自由記述の値を渡すことを確かめる。
// 片方を "reco"、片方を "" にして取り違えを検出する。
//
//trace:checks FR-004
func TestGeneral_RecordSettingsOfFreeFormSettings(t *testing.T) {
	observed := observedGeneral()
	observed.Description, observed.Homepage = "reco", ""
	cases := []struct {
		key  setting.Key
		want observation.SettingObservation[setting.Value]
	}{
		{key: setting.Description, want: observation.Observed(setting.FreeFormValue("reco"))},
		{key: setting.Homepage, want: observation.Observed(setting.FreeFormValue(""))},
	}
	for _, tc := range cases {
		t.Run(string(tc.key)+" returns its observed free-form value", func(t *testing.T) {
			if got := recordedSettings(setting.AreaGeneral, observed)[tc.key]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("recordSettings() %s = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestGeneral_RecordSettingsOfDefaultBranch(t *testing.T) {
	observed := observedGeneral()
	observed.DefaultBranch = "release/v1"
	want := observation.Observed(setting.DefaultBranchValue("release/v1"))
	if got := recordedSettings(setting.AreaGeneral, observed)[setting.DefaultBranch]; !reflect.DeepEqual(got, want) {
		t.Errorf("recordSettings() %s = %v, want %v", setting.DefaultBranch, got, want)
	}
}

//trace:checks FR-004
func TestGeneral_RecordSettingsOfTopics(t *testing.T) {
	cases := []struct {
		name   string
		topics observation.SettingObservation[[]string]
		want   observation.SettingObservation[setting.Value]
	}{
		{
			name:   "returned topics are observed in the returned order",
			topics: observation.Observed([]string{"go", "cli"}),
			want:   observation.Observed(setting.TopicsValue([]string{"go", "cli"})),
		},
		{
			name:   "topics not returned stay unavailable for the same reason",
			topics: observation.Unavailable[[]string](observation.UnverifiableNotReturned),
			want:   observation.Unavailable[setting.Value](observation.UnverifiableNotReturned),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observedGeneral()
			observed.Topics = tc.topics
			if got := recordedSettings(setting.AreaGeneral, observed)[setting.Topics]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("recordSettings() %s = %v, want %v", setting.Topics, got, tc.want)
			}
		})
	}
}

// TestGeneral_RecordSettingsOfMergeMessages は、squash_merge_commit と merge_commit が、それぞれ自分のタイトルと本文の組を渡すことを確かめる。
// 両方に違う組を置いて取り違えを検出する。
//
//trace:checks FR-004
func TestGeneral_RecordSettingsOfMergeMessages(t *testing.T) {
	squash := setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}
	merge := setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}
	observed := observedGeneral()
	observed.SquashMergeCommitDefault, observed.MergeCommitDefault = observation.Observed(squash), observation.Observed(merge)
	cases := []struct {
		name string
		key  setting.Key
		want observation.SettingObservation[setting.Value]
	}{
		{name: "squash_merge_commit returns the observed pair", key: setting.SquashMergeCommit, want: observation.Observed(setting.SquashMergeCommitDefaultValue(squash))},
		{name: "merge_commit returns the observed pair", key: setting.MergeCommit, want: observation.Observed(setting.MergeCommitDefaultValue(merge))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := recordedSettings(setting.AreaGeneral, observed)[tc.key]; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("recordSettings() %s = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}
