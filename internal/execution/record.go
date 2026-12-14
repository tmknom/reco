package execution

import (
	"context"
	"errors"
	"slices"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
)

// RepositoryRecord は、一つの対象リポジトリについて、承認した論理的な設定変更の記録を実行順に並べたもの。
// 変更不要の対象リポジトリは記録を持たない。
type RepositoryRecord struct {
	target  repository.Reference
	changes []ChangeRecord
}

// RepositoryResult は、対象リポジトリごとに変更結果の並びを集約した区別。変更結果ではない。
// 変更結果は論理的な設定変更にだけ定まり、変更不要の対象リポジトリは変更結果を持たないため。
type RepositoryResult int

const (
	// 変更不要は成功に近い区別のため、集約し損ねたゼロ値と取り違えないよう 1 から始める。
	RepositoryNoChangeNeeded RepositoryResult = iota + 1
	RepositoryCompleted
	RepositoryNotCompleted
	// RepositoryStopped は、先行する対象リポジトリの異常によって、どの論理的な設定変更にも要求を送らなかったこと。
	RepositoryStopped
)

// RepositoryResults は、すべての RepositoryResult を返す。区別を別の形式 (JSON の語、JSON Schema) にも持つとき、足し忘れをテストで検出するために使う。
func RepositoryResults() []RepositoryResult {
	return []RepositoryResult{RepositoryNoChangeNeeded, RepositoryCompleted, RepositoryNotCompleted, RepositoryStopped}
}

// ChangeRecord は、承認した論理的な設定変更を実行して得た、変更結果を導く事実。
// change だけを持つ値は、先行する異常によって何も確かめずに止めた論理的な設定変更を表す。
type ChangeRecord struct {
	change changeplan.LogicalChange
	// operations は、変更前提を確かめた更新操作の記録を、change.Operations の先頭から並べたもの。
	// 変更前提を確かめなかった更新操作の記録は持たない。
	operations               []OperationRecord
	confirmation             DesiredStateConfirmation
	unexpectedOutsideChanges []UnexpectedOutsideChange
	// internalError は、reco の不具合で論理的な設定変更の実行が止まったときの error。
	// 送っている途中で止まった更新操作は、結果がゼロ値の成否不明のまま残る。
	internalError error
}

// OperationFailure は、論理的な設定変更の実行で失敗した操作 (待機、観測、更新要求) の error と、そのとき実行の中止を求められていたか。
// ゼロ値は失敗がなかったことを表す。失敗は、それが妨げた確認結果か更新操作の結果と組で持つ。
// 失敗を時点ごとのフィールドで別に持つと、確認不能なのに失敗がない、のような矛盾した記録を作れるため。
type OperationFailure struct {
	err         error
	interrupted bool
}

// OperationRecord は、論理的な設定変更を構成する一つの更新操作について、変更前提の確認結果と更新操作の結果。
type OperationRecord struct {
	precondition PreconditionCheck
	// update と updateFailure は Started が真のときだけ意味を持つ。偽のときのゼロ値は、開始しなかった更新操作の結果ではない。
	update github.UpdateOutcome
	// updateFailure は、更新要求の失敗。成功のときと、送っている途中で reco の不具合で止まったときはゼロ値である。
	updateFailure OperationFailure
	// rejectionStatus は、拒否された更新操作の、拒否の応答の HTTP ステータス。拒否でなければ 0 である。
	// 原因の候補を選ぶために、記録を作るときに更新要求の失敗から一度だけ読む。
	rejectionStatus int
}

// ChangeResult は、論理的な設定変更の変更結果。
type ChangeResult int

const (
	ChangeNotAttempted ChangeResult = iota
	ChangeFailed
	ChangeCompleted
)

// ChangeResults は、すべての ChangeResult を返す。区別を別の形式 (JSON の語、JSON Schema) にも持つとき、足し忘れをテストで検出するために使う。
func ChangeResults() []ChangeResult {
	return []ChangeResult{ChangeNotAttempted, ChangeFailed, ChangeCompleted}
}

// StartedUpdates は、実行全体で開始した更新操作が、GitHub の状態を変えた可能性を持つかの区分。
// 拒否された更新操作は、更新後の観測と変更結果の注記と同じく、GitHub の状態を変えなかったものとして扱う。
type StartedUpdates int

