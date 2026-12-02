package configuration

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

// TestDesiredState_ManagedSettings は、管理範囲の管理設定を期待値とともに、リポジトリ設定、Repository Variable、Environment ごとの順に列挙することを確かめる。
//
//trace:checks FR-001
func TestDesiredState_ManagedSettings(t *testing.T) {
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	region, debug := mustVariableName(t, "REGION"), mustVariableName(t, "DEBUG")
	protected := setting.DeploymentBranchPolicy{Mode: setting.DeploymentBranchPolicyProtectedBranches}

	t.Run("declared settings are listed with their desired values in the order of the management units and the declarations", func(t *testing.T) {
		desired := DesiredState{
			Dependabot:          Dependabot{Alerts: new(false)},
			General:             General{AllowAutoMerge: new(true)},
			RepositoryVariables: []VariableDeclaration{{Name: region, Desired: setting.VariableValue("eu")}, {Name: debug, Desired: setting.VariableValue("")}},
			Environments: []EnvironmentDeclaration{
				{Name: staging, DeploymentBranchPolicy: &protected, Variables: []VariableDeclaration{{Name: region, Desired: setting.VariableValue("us")}}},
				{Name: production},
			},
		}
		want := []ManagedSetting{
			{Unit: setting.Unit{Key: setting.AllowAutoMerge}, Desired: setting.BoolValue(true)},
			{Unit: setting.Unit{Key: setting.DependabotAlerts}, Desired: setting.BoolValue(false)},
			{Unit: setting.Unit{Key: setting.RepositoryVariable, Variable: region}, Desired: setting.VariableValue("eu")},
			{Unit: setting.Unit{Key: setting.RepositoryVariable, Variable: debug}, Desired: setting.VariableValue("")},
			{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: staging}, Desired: setting.Present()},
			{Unit: setting.Unit{Key: setting.EnvironmentDeploymentBranchPolicy, Environment: staging}, Desired: setting.DeploymentBranchPolicyValue(protected)},
			{Unit: setting.Unit{Key: setting.EnvironmentVariable, Environment: staging, Variable: region}, Desired: setting.VariableValue("us")},
			{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Desired: setting.Present()},
		}
		if got := desired.ManagedSettings(); !reflect.DeepEqual(got, want) {
			t.Errorf("ManagedSettings() =\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("reviewers sit between the deployment branch policy and the variables, and an empty set is still managed", func(t *testing.T) {
		reviewers := setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})
		none := setting.ReviewerSetOf(nil)
		desired := DesiredState{
			Environments: []EnvironmentDeclaration{
				{Name: staging, DeploymentBranchPolicy: &protected, ReviewerSet: &reviewers, Variables: []VariableDeclaration{{Name: region, Desired: setting.VariableValue("us")}}},
				{Name: production, ReviewerSet: &none},
			},
		}
		want := []ManagedSetting{
			{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: staging}, Desired: setting.Present()},
			{Unit: setting.Unit{Key: setting.EnvironmentDeploymentBranchPolicy, Environment: staging}, Desired: setting.DeploymentBranchPolicyValue(protected)},
			{Unit: setting.Unit{Key: setting.EnvironmentReviewerSet, Environment: staging}, Desired: setting.ReviewerSetValue(reviewers)},
			{Unit: setting.Unit{Key: setting.EnvironmentVariable, Environment: staging, Variable: region}, Desired: setting.VariableValue("us")},
			{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Desired: setting.Present()},
			{Unit: setting.Unit{Key: setting.EnvironmentReviewerSet, Environment: production}, Desired: setting.ReviewerSetValue(none)},
		}
		if got := desired.ManagedSettings(); !reflect.DeepEqual(got, want) {
			t.Errorf("ManagedSettings() =\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("omitted reviewers create no managed setting", func(t *testing.T) {
		for _, m := range (DesiredState{Environments: []EnvironmentDeclaration{{Name: production}}}).ManagedSettings() {
			if m.Unit.Key == setting.EnvironmentReviewerSet {
				t.Errorf("ManagedSettings() contains %+v, want no reviewers setting", m)
			}
		}
	})

	t.Run("self review prevention and wait timer sit between the reviewers and the variables", func(t *testing.T) {
		reviewers := setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}})
		desired := DesiredState{
			Environments: []EnvironmentDeclaration{
				{Name: staging, ReviewerSet: &reviewers, PreventSelfReview: new(true), WaitTimer: new(30), Variables: []VariableDeclaration{{Name: region, Desired: setting.VariableValue("us")}}},
				{Name: production, PreventSelfReview: new(false), WaitTimer: new(0)},
			},
		}
		want := []ManagedSetting{
			{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: staging}, Desired: setting.Present()},
			{Unit: setting.Unit{Key: setting.EnvironmentReviewerSet, Environment: staging}, Desired: setting.ReviewerSetValue(reviewers)},
			{Unit: setting.Unit{Key: setting.EnvironmentPreventSelfReview, Environment: staging}, Desired: setting.BoolValue(true)},
			{Unit: setting.Unit{Key: setting.EnvironmentWaitTimer, Environment: staging}, Desired: setting.WaitTimerValue(30)},
			{Unit: setting.Unit{Key: setting.EnvironmentVariable, Environment: staging, Variable: region}, Desired: setting.VariableValue("us")},
			{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Desired: setting.Present()},
			{Unit: setting.Unit{Key: setting.EnvironmentPreventSelfReview, Environment: production}, Desired: setting.BoolValue(false)},
			{Unit: setting.Unit{Key: setting.EnvironmentWaitTimer, Environment: production}, Desired: setting.WaitTimerValue(0)},
		}
		if got := desired.ManagedSettings(); !reflect.DeepEqual(got, want) {
			t.Errorf("ManagedSettings() =\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("admin bypass sits between the wait timer and the variables", func(t *testing.T) {
		desired := DesiredState{
			Environments: []EnvironmentDeclaration{
				{Name: staging, WaitTimer: new(30), AdminBypass: new(false), Variables: []VariableDeclaration{{Name: region, Desired: setting.VariableValue("us")}}},
				{Name: production, AdminBypass: new(true)},
			},
		}
		want := []ManagedSetting{
			{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: staging}, Desired: setting.Present()},
			{Unit: setting.Unit{Key: setting.EnvironmentWaitTimer, Environment: staging}, Desired: setting.WaitTimerValue(30)},
			{Unit: setting.Unit{Key: setting.EnvironmentAdminBypass, Environment: staging}, Desired: setting.BoolValue(false)},
			{Unit: setting.Unit{Key: setting.EnvironmentVariable, Environment: staging, Variable: region}, Desired: setting.VariableValue("us")},
			{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Desired: setting.Present()},
			{Unit: setting.Unit{Key: setting.EnvironmentAdminBypass, Environment: production}, Desired: setting.BoolValue(true)},
		}
		if got := desired.ManagedSettings(); !reflect.DeepEqual(got, want) {
			t.Errorf("ManagedSettings() =\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("omitted self review prevention, wait timer, and admin bypass create no managed setting", func(t *testing.T) {
		for _, m := range (DesiredState{Environments: []EnvironmentDeclaration{{Name: production}}}).ManagedSettings() {
			if m.Unit.Key == setting.EnvironmentPreventSelfReview || m.Unit.Key == setting.EnvironmentWaitTimer || m.Unit.Key == setting.EnvironmentAdminBypass {
				t.Errorf("ManagedSettings() contains %+v, want neither setting", m)
			}
		}
	})

	t.Run("rulesets follow the environments in the declared order with their desired values", func(t *testing.T) {
		zeta, alpha := mustRulesetName(t, "zeta"), mustRulesetName(t, "alpha")
		desired := DesiredState{
			Environments: []EnvironmentDeclaration{{Name: production}},
			Rulesets: []RulesetDeclaration{
				{Name: zeta, Desired: setting.RulesetValue(baseRuleset())},
				{Name: alpha, Desired: setting.RulesetValue(setting.Ruleset{Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementDisabled})},
			},
		}
		want := []ManagedSetting{
			{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Desired: setting.Present()},
			{Unit: setting.Unit{Key: setting.RulesetResource, Ruleset: zeta}, Desired: setting.RulesetValue(baseRuleset())},
			{Unit: setting.Unit{Key: setting.RulesetResource, Ruleset: alpha}, Desired: setting.RulesetValue(setting.Ruleset{Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementDisabled})},
		}
		if got := desired.ManagedSettings(); !reflect.DeepEqual(got, want) {
			t.Errorf("ManagedSettings() =\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("an environment declared absent has only the absent environment resource, in the declared order", func(t *testing.T) {
		desired := DesiredState{
			Environments: []EnvironmentDeclaration{
				{Name: staging, DeclaredAbsent: true, WaitTimer: new(30), Variables: []VariableDeclaration{{Name: region, Desired: setting.VariableValue("us")}}},
				{Name: production},
			},
		}
		want := []ManagedSetting{
			{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: staging}, Desired: setting.Absent()},
			{Unit: setting.Unit{Key: setting.EnvironmentResource, Environment: production}, Desired: setting.Present()},
		}
		if got := desired.ManagedSettings(); !reflect.DeepEqual(got, want) {
			t.Errorf("ManagedSettings() =\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("a setting group is one managed setting per key, after allow_update_branch", func(t *testing.T) {
		squash := setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessageBlank}
		merge := setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle}
		desired := DesiredState{General: General{AllowUpdateBranch: new(true), SquashMergeCommit: &squash, MergeCommit: &merge}}
		want := []ManagedSetting{
			{Unit: setting.Unit{Key: setting.AllowUpdateBranch}, Desired: setting.BoolValue(true)},
			{Unit: setting.Unit{Key: setting.SquashMergeCommit}, Desired: setting.SquashMergeCommitDefaultValue(squash)},
			{Unit: setting.Unit{Key: setting.MergeCommit}, Desired: setting.MergeCommitDefaultValue(merge)},
		}
		if got := desired.ManagedSettings(); !reflect.DeepEqual(got, want) {
			t.Errorf("ManagedSettings() =\n%+v\nwant\n%+v", got, want)
		}
	})

	t.Run("nothing declared lists no managed settings", func(t *testing.T) {
		if got := (DesiredState{}).ManagedSettings(); len(got) != 0 {
			t.Errorf("ManagedSettings() = %+v, want none", got)
		}
	})
}

//trace:checks FR-001
func TestDesiredState_value(t *testing.T) {
	squash := setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}
	merge := setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}
	cases := []struct {
		name    string
		desired DesiredState
		key     setting.Key
		want    setting.Value
		wantOK  bool
	}{
		{name: "declared delete_branch_on_merge returns its desired value", desired: DesiredState{General: General{DeleteBranchOnMerge: new(false)}}, key: setting.DeleteBranchOnMerge, want: setting.BoolValue(false), wantOK: true},
		{name: "declared allow_auto_merge returns its desired value", desired: DesiredState{General: General{AllowAutoMerge: new(true)}}, key: setting.AllowAutoMerge, want: setting.BoolValue(true), wantOK: true},
		{name: "declared default_workflow_permissions returns its desired value", desired: DesiredState{WorkflowPermissions: WorkflowPermissions{DefaultWorkflowPermissions: new(setting.PermissionRead)}}, key: setting.DefaultWorkflowPermissions, want: setting.PermissionLevelValue(setting.PermissionRead), wantOK: true},
		{name: "declared can_approve_pull_request_reviews returns its desired value", desired: DesiredState{WorkflowPermissions: WorkflowPermissions{CanApprovePullRequestReviews: new(false)}}, key: setting.CanApprovePullRequestReviews, want: setting.BoolValue(false), wantOK: true},
		{name: "declared allowed_actions returns its desired value", desired: DesiredState{ActionsPermissions: ActionsPermissions{AllowedActions: new(setting.AllowedActionsLocalOnly)}}, key: setting.AllowedActions, want: setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly), wantOK: true},
		{name: "declared selected_actions returns its desired value with empty patterns kept non-nil", desired: DesiredState{ActionsPermissions: ActionsPermissions{AllowedActions: new(setting.AllowedActionsSelected), SelectedActions: &setting.SelectedActionsCriteria{VerifiedAllowed: true, PatternsAllowed: []string{}}}}, key: setting.SelectedActions, want: setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{VerifiedAllowed: true, PatternsAllowed: []string{}}), wantOK: true},
		{name: "declared enabled returns its desired value", desired: DesiredState{ActionsPermissions: ActionsPermissions{Enabled: new(false)}}, key: setting.ActionsEnabled, want: setting.BoolValue(false), wantOK: true},
		{name: "declared sha_pinning_required returns its desired value", desired: DesiredState{ActionsPermissions: ActionsPermissions{SHAPinningRequired: new(false)}}, key: setting.SHAPinningRequired, want: setting.BoolValue(false), wantOK: true},
		{name: "declared access_level returns its desired value", desired: DesiredState{ActionsAccess: ActionsAccess{AccessLevel: new(setting.AccessNone)}}, key: setting.ActionsAccessLevel, want: setting.AccessLevelValue(setting.AccessNone), wantOK: true},
		{name: "omitted access_level is outside the management scope", desired: DesiredState{WorkflowPermissions: WorkflowPermissions{CanApprovePullRequestReviews: new(true)}}, key: setting.ActionsAccessLevel, wantOK: false},
		{name: "declared approval_policy returns its desired value", desired: DesiredState{ForkPullRequestApproval: ForkPullRequestApproval{ApprovalPolicy: new(setting.ForkPullRequestApprovalFirstTimeContributors)}}, key: setting.ForkPullRequestApproval, want: setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalFirstTimeContributors), wantOK: true},
		{name: "declared fork_pr_workflows_private_repos returns its desired value", desired: DesiredState{PrivateForkPullRequestWorkflows: PrivateForkPullRequestWorkflows{Conditions: &setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}}}, key: setting.PrivateForkPullRequestWorkflows, want: setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}), wantOK: true},
		{name: "omitted fork_pr_workflows_private_repos is outside the management scope", desired: DesiredState{ForkPullRequestApproval: ForkPullRequestApproval{ApprovalPolicy: new(setting.ForkPullRequestApprovalFirstTimeContributors)}}, key: setting.PrivateForkPullRequestWorkflows, wantOK: false},
		{name: "declared retention days returns its desired value", desired: DesiredState{Retention: Retention{Days: new(30)}}, key: setting.RetentionDays, want: setting.RetentionDaysValue(30), wantOK: true},
		{name: "omitted retention days is outside the management scope", desired: DesiredState{ActionsAccess: ActionsAccess{AccessLevel: new(setting.AccessNone)}}, key: setting.RetentionDays, wantOK: false},
		{name: "declared oidc_subject returns its desired value", desired: DesiredState{OIDCSubject: OIDCSubject{Customization: &setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo"}, UseImmutableSubject: new(false)}}}, key: setting.OIDCSubject, want: setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo"}, UseImmutableSubject: new(false)}), wantOK: true},
		{name: "omitted oidc_subject is outside the management scope", desired: DesiredState{Retention: Retention{Days: new(30)}}, key: setting.OIDCSubject, wantOK: false},
		{name: "omitted approval_policy is outside the management scope", desired: DesiredState{ActionsAccess: ActionsAccess{AccessLevel: new(setting.AccessNone)}}, key: setting.ForkPullRequestApproval, wantOK: false},
		{name: "omitted sha_pinning_required is outside the management scope", desired: DesiredState{ActionsPermissions: ActionsPermissions{AllowedActions: new(setting.AllowedActionsAll)}}, key: setting.SHAPinningRequired, wantOK: false},
		{name: "omitted allowed_actions is outside the management scope", desired: DesiredState{WorkflowPermissions: WorkflowPermissions{CanApprovePullRequestReviews: new(true)}}, key: setting.AllowedActions, wantOK: false},
		{name: "omitted selected_actions is outside the management scope", desired: DesiredState{ActionsPermissions: ActionsPermissions{AllowedActions: new(setting.AllowedActionsAll)}}, key: setting.SelectedActions, wantOK: false},
		{name: "declared allow_squash_merge returns its desired value", desired: DesiredState{General: General{AllowSquashMerge: new(true)}}, key: setting.AllowSquashMerge, want: setting.BoolValue(true), wantOK: true},
		{name: "declared allow_merge_commit returns its desired value", desired: DesiredState{General: General{AllowMergeCommit: new(true)}}, key: setting.AllowMergeCommit, want: setting.BoolValue(true), wantOK: true},
		{name: "declared allow_rebase_merge returns its desired value", desired: DesiredState{General: General{AllowRebaseMerge: new(true)}}, key: setting.AllowRebaseMerge, want: setting.BoolValue(true), wantOK: true},
		{name: "declared allow_update_branch returns its desired value", desired: DesiredState{General: General{AllowUpdateBranch: new(true)}}, key: setting.AllowUpdateBranch, want: setting.BoolValue(true), wantOK: true},
		{name: "declared squash_merge_commit returns its desired value", desired: DesiredState{General: General{SquashMergeCommit: &squash}}, key: setting.SquashMergeCommit, want: setting.SquashMergeCommitDefaultValue(squash), wantOK: true},
		{name: "declared merge_commit returns its desired value", desired: DesiredState{General: General{MergeCommit: &merge}}, key: setting.MergeCommit, want: setting.MergeCommitDefaultValue(merge), wantOK: true},
		{name: "declared has_issues returns its desired value", desired: DesiredState{General: General{HasIssues: new(true)}}, key: setting.HasIssues, want: setting.BoolValue(true), wantOK: true},
		{name: "declared has_projects returns its desired value", desired: DesiredState{General: General{HasProjects: new(true)}}, key: setting.HasProjects, want: setting.BoolValue(true), wantOK: true},
		{name: "declared has_wiki returns its desired value", desired: DesiredState{General: General{HasWiki: new(true)}}, key: setting.HasWiki, want: setting.BoolValue(true), wantOK: true},
		{name: "declared web_commit_signoff_required returns its desired value", desired: DesiredState{General: General{WebCommitSignoffRequired: new(true)}}, key: setting.WebCommitSignoffRequired, want: setting.BoolValue(true), wantOK: true},
		{name: "omitted has_issues is outside the management scope", desired: DesiredState{General: General{HasProjects: new(true), HasWiki: new(true), WebCommitSignoffRequired: new(true)}}, key: setting.HasIssues, wantOK: false},
		{name: "omitted has_projects is outside the management scope", desired: DesiredState{General: General{HasIssues: new(true), HasWiki: new(true), WebCommitSignoffRequired: new(true)}}, key: setting.HasProjects, wantOK: false},
		{name: "omitted has_wiki is outside the management scope", desired: DesiredState{General: General{HasIssues: new(true), HasProjects: new(true), WebCommitSignoffRequired: new(true)}}, key: setting.HasWiki, wantOK: false},
		{name: "declared description returns its desired value", desired: DesiredState{General: General{Description: new("reco")}}, key: setting.Description, want: setting.FreeFormValue("reco"), wantOK: true},
		{name: "description declared empty returns the unset value", desired: DesiredState{General: General{Description: new("")}}, key: setting.Description, want: setting.FreeFormValue(""), wantOK: true},
		{name: "omitted description is outside the management scope", desired: DesiredState{General: General{Homepage: new("")}}, key: setting.Description, wantOK: false},
		{name: "declared homepage returns its desired value", desired: DesiredState{General: General{Homepage: new("https://example.com")}}, key: setting.Homepage, want: setting.FreeFormValue("https://example.com"), wantOK: true},
		{name: "declared topics return their desired value", desired: DesiredState{General: General{Topics: []string{"go", "cli"}}}, key: setting.Topics, want: setting.TopicsValue([]string{"go", "cli"}), wantOK: true},
		{name: "topics declared empty return no topics as the desired value", desired: DesiredState{General: General{Topics: []string{}}}, key: setting.Topics, want: setting.TopicsValue([]string{}), wantOK: true},
		{name: "omitted topics are outside the management scope", desired: DesiredState{General: General{Homepage: new("")}}, key: setting.Topics, wantOK: false},
		{name: "declared is_template returns its desired value", desired: DesiredState{General: General{IsTemplate: new(true)}}, key: setting.IsTemplate, want: setting.BoolValue(true), wantOK: true},
		{name: "omitted is_template is outside the management scope", desired: DesiredState{General: General{WebCommitSignoffRequired: new(true)}}, key: setting.IsTemplate, wantOK: false},
		{name: "declared has_pull_requests returns its desired value", desired: DesiredState{General: General{HasPullRequests: new(false)}}, key: setting.HasPullRequests, want: setting.BoolValue(false), wantOK: true},
		{name: "omitted has_pull_requests is outside the management scope", desired: DesiredState{General: General{IsTemplate: new(true)}}, key: setting.HasPullRequests, wantOK: false},
		{
			name: "declared pull_request_creation_policy returns its desired value", desired: DesiredState{General: General{PullRequestCreationPolicy: new(setting.PullRequestCreationPolicyCollaboratorsOnly)}},
			key: setting.PullRequestCreation, want: setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyCollaboratorsOnly), wantOK: true,
		},
		{name: "omitted pull_request_creation_policy is outside the management scope", desired: DesiredState{General: General{HasPullRequests: new(true)}}, key: setting.PullRequestCreation, wantOK: false},
		{name: "declared default_branch returns its desired value", desired: DesiredState{General: General{DefaultBranch: new("develop")}}, key: setting.DefaultBranch, want: setting.DefaultBranchValue("develop"), wantOK: true},
		{name: "omitted default_branch is outside the management scope", desired: DesiredState{General: General{HasPullRequests: new(true)}}, key: setting.DefaultBranch, wantOK: false},
		{name: "omitted homepage is outside the management scope", desired: DesiredState{General: General{Description: new("")}}, key: setting.Homepage, wantOK: false},
		{name: "omitted web_commit_signoff_required is outside the management scope", desired: DesiredState{General: General{HasIssues: new(true), HasProjects: new(true), HasWiki: new(true)}}, key: setting.WebCommitSignoffRequired, wantOK: false},
		{name: "omitted squash_merge_commit is outside the management scope", desired: DesiredState{General: General{MergeCommit: &merge}}, key: setting.SquashMergeCommit, wantOK: false},
		{name: "omitted merge_commit is outside the management scope", desired: DesiredState{General: General{SquashMergeCommit: &squash}}, key: setting.MergeCommit, wantOK: false},
		{name: "omitted allow_squash_merge is outside the management scope", desired: DesiredState{General: General{AllowMergeCommit: new(true)}}, key: setting.AllowSquashMerge, wantOK: false},
		{name: "omitted allow_merge_commit is outside the management scope", desired: DesiredState{General: General{AllowRebaseMerge: new(true)}}, key: setting.AllowMergeCommit, wantOK: false},
		{name: "omitted allow_rebase_merge is outside the management scope", desired: DesiredState{General: General{AllowUpdateBranch: new(true)}}, key: setting.AllowRebaseMerge, wantOK: false},
		{name: "omitted allow_update_branch is outside the management scope", desired: DesiredState{General: General{AllowSquashMerge: new(true)}}, key: setting.AllowUpdateBranch, wantOK: false},
		{name: "omitted delete_branch_on_merge is outside the management scope", desired: DesiredState{General: General{AllowAutoMerge: new(true)}}, key: setting.DeleteBranchOnMerge, wantOK: false},
		{name: "omitted allow_auto_merge is outside the management scope", desired: DesiredState{General: General{DeleteBranchOnMerge: new(true)}}, key: setting.AllowAutoMerge, wantOK: false},
		{name: "omitted default_workflow_permissions is outside the management scope", desired: DesiredState{WorkflowPermissions: WorkflowPermissions{CanApprovePullRequestReviews: new(true)}}, key: setting.DefaultWorkflowPermissions, wantOK: false},
		{name: "declared dependabot_alerts returns its desired value", desired: DesiredState{Dependabot: Dependabot{Alerts: new(false)}}, key: setting.DependabotAlerts, want: setting.BoolValue(false), wantOK: true},
		{name: "declared dependabot_security_updates true returns enabled security updates", desired: DesiredState{Dependabot: Dependabot{SecurityUpdates: new(true)}}, key: setting.DependabotSecurityUpdates, want: setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled), wantOK: true},
		{name: "omitted dependabot_alerts is outside the management scope", desired: DesiredState{Dependabot: Dependabot{SecurityUpdates: new(true)}}, key: setting.DependabotAlerts, wantOK: false},
		{name: "omitted dependabot_security_updates is outside the management scope", desired: DesiredState{Dependabot: Dependabot{Alerts: new(true)}}, key: setting.DependabotSecurityUpdates, wantOK: false},
		{name: "declared secret_scanning returns its desired value", desired: DesiredState{SecretScanning: SecretScanning{Enabled: new(false)}}, key: setting.SecretScanningEnabled, want: setting.BoolValue(false), wantOK: true},
		{name: "declared push protection returns its desired value", desired: DesiredState{SecretScanning: SecretScanning{PushProtection: new(true)}}, key: setting.RepositoryPushProtection, want: setting.BoolValue(true), wantOK: true},
		{name: "omitted secret_scanning is outside the management scope", desired: DesiredState{SecretScanning: SecretScanning{PushProtection: new(true)}}, key: setting.SecretScanningEnabled, wantOK: false},
		{name: "omitted push protection is outside the management scope", desired: DesiredState{SecretScanning: SecretScanning{Enabled: new(true)}}, key: setting.RepositoryPushProtection, wantOK: false},
		{name: "declared private_vulnerability_reporting returns its desired value", desired: DesiredState{PrivateVulnerabilityReporting: PrivateVulnerabilityReporting{Enabled: new(false)}}, key: setting.PrivateVulnerabilityReportingEnabled, want: setting.BoolValue(false), wantOK: true},
		{name: "omitted private_vulnerability_reporting is outside the management scope", desired: DesiredState{SecretScanning: SecretScanning{Enabled: new(true)}}, key: setting.PrivateVulnerabilityReportingEnabled, wantOK: false},
		{name: "declared default setup state returns its desired value", desired: DesiredState{CodeScanningDefaultSetup: CodeScanningDefaultSetup{State: new(setting.CodeScanningDefaultSetupConfigured)}}, key: setting.DefaultSetupState, want: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured), wantOK: true},
		{name: "omitted default setup state is outside the management scope", desired: DesiredState{PrivateVulnerabilityReporting: PrivateVulnerabilityReporting{Enabled: new(true)}}, key: setting.DefaultSetupState, wantOK: false},
		{name: "declared default setup languages return their desired value", desired: DesiredState{CodeScanningDefaultSetup: CodeScanningDefaultSetup{Languages: []string{"go", "actions"}}}, key: setting.DefaultSetupLanguages, want: setting.CodeScanningLanguagesValue([]string{"go", "actions"}), wantOK: true},
		{name: "omitted default setup languages are outside the management scope", desired: DesiredState{CodeScanningDefaultSetup: CodeScanningDefaultSetup{State: new(setting.CodeScanningDefaultSetupConfigured)}}, key: setting.DefaultSetupLanguages, wantOK: false},
		{name: "declared default setup query suite returns its desired value", desired: DesiredState{CodeScanningDefaultSetup: CodeScanningDefaultSetup{QuerySuite: new(setting.CodeScanningQuerySuiteExtended)}}, key: setting.DefaultSetupQuerySuite, want: setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended), wantOK: true},
		{name: "omitted default setup query suite is outside the management scope", desired: DesiredState{CodeScanningDefaultSetup: CodeScanningDefaultSetup{ThreatModel: new(setting.CodeScanningThreatModelRemote)}}, key: setting.DefaultSetupQuerySuite, wantOK: false},
		{name: "declared default setup threat model returns its desired value", desired: DesiredState{CodeScanningDefaultSetup: CodeScanningDefaultSetup{ThreatModel: new(setting.CodeScanningThreatModelRemoteAndLocal)}}, key: setting.DefaultSetupThreatModel, want: setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal), wantOK: true},
		{name: "omitted default setup threat model is outside the management scope", desired: DesiredState{CodeScanningDefaultSetup: CodeScanningDefaultSetup{QuerySuite: new(setting.CodeScanningQuerySuiteDefault)}}, key: setting.DefaultSetupThreatModel, wantOK: false},
		{name: "omitted can_approve_pull_request_reviews is outside the management scope", desired: DesiredState{WorkflowPermissions: WorkflowPermissions{DefaultWorkflowPermissions: new(setting.PermissionRead)}}, key: setting.CanApprovePullRequestReviews, wantOK: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tc.desired.value(tc.key)
			if !reflect.DeepEqual(got, tc.want) || ok != tc.wantOK {
				t.Errorf("value(%q) = %v, %v, want %v, %v", tc.key, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

// TestDesiredState_valueCoversEveryDesiredValue は、期待状態が持つ期待値の数と、value が返す期待値の数が食い違わないことを確かめる。
// 期待状態に設定を足して setting.RepositorySettingUnits や value に足し忘れると、宣言を受理した設定が照合されないまま
// コンパイルもほかのテストも通るため、期待状態の全フィールドを埋めて数える。
func TestDesiredState_valueCoversEveryDesiredValue(t *testing.T) {
	var desired DesiredState
	declared := fillDesiredValues(t, reflect.ValueOf(&desired).Elem())

	n := 0
	for _, key := range setting.RepositorySettingUnits() {
		if _, ok := desired.value(key); ok {
			n++
		}
	}
	if n != declared {
		t.Errorf("value() returned %d desired values for %d declared settings", n, declared)
	}
}

// リポジトリリソースに関わる管理の単位は名前との組で識別するため、value では引けない。
func TestDesiredState_valueOfRepositoryResourceSettingPanics(t *testing.T) {
	for _, key := range []setting.Key{setting.RepositoryVariable, setting.EnvironmentResource, setting.EnvironmentDeploymentBranchPolicy, setting.EnvironmentReviewerSet, setting.EnvironmentPreventSelfReview, setting.EnvironmentWaitTimer, setting.EnvironmentAdminBypass, setting.EnvironmentVariable, setting.RulesetResource} {
		t.Run(string(key), func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("value(%q) did not panic", key)
				}
			}()
			_, _ = DesiredState{}.value(key)
		})
	}
}

