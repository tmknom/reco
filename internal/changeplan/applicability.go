package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// Applicability は、変更予定 (不一致または比較不能と照合した設定) を安全に変更できるかの判断で、適用可能か適用不能のどちらか。
// 一致した設定が判断を持たないことは Judgment が表す。ゼロ値は適用可能とは読まれず、理由のない適用不能として読まれる。
// フィールドを公開しないのは、適用不能だけが理由を伴い、理由に添える事実、値を確かめられない理由、組み合わせ、上限、参照先、解釈しなかったものは
// 伴う理由のときだけ持つ状態を、Applicable と、理由ごとのコンストラクタを通してしか作れなくするため。
type Applicability struct {
	applicable                     bool
	reason                         NotApplicableReason
	retrievalCondition             settingdef.RetrievalUnderUpperState
	visibilityRetrieval            settingdef.RetrievalInVisibility
	unverifiableReason             observation.UnverifiableReason
	resumedBy                      settingdef.ValueSideEffect
	prerequisite                   settingdef.UpdatePrerequisite
	prerequisiteUnverifiableReason observation.UnverifiableReason
	combination                    settingdef.CombinationConstraint
	unmanagedSettings              []setting.Key
	maximumAllowed                 int
	referenceTarget                settingdef.ReferenceTarget
	absentNames                    []string
	uninterpretedParts             []observation.UninterpretedPart
}

// NotApplicableReason は、変更予定が適用不能である理由。文言は表示が決める。どの理由も、理由を説明する事実か値を伴う。
// ゼロ値は適用不能でないことを表し、定義済みの理由と取り違えないよう定数は 1 から始める。
type NotApplicableReason int

const (
	// NotApplicableRetrievalConditionUnresolved は、上位の設定の状態の取得条件が成り立たず、同じリポジトリの期待状態も成り立たせないこと。取得条件を伴う。
	NotApplicableRetrievalConditionUnresolved NotApplicableReason = iota + 1
	// NotApplicableUnchangeableCondition は、リポジトリの公開範囲のために設定を観測できず、reco は公開範囲を変えないこと。公開範囲の取得条件を伴う。
	NotApplicableUnchangeableCondition
	// NotApplicableUnverifiable は、現在の値を確かめられないこと。値を確かめられない理由と、理由が解釈しない部分なら解釈しなかったものを伴う。
	NotApplicableUnverifiable
	// NotApplicableDeletedValueUnshowable は、削除で失われる値の全体を承認の前に示せないこと。値を確かめられない理由と、理由が解釈しない部分なら解釈しなかったものを伴う。
	// 伴うものは NotApplicableUnverifiable と同じだが、判断の由来 (不一致の削除) が違うため分ける。
	NotApplicableDeletedValueUnshowable
	// NotApplicableResumedValueMayDiffer は、変更予定が起こす設定を保たれる状態に戻し、GitHub が残していた受ける設定の効力が戻り得るため、
	// 副作用のあとの値と同じ受ける設定の期待値を確かめられないこと。戻る副作用の事実を伴う。
	NotApplicableResumedValueMayDiffer
	// NotApplicablePrerequisiteUnsatisfied は、更新の前提が、更新の時点に成り立たない見込みであること。成り立たない前提を伴う。
	NotApplicablePrerequisiteUnsatisfied
	// NotApplicablePrerequisiteUnverifiable は、満たさないときの応答が拒否でない更新の前提の、前提の設定を値を確かめられない理由で観測できず、
	// 同じリポジトリの期待状態も前提を成り立たせないこと。前提と、値を確かめられない理由を伴う。
	// 成り立たないとは確かめていないため、NotApplicablePrerequisiteUnsatisfied と分ける。
	NotApplicablePrerequisiteUnverifiable
	// NotApplicableCombinationNotAccepted は、更新後の値の組み合わせが組み合わせの制約を満たさないこと。制約と、満たさないまま残る未管理設定を伴う。
	NotApplicableCombinationNotAccepted
	// NotApplicableOutOfRange は、期待値が、計画時に観測した設定できる値の範囲の上限を超えること。上限を伴う。
	NotApplicableOutOfRange
	// NotApplicableReferenceAbsent は、期待値が参照するものが、更新の時点に存在しない見込みであること。参照先の種類と、存在しない名前を伴う。
	NotApplicableReferenceAbsent
)

