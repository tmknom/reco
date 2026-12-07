package changeplan

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// Applicability は、変更予定 (不一致または比較不能と照合した設定) を安全に変更できるかの判断で、適用可能か適用不能のどちらか。
// 一致した設定が判断を持たないことは Judgment が表す。ゼロ値は適用可能とは読まれず、理由のない適用不能として読まれる。
// フィールドを公開しないのは、適用不能だけが理由を伴い、理由に添える未管理設定、上限、存在しない名前、解釈しなかったものは伴う理由のときだけ持つ状態を、
// Applicable、NotApplicable、NotApplicableAboveMaximum、NotApplicableEnvironmentsAbsent、NotApplicableUninterpreted を通してしか作れなくするため。
type Applicability struct {
	applicable         bool
	reason             NotApplicableReason
	unmanagedSettings  []setting.Key
	maximumAllowed     int
	absentEnvironments []string
	uninterpretedParts []observation.UninterpretedPart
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
	// NotApplicableDependabotAlertsDisabled は、Dependabot alerts が無効で、同じリポジトリの期待状態が Dependabot alerts の有効を含まないこと。
	NotApplicableDependabotAlertsDisabled
	// NotApplicablePrivateRepository は、リポジトリが非公開で、その設定を非公開リポジトリでは変えられないこと。
	// 設定が非公開リポジトリに適用されないのか、reco が非公開リポジトリでは扱わないのかは、表示が設定から決める。
	NotApplicablePrivateRepository
	// NotApplicableSecretScanningDisabled は、Secret scanning が無効で、同じリポジトリの期待状態が Secret scanning の有効を含まないこと。
	NotApplicableSecretScanningDisabled
	// NotApplicableNoMergeMethodEnabled は、更新後に有効なマージ方式が一つも残らないこと。無効のまま残るマージ方式を伴う。
	NotApplicableNoMergeMethodEnabled
	// NotApplicableUninterpretedParts は、存在するリポジトリリソースの値か、削除で失われる中の設定が、reco の解釈しない部分を含むこと。
	NotApplicableUninterpretedParts
	// NotApplicableAboveMaximumAllowed は、期待値が、計画時に観測した設定できる値の範囲の上限を超えること。上限を伴う。
	// この理由を持つのは保持日数の変更予定だけである。
	NotApplicableAboveMaximumAllowed
	// NotApplicableNoReviewers は、更新時点に Environment の担当者がいない状態になる見込みで、自己承認の禁止を送らずには期待値にならないこと。
	NotApplicableNoReviewers
	// NotApplicableMergeMethodDisabled は、マージメッセージに対応するマージ方式が無効で、同じリポジトリの期待状態がその有効を含まないこと。
	NotApplicableMergeMethodDisabled
	// NotApplicableUnknownValue は、現在の値が reco の知らない値であること。
	NotApplicableUnknownValue
	// NotApplicableNotReturned は、GitHub が現在の値を返さなかったこと。
	NotApplicableNotReturned
	// NotApplicableSecretScanningUnknown は、Secret scanning の有効状態が reco の知らない値で、同じリポジトリの期待状態が Secret scanning の有効を含まず、有効と確かめられないこと。
	// 無効であるとは確かめていないため、NotApplicableSecretScanningDisabled と分ける。
	NotApplicableSecretScanningUnknown
	// NotApplicableSecretScanningNotReturned は、GitHub が Secret scanning の有効状態を返さず、同じリポジトリの期待状態が Secret scanning の有効を含まず、有効と確かめられないこと。
	// 無効であるとも知らない値であるとも確かめていないため、NotApplicableSecretScanningDisabled、NotApplicableSecretScanningUnknown と分ける。
	NotApplicableSecretScanningNotReturned
	// NotApplicableDefaultSetupNotConfigured は、CodeQL Default setup が未構成で、同じリポジトリの期待状態が構成済みを含まないこと。
	NotApplicableDefaultSetupNotConfigured
	// NotApplicableDeploymentEnvironmentsAbsent は、Ruleset の required_deployments が、更新の時点に存在しない見込みの Environment を指すこと。存在しない名前を伴う。
	NotApplicableDeploymentEnvironmentsAbsent
	// NotApplicableDeclaredBranchAbsent は、デフォルトブランチとして宣言したブランチが存在しないこと。
	NotApplicableDeclaredBranchAbsent
	// NotApplicableDefaultSetupResumable は、Actions を有効にする変更予定で、同じ公開リポジトリの期待状態が CodeQL Default setup の未構成を含み、
	// Actions を有効にすると GitHub が残していた構成が戻り得るため、宣言した未構成を確かめられないこと。
	NotApplicableDefaultSetupResumable
)

