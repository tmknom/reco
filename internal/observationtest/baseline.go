package observationtest

import (
	"maps"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// baselineSettings は、範囲にある領域で指定しなかったリポジトリ設定の観測結果である。
// テストが読まない設定を埋めるための値で、GitHub が返し得る組み合わせとは限らない（マージ方式がすべて無効、デフォルトブランチが空など）。
// そのため、値を読むテストは、基準の値に頼らず指定する。組で決まる設定は、組を一度に指定する関数で作る。
func baselineSettings() map[setting.Key]observation.SettingObservation[setting.Value] {
	immutable := false
	settings := map[setting.Key]observation.SettingObservation[setting.Value]{
		setting.DeleteBranchOnMerge: observation.Observed(setting.BoolValue(false)),
		setting.AllowAutoMerge:      observation.Observed(setting.BoolValue(false)),
		setting.AllowSquashMerge:    observation.Observed(setting.BoolValue(false)),
		setting.AllowMergeCommit:    observation.Observed(setting.BoolValue(false)),
		setting.AllowRebaseMerge:    observation.Observed(setting.BoolValue(false)),
		setting.AllowUpdateBranch:   observation.Observed(setting.BoolValue(false)),
		setting.SquashMergeCommit: observation.Observed(setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{
			Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages,
		})),
		setting.MergeCommit: observation.Observed(setting.MergeCommitDefaultValue(setting.MergeCommitDefault{
			Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle,
		})),
		setting.HasIssues:                            observation.Observed(setting.BoolValue(false)),
		setting.HasProjects:                          observation.Observed(setting.BoolValue(false)),
		setting.HasWiki:                              observation.Observed(setting.BoolValue(false)),
		setting.WebCommitSignoffRequired:             observation.Observed(setting.BoolValue(false)),
		setting.Description:                          observation.Observed(setting.FreeFormValue("")),
		setting.Homepage:                             observation.Observed(setting.FreeFormValue("")),
		setting.Topics:                               observation.Observed(setting.TopicsValue([]string{})),
		setting.IsTemplate:                           observation.Observed(setting.BoolValue(false)),
		setting.HasPullRequests:                      observation.Observed(setting.BoolValue(false)),
		setting.PullRequestCreation:                  observation.Observed(setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyAll)),
		setting.DefaultBranch:                        observation.Observed(setting.DefaultBranchValue("")),
		setting.DefaultWorkflowPermissions:           observation.Observed(setting.PermissionLevelValue(setting.PermissionRead)),
		setting.CanApprovePullRequestReviews:         observation.Observed(setting.BoolValue(false)),
		setting.ActionsAccessLevel:                   observation.Observed(setting.AccessLevelValue(setting.AccessNone)),
		setting.ForkPullRequestApproval:              observation.Observed(setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalFirstTimeContributors)),
		setting.PrivateForkPullRequestWorkflows:      observation.Observed(setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{})),
		setting.RetentionDays:                        observation.Observed(setting.RetentionDaysValue(0)),
		setting.OIDCSubject:                          observation.Observed(setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: &immutable})),
		setting.DependabotAlerts:                     observation.Observed(setting.BoolValue(false)),
		setting.DependabotSecurityUpdates:            observation.Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled)),
		setting.SecretScanningEnabled:                observation.Observed(setting.BoolValue(false)),
		setting.RepositoryPushProtection:             observation.Observed(setting.BoolValue(false)),
		setting.PrivateVulnerabilityReportingEnabled: observation.Observed(setting.BoolValue(false)),
	}
	maps.Copy(settings, newFixture([]Option{ActionsDisabled(), DefaultSetupNotConfigured()}).settings)
	return settings
}

// baselineMaximumAllowed は、範囲にある領域で指定しなかった、設定できる値の範囲の上限である。
// 保持日数の上限は、個人アカウントが所有する非公開リポジトリで GitHub が返した値にする (GitHub Actions 権限 API 仕様)。上限を比べるテストは、基準の値に頼らず指定する。
func baselineMaximumAllowed() map[setting.Key]int {
	return map[setting.Key]int{setting.RetentionDays: 400}
}

// baselineRepositoryVariables、baselineEnvironments、baselineRulesets は、範囲が読む一覧を指定しなかったときの、一つもない一覧である。
func baselineRepositoryVariables() observation.Variables {
	return observation.Variables{}
}

func baselineEnvironments() observation.Environments {
	return observation.Environments{}
}

func baselineRulesets() observation.Rulesets {
	return observation.Rulesets{Existing: observation.Observed[[]observation.Ruleset](nil)}
}