// NotApplicableReasons は、すべての適用不能の理由を宣言の並びで返す。
func NotApplicableReasons() []NotApplicableReason {
	return []NotApplicableReason{
		NotApplicableRetrievalConditionUnresolved, NotApplicableUnchangeableCondition, NotApplicableUnverifiable, NotApplicableDeletedValueUnshowable,
		NotApplicableResumedValueMayDiffer, NotApplicablePrerequisiteUnsatisfied, NotApplicablePrerequisiteUnverifiable,
		NotApplicableCombinationNotAccepted, NotApplicableOutOfRange, NotApplicableReferenceAbsent,
	}
}

// Applicable は、適用可能の判断を返す。
func Applicable() Applicability {
	return Applicability{applicable: true}
}

// NotApplicableUnresolvedCondition は、上位の設定の状態の取得条件 c が成り立たず、同じリポジトリの期待状態も成り立たせないことによる適用不能の判断を返す。
func NotApplicableUnresolvedCondition(c settingdef.RetrievalUnderUpperState) Applicability {
	return Applicability{reason: NotApplicableRetrievalConditionUnresolved, retrievalCondition: c}
}

// NotApplicableUnchangeable は、公開範囲の取得条件 c のために設定を観測できないことによる適用不能の判断を返す。
func NotApplicableUnchangeable(c settingdef.RetrievalInVisibility) Applicability {
	return Applicability{reason: NotApplicableUnchangeableCondition, visibilityRetrieval: c}
}

// NotApplicableUnverifiableValue は、現在の値を、値を確かめられない理由 reason で確かめられないことによる適用不能の判断を返す。
// parts は、理由が解釈しない部分のときの解釈しなかったもの (notApplicableForUnverifiable)。
func NotApplicableUnverifiableValue(reason observation.UnverifiableReason, parts []observation.UninterpretedPart) Applicability {
	return notApplicableForUnverifiable(NotApplicableUnverifiable, reason, parts)
}

// NotApplicableUnshowableDeletedValue は、削除で失われる値の全体を、値を確かめられない理由 reason で示せないことによる適用不能の判断を返す。
// parts は、理由が解釈しない部分のときの解釈しなかったもの (notApplicableForUnverifiable)。
func NotApplicableUnshowableDeletedValue(reason observation.UnverifiableReason, parts []observation.UninterpretedPart) Applicability {
	return notApplicableForUnverifiable(NotApplicableDeletedValueUnshowable, reason, parts)
}

// NotApplicableResumedValue は、戻る副作用 e の受ける設定の効力が戻り得て、宣言した値を確かめられないことによる適用不能の判断を返す。
func NotApplicableResumedValue(e settingdef.ValueSideEffect) Applicability {
	return Applicability{reason: NotApplicableResumedValueMayDiffer, resumedBy: e}
}

// NotApplicableUnsatisfiedPrerequisite は、更新の前提 p が更新の時点に成り立たない見込みであることによる適用不能の判断を返す。
func NotApplicableUnsatisfiedPrerequisite(p settingdef.UpdatePrerequisite) Applicability {
	return Applicability{reason: NotApplicablePrerequisiteUnsatisfied, prerequisite: p}
}

// NotApplicableUnverifiablePrerequisite は、更新の前提 p の前提の設定を、値を確かめられない理由 reason で観測できないことによる適用不能の判断を返す。
// 理由は知らない値か返らなかった値に限る。ほかの理由は、表示が何を確かめられないのかを示せないため止まる。
func NotApplicableUnverifiablePrerequisite(p settingdef.UpdatePrerequisite, reason observation.UnverifiableReason) Applicability {
	if reason != observation.UnverifiableUnknownValue && reason != observation.UnverifiableNotReturned {
		return invariant.Violated[Applicability]("changeplan: prerequisite %s is unverifiable for an unexpected reason %v", p.Prerequisite(), reason)
	}
	return Applicability{reason: NotApplicablePrerequisiteUnverifiable, prerequisite: p, prerequisiteUnverifiableReason: reason}
}

