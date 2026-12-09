package github

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// sendSetting は、リポジトリ設定 key を value にする送る値を作る。
func sendSetting(key setting.Key, value setting.Value) settingdef.SentValue {
	return settingdef.SendValue(setting.RepositorySettingUnit(key), value)
}

// repositorySettingEndpoint は、リポジトリ設定 key を受け付ける更新エンドポイントを設定の定義から引く。
func repositorySettingEndpoint(key setting.Key) settingdef.UpdateEndpoint {
	return settingdef.All().UpdateEndpointOf(key)
}

// inNoEnvironments は、Environment が一つも存在しない観測を材料にした宛先を返す。Environment は宣言の綴りで示される。
func inNoEnvironments() UpdateDestination {
	return UpdateDestination{}.InEnvironments(observation.Environments{})
}

// 見本の要求の名前の部分。特性テストの要求の記録と照合するとき、パスの中のこれらを任意の文字列に置き換えるため、ほかの部分に現れない綴りにする。
const (
	sampleReference   = "sample-owner/sample-repo"
	sampleEnvironment = "sample-environment"
	sampleVariable    = "SAMPLE_VARIABLE"
	sampleRuleset     = "sample-ruleset"
	sampleRulesetID   = 9001
	samplePatternID   = 9002
)

// samplePattern は、見本の要求で加えるか取り除く個別パターン。
var samplePattern = setting.DeploymentPattern{Type: setting.DeploymentPatternBranch, Name: "sample-pattern"}

// sampleOf は、契約 contract の更新エンドポイントの種類の見本を返す。
// リポジトリ設定の種類は受け付ける設定から引く。リポジトリリソースの種類を足して見本を書き忘れると、名前のない形を引いて止まる。
func sampleOf(t *testing.T, contract settingdef.UpdateEndpointContract) settingdef.UpdateEndpoint {
	t.Helper()
	environment := mustEnvironmentName(t, sampleEnvironment)
	switch contract.Endpoint {
	case settingdef.EndpointEnvironment:
		return settingdef.EnvironmentEndpoint(environment)
	case settingdef.EndpointEnvironmentDeletion:
		return settingdef.EnvironmentDeletionEndpoint(environment)
	case settingdef.EndpointDeploymentPatternAddition:
		return settingdef.DeploymentPatternAdditionEndpoint(environment)
	case settingdef.EndpointDeploymentPatternRemoval:
		return settingdef.DeploymentPatternRemovalEndpoint(environment)
	case settingdef.EndpointRepositoryVariableCreation, settingdef.EndpointEnvironmentVariableCreation:
		return settingdef.VariableCreationEndpoint(sampleUnit(t, contract.Accepts[0]))
	case settingdef.EndpointRepositoryVariableValueUpdate, settingdef.EndpointEnvironmentVariableValueUpdate:
		return settingdef.VariableValueUpdateEndpoint(sampleUnit(t, contract.Accepts[0]))
	case settingdef.EndpointRepositoryVariableDeletion, settingdef.EndpointEnvironmentVariableDeletion:
		return settingdef.VariableDeletionEndpoint(sampleUnit(t, contract.Accepts[0]))
	case settingdef.EndpointRulesetCreation:
		return settingdef.RulesetCreationEndpoint(mustRulesetName(t, sampleRuleset))
	case settingdef.EndpointRulesetValueUpdate:
		return settingdef.RulesetValueUpdateEndpoint(mustRulesetName(t, sampleRuleset))
	case settingdef.EndpointRulesetDeletion:
		return settingdef.RulesetDeletionEndpoint(mustRulesetName(t, sampleRuleset))
	default:
		return repositorySettingEndpoint(contract.Accepts[0])
	}
}

// sampleUnit は、形 key の管理の単位を見本の名前で返す。
func sampleUnit(t *testing.T, key setting.Key) setting.Unit {
	t.Helper()
	environment := mustEnvironmentName(t, sampleEnvironment)
	switch {
	case key == setting.EnvironmentResource:
		return setting.EnvironmentUnit(environment)
	case key == setting.RepositoryVariable:
		return setting.RepositoryVariableUnit(mustVariableName(t, sampleVariable))
	case key == setting.EnvironmentVariable:
		return setting.EnvironmentVariableUnit(environment, mustVariableName(t, sampleVariable))
	case key == setting.RulesetResource:
		return setting.RulesetUnit(mustRulesetName(t, sampleRuleset))
	case key.HasEnvironmentName():
		return setting.EnvironmentSettingUnit(key, environment)
	default:
		return setting.RepositorySettingUnit(key)
	}
}

