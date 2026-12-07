package observation

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func TestResult_Setting(t *testing.T) {
	// 観測結果ごとに真偽値の設定を一つだけ真にし、どの設定も観測結果を通した値の並びがほかの設定とも定数とも異なるようにする。
	// 別の設定の値や定数を返す誤りを検出するため。
	observations := []Result{
		{General: General{DeleteBranchOnMerge: true}, WorkflowPermissions: &WorkflowPermissions{DefaultWorkflowPermissions: Observed(setting.PermissionWrite)}},
		{General: General{AllowAutoMerge: true}, WorkflowPermissions: &WorkflowPermissions{DefaultWorkflowPermissions: Observed(setting.PermissionRead)}},
		// 観測不能の default_workflow_permissions は同じ理由で写す
		{WorkflowPermissions: &WorkflowPermissions{DefaultWorkflowPermissions: Unavailable[setting.PermissionLevel](UnverifiableUnknownValue), CanApprovePullRequestReviews: true}},
	}
	yes, no := Observed(setting.BoolValue(true)), Observed(setting.BoolValue(false))
	write, read := Observed(setting.PermissionLevelValue(setting.PermissionWrite)), Observed(setting.PermissionLevelValue(setting.PermissionRead))
	unknown := Unavailable[setting.Value](UnverifiableUnknownValue)
	cases := []struct {
		key  setting.Key
		want []SettingObservation[setting.Value]
	}{
		{key: setting.DeleteBranchOnMerge, want: []SettingObservation[setting.Value]{yes, no, no}},
		{key: setting.AllowAutoMerge, want: []SettingObservation[setting.Value]{no, yes, no}},
		{key: setting.DefaultWorkflowPermissions, want: []SettingObservation[setting.Value]{write, read, unknown}},
		{key: setting.CanApprovePullRequestReviews, want: []SettingObservation[setting.Value]{no, no, yes}},
	}
	for _, tc := range cases {
		t.Run(string(tc.key)+" returns its observed value", func(t *testing.T) {
			for i, observed := range observations {
				if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want[i]) {
					t.Errorf("observations[%d].Setting(%q) = %v, want %v", i, tc.key, got, tc.want[i])
				}
			}
		})
	}
}

func TestResult_SettingOfGeneral(t *testing.T) {
	// 観測結果ごとに General の設定を一つだけ真にし、別の設定の値を返す誤りを検出する。
	observations := []Result{
		{General: General{AllowSquashMerge: true}},
		{General: General{AllowMergeCommit: true}},
		{General: General{AllowRebaseMerge: true}},
		{General: General{AllowUpdateBranch: true}},
		{General: General{HasIssues: true}},
		{General: General{HasProjects: true}},
		{General: General{HasWiki: true}},
	}
	keys := []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge, setting.AllowUpdateBranch, setting.HasIssues, setting.HasProjects, setting.HasWiki}
	for k, key := range keys {
		t.Run(string(key)+" returns its observed value", func(t *testing.T) {
			for i, observed := range observations {
				want := Observed(setting.BoolValue(i == k))
				if got := observed.Setting(setting.RepositorySettingUnit(key)); !reflect.DeepEqual(got, want) {
					t.Errorf("observations[%d].Setting(%q) = %v, want %v", i, key, got, want)
				}
			}
		})
	}
}