// NotApplicableCombination は、組み合わせの制約 c を満たさない組み合わせが更新後に残ることによる適用不能の判断を返す。
// unmanaged は、満たさないまま残る未管理設定。未管理設定のない判断は、どれを直せばよいかを表示が示せないため止まる。
func NotApplicableCombination(c settingdef.CombinationConstraint, unmanaged []setting.Key) Applicability {
	if len(unmanaged) == 0 {
		return invariant.Violated[Applicability]("changeplan: combination not accepted without unmanaged settings")
	}
	return Applicability{reason: NotApplicableCombinationNotAccepted, combination: c, unmanagedSettings: slices.Clone(unmanaged)}
}

// NotApplicableAboveMaximum は、期待値が計画時に観測した設定できる値の範囲の上限 maximum を超えることによる適用不能の判断を返す。
func NotApplicableAboveMaximum(maximum int) Applicability {
	return Applicability{reason: NotApplicableOutOfRange, maximumAllowed: maximum}
}

// NotApplicableAbsentReference は、期待値が参照する種類 target のもののうち、名前 names のものが更新の時点に存在しない見込みであることによる適用不能の判断を返す。
// 名前のない判断は、どの名前を直せばよいかを表示が示せないため止まる。
func NotApplicableAbsentReference(target settingdef.ReferenceTarget, names []string) Applicability {
	if len(names) == 0 {
		return invariant.Violated[Applicability]("changeplan: reference absent without names")
	}
	return Applicability{reason: NotApplicableReferenceAbsent, referenceTarget: target, absentNames: slices.Clone(names)}
}

// notApplicableForUnverifiable は、値を確かめられない理由 reason を伴う理由 notApplicable の適用不能の判断を返す。
// 解釈しなかったもの parts は、理由が解釈しない部分のときだけ、一つ以上を持つ。解釈しなかったもののない解釈しない部分は、何を示せないのかを表示が示せず、
// ほかの理由の解釈しなかったものは、理由と食い違うため止まる。
func notApplicableForUnverifiable(notApplicable NotApplicableReason, reason observation.UnverifiableReason, parts []observation.UninterpretedPart) Applicability {
	if (reason == observation.UnverifiableUninterpretedParts) != (len(parts) > 0) {
		return invariant.Violated[Applicability]("changeplan: unverifiable reason %v with %d uninterpreted parts", reason, len(parts))
	}
	return Applicability{reason: notApplicable, unverifiableReason: reason, uninterpretedParts: slices.Clone(parts)}
}

// IsApplicable は、適用可能と判断したかを返す。
func (a Applicability) IsApplicable() bool {
	return a.applicable
}

// Reason は、適用不能の理由を返す。適用不能でなければゼロ値を返す。
func (a Applicability) Reason() NotApplicableReason {
	return a.reason
}

// RetrievalCondition は、適用不能の理由に添える、成り立たない上位の設定の状態の取得条件と真を返す。取得条件を伴う理由でなければ偽を返す。
func (a Applicability) RetrievalCondition() (settingdef.RetrievalUnderUpperState, bool) {
	return a.retrievalCondition, a.reason == NotApplicableRetrievalConditionUnresolved
}

// VisibilityRetrieval は、適用不能の理由に添える、公開範囲の取得条件と真を返す。公開範囲の取得条件を伴う理由でなければ偽を返す。
func (a Applicability) VisibilityRetrieval() (settingdef.RetrievalInVisibility, bool) {
	return a.visibilityRetrieval, a.reason == NotApplicableUnchangeableCondition
}

// UnverifiableReason は、適用不能の理由に添える、値を確かめられない理由と真を返す。値を確かめられない理由を伴う理由でなければ偽を返す。
func (a Applicability) UnverifiableReason() (observation.UnverifiableReason, bool) {
	return a.unverifiableReason, a.reason == NotApplicableUnverifiable || a.reason == NotApplicableDeletedValueUnshowable
}

// ResumedBy は、適用不能の理由に添える、受ける設定の効力を戻し得る副作用と真を返す。副作用を伴う理由でなければ偽を返す。
func (a Applicability) ResumedBy() (settingdef.ValueSideEffect, bool) {
	return a.resumedBy, a.reason == NotApplicableResumedValueMayDiffer
}

