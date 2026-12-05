package apply

import (
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
)

// blockingEvent は、論理的な設定変更の完了を妨げた最初の出来事。
type blockingEvent struct {
	kind blockingEventKind
	// requestFailure は、kind が GitHub への要求の失敗 (観測操作の失敗、更新要求の拒否、成否不明) のときの error。ほかでは nil。
	requestFailure error
}

// blockingEventKind は、完了を妨げた最初の出来事の区別。
type blockingEventKind int

const (
	blockingPrecedingChangeNotCompleted blockingEventKind = iota + 1
	blockingPrecedingRepositoryNotCompleted
	blockingIdentityMismatch
	blockingCurrentValueChanged
	blockingObservationFailed
	blockingUpdateRejected
	blockingUpdateOutcomeUnknown
	blockingDesiredStateMismatched
	blockingDesiredStateNotInEffect
	blockingDesiredStateNotConfirmed
	blockingUnexpectedChange
	blockingInterrupted
	blockingInternalError
)

// blockingEventKinds は、すべての blockingEventKind。JSON Schema の列挙と食い違えばテストで検出するために使う。
var blockingEventKinds = []blockingEventKind{
	blockingPrecedingChangeNotCompleted, blockingPrecedingRepositoryNotCompleted, blockingIdentityMismatch, blockingCurrentValueChanged,
	blockingObservationFailed, blockingUpdateRejected, blockingUpdateOutcomeUnknown, blockingDesiredStateMismatched,
	blockingDesiredStateNotInEffect, blockingDesiredStateNotConfirmed, blockingUnexpectedChange, blockingInterrupted, blockingInternalError,
}

// firstBlockingEvent は、i 番目の論理的な設定変更の記録について、changeRecord.firstBlockingEvent と同じものを返す。
// 先行する対象リポジトリの異常で止めた対象リポジトリでは、どの記録も先行する対象リポジトリによるものとして返す。
// 停止の理由を記録に持たず、対象リポジトリの区別から導く理由は repositoryRecord.result に従う。
func (r repositoryRecord) firstBlockingEvent(i int) (blockingEvent, bool) {
	if r.result() == repositoryStopped {
		return blockingEvent{kind: blockingPrecedingRepositoryNotCompleted}, true
	}
	return r.changes[i].firstBlockingEvent()
}

// firstBlockingEvent は、完了しなかった記録について、変更結果を導く事実を実行の順に見て、最初に完了を妨げた出来事と真を返す。完了した記録では偽を返す。
// 順は、更新操作ごとの変更前提の確認と更新操作の結果、期待状態の確認結果、変更対象外の設定の予期しない変化で、
// 内部エラーは、それより前に完了を妨げた事実がないときに限る。完了を妨げる事実のあとも、更新後の観測へ進んでから止まることがあるため。
// 先行する異常で止めた記録は、同じ対象リポジトリの先行する論理的な設定変更によるものとして返す。
// 完了でないのに妨げた事実がない記録は、既定の出来事で埋めると誤った出来事を黙って示すため止まる。
func (r changeRecord) firstBlockingEvent() (blockingEvent, bool) {
	if r.result() == completed {
		return blockingEvent{}, false
	}
	if r.stoppedByPrecedingAnomaly() {
		return blockingEvent{kind: blockingPrecedingChangeNotCompleted}, true
	}
	if event, ok := r.operationBlockingEvent(); ok {
		return event, true
	}
	if event, ok := r.confirmationBlockingEvent(); ok {
		return event, true
	}
	if len(r.unexpectedOutsideChanges) > 0 {
		return blockingEvent{kind: blockingUnexpectedChange}, true
	}
	if r.internalError != nil {
		return blockingEvent{kind: blockingInternalError}, true
	}
	return invariant.Violated[blockingEvent]("apply: change %s did not complete without a blocking event", changeLabel(r.change)), false
}

