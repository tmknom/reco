package apply

import (
	"errors"
	"fmt"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/setting"
)

// TestChangeRecord_FirstBlockingEvent は、完了しなかった記録について、変更結果を導く事実を実行の順に見て、最初に完了を妨げた出来事を決める規則を確かめる。
// 中断は、どの時点で受けても中断とし、応答を受け取った拒否だけは拒否とする。更新後の観測で同時に分かる二つは期待状態の確認結果を先にする。
//
//trace:checks FR-013
func TestChangeRecord_FirstBlockingEvent(t *testing.T) {
	errRead := fmt.Errorf("read owner/repo: %w", github.ErrUnexpectedResponse)
	errForbidden := fmt.Errorf("update owner/repo: %w", github.ErrForbidden)
	errRedirect := fmt.Errorf("update owner/repo: %w", github.ErrRedirect)
	errReadForbidden := fmt.Errorf("read owner/repo: %w", github.ErrForbidden)
	internal := errors.New("internal error: broken")
	single, two := allowAutoMergeChange(), toSelectedChange()
	succeeded := []operationRecord{started(github.UpdateSucceeded), started(github.UpdateSucceeded)}
	outside := []unexpectedOutsideChange{boolOutsideChange(setting.DeleteBranchOnMerge, false, true)}
	actionsDisabled := confirmationUnavailable(setting.RepositorySettingUnit(setting.AllowedActions), github.UnavailableActionsDisabled, allowedActionsChange().DesiredState[0].Desired)
	unknownValue := confirmationUnavailable(setting.RepositorySettingUnit(setting.AllowedActions), github.UnavailableUnknownValue, allowedActionsChange().DesiredState[0].Desired)

	cases := []struct {
		name   string
		record changeRecord
		want   blockingEventKind
		// wantFailure は requestFailure がたどれるべき error。nil なら requestFailure は nil。
		wantFailure error
		// wantNotFailure は requestFailure がたどってはならない error。
		wantNotFailure error
	}{
		{name: "change stopped by a preceding anomaly is blocked by the preceding change", record: changeRecord{change: single}, want: blockingPrecedingChangeNotCompleted},
		{
			name:   "identity mismatch of the first precondition is an identity mismatch",
			record: changeRecord{change: single, operations: []operationRecord{{precondition: preconditionOf(preconditionIdentityMismatch)}}},
			want:   blockingIdentityMismatch,
		},
		{
			name:   "changed current value is a current value change",
			record: changeRecord{change: single, operations: []operationRecord{{precondition: preconditionChanged(setting.RepositorySettingUnit(setting.AllowAutoMerge))}}},
			want:   blockingCurrentValueChanged,
		},
		{
			name:   "absent declared branch is a current value change",
			record: changeRecord{change: single, operations: []operationRecord{{precondition: preconditionOf(preconditionDeclaredBranchAbsent)}}},
			want:   blockingCurrentValueChanged,
		},
		{
			name: "unconfirmed precondition not interrupted is an observation failure with the read error",
			record: changeRecord{
				change: single, operations: []operationRecord{{precondition: preconditionOf(preconditionUnconfirmed)}}, beforeUpdateFailure: executionFailure{err: errRead},
			},
			want: blockingObservationFailed, wantFailure: errRead,
		},
		{
			name: "unconfirmed precondition interrupted is an interruption",
			record: changeRecord{
				change: single, operations: []operationRecord{{precondition: preconditionOf(preconditionUnconfirmed)}}, beforeUpdateFailure: executionFailure{err: errRead, interrupted: true},
			},
			want: blockingInterrupted,
		},
		{
			name:   "rejected update is a rejection with the update error",
			record: changeRecord{change: single, operations: []operationRecord{started(github.UpdateRejected)}, updateFailure: executionFailure{err: errForbidden}},
			want:   blockingUpdateRejected, wantFailure: errForbidden,
		},
		{
			// 拒否は応答を受け取っているため、同時に中断を受けても拒否とする
			name:   "rejected update while interrupted is still a rejection",
			record: changeRecord{change: single, operations: []operationRecord{started(github.UpdateRejected)}, updateFailure: executionFailure{err: errForbidden, interrupted: true}},
			want:   blockingUpdateRejected, wantFailure: errForbidden,
		},
		{
			name:   "unknown update not interrupted is an unknown outcome with the update error",
			record: changeRecord{change: single, operations: []operationRecord{started(github.UpdateUnknown)}, updateFailure: executionFailure{err: errRedirect}},
			want:   blockingUpdateOutcomeUnknown, wantFailure: errRedirect,
		},
		{
			name: "unknown update interrupted is an interruption",
			record: changeRecord{
				change: single, operations: []operationRecord{started(github.UpdateUnknown)},
				updateFailure: executionFailure{err: fmt.Errorf("%w: %w", github.ErrCommunicationFailure, errors.New("context canceled")), interrupted: true},
			},
			want: blockingInterrupted,
		},
		{
			name: "rejected second update before a mismatch is a rejection",
			record: changeRecord{
				change: two, operations: []operationRecord{started(github.UpdateSucceeded), started(github.UpdateRejected)},
				updateFailure: executionFailure{err: errForbidden}, confirmation: confirmationMismatched(two.Units()),
			},
			want: blockingUpdateRejected, wantFailure: errForbidden,
		},
		{
			name: "unknown update followed by a match is still an unknown outcome",
			record: changeRecord{
				change: single, operations: []operationRecord{started(github.UpdateUnknown)}, updateFailure: executionFailure{err: errRedirect}, confirmation: confirmationMatched(),
			},
			want: blockingUpdateOutcomeUnknown, wantFailure: errRedirect,
		},
		{
			name: "unknown update followed by a forbidden read keeps the redirect as the request failure",
			record: changeRecord{
				change: single, operations: []operationRecord{started(github.UpdateUnknown)}, updateFailure: executionFailure{err: errRedirect},
				confirmation: confirmationObservationFailed(), afterUpdateFailure: executionFailure{err: errReadForbidden},
			},
			want: blockingUpdateOutcomeUnknown, wantFailure: github.ErrRedirect, wantNotFailure: github.ErrForbidden,
		},
		{
			name: "changed current value before the second update is a current value change even if the state matches",
			record: changeRecord{
				change: two, operations: []operationRecord{started(github.UpdateSucceeded), {precondition: preconditionChanged(setting.RepositorySettingUnit(setting.AllowedActions))}},
				confirmation: confirmationMatched(),
			},
			want: blockingCurrentValueChanged,
		},
		{
			name:   "mismatch after all updates succeeded is a mismatch",
			record: changeRecord{change: two, operations: succeeded, confirmation: confirmationMismatched(two.Units())},
			want:   blockingDesiredStateMismatched,
		},
		{
			name:   "failed read after all updates succeeded is an observation failure with the read error",
			record: changeRecord{change: two, operations: succeeded, confirmation: confirmationObservationFailed(), afterUpdateFailure: executionFailure{err: errRead}},
			want:   blockingObservationFailed, wantFailure: errRead,
		},
		{
			name:   "interruption while waiting after all updates succeeded is an interruption",
			record: changeRecord{change: two, operations: succeeded, confirmation: confirmationObservationFailed(), afterUpdateFailure: executionFailure{err: errRead, interrupted: true}},
			want:   blockingInterrupted,
		},
		{
			// 更新後の観測の同一性の不一致は、変更前提の同一性の不一致ではなく、reco が確かめられなかったこと
			name:   "changed repository ID after the update is not confirmed",
			record: changeRecord{change: two, operations: succeeded, confirmation: confirmationIdentityMismatch()},
			want:   blockingDesiredStateNotConfirmed,
		},
		{
			name:   "not-in-effect unavailable desired value is not in effect",
			record: changeRecord{change: allowedActionsChange(), operations: succeeded[:1], confirmation: actionsDisabled},
			want:   blockingDesiredStateNotInEffect,
		},
		{
			name:   "not-confirmed unavailable desired value is not confirmed",
			record: changeRecord{change: allowedActionsChange(), operations: succeeded[:1], confirmation: unknownValue},
			want:   blockingDesiredStateNotConfirmed,
		},
		{
			name:   "unexpected outside change with a match is an unexpected change",
			record: changeRecord{change: single, operations: succeeded[:1], confirmation: confirmationMatched(), unexpectedOutsideChanges: outside},
			want:   blockingUnexpectedChange,
		},
		{
			name:   "unexpected outside change with a mismatch is a mismatch",
			record: changeRecord{change: single, operations: succeeded[:1], confirmation: confirmationMismatched(single.Units()), unexpectedOutsideChanges: outside},
			want:   blockingDesiredStateMismatched,
		},
		{
			name:   "internal error without any record is an internal error",
			record: changeRecord{change: single, internalError: internal},
			want:   blockingInternalError,
		},
		{
			// 送っている途中で止まった更新操作は、結果がゼロ値の成否不明で、更新要求の失敗を持たない
			name:   "internal error while sending is an internal error rather than an unknown outcome",
			record: changeRecord{change: single, operations: []operationRecord{started(github.UpdateUnknown)}, internalError: internal},
			want:   blockingInternalError,
		},
		{
			name:   "internal error after a rejection is a rejection",
			record: changeRecord{change: single, operations: []operationRecord{started(github.UpdateRejected)}, updateFailure: executionFailure{err: errForbidden}, internalError: internal},
			want:   blockingUpdateRejected, wantFailure: errForbidden,
		},
		{
			name:   "internal error after a mismatch is a mismatch",
			record: changeRecord{change: two, operations: succeeded, confirmation: confirmationMismatched(two.Units()), internalError: internal},
			want:   blockingDesiredStateMismatched,
		},
		{
			name:   "internal error after an unexpected outside change is an unexpected change",
			record: changeRecord{change: single, operations: succeeded[:1], confirmation: confirmationMatched(), unexpectedOutsideChanges: outside, internalError: internal},
			want:   blockingUnexpectedChange,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tc.record.firstBlockingEvent()
			if !ok || got.kind != tc.want {
				t.Fatalf("firstBlockingEvent() = %v, %t, want %v, true", got.kind, ok, tc.want)
			}
			if tc.wantFailure == nil && got.requestFailure != nil {
				t.Errorf("requestFailure = %v, want nil", got.requestFailure)
			}
			if tc.wantFailure != nil && !errors.Is(got.requestFailure, tc.wantFailure) {
				t.Errorf("requestFailure = %v, want it to wrap %v", got.requestFailure, tc.wantFailure)
			}
			if tc.wantNotFailure != nil && errors.Is(got.requestFailure, tc.wantNotFailure) {
				t.Errorf("requestFailure = %v, want it not to wrap %v", got.requestFailure, tc.wantNotFailure)
			}
		})
	}

	t.Run("completed record has no blocking event", func(t *testing.T) {
		if got, ok := completedRecord(two).firstBlockingEvent(); ok {
			t.Errorf("firstBlockingEvent() = %+v, true, want false", got)
		}
	})

	// 完了でないのに妨げた事実のない記録を、既定の出来事で埋めない
	panicCases := []struct {
		name   string
		record changeRecord
	}{
		{name: "all updates succeeded without a confirmation panics", record: changeRecord{change: two, operations: succeeded}},
		{name: "unchecked precondition in the records panics", record: changeRecord{change: single, operations: []operationRecord{{}}, internalError: internal}},
		{
			name:   "undefined precondition outcome panics",
			record: changeRecord{change: single, operations: []operationRecord{{precondition: preconditionCheck{outcome: preconditionDeclaredBranchAbsent + 1}}}},
		},
		// 要求の失敗の種類を示せない出来事を作らない
		{name: "unconfirmed precondition without the read error panics", record: changeRecord{change: single, operations: []operationRecord{{precondition: preconditionOf(preconditionUnconfirmed)}}}},
		{name: "rejected update without the update error panics", record: changeRecord{change: single, operations: []operationRecord{started(github.UpdateRejected)}}},
		{name: "failed read after the update without the read error panics", record: changeRecord{change: two, operations: succeeded, confirmation: confirmationObservationFailed()}},
		{
			name:   "undefined update outcome panics",
			record: changeRecord{change: single, operations: []operationRecord{started(github.UpdateRejected + 1)}, internalError: internal},
		},
		{
			name: "unavailable confirmation without a failure kind panics",
			record: changeRecord{
				change: single, operations: succeeded[:1],
				confirmation: desiredStateConfirmation{outcome: desiredStateUnavailable, unavailable: unavailableManagedSetting{unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), reason: github.UnavailableUnknownValue}},
			},
		},
		{
			name:   "undefined confirmation outcome panics",
			record: changeRecord{change: single, operations: succeeded[:1], confirmation: desiredStateConfirmation{outcome: desiredStateUnavailable + 1}},
		},
	}
	for _, tc := range panicCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("firstBlockingEvent() did not panic")
				}
			}()
			_, _ = tc.record.firstBlockingEvent()
		})
	}
}