// Prerequisite は、適用不能の理由に添える更新の前提と真を返す。前提を伴う理由でなければ偽を返す。
func (a Applicability) Prerequisite() (settingdef.UpdatePrerequisite, bool) {
	if a.reason != NotApplicablePrerequisiteUnsatisfied && a.reason != NotApplicablePrerequisiteUnverifiable {
		return settingdef.UpdatePrerequisite{}, false
	}
	return a.prerequisite, true
}

// PrerequisiteUnverifiableReason は、適用不能の理由に添える、前提の設定の値を確かめられない理由を返す。伴わなければゼロ値を返す。
func (a Applicability) PrerequisiteUnverifiableReason() observation.UnverifiableReason {
	return a.prerequisiteUnverifiableReason
}

// Combination は、適用不能の理由に添える組み合わせの制約と真を返す。制約を伴う理由でなければ偽を返す。
func (a Applicability) Combination() (settingdef.CombinationConstraint, bool) {
	return a.combination, a.reason == NotApplicableCombinationNotAccepted
}

// UnmanagedSettings は、適用不能の理由に添える、組み合わせの制約を満たさないまま残る未管理設定を返す。伴わなければ nil を返す。
func (a Applicability) UnmanagedSettings() []setting.Key {
	return slices.Clone(a.unmanagedSettings)
}

// MaximumAllowed は、適用不能の理由に添える、計画時に観測した上限を返す。伴わなければ 0 を返す。
func (a Applicability) MaximumAllowed() int {
	return a.maximumAllowed
}

// ReferenceTarget は、適用不能の理由に添える、存在しない見込みの参照先の種類を返す。伴わなければゼロ値を返す。
func (a Applicability) ReferenceTarget() settingdef.ReferenceTarget {
	return a.referenceTarget
}

// AbsentNames は、適用不能の理由に添える、存在しない見込みの参照先の名前を、期待値の並びで返す。伴わなければ nil を返す。
func (a Applicability) AbsentNames() []string {
	return slices.Clone(a.absentNames)
}

// UninterpretedParts は、適用不能の理由に添える、解釈しなかったものを観測の並びで返す。伴わなければ nil を返す。
func (a Applicability) UninterpretedParts() []observation.UninterpretedPart {
	return slices.Clone(a.uninterpretedParts)
}

// judge は、照合した管理設定 s を、照合結果と、変更予定であればその適用可能性の判断にする。
// 適用可能性は、s の観測結果と、同じリポジトリの照合した管理設定 settings の期待値と、
// 計画時の観測結果 observed (同じ設定の領域の未管理設定の値) と、設定の定義 definitions の事実から、変更予定を安全に適用できるかを判断したもの。
func judge(s reconciledSetting, settings []reconciledSetting, observed observation.Result, definitions settingdef.Definitions) Judgment {
	switch s.Result {
	case Match:
		return MatchJudgment()
	case Mismatch:
		return MismatchJudgment(mismatchApplicability(s, settings, observed, definitions))
	case NotComparable:
		return NotComparableJudgment(notComparableApplicability(s, settings, observed, definitions))
	}
	return invariant.UnhandledCase[Judgment](s.Result)
}

// mismatchApplicability は、不一致の変更予定 s の適用可能性を判断する。
// 削除で失われる値、更新の前提、値の範囲、組み合わせの制約、参照するものの存在、効力の再開の順に確かめ、最初の適用不能を返す。
// 一つの設定が二つ以上の種類の事実を持つことはないため、事実の種類の順は判断を変えない。
func mismatchApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result, definitions settingdef.Definitions) Applicability {
	// 削除は Environment の中の設定をすべて消すため、失われる値の全体を承認の前に示せなければ適用しない。同じリポジトリのほかの宣言では解消しない
	if a, ok := unshowableDeletedValue(s); ok {
		return a
	}
	key := s.Unit.Key()
	if a, ok := prerequisiteApplicability(s, settings, observed, definitions.PrerequisitesOf(key)); ok {
		return a
	}
	if r, ok := definitions.ValueRangeOf(key); ok {
		if a, ok := rangeApplicability(s, observed, r); ok {
			return a
		}
	}
	if c, ok := definitions.CombinationConstraintOf(key); ok {
		if a, ok := combinationApplicability(s, settings, observed, c); ok {
			return a
		}
	}
	if a, ok := referenceApplicability(s, settings, observed, definitions.ReferencesOf(key)); ok {
		return a
	}
	if a, ok := resumedValueApplicability(s, settings, definitions); ok {
		return a
	}
	return Applicable()
}

