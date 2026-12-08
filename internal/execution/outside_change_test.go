package execution

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestUnexpectedOutsideChanges は、二つの更新操作からなる論理的な設定変更で、変更対象外の設定を
// その設定が影響を受け得る最初の更新操作の直前の観測と比べる規則を確かめる。
//
//trace:checks INV-001 FR-012
func TestUnexpectedOutsideChanges(t *testing.T) {
	selectedWith := func(shaPinningRequired bool, criteria setting.SelectedActionsCriteria) observation.Result {
		return observationtest.ResultOf(observationtest.ActionsSelecting(observation.Observed(criteria), observation.Observed(shaPinningRequired)))
	}
	localOnly := func(shaPinningRequired bool) observation.Result {
		return observationtest.ResultOf(observationtest.ActionsAllowing(observation.Observed(setting.AllowedActionsLocalOnly), observation.Observed(shaPinningRequired)))
	}
	setBack := setting.SelectedActionsCriteria{GitHubOwnedAllowed: true, PatternsAllowed: []string{}}
	stagingAll := observedEnvironment(7, "staging", setting.DeploymentBranchPolicyAll)
	selectedStaging := selectedEnvironment(7, "staging", nil)
	// stagingWith は、e の wait_timer を wait 分にした staging を一覧の全体とする観測。
	stagingWith := func(e observation.Environment, wait int) observation.Result {
		e.Protection.WaitTimer = observation.Observed(wait)
		return observationtest.ResultOf(observationtest.Environments(e))
	}
	// general は、merge commit と rebase merge が有効で、ほかの General の設定と Secret scanning の2設定が無効のリポジトリの観測を、changes で変えたもの。
	general := func(changes ...observationtest.Option) observation.Result {
		options := []observationtest.Option{boolSetting(setting.AllowMergeCommit, true), boolSetting(setting.AllowRebaseMerge, true)}
		options = append(options, publicSecretScanning(false, false)...)
		return observationtest.ResultOf(append(options, changes...)...)
	}
	swapped := []observationtest.Option{boolSetting(setting.AllowSquashMerge, true), boolSetting(setting.AllowMergeCommit, false)}
	cases := []struct {
		name   string
		change changeplan.LogicalChange
		before []observation.Result
		after  observation.Result
		want   []UnexpectedOutsideChange
	}{
		{
			name:   "sha_pinning_required is compared with the read before the first update rather than the second",
			change: toSelectedChange(),
			before: []observation.Result{localOnly(false), selectedWith(true, setBack)},
			after:  selectedWith(true, declaredCriteria),
			want:   []UnexpectedOutsideChange{boolOutsideChange(setting.SHAPinningRequired, false, true)},
		},
		{
			name:   "sha_pinning_required unavailable before the first update is not compared even if read before the second",
			change: enableSelectedChange(),
			before: []observation.Result{observationtest.ResultOf(observationtest.ActionsDisabled()), selectedWith(false, setBack)},
			after:  selectedWith(true, declaredCriteria),
			want:   nil,
		},
		{
			name:   "only the first update started compares its endpoint with the read before it",
			change: toSelectedChange(),
			before: []observation.Result{localOnly(false)},
			after:  selectedWith(true, setBack),
			want:   []UnexpectedOutsideChange{boolOutsideChange(setting.SHAPinningRequired, false, true)},
		},
		{
			name:   "every bundled merge method is excluded from the comparison",
			change: mergeMethodSwapChange(t),
			before: []observation.Result{general()},
			after:  general(swapped...),
			want:   nil,
		},
		{
			name:   "settings not bundled at the same endpoint are compared",
			change: mergeMethodSwapChange(t),
			before: []observation.Result{general()},
			after: general(append(slices.Clone(swapped),
				boolSetting(setting.AllowAutoMerge, true), boolSetting(setting.AllowRebaseMerge, false), boolSetting(setting.AllowUpdateBranch, true))...),
			want: []UnexpectedOutsideChange{
				boolOutsideChange(setting.AllowAutoMerge, false, true),
				boolOutsideChange(setting.AllowRebaseMerge, true, false),
				boolOutsideChange(setting.AllowUpdateBranch, false, true),
			},
		},
		{
			// 計画が作らない並び。同じ更新エンドポイントの更新操作が並んでも、後の直前の観測を基準にしないことを確かめる
			name: "two updates to the same endpoint compare only with the read before the first of them",
			change: changeplan.LogicalChange{ManagedSettings: allowedActionsChange().ManagedSettings, Operations: []changeplan.UpdateOperation{
				allowedActionsChange().Operations[0], allowedActionsChange().Operations[0],
			}},
			before: []observation.Result{localOnly(false), localOnly(true)},
			after:  localOnly(false),
			want:   nil,
		},
		{
			// Environment の PUT は、自分が変える方式を除いて、同じ更新エンドポイントの保護設定を比べる
			name:   "mode change of an environment returns the changed protection but not the mode it changes",
			change: modeChange(t, "staging", observedEnvironment(7, "staging", setting.DeploymentBranchPolicyAll), setting.DeploymentBranchPolicyProtectedBranches),
			before: []observation.Result{observationtest.ResultOf(observationtest.Environments(observedEnvironment(7, "staging", setting.DeploymentBranchPolicyAll)))},
			after: observationtest.ResultOf(observationtest.Environments(func() observation.Environment {
				e := observedEnvironment(7, "staging", setting.DeploymentBranchPolicyProtectedBranches)
				e.Protection.AdminBypass = true
				return e
			}())),
			want: []UnexpectedOutsideChange{environmentBoolOutsideChange(t, "staging", setting.EnvironmentAdminBypass, false, true)},
		},
		{
			// 個別パターンの更新操作も Environment を宛先とするため、それぞれの直前と比べると変化が更新操作の数だけ並ぶ
			name:   "mode update and two pattern additions compare the protection only with the read before the mode update",
			change: deploymentPatternsChange(t, "staging", stagingAll, selectedPolicy(branchPattern("main"), tagPattern("v*"))),
			before: []observation.Result{stagingWith(stagingAll, 30), stagingWith(selectedStaging, 30), stagingWith(selectedStaging, 30)},
			after:  stagingWith(selectedStaging, 10),
			want:   []UnexpectedOutsideChange{waitTimerOutsideChange(t, "staging", 30, 10)},
		},
		{
			// 個別パターンは別の更新エンドポイントの設定で、方式の名前だけを比べる
			name:   "reviewers update does not compare the patterns of the same mode",
			change: reviewersChange(t, "staging", withReviewers(selectedStaging, false, 1), reviewerSet(2)),
			before: []observation.Result{observationtest.ResultOf(observationtest.Environments(withReviewers(selectedEnvironment(7, "staging", []setting.DeploymentPattern{branchPattern("main")}, 10), false, 1)))},
			after: observationtest.ResultOf(observationtest.Environments(withReviewers(
				selectedEnvironment(7, "staging", []setting.DeploymentPattern{branchPattern("main"), branchPattern("release/*")}, 10, 11), false, 2,
			))),
			want: nil,
		},
		{
			name:   "pattern removal and addition do not compare the protection",
			change: deploymentPatternsChange(t, "staging", selectedEnvironment(7, "staging", []setting.DeploymentPattern{branchPattern("feature/*")}, 11), selectedPolicy(branchPattern("main"))),
			before: []observation.Result{stagingWith(selectedStaging, 30), stagingWith(selectedStaging, 30)},
			after:  stagingWith(selectedStaging, 10),
			want:   nil,
		},
		{
			name: "push protection shown as a side effect of disabling secret scanning is not compared",
			change: func() changeplan.LogicalChange {
				change := singleUpdate(setting.SecretScanningEnabled, setting.BoolValue(false), basesOf(setting.SecretScanningEnabled, setting.BoolValue(true)))
				change.SideEffectSettings = []setting.Unit{setting.RepositorySettingUnit(setting.RepositoryPushProtection)}
				return change
			}(),
			before: []observation.Result{observationtest.ResultOf(publicSecretScanning(true, true)...)},
			after:  observationtest.ResultOf(publicSecretScanning(false, false)...),
			want:   nil,
		},
		{
			name:   "push protection not shown as a side effect of disabling secret scanning is compared",
			change: singleUpdate(setting.SecretScanningEnabled, setting.BoolValue(false), append(basesOf(setting.SecretScanningEnabled, setting.BoolValue(true)), basesOf(setting.RepositoryPushProtection, setting.BoolValue(false))...)),
			before: []observation.Result{observationtest.ResultOf(publicSecretScanning(true, false)...)},
			after:  observationtest.ResultOf(publicSecretScanning(false, true)...),
			want:   []UnexpectedOutsideChange{boolOutsideChange(setting.RepositoryPushProtection, false, true)},
		},
		{
			name:   "policy and criteria changed by the logical change are not compared",
			change: toSelectedChange(),
			before: []observation.Result{localOnly(false), selectedWith(false, setBack)},
			after:  selectedWith(false, declaredCriteria),
			want:   nil,
		},
		{
			// 同じ一覧のほかの変数は、変数の更新エンドポイントの変更対象外の設定に当たらない
			name:   "variable value change does not compare other variables of the same list",
			change: variableValueChange(t, "GO_VERSION", "1.26", "1.27"),
			before: []observation.Result{observationtest.ResultOf(observationtest.RepositoryVariables(observation.Variable{Name: "GO_VERSION", Value: "1.26"}, observation.Variable{Name: "OTHER", Value: "a"}))},
			after: observationtest.ResultOf(observationtest.RepositoryVariables(
				observation.Variable{Name: "GO_VERSION", Value: "1.27"}, observation.Variable{Name: "OTHER", Value: "b"}, observation.Variable{Name: "ADDED", Value: "c"},
			)),
			want: nil,
		},
		{
			// 変数の更新エンドポイントは変数ごとに別で、Environment の保護設定もほかの変数も変えない
			name: "environment variable value change does not compare the protection or other variables of the environment",
			change: environmentVariableValueChange(t, "staging",
				stagingAll.WithVariables(variables(observation.Variable{Name: "REGION", Value: "a"})), "REGION", "a", "b"),
			before: []observation.Result{stagingWith(stagingAll.WithVariables(variables(observation.Variable{Name: "REGION", Value: "a"}, observation.Variable{Name: "OTHER", Value: "x"})), 30)},
			after:  stagingWith(stagingAll.WithVariables(variables(observation.Variable{Name: "REGION", Value: "b"}, observation.Variable{Name: "OTHER", Value: "y"})), 10),
			want:   nil,
		},
		{
			name:   "environment variable creation does not compare the protection of the environment",
			change: createdEnvironmentVariableChange(t, "staging", "REGION", "b"),
			before: []observation.Result{stagingWith(stagingAll.WithVariables(variables()), 30)},
			after:  stagingWith(stagingAll.WithVariables(variables(observation.Variable{Name: "REGION", Value: "b"})), 10),
			want:   nil,
		},
		{
			name:   "oidc subject update includes the change of the omitted item",
			change: oidcSubjectChange(),
			before: []observation.Result{oidcSubjectObservation(false)},
			after:  oidcSubjectObservation(true),
			want:   []UnexpectedOutsideChange{immutableSubjectOutsideChange(false, true)},
		},
		{
			// Ruleset の更新エンドポイントは Ruleset の値だけを受け付けるため、同じ観測のほかの設定が変わっても比べない
			name:   "ruleset creation compares no setting",
			change: rulesetCreationChange(t, "protect"),
			before: []observation.Result{general()},
			after:  general(boolSetting(setting.AllowAutoMerge, true)),
			want:   nil,
		},
		{
			// 値の全体を置き換えるため、宛先の Ruleset の値は期待状態の確認が比べる
			name:   "ruleset value update compares no setting",
			change: rulesetValueUpdateChange(t, "protect"),
			before: []observation.Result{general(observationtest.Rulesets(statusChecksRuleset(false)))},
			after:  general(boolSetting(setting.AllowAutoMerge, true), observationtest.Rulesets(statusChecksRuleset(true))),
			want:   nil,
		},
		{
			// 削除は値を送らず、更新後に比べる値がない。消えた Ruleset の値を比べる実装は panic するか変化を返す
			name:   "ruleset deletion compares no setting",
			change: rulesetDeletionChange(t, "protect"),
			before: []observation.Result{general(observationtest.Rulesets(statusChecksRuleset(false)))},
			after:  general(boolSetting(setting.AllowAutoMerge, true), observationtest.Rulesets()),
			want:   nil,
		},
		{
			// 削除は宛先の Environment の中の設定ごと消すと示しており、更新後に比べる値がない。
			// 更新後にも同じ名前の Environment があり保護設定が違う観測にし、Environment の PUT と同じく比べる実装を失敗させる
			name:   "environment deletion compares no setting even if the environment remains with other protection",
			change: environmentDeletionChange(t, "production", deletableEnvironment(7, "production")),
			before: []observation.Result{observationtest.ResultOf(observationtest.Environments(deletableEnvironment(7, "production")))},
			after: observationtest.ResultOf(observationtest.Environments(func() observation.Environment {
				e := deletableEnvironment(7, "production")
				e.Protection.AdminBypass = false
				return e
			}())),
			want: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := unexpectedOutsideChanges(tc.change, tc.before, tc.after); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("unexpectedOutsideChanges() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestOmittedItemChanges は、更新操作の値が省略した項目を、更新直前と更新後の観測値で比べる規則を確かめる。
//
//trace:checks INV-001 FR-012
func TestOmittedItemChanges(t *testing.T) {
	observed := oidcSubjectObservation
	omitting := oidcSubjectChange().Operations[0]
	declaring := omitting
	declaring.SentValues = []settingdef.SentValue{settingdef.SendValue(setting.RepositorySettingUnit(setting.OIDCSubject), setting.OIDCSubjectCustomizationValue(setting.OIDCSubjectCustomization{UseDefault: true, UseImmutableSubject: new(true)}))}
	notReturned := observationtest.ResultOf(observationtest.Unavailable(setting.OIDCSubject, observation.UnverifiableNotReturned))
	cases := []struct {
		name      string
		operation changeplan.UpdateOperation
		before    observation.Result
		after     observation.Result
		want      []UnexpectedOutsideChange
	}{
		{
			name:      "omitted item changed from false to true returns the change",
			operation: omitting,
			before:    observed(false),
			after:     observed(true),
			want:      []UnexpectedOutsideChange{immutableSubjectOutsideChange(false, true)},
		},
		{
			name:      "omitted item kept returns nothing",
			operation: omitting,
			before:    observed(true),
			after:     observed(true),
			want:      nil,
		},
		{
			name:      "declared item changed returns nothing",
			operation: declaring,
			before:    observed(false),
			after:     observed(true),
			want:      nil,
		},
		{
			// 値が返らなかった観測とは比べられず、省略した項目を GitHub が保持した確認結果を保全の根拠にする (Actions の設計の更新方式)
			name:      "omitted item not returned after the update returns nothing",
			operation: omitting,
			before:    observed(false),
			after:     notReturned,
			want:      nil,
		},
		{
			name:      "omitted item not returned before the update returns nothing",
			operation: omitting,
			before:    notReturned,
			after:     observed(true),
			want:      nil,
		},
		{
			// 省略できる項目を持たない種別の値でも観測を読むと、保持期間を読まない観測を引いて止まる
			name:      "update of another setting returns nothing",
			operation: retentionDaysChange().Operations[0],
			before:    observation.Result{},
			after:     observation.Result{},
			want:      nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := omittedItemChanges(tc.operation, tc.before, tc.after); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("omittedItemChanges() = %v, want %v", got, tc.want)
			}
		})
	}
}

// statusChecksRulesetValue は、do_not_enforce_on_create が doNotEnforceOnCreate の required_status_checks のルールだけを持つ Ruleset の値。
func statusChecksRulesetValue(doNotEnforceOnCreate bool) setting.Ruleset {
	return setting.Ruleset{
		Target: setting.RulesetTargetBranch, Enforcement: setting.RulesetEnforcementActive,
		Conditions:   setting.RulesetConditions{RefName: &setting.RefNameCondition{Include: []string{"~DEFAULT_BRANCH"}, Exclude: []string{}}},
		BypassActors: []setting.BypassActor{},
		Rules:        []setting.RulesetRule{setting.RequiredStatusChecksRule(setting.RequiredStatusChecksParameters{DoNotEnforceOnCreate: doNotEnforceOnCreate})},
	}
}

// statusChecksRuleset は、protect を、do_not_enforce_on_create が doNotEnforceOnCreate の値として読んだ Ruleset の観測結果。
func statusChecksRuleset(doNotEnforceOnCreate bool) observation.Ruleset {
	return observation.InterpretedRuleset(42, "protect", statusChecksRulesetValue(doNotEnforceOnCreate))
}

// TestOutsideChangesAt は、論理的な設定変更が変えない設定を、管理範囲によらず比べる規則を確かめる。
//
//trace:checks INV-001 FR-012
func TestOutsideChangesAt(t *testing.T) {
	// publicGeneral は、Secret scanning の2設定が有効の公開リポジトリの観測を、options で変えたもの。
	publicGeneral := func(options ...observationtest.Option) observation.Result {
		return observationtest.ResultOf(append(publicSecretScanning(true, true), options...)...)
	}
	// workflowPermissions は、デフォルトのワークフロー権限が level で、Pull Request の承認を canApprove にする指定。
	workflowPermissions := func(level setting.PermissionLevel, canApprove bool) []observationtest.Option {
		return []observationtest.Option{
			observationtest.Setting(setting.DefaultWorkflowPermissions, setting.PermissionLevelValue(level)), boolSetting(setting.CanApprovePullRequestReviews, canApprove),
		}
	}
	allowing := func(policy setting.AllowedActionsPolicy, shaPinningRequired bool) observation.Result {
		return observationtest.ResultOf(observationtest.ActionsAllowing(observation.Observed(policy), observation.Observed(shaPinningRequired)))
	}
	selecting := func(criteria setting.SelectedActionsCriteria) observation.Result {
		return observationtest.ResultOf(observationtest.ActionsSelecting(observation.Observed(criteria), observation.Observed(false)))
	}
	actionsDisabled := observationtest.ResultOf(observationtest.ActionsDisabled())
	cases := []struct {
		name          string
		change        changeplan.LogicalChange
		endpoint      settingdef.UpdateEndpoint
		before, after observation.Result
		want          []UnexpectedOutsideChange
	}{
		{
			name:     "same settings have no change",
			change:   allowAutoMergeChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(boolSetting(setting.AllowAutoMerge, false), boolSetting(setting.DeleteBranchOnMerge, false)),
			after:    publicGeneral(boolSetting(setting.AllowAutoMerge, false), boolSetting(setting.DeleteBranchOnMerge, false)),
			want:     nil,
		},
		{
			name:     "has_pull_requests change does not report its own setting but reports a different pull_request_creation_policy",
			change:   singleUpdate(setting.HasPullRequests, setting.BoolValue(false), basesOf(setting.HasPullRequests, setting.BoolValue(true))),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(),
			after: publicGeneral(
				boolSetting(setting.HasPullRequests, false),
				observationtest.Setting(setting.PullRequestCreation, setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyCollaboratorsOnly)),
			),
			want: []UnexpectedOutsideChange{outsideChange(
				setting.RepositorySettingUnit(setting.PullRequestCreation),
				ObservedOutsideValue(setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyAll)),
				ObservedOutsideValue(setting.PullRequestCreationPolicyValue(setting.PullRequestCreationPolicyCollaboratorsOnly)),
			)},
		},
		{
			name:     "is_template change does not report its own setting",
			change:   singleUpdate(setting.IsTemplate, setting.BoolValue(true), basesOf(setting.IsTemplate, setting.BoolValue(false))),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(),
			after:    publicGeneral(boolSetting(setting.IsTemplate, true)),
			want:     nil,
		},
		{
			name:     "description change does not report its own setting but reports a different homepage",
			change:   singleUpdate(setting.Description, setting.FreeFormValue("b"), basesOf(setting.Description, setting.FreeFormValue("a"))),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(observationtest.Setting(setting.Description, setting.FreeFormValue("a")), observationtest.Setting(setting.Homepage, setting.FreeFormValue(""))),
			after:    publicGeneral(observationtest.Setting(setting.Description, setting.FreeFormValue("b")), observationtest.Setting(setting.Homepage, setting.FreeFormValue("x"))),
			want:     []UnexpectedOutsideChange{outsideChange(setting.RepositorySettingUnit(setting.Homepage), ObservedOutsideValue(setting.FreeFormValue("")), ObservedOutsideValue(setting.FreeFormValue("x")))},
		},
		{
			name:     "general change reports a different default_branch",
			change:   allowAutoMergeChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("main"))),
			after:    publicGeneral(observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("release/v1"))),
			want:     []UnexpectedOutsideChange{outsideChange(setting.RepositorySettingUnit(setting.DefaultBranch), ObservedOutsideValue(setting.DefaultBranchValue("main")), ObservedOutsideValue(setting.DefaultBranchValue("release/v1")))},
		},
		{
			name:     "default_branch change does not report its own setting",
			change:   defaultBranchChange("main", "develop"),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("main"))),
			after:    publicGeneral(observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("develop"))),
			want:     nil,
		},
		{
			name:     "workflow permissions change does not compare default_branch",
			change:   defaultWorkflowPermissionsChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.DefaultWorkflowPermissions),
			before:   observationtest.ResultOf(append(workflowPermissions(setting.PermissionWrite, false), observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("main")))...),
			after:    observationtest.ResultOf(append(workflowPermissions(setting.PermissionRead, false), observationtest.Setting(setting.DefaultBranch, setting.DefaultBranchValue("release/v1")))...),
			want:     nil,
		},
		{
			name:     "allow_auto_merge change reports different delete_branch_on_merge with both values",
			change:   allowAutoMergeChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(boolSetting(setting.DeleteBranchOnMerge, false)),
			after:    publicGeneral(boolSetting(setting.DeleteBranchOnMerge, true)),
			want:     []UnexpectedOutsideChange{boolOutsideChange(setting.DeleteBranchOnMerge, false, true)},
		},
		{
			name:     "allow_auto_merge change does not report its own setting",
			change:   allowAutoMergeChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(boolSetting(setting.AllowAutoMerge, false)),
			after:    publicGeneral(boolSetting(setting.AllowAutoMerge, true)),
			want:     nil,
		},
		{
			name:     "delete_branch_on_merge change reports different allow_auto_merge with both values",
			change:   deleteBranchOnMergeChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(boolSetting(setting.AllowAutoMerge, false)),
			after:    publicGeneral(boolSetting(setting.AllowAutoMerge, true)),
			want:     []UnexpectedOutsideChange{boolOutsideChange(setting.AllowAutoMerge, false, true)},
		},
		{
			name:     "delete_branch_on_merge change does not report its own setting",
			change:   deleteBranchOnMergeChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(boolSetting(setting.DeleteBranchOnMerge, false)),
			after:    publicGeneral(boolSetting(setting.DeleteBranchOnMerge, true)),
			want:     nil,
		},
		{
			name:     "default_workflow_permissions change reports different can_approve_pull_request_reviews with both values",
			change:   defaultWorkflowPermissionsChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.DefaultWorkflowPermissions),
			before:   observationtest.ResultOf(workflowPermissions(setting.PermissionWrite, false)...),
			after:    observationtest.ResultOf(workflowPermissions(setting.PermissionRead, true)...),
			want:     []UnexpectedOutsideChange{boolOutsideChange(setting.CanApprovePullRequestReviews, false, true)},
		},
		{
			name:     "can_approve_pull_request_reviews change reports different default_workflow_permissions with both values",
			change:   canApprovePullRequestReviewsChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.DefaultWorkflowPermissions),
			before:   observationtest.ResultOf(workflowPermissions(setting.PermissionRead, true)...),
			after:    observationtest.ResultOf(workflowPermissions(setting.PermissionWrite, false)...),
			want: []UnexpectedOutsideChange{outsideChange(
				setting.RepositorySettingUnit(setting.DefaultWorkflowPermissions),
				ObservedOutsideValue(setting.PermissionLevelValue(setting.PermissionRead)),
				ObservedOutsideValue(setting.PermissionLevelValue(setting.PermissionWrite)),
			)},
		},
		{
			name:     "general change reports different secret scanning settings at the same endpoint",
			change:   allowAutoMergeChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(),
			after:    observationtest.ResultOf(publicSecretScanning(false, false)...),
			want: []UnexpectedOutsideChange{
				boolOutsideChange(setting.SecretScanningEnabled, true, false),
				boolOutsideChange(setting.RepositoryPushProtection, true, false),
			},
		},
		{
			name:     "secret scanning change reports different general settings and the other secret scanning setting",
			change:   singleUpdate(setting.RepositoryPushProtection, setting.BoolValue(false), basesOf(setting.RepositoryPushProtection, setting.BoolValue(true))),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(boolSetting(setting.AllowAutoMerge, false)),
			after:    observationtest.ResultOf(append(publicSecretScanning(false, false), boolSetting(setting.AllowAutoMerge, true))...),
			want: []UnexpectedOutsideChange{
				boolOutsideChange(setting.AllowAutoMerge, false, true),
				boolOutsideChange(setting.SecretScanningEnabled, true, false),
			},
		},
		{
			name:     "workflow permissions change does not compare general settings",
			change:   defaultWorkflowPermissionsChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.DefaultWorkflowPermissions),
			before:   observationtest.ResultOf(append(workflowPermissions(setting.PermissionWrite, false), boolSetting(setting.AllowAutoMerge, false), boolSetting(setting.DeleteBranchOnMerge, false))...),
			after:    observationtest.ResultOf(append(workflowPermissions(setting.PermissionRead, false), boolSetting(setting.AllowAutoMerge, true), boolSetting(setting.DeleteBranchOnMerge, true))...),
			want:     nil,
		},
		{
			name:     "general change does not compare workflow permissions settings",
			change:   allowAutoMergeChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowAutoMerge),
			before:   publicGeneral(append(workflowPermissions(setting.PermissionWrite, false), boolSetting(setting.AllowAutoMerge, false), boolSetting(setting.DeleteBranchOnMerge, false))...),
			after:    publicGeneral(append(workflowPermissions(setting.PermissionRead, true), boolSetting(setting.AllowAutoMerge, true), boolSetting(setting.DeleteBranchOnMerge, false))...),
			want:     nil,
		},
		{
			name:     "allowed_actions change reports different sha_pinning_required with both values",
			change:   allowedActionsChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowedActions),
			before:   allowing(setting.AllowedActionsAll, false),
			after:    allowing(setting.AllowedActionsLocalOnly, true),
			want:     []UnexpectedOutsideChange{boolOutsideChange(setting.SHAPinningRequired, false, true)},
		},
		{
			// 比べられない値を変化なしと推測しない。完了にしないことは、期待状態の確認が観測不能になることで保たれる
			name:     "sha_pinning_required unavailable after the update is not reported",
			change:   allowedActionsChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowedActions),
			before:   allowing(setting.AllowedActionsAll, false),
			after:    actionsDisabled,
			want:     nil,
		},
		{
			name:     "sha_pinning_required unavailable before the update is not reported",
			change:   allowedActionsChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowedActions),
			before:   actionsDisabled,
			after:    allowing(setting.AllowedActionsLocalOnly, true),
			want:     nil,
		},
		{
			name:     "sha_pinning_required unavailable both before and after the update is not reported",
			change:   allowedActionsChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowedActions),
			before:   actionsDisabled,
			after:    actionsDisabled,
			want:     nil,
		},
		{
			// 観測不能を含む組の比べ方は TestObservationChange が確かめ、ここでは設定の観測結果がその判定を通ることだけを確かめる
			name:     "allowed_actions of an unknown value before the update and observed after it is reported as unknown value",
			change:   shaPinningRequiredChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowedActions),
			before: observationtest.ResultOf(observationtest.ActionsAllowing(
				observation.Unavailable[setting.AllowedActionsPolicy](observation.UnverifiableUnknownValue), observation.Observed(false))),
			after: allowing(setting.AllowedActionsAll, true),
			want:  []UnexpectedOutsideChange{outsideChange(setting.RepositorySettingUnit(setting.AllowedActions), unknownOutside(), ObservedOutsideValue(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)))},
		},
		{
			name:     "selected_actions change does not compare allowed_actions or sha_pinning_required",
			change:   selectedActionsChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.SelectedActions),
			before:   selecting(setting.SelectedActionsCriteria{}),
			after:    allowing(setting.AllowedActionsAll, true),
			want:     nil,
		},
		{
			// 値の保全は、GitHub が省略した値を保持するという確認結果を根拠にする
			name:     "disabling actions does not report allowed_actions or sha_pinning_required unavailable after the update",
			change:   enabledStateChange(false),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowedActions),
			before:   allowing(setting.AllowedActionsAll, true),
			after:    actionsDisabled,
			want:     nil,
		},
		{
			name:     "disabling actions not reflected reports different sha_pinning_required with both values",
			change:   enabledStateChange(false),
			endpoint: settingdef.All().UpdateEndpointOf(setting.AllowedActions),
			before:   allowing(setting.AllowedActionsAll, false),
			after:    allowing(setting.AllowedActionsAll, true),
			want:     []UnexpectedOutsideChange{boolOutsideChange(setting.SHAPinningRequired, false, true)},
		},
		{
			// apply の実行からは到達しない組。選択方式の Actions 許可条件を変更対象外の設定にする更新エンドポイントがないため、
			// 比較が値の判定を通ることだけを、一覧に依らない入力で確かめる
			name:     "outside criteria differing only in the order of patterns are not reported",
			change:   allowedActionsChange(),
			endpoint: settingdef.All().UpdateEndpointOf(setting.SelectedActions),
			before:   selecting(setting.SelectedActionsCriteria{PatternsAllowed: []string{"a/*", "b/*"}}),
			after:    selecting(setting.SelectedActionsCriteria{PatternsAllowed: []string{"b/*", "a/*"}}),
			want:     nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := outsideChangesAt(settingdef.All().ObservedSettingsAt(tc.endpoint), tc.change.ExcludedFromOutsideSettings(), tc.before, tc.after); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("outsideChangesAt() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestOutsideChangesAt_EnvironmentEndpoint は、Environment の PUT の更新エンドポイントで、デプロイ元制限の方式を、その名前の Environment から引いて比べる規則を確かめる。
// 方式は apply が一覧から引く唯一の設定で、保護設定の項目は観測結果から値の全体を読むため、ここでは方式の引き方に絞る。
//
//trace:checks INV-001 FR-012
func TestOutsideChangesAt_EnvironmentEndpoint(t *testing.T) {
	staging := mustEnvironmentName(t, "staging")
	observed := func(protection observation.EnvironmentProtection, others ...observation.Environment) observation.Result {
		return stagingObservedWith(setting.DeploymentBranchPolicyAll, protection, others...)
	}
	base := observation.EnvironmentProtection{WaitTimer: observation.Observed(30), ReviewerSet: observation.Observed(reviewerRule(1, 2)), PreventSelfReview: observation.Observed(true), AdminBypass: true}
	cases := []struct {
		name          string
		before, after observation.Result
		want          []UnexpectedOutsideChange
	}{
		{
			name:   "changed mode is named under the declared environment name with the mode names before the protection",
			before: observed(base),
			after:  stagingObservedWith(setting.DeploymentBranchPolicyProtectedBranches, observation.EnvironmentProtection{WaitTimer: observation.Observed(10), ReviewerSet: observation.Observed(reviewerRule(1, 2)), PreventSelfReview: observation.Observed(true), AdminBypass: true}),
			want: []UnexpectedOutsideChange{
				modeOutsideChange(t, "staging", setting.DeploymentBranchPolicyAll, setting.DeploymentBranchPolicyProtectedBranches),
				waitTimerOutsideChange(t, "staging", 30, 10),
			},
		},
		{
			// 方式は一覧の要素から読むため、個別パターンが観測不能でも比べる。値の全体で比べると、知らない値からの変化に見える
			name: "mode is compared even if the deployment patterns before the update are unavailable",
			before: func() observation.Result {
				unknown := observation.Unavailable[observation.DeploymentPatterns](observation.UnverifiableUnknownValue)
				e := observedEnvironment(7, "Staging", setting.DeploymentBranchPolicySelected).WithDeploymentPatterns(unknown)
				e.Protection = base
				return observationtest.ResultOf(observationtest.Environments(e))
			}(),
			after: observed(base),
			want:  []UnexpectedOutsideChange{modeOutsideChange(t, "staging", setting.DeploymentBranchPolicySelected, setting.DeploymentBranchPolicyAll)},
		},
		{
			name:   "changed mode of another environment is not compared",
			before: observed(base, observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll)),
			after:  observed(base, observedEnvironment(8, "production", setting.DeploymentBranchPolicySelected)),
			want:   nil,
		},
		{
			// 作成する Environment の、作成の直前の観測
			name:   "absent before the update is not compared",
			before: observationtest.ResultOf(observationtest.Environments()),
			after:  observed(base),
			want:   nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := outsideChangesAt(settingdef.All().ObservedSettingsAt(settingdef.EnvironmentEndpoint(staging)), nil, tc.before, tc.after); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("outsideChangesAt() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestOutsideChangesAt_EnvironmentProtection は、Environment の PUT の更新エンドポイントで、保護設定の項目ごとの差を、項目の管理の単位と観測結果で返し、除く単位の項目を比べない規則を確かめる。
// 値の比べ方と除く単位の同一性は、ほかの設定と同じ判定を通るため、ここでは代表のケースに絞る。
//
//trace:checks INV-001 FR-012
func TestOutsideChangesAt_EnvironmentProtection(t *testing.T) {
	staging := mustEnvironmentName(t, "staging")
	base := observation.EnvironmentProtection{WaitTimer: observation.Observed(30), ReviewerSet: observation.Observed(reviewerRule(1, 2)), PreventSelfReview: observation.Observed(true), AdminBypass: true}
	// with は、base を change で変えた保護設定。
	with := func(change func(*observation.EnvironmentProtection)) observation.EnvironmentProtection {
		p := base
		change(&p)
		return p
	}
	cases := []struct {
		name          string
		excluded      []setting.Unit
		before, after observation.EnvironmentProtection
		want          []UnexpectedOutsideChange
	}{
		{
			name:     "excluded items are not compared while the other items are",
			excluded: []setting.Unit{setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, staging), setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, staging)},
			before:   base,
			after:    observation.EnvironmentProtection{WaitTimer: observation.Observed(5), ReviewerSet: observation.Observed(reviewerRule(1, 2)), PreventSelfReview: observation.Observed(false), AdminBypass: false},
			want:     []UnexpectedOutsideChange{environmentBoolOutsideChange(t, "staging", setting.EnvironmentAdminBypass, true, false)},
		},
		{
			// 除く単位は名前の綴りではなく同一性で比べる。同じ綴りで比べる実装を失敗させる
			name:     "item excluded under a name differing only in case is not compared",
			excluded: []setting.Unit{setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, mustEnvironmentName(t, "STAGING"))},
			before:   base,
			after:    with(func(p *observation.EnvironmentProtection) { p.WaitTimer = observation.Observed(10) }),
		},
		{
			name:   "all four changed are four changes in the order wait_timer, reviewers, prevent_self_review, can_admins_bypass",
			before: base,
			after:  observation.EnvironmentProtection{WaitTimer: observation.Observed(5), ReviewerSet: observation.Observed(reviewerRule(1)), PreventSelfReview: observation.Observed(false)},
			want: []UnexpectedOutsideChange{
				waitTimerOutsideChange(t, "staging", 30, 5),
				environmentOutsideChange(t, "staging", setting.EnvironmentReviewerSet, observedReviewers(reviewerRule(1, 2)), observedReviewers(reviewerRule(1))),
				environmentBoolOutsideChange(t, "staging", setting.EnvironmentPreventSelfReview, true, false),
				environmentBoolOutsideChange(t, "staging", setting.EnvironmentAdminBypass, true, false),
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := stagingObservedWith(setting.DeploymentBranchPolicyAll, tc.before)
			after := stagingObservedWith(setting.DeploymentBranchPolicyAll, tc.after)
			if got := outsideChangesAt(settingdef.All().ObservedSettingsAt(settingdef.EnvironmentEndpoint(staging)), tc.excluded, before, after); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("outsideChangesAt() = %v, want %v", got, tc.want)
			}
		})
	}
}

// stagingObservedWith は、方式 mode と保護設定 protection を持つ綴り Staging の Environment と others を一覧の全体とする観測。
func stagingObservedWith(mode setting.DeploymentBranchPolicyMode, protection observation.EnvironmentProtection, others ...observation.Environment) observation.Result {
	e := observedEnvironment(7, "Staging", mode)
	e.Protection = protection
	return observationtest.ResultOf(observationtest.Environments(append(others, e)...))
}

// TestObservedSettingChange_PanicsOnUndefinedPart は、観測する部分を足して比べ方を足し忘れた設定を、比べずに通さないことを確かめる。
func TestObservedSettingChange_PanicsOnUndefinedPart(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("observedSettingChange() did not panic")
		}
	}()
	observedSettingChange(settingdef.ObservedSettingAtEndpoint{}, observation.Result{}, observation.Result{})
}