// TestRepositoryRecord_FirstBlockingEvent は、先行する対象リポジトリの異常で止めた対象リポジトリのどの記録も、先行する対象リポジトリによるものとすることを確かめる。
//
//trace:checks FR-013 INV-005
func TestRepositoryRecord_FirstBlockingEvent(t *testing.T) {
	target := mustReference(t, "owner/repo")
	stopped := []changeRecord{{change: allowAutoMergeChange()}, {change: deleteBranchOnMergeChange()}}
	rejected := changeRecord{change: allowAutoMergeChange(), operations: []operationRecord{started(github.UpdateRejected)}, updateFailure: executionFailure{err: github.ErrForbidden}}
	cases := []struct {
		name   string
		record repositoryRecord
		index  int
		want   blockingEventKind
	}{
		{name: "second record of a stopped repository is blocked by the preceding repository", record: repositoryRecord{target: target, changes: stopped}, index: 1, want: blockingPrecedingRepositoryNotCompleted},
		{name: "failed record of a not completed repository is its own event", record: repositoryRecord{target: target, changes: []changeRecord{rejected, stopped[1]}}, index: 0, want: blockingUpdateRejected},
		{name: "record after a failed one is blocked by the preceding change", record: repositoryRecord{target: target, changes: []changeRecord{rejected, stopped[1]}}, index: 1, want: blockingPrecedingChangeNotCompleted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := tc.record.firstBlockingEvent(tc.index); !ok || got.kind != tc.want {
				t.Errorf("firstBlockingEvent(%d) = %v, %t, want %v, true", tc.index, got.kind, ok, tc.want)
			}
		})
	}
}
