package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// Applicability は、変更予定 (不一致または比較不能と照合した設定) を安全に変更できるかの判断で、適用可能か適用不能のどちらか。
// 一致した設定が判断を持たないことは Judgment が表す。ゼロ値は適用可能とは読まれず、理由のない適用不能として読まれる。
// フィールドを公開しないのは、適用不能だけが理由を伴い、理由に添える前提、組み合わせ、上限、参照先、解釈しなかったものは伴う理由のときだけ持つ状態を、
// Applicable、NotApplicable と、伴うものを持つ理由ごとのコンストラクタを通してしか作れなくするため。
type Applicability struct {
	applicable                     bool
	reason                         NotApplicableReason
	prerequisite                   settingdef.UpdatePrerequisite
	prerequisiteUnverifiableReason observation.UnverifiableReason
	combination                    settingdef.CombinationConstraint
	unmanagedSettings              []setting.Key
	maximumAllowed                 int
	referenceTarget                settingdef.ReferenceTarget
	absentNames                    []string
	uninterpretedParts             []observation.UninterpretedPart
}

// NotApplicableReason は、変更予定が適用不能である理由。文言は表示が決める。
// ゼロ値は適用不能でないことを表し、定義済みの理由と取り違えないよう定数は 1 から始める。
type NotApplicableReason int

const (
	// NotApplicableActionsDisabled は、Actions が無効で、同じリポジトリの期待状態が Actions の有効を含まないこと。
	NotApplicableActionsDisabled NotApplicableReason = iota + 1
	// NotApplicablePublicRepository は、リポジトリが公開で、その設定が公開リポジトリに適用されないこと。
	NotApplicablePublicRepository
	// NotApplicableExistenceUnknown は、宣言の名前と同じかどうかを判定できない名前のリポジトリリソースがあり、宣言の名前のリポジトリリソースが存在するかを確かめられないこと。
	NotApplicableExistenceUnknown
	// NotApplicablePrivateRepository は、リポジトリが非公開で、その設定を非公開リポジトリでは変えられないこと。
	// 設定が非公開リポジトリに適用されないのか、reco が非公開リポジトリでは扱わないのかは、表示が設定から決める。
	NotApplicablePrivateRepository
	// NotApplicableUninterpretedParts は、存在するリポジトリリソースの値か、削除で失われる中の設定が、reco の解釈しない部分を含むこと。
	NotApplicableUninterpretedParts
	// NotApplicableUnknownValue は、現在の値が reco の知らない値であること。
	NotApplicableUnknownValue
	// NotApplicableNotReturned は、GitHub が現在の値を返さなかったこと。
	NotApplicableNotReturned
	// NotApplicableDefaultSetupNotConfigured は、CodeQL Default setup が未構成で、同じリポジトリの期待状態が構成済みを含まないこと。
	NotApplicableDefaultSetupNotConfigured
	// NotApplicableDefaultSetupResumable は、Actions を有効にする変更予定で、同じ公開リポジトリの期待状態が CodeQL Default setup の未構成を含み、
	// Actions を有効にすると GitHub が残していた構成が戻り得るため、宣言した未構成を確かめられないこと。
	NotApplicableDefaultSetupResumable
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
		NotApplicableActionsDisabled, NotApplicablePublicRepository, NotApplicableExistenceUnknown, NotApplicablePrivateRepository,
		NotApplicableUninterpretedParts, NotApplicableUnknownValue, NotApplicableNotReturned, NotApplicableDefaultSetupNotConfigured,
		NotApplicableDefaultSetupResumable, NotApplicablePrerequisiteUnsatisfied, NotApplicablePrerequisiteUnverifiable,
		NotApplicableCombinationNotAccepted, NotApplicableOutOfRange, NotApplicableReferenceAbsent,
	}
}

// Applicable は、適用可能の判断を返す。
func Applicable() Applicability {
	return Applicability{applicable: true}
}

