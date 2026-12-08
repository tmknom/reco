package apply

import (
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// lostCriteria は、selectedToAllChange が失わせる選択方式の Actions 許可条件。
var lostCriteria = setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{"a/*", "b/*"}}

// declaredCriteria は、toSelectedChange と enableSelectedChange が宣言する選択方式の Actions 許可条件。
// github_owned_allowed を false にし、GitHub がポリシーの更新で戻す値 (github_owned_allowed: true、verified_allowed: false、patterns_allowed: []) と
// 3項目とも異ならせる。許可パターンは2つ持ち、順序だけの違いを作れるようにする。
var declaredCriteria = setting.SelectedActionsCriteria{VerifiedAllowed: true, PatternsAllowed: []string{"a/*", "b/*"}}

// accessLevelChange は、access_level を none から user にする論理的な設定変更。
func accessLevelChange() changeplan.LogicalChange {
	return singleUpdate(setting.ActionsAccessLevel, setting.AccessLevelValue(setting.AccessUser), basesOf(setting.ActionsAccessLevel, setting.AccessLevelValue(setting.AccessNone)))
}

// forkPullRequestApprovalChange は、Fork Pull Request ワークフローの承認ポリシーを first_time_contributors から all_external_contributors にする論理的な設定変更。
func forkPullRequestApprovalChange() changeplan.LogicalChange {
	return singleUpdate(
		setting.ForkPullRequestApproval,
		setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalAllExternalContributors),
		basesOf(setting.ForkPullRequestApproval, setting.ForkPullRequestApprovalPolicyValue(setting.ForkPullRequestApprovalFirstTimeContributors)),
	)
}

// retentionDaysChange は、保持日数を 90 から 120 にする論理的な設定変更。上限は関係する現在値に含まない。
func retentionDaysChange() changeplan.LogicalChange {
	return singleUpdate(setting.RetentionDays, setting.RetentionDaysValue(120), basesOf(setting.RetentionDays, setting.RetentionDaysValue(90)))
}

// oidcSubjectChange は、subject のカスタマイズを、既定の形から key の並び repo と context に、use_immutable_subject を宣言せずに変える論理的な設定変更。
// 承認時に予定した値は、省略した項目を除いた形である。
func oidcSubjectChange() changeplan.LogicalChange {
	return singleUpdate(
		setting.OIDCSubject,
		setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{IncludeClaimKeys: []string{"repo", "context"}}),
		basesOf(setting.OIDCSubject, setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true})),
	)
}

// oidcSubjectObservation は、既定の形で use_immutable_subject が immutable の subject のカスタマイズだけを読んだ観測。
func oidcSubjectObservation(immutable bool) observation.Result {
	return observationtest.ResultOf(observationtest.Setting(setting.OIDCSubject, setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{
		UseDefault: true, UseImmutableSubject: &immutable,
	})))
}

// privateForkPullRequestWorkflowsChange は、非公開リポジトリの Fork Pull Request ワークフローの実行条件を、
// すべて false から、実行と Secrets と Variables の送信を許可する値にする論理的な設定変更。
func privateForkPullRequestWorkflowsChange() changeplan.LogicalChange {
	return singleUpdate(
		setting.PrivateForkPullRequestWorkflows,
		setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true}),
		basesOf(setting.PrivateForkPullRequestWorkflows, setting.PrivateForkPullRequestWorkflowConditionsValue(setting.PrivateForkPullRequestWorkflowConditions{})),
	)
}

// allowAutoMergeChange は、allow_auto_merge を false から true にする論理的な設定変更。
func allowAutoMergeChange() changeplan.LogicalChange {
	return singleUpdate(setting.AllowAutoMerge, setting.BoolValue(true), basesOf(setting.AllowAutoMerge, setting.BoolValue(false)))
}

// deleteBranchOnMergeChange は、delete_branch_on_merge を false から true にする論理的な設定変更。
func deleteBranchOnMergeChange() changeplan.LogicalChange {
	return singleUpdate(setting.DeleteBranchOnMerge, setting.BoolValue(true), basesOf(setting.DeleteBranchOnMerge, setting.BoolValue(false)))
}

// defaultWorkflowPermissionsChange は、default_workflow_permissions を write から read にする論理的な設定変更。
func defaultWorkflowPermissionsChange() changeplan.LogicalChange {
	return singleUpdate(
		setting.DefaultWorkflowPermissions,
		setting.PermissionLevelValue(setting.PermissionRead),
		basesOf(setting.DefaultWorkflowPermissions, setting.PermissionLevelValue(setting.PermissionWrite)),
	)
}

// canApprovePullRequestReviewsChange は、can_approve_pull_request_reviews を true から false にする論理的な設定変更。
func canApprovePullRequestReviewsChange() changeplan.LogicalChange {
	return singleUpdate(setting.CanApprovePullRequestReviews, setting.BoolValue(false), basesOf(setting.CanApprovePullRequestReviews, setting.BoolValue(true)))
}

