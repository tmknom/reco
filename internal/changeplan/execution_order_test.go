package changeplan

import (
	"slices"
	"testing"

	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// TestExecutionOrder は、実行の順序の一般規則を、現行の設定の関係に依存しないテスト用の事実で確かめる。
// テスト用の事実は、Wiki と Web コミットのサインオフ必須の更新が Issues の有効を前提とし、Pull Request の有効状態の更新が Projects の有効を前提とし、
// Issues と Projects を一つの要求にまとめ、更新ブランチの提案は設定の依存関係でマージ後のブランチ削除に依存し、自己承認の禁止は同じ Environment の担当者を前提とし、
// テンプレートリポジトリは有効にする向きだけが Issues の有効を前提とする。rebase merge を無効にすると、変更に伴う副作用で squash merge が無効になる。
func TestExecutionOrder(t *testing.T) {
	enabled := settingdef.RequiresValue(setting.BoolValue(true))
	definitions := settingdef.Definitions{
		Dependencies: []settingdef.Dependency{{Prerequisite: setting.DeleteBranchOnMerge, Dependent: setting.AllowUpdateBranch, DisabledDependent: setting.BoolValue(false)}},
		UpdatePrerequisites: []settingdef.UpdatePrerequisite{
			settingdef.RejectedWithout(setting.HasWiki, setting.HasIssues, enabled),
			settingdef.RejectedWithout(setting.WebCommitSignoffRequired, setting.HasIssues, enabled),
			settingdef.RejectedWithout(setting.HasPullRequests, setting.HasProjects, enabled),
			settingdef.RejectedWithout(setting.EnvironmentPreventSelfReview, setting.EnvironmentReviewerSet, settingdef.RequiresReviewers()),
			settingdef.UnchangedWithout(setting.IsTemplate, setting.HasIssues, setting.BoolValue(true)).OnlyWhenDesired(setting.BoolValue(true)),
		},
		ChangeGroupings: []settingdef.ChangeGrouping{{Grouping: settingdef.MergeMethodsGrouping, Members: []setting.Key{setting.HasIssues, setting.HasProjects}, Requests: settingdef.GroupedInOneRequest}},
		ValueSideEffects: []settingdef.ValueSideEffect{
			settingdef.ValueChangedOutside(settingdef.SideEffectPushProtectionDisabled, setting.AllowRebaseMerge, enabled, setting.AllowSquashMerge, setting.BoolValue(false)).RestoredOnReturn(),
		},
	}
	boolPlan := func(key setting.Key, desired bool) SettingPlan {
		return SettingPlan{Unit: setting.RepositorySettingUnit(key), Desired: setting.BoolValue(desired), Judgment: MismatchJudgment(Applicable())}
	}
	production, staging := mustEnvironmentName(t, "production"), mustEnvironmentName(t, "staging")
	noReviewers := func(name setting.EnvironmentName) SettingPlan {
		return SettingPlan{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, name), Desired: setting.ReviewerSetValue(setting.ReviewerSetOf(nil)), Judgment: MismatchJudgment(Applicable())}
	}
	preventSelfReview := func(name setting.EnvironmentName) SettingPlan {
		return SettingPlan{Unit: setting.EnvironmentSettingUnit(setting.EnvironmentPreventSelfReview, name), Desired: setting.BoolValue(false), Judgment: MismatchJudgment(Applicable())}
	}
	cases := []struct {
		name     string
		settings []SettingPlan
		want     []SettingPlan
	}{
		{
			name:     "dependent moves just before the prerequisite declared not to satisfy it",
			settings: []SettingPlan{boolPlan(setting.AllowAutoMerge, true), boolPlan(setting.HasIssues, false), boolPlan(setting.HasWiki, true)},
			want:     []SettingPlan{boolPlan(setting.AllowAutoMerge, true), boolPlan(setting.HasWiki, true), boolPlan(setting.HasIssues, false)},
		},
		{
			name:     "dependent stays after the prerequisite declared to satisfy it",
			settings: []SettingPlan{boolPlan(setting.HasIssues, true), boolPlan(setting.HasWiki, true)},
			want:     []SettingPlan{boolPlan(setting.HasIssues, true), boolPlan(setting.HasWiki, true)},
		},
		{
			name:     "dependent stays without a plan of the prerequisite",
			settings: []SettingPlan{boolPlan(setting.AllowAutoMerge, false), boolPlan(setting.HasWiki, true)},
			want:     []SettingPlan{boolPlan(setting.AllowAutoMerge, false), boolPlan(setting.HasWiki, true)},
		},
		{
			name:     "dependent already before the prerequisite stays",
			settings: []SettingPlan{boolPlan(setting.HasWiki, true), boolPlan(setting.HasIssues, false)},
			want:     []SettingPlan{boolPlan(setting.HasWiki, true), boolPlan(setting.HasIssues, false)},
		},
		{
			// まとめた変更は最初のメンバーの位置で実行するため
			name:     "dependent moves before the first member of the grouping of its prerequisite",
			settings: []SettingPlan{boolPlan(setting.HasIssues, true), boolPlan(setting.HasProjects, false), boolPlan(setting.HasPullRequests, true)},
			want:     []SettingPlan{boolPlan(setting.HasPullRequests, true), boolPlan(setting.HasIssues, true), boolPlan(setting.HasProjects, false)},
		},
		{
			name:     "two dependents keep the order of the plan",
			settings: []SettingPlan{boolPlan(setting.HasIssues, false), boolPlan(setting.HasWiki, true), boolPlan(setting.WebCommitSignoffRequired, true)},
			want:     []SettingPlan{boolPlan(setting.HasWiki, true), boolPlan(setting.WebCommitSignoffRequired, true), boolPlan(setting.HasIssues, false)},
		},
		{
			name:     "dependent moves before the prerequisite when its desired value requires the prerequisite",
			settings: []SettingPlan{boolPlan(setting.HasIssues, false), boolPlan(setting.IsTemplate, true)},
			want:     []SettingPlan{boolPlan(setting.IsTemplate, true), boolPlan(setting.HasIssues, false)},
		},
		{
			// 依存関係のない前提は、前提が要らない向きの変更を、前提を崩す変更より先に実行する理由を持たない
			name:     "dependent stays when its desired value does not require the prerequisite without a dependency",
			settings: []SettingPlan{boolPlan(setting.HasIssues, false), boolPlan(setting.IsTemplate, false)},
			want:     []SettingPlan{boolPlan(setting.HasIssues, false), boolPlan(setting.IsTemplate, false)},
		},
		{
			name:     "dependent moves before the prerequisite of its dependency declared disabled",
			settings: []SettingPlan{boolPlan(setting.DeleteBranchOnMerge, false), boolPlan(setting.AllowUpdateBranch, false)},
			want:     []SettingPlan{boolPlan(setting.AllowUpdateBranch, false), boolPlan(setting.DeleteBranchOnMerge, false)},
		},
		{
			name:     "dependent stays after the prerequisite of its dependency declared enabled",
			settings: []SettingPlan{boolPlan(setting.DeleteBranchOnMerge, true), boolPlan(setting.AllowUpdateBranch, false)},
			want:     []SettingPlan{boolPlan(setting.DeleteBranchOnMerge, true), boolPlan(setting.AllowUpdateBranch, false)},
		},
		{
			name:     "affected setting of a side effect moves before its cause declared outside the kept state",
			settings: []SettingPlan{boolPlan(setting.AllowRebaseMerge, false), boolPlan(setting.AllowSquashMerge, true)},
			want:     []SettingPlan{boolPlan(setting.AllowSquashMerge, true), boolPlan(setting.AllowRebaseMerge, false)},
		},
		{
			name:     "affected setting of a side effect stays after its cause declared in the kept state",
			settings: []SettingPlan{boolPlan(setting.AllowRebaseMerge, true), boolPlan(setting.AllowSquashMerge, true)},
			want:     []SettingPlan{boolPlan(setting.AllowRebaseMerge, true), boolPlan(setting.AllowSquashMerge, true)},
		},
		{
			name:     "dependent in an environment moves before the prerequisite in the same environment",
			settings: []SettingPlan{noReviewers(production), preventSelfReview(production)},
			want:     []SettingPlan{preventSelfReview(production), noReviewers(production)},
		},
		{
			name:     "dependent in an environment stays after the prerequisite in another environment",
			settings: []SettingPlan{noReviewers(production), preventSelfReview(staging)},
			want:     []SettingPlan{noReviewers(production), preventSelfReview(staging)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := executionOrder(tc.settings, definitions)
			if !slices.EqualFunc(got, tc.want, func(a, b SettingPlan) bool { return a.Unit.Same(b.Unit) && a.Desired.Equal(b.Desired) }) {
				t.Errorf("executionOrder() = %v, want %v", unitsOf(got), unitsOf(tc.want))
			}
		})
	}

	t.Run("plan given is not reordered in place", func(t *testing.T) {
		settings := []SettingPlan{boolPlan(setting.HasIssues, false), boolPlan(setting.HasWiki, true)}
		executionOrder(settings, definitions)
		if settings[0].Unit.Key() != setting.HasIssues {
			t.Errorf("executionOrder() reordered the given plan to %v", unitsOf(settings))
		}
	})
}

// unitsOf は、計画の管理の単位を並びのまま文字列にして返す。失敗の報告に使う。
func unitsOf(settings []SettingPlan) []string {
	units := make([]string, len(settings))
	for i, s := range settings {
		units[i] = s.Unit.String()
	}
	return units
}
