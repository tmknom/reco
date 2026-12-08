package changeplanview

import (
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// deletedValues は、Environment の削除で失われる値を、Environment の中の設定の Key で引けるようにしたもの。
// 表示と JSON が同じ設定から同じ値を読むよう、どちらもこれを使う。
type deletedValues map[setting.Key]setting.Value

// environmentDeletedValues は、Environment の削除で失われる値 v を、Environment の中の設定ごとの値にする。
func environmentDeletedValues(v setting.EnvironmentDeletedValue) deletedValues {
	return deletedValues{
		setting.EnvironmentDeploymentBranchPolicy: setting.DeploymentBranchPolicyValue(v.DeploymentBranchPolicy),
		setting.EnvironmentReviewerSet:            setting.ReviewerSetValue(v.ReviewerSet),
		setting.EnvironmentPreventSelfReview:      setting.BoolValue(v.PreventSelfReview),
		setting.EnvironmentWaitTimer:              setting.WaitTimerValue(v.WaitTimer),
		setting.EnvironmentAdminBypass:            setting.BoolValue(v.AdminBypass),
	}
}

// of は、Environment の中の設定 key の失われる値を返す。
// Environment の中の設定を足して失われる値に足し忘れたとき、その設定を示さずに削除を承認させないよう止まる。
func (d deletedValues) of(key setting.Key) setting.Value {
	v, ok := d[key]
	if !ok {
		return invariant.Violated[setting.Value]("changeplanview: the deleted value of an environment has no %s", key)
	}
	return v
}