// NotApplicableReasons は、すべての適用不能の理由を宣言の並びで返す。
func NotApplicableReasons() []NotApplicableReason {
	return []NotApplicableReason{
		NotApplicableActionsDisabled, NotApplicablePublicRepository, NotApplicableExistenceUnknown, NotApplicableDependabotAlertsDisabled,
		NotApplicablePrivateRepository, NotApplicableSecretScanningDisabled, NotApplicableNoMergeMethodEnabled, NotApplicableUninterpretedParts,
		NotApplicableAboveMaximumAllowed, NotApplicableNoReviewers, NotApplicableMergeMethodDisabled, NotApplicableUnknownValue,
		NotApplicableNotReturned, NotApplicableSecretScanningUnknown, NotApplicableSecretScanningNotReturned, NotApplicableDefaultSetupNotConfigured,
		NotApplicableDeploymentEnvironmentsAbsent, NotApplicableDeclaredBranchAbsent, NotApplicableDefaultSetupResumable,
	}
}

// Applicable は、適用可能の判断を返す。
func Applicable() Applicability {
	return Applicability{applicable: true}
}

// NotApplicable は、理由 reason による適用不能の判断を返す。unmanagedSettings は、理由に添える、成り立っていない条件に関わる未管理設定。
// 未管理設定を伴う理由は NotApplicableNoMergeMethodEnabled (無効のまま残るマージ方式) だけで、そのときは一つ以上を伴う。
// 理由がないか、理由と未管理設定の有無が食い違う判断と、上限、存在しない名前、解釈しなかったものを伴う理由は、表示が対処を示せないため止まる。
// 上限を伴う理由は NotApplicableAboveMaximum で、存在しない名前を伴う理由は NotApplicableEnvironmentsAbsent で、
// 解釈しなかったものを伴う理由は NotApplicableUninterpreted で作る。
func NotApplicable(reason NotApplicableReason, unmanagedSettings ...setting.Key) Applicability {
	if reason == 0 || reason == NotApplicableAboveMaximumAllowed || reason == NotApplicableDeploymentEnvironmentsAbsent || reason == NotApplicableUninterpretedParts ||
		(reason == NotApplicableNoMergeMethodEnabled) != (len(unmanagedSettings) > 0) {
		return invariant.Violated[Applicability]("changeplan: not-applicable reason %d with %d unmanaged settings", int(reason), len(unmanagedSettings))
	}
	return Applicability{reason: reason, unmanagedSettings: unmanagedSettings}
}

// NotApplicableAboveMaximum は、期待値が計画時に観測した上限 maximum を超えることによる適用不能の判断を返す。
func NotApplicableAboveMaximum(maximum int) Applicability {
	return Applicability{reason: NotApplicableAboveMaximumAllowed, maximumAllowed: maximum}
}

