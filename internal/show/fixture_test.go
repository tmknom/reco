package show

import (
	"net/http"

	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

const (
	repositoryPath                      = "/repos/owner/repo"
	actionsPermissionsPath              = "/repos/owner/repo/actions/permissions"
	selectedActionsPath                 = "/repos/owner/repo/actions/permissions/selected-actions"
	workflowPermissionsPath             = "/repos/owner/repo/actions/permissions/workflow"
	actionsAccessPath                   = "/repos/owner/repo/actions/permissions/access"
	forkPullRequestApprovalPath         = "/repos/owner/repo/actions/permissions/fork-pr-contributor-approval"
	privateForkPullRequestWorkflowsPath = "/repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos"
	retentionPath                       = "/repos/owner/repo/actions/permissions/artifact-and-log-retention"
	oidcSubjectPath                     = "/repos/owner/repo/actions/oidc/customization/sub"
	variablesPath                       = "/repos/owner/repo/actions/variables"
	environmentsPath                    = "/repos/owner/repo/environments"
	vulnerabilityAlertsPath             = "/repos/owner/repo/vulnerability-alerts"
	securityFixesPath                   = "/repos/owner/repo/automated-security-fixes"
	privateVulnerabilityReportingPath   = "/repos/owner/repo/private-vulnerability-reporting"
	codeScanningDefaultSetupPath        = "/repos/owner/repo/code-scanning/default-setup"
	rulesetsPath                        = "/repos/owner/repo/rulesets"

	// variableValueWithHTMLCharacters は、HTML 向けのエスケープの対象になる文字を含む Variable の値。
	variableValueWithHTMLCharacters = "a<b>&c"
	// uninterpretedMarker は、reco が解釈しないものの名前と、reco の知らない値に使う目印の文字列。出力に現れれば、検証していない文字列を出したことになる。
	uninterpretedMarker = "uninterpreted-marker-7f3a"
)

// privateObservationOfAllAreas は、すべての設定の領域を読み取り、Environment と Variable を一つも持たない非公開リポジトリの観測結果を返す。
// 公開リポジトリでだけ観測できる設定は、非公開のための観測不能にする。
// 呼び出すたびに新しい値を返すため、呼び出し側はフィールドを差し替えてよい。ポインタの指す先は共有しないが、書き換えずに差し替える。
func privateObservationOfAllAreas() observation.Result {
	return observation.Result{
		RepositoryID: 1,
		// General の値ごとの表示は writeGeneral のテストが確かめる。ここでは、GitHub が返し得る一つの値にする
		General: observation.General{
			DeleteBranchOnMerge: true, AllowSquashMerge: true,
			SquashMergeCommitDefault: observation.Observed(setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}),
			MergeCommitDefault:       observation.Observed(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}),
			WebCommitSignoffRequired: observation.Observed(false),
			Topics:                   observation.Observed([]string{}), IsTemplate: observation.Observed(false), HasPullRequests: observation.Observed(true),
			PullRequestCreationPolicy: observation.Observed(setting.PullRequestCreationPolicyAll),
			DefaultBranch:             "main",
		},
		ActionsPermissions: &observation.ActionsPermissions{
			Enabled:            true,
			AllowedActions:     observation.Observed(setting.AllowedActionsAll),
			SHAPinningRequired: observation.Observed(true),
			SelectedActions:    observation.Unavailable[setting.SelectedActionsCriteria](observation.UpperSettingState(setting.AllowedActions)),
		},
		WorkflowPermissions:     &observation.WorkflowPermissions{DefaultWorkflowPermissions: observation.Observed(setting.PermissionRead), CanApprovePullRequestReviews: false},
		ActionsAccess:           &observation.ActionsAccess{AccessLevel: observation.Observed(setting.AccessNone)},
		ForkPullRequestApproval: &observation.ForkPullRequestApproval{ApprovalPolicy: observation.Unavailable[setting.ForkPullRequestApprovalPolicy](observation.RepositoryVisibility(observation.VisibilityPrivate))},
		PrivateForkPullRequestWorkflows: &observation.PrivateForkPullRequestWorkflows{
			Conditions: observation.Observed(setting.PrivateForkPullRequestWorkflowConditions{}),
		},
		// 保持期間と上限を違う値にし、取り違えと、上限を値の位置に書く誤りを検出する
		Retention:           &observation.Retention{Days: 30, MaximumAllowedDays: 400},
		OIDCSubject:         &observation.OIDCSubject{Customization: observation.Observed(setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(false)})},
		RepositoryVariables: &observation.Variables{},
		Environments:        &observation.Environments{},
		Dependabot:          &observation.Dependabot{Alerts: true, SecurityUpdates: observation.Observed(setting.DependabotSecurityUpdatesEnabled)},
		SecretScanning: &observation.SecretScanning{
			Enabled: observation.Unavailable[bool](observation.RepositoryVisibility(observation.VisibilityPrivate)), PushProtection: observation.Unavailable[bool](observation.RepositoryVisibility(observation.VisibilityPrivate)),
		},
		PrivateVulnerabilityReporting: &observation.PrivateVulnerabilityReporting{Enabled: observation.Unavailable[bool](observation.RepositoryVisibility(observation.VisibilityPrivate))},
		CodeScanningDefaultSetup: &observation.CodeScanningDefaultSetup{
			State:       observation.Unavailable[setting.CodeScanningDefaultSetupState](observation.RepositoryVisibility(observation.VisibilityPrivate)),
			Languages:   observation.Unavailable[[]string](observation.RepositoryVisibility(observation.VisibilityPrivate)),
			QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.RepositoryVisibility(observation.VisibilityPrivate)),
			ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](observation.RepositoryVisibility(observation.VisibilityPrivate)),
		},
		Rulesets: &observation.Rulesets{Existing: observation.Unavailable[[]observation.Ruleset](observation.RepositoryVisibility(observation.VisibilityPrivate))},
	}
}