//trace:checks FR-004
func TestResult_SettingOfOptionalBoolSettings(t *testing.T) {
	cases := []struct {
		name     string
		key      setting.Key
		observed General
		want     SettingObservation[setting.Value]
	}{
		{
			name: "observed web_commit_signoff_required is returned", key: setting.WebCommitSignoffRequired,
			observed: General{WebCommitSignoffRequired: Observed(true), IsTemplate: Observed(false)}, want: Observed(setting.BoolValue(true)),
		},
		{
			name: "web_commit_signoff_required not returned stays unavailable", key: setting.WebCommitSignoffRequired,
			observed: General{WebCommitSignoffRequired: Unavailable[bool](UnverifiableNotReturned)}, want: Unavailable[setting.Value](UnverifiableNotReturned),
		},
		{
			name: "observed is_template is returned", key: setting.IsTemplate,
			observed: General{WebCommitSignoffRequired: Observed(false), IsTemplate: Observed(true)}, want: Observed(setting.BoolValue(true)),
		},
		{
			name: "observed has_pull_requests is returned", key: setting.HasPullRequests,
			observed: General{IsTemplate: Observed(true), HasPullRequests: Observed(false)}, want: Observed(setting.BoolValue(false)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := Result{General: tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestResult_SettingOfPullRequestCreationPolicy(t *testing.T) {
	cases := []struct {
		name     string
		observed SettingObservation[setting.PullRequestCreationPolicy]
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "observed policy is returned",
			observed: Observed(setting.PullRequestCreationPolicyCollaboratorsOnly),
			want:     Observed(setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyCollaboratorsOnly)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := Result{General: General{PullRequestCreationPolicy: tc.observed}}
			if got := observed.Setting(setting.RepositorySettingUnit(setting.PullRequestCreation)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestResult_SettingOfFreeFormSettings(t *testing.T) {
	observed := Result{General: General{Description: "reco", Homepage: ""}}
	cases := []struct {
		key  setting.Key
		want SettingObservation[setting.Value]
	}{
		{key: setting.Description, want: Observed(setting.FreeFormValue("reco"))},
		{key: setting.Homepage, want: Observed(setting.FreeFormValue(""))},
	}
	for _, tc := range cases {
		t.Run(string(tc.key)+" returns its observed free-form value", func(t *testing.T) {
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestResult_SettingOfDefaultBranch(t *testing.T) {
	observed := Result{General: General{DefaultBranch: "release/v1"}}
	want := Observed(setting.DefaultBranchValue("release/v1"))
	if got := observed.Setting(setting.RepositorySettingUnit(setting.DefaultBranch)); !reflect.DeepEqual(got, want) {
		t.Errorf("Setting() = %v, want %v", got, want)
	}
}

//trace:checks FR-004
func TestResult_SettingOfTopics(t *testing.T) {
	cases := []struct {
		name   string
		topics SettingObservation[[]string]
		want   SettingObservation[setting.Value]
	}{
		{name: "returned topics are observed in the returned order", topics: Observed([]string{"go", "cli"}), want: Observed(setting.TopicsValue([]string{"go", "cli"}))},
		{name: "topics not returned stay unavailable for the same reason", topics: Unavailable[[]string](UnverifiableNotReturned), want: Unavailable[setting.Value](UnverifiableNotReturned)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := Result{General: General{Topics: tc.topics}}
			if got := observed.Setting(setting.RepositorySettingUnit(setting.Topics)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestResult_SettingOfMergeMessages(t *testing.T) {
	squash := setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}
	merge := setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}
	cases := []struct {
		name     string
		observed General
		key      setting.Key
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "squash_merge_commit returns the observed pair",
			observed: General{SquashMergeCommitDefault: Observed(squash), MergeCommitDefault: Observed(merge)},
			key:      setting.SquashMergeCommit,
			want:     Observed(setting.SquashMergeCommitDefaultValue(squash)),
		},
		{
			name:     "merge_commit returns the observed pair",
			observed: General{SquashMergeCommitDefault: Observed(squash), MergeCommitDefault: Observed(merge)},
			key:      setting.MergeCommit,
			want:     Observed(setting.MergeCommitDefaultValue(merge)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := Result{General: tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 FR-005
func TestResult_SettingOfDependabot(t *testing.T) {
	cases := []struct {
		name     string
		observed Dependabot
		key      setting.Key
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "dependabot_alerts returns the observed enablement as a boolean",
			observed: Dependabot{Alerts: true, SecurityUpdates: Observed(setting.DependabotSecurityUpdatesDisabled)},
			key:      setting.DependabotAlerts,
			want:     Observed(setting.BoolValue(true)),
		},
		{
			name:     "dependabot_security_updates keeps the paused state",
			observed: Dependabot{Alerts: true, SecurityUpdates: Observed(setting.DependabotSecurityUpdatesPaused)},
			key:      setting.DependabotSecurityUpdates,
			want:     Observed(setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesPaused)),
		},
		{
			name:     "dependabot_security_updates of an unknown value stays unavailable for the same reason",
			observed: Dependabot{Alerts: true, SecurityUpdates: Unavailable[setting.DependabotSecurityUpdatesState](UnverifiableUnknownValue)},
			key:      setting.DependabotSecurityUpdates,
			want:     Unavailable[setting.Value](UnverifiableUnknownValue),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := Result{Dependabot: &tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 FR-005
func TestResult_SettingOfSecretScanning(t *testing.T) {
	private := Unavailable[bool](RepositoryVisibility(VisibilityPrivate))
	cases := []struct {
		name     string
		observed SecretScanning
		key      setting.Key
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "secret_scanning returns its own observed value",
			observed: SecretScanning{Enabled: Observed(true), PushProtection: Observed(false)},
			key:      setting.SecretScanningEnabled,
			want:     Observed(setting.BoolValue(true)),
		},
		{
			name:     "push protection returns its own observed value",
			observed: SecretScanning{Enabled: Observed(true), PushProtection: Observed(false)},
			key:      setting.RepositoryPushProtection,
			want:     Observed(setting.BoolValue(false)),
		},
		{
			name:     "secret_scanning on a private repository keeps the unavailable reason",
			observed: SecretScanning{Enabled: private, PushProtection: private},
			key:      setting.SecretScanningEnabled,
			want:     Unavailable[setting.Value](RepositoryVisibility(VisibilityPrivate)),
		},
		{
			name:     "push protection on a private repository keeps the unavailable reason",
			observed: SecretScanning{Enabled: private, PushProtection: private},
			key:      setting.RepositoryPushProtection,
			want:     Unavailable[setting.Value](RepositoryVisibility(VisibilityPrivate)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := Result{SecretScanning: &tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 FR-005
func TestResult_SettingOfPrivateVulnerabilityReporting(t *testing.T) {
	cases := []struct {
		name     string
		observed PrivateVulnerabilityReporting
		want     SettingObservation[setting.Value]
	}{
		{name: "observed enablement is a boolean", observed: PrivateVulnerabilityReporting{Enabled: Observed(true)}, want: Observed(setting.BoolValue(true))},
		{
			name:     "private repository keeps the unavailable reason",
			observed: PrivateVulnerabilityReporting{Enabled: Unavailable[bool](RepositoryVisibility(VisibilityPrivate))},
			want:     Unavailable[setting.Value](RepositoryVisibility(VisibilityPrivate)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := Result{PrivateVulnerabilityReporting: &tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(setting.PrivateVulnerabilityReportingEnabled)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 FR-005
func TestResult_SettingOfCodeScanningDefaultSetup(t *testing.T) {
	configured := CodeScanningDefaultSetup{
		State:       Observed(setting.CodeScanningDefaultSetupConfigured),
		Languages:   Observed([]string{"go", "actions"}),
		QuerySuite:  Observed(setting.CodeScanningQuerySuiteExtended),
		ThreatModel: Observed(setting.CodeScanningThreatModelRemoteAndLocal),
	}
	notConfigured := CodeScanningDefaultSetup{
		State:       Observed(setting.CodeScanningDefaultSetupNotConfigured),
		Languages:   Unavailable[[]string](UpperSettingState(setting.DefaultSetupState)),
		QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](UpperSettingState(setting.DefaultSetupState)),
		ThreatModel: Unavailable[setting.CodeScanningThreatModel](UpperSettingState(setting.DefaultSetupState)),
	}
	private := CodeScanningDefaultSetup{
		State:       Unavailable[setting.CodeScanningDefaultSetupState](RepositoryVisibility(VisibilityPrivate)),
		Languages:   Unavailable[[]string](RepositoryVisibility(VisibilityPrivate)),
		QuerySuite:  Unavailable[setting.CodeScanningQuerySuite](RepositoryVisibility(VisibilityPrivate)),
		ThreatModel: Unavailable[setting.CodeScanningThreatModel](RepositoryVisibility(VisibilityPrivate)),
	}
	cases := []struct {
		name     string
		observed CodeScanningDefaultSetup
		key      setting.Key
		want     SettingObservation[setting.Value]
	}{
		{name: "observed state is a default setup state", observed: configured, key: setting.DefaultSetupState, want: Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured))},
		{name: "observed languages keep their order", observed: configured, key: setting.DefaultSetupLanguages, want: Observed(setting.CodeScanningLanguagesValue([]string{"go", "actions"}))},
		{name: "observed query suite is a query suite", observed: configured, key: setting.DefaultSetupQuerySuite, want: Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended))},
		{name: "observed threat model is a threat model", observed: configured, key: setting.DefaultSetupThreatModel, want: Observed(setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal))},
		{name: "languages of a not configured setup keep the unavailable reason", observed: notConfigured, key: setting.DefaultSetupLanguages, want: Unavailable[setting.Value](UpperSettingState(setting.DefaultSetupState))},
		{
			name:     "private repository keeps the unavailable reason of the state",
			observed: private,
			key:      setting.DefaultSetupState,
			want:     Unavailable[setting.Value](RepositoryVisibility(VisibilityPrivate)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := Result{CodeScanningDefaultSetup: &tc.observed}
			if got := observed.Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestResult_SettingOfActionsPermissions(t *testing.T) {
	// 観測値の設定グループの許可パターンは、応答の並びと重複のまま運ばれることを確かめるため、順不同で重複を含める。
	criteria := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"b/*", "a/*", "b/*"}}
	cases := []struct {
		name     string
		observed ActionsPermissions
		key      setting.Key
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "enabled returns true observed for enabled actions",
			observed: ActionsPermissions{Enabled: true, AllowedActions: Observed(setting.AllowedActionsAll), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UpperSettingState(setting.AllowedActions))},
			key:      setting.ActionsEnabled,
			want:     Observed(setting.BoolValue(true)),
		},
		{
			name:     "enabled returns false observed, not unavailable, for disabled actions",
			observed: ActionsPermissions{AllowedActions: Unavailable[setting.AllowedActionsPolicy](UpperSettingState(setting.ActionsEnabled)), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UpperSettingState(setting.ActionsEnabled))},
			key:      setting.ActionsEnabled,
			want:     Observed(setting.BoolValue(false)),
		},
		{
			name:     "allowed_actions returns the observed policy",
			observed: ActionsPermissions{Enabled: true, AllowedActions: Observed(setting.AllowedActionsLocalOnly), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UpperSettingState(setting.AllowedActions))},
			key:      setting.AllowedActions,
			want:     Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly)),
		},
		{
			name:     "allowed_actions keeps the unavailable reason",
			observed: ActionsPermissions{AllowedActions: Unavailable[setting.AllowedActionsPolicy](UpperSettingState(setting.ActionsEnabled)), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UpperSettingState(setting.ActionsEnabled))},
			key:      setting.AllowedActions,
			want:     Unavailable[setting.Value](UpperSettingState(setting.ActionsEnabled)),
		},
		{
			name:     "sha_pinning_required returns the observed value",
			observed: ActionsPermissions{Enabled: true, AllowedActions: Observed(setting.AllowedActionsAll), SHAPinningRequired: Observed(true), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UpperSettingState(setting.AllowedActions))},
			key:      setting.SHAPinningRequired,
			want:     Observed(setting.BoolValue(true)),
		},
		{
			name:     "sha_pinning_required keeps the unavailable reason",
			observed: ActionsPermissions{AllowedActions: Unavailable[setting.AllowedActionsPolicy](UpperSettingState(setting.ActionsEnabled)), SHAPinningRequired: Unavailable[bool](UpperSettingState(setting.ActionsEnabled)), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UpperSettingState(setting.ActionsEnabled))},
			key:      setting.SHAPinningRequired,
			want:     Unavailable[setting.Value](UpperSettingState(setting.ActionsEnabled)),
		},
		{
			name:     "selected_actions returns the observed criteria as is",
			observed: ActionsPermissions{Enabled: true, AllowedActions: Observed(setting.AllowedActionsSelected), SelectedActions: Observed(criteria)},
			key:      setting.SelectedActions,
			want:     Observed(setting.SelectedActionsCriteriaValue(criteria)),
		},
		{
			name:     "selected_actions keeps the unavailable reason",
			observed: ActionsPermissions{Enabled: true, AllowedActions: Observed(setting.AllowedActionsAll), SelectedActions: Unavailable[setting.SelectedActionsCriteria](UpperSettingState(setting.AllowedActions))},
			key:      setting.SelectedActions,
			want:     Unavailable[setting.Value](UpperSettingState(setting.AllowedActions)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (Result{ActionsPermissions: &tc.observed}).Setting(setting.RepositorySettingUnit(tc.key)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %+v, want %+v", tc.key, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestResult_SettingOfActionsAccess(t *testing.T) {
	cases := []struct {
		name     string
		observed ActionsAccess
		want     SettingObservation[setting.Value]
	}{
		{name: "access_level returns the observed level", observed: ActionsAccess{AccessLevel: Observed(setting.AccessUser)}, want: Observed(setting.AccessLevelValue(setting.AccessUser))},
		{name: "access_level keeps the unavailable reason", observed: ActionsAccess{AccessLevel: Unavailable[setting.AccessLevel](RepositoryVisibility(VisibilityPublic))}, want: Unavailable[setting.Value](RepositoryVisibility(VisibilityPublic))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (Result{ActionsAccess: &tc.observed}).Setting(setting.RepositorySettingUnit(setting.ActionsAccessLevel)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %+v, want %+v", setting.ActionsAccessLevel, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004 QR-002
func TestResult_SettingOfForkPullRequestApproval(t *testing.T) {
	cases := []struct {
		name     string
		observed ForkPullRequestApproval
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "approval_policy returns the observed policy",
			observed: ForkPullRequestApproval{ApprovalPolicy: Observed(setting.ForkPullRequestApprovalFirstTimeContributors)},
			want:     Observed(setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalFirstTimeContributors)),
		},
		{
			name:     "approval_policy keeps the unavailable reason",
			observed: ForkPullRequestApproval{ApprovalPolicy: Unavailable[setting.ForkPullRequestApprovalPolicy](RepositoryVisibility(VisibilityPrivate))},
			want:     Unavailable[setting.Value](RepositoryVisibility(VisibilityPrivate)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (Result{ForkPullRequestApproval: &tc.observed}).Setting(setting.RepositorySettingUnit(setting.ForkPullRequestApproval)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %+v, want %+v", setting.ForkPullRequestApproval, got, tc.want)
			}
		})
	}
}

// TestResult_SettingOfRetentionDays は、保持日数の観測値を、上限と取り違えずに返すことを確かめる。
//
//trace:checks FR-004 QR-002
func TestResult_SettingOfRetentionDays(t *testing.T) {
	got := (Result{Retention: &Retention{Days: 30, MaximumAllowedDays: 400}}).Setting(setting.RepositorySettingUnit(setting.RetentionDays))
	if want := Observed(setting.RetentionDaysValue(30)); !reflect.DeepEqual(got, want) {
		t.Errorf("Setting(%q) = %+v, want %+v", setting.RetentionDays, got, want)
	}
}

//trace:checks FR-004 QR-002
func TestResult_SettingOfPrivateForkPullRequestWorkflows(t *testing.T) {
	conditions := setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}
	cases := []struct {
		name     string
		observed PrivateForkPullRequestWorkflows
		want     SettingObservation[setting.Value]
	}{
		{
			name:     "conditions return the observed four items",
			observed: PrivateForkPullRequestWorkflows{Conditions: Observed(conditions)},
			want:     Observed(setting.PrivateForkPullRequestWorkflowConditionsValue(conditions)),
		},
		{
			name:     "conditions keep the unavailable reason",
			observed: PrivateForkPullRequestWorkflows{Conditions: Unavailable[setting.PrivateForkPullRequestWorkflowConditions](RepositoryVisibility(VisibilityPublic))},
			want:     Unavailable[setting.Value](RepositoryVisibility(VisibilityPublic)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (Result{PrivateForkPullRequestWorkflows: &tc.observed}).Setting(setting.RepositorySettingUnit(setting.PrivateForkPullRequestWorkflows)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%q) = %+v, want %+v", setting.PrivateForkPullRequestWorkflows, got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestResult_SettingOfEnvironmentDeploymentBranchPolicy(t *testing.T) {
	// 別の Environment の方式を返す誤りと、宣言の名前を綴りのまま比べる誤りを検出するため、
	// 方式の異なる二つを並べ、ASCII の大小が違う宣言の名前で引く。
	patterns := []setting.DeploymentPattern{{Type: setting.DeploymentPatternBranch, Name: "main"}, {Type: setting.DeploymentPatternTag, Name: "v*"}}
	selected := setting.SelectedDeploymentBranchPolicy(patterns)
	readPatterns := Observed(DeploymentPatterns{Existing: patterns})
	observed := Result{Environments: &Environments{Existing: []Environment{
		{ID: 1, Name: "staging", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicyAll), Protection: unprotectedEnvironment()},
		{ID: 2, Name: "Production", DeploymentBranchPolicyMode: Observed(setting.DeploymentBranchPolicySelected), DeploymentPatterns: &readPatterns, Protection: unprotectedEnvironment()},
	}}}
	cases := []struct {
		name string
		unit setting.Unit
		want SettingObservation[setting.Value]
	}{
		{
			name: "declared name differing in ASCII case returns that environment's policy with its patterns",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, "production")),
			want: Observed(setting.DeploymentBranchPolicyValue(selected)),
		},
		{
			name: "absent environment returns ParentExistence(setting.EnvironmentResource)",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observed.Setting(tc.unit); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%v) = %+v, want %+v", tc.unit.String(), got, tc.want)
			}
		})
	}
}

// 別の Environment の担当者を返す誤りと、宣言の名前を綴りのまま比べる誤りを検出するため、
// 担当者の異なる二つを並べ、ASCII の大小が違う宣言の名前で引く。
//
//trace:checks FR-004
func TestResult_SettingOfEnvironmentReviewerSet(t *testing.T) {
	reviewers := []setting.Reviewer{{Type: setting.ReviewerUser, ID: 2}}
	observed := Result{Environments: &Environments{Existing: []Environment{
		{ID: 1, Name: "staging", Protection: EnvironmentProtection{ReviewerSet: Observed(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}}))}},
		{ID: 2, Name: "Production", Protection: EnvironmentProtection{ReviewerSet: Observed(setting.ReviewerSetOf(reviewers))}},
	}}}
	cases := []struct {
		name string
		unit setting.Unit
		want SettingObservation[setting.Value]
	}{
		{
			name: "declared name differing in ASCII case returns that environment's reviewers",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, mustEnvironmentName(t, "production")),
			want: Observed(setting.ReviewerSetValue(setting.ReviewerSetOf(reviewers))),
		},
		{
			name: "absent environment returns ParentExistence(setting.EnvironmentResource)",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observed.Setting(tc.unit); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%v) = %+v, want %+v", tc.unit.String(), got, tc.want)
			}
		})
	}
}

// 一つの Key をほかのメソッドへ届ける取り違えを検出するため、自己承認の禁止、待機時間、管理者による迂回の値が互いに異なる二つの Environment を並べ、
// ASCII の大小が違う宣言の名前で引く。
//
//trace:checks FR-004
func TestResult_SettingOfPreventSelfReviewWaitTimerAndAdminBypass(t *testing.T) {
	observed := Result{Environments: &Environments{Existing: []Environment{
		{ID: 1, Name: "staging", Protection: EnvironmentProtection{WaitTimer: Observed(5), ReviewerSet: Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: Observed(false), AdminBypass: true}},
		{ID: 2, Name: "Production", Protection: EnvironmentProtection{
			WaitTimer: Observed(30), ReviewerSet: Observed(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})), PreventSelfReview: Observed(true), AdminBypass: false,
		}},
	}}}
	cases := []struct {
		name string
		unit setting.Unit
		want SettingObservation[setting.Value]
	}{
		{
			name: "prevent_self_review of a declared name differing in ASCII case returns that environment's value",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, mustEnvironmentName(t, "production")),
			want: Observed(setting.BoolValue(true)),
		},
		{
			name: "prevent_self_review of an absent environment returns ParentExistence(setting.EnvironmentResource)",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource)),
		},
		{
			name: "wait_timer of a declared name differing in ASCII case returns that environment's minutes",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, mustEnvironmentName(t, "production")),
			want: Observed(setting.WaitTimerValue(30)),
		},
		{
			name: "wait_timer of an absent environment returns ParentExistence(setting.EnvironmentResource)",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, mustEnvironmentName(t, "qa")),
			want: Unavailable[setting.Value](ParentExistence(setting.EnvironmentResource)),
		},
		{
			name: "can_admins_bypass of a declared name differing in ASCII case returns that environment's value",
			unit: setting.EnvironmentSettingUnit(setting.EnvironmentAdminBypass, mustEnvironmentName(t, "production")),
			want: Observed(setting.BoolValue(false)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observed.Setting(tc.unit); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%v) = %+v, want %+v", tc.unit.String(), got, tc.want)
			}
		})
	}
}

//trace:checks FR-004
func TestResult_SettingOfRepositoryVariable(t *testing.T) {
	observed := Result{RepositoryVariables: &Variables{Existing: []Variable{{Name: "GO_VERSION", Value: "1.27"}}}}
	unit := setting.RepositoryVariableUnit(mustVariableName(t, "GO_VERSION"))
	if got, want := observed.Setting(unit), Observed(setting.VariableValue("1.27")); !reflect.DeepEqual(got, want) {
		t.Errorf("Setting(%v) = %+v, want %+v", unit.String(), got, want)
	}
}

// 同じ名前の Repository Variable を引く誤りと、Environment の名前を使わずに最初の Environment を引く誤りを検出するため、
// 同じ名前で値の異なる変数を、Repository と二つの Environment に置く。
//
//trace:checks FR-004
func TestResult_SettingOfEnvironmentVariable(t *testing.T) {
	observed := Result{
		RepositoryVariables: &Variables{Existing: []Variable{{Name: "REGION", Value: "repository"}}},
		Environments: &Environments{Existing: []Environment{
			{ID: 1, Name: "staging", Variables: &Variables{Existing: []Variable{{Name: "REGION", Value: "staging"}}}},
			{ID: 2, Name: "production", Variables: &Variables{Existing: []Variable{{Name: "REGION", Value: "production"}}}},
		}},
	}
	unit := setting.EnvironmentVariableUnit(mustEnvironmentName(t, "production"), mustVariableName(t, "REGION"))
	if got, want := observed.Setting(unit), Observed(setting.VariableValue("production")); !reflect.DeepEqual(got, want) {
		t.Errorf("Setting(%v) = %+v, want %+v", unit.String(), got, want)
	}
}

// Environment の名前を使わずに最初の Environment を引く誤りを検出するため、別の名前の Environment を先に置く。
//
//trace:checks FR-004
func TestResult_SettingOfEnvironmentResource(t *testing.T) {
	observed := Result{Environments: &Environments{Existing: []Environment{{ID: 1, Name: "staging"}, {ID: 2, Name: "Production"}}}}
	cases := []struct {
		name string
		unit setting.Unit
		want SettingObservation[setting.Value]
	}{
		{
			name: "declared name differing in ASCII case observes the environment as present",
			unit: setting.EnvironmentUnit(mustEnvironmentName(t, "production")),
			want: Observed(setting.Present()),
		},
		{
			name: "unlisted name observes the environment as absent",
			unit: setting.EnvironmentUnit(mustEnvironmentName(t, "qa")),
			want: Observed(setting.Absent()),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observed.Setting(tc.unit); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%v) = %+v, want %+v", tc.unit.String(), got, tc.want)
			}
		})
	}
}

