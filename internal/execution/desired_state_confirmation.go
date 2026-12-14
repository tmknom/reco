package execution

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// DesiredStateConfirmation は、更新後の観測で期待状態を確かめた結果と、それに伴うもの。
// 不一致は一致しなかった管理設定を一つ以上、観測不能による確認失敗は観測不能だった管理設定と理由を、
// DesiredStateObservationFailed は更新後の待機か観測の失敗を伴い、ほかの区別は何も伴わない。
// 区別と伴うものを別々に持つと、伴うもののない不一致や、失敗を伴わない DesiredStateObservationFailed のような矛盾した値を作れるため、コンストラクタでだけ作る。ゼロ値は確かめていないことを表す。
type DesiredStateConfirmation struct {
	outcome          ConfirmationOutcome
	mismatched       []MismatchedSetting
	unavailable      unavailableManagedSetting
	operationFailure OperationFailure
	// failureKind は、確認失敗 (DesiredStateObservationFailed、DesiredStateIdentityMismatch、DesiredStateUnavailable) のときだけ持つ。
	// 区別には観測不能だった管理設定の期待値が要り、期待値は確認の時点でしか手元にないため、記録から後で導かずに確認結果に持つ。
	failureKind ConfirmationFailureKind
}

// MismatchedSetting は、期待状態と一致しなかった管理設定と、その更新後の観測値。
// 不一致の原因の候補は、観測値が期待値からどう外れたかで限ることがあり、観測値は確認の時点でしか手元にないため、確認結果に持つ。
type MismatchedSetting struct {
	Unit     setting.Unit
	Observed setting.Value
}

// ConfirmationOutcome は、期待状態の確認結果の区別。
// DesiredStateObservationFailed、DesiredStateIdentityMismatch、DesiredStateUnavailable は、どれも確認失敗を理由で分けたもの。
// DesiredStateObservationFailed は、更新後の観測操作が失敗したか、観測を待つあいだに中断されたことを表す。
// DesiredStateUnavailable は、期待値と比べる設定が理由を伴う観測不能だったことを表す。
type ConfirmationOutcome int

const (
	DesiredStateNotChecked ConfirmationOutcome = iota
	DesiredStateMatched
	DesiredStateMismatched
	DesiredStateObservationFailed
	DesiredStateIdentityMismatch
	DesiredStateUnavailable
)

// ConfirmationFailureKind は、確認失敗の形。Not In Effect は設定が効いていないことが確定した確認失敗、Not Confirmed は reco が確かめられなかった確認失敗。
type ConfirmationFailureKind int

const (
	ConfirmationFailureNotInEffect ConfirmationFailureKind = iota + 1
	ConfirmationFailureNotConfirmed
)

// unavailableManagedSetting は、期待状態の確認で期待値と比べる設定が観測不能だった管理設定と、その理由。
// 確認結果の表示は、理由だけでなく管理設定の種類からも文言を選ぶため、二つを組で持つ。
type unavailableManagedSetting struct {
	unit   setting.Unit
	reason observation.UnavailableReason
}

// ConfirmationMatched は、期待状態と一致したことを返す。
func ConfirmationMatched() DesiredStateConfirmation {
	return DesiredStateConfirmation{outcome: DesiredStateMatched}
}

// ConfirmationMismatched は、一致しなかった管理設定とその観測値 mismatched を伴う不一致を返す。
func ConfirmationMismatched(mismatched []MismatchedSetting) DesiredStateConfirmation {
	if len(mismatched) == 0 {
		return invariant.Violated[DesiredStateConfirmation]("execution: desired state does not match without a mismatched setting")
	}
	return DesiredStateConfirmation{outcome: DesiredStateMismatched, mismatched: mismatched}
}

// ConfirmationObservationFailed と ConfirmationIdentityMismatch は、値を比べずに終わった確認失敗のため、reco が確かめられなかったことにする。
// ConfirmationObservationFailed は、更新後の待機か観測の失敗 failure による確認失敗を返す。
// Go の型は error が nil でないことを表せないため、error のない失敗は止まる。受け付けると、要求の失敗の種類を示せない確認失敗を黙って記録するため。
func ConfirmationObservationFailed(failure OperationFailure) DesiredStateConfirmation {
	if failure.err == nil {
		return invariant.Violated[DesiredStateConfirmation]("execution: desired state not confirmed without the error of the failed operation")
	}
	return DesiredStateConfirmation{outcome: DesiredStateObservationFailed, operationFailure: failure, failureKind: ConfirmationFailureNotConfirmed}
}

// ConfirmationIdentityMismatch は、更新後の観測が承認したリポジトリと同じ実体を指さなかったことによる確認失敗を返す。
func ConfirmationIdentityMismatch() DesiredStateConfirmation {
	return DesiredStateConfirmation{outcome: DesiredStateIdentityMismatch, failureKind: ConfirmationFailureNotConfirmed}
}

// ConfirmationUnavailable は、期待値 desired の管理設定 unit が理由 reason で観測不能だったことによる確認失敗を返す。
func ConfirmationUnavailable(unit setting.Unit, reason observation.UnavailableReason, desired setting.Value) DesiredStateConfirmation {
	return DesiredStateConfirmation{
		outcome:     DesiredStateUnavailable,
		unavailable: unavailableManagedSetting{unit: unit, reason: reason},
		failureKind: unavailableConfirmationFailure(reason, desired),
	}
}

