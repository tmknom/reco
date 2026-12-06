package changeplan

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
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
			in:   reconciledSetting{Unit: unit, Observed: github.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Result: Match},
			want: MatchJudgment(),
		},
		{
			name: "mismatch is a mismatch with its applicability",
			in:   reconciledSetting{Unit: unit, Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch},
			want: MismatchJudgment(Applicable()),
		},
		{
			name: "not comparable is not comparable with its applicability",
			in:   reconciledSetting{Unit: unit, Observed: github.Unavailable[setting.Value](github.UnavailableUnknownValue), Desired: setting.BoolValue(true), Result: NotComparable},
			want: NotComparableJudgment(NotApplicable(NotApplicableUnknownValue)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := judge(tc.in, []reconciledSetting{tc.in}, github.ObservationResult{}); !reflect.DeepEqual(got, tc.want) {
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
		_ = judge(in, []reconciledSetting{in}, github.ObservationResult{})
	})
}

//trace:checks FR-006
func TestJudgeApplicability(t *testing.T) {
	notComparable := func(key setting.Key, reason github.UnavailableReason) reconciledSetting {
		return reconciledSetting{Unit: setting.RepositorySettingUnit(key), Observed: github.Unavailable[setting.Value](reason), Result: NotComparable}
	}
	shaPinningDisabled := notComparable(setting.SHAPinningRequired, github.UnavailableActionsDisabled)
	generalMismatch := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch}
	enablesActions := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch}
	accessLevelPublic := notComparable(setting.ActionsAccessLevel, github.UnavailablePublicRepository)
	notConfigured := github.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured))
	configuresDefaultSetup := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: notConfigured, Desired: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured), Result: Mismatch}
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	creation := func(name setting.EnvironmentName) reconciledSetting {
		return reconciledSetting{Unit: setting.EnvironmentUnit(name), Observed: github.Observed(setting.Absent()), Desired: setting.Present(), Result: Mismatch}
	}
	environmentPolicy := func(name setting.EnvironmentName, reason github.UnavailableReason) reconciledSetting {
		return reconciledSetting{
			Unit: setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, name), Observed: github.Unavailable[setting.Value](reason),
			Desired: setting.DeploymentBranchPolicyValue(setting.DeploymentBranchPolicyOf(setting.DeploymentBranchPolicyAll)), Result: NotComparable,
		}
	}
	environmentVariable := func(name setting.EnvironmentName, reason github.UnavailableReason) reconciledSetting {
		return reconciledSetting{
			Unit: environmentVariableUnit(name, mustVariableName(t, "REGION")), Observed: github.Unavailable[setting.Value](reason),
			Desired: setting.VariableValue("eu"), Result: NotComparable,
		}
	}
	existenceUnknownEnvironment := reconciledSetting{
		Unit: setting.EnvironmentUnit(production), Observed: github.Unavailable[setting.Value](github.UnavailableExistenceUnknown), Desired: setting.Present(), Result: NotComparable,
	}
	cases := []struct {
		name string
		in   reconciledSetting
		// settings は、in と同じリポジトリの計画に並ぶ照合した管理設定。in を含む。
		settings []reconciledSetting
		want     Applicability
	}{
		{
			name: "mismatch is applicable",
			in:   reconciledSetting{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch},
			want: Applicable(),
		},
		{
			name: "allowed_actions not comparable because actions is disabled is applicable",
			in:   notComparable(setting.AllowedActions, github.UnavailableActionsDisabled),
			want: Applicable(),
		},
		{
			name: "selected_actions not comparable because it is not in use under the policy is applicable",
			in:   notComparable(setting.SelectedActions, github.UnavailableNotInUse),
			want: Applicable(),
		},
		{
			name: "selected_actions not comparable because actions is disabled is applicable",
			in:   notComparable(setting.SelectedActions, github.UnavailableActionsDisabled),
			want: Applicable(),
		},
		{
			name: "sha_pinning_required mismatch is applicable without a declaration enabling actions",
			in:   reconciledSetting{Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch},
			want: Applicable(),
		},
		{
			name:     "sha_pinning_required not comparable because actions is disabled is not applicable when actions stays disabled",
			in:       shaPinningDisabled,
			settings: []reconciledSetting{generalMismatch, shaPinningDisabled},
			want:     NotApplicable(NotApplicableActionsDisabled),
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
			want: NotApplicable(NotApplicablePublicRepository),
		},
		{
			name:     "access_level not comparable because the repository is public stays not applicable when the same plan enables actions",
			in:       accessLevelPublic,
			settings: []reconciledSetting{enablesActions, accessLevelPublic},
			want:     NotApplicable(NotApplicablePublicRepository),
		},
		{
			name: "environment whose existence cannot be determined is not applicable",
			in:   existenceUnknownEnvironment,
			want: NotApplicable(NotApplicableExistenceUnknown),
		},
		{
			name:     "mode of an environment whose existence cannot be determined is not applicable",
			in:       environmentPolicy(production, github.UnavailableExistenceUnknown),
			settings: []reconciledSetting{existenceUnknownEnvironment, environmentPolicy(production, github.UnavailableExistenceUnknown)},
			want:     NotApplicable(NotApplicableExistenceUnknown),
		},
		{
			name: "secret_scanning not comparable because the repository is private is not applicable",
			in:   notComparable(setting.SecretScanningEnabled, github.UnavailablePrivateRepository),
			want: NotApplicable(NotApplicablePrivateRepository),
		},
		{
			name: "push protection not comparable because the repository is private is not applicable",
			in:   notComparable(setting.RepositoryPushProtection, github.UnavailablePrivateRepository),
			want: NotApplicable(NotApplicablePrivateRepository),
		},
		{
			name: "private_vulnerability_reporting not comparable because the repository is private is not applicable",
			in:   notComparable(setting.PrivateVulnerabilityReportingEnabled, github.UnavailablePrivateRepository),
			want: NotApplicable(NotApplicablePrivateRepository),
		},
		{
			name: "default setup state not comparable because the repository is private is not applicable",
			in:   notComparable(setting.DefaultSetupState, github.UnavailablePrivateRepository),
			want: NotApplicable(NotApplicablePrivateRepository),
		},
		{
			name: "default setup query suite not comparable because the repository is private is not applicable",
			in:   notComparable(setting.DefaultSetupQuerySuite, github.UnavailablePrivateRepository),
			want: NotApplicable(NotApplicablePrivateRepository),
		},
		{
			name: "default setup languages not comparable because default setup is not configured are not applicable without configuring it",
			in:   notComparable(setting.DefaultSetupLanguages, github.UnavailableDefaultSetupNotConfigured),
			want: NotApplicable(NotApplicableDefaultSetupNotConfigured),
		},
		{
			name:     "default setup query suite not comparable because default setup is not configured is applicable when the plan configures it",
			in:       notComparable(setting.DefaultSetupQuerySuite, github.UnavailableDefaultSetupNotConfigured),
			settings: []reconciledSetting{configuresDefaultSetup, notComparable(setting.DefaultSetupQuerySuite, github.UnavailableDefaultSetupNotConfigured)},
			want:     Applicable(),
		},
		{
			name: "default setup query suite mismatch is applicable",
			in: reconciledSetting{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupQuerySuite), Result: Mismatch,
				Observed: github.Observed(setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteDefault)),
				Desired:  setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended),
			},
			want: Applicable(),
		},
		{
			name: "default setup state mismatch to not configure is applicable",
			in: reconciledSetting{
				Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Result: Mismatch,
				Observed: github.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupConfigured)),
				Desired:  setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured),
			},
			want: Applicable(),
		},
		{
			name:     "approval_policy not comparable because the repository is private is not applicable even if the plan enables actions",
			in:       notComparable(setting.ForkPullRequestApproval, github.UnavailablePrivateRepository),
			settings: []reconciledSetting{enablesActions, notComparable(setting.ForkPullRequestApproval, github.UnavailablePrivateRepository)},
			want:     NotApplicable(NotApplicablePrivateRepository),
		},
		{
			name:     "private fork pull request workflows not comparable because the repository is public is not applicable even if the plan enables actions",
			in:       notComparable(setting.PrivateForkPullRequestWorkflows, github.UnavailablePublicRepository),
			settings: []reconciledSetting{enablesActions, notComparable(setting.PrivateForkPullRequestWorkflows, github.UnavailablePublicRepository)},
			want:     NotApplicable(NotApplicablePublicRepository),
		},
		{
			name:     "mode of an absent environment created in the same plan is applicable",
			in:       environmentPolicy(production, github.UnavailableEnvironmentAbsent),
			settings: []reconciledSetting{creation(production), environmentPolicy(production, github.UnavailableEnvironmentAbsent)},
			want:     Applicable(),
		},
		{
			name:     "variable of an absent environment created in the same plan is applicable",
			in:       environmentVariable(production, github.UnavailableEnvironmentAbsent),
			settings: []reconciledSetting{creation(production), environmentVariable(production, github.UnavailableEnvironmentAbsent)},
			want:     Applicable(),
		},
		{
			name:     "variable of an environment whose existence cannot be determined is not applicable",
			in:       environmentVariable(production, github.UnavailableExistenceUnknown),
			settings: []reconciledSetting{existenceUnknownEnvironment, environmentVariable(production, github.UnavailableExistenceUnknown)},
			want:     NotApplicable(NotApplicableExistenceUnknown),
		},
		{
			name: "allowed_actions not comparable because of an unknown value is not applicable",
			in:   notComparable(setting.AllowedActions, github.UnavailableUnknownValue),
			want: NotApplicable(NotApplicableUnknownValue),
		},
		{
			name: "default setup state not comparable because the value was not returned is not applicable",
			in:   notComparable(setting.DefaultSetupState, github.UnavailableNotReturned),
			want: NotApplicable(NotApplicableNotReturned),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := tc.settings
			if settings == nil {
				settings = []reconciledSetting{tc.in}
			}
			got, _ := judge(tc.in, settings, github.ObservationResult{}).Applicability()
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
		{name: "allowed_actions not comparable for a reason other than disabled actions panics", in: notComparable(setting.AllowedActions, github.UnavailableNotInUse)},
		{name: "not comparable setting without a fetch condition panics", in: notComparable(setting.AllowAutoMerge, github.UnavailableActionsDisabled)},
		{name: "sha_pinning_required not comparable for a reason other than disabled actions panics", in: notComparable(setting.SHAPinningRequired, github.UnavailableNotInUse)},
		{name: "access_level not comparable for a reason other than a public repository panics", in: notComparable(setting.ActionsAccessLevel, github.UnavailableActionsDisabled)},
		{name: "setting other than access_level not comparable because the repository is public panics", in: notComparable(setting.AllowAutoMerge, github.UnavailablePublicRepository)},
		{name: "approval_policy not comparable for a reason other than a private repository panics", in: notComparable(setting.ForkPullRequestApproval, github.UnavailablePublicRepository)},
		{name: "private fork pull request workflows not comparable for a reason other than a public repository panics", in: notComparable(setting.PrivateForkPullRequestWorkflows, github.UnavailablePrivateRepository)},
		{
			name:     "mode of an absent environment without its creation in the plan panics",
			in:       environmentPolicy(production, github.UnavailableEnvironmentAbsent),
			settings: []reconciledSetting{creation(staging), environmentPolicy(production, github.UnavailableEnvironmentAbsent)},
		},
		{
			name:     "variable of an absent environment without its creation in the plan panics",
			in:       environmentVariable(production, github.UnavailableEnvironmentAbsent),
			settings: []reconciledSetting{creation(staging), environmentVariable(production, github.UnavailableEnvironmentAbsent)},
		},
		{name: "repository setting not comparable because an environment is absent panics", in: notComparable(setting.AllowAutoMerge, github.UnavailableEnvironmentAbsent)},
		{name: "setting other than those available only on public repositories not comparable because the repository is private panics", in: notComparable(setting.AllowAutoMerge, github.UnavailablePrivateRepository)},
		{name: "secret scanning not comparable for a reason other than a private repository panics", in: notComparable(setting.SecretScanningEnabled, github.UnavailablePublicRepository)},
		{name: "private_vulnerability_reporting not comparable for a reason other than a private repository panics", in: notComparable(setting.PrivateVulnerabilityReportingEnabled, github.UnavailablePublicRepository)},
		{name: "default setup state not comparable for a reason other than a private repository panics", in: notComparable(setting.DefaultSetupState, github.UnavailableDefaultSetupNotConfigured)},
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
			_ = judge(tc.in, settings, github.ObservationResult{})
		})
	}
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
	uninterpreted := github.UninterpretedPart{Kind: github.UninterpretedProtectionRuleType, Name: "custom"}
	// deletion は、削除で失われるもの loss を持つ削除の変更予定
	deletion := func(loss *EnvironmentDeletionLoss) reconciledSetting {
		return reconciledSetting{Unit: unit, Observed: github.Observed(setting.Present()), Desired: setting.Absent(), Result: Mismatch, EnvironmentDeletionLoss: loss}
	}
	// unshowableDeletion は、失われる値を示せない理由 reason と解釈しなかったもの parts を持つ削除の変更予定
	unshowableDeletion := func(reason github.UnavailableReason, parts ...github.UninterpretedPart) reconciledSetting {
		s := deletion(nil)
		s.DeletedValueUnavailableReason, s.UninterpretedParts = reason, parts
		return s
	}
	withUnknownRule := github.Environment{ID: 7, Name: "production", DeploymentBranchPolicyMode: github.Observed(setting.DeploymentBranchPolicyAll), Protection: unprotected()}
	withUnknownRule.UninterpretedProtectionRules = []github.UninterpretedPart{uninterpreted}
	observed := github.ObservationResult{Environments: &github.Environments{Existing: []github.Environment{withUnknownRule}}}
	cases := []struct {
		name string
		in   reconciledSetting
		want Applicability
	}{
		{name: "deletion that can show what it loses is applicable", in: deletion(&EnvironmentDeletionLoss{}), want: Applicable()},
		{
			name: "deletion without the loss with uninterpreted parts is not applicable because of the uninterpreted parts",
			in:   unshowableDeletion(github.UnavailableUninterpretedParts, uninterpreted), want: NotApplicableUninterpreted([]github.UninterpretedPart{uninterpreted}),
		},
		{
			name: "deletion without the loss because of an unknown value is not applicable because of the unknown value",
			in:   unshowableDeletion(github.UnavailableUnknownValue), want: NotApplicable(NotApplicableUnknownValue),
		},
		{
			name: "deletion without the loss because a value was not returned is not applicable because the value was not returned",
			in:   unshowableDeletion(github.UnavailableNotReturned), want: NotApplicable(NotApplicableNotReturned),
		},
		{
			name: "creation without the loss is applicable",
			in:   reconciledSetting{Unit: unit, Observed: github.Observed(setting.Absent()), Desired: setting.Present(), Result: Mismatch},
			want: Applicable(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, _ := judge(tc.in, []reconciledSetting{tc.in}, observed).Applicability(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}

	// 失われる値の観測が作らない理由を、別の理由の文言で示さない
	t.Run("deletion without the loss for a reason the observation does not make panics", func(t *testing.T) {
		in := unshowableDeletion(github.UnavailableEnvironmentAbsent)
		defer func() {
			if recover() == nil {
				t.Error("judge() did not panic")
			}
		}()
		judge(in, []reconciledSetting{in}, observed)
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
	observedWith := func(protection github.EnvironmentProtection) github.ObservationResult {
		return github.ObservationResult{Environments: &github.Environments{Existing: []github.Environment{{ID: 7, Name: "production", Protection: protection}}}}
	}
	noRule := observedWith(unprotected())
	withReviewer := observedWith(protectedByRule(setting.RequiredReviewers{Reviewers: []setting.Reviewer{user1}}, true))
	ruleWithoutReviewers := observedWith(protectedByRule(setting.RequiredReviewers{Reviewers: []setting.Reviewer{}}, true))
	unknownReviewers := observedWith(github.EnvironmentProtection{
		WaitTimer: github.Observed(0), ReviewerSet: github.Unavailable[setting.ReviewerSet](github.UnavailableUnknownValue), PreventSelfReview: github.Observed(false),
	})
	reviewersNotReturned := observedWith(github.EnvironmentProtection{
		WaitTimer: github.Observed(0), ReviewerSet: github.Unavailable[setting.ReviewerSet](github.UnavailableNotReturned), PreventSelfReview: github.Observed(false),
	})
	absent := github.ObservationResult{Environments: &github.Environments{}}
	prevent := func(observed github.ObservationResult, desired bool) reconciledSetting {
		return newReconciledSetting(preventUnit, observed.Setting(preventUnit), setting.BoolValue(desired))
	}
	reviewers := func(observed github.ObservationResult, desired ...setting.Reviewer) reconciledSetting {
		return newReconciledSetting(reviewersUnit, observed.Setting(reviewersUnit), setting.ReviewerSetValue(setting.ReviewerSetOf(desired)))
	}
	creation := reconciledSetting{Unit: setting.EnvironmentUnit(production), Observed: github.Observed(setting.Absent()), Desired: setting.Present(), Result: Mismatch}
	notApplicable := NotApplicable(NotApplicableNoReviewers)
	cases := []struct {
		name     string
		observed github.ObservationResult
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
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := append([]reconciledSetting{tc.in}, tc.others...)
			if got, _ := judge(tc.in, settings, tc.observed).Applicability(); !reflect.DeepEqual(got, tc.want) {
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
		return newReconciledSetting(unit, github.Observed(observed), desired)
	}
	notComparable := func(reason github.UnavailableReason) reconciledSetting {
		return newReconciledSetting(unit, github.Unavailable[setting.Value](reason), desired)
	}
	statusChecksPlan := func(observed, declared setting.Ruleset) reconciledSetting {
		return newReconciledSetting(unit, github.Observed(setting.RulesetValue(observed)), setting.RulesetValue(declared))
	}
	absentDeclared := func(observed github.SettingObservation[setting.Value]) reconciledSetting {
		return newReconciledSetting(unit, observed, setting.Absent())
	}
	// withParts は、照合が値の解釈しなかったもの parts を入れた s を返す
	parts := []github.UninterpretedPart{{Kind: github.UninterpretedRuleType, Name: "workflows"}}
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
		{name: "ruleset not comparable because the repository is private is not applicable", in: notComparable(github.UnavailablePrivateRepository), want: NotApplicable(NotApplicablePrivateRepository)},
		{name: "ruleset whose existence cannot be determined is not applicable", in: notComparable(github.UnavailableExistenceUnknown), want: NotApplicable(NotApplicableExistenceUnknown)},
		{name: "ruleset with uninterpreted parts is not applicable", in: withParts(notComparable(github.UnavailableUninterpretedParts)), want: NotApplicableUninterpreted(parts)},
		{
			name: "value change of an observed ruleset is applicable",
			in:   statusChecksPlan(statusChecksRuleset(false, true), statusChecksRuleset(false, false)),
			want: Applicable(),
		},
		{name: "deletion of an observed ruleset is applicable", in: absentDeclared(github.Observed(setting.RulesetValue(statusChecksRuleset(false, true)))), want: Applicable()},
		{name: "declared absence not comparable because of uninterpreted parts is not applicable", in: withParts(absentDeclared(github.Unavailable[setting.Value](github.UnavailableUninterpretedParts))), want: NotApplicableUninterpreted(parts)},
		{name: "declared absence not comparable because the name cannot be determined is not applicable", in: absentDeclared(github.Unavailable[setting.Value](github.UnavailableExistenceUnknown)), want: NotApplicable(NotApplicableExistenceUnknown)},
		{name: "declared absence not comparable because the repository is private is not applicable", in: absentDeclared(github.Unavailable[setting.Value](github.UnavailablePrivateRepository)), want: NotApplicable(NotApplicablePrivateRepository)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, _ := judge(tc.in, []reconciledSetting{tc.in}, github.ObservationResult{}).Applicability(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}

	// 遷移表にない比較不能を適用可能として黙って通さない
	panics := []struct {
		name string
		in   reconciledSetting
	}{
		{name: "ruleset not comparable because actions is disabled panics", in: notComparable(github.UnavailableActionsDisabled)},
		{name: "repository setting not comparable because of uninterpreted parts panics", in: newReconciledSetting(setting.RepositorySettingUnit(setting.AllowAutoMerge), github.Unavailable[setting.Value](github.UnavailableUninterpretedParts), setting.BoolValue(true))},
		{name: "repository setting not comparable because a name cannot be compared panics", in: newReconciledSetting(setting.RepositorySettingUnit(setting.AllowAutoMerge), github.Unavailable[setting.Value](github.UnavailableExistenceUnknown), setting.BoolValue(true))},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("judge() did not panic")
				}
			}()
			_ = judge(tc.in, []reconciledSetting{tc.in}, github.ObservationResult{})
		})
	}
}

//trace:checks FR-006 INV-001
func TestJudgeApplicability_DependabotSecurityUpdates(t *testing.T) {
	updatesPlan := func(observed setting.DependabotSecurityUpdatesState, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), github.Observed(setting.DependabotSecurityUpdatesValue(observed)), setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesStateOf(desired)))
	}
	alertsPlan := func(observed, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.DependabotAlerts), github.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	observation := func(alerts bool, updates setting.DependabotSecurityUpdatesState) github.ObservationResult {
		return github.ObservationResult{Dependabot: &github.Dependabot{Alerts: alerts, SecurityUpdates: github.Observed(updates)}}
	}
	unknownUpdates := github.ObservationResult{Dependabot: &github.Dependabot{Alerts: true, SecurityUpdates: github.Unavailable[setting.DependabotSecurityUpdatesState](github.UnavailableUnknownValue)}}
	cases := []struct {
		name     string
		in       reconciledSetting
		alerts   []reconciledSetting
		observed github.ObservationResult
		want     Applicability
	}{
		{
			name:     "an unknown value with alerts enabled is not applicable because of the unknown value",
			in:       newReconciledSetting(setting.RepositorySettingUnit(setting.DependabotSecurityUpdates), github.Unavailable[setting.Value](github.UnavailableUnknownValue), setting.DependabotSecurityUpdatesValue(setting.DependabotSecurityUpdatesDisabled)),
			observed: unknownUpdates,
			want:     NotApplicable(NotApplicableUnknownValue),
		},
		{
			name:     "enabling with alerts enabled and undeclared is applicable",
			in:       updatesPlan(setting.DependabotSecurityUpdatesDisabled, true),
			observed: observation(true, setting.DependabotSecurityUpdatesDisabled),
			want:     Applicable(),
		},
		{
			name:     "disabling with alerts enabled and to be disabled is applicable",
			in:       updatesPlan(setting.DependabotSecurityUpdatesEnabled, false),
			alerts:   []reconciledSetting{alertsPlan(true, false)},
			observed: observation(true, setting.DependabotSecurityUpdatesEnabled),
			want:     Applicable(),
		},
		{
			name:     "enabling with alerts disabled and declared true is applicable",
			in:       updatesPlan(setting.DependabotSecurityUpdatesDisabled, true),
			alerts:   []reconciledSetting{alertsPlan(false, true)},
			observed: observation(false, setting.DependabotSecurityUpdatesDisabled),
			want:     Applicable(),
		},
		{
			name:     "enabling with alerts disabled and undeclared is not applicable because alerts are disabled",
			in:       updatesPlan(setting.DependabotSecurityUpdatesDisabled, true),
			observed: observation(false, setting.DependabotSecurityUpdatesDisabled),
			want:     NotApplicable(NotApplicableDependabotAlertsDisabled),
		},
		{
			name:     "disabling with alerts disabled and undeclared is not applicable because GitHub rejects it too",
			in:       updatesPlan(setting.DependabotSecurityUpdatesEnabled, false),
			observed: observation(false, setting.DependabotSecurityUpdatesEnabled),
			want:     NotApplicable(NotApplicableDependabotAlertsDisabled),
		},
		{
			name:     "disabling with alerts disabled and declared false is not applicable",
			in:       updatesPlan(setting.DependabotSecurityUpdatesEnabled, false),
			alerts:   []reconciledSetting{alertsPlan(false, false)},
			observed: observation(false, setting.DependabotSecurityUpdatesEnabled),
			want:     NotApplicable(NotApplicableDependabotAlertsDisabled),
		},
		{
			name:     "alerts mismatch is applicable",
			in:       alertsPlan(true, false),
			observed: observation(true, setting.DependabotSecurityUpdatesEnabled),
			want:     Applicable(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := slices.Concat(tc.alerts, []reconciledSetting{tc.in})
			got, _ := judge(tc.in, settings, tc.observed).Applicability()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-006 INV-001
func TestJudgeApplicability_RepositoryPushProtection(t *testing.T) {
	boolPlan := func(key setting.Key, observed, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(key), github.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	observation := func(enabled, pushProtection bool) github.ObservationResult {
		return github.ObservationResult{SecretScanning: &github.SecretScanning{Enabled: github.Observed(enabled), PushProtection: github.Observed(pushProtection)}}
	}
	secretScanningUnknown := func(pushProtection bool) github.ObservationResult {
		return github.ObservationResult{SecretScanning: &github.SecretScanning{
			Enabled: github.Unavailable[bool](github.UnavailableUnknownValue), PushProtection: github.Observed(pushProtection),
		}}
	}
	secretScanningNotReturned := func(pushProtection bool) github.ObservationResult {
		return github.ObservationResult{SecretScanning: &github.SecretScanning{
			Enabled: github.Unavailable[bool](github.UnavailableNotReturned), PushProtection: github.Observed(pushProtection),
		}}
	}
	unknownSecretScanningPlan := func(desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.SecretScanningEnabled), github.Unavailable[setting.Value](github.UnavailableUnknownValue), setting.BoolValue(desired))
	}
	cases := []struct {
		name           string
		in             reconciledSetting
		secretScanning []reconciledSetting
		observed       github.ObservationResult
		want           Applicability
	}{
		{
			name:     "enabling with secret scanning enabled and undeclared is applicable",
			in:       boolPlan(setting.RepositoryPushProtection, false, true),
			observed: observation(true, false),
			want:     Applicable(),
		},
		{
			name:           "enabling with secret scanning disabled and declared true is applicable",
			in:             boolPlan(setting.RepositoryPushProtection, false, true),
			secretScanning: []reconciledSetting{boolPlan(setting.SecretScanningEnabled, false, true)},
			observed:       observation(false, false),
			want:           Applicable(),
		},
		{
			name:     "enabling with secret scanning disabled and undeclared is not applicable because GitHub does not apply it",
			in:       boolPlan(setting.RepositoryPushProtection, false, true),
			observed: observation(false, false),
			want:     NotApplicable(NotApplicableSecretScanningDisabled),
		},
		{
			name:     "disabling with secret scanning disabled and undeclared is applicable because only enabling is not applied",
			in:       boolPlan(setting.RepositoryPushProtection, true, false),
			observed: observation(false, true),
			want:     Applicable(),
		},
		{
			name:     "secret scanning mismatch is applicable",
			in:       boolPlan(setting.SecretScanningEnabled, true, false),
			observed: observation(true, true),
			want:     Applicable(),
		},
		{
			name:     "enabling with secret scanning of an unknown value and undeclared is not applicable because reco cannot confirm it is enabled",
			in:       boolPlan(setting.RepositoryPushProtection, false, true),
			observed: secretScanningUnknown(false),
			want:     NotApplicable(NotApplicableSecretScanningUnknown),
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
			want:     NotApplicable(NotApplicableSecretScanningNotReturned),
		},
		{
			name: "disabling secret scanning with push protection of an unknown value is applicable",
			in:   boolPlan(setting.SecretScanningEnabled, true, false),
			observed: github.ObservationResult{SecretScanning: &github.SecretScanning{
				Enabled: github.Observed(true), PushProtection: github.Unavailable[bool](github.UnavailableUnknownValue),
			}},
			want: Applicable(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := slices.Concat(tc.secretScanning, []reconciledSetting{tc.in})
			got, _ := judge(tc.in, settings, tc.observed).Applicability()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}

	// push protection を観測できたリポジトリの取得が作らない理由を、別の理由の文言で示さない
	t.Run("enabling with secret scanning unavailable for a reason the observation does not make panics", func(t *testing.T) {
		in := boolPlan(setting.RepositoryPushProtection, false, true)
		observed := github.ObservationResult{SecretScanning: &github.SecretScanning{
			Enabled: github.Unavailable[bool](github.UnavailablePrivateRepository), PushProtection: github.Observed(false),
		}}
		defer func() {
			if recover() == nil {
				t.Error("judge() did not panic")
			}
		}()
		judge(in, []reconciledSetting{in}, observed)
	})
}

func TestExpectsActionsEnabled(t *testing.T) {
	reconciled := func(key setting.Key, desired setting.Value, result ReconciliationResult) reconciledSetting {
		return reconciledSetting{Unit: setting.RepositorySettingUnit(key), Desired: desired, Result: result}
	}
	cases := []struct {
		name     string
		settings []reconciledSetting
		want     bool
	}{
		{name: "general settings alone do not expect actions enabled", settings: []reconciledSetting{reconciled(setting.AllowAutoMerge, setting.BoolValue(true), Mismatch)}, want: false},
		{name: "matched allowed_actions expects actions enabled", settings: []reconciledSetting{reconciled(setting.AllowedActions, setting.AllowedActionsPolicyValue(setting.AllowedActionsAll), Match)}, want: true},
		{name: "enabled declared true expects actions enabled", settings: []reconciledSetting{reconciled(setting.ActionsEnabled, setting.BoolValue(true), Match)}, want: true},
		{name: "enabled declared false does not expect actions enabled", settings: []reconciledSetting{reconciled(setting.ActionsEnabled, setting.BoolValue(false), Mismatch)}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := expectsActionsEnabled(tc.settings); got != tc.want {
				t.Errorf("expectsActionsEnabled() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestJudgeApplicability_EnablingActionsWithDefaultSetupState は、公開リポジトリで Actions を有効にする変更予定を、
// 同じリポジトリが Default setup の未構成を宣言するときだけ適用不能にすることを確かめる (Actions の設計の適用可能性と副作用)。
//
//trace:checks FR-006 INV-001
func TestJudgeApplicability_EnablingActionsWithDefaultSetupState(t *testing.T) {
	actionsDisabled := github.Unavailable[setting.Value](github.UnavailableActionsDisabled)
	reenabling := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: github.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch}
	enablingPolicy := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: actionsDisabled, Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected), Result: NotComparable,
	}
	selectedActions := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.SelectedActions), Observed: actionsDisabled, Desired: setting.SelectedActionsCriteriaValue(setting.SelectedActionsCriteria{GitHubOwnedAllowed: true}), Result: NotComparable,
	}
	policyMismatch := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: github.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)),
		Desired: setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly), Result: Mismatch,
	}
	notConfiguredValue := setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)
	declaredState := func(desired setting.CodeScanningDefaultSetupState) reconciledSetting {
		result := Mismatch
		if desired == setting.CodeScanningDefaultSetupNotConfigured {
			result = Match
		}
		return reconciledSetting{
			Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: github.Observed(notConfiguredValue), Desired: setting.CodeScanningDefaultSetupStateValue(desired), Result: result,
		}
	}
	privateState := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: github.Unavailable[setting.Value](github.UnavailablePrivateRepository), Desired: notConfiguredValue, Result: NotComparable,
	}
	observedState := func(state github.SettingObservation[setting.CodeScanningDefaultSetupState]) github.ObservationResult {
		return github.ObservationResult{CodeScanningDefaultSetup: &github.CodeScanningDefaultSetup{State: state}}
	}
	notReturnedState := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: github.Unavailable[setting.Value](github.UnavailableNotReturned), Desired: notConfiguredValue, Result: NotComparable,
	}
	public := observedState(github.Observed(setting.CodeScanningDefaultSetupNotConfigured))
	private := observedState(github.Unavailable[setting.CodeScanningDefaultSetupState](github.UnavailablePrivateRepository))
	stateNotReturned := observedState(github.Unavailable[setting.CodeScanningDefaultSetupState](github.UnavailableNotReturned))
	cases := []struct {
		name string
		in   reconciledSetting
		// others は、in と同じリポジトリの計画に並ぶ、in 以外の照合した管理設定。
		others   []reconciledSetting
		observed github.ObservationResult
		want     Applicability
	}{
		{
			name: "reenabling actions with state not-configured on a public repository is not applicable", in: reenabling,
			others: []reconciledSetting{declaredState(setting.CodeScanningDefaultSetupNotConfigured)}, observed: public,
			want: NotApplicable(NotApplicableDefaultSetupResumable),
		},
		{
			name: "policy enabling actions with state not-configured on a public repository is not applicable", in: enablingPolicy,
			others: []reconciledSetting{selectedActions, declaredState(setting.CodeScanningDefaultSetupNotConfigured)}, observed: public,
			want: NotApplicable(NotApplicableDefaultSetupResumable),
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
			want: NotApplicable(NotApplicableDefaultSetupResumable),
		},
		{
			name: "policy change on enabled actions with state not-configured is applicable", in: policyMismatch,
			others: []reconciledSetting{declaredState(setting.CodeScanningDefaultSetupNotConfigured)}, observed: public,
			want: Applicable(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := judge(tc.in, append([]reconciledSetting{tc.in}, tc.others...), tc.observed).Applicability()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-006 INV-001
func TestJudgeApplicability_MergeMethods(t *testing.T) {
	disableSquash := newReconciledSetting(setting.RepositorySettingUnit(setting.AllowSquashMerge), github.Observed(setting.BoolValue(true)), setting.BoolValue(false))
	cases := []struct {
		name     string
		observed github.ObservationResult
		want     Applicability
	}{
		{
			name:     "disabling with another merge method left enabled is applicable",
			observed: github.ObservationResult{General: github.General{AllowSquashMerge: true, AllowRebaseMerge: true}},
			want:     Applicable(),
		},
		{
			name:     "disabling the last enabled merge method is not applicable",
			observed: github.ObservationResult{General: github.General{AllowSquashMerge: true}},
			want:     NotApplicable(NotApplicableNoMergeMethodEnabled, setting.AllowMergeCommit, setting.AllowRebaseMerge),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := judge(disableSquash, []reconciledSetting{disableSquash}, tc.observed).Applicability()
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
	current := setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitleCommitOrPRTitle, Message: setting.SquashMergeCommitMessageCommitMessages}
	declared := setting.SquashMergeCommitDefault{Title: setting.SquashMergeCommitTitlePRTitle, Message: setting.SquashMergeCommitMessagePRBody}
	squashPlan := func(observed, desired setting.SquashMergeCommitDefault) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(setting.SquashMergeCommit), github.Observed(setting.SquashMergeCommitDefaultValue(observed)), setting.SquashMergeCommitDefaultValue(desired))
	}
	mergeCommitPlan := newReconciledSetting(setting.RepositorySettingUnit(setting.MergeCommit),
		github.Observed(setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitleMergeMessage, Message: setting.MergeCommitMessagePRTitle})),
		setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}))
	methodPlan := func(key setting.Key, observed, desired bool) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(key), github.Observed(setting.BoolValue(observed)), setting.BoolValue(desired))
	}
	cases := []struct {
		name     string
		in       reconciledSetting
		methods  []reconciledSetting
		observed github.General
		want     Applicability
	}{
		{
			name:     "mismatch with squash merge enabled and undeclared is applicable",
			in:       squashPlan(current, declared),
			observed: github.General{AllowSquashMerge: true},
			want:     Applicable(),
		},
		{
			name:     "mismatch with squash merge enabled and to be disabled is applicable",
			in:       squashPlan(current, declared),
			methods:  []reconciledSetting{methodPlan(setting.AllowSquashMerge, true, false)},
			observed: github.General{AllowSquashMerge: true, AllowMergeCommit: true},
			want:     Applicable(),
		},
		{
			name:     "mismatch with squash merge disabled and to be enabled is applicable",
			in:       squashPlan(current, declared),
			methods:  []reconciledSetting{methodPlan(setting.AllowSquashMerge, false, true)},
			observed: github.General{AllowMergeCommit: true},
			want:     Applicable(),
		},
		{
			name:     "mismatch with squash merge disabled and undeclared is not applicable because the merge method is disabled",
			in:       squashPlan(current, declared),
			observed: github.General{AllowMergeCommit: true},
			want:     NotApplicable(NotApplicableMergeMethodDisabled),
		},
		{
			name:     "mismatch with squash merge disabled and declared false is not applicable",
			in:       squashPlan(current, declared),
			methods:  []reconciledSetting{methodPlan(setting.AllowSquashMerge, false, false)},
			observed: github.General{AllowMergeCommit: true},
			want:     NotApplicable(NotApplicableMergeMethodDisabled),
		},
		{
			name:     "merge commit mismatch with merge commit disabled and squash merge enabled is not applicable",
			in:       mergeCommitPlan,
			observed: github.General{AllowSquashMerge: true},
			want:     NotApplicable(NotApplicableMergeMethodDisabled),
		},
		{
			name:     "not comparable because of an unknown value is not applicable",
			in:       newReconciledSetting(setting.RepositorySettingUnit(setting.MergeCommit), github.Unavailable[setting.Value](github.UnavailableUnknownValue), mergeCommitPlan.Desired),
			observed: github.General{AllowMergeCommit: true},
			want:     NotApplicable(NotApplicableUnknownValue),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := slices.Concat(tc.methods, []reconciledSetting{tc.in})
			got, _ := judge(tc.in, settings, github.ObservationResult{General: tc.observed}).Applicability()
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
		in := newReconciledSetting(setting.RepositorySettingUnit(setting.MergeCommit), github.Unavailable[setting.Value](github.UnavailablePrivateRepository),
			setting.MergeCommitDefaultValue(setting.MergeCommitDefault{Title: setting.MergeCommitTitlePRTitle, Message: setting.MergeCommitMessagePRBody}))
		judge(in, []reconciledSetting{in}, github.ObservationResult{})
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
			in:   newReconciledSetting(setting.RepositorySettingUnit(setting.HasWiki), github.Observed(setting.BoolValue(false)), setting.BoolValue(true)),
			want: Applicable(),
		},
		{
			name: "web_commit_signoff_required mismatch is applicable",
			in:   newReconciledSetting(setting.RepositorySettingUnit(setting.WebCommitSignoffRequired), github.Observed(setting.BoolValue(false)), setting.BoolValue(true)),
			want: Applicable(),
		},
		{
			name: "web_commit_signoff_required not comparable because the value was not returned is not applicable",
			in:   newReconciledSetting(setting.RepositorySettingUnit(setting.WebCommitSignoffRequired), github.Unavailable[setting.Value](github.UnavailableNotReturned), setting.BoolValue(false)),
			want: NotApplicable(NotApplicableNotReturned),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := judge(tc.in, []reconciledSetting{tc.in}, github.ObservationResult{}).Applicability()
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
			in:   newReconciledSetting(setting.RepositorySettingUnit(setting.WebCommitSignoffRequired), github.Unavailable[setting.Value](github.UnavailablePublicRepository), setting.BoolValue(true)),
		},
	}
	for _, tc := range panics {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("judge() did not panic")
				}
			}()
			judge(tc.in, []reconciledSetting{tc.in}, github.ObservationResult{})
		})
	}
}