// notComparableApplicability は、比較不能の変更予定 s の適用可能性を、観測不能の理由ごとに一般規則で判断する。
// 値を確かめられない理由は設定によらず適用不能とし (ドメインモデルの照合結果と適用可能性)、取得条件の理由は、設定の定義にその取得条件の事実がある設定に限って判断する。
// 事実のない組を適用可能として黙って通さないよう止まる。
func notComparableApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result, definitions settingdef.Definitions) Applicability {
	reason := s.Observed.UnavailableReason()
	switch reason := reason.(type) {
	case observation.UnverifiableReason:
		return unverifiableApplicability(s, reason)
	case observation.UpperSettingStateCondition:
		if a, ok := retrievalConditionApplicability(s, settings, definitions, reason.Upper()); ok {
			return a
		}
	case observation.VisibilityCondition:
		if a, ok := visibilityApplicability(s, definitions, reason.Visibility()); ok {
			return a
		}
	case observation.ParentExistenceCondition:
		if a, ok := absentParentApplicability(s, settings, observed, definitions, reason.Parent()); ok {
			return a
		}
	}
	return invariant.Violated[Applicability]("changeplan: %s is not comparable for an unexpected reason %v", s.Unit.String(), reason)
}

// unverifiableApplicability は、値を確かめられない理由 reason で比較不能な変更予定 s を、理由を伴う適用不能と判断する。
// 現在の値を確かめられなければ、変更で失われる値も、変更が期待状態に届いたかも承認の前に確かめられない。同じリポジトリのほかの宣言では解消しない。
// 理由が解釈しない部分なら、s の解釈しなかったものを伴う。
func unverifiableApplicability(s reconciledSetting, reason observation.UnverifiableReason) Applicability {
	return NotApplicableUnverifiableValue(reason, s.UninterpretedParts)
}

// retrievalConditionApplicability は、上位の設定 upper が上位の設定の状態の取得条件の求める状態にないために比較不能な変更予定 s の適用可能性と真を返す。
// 成り立たない取得条件は、s の設定から上位の連なりをたどり、上位が upper のものである。連なりに upper がなければ偽を返す。
// 同じリポジトリの期待状態が取得条件を成り立たせれば (resolvesRetrievalCondition)、再開する値の規則を当てて判断する。成り立たせなければ、取得条件を伴う適用不能とする。
// reco は宣言なしに上位の設定を変えないため。
func retrievalConditionApplicability(s reconciledSetting, settings []reconciledSetting, definitions settingdef.Definitions, upper setting.Key) (Applicability, bool) {
	c, ok := definitions.UpperStateRetrievalExplaining(s.Unit.Key(), upper)
	if !ok {
		return Applicability{}, false
	}
	if !resolvesRetrievalCondition(c, s.Unit, settings, definitions) {
		return NotApplicableUnresolvedCondition(c), true
	}
	if a, ok := resumedValueApplicability(s, settings, definitions); ok {
		return a, true
	}
	return Applicable(), true
}

// resolvesRetrievalCondition は、管理の単位 unit と同じリポジトリの照合した管理設定 settings の期待状態が、取得条件 c を成り立たせるかを返す。
// 上位の設定の期待値が求める状態を満たすか、宣言したどれかの設定 (unit を含む) の期待値が含む状態が満たせば成り立たせる。
func resolvesRetrievalCondition(c settingdef.RetrievalUnderUpperState, unit setting.Unit, settings []reconciledSetting, definitions settingdef.Definitions) bool {
	if upper, ok := reconciledSettingOf(settings, relatedUnit(unit, c.Upper())); ok && c.Required().SatisfiedBy(upper.Desired) {
		return true
	}
	return slices.ContainsFunc(settings, func(declared reconciledSetting) bool {
		return impliesRetrievalCondition(declared.Unit.Key(), c, definitions)
	})
}

