package changeplan

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestResumedSettings は、設定の定義の事実が再開する設定の判断に届くことを、Actions を有効にする変更予定に、必ず残る Actions の設定と、
// 残っていれば戻る Default setup を添えることで確かめる (Actions の設計の適用可能性と副作用)。副作用は計画と同じく先に求めて渡す。
// 効力の再開の一般規則はテスト用の事実で確かめる。
//
//trace:checks FR-007
func TestResumedSettings(t *testing.T) {
	t.Run("reenabling actions alone resumes with the policy, the criteria, sha_pinning_required, and the default setup if kept", func(t *testing.T) {
		reconciled := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.ActionsEnabled), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true), Result: Mismatch}
		observed := observationtest.ResultOf(observationtest.ActionsDisabled(), observationtest.DefaultSetupNotConfigured())
		kept := func(key setting.Key) ResumedSetting {
			return ResumedSetting{Setting: key, By: setting.ActionsEnabled, Certainty: ResumesWithKeptValue}
		}
		want := []ResumedSetting{
			kept(setting.AllowedActions), kept(setting.SelectedActions), kept(setting.SHAPinningRequired),
			{Setting: setting.DefaultSetupState, By: setting.ActionsEnabled, Certainty: ResumesIfKept},
		}
		settings := []reconciledSetting{reconciled}
		effects, _ := sideEffects(reconciled, observed, settings, settingdef.All())
		if got := resumedSettings(reconciled, settings, effects, observed, settingdef.All()); !reflect.DeepEqual(got, want) {
			t.Errorf("resumedSettings() = %+v, want %+v", got, want)
		}
	})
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

	t.Run("setting kept by two state entries is resumed once", func(t *testing.T) {
		// Wiki の状態の入りと、Wiki が暗黙に求める Actions の状態の入りの両方が、ブランチの削除を保つ
		twoEntryDefinitions := settingdef.Definitions{
			UpperStateRetrievals: []settingdef.RetrievalUnderUpperState{
				settingdef.KeptOutside(setting.HasWiki, setting.ActionsEnabled, required),
				settingdef.KeptOutside(setting.DeleteBranchOnMerge, setting.ActionsEnabled, required),
				settingdef.KeptOutside(setting.DeleteBranchOnMerge, setting.HasWiki, required),
			},
			ImpliedStates: []settingdef.ImpliedState{{Setting: setting.HasWiki, Implied: setting.ActionsEnabled, Value: enabled}},
		}
		wiki := reconciledSetting{Unit: setting.RepositorySettingUnit(setting.HasWiki), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: enabled, Result: NotComparable}

		got := resumedSettings(wiki, []reconciledSetting{wiki}, nil, observation.Result{}, twoEntryDefinitions)
		if len(got) != 1 || got[0].Setting != setting.DeleteBranchOnMerge {
			t.Errorf("resumedSettings() = %+v, want delete_branch_on_merge resumed once", got)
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

// TestResumeCertainties は、一覧が宣言したすべての確からしさを宣言の順に持つことを確かめる。
// 確からしさは型を書いた最初の定数から iota + 1 で続けて宣言するため、宣言の i 番目 (0 から数える) の値は i + 1 になる。
func TestResumeCertainties(t *testing.T) {
	var want []ResumeCertainty
	for i := range declaredConstantCount(t, "resumed_settings.go", "ResumeCertainty") {
		want = append(want, ResumeCertainty(i+1))
	}
	if got := ResumeCertainties(); !slices.Equal(got, want) {
		t.Errorf("ResumeCertainties() = %v, want %v", got, want)
	}
}
