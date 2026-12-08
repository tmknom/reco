package changeplan

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestJudge は、照合結果を判断の照合結果に写し、変更予定にだけ適用可能性を持たせることを確かめる。
//
//trace:checks FR-006
func TestJudge(t *testing.T) {
	unit := setting.RepositorySettingUnit(setting.AllowAutoMerge)
	cases := []struct {
		name string
		in   reconciledSetting
		want Judgment
	}{
		{
			name: "match is a match without an applicability",
			in:   reconciledSetting{Unit: unit, Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Result: Match},
			want: MatchJudgment(),
		},
		{
			name: "mismatch is a mismatch with its applicability",
			in:   reconciledSetting{Unit: unit, Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch},
			want: MismatchJudgment(Applicable()),
		},
		{
			name: "not comparable is not comparable with its applicability",
			in:   reconciledSetting{Unit: unit, Observed: observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue), Desired: setting.BoolValue(true), Result: NotComparable},
			want: NotComparableJudgment(unverifiableValue(observation.UnverifiableUnknownValue)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := judge(tc.in, []reconciledSetting{tc.in}, observation.Result{}, settingdef.All()); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge() = %+v, want %+v", got, tc.want)
			}
		})
	}

	t.Run("undefined result panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("judge() did not panic")
			}
		}()
		in := reconciledSetting{Unit: unit, Desired: setting.BoolValue(true)}
		_ = judge(in, []reconciledSetting{in}, observation.Result{}, settingdef.All())
	})
}

//trace:checks FR-006
func TestJudgeApplicability(t *testing.T) {
	notComparable := func(key setting.Key, reason observation.UnavailableReason) reconciledSetting {
		return reconciledSetting{Unit: setting.RepositorySettingUnit(key), Observed: observation.Unavailable[setting.Value](reason), Result: NotComparable}
	}
	shaPinningDisabled := notComparable(setting.SHAPinningRequired, observation.UpperSettingState(setting.ActionsEnabled))
	selectingPolicy := func(observed observation.SettingObservation[setting.Value]) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.AllowedActions), observed, setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected))
	}
	generalMismatch := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch}
	enablesActions := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch}
	accessLevelPublic := notComparable(setting.ActionsAccessLevel, observation.RepositoryVisibility(repository.VisibilityPublic))
	notConfigured := observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured))
	configuresDefaultSetup := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: notConfigured, Desired: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured), Result: Mismatch}
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	creation := func(name setting.EnvironmentName) reconciledSetting {
		return reconciledSetting{Unit: setting.EnvironmentUnit(name), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Result: Mismatch}
	}
	environmentPolicy := func(name setting.EnvironmentName, reason observation.UnavailableReason) reconciledSetting {
		return reconciledSetting{
			Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, name), Observed: observation.Unavailable[setting.Value](reason),
			Desired: setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll)), Result: NotComparable,
		}
	}
	environmentVariable := func(name setting.EnvironmentName, reason observation.UnavailableReason) reconciledSetting {
		return reconciledSetting{
			Unit: environmentVariableUnit(name, mustVariableName(t, "REGION")), Observed: observation.Unavailable[setting.Value](reason),
			Desired: setting.VariableValue("eu"), Result: NotComparable,
		}
	}
	existenceUnknownEnvironment := reconciledSetting{
		Unit: setting.EnvironmentUnit(production), Observed: observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown), Desired: setting.Present(), Result: NotComparable,
	}
	cases := []struct {
		name string
		in   reconciledSetting
		// settings は、in と同じリポジトリの計画に並ぶ照合した管理設定。in を含む。
		settings []reconciledSetting
		// observed は、更新の前提の設定を読む変更予定の計画時の観測結果。読まない変更予定ではゼロ値。
		observed observation.Result
		want     Applicability
	}{
		{
			name: "mismatch is applicable",
			in:   reconciledSetting{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch},
			want: Applicable(),
		},
		{
			name: "allowed_actions not comparable because actions is disabled is applicable",
			in:   notComparable(setting.AllowedActions, observation.UpperSettingState(setting.ActionsEnabled)),
			want: Applicable(),
		},
		{
			// 入力検証が、selected_actions の宣言に allowed_actions: selected の宣言を求める
			name:     "selected_actions not comparable because it is not in use under the policy is applicable",
			in:       notComparable(setting.SelectedActions, observation.UpperSettingState(setting.AllowedActions)),
			settings: []reconciledSetting{selectingPolicy(observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll))), notComparable(setting.SelectedActions, observation.UpperSettingState(setting.AllowedActions))},
			want:     Applicable(),
		},
		{
			name:     "selected_actions not comparable because actions is disabled is applicable",
			in:       notComparable(setting.SelectedActions, observation.UpperSettingState(setting.ActionsEnabled)),
			settings: []reconciledSetting{selectingPolicy(observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))), notComparable(setting.SelectedActions, observation.UpperSettingState(setting.ActionsEnabled))},
			want:     Applicable(),
		},
		{
			name:     "sha_pinning_required mismatch is applicable without a declaration enabling actions",
			in:       reconciledSetting{Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch},
			observed: observationtest.ResultOf(observationtest.ActionsAllowing(observation.Observed(setting.AllowedActionsAll), observation.Observed(false))),
			want:     Applicable(),
		},
		{
			name:     "sha_pinning_required not comparable because actions is disabled is not applicable when actions stays disabled",
			in:       shaPinningDisabled,
			settings: []reconciledSetting{generalMismatch, shaPinningDisabled},
			want:     unresolvedConditionOf(setting.SHAPinningRequired),
		},
		{
			name:     "sha_pinning_required not comparable because actions is disabled is applicable when the same plan enables actions",
			in:       shaPinningDisabled,
			settings: []reconciledSetting{enablesActions, shaPinningDisabled},
			want:     Applicable(),
		},
		{
			name: "access_level not comparable because the repository is public is not applicable",
			in:   accessLevelPublic,
			want: unchangeableConditionOf(setting.ActionsAccessLevel),
		},
		{
			name:     "access_level not comparable because the repository is public stays not applicable when the same plan enables actions",
			in:       accessLevelPublic,
			settings: []reconciledSetting{enablesActions, accessLevelPublic},
			want:     unchangeableConditionOf(setting.ActionsAccessLevel),
		},
		{
			name: "environment whose existence cannot be determined is not applicable",
			in:   existenceUnknownEnvironment,
			want: unverifiableValue(observation.UnverifiableExistenceUnknown),
		},
		{
			name:     "mode of an environment whose existence cannot be determined is not applicable",
			in:       environmentPolicy(production, observation.UnverifiableExistenceUnknown),
			settings: []reconciledSetting{existenceUnknownEnvironment, environmentPolicy(production, observation.UnverifiableExistenceUnknown)},
			want:     unverifiableValue(observation.UnverifiableExistenceUnknown),
		},
		{
			name: "secret_scanning not comparable because the repository is private is not applicable",
			in:   notComparable(setting.SecretScanningEnabled, observation.RepositoryVisibility(repository.VisibilityPrivate)),
			want: unchangeableConditionOf(setting.SecretScanningEnabled),
		},
		{
			name: "push protection not comparable because the repository is private is not applicable",
			in:   notComparable(setting.RepositoryPushProtection, observation.RepositoryVisibility(repository.VisibilityPrivate)),
			want: unchangeableConditionOf(setting.RepositoryPushProtection),
		},
		{
			name: "private_vulnerability_reporting not comparable because the repository is private is not applicable",
			in:   notComparable(setting.PrivateVulnerabilityReportingEnabled, observation.RepositoryVisibility(repository.VisibilityPrivate)),
			want: unchangeableConditionOf(setting.PrivateVulnerabilityReportingEnabled),
		},
		{
			name: "default setup state not comparable because the repository is private is not applicable",
			in:   notComparable(setting.DefaultSetupState, observation.RepositoryVisibility(repository.VisibilityPrivate)),
			want: unchangeableConditionOf(setting.DefaultSetupState),
		},
		{
			name: "default setup query suite not comparable because the repository is private is not applicable with the condition of the state",
			in:   notComparable(setting.DefaultSetupQuerySuite, observation.RepositoryVisibility(repository.VisibilityPrivate)),
			want: unchangeableConditionOf(setting.DefaultSetupState),
		},
		{
			name: "default setup languages not comparable because default setup is not configured are not applicable without configuring it",
			in:   notComparable(setting.DefaultSetupLanguages, observation.UpperSettingState(setting.DefaultSetupState)),
			want: unresolvedConditionOf(setting.DefaultSetupLanguages),
		},
		{
			name:     "default setup query suite not comparable because default setup is not configured is applicable when the plan configures it",
			in:       notComparable(setting.DefaultSetupQuerySuite, observation.UpperSettingState(setting.DefaultSetupState)),
			settings: []reconciledSetting{configuresDefaultSetup, notComparable(setting.DefaultSetupQuerySuite, observation.UpperSettingState(setting.DefaultSetupState))},
			want:     Applicable(),
		},
		{
			name: "default setup query suite mismatch is applicable",
			in: reconciledSetting{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), Result: Mismatch,
				Observed: observation.Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteDefault)),
				Desired:  setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended),
			},
			observed: observationtest.ResultOf(observationtest.DefaultSetupConfigured(
				observation.Observed([]string{"go"}), observation.Observed(setting.CodeScanningQuerySuiteDefault), observation.Observed(setting.CodeScanningThreatModelRemote),
			)),
			want: Applicable(),
		},
		{
			name: "default setup state mismatch to not configure is applicable",
			in: reconciledSetting{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Result: Mismatch,
				Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)),
				Desired:  setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured),
			},
			want: Applicable(),
		},
		{
			name:     "approval_policy not comparable because the repository is private is not applicable even if the plan enables actions",
			in:       notComparable(setting.ForkPullRequestApproval, observation.RepositoryVisibility(repository.VisibilityPrivate)),
			settings: []reconciledSetting{enablesActions, notComparable(setting.ForkPullRequestApproval, observation.RepositoryVisibility(repository.VisibilityPrivate))},
			want:     unchangeableConditionOf(setting.ForkPullRequestApproval),
		},
		{
			name:     "private fork pull request workflows not comparable because the repository is public is not applicable even if the plan enables actions",
			in:       notComparable(setting.PrivateForkPullRequestWorkflows, observation.RepositoryVisibility(repository.VisibilityPublic)),
			settings: []reconciledSetting{enablesActions, notComparable(setting.PrivateForkPullRequestWorkflows, observation.RepositoryVisibility(repository.VisibilityPublic))},
			want:     unchangeableConditionOf(setting.PrivateForkPullRequestWorkflows),
		},
		{
			name:     "mode of an absent environment created in the same plan is applicable",
			in:       environmentPolicy(production, observation.ParentExistence(setting.EnvironmentResource)),
			settings: []reconciledSetting{creation(production), environmentPolicy(production, observation.ParentExistence(setting.EnvironmentResource))},
			want:     Applicable(),
		},
		{
			name:     "variable of an absent environment created in the same plan is applicable",
			in:       environmentVariable(production, observation.ParentExistence(setting.EnvironmentResource)),
			settings: []reconciledSetting{creation(production), environmentVariable(production, observation.ParentExistence(setting.EnvironmentResource))},
			want:     Applicable(),
		},
		{
			name:     "variable of an environment whose existence cannot be determined is not applicable",
			in:       environmentVariable(production, observation.UnverifiableExistenceUnknown),
			settings: []reconciledSetting{existenceUnknownEnvironment, environmentVariable(production, observation.UnverifiableExistenceUnknown)},
			want:     unverifiableValue(observation.UnverifiableExistenceUnknown),
		},
		{
			name: "allowed_actions not comparable because of an unknown value is not applicable",
			in:   notComparable(setting.AllowedActions, observation.UnverifiableUnknownValue),
			want: unverifiableValue(observation.UnverifiableUnknownValue),
		},
		{
			name: "default setup state not comparable because the value was not returned is not applicable",
			in:   notComparable(setting.DefaultSetupState, observation.UnverifiableNotReturned),
			want: unverifiableValue(observation.UnverifiableNotReturned),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := tc.settings
			if settings == nil {
				settings = []reconciledSetting{tc.in}
			}
			got, _ := judge(tc.in, settings, tc.observed, settingdef.All()).Applicability()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}

	// 遷移表にない比較不能を適用可能として黙って通さない
	panics := []struct {
		name     string
		in       reconciledSetting
		settings []reconciledSetting
	}{
		{name: "allowed_actions not comparable for a reason other than disabled actions panics", in: notComparable(setting.AllowedActions, observation.UpperSettingState(setting.AllowedActions))},
		{name: "not comparable setting without a fetch condition panics", in: notComparable(setting.AllowAutoMerge, observation.UpperSettingState(setting.ActionsEnabled))},
		{name: "sha_pinning_required not comparable for a reason other than disabled actions panics", in: notComparable(setting.SHAPinningRequired, observation.UpperSettingState(setting.AllowedActions))},
		{name: "access_level not comparable for a reason other than a public repository panics", in: notComparable(setting.ActionsAccessLevel, observation.UpperSettingState(setting.ActionsEnabled))},
		{name: "setting other than access_level not comparable because the repository is public panics", in: notComparable(setting.AllowAutoMerge, observation.RepositoryVisibility(repository.VisibilityPublic))},
		{name: "approval_policy not comparable for a reason other than a private repository panics", in: notComparable(setting.ForkPullRequestApproval, observation.RepositoryVisibility(repository.VisibilityPublic))},
		{name: "private fork pull request workflows not comparable for a reason other than a public repository panics", in: notComparable(setting.PrivateForkPullRequestWorkflows, observation.RepositoryVisibility(repository.VisibilityPrivate))},
		{
			name:     "mode of an absent environment without its creation in the plan panics",
			in:       environmentPolicy(production, observation.ParentExistence(setting.EnvironmentResource)),
			settings: []reconciledSetting{creation(staging), environmentPolicy(production, observation.ParentExistence(setting.EnvironmentResource))},
		},
		{
			name:     "variable of an absent environment without its creation in the plan panics",
			in:       environmentVariable(production, observation.ParentExistence(setting.EnvironmentResource)),
			settings: []reconciledSetting{creation(staging), environmentVariable(production, observation.ParentExistence(setting.EnvironmentResource))},
		},
		{name: "repository setting not comparable because an environment is absent panics", in: notComparable(setting.AllowAutoMerge, observation.ParentExistence(setting.EnvironmentResource))},
		{
			// 同じ変更計画がその Environment を作成しても、Environment そのものは属する先の存在を理由に比較不能にならない
			name:     "environment itself not comparable because an environment is absent panics even with its creation in the plan",
			in:       reconciledSetting{Unit: setting.EnvironmentUnit(production), Observed: observation.Unavailable[setting.Value](observation.ParentExistence(setting.EnvironmentResource)), Desired: setting.Present(), Result: NotComparable},
			settings: []reconciledSetting{creation(production)},
		},
		{name: "setting other than those available only on public repositories not comparable because the repository is private panics", in: notComparable(setting.AllowAutoMerge, observation.RepositoryVisibility(repository.VisibilityPrivate))},
		{name: "secret scanning not comparable for a reason other than a private repository panics", in: notComparable(setting.SecretScanningEnabled, observation.RepositoryVisibility(repository.VisibilityPublic))},
		{name: "private_vulnerability_reporting not comparable for a reason other than a private repository panics", in: notComparable(setting.PrivateVulnerabilityReportingEnabled, observation.RepositoryVisibility(repository.VisibilityPublic))},
		{name: "default setup state not comparable for a reason other than a private repository panics", in: notComparable(setting.DefaultSetupState, observation.UpperSettingState(setting.DefaultSetupState))},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			settings := tc.settings
			if settings == nil {
				settings = []reconciledSetting{tc.in}
			}
			defer func() {
				if recover() == nil {
					t.Error("judge() did not panic")
				}
			}()
			_ = judge(tc.in, settings, observation.Result{}, settingdef.All())
		})
	}

	// 取得条件を一覧に足して遷移表に足し忘れると、その条件で比較不能になった変更予定で計画が止まる。
	// 取得条件は設定の識別を持ち exhaustive で網羅を検査できないため、一覧のすべての条件に、遷移表で判断される行があることを確かめる。
	t.Run("every listed retrieval condition has a row judged by the transition table", func(t *testing.T) {
		type row struct {
			in       reconciledSetting
			settings []reconciledSetting
		}
		absentEnvironmentVariable := environmentVariable(production, observation.ParentExistence(setting.EnvironmentResource))
		rows := map[observation.UnavailableReason]row{
			observation.UpperSettingState(setting.ActionsEnabled):          {in: shaPinningDisabled, settings: []reconciledSetting{enablesActions, shaPinningDisabled}},
			observation.UpperSettingState(setting.AllowedActions):          {in: notComparable(setting.SelectedActions, observation.UpperSettingState(setting.AllowedActions))},
			observation.UpperSettingState(setting.DefaultSetupState):       {in: notComparable(setting.DefaultSetupLanguages, observation.UpperSettingState(setting.DefaultSetupState))},
			observation.RepositoryVisibility(repository.VisibilityPublic):  {in: accessLevelPublic},
			observation.RepositoryVisibility(repository.VisibilityPrivate): {in: notComparable(setting.SecretScanningEnabled, observation.RepositoryVisibility(repository.VisibilityPrivate))},
			observation.ParentExistence(setting.EnvironmentResource):       {in: absentEnvironmentVariable, settings: []reconciledSetting{creation(production), absentEnvironmentVariable}},
		}
		for _, condition := range observation.RetrievalConditions() {
			r, ok := rows[condition]
			if !ok {
				t.Errorf("no row of the transition table for the retrieval condition %v", condition)
				continue
			}
			settings := r.settings
			if settings == nil {
				settings = []reconciledSetting{r.in}
			}
			if got := judge(r.in, settings, observation.Result{}, settingdef.All()); got.Result() != NotComparable {
				t.Errorf("judge() of %v = %+v, want a judgment of not comparable", condition, got)
			}
		}
	})

	// 観測は属する先の存在を Environment にだけ作るため、ほかの種類の属する先は、Environment の中の設定でも遷移表にない組として扱う
	t.Run("absence of a parent other than an environment is outside the transition table even with the creation of the environment in the plan", func(t *testing.T) {
		in := environmentVariable(production, observation.ParentExistence(setting.EnvironmentResource))
		if got, ok := absentParentApplicability(in, []reconciledSetting{creation(production), in}, observation.Result{}, settingdef.All(), setting.RulesetResource); ok {
			t.Errorf("absentParentApplicability() = %+v, true, want false", got)
		}
	})
}