// allowedActionsChange は、Actions 許可ポリシーを all から local_only にする、副作用のない論理的な設定変更。
func allowedActionsChange() changeplan.LogicalChange {
	return sendingActionsEnabled(singleUpdate(
		setting.AllowedActions,
		setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly),
		basesOf(setting.AllowedActions, setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)),
	))
}

// selectedActionsChange は、Actions 許可ポリシーが selected のまま、選択方式の Actions 許可条件の verified_allowed だけを
// false から true にする論理的な設定変更。許可パターンは2つ持ち、順序だけの違いを作れるようにする。
func selectedActionsChange() changeplan.LogicalChange {
	return singleUpdate(
		setting.SelectedActions,
		setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{VerifiedAllowed: true, PatternsAllowed: []string{"a/*", "b/*"}}),
		basesOf(setting.SelectedActions, setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{PatternsAllowed: []string{"a/*", "b/*"}})),
	)
}

// enableActionsChange は、enableActionsNotComparable から導く論理的な設定変更。基準はどちらも Actions が無効による観測不能。
func enableActionsChange() changeplan.LogicalChange {
	return sendingActionsEnabled(singleUpdate(setting.AllowedActions, setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly), []changeplan.PreconditionBasis{
		{Unit: setting.RepositorySettingUnit(setting.AllowedActions), AnticipatedValue: changeplan.AnticipateUnchanged(observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)))},
		{Unit: setting.RepositorySettingUnit(setting.SelectedActions), AnticipatedValue: changeplan.AnticipateUnchanged(observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)))},
	}))
}

// enabledStateChange は、Actions の有効状態を to にする論理的な設定変更。基準は有効状態の反対の観測値だけである。
func enabledStateChange(to bool) changeplan.LogicalChange {
	return singleUpdate(setting.ActionsEnabled, setting.BoolValue(to), basesOf(setting.ActionsEnabled, setting.BoolValue(!to)))
}

// shaPinningRequiredChange は、Actions が有効のリポジトリで sha_pinning_required を false から true にする論理的な設定変更。
func shaPinningRequiredChange() changeplan.LogicalChange {
	return sendingActionsEnabled(singleUpdate(setting.SHAPinningRequired, setting.BoolValue(true), []changeplan.PreconditionBasis{
		{Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), AnticipatedValue: changeplan.AnticipateValue(setting.BoolValue(false))},
		{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), AnticipatedValue: changeplan.AnticipateValue(setting.BoolValue(true))},
	}))
}

// shaPinningRequiredAfterEnablingChange は、Actions が無効のリポジトリで、Actions を有効にする変更のあとに sha_pinning_required を true にする論理的な設定変更。
func shaPinningRequiredAfterEnablingChange() changeplan.LogicalChange {
	return sendingActionsEnabled(singleUpdate(setting.SHAPinningRequired, setting.BoolValue(true), basesOf(setting.ActionsEnabled, setting.BoolValue(true))))
}

// creationChange は、計画時に存在しなかった name の Environment を、デプロイ元制限を送らずに作成する論理的な設定変更。
func creationChange(t *testing.T, name string) changeplan.LogicalChange {
	t.Helper()
	environment := mustEnvironmentName(t, name)
	unit := setting.EnvironmentUnit(environment)
	return changeplan.LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: unit, Desired: setting.Present()}},
		Operations: []changeplan.UpdateOperation{{
			Endpoint: settingdef.EnvironmentEndpoint(environment), SentValues: []settingdef.SentValue{settingdef.SendValue(unit, setting.Present())},
			PreconditionBases: []changeplan.PreconditionBasis{{Unit: unit, AnticipatedValue: changeplan.AnticipateValue(setting.Absent())}},
		}},
	}
}

// creationWithModeChange は、計画時に存在しなかった name の Environment を、デプロイ元制限の方式を mode にして作成する論理的な設定変更。
func creationWithModeChange(t *testing.T, name string, mode setting.DeploymentBranchPolicyMode) changeplan.LogicalChange {
	t.Helper()
	environment := mustEnvironmentName(t, name)
	unit := setting.EnvironmentUnit(environment)
	return changeplan.LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: unit, Desired: setting.Present()}, {Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, environment), Desired: modeValue(mode)}},
		Operations: []changeplan.UpdateOperation{{
			Endpoint: settingdef.EnvironmentEndpoint(environment),
			SentValues: []settingdef.SentValue{
				settingdef.SendValue(unit, setting.Present()),
				settingdef.SendValue(setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, environment), modeValue(mode)),
			},
			PreconditionBases: []changeplan.PreconditionBasis{{Unit: unit, AnticipatedValue: changeplan.AnticipateValue(setting.Absent())}},
		}},
	}
}

