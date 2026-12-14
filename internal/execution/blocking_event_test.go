package execution

import (
	"errors"
	"fmt"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestChangeRecord_FirstBlockingEvent は、完了しなかった記録について、変更結果を導く事実を実行の順に見て、最初に完了を妨げた出来事を決める規則を確かめる。
// 中断は、どの時点で受けても中断とし、応答を受け取った拒否だけは拒否とする。更新後の観測で同時に分かる二つは期待状態の確認結果を先にする。
//
//trace:checks FR-013
func TestChangeRecord_FirstBlockingEvent(t *testing.T) {
	errRead := fmt.Errorf("read owner/repo: %w", observation.ErrUnexpectedResponse)
	errForbidden := fmt.Errorf("update owner/repo: %w", observation.ErrForbidden)
	errRedirect := fmt.Errorf("update owner/repo: %w", observation.ErrRedirect)
	errReadForbidden := fmt.Errorf("read owner/repo: %w", observation.ErrForbidden)
	internal := errors.New("internal error: broken")
	single, two := allowAutoMergeChange(), toSelectedChange()
	singleMismatched := ConfirmationMismatched([]MismatchedSetting{{Unit: single.ManagedSettings[0].Unit, Observed: setting.BoolValue(false)}})
	twoMismatched := ConfirmationMismatched([]MismatchedSetting{{Unit: two.ManagedSettings[0].Unit, Observed: setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)}})
	succeeded := []OperationRecord{started(github.UpdateSucceeded), started(github.UpdateSucceeded)}
	outside := []UnexpectedOutsideChange{boolOutsideChange(setting.DeleteBranchOnMerge, false, true)}
	actionsDisabled := ConfirmationUnavailable(setting.RepositorySettingUnit(setting.AllowedActions), observation.UpperSettingState(setting.ActionsEnabled), allowedActionsChange().ManagedSettings[0].Desired)
	unknownValue := ConfirmationUnavailable(setting.RepositorySettingUnit(setting.AllowedActions), observation.UnverifiableUnknownValue, allowedActionsChange().ManagedSettings[0].Desired)

	cases := []struct {
		name   string
		record ChangeRecord
		want   BlockingEventKind
		// wantFailure は requestFailure がたどれるべき error。nil なら requestFailure は nil。
		wantFailure error
		// wantNotFailure は requestFailure がたどってはならない error。
		wantNotFailure error
	}{
		{name: "change stopped by a preceding anomaly is blocked by the preceding change", record: ChangeRecord{change: single}, want: BlockingPrecedingChangeNotCompleted},
		{
			name:   "identity mismatch of the first precondition is an identity mismatch",
			record: ChangeRecord{change: single, operations: []OperationRecord{{precondition: IdentityMismatchedPrecondition()}}},
			want:   BlockingIdentityMismatch,
		},
		{
			name:   "changed current value is a current value change",
			record: ChangeRecord{change: single, operations: []OperationRecord{{precondition: ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowAutoMerge))}}},
			want:   BlockingCurrentValueChanged,
		},
		{
			name:   "absent declared branch is a current value change",
			record: ChangeRecord{change: single, operations: []OperationRecord{{precondition: DeclaredBranchAbsentPrecondition("release")}}},
			want:   BlockingCurrentValueChanged,
		},
		{
			name:   "unconfirmed precondition not interrupted is an observation failure with the read error",
			record: ChangeRecord{change: single, operations: []OperationRecord{unconfirmed(OperationFailure{err: errRead})}},
			want:   BlockingObservationFailed, wantFailure: errRead,
		},
		{
			name:   "unconfirmed precondition interrupted is an interruption",
			record: ChangeRecord{change: single, operations: []OperationRecord{unconfirmed(OperationFailure{err: errRead, interrupted: true})}},
			want:   BlockingInterrupted,
		},
		{
			name:   "rejected update is a rejection with the update error",
			record: ChangeRecord{change: single, operations: []OperationRecord{startedFailing(github.UpdateRejected, OperationFailure{err: errForbidden})}},
			want:   BlockingUpdateRejected, wantFailure: errForbidden,
		},
		{
			// 拒否は応答を受け取っているため、同時に中断を受けても拒否とする
			name:   "rejected update while interrupted is still a rejection",
			record: ChangeRecord{change: single, operations: []OperationRecord{startedFailing(github.UpdateRejected, OperationFailure{err: errForbidden, interrupted: true})}},
			want:   BlockingUpdateRejected, wantFailure: errForbidden,
		},
		{
			name:   "unknown update not interrupted is an unknown outcome with the update error",
			record: ChangeRecord{change: single, operations: []OperationRecord{startedFailing(github.UpdateUnknown, OperationFailure{err: errRedirect})}},
			want:   BlockingUpdateOutcomeUnknown, wantFailure: errRedirect,
		},
		{
			name: "unknown update interrupted is an interruption",
			record: ChangeRecord{
				change: single,
				operations: []OperationRecord{
					startedFailing(github.UpdateUnknown, OperationFailure{err: fmt.Errorf("%w: %w", observation.ErrCommunicationFailure, errors.New("context canceled")), interrupted: true}),
				},
			},
			want: BlockingInterrupted,
		},
		{
			name: "rejected second update before a mismatch is a rejection",
			record: ChangeRecord{
				change: two, operations: []OperationRecord{started(github.UpdateSucceeded), startedFailing(github.UpdateRejected, OperationFailure{err: errForbidden})},
				confirmation: twoMismatched,
			},
			want: BlockingUpdateRejected, wantFailure: errForbidden,
		},
		{
			name: "unknown update followed by a match is still an unknown outcome",
			record: ChangeRecord{
				change: single, operations: []OperationRecord{startedFailing(github.UpdateUnknown, OperationFailure{err: errRedirect})}, confirmation: ConfirmationMatched(),
			},
			want: BlockingUpdateOutcomeUnknown, wantFailure: errRedirect,
		},
		{
			name: "unknown update followed by a forbidden read keeps the redirect as the request failure",
			record: ChangeRecord{
				change: single, operations: []OperationRecord{startedFailing(github.UpdateUnknown, OperationFailure{err: errRedirect})},
				confirmation: ConfirmationObservationFailed(OperationFailure{err: errReadForbidden}),
			},
			want: BlockingUpdateOutcomeUnknown, wantFailure: observation.ErrRedirect, wantNotFailure: observation.ErrForbidden,
		},
		{
			name: "changed current value before the second update is a current value change even if the state matches",
			record: ChangeRecord{
				change: two, operations: []OperationRecord{started(github.UpdateSucceeded), {precondition: ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions))}},
				confirmation: ConfirmationMatched(),
			},
			want: BlockingCurrentValueChanged,
		},
		{
			name:   "mismatch after all updates succeeded is a mismatch",
			record: ChangeRecord{change: two, operations: succeeded, confirmation: twoMismatched},
			want:   BlockingDesiredStateMismatched,
		},
		{
			name:   "failed read after all updates succeeded is an observation failure with the read error",
			record: ChangeRecord{change: two, operations: succeeded, confirmation: ConfirmationObservationFailed(OperationFailure{err: errRead})},
			want:   BlockingObservationFailed, wantFailure: errRead,
		},
		{
			name:   "interruption while waiting after all updates succeeded is an interruption",
			record: ChangeRecord{change: two, operations: succeeded, confirmation: ConfirmationObservationFailed(OperationFailure{err: errRead, interrupted: true})},
			want:   BlockingInterrupted,
		},
		{
			// 更新後の観測の同一性の不一致は、変更前提の同一性の不一致ではなく、reco が確かめられなかったこと
			name:   "changed repository ID after the update is not confirmed",
			record: ChangeRecord{change: two, operations: succeeded, confirmation: ConfirmationIdentityMismatch()},
			want:   BlockingDesiredStateNotConfirmed,
		},
		{
			name:   "not-in-effect unavailable desired value is not in effect",
			record: ChangeRecord{change: allowedActionsChange(), operations: succeeded[:1], confirmation: actionsDisabled},
			want:   BlockingDesiredStateNotInEffect,
		},
		{
			name:   "not-confirmed unavailable desired value is not confirmed",
			record: ChangeRecord{change: allowedActionsChange(), operations: succeeded[:1], confirmation: unknownValue},
			want:   BlockingDesiredStateNotConfirmed,
		},
		{
			name:   "unexpected outside change with a match is an unexpected change",
			record: ChangeRecord{change: single, operations: succeeded[:1], confirmation: ConfirmationMatched(), unexpectedOutsideChanges: outside},
			want:   BlockingUnexpectedChange,
		},
		{
			name:   "unexpected outside change with a mismatch is a mismatch",
			record: ChangeRecord{change: single, operations: succeeded[:1], confirmation: singleMismatched, unexpectedOutsideChanges: outside},
			want:   BlockingDesiredStateMismatched,
		},
		{
			name:   "internal error without any record is an internal error",
			record: ChangeRecord{change: single, internalError: internal},
			want:   BlockingInternalError,
		},
		{
			// 送っている途中で止まった更新操作は、結果がゼロ値の成否不明で、更新要求の失敗を持たない
			name:   "internal error while sending is an internal error rather than an unknown outcome",
			record: ChangeRecord{change: single, operations: []OperationRecord{started(github.UpdateUnknown)}, internalError: internal},
			want:   BlockingInternalError,
		},
		{
			name:   "internal error after a rejection is a rejection",
			record: ChangeRecord{change: single, operations: []OperationRecord{startedFailing(github.UpdateRejected, OperationFailure{err: errForbidden})}, internalError: internal},
			want:   BlockingUpdateRejected, wantFailure: errForbidden,
		},
		{
			name:   "internal error after a mismatch is a mismatch",
			record: ChangeRecord{change: two, operations: succeeded, confirmation: twoMismatched, internalError: internal},
			want:   BlockingDesiredStateMismatched,
		},
		{
			name:   "internal error after an unexpected outside change is an unexpected change",
			record: ChangeRecord{change: single, operations: succeeded[:1], confirmation: ConfirmationMatched(), unexpectedOutsideChanges: outside, internalError: internal},
			want:   BlockingUnexpectedChange,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tc.record.FirstBlockingEvent()
			if !ok || got.Kind() != tc.want {
				t.Fatalf("FirstBlockingEvent() = %v, %t, want %v, true", got.Kind(), ok, tc.want)
			}
			if tc.wantFailure == nil && got.RequestFailure() != nil {
				t.Errorf("RequestFailure() = %v, want nil", got.RequestFailure())
			}
			if tc.wantFailure != nil && !errors.Is(got.RequestFailure(), tc.wantFailure) {
				t.Errorf("RequestFailure() = %v, want it to wrap %v", got.RequestFailure(), tc.wantFailure)
			}
			if tc.wantNotFailure != nil && errors.Is(got.RequestFailure(), tc.wantNotFailure) {
				t.Errorf("RequestFailure() = %v, want it not to wrap %v", got.RequestFailure(), tc.wantNotFailure)
			}
		})
	}

	t.Run("completed record has no blocking event", func(t *testing.T) {
		if got, ok := completedRecord(two).FirstBlockingEvent(); ok {
			t.Errorf("FirstBlockingEvent() = %+v, true, want false", got)
		}
	})

	// 完了でないのに妨げた事実のない記録を、既定の出来事で埋めない
	panicCases := []struct {
		name   string
		record ChangeRecord
	}{
		{name: "all updates succeeded without a confirmation panics", record: ChangeRecord{change: two, operations: succeeded}},
		{name: "unchecked precondition in the records panics", record: ChangeRecord{change: single, operations: []OperationRecord{{}}, internalError: internal}},
		{
			name:   "undefined precondition outcome panics",
			record: ChangeRecord{change: single, operations: []OperationRecord{{precondition: PreconditionCheck{outcome: PreconditionDeclaredBranchAbsent + 1}}}},
		},
		// 要求の失敗の種類を示せない出来事を作らない
		{name: "rejected update without the update error panics", record: ChangeRecord{change: single, operations: []OperationRecord{started(github.UpdateRejected)}}},
		{
			name:   "undefined update outcome panics",
			record: ChangeRecord{change: single, operations: []OperationRecord{started(github.UpdateRejected + 1)}, internalError: internal},
		},
		{
			name: "unavailable confirmation without a failure kind panics",
			record: ChangeRecord{
				change: single, operations: succeeded[:1],
				confirmation: DesiredStateConfirmation{outcome: DesiredStateUnavailable, unavailable: unavailableManagedSetting{unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), reason: observation.UnverifiableUnknownValue}},
			},
		},
		{
			name:   "undefined confirmation outcome panics",
			record: ChangeRecord{change: single, operations: succeeded[:1], confirmation: DesiredStateConfirmation{outcome: DesiredStateUnavailable + 1}},
		},
	}
	for _, tc := range panicCases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("FirstBlockingEvent() did not panic")
				}
			}()
			_, _ = tc.record.FirstBlockingEvent()
		})
	}
}