// TestJudgeApplicability_EnvironmentDeletion は、Environment の削除の変更予定を、削除で失われる値の全体を承認の前に示せないときだけ、
// 示せない理由 (解釈しない部分、知らない値、返らなかった値) で適用不能とすることを確かめる。
// 示せるかと理由は、reconcile が計画に入れた削除で失われるもの、示せない理由、解釈しなかったものから決める。
// 計画時の観測は、計画と食い違う Environment (知らない種類の保護ルールを持つ) にし、観測を引き直す実装を失敗させる。
//
//trace:checks FR-006 INV-001
func TestJudgeApplicability_EnvironmentDeletion(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	unit := setting.EnvironmentUnit(production)
	uninterpreted := observation.UninterpretedPart{Kind: observation.UninterpretedProtectionRuleType, Name: "custom"}
	// deletion は、削除で失われるもの loss を持つ削除の変更予定
	deletion := func(loss *EnvironmentDeletionLoss) reconciledSetting {
		return reconciledSetting{Unit: unit, Observed: observation.Observed(setting.Present()), Desired: setting.Absent(), Result: Mismatch, EnvironmentDeletionLoss: loss}
	}
	// unshowableDeletion は、失われる値を示せない理由 reason と解釈しなかったもの parts を持つ削除の変更予定
	unshowableDeletion := func(reason observation.UnavailableReason, parts ...observation.UninterpretedPart) reconciledSetting {
		s := deletion(nil)
		s.DeletedValueUnavailableReason, s.UninterpretedParts = reason, parts
		return s
	}
	withUnknownRule := observation.Environment{ID: 7, Name: "production", DeploymentBranchPolicyMode: observation.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()}
	withUnknownRule.UninterpretedProtectionRules = []observation.UninterpretedPart{uninterpreted}
	observed := observationtest.ResultOf(observationtest.Environments(withUnknownRule))
	cases := []struct {
		name string
		in   reconciledSetting
		want Applicability
	}{
		{name: "deletion that can show what it loses is applicable", in: deletion(&EnvironmentDeletionLoss{}), want: Applicable()},
		{
			name: "deletion without the loss with uninterpreted parts is not applicable because of the uninterpreted parts",
			in:   unshowableDeletion(observation.UnverifiableUninterpretedParts, uninterpreted),
			want: NotApplicableUnshowableDeletedValue(observation.UnverifiableUninterpretedParts, []observation.UninterpretedPart{uninterpreted}),
		},
		{
			name: "deletion without the loss because of an unknown value is not applicable because of the unknown value",
			in:   unshowableDeletion(observation.UnverifiableUnknownValue), want: NotApplicableUnshowableDeletedValue(observation.UnverifiableUnknownValue, nil),
		},
		{
			name: "deletion without the loss because a value was not returned is not applicable because the value was not returned",
			in:   unshowableDeletion(observation.UnverifiableNotReturned), want: NotApplicableUnshowableDeletedValue(observation.UnverifiableNotReturned, nil),
		},
		{
			name: "creation without the loss is applicable",
			in:   reconciledSetting{Unit: unit, Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Result: Mismatch},
			want: Applicable(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, _ := judge(tc.in, []reconciledSetting{tc.in}, observed, settingdef.All()).Applicability(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}

	// 失われる値の観測が作らない理由を、別の理由の文言で示さない
	t.Run("deletion without the loss for a reason the observation does not make panics", func(t *testing.T) {
		in := unshowableDeletion(observation.ParentExistence(setting.EnvironmentResource))
		defer func() {
			if recover() == nil {
				t.Error("judge() did not panic")
			}
		}()
		judge(in, []reconciledSetting{in}, observed, settingdef.All())
	})
}

// TestJudgeApplicability_PreventSelfReview は、自己承認の禁止の変更予定を、更新時点に担当者がいない状態になる見込みで、
// prevent_self_review を送らずには期待値にならないときに適用不能とすることを確かめる。
//
//trace:checks FR-006 INV-001
func TestJudgeApplicability_PreventSelfReview(t *testing.T) {
	production := mustEnvironmentName(t, "production")
	preventUnit := setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, production)
	reviewersUnit := setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, production)
	user1 := setting.Reviewer{Type: setting.ReviewerUser, ID: 1}
	observedWith := func(protection observation.EnvironmentProtection) observation.Result {
		return observationtest.ResultOf(observationtest.Environments(observation.Environment{ID: 7, Name: "production", Protection: protection}))
	}
	noRule := observedWith(unprotected())
	withReviewer := observedWith(protectedByRule(setting.RequiredReviewers{Reviewers: []setting.Reviewer{user1}}, true))
	reviewerWithoutPrevention := observedWith(protectedByRule(setting.RequiredReviewers{Reviewers: []setting.Reviewer{user1}}, false))
	ruleWithoutReviewers := observedWith(protectedByRule(setting.RequiredReviewers{Reviewers: []setting.Reviewer{}}, true))
	unknownReviewers := observedWith(observation.EnvironmentProtection{
		WaitTimer: observation.Observed(0), ReviewerSet: observation.Unavailable[setting.ReviewerSet](observation.UnverifiableUnknownValue), PreventSelfReview: observation.Observed(false),
	})
	reviewersNotReturned := observedWith(observation.EnvironmentProtection{
		WaitTimer: observation.Observed(0), ReviewerSet: observation.Unavailable[setting.ReviewerSet](observation.UnverifiableNotReturned), PreventSelfReview: observation.Observed(false),
	})
	absent := observationtest.ResultOf(observationtest.Environments())
	prevent := func(observed observation.Result, desired bool) reconciledSetting {
		return newReconciledSetting(preventUnit, observed.Setting(preventUnit), setting.BoolValue(desired))
	}
	reviewers := func(observed observation.Result, desired ...setting.Reviewer) reconciledSetting {
		return newReconciledSetting(reviewersUnit, observed.Setting(reviewersUnit), setting.ReviewerSetValue(setting.ReviewerSetOf(desired)))
	}
	creation := reconciledSetting{Unit: setting.EnvironmentUnit(production), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Result: Mismatch}
	notApplicable := NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(setting.EnvironmentPreventSelfReview, setting.EnvironmentReviewerSet, settingdef.RequiresReviewers()))
	cases := []struct {
		name     string
		observed observation.Result
		in       reconciledSetting
		// others は、in と同じリポジトリの計画に並ぶ、in のほかの照合した管理設定。
		others []reconciledSetting
		want   Applicability
	}{
		{name: "true without a protection rule and without declared reviewers is not applicable", observed: noRule, in: prevent(noRule, true), want: notApplicable},
		{name: "false of a rule without reviewers and without declared reviewers is not applicable", observed: ruleWithoutReviewers, in: prevent(ruleWithoutReviewers, false), want: notApplicable},
		{name: "true without a protection rule is applicable with a declared reviewer", observed: noRule, in: prevent(noRule, true), others: []reconciledSetting{reviewers(noRule, user1)}, want: Applicable()},
		{name: "false with an observed reviewer and without declared reviewers is applicable", observed: withReviewer, in: prevent(withReviewer, false), want: Applicable()},
		{
			name: "false with declared no reviewers is applicable because removing every reviewer makes it false", observed: withReviewer, in: prevent(withReviewer, false),
			others: []reconciledSetting{reviewers(withReviewer)}, want: Applicable(),
		},
		{
			// 担当者の集合が知らない値で観測不能になるのは、知らない種類の担当者が一人以上いるときに限る
			name: "true with reviewers of an unknown type and without declared reviewers is applicable", observed: unknownReviewers, in: prevent(unknownReviewers, true),
			want: Applicable(),
		},
		{
			// 担当者がいなければ GitHub が拒んで何も変えないため、確かめていない担当者の有無で止めない
			name: "true with reviewers not returned and without declared reviewers is applicable", observed: reviewersNotReturned, in: prevent(reviewersNotReturned, true),
			want: Applicable(),
		},
		{name: "true of an environment to create without declared reviewers is not applicable", observed: absent, in: prevent(absent, true), others: []reconciledSetting{creation}, want: notApplicable},
		{name: "false of an environment to create is applicable because a created environment has false", observed: absent, in: prevent(absent, false), others: []reconciledSetting{creation}, want: Applicable()},
		{
			name: "true of an environment to create is applicable with a declared reviewer", observed: absent, in: prevent(absent, true),
			others: []reconciledSetting{creation, reviewers(absent, user1)}, want: Applicable(),
		},
		{
			// 担当者をすべて外す変更が自己承認の禁止を偽にするため、真にする更新をどちらの順に送っても期待値にならない
			name: "true with declared no reviewers is not applicable even with an observed reviewer", observed: reviewerWithoutPrevention, in: prevent(reviewerWithoutPrevention, true),
			others: []reconciledSetting{reviewers(reviewerWithoutPrevention)}, want: notApplicable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := append([]reconciledSetting{tc.in}, tc.others...)
			if got, _ := judge(tc.in, settings, tc.observed, settingdef.All()).Applicability(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestJudgeApplicability_Rulesets は、Ruleset の不一致を適用可能とし、比較不能を理由ごとの適用不能にすることを確かめる。
//
//trace:checks FR-006 INV-001
func TestJudgeApplicability_Rulesets(t *testing.T) {
	unit := rulesetUnit(t, "protect")
	desired := setting.RulesetValue(protectRuleset())
	mismatch := func(observed setting.Value) reconciledSetting {
		return newReconciledSetting(unit, observation.Observed(observed), desired)
	}
	notComparable := func(reason observation.UnavailableReason) reconciledSetting {
		return newReconciledSetting(unit, observation.Unavailable[setting.Value](reason), desired)
	}
	statusChecksPlan := func(observed, declared setting.Ruleset) reconciledSetting {
		return newReconciledSetting(unit, observation.Observed(setting.RulesetValue(observed)), setting.RulesetValue(declared))
	}
	absentDeclared := func(observed observation.SettingObservation[setting.Value]) reconciledSetting {
		return newReconciledSetting(unit, observed, setting.Absent())
	}
	// withParts は、照合が値の解釈しなかったもの parts を入れた s を返す
	parts := []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}}
	withParts := func(s reconciledSetting) reconciledSetting {
		s.UninterpretedParts = parts
		return s
	}
	cases := []struct {
		name string
		in   reconciledSetting
		want Applicability
	}{
		{name: "creation of an absent ruleset is applicable", in: mismatch(setting.Absent()), want: Applicable()},
		{name: "ruleset not comparable because the repository is private is not applicable", in: notComparable(observation.RepositoryVisibility(repository.VisibilityPrivate)), want: unchangeableConditionOf(setting.RulesetResource)},
		{name: "ruleset whose existence cannot be determined is not applicable", in: notComparable(observation.UnverifiableExistenceUnknown), want: unverifiableValue(observation.UnverifiableExistenceUnknown)},
		{name: "ruleset with uninterpreted parts is not applicable", in: withParts(notComparable(observation.UnverifiableUninterpretedParts)), want: NotApplicableUnverifiableValue(observation.UnverifiableUninterpretedParts, parts)},
		{
			name: "value change of an observed ruleset is applicable",
			in:   statusChecksPlan(statusChecksRuleset(false, true), statusChecksRuleset(false, false)),
			want: Applicable(),
		},
		{name: "deletion of an observed ruleset is applicable", in: absentDeclared(observation.Observed(setting.RulesetValue(statusChecksRuleset(false, true)))), want: Applicable()},
		{
			name: "declared absence not comparable because of uninterpreted parts is not applicable", in: withParts(absentDeclared(observation.Unavailable[setting.Value](observation.UnverifiableUninterpretedParts))),
			want: NotApplicableUnverifiableValue(observation.UnverifiableUninterpretedParts, parts),
		},
		{name: "declared absence not comparable because the name cannot be determined is not applicable", in: absentDeclared(observation.Unavailable[setting.Value](observation.UnverifiableExistenceUnknown)), want: unverifiableValue(observation.UnverifiableExistenceUnknown)},
		{name: "declared absence not comparable because the repository is private is not applicable", in: absentDeclared(observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate))), want: unchangeableConditionOf(setting.RulesetResource)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, _ := judge(tc.in, []reconciledSetting{tc.in}, observation.Result{}, settingdef.All()).Applicability(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}

	// 遷移表にない比較不能を適用可能として黙って通さない
	panics := []struct {
		name string
		in   reconciledSetting
	}{
		{name: "ruleset not comparable because actions is disabled panics", in: notComparable(observation.UpperSettingState(setting.ActionsEnabled))},
		{name: "repository setting not comparable because of uninterpreted parts without any part panics", in: newReconciledSetting(setting.RepositorySettingUnit(setting.AllowAutoMerge), observation.Unavailable[setting.Value](observation.UnverifiableUninterpretedParts), setting.BoolValue(true))},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("judge() did not panic")
				}
			}()
			_ = judge(tc.in, []reconciledSetting{tc.in}, observation.Result{}, settingdef.All())
		})
	}
}