// modeChange は、計画時に approved と観測した、宣言の名前 name の Environment の方式を desired にする論理的な設定変更。
func modeChange(t *testing.T, name string, approved observation.Environment, desired setting.DeploymentBranchPolicyMode) changeplan.LogicalChange {
	t.Helper()
	environment := mustEnvironmentName(t, name)
	policy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, environment)
	approvedPolicy, ok := approved.DeploymentBranchPolicy().Value()
	if !ok {
		t.Fatalf("deployment branch policy of %q is unavailable, want an observed value", approved.Name)
	}
	return changeplan.LogicalChange{ManagedSettings: []configuration.ManagedSetting{{Unit: policy, Desired: modeValue(desired)}}, Operations: []changeplan.UpdateOperation{{
		Endpoint: settingdef.EnvironmentEndpoint(environment), SentValues: []settingdef.SentValue{settingdef.SendValue(policy, modeValue(desired))},
		PreconditionBases: []changeplan.PreconditionBasis{
			{
				Unit: setting.EnvironmentUnit(environment), AnticipatedValue: changeplan.AnticipateValue(setting.Present()),
				EnvironmentIdentityBasis: changeplan.ObservedEnvironmentIdentityBasis(approved.ID),
			},
			{Unit: policy, AnticipatedValue: changeplan.AnticipateValue(setting.DeploymentBranchPolicyValue(approvedPolicy))},
		},
	}}}
}

func newRepositoryPlan(t *testing.T, settings ...changeplan.SettingPlan) changeplan.RepositoryPlan {
	t.Helper()
	return newRepositoryPlanOf(t, "owner/repo", 1, settings...)
}

// newRepositoryPlanOf は、name の対象リポジトリを ID id と観測した、リポジトリの計画。
func newRepositoryPlanOf(t *testing.T, name string, id repository.ID, settings ...changeplan.SettingPlan) changeplan.RepositoryPlan {
	t.Helper()
	return changeplan.RepositoryPlan{Target: mustReference(t, name), RepositoryID: id, Settings: settings}
}

// basesOf は、key の設定だけを関係する現在値に当たる設定とし、承認時に予定した値を観測値 observed とする変更前提の基準。
func basesOf(key setting.Key, observed setting.Value) []changeplan.PreconditionBasis {
	return []changeplan.PreconditionBasis{{Unit: setting.RepositorySettingUnit(key), AnticipatedValue: changeplan.AnticipateValue(observed)}}
}

// singleUpdate は、key を desired にする更新操作一つからなる論理的な設定変更。送る値は key の期待値だけである。
func singleUpdate(key setting.Key, desired setting.Value, bases []changeplan.PreconditionBasis) changeplan.LogicalChange {
	unit := setting.RepositorySettingUnit(key)
	return changeplan.LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: unit, Desired: desired}},
		Operations: []changeplan.UpdateOperation{{
			Endpoint: settingdef.All().UpdateEndpointOf(key), SentValues: []settingdef.SentValue{settingdef.SendValue(unit, desired)}, PreconditionBases: bases,
		}},
	}
}

// sendingActionsEnabled は、Actions 権限の更新エンドポイントへの更新操作一つからなる change に、Actions の有効を送る値として足したもの。
// Actions 許可ポリシーでは期待値が含む状態、sha_pinning_required では必須の項目の併送として、changeplan が送る値に入れる。
func sendingActionsEnabled(change changeplan.LogicalChange) changeplan.LogicalChange {
	change.Operations[0].SentValues = append(change.Operations[0].SentValues, settingdef.SendValue(setting.RepositorySettingUnit(setting.ActionsEnabled), setting.BoolValue(true)))
	return change
}

// defaultBranchChange は、計画時に approved と観測したデフォルトブランチを desired のブランチにする論理的な設定変更。
// 基準は changeplan と同じく、計画時の観測値と、宣言したブランチの存在を予定する。
func defaultBranchChange(approved, desired string) changeplan.LogicalChange {
	bases := basesOf(setting.DefaultBranch, setting.DefaultBranchValue(approved))
	bases[0].AnticipatedExistingBranch = desired
	return singleUpdate(setting.DefaultBranch, setting.DefaultBranchValue(desired), bases)
}

