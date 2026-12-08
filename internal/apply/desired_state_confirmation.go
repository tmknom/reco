package apply

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// desiredStateConfirmation は、更新後の観測で期待状態を確かめた結果と、それに伴うもの。
// 不一致は一致しなかった管理設定を一つ以上、観測不能による確認失敗は観測不能だった管理設定と理由を、
// desiredStateObservationFailed は更新後の待機か観測の失敗を伴い、ほかの区別は何も伴わない。
// 区別と伴うものを別々に持つと、伴うもののない不一致や、失敗を伴わない desiredStateObservationFailed のような矛盾した値を作れるため、コンストラクタでだけ作る。ゼロ値は確かめていないことを表す。
type desiredStateConfirmation struct {
	outcome          confirmationOutcome
	mismatched       []setting.Unit
	unavailable      unavailableManagedSetting
	executionFailure executionFailure
	// failure は、確認失敗 (desiredStateObservationFailed、desiredStateIdentityMismatch、desiredStateUnavailable) のときだけ持つ。
	// 区別には観測不能だった管理設定の期待値が要り、期待値は確認の時点でしか手元にないため、記録から後で導かずに確認結果に持つ。
	failure confirmationFailureKind
}

// confirmationOutcome は、期待状態の確認結果の区別。
// desiredStateObservationFailed、desiredStateIdentityMismatch、desiredStateUnavailable は、どれも確認失敗を理由で分けたもの。
// desiredStateObservationFailed は、更新後の観測操作が失敗したか、観測を待つあいだに中断されたことを表す。
// desiredStateUnavailable は、期待値と比べる設定が理由を伴う観測不能だったことを表す。
type confirmationOutcome int

const (
	desiredStateNotChecked confirmationOutcome = iota
	desiredStateMatched
	desiredStateMismatched
	desiredStateObservationFailed
	desiredStateIdentityMismatch
	desiredStateUnavailable
)

// confirmationFailureKind は、確認失敗の形。Not In Effect は設定が効いていないことが確定した確認失敗、Not Confirmed は reco が確かめられなかった確認失敗。
type confirmationFailureKind int

const (
	confirmationFailureNotInEffect confirmationFailureKind = iota + 1
	confirmationFailureNotConfirmed
)

// unavailableManagedSetting は、期待状態の確認で期待値と比べる設定が観測不能だった管理設定と、その理由。
// 確認結果の表示は、理由だけでなく管理設定の種類からも文言を選ぶため、二つを組で持つ。
type unavailableManagedSetting struct {
	unit   setting.Unit
	reason observation.UnavailableReason
}

func confirmationMatched() desiredStateConfirmation {
	return desiredStateConfirmation{outcome: desiredStateMatched}
}

// confirmationMismatched は、一致しなかった管理設定 units を伴う不一致を返す。
func confirmationMismatched(units []setting.Unit) desiredStateConfirmation {
	if len(units) == 0 {
		return invariant.Violated[desiredStateConfirmation]("apply: desired state does not match without a mismatched setting")
	}
	return desiredStateConfirmation{outcome: desiredStateMismatched, mismatched: units}
}

// confirmationObservationFailed と confirmationIdentityMismatch は、値を比べずに終わった確認失敗のため、reco が確かめられなかったことにする。
// confirmationObservationFailed は、更新後の待機か観測の失敗 failure による確認失敗を返す。
// Go の型は error が nil でないことを表せないため、error のない失敗は止まる。受け付けると、要求の失敗の種類を示せない確認失敗を黙って記録するため。
func confirmationObservationFailed(failure executionFailure) desiredStateConfirmation {
	if failure.err == nil {
		return invariant.Violated[desiredStateConfirmation]("apply: desired state not confirmed without the error of the failed operation")
	}
	return desiredStateConfirmation{outcome: desiredStateObservationFailed, executionFailure: failure, failure: confirmationFailureNotConfirmed}
}

func confirmationIdentityMismatch() desiredStateConfirmation {
	return desiredStateConfirmation{outcome: desiredStateIdentityMismatch, failure: confirmationFailureNotConfirmed}
}