//trace:checks FR-006 INV-001
func TestJudgeApplicability_DependabotSecurityUpdates(t *testing.T) {
	alertsDisabled := NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(setting.DependabotSecurityUpdates, setting.DependabotAlerts, settingdef.RequiresValue(setting.BoolValue(true))))
	updatesPlan := func(observed setting.DependabotSecurityUpdatesState, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), observation.Observed(setting.DependabotSecurityUpdatesValue(observed)), setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesStateOf(desired)))
	}
	alertsPlan := func(observed, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.DependabotAlerts), observation.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	observationOf := func(alerts bool, updates setting.DependabotSecurityUpdatesState) observation.Result {
		return observationtest.ResultOf(
			observationtest.Setting(setting.DependabotAlerts, setting.BoolValue(alerts)),
			observationtest.Setting(setting.DependabotSecurityUpdates, setting.DependabotSecurityUpdatesValue(updates)),
		)
	}
	unknownUpdates := observationtest.ResultOf(
		observationtest.Setting(setting.DependabotAlerts, setting.BoolValue(true)),
		observationtest.Unavailable(setting.DependabotSecurityUpdates, observation.UnverifiableUnknownValue),
	)
	cases := []struct {
		name     string
		in       reconciledSetting
		alerts   []reconciledSetting
		observed observation.Result
		want     Applicability
	}{
		{
			name:     "an unknown value with alerts enabled is not applicable because of the unknown value",
			in:       newReconciledSetting(setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue), setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled)),
			observed: unknownUpdates,
			want:     unverifiableValue(observation.UnverifiableUnknownValue),
		},
		{
			name:     "enabling with alerts enabled and undeclared is applicable",
			in:       updatesPlan(setting.DependabotSecurityUpdatesDisabled, true),
			observed: observationOf(true, setting.DependabotSecurityUpdatesDisabled),
			want:     Applicable(),
		},
		{
			name:     "disabling with alerts enabled and to be disabled is applicable",
			in:       updatesPlan(setting.DependabotSecurityUpdatesEnabled, false),
			alerts:   []reconciledSetting{alertsPlan(true, false)},
			observed: observationOf(true, setting.DependabotSecurityUpdatesEnabled),
			want:     Applicable(),
		},
		{
			name:     "enabling with alerts disabled and declared true is applicable",
			in:       updatesPlan(setting.DependabotSecurityUpdatesDisabled, true),
			alerts:   []reconciledSetting{alertsPlan(false, true)},
			observed: observationOf(false, setting.DependabotSecurityUpdatesDisabled),
			want:     Applicable(),
		},
		{
			name:     "enabling with alerts disabled and undeclared is not applicable because alerts are disabled",
			in:       updatesPlan(setting.DependabotSecurityUpdatesDisabled, true),
			observed: observationOf(false, setting.DependabotSecurityUpdatesDisabled),
			want:     alertsDisabled,
		},
		{
			name:     "disabling with alerts disabled and undeclared is not applicable because GitHub rejects it too",
			in:       updatesPlan(setting.DependabotSecurityUpdatesEnabled, false),
			observed: observationOf(false, setting.DependabotSecurityUpdatesEnabled),
			want:     alertsDisabled,
		},
		{
			name:     "disabling with alerts disabled and declared false is not applicable",
			in:       updatesPlan(setting.DependabotSecurityUpdatesEnabled, false),
			alerts:   []reconciledSetting{alertsPlan(false, false)},
			observed: observationOf(false, setting.DependabotSecurityUpdatesEnabled),
			want:     alertsDisabled,
		},
		{
			name:     "alerts mismatch is applicable",
			in:       alertsPlan(true, false),
			observed: observationOf(true, setting.DependabotSecurityUpdatesEnabled),
			want:     Applicable(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := slices.Concat(tc.alerts, []reconciledSetting{tc.in})
			got, _ := judge(tc.in, settings, tc.observed, settingdef.All()).Applicability()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-006 INV-001
func TestJudgeApplicability_RepositoryPushProtection(t *testing.T) {
	enabled := setting.BoolValue(true)
	secretScanning := settingdef.UnchangedWithout(setting.RepositoryPushProtection, setting.SecretScanningEnabled, enabled).OnlyWhenDesired(enabled)
	boolPlan := func(key setting.Key, observed, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(key), observation.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	observationOf := func(enabled, pushProtection bool) observation.Result {
		return observationtest.ResultOf(
			observationtest.Setting(setting.SecretScanningEnabled, setting.BoolValue(enabled)),
			observationtest.Setting(setting.RepositoryPushProtection, setting.BoolValue(pushProtection)),
		)
	}
	secretScanningUnknown := func(pushProtection bool) observation.Result {
		return observationtest.ResultOf(
			observationtest.Unavailable(setting.SecretScanningEnabled, observation.UnverifiableUnknownValue),
			observationtest.Setting(setting.RepositoryPushProtection, setting.BoolValue(pushProtection)),
		)
	}
	secretScanningNotReturned := func(pushProtection bool) observation.Result {
		return observationtest.ResultOf(
			observationtest.Unavailable(setting.SecretScanningEnabled, observation.UnverifiableNotReturned),
			observationtest.Setting(setting.RepositoryPushProtection, setting.BoolValue(pushProtection)),
		)
	}
	unknownSecretScanningPlan := func(desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.SecretScanningEnabled), observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue), setting.BoolValue(desired))
	}
	cases := []struct {
		name           string
		in             reconciledSetting
		secretScanning []reconciledSetting
		observed       observation.Result
		want           Applicability
	}{
		{
			name:     "enabling with secret scanning enabled and undeclared is applicable",
			in:       boolPlan(setting.RepositoryPushProtection, false, true),
			observed: observationOf(true, false),
			want:     Applicable(),
		},
		{
			name:           "enabling with secret scanning disabled and declared true is applicable",
			in:             boolPlan(setting.RepositoryPushProtection, false, true),
			secretScanning: []reconciledSetting{boolPlan(setting.SecretScanningEnabled, false, true)},
			observed:       observationOf(false, false),
			want:           Applicable(),
		},
		{
			name:     "enabling with secret scanning disabled and undeclared is not applicable because GitHub does not apply it",
			in:       boolPlan(setting.RepositoryPushProtection, false, true),
			observed: observationOf(false, false),
			want:     NotApplicableUnsatisfiedPrerequisite(secretScanning),
		},
		{
			name:     "disabling with secret scanning disabled and undeclared is applicable because only enabling is not applied",
			in:       boolPlan(setting.RepositoryPushProtection, true, false),
			observed: observationOf(false, true),
			want:     Applicable(),
		},
		{
			name:     "secret scanning mismatch is applicable",
			in:       boolPlan(setting.SecretScanningEnabled, true, false),
			observed: observationOf(true, true),
			want:     Applicable(),
		},
		{
			name:     "enabling with secret scanning of an unknown value and undeclared is not applicable because reco cannot confirm it is enabled",
			in:       boolPlan(setting.RepositoryPushProtection, false, true),
			observed: secretScanningUnknown(false),
			want:     NotApplicableUnverifiablePrerequisite(secretScanning, observation.UnverifiableUnknownValue),
		},
		{
			name:           "enabling with secret scanning of an unknown value and declared true is applicable",
			in:             boolPlan(setting.RepositoryPushProtection, false, true),
			secretScanning: []reconciledSetting{unknownSecretScanningPlan(true)},
			observed:       secretScanningUnknown(false),
			want:           Applicable(),
		},
		{
			name:     "disabling with secret scanning of an unknown value is applicable because only enabling is not applied",
			in:       boolPlan(setting.RepositoryPushProtection, true, false),
			observed: secretScanningUnknown(true),
			want:     Applicable(),
		},
		{
			// secret_scanning_disabled と示すと、有効にする宣言を誤って勧める
			name:     "enabling with secret scanning not returned and undeclared is not applicable because reco cannot confirm it is enabled",
			in:       boolPlan(setting.RepositoryPushProtection, false, true),
			observed: secretScanningNotReturned(false),
			want:     NotApplicableUnverifiablePrerequisite(secretScanning, observation.UnverifiableNotReturned),
		},
		{
			name: "disabling secret scanning with push protection of an unknown value is applicable",
			in:   boolPlan(setting.SecretScanningEnabled, true, false),
			observed: observationtest.ResultOf(
				observationtest.Setting(setting.SecretScanningEnabled, setting.BoolValue(true)),
				observationtest.Unavailable(setting.RepositoryPushProtection, observation.UnverifiableUnknownValue),
			),
			want: Applicable(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := slices.Concat(tc.secretScanning, []reconciledSetting{tc.in})
			got, _ := judge(tc.in, settings, tc.observed, settingdef.All()).Applicability()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}

	// push protection を観測できたリポジトリの取得が作らない理由を、別の理由の文言で示さない
	t.Run("enabling with secret scanning unavailable for a reason the observation does not make panics", func(t *testing.T) {
		in := boolPlan(setting.RepositoryPushProtection, false, true)
		observed := observationtest.ResultOf(
			observationtest.Unavailable(setting.SecretScanningEnabled, observation.RepositoryVisibility(repository.VisibilityPrivate)),
			observationtest.Setting(setting.RepositoryPushProtection, setting.BoolValue(false)),
		)
		defer func() {
			if recover() == nil {
				t.Error("judge() did not panic")
			}
		}()
		judge(in, []reconciledSetting{in}, observed, settingdef.All())
	})
}

// TestJudgeApplicability_EnablingActionsWithDefaultSetupState は、公開リポジトリで Actions を有効にする変更予定を、
// 同じリポジトリが Default setup の未構成を宣言するときだけ適用不能にすることを確かめる (Actions の設計の適用可能性と副作用)。
//
//trace:checks FR-006 INV-001
func TestJudgeApplicability_EnablingActionsWithDefaultSetupState(t *testing.T) {
	actionsDisabled := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))
	reenabling := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch}
	enablingPolicy := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: actionsDisabled, Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected), Result: NotComparable,
	}
	selectedActions := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: actionsDisabled, Desired: setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true}), Result: NotComparable,
	}
	policyMismatch := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)),
		Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly), Result: Mismatch,
	}
	notConfiguredValue := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)
	declaredState := func(desired setting.CodeScanningDefaultSetupState) reconciledSetting {
		result := Mismatch
		if desired == setting.CodeScanningDefaultSetupNotConfigured {
			result = Match
		}
		return reconciledSetting{
			Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Observed(notConfiguredValue), Desired: setting.CodeScanningDefaultSetupStateValue(desired), Result: result,
		}
	}
	privateState := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)), Desired: notConfiguredValue, Result: NotComparable,
	}
	notReturnedState := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Unavailable[setting.Value](observation.UnverifiableNotReturned), Desired: notConfiguredValue, Result: NotComparable,
	}
	public := observationtest.ResultOf(observationtest.DefaultSetupNotConfigured())
	private := observationtest.ResultOf(observationtest.DefaultSetupUnavailable(observation.RepositoryVisibility(repository.VisibilityPrivate)))
	stateNotReturned := observationtest.ResultOf(observationtest.DefaultSetupUnavailable(observation.UnverifiableNotReturned))
	cases := []struct {
		name string
		in   reconciledSetting
		// others は、in と同じリポジトリの計画に並ぶ、in 以外の照合した管理設定。
		others   []reconciledSetting
		observed observation.Result
		want     Applicability
	}{
		{
			name: "reenabling actions with state not-configured on a public repository is not applicable", in: reenabling,
			others: []reconciledSetting{declaredState(setting.CodeScanningDefaultSetupNotConfigured)}, observed: public,
			want: resumedDefaultSetup(),
		},
		{
			name: "policy enabling actions with state not-configured on a public repository is not applicable", in: enablingPolicy,
			others: []reconciledSetting{selectedActions, declaredState(setting.CodeScanningDefaultSetupNotConfigured)}, observed: public,
			want: resumedDefaultSetup(),
		},
		{
			name: "selected_actions under the enabling policy stays applicable because the policy enables actions", in: selectedActions,
			others: []reconciledSetting{enablingPolicy, declaredState(setting.CodeScanningDefaultSetupNotConfigured)}, observed: public,
			want: Applicable(),
		},
		{
			name: "reenabling actions with state configured is applicable", in: reenabling,
			others: []reconciledSetting{declaredState(setting.CodeScanningDefaultSetupConfigured)}, observed: public,
			want: Applicable(),
		},
		{name: "reenabling actions without the state declared is applicable", in: reenabling, observed: public, want: Applicable()},
		{
			name: "reenabling actions with state not-configured on a private repository is applicable", in: reenabling,
			others: []reconciledSetting{privateState}, observed: private,
			want: Applicable(),
		},
		{
			// 状態が返らなくても公開リポジトリの Default setup は観測していて、残していた構成が戻り得る
			name: "reenabling actions with state not-configured whose current state was not returned is not applicable", in: reenabling,
			others: []reconciledSetting{notReturnedState}, observed: stateNotReturned,
			want: resumedDefaultSetup(),
		},
		{
			name: "policy change on enabled actions with state not-configured is applicable", in: policyMismatch,
			others: []reconciledSetting{declaredState(setting.CodeScanningDefaultSetupNotConfigured)}, observed: public,
			want: Applicable(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := judge(tc.in, append([]reconciledSetting{tc.in}, tc.others...), tc.observed, settingdef.All()).Applicability()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-006 INV-001
func TestJudgeApplicability_MergeMethods(t *testing.T) {
	mergeMethodsConstraint := settingdef.CombinationConstraint{Members: []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit, setting.AllowRebaseMerge}}
	disableSquash := newReconciledSetting(setting.RepositorySettingUnit(setting.AllowSquashMerge), observation.Observed(setting.BoolValue(true)), setting.BoolValue(false))
	cases := []struct {
		name     string
		observed observation.Result
		want     Applicability
	}{
		{
			name:     "disabling with another merge method left enabled is applicable",
			observed: observedMergeMethods(true, false, true),
			want:     Applicable(),
		},
		{
			name:     "disabling the last enabled merge method is not applicable",
			observed: observedMergeMethods(true, false, false),
			want:     NotApplicableCombination(mergeMethodsConstraint, []setting.Key{setting.AllowMergeCommit, setting.AllowRebaseMerge}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := judge(disableSquash, []reconciledSetting{disableSquash}, tc.observed, settingdef.All()).Applicability()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestJudgeApplicability_MergeMessages は、不一致のマージメッセージの変更予定を、更新する時点で対応するマージ方式が有効と見込めるときに限り適用可能とし、
// 知らない値で比較不能なマージメッセージを適用不能にすることを確かめる (General の設計の適用可能性と副作用)。
//
//trace:checks FR-006 INV-001
func TestJudgeApplicability_MergeMessages(t *testing.T) {
	enabled := settingdef.RequiresValue(setting.BoolValue(true))
	squashDisabled := NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(setting.SquashMergeCommit, setting.AllowSquashMerge, enabled))
	mergeCommitDisabled := NotApplicableUnsatisfiedPrerequisite(settingdef.RejectedWithout(setting.MergeCommit, setting.AllowMergeCommit, enabled))
	current := setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}
	declared := setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}
	squashPlan := func(observed, desired setting.SquashMergeCommitDefault) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.SquashMergeCommit), observation.Observed(setting.SquashMergeCommitDefaultValue(observed)), setting.SquashMergeCommitDefaultValue(desired))
	}
	mergeCommitPlan := newReconciledSetting(setting.RepositorySettingUnit(setting.MergeCommit),
		observation.Observed(setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle})),
		setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}))
	methodPlan := func(key setting.Key, observed, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(key), observation.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	cases := []struct {
		name     string
		in       reconciledSetting
		methods  []reconciledSetting
		observed observation.Result
		want     Applicability
	}{
		{
			name:     "mismatch with squash merge enabled and undeclared is applicable",
			in:       squashPlan(current, declared),
			observed: observedMergeMethods(true, false, false),
			want:     Applicable(),
		},
		{
			name:     "mismatch with squash merge enabled and to be disabled is applicable",
			in:       squashPlan(current, declared),
			methods:  []reconciledSetting{methodPlan(setting.AllowSquashMerge, true, false)},
			observed: observedMergeMethods(true, true, false),
			want:     Applicable(),
		},
		{
			name:     "mismatch with squash merge disabled and to be enabled is applicable",
			in:       squashPlan(current, declared),
			methods:  []reconciledSetting{methodPlan(setting.AllowSquashMerge, false, true)},
			observed: observedMergeMethods(false, true, false),
			want:     Applicable(),
		},
		{
			name:     "mismatch with squash merge disabled and undeclared is not applicable because the merge method is disabled",
			in:       squashPlan(current, declared),
			observed: observedMergeMethods(false, true, false),
			want:     squashDisabled,
		},
		{
			name:     "mismatch with squash merge disabled and declared false is not applicable",
			in:       squashPlan(current, declared),
			methods:  []reconciledSetting{methodPlan(setting.AllowSquashMerge, false, false)},
			observed: observedMergeMethods(false, true, false),
			want:     squashDisabled,
		},
		{
			name:     "merge commit mismatch with merge commit disabled and squash merge enabled is not applicable",
			in:       mergeCommitPlan,
			observed: observedMergeMethods(true, false, false),
			want:     mergeCommitDisabled,
		},
		{
			name:     "not comparable because of an unknown value is not applicable",
			in:       newReconciledSetting(setting.RepositorySettingUnit(setting.MergeCommit), observation.Unavailable[setting.Value](observation.UnverifiableUnknownValue), mergeCommitPlan.Desired),
			observed: observedMergeMethods(false, true, false),
			want:     unverifiableValue(observation.UnverifiableUnknownValue),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := slices.Concat(tc.methods, []reconciledSetting{tc.in})
			got, _ := judge(tc.in, settings, tc.observed, settingdef.All()).Applicability()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}

	t.Run("merge message not comparable for a reason other than an unknown value panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("judge() did not panic")
			}
		}()
		in := newReconciledSetting(setting.RepositorySettingUnit(setting.MergeCommit), observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)),
			setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}))
		judge(in, []reconciledSetting{in}, observation.Result{}, settingdef.All())
	})
}

