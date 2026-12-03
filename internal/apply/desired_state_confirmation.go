package apply

import (
	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// desiredStateConfirmation は、更新後の観測で期待状態を確かめた結果と、それに伴うもの。
// 不一致は一致しなかった管理設定を一つ以上、観測不能による確認失敗は観測不能だった管理設定と理由を伴い、ほかの区別は何も伴わない。
// 区別と伴うものを別々に持つと、伴うもののない不一致のような矛盾した値を作れるため、コンストラクタでだけ作る。ゼロ値は確かめていないことを表す。
type desiredStateConfirmation struct {
	outcome     confirmationOutcome
	mismatched  []setting.Unit
	unavailable unavailableManagedSetting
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

// unavailableManagedSetting は、期待状態の確認で期待値と比べる設定が観測不能だった管理設定と、その理由。
// 確認結果の表示は、理由だけでなく管理設定の種類からも文言を選ぶため、二つを組で持つ。
type unavailableManagedSetting struct {
	unit   setting.Unit
	reason github.UnavailableReason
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

func confirmationObservationFailed() desiredStateConfirmation {
	return desiredStateConfirmation{outcome: desiredStateObservationFailed}
}

func confirmationIdentityMismatch() desiredStateConfirmation {
	return desiredStateConfirmation{outcome: desiredStateIdentityMismatch}
}

// confirmationUnavailable は、管理設定 unit が理由 reason で観測不能だったことによる確認失敗を返す。
func confirmationUnavailable(unit setting.Unit, reason github.UnavailableReason) desiredStateConfirmation {
	return desiredStateConfirmation{outcome: desiredStateUnavailable, unavailable: unavailableManagedSetting{unit: unit, reason: reason}}
}

// confirmDesiredState は、更新後の観測が、論理的な設定変更の期待状態と一致するかを判定する。
// 観測できた値に期待値と異なるものがあれば、ほかの設定が観測不能でも不一致にする。
// そうでなく期待値と比べる設定に観測不能があれば、値を確認できていないため確認失敗にし、期待状態の並びで最初に観測不能だった管理設定を伴わせる。
// 期待状態のない論理的な設定変更を一致にすると何も確かめずに完了になるため止まる。
func confirmDesiredState(approvedID repository.ID, change changeplan.LogicalChange, observed github.ObservationResult) desiredStateConfirmation {
	if len(change.DesiredState) == 0 {
		return invariant.Violated[desiredStateConfirmation]("apply: logical change has no desired state to confirm")
	}
	if observed.RepositoryID != approvedID {
		return confirmationIdentityMismatch()
	}
	if mismatched := mismatchedManagedSettings(change, observed); len(mismatched) > 0 {
		return confirmationMismatched(mismatched)
	}
	for _, managed := range change.DesiredState {
		current := observed.Setting(managed.Unit)
		if changeplan.ReconcileSetting(managed.Desired, current) == changeplan.NotComparable {
			return confirmationUnavailable(managed.Unit, current.UnavailableReason())
		}
	}
	return confirmationMatched()
}

// mismatchedManagedSettings は、change の期待状態のうち、observed で期待値と異なる値を観測した管理設定を、期待状態の並びで返す。観測不能だった管理設定は含めない。
func mismatchedManagedSettings(change changeplan.LogicalChange, observed github.ObservationResult) []setting.Unit {
	var mismatched []setting.Unit
	for _, managed := range change.DesiredState {
		if changeplan.ReconcileSetting(managed.Desired, observed.Setting(managed.Unit)) == changeplan.Mismatch {
			mismatched = append(mismatched, managed.Unit)
		}
	}
	return mismatched
}
