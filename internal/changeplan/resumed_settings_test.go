package changeplan

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestResumedSettings は、設定の定義の事実から、Actions を有効にする変更予定に、必ず残る Actions の設定と、残っていれば戻る Default setup を添えることを確かめる
// (Actions の設計の適用可能性と副作用)。副作用は計画と同じく先に求めて渡す。
//
//trace:checks FR-007
func TestResumedSettings(t *testing.T) {
	enabled := func(observed, desired bool, result ReconciliationResult) reconciledSetting {
		return reconciledSetting{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(observed)), Desired: setting.BoolValue(desired), Result: result}
	}
	disabled := observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled))
	shaPinningRequired := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: disabled, Desired: setting.BoolValue(true), Result: NotComparable}
	localOnly := setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly)
	enablingPolicy := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: disabled, Desired: localOnly, Result: NotComparable}
	policyMismatch := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.AllowedActions), Observed: observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)), Desired: localOnly, Result: Mismatch,
	}
	declaredState := reconciledSetting{
		Unit: setting.RepositorySettingUnit(setting.DefaultSetupState), Observed: observation.Observed(setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured)),
		Desired: setting.CodeScanningDefaultSetupStateValue(setting.CodeScanningDefaultSetupNotConfigured), Result: Match,
	}
	public := observationtest.ResultOf(observationtest.ActionsDisabled(), observationtest.DefaultSetupNotConfigured())
	private := observationtest.ResultOf(observationtest.ActionsDisabled(), observationtest.DefaultSetupUnavailable(observation.RepositoryVisibility(repository.VisibilityPrivate)))
	kept := func(key setting.Key) ResumedSetting {
		return ResumedSetting{Setting: key, By: setting.ActionsEnabled, Certainty: ResumesWithKeptValue}
	}
	defaultSetup := ResumedSetting{Setting: setting.DefaultSetupState, By: setting.ActionsEnabled, Certainty: ResumesIfKept}
	cases := []struct {
		name       string
		reconciled reconciledSetting
		declared   []reconciledSetting
		observed   observation.Result
		want       []ResumedSetting
	}{
		{
			name: "reenabling actions alone resumes with the policy, the criteria, sha_pinning_required, and the default setup if kept", reconciled: enabled(false, true, Mismatch), observed: public,
			want: []ResumedSetting{kept(setting.AllowedActions), kept(setting.SelectedActions), kept(setting.SHAPinningRequired), defaultSetup},
		},
		{
			name: "reenabling actions with sha_pinning_required declared does not list it", reconciled: enabled(false, true, Mismatch), declared: []reconciledSetting{shaPinningRequired}, observed: public,
			want: []ResumedSetting{kept(setting.AllowedActions), kept(setting.SelectedActions), defaultSetup},
		},
		{
			name: "reenabling actions on a private repository does not resume the default setup", reconciled: enabled(false, true, Mismatch), observed: private,
			want: []ResumedSetting{kept(setting.AllowedActions), kept(setting.SelectedActions), kept(setting.SHAPinningRequired)},
		},
		{
			name: "reenabling actions with the default setup state declared does not resume it", reconciled: enabled(false, true, Mismatch), declared: []reconciledSetting{declaredState}, observed: public,
			want: []ResumedSetting{kept(setting.AllowedActions), kept(setting.SelectedActions), kept(setting.SHAPinningRequired)},
		},
		{
			name: "policy enabling actions resumes with sha_pinning_required only besides the default setup", reconciled: enablingPolicy, observed: public,
			want: []ResumedSetting{kept(setting.SHAPinningRequired), defaultSetup},
		},
		{
			name: "policy enabling actions with sha_pinning_required declared resumes only the default setup", reconciled: enablingPolicy, declared: []reconciledSetting{shaPinningRequired}, observed: public,
			want: []ResumedSetting{defaultSetup},
		},
		{name: "policy change on enabled actions has no resumed settings", reconciled: policyMismatch, observed: public},
		{name: "disabling actions has no resumed settings", reconciled: enabled(true, false, Mismatch), observed: public},
		{name: "enabled already true has no resumed settings", reconciled: enabled(true, true, Match), observed: public},
		{
			name:       "another setting from false to true has no resumed settings",
			reconciled: reconciledSetting{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch},
			observed:   public,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			settings := append([]reconciledSetting{tc.reconciled}, tc.declared...)
			effects, _ := sideEffects(tc.reconciled, tc.observed, settings, settingdef.All())
			if got := resumedSettings(tc.reconciled, settings, effects, tc.observed, settingdef.All()); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("resumedSettings() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestResumedSettings_Rules は、効力の再開の一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Issues が有効のあいだだけ Wiki と自動マージを (この並びの事実で) 観測でき、Wiki が有効のあいだだけ Projects を観測できる。
// Issues を無効にすると、GitHub は Wiki と自動マージの値を保ち、マージ後のブランチ削除の値を捨てる。
// Issues を無効にすると Private vulnerability reporting が無効になり、Issues を有効に戻すと残っていれば戻る。
// Pull Request の有効状態を無効にすると自動マージが無効になる (再開する設定を副作用として示した場合に使う)。
func TestResumedSettings_Rules(t *testing.T) {
	enabled := setting.BoolValue(true)
	required := settingdef.RequiresValue(enabled)
	definitions := settingdef.Definitions{
		UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{
			settingdef.KeptOutside(setting.HasWiki, setting.HasIssues, required),
			settingdef.KeptOutside(setting.AllowAutoMerge, setting.HasIssues, required),
			settingdef.DiscardedOutside(setting.HasProjects, setting.HasWiki, required, settingdef.SideEffectSelectedActionsDiscarded),
			settingdef.DiscardedOutside(setting.DeleteBranchOnMerge, setting.HasIssues, required, settingdef.SideEffectDefaultSetupLanguagesDiscarded),
		},
		ValueSideEffects: []settingdef.ValueSideEffect{
			settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.HasIssues, required, setting.PrivateVulnerabilityReportingEnabled, setting.BoolValue(false)).RestoredOnReturn(),
			settingdef.ValueChangedOutside(settingdef.SideEffectDependabotSecurityUpdatesDisabled, setting.HasPullRequests, required, setting.AllowAutoMerge, setting.BoolValue(false)),
		},
	}
	issues := newReconciledSetting(setting.RepositorySettingUnit(setting.HasIssues), observation.Observed(setting.BoolValue(false)), enabled)
	declared := func(key setting.Key) reconciledSetting {
		return newReconciledSetting(setting.RepositorySettingUnit(key), observation.Observed(enabled), enabled)
	}
	public := observationtest.ResultOf(observationtest.Setting(setting.PrivateVulnerabilityReportingEnabled, setting.BoolValue(false)))
	private := observationtest.ResultOf(observationtest.Unavailable(setting.PrivateVulnerabilityReportingEnabled, observation.RepositoryVisibility(repository.VisibilityPrivate)))
	kept := func(key setting.Key) ResumedSetting {
		return ResumedSetting{Setting: key, By: setting.HasIssues, Certainty: ResumesWithKeptValue}
	}
	reporting := ResumedSetting{Setting: setting.PrivateVulnerabilityReportingEnabled, By: setting.HasIssues, Certainty: ResumesIfKept}
	cases := []struct {
		name     string
		declared []reconciledSetting
		effects  []SideEffect
		observed observation.Result
		want     []ResumedSetting
	}{
		{
			// 捨てる形の条件の下位 (ブランチ削除) は再開しないが、保つ形の下位の下位 (Projects) は捨てる形でつながっても再開する
			name: "entering the upper setting resumes the kept lower settings and their lower settings in the order of the management units, then the restored setting", observed: public,
			want: []ResumedSetting{kept(setting.AllowAutoMerge), kept(setting.HasProjects), kept(setting.HasWiki), reporting},
		},
		{name: "declared setting is a managed setting, not a resumed one", declared: []reconciledSetting{declared(setting.HasWiki)}, observed: public, want: []ResumedSetting{kept(setting.AllowAutoMerge), kept(setting.HasProjects), reporting}},
		{
			name: "setting shown as a side effect is not resumed", effects: []SideEffect{{Kind: settingdef.SideEffectDependabotSecurityUpdatesDisabled}}, observed: public,
			want: []ResumedSetting{kept(setting.HasProjects), kept(setting.HasWiki), reporting},
		},
		{
			name: "declared restored setting is a managed setting", declared: []reconciledSetting{declared(setting.PrivateVulnerabilityReportingEnabled)}, observed: public,
			want: []ResumedSetting{kept(setting.AllowAutoMerge), kept(setting.HasProjects), kept(setting.HasWiki)},
		},
		{
			name: "restored setting unavailable for the visibility is not resumed", observed: private,
			want: []ResumedSetting{kept(setting.AllowAutoMerge), kept(setting.HasProjects), kept(setting.HasWiki)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resumedSettings(issues, append([]reconciledSetting{issues}, tc.declared...), tc.effects, tc.observed, definitions); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("resumedSettings() = %+v, want %+v", got, tc.want)
			}
		})
	}

	t.Run("setting entering the state by its own implied state is not resumed itself", func(t *testing.T) {
		impliedDefinitions := settingdef.Definitions{
			UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{
				settingdef.KeptOutside(setting.HasWiki, setting.ActionsEnabled, required),
				settingdef.KeptOutside(setting.HasIssues, setting.ActionsEnabled, required),
			},
			ImpliedStates: []settingdef.ImpliedState{{Setting: setting.HasWiki, Implied: setting.ActionsEnabled, Value: enabled}},
		}
		wiki := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.HasWiki), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: enabled, Result: NotComparable}
		want := []ResumedSetting{{Setting: setting.HasIssues, By: setting.ActionsEnabled, Certainty: ResumesWithKeptValue}}
		if got := resumedSettings(wiki, []reconciledSetting{wiki}, nil, observation.Result{}, impliedDefinitions); !reflect.DeepEqual(got, want) {
			t.Errorf("resumedSettings() = %+v, want %+v", got, want)
		}
	})

	// Actions 許可ポリシーは三つの値を持つため、求める状態の外から外への不一致を作れる
	t.Run("mismatch between values outside the required state resumes nothing", func(t *testing.T) {
		selected := setting.AllowedActionsPolicyValue(setting.AllowedActionsSelected)
		policyDefinitions := settingdef.Definitions{UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{settingdef.KeptOutside(setting.HasWiki, setting.AllowedActions, settingdef.RequiresValue(selected))}}
		policy := func(desired setting.AllowedActionsPolicy) reconciledSetting {
			return newReconciledSetting(setting.RepositorySettingUnit(setting.AllowedActions), observation.Observed(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)), setting.AllowedActionsPolicyValue(desired))
		}
		entering := policy(setting.AllowedActionsSelected)
		want := []ResumedSetting{{Setting: setting.HasWiki, By: setting.AllowedActions, Certainty: ResumesWithKeptValue}}
		if got := resumedSettings(entering, []reconciledSetting{entering}, nil, observation.Result{}, policyDefinitions); !reflect.DeepEqual(got, want) {
			t.Errorf("resumedSettings() entering the state = %+v, want %+v", got, want)
		}
		outside := policy(setting.AllowedActionsLocalOnly)
		if got := resumedSettings(outside, []reconciledSetting{outside}, nil, observation.Result{}, policyDefinitions); got != nil {
			t.Errorf("resumedSettings() outside the state = %+v, want nil", got)
		}
	})

	// 担当者の集合は、一人以上いる状態から人数を変える不一致があり得るため、入る前に求める状態だった不一致を作れる
	t.Run("mismatch that was already in the state resumes nothing", func(t *testing.T) {
		production := mustEnvironmentName(t, "production")
		reviewersDefinitions := settingdef.Definitions{
			UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{settingdef.KeptOutside(setting.EnvironmentWaitTimer, setting.EnvironmentReviewerSet, settingdef.RequiresReviewers())},
			ValueSideEffects: []settingdef.ValueSideEffect{
				settingdef.ValueChangedOutside(settingdef.SideEffectPreventSelfReviewDiscarded, setting.EnvironmentReviewerSet, settingdef.RequiresReviewers(), setting.EnvironmentAdminBypass, setting.BoolValue(false)).RestoredOnReturn(),
			},
		}
		octocat, hubot := setting.Reviewer{Type: setting.ReviewerUser, ID: 1}, setting.Reviewer{Type: setting.ReviewerUser, ID: 2}
		reviewers := func(observed ...setting.Reviewer) reconciledSetting {
			return newReconciledSetting(
				setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, production), observation.Observed(setting.ReviewerSetValue(setting.ReviewerSetOf(observed))),
				setting.ReviewerSetValue(setting.ReviewerSetOf([]setting.Reviewer{octocat, hubot})),
			)
		}
		observed := observationtest.ResultOf(observationtest.Environments(observation.Environment{Name: "production", Protection: unprotected()}))
		from := reviewers()
		want := []ResumedSetting{
			{Setting: setting.EnvironmentWaitTimer, By: setting.EnvironmentReviewerSet, Certainty: ResumesWithKeptValue},
			{Setting: setting.EnvironmentAdminBypass, By: setting.EnvironmentReviewerSet, Certainty: ResumesIfKept},
		}
		if got := resumedSettings(from, []reconciledSetting{from}, nil, observed, reviewersDefinitions); !reflect.DeepEqual(got, want) {
			t.Errorf("resumedSettings() from no reviewers = %+v, want %+v", got, want)
		}
		already := reviewers(octocat)
		if got := resumedSettings(already, []reconciledSetting{already}, nil, observed, reviewersDefinitions); got != nil {
			t.Errorf("resumedSettings() from a reviewer = %+v, want nil", got)
		}
	})
}