// TestJudgeApplicability_RepositoryFeaturesAndWebCommitSignoff は、リポジトリの機能と Web コミットのサインオフ必須の不一致を適用可能とし、
// 値が返らなかった Web コミットのサインオフ必須を適用不能にすることを確かめる (General の設計の適用可能性と副作用)。
//
//trace:checks FR-006 INV-001
func TestJudgeApplicability_RepositoryFeaturesAndWebCommitSignoff(t *testing.T) {
	cases := []struct {
		name string
		in   reconciledSetting
		want Applicability
	}{
		{
			// GitHub Free の非公開リポジトリでは反映されないが、計画の時点では料金プランを観測できない
			name: "has_wiki mismatch is applicable",
			in:   newReconciledSetting(setting.RepositorySettingUnit(setting.HasWiki), observation.Observed(setting.BoolValue(false)), setting.BoolValue(true)),
			want: Applicable(),
		},
		{
			name: "web_commit_signoff_required mismatch is applicable",
			in:   newReconciledSetting(setting.RepositorySettingUnit(setting.WebCommitSignoffRequired), observation.Observed(setting.BoolValue(false)), setting.BoolValue(true)),
			want: Applicable(),
		},
		{
			name: "web_commit_signoff_required not comparable because the value was not returned is not applicable",
			in:   newReconciledSetting(setting.RepositorySettingUnit(setting.WebCommitSignoffRequired), observation.Unavailable[setting.Value](observation.UnverifiableNotReturned), setting.BoolValue(false)),
			want: unverifiableValue(observation.UnverifiableNotReturned),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := judge(tc.in, []reconciledSetting{tc.in}, observation.Result{}, settingdef.All()).Applicability()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}

	panics := []struct {
		name string
		in   reconciledSetting
	}{
		{
			name: "web_commit_signoff_required not comparable for another reason panics",
			in:   newReconciledSetting(setting.RepositorySettingUnit(setting.WebCommitSignoffRequired), observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPublic)), setting.BoolValue(true)),
		},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("judge() did not panic")
				}
			}()
			judge(tc.in, []reconciledSetting{tc.in}, observation.Result{}, settingdef.All())
		})
	}
}