// sampleValues は、形 key の見本の値を返す。値でメソッドを変える更新エンドポイントの設定は、どのメソッドも見本にするため両方の値を返す。
func sampleValues(t *testing.T, key setting.Key) []setting.Value {
	t.Helper()
	values := map[setting.Key][]setting.Value{
		setting.DeleteBranchOnMerge: {setting.BoolValue(true)},
		setting.AllowAutoMerge:      {setting.BoolValue(true)},
		setting.AllowSquashMerge:    {setting.BoolValue(true)},
		setting.AllowMergeCommit:    {setting.BoolValue(true)},
		setting.AllowRebaseMerge:    {setting.BoolValue(true)},
		setting.AllowUpdateBranch:   {setting.BoolValue(true)},
		setting.SquashMergeCommit: {setting.SquashMergeCommitDefaultValue(setting.SquashMergeCommitDefault{
			Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages,
		})},
		setting.MergeCommit:                  {setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle})},
		setting.HasIssues:                    {setting.BoolValue(false)},
		setting.HasProjects:                  {setting.BoolValue(true)},
		setting.HasWiki:                      {setting.BoolValue(false)},
		setting.WebCommitSignoffRequired:     {setting.BoolValue(true)},
		setting.Description:                  {setting.FreeFormValue("description")},
		setting.Homepage:                     {setting.FreeFormValue("https://example.com/")},
		setting.Topics:                       {setting.TopicsValue([]string{"go", "cli"})},
		setting.IsTemplate:                   {setting.BoolValue(true)},
		setting.HasPullRequests:              {setting.BoolValue(false)},
		setting.PullRequestCreation:          {setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyCollaboratorsOnly)},
		setting.DefaultBranch:                {setting.DefaultBranchValue("main")},
		setting.ActionsEnabled:               {setting.BoolValue(false)},
		setting.AllowedActions:               {setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly)},
		setting.SelectedActions:              {setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{VerifiedAllowed: true, PatternsAllowed: []string{"a/*"}})},
		setting.SHAPinningRequired:           {setting.BoolValue(true)},
		setting.DefaultWorkflowPermissions:   {setting.PermissionLevelValue(setting.PermissionRead)},
		setting.CanApprovePullRequestReviews: {setting.BoolValue(false)},
		setting.ActionsAccessLevel:           {setting.AccessLevelValue(setting.AccessUser)},
		setting.ForkPullRequestApproval:      {setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors)},
		setting.PrivateForkPullRequestWorkflows: {setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{
			RunWorkflowsFromForkPullRequests: true,
		})},
		setting.RetentionDays:      {setting.RetentionDaysValue(30)},
		setting.OIDCSubject:        {setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true})},
		setting.RepositoryVariable: {setting.VariableValue("value")},
		setting.DependabotAlerts:   {setting.BoolValue(true), setting.BoolValue(false)},
		setting.DependabotSecurityUpdates: {
			setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesEnabled),
			setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled),
		},
		setting.SecretScanningEnabled:                {setting.BoolValue(true)},
		setting.RepositoryPushProtection:             {setting.BoolValue(true)},
		setting.PrivateVulnerabilityReportingEnabled: {setting.BoolValue(true), setting.BoolValue(false)},
		setting.DefaultSetupState:                    {setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)},
		setting.DefaultSetupLanguages:                {setting.CodeScanningLanguagesValue([]string{"go"})},
		setting.DefaultSetupQuerySuite:               {setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended)},
		setting.DefaultSetupThreatModel:              {setting.CodeScanningThreatModelValue(setting.CodeScanningThreatModelRemoteAndLocal)},
		setting.EnvironmentResource:                  {setting.Present()},
		setting.EnvironmentDeploymentBranchPolicy:    {setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicySelected))},
		setting.EnvironmentReviewerSet:               {setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{{Type: setting.ReviewerUser, ID: 1}}))},
		setting.EnvironmentPreventSelfReview:         {setting.BoolValue(true)},
		setting.EnvironmentWaitTimer:                 {setting.WaitTimerValue(5)},
		setting.EnvironmentAdminBypass:               {setting.BoolValue(false)},
		setting.EnvironmentVariable:                  {setting.VariableValue("value")},
		setting.RulesetResource:                      {setting.RulesetValue(interpretedRulesetValue())},
	}
	v, ok := values[key]
	if !ok {
		t.Fatalf("no sample value for %s", key)
	}
	return v
}

// sampleSentValues は、契約 contract の更新エンドポイントへ形 key の設定を送る、送る値の並びの見本を返す。
// 契約の必須の項目は、key でなければ見本の値で併送する。
func sampleSentValues(t *testing.T, contract settingdef.UpdateEndpointContract, key setting.Key) [][]settingdef.SentValue {
	t.Helper()
	unit := sampleUnit(t, key)
	if contract.Sends != settingdef.SentWholeValue {
		return [][]settingdef.SentValue{{settingdef.SendDeploymentPattern(unit, samplePattern)}}
	}
	if contract.Deletes {
		return [][]settingdef.SentValue{{settingdef.SendValue(unit, setting.Absent())}}
	}
	var sent [][]settingdef.SentValue
	for _, value := range sampleValues(t, key) {
		values := []settingdef.SentValue{settingdef.SendValue(unit, value)}
		for _, required := range contract.Required {
			if required != key {
				values = append(values, settingdef.SendValue(sampleUnit(t, required), sampleValues(t, required)[0]))
			}
		}
		sent = append(sent, values)
	}
	return sent
}

// sampleDestination は、見本の Environment が個別パターン samplePattern を持って存在する観測と、見本の Ruleset の ID を材料にした宛先を返す。
func sampleDestination() UpdateDestination {
	return sampleDestinationSpelled(sampleEnvironment)
}

// sampleDestinationSpelled は、sampleDestination の観測で、見本の Environment の綴りを observed にした宛先を返す。
func sampleDestinationSpelled(observed string) UpdateDestination {
	environment := observation.Environment{
		ID: 1, Name: observed,
		DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicySelected),
	}.WithDeploymentPatterns(observation.Observed(observation.DeploymentPatterns{
		Existing: []setting.DeploymentPattern{samplePattern},
		IDs:      map[setting.DeploymentPattern]observation.DeploymentPatternID{samplePattern: samplePatternID},
	}))
	return UpdateDestination{}.InEnvironments(observation.Environments{Existing: []observation.Environment{environment}}).WithRulesetID(sampleRulesetID)
}
