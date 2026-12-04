package apply

import (
	"context"
	"errors"
	"fmt"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
)

// repositoryRecord は、一つの対象リポジトリについて、承認した論理的な設定変更の記録を実行順に並べたもの。
// 変更不要の対象リポジトリは記録を持たない。
type repositoryRecord struct {
	target  repository.Reference
	changes []changeRecord
}

// repositoryResult は、対象リポジトリごとに変更結果の並びを集約した区別。変更結果ではない。
// 変更結果は論理的な設定変更にだけ定まり、変更不要の対象リポジトリは変更結果を持たないため。
type repositoryResult int

const (
	repositoryNoChangeNeeded repositoryResult = iota
	repositoryCompleted
	repositoryNotCompleted
	// repositoryStopped は、先行する対象リポジトリの異常によって、どの論理的な設定変更にも要求を送らなかったこと。
	repositoryStopped
)

// repositoryResults は、すべての repositoryResult。JSON Schema の列挙と食い違えばテストで検出するために使う。
var repositoryResults = []repositoryResult{repositoryNoChangeNeeded, repositoryCompleted, repositoryNotCompleted, repositoryStopped}

// changeRecord は、承認した論理的な設定変更を実行して得た、変更結果を導く事実。
// change だけを持つ値は、先行する異常によって何も確かめずに止めた論理的な設定変更を表す。
type changeRecord struct {
	change changeplan.LogicalChange
	// operations は、変更前提を確かめた更新操作の記録を、change.Operations の先頭から並べたもの。
	// 変更前提を確かめなかった更新操作の記録は持たない。
	operations               []operationRecord
	confirmation             desiredStateConfirmation
	unexpectedOutsideChanges []unexpectedOutsideChange
	// beforeUpdateFailure、updateFailure、afterUpdateFailure は、失敗した操作を時点ごとに分けたもの。
	// 更新要求の失敗の種類を、ほかの時点の失敗から読まないため、一つの error にまとめずに持つ。
	// 変更前提の確認の失敗と更新要求の失敗は、どちらも起きたら更新操作の繰り返しを抜けるため、一つの論理的な設定変更で高々一つずつである。
	// beforeUpdateFailure は、変更前提が確認不能だったときの、更新直前の待機か観測の失敗。
	beforeUpdateFailure executionFailure
	updateFailure       executionFailure
	// afterUpdateFailure は、更新後の待機か観測の失敗。
	afterUpdateFailure executionFailure
	// internalError は、reco の不具合で論理的な設定変更の実行が止まったときの error。
	// 送っている途中で止まった更新操作は、結果がゼロ値の成否不明のまま残る。
	internalError error
}

// executionFailure は、論理的な設定変更の実行で失敗した操作 (待機、観測、更新要求) の error と、そのとき実行の中止を求められていたか。
// ゼロ値は失敗がなかったことを表す。
type executionFailure struct {
	err         error
	interrupted bool
}

// operationRecord は、論理的な設定変更を構成する一つの更新操作について、変更前提の確認結果と更新操作の結果。
type operationRecord struct {
	precondition preconditionCheck
	// update は started が真のときだけ意味を持つ。偽のときのゼロ値は、開始しなかった更新操作の結果ではない。
	update github.UpdateOutcome
}

// changeResult は、論理的な設定変更の変更結果。
type changeResult int

const (
	notAttempted changeResult = iota
	failed
	completed
)

// changeResults は、すべての changeResult。JSON Schema の列挙と食い違えばテストで検出するために使う。
var changeResults = []changeResult{notAttempted, failed, completed}

// startedUpdates は、実行全体で開始した更新操作が、GitHub の状態を変えた可能性を持つかの区分。
// 拒否された更新操作は、更新後の観測と変更結果の注記と同じく、GitHub の状態を変えなかったものとして扱う。
type startedUpdates int

// ゼロ値を定義済みの区分と取り違えないよう 1 から始める。
const (
	// noUpdateStarted は、更新操作を一つも開始しなかったこと。
	noUpdateStarted startedUpdates = iota + 1
	// onlyRejectedUpdatesStarted は、更新操作を開始したが、どれも GitHub が拒否したこと。
	onlyRejectedUpdatesStarted
	// updatesMayHaveChangedState は、成功か成否不明に終わった更新操作があること。
	updatesMayHaveChangedState
)

// result は、対象リポジトリの区別を導く。
// 実行を始めた対象リポジトリは、最初の論理的な設定変更の最初の更新操作の変更前提を必ず確かめる (確認不能を含む) ため、
// 停止は最初の記録が先行する異常で止められたことで分かる。停止の理由を別のフィールドに持つと、要求を送ったのに停止、のような矛盾した値を作れる。
func (r repositoryRecord) result() repositoryResult {
	switch {
	case len(r.changes) == 0:
		return repositoryNoChangeNeeded
	case allCompleted(r.changes):
		return repositoryCompleted
	case r.changes[0].stoppedByPrecedingAnomaly():
		return repositoryStopped
	default:
		return repositoryNotCompleted
	}
}

