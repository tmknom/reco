package changeplan

import (
	"testing"

	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

func mustEnvironmentName(t *testing.T, name string) setting.EnvironmentName {
	t.Helper()
	environment, err := setting.ParseEnvironmentName(name)
	if err != nil {
		t.Fatalf("ParseEnvironmentName(%q) error = %v", name, err)
	}
	return environment
}

// unprotected は、保護ルールのない Environment の保護設定の観測結果。
// 観測は保護ルールがなければ、担当者の集合を空集合、自己承認の禁止を偽、待機時間を 0 の観測値にする。
func unprotected() observation.EnvironmentProtection {
	return observation.EnvironmentProtection{
		WaitTimer: observation.Observed(0), ReviewerSet: observation.Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: observation.Observed(false),
	}
}

// protectedByRule は、担当者の集合を作る入力 rule と自己承認の禁止 preventSelfReview の required_reviewers の保護ルールを持つ保護設定の観測結果。
// rule の担当者が空なら、担当者のいない保護ルールになる。
func protectedByRule(rule setting.RequiredReviewers, preventSelfReview bool) observation.EnvironmentProtection {
	return observation.EnvironmentProtection{
		WaitTimer: observation.Observed(0), ReviewerSet: observation.Observed(setting.ReviewerSetOfRule(&rule)), PreventSelfReview: observation.Observed(preventSelfReview),
	}
}

// withVariables は、Environment Variables の領域を読んだ観測の Environment として、e に変数の一覧 variables を持たせて返す。
func withVariables(e observation.Environment, variables ...observation.Variable) observation.Environment {
	e.Variables = &observation.Variables{Existing: variables}
	return e
}

// readForDeletionLoss は、削除で失われるものまで読んだ観測の Environment として、e に変数の一覧 variables と Secret の一覧 secrets を持たせて返す。
// withVariables と分けるのは、Secret を読んだ状態が、削除で失われるものを読む範囲に含めた Environment にだけ生じる別の状態だからである。
func readForDeletionLoss(e observation.Environment, variables []observation.Variable, secrets ...observation.EnvironmentSecret) observation.Environment {
	e.Variables = &observation.Variables{Existing: variables}
	e.Secrets = &observation.EnvironmentSecrets{Existing: secrets}
	return e
}