// Ruleset の名前を使わずに最初の Ruleset を引く誤りを検出するため、別の名前の Ruleset を先に置く。
//
//trace:checks FR-004
func TestResult_SettingOfRulesetResource(t *testing.T) {
	observed := Result{Rulesets: &Rulesets{Existing: Observed([]Ruleset{
		InterpretedRuleset(1, "release", setting.Ruleset{Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementDisabled}),
		InterpretedRuleset(2, "Protect", interpretedRulesetValue()),
	})}}
	cases := []struct {
		name string
		unit setting.Unit
		want SettingObservation[setting.Value]
	}{
		{
			name: "declared name differing in ASCII case observes the value of the ruleset",
			unit: setting.RulesetUnit(mustRulesetName(t, "protect")),
			want: Observed(setting.RulesetValue(interpretedRulesetValue())),
		},
		{
			name: "unlisted name observes the ruleset as absent",
			unit: setting.RulesetUnit(mustRulesetName(t, "tags")),
			want: Observed(setting.Absent()),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := observed.Setting(tc.unit); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Setting(%v) = %+v, want %+v", tc.unit.String(), got, tc.want)
			}
		})
	}
}

func TestResult_SettingOfUnknownSettingPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Setting() did not panic for an unknown setting")
		}
	}()
	_ = Result{}.Setting(setting.RepositorySettingUnit("general.unknown"))
}

