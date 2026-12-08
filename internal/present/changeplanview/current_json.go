package changeplanview

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/present/observationview"
	"github.com/tmknom/reco/internal/setting"
)

// current は、変更予定の計画時の観測結果。Environment の削除では、削除で失われる値も持つ。
type current struct {
	observationview.Observation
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
	c := current{Observation: observationview.ObservationOf(s.Unit.Key(), s.Observed)}
	if s.EnvironmentDeletionLoss != nil {
		c.Settings = environmentDeletedValueOf(s.EnvironmentDeletionLoss.DeletedValue)
	}
	return c
}

func environmentDeletedValueOf(v setting.EnvironmentDeletedValue) *environmentDeletedValue {
	values := environmentDeletedValues(v)
	encode := func(key setting.Key) any {
		_, encoded := observationview.EncodeValue(key, values.of(key))
		return encoded
	}
	return &environmentDeletedValue{
		DeploymentBranchPolicy: encode(setting.EnvironmentDeploymentBranchPolicy),
		Reviewers:              encode(setting.EnvironmentReviewerSet),
		PreventSelfReview:      encode(setting.EnvironmentPreventSelfReview),
		WaitTimer:              encode(setting.EnvironmentWaitTimer),
		CanAdminsBypass:        encode(setting.EnvironmentAdminBypass),
	}
}