// TestJudgeApplicability_DefaultBranch は、宣言したブランチが計画時に存在しないと観測したデフォルトブランチの変更予定を適用不能にすることを確かめる。
//
//trace:checks FR-006
func TestJudgeApplicability_DefaultBranch(t *testing.T) {
	reconciled := newReconciledSetting(setting.RepositorySettingUnit(setting.DefaultBranch), github.Observed(setting.DefaultBranchValue("main")), setting.DefaultBranchValue("develop"))
	cases := []struct {
		name   string
		exists bool
		want   Applicability
	}{
		{name: "default branch mismatch with the declared branch existing is applicable", exists: true, want: Applicable()},
		{name: "default branch mismatch with the declared branch absent is not applicable", exists: false, want: NotApplicable(NotApplicableDeclaredBranchAbsent)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observed := github.ObservationResult{NamedBranch: &github.BranchExistence{Name: "develop", Exists: tc.exists}}
			if got, _ := judge(reconciled, []reconciledSetting{reconciled}, observed).Applicability(); !reflect.DeepEqual(got, tc.want) {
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
			reconciled := newReconciledSetting(setting.RepositorySettingUnit(setting.RetentionDays), github.Observed(setting.RetentionDaysValue(tc.observed)), setting.RetentionDaysValue(tc.desired))
			observed := github.ObservationResult{Retention: &github.Retention{Days: tc.observed, MaximumAllowedDays: tc.maximum}}
			if got, _ := judge(reconciled, []reconciledSetting{reconciled}, observed).Applicability(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}

	// 上限があとから下がったときに生じる状況で、reco が送る更新がない
	t.Run("matching days over the maximum is not judged", func(t *testing.T) {
		reconciled := newReconciledSetting(setting.RepositorySettingUnit(setting.RetentionDays), github.Observed(setting.RetentionDaysValue(120)), setting.RetentionDaysValue(120))
		observed := github.ObservationResult{Retention: &github.Retention{Days: 120, MaximumAllowedDays: 90}}
		if got, ok := judge(reconciled, []reconciledSetting{reconciled}, observed).Applicability(); ok {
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
		return newReconciledSetting(unit, github.Observed(setting.Absent()), desired)
	}
	valueChange := func(desired setting.Value) reconciledSetting {
		return newReconciledSetting(unit, github.Observed(setting.RulesetValue(protectRuleset())), desired)
	}
	environmentPlan := func(name string, observed, desired setting.Value) reconciledSetting {
		return newReconciledSetting(setting.EnvironmentUnit(mustEnvironmentName(t, name)), github.Observed(observed), desired)
	}
	observed := github.ObservationResult{Environments: &github.Environments{Existing: []github.Environment{
		{ID: 1, Name: "staging", Protection: unprotected()}, {ID: 2, Name: "Legacy", Protection: unprotected()},
	}}}
	cases := []struct {
		name string
		in   reconciledSetting
		// others は、in と同じリポジトリの計画に並ぶ、in のほかの照合した管理設定。
		others []reconciledSetting
		want   Applicability
	}{
		{name: "creation requiring an observed environment is applicable", in: creation(requiring("staging")), want: Applicable()},
		{name: "creation requiring no environment is applicable", in: creation(requiring()), want: Applicable()},
		{name: "creation requiring a name differing in letter case from an observed environment is not applicable", in: creation(requiring("Staging")), want: NotApplicableEnvironmentsAbsent([]string{"Staging"})},
		{
			name: "value change lists every absent environment in the declared order", in: valueChange(requiring("qa", "staging", "development")),
			want: NotApplicableEnvironmentsAbsent([]string{"qa", "development"}),
		},
		{
			name: "environment created by the same plan exists at the update", in: creation(requiring("production")),
			others: []reconciledSetting{environmentPlan("production", setting.Absent(), setting.Present())}, want: Applicable(),
		},
		{
			name: "environment created by the same plan exists only in its declared spelling", in: creation(requiring("production")),
			others: []reconciledSetting{environmentPlan("Production", setting.Absent(), setting.Present())}, want: NotApplicableEnvironmentsAbsent([]string{"production"}),
		},
		{
			// 既存の Legacy と大文字小文字だけが違う宣言は作成にならず、GitHub 上の綴りは Legacy のまま
			name: "environment declared in another letter case keeps the observed spelling", in: creation(requiring("legacy")),
			others: []reconciledSetting{environmentPlan("legacy", setting.Present(), setting.Present())}, want: NotApplicableEnvironmentsAbsent([]string{"legacy"}),
		},
		{
			name: "environment deleted by the same plan does not exist at the update", in: valueChange(requiring("Legacy")),
			others: []reconciledSetting{environmentPlan("legacy", setting.Present(), setting.Absent())}, want: NotApplicableEnvironmentsAbsent([]string{"Legacy"}),
		},
		{
			name: "deletion of a ruleset requiring an absent environment is applicable",
			in:   newReconciledSetting(unit, github.Observed(requiring("qa")), setting.Absent()), want: Applicable(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := append(slices.Clone(tc.others), tc.in)
			if got, _ := judge(tc.in, settings, observed).Applicability(); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("judge().Applicability() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestNotApplicable_PanicsOnInconsistentReason(t *testing.T) {
	cases := []struct {
		name      string
		reason    NotApplicableReason
		unmanaged []setting.Key
	}{
		{name: "missing reason", reason: 0},
		{name: "no merge method enabled without merge methods left disabled", reason: NotApplicableNoMergeMethodEnabled},
		{name: "reason without unmanaged settings given unmanaged settings", reason: NotApplicablePublicRepository, unmanaged: []setting.Key{setting.AllowRebaseMerge}},
		{name: "above the maximum allowed must be built with NotApplicableAboveMaximum", reason: NotApplicableAboveMaximumAllowed},
		{name: "deployment environments absent must be built with NotApplicableEnvironmentsAbsent", reason: NotApplicableDeploymentEnvironmentsAbsent},
		{name: "uninterpreted parts must be built with NotApplicableUninterpreted", reason: NotApplicableUninterpretedParts},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("NotApplicable() did not panic")
				}
			}()
			_ = NotApplicable(tc.reason, tc.unmanaged...)
		})
	}
}

func TestNotApplicableEnvironmentsAbsent_PanicsWithoutEnvironments(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("NotApplicableEnvironmentsAbsent() did not panic")
		}
	}()
	_ = NotApplicableEnvironmentsAbsent(nil)
}

func TestNotApplicableUninterpreted_PanicsWithoutParts(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("NotApplicableUninterpreted() did not panic")
		}
	}()
	_ = NotApplicableUninterpreted(nil)
}

func TestApplicability(t *testing.T) {
	parts := []github.UninterpretedPart{{Kind: github.UninterpretedRuleType, Name: "workflows"}}
	cases := []struct {
		name             string
		in               Applicability
		wantApplicable   bool
		wantReason       NotApplicableReason
		wantUnmanaged    []setting.Key
		wantMaximum      int
		wantEnvironments []string
		wantParts        []github.UninterpretedPart
	}{
		{name: "zero value is not applicable and has no reason", in: Applicability{}},
		{name: "applicable has no reason", in: Applicable(), wantApplicable: true},
		{name: "not applicable has its reason", in: NotApplicable(NotApplicablePublicRepository), wantReason: NotApplicablePublicRepository},
		{
			name: "no merge method enabled has the merge methods left disabled", in: NotApplicable(NotApplicableNoMergeMethodEnabled, setting.AllowRebaseMerge),
			wantReason: NotApplicableNoMergeMethodEnabled, wantUnmanaged: []setting.Key{setting.AllowRebaseMerge},
		},
		{
			name: "above the maximum has the maximum", in: NotApplicableAboveMaximum(90),
			wantReason: NotApplicableAboveMaximumAllowed, wantMaximum: 90,
		},
		{
			name: "deployment environments absent has the environments", in: NotApplicableEnvironmentsAbsent([]string{"qa", "development"}),
			wantReason: NotApplicableDeploymentEnvironmentsAbsent, wantEnvironments: []string{"qa", "development"},
		},
		{
			name: "uninterpreted parts has the parts", in: NotApplicableUninterpreted(parts),
			wantReason: NotApplicableUninterpretedParts, wantParts: parts,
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
			if got := tc.in.UnmanagedSettings(); !slices.Equal(got, tc.wantUnmanaged) {
				t.Errorf("UnmanagedSettings() = %v, want %v", got, tc.wantUnmanaged)
			}
			if got := tc.in.MaximumAllowed(); got != tc.wantMaximum {
				t.Errorf("MaximumAllowed() = %d, want %d", got, tc.wantMaximum)
			}
			if got := tc.in.AbsentEnvironments(); !slices.Equal(got, tc.wantEnvironments) {
				t.Errorf("AbsentEnvironments() = %q, want %q", got, tc.wantEnvironments)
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