// publicObservationOfAllAreas は、すべての設定の領域を読み取り、Environment、Variable、Ruleset を一つも持たない公開リポジトリの観測結果を返す。
// 公開範囲によらない設定は privateObservationOfAllAreas と同じ値にし、公開範囲で観測できるかが変わる設定だけを公開リポジトリの観測にする。
// 非公開リポジトリでだけ観測できる設定は、公開のための観測不能にする。
func publicObservationOfAllAreas() observation.Result {
	observed := privateObservationOfAllAreas()
	observed.ActionsAccess = &observation.ActionsAccess{AccessLevel: observation.Unavailable[setting.AccessLevel](observation.RepositoryVisibility(observation.VisibilityPublic))}
	observed.ForkPullRequestApproval = &observation.ForkPullRequestApproval{ApprovalPolicy: observation.Observed(setting.ForkPullRequestApprovalFirstTimeContributors)}
	observed.PrivateForkPullRequestWorkflows = &observation.PrivateForkPullRequestWorkflows{
		Conditions: observation.Unavailable[setting.PrivateForkPullRequestWorkflowConditions](observation.RepositoryVisibility(observation.VisibilityPublic)),
	}
	observed.SecretScanning = &observation.SecretScanning{Enabled: observation.Observed(true), PushProtection: observation.Observed(true)}
	observed.PrivateVulnerabilityReporting = &observation.PrivateVulnerabilityReporting{Enabled: observation.Observed(false)}
	observed.CodeScanningDefaultSetup = &observation.CodeScanningDefaultSetup{
		State:       observation.Observed(setting.CodeScanningDefaultSetupNotConfigured),
		Languages:   observation.Unavailable[[]string](observation.UpperSettingState(setting.DefaultSetupState)),
		QuerySuite:  observation.Unavailable[setting.CodeScanningQuerySuite](observation.UpperSettingState(setting.DefaultSetupState)),
		ThreatModel: observation.Unavailable[setting.CodeScanningThreatModel](observation.UpperSettingState(setting.DefaultSetupState)),
	}
	observed.Rulesets = &observation.Rulesets{Existing: observation.Observed([]observation.Ruleset{})}
	return observed
}

// privateRepositoryRoutes は、Environment と Variable を持つ非公開リポジトリの、すべての設定の領域の読み取りへの応答を返す。
// 非公開のため、承認ポリシー、Private vulnerability reporting、CodeQL Default setup、Ruleset の取得を登録しない。送れば stub が登録のない要求として報告する。
func privateRepositoryRoutes() map[string]githubtest.Response {
	return map[string]githubtest.Response{
		"GET " + repositoryPath:                      githubtest.OK(githubtest.RepositoryBody{ID: 1, AllowAutoMerge: true, Private: true}.JSON()),
		"GET " + actionsPermissionsPath:              githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "local_only"}.JSON()),
		"GET " + workflowPermissionsPath:             githubtest.OK(githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "write", CanApprovePullRequestReviews: true}.JSON()),
		"GET " + actionsAccessPath:                   githubtest.OK(githubtest.ActionsAccessBody{AccessLevel: "user"}.JSON()),
		"GET " + privateForkPullRequestWorkflowsPath: githubtest.OK(githubtest.PrivateForkPullRequestWorkflowsBody{}.JSON()),
		"GET " + retentionPath:                       githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
		"GET " + oidcSubjectPath:                     githubtest.OK(githubtest.OIDCSubjectBody{IncludeClaimKeys: []string{"repo"}}.JSON()),
		"GET " + variablesPath: githubtest.OK(githubtest.VariablesBody{TotalCount: 1, Variables: []githubtest.VariableBody{
			{Name: "GO_VERSION", Value: "1.27"},
		}}.JSON()),
		"GET " + environmentsPath: githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 1, Environments: []githubtest.EnvironmentBody{
			{ID: 2, Name: "staging"},
		}}.JSON()),
		"GET " + environmentsPath + "/staging/variables": githubtest.OK(githubtest.VariablesBody{TotalCount: 1, Variables: []githubtest.VariableBody{
			{Name: "REGION", Value: "eu"},
		}}.JSON()),
		"GET " + vulnerabilityAlertsPath: {Status: http.StatusNoContent},
		"GET " + securityFixesPath:       githubtest.OK(githubtest.AutomatedSecurityFixesBody{Enabled: true, Paused: true}.JSON()),
	}
}