// executionFailureOf は、ctx で実行した操作の失敗 err を返す。err が nil ならゼロ値を返す。
// 中断は err ではなく ctx で判定する。中断で終わった GitHub への要求は、通信の失敗も包むため。
func executionFailureOf(ctx context.Context, err error) executionFailure {
	if err == nil {
		return executionFailure{}
	}
	return executionFailure{err: err, interrupted: ctx.Err() != nil}
}

// started は、この更新操作を開始したかを返す。
// 変更前提が成立したときに限り、必ず更新操作を一度開始するため、前提の成立と同値になる。
func (o operationRecord) started() bool {
	return o.precondition.outcome == preconditionHolds
}

// operation は、i 番目の更新操作の記録を返す。変更前提を確かめなかった更新操作は、ゼロ値 (preconditionNotChecked) を返す。
func (r changeRecord) operation(i int) operationRecord {
	if i < len(r.operations) {
		return r.operations[i]
	}
	return operationRecord{}
}

// cause は、失敗した操作の error を、起きた順にまとめて返す。失敗がなければ nil を返す。
func (r changeRecord) cause() error {
	return errors.Join(r.beforeUpdateFailure.err, r.updateFailure.err, r.afterUpdateFailure.err)
}

// stoppedByPrecedingAnomaly は、先行する異常によって、何も確かめずに止めた論理的な設定変更かを返す。
// 不具合で止まった論理的な設定変更は、最初の変更前提を確かめる前に止まっても、先行する異常による停止ではない。
func (r changeRecord) stoppedByPrecedingAnomaly() bool {
	return len(r.operations) == 0 && r.internalError == nil
}

// updateStarted は、論理的な設定変更の更新操作を一つでも開始したかを返す。
// 更新操作は先頭から順に開始するため、先頭の更新操作を開始したかと同値になる。
func (r changeRecord) updateStarted() bool {
	return r.operation(0).started()
}

// updatesSucceeded は、論理的な設定変更のすべての更新操作が成功したかを返す。
// 開始しなかった更新操作が残っていれば、成功していない。
func (r changeRecord) updatesSucceeded() bool {
	if len(r.operations) != len(r.change.Operations) {
		return false
	}
	for _, operation := range r.operations {
		if operation.update != github.UpdateSucceeded {
			return false
		}
	}
	return true
}

// mayHaveChangedState は、GitHub の状態を変えた可能性のある更新操作 (成功か成否不明) があるかを返す。
func (r changeRecord) mayHaveChangedState() bool {
	for _, operation := range r.operations {
		if operation.started() && operation.update != github.UpdateRejected {
			return true
		}
	}
	return false
}

// hasUnknownOutcome は、開始した更新操作に成否不明があるかを返す。
func (r changeRecord) hasUnknownOutcome() bool {
	for _, operation := range r.operations {
		if operation.started() && operation.update == github.UpdateUnknown {
			return true
		}
	}
	return false
}

// result は、変更結果を導く。
func (r changeRecord) result() changeResult {
	switch {
	case !r.updateStarted():
		return notAttempted
	case r.internalError == nil && r.updatesSucceeded() && r.confirmation.outcome == desiredStateMatched && len(r.unexpectedOutsideChanges) == 0:
		return completed
	default:
		return failed
	}
}

// startedUpdatesOf は、すべての対象リポジトリの記録 records から、開始した更新操作の区分を導く。
func startedUpdatesOf(records []repositoryRecord) startedUpdates {
	started := noUpdateStarted
	for _, r := range records {
		for _, record := range r.changes {
			if record.mayHaveChangedState() {
				return updatesMayHaveChangedState
			}
			if record.updateStarted() {
				started = onlyRejectedUpdatesStarted
			}
		}
	}
	return started
}

// resultWriteError は、変更結果か JSON の結果を書けなかった error writeErr に、更新操作を一つでも開始したかと、開始したならその区分 started を添える。
// 変更結果を error の文に書き直さず、開始していれば残りの変更を確かめる手段を示す。
func resultWriteError(writeErr error, started startedUpdates) error {
	switch started {
	case noUpdateStarted:
		return fmt.Errorf("write the result: %w; no update was started", writeErr)
	case onlyRejectedUpdatesStarted:
		return fmt.Errorf("write the result: %w; updates were started, but GitHub rejected all of them; run reco plan to see the remaining changes", writeErr)
	case updatesMayHaveChangedState:
		return fmt.Errorf("write the result: %w; updates were started and some changes may already have been applied; run reco plan to see the remaining changes", writeErr)
	}
	return invariant.UnhandledCase[error](started)
}

func allCompleted(records []changeRecord) bool {
	for _, record := range records {
		if record.result() != completed {
			return false
		}
	}
	return true
}
