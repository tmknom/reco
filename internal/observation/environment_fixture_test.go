package observation

import "github.com/tmknom/reco/internal/setting"

// unprotectedEnvironment は、保護ルールのない Environment の保護設定の観測結果。
// 観測は保護ルールがなければ、担当者の集合を空集合、自己承認の禁止を偽、待機時間を 0 の観測値にする。
func unprotectedEnvironment() EnvironmentProtection {
	return EnvironmentProtection{WaitTimer: Observed(0), ReviewerSet: Observed(setting.ReviewerSetOfRule(nil)), PreventSelfReview: Observed(false)}
}