// deploymentPatternsChange は、計画時に approved と観測した、宣言の名前 name の Environment のデプロイ元制限を desired にする論理的な設定変更。
// 更新操作ごとに進む基準を手で写さず、changeplan が導いた並びを使う。
func deploymentPatternsChange(t *testing.T, name string, approved observation.Environment, desired setting.DeploymentBranchPolicy) changeplan.LogicalChange {
	t.Helper()
	environment := mustEnvironmentName(t, name)
	observed := observation.Environments{Existing: []observation.Environment{approved}}.Lookup(environment)
	return onlyLogicalChange(t, newRepositoryPlan(t,
		changeplan.SettingPlan{
			Unit: setting.EnvironmentUnit(environment), Observed: observed.SettingObservation(), Desired: setting.Present(),
			EnvironmentIdentityBasis: changeplan.ObservedEnvironmentIdentityBasis(approved.ID), Judgment: changeplan.MatchJudgment(),
		},
		changeplan.SettingPlan{
			Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, environment), Observed: observed.Setting(setting.EnvironmentDeploymentBranchPolicy),
			Desired: setting.DeploymentBranchPolicyValue(desired), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
		},
	))
}

// creationWithPatternsChange は、計画時に存在しなかった name の Environment を、デプロイ元制限を desired にして作成する論理的な設定変更。
// 更新操作ごとに進む基準を手で写さず、changeplan が導いた並びを使う。
func creationWithPatternsChange(t *testing.T, name string, desired setting.DeploymentBranchPolicy) changeplan.LogicalChange {
	t.Helper()
	environment := mustEnvironmentName(t, name)
	observed := observation.Environments{}.Lookup(environment)
	return onlyLogicalChange(t, newRepositoryPlan(t,
		changeplan.SettingPlan{
			Unit: setting.EnvironmentUnit(environment), Observed: observed.SettingObservation(), Desired: setting.Present(),
			Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
		},
		changeplan.SettingPlan{
			Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, environment), Observed: observed.Setting(setting.EnvironmentDeploymentBranchPolicy),
			Desired: setting.DeploymentBranchPolicyValue(desired), Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
		},
	))
}

// reviewersChange は、計画時に approved と観測した、宣言の名前 name の Environment の担当者の集合を desired にする論理的な設定変更。
// 基準を手で写さず、changeplan が導いたものを使う。担当者をすべて外すときは、変更計画の生成と同じく、approved の自己承認の禁止が真なら副作用を、
// 偽なら副作用を示さなかった設定を添える。副作用を導く規則は changeplan の非公開の関数のため、ここで組み立てる。
func reviewersChange(t *testing.T, name string, approved observation.Environment, desired setting.ReviewerSet) changeplan.LogicalChange {
	t.Helper()
	environment := mustEnvironmentName(t, name)
	observed := observationtest.ResultOf(observationtest.Environments(approved))
	reviewers := changeplan.SettingPlan{
		Unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, environment), Observed: observed.Environments().Lookup(environment).Setting(setting.EnvironmentReviewerSet),
		Desired: setting.ReviewerSetValue(desired), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}
	if desired.HasNoReviewers() {
		preventSelfReview := observed.Setting(setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, environment))
		if value, _ := preventSelfReview.Value(); value.Bool() {
			reviewers.SideEffects = []changeplan.SideEffect{{Kind: settingdef.SideEffectPreventSelfReviewDiscarded, Observed: preventSelfReview}}
		} else {
			reviewers.SettingsExpectedUnaffected = []changeplan.SettingExpectedUnaffected{{Key: setting.EnvironmentPreventSelfReview, Observed: preventSelfReview}}
		}
	}
	return onlyLogicalChange(t, newRepositoryPlan(t, observedExistencePlan(environment, approved), reviewers))
}

// protectionItemChange は、計画時に approved と観測した、宣言の名前 name の Environment の、保護設定の項目 key を desired にする論理的な設定変更。
// 基準を手で写さず、changeplan が導いたものを使う。
func protectionItemChange(t *testing.T, name string, approved observation.Environment, key setting.Key, desired setting.Value) changeplan.LogicalChange {
	t.Helper()
	environment := mustEnvironmentName(t, name)
	unit := setting.EnvironmentSettingUnit(key, environment)
	return onlyLogicalChange(t, newRepositoryPlan(t,
		observedExistencePlan(environment, approved),
		changeplan.SettingPlan{
			Unit: unit, Observed: observationtest.ResultOf(observationtest.Environments(approved)).Setting(unit),
			Desired: desired, Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
		},
	))
}

// observedExistencePlan は、計画時に approved と観測した、宣言の名前 environment の Environment が存在することの一致した計画。
func observedExistencePlan(environment setting.EnvironmentName, approved observation.Environment) changeplan.SettingPlan {
	return changeplan.SettingPlan{
		Unit: setting.EnvironmentUnit(environment), Observed: observation.Observed(setting.Present()), Desired: setting.Present(),
		EnvironmentIdentityBasis: changeplan.ObservedEnvironmentIdentityBasis(approved.ID), Judgment: changeplan.MatchJudgment(),
	}
}