// NotApplicable は、伴うものを持たない理由 reason による適用不能の判断を返す。
// 理由がないか、伴うものを持つ理由は、表示が対処を示せないため止まる。伴うものを持つ理由は、理由ごとのコンストラクタで作る。
func NotApplicable(reason NotApplicableReason) Applicability {
	switch reason {
	case NotApplicableActionsDisabled, NotApplicablePublicRepository, NotApplicableExistenceUnknown, NotApplicablePrivateRepository,
		NotApplicableUnknownValue, NotApplicableNotReturned, NotApplicableDefaultSetupNotConfigured, NotApplicableDefaultSetupResumable:
		return Applicability{reason: reason}
	case NotApplicableUninterpretedParts, NotApplicablePrerequisiteUnsatisfied, NotApplicablePrerequisiteUnverifiable,
		NotApplicableCombinationNotAccepted, NotApplicableOutOfRange, NotApplicableReferenceAbsent:
	}
	return invariant.Violated[Applicability]("changeplan: not-applicable reason %d needs what it accompanies", int(reason))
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

// NotApplicableUninterpreted は、値か削除で失われる中の設定が、解釈しなかったもの parts を含むことによる適用不能の判断を返す。
// 解釈しなかったもののない判断は、何を示せないのかを表示が示せないため止まる。
func NotApplicableUninterpreted(parts []observation.UninterpretedPart) Applicability {
	if len(parts) == 0 {
		return invariant.Violated[Applicability]("changeplan: uninterpreted parts without any part")
	}
	return Applicability{reason: NotApplicableUninterpretedParts, uninterpretedParts: slices.Clone(parts)}
}

// IsApplicable は、適用可能と判断したかを返す。
func (a Applicability) IsApplicable() bool {
	return a.applicable
}

// Reason は、適用不能の理由を返す。適用不能でなければゼロ値を返す。
func (a Applicability) Reason() NotApplicableReason {
	return a.reason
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
	if resumesDefaultSetupAgainstNotConfigured(s, settings, observed) {
		return NotApplicable(NotApplicableDefaultSetupResumable)
	}
	return Applicable()
}

// notComparableApplicability は、比較不能の変更予定 s の適用可能性を、観測不能の理由ごとに判断する。
// 知らない値と値が返らなかったことは設定によらず適用不能とし (ドメインモデルの照合結果と適用可能性)、ほかの理由は設定ごとの設計の遷移表に挙がる設定に限って判断する。
// 遷移表にない組を適用可能として黙って通さないよう止まる。
func notComparableApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result, definitions settingdef.Definitions) Applicability {
	reason := s.Observed.UnavailableReason()
	switch reason := reason.(type) {
	case observation.UnverifiableReason:
		if a, ok := unverifiableApplicability(s, reason); ok {
			return a
		}
	case observation.UpperSettingStateCondition:
		if a, ok := upperSettingStateApplicability(s, settings, observed, reason.Upper()); ok {
			return a
		}
	case observation.VisibilityCondition:
		if a, ok := visibilityApplicability(s, reason.Visibility()); ok {
			return a
		}
	case observation.ParentExistenceCondition:
		if a, ok := parentExistenceApplicability(s, settings, observed, definitions, reason.Parent()); ok {
			return a
		}
	}
	return invariant.Violated[Applicability]("changeplan: %s is not comparable for an unexpected reason %v", s.Unit.String(), reason)
}

// unverifiableApplicability は、値を確かめられない理由 reason で比較不能な変更予定 s の適用可能性と真を返す。遷移表にない組では偽を返す。
func unverifiableApplicability(s reconciledSetting, reason observation.UnverifiableReason) (Applicability, bool) {
	key := s.Unit.Key()
	switch reason {
	case observation.UnverifiableExistenceUnknown:
		if key.HasEnvironmentName() || key == setting.RulesetResource {
			// 作成すれば、GitHub が同じとみなす既存のリポジトリリソースを変え得る。存在しないことの宣言は、存在するかを確かめられず、存在するなら消える値を承認の前に示せない。同じリポジトリのほかの宣言では解消しない
			return NotApplicable(NotApplicableExistenceUnknown), true
		}
	case observation.UnverifiableUninterpretedParts:
		if key == setting.RulesetResource {
			// 期待値に変える更新は解釈しない部分も置き換え、削除は解釈しない部分も消し、reco が承認の前に示せない値を変えるか失わせる。同じリポジトリのほかの宣言では解消しない
			return NotApplicableUninterpreted(s.UninterpretedParts), true
		}
	case observation.UnverifiableUnknownValue:
		// 置き換えで失われる値の意味を、reco が承認の前に示せない。設定によらず、同じリポジトリのほかの宣言では解消しない
		return NotApplicable(NotApplicableUnknownValue), true
	case observation.UnverifiableNotReturned:
		// 更新のあとの観測でも値が返らなければ、期待状態に一致したかを確かめられない。設定によらず、同じリポジトリのほかの宣言では解消しない
		return NotApplicable(NotApplicableNotReturned), true
	}
	return Applicability{}, false
}

// upperSettingStateApplicability は、上位の設定 upper がその設定の値を返す状態にないために比較不能な変更予定 s の適用可能性と真を返す。遷移表にない組では偽を返す。
// 上位の設定は、setting.Key の switch にすると exhaustive が全キーを求めるため if で分ける。
func upperSettingStateApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result, upper setting.Key) (Applicability, bool) {
	key := s.Unit.Key()
	if upper == setting.ActionsEnabled {
		if key == setting.AllowedActions || key == setting.SelectedActions {
			if resumesDefaultSetupAgainstNotConfigured(s, settings, observed) {
				return NotApplicable(NotApplicableDefaultSetupResumable), true
			}
			return Applicable(), true
		}
		if key == setting.SHAPinningRequired {
			if expectsActionsEnabled(settings) {
				return Applicable(), true
			}
			return NotApplicable(NotApplicableActionsDisabled), true
		}
	}
	if upper == setting.AllowedActions && key == setting.SelectedActions {
		return Applicable(), true
	}
	if upper == setting.DefaultSetupState && key.IsUnderDefaultSetupState() {
		// reco は宣言なしに Default setup を構成しない。GitHub も未構成のリポジトリへの3設定だけの更新を拒否する
		if configuresDefaultSetup(settings) {
			return Applicable(), true
		}
		return NotApplicable(NotApplicableDefaultSetupNotConfigured), true
	}
	return Applicability{}, false
}