// operationBlockingEvent は、更新操作の記録を実行順に見て、変更前提の不成立か成功しなかった更新操作による出来事を返す。
// 一つの記録では、変更前提を更新操作の結果より先に見る。
// 結果がゼロ値の成否不明で更新要求の失敗がない更新操作は、送っている途中で reco の不具合で止まったもので、更新操作の出来事にしない。
func (r changeRecord) operationBlockingEvent() (blockingEvent, bool) {
	for _, operation := range r.operations {
		switch operation.precondition.outcome {
		case preconditionHeld:
			switch operation.update {
			case github.UpdateSucceeded:
				continue
			case github.UpdateRejected:
				return rejectedUpdateEvent(operation.updateFailure.err), true
			case github.UpdateUnknown:
				if operation.updateFailure.err == nil {
					return blockingEvent{}, false
				}
				return failureBlockingEvent(operation.updateFailure, blockingUpdateOutcomeUnknown), true
			}
			return invariant.UnhandledCase[blockingEvent](operation.update), false
		case preconditionIdentityMismatch:
			return blockingEvent{kind: blockingIdentityMismatch}, true
		case preconditionCurrentValueChanged, preconditionDeclaredBranchAbsent:
			return blockingEvent{kind: blockingCurrentValueChanged}, true
		case preconditionUnconfirmed:
			return failureBlockingEvent(operation.precondition.executionFailure, blockingObservationFailed), true
		case preconditionNotChecked:
			// 記録は変更前提を確かめた更新操作の分だけ並ぶ
			return invariant.Violated[blockingEvent]("apply: change %s has an operation record without a precondition check", changeLabel(r.change)), false
		}
		return invariant.UnhandledCase[blockingEvent](operation.precondition.outcome), false
	}
	return blockingEvent{}, false
}

// confirmationBlockingEvent は、期待状態の確認結果による出来事を返す。一致と確かめていないことは出来事にしない。
// 更新後の観測操作の失敗と、その前の待機中の中断は、確認失敗の形ではなく観測操作の失敗と中断として数える。同じ原因を、更新直前と更新後で別の出来事にしないため。
func (r changeRecord) confirmationBlockingEvent() (blockingEvent, bool) {
	switch r.confirmation.outcome {
	case desiredStateNotChecked, desiredStateMatched:
		return blockingEvent{}, false
	case desiredStateMismatched:
		return blockingEvent{kind: blockingDesiredStateMismatched}, true
	case desiredStateObservationFailed:
		return failureBlockingEvent(r.confirmation.executionFailure, blockingObservationFailed), true
	case desiredStateIdentityMismatch, desiredStateUnavailable:
		switch r.confirmation.failure {
		case confirmationFailureNotInEffect:
			return blockingEvent{kind: blockingDesiredStateNotInEffect}, true
		case confirmationFailureNotConfirmed:
			return blockingEvent{kind: blockingDesiredStateNotConfirmed}, true
		}
		return invariant.UnhandledCase[blockingEvent](r.confirmation.failure), false
	}
	return invariant.UnhandledCase[blockingEvent](r.confirmation.outcome), false
}

// failureBlockingEvent は、失敗した操作 f による出来事を返す。中断を受けていれば中断とし、そうでなければ失敗の error を伴う kind とする。
// 中断で終わった要求は通信の失敗も包むため、利用者が止めた実行を、再試行すべき通信の失敗と取り違えさせないよう中断を先に見る。
func failureBlockingEvent(f executionFailure, kind blockingEventKind) blockingEvent {
	if f.interrupted {
		return blockingEvent{kind: blockingInterrupted}
	}
	return blockingEvent{kind: kind, requestFailure: f.err}
}

// rejectedUpdateEvent は、更新要求の拒否の error err を伴う出来事を返す。拒否は応答を受け取っているため、同時に中断を受けていても拒否とする。
// GitHub のクライアントは拒否を必ず error と組で返す。要求の失敗の種類を示せない出来事を黙って作らないため、err がなければ止まる。
func rejectedUpdateEvent(err error) blockingEvent {
	if err == nil {
		return invariant.Violated[blockingEvent]("apply: rejected update has no error of the failed request")
	}
	return blockingEvent{kind: blockingUpdateRejected, requestFailure: err}
}