// reviewerSet は、種類が利用者で ID が ids の担当者を並べた担当者の集合。ids が空なら空集合になる。
func reviewerSet(ids ...int64) setting.ReviewerSet {
	var reviewers []setting.Reviewer
	for _, id := range ids {
		reviewers = append(reviewers, setting.Reviewer{Type: setting.ReviewerUser, ID: id})
	}
	return setting.ReviewerSetOf(reviewers)
}

// mergeMethodMismatch は、マージ方式 key を計画時の観測値 observed から desired にする、適用可能な変更予定。
func mergeMethodMismatch(key setting.Key, observed, desired bool) changeplan.SettingPlan {
	return changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(key), Observed: observation.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired),
		Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}
}

// mergeMethodSwapChange は、merge commit だけが有効のリポジトリで、有効なマージ方式を squash merge に入れ替える論理的な設定変更。
// まとめた更新操作を手で写さず、changeplan がまとめたものを使う。
func mergeMethodSwapChange(t *testing.T) changeplan.LogicalChange {
	t.Helper()
	return onlyLogicalChange(t, newRepositoryPlan(t, mergeMethodMismatch(setting.AllowSquashMerge, false, true), mergeMethodMismatch(setting.AllowMergeCommit, true, false)))
}

// onlyLogicalChange は、r から導いた論理的な設定変更がちょうど一つであるときの、その論理的な設定変更。
func onlyLogicalChange(t *testing.T, r changeplan.RepositoryPlan) changeplan.LogicalChange {
	t.Helper()
	repositories, err := changeplan.Plan{Repositories: []changeplan.RepositoryPlan{r}}.ChangesToApprove()
	if err != nil || len(repositories[0].Changes) != 1 {
		t.Fatalf("ChangesToApprove() = %+v, %v, want one logical change", repositories, err)
	}
	return repositories[0].Changes[0]
}

// variableMismatch は、計画時に observed と観測した、宣言の名前 name の Repository Variable を、値 desired にする変更予定。
func variableMismatch(t *testing.T, name string, observed setting.Value, desired string) changeplan.SettingPlan {
	t.Helper()
	return changeplan.SettingPlan{
		Unit: setting.RepositoryVariableUnit(mustVariableName(t, name)), Observed: observation.Observed(observed),
		Desired: setting.VariableValue(desired), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}
}

// variableCreationChange は、計画時に存在しなかった name の Repository Variable を、値 desired で作成する論理的な設定変更。
// 変更前提の基準を手で写さず、changeplan が導いた論理的な設定変更を使う。
func variableCreationChange(t *testing.T, name, desired string) changeplan.LogicalChange {
	t.Helper()
	return onlyLogicalChange(t, newRepositoryPlan(t, variableMismatch(t, name, setting.Absent(), desired)))
}

// variableValueChange は、計画時に値 observed と観測した name の Repository Variable の値を desired にする論理的な設定変更。
// 変更前提の基準を手で写さず、changeplan が導いた論理的な設定変更を使う。
func variableValueChange(t *testing.T, name, observed, desired string) changeplan.LogicalChange {
	t.Helper()
	return onlyLogicalChange(t, newRepositoryPlan(t, variableMismatch(t, name, setting.VariableValue(observed), desired)))
}

// variableDeletionChange は、計画時に値 observed と観測した name の Repository Variable を、存在しないことの宣言に基づいて削除する論理的な設定変更。
// 期待値が存在しないことで、値を持つ期待値の変更予定とは作る状態が違うため、variableMismatch を使わない。
// 変更前提の基準を手で写さず、changeplan が導いた論理的な設定変更を使う。
func variableDeletionChange(t *testing.T, name, observed string) changeplan.LogicalChange {
	t.Helper()
	return onlyLogicalChange(t, newRepositoryPlan(t, changeplan.SettingPlan{
		Unit: setting.RepositoryVariableUnit(mustVariableName(t, name)), Observed: observation.Observed(setting.VariableValue(observed)),
		Desired: setting.Absent(), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}))
}

// environmentVariablePlan は、宣言の名前 environment の Environment の、宣言の名前 name の Environment Variable を、
// 計画時の観測結果 observed から値 desired にする変更予定。judgment は observed から決まる判定である。
func environmentVariablePlan(t *testing.T, environment, name string, observed observation.SettingObservation[setting.Value], desired string, judgment changeplan.Judgment) changeplan.SettingPlan {
	t.Helper()
	return changeplan.SettingPlan{
		Unit:     setting.EnvironmentVariableUnit(mustEnvironmentName(t, environment), mustVariableName(t, name)),
		Observed: observed, Desired: setting.VariableValue(desired), Judgment: judgment,
	}
}