// Outcome は、確認結果の区別を返す。
func (c DesiredStateConfirmation) Outcome() ConfirmationOutcome {
	return c.outcome
}

// Mismatched は、不一致で一致しなかった管理設定を、期待状態の並びで返す。ほかの区別では nil を返す。
func (c DesiredStateConfirmation) Mismatched() []setting.Unit {
	var units []setting.Unit
	for _, m := range c.mismatched {
		units = append(units, m.Unit)
	}
	return units
}

// UnavailableSetting は、観測不能による確認失敗で、観測不能だった管理設定とその理由を返す。ほかの区別ではゼロ値を返す。
func (c DesiredStateConfirmation) UnavailableSetting() (setting.Unit, observation.UnavailableReason) {
	return c.unavailable.unit, c.unavailable.reason
}

// FailureKind は、確認失敗の形を返す。確認失敗でなければゼロ値を返す。
func (c DesiredStateConfirmation) FailureKind() ConfirmationFailureKind {
	return c.failureKind
}

// OperationFailure は、確認失敗の原因になった更新後の待機か観測の失敗を返す。ほかの区別ではゼロ値を返す。
func (c DesiredStateConfirmation) OperationFailure() OperationFailure {
	return c.operationFailure
}

// unavailableConfirmationFailure は、期待値 desired と比べる設定が理由 reason で観測不能だったときの、確認失敗の形を返す。
// 分け方はドメインモデルの期待状態の確認結果に従う。解釈しない部分を含むリポジトリリソースが残っても、期待値が存在しないことなら効いていないことが確定する。
func unavailableConfirmationFailure(reason observation.UnavailableReason, desired setting.Value) ConfirmationFailureKind {
	switch reason := reason.(type) {
	case observation.UnverifiableReason:
		return unverifiableConfirmationFailure(reason, desired)
	case observation.UpperSettingStateCondition:
		return ConfirmationFailureNotInEffect
	case observation.VisibilityCondition:
		return ConfirmationFailureNotInEffect
	case observation.ParentExistenceCondition:
		return ConfirmationFailureNotInEffect
	}
	return invariant.UnhandledCase[ConfirmationFailureKind](reason)
}

// unverifiableConfirmationFailure は、値を確かめられない理由 reason による確認失敗の形を返す。
func unverifiableConfirmationFailure(reason observation.UnverifiableReason, desired setting.Value) ConfirmationFailureKind {
	switch reason {
	case observation.UnverifiableExistenceUnknown, observation.UnverifiableUnknownValue, observation.UnverifiableNotReturned:
		return ConfirmationFailureNotConfirmed
	case observation.UnverifiableUninterpretedParts:
		if desired.Equal(setting.Absent()) {
			return ConfirmationFailureNotInEffect
		}
		return ConfirmationFailureNotConfirmed
	}
	return invariant.UnhandledCase[ConfirmationFailureKind](reason)
}

// confirmDesiredState は、更新後の観測が、論理的な設定変更の期待状態と一致するかを判定する。
// 観測できた値に期待値と異なるものがあれば、ほかの設定が観測不能でも不一致にする。
// そうでなく期待値と比べる設定に観測不能があれば、値を確認できていないため確認失敗にし、期待状態の並びで最初に観測不能だった管理設定を伴わせる。
// 期待状態のない論理的な設定変更を一致にすると何も確かめずに完了になるため止まる。
func confirmDesiredState(approvedID repository.ID, change changeplan.LogicalChange, observed observation.Result) DesiredStateConfirmation {
	if len(change.ManagedSettings) == 0 {
		return invariant.Violated[DesiredStateConfirmation]("execution: logical change has no desired state to confirm")
	}
	if observed.RepositoryID() != approvedID {
		return ConfirmationIdentityMismatch()
	}
	if mismatched := mismatchedManagedSettings(change, observed); len(mismatched) > 0 {
		return ConfirmationMismatched(mismatched)
	}
	for _, managed := range change.ManagedSettings {
		current := observed.Setting(managed.Unit)
		if _, ok := current.Value(); !ok {
			return ConfirmationUnavailable(managed.Unit, current.UnavailableReason(), managed.Desired)
		}
	}
	return ConfirmationMatched()
}

// mismatchedManagedSettings は、change の期待状態のうち、observed で観測値が期待値を満たさなかった管理設定を、その観測値とともに期待状態の並びで返す。
// 比較は期待値の充足で、期待値が省略した項目を比べない。観測不能だった管理設定は含めない。
func mismatchedManagedSettings(change changeplan.LogicalChange, observed observation.Result) []MismatchedSetting {
	var mismatched []MismatchedSetting
	for _, managed := range change.ManagedSettings {
		if current, ok := observed.Setting(managed.Unit).Value(); ok && !managed.Desired.SatisfiedBy(current) {
			mismatched = append(mismatched, MismatchedSetting{Unit: managed.Unit, Observed: current})
		}
	}
	return mismatched
}
