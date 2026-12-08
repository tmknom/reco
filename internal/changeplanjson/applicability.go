package changeplanjson

import (
	"slices"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplandisplay"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/jsonoutput"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// applicability は、変更予定の適用可能性。理由と文は適用不能のときだけ持つ。
type applicability struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// Message は、default の表示の Applicability: の行の理由と同じ文。文言は表示が決めるため、表示の関数で作り、ここで組み立てない。
	Message string `json:"message,omitempty"`
}

// applicabilityOf は、変更予定 s の適用可能性 a を JSON の表現にする。a は s の判断が持つ。
func applicabilityOf(s changeplan.SettingPlan, a changeplan.Applicability) applicability {
	if a.IsApplicable() {
		return applicability{State: "applicable"}
	}
	return applicability{State: "not_applicable", Reason: notApplicableReasonWord(a), Message: changeplandisplay.NotApplicableReasonText(s, a)}
}

// notApplicableReasonWord は、適用不能の判断 a の理由の語を返す。理由だけで決まる語は reasonWord から、
// 取得条件、値を確かめられない理由、副作用、前提、組み合わせ、参照先を伴う理由の語は、伴う事実か値から導く。
// 取得条件と値を確かめられない理由は、観測不能の理由と同じ事実を同じ語にするため、観測不能の理由の語 (jsonoutput.UnavailableReason) から引く。
func notApplicableReasonWord(a changeplan.Applicability) string {
	switch reason := a.Reason(); reason {
	case changeplan.NotApplicableOutOfRange:
		word, _ := reasonWord(reason)
		return word
	case changeplan.NotApplicableRetrievalConditionUnresolved:
		c, _ := a.RetrievalCondition()
		return jsonoutput.UnavailableReason(observation.UpperSettingState(c.Upper()))
	case changeplan.NotApplicableUnchangeableCondition:
		c, _ := a.VisibilityRetrieval()
		return jsonoutput.UnavailableReason(observation.RepositoryVisibility(c.UnavailableIn))
	case changeplan.NotApplicableUnverifiable, changeplan.NotApplicableDeletedValueUnshowable:
		unverifiable, _ := a.UnverifiableReason()
		return jsonoutput.UnavailableReason(unverifiable)
	case changeplan.NotApplicableResumedValueMayDiffer:
		e, _ := a.ResumedBy()
		return resumedValueWord(e)
	case changeplan.NotApplicablePrerequisiteUnsatisfied:
		p, _ := a.Prerequisite()
		return unsatisfiedPrerequisiteWord(p)
	case changeplan.NotApplicablePrerequisiteUnverifiable:
		p, _ := a.Prerequisite()
		return unverifiablePrerequisiteWord(p, a.PrerequisiteUnverifiableReason())
	case changeplan.NotApplicableCombinationNotAccepted:
		c, _ := a.Combination()
		return combinationNotAcceptedWord(c)
	case changeplan.NotApplicableReferenceAbsent:
		return referenceAbsentWord(a.ReferenceTarget())
	}
	return invariant.UnhandledCase[string](a.Reason())
}

// reasonWord は、理由 reason だけで決まる語と真を返す。伴う事実か値から語を導く理由では偽を返す。
func reasonWord(reason changeplan.NotApplicableReason) (string, bool) {
	switch reason {
	case changeplan.NotApplicableOutOfRange:
		return "above_maximum_allowed", true
	case changeplan.NotApplicableRetrievalConditionUnresolved, changeplan.NotApplicableUnchangeableCondition, changeplan.NotApplicableUnverifiable,
		changeplan.NotApplicableDeletedValueUnshowable, changeplan.NotApplicableResumedValueMayDiffer, changeplan.NotApplicablePrerequisiteUnsatisfied,
		changeplan.NotApplicablePrerequisiteUnverifiable, changeplan.NotApplicableCombinationNotAccepted, changeplan.NotApplicableReferenceAbsent:
		return "", false
	}
	return invariant.UnhandledCase[string](reason), false
}

// resumedValueWord は、戻る副作用 e の受ける設定の効力が戻り得ることの語を、起こす設定と受ける設定の組から返す。
// 表示の文と同じ組で照らし、表示と JSON が同じ組にだけ結論を示すようにする。
// setting.Key の switch にすると exhaustive が全キーを求めるため if で分ける。語を持たない組は止まる。
func resumedValueWord(e settingdef.ValueSideEffect) string {
	if e.Cause() == setting.ActionsEnabled && e.Affected() == setting.DefaultSetupState {
		return "default_setup_resumable"
	}
	return invariant.Violated[string]("changeplanjson: %s resumed by %s has no word", e.Affected(), e.Cause())
}

// unsatisfiedPrerequisiteWord は、更新の前提 p が成り立たないことの語を、前提の設定から返す。
// setting.Key の switch にすると exhaustive が全キーを求めるため if で分ける。語を持たない前提の設定は、適用不能の理由に当たらないため止まる。
func unsatisfiedPrerequisiteWord(p settingdef.UpdatePrerequisite) string {
	prerequisite := p.Prerequisite()
	if prerequisite == setting.DependabotAlerts {
		return "dependabot_alerts_disabled"
	}
	if prerequisite == setting.SecretScanningEnabled {
		return "secret_scanning_disabled"
	}
	if prerequisite == setting.AllowSquashMerge || prerequisite == setting.AllowMergeCommit {
		return "merge_method_disabled"
	}
	if prerequisite == setting.EnvironmentReviewerSet {
		return "no_reviewers"
	}
	return invariant.Violated[string]("changeplanjson: unsatisfied prerequisite %s has no word", prerequisite)
}

// unverifiablePrerequisiteWord は、更新の前提 p の前提の設定を、値を確かめられない理由 reason で確かめられないことの語を返す。
// 語は前提の設定と理由の組で決まる。語を持たない組は止まる。
func unverifiablePrerequisiteWord(p settingdef.UpdatePrerequisite, reason observation.UnverifiableReason) string {
	if p.Prerequisite() == setting.SecretScanningEnabled {
		switch reason {
		case observation.UnverifiableUnknownValue:
			return "secret_scanning_unknown"
		case observation.UnverifiableNotReturned:
			return "secret_scanning_not_returned"
		case observation.UnverifiableUninterpretedParts, observation.UnverifiableExistenceUnknown:
		}
	}
	return invariant.Violated[string]("changeplanjson: prerequisite %s unverifiable for %v has no word", p.Prerequisite(), reason)
}

// combinationNotAcceptedWord は、組み合わせの制約 c を満たさないことの語を返す。語を持たない制約は止まる。
func combinationNotAcceptedWord(c settingdef.CombinationConstraint) string {
	if slices.Equal(c.Members, settingdef.MergeMethodsConstraint().Members) {
		return "no_merge_method_enabled"
	}
	return invariant.Violated[string]("changeplanjson: combination constraint %v has no word", c.Members)
}

// referenceAbsentWord は、種類 target の参照するものが存在しない見込みであることの語を返す。
func referenceAbsentWord(target settingdef.ReferenceTarget) string {
	switch target {
	case settingdef.ReferenceBranch:
		return "declared_branch_absent"
	case settingdef.ReferenceEnvironment:
		return "deployment_environments_absent"
	}
	return invariant.UnhandledCase[string](target)
}
