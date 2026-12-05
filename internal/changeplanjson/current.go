package changeplanjson

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/jsonoutput"
	"github.com/tmknom/reco/internal/setting"
)

// current は、変更予定の計画時の観測結果。Environment の削除では、削除で失われる値も持つ。
type current struct {
	jsonoutput.Observation
	// Settings は、失われる値の全体を示せる Environment の削除でだけ持つ。示せない削除は適用不能で、示せる値がない。
	Settings *environmentDeletedValue `json:"settings,omitempty"`
}

// environmentDeletedValue は、Environment の削除で失われる中の設定の値を、設定宣言の Environment の要素のキーで持つ。
type environmentDeletedValue struct {
	DeploymentBranchPolicy any `json:"deployment_branch_policy"`
	Reviewers              any `json:"reviewers"`
	PreventSelfReview      any `json:"prevent_self_review"`
	WaitTimer              any `json:"wait_timer"`
	CanAdminsBypass        any `json:"can_admins_bypass"`
}

func currentOf(s changeplan.SettingPlan) current {
	c := current{Observation: jsonoutput.ObservationOf(s.Unit.Key(), s.Observed)}
	if s.EnvironmentDeletionLoss != nil {
		c.Settings = environmentDeletedValueOf(s.EnvironmentDeletionLoss.DeletedValue)
	}
	return c
}

func environmentDeletedValueOf(v setting.EnvironmentDeletedValue) *environmentDeletedValue {
	encode := func(key setting.Key, value setting.Value) any {
		_, encoded := jsonoutput.EncodeValue(key, value)
		return encoded
	}
	return &environmentDeletedValue{
		DeploymentBranchPolicy: encode(setting.EnvironmentDeploymentBranchPolicy, setting.DeploymentBranchPolicyValue(v.DeploymentBranchPolicy)),
		Reviewers:              encode(setting.EnvironmentReviewerSet, setting.ReviewerSetValue(v.ReviewerSet)),
		PreventSelfReview:      encode(setting.EnvironmentPreventSelfReview, setting.BoolValue(v.PreventSelfReview)),
		WaitTimer:              encode(setting.EnvironmentWaitTimer, setting.WaitTimerValue(v.WaitTimer)),
		CanAdminsBypass:        encode(setting.EnvironmentAdminBypass, setting.BoolValue(v.AdminBypass)),
	}
}
