package apply

import (
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// completedRecord は、change のすべての更新操作が成功し、期待状態との一致を確認できた記録。
func completedRecord(change changeplan.LogicalChange) changeRecord {
	operations := make([]operationRecord, len(change.Operations))
	for i := range operations {
		operations[i] = operationRecord{precondition: heldPrecondition(), update: github.UpdateSucceeded}
	}
	return changeRecord{change: change, operations: operations, confirmation: confirmationMatched()}
}

// started は、変更前提が成立して開始し、update に終わった更新操作の記録。
func started(update github.UpdateOutcome) operationRecord {
	return operationRecord{precondition: heldPrecondition(), update: update}
}

// startedFailing は、変更前提が成立して開始し、更新要求の失敗 failure を伴って update に終わった更新操作の記録。
func startedFailing(update github.UpdateOutcome, failure executionFailure) operationRecord {
	return operationRecord{precondition: heldPrecondition(), update: update, updateFailure: failure}
}

// unconfirmed は、更新直前の待機か観測の失敗 failure で変更前提を確かめられなかった更新操作の記録。
func unconfirmed(failure executionFailure) operationRecord {
	return operationRecord{precondition: unconfirmedPrecondition(failure)}
}

// operationSummary は、更新操作の記録から失敗を除いた、変更前提の確認結果の区別、変わっていた設定、更新操作の結果。
// 失敗の error は実行の中で包まれて同一性で比べられないため、記録はこれに写して == で比べ、失敗は cause で確かめる。
type operationSummary struct {
	outcome        preconditionOutcome
	changedSetting setting.Unit
	update         github.UpdateOutcome
}

// summarize は、更新操作の記録 records を、並びを保って operationSummary に写す。
func summarize(records []operationRecord) []operationSummary {
	out := make([]operationSummary, len(records))
	for i, r := range records {
		out[i] = operationSummary{outcome: r.precondition.outcome, changedSetting: r.precondition.changedSetting, update: r.update}
	}
	return out
}

// outsideChange は、変更対象外の設定 unit の値の全体か方式が、更新直前 before から更新後 after に変わった予期しない変化。
func outsideChange(unit setting.Unit, before, after outsideObservation) unexpectedOutsideChange {
	return unexpectedOutsideChange{setting: outsideSetting{unit: unit}, before: before, after: after}
}

// boolOutsideChange は、真偽値の変更対象外の設定 key が before から after に変わった予期しない変化。
func boolOutsideChange(key setting.Key, before, after bool) unexpectedOutsideChange {
	return outsideChange(setting.RepositorySettingUnit(key), observedOutside(setting.BoolValue(before)), observedOutside(setting.BoolValue(after)))
}

// unknownOutside は、知らない値の観測結果。
func unknownOutside() outsideObservation {
	return outsideObservation{}
}

// environmentOutsideChange は、Environment name の変更対象外の設定 key が before から after に変わった予期しない変化。
func environmentOutsideChange(t *testing.T, name string, key setting.Key, before, after outsideObservation) unexpectedOutsideChange {
	t.Helper()
	return outsideChange(setting.EnvironmentSettingUnit(key, mustEnvironmentName(t, name)), before, after)
}

// environmentBoolOutsideChange は、Environment name の真偽値の保護設定 key が before から after に変わった予期しない変化。
func environmentBoolOutsideChange(t *testing.T, name string, key setting.Key, before, after bool) unexpectedOutsideChange {
	t.Helper()
	return environmentOutsideChange(t, name, key, observedOutside(setting.BoolValue(before)), observedOutside(setting.BoolValue(after)))
}

// waitTimerOutsideChange は、Environment name の待機時間が before 分から after 分に変わった予期しない変化。
func waitTimerOutsideChange(t *testing.T, name string, before, after int) unexpectedOutsideChange {
	t.Helper()
	return environmentOutsideChange(t, name, setting.EnvironmentWaitTimer, observedOutside(setting.WaitTimerValue(before)), observedOutside(setting.WaitTimerValue(after)))
}

// modeOutsideChange は、Environment name のデプロイ元制限の方式が before から after に変わった予期しない変化。
func modeOutsideChange(t *testing.T, name string, before, after setting.DeploymentBranchPolicyMode) unexpectedOutsideChange {
	t.Helper()
	return environmentOutsideChange(t, name, setting.EnvironmentDeploymentBranchPolicy,
		outsideObservation{value: modeOutsideValue(before), observed: true}, outsideObservation{value: modeOutsideValue(after), observed: true})
}

// observedReviewers は、担当者の集合 s を観測値とする観測結果。
func observedReviewers(s setting.ReviewerSet) outsideObservation {
	return observedOutside(setting.ReviewerSetValue(s))
}

// immutableSubjectOutsideChange は、subject のカスタマイズの省略した項目 use_immutable_subject が before から after に変わった予期しない変化。
func immutableSubjectOutsideChange(before, after bool) unexpectedOutsideChange {
	return unexpectedOutsideChange{
		setting: outsideSetting{unit: setting.RepositorySettingUnit(setting.OIDCSubject), item: setting.OIDCSubjectUseImmutableSubject},
		before:  observedOutside(setting.BoolValue(before)), after: observedOutside(setting.BoolValue(after)),
	}
}
