package github

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// general はリポジトリ一般設定のうち、reco が観測する値である。管理範囲を知らないため、未管理設定の値も含む。
type general struct {
	AllowAutoMerge           bool
	DeleteBranchOnMerge      bool
	AllowSquashMerge         bool
	AllowMergeCommit         bool
	AllowRebaseMerge         bool
	AllowUpdateBranch        bool
	SquashMergeCommitDefault observation.SettingObservation[setting.SquashMergeCommitDefault]
	MergeCommitDefault       observation.SettingObservation[setting.MergeCommitDefault]
	HasIssues                bool
	HasProjects              bool
	HasWiki                  bool
	WebCommitSignoffRequired observation.SettingObservation[bool]
	// Description と Homepage は、未設定を空文字列で持つ。GitHub が未設定を null と空文字列のどちらで返しても同じ値にする。
	Description string
	Homepage    string
	// Topics は、GitHub が返した順と重複を保つ。
	Topics                    observation.SettingObservation[[]string]
	IsTemplate                observation.SettingObservation[bool]
	HasPullRequests           observation.SettingObservation[bool]
	PullRequestCreationPolicy observation.SettingObservation[setting.PullRequestCreationPolicy]
	DefaultBranch             string
}

// recordSettings は、General の設定ごとの観測結果を b に渡す。取得条件を持たない設定は、常に観測値になる。
func (g general) recordSettings(b *observation.ResultBuilder) {
	b.SetSetting(setting.DeleteBranchOnMerge, observation.Observed(setting.BoolValue(g.DeleteBranchOnMerge)))
	b.SetSetting(setting.AllowAutoMerge, observation.Observed(setting.BoolValue(g.AllowAutoMerge)))
	b.SetSetting(setting.AllowSquashMerge, observation.Observed(setting.BoolValue(g.AllowSquashMerge)))
	b.SetSetting(setting.AllowMergeCommit, observation.Observed(setting.BoolValue(g.AllowMergeCommit)))
	b.SetSetting(setting.AllowRebaseMerge, observation.Observed(setting.BoolValue(g.AllowRebaseMerge)))
	b.SetSetting(setting.AllowUpdateBranch, observation.Observed(setting.BoolValue(g.AllowUpdateBranch)))
	b.SetSetting(setting.SquashMergeCommit, observation.Convert(g.SquashMergeCommitDefault, setting.SquashMergeCommitDefaultValue))
	b.SetSetting(setting.MergeCommit, observation.Convert(g.MergeCommitDefault, setting.MergeCommitDefaultValue))
	b.SetSetting(setting.HasIssues, observation.Observed(setting.BoolValue(g.HasIssues)))
	b.SetSetting(setting.HasProjects, observation.Observed(setting.BoolValue(g.HasProjects)))
	b.SetSetting(setting.HasWiki, observation.Observed(setting.BoolValue(g.HasWiki)))
	b.SetSetting(setting.WebCommitSignoffRequired, observation.Convert(g.WebCommitSignoffRequired, setting.BoolValue))
	b.SetSetting(setting.Description, observation.Observed(setting.FreeFormValue(g.Description)))
	b.SetSetting(setting.Homepage, observation.Observed(setting.FreeFormValue(g.Homepage)))
	b.SetSetting(setting.Topics, observation.Convert(g.Topics, setting.TopicsValue))
	b.SetSetting(setting.IsTemplate, observation.Convert(g.IsTemplate, setting.BoolValue))
	b.SetSetting(setting.HasPullRequests, observation.Convert(g.HasPullRequests, setting.BoolValue))
	b.SetSetting(setting.PullRequestCreation, observation.Convert(g.PullRequestCreationPolicy, setting.PullRequestCreationPolicyValue))
	b.SetSetting(setting.DefaultBranch, observation.Observed(setting.DefaultBranchValue(g.DefaultBranch)))
}