// TestUnexpectedOutsideChange_Readers は、予期しない変化の読み取りが、設定、項目、更新直前と更新後の観測結果をそのまま返し、
// 観測結果が設定の値、方式、知らない値のうち持つものだけを返すことを確かめる。
func TestUnexpectedOutsideChange_Readers(t *testing.T) {
	unit := setting.RepositorySettingUnit(setting.OIDCSubject)
	value := setting.BoolValue(false)
	before, after := ObservedOutsideValue(value), ObservedOutsideMode(setting.DeploymentBranchPolicySelected)

	t.Run("change returns its setting, item and observations", func(t *testing.T) {
		got := NewUnexpectedOutsideChange(unit, setting.OIDCSubjectUseImmutableSubject, before, after)
		if got.Setting() != unit || got.Item() != setting.OIDCSubjectUseImmutableSubject || !reflect.DeepEqual(got.Before(), before) || !reflect.DeepEqual(got.After(), after) {
			t.Errorf("Setting(), Item(), Before(), After() = %v, %v, %v, %v, want %v, %v, %v, %v",
				got.Setting(), got.Item(), got.Before(), got.After(), unit, setting.OIDCSubjectUseImmutableSubject, before, after)
		}
	})

	cases := []struct {
		name         string
		observation  OutsideObservation
		wantObserved bool
		wantValue    setting.Value
		wantMode     setting.DeploymentBranchPolicyMode
		wantIsMode   bool
	}{
		{name: "value observation returns the value", observation: before, wantObserved: true, wantValue: value},
		{name: "mode observation returns the mode", observation: after, wantObserved: true, wantMode: setting.DeploymentBranchPolicySelected, wantIsMode: true},
		{name: "unknown value returns nothing", observation: unknownOutside()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mode, isMode := tc.observation.Mode()
			if tc.observation.Observed() != tc.wantObserved || !reflect.DeepEqual(tc.observation.Value(), tc.wantValue) || mode != tc.wantMode || isMode != tc.wantIsMode {
				t.Errorf("Observed(), Value(), Mode() = %t, %v, (%q, %t), want %t, %v, (%q, %t)",
					tc.observation.Observed(), tc.observation.Value(), mode, isMode, tc.wantObserved, tc.wantValue, tc.wantMode, tc.wantIsMode)
			}
		})
	}
}