// publicRepositoryRoutes は、選択方式の Actions 許可ポリシー、Environment ごとに違う中の設定、解釈できる Ruleset と解釈しない部分を含む Ruleset を持つ、
// 公開リポジトリのすべての設定の領域の読み取りへの応答を返す。
// Environment は名前の順でない並び (staging、Production) で返し、並びと綴りを GitHub が返したまま保つ誤りを検出できるようにする。
// Repository Variable の値は <、>、& を含み、HTML 向けのエスケープを検出できるようにする。
// 解釈しない部分を含む Ruleset のルール型は uninterpretedMarker にし、解釈しなかったものの名前を出す誤りを検出できるようにする。
func publicRepositoryRoutes() map[string]githubtest.Response {
	waitTimer := 30
	return map[string]githubtest.Response{
		"GET " + repositoryPath: githubtest.OK(githubtest.RepositoryBody{
			ID: 1, AllowSquashMerge: true, HasPullRequests: true, Topics: []string{"go"}, Admin: true, SecretScanning: true,
		}.JSON()),
		"GET " + actionsPermissionsPath:      githubtest.OK(githubtest.ActionsPermissionsBody{AllowedActions: "selected", SHAPinningRequired: true}.JSON()),
		"GET " + selectedActionsPath:         githubtest.OK(githubtest.SelectedActionsBody{GitHubOwnedAllowed: true, PatternsAllowed: []string{"actions/*"}}.JSON()),
		"GET " + workflowPermissionsPath:     githubtest.OK(githubtest.WorkflowPermissionsBody{DefaultWorkflowPermissions: "read"}.JSON()),
		"GET " + forkPullRequestApprovalPath: githubtest.OK(githubtest.ForkPullRequestApprovalBody{ApprovalPolicy: "first_time_contributors"}.JSON()),
		"GET " + retentionPath:               githubtest.OK(githubtest.RetentionBody{Days: 90, MaximumAllowedDays: 400}.JSON()),
		"GET " + oidcSubjectPath:             githubtest.OK(githubtest.OIDCSubjectBody{UseDefault: true, UseImmutableSubject: true}.JSON()),
		"GET " + variablesPath: githubtest.OK(githubtest.VariablesBody{TotalCount: 1, Variables: []githubtest.VariableBody{
			{Name: "GO_VERSION", Value: variableValueWithHTMLCharacters},
		}}.JSON()),
		"GET " + environmentsPath: githubtest.OK(githubtest.EnvironmentsBody{TotalCount: 2, Environments: []githubtest.EnvironmentBody{
			{ID: 2, Name: "staging"},
			{
				ID: 3, Name: "Production", DeploymentBranchPolicy: &githubtest.DeploymentBranchPolicyBody{ProtectedBranches: true}, WaitTimer: &waitTimer,
				RequiredReviewers: &githubtest.RequiredReviewersBody{PreventSelfReview: true, Reviewers: []githubtest.ReviewerBody{{Type: "User", ID: 7}}},
				CanAdminsBypass:   true,
			},
		}}.JSON()),
		"GET " + environmentsPath + "/staging/variables": githubtest.OK(githubtest.VariablesBody{}.JSON()),
		"GET " + environmentsPath + "/Production/variables": githubtest.OK(githubtest.VariablesBody{TotalCount: 1, Variables: []githubtest.VariableBody{
			{Name: "REGION", Value: "eu"},
		}}.JSON()),
		"GET " + vulnerabilityAlertsPath:           {Status: http.StatusNoContent},
		"GET " + securityFixesPath:                 githubtest.OK(githubtest.AutomatedSecurityFixesBody{Enabled: true}.JSON()),
		"GET " + privateVulnerabilityReportingPath: githubtest.OK(githubtest.PrivateVulnerabilityReportingBody{Enabled: true}.JSON()),
		"GET " + codeScanningDefaultSetupPath: githubtest.OK(githubtest.CodeScanningDefaultSetupBody{
			State: "configured", Languages: []string{"go"}, QuerySuite: "extended", ThreatModel: "remote",
		}.JSON()),
		"GET " + rulesetsPath: githubtest.OK(githubtest.RulesetsBody{{ID: 10, Name: "main"}, {ID: 11, Name: "strict-review"}}.JSON()),
		"GET " + rulesetsPath + "/10": githubtest.OK(githubtest.RulesetBody{
			ID: 10, Name: "main", Target: "branch", Enforcement: "active", Include: []string{"~DEFAULT_BRANCH"}, Exclude: []string{},
			BypassActors: []githubtest.BypassActorBody{{ActorType: "RepositoryRole", ActorID: 5, BypassMode: "always"}},
			Rules:        []string{githubtest.DeletionRuleBody},
		}.JSON()),
		"GET " + rulesetsPath + "/11": githubtest.OK(githubtest.RulesetBody{
			ID: 11, Name: "strict-review", Target: "branch", Enforcement: "active", Include: []string{}, Exclude: []string{},
			Rules: []string{`{"type": "` + uninterpretedMarker + `"}`},
		}.JSON()),
	}
}