// confirmationUnavailable は、期待値 desired の管理設定 unit が理由 reason で観測不能だったことによる確認失敗を返す。
func confirmationUnavailable(unit setting.Unit, reason observation.UnavailableReason, desired setting.Value) desiredStateConfirmation {
	return desiredStateConfirmation{
		outcome:     desiredStateUnavailable,
		unavailable: unavailableManagedSetting{unit: unit, reason: reason},
		failure:     unavailableConfirmationFailure(reason, desired),
	}
}

// unavailableConfirmationFailure は、期待値 desired と比べる設定が理由 reason で観測不能だったときの、確認失敗の形を返す。
// 分け方はドメインモデルの期待状態の確認結果に従う。解釈しない部分を含むリポジトリリソースが残っても、期待値が存在しないことなら効いていないことが確定する。
func unavailableConfirmationFailure(reason observation.UnavailableReason, desired setting.Value) confirmationFailureKind {
	switch reason := reason.(type) {
	case observation.UnverifiableReason:
		return unverifiableConfirmationFailure(reason, desired)
	case observation.UpperSettingStateCondition:
		return confirmationFailureNotInEffect
	case observation.VisibilityCondition:
		return confirmationFailureNotInEffect
	case observation.ParentExistenceCondition:
		return confirmationFailureNotInEffect
	}
	return invariant.UnhandledCase[confirmationFailureKind](reason)
}

// unverifiableConfirmationFailure は、値を確かめられない理由 reason による確認失敗の形を返す。
func unverifiableConfirmationFailure(reason observation.UnverifiableReason, desired setting.Value) confirmationFailureKind {
	switch reason {
	case observation.UnverifiableExistenceUnknown, observation.UnverifiableUnknownValue, observation.UnverifiableNotReturned:
		return confirmationFailureNotConfirmed
	case observation.UnverifiableUninterpretedParts:
		if desired.Equal(setting.Absent()) {
			return confirmationFailureNotInEffect
		}
		return confirmationFailureNotConfirmed
	}
	return invariant.UnhandledCase[confirmationFailureKind](reason)
}

// confirmDesiredState は、更新後の観測が、論理的な設定変更の期待状態と一致するかを判定する。
// 観測できた値に期待値と異なるものがあれば、ほかの設定が観測不能でも不一致にする。
// そうでなく期待値と比べる設定に観測不能があれば、値を確認できていないため確認失敗にし、期待状態の並びで最初に観測不能だった管理設定を伴わせる。
// 期待状態のない論理的な設定変更を一致にすると何も確かめずに完了になるため止まる。
func confirmDesiredState(approvedID repository.ID, change changeplan.LogicalChange, observed observation.Result) desiredStateConfirmation {
	if len(change.ManagedSettings) == 0 {
		return invariant.Violated[desiredStateConfirmation]("apply: logical change has no desired state to confirm")
	}
	if observed.RepositoryID() != approvedID {
		return confirmationIdentityMismatch()
	}
	if mismatched := mismatchedManagedSettings(change, observed); len(mismatched) > 0 {
		return confirmationMismatched(mismatched)
	}
	for _, managed := range change.ManagedSettings {
		current := observed.Setting(managed.Unit)
		if changeplan.ReconcileSetting(managed.Desired, current) == changeplan.NotComparable {
			return confirmationUnavailable(managed.Unit, current.UnavailableReason(), managed.Desired)
		}
	}
	return confirmationMatched()
}

// mismatchedManagedSettings は、change の期待状態のうち、observed で期待値と異なる値を観測した管理設定を、期待状態の並びで返す。観測不能だった管理設定は含めない。
func mismatchedManagedSettings(change changeplan.LogicalChange, observed observation.Result) []setting.Unit {
	var mismatched []setting.Unit
	for _, managed := range change.ManagedSettings {
		if changeplan.ReconcileSetting(managed.Desired, observed.Setting(managed.Unit)) == changeplan.Mismatch {
			mismatched = append(mismatched, managed.Unit)
		}
	}
	return mismatched
}