// visibilityApplicability は、リポジトリが公開範囲 visibility であるために比較不能な変更予定 s を、公開範囲の取得条件を伴う適用不能と判断し、真を返す。
// 取得条件は s の設定か上位の連なりが持つもので、その公開範囲で観測できないとする事実がなければ偽を返す。
// 公開範囲は reco が変える設定ではないため、同じリポジトリのほかの宣言では解消しない。
func visibilityApplicability(s reconciledSetting, definitions settingdef.Definitions, visibility repository.Visibility) (Applicability, bool) {
	c, ok := definitions.VisibilityRetrievalOf(s.Unit.Key())
	if !ok || c.UnavailableIn != visibility {
		return Applicability{}, false
	}
	return NotApplicableUnchangeable(c), true
}

// resumedValueApplicability は、変更予定 s が入れる状態 (stateEntries) が、起こす設定を戻すと戻る副作用の保たれる状態に起こす設定を戻し、
// 宣言した受ける設定の期待値が副作用のあとの値と同じとき、その副作用を伴う適用不能の判断と真を返す。当たらなければ偽を返す。
// GitHub が残していた受ける設定の効力が戻り得て、宣言した値になったかを承認の前に確かめられないため。
// 受ける設定を公開範囲の取得条件で観測しないリポジトリでは、受ける設定の宣言が公開範囲で適用不能になるため当てない。
func resumedValueApplicability(s reconciledSetting, settings []reconciledSetting, definitions settingdef.Definitions) (Applicability, bool) {
	for _, entry := range stateEntries(s.Unit, s.Result, s.Observed, s.Desired, definitions) {
		for _, e := range restoredSideEffectsOf(entry, definitions) {
			affected, declared := reconciledSettingOf(settings, relatedUnit(s.Unit, e.Affected()))
			if declared && affected.Desired.Equal(e.After()) && !isUnavailableForVisibility(affected.Observed) {
				return NotApplicableResumedValue(e), true
			}
		}
	}
	return Applicability{}, false
}

// unshowableDeletedValue は、変更予定 s が Environment の削除で、計画時に観測した Environment の削除で失われる値の全体を示せないとき、
// 適用不能の判断と真を返す。削除の変更予定でない計画と、失われる値を示せる削除では偽を返す。
// 示せるかと理由は reconcile が入れた削除で失われるもの (s.EnvironmentDeletionLoss) と示せない理由 (s.DeletedValueUnavailableReason) で決め、観測を引き直さない。
// 同じ観測から二度導いて判断を食い違わせないため。
// 理由が解釈しない部分なら解釈しなかったもの (s.UninterpretedParts) を伴う。失われる値の観測が作らない理由は、別の理由の文言で示さないよう止まる。
func unshowableDeletedValue(s reconciledSetting) (Applicability, bool) {
	if !isEnvironmentDeletion(s.Unit, s.Result, s.Desired) || s.EnvironmentDeletionLoss != nil {
		return Applicability{}, false
	}
	switch reason := s.DeletedValueUnavailableReason; reason {
	case observation.UnverifiableUninterpretedParts, observation.UnverifiableUnknownValue, observation.UnverifiableNotReturned:
		return NotApplicableUnshowableDeletedValue(reason.(observation.UnverifiableReason), s.UninterpretedParts), true
	default:
		return invariant.Violated[Applicability]("changeplan: %s cannot show its deleted value for an unexpected reason %v", s.Unit.String(), reason), true
	}
}

