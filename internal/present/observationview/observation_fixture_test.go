package observationview

import (
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// privateObservationOfAllAreas は、すべての設定の領域を読み取り、Environment と Variable を一つも持たない非公開リポジトリの観測結果を返す。
// 公開リポジトリでだけ観測できる設定は、非公開のための観測不能にする。
// options はこの関数が先に並べる指定のあとに当てるため、同じ設定やリポジトリリソースの一覧を指定すると、後の指定になる。
func privateObservationOfAllAreas(options ...observationtest.Option) observation.Result {
	private := observation.RepositoryVisibility(repository.VisibilityPrivate)
	base := []observationtest.Option{
		observationtest.RepositoryID(1),
		// General の値ごとの表示は writeGeneral のテストが確かめる。ここでは、GitHub が返し得る一つの値にする
		observationtest.Setting(setting.DeleteBranchOnMerge, setting.BoolValue(true)),
		observationtest.Setting(setting.AllowAutoMerge, setting.BoolValue(false)),
		observationtest.Setting(setting.AllowSquashMerge, setting.BoolValue(true)),
		observationtest.Setting(setting.AllowMergeCommit, setting.BoolValue(false)),
		observationtest.Setting(setting.AllowRebaseMerge, setting.BoolValue(false)),
		observationtest.Setting(setting.AllowUpdateBranch, setting.BoolValue(false)),
		observationtest.Setting(setting.SquashMergeCommit, setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{
			Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages,
		})),
		observationtest.Setting(setting.MergeCommit, setting.MergeCommitDefaultValue(setting.MergeCommitDefault{
			Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle,
		})),
		observationtest.Setting(setting.HasIssues, setting.BoolValue(false)),
		observationtest.Setting(setting.HasProjects, setting.BoolValue(false)),
		observationtest.Setting(setting.HasWiki, setting.BoolValue(false)),
		observationtest.Setting(setting.WebCommitSignoffRequired, setting.BoolValue(false)),
		observationtest.Setting(setting.Description, setting.FreeFormValue("")),
		observationtest.Setting(setting.Homepage, setting.FreeFormValue("")),
		observationtest.Setting(setting.Topics, setting.TopicsValue([]string{})),
		observationtest.Setting(setting.IsTemplate, setting.BoolValue(false)),
		observationtest.Setting(setting.HasPullRequests, setting.BoolValue(true)),
		observationtest.Setting(setting.PullRequestCreation, setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyAll)),
		observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("main")),
		observationtest.ActionsAllowing(observation.Observed(setting.AllowedActionsAll), observation.Observed(true)),
		observationtest.Setting(setting.DefaultWorkflowPermissions, setting.PermissionLevelValue(setting.PermissionRead)),
		observationtest.Setting(setting.CanApprovePullRequestReviews, setting.BoolValue(false)),
		observationtest.Setting(setting.ActionsAccessLevel, setting.AccessLevelValue(setting.AccessNone)),
		observationtest.Unavailable(setting.ForkPullRequestApproval, private),
		observationtest.Setting(setting.PrivateForkPullRequestWorkflows, setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{})),
		// 保持期間と上限を違う値にし、取り違えと、上限を値の位置に書く誤りを検出する
		observationtest.Setting(setting.RetentionDays, setting.RetentionDaysValue(30)),
		observationtest.MaximumAllowed(setting.RetentionDays, 400),
		observationtest.Setting(setting.OIDCSubject, setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(false)})),
		observationtest.RepositoryVariables(),
		observationtest.Environments(),
		observationtest.Setting(setting.DependabotAlerts, setting.BoolValue(true)),
		observationtest.Setting(setting.DependabotSecurityUpdates, setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled)),
		observationtest.Unavailable(setting.SecretScanningEnabled, private),
		observationtest.Unavailable(setting.RepositoryPushProtection, private),
		observationtest.Unavailable(setting.PrivateVulnerabilityReportingEnabled, private),
		observationtest.DefaultSetupUnavailable(private),
		observationtest.RulesetsUnavailable(private),
	}
	return observationtest.ResultIn(observation.EntireScope(), append(base, options...)...)
}

// publicObservationOfAllAreas は、すべての設定の領域を読み取り、Environment、Variable、Ruleset を一つも持たない公開リポジトリの観測結果を返す。
// 公開範囲によらない設定は privateObservationOfAllAreas と同じ値にし、公開範囲で観測できるかが変わる設定だけを公開リポジトリの観測にする。
// 非公開リポジトリでだけ観測できる設定は、公開のための観測不能にする。
// options は privateObservationOfAllAreas と同じく、この関数が先に並べる指定のあとに当てる。
func publicObservationOfAllAreas(options ...observationtest.Option) observation.Result {
	public := observation.RepositoryVisibility(repository.VisibilityPublic)
	visibility := []observationtest.Option{
		observationtest.Unavailable(setting.ActionsAccessLevel, public),
		observationtest.Setting(setting.ForkPullRequestApproval, setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalFirstTimeContributors)),
		observationtest.Unavailable(setting.PrivateForkPullRequestWorkflows, public),
		observationtest.Setting(setting.SecretScanningEnabled, setting.BoolValue(true)),
		observationtest.Setting(setting.RepositoryPushProtection, setting.BoolValue(true)),
		observationtest.Setting(setting.PrivateVulnerabilityReportingEnabled, setting.BoolValue(false)),
		observationtest.DefaultSetupNotConfigured(),
		observationtest.Rulesets(),
	}
	return privateObservationOfAllAreas(append(visibility, options...)...)
}
