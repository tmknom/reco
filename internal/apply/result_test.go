package apply

import (
	"context"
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
			operations: []operationRecord{{precondition: preconditionChanged(setting.RepositorySettingUnit(setting.AllowedActions))}},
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

// TestExecutionFailureOf は、失敗した操作の error と、そのとき実行の中止を求められていたかを、error ではなく ctx で判定することを確かめる。
//
//trace:checks FR-013
func TestExecutionFailureOf(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	// 中断で終わった要求は通信の失敗を包むため、context.Canceled を包まない error で中断を確かめる
	failure := errors.New("request failed")
	cases := []struct {
		name string
		ctx  context.Context
		err  error
		want executionFailure
	}{
		{name: "nil error is no failure even if interrupted", ctx: canceled, err: nil, want: executionFailure{}},
		{name: "error while running is a failure not interrupted", ctx: context.Background(), err: failure, want: executionFailure{err: failure}},
		{name: "error after the interruption is an interrupted failure", ctx: canceled, err: failure, want: executionFailure{err: failure, interrupted: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := executionFailureOf(tc.ctx, tc.err); got != tc.want {
				t.Errorf("executionFailureOf() = %+v, want %+v", got, tc.want)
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
				operations: []operationRecord{{precondition: preconditionChanged(setting.RepositorySettingUnit(setting.AllowedActions))}},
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
					{precondition: preconditionChanged(setting.RepositorySettingUnit(setting.AllowedActions))},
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
			record: changeRecord{operations: []operationRecord{{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded}}, confirmation: confirmationMismatched([]setting.Unit{setting.RepositorySettingUnit(setting.AllowAutoMerge)})},
			want:   failed,
		},
		{
			name: "success, match and other setting change is failed",
			record: changeRecord{
				operations: []operationRecord{{precondition: preconditionOf(preconditionHolds), update: github.UpdateSucceeded}}, confirmation: confirmationMatched(),
				unexpectedOutsideChanges: []unexpectedOutsideChange{boolOutsideChange(setting.DeleteBranchOnMerge, false, true)},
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

// TestStartedUpdatesOf は、結果を書けなかったときに添える、実行全体で開始した更新操作の区分の規則を確かめる。
func TestStartedUpdatesOf(t *testing.T) {
	target := mustReference(t, "owner/repo")
	notStarted := changeRecord{change: allowAutoMergeChange(), operations: []operationRecord{{precondition: preconditionOf(preconditionIdentityMismatch)}}}
	rejected := changeRecord{change: allowAutoMergeChange(), operations: []operationRecord{{precondition: preconditionOf(preconditionHolds), update: github.UpdateRejected}}}
	cases := []struct {
		name    string
		records []repositoryRecord
		want    startedUpdates
	}{
		{name: "no repository has a started update", records: []repositoryRecord{{target: target}, {target: target, changes: []changeRecord{notStarted}}}, want: noUpdateStarted},
		{
			name:    "only rejected updates are started updates that did not change the state",
			records: []repositoryRecord{{target: target, changes: []changeRecord{notStarted, rejected}}, {target: target, changes: []changeRecord{rejected}}},
			want:    onlyRejectedUpdatesStarted,
		},
		{
			name:    "a succeeded update only in a later repository after a rejected one may have changed the state",
			records: []repositoryRecord{{target: target, changes: []changeRecord{rejected}}, {target: target, changes: []changeRecord{completedRecord(allowAutoMergeChange())}}},
			want:    updatesMayHaveChangedState,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := startedUpdatesOf(tc.records); got != tc.want {
				t.Errorf("startedUpdatesOf() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestResultWriteError は、結果を書けなかったときの error が、更新操作を開始したかを示し、書き込みの失敗をたどれることを確かめる。
func TestResultWriteError(t *testing.T) {
	cases := []struct {
		name    string
		started startedUpdates
		want    string
	}{
		{name: "no started update says so", started: noUpdateStarted, want: "write the result: write failed; no update was started"},
		{
			name: "only rejected updates say that they were started and rejected without saying that changes may have been applied", started: onlyRejectedUpdatesStarted,
			want: "write the result: write failed; updates were started, but GitHub rejected all of them; run reco plan to see the remaining changes",
		},
		{
			name: "updates that may have changed the state say so and point to plan", started: updatesMayHaveChangedState,
			want: "write the result: write failed; updates were started and some changes may already have been applied; run reco plan to see the remaining changes",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := resultWriteError(errWrite, tc.started)
			if err.Error() != tc.want || !errors.Is(err, errWrite) {
				t.Errorf("resultWriteError() = %v, want %q wrapping %v", err, tc.want, errWrite)
			}
		})
	}
}

func TestResultWriteError_UndefinedStartedUpdatesPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("resultWriteError() did not panic")
		}
	}()
	_ = resultWriteError(errWrite, 0)
}
