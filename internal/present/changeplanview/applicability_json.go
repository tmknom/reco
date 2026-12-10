package changeplanview

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/present/observationview"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// applicability は、変更予定の適用可能性。理由と文は適用不能のときだけ持つ。
type applicability struct {
	State           string                       `json:"state"`
	Reason          string                       `json:"reason,omitempty"`
	RelatedSettings []observationview.Identifier `json:"related_settings,omitempty"`
	// Message は、default の表示の Applicability: の行の理由と同じ文。文言は表示が決めるため、表示の関数で作り、ここで組み立てない。
	Message string `json:"message,omitempty"`
}

// applicabilityOf は、変更予定 s の適用可能性 a を JSON の表現にする。a は s の判断が持つ。
func applicabilityOf(s changeplan.SettingPlan, a changeplan.Applicability) applicability {
	if a.IsApplicable() {
		return applicability{State: "applicable"}
	}
	reason, related := notApplicableReason(s, a)
	return applicability{State: "not_applicable", Reason: reason, RelatedSettings: related, Message: notApplicableReasonText(s, a)}
}

// notApplicableReason は、変更予定 s の適用不能の判断 a の理由の語と、理由が関わる設定の識別を返す。関わる設定を伴わない理由では nil を返す。
// 語は、理由と、設定によらない列挙 (値を確かめられない理由、公開範囲、参照先の種類) だけから決める (JSON 出力の設計規約の「理由の語は設定の名前を含めない」)。
// 取得条件と値を確かめられない理由は、観測不能の理由と同じ事実を同じ語と同じ関わる設定にするため、observationview.UnavailableReason から引く。
func notApplicableReason(s changeplan.SettingPlan, a changeplan.Applicability) (string, []observationview.Identifier) {
	switch reason := a.Reason(); reason {
	case changeplan.NotApplicableRetrievalConditionUnresolved:
		c, _ := a.RetrievalCondition()
		return observationview.UnavailableReason(observation.UpperSettingState(c.Upper()))
	case changeplan.NotApplicableUnchangeableCondition:
		c, _ := a.VisibilityRetrieval()
		return observationview.UnavailableReason(observation.RepositoryVisibility(c.UnavailableIn))
	case changeplan.NotApplicableUnverifiable, changeplan.NotApplicableDeletedValueUnshowable:
		unverifiable, _ := a.UnverifiableReason()
		return observationview.UnavailableReason(unverifiable)
	case changeplan.NotApplicableResumedValueMayDiffer:
		e, _ := a.ResumedBy()
		return "kept_value_resumable", relatedSettings(s, e.Affected())
	case changeplan.NotApplicablePrerequisiteUnsatisfied:
		p, _ := a.Prerequisite()
		return "prerequisite_not_satisfied", relatedSettings(s, p.Prerequisite())
	case changeplan.NotApplicablePrerequisiteUnverifiable:
		p, _ := a.Prerequisite()
		return unverifiablePrerequisiteWord(a.PrerequisiteUnverifiableReason()), relatedSettings(s, p.Prerequisite())
	case changeplan.NotApplicableCombinationNotAccepted:
		// 満たさないまま残る未管理設定だけを選ばず、制約のすべての設定を出す。未管理設定は、出さないと決めた付随情報のため
		c, _ := a.Combination()
		return "combination_not_accepted", relatedSettings(s, c.Members...)
	case changeplan.NotApplicableOutOfRange:
		return "above_maximum_allowed", nil
	case changeplan.NotApplicableReferenceAbsent:
		return referenceAbsentWord(a.ReferenceTarget()), nil
	}
	return invariant.UnhandledCase[string](a.Reason()), nil
}

// relatedSettings は、変更予定 s が関わる設定の形 keys を、計画と同じ規則で識別にして返す。
func relatedSettings(s changeplan.SettingPlan, keys ...setting.Key) []observationview.Identifier {
	identifiers := make([]observationview.Identifier, len(keys))
	for i, key := range keys {
		identifiers[i] = observationview.IdentifierOf(s.RelatedUnit(key))
	}
	return identifiers
}

// unverifiablePrerequisiteWord は、前提の設定を、値を確かめられない理由 reason で確かめられないことの語を返す。
// 計画は、知らない値か返らなかった値のほかの理由を更新の前提の理由にしないため、ほかの理由では止まる。
func unverifiablePrerequisiteWord(reason observation.UnverifiableReason) string {
	switch reason {
	case observation.UnverifiableUnknownValue:
		return "prerequisite_unknown_value"
	case observation.UnverifiableNotReturned:
		return "prerequisite_not_returned"
	case observation.UnverifiableUninterpretedParts, observation.UnverifiableExistenceUnknown:
		return invariant.Violated[string]("changeplanview: a prerequisite unverifiable for %v has no word", reason)
	}
	return invariant.UnhandledCase[string](reason)
}

// referenceAbsentWord は、種類 target の参照するものが存在しない見込みであることの語を返す。
// 参照先は、属する先と違って変更予定の識別から種類を読めず、ブランチは設定の識別も持たないため、種類を語に残す。
func referenceAbsentWord(target settingdef.ReferenceTarget) string {
	switch target {
	case settingdef.ReferenceBranch:
		return "referenced_branch_absent"
	case settingdef.ReferenceEnvironment:
		return "referenced_environment_absent"
	}
	return invariant.UnhandledCase[string](target)
}
