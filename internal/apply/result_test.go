package apply

import (
	"errors"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// TestChangeRecord_MayHaveChangedState は、更新後に観測するかを決める、GitHub の状態を変えた可能性のある更新操作の規則を確かめる。
//
//trace:checks FR-012
func TestChangeRecord_MayHaveChangedState(t *testing.T) {
	succeeded := operationRecord{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded}
	rejected := operationRecord{precondition: preconditionOf(preconditionHolds), update: github.UpdateRejected}
	cases := []struct {
		name       string
		operations []operationRecord
		want       bool
	}{
		{name: "no record has not changed the state", want: false},
		{
			// 開始しなかった記録の update はゼロ値の UpdateUnknown で、成否不明ではない
			name:       "first precondition not holding has not changed the state",
			operations: []operationRecord{{precondition: preconditionChanged(setting.Unit{Key: setting.AllowedActions})}},
			want:       false,
		},
		{name: "only a rejected update has not changed the state", operations: []operationRecord{rejected}, want: false},
		{name: "unknown update may have changed the state", operations: []operationRecord{{precondition: preconditionOf(preconditionHolds), update: github.UpdateUnknown}}, want: true},
		{name: "succeeded update then a not started one may have changed the state", operations: []operationRecord{succeeded, {precondition: preconditionOf(preconditionUnconfirmed)}}, want: true},
		{name: "succeeded update then a rejected one may have changed the state", operations: []operationRecord{succeeded, rejected}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := changeRecord{change: toSelectedChange(), operations: tc.operations}
			if got := record.mayHaveChangedState(); got != tc.want {
				t.Errorf("mayHaveChangedState() = %v, want %v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-013
func TestChangeRecord_Result(t *testing.T) {
	cases := []struct {
		name   string
		record changeRecord
		want   changeResult
	}{
		{name: "zero value is not attempted", record: changeRecord{}, want: notAttempted},
		{
			name: "success, match and no other setting change is complete",
			record: changeRecord{
				change:     allowAutoMergeChange(),
				operations: []operationRecord{{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded}}, confirmation: confirmationMatched(),
			},
			want: completed,
		},
		{
			// 一致を確かめたあと、変更対象外の設定を比べる途中で止まると、予期しない変化を確かめていない
			name: "success and match stopped by an internal error is failed",
			record: changeRecord{
				change:     allowAutoMergeChange(),
				operations: []operationRecord{{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded}}, confirmation: confirmationMatched(),
				internalError: errors.New("internal error: broken"),
			},
			want: failed,
		},
		{
			name: "two updates whose first precondition does not hold is not attempted",
			record: changeRecord{
				change:     toSelectedChange(),
				operations: []operationRecord{{precondition: preconditionChanged(setting.Unit{Key: setting.AllowedActions})}},
			},
			want: notAttempted,
		},
		{
			// 更新をすでに開始しているため、後続を開始しなかったことは未実行にならない。
			// 更新後の観測が期待状態と一致しても、必要な更新操作の成功を確認していないため完了にならない
			name: "two updates whose second precondition does not hold after the first succeeds is failed even with a match",
			record: changeRecord{
				change: toSelectedChange(),
				operations: []operationRecord{
					{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded},
					{precondition: preconditionChanged(setting.Unit{Key: setting.AllowedActions})},
				},
				confirmation: confirmationMatched(),
			},
			want: failed,
		},
		{
			// executeChange は後続の記録を必ず積むため作らない形。完了に全更新操作の成功が要るという定義を、記録の数でも固定する
			name: "two updates with a record only for the succeeded first and a match is failed",
			record: changeRecord{
				change:       toSelectedChange(),
				operations:   []operationRecord{{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded}},
				confirmation: confirmationMatched(),
			},
			want: failed,
		},
		{
			name: "two updates both succeeded with a match and no other setting change is complete",
			record: changeRecord{
				change: toSelectedChange(),
				operations: []operationRecord{
					{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded},
					{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded},
				},
				confirmation: confirmationMatched(),
			},
			want: completed,
		},
		{
			name: "two updates with the second unknown and a match is failed",
			record: changeRecord{
				change: toSelectedChange(),
				operations: []operationRecord{
					{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded},
					{precondition: preconditionOf(preconditionHolds), update: github.UpdateUnknown},
				},
				confirmation: confirmationMatched(),
			},
			want: failed,
		},
		{
			name:   "success and mismatch is failed",
			record: changeRecord{operations: []operationRecord{{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded}}, confirmation: confirmationMismatched([]setting.Unit{{Key: setting.AllowAutoMerge}})},
			want:   failed,
		},
		{
			name: "success, match and other setting change is failed",
			record: changeRecord{
				operations: []operationRecord{{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded}}, confirmation: confirmationMatched(),
				unexpectedOutsideChanges: []unexpectedOutsideChange{{Setting: string(setting.DeleteBranchOnMerge), Before: "false", After: "true"}},
			},
			want: failed,
		},
		{
			name:   "unknown outcome with a match is failed",
			record: changeRecord{operations: []operationRecord{{precondition: preconditionOf(preconditionHolds), update: github.UpdateUnknown}}, confirmation: confirmationMatched()},
			want:   failed,
		},
		{
			name:   "rejected update is failed",
			record: changeRecord{operations: []operationRecord{{precondition: preconditionOf(preconditionHolds), update: github.UpdateRejected}}},
			want:   failed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.record.result(); got != tc.want {
				t.Errorf("result() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestRepositoryRecord_Result は、対象リポジトリごとの集約の四つの区別を確かめる。
//
//trace:checks FR-013 INV-005
func TestRepositoryRecord_Result(t *testing.T) {
	failed := changeRecord{change: allowAutoMergeChange(), operations: []operationRecord{started(github.UpdateRejected)}}
	unconfirmed := changeRecord{change: deleteBranchOnMergeChange(), operations: []operationRecord{{precondition: preconditionOf(preconditionUnconfirmed)}}}
	cases := []struct {
		name    string
		changes []changeRecord
		want    repositoryResult
	}{
		{name: "no logical change is no change needed", want: repositoryNoChangeNeeded},
		{name: "all complete is completed", changes: []changeRecord{completedRecord(deleteBranchOnMergeChange()), completedRecord(allowAutoMergeChange())}, want: repositoryCompleted},
		{name: "complete then failed is not completed", changes: []changeRecord{completedRecord(deleteBranchOnMergeChange()), failed}, want: repositoryNotCompleted},
		{
			name:    "precondition not confirmed then stopped is not completed because the precondition was checked",
			changes: []changeRecord{unconfirmed, {change: allowAutoMergeChange()}},
			want:    repositoryNotCompleted,
		},
		{
			name:    "all stopped without checking any precondition is stopped",
			changes: []changeRecord{{change: deleteBranchOnMergeChange()}, {change: allowAutoMergeChange()}},
			want:    repositoryStopped,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := repositoryRecord{target: mustReference(t, "owner/repo"), changes: tc.changes}
			if got := record.result(); got != tc.want {
				t.Errorf("result() = %v, want %v", got, tc.want)
			}
		})
	}
}