// TestRepositoryRecord_FirstBlockingEvent は、先行する対象リポジトリの異常で止めた対象リポジトリのどの記録も、先行する対象リポジトリによるものとすることを確かめる。
//
//trace:checks FR-013 INV-005
func TestRepositoryRecord_FirstBlockingEvent(t *testing.T) {
	target := mustReference(t, "owner/repo")
	stopped := []ChangeRecord{{change: allowAutoMergeChange()}, {change: deleteBranchOnMergeChange()}}
	rejected := ChangeRecord{change: allowAutoMergeChange(), operations: []OperationRecord{startedFailing(github.UpdateRejected, OperationFailure{err: observation.ErrForbidden})}}
	cases := []struct {
		name   string
		record RepositoryRecord
		index  int
		want   BlockingEventKind
	}{
		{name: "second record of a stopped repository is blocked by the preceding repository", record: RepositoryRecord{target: target, changes: stopped}, index: 1, want: BlockingPrecedingRepositoryNotCompleted},
		{name: "failed record of a not completed repository is its own event", record: RepositoryRecord{target: target, changes: []ChangeRecord{rejected, stopped[1]}}, index: 0, want: BlockingUpdateRejected},
		{name: "record after a failed one is blocked by the preceding change", record: RepositoryRecord{target: target, changes: []ChangeRecord{rejected, stopped[1]}}, index: 1, want: BlockingPrecedingChangeNotCompleted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := tc.record.FirstBlockingEvent(tc.index); !ok || got.kind != tc.want {
				t.Errorf("FirstBlockingEvent(%d) = %v, %t, want %v, true", tc.index, got.kind, ok, tc.want)
			}
		})
	}
}
