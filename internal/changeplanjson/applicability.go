package changeplanjson

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplandisplay"
	"github.com/tmknom/reco/internal/invariant"
)

// applicability は、変更予定の適用可能性。理由と文は適用不能のときだけ持つ。
type applicability struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// Message は、default の表示の Applicability: の行の理由と同じ文。文言は表示が決めるため、表示の関数で作り、ここで組み立てない。
	Message string `json:"message,omitempty"`
}

// applicabilityOf は、変更予定 s の適用可能性を、照合結果からではなく計画の判断から返す。
// 判断を欠く変更予定は、Change Planning の不変条件が破れたときにしか生じない。適用可能と書くと確かめていない変更を受け手に適用させるため止まる。
func applicabilityOf(s changeplan.SettingPlan) applicability {
	switch {
	case s.Applicability.IsApplicable():
		return applicability{State: "applicable"}
	case s.Applicability.IsNotApplicable():
		return applicability{State: "not_applicable", Reason: notApplicableReasonWord(s.Applicability.Reason()), Message: changeplandisplay.NotApplicableReasonText(s)}
	}
	return invariant.Violated[applicability]("changeplanjson: %s has no applicability judgment", s.Unit.String())
}

// 観測不能の理由と同じ事実は、同じ語にする。
func notApplicableReasonWord(reason changeplan.NotApplicableReason) string {
	switch reason {
	case changeplan.NotApplicableActionsDisabled:
		return "actions_disabled"
	case changeplan.NotApplicablePublicRepository:
		return "public_repository"
	case changeplan.NotApplicableExistenceUnknown:
		return "existence_unknown"
	case changeplan.NotApplicableDependabotAlertsDisabled:
		return "dependabot_alerts_disabled"
	case changeplan.NotApplicablePrivateRepository:
		return "private_repository"
	case changeplan.NotApplicableSecretScanningDisabled:
		return "secret_scanning_disabled"
	case changeplan.NotApplicableNoMergeMethodEnabled:
		return "no_merge_method_enabled"
	case changeplan.NotApplicableUninterpretedParts:
		return "uninterpreted_parts"
	case changeplan.NotApplicableAboveMaximumAllowed:
		return "above_maximum_allowed"
	case changeplan.NotApplicableNoReviewers:
		return "no_reviewers"
	case changeplan.NotApplicableMergeMethodDisabled:
		return "merge_method_disabled"
	case changeplan.NotApplicableUnknownValue:
		return "unknown_value"
	case changeplan.NotApplicableNotReturned:
		return "not_returned"
	case changeplan.NotApplicableSecretScanningUnknown:
		return "secret_scanning_unknown"
	case changeplan.NotApplicableDefaultSetupNotConfigured:
		return "default_setup_not_configured"
	case changeplan.NotApplicableDeploymentEnvironmentsAbsent:
		return "deployment_environments_absent"
	case changeplan.NotApplicableDeclaredBranchAbsent:
		return "declared_branch_absent"
	}
	return invariant.UnhandledCase[string](reason)
}
