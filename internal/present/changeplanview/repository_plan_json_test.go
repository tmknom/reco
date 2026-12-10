package changeplanview

import (
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestRepositoryPlans は、選択したすべてのリポジトリを計画の並びで、変更予定だけを計画の並びで持つことを確かめる。
// 変更予定のないリポジトリも、位置を保って changes: [] で持つ。
//
//trace:checks FR-007 FR-014 QR-002
func TestRepositoryPlans(t *testing.T) {
	match := func(key setting.Key) changeplan.SettingPlan {
		return changeplan.SettingPlan{Unit: setting.RepositorySettingUnit(key), Observed: observation.Observed(setting.BoolValue(true)), Desired: setting.BoolValue(true), Judgment: changeplan.MatchJudgment()}
	}
	mismatch := func(key setting.Key) changeplan.SettingPlan {
		return changeplan.SettingPlan{
			Unit: setting.RepositorySettingUnit(key), Observed: observation.Observed(setting.BoolValue(false)), Desired: setting.BoolValue(true),
			Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
		}
	}
	notComparable := changeplan.SettingPlan{
		Unit: setting.RepositorySettingUnit(setting.SHAPinningRequired), Observed: observation.Unavailable[setting.Value](observation.UpperSettingState(setting.ActionsEnabled)), Desired: setting.BoolValue(true),
		Judgment: changeplan.NotComparableJudgment(changeplan.Applicable()),
	}
	// 宣言の綴りが大文字を含むリポジトリを、変更予定のないものとして先に置き、綴りの書き換えと、位置の飛ばしを検出する
	p := changeplan.Plan{Repositories: []changeplan.RepositoryPlan{
		{Target: mustReference(t, "Owner/Unchanged"), RepositoryID: 1, Settings: []changeplan.SettingPlan{match(setting.HasWiki)}},
		{Target: mustReference(t, "owner/changed"), RepositoryID: 2, Settings: []changeplan.SettingPlan{
			match(setting.HasWiki), mismatch(setting.HasIssues), notComparable, match(setting.HasProjects), mismatch(setting.AllowAutoMerge),
		}},
	}}

	got := jsonValue(t, RepositoryPlans(p))

	want := decodeJSON(t, `[
		{"name": "Owner/Unchanged", "changes": []},
		{"name": "owner/changed", "changes": [
			{"key": "general.has_issues", "current": {"value": false}, "desired": {"value": true}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []},
			{"key": "actions.permissions.sha_pinning_required", "current": {"unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}]}, "desired": {"value": true}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []},
			{"key": "general.allow_auto_merge", "current": {"value": false}, "desired": {"value": true}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []}
		]}
	]`)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RepositoryPlans() = %v, want %v", got, want)
	}
	strict := strictRepositoryPlan(t)
	for _, repository := range got.([]any) {
		if err := strict.Validate(repository); err != nil {
			t.Errorf("the repository plan %v does not conform to the schema: %v", repository, err)
		}
	}
}

// TestRepositoryPlans_RuleWithoutReviewers は、担当者のいない保護ルールに reviewers: [] を宣言した変更予定を、今の値と期待値が同じ形でも出すことを確かめる。
// JSON は担当者のいない保護ルールの印を出さないため、変更予定かどうかは値の比較ではなく照合結果で決める。
//
//trace:checks FR-007 FR-014 QR-002
func TestRepositoryPlans_RuleWithoutReviewers(t *testing.T) {
	s := changeplan.SettingPlan{
		Unit:     setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, mustEnvironmentName(t, "production")),
		Observed: observation.Observed(setting.ReviewerSetValue(setting.ReviewerSetOfRule(&setting.RequiredReviewers{}))),
		Desired:  setting.ReviewerSetValue(setting.ReviewerSetOf(nil)),
		Judgment: changeplan.MismatchJudgment(changeplan.Applicable()),
	}

	got := repositoryPlanJSON(t, s)

	want := decodeJSON(t, `{"name": "owner/repo", "changes": [
		{"key": "environments.reviewers", "environment": "production", "current": {"value": []}, "desired": {"value": []}, "applicability": {"state": "applicable"}, "side_effects": [], "notes": [], "resumed_settings": []}
	]}`)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RepositoryPlans() = %v, want %v", got, want)
	}
	if err := strictRepositoryPlan(t).Validate(got); err != nil {
		t.Errorf("the repository plan does not conform to the schema: %v", err)
	}
}