// prerequisiteApplicability は、変更予定 s の設定を依存する設定とする更新の前提 prerequisites のうち、s の期待値への変更が要するものを順に判断し、
// 最初に成り立たないか確かめられない前提による適用不能の判断と真を返す。どの前提も成り立つと見込めるか、要する前提がなければ偽を返す。
// s が自分の更新操作を送らずに期待値になる (sendsNoUpdate) なら、前提を当てない。
// 適用不能を返すのは次のときである。
//   - s の値を、前提の設定の変更が同じ変更計画で最後に決め (valueDecidedByOtherChange)、期待値と違う。自分の更新を先に送っても、あとの前提の設定の変更が値を変えて期待値にならず、
//     後に送れば前提が崩れた状態で送ることになるため、前提が成り立たない
//   - 前提の設定の更新の時点の観測値も、同じリポジトリの期待値も、求める状態を満たさない。前提が成り立たない (unsatisfiedPrerequisite)
//   - 満たさないときの応答が拒否でない前提で、前提の設定が知らない値か返らなかった値のために観測できず、期待値も求める状態を満たさない。前提を確かめられない (unsatisfiedPrerequisite)
func prerequisiteApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result, prerequisites []settingdef.UpdatePrerequisite) (Applicability, bool) {
	if sendsNoUpdate(s, settings) {
		return Applicability{}, false
	}
	_, decidedBy, decided := valueDecidedByOtherChange(s, settings)
	for _, p := range prerequisites {
		if !p.AppliesTo(s.Desired) {
			continue
		}
		if decided && decidedBy == p.Prerequisite() {
			return NotApplicableUnsatisfiedPrerequisite(p), true
		}
		if a, ok := unsatisfiedPrerequisite(s, settings, observed, p); ok {
			return a, true
		}
	}
	return Applicability{}, false
}

// unsatisfiedPrerequisite は、変更予定 s の更新の前提 p が成り立たないか確かめられないときの適用不能の判断と真を返す。成り立つと見込めれば偽を返す。
// 前提は、更新の時点の前提の設定の観測値か、同じリポジトリの期待値が求める状態を満たせば成り立つと見込む。期待値どうしは互いの状態を含まないため、s 自身の期待値からは決めない。
// 前提を成り立たせる変更は計画の並びで s より先に、前提を崩す変更は実行の順序で s より後に実行する (executionOrder)。計画時に成り立つ前提は、同じ変更計画が崩しても成り立つと見込めるため。
// 前提の設定が知らない値か返らなかった値で観測できないとき、応答が拒否の前提は成り立つと見込む。見込みが誤っていても GitHub が拒否して何も変えず、
// 更新操作の失敗として現れるため。応答が拒否でない前提は、反映されない更新を成功と取り違えないよう、確かめられないことを理由に適用不能にする。
// 前提の設定がほかの理由で観測できない形は、同じ取得から生じないため止まる。
func unsatisfiedPrerequisite(s reconciledSetting, settings []reconciledSetting, observed observation.Result, p settingdef.UpdatePrerequisite) (Applicability, bool) {
	unit := relatedUnit(s.Unit, p.Prerequisite())
	atUpdate := observedAtUpdate(unit, settings, observed)
	current, ok := atUpdate.Value()
	if ok && p.Required().SatisfiedBy(current) {
		return Applicability{}, false
	}
	if declared, declares := reconciledSettingOf(settings, unit); declares && p.Required().SatisfiedBy(declared.Desired) {
		return Applicability{}, false
	}
	if ok {
		return NotApplicableUnsatisfiedPrerequisite(p), true
	}
	if reason, unverifiable := atUpdate.UnavailableReason().(observation.UnverifiableReason); unverifiable &&
		(reason == observation.UnverifiableUnknownValue || reason == observation.UnverifiableNotReturned) {
		if p.Response() == settingdef.ResponseRejected {
			return Applicability{}, false
		}
		return NotApplicableUnverifiablePrerequisite(p, reason), true
	}
	return invariant.Violated[Applicability]("changeplan: prerequisite %s of %s is unavailable for an unexpected reason %v", unit.String(), s.Unit.String(), atUpdate.UnavailableReason()), true
}

// rangeApplicability は、変更予定 s の期待値が、設定できる値の範囲 r の、計画時に観測した上限を超えるとき、適用不能の判断と真を返す。上限以下なら偽を返す。
func rangeApplicability(s reconciledSetting, observed observation.Result, r settingdef.ValueRange) (Applicability, bool) {
	maximum := observed.MaximumAllowed(s.Unit)
	if r.Magnitude(s.Desired) > maximum {
		return NotApplicableAboveMaximum(maximum), true
	}
	return Applicability{}, false
}