// TestResult_SettingOfOIDCSubject は、観測した3項目を落とさずに値にし、観測不能を同じ理由のまま返し、
// immutable を持たない観測値を不変条件の破れとして止めることを確かめる。
//
//trace:checks FR-004 QR-002
func TestResult_SettingOfOIDCSubject(t *testing.T) {
	unit := setting.RepositorySettingUnit(setting.OIDCSubject)
	t.Run("observation keeps all three items", func(t *testing.T) {
		customization := setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}, UseImmutableSubject: new(true)}
		got := (Result{OIDCSubject: &OIDCSubject{Customization: Observed(customization)}}).Setting(unit)
		if want := Observed(setting.OIDCSubjectCustomizationValue(customization)); !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(%q) = %+v, want %+v", setting.OIDCSubject, got, want)
		}
	})
	t.Run("not returned stays unavailable for the same reason", func(t *testing.T) {
		got := (Result{OIDCSubject: &OIDCSubject{Customization: Unavailable[setting.OIDCSubjectCustomization](UnverifiableNotReturned)}}).Setting(unit)
		if want := Unavailable[setting.Value](UnverifiableNotReturned); !reflect.DeepEqual(got, want) {
			t.Errorf("Setting(%q) = %+v, want %+v", setting.OIDCSubject, got, want)
		}
	})
	t.Run("observation without immutable panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("Setting() did not panic for an observation without use_immutable_subject")
			}
		}()
		_ = (Result{OIDCSubject: &OIDCSubject{Customization: Observed(setting.OIDCSubjectCustomization{UseDefault: true})}}).Setting(unit)
	})
}
func TestResult_NamedBranchExists(t *testing.T) {
	observed := Result{NamedBranch: &BranchExistence{Name: "develop", Exists: false}}
	if observed.NamedBranchExists("develop") {
		t.Errorf("NamedBranchExists(%q) = true, want false", "develop")
	}
	if !(Result{NamedBranch: &BranchExistence{Name: "develop", Exists: true}}).NamedBranchExists("develop") {
		t.Errorf("NamedBranchExists(%q) = false, want true", "develop")
	}
}

func TestResult_NamedBranchExistsOfUnreadBranchPanics(t *testing.T) {
	cases := []struct {
		name     string
		observed Result
	}{
		{name: "no branch read", observed: Result{}},
		{name: "another branch read", observed: Result{NamedBranch: &BranchExistence{Name: "Develop", Exists: true}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("NamedBranchExists() did not panic")
				}
			}()
			_ = tc.observed.NamedBranchExists("develop")
		})
	}
}