// environmentVariableValueChange は、計画時に approved と観測した、宣言の名前 environment の Environment の Environment Variable name の値を、
// 計画時の値 observed から desired にする論理的な設定変更。approved は name を値 observed で持つ。
// 変更前提の基準を手で写さず、changeplan が導いた論理的な設定変更を使う。
func environmentVariableValueChange(t *testing.T, environment string, approved observation.Environment, name, observed, desired string) changeplan.LogicalChange {
	t.Helper()
	return onlyLogicalChange(t, newRepositoryPlan(t,
		changeplan.SettingPlan{
			Unit: setting.EnvironmentUnit(mustEnvironmentName(t, environment)), Observed: observation.Observed(setting.Present()), Desired: setting.Present(),
			EnvironmentIdentityBasis: changeplan.ObservedEnvironmentIdentityBasis(approved.ID), Judgment: changeplan.MatchJudgment(),
		},
		environmentVariablePlan(t, environment, name, observation.Observed(setting.VariableValue(observed)), desired, changeplan.MismatchJudgment(changeplan.Applicable())),
	))
}

// environmentVariableDeletionChange は、計画時に approved と観測した、宣言の名前 environment の Environment の Environment Variable name を、
// 計画時の値 observed から存在しないことの宣言に基づいて削除する論理的な設定変更。approved は name を値 observed で持つ。
// 変更前提の基準を手で写さず、changeplan が導いた論理的な設定変更を使う。
func environmentVariableDeletionChange(t *testing.T, environment string, approved observation.Environment, name, observed string) changeplan.LogicalChange {
	t.Helper()
	return onlyLogicalChange(t, newRepositoryPlan(t,
		changeplan.SettingPlan{
			Unit: setting.EnvironmentUnit(mustEnvironmentName(t, environment)), Observed: observation.Observed(setting.Present()), Desired: setting.Present(),
			EnvironmentIdentityBasis: changeplan.ObservedEnvironmentIdentityBasis(approved.ID), Judgment: changeplan.MatchJudgment(),
		},
		changeplan.SettingPlan{
			Unit:     setting.EnvironmentVariableUnit(mustEnvironmentName(t, environment), mustVariableName(t, name)),
			Observed: observation.Observed(setting.VariableValue(observed)), Desired: setting.Absent(), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
		},
	))
}

// environmentCreationWithAbsentVariableChange は、計画時に存在しなかった environment の Environment を作成し、その中で存在しないことを宣言した Environment Variable name が
// 作成のあとに存在しないことを確かめる論理的な設定変更。変数への更新操作は持たない。
// 期待状態を手で写さず、changeplan がまとめたものを使う。
func environmentCreationWithAbsentVariableChange(t *testing.T, environment, name string) changeplan.LogicalChange {
	t.Helper()
	return onlyLogicalChange(t, newRepositoryPlan(t,
		changeplan.SettingPlan{
			Unit: setting.EnvironmentUnit(mustEnvironmentName(t, environment)), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(),
			Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
		},
		changeplan.SettingPlan{
			Unit:     setting.EnvironmentVariableUnit(mustEnvironmentName(t, environment), mustVariableName(t, name)),
			Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), Desired: setting.Absent(), Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
		},
	))
}

// createdEnvironmentVariableChange は、計画時に存在しなかった environment の Environment に、同じ変更計画がその Environment を作成したあとで、
// Environment Variable name を値 desired で作成する論理的な設定変更。Environment の作成とは別の論理的な設定変更になる。
// 変更前提の基準を手で写さず、changeplan が導いた論理的な設定変更を使う。
func createdEnvironmentVariableChange(t *testing.T, environment, name, desired string) changeplan.LogicalChange {
	t.Helper()
	environmentName := mustEnvironmentName(t, environment)
	repositories, err := changeplan.Plan{Repositories: []changeplan.RepositoryPlan{newRepositoryPlan(t,
		changeplan.SettingPlan{
			Unit: setting.EnvironmentUnit(environmentName), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(),
			Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
		},
		environmentVariablePlan(t, environment, name, observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), desired, changeplan.NotComparableJudgment(changeplan.Applicable())),
	)}}.ChangesToApprove()
	if err != nil || len(repositories[0].Changes) != 2 {
		t.Fatalf("ChangesToApprove() = %+v, %v, want the creation of the environment and the creation of the variable", repositories, err)
	}
	return repositories[0].Changes[1]
}