// TestJudgeApplicability_DefaultBranch は、宣言したブランチが計画時に存在しないと観測したデフォルトブランチの変更予定を適用不能にすることを確かめる。
//
//trace:checks FR-006
func TestJudgeApplicability_DefaultBranch(t *testing.T) {
	reconciled := newReconciledSetting(setting.RepositorySettingUnit(setting.DefaultBranch), observation.Observed(setting.DefaultBranchValue("main")), setting.DefaultBranchValue("develop"))
	cases := []struct {
		name   string
		exists bool
		want   Applicability
	}{
		{name: "default branch mismatch with the declared branch existing is applicable", exists: true, want: Applicable()},
		{name: "default branch mismatch with the declared branch absent is not applicable", exists: false, want: NotApplicableAbsentReference(settingdef.ReferenceBranch, []string{"develop"})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := observationtest.ResultOf(observationtest.NamedBranch("develop", tc.exists))
			if got, _ := judge(reconciled, []reconciledSetting{reconciled}, observed, settingdef.All()).Applicability(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestJudgeApplicability_RetentionDays は、保持日数の期待値を計画時に観測した上限と比べ、上限を超える変更予定を、上限を伴って適用不能にすることを確かめる。
//
//trace:checks FR-006
func TestJudgeApplicability_RetentionDays(t *testing.T) {
	cases := []struct {
		name     string
		observed int
		desired  int
		maximum  int
		want     Applicability
	}{
		{name: "desired days equal to the maximum is applicable", observed: 30, desired: 90, maximum: 90, want: Applicable()},
		{name: "desired days over the maximum is not applicable with the maximum", observed: 90, desired: 91, maximum: 90, want: NotApplicableAboveMaximum(90)},
		{name: "observed days over the maximum does not prevent a change within it", observed: 120, desired: 90, maximum: 90, want: Applicable()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reconciled := newReconciledSetting(setting.RepositorySettingUnit(setting.RetentionDays), observation.Observed(setting.RetentionDaysValue(tc.observed)), setting.RetentionDaysValue(tc.desired))
			observed := observationtest.ResultOf(
				observationtest.Setting(setting.RetentionDays, setting.RetentionDaysValue(tc.observed)),
				observationtest.MaximumAllowed(setting.RetentionDays, tc.maximum),
			)
			if got, _ := judge(reconciled, []reconciledSetting{reconciled}, observed, settingdef.All()).Applicability(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}

	// 上限があとから下がったときに生じる状況で、reco が送る更新がない
	t.Run("matching days over the maximum is not judged", func(t *testing.T) {
		reconciled := newReconciledSetting(setting.RepositorySettingUnit(setting.RetentionDays), observation.Observed(setting.RetentionDaysValue(120)), setting.RetentionDaysValue(120))
		observed := observationtest.ResultOf(
			observationtest.Setting(setting.RetentionDays, setting.RetentionDaysValue(120)),
			observationtest.MaximumAllowed(setting.RetentionDays, 90),
		)
		if got, ok := judge(reconciled, []reconciledSetting{reconciled}, observed, settingdef.All()).Applicability(); ok {
			t.Errorf("judge().Applicability() = %+v, want no judgment", got)
		}
	})
}

// TestJudgeApplicability_RequiredDeployments は、Ruleset の作成と値の変更を、required_deployments が更新の時点に存在しない Environment を指すときに、
// その名前を挙げて適用不能とすることを確かめる。存在は綴りの完全一致で判定し、同じ変更計画の作成を足し、削除を除く。
//
//trace:checks FR-006 INV-001
func TestJudgeApplicability_RequiredDeployments(t *testing.T) {
	unit := rulesetUnit(t, "protect")
	requiring := func(environments ...string) setting.Value {
		r := protectRuleset()
		r.Rules = append(r.Rules, setting.RequiredDeploymentsRule(setting.RequiredDeploymentsParameters{RequiredDeploymentEnvironments: environments}))
		return setting.RulesetValue(r)
	}
	creation := func(desired setting.Value) reconciledSetting {
		return newReconciledSetting(unit, observation.Observed(setting.Absent()), desired)
	}
	valueChange := func(desired setting.Value) reconciledSetting {
		return newReconciledSetting(unit, observation.Observed(setting.RulesetValue(protectRuleset())), desired)
	}
	environmentPlan := func(name string, observed, desired setting.Value) reconciledSetting {
		return newReconciledSetting(setting.EnvironmentUnit(mustEnvironmentName(t, name)), observation.Observed(observed), desired)
	}
	observed := observationtest.ResultOf(observationtest.Environments(
		observation.Environment{ID: 1, Name: "staging", Protection: unprotected()}, observation.Environment{ID: 2, Name: "Legacy", Protection: unprotected()},
	))
	cases := []struct {
		name string
		in   reconciledSetting
		// others は、in と同じリポジトリの計画に並ぶ、in のほかの照合した管理設定。
		others []reconciledSetting
		want   Applicability
	}{
		{name: "creation requiring an observed environment is applicable", in: creation(requiring("staging")), want: Applicable()},
		{name: "creation requiring no environment is applicable", in: creation(requiring()), want: Applicable()},
		{name: "creation requiring a name differing in letter case from an observed environment is not applicable", in: creation(requiring("Staging")), want: NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"Staging"})},
		{
			name: "value change lists every absent environment in the declared order", in: valueChange(requiring("qa", "staging", "development")),
			want: NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"qa", "development"}),
		},
		{
			name: "environment created by the same plan exists at the update", in: creation(requiring("production")),
			others: []reconciledSetting{environmentPlan("production", setting.Absent(), setting.Present())}, want: Applicable(),
		},
		{
			name: "environment created by the same plan exists only in its declared spelling", in: creation(requiring("production")),
			others: []reconciledSetting{environmentPlan("Production", setting.Absent(), setting.Present())}, want: NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"production"}),
		},
		{
			// 既存の Legacy と大文字小文字だけが違う宣言は作成にならず、GitHub 上の綴りは Legacy のまま
			name: "environment declared in another letter case keeps the observed spelling", in: creation(requiring("legacy")),
			others: []reconciledSetting{environmentPlan("legacy", setting.Present(), setting.Present())}, want: NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"legacy"}),
		},
		{
			name: "environment deleted by the same plan does not exist at the update", in: valueChange(requiring("Legacy")),
			others: []reconciledSetting{environmentPlan("legacy", setting.Present(), setting.Absent())}, want: NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"Legacy"}),
		},
		{
			name: "deletion of a ruleset requiring an absent environment is applicable",
			in:   newReconciledSetting(unit, observation.Observed(requiring("qa")), setting.Absent()), want: Applicable(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := append(slices.Clone(tc.others), tc.in)
			if got, _ := judge(tc.in, settings, observed, settingdef.All()).Applicability(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestNotApplicableConstructors_PanicWithoutAccompaniment は、伴うものを持つ理由のコンストラクタが、表示が対処を示せない伴うもので止まることを確かめる。
func TestNotApplicableConstructors_PanicWithoutAccompaniment(t *testing.T) {
	prerequisite := settingdef.UnchangedWithout(setting.HasWiki, setting.HasIssues, setting.BoolValue(true))
	parts := []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}}
	cases := []struct {
		name  string
		build func()
	}{
		{name: "unverifiable value of uninterpreted parts without any part", build: func() {
			_ = NotApplicableUnverifiableValue(observation.UnverifiableUninterpretedParts, nil)
		}},
		{name: "unverifiable value of an unknown value with uninterpreted parts", build: func() {
			_ = NotApplicableUnverifiableValue(observation.UnverifiableUnknownValue, parts)
		}},
		{name: "unshowable deleted value of uninterpreted parts without any part", build: func() {
			_ = NotApplicableUnshowableDeletedValue(observation.UnverifiableUninterpretedParts, nil)
		}},
		{name: "combination without unmanaged settings", build: func() { _ = NotApplicableCombination(settingdef.CombinationConstraint{}, nil) }},
		{name: "absent reference without names", build: func() { _ = NotApplicableAbsentReference(settingdef.ReferenceEnvironment, nil) }},
		{name: "unverifiable prerequisite for uninterpreted parts", build: func() {
			_ = NotApplicableUnverifiablePrerequisite(prerequisite, observation.UnverifiableUninterpretedParts)
		}},
		{name: "unverifiable prerequisite for an unknown existence", build: func() {
			_ = NotApplicableUnverifiablePrerequisite(prerequisite, observation.UnverifiableExistenceUnknown)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("constructor did not panic")
				}
			}()
			tc.build()
		})
	}
}