// NotApplicableEnvironmentsAbsent は、required_deployments が更新の時点に存在しない見込みの Environment の名前 environments を指すことによる適用不能の判断を返す。
// 名前のない判断は、どの名前を直せばよいかを表示が示せないため止まる。
func NotApplicableEnvironmentsAbsent(environments []string) Applicability {
	if len(environments) == 0 {
		return invariant.Violated[Applicability]("changeplan: deployment environments absent without names")
	}
	return Applicability{reason: NotApplicableDeploymentEnvironmentsAbsent, absentEnvironments: slices.Clone(environments)}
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

// UnmanagedSettings は、適用不能の理由に添える未管理設定を返す。伴わなければ nil を返す。
func (a Applicability) UnmanagedSettings() []setting.Key {
	return a.unmanagedSettings
}

// MaximumAllowed は、適用不能の理由に添える、計画時に観測した上限を返す。伴わなければ 0 を返す。
func (a Applicability) MaximumAllowed() int {
	return a.maximumAllowed
}

// AbsentEnvironments は、適用不能の理由に添える、存在しない見込みの Environment の名前を返す。伴わなければ nil を返す。
func (a Applicability) AbsentEnvironments() []string {
	return slices.Clone(a.absentEnvironments)
}

// UninterpretedParts は、適用不能の理由に添える、解釈しなかったものを観測の並びで返す。伴わなければ nil を返す。
func (a Applicability) UninterpretedParts() []observation.UninterpretedPart {
	return slices.Clone(a.uninterpretedParts)
}

// judge は、照合した管理設定 s を、照合結果と、変更予定であればその適用可能性の判断にする。
// 適用可能性は、s の観測結果と、同じリポジトリの照合した管理設定 settings の期待値と、
// 計画時の観測結果 observed (同じ設定の領域の未管理設定の値) から、変更予定を安全に適用できるかを判断したもの。
func judge(s reconciledSetting, settings []reconciledSetting, observed observation.Result) Judgment {
	switch s.Result {
	case Match:
		return MatchJudgment()
	case Mismatch:
		return MismatchJudgment(mismatchApplicability(s, settings, observed))
	case NotComparable:
		return NotComparableJudgment(notComparableApplicability(s, settings, observed))
	}
	return invariant.UnhandledCase[Judgment](s.Result)
}

// mismatchApplicability は、不一致の変更予定 s の適用可能性を、設定ごとの設計の更新方式に従って判断する。
// 前提の設定を持つ依存する設定と、削除で失われる値の全体を示せない Environment の削除を除いて、追加の条件なしに適用できる。
func mismatchApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result) Applicability {
	// 削除は Environment の中の設定をすべて消すため、失われる値の全体を承認の前に示せなければ適用しない。同じリポジトリのほかの宣言では解消しない
	if a, ok := unshowableDeletedValue(s); ok {
		return a
	}
	// GitHub は Dependabot alerts が無効のあいだ、Dependabot security updates の更新を向きによらず拒否する
	if s.Unit.Key() == setting.DependabotSecurityUpdates && !enabledAtUpdate(setting.DependabotAlerts, settings, observed) {
		return NotApplicable(NotApplicableDependabotAlertsDisabled)
	}
	// GitHub は Secret scanning が無効のあいだ、push protection を有効にする更新に成功を応答して値を変えない
	if s.Unit.Key() == setting.RepositoryPushProtection && s.Desired.Bool() && !enabledAtUpdate(setting.SecretScanningEnabled, settings, observed) {
		return NotApplicable(secretScanningNotEnabledReason(observed.Setting(setting.RepositorySettingUnit(setting.SecretScanningEnabled))))
	}
	// GitHub は対応するマージ方式が無効のあいだ、マージメッセージの更新を拒否する。reco はマージ方式を宣言なしに有効にしない
	if method, ok := s.Unit.Key().CorrespondingMergeMethod(); ok && !enabledAtUpdate(method, settings, observed) {
		return NotApplicable(NotApplicableMergeMethodDisabled)
	}
	// GitHub は上限を超える値の更新を拒否し、値を変えない
	if s.Unit.Key() == setting.RetentionDays && s.Desired.RetentionDays() > observed.Retention.MaximumAllowedDays {
		return NotApplicableAboveMaximum(observed.Retention.MaximumAllowedDays)
	}
	if left := mergeMethodsLeftDisabled(s, settings, observed); len(left) > 0 {
		return NotApplicable(NotApplicableNoMergeMethodEnabled, left...)
	}
	if s.Unit.Key() == setting.EnvironmentPreventSelfReview && !preventSelfReviewReachable(s, settings, observed) {
		return NotApplicable(NotApplicableNoReviewers)
	}
	// GitHub は存在しない Environment へのデプロイを求める Ruleset の作成と更新を拒否する。reco は宣言されていない Environment を作らない
	if absent := deploymentEnvironmentsAbsentAtUpdate(s, settings, observed); len(absent) > 0 {
		return NotApplicableEnvironmentsAbsent(absent)
	}
	// 宣言したブランチがなければ適用不能 (General の設計の適用可能性と副作用)。計画時の観測は、観測値と違う宣言のブランチの存在を読んでいる
	if s.Unit.Key() == setting.DefaultBranch && !observed.NamedBranchExists(s.Desired.DefaultBranch()) {
		return NotApplicable(NotApplicableDeclaredBranchAbsent)
	}
	if resumesDefaultSetupAgainstNotConfigured(s, settings, observed) {
		return NotApplicable(NotApplicableDefaultSetupResumable)
	}
	return Applicable()
}