// visibilityApplicability は、リポジトリが公開範囲 visibility であるために比較不能な変更予定 s の適用可能性と真を返す。遷移表にない組では偽を返す。
func visibilityApplicability(s reconciledSetting, visibility observation.Visibility) (Applicability, bool) {
	key := s.Unit.Key()
	switch visibility {
	case observation.VisibilityPublic:
		if key == setting.ActionsAccessLevel || key == setting.PrivateForkPullRequestWorkflows {
			// 公開範囲は reco が変える設定ではないため、同じリポジトリのほかの宣言では解消しない
			return NotApplicable(NotApplicablePublicRepository), true
		}
	case observation.VisibilityPrivate:
		if key.Area() == setting.AreaSecretScanning || key == setting.PrivateVulnerabilityReportingEnabled || key == setting.RulesetResource ||
			key == setting.ForkPullRequestApproval || key.Area() == setting.AreaCodeScanningDefaultSetup {
			// 公開範囲は reco が変える設定ではないため、同じリポジトリのほかの宣言では解消しない
			return NotApplicable(NotApplicablePrivateRepository), true
		}
	}
	return Applicability{}, false
}

// parentExistenceApplicability は、属する先のリポジトリリソース (種類 parent) が存在しないために比較不能な変更予定 s の適用可能性と真を返す。遷移表にない組では偽を返す。
// 作成する Environment の中の設定の更新の前提は、作成直後の値を前提の設定の観測値として判断する (observedAtUpdate)。
func parentExistenceApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result, definitions settingdef.Definitions, parent setting.Key) (Applicability, bool) {
	key := s.Unit.Key()
	if parent == setting.EnvironmentResource && key.HasEnvironmentName() && key != setting.EnvironmentResource {
		// Environment の宣言は、方式や変数だけを書いても存在の宣言を兼ねるため、同じ変更計画が先にその Environment を作成する
		if !createsEnvironment(settings, s.Unit.Environment()) {
			return invariant.Violated[Applicability]("changeplan: %s is not comparable without the creation of its environment", s.Unit.String()), true
		}
		if a, ok := prerequisiteApplicability(s, settings, observed, definitions.PrerequisitesOf(key)); ok {
			return a, true
		}
		return Applicable(), true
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
	case observation.UnverifiableUninterpretedParts:
		return NotApplicableUninterpreted(s.UninterpretedParts), true
	case observation.UnverifiableUnknownValue:
		return NotApplicable(NotApplicableUnknownValue), true
	case observation.UnverifiableNotReturned:
		return NotApplicable(NotApplicableNotReturned), true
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

// expectsActionsEnabled は、照合した管理設定 settings の期待状態が、Actions が有効であることを含むかを返す。
// Actions 許可ポリシーの期待値は、照合結果によらず Actions が有効であることを含む。
func expectsActionsEnabled(settings []reconciledSetting) bool {
	return slices.ContainsFunc(settings, func(s reconciledSetting) bool {
		return s.Unit.Key() == setting.AllowedActions || (s.Unit.Key() == setting.ActionsEnabled && s.Desired.Bool())
	})
}

// configuresDefaultSetup は、照合した管理設定 settings が、CodeQL Default setup を構成済みにする宣言を含むかを返す。
func configuresDefaultSetup(settings []reconciledSetting) bool {
	return slices.ContainsFunc(settings, func(s reconciledSetting) bool {
		return setting.ConfiguresDefaultSetup(s.Unit.Key(), s.Desired)
	})
}

// resumesDefaultSetupAgainstNotConfigured は、s が Actions を有効にする変更予定で、照合した管理設定 settings の期待状態が CodeQL Default setup の未構成を含み、
// 計画時の観測結果 observed からそのリポジトリの Default setup を観測する (公開リポジトリである) かを返す (Actions の設計の適用可能性と副作用)。
// 非公開リポジトリでは、状態の宣言そのものが公開範囲で適用不能になるため、偽を返す。
func resumesDefaultSetupAgainstNotConfigured(s reconciledSetting, settings []reconciledSetting, observed observation.Result) bool {
	if !enablesActions(s) {
		return false
	}
	declaresNotConfigured := slices.ContainsFunc(settings, func(s reconciledSetting) bool {
		return s.Unit.Key() == setting.DefaultSetupState && s.Desired.CodeScanningDefaultSetupState() == setting.CodeScanningDefaultSetupNotConfigured
	})
	return declaresNotConfigured && observesDefaultSetup(observed.Setting(setting.RepositorySettingUnit(setting.DefaultSetupState)))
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