func TestApplicability(t *testing.T) {
	parts := []observation.UninterpretedPart{{Kind: observation.UninterpretedRuleType, Name: "workflows"}}
	prerequisite := settingdef.UnchangedWithout(setting.HasWiki, setting.HasIssues, setting.BoolValue(true))
	constraint := settingdef.CombinationConstraint{Members: []setting.Key{setting.HasIssues, setting.HasProjects}}
	enabled := settingdef.RequiresValue(setting.BoolValue(true))
	condition := settingdef.KeptOutside(setting.HasIssues, setting.HasWiki, enabled)
	visibility := settingdef.RetrievalInVisibility{Setting: setting.HasWiki, UnavailableIn: repository.VisibilityPrivate, Meaning: settingdef.VisibilityNotManagedByReco}
	resumedBy := settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.HasWiki, enabled, setting.HasIssues, setting.BoolValue(false)).RestoredOnReturn()
	cases := []struct {
		name                     string
		in                       Applicability
		wantApplicable           bool
		wantReason               NotApplicableReason
		wantRetrievalCondition   bool
		wantVisibilityRetrieval  bool
		wantUnverifiableReason   observation.UnverifiableReason
		wantResumedBy            bool
		wantPrerequisite         bool
		wantUnverifiable         observation.UnverifiableReason
		wantCombination          bool
		wantUnmanaged            []setting.Key
		wantMaximum              int
		wantReferenceTarget      settingdef.ReferenceTarget
		wantAbsentNames          []string
		wantParts                []observation.UninterpretedPart
		wantUnverifiableReasonOK bool
	}{
		{name: "zero value is not applicable and has no reason", in: Applicability{}},
		{name: "applicable has no reason", in: Applicable(), wantApplicable: true},
		{
			name: "unresolved retrieval condition has the condition", in: NotApplicableUnresolvedCondition(condition),
			wantReason: NotApplicableRetrievalConditionUnresolved, wantRetrievalCondition: true,
		},
		{
			name: "unchangeable condition has the visibility retrieval condition", in: NotApplicableUnchangeable(visibility),
			wantReason: NotApplicableUnchangeableCondition, wantVisibilityRetrieval: true,
		},
		{
			name: "unverifiable value has the reason", in: NotApplicableUnverifiableValue(observation.UnverifiableNotReturned, nil),
			wantReason: NotApplicableUnverifiable, wantUnverifiableReason: observation.UnverifiableNotReturned, wantUnverifiableReasonOK: true,
		},
		{
			name: "unverifiable value of uninterpreted parts has the reason and the parts", in: NotApplicableUnverifiableValue(observation.UnverifiableUninterpretedParts, parts),
			wantReason: NotApplicableUnverifiable, wantUnverifiableReason: observation.UnverifiableUninterpretedParts, wantUnverifiableReasonOK: true, wantParts: parts,
		},
		{
			name: "unshowable deleted value has the reason", in: NotApplicableUnshowableDeletedValue(observation.UnverifiableUnknownValue, nil),
			wantReason: NotApplicableDeletedValueUnshowable, wantUnverifiableReason: observation.UnverifiableUnknownValue, wantUnverifiableReasonOK: true,
		},
		{
			name: "resumed value has the side effect", in: NotApplicableResumedValue(resumedBy),
			wantReason: NotApplicableResumedValueMayDiffer, wantResumedBy: true,
		},
		{
			name: "unsatisfied prerequisite has the prerequisite", in: NotApplicableUnsatisfiedPrerequisite(prerequisite),
			wantReason: NotApplicablePrerequisiteUnsatisfied, wantPrerequisite: true,
		},
		{
			name: "unverifiable prerequisite has the prerequisite and the reason", in: NotApplicableUnverifiablePrerequisite(prerequisite, observation.UnverifiableNotReturned),
			wantReason: NotApplicablePrerequisiteUnverifiable, wantPrerequisite: true, wantUnverifiable: observation.UnverifiableNotReturned,
		},
		{
			name: "combination not accepted has the constraint and the unmanaged settings", in: NotApplicableCombination(constraint, []setting.Key{setting.HasProjects}),
			wantReason: NotApplicableCombinationNotAccepted, wantCombination: true, wantUnmanaged: []setting.Key{setting.HasProjects},
		},
		{
			name: "above the maximum has the maximum", in: NotApplicableAboveMaximum(90),
			wantReason: NotApplicableOutOfRange, wantMaximum: 90,
		},
		{
			name: "absent reference has the target and the names", in: NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"qa", "development"}),
			wantReason: NotApplicableReferenceAbsent, wantReferenceTarget: settingdef.ReferenceEnvironment, wantAbsentNames: []string{"qa", "development"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.IsApplicable(); got != tc.wantApplicable {
				t.Errorf("IsApplicable() = %t, want %t", got, tc.wantApplicable)
			}
			if got := tc.in.Reason(); got != tc.wantReason {
				t.Errorf("Reason() = %d, want %d", got, tc.wantReason)
			}
			if got, ok := tc.in.RetrievalCondition(); ok != tc.wantRetrievalCondition || (ok && !reflect.DeepEqual(got, condition)) {
				t.Errorf("RetrievalCondition() = %+v, %t, want the condition %t", got, ok, tc.wantRetrievalCondition)
			}
			if got, ok := tc.in.VisibilityRetrieval(); ok != tc.wantVisibilityRetrieval || (ok && got != visibility) {
				t.Errorf("VisibilityRetrieval() = %+v, %t, want the visibility retrieval condition %t", got, ok, tc.wantVisibilityRetrieval)
			}
			if got, ok := tc.in.UnverifiableReason(); ok != tc.wantUnverifiableReasonOK || got != tc.wantUnverifiableReason {
				t.Errorf("UnverifiableReason() = %v, %t, want %v, %t", got, ok, tc.wantUnverifiableReason, tc.wantUnverifiableReasonOK)
			}
			if got, ok := tc.in.ResumedBy(); ok != tc.wantResumedBy || (ok && !reflect.DeepEqual(got, resumedBy)) {
				t.Errorf("ResumedBy() = %+v, %t, want the side effect %t", got, ok, tc.wantResumedBy)
			}
			if got, ok := tc.in.Prerequisite(); ok != tc.wantPrerequisite || (ok && !reflect.DeepEqual(got, prerequisite)) {
				t.Errorf("Prerequisite() = %+v, %t, want the prerequisite %t", got, ok, tc.wantPrerequisite)
			}
			if got := tc.in.PrerequisiteUnverifiableReason(); got != tc.wantUnverifiable {
				t.Errorf("PrerequisiteUnverifiableReason() = %v, want %v", got, tc.wantUnverifiable)
			}
			if got, ok := tc.in.Combination(); ok != tc.wantCombination || (ok && !reflect.DeepEqual(got, constraint)) {
				t.Errorf("Combination() = %+v, %t, want the constraint %t", got, ok, tc.wantCombination)
			}
			if got := tc.in.UnmanagedSettings(); !slices.Equal(got, tc.wantUnmanaged) {
				t.Errorf("UnmanagedSettings() = %v, want %v", got, tc.wantUnmanaged)
			}
			if got := tc.in.MaximumAllowed(); got != tc.wantMaximum {
				t.Errorf("MaximumAllowed() = %d, want %d", got, tc.wantMaximum)
			}
			if got := tc.in.ReferenceTarget(); got != tc.wantReferenceTarget {
				t.Errorf("ReferenceTarget() = %d, want %d", got, tc.wantReferenceTarget)
			}
			if got := tc.in.AbsentNames(); !slices.Equal(got, tc.wantAbsentNames) {
				t.Errorf("AbsentNames() = %q, want %q", got, tc.wantAbsentNames)
			}
			if got := tc.in.UninterpretedParts(); !slices.Equal(got, tc.wantParts) {
				t.Errorf("UninterpretedParts() = %v, want %v", got, tc.wantParts)
			}
		})
	}
}

// TestNotApplicableReasons は、NotApplicableReasons が applicability.go で宣言したすべての理由を宣言の並びで返すことを確かめる。
// 理由は型を書いた最初の定数から iota + 1 で続けて宣言するため、宣言の i 番目 (0 から数える) の値は i + 1 になる。
func TestNotApplicableReasons(t *testing.T) {
	var want []NotApplicableReason
	for i := range declaredConstantCount(t, "applicability.go", "NotApplicableReason") {
		want = append(want, NotApplicableReason(i+1))
	}
	if got := NotApplicableReasons(); !slices.Equal(got, want) {
		t.Errorf("NotApplicableReasons() = %v, want %v", got, want)
	}
}

// TestPrerequisiteApplicability は、更新の前提の一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki の更新が、Issues が有効であることを前提とする。
func TestPrerequisiteApplicability(t *testing.T) {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	rejected := settingdef.RejectedWithout(setting.HasWiki, setting.HasIssues, settingdef.RequiresValue(enabled))
	unchanged := settingdef.UnchangedWithout(setting.HasWiki, setting.HasIssues, enabled)
	changed := settingdef.PrerequisiteChangedWithout(setting.HasWiki, setting.HasIssues, enabled)
	wiki := newReconciledSetting(setting.RepositorySettingUnit(setting.HasWiki), observation.Observed(disabled), enabled)
	issues := func(observed, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.HasIssues), observation.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	observedIssues := func(v bool) observation.Result {
		return observationtest.ResultOf(observationtest.Setting(setting.HasIssues, setting.BoolValue(v)))
	}
	unavailableIssues := func(reason observation.UnavailableReason) observation.Result {
		return observationtest.ResultOf(observationtest.Unavailable(setting.HasIssues, reason))
	}
	cases := []struct {
		name          string
		prerequisites []settingdef.UpdatePrerequisite
		// declared は、wiki と同じリポジトリの計画に並ぶ、wiki のほかの照合した管理設定。
		declared []reconciledSetting
		observed observation.Result
		want     Applicability
		wantOK   bool
	}{
		{name: "prerequisite observed satisfied holds", prerequisites: []settingdef.UpdatePrerequisite{rejected}, observed: observedIssues(true)},
		{name: "prerequisite observed unsatisfied holds when declared satisfied", prerequisites: []settingdef.UpdatePrerequisite{rejected}, declared: []reconciledSetting{issues(false, true)}, observed: observedIssues(false)},
		{
			// 実行の順序で、前提を崩す変更より先に依存する設定を変える
			name: "prerequisite observed satisfied holds even when declared unsatisfied", prerequisites: []settingdef.UpdatePrerequisite{rejected},
			declared: []reconciledSetting{issues(true, false)}, observed: observedIssues(true),
		},
		{
			name: "prerequisite neither observed nor declared satisfied is unsatisfied", prerequisites: []settingdef.UpdatePrerequisite{rejected},
			declared: []reconciledSetting{issues(false, false)}, observed: observedIssues(false), want: NotApplicableUnsatisfiedPrerequisite(rejected), wantOK: true,
		},
		{
			name: "prerequisite required only for another desired value is not applied", prerequisites: []settingdef.UpdatePrerequisite{unchanged.OnlyWhenDesired(disabled)},
			observed: observedIssues(false),
		},
		{
			name: "rejected prerequisite of an unknown value is expected to hold", prerequisites: []settingdef.UpdatePrerequisite{rejected},
			observed: unavailableIssues(observation.UnverifiableUnknownValue),
		},
		{
			name: "unchanged prerequisite of an unknown value is unverifiable", prerequisites: []settingdef.UpdatePrerequisite{unchanged},
			observed: unavailableIssues(observation.UnverifiableUnknownValue), want: NotApplicableUnverifiablePrerequisite(unchanged, observation.UnverifiableUnknownValue), wantOK: true,
		},
		{
			name: "prerequisite changed by the update not returned is unverifiable", prerequisites: []settingdef.UpdatePrerequisite{changed},
			observed: unavailableIssues(observation.UnverifiableNotReturned), want: NotApplicableUnverifiablePrerequisite(changed, observation.UnverifiableNotReturned), wantOK: true,
		},
		{
			name: "unverifiable prerequisite holds when declared satisfied", prerequisites: []settingdef.UpdatePrerequisite{unchanged},
			declared: []reconciledSetting{issues(false, true)}, observed: unavailableIssues(observation.UnverifiableNotReturned),
		},
		{
			name: "first unsatisfied prerequisite is returned", prerequisites: []settingdef.UpdatePrerequisite{unchanged.OnlyWhenDesired(disabled), rejected, unchanged},
			observed: observedIssues(false), want: NotApplicableUnsatisfiedPrerequisite(rejected), wantOK: true,
		},
		{name: "setting without prerequisites is not judged", observed: observedIssues(false)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := prerequisiteApplicability(wiki, append([]reconciledSetting{wiki}, tc.declared...), tc.observed, tc.prerequisites)
			if ok != tc.wantOK || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("prerequisiteApplicability() = %+v, %t, want %+v, %t", got, ok, tc.want, tc.wantOK)
			}
		})
	}

	// 前提の設定を観測できるリポジトリの取得が作らない理由を、確かめられないことや成り立たないことの理由で黙って示さない。
	// 観測結果は取得条件の事実を持つ設定にだけその理由を付けるため、前提の設定を公開範囲の取得条件を持つ設定にする
	t.Run("prerequisite unavailable for a retrieval condition panics", func(t *testing.T) {
		observed := observationtest.ResultOf(observationtest.Unavailable(setting.SecretScanningEnabled, observation.RepositoryVisibility(repository.VisibilityPrivate)))
		rejectedBySecretScanning := settingdef.RejectedWithout(setting.HasWiki, setting.SecretScanningEnabled, settingdef.RequiresValue(enabled))
		defer func() {
			if recover() == nil {
				t.Error("prerequisiteApplicability() did not panic")
			}
		}()
		prerequisiteApplicability(wiki, []reconciledSetting{wiki}, observed, []settingdef.UpdatePrerequisite{rejectedBySecretScanning})
	})
}

