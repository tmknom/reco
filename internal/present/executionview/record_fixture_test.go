package executionview

import (
	"context"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/execution"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// repositoryOf は、対象リポジトリ target の記録が changes の記録。変更不要の対象リポジトリは changes を渡さない。
func repositoryOf(target repository.Reference, changes ...execution.ChangeRecord) execution.RepositoryRecord {
	return execution.NewRepositoryRecord(target, changes)
}

// completedRecord は、change のすべての更新操作が成功し、期待状態との一致を確認できた記録。
func completedRecord(change changeplan.LogicalChange) execution.ChangeRecord {
	operations := make([]execution.OperationRecord, len(change.Operations))
	for i := range operations {
		operations[i] = started(github.UpdateSucceeded)
	}
	return execution.NewChangeRecord(change, operations, execution.ConfirmationMatched(), nil, nil)
}

// uncheckedRecord は、change のすべての更新操作が成功したのに、期待状態を確かめていない記録。
// 完了でないのに完了を妨げた事実がなく、実行が作らない。
func uncheckedRecord(change changeplan.LogicalChange) execution.ChangeRecord {
	operations := make([]execution.OperationRecord, len(change.Operations))
	for i := range operations {
		operations[i] = started(github.UpdateSucceeded)
	}
	return recordOf(change, operations...)
}

// stoppedRecord は、先行する異常によって、何も確かめずに止めた change の記録。
func stoppedRecord(change changeplan.LogicalChange) execution.ChangeRecord {
	return recordOf(change)
}

// recordOf は、期待状態を確かめていない change の記録が operations の記録。
func recordOf(change changeplan.LogicalChange, operations ...execution.OperationRecord) execution.ChangeRecord {
	return execution.NewChangeRecord(change, operations, execution.DesiredStateConfirmation{}, nil, nil)
}

// confirmedRecord は、change の更新操作の記録が operations で、期待状態の確認結果が confirmation の記録。
func confirmedRecord(change changeplan.LogicalChange, confirmation execution.DesiredStateConfirmation, operations ...execution.OperationRecord) execution.ChangeRecord {
	return execution.NewChangeRecord(change, operations, confirmation, nil, nil)
}

// started は、変更前提が成立して開始し、update に終わった更新操作の記録。
func started(update github.UpdateOutcome) execution.OperationRecord {
	return execution.NewOperationRecord(execution.HeldPrecondition(), update, execution.OperationFailure{})
}

// startedFailing は、変更前提が成立して開始し、更新要求の失敗 failure を伴って update に終わった更新操作の記録。
func startedFailing(update github.UpdateOutcome, failure execution.OperationFailure) execution.OperationRecord {
	return execution.NewOperationRecord(execution.HeldPrecondition(), update, failure)
}

// rejectedWith は、変更前提が成立して開始し、GitHub がステータス status の応答で拒否した更新操作の記録。kind は応答を分類した失敗の種類である。
// GitHub Access と同じく、拒否の error は応答のステータスを持つ。
func rejectedWith(status int, kind error) execution.OperationRecord {
	return startedFailing(github.UpdateRejected, failureOf(&github.UpdateRejection{Status: status, Err: kind}))
}

// notStarted は、変更前提の確認結果 check が成立でなく、開始しなかった更新操作の記録。
func notStarted(check execution.PreconditionCheck) execution.OperationRecord {
	return execution.NewOperationRecord(check, 0, execution.OperationFailure{})
}

// unconfirmed は、更新直前の待機か観測の失敗 failure で変更前提を確かめられなかった更新操作の記録。
func unconfirmed(failure execution.OperationFailure) execution.OperationRecord {
	return notStarted(execution.UnconfirmedPrecondition(failure))
}

// failureOf は、中断を求められていないときの操作の失敗 err。
func failureOf(err error) execution.OperationFailure {
	return execution.OperationFailureOf(context.Background(), err)
}

// interruptedFailure は、実行の中止を求められているときの操作の失敗 err。
func interruptedFailure(err error) execution.OperationFailure {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return execution.OperationFailureOf(ctx, err)
}

// outsideChange は、変更対象外の設定 unit の値の全体か方式が、更新直前 before から更新後 after に変わった予期しない変化。
func outsideChange(unit setting.Unit, before, after execution.OutsideObservation) execution.UnexpectedOutsideChange {
	return execution.NewUnexpectedOutsideChange(unit, "", before, after)
}

// boolOutsideChange は、真偽値の変更対象外の設定 key が before から after に変わった予期しない変化。
func boolOutsideChange(key setting.Key, before, after bool) execution.UnexpectedOutsideChange {
	return outsideChange(setting.RepositorySettingUnit(key), execution.ObservedOutsideValue(setting.BoolValue(before)), execution.ObservedOutsideValue(setting.BoolValue(after)))
}

// unknownOutside は、知らない値の観測結果。
func unknownOutside() execution.OutsideObservation {
	return execution.OutsideObservation{}
}

// environmentOutsideChange は、Environment name の変更対象外の設定 key が before から after に変わった予期しない変化。
func environmentOutsideChange(t *testing.T, name string, key setting.Key, before, after execution.OutsideObservation) execution.UnexpectedOutsideChange {
	t.Helper()
	return outsideChange(setting.EnvironmentSettingUnit(key, mustEnvironmentName(t, name)), before, after)
}

// waitTimerOutsideChange は、Environment name の待機時間が before 分から after 分に変わった予期しない変化。
func waitTimerOutsideChange(t *testing.T, name string, before, after int) execution.UnexpectedOutsideChange {
	t.Helper()
	return environmentOutsideChange(t, name, setting.EnvironmentWaitTimer, execution.ObservedOutsideValue(setting.WaitTimerValue(before)), execution.ObservedOutsideValue(setting.WaitTimerValue(after)))
}

// modeOutsideChange は、Environment name のデプロイ元制限の方式が before から after に変わった予期しない変化。
func modeOutsideChange(t *testing.T, name string, before, after setting.DeploymentBranchPolicyMode) execution.UnexpectedOutsideChange {
	t.Helper()
	return environmentOutsideChange(t, name, setting.EnvironmentDeploymentBranchPolicy, execution.ObservedOutsideMode(before), execution.ObservedOutsideMode(after))
}

// observedReviewers は、担当者の集合 s を観測値とする観測結果。
func observedReviewers(s setting.ReviewerSet) execution.OutsideObservation {
	return execution.ObservedOutsideValue(setting.ReviewerSetValue(s))
}

// reviewerSetWithLogin は、種類が利用者で ID が id の担当者に login を添えた、required_reviewers の保護ルールの担当者の集合。
func reviewerSetWithLogin(id int64, login string) setting.ReviewerSet {
	reviewer := setting.Reviewer{Type: setting.ReviewerUser, ID: id}
	return setting.ReviewerSetOfRule(&setting.RequiredReviewers{Reviewers: []setting.Reviewer{reviewer}, Logins: map[setting.Reviewer]string{reviewer: login}})
}

// immutableSubjectOutsideChange は、subject のカスタマイズの省略した項目 use_immutable_subject が before から after に変わった予期しない変化。
func immutableSubjectOutsideChange(before, after bool) execution.UnexpectedOutsideChange {
	return execution.NewUnexpectedOutsideChange(setting.RepositorySettingUnit(setting.OIDCSubject), setting.OIDCSubjectUseImmutableSubject,
		execution.ObservedOutsideValue(setting.BoolValue(before)), execution.ObservedOutsideValue(setting.BoolValue(after)))
}
