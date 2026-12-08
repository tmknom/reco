package execution

import (
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// completedRecord は、change のすべての更新操作が成功し、期待状態との一致を確認できた記録。
func completedRecord(change changeplan.LogicalChange) ChangeRecord {
	operations := make([]OperationRecord, len(change.Operations))
	for i := range operations {
		operations[i] = OperationRecord{precondition: HeldPrecondition(), update: github.UpdateSucceeded}
	}
	return ChangeRecord{change: change, operations: operations, confirmation: ConfirmationMatched()}
}

// started は、変更前提が成立して開始し、update に終わった更新操作の記録。
func started(update github.UpdateOutcome) OperationRecord {
	return OperationRecord{precondition: HeldPrecondition(), update: update}
}

// startedFailing は、変更前提が成立して開始し、更新要求の失敗 failure を伴って update に終わった更新操作の記録。
func startedFailing(update github.UpdateOutcome, failure OperationFailure) OperationRecord {
	return OperationRecord{precondition: HeldPrecondition(), update: update, updateFailure: failure}
}

// unconfirmed は、更新直前の待機か観測の失敗 failure で変更前提を確かめられなかった更新操作の記録。
func unconfirmed(failure OperationFailure) OperationRecord {
	return OperationRecord{precondition: UnconfirmedPrecondition(failure)}
}

// operationSummary は、更新操作の記録から失敗を除いた、変更前提の確認結果の区別、変わっていた設定、更新操作の結果。
// 失敗の error は実行の中で包まれて同一性で比べられないため、記録はこれに写して == で比べ、失敗は Cause で確かめる。
type operationSummary struct {
	outcome        PreconditionOutcome
	changedSetting setting.Unit
	update         github.UpdateOutcome
}

// summarize は、更新操作の記録 records を、並びを保って operationSummary に写す。
func summarize(records []OperationRecord) []operationSummary {
	out := make([]operationSummary, len(records))
	for i, r := range records {
		out[i] = operationSummary{outcome: r.precondition.outcome, changedSetting: r.precondition.changedSetting, update: r.update}
	}
	return out
}

// outsideChange は、変更対象外の設定 unit の値の全体か方式が、更新直前 before から更新後 after に変わった予期しない変化。
func outsideChange(unit setting.Unit, before, after OutsideObservation) UnexpectedOutsideChange {
	return UnexpectedOutsideChange{setting: outsideSetting{unit: unit}, before: before, after: after}
}

// boolOutsideChange は、真偽値の変更対象外の設定 key が before から after に変わった予期しない変化。
func boolOutsideChange(key setting.Key, before, after bool) UnexpectedOutsideChange {
	return outsideChange(setting.RepositorySettingUnit(key), ObservedOutsideValue(setting.BoolValue(before)), ObservedOutsideValue(setting.BoolValue(after)))
}

// unknownOutside は、知らない値の観測結果。
func unknownOutside() OutsideObservation {
	return OutsideObservation{}
}

// environmentOutsideChange は、Environment name の変更対象外の設定 key が before から after に変わった予期しない変化。
func environmentOutsideChange(t *testing.T, name string, key setting.Key, before, after OutsideObservation) UnexpectedOutsideChange {
	t.Helper()
	return outsideChange(setting.EnvironmentSettingUnit(key, mustEnvironmentName(t, name)), before, after)
}

// environmentBoolOutsideChange は、Environment name の真偽値の保護設定 key が before から after に変わった予期しない変化。
func environmentBoolOutsideChange(t *testing.T, name string, key setting.Key, before, after bool) UnexpectedOutsideChange {
	t.Helper()
	return environmentOutsideChange(t, name, key, ObservedOutsideValue(setting.BoolValue(before)), ObservedOutsideValue(setting.BoolValue(after)))
}

// waitTimerOutsideChange は、Environment name の待機時間が before 分から after 分に変わった予期しない変化。
func waitTimerOutsideChange(t *testing.T, name string, before, after int) UnexpectedOutsideChange {
	t.Helper()
	return environmentOutsideChange(t, name, setting.EnvironmentWaitTimer, ObservedOutsideValue(setting.WaitTimerValue(before)), ObservedOutsideValue(setting.WaitTimerValue(after)))
}

// modeOutsideChange は、Environment name のデプロイ元制限の方式が before から after に変わった予期しない変化。
func modeOutsideChange(t *testing.T, name string, before, after setting.DeploymentBranchPolicyMode) UnexpectedOutsideChange {
	t.Helper()
	return environmentOutsideChange(t, name, setting.EnvironmentDeploymentBranchPolicy, ObservedOutsideMode(before), ObservedOutsideMode(after))
}

// observedReviewers は、担当者の集合 s を観測値とする観測結果。
func observedReviewers(s setting.ReviewerSet) OutsideObservation {
	return ObservedOutsideValue(setting.ReviewerSetValue(s))
}

// immutableSubjectOutsideChange は、subject のカスタマイズの省略した項目 use_immutable_subject が before から after に変わった予期しない変化。
func immutableSubjectOutsideChange(before, after bool) UnexpectedOutsideChange {
	return NewUnexpectedOutsideChange(
		setting.RepositorySettingUnit(setting.OIDCSubject), setting.OIDCSubjectUseImmutableSubject,
		ObservedOutsideValue(setting.BoolValue(before)), ObservedOutsideValue(setting.BoolValue(after)),
	)
}