// TestPrerequisiteApplicability_InEnvironment は、Environment の中の設定の更新の前提を、同じ Environment の前提の設定で判断し、
// 更新操作を送らない変更予定には前提を当てないことを、テスト用の事実で確かめる。
// テスト用の事実は、デプロイの待機時間の更新が、担当者が一人以上いることを前提とする。
func TestPrerequisiteApplicability_InEnvironment(t *testing.T) {
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	prerequisite := settingdef.RejectedWithout(setting.EnvironmentWaitTimer, setting.EnvironmentReviewerSet, settingdef.RequiresReviewers())
	user1 := setting.Reviewer{Type: setting.ReviewerUser, ID: 1}
	withReviewer := observationtest.ResultOf(observationtest.Environments(
		observation.Environment{ID: 7, Name: "production", Protection: protectedByRule(setting.RequiredReviewers{Reviewers: []setting.Reviewer{user1}}, false)},
		observation.Environment{ID: 8, Name: "staging", Protection: unprotected()},
	))
	absent := observationtest.ResultOf(observationtest.Environments())
	waitTimer := func(name setting.EnvironmentName, observed observation.Result, minutes int) reconciledSetting {
		unit := setting.EnvironmentSettingUnit(setting.EnvironmentWaitTimer, name)
		return newReconciledSetting(unit, observed.Setting(unit), setting.WaitTimerValue(minutes))
	}
	creation := func(name setting.EnvironmentName) reconciledSetting {
		return reconciledSetting{Unit: setting.EnvironmentUnit(name), Observed: observation.Observed(setting.Absent()), Desired: setting.Present(), Result: Mismatch}
	}
	cases := []struct {
		name     string
		in       reconciledSetting
		others   []reconciledSetting
		observed observation.Result
		want     Applicability
		wantOK   bool
	}{
		{name: "reviewer in the same environment satisfies the prerequisite", in: waitTimer(production, withReviewer, 5), observed: withReviewer},
		{
			name: "reviewer in another environment does not satisfy the prerequisite", in: waitTimer(staging, withReviewer, 5), observed: withReviewer,
			want: NotApplicableUnsatisfiedPrerequisite(prerequisite), wantOK: true,
		},
		{
			// 作成する Environment の担当者は、作成直後の値 (担当者がいない) で判断する
			name: "environment to create has no reviewers at the update", in: waitTimer(production, absent, 5), others: []reconciledSetting{creation(production)}, observed: absent,
			want: NotApplicableUnsatisfiedPrerequisite(prerequisite), wantOK: true,
		},
		{
			// 作成直後の値と同じ期待値は作成に吸収され、更新操作を送らない
			name: "value of a created environment is absorbed into the creation", in: waitTimer(production, absent, 0), others: []reconciledSetting{creation(production)}, observed: absent,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := append([]reconciledSetting{tc.in}, tc.others...)
			got, ok := prerequisiteApplicability(tc.in, settings, tc.observed, []settingdef.UpdatePrerequisite{prerequisite})
			if ok != tc.wantOK || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("prerequisiteApplicability() = %+v, %t, want %+v, %t", got, ok, tc.want, tc.wantOK)
			}
		})
	}

	// ほかの変更が値を決めても、決めるのが前提の設定でなければ、前提は前提の設定の観測値と期待値で判断する。
	// テスト用の事実は、自己承認の禁止の更新が管理者による迂回の有効を前提とする。値を決めるのは担当者を外す変更で、前提の設定ではない
	t.Run("value decided by a change of a setting other than the prerequisite is judged by the prerequisite", func(t *testing.T) {
		adminBypass := settingdef.RejectedWithout(setting.EnvironmentPreventSelfReview, setting.EnvironmentAdminBypass, settingdef.RequiresValue(setting.BoolValue(true)))
		observed := observationtest.ResultOf(observationtest.Environments(observation.Environment{
			ID: 7, Name: "production", Protection: protectedByRule(setting.RequiredReviewers{Reviewers: []setting.Reviewer{user1}}, false),
		}))
		inEnvironment := func(key setting.Key, desired setting.Value) reconciledSetting {
			unit := setting.EnvironmentSettingUnit(key, production)
			return newReconciledSetting(unit, observed.Setting(unit), desired)
		}
		prevent := inEnvironment(setting.EnvironmentPreventSelfReview, setting.BoolValue(true))
		settings := []reconciledSetting{
			prevent, inEnvironment(setting.EnvironmentReviewerSet, setting.ReviewerSetValue(setting.ReviewerSetOf(nil))), inEnvironment(setting.EnvironmentAdminBypass, setting.BoolValue(true)),
		}
		if got, ok := prerequisiteApplicability(prevent, settings, observed, []settingdef.UpdatePrerequisite{adminBypass}); ok {
			t.Errorf("prerequisiteApplicability() = %+v, %t, want no judgment", got, ok)
		}
	})
}

// TestCombinationApplicability は、組み合わせの制約の一般規則を、テスト用の事実で確かめる。
// テスト用の事実は、Issues と Projects の少なくとも一つが有効であることである。
func TestCombinationApplicability(t *testing.T) {
	constraint := settingdef.CombinationConstraint{Members: []setting.Key{setting.HasIssues, setting.HasProjects}}
	plan := func(key setting.Key, observed, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(key), observation.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	observedOf := func(issues, projects bool) observation.Result {
		return observationtest.ResultOf(observationtest.Setting(setting.HasIssues, setting.BoolValue(issues)), observationtest.Setting(setting.HasProjects, setting.BoolValue(projects)))
	}
	disableIssues := plan(setting.HasIssues, true, false)
	cases := []struct {
		name     string
		settings []reconciledSetting
		observed observation.Result
		want     Applicability
		wantOK   bool
	}{
		{name: "undeclared member left enabled accepts the combination", settings: []reconciledSetting{disableIssues}, observed: observedOf(true, true)},
		{
			name: "undeclared member left disabled is not accepted with it", settings: []reconciledSetting{disableIssues}, observed: observedOf(true, false),
			want: NotApplicableCombination(constraint, []setting.Key{setting.HasProjects}), wantOK: true,
		},
		{name: "member declared true accepts the combination", settings: []reconciledSetting{disableIssues, plan(setting.HasProjects, false, true)}, observed: observedOf(true, false)},
		{
			name: "undeclared member of an unknown value is counted as left disabled", settings: []reconciledSetting{disableIssues},
			observed: observationtest.ResultOf(observationtest.Setting(setting.HasIssues, setting.BoolValue(true)), observationtest.Unavailable(setting.HasProjects, observation.UnverifiableUnknownValue)),
			want:     NotApplicableCombination(constraint, []setting.Key{setting.HasProjects}), wantOK: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := combinationApplicability(disableIssues, tc.settings, tc.observed, constraint)
			if ok != tc.wantOK || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("combinationApplicability() = %+v, %t, want %+v, %t", got, ok, tc.want, tc.wantOK)
			}
		})
	}

	// すべてのメンバーを無効と宣言した組み合わせは入力検証が拒否するため、届けば不変条件の破れである
	t.Run("every member declared false panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("combinationApplicability() did not panic")
			}
		}()
		combinationApplicability(disableIssues, []reconciledSetting{disableIssues, plan(setting.HasProjects, true, false)}, observedOf(true, true), constraint)
	})
}

// TestCombinationApplicability_MergeMethods は、マージ方式の組み合わせの制約で、更新後に無効のまま残るマージ方式を YAML 設定仕様の表の並びで添えることを確かめる
// (General の設計の適用可能性と副作用)。
//
//trace:checks FR-006 INV-001
func TestCombinationApplicability_MergeMethods(t *testing.T) {
	constraint := settingdef.MergeMethodsConstraint()
	plan := func(key setting.Key, observed, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(key), observation.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	observationOf := observedMergeMethods
	disableSquash := plan(setting.AllowSquashMerge, true, false)
	disableMergeCommit := plan(setting.AllowMergeCommit, true, false)
	cases := []struct {
		name string
		in   reconciledSetting
		// settings は、in と同じリポジトリの計画に並ぶ照合した管理設定。in を含む。
		settings []reconciledSetting
		observed observation.Result
		want     []setting.Key
	}{
		{
			name:     "disabling two with the undeclared one enabled leaves a merge method enabled",
			in:       disableSquash,
			settings: []reconciledSetting{disableSquash, disableMergeCommit},
			observed: observationOf(true, true, true),
			want:     nil,
		},
		{
			name:     "disabling two with the undeclared one disabled returns the undeclared one",
			in:       disableMergeCommit,
			settings: []reconciledSetting{disableSquash, disableMergeCommit},
			observed: observationOf(true, true, false),
			want:     []setting.Key{setting.AllowRebaseMerge},
		},
		{
			name:     "disabling one with the two undeclared disabled returns both in the configuration order",
			in:       plan(setting.AllowRebaseMerge, true, false),
			settings: []reconciledSetting{plan(setting.AllowRebaseMerge, true, false)},
			observed: observationOf(false, false, true),
			want:     []setting.Key{setting.AllowSquashMerge, setting.AllowMergeCommit},
		},
		{
			name:     "disabling side of a swap counts the declared true and is not left disabled",
			in:       disableMergeCommit,
			settings: []reconciledSetting{plan(setting.AllowSquashMerge, false, true), disableMergeCommit},
			observed: observationOf(false, true, false),
			want:     nil,
		},
		{
			name:     "enabling side of a swap is not judged",
			in:       plan(setting.AllowSquashMerge, false, true),
			settings: []reconciledSetting{plan(setting.AllowSquashMerge, false, true), disableMergeCommit},
			observed: observationOf(false, true, false),
			want:     nil,
		},
		{
			name:     "declared matching merge method is not counted as left disabled",
			in:       disableMergeCommit,
			settings: []reconciledSetting{plan(setting.AllowSquashMerge, false, false), disableMergeCommit},
			observed: observationOf(false, true, false),
			want:     []setting.Key{setting.AllowRebaseMerge},
		},
		{
			name:     "allow_update_branch declared true does not count as a merge method left enabled",
			in:       disableMergeCommit,
			settings: []reconciledSetting{disableSquash, disableMergeCommit, plan(setting.AllowUpdateBranch, false, true)},
			observed: observationOf(true, true, false),
			want:     []setting.Key{setting.AllowRebaseMerge},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := combinationApplicability(tc.in, tc.settings, tc.observed, constraint)
			if !slices.Equal(got.UnmanagedSettings(), tc.want) {
				t.Errorf("combinationApplicability() unmanaged settings = %v, want %v", got.UnmanagedSettings(), tc.want)
			}
		})
	}

	// マージ方式でない設定と、一致したマージ方式は、組み合わせの制約を判断しない
	t.Run("settings outside the constraint and matching merge methods are not judged", func(t *testing.T) {
		updateBranch := plan(setting.AllowUpdateBranch, true, false)
		if got, _ := judge(updateBranch, []reconciledSetting{updateBranch}, observationOf(false, false, false), settingdef.All()).Applicability(); !got.IsApplicable() {
			t.Errorf("judge() of %s = %+v, want applicable", setting.AllowUpdateBranch, got)
		}
		match := plan(setting.AllowSquashMerge, false, false)
		if got, ok := judge(match, []reconciledSetting{match, disableMergeCommit}, observationOf(false, true, false), settingdef.All()).Applicability(); ok {
			t.Errorf("judge() of a matching merge method = %+v, want no judgment", got)
		}
	})
}

