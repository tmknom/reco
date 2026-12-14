package settingdef

import (
	"testing"

	"github.com/tmknom/reco/internal/setting"
)

func mustEnvironmentName(t *testing.T, s string) setting.EnvironmentName {
	t.Helper()
	name, err := setting.ParseEnvironmentName(s)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func mustVariableName(t *testing.T, s string) setting.VariableName {
	t.Helper()
	name, err := setting.ParseVariableName(s)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func mustRulesetName(t *testing.T, s string) setting.RulesetName {
	t.Helper()
	name, err := setting.ParseRulesetName(s)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// userReviewers は、利用者の ID ids を並びのまま担当者とする担当者の集合の値。空なら保護ルールがないことを表す。
func userReviewers(ids ...int64) setting.Value {
	var reviewers []setting.Reviewer
	for _, id := range ids {
		reviewers = append(reviewers, setting.Reviewer{Type: setting.ReviewerUser, ID: id})
	}
	return setting.ReviewerSetValue(setting.ReviewerSetOf(reviewers))
}