// ゼロ値を定義済みの区分と取り違えないよう 1 から始める。
const (
	// NoUpdateStarted は、更新操作を一つも開始しなかったこと。
	NoUpdateStarted StartedUpdates = iota + 1
	// OnlyRejectedUpdatesStarted は、更新操作を開始したが、どれも GitHub が拒否したこと。
	OnlyRejectedUpdatesStarted
	// UpdatesMayHaveChangedState は、成功か成否不明に終わった更新操作があること。
	UpdatesMayHaveChangedState
)

// NewRepositoryRecord は、対象リポジトリ target の記録を、論理的な設定変更の記録 changes から組み立てる。
func NewRepositoryRecord(target repository.Reference, changes []ChangeRecord) RepositoryRecord {
	return RepositoryRecord{target: target, changes: changes}
}

// Target は、記録の対象リポジトリを返す。
func (r RepositoryRecord) Target() repository.Reference {
	return r.target
}

// Changes は、論理的な設定変更の記録を実行順に返す。変更不要の対象リポジトリでは空を返す。
func (r RepositoryRecord) Changes() []ChangeRecord {
	return slices.Clone(r.changes)
}

// Result は、対象リポジトリの区別を導く。
// 実行を始めた対象リポジトリは、最初の論理的な設定変更の最初の更新操作の変更前提を必ず確かめる (確認不能を含む) ため、
// 停止は最初の記録が先行する異常で止められたことで分かる。停止の理由を別のフィールドに持つと、要求を送ったのに停止、のような矛盾した値を作れる。
func (r RepositoryRecord) Result() RepositoryResult {
	switch {
	case len(r.changes) == 0:
		return RepositoryNoChangeNeeded
	case AllCompleted(r.changes):
		return RepositoryCompleted
	case r.changes[0].StoppedByPrecedingAnomaly():
		return RepositoryStopped
	default:
		return RepositoryNotCompleted
	}
}

// NewChangeRecord は、論理的な設定変更 change の記録を、変更前提を確かめた更新操作の記録 operations、期待状態の確認結果 confirmation、
// 変更対象外の設定の予期しない変化 unexpected、reco の不具合で止まったときの error internalError から組み立てる。
// 実行は記録を事実を得るたびに書き足すため使わない。記録を読む側のテストが、実行を経ずに記録を作るために使う。
func NewChangeRecord(change changeplan.LogicalChange, operations []OperationRecord, confirmation DesiredStateConfirmation, unexpected []UnexpectedOutsideChange, internalError error) ChangeRecord {
	return ChangeRecord{change: change, operations: operations, confirmation: confirmation, unexpectedOutsideChanges: unexpected, internalError: internalError}
}

// OperationFailureOf は、ctx で実行した操作の失敗 err を返す。err が nil ならゼロ値を返す。
// 中断は err ではなく ctx で判定する。中断で終わった GitHub への要求は、通信の失敗も包むため。
func OperationFailureOf(ctx context.Context, err error) OperationFailure {
	if err == nil {
		return OperationFailure{}
	}
	return OperationFailure{err: err, interrupted: ctx.Err() != nil}
}

// Err は、失敗した操作の error を返す。失敗がなければ nil を返す。
func (f OperationFailure) Err() error {
	return f.err
}

// Interrupted は、失敗したときに実行の中止を求められていたかを返す。
func (f OperationFailure) Interrupted() bool {
	return f.interrupted
}

// NewOperationRecord は、変更前提の確認結果 precondition と、開始したときの更新操作の結果 update と更新要求の失敗 updateFailure から、更新操作の記録を組み立てる。
func NewOperationRecord(precondition PreconditionCheck, update github.UpdateOutcome, updateFailure OperationFailure) OperationRecord {
	record := OperationRecord{precondition: precondition, update: update, updateFailure: updateFailure}
	if update == github.UpdateRejected {
		record.rejectionStatus = rejectionStatusOf(updateFailure.err)
	}
	return record
}

// rejectionStatusOf は、拒否された更新操作の error err が持つ応答のステータスを返す。
// GitHub Access は拒否の error に必ずステータスを持たせるため、持たない error は不変条件の破れとして止まる。
func rejectionStatusOf(err error) int {
	var rejection *github.UpdateRejection
	if !errors.As(err, &rejection) {
		return invariant.Violated[int]("execution: rejected update error %v has no response status", err)
	}
	return rejection.Status
}

// Precondition は、変更前提の確認結果を返す。
func (o OperationRecord) Precondition() PreconditionCheck {
	return o.precondition
}

// Started は、この更新操作を開始したかを返す。
// 変更前提が成立したときに限り、必ず更新操作を一度開始するため、前提の成立と同値になる。
func (o OperationRecord) Started() bool {
	return o.precondition.held()
}