// TestRangeApplicability は、設定できる値の範囲の一般規則を、テスト用の事実で確かめる。上限と同じ値は範囲の内である。
func TestRangeApplicability(t *testing.T) {
	r := settingdef.ValueRange{Setting: setting.RetentionDays, Magnitude: setting.Value.RetentionDays}
	observed := observationtest.ResultOf(observationtest.MaximumAllowed(setting.RetentionDays, 90))
	cases := []struct {
		name    string
		desired int
		want    Applicability
		wantOK  bool
	}{
		{name: "value equal to the maximum is in range", desired: 90},
		{name: "value above the maximum is out of range with the maximum", desired: 91, want: NotApplicableAboveMaximum(90), wantOK: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newReconciledSetting(setting.RepositorySettingUnit(setting.RetentionDays), observation.Observed(setting.RetentionDaysValue(30)), setting.RetentionDaysValue(tc.desired))
			got, ok := rangeApplicability(s, observed, r)
			if ok != tc.wantOK || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("rangeApplicability() = %+v, %t, want %+v, %t", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

// TestReferenceApplicability は、参照するものの存在の一般規則を、テスト用の事実で確かめる。
// テスト用の事実は、Homepage の値の名前のブランチと、Description の値の名前の Environment を参照する。
func TestReferenceApplicability(t *testing.T) {
	toBranch := settingdef.ReferenceToBranch(setting.Homepage, setting.Value.FreeForm)
	toEnvironments := settingdef.ReferenceToEnvironments(setting.Description, func(v setting.Value) []string {
		if v.FreeForm() == "" {
			return nil
		}
		return strings.Split(v.FreeForm(), ",")
	})
	free := func(key setting.Key, desired string) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(key), observation.Observed(setting.FreeFormValue("")), setting.FreeFormValue(desired))
	}
	environmentPlan := func(name string, observed, desired setting.Value) reconciledSetting {
		return newReconciledSetting(setting.EnvironmentUnit(mustEnvironmentName(t, name)), observation.Observed(observed), desired)
	}
	environments := observationtest.ResultOf(observationtest.Environments(
		observation.Environment{ID: 1, Name: "staging", Protection: unprotected()}, observation.Environment{ID: 2, Name: "legacy", Protection: unprotected()},
	))
	cases := []struct {
		name       string
		in         reconciledSetting
		others     []reconciledSetting
		references []settingdef.Reference
		observed   observation.Result
		want       Applicability
		wantOK     bool
	}{
		{
			name: "existing branch is present", in: free(setting.Homepage, "develop"), references: []settingdef.Reference{toBranch},
			observed: observationtest.ResultOf(observationtest.NamedBranch("develop", true)),
		},
		{
			name: "absent branch is not applicable with its name", in: free(setting.Homepage, "develop"), references: []settingdef.Reference{toBranch},
			observed: observationtest.ResultOf(observationtest.NamedBranch("develop", false)), want: NotApplicableAbsentReference(settingdef.ReferenceBranch, []string{"develop"}), wantOK: true,
		},
		{
			name: "absent environments are listed in the desired order", in: free(setting.Description, "qa,staging,development"), references: []settingdef.Reference{toEnvironments},
			observed: environments, want: NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"qa", "development"}), wantOK: true,
		},
		{
			name: "environment created by the same plan is present", in: free(setting.Description, "production"), references: []settingdef.Reference{toEnvironments},
			others: []reconciledSetting{environmentPlan("production", setting.Absent(), setting.Present())}, observed: environments,
		},
		{
			name: "environment deleted by the same plan is absent", in: free(setting.Description, "legacy"), references: []settingdef.Reference{toEnvironments},
			others: []reconciledSetting{environmentPlan("legacy", setting.Present(), setting.Absent())}, observed: environments,
			want: NotApplicableAbsentReference(settingdef.ReferenceEnvironment, []string{"legacy"}), wantOK: true,
		},
		{
			// 名前を持たない期待値では、範囲が Environments の領域を読まないため一覧を引かない
			name: "desired value naming no environment does not read the environments", in: free(setting.Description, ""), references: []settingdef.Reference{toEnvironments},
			observed: observation.Result{},
		},
		{
			name: "deletion is not judged", in: newReconciledSetting(rulesetUnit(t, "protect"), observation.Observed(setting.RulesetValue(protectRuleset())), setting.Absent()),
			references: []settingdef.Reference{toEnvironments}, observed: observation.Result{},
		},
		{name: "setting without references is not judged", in: free(setting.Homepage, "develop"), observed: observation.Result{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := append(slices.Clone(tc.others), tc.in)
			got, ok := referenceApplicability(tc.in, settings, tc.observed, tc.references)
			if ok != tc.wantOK || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("referenceApplicability() = %+v, %t, want %+v, %t", got, ok, tc.want, tc.wantOK)
			}
		})
	}

	t.Run("reference to an undefined target panics", func(t *testing.T) {
		in := free(setting.Homepage, "develop")
		defer func() {
			if recover() == nil {
				t.Error("referenceApplicability() did not panic")
			}
		}()
		referenceApplicability(in, []reconciledSetting{in}, observation.Result{}, []settingdef.Reference{{}})
	})
}

// TestRetrievalConditionApplicability は、取得条件が解消されないことの一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// 観測不能の理由は観測が作れる上位の設定 (Actions の有効状態) で作り、テスト用の事実は次のとおりにする。
// Wiki と Projects は Actions が有効のあいだだけ観測できる。
// Projects と Pull Request の有効状態の期待値は Actions の有効を、テンプレートリポジトリの期待値は Actions の無効を含む。
// Actions を無効にすると自動マージが無効になり、Actions を有効に戻すと残っていれば戻る。
func TestRetrievalConditionApplicability(t *testing.T) {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	wikiCondition := settingdef.KeptOutside(setting.HasWiki, setting.ActionsEnabled, settingdef.RequiresValue(enabled))
	restored := settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.ActionsEnabled, settingdef.RequiresValue(enabled), setting.AllowAutoMerge, disabled).RestoredOnReturn()
	definitions := settingdef.Definitions{
		UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{
			wikiCondition,
			settingdef.KeptOutside(setting.HasProjects, setting.ActionsEnabled, settingdef.RequiresValue(enabled)),
		},
		ImpliedStates: []settingdef.ImpliedState{
			{Setting: setting.HasProjects, Implied: setting.ActionsEnabled, Value: enabled},
			{Setting: setting.HasPullRequests, Implied: setting.ActionsEnabled, Value: enabled},
			{Setting: setting.IsTemplate, Implied: setting.ActionsEnabled, Value: disabled},
		},
		ValueSideEffects: []settingdef.ValueSideEffect{restored},
	}
	actionsDisabled := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))
	notComparable := func(key setting.Key) reconciledSetting {
		return reconciledSetting{Unit: setting.RepositorySettingUnit(key), Observed: actionsDisabled, Desired: enabled, Result: NotComparable}
	}
	declared := func(key setting.Key, desired setting.Value) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(key), observation.Observed(desired), desired)
	}
	cases := []struct {
		name string
		in   reconciledSetting
		// others は、in と同じリポジトリの計画に並ぶ、in 以外の照合した管理設定。
		others []reconciledSetting
		want   Applicability
	}{
		{name: "upper setting declared in the required state resolves the condition", in: notComparable(setting.HasWiki), others: []reconciledSetting{declared(setting.ActionsEnabled, enabled)}, want: Applicable()},
		{name: "another declared setting implying the required state resolves the condition", in: notComparable(setting.HasWiki), others: []reconciledSetting{declared(setting.HasPullRequests, enabled)}, want: Applicable()},
		{
			name: "upper setting declared outside the required state does not resolve the condition", in: notComparable(setting.HasWiki), others: []reconciledSetting{declared(setting.ActionsEnabled, disabled)},
			want: NotApplicableUnresolvedCondition(wikiCondition),
		},
		{name: "no declaration does not resolve the condition", in: notComparable(setting.HasWiki), want: NotApplicableUnresolvedCondition(wikiCondition)},
		{
			name: "another declared setting implying the upper setting outside the required state does not resolve the condition", in: notComparable(setting.HasWiki),
			others: []reconciledSetting{declared(setting.IsTemplate, enabled)}, want: NotApplicableUnresolvedCondition(wikiCondition),
		},
		{name: "own desired value implying the required state resolves the condition", in: notComparable(setting.HasProjects), want: Applicable()},
		{
			name: "condition resolved by its own desired value with the resumed setting declared as after the side effect is not applicable", in: notComparable(setting.HasProjects),
			others: []reconciledSetting{declared(setting.AllowAutoMerge, disabled)}, want: NotApplicableResumedValue(restored),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := retrievalConditionApplicability(tc.in, append([]reconciledSetting{tc.in}, tc.others...), definitions, setting.ActionsEnabled)
			if !ok || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("retrievalConditionApplicability() = %+v, %t, want %+v, true", got, ok, tc.want)
			}
		})
	}

	t.Run("upper setting outside the chain of upper settings is not judged", func(t *testing.T) {
		in := notComparable(setting.HasWiki)
		if got, ok := retrievalConditionApplicability(in, []reconciledSetting{in}, definitions, setting.DefaultSetupState); ok {
			t.Errorf("retrievalConditionApplicability() = %+v, true, want false", got)
		}
	})
}

// TestVisibilityApplicability は、reco が変えない条件の一般規則を、テスト用の事実で確かめる。
// テスト用の事実は、Wiki は非公開リポジトリで観測できない。
func TestVisibilityApplicability(t *testing.T) {
	fact := settingdef.RetrievalInVisibility{Setting: setting.HasWiki, UnavailableIn: repository.VisibilityPrivate, Meaning: settingdef.VisibilityNotManagedByReco}
	definitions := settingdef.Definitions{
		VisibilityRetrievals: []settingdef.RetrievalInVisibility{fact},
	}
	in := func(key setting.Key) reconciledSetting {
		return reconciledSetting{Unit: setting.RepositorySettingUnit(key), Observed: observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)), Result: NotComparable}
	}
	cases := []struct {
		name       string
		in         reconciledSetting
		visibility repository.Visibility
		want       Applicability
		wantOK     bool
	}{
		{name: "setting unavailable in the visibility of its fact is not applicable with the fact", in: in(setting.HasWiki), visibility: repository.VisibilityPrivate, want: NotApplicableUnchangeable(fact), wantOK: true},
		{name: "setting in the other visibility is not judged", in: in(setting.HasWiki), visibility: repository.VisibilityPublic},
		{name: "setting without the fact is not judged", in: in(setting.HasProjects), visibility: repository.VisibilityPrivate},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := visibilityApplicability(tc.in, definitions, tc.visibility)
			if ok != tc.wantOK || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("visibilityApplicability() = %+v, %t, want %+v, %t", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

// TestResumedValueApplicability は、再開する値が期待値と違い得ることの一般規則を、テスト用の事実で確かめる。
// テスト用の事実は、Wiki を無効にすると自動マージが無効になり、Wiki を有効に戻すと残っていれば戻る。
func TestResumedValueApplicability(t *testing.T) {
	enabled, disabled := setting.BoolValue(true), setting.BoolValue(false)
	restored := settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.HasWiki, settingdef.RequiresValue(enabled), setting.AllowAutoMerge, disabled).RestoredOnReturn()
	definitions := settingdef.Definitions{ValueSideEffects: []settingdef.ValueSideEffect{restored}}
	mismatch := func(key setting.Key, desired setting.Value) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(key), observation.Observed(setting.BoolValue(!desired.Bool())), desired)
	}
	affected := func(key setting.Key, observed observation.SettingObservation[setting.Value], desired setting.Value) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(key), observed, desired)
	}
	cases := []struct {
		name     string
		in       reconciledSetting
		declared []reconciledSetting
		want     Applicability
		wantOK   bool
	}{
		{
			name: "returning the cause with the affected setting declared as after the side effect is not applicable", in: mismatch(setting.HasWiki, enabled),
			declared: []reconciledSetting{affected(setting.AllowAutoMerge, observation.Observed(disabled), disabled)}, want: NotApplicableResumedValue(restored), wantOK: true,
		},
		{name: "affected setting declared as another value is not judged", in: mismatch(setting.HasWiki, enabled), declared: []reconciledSetting{affected(setting.AllowAutoMerge, observation.Observed(disabled), enabled)}},
		{name: "affected setting not declared is not judged", in: mismatch(setting.HasWiki, enabled)},
		{
			name: "affected setting unavailable for the visibility is not judged", in: mismatch(setting.HasWiki, enabled),
			declared: []reconciledSetting{affected(setting.AllowAutoMerge, observation.Unavailable[setting.Value](observation.RepositoryVisibility(repository.VisibilityPrivate)), disabled)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := resumedValueApplicability(tc.in, append([]reconciledSetting{tc.in}, tc.declared...), definitions)
			if ok != tc.wantOK || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("resumedValueApplicability() = %+v, %t, want %+v, %t", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