func TestDesiredState_valueOfUnknownSettingPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("value() did not panic for an unknown setting")
		}
	}()
	_, _ = DesiredState{}.value("general.unknown")
}

// fillDesiredValues は、v の中の期待値 (ポインタと一覧のフィールド) をすべて埋め、その数を返す。
// 列挙値のゼロ値は定義外の値だが、ここでは期待値の有無だけを数える。
// リポジトリリソースの宣言 (RepositoryVariables、Environments、Rulesets) は value で引かない期待値のため、数えない。
func fillDesiredValues(t *testing.T, v reflect.Value) int {
	t.Helper()
	n := 0
	for structField, field := range v.Fields() {
		if structField.Name == "RepositoryVariables" || structField.Name == "Environments" || structField.Name == "Rulesets" {
			continue
		}
		switch field.Kind() {
		case reflect.Pointer:
			field.Set(reflect.New(field.Type().Elem()))
			n++
		case reflect.Slice:
			// 省略を nil で表す一覧の期待値。宣言は空の一覧を受け付けないため、要素を一つ持たせる。
			field.Set(reflect.MakeSlice(field.Type(), 1, 1))
			n++
		case reflect.Struct:
			n += fillDesiredValues(t, field)
		default:
			t.Fatalf("unexpected field kind in desired state: %s", field.Kind())
		}
	}
	return n
}