// environmentDeletionChange は、計画時に approved と観測した、宣言の名前 name の Environment を、存在しないことの宣言に基づいて削除する論理的な設定変更。
// approved は、削除で失われるもの（中の設定に加えて、変数と Secret の一覧）まで読んだ観測で、失われる値の全体を示せる Environment である。
// 削除で失われるものを計画時の観測から作るのは、changeplan と同じく、示した内容と比べる内容を同じ値から取るため。
// 変更前提の基準を手で写さず、changeplan が導いた論理的な設定変更を使う。
func environmentDeletionChange(t *testing.T, name string, approved observation.Environment) changeplan.LogicalChange {
	t.Helper()
	deletedValue, ok := approved.DeletedValue().Value()
	if !ok {
		t.Fatalf("environment %q cannot show what its deletion loses", approved.Name)
	}
	return onlyLogicalChange(t, newRepositoryPlan(t, changeplan.SettingPlan{
		Unit: setting.EnvironmentUnit(mustEnvironmentName(t, name)), Observed: observation.Observed(setting.Present()), Desired: setting.Absent(),
		EnvironmentIdentityBasis: changeplan.ObservedEnvironmentIdentityBasis(approved.ID), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
		EnvironmentDeletionLoss: &changeplan.EnvironmentDeletionLoss{DeletedValue: deletedValue, Variables: approved.Variables().Existing, Secrets: approved.Secrets().Existing},
	}))
}

// protectRuleset は、全体を解釈できた Ruleset の値として、既定のブランチの削除を制限し、Repository の admin に常に迂回を許す値を返す。
// 値の変更の前後は enforcement で作り分ける。
func protectRuleset(enforcement setting.RulesetEnforcement) setting.Ruleset {
	return setting.Ruleset{
		Target:       setting.RulesetTargetBranch,
		Enforcement:  enforcement,
		Conditions:   setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~DEFAULT_BRANCH"}, Exclude: []string{}}},
		BypassActors: []setting.BypassActor{{ActorType: setting.BypassActorRepositoryRole, ActorID: 5, BypassMode: setting.BypassModeAlways}},
		Rules:        []setting.RulesetRule{setting.DeletionRule()},
	}
}

// rulesetMismatch は、計画時に observed と観測した、宣言の名前 name の Ruleset を、enforcement が active の protectRuleset にする適用可能な変更予定。
func rulesetMismatch(t *testing.T, name string, observed setting.Value) changeplan.SettingPlan {
	t.Helper()
	return changeplan.SettingPlan{
		Unit: setting.RulesetUnit(mustRulesetName(t, name)), Observed: observation.Observed(observed),
		Desired: setting.RulesetValue(protectRuleset(setting.RulesetEnforcementActive)), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}
}

// rulesetValueMismatch は、計画時に ID が id で enforcement が disabled の protectRuleset と観測した、宣言の名前 name の Ruleset を、
// enforcement が active の protectRuleset にする適用可能な値の変更予定。
func rulesetValueMismatch(t *testing.T, name string, id observation.RulesetID) changeplan.SettingPlan {
	t.Helper()
	plan := rulesetMismatch(t, name, setting.RulesetValue(protectRuleset(setting.RulesetEnforcementDisabled)))
	plan.RulesetIdentityBasis = changeplan.ObservedRulesetIdentityBasis(id)
	return plan
}

// rulesetCreationChange は、計画時に存在しなかった name の Ruleset を作成する論理的な設定変更。
// 変更前提の基準を手で写さず、changeplan が導いた論理的な設定変更を使う。
func rulesetCreationChange(t *testing.T, name string) changeplan.LogicalChange {
	t.Helper()
	return onlyLogicalChange(t, newRepositoryPlan(t, rulesetMismatch(t, name, setting.Absent())))
}

// rulesetValueUpdateChange は、計画時に ID が 42 で enforcement が disabled と観測した name の Ruleset の値を、宣言の値に置き換える論理的な設定変更。
// 変更前提の基準を手で写さず、changeplan が導いた論理的な設定変更を使う。
func rulesetValueUpdateChange(t *testing.T, name string) changeplan.LogicalChange {
	t.Helper()
	return onlyLogicalChange(t, newRepositoryPlan(t, rulesetValueMismatch(t, name, 42)))
}

// rulesetDeletionChange は、計画時に ID が 42 で enforcement が disabled の protectRuleset と観測した name の Ruleset を、
// 存在しないことの宣言に基づいて削除する論理的な設定変更。
// 期待値が存在しないことで、値を持つ期待値の変更予定とは作る状態が違うため、rulesetMismatch を使わない。
// 変更前提の基準を手で写さず、changeplan が導いた論理的な設定変更を使う。
func rulesetDeletionChange(t *testing.T, name string) changeplan.LogicalChange {
	t.Helper()
	return onlyLogicalChange(t, newRepositoryPlan(t, changeplan.SettingPlan{
		Unit:                 setting.RulesetUnit(mustRulesetName(t, name)),
		Observed:             observation.Observed(setting.RulesetValue(protectRuleset(setting.RulesetEnforcementDisabled))),
		RulesetIdentityBasis: changeplan.ObservedRulesetIdentityBasis(42),
		Desired:              setting.Absent(), Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}))
}