// Update は、開始した更新操作の結果を返す。開始しなかった更新操作のゼロ値は結果ではない。
func (o OperationRecord) Update() github.UpdateOutcome {
	return o.update
}

// Change は、記録の論理的な設定変更を返す。
func (r ChangeRecord) Change() changeplan.LogicalChange {
	return r.change
}

// Operation は、i 番目の更新操作の記録を返す。変更前提を確かめなかった更新操作は、ゼロ値 (PreconditionNotChecked) を返す。
func (r ChangeRecord) Operation(i int) OperationRecord {
	if i < len(r.operations) {
		return r.operations[i]
	}
	return OperationRecord{}
}

// Confirmation は、期待状態の確認結果を返す。確かめていなければゼロ値 (DesiredStateNotChecked) を返す。
func (r ChangeRecord) Confirmation() DesiredStateConfirmation {
	return r.confirmation
}

// UnexpectedOutsideChanges は、変更対象外の設定の予期しない変化を、比べた並びで返す。
func (r ChangeRecord) UnexpectedOutsideChanges() []UnexpectedOutsideChange {
	return slices.Clone(r.unexpectedOutsideChanges)
}

// InternalError は、reco の不具合で論理的な設定変更の実行が止まったときの error を返す。止まらなければ nil を返す。
func (r ChangeRecord) InternalError() error {
	return r.internalError
}

// Cause は、失敗した操作の error を、起きた順にまとめて返す。失敗がなければ nil を返す。
func (r ChangeRecord) Cause() error {
	var errs []error
	for _, operation := range r.operations {
		errs = append(errs, operation.precondition.operationFailure.err, operation.updateFailure.err)
	}
	return errors.Join(append(errs, r.confirmation.operationFailure.err)...)
}

// StoppedByPrecedingAnomaly は、先行する異常によって、何も確かめずに止めた論理的な設定変更かを返す。
// 不具合で止まった論理的な設定変更は、最初の変更前提を確かめる前に止まっても、先行する異常による停止ではない。
func (r ChangeRecord) StoppedByPrecedingAnomaly() bool {
	return len(r.operations) == 0 && r.internalError == nil
}

// UpdateStarted は、論理的な設定変更の更新操作を一つでも開始したかを返す。
// 更新操作は先頭から順に開始するため、先頭の更新操作を開始したかと同値になる。
func (r ChangeRecord) UpdateStarted() bool {
	return r.Operation(0).Started()
}

// updatesSucceeded は、論理的な設定変更のすべての更新操作が成功したかを返す。
// 開始しなかった更新操作が残っていれば、成功していない。
func (r ChangeRecord) updatesSucceeded() bool {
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

// MayHaveChangedState は、GitHub の状態を変えた可能性のある更新操作 (成功か成否不明) があるかを返す。
func (r ChangeRecord) MayHaveChangedState() bool {
	for _, operation := range r.operations {
		if operation.Started() && operation.update != github.UpdateRejected {
			return true
		}
	}
	return false
}

// HasUnknownOutcome は、開始した更新操作に成否不明があるかを返す。
func (r ChangeRecord) HasUnknownOutcome() bool {
	for _, operation := range r.operations {
		if operation.Started() && operation.update == github.UpdateUnknown {
			return true
		}
	}
	return false
}

// Result は、変更結果を導く。
func (r ChangeRecord) Result() ChangeResult {
	switch {
	case !r.UpdateStarted():
		return ChangeNotAttempted
	case r.internalError == nil && r.updatesSucceeded() && r.confirmation.outcome == DesiredStateMatched && len(r.unexpectedOutsideChanges) == 0:
		return ChangeCompleted
	default:
		return ChangeFailed
	}
}

// StartedUpdatesOf は、すべての対象リポジトリの記録 records から、開始した更新操作の区分を導く。
func StartedUpdatesOf(records []RepositoryRecord) StartedUpdates {
	started := NoUpdateStarted
	for _, r := range records {
		for _, record := range r.changes {
			if record.MayHaveChangedState() {
				return UpdatesMayHaveChangedState
			}
			if record.UpdateStarted() {
				started = OnlyRejectedUpdatesStarted
			}
		}
	}
	return started
}

// AllCompleted は、記録 records のすべての変更結果が完了かを返す。記録がなければ真を返す。
func AllCompleted(records []ChangeRecord) bool {
	for _, record := range records {
		if record.Result() != ChangeCompleted {
			return false
		}
	}
	return true
}
