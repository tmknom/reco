package execution

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestChangeRecord_MayHaveChangedState は、更新後に観測するかを決める、GitHub の状態を変えた可能性のある更新操作の規則を確かめる。
//
//trace:checks FR-012
func TestChangeRecord_MayHaveChangedState(t *testing.T) {
	succeeded := OperationRecord{precondition: HeldPrecondition(), update: github.UpdateSucceeded}
	rejected := OperationRecord{precondition: HeldPrecondition(), update: github.UpdateRejected}
	cases := []struct {
		name       string
		operations []OperationRecord
		want       bool
	}{
		{name: "no record has not changed the state", want: false},
		{
			// 開始しなかった記録の update はゼロ値の UpdateUnknown で、成否不明ではない
			name:       "first precondition not holding has not changed the state",
			operations: []OperationRecord{{precondition: ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions))}},
			want:       false,
		},
		{name: "only a rejected update has not changed the state", operations: []OperationRecord{rejected}, want: false},
		{name: "unknown update may have changed the state", operations: []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateUnknown}}, want: true},
		{name: "succeeded update then a not started one may have changed the state", operations: []OperationRecord{succeeded, unconfirmed(OperationFailure{err: observation.ErrUnexpectedResponse})}, want: true},
		{name: "succeeded update then a rejected one may have changed the state", operations: []OperationRecord{succeeded, rejected}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := ChangeRecord{change: toSelectedChange(), operations: tc.operations}
			if got := record.MayHaveChangedState(); got != tc.want {
				t.Errorf("MayHaveChangedState() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestOperationFailureOf は、失敗した操作の error と、そのとき実行の中止を求められていたかを、error ではなく ctx で判定することを確かめる。
//
//trace:checks FR-013
func TestOperationFailureOf(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	// 中断で終わった要求は通信の失敗を包むため、context.Canceled を包まない error で中断を確かめる
	failure := errors.New("request failed")
	cases := []struct {
		name string
		ctx  context.Context
		err  error
		want OperationFailure
	}{
		{name: "nil error is no failure even if interrupted", ctx: canceled, err: nil, want: OperationFailure{}},
		{name: "error while running is a failure not interrupted", ctx: context.Background(), err: failure, want: OperationFailure{err: failure}},
		{name: "error after the interruption is an interrupted failure", ctx: canceled, err: failure, want: OperationFailure{err: failure, interrupted: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := OperationFailureOf(tc.ctx, tc.err); got != tc.want {
				t.Errorf("OperationFailureOf() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

//trace:checks FR-013
func TestChangeRecord_Result(t *testing.T) {
	cases := []struct {
		name   string
		record ChangeRecord
		want   ChangeResult
	}{
		{name: "zero value is not attempted", record: ChangeRecord{}, want: ChangeNotAttempted},
		{
			name: "success, match and no other setting change is complete",
			record: ChangeRecord{
				change:     allowAutoMergeChange(),
				operations: []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateSucceeded}}, confirmation: ConfirmationMatched(),
			},
			want: ChangeCompleted,
		},
		{
			// 一致を確かめたあと、変更対象外の設定を比べる途中で止まると、予期しない変化を確かめていない
			name: "success and match stopped by an internal error is failed",
			record: ChangeRecord{
				change:     allowAutoMergeChange(),
				operations: []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateSucceeded}}, confirmation: ConfirmationMatched(),
				internalError: errors.New("internal error: broken"),
			},
			want: ChangeFailed,
		},
		{
			name: "two updates whose first precondition does not hold is not attempted",
			record: ChangeRecord{
				change:     toSelectedChange(),
				operations: []OperationRecord{{precondition: ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions))}},
			},
			want: ChangeNotAttempted,
		},
		{
			// 更新をすでに開始しているため、後続を開始しなかったことは未実行にならない。
			// 更新後の観測が期待状態と一致しても、必要な更新操作の成功を確認していないため完了にならない
			name: "two updates whose second precondition does not hold after the first succeeds is failed even with a match",
			record: ChangeRecord{
				change: toSelectedChange(),
				operations: []OperationRecord{
					{precondition: HeldPrecondition(), update: github.UpdateSucceeded},
					{precondition: ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions))},
				},
				confirmation: ConfirmationMatched(),
			},
			want: ChangeFailed,
		},
		{
			// executeChange は後続の記録を必ず積むため作らない形。完了に全更新操作の成功が要るという定義を、記録の数でも固定する
			name: "two updates with a record only for the succeeded first and a match is failed",
			record: ChangeRecord{
				change:       toSelectedChange(),
				operations:   []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateSucceeded}},
				confirmation: ConfirmationMatched(),
			},
			want: ChangeFailed,
		},
		{
			name: "two updates both succeeded with a match and no other setting change is complete",
			record: ChangeRecord{
				change: toSelectedChange(),
				operations: []OperationRecord{
					{precondition: HeldPrecondition(), update: github.UpdateSucceeded},
					{precondition: HeldPrecondition(), update: github.UpdateSucceeded},
				},
				confirmation: ConfirmationMatched(),
			},
			want: ChangeCompleted,
		},
		{
			name: "two updates with the second unknown and a match is failed",
			record: ChangeRecord{
				change: toSelectedChange(),
				operations: []OperationRecord{
					{precondition: HeldPrecondition(), update: github.UpdateSucceeded},
					{precondition: HeldPrecondition(), update: github.UpdateUnknown},
				},
				confirmation: ConfirmationMatched(),
			},
			want: ChangeFailed,
		},
		{
			name:   "success and mismatch is failed",
			record: ChangeRecord{operations: []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateSucceeded}}, confirmation: ConfirmationMismatched([]MismatchedSetting{{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: setting.BoolValue(false)}})},
			want:   ChangeFailed,
		},
		{
			name: "success, match and other setting change is failed",
			record: ChangeRecord{
				operations: []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateSucceeded}}, confirmation: ConfirmationMatched(),
				unexpectedOutsideChanges: []UnexpectedOutsideChange{boolOutsideChange(setting.DeleteBranchOnMerge, false, true)},
			},
			want: ChangeFailed,
		},
		{
			name:   "unknown outcome with a match is failed",
			record: ChangeRecord{operations: []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateUnknown}}, confirmation: ConfirmationMatched()},
			want:   ChangeFailed,
		},
		{
			name:   "rejected update is failed",
			record: ChangeRecord{operations: []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateRejected}}},
			want:   ChangeFailed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.record.Result(); got != tc.want {
				t.Errorf("Result() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestRepositoryRecord_Result は、対象リポジトリごとの集約の四つの区別を確かめる。
//
//trace:checks FR-013 INV-005
func TestRepositoryRecord_Result(t *testing.T) {
	failed := ChangeRecord{change: allowAutoMergeChange(), operations: []OperationRecord{started(github.UpdateRejected)}}
	unconfirmedRecord := ChangeRecord{change: deleteBranchOnMergeChange(), operations: []OperationRecord{unconfirmed(OperationFailure{err: observation.ErrUnexpectedResponse})}}
	cases := []struct {
		name    string
		changes []ChangeRecord
		want    RepositoryResult
	}{
		{name: "no logical change is no change needed", want: RepositoryNoChangeNeeded},
		{name: "all complete is completed", changes: []ChangeRecord{completedRecord(deleteBranchOnMergeChange()), completedRecord(allowAutoMergeChange())}, want: RepositoryCompleted},
		{name: "complete then failed is not completed", changes: []ChangeRecord{completedRecord(deleteBranchOnMergeChange()), failed}, want: RepositoryNotCompleted},
		{
			name:    "precondition not confirmed then stopped is not completed because the precondition was checked",
			changes: []ChangeRecord{unconfirmedRecord, {change: allowAutoMergeChange()}},
			want:    RepositoryNotCompleted,
		},
		{
			name:    "all stopped without checking any precondition is stopped",
			changes: []ChangeRecord{{change: deleteBranchOnMergeChange()}, {change: allowAutoMergeChange()}},
			want:    RepositoryStopped,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := RepositoryRecord{target: mustReference(t, "owner/repo"), changes: tc.changes}
			if got := record.Result(); got != tc.want {
				t.Errorf("Result() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestStartedUpdatesOf は、結果を書けなかったときに添える、実行全体で開始した更新操作の区分の規則を確かめる。
func TestStartedUpdatesOf(t *testing.T) {
	target := mustReference(t, "owner/repo")
	notStarted := ChangeRecord{change: allowAutoMergeChange(), operations: []OperationRecord{{precondition: IdentityMismatchedPrecondition()}}}
	rejected := ChangeRecord{change: allowAutoMergeChange(), operations: []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateRejected}}}
	cases := []struct {
		name    string
		records []RepositoryRecord
		want    StartedUpdates
	}{
		{name: "no repository has a started update", records: []RepositoryRecord{{target: target}, {target: target, changes: []ChangeRecord{notStarted}}}, want: NoUpdateStarted},
		{
			name:    "only rejected updates are started updates that did not change the state",
			records: []RepositoryRecord{{target: target, changes: []ChangeRecord{notStarted, rejected}}, {target: target, changes: []ChangeRecord{rejected}}},
			want:    OnlyRejectedUpdatesStarted,
		},
		{
			name:    "a succeeded update only in a later repository after a rejected one may have changed the state",
			records: []RepositoryRecord{{target: target, changes: []ChangeRecord{rejected}}, {target: target, changes: []ChangeRecord{completedRecord(allowAutoMergeChange())}}},
			want:    UpdatesMayHaveChangedState,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := StartedUpdatesOf(tc.records); got != tc.want {
				t.Errorf("StartedUpdatesOf() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestChangeRecord_HasUnknownOutcome は、開始した更新操作に成否不明があるときだけ真になることを確かめる。
func TestChangeRecord_HasUnknownOutcome(t *testing.T) {
	cases := []struct {
		name       string
		operations []OperationRecord
		want       bool
	}{
		{name: "no record has no unknown outcome", want: false},
		{
			// 開始しなかった記録の update はゼロ値の UpdateUnknown で、成否不明ではない
			name:       "update not started has no unknown outcome",
			operations: []OperationRecord{{precondition: ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions))}},
			want:       false,
		},
		{name: "succeeded and rejected updates have no unknown outcome", operations: []OperationRecord{started(github.UpdateSucceeded), started(github.UpdateRejected)}, want: false},
		{name: "started update with an unknown outcome has it", operations: []OperationRecord{started(github.UpdateSucceeded), started(github.UpdateUnknown)}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := ChangeRecord{change: toSelectedChange(), operations: tc.operations}
			if got := record.HasUnknownOutcome(); got != tc.want {
				t.Errorf("HasUnknownOutcome() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestKindLists は、区別の一覧が、宣言したすべての値を重ねずに持つことを確かめる。
// 区別は iota で続けて宣言するため、異なる値が宣言の数だけあれば、すべての値を持つ。区別を足して一覧に足し忘れたら失敗する。
func TestKindLists(t *testing.T) {
	cases := []struct {
		file, typeName string
		values         []int
	}{
		{file: "record.go", typeName: "ChangeResult", values: intsOf(ChangeResults())},
		{file: "record.go", typeName: "RepositoryResult", values: intsOf(RepositoryResults())},
		{file: "blocking_event.go", typeName: "BlockingEventKind", values: intsOf(BlockingEventKinds())},
	}
	for _, tc := range cases {
		t.Run(tc.typeName, func(t *testing.T) {
			distinct := slices.Compact(slices.Sorted(slices.Values(tc.values)))
			if want := declaredConstantCount(t, tc.file, tc.typeName); len(tc.values) != want || len(distinct) != want {
				t.Errorf("list of %s = %v, want the %d declared values without repetition", tc.typeName, tc.values, want)
			}
		})
	}
}

func intsOf[T ~int](values []T) []int {
	ints := make([]int, len(values))
	for i, v := range values {
		ints[i] = int(v)
	}
	return ints
}

// TestRecordReaders は、記録の読み取りが、コンストラクタに渡した事実をそのまま返し、返す並びを書き換えても記録を変えないことを確かめる。
func TestRecordReaders(t *testing.T) {
	target := mustReference(t, "owner/repo")
	change := allowAutoMergeChange()
	failure := OperationFailure{err: &github.UpdateRejection{Status: http.StatusForbidden, Err: observation.ErrForbidden}, interrupted: true}
	operation := NewOperationRecord(HeldPrecondition(), github.UpdateRejected, failure)
	confirmation := ConfirmationMatched()
	outside := []UnexpectedOutsideChange{boolOutsideChange(setting.DeleteBranchOnMerge, false, true)}
	internal := errors.New("internal error: broken")
	record := NewChangeRecord(change, []OperationRecord{operation}, confirmation, outside, internal)
	repositoryRecord := NewRepositoryRecord(target, []ChangeRecord{record})

	t.Run("repository record returns its target and a copy of its change records", func(t *testing.T) {
		if repositoryRecord.Target() != target {
			t.Errorf("Target() = %v, want %v", repositoryRecord.Target(), target)
		}
		changes := repositoryRecord.Changes()
		if len(changes) != 1 || !errors.Is(changes[0].InternalError(), internal) {
			t.Errorf("Changes() = %v, want [%v]", changes, record)
		}
		changes[0] = ChangeRecord{}
		if !errors.Is(repositoryRecord.Changes()[0].InternalError(), internal) {
			t.Error("Changes() reflects a change of the returned slice, want a copy")
		}
	})

	t.Run("change record returns its facts and copies of its unexpected outside changes", func(t *testing.T) {
		if !reflect.DeepEqual(record.Change(), change) {
			t.Errorf("Change() = %v, want %v", record.Change(), change)
		}
		if got := record.Operation(0); got.Precondition() != HeldPrecondition() || got.Update() != github.UpdateRejected {
			t.Errorf("Operation(0) = %v, want %v", got, operation)
		}
		if got := record.Operation(1); got.Precondition().Outcome() != PreconditionNotChecked {
			t.Errorf("Operation(1) = %v, want the zero value for the operation whose precondition was not checked", got)
		}
		if record.Confirmation().Outcome() != confirmation.Outcome() {
			t.Errorf("Confirmation() = %v, want %v", record.Confirmation(), confirmation)
		}
		if !errors.Is(record.InternalError(), internal) {
			t.Errorf("InternalError() = %v, want %v", record.InternalError(), internal)
		}
		wantOutside := slices.Clone(outside)
		changes := record.UnexpectedOutsideChanges()
		if !reflect.DeepEqual(changes, wantOutside) {
			t.Errorf("UnexpectedOutsideChanges() = %v, want %v", changes, wantOutside)
		}
		changes[0] = UnexpectedOutsideChange{}
		if !reflect.DeepEqual(record.UnexpectedOutsideChanges(), wantOutside) {
			t.Error("UnexpectedOutsideChanges() reflects a change of the returned slice, want a copy")
		}
	})

	t.Run("operation record returns its precondition, update and update failure", func(t *testing.T) {
		if operation.Precondition() != HeldPrecondition() || !operation.Started() || operation.Update() != github.UpdateRejected {
			t.Errorf("Precondition(), Started(), Update() = %v, %t, %v, want held, true, rejected", operation.Precondition(), operation.Started(), operation.Update())
		}
		if got := operation.updateFailure; !errors.Is(got.Err(), failure.err) || !got.Interrupted() {
			t.Errorf("update failure = %v, %t, want %v, true", got.Err(), got.Interrupted(), failure.err)
		}
	})
}

// TestNewOperationRecord_RejectionStatus は、拒否の記録が更新要求の失敗から応答のステータスを持ち、拒否でない記録は持たないことを確かめる。
func TestNewOperationRecord_RejectionStatus(t *testing.T) {
	cases := []struct {
		name    string
		update  github.UpdateOutcome
		failure OperationFailure
		want    int
	}{
		{
			name:    "rejected update keeps the status of the wrapped rejection",
			update:  github.UpdateRejected,
			failure: OperationFailure{err: fmt.Errorf("update owner/repo: %w", &github.UpdateRejection{Status: http.StatusConflict, Err: observation.ErrConflict})},
			want:    http.StatusConflict,
		},
		{name: "unknown outcome has no rejection status", update: github.UpdateUnknown, failure: OperationFailure{err: observation.ErrUnexpectedResponse}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NewOperationRecord(HeldPrecondition(), tc.update, tc.failure).rejectionStatus; got != tc.want {
				t.Errorf("rejectionStatus = %d, want %d", got, tc.want)
			}
		})
	}

	t.Run("rejected update without the response status panics", func(t *testing.T) {
		defer func() {
			if r := recover(); r == nil || !strings.Contains(fmt.Sprint(r), "no response status") {
				t.Errorf("NewOperationRecord() recovered %v, want a violation of the response status", r)
			}
		}()
		NewOperationRecord(HeldPrecondition(), github.UpdateRejected, OperationFailure{err: observation.ErrUnprocessable})
	})
}