// notComparableApplicability は、比較不能の変更予定 s の適用可能性を、観測不能の理由ごとに判断する。
// 知らない値と値が返らなかったことは設定によらず適用不能とし (ドメインモデルの照合結果と適用可能性)、ほかの理由は設定ごとの設計の遷移表に挙がる設定に限って判断する。
// 遷移表にない組を適用可能として黙って通さないよう止まる。
func notComparableApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result) Applicability {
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
		if a, ok := parentExistenceApplicability(s, settings, observed, reason.Parent()); ok {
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
	if upper == setting.DefaultSetupState && slices.Contains(setting.DefaultSetupSettingsUnderState(), key) {
		// reco は宣言なしに Default setup を構成しない。GitHub も未構成のリポジトリへの3設定だけの更新を拒否する
		if expectsDefaultSetupConfigured(settings) {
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
func parentExistenceApplicability(s reconciledSetting, settings []reconciledSetting, observed observation.Result, parent setting.Key) (Applicability, bool) {
	key := s.Unit.Key()
	if parent == setting.EnvironmentResource && key.HasEnvironmentName() && key != setting.EnvironmentResource {
		// Environment の宣言は、方式や変数だけを書いても存在の宣言を兼ねるため、同じ変更計画が先にその Environment を作成する
		if !createsEnvironment(settings, s.Unit.Environment()) {
			return invariant.Violated[Applicability]("changeplan: %s is not comparable without the creation of its environment", s.Unit.String()), true
		}
		if key == setting.EnvironmentPreventSelfReview && !preventSelfReviewReachable(s, settings, observed) {
			return NotApplicable(NotApplicableNoReviewers), true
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

// secretScanningNotEnabledReason は、push protection を有効にする時点で有効と見込めない Secret scanning の計画時の観測結果 enabled から、適用不能の理由を返す。
// 無効と観測したときだけ無効を理由にし、知らない値と返らなかった値は、有効にする宣言を誤って勧めないよう、確かめられなかったことを理由にする (Security の設計の適用可能性と副作用)。
// push protection を観測できたリポジトリで、Secret scanning がほかの理由で観測不能になる形は、同じ取得から生じないため止まる。
func secretScanningNotEnabledReason(enabled observation.SettingObservation[setting.Value]) NotApplicableReason {
	if _, ok := enabled.Value(); ok {
		return NotApplicableSecretScanningDisabled
	}
	switch reason := enabled.UnavailableReason(); reason {
	case observation.UnverifiableUnknownValue:
		return NotApplicableSecretScanningUnknown
	case observation.UnverifiableNotReturned:
		return NotApplicableSecretScanningNotReturned
	default:
		return invariant.Violated[NotApplicableReason]("changeplan: secret scanning is unavailable for an unexpected reason %v", reason)
	}
}

// expectsActionsEnabled は、照合した管理設定 settings の期待状態が、Actions が有効であることを含むかを返す。
// Actions 許可ポリシーの期待値は、照合結果によらず Actions が有効であることを含む。
func expectsActionsEnabled(settings []reconciledSetting) bool {
	return slices.ContainsFunc(settings, func(s reconciledSetting) bool {
		return s.Unit.Key() == setting.AllowedActions || (s.Unit.Key() == setting.ActionsEnabled && s.Desired.Bool())
	})
}

// expectsDefaultSetupConfigured は、照合した管理設定 settings の期待状態が、CodeQL Default setup が構成済みであることを含むかを返す。
func expectsDefaultSetupConfigured(settings []reconciledSetting) bool {
	return slices.ContainsFunc(settings, func(s reconciledSetting) bool {
		return s.Unit.Key() == setting.DefaultSetupState && s.Desired.CodeScanningDefaultSetupState() == setting.CodeScanningDefaultSetupConfigured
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

// preventSelfReviewReachable は、自己承認の禁止の変更予定 s の期待値に、更新時点で到達できる見込みかを返す。
// GitHub は担当者のいない状態への prevent_self_review の更新を、値によらず拒むため、更新時点に担当者がいれば到達でき、
// いなければ、担当者をすべて外す変更か作成が送らずに偽にする場合に限って到達できる (Environments の設計の適用可能性と副作用)。
// 更新時点の担当者は、担当者の集合を宣言していればその期待値、宣言していなければ計画時の観測値で決める。宣言していない担当者の集合は reco が変えないため。
// 呼び出し元は、s を存在する Environment の不一致か、同じ変更計画が作成する Environment の比較不能に限る。
// 宣言していない担当者の集合が知らない値で観測不能なら、担当者がいる。観測不能になるのは、知らない種類の担当者が一人以上いるときに限るため。
// 値が返らずに観測不能なら、担当者の有無は分からないが到達できるとする (Environments の設計の適用可能性と副作用)。
// ほかに担当者の集合を観測できないのは作成する Environment だけで、そのときの担当者は作成直後の値 (担当者がいない) とする。
func preventSelfReviewReachable(s reconciledSetting, settings []reconciledSetting, observed observation.Result) bool {
	reviewersUnit := setting.EnvironmentSettingUnit(setting.EnvironmentReviewerSet, s.Unit.Environment())
	reviewers, declared := reconciledSettingOf(settings, reviewersUnit)
	atUpdate := reviewers.Desired
	if !declared {
		observedReviewers := observed.Setting(reviewersUnit)
		current, ok := observedReviewers.Value()
		if !ok {
			if reason := observedReviewers.UnavailableReason(); reason == observation.UnverifiableUnknownValue || reason == observation.UnverifiableNotReturned {
				return true
			}
			current = createdValueOf(setting.EnvironmentReviewerSet)
		}
		atUpdate = current
	}
	if !atUpdate.ReviewerSet().HasNoReviewers() {
		return true
	}
	return !s.Desired.Bool() && (declared || createsEnvironment(settings, s.Unit.Environment()))
}

// createsEnvironment は、照合した管理設定 settings が、name の Environment の作成を含むかを返す。
func createsEnvironment(settings []reconciledSetting, name setting.EnvironmentName) bool {
	return slices.ContainsFunc(settings, func(s reconciledSetting) bool {
		return isEnvironmentCreation(s.Unit, s.Result, s.Observed) && s.Unit.Environment().EqualFold(name)
	})
}

// deploymentEnvironmentsAbsentAtUpdate は、Ruleset の作成か値の変更の変更予定 s の required_deployments がデプロイを求める Environment のうち、
// 更新の時点に存在しない見込みの名前を、宣言の並びで返す。ほかの変更予定と、すべて存在する見込みのときは nil を返す。
// observed は、名前を持つ required_deployments を宣言したリポジトリでは Environments の領域を読んでいる (planScope)。
// 存在するとみなす名前と比べ方は、Rulesets の設計の適用可能性と副作用に従う。
func deploymentEnvironmentsAbsentAtUpdate(s reconciledSetting, settings []reconciledSetting, observed observation.Result) []string {
	if s.Unit.Key() != setting.RulesetResource || isDeletion(s.Result, s.Desired) {
		return nil
	}
	required := s.Desired.Ruleset().RequiredDeploymentEnvironments()
	if len(required) == 0 {
		return nil
	}
	existing := environmentNamesAtUpdate(settings, observed)
	var absent []string
	for _, name := range required {
		if _, ok := existing[name]; !ok {
			absent = append(absent, name)
		}
	}
	return absent
}

// environmentNamesAtUpdate は、同じ変更計画の Environment の作成と削除を実行したあとに存在する見込みの Environment の名前を、GitHub 上の綴りで返す。
// 名前の数は reco が制御しない観測値のため、引くたびに走査しないよう集合で返す。
func environmentNamesAtUpdate(settings []reconciledSetting, observed observation.Result) map[string]struct{} {
	names := make(map[string]struct{}, len(observed.Environments.Existing))
	for _, e := range observed.Environments.Existing {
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

// enabledAtUpdate は、ある設定を更新する時点で、その更新に有効でなければならない設定 required (前提の設定か、対応するマージ方式) が有効と見込めるかを返す。
// 計画時に有効か、同じ変更計画が required を有効にするときに限る。計画時に有効で同じ変更計画が無効にするときも真を返す。
// そのときは実行順で、無効にする変更より先に更新するため。期待値どうしは互いの状態を含まないため、更新する設定の期待値からは決めない。
func enabledAtUpdate(required setting.Key, settings []reconciledSetting, observed observation.Result) bool {
	if v, ok := observed.Setting(setting.RepositorySettingUnit(required)).Value(); ok && v.Bool() {
		return true
	}
	return slices.ContainsFunc(settings, func(s reconciledSetting) bool {
		return s.Unit.Key() == required && s.Desired.Bool()
	})
}