// combinationApplicability は、不一致の変更予定 s の組み合わせの制約 c のメンバーが、同じリポジトリの照合した管理設定 settings (s を含む) と
// 計画時の観測結果 observed から求めた更新後の値ですべて無効になるとき、無効のまま残る未管理のメンバーを制約の並びで伴う適用不能の判断と真を返す。
// 当たらなければ偽を返す。宣言していないメンバーは reco が変えないため、計画時の観測値のまま残るとみなす。
// すべてのメンバーを無効と宣言した組み合わせは入力検証が拒否するため、無効のまま残る未管理のメンバーがなければ止まる。
func combinationApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result, c settingdef.CombinationConstraint) (Applicability, bool) {
	var unmanaged []setting.Key
	for _, key := range c.Members {
		unit := relatedUnit(s.Unit, key)
		if declared, ok := reconciledSettingOf(settings, unit); ok {
			if declared.Desired.Bool() {
				return Applicability{}, false
			}
			continue
		}
		if v, ok := observed.Setting(unit).Value(); ok && v.Bool() {
			return Applicability{}, false
		}
		unmanaged = append(unmanaged, key)
	}
	if len(unmanaged) == 0 {
		return invariant.Violated[Applicability]("changeplan: every member of the combination constraint is declared false with %s", s.Unit.Key()), true
	}
	return NotApplicableCombination(c, unmanaged), true
}

// referenceApplicability は、作成か値の変更の変更予定 s の期待値が参照するもの references のうち、更新の時点に存在しない見込みのものがあれば、
// 最初の参照の存在しない名前を期待値の並びで伴う適用不能の判断と真を返す。すべて存在する見込みか、削除の変更予定なら偽を返す。
// 参照先の存在の読み方は参照先の種類で決まる (absentReferences)。
func referenceApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result, references []settingdef.Reference) (Applicability, bool) {
	if isDeletion(s.Result, s.Desired) {
		return Applicability{}, false
	}
	for _, r := range references {
		if absent := absentReferences(s, settings, observed, r); len(absent) > 0 {
			return NotApplicableAbsentReference(r.Target(), absent), true
		}
	}
	return Applicability{}, false
}

// absentReferences は、変更予定 s の期待値が参照 r で名指すもののうち、更新の時点に存在しない見込みの名前を、期待値の並びで返す。
// ブランチは、計画時の観測が名指して読んだ存在で決める (General の設計の適用可能性と副作用)。reco はブランチを作らず消さない。
// Environment は、計画時の一覧に同じ変更計画の作成と削除を反映した名前と、綴りの完全一致で比べる (Rulesets の設計の適用可能性と副作用)。
// 名前を持たない期待値では一覧を読まない。observed は名前を持つ参照を宣言したリポジトリでだけ一覧を読んでいるため (planScope)。
func absentReferences(s reconciledSetting, settings []reconciledSetting, observed observation.Result, r settingdef.Reference) []string {
	switch r.Target() {
	case settingdef.ReferenceBranch:
		var absent []string
		for _, name := range r.Names(s.Desired) {
			if !observed.NamedBranchExists(name) {
				absent = append(absent, name)
			}
		}
		return absent
	case settingdef.ReferenceEnvironment:
		names := r.Names(s.Desired)
		if len(names) == 0 {
			return nil
		}
		existing := environmentNamesAtUpdate(settings, observed)
		var absent []string
		for _, name := range names {
			if _, ok := existing[name]; !ok {
				absent = append(absent, name)
			}
		}
		return absent
	}
	return invariant.UnhandledCase[[]string](r.Target())
}

// environmentNamesAtUpdate は、同じ変更計画の Environment の作成と削除を実行したあとに存在する見込みの Environment の名前を、GitHub 上の綴りで返す。
// 名前の数は reco が制御しない観測値のため、引くたびに走査しないよう集合で返す。
func environmentNamesAtUpdate(settings []reconciledSetting, observed observation.Result) map[string]struct{} {
	existing := observed.Environments().Existing
	names := make(map[string]struct{}, len(existing))
	for _, e := range existing {
		names[e.Name] = struct{}{}
	}
	for _, s := range settings {
		switch {
		case isEnvironmentCreation(s.Unit, s.Result, s.Observed):
			names[s.Unit.Environment().String()] = struct{}{}
		case isEnvironmentDeletion(s.Unit, s.Result, s.Desired):
			for name := range names {
				if s.Unit.Environment().Compare(name) == setting.NameSame {
					delete(names, name)
				}
			}
		}
	}
	return names
}