// allowAutoMergeMismatch は、allowAutoMergeChange を導く適用可能な変更予定。
func allowAutoMergeMismatch() changeplan.SettingPlan {
	return changeplan.SettingPlan{
		Unit:     setting.RepositorySettingUnit(setting.AllowAutoMerge),
		Observed: observation.Observed(setting.BoolValue(false)),
		Desired:  setting.BoolValue(true),
		Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}
}

// deleteBranchOnMergeMismatch は、deleteBranchOnMergeChange を導く適用可能な変更予定。
func deleteBranchOnMergeMismatch() changeplan.SettingPlan {
	return changeplan.SettingPlan{
		Unit:     setting.RepositorySettingUnit(setting.DeleteBranchOnMerge),
		Observed: observation.Observed(setting.BoolValue(false)),
		Desired:  setting.BoolValue(true),
		Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}
}

// selectedToAllChange は、Actions 許可ポリシーを selected から all にし、lostCriteria を失わせる副作用を伴う論理的な設定変更。
// 失われる値も変更前提の基準に並ぶ。
func selectedToAllChange() changeplan.LogicalChange {
	return sendingActionsEnabled(singleUpdate(setting.AllowedActions, setting.AllowedActionsPolicyValue(setting.AllowedActionsAll), []changeplan.PreconditionBasis{
		{Unit: setting.RepositorySettingUnit(setting.AllowedActions), AnticipatedValue: changeplan.AnticipateValue(setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected))},
		{Unit: setting.RepositorySettingUnit(setting.SelectedActions), AnticipatedValue: changeplan.AnticipateValue(setting.SelectedActionsCriteriaValue(lostCriteria))},
	}))
}

// enableActionsNotComparable は、Actions が無効のリポジトリで Actions 許可ポリシーを local_only と宣言した、
// 比較不能で適用可能な変更予定。選択方式の Actions 許可条件が失われる可能性を副作用として伴う。
func enableActionsNotComparable() changeplan.SettingPlan {
	return changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)),
		Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly), Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
		SideEffects: []changeplan.SideEffect{{Kind: settingdef.SideEffectSelectedActionsDiscarded, Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))}},
	}
}

// enableSelectedChange は、Actions が無効のリポジトリで Actions を有効にして Actions 許可ポリシーを selected にし、
// 選択方式の Actions 許可条件を declaredCriteria にする、二つの更新操作からなる論理的な設定変更。
func enableSelectedChange() changeplan.LogicalChange {
	change := toSelectedChange()
	change.Operations[0].PreconditionBases = []changeplan.PreconditionBasis{
		{Unit: setting.RepositorySettingUnit(setting.AllowedActions), AnticipatedValue: changeplan.AnticipateUnchanged(observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)))},
	}
	return change
}

// toSelectedChange は、Actions 許可ポリシーを local_only から selected にし、選択方式の Actions 許可条件を declaredCriteria にする、
// 二つの更新操作からなる論理的な設定変更。2つ目の基準は、1つ目による予定どおりの変化を反映したポリシーだけである。
func toSelectedChange() changeplan.LogicalChange {
	policy, criteria := setting.RepositorySettingUnit(setting.AllowedActions), setting.RepositorySettingUnit(setting.SelectedActions)
	selected, declared := setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected), setting.SelectedActionsCriteriaValue(declaredCriteria)
	return changeplan.LogicalChange{
		ManagedSettings: []configuration.ManagedSetting{{Unit: policy, Desired: selected}, {Unit: criteria, Desired: declared}},
		Operations: []changeplan.UpdateOperation{
			{
				Endpoint:          settingdef.All().UpdateEndpointOf(setting.AllowedActions),
				SentValues:        []settingdef.SentValue{settingdef.SendValue(policy, selected), settingdef.SendValue(setting.RepositorySettingUnit(setting.ActionsEnabled), setting.BoolValue(true))},
				PreconditionBases: basesOf(setting.AllowedActions, setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly)),
			},
			{
				Endpoint:          settingdef.All().UpdateEndpointOf(setting.SelectedActions),
				SentValues:        []settingdef.SentValue{settingdef.SendValue(criteria, declared)},
				PreconditionBases: basesOf(setting.AllowedActions, selected),
			},
		},
	}
}

// shaPinningRequiredNotApplicable は、Actions が無効で観測不能だった sha_pinning_required の、理由つきの適用不能な変更予定。
func shaPinningRequiredNotApplicable() changeplan.SettingPlan {
	c, _ := settingdef.All().UpperStateRetrievalOf(setting.SHAPinningRequired)
	return changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
		Judgment: changeplan.NotComparableJudgment(changeplan.NotApplicableUnresolvedCondition(c)),
	}
}

func newPlan(t *testing.T, settings ...changeplan.SettingPlan) changeplan.Plan {
	t.Helper()
	return changeplan.Plan{Repositories: []changeplan.RepositoryPlan{newRepositoryPlan(t, settings...)}}
}