// TestObservationChange は、変更対象外の設定の更新の前後の観測結果が予期しない変化かを判定する規則を確かめる。
// 知らない値は reco の知るどの値とも異なるため、観測値との差は値が変わったことを表す（ドメインモデルの変更計画・論理的な設定変更・変更結果）。
//
//trace:checks INV-001 FR-012
func TestObservationChange(t *testing.T) {
	unknown := observation.Unavailable[bool](observation.UnverifiableUnknownValue)
	disabled := observation.Unavailable[bool](observation.UpperSettingState(setting.ActionsEnabled))
	observedTrue, observedFalse := ObservedOutsideValue(setting.BoolValue(true)), ObservedOutsideValue(setting.BoolValue(false))
	cases := []struct {
		name                  string
		before, after         observation.SettingObservation[bool]
		wantBefore, wantAfter OutsideObservation
		wantChanged           bool
	}{
		{name: "same observed values are not a change", before: observation.Observed(true), after: observation.Observed(true), wantBefore: observedTrue, wantAfter: observedTrue},
		{name: "different observed values are a change", before: observation.Observed(true), after: observation.Observed(false), wantBefore: observedTrue, wantAfter: observedFalse, wantChanged: true},
		{name: "an unknown value before and an observed value after are a change", before: unknown, after: observation.Observed(true), wantBefore: unknownOutside(), wantAfter: observedTrue, wantChanged: true},
		{name: "an observed value before and an unknown value after are a change", before: observation.Observed(true), after: unknown, wantBefore: observedTrue, wantAfter: unknownOutside(), wantChanged: true},
		{name: "unknown values on both sides are not compared", before: unknown, after: unknown},
		{name: "an unknown value and another reason are not compared", before: unknown, after: disabled},
		{name: "another reason and an observed value are not compared", before: disabled, after: observation.Observed(true)},
		{name: "an observed value and another reason are not compared", before: observation.Observed(true), after: disabled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before, after, changed := observationChange(tc.before, tc.after, func(a, b bool) bool { return a == b }, func(b bool) outsideValue {
				return settingOutsideValue(setting.BoolValue(b))
			})
			if !reflect.DeepEqual(before, tc.wantBefore) || !reflect.DeepEqual(after, tc.wantAfter) || changed != tc.wantChanged {
				t.Errorf("observationChange() = (%+v, %+v, %t), want (%+v, %+v, %t)", before, after, changed, tc.wantBefore, tc.wantAfter, tc.wantChanged)
			}
		})
	}
}
