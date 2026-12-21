package execution

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/githubtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/observationtest"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// TestObserveBeforeUpdate は、2つ目の更新操作の直前の観測で、更新要求の間隔を観測より前に待つ規則と、
// 1つ目の反映の遅れを待って観測し直す規則を確かめる。
// 観測し直すのは読み取りだけで、開始してよいのは最後の観測で変更前提が成立したときだけである。
//
//trace:checks INV-004 INV-005 FR-010
func TestObserveBeforeUpdate(t *testing.T) {
	const (
		getRepository         = "GET /repos/owner/repo"
		getActionsPermissions = "GET /repos/owner/repo/actions/permissions"
		getSelectedActions    = "GET /repos/owner/repo/actions/permissions/selected-actions"
	)
	selected := []response{okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(true, false)}
	localOnly := []response{okRepository(1, false, false), okAllowedActions("local_only", false)}
	readSelected := []string{getRepository, getActionsPermissions, getSelectedActions}
	readNotInUse := []string{getRepository, getActionsPermissions}
	repeat := func(n int, rs []response) []response {
		var out []response
		for range n {
			out = append(out, rs...)
		}
		return out
	}
	repeatRequests := func(n int, rs []string) []string {
		var out []string
		for range n {
			out = append(out, rs...)
		}
		return out
	}
	allDelays := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
	cases := []struct {
		name                    string
		change                  changeplan.LogicalChange
		responses               []response
		wantRequests            []string
		wantReobservationDelays []time.Duration
		// want の失敗は、error が包まれて同一性で比べられないため、errors.Is でたどれるかで比べる。
		want PreconditionCheck
		// wantLogged は、試みごとの変更前提の確認の行が示す、観測し直すか打ち切った理由の並び。
		wantLogged []reobservation
	}{
		{
			name:         "policy already selected holds without reading again",
			change:       toSelectedChange(),
			responses:    selected,
			wantRequests: readSelected,
			want:         HeldPrecondition(),
			wantLogged:   []reobservation{stopConfirmed},
		},
		{
			name:                    "policy still before the first update and then selected holds after reading again once",
			change:                  toSelectedChange(),
			responses:               append(slices.Clone(localOnly), selected...),
			wantRequests:            append(slices.Clone(readNotInUse), readSelected...),
			wantReobservationDelays: allDelays[:1],
			want:                    HeldPrecondition(),
			wantLogged:              []reobservation{reobserveAfterDelay, stopConfirmed},
		},
		{
			name:                    "policy still before the first update on all six reads is a current value change of allowed_actions",
			change:                  toSelectedChange(),
			responses:               repeat(6, localOnly),
			wantRequests:            repeatRequests(6, readNotInUse),
			wantReobservationDelays: allDelays,
			want:                    ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions)),
			wantLogged:              []reobservation{reobserveAfterDelay, reobserveAfterDelay, reobserveAfterDelay, reobserveAfterDelay, reobserveAfterDelay, stopLimitReached},
		},
		{
			name:         "policy neither before the first update nor selected is a current value change without reading again",
			change:       toSelectedChange(),
			responses:    []response{okRepository(1, false, false), okAllowedActions("all", false)},
			wantRequests: readNotInUse,
			want:         ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions)),
			wantLogged:   []reobservation{stopNotExplainedByDelay},
		},
		{
			name:         "failed read is unconfirmed without reading again",
			change:       toSelectedChange(),
			responses:    []response{okRepository(1, false, false), {status: http.StatusInternalServerError}},
			wantRequests: readNotInUse,
			want:         UnconfirmedPrecondition(OperationFailure{err: observation.ErrUnexpectedResponse}),
			wantLogged:   []reobservation{stopNotObserved},
		},
		{
			name:         "different ID is an identity mismatch without reading again even if the policy is before the first update",
			change:       toSelectedChange(),
			responses:    []response{okRepository(2, false, false), okAllowedActions("local_only", false)},
			wantRequests: readNotInUse,
			want:         IdentityMismatchedPrecondition(),
			wantLogged:   []reobservation{stopNotExplainedByDelay},
		},
		{
			name:                    "actions still disabled as before the first update and then selected holds after reading again once",
			change:                  enableSelectedChange(),
			responses:               append([]response{okRepository(1, false, false), okActionsDisabled()}, selected...),
			wantRequests:            append(slices.Clone(readNotInUse), readSelected...),
			wantReobservationDelays: allDelays[:1],
			want:                    HeldPrecondition(),
			wantLogged:              []reobservation{reobserveAfterDelay, stopConfirmed},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			delays := &delayRecorder{}
			var out bytes.Buffer
			progress := &progressRecorder{}
			run := &executionRun{
				client: newClient(baseURL), after: delays.after, interval: updateInterval{updateStarted: true},
				log: executionLog{logger: newDebugLogger(&out)}, progress: executionProgress{receiver: progress},
			}

			_, got := run.observeBeforeUpdate(context.Background(), newRepositoryPlan(t), tc.change, 1, scopeBeforeUpdate(tc.change), nil, createdEnvironments{})

			// 観測し直す前の待機ごとに、待つ時間と、次の観測が上限の6回のうち何回目かを、進行の知らせとして渡す。更新要求の間隔は渡さない
			var wantNotices []progressNotice
			for i, delay := range tc.wantReobservationDelays {
				wantNotices = append(wantNotices, progressNotice{
					kind: waitingForPrecedingUpdateNotice, target: newRepositoryPlan(t).Target, units: tc.change.Units(), delay: delay, nextAttempt: i + 2, limit: 6,
				})
			}
			if !reflect.DeepEqual(progress.notices, wantNotices) {
				t.Errorf("progress notices = %+v, want %+v", progress.notices, wantNotices)
			}

			// 試みごとに1行を出し、最後の行が返した確認結果を示す
			records := decodeLogLines(t, &out)
			if len(records) != len(tc.wantLogged) {
				t.Fatalf("got %d log lines, want %d: %s", len(records), len(tc.wantLogged), out.String())
			}
			for i, record := range records {
				if record["operation"] != float64(2) || record["attempt"] != float64(i+1) || record["reobservation"] != reobservationWord(tc.wantLogged[i]) {
					t.Errorf("log line %d = %v, want operation 2, attempt %d, reobservation %s", i, record, i+1, reobservationWord(tc.wantLogged[i]))
				}
			}
			if last := records[len(records)-1]; last["outcome"] != preconditionOutcomeWord(got.outcome) {
				t.Errorf("last log line outcome = %v, want %s", last["outcome"], preconditionOutcomeWord(got.outcome))
			}

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			// 2つ目の更新操作は、1つ目の更新要求のあとのため、観測し直しの待ち時間の前に更新要求の間隔の1秒を待つ。
			// 間隔の1秒は観測し直しの回数と上限に数えない。
			wantDelays := append([]time.Duration{time.Second}, tc.wantReobservationDelays...)
			if !slices.Equal(delays.delays, wantDelays) {
				t.Errorf("delays = %v, want %v", delays.delays, wantDelays)
			}
			if got.outcome != tc.want.outcome || got.changedSetting != tc.want.changedSetting {
				t.Errorf("observeBeforeUpdate() = %+v, want %+v", got, tc.want)
			}
			if !errors.Is(got.operationFailure.err, tc.want.operationFailure.err) {
				t.Errorf("observeBeforeUpdate() failure = %v, want it to wrap %v", got.operationFailure.err, tc.want.operationFailure.err)
			}
		})
	}

	t.Run("interruption while waiting to read again is unconfirmed without another read", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, append(slices.Clone(localOnly), selected...)...)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		// 1回目の待機は更新要求の間隔のため経過させ、2回目の観測し直す前の待機で中断する。
		waits := 0
		interrupted := func(d time.Duration) <-chan time.Time {
			waits++
			if waits == 1 {
				return elapsedAtOnce(d)
			}
			cancel()
			return make(chan time.Time)
		}
		change := toSelectedChange()
		var out bytes.Buffer
		progress := &progressRecorder{}
		run := &executionRun{
			client: newClient(baseURL), after: interrupted, interval: updateInterval{updateStarted: true},
			log: executionLog{logger: newDebugLogger(&out)}, progress: executionProgress{receiver: progress},
		}

		_, got := run.observeBeforeUpdate(ctx, newRepositoryPlan(t), change, 1, scopeBeforeUpdate(change), nil, createdEnvironments{})

		if !slices.Equal(server.RequestLines(), readNotInUse) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), readNotInUse)
		}
		// 待機の知らせは待つ前に渡すため、中断した待機の分も渡している
		if len(progress.notices) != 1 || progress.notices[0].kind != waitingForPrecedingUpdateNotice || progress.notices[0].delay != time.Second {
			t.Errorf("progress notices = %+v, want the wait of one second that was interrupted", progress.notices)
		}
		// 観測しなかった2回目の試みも、中断した確認不能の行を出す
		records := decodeLogLines(t, &out)
		if len(records) != 2 || records[1]["attempt"] != float64(2) || records[1]["outcome"] != "unconfirmed" || records[1]["interrupted"] != true || records[1]["reobservation"] != "not_observed" {
			t.Errorf("log lines = %v, want the second attempt unconfirmed by the interruption", records)
		}
		if got.outcome != PreconditionUnconfirmed {
			t.Errorf("observeBeforeUpdate() = %+v, want unconfirmed", got)
		}
		if !errors.Is(got.operationFailure.err, context.Canceled) {
			t.Errorf("observeBeforeUpdate() failure = %v, want it to wrap %v", got.operationFailure.err, context.Canceled)
		}
	})

	// 要求を一つも送らずに終わることが、間隔を最初の読み取りより前に待つことも示す
	t.Run("interruption while waiting for the interval between update requests is unconfirmed without a read", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, selected...)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		interrupted := func(time.Duration) <-chan time.Time {
			cancel()
			return make(chan time.Time)
		}
		change := toSelectedChange()
		var out bytes.Buffer

		_, got := (&executionRun{client: newClient(baseURL), after: interrupted, interval: updateInterval{updateStarted: true}, log: executionLog{logger: newDebugLogger(&out)}}).observeBeforeUpdate(ctx, newRepositoryPlan(t), change, 1, scopeBeforeUpdate(change), nil, createdEnvironments{})

		if len(server.RequestLines()) != 0 {
			t.Errorf("requests = %v, want none", server.RequestLines())
		}
		records := decodeLogLines(t, &out)
		if len(records) != 1 || records[0]["attempt"] != float64(1) || records[0]["outcome"] != "unconfirmed" || records[0]["interrupted"] != true || records[0]["reobservation"] != "not_observed" {
			t.Errorf("log lines = %v, want one line of the first attempt unconfirmed by the interruption", records)
		}
		if got.outcome != PreconditionUnconfirmed {
			t.Errorf("observeBeforeUpdate() = %+v, want unconfirmed", got)
		}
		if !errors.Is(got.operationFailure.err, context.Canceled) {
			t.Errorf("observeBeforeUpdate() failure = %v, want it to wrap %v", got.operationFailure.err, context.Canceled)
		}
	})
}

// TestUpdateIntervalWait は、この実行で更新操作を開始したあとだけ更新要求の間隔を待つ規則を確かめる。
func TestUpdateIntervalWait(t *testing.T) {
	t.Run("no update started does not wait", func(t *testing.T) {
		delays := &delayRecorder{}

		err := (&updateInterval{}).wait(context.Background(), delays.after)

		if len(delays.delays) != 0 || err != nil {
			t.Errorf("wait() delays = %v, error = %v, want no wait and no error", delays.delays, err)
		}
	})

	t.Run("update started waits one second once", func(t *testing.T) {
		delays := &delayRecorder{}

		err := (&updateInterval{updateStarted: true}).wait(context.Background(), delays.after)

		if !slices.Equal(delays.delays, []time.Duration{time.Second}) || err != nil {
			t.Errorf("wait() delays = %v, error = %v, want [1s] and no error", delays.delays, err)
		}
	})
}

//trace:checks INV-001 INV-004 INV-005 FR-010 FR-012 FR-013
func TestExecuteChange(t *testing.T) {
	disconnect := response{disconnect: true}
	serverError := response{status: http.StatusInternalServerError}
	redirect := response{status: http.StatusTemporaryRedirect, location: "https://example.com/"}

	noContent := response{status: http.StatusNoContent}
	// allDelays は、変更の実行の設計が定める、期待状態と一致しないときに観測し直す前に待つ時間。
	allDelays := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
	cases := []struct {
		name        string
		change      changeplan.LogicalChange
		responses   []response
		wantMethods []string
		// wantDelays は、観測し直す前に待つよう求めた時間の並び。待たなければ nil。
		wantDelays  []time.Duration
		wantPrecond PreconditionOutcome
		wantUpdate  github.UpdateOutcome
		wantDesired ConfirmationOutcome
		wantOutside []UnexpectedOutsideChange
		wantResult  ChangeResult
		// wantCauses は、cause が errors.Is でたどれるべき error。空なら cause は nil。
		wantCauses []error
	}{
		{
			name:        "unreadable repository before the update is unconfirmed",
			change:      allowAutoMergeChange(),
			responses:   []response{{status: http.StatusNotFound}},
			wantMethods: []string{"GET"},
			wantPrecond: PreconditionUnconfirmed,
			wantResult:  ChangeNotAttempted,
			wantCauses:  []error{observation.ErrNotFound},
		},
		{
			name:        "different repository ID sends no update request",
			change:      allowAutoMergeChange(),
			responses:   []response{okRepository(2, false, false)},
			wantMethods: []string{"GET"},
			wantPrecond: PreconditionIdentityMismatch,
			wantResult:  ChangeNotAttempted,
		},
		{
			name:        "different current value sends no update request",
			change:      allowAutoMergeChange(),
			responses:   []response{okRepository(1, true, false)},
			wantMethods: []string{"GET"},
			wantPrecond: PreconditionCurrentValueChanged,
			wantResult:  ChangeNotAttempted,
		},
		{
			name:        "update confirmed by the second read is complete",
			change:      allowAutoMergeChange(),
			responses:   []response{okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, false)},
			wantMethods: []string{"GET", "PATCH", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateMatched,
			wantResult:  ChangeCompleted,
		},
		{
			name:        "rejected update is not followed by a read",
			change:      allowAutoMergeChange(),
			responses:   []response{okRepository(1, false, false), {status: http.StatusForbidden}},
			wantMethods: []string{"GET", "PATCH"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateRejected,
			wantDesired: DesiredStateNotChecked,
			wantResult:  ChangeFailed,
			wantCauses:  []error{observation.ErrForbidden},
		},
		{
			name:        "redirected update is unknown and stays failed even if the state matches",
			change:      allowAutoMergeChange(),
			responses:   []response{okRepository(1, false, false), redirect, okRepository(1, true, false)},
			wantMethods: []string{"GET", "PATCH", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateUnknown,
			wantDesired: DesiredStateMatched,
			wantResult:  ChangeFailed,
			wantCauses:  []error{observation.ErrRedirect},
		},
		{
			name:        "disconnected update with an unreadable diagnosis keeps both the update and the read errors",
			change:      allowAutoMergeChange(),
			responses:   []response{okRepository(1, false, false), disconnect, serverError},
			wantMethods: []string{"GET", "PATCH", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateUnknown,
			wantDesired: DesiredStateObservationFailed,
			wantResult:  ChangeFailed,
			wantCauses:  []error{observation.ErrCommunicationFailure, observation.ErrUnexpectedResponse},
		},
		{
			name:        "unknown update shows a changed other setting observed by the diagnosis",
			change:      allowAutoMergeChange(),
			responses:   []response{okRepository(1, false, false), redirect, okRepository(1, true, true)},
			wantMethods: []string{"GET", "PATCH", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateUnknown,
			wantDesired: DesiredStateMatched,
			wantOutside: []UnexpectedOutsideChange{boolOutsideChange(setting.DeleteBranchOnMerge, false, true)},
			wantResult:  ChangeFailed,
			wantCauses:  []error{observation.ErrRedirect},
		},
		{
			name:        "successful update with an unreadable confirmation is unconfirmed with the read error as the cause",
			change:      allowAutoMergeChange(),
			responses:   []response{okRepository(1, false, false), okRepository(1, true, false), serverError},
			wantMethods: []string{"GET", "PATCH", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateObservationFailed,
			wantResult:  ChangeFailed,
			wantCauses:  []error{observation.ErrUnexpectedResponse},
		},
		{
			name:   "successful update with another value on all six reads is a mismatch",
			change: allowAutoMergeChange(),
			responses: []response{
				okRepository(1, false, false), okRepository(1, true, false),
				okRepository(1, false, false), okRepository(1, false, false), okRepository(1, false, false),
				okRepository(1, false, false), okRepository(1, false, false), okRepository(1, false, false),
			},
			wantMethods: []string{"GET", "PATCH", "GET", "GET", "GET", "GET", "GET", "GET"},
			wantDelays:  allDelays,
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateMismatched,
			wantResult:  ChangeFailed,
		},
		{
			name:   "successful update with the desired value on the third read is complete",
			change: allowAutoMergeChange(),
			responses: []response{
				okRepository(1, false, false), okRepository(1, true, false),
				okRepository(1, false, false), okRepository(1, false, false), okRepository(1, true, false),
			},
			wantMethods: []string{"GET", "PATCH", "GET", "GET", "GET"},
			wantDelays:  allDelays[:2],
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateMatched,
			wantResult:  ChangeCompleted,
		},
		{
			name:   "other setting changed only on a mismatching read is not an unexpected outside change",
			change: allowAutoMergeChange(),
			responses: []response{
				okRepository(1, false, false), okRepository(1, true, false),
				okRepository(1, false, true), okRepository(1, true, false),
			},
			wantMethods: []string{"GET", "PATCH", "GET", "GET"},
			wantDelays:  allDelays[:1],
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateMatched,
			wantResult:  ChangeCompleted,
		},
		{
			name:   "unreadable read after a mismatching read is unconfirmed without further reads",
			change: allowAutoMergeChange(),
			responses: []response{
				okRepository(1, false, false), okRepository(1, true, false),
				okRepository(1, false, false), serverError,
			},
			wantMethods: []string{"GET", "PATCH", "GET", "GET"},
			wantDelays:  allDelays[:1],
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateObservationFailed,
			wantResult:  ChangeFailed,
			wantCauses:  []error{observation.ErrUnexpectedResponse},
		},
		{
			name:        "unknown update with another value is read only once",
			change:      allowAutoMergeChange(),
			responses:   []response{okRepository(1, false, false), redirect, okRepository(1, false, false)},
			wantMethods: []string{"GET", "PATCH", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateUnknown,
			wantDesired: DesiredStateMismatched,
			wantResult:  ChangeFailed,
			wantCauses:  []error{observation.ErrRedirect},
		},
		{
			name:        "successful update with a changed other setting fails",
			change:      allowAutoMergeChange(),
			responses:   []response{okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, true)},
			wantMethods: []string{"GET", "PATCH", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateMatched,
			wantOutside: []UnexpectedOutsideChange{boolOutsideChange(setting.DeleteBranchOnMerge, false, true)},
			wantResult:  ChangeFailed,
		},
		{
			name:        "workflow permissions update confirmed by two reads before and after is complete",
			change:      defaultWorkflowPermissionsChange(),
			responses:   []response{okRepository(1, false, false), okWorkflowPermissions("write", false), noContent, okRepository(1, false, false), okWorkflowPermissions("read", false)},
			wantMethods: []string{"GET", "GET", "PUT", "GET", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateMatched,
			wantResult:  ChangeCompleted,
		},
		{
			name:        "unreadable workflow permissions before the update is unconfirmed",
			change:      defaultWorkflowPermissionsChange(),
			responses:   []response{okRepository(1, false, false), serverError},
			wantMethods: []string{"GET", "GET"},
			wantPrecond: PreconditionUnconfirmed,
			wantResult:  ChangeNotAttempted,
			wantCauses:  []error{observation.ErrUnexpectedResponse},
		},
		{
			name:   "workflow permissions update answered with 200 is unknown and stays failed even if the state matches",
			change: defaultWorkflowPermissionsChange(),
			responses: []response{
				okRepository(1, false, false), okWorkflowPermissions("write", false), {status: http.StatusOK},
				okRepository(1, false, false), okWorkflowPermissions("read", false),
			},
			wantMethods: []string{"GET", "GET", "PUT", "GET", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateUnknown,
			wantDesired: DesiredStateMatched,
			wantResult:  ChangeFailed,
			wantCauses:  []error{observation.ErrUnexpectedResponse},
		},
		{
			name:   "successful workflow permissions update with unreadable workflow permissions after it is unconfirmed",
			change: defaultWorkflowPermissionsChange(),
			responses: []response{
				okRepository(1, false, false), okWorkflowPermissions("write", false), noContent,
				okRepository(1, false, false), serverError,
			},
			wantMethods: []string{"GET", "GET", "PUT", "GET", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateObservationFailed,
			wantResult:  ChangeFailed,
			wantCauses:  []error{observation.ErrUnexpectedResponse},
		},
		{
			name:   "successful workflow permissions update with a changed unsent workflow permission fails",
			change: defaultWorkflowPermissionsChange(),
			responses: []response{
				okRepository(1, false, false), okWorkflowPermissions("write", false), noContent,
				okRepository(1, false, false), okWorkflowPermissions("read", true),
			},
			wantMethods: []string{"GET", "GET", "PUT", "GET", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateMatched,
			wantOutside: []UnexpectedOutsideChange{boolOutsideChange(setting.CanApprovePullRequestReviews, false, true)},
			wantResult:  ChangeFailed,
		},
		{
			name:        "successful update with a changed repository ID does not compare other settings",
			change:      allowAutoMergeChange(),
			responses:   []response{okRepository(1, false, false), okRepository(1, true, false), okRepository(2, true, true)},
			wantMethods: []string{"GET", "PATCH", "GET"},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateIdentityMismatch,
			wantResult:  ChangeFailed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			p := newRepositoryPlan(t)
			delays := &delayRecorder{}

			got := (&executionRun{client: newClient(baseURL), after: delays.after}).executeChange(context.Background(), p, tc.change, &createdEnvironments{})

			if !reflect.DeepEqual(got.change, tc.change) {
				t.Errorf("change = %+v, want %+v", got.change, tc.change)
			}
			if !slices.Equal(server.Methods(), tc.wantMethods) {
				t.Errorf("requests = %v, want %v", server.Methods(), tc.wantMethods)
			}
			if !slices.Equal(delays.delays, tc.wantDelays) {
				t.Errorf("delays = %v, want %v", delays.delays, tc.wantDelays)
			}
			if got.Operation(0).precondition.outcome != tc.wantPrecond {
				t.Errorf("precondition = %v, want %v", got.Operation(0).precondition.outcome, tc.wantPrecond)
			}
			if got.Operation(0).update != tc.wantUpdate {
				t.Errorf("update = %v, want %v", got.Operation(0).update, tc.wantUpdate)
			}
			if got.confirmation.outcome != tc.wantDesired {
				t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, tc.wantDesired)
			}
			if !reflect.DeepEqual(got.unexpectedOutsideChanges, tc.wantOutside) {
				t.Errorf("unexpectedOutsideChanges = %v, want %v", got.unexpectedOutsideChanges, tc.wantOutside)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
			for _, want := range tc.wantCauses {
				if !errors.Is(got.Cause(), want) {
					t.Errorf("cause = %v, want it to wrap %v", got.Cause(), want)
				}
			}
			if len(tc.wantCauses) == 0 && got.Cause() != nil {
				t.Errorf("cause = %v, want nil", got.Cause())
			}
		})
	}

	t.Run("interruption while waiting to read again after a mismatch is unconfirmed without another read", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, okRepository(1, false, false), okRepository(1, true, false), okRepository(1, false, false), okRepository(1, true, false))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		interrupted := func(time.Duration) <-chan time.Time {
			cancel()
			return make(chan time.Time)
		}

		got := (&executionRun{client: newClient(baseURL), after: interrupted}).executeChange(ctx, newRepositoryPlan(t), allowAutoMergeChange(), &createdEnvironments{})

		if want := []string{"GET", "PATCH", "GET"}; !slices.Equal(server.Methods(), want) {
			t.Errorf("requests = %v, want %v", server.Methods(), want)
		}
		if got.Operation(0).update != github.UpdateSucceeded {
			t.Errorf("update = %v, want %v", got.Operation(0).update, github.UpdateSucceeded)
		}
		if got.confirmation.outcome != DesiredStateObservationFailed {
			t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, DesiredStateObservationFailed)
		}
		if !errors.Is(got.Cause(), context.Canceled) {
			t.Errorf("cause = %v, want it to wrap %v", got.Cause(), context.Canceled)
		}
		if update := got.Operation(0).updateFailure; !got.confirmation.operationFailure.interrupted || update != (OperationFailure{}) {
			t.Errorf("failures = %+v, %+v, want only an interrupted confirmation failure", update, got.confirmation.operationFailure)
		}
	})

	t.Run("redirected update records the redirect as the update failure not interrupted", func(t *testing.T) {
		baseURL, _ := newSequenceServer(t, okRepository(1, false, false), redirect, okRepository(1, true, false))

		got := (&executionRun{client: newClient(baseURL), after: elapsedAtOnce}).executeChange(context.Background(), newRepositoryPlan(t), allowAutoMergeChange(), &createdEnvironments{})

		update := got.Operation(0).updateFailure
		if !errors.Is(update.err, observation.ErrRedirect) || update.interrupted {
			t.Errorf("updateFailure = %+v, want a failure wrapping %v not interrupted", update, observation.ErrRedirect)
		}
		if after := got.confirmation.operationFailure; after != (OperationFailure{}) {
			t.Errorf("confirmation failure = %+v, want none", after)
		}
	})
}

// TestExecuteChange_ActionsPermissions は、Actions の実行許可の領域の設定を一つの更新操作で変える論理的な設定変更について、
// 観測と更新の要求の送り先と、観測不能を伴う変更結果を確かめる。
//
//trace:checks INV-001 INV-004 INV-005 FR-010 FR-012 FR-013
func TestExecuteChange_ActionsPermissions(t *testing.T) {
	const (
		getRepository         = "GET /repos/owner/repo"
		getActionsPermissions = "GET /repos/owner/repo/actions/permissions"
		getSelectedActions    = "GET /repos/owner/repo/actions/permissions/selected-actions"
		putActionsPermissions = "PUT /repos/owner/repo/actions/permissions"
		putSelectedActions    = "PUT /repos/owner/repo/actions/permissions/selected-actions"
	)
	noContent := response{status: http.StatusNoContent}
	allDelays := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
	cases := []struct {
		name         string
		change       changeplan.LogicalChange
		responses    []response
		wantRequests []string
		// wantBodies は要求ごとの本文。nil なら本文を確かめない。
		wantBodies  []map[string]any
		wantDelays  []time.Duration
		wantPrecond PreconditionOutcome
		wantChanged setting.Key
		wantUpdate  github.UpdateOutcome
		wantDesired ConfirmationOutcome
		wantReason  observation.UnavailableReason
		wantOutside []UnexpectedOutsideChange
		wantResult  ChangeResult
		wantCauses  []error
	}{
		{
			// 更新後は Actions 許可ポリシーが selected でないため選択方式の Actions 許可条件を読まず、その消失は承認した副作用として比べない
			name:   "selected to all reads the lost criteria only before the update and completes without an unexpected outside change",
			change: selectedToAllChange(),
			responses: []response{
				okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(true, false, "a/*", "b/*"), noContent,
				okRepository(1, false, false), okAllowedActions("all", false),
			},
			wantRequests: []string{getRepository, getActionsPermissions, getSelectedActions, putActionsPermissions, getRepository, getActionsPermissions},
			wantBodies:   []map[string]any{nil, nil, nil, {"enabled": true, "allowed_actions": "all"}, nil, nil},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			name:         "selected to all with criteria other than shown before approval sends no update request",
			change:       selectedToAllChange(),
			responses:    []response{okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(false, false, "a/*", "b/*")},
			wantRequests: []string{getRepository, getActionsPermissions, getSelectedActions},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantChanged:  setting.SelectedActions,
			wantResult:   ChangeNotAttempted,
		},
		{
			// 更新直前は sha_pinning_required が観測不能で比べる観測値がなく、保持の確認結果を根拠に保全されるとみなす
			name:   "enabling actions with local_only completes even if sha_pinning_required is read as true after the update",
			change: enableActionsChange(),
			responses: []response{
				okRepository(1, false, false), okActionsDisabled(), noContent,
				okRepository(1, false, false), okAllowedActions("local_only", true),
			},
			wantRequests: []string{getRepository, getActionsPermissions, putActionsPermissions, getRepository, getActionsPermissions},
			wantBodies:   []map[string]any{nil, nil, {"enabled": true, "allowed_actions": "local_only"}, nil, nil},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			name:   "all to local_only reads and updates only actions permissions and completes",
			change: allowedActionsChange(),
			responses: []response{
				okRepository(1, false, false), okAllowedActions("all", false), noContent,
				okRepository(1, false, false), okAllowedActions("local_only", false),
			},
			wantRequests: []string{getRepository, getActionsPermissions, putActionsPermissions, getRepository, getActionsPermissions},
			wantBodies:   []map[string]any{nil, nil, {"enabled": true, "allowed_actions": "local_only"}, nil, nil},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			name:   "changed sha_pinning_required fails even if the policy matches",
			change: allowedActionsChange(),
			responses: []response{
				okRepository(1, false, false), okAllowedActions("all", false), noContent,
				okRepository(1, false, false), okAllowedActions("local_only", true),
			},
			wantRequests: []string{getRepository, getActionsPermissions, putActionsPermissions, getRepository, getActionsPermissions},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantOutside:  []UnexpectedOutsideChange{boolOutsideChange(setting.SHAPinningRequired, false, true)},
			wantResult:   ChangeFailed,
		},
		{
			name:   "actions disabled on all six reads after the update is unavailable rather than a mismatch",
			change: allowedActionsChange(),
			responses: []response{
				okRepository(1, false, false), okAllowedActions("all", false), noContent,
				okRepository(1, false, false), okActionsDisabled(), okRepository(1, false, false), okActionsDisabled(),
				okRepository(1, false, false), okActionsDisabled(), okRepository(1, false, false), okActionsDisabled(),
				okRepository(1, false, false), okActionsDisabled(), okRepository(1, false, false), okActionsDisabled(),
			},
			wantRequests: []string{
				getRepository, getActionsPermissions, putActionsPermissions,
				getRepository, getActionsPermissions, getRepository, getActionsPermissions, getRepository, getActionsPermissions,
				getRepository, getActionsPermissions, getRepository, getActionsPermissions, getRepository, getActionsPermissions,
			},
			wantDelays:  allDelays,
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateUnavailable,
			wantReason:  observation.UpperSettingState(setting.ActionsEnabled),
			wantResult:  ChangeFailed,
		},
		{
			name:   "actions disabled only on the first read after the update is complete once the desired value is read",
			change: allowedActionsChange(),
			responses: []response{
				okRepository(1, false, false), okAllowedActions("all", false), noContent,
				okRepository(1, false, false), okActionsDisabled(), okRepository(1, false, false), okAllowedActions("local_only", false),
			},
			wantRequests: []string{
				getRepository, getActionsPermissions, putActionsPermissions,
				getRepository, getActionsPermissions, getRepository, getActionsPermissions,
			},
			wantDelays:  allDelays[:1],
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateMatched,
			wantResult:  ChangeCompleted,
		},
		{
			name:   "selected criteria change sends only the selected actions update and completes",
			change: selectedActionsChange(),
			responses: []response{
				okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(false, false, "a/*", "b/*"), noContent,
				okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(false, true, "a/*", "b/*"),
			},
			wantRequests: []string{
				getRepository, getActionsPermissions, getSelectedActions, putSelectedActions,
				getRepository, getActionsPermissions, getSelectedActions,
			},
			wantBodies: []map[string]any{
				nil, nil, nil, {"github_owned_allowed": false, "verified_allowed": true, "patterns_allowed": []any{"a/*", "b/*"}},
				nil, nil, nil,
			},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateMatched,
			wantResult:  ChangeCompleted,
		},
		{
			// 更新後は Actions 許可ポリシーと sha_pinning_required が観測不能で、保持の確認結果を根拠に保全されるとみなす
			name:   "disabling actions sends only enabled and completes with the policy unavailable after the update",
			change: enabledStateChange(false),
			responses: []response{
				okRepository(1, false, false), okAllowedActions("all", true), noContent,
				okRepository(1, false, false), okActionsDisabled(),
			},
			wantRequests: []string{getRepository, getActionsPermissions, putActionsPermissions, getRepository, getActionsPermissions},
			wantBodies:   []map[string]any{nil, nil, {"enabled": false}, nil, nil},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			// 更新直前は sha_pinning_required が観測不能で、更新後の true と比べない
			name:   "enabling actions sends only enabled and completes with the policy restored as selected",
			change: enabledStateChange(true),
			responses: []response{
				okRepository(1, false, false), okActionsDisabled(), noContent,
				okRepository(1, false, false), okAllowedActions("selected", true), okSelectedActions(false, true, "a/*"),
			},
			wantRequests: []string{getRepository, getActionsPermissions, putActionsPermissions, getRepository, getActionsPermissions, getSelectedActions},
			wantBodies:   []map[string]any{nil, nil, {"enabled": true}, nil, nil, nil},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			name:         "selected criteria change with the policy no longer selected sends no update request",
			change:       selectedActionsChange(),
			responses:    []response{okRepository(1, false, false), okAllowedActions("all", false)},
			wantRequests: []string{getRepository, getActionsPermissions},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantChanged:  setting.SelectedActions,
			wantResult:   ChangeNotAttempted,
		},
		{
			name:   "sha_pinning_required change sends enabled true and sha_pinning_required only and completes",
			change: shaPinningRequiredChange(),
			responses: []response{
				okRepository(1, false, false), okAllowedActions("all", false), noContent,
				okRepository(1, false, false), okAllowedActions("all", true),
			},
			wantRequests: []string{getRepository, getActionsPermissions, putActionsPermissions, getRepository, getActionsPermissions},
			wantBodies:   []map[string]any{nil, nil, {"enabled": true, "sha_pinning_required": true}, nil, nil},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			name:   "changed allowed_actions after the sha_pinning_required update fails even if the value matches",
			change: shaPinningRequiredChange(),
			responses: []response{
				okRepository(1, false, false), okAllowedActions("all", false), noContent,
				okRepository(1, false, false), okAllowedActions("local_only", true),
			},
			wantRequests: []string{getRepository, getActionsPermissions, putActionsPermissions, getRepository, getActionsPermissions},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantOutside: []UnexpectedOutsideChange{outsideChange(
				setting.RepositorySettingUnit(setting.AllowedActions),
				ObservedOutsideValue(setting.AllowedActionsPolicyValue(setting.AllowedActionsAll)),
				ObservedOutsideValue(setting.AllowedActionsPolicyValue(setting.AllowedActionsLocalOnly)),
			)},
			wantResult: ChangeFailed,
		},
		{
			// 計画時に観測した sha_pinning_required が観測不能になったことを、Actions の有効状態より優先して示す
			name:         "sha_pinning_required change with actions disabled since approval reports sha_pinning_required changed",
			change:       shaPinningRequiredChange(),
			responses:    []response{okRepository(1, false, false), okActionsDisabled()},
			wantRequests: []string{getRepository, getActionsPermissions},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantChanged:  setting.SHAPinningRequired,
			wantResult:   ChangeNotAttempted,
		},
		{
			// 更新要求が enabled: true を送るため、無効のまま送ると利用者が宣言していない有効化を行う
			name:         "sha_pinning_required update after enabling with actions still disabled sends no update request",
			change:       shaPinningRequiredAfterEnablingChange(),
			responses:    []response{okRepository(1, false, false), okActionsDisabled()},
			wantRequests: []string{getRepository, getActionsPermissions},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantChanged:  setting.ActionsEnabled,
			wantResult:   ChangeNotAttempted,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			delays := &delayRecorder{}

			got := (&executionRun{client: newClient(baseURL), after: delays.after}).executeChange(context.Background(), newRepositoryPlan(t), tc.change, &createdEnvironments{})

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			if tc.wantBodies != nil && !reflect.DeepEqual(server.Bodies(), tc.wantBodies) {
				t.Errorf("request bodies = %v, want %v", server.Bodies(), tc.wantBodies)
			}
			if !slices.Equal(delays.delays, tc.wantDelays) {
				t.Errorf("delays = %v, want %v", delays.delays, tc.wantDelays)
			}
			if got.Operation(0).precondition.outcome != tc.wantPrecond {
				t.Errorf("precondition = %v, want %v", got.Operation(0).precondition.outcome, tc.wantPrecond)
			}
			if got.Operation(0).precondition.changedSetting != (setting.RepositorySettingUnit(tc.wantChanged)) {
				t.Errorf("changedSetting = %q, want %q", got.Operation(0).precondition.changedSetting.Key(), tc.wantChanged)
			}
			if got.Operation(0).update != tc.wantUpdate {
				t.Errorf("update = %v, want %v", got.Operation(0).update, tc.wantUpdate)
			}
			if got.confirmation.outcome != tc.wantDesired {
				t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, tc.wantDesired)
			}
			if got.confirmation.unavailable.reason != tc.wantReason {
				t.Errorf("confirmation.unavailable.reason = %v, want %v", got.confirmation.unavailable.reason, tc.wantReason)
			}
			if !reflect.DeepEqual(got.unexpectedOutsideChanges, tc.wantOutside) {
				t.Errorf("unexpectedOutsideChanges = %v, want %v", got.unexpectedOutsideChanges, tc.wantOutside)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
			for _, want := range tc.wantCauses {
				if !errors.Is(got.Cause(), want) {
					t.Errorf("cause = %v, want it to wrap %v", got.Cause(), want)
				}
			}
			if len(tc.wantCauses) == 0 && got.Cause() != nil {
				t.Errorf("cause = %v, want nil", got.Cause())
			}
		})
	}
}

// TestExecuteChange_ActionsAccess は、access_level の論理的な設定変更について、観測と更新の要求の送り先と、
// リポジトリが公開に変わって access_level が観測不能になったときの変更結果を確かめる。
//
//trace:checks INV-001 INV-004 FR-010 FR-011 FR-012 FR-013
func TestExecuteChange_ActionsAccess(t *testing.T) {
	const (
		getRepository    = "GET /repos/owner/repo"
		getActionsAccess = "GET /repos/owner/repo/actions/permissions/access"
		putActionsAccess = "PUT /repos/owner/repo/actions/permissions/access"
	)
	noContent := response{status: http.StatusNoContent}
	cases := []struct {
		name         string
		responses    []response
		wantRequests []string
		wantBodies   []map[string]any
		wantPrecond  PreconditionOutcome
		wantChanged  setting.Key
		wantDesired  ConfirmationOutcome
		wantReason   observation.UnavailableReason
		wantResult   ChangeResult
	}{
		{
			name:         "private repository sends only access_level and completes",
			responses:    []response{okPrivateRepository(1), okActionsAccess("none"), noContent, okPrivateRepository(1), okActionsAccess("user")},
			wantRequests: []string{getRepository, getActionsAccess, putActionsAccess, getRepository, getActionsAccess},
			wantBodies:   []map[string]any{nil, nil, {"access_level": "user"}, nil, nil},
			wantPrecond:  PreconditionHeld,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			// 観測値だった access_level が観測不能になったことは、関係する現在値の変化に当たる
			name:         "repository made public since approval sends no update request",
			responses:    []response{okRepository(1, false, false)},
			wantRequests: []string{getRepository},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantChanged:  setting.ActionsAccessLevel,
			wantResult:   ChangeNotAttempted,
		},
		{
			name:         "repository made public after the update is a failed confirmation with the public reason without reading again",
			responses:    []response{okPrivateRepository(1), okActionsAccess("none"), noContent, okRepository(1, false, false)},
			wantRequests: []string{getRepository, getActionsAccess, putActionsAccess, getRepository},
			wantPrecond:  PreconditionHeld,
			wantDesired:  DesiredStateUnavailable,
			wantReason:   observation.RepositoryVisibility(repository.VisibilityPublic),
			wantResult:   ChangeFailed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			delays := &delayRecorder{}

			got := (&executionRun{client: newClient(baseURL), after: delays.after}).executeChange(context.Background(), newRepositoryPlan(t), accessLevelChange(), &createdEnvironments{})

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			if tc.wantBodies != nil && !reflect.DeepEqual(server.Bodies(), tc.wantBodies) {
				t.Errorf("request bodies = %v, want %v", server.Bodies(), tc.wantBodies)
			}
			if len(delays.delays) != 0 {
				t.Errorf("delays = %v, want none", delays.delays)
			}
			if got.Operation(0).precondition.outcome != tc.wantPrecond {
				t.Errorf("precondition = %v, want %v", got.Operation(0).precondition.outcome, tc.wantPrecond)
			}
			if got.Operation(0).precondition.changedSetting != (setting.RepositorySettingUnit(tc.wantChanged)) {
				t.Errorf("changedSetting = %q, want %q", got.Operation(0).precondition.changedSetting.Key(), tc.wantChanged)
			}
			if got.confirmation.outcome != tc.wantDesired {
				t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, tc.wantDesired)
			}
			if got.confirmation.unavailable.reason != tc.wantReason {
				t.Errorf("confirmation.unavailable.reason = %v, want %v", got.confirmation.unavailable.reason, tc.wantReason)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
		})
	}
}

// TestExecuteChange_ForkPullRequestApproval は、承認ポリシーの論理的な設定変更について、観測と更新の要求の送り先と本文、
// 更新の直後の観測が更新前の値を返したときの観測し直し、リポジトリが非公開に変わったときの変更結果を確かめる。
//
//trace:checks INV-001 INV-004 FR-010 FR-011 FR-012
func TestExecuteChange_ForkPullRequestApproval(t *testing.T) {
	const (
		getRepository              = "GET /repos/owner/repo"
		getForkPullRequestApproval = "GET /repos/owner/repo/actions/permissions/fork-pr-contributor-approval"
		putForkPullRequestApproval = "PUT /repos/owner/repo/actions/permissions/fork-pr-contributor-approval"
	)
	public := okRepository(1, false, false)
	cases := []struct {
		name         string
		responses    []response
		wantRequests []string
		wantBodies   []map[string]any
		wantDelays   []time.Duration
		wantPrecond  PreconditionOutcome
		wantChanged  setting.Key
		wantResult   ChangeResult
	}{
		{
			// GitHub は更新の直後の取得で更新前の値を返すことがある (GitHub Actions 権限 API 仕様の承認ポリシーの更新)
			name: "first read after the update still returns the previous policy and the next read completes",
			responses: []response{
				public, okForkPullRequestApproval("first_time_contributors"), {status: http.StatusNoContent},
				public, okForkPullRequestApproval("first_time_contributors"), public, okForkPullRequestApproval("all_external_contributors"),
			},
			wantRequests: []string{
				getRepository, getForkPullRequestApproval, putForkPullRequestApproval,
				getRepository, getForkPullRequestApproval, getRepository, getForkPullRequestApproval,
			},
			wantBodies:  []map[string]any{nil, nil, {"approval_policy": "all_external_contributors"}, nil, nil, nil, nil},
			wantDelays:  []time.Duration{time.Second},
			wantPrecond: PreconditionHeld,
			wantResult:  ChangeCompleted,
		},
		{
			// 観測値だった承認ポリシーが観測不能になったことは、関係する現在値の変化に当たる
			name:         "repository made private since approval sends no update request",
			responses:    []response{okPrivateRepository(1)},
			wantRequests: []string{getRepository},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantChanged:  setting.ForkPullRequestApproval,
			wantResult:   ChangeNotAttempted,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			delays := &delayRecorder{}

			got := (&executionRun{client: newClient(baseURL), after: delays.after}).executeChange(context.Background(), newRepositoryPlan(t), forkPullRequestApprovalChange(), &createdEnvironments{})

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			if tc.wantBodies != nil && !reflect.DeepEqual(server.Bodies(), tc.wantBodies) {
				t.Errorf("request bodies = %v, want %v", server.Bodies(), tc.wantBodies)
			}
			if !slices.Equal(delays.delays, tc.wantDelays) {
				t.Errorf("delays = %v, want %v", delays.delays, tc.wantDelays)
			}
			if got.Operation(0).precondition.outcome != tc.wantPrecond {
				t.Errorf("precondition = %v, want %v", got.Operation(0).precondition.outcome, tc.wantPrecond)
			}
			if got.Operation(0).precondition.changedSetting != (setting.RepositorySettingUnit(tc.wantChanged)) {
				t.Errorf("changedSetting = %q, want %q", got.Operation(0).precondition.changedSetting.Key(), tc.wantChanged)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
		})
	}
}

// TestExecuteChange_RetentionDays は、保持日数の論理的な設定変更の完了と、
// 承認のあとに上限が下がって GitHub が拒否したときに、再送せず失敗とすることを確かめる。
//
//trace:checks INV-004 INV-005 FR-010 FR-011 FR-013
func TestExecuteChange_RetentionDays(t *testing.T) {
	const (
		getRepository = "GET /repos/owner/repo"
		getRetention  = "GET /repos/owner/repo/actions/permissions/artifact-and-log-retention"
		putRetention  = "PUT /repos/owner/repo/actions/permissions/artifact-and-log-retention"
	)
	private := okPrivateRepository(1)
	cases := []struct {
		name         string
		responses    []response
		wantRequests []string
		wantUpdate   github.UpdateOutcome
		wantResult   ChangeResult
	}{
		{
			name:         "days within the maximum is updated and completes",
			responses:    []response{private, okRetention(90, 400), {status: http.StatusNoContent}, private, okRetention(120, 400)},
			wantRequests: []string{getRepository, getRetention, putRetention, getRepository, getRetention},
			wantUpdate:   github.UpdateSucceeded,
			wantResult:   ChangeCompleted,
		},
		{
			name:         "maximum lowered below the desired days since approval is rejected by GitHub and fails without resending",
			responses:    []response{private, okRetention(90, 90), {status: http.StatusUnprocessableEntity}},
			wantRequests: []string{getRepository, getRetention, putRetention},
			wantUpdate:   github.UpdateRejected,
			wantResult:   ChangeFailed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)

			got := (&executionRun{client: newClient(baseURL), after: (&delayRecorder{}).after}).executeChange(context.Background(), newRepositoryPlan(t), retentionDaysChange(), &createdEnvironments{})

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			if got.Operation(0).update != tc.wantUpdate {
				t.Errorf("update = %v, want %v", got.Operation(0).update, tc.wantUpdate)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
		})
	}
}

// TestExecuteChange_OIDCSubject は、subject のカスタマイズの論理的な設定変更について、
// 3項目のうち更新要求が送る項目と、省略した項目の承認時との違いを変更前提が見ないこと、key の並びの違いは見ることを確かめる。
//
//trace:checks INV-004 FR-010 FR-011 FR-012
func TestExecuteChange_OIDCSubject(t *testing.T) {
	const (
		getRepository = "GET /repos/owner/repo"
		getSubject    = "GET /repos/owner/repo/actions/oidc/customization/sub"
		putSubject    = "PUT /repos/owner/repo/actions/oidc/customization/sub"
	)
	private := okPrivateRepository(1)
	approved := okOIDCSubject(githubtest.OIDCSubjectBody{UseDefault: true})
	declared := okOIDCSubject(githubtest.OIDCSubjectBody{IncludeClaimKeys: []string{"repo", "context"}})
	created := response{status: http.StatusCreated, body: `{}`}
	cases := []struct {
		name         string
		change       changeplan.LogicalChange
		responses    []response
		wantRequests []string
		wantBodies   []map[string]any
		wantPrecond  PreconditionOutcome
		wantDesired  ConfirmationOutcome
		wantResult   ChangeResult
	}{
		{
			name:         "update sends use_default and the keys only and completes",
			change:       oidcSubjectChange(),
			responses:    []response{private, approved, created, private, declared},
			wantRequests: []string{getRepository, getSubject, putSubject, getRepository, getSubject},
			wantBodies:   []map[string]any{nil, nil, {"use_default": false, "include_claim_keys": []any{"repo", "context"}}, nil, nil},
			wantPrecond:  PreconditionHeld,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			name:   "omitted item differing from the approved read still updates and completes",
			change: oidcSubjectChange(),
			responses: []response{
				private, okOIDCSubject(githubtest.OIDCSubjectBody{UseDefault: true, UseImmutableSubject: true}), created,
				private, okOIDCSubject(githubtest.OIDCSubjectBody{IncludeClaimKeys: []string{"repo", "context"}, UseImmutableSubject: true}),
			},
			wantRequests: []string{getRepository, getSubject, putSubject, getRepository, getSubject},
			wantPrecond:  PreconditionHeld,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)

			got := (&executionRun{client: newClient(baseURL), after: (&delayRecorder{}).after}).executeChange(context.Background(), newRepositoryPlan(t), tc.change, &createdEnvironments{})

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			if tc.wantBodies != nil && !reflect.DeepEqual(server.Bodies(), tc.wantBodies) {
				t.Errorf("request bodies = %v, want %v", server.Bodies(), tc.wantBodies)
			}
			if got.Operation(0).precondition.outcome != tc.wantPrecond {
				t.Errorf("precondition = %v, want %v", got.Operation(0).precondition.outcome, tc.wantPrecond)
			}
			if got.confirmation.outcome != tc.wantDesired {
				t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, tc.wantDesired)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
		})
	}
}

// TestExecuteChange_PrivateForkPullRequestWorkflows は、実行条件の論理的な設定変更について、4項目を一つの更新要求で送ることと、
// 更新直前と更新後に4項目の組の全体を比べること、更新の直後の観測が更新前の値を返したときの観測し直し、
// リポジトリが公開に変わったときの変更結果を確かめる。
//
//trace:checks INV-001 INV-004 FR-010 FR-011 FR-012
func TestExecuteChange_PrivateForkPullRequestWorkflows(t *testing.T) {
	const (
		getRepository = "GET /repos/owner/repo"
		getConditions = "GET /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos"
		putConditions = "PUT /repos/owner/repo/actions/permissions/fork-pr-workflows-private-repos"
	)
	private := okPrivateRepository(1)
	approved := okPrivateForkPullRequestWorkflows(githubtest.PrivateForkPullRequestWorkflowsBody{})
	declared := okPrivateForkPullRequestWorkflows(githubtest.PrivateForkPullRequestWorkflowsBody{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true})
	// 宣言が変えない send_write_tokens_to_workflows だけが期待値と異なる
	writeTokensToo := okPrivateForkPullRequestWorkflows(githubtest.PrivateForkPullRequestWorkflowsBody{RunWorkflowsFromForkPullRequests: true, SendSecretsAndVariables: true, SendWriteTokensToWorkflows: true})
	allDelays := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
	cases := []struct {
		name         string
		responses    []response
		wantRequests []string
		wantBodies   []map[string]any
		wantDelays   []time.Duration
		wantPrecond  PreconditionOutcome
		wantChanged  setting.Key
		wantDesired  ConfirmationOutcome
		wantResult   ChangeResult
	}{
		{
			// GitHub は更新の直後の取得で更新前の値を返すことがある (GitHub Actions 権限 API 仕様の実行条件の更新)
			name: "first read after the update still returns the previous conditions and the next read completes",
			responses: []response{
				private, approved, noContent(),
				private, approved, private, declared,
			},
			wantRequests: []string{
				getRepository, getConditions, putConditions,
				getRepository, getConditions, getRepository, getConditions,
			},
			wantBodies: []map[string]any{nil, nil, {
				"run_workflows_from_fork_pull_requests": true, "send_write_tokens_to_workflows": false,
				"send_secrets_and_variables": true, "require_approval_for_fork_pr_workflows": false,
			}, nil, nil, nil, nil},
			wantDelays:  []time.Duration{time.Second},
			wantPrecond: PreconditionHeld,
			wantDesired: DesiredStateMatched,
			wantResult:  ChangeCompleted,
		},
		{
			// 4項目の組が一つの設定の値のため、宣言が変えない項目の変化も関係する現在値の変化に当たる
			name: "item outside the declared change changed since approval sends no update request",
			responses: []response{
				private, okPrivateForkPullRequestWorkflows(githubtest.PrivateForkPullRequestWorkflowsBody{RequireApprovalForForkPullRequestWorkflows: true}),
			},
			wantRequests: []string{getRepository, getConditions},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantChanged:  setting.PrivateForkPullRequestWorkflows,
			wantResult:   ChangeNotAttempted,
		},
		{
			// 観測値だった実行条件が観測不能になったことは、関係する現在値の変化に当たる。承認ポリシーの取得は送らない
			name:         "repository made public since approval sends no update request",
			responses:    []response{okRepository(1, false, false)},
			wantRequests: []string{getRepository},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantChanged:  setting.PrivateForkPullRequestWorkflows,
			wantResult:   ChangeNotAttempted,
		},
		{
			name: "item outside the declared change differing after the update is a failed confirmation",
			responses: []response{
				private, approved, noContent(),
				private, writeTokensToo, private, writeTokensToo, private, writeTokensToo,
				private, writeTokensToo, private, writeTokensToo, private, writeTokensToo,
			},
			wantRequests: []string{
				getRepository, getConditions, putConditions,
				getRepository, getConditions, getRepository, getConditions, getRepository, getConditions,
				getRepository, getConditions, getRepository, getConditions, getRepository, getConditions,
			},
			wantDelays:  allDelays,
			wantPrecond: PreconditionHeld,
			wantDesired: DesiredStateMismatched,
			wantResult:  ChangeFailed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			delays := &delayRecorder{}

			got := (&executionRun{client: newClient(baseURL), after: delays.after}).executeChange(context.Background(), newRepositoryPlan(t), privateForkPullRequestWorkflowsChange(), &createdEnvironments{})

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			if tc.wantBodies != nil && !reflect.DeepEqual(server.Bodies(), tc.wantBodies) {
				t.Errorf("request bodies = %v, want %v", server.Bodies(), tc.wantBodies)
			}
			if !slices.Equal(delays.delays, tc.wantDelays) {
				t.Errorf("delays = %v, want %v", delays.delays, tc.wantDelays)
			}
			if got.Operation(0).precondition.outcome != tc.wantPrecond {
				t.Errorf("precondition = %v, want %v", got.Operation(0).precondition.outcome, tc.wantPrecond)
			}
			if got.Operation(0).precondition.changedSetting != (setting.RepositorySettingUnit(tc.wantChanged)) {
				t.Errorf("changedSetting = %q, want %q", got.Operation(0).precondition.changedSetting.Key(), tc.wantChanged)
			}
			if got.confirmation.outcome != tc.wantDesired {
				t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, tc.wantDesired)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
		})
	}
}

// TestExecuteChange_TwoUpdates は、二つの更新操作からなる論理的な設定変更について、
// 更新操作ごとの直前の観測と変更前提、先行する更新操作が成功したときだけ後続へ進むこと、更新後の確認のつなぎ目を確かめる。
//
//trace:checks INV-001 INV-004 INV-005 FR-010 FR-012 FR-013
func TestExecuteChange_TwoUpdates(t *testing.T) {
	const (
		getRepository         = "GET /repos/owner/repo"
		getActionsPermissions = "GET /repos/owner/repo/actions/permissions"
		getSelectedActions    = "GET /repos/owner/repo/actions/permissions/selected-actions"
		putActionsPermissions = "PUT /repos/owner/repo/actions/permissions"
		putSelectedActions    = "PUT /repos/owner/repo/actions/permissions/selected-actions"
	)
	noContent := response{status: http.StatusNoContent}
	redirect := response{status: http.StatusTemporaryRedirect, location: "https://example.com/"}
	beforeFirst := []response{okRepository(1, false, false), okAllowedActions("local_only", false)}
	// GitHub がポリシーの更新で戻した3項目。宣言した declaredCriteria と3項目とも異なる
	setBack := okSelectedActions(true, false)
	beforeSecond := []response{okRepository(1, false, false), okAllowedActions("selected", false), setBack}
	// 宣言した値と許可パターンの順序だけが異なる
	afterBoth := []response{okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(false, true, "b/*", "a/*")}
	readNotInUse := []string{getRepository, getActionsPermissions}
	readSelected := []string{getRepository, getActionsPermissions, getSelectedActions}
	join := func(parts ...[]response) []response { return slices.Concat(parts...) }
	requests := func(parts ...[]string) []string { return slices.Concat(parts...) }
	firstBody := map[string]any{"enabled": true, "allowed_actions": "selected"}
	secondBody := map[string]any{"github_owned_allowed": false, "verified_allowed": true, "patterns_allowed": []any{"a/*", "b/*"}}
	holds := func(update github.UpdateOutcome) OperationRecord {
		return OperationRecord{precondition: HeldPrecondition(), update: update}
	}
	// 2つ目の更新直前の観測に進むときは、その前に更新要求の間隔の1秒を一度待つ。
	interval := []time.Duration{time.Second}
	cases := []struct {
		name         string
		change       changeplan.LogicalChange
		responses    []response
		wantRequests []string
		// wantBodies は要求ごとの本文。nil なら本文を確かめない。
		wantBodies     []map[string]any
		wantDelays     []time.Duration
		wantOperations []OperationRecord
		wantDesired    ConfirmationOutcome
		wantOutside    []UnexpectedOutsideChange
		wantResult     ChangeResult
		wantCause      error
	}{
		{
			// 遷移元が local_only で github_owned_allowed: false を宣言した遷移も、ほかの遷移と同じ扱いで実行する
			name:         "local_only to selected sends both updates in order and completes",
			wantDelays:   interval,
			change:       toSelectedChange(),
			responses:    join(beforeFirst, []response{noContent}, beforeSecond, []response{noContent}, afterBoth),
			wantRequests: requests(readNotInUse, []string{putActionsPermissions}, readSelected, []string{putSelectedActions}, readSelected),
			wantBodies: []map[string]any{
				nil, nil, firstBody,
				nil, nil, nil, secondBody,
				nil, nil, nil,
			},
			wantOperations: []OperationRecord{holds(github.UpdateSucceeded), holds(github.UpdateSucceeded)},
			wantDesired:    DesiredStateMatched,
			wantResult:     ChangeCompleted,
		},
		{
			// 1つ目が状態を変えているため、後続を開始しなくても一度だけ観測して確認結果と変更対象外の設定を与える
			name:       "policy other than selected before the second update fails without the second update and reads once after it",
			wantDelays: interval,
			change:     toSelectedChange(),
			responses: join(beforeFirst, []response{noContent, okRepository(1, false, false), okAllowedActions("all", false)},
				[]response{okRepository(1, false, false), okAllowedActions("all", false)}),
			wantRequests:   requests(readNotInUse, []string{putActionsPermissions}, readNotInUse, readNotInUse),
			wantOperations: []OperationRecord{holds(github.UpdateSucceeded), {precondition: ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions))}},
			wantDesired:    DesiredStateMismatched,
			wantResult:     ChangeFailed,
		},
		{
			name:       "failed read before the second update fails without the second update and reads once after it",
			wantDelays: interval,
			change:     toSelectedChange(),
			responses: join(beforeFirst, []response{noContent, okRepository(1, false, false), {status: http.StatusInternalServerError}},
				beforeSecond),
			wantRequests:   requests(readNotInUse, []string{putActionsPermissions}, readNotInUse, readSelected),
			wantOperations: []OperationRecord{holds(github.UpdateSucceeded), unconfirmed(OperationFailure{err: observation.ErrUnexpectedResponse})},
			wantDesired:    DesiredStateMismatched,
			wantResult:     ChangeFailed,
			wantCause:      observation.ErrUnexpectedResponse,
		},
		{
			name:           "rejected first update sends no read before the second",
			change:         toSelectedChange(),
			responses:      join(beforeFirst, []response{{status: http.StatusForbidden, body: `{"message": "Forbidden"}`}}),
			wantRequests:   requests(readNotInUse, []string{putActionsPermissions}),
			wantOperations: []OperationRecord{holds(github.UpdateRejected)},
			wantResult:     ChangeFailed,
			wantCause:      observation.ErrForbidden,
		},
		{
			// 診断の観測で selected が見えても、成否不明の更新の後続を開始しない
			name:           "unknown first update reads once for diagnosis and does not start the second even if selected is read",
			change:         toSelectedChange(),
			responses:      join(beforeFirst, []response{redirect}, beforeSecond),
			wantRequests:   requests(readNotInUse, []string{putActionsPermissions}, readSelected),
			wantOperations: []OperationRecord{holds(github.UpdateUnknown)},
			wantDesired:    DesiredStateMismatched,
			wantResult:     ChangeFailed,
			wantCause:      observation.ErrRedirect,
		},
		{
			// 1つ目の更新エンドポイントの sha_pinning_required を1つ目の直前と比べる機会を残す
			name:       "rejected second update reads once after it and reports sha_pinning_required changed from before the first",
			wantDelays: interval,
			change:     toSelectedChange(),
			responses: join(beforeFirst, []response{noContent}, beforeSecond, []response{{status: http.StatusConflict, body: `{"message": "Conflict"}`}},
				[]response{okRepository(1, false, false), okAllowedActions("selected", true), setBack}),
			wantRequests:   requests(readNotInUse, []string{putActionsPermissions}, readSelected, []string{putSelectedActions}, readSelected),
			wantOperations: []OperationRecord{holds(github.UpdateSucceeded), holds(github.UpdateRejected)},
			wantDesired:    DesiredStateMismatched,
			wantOutside:    []UnexpectedOutsideChange{boolOutsideChange(setting.SHAPinningRequired, false, true)},
			wantResult:     ChangeFailed,
			wantCause:      observation.ErrConflict,
		},
		{
			name:           "unknown second update reads once for diagnosis",
			wantDelays:     interval,
			change:         toSelectedChange(),
			responses:      join(beforeFirst, []response{noContent}, beforeSecond, []response{redirect}, afterBoth),
			wantRequests:   requests(readNotInUse, []string{putActionsPermissions}, readSelected, []string{putSelectedActions}, readSelected),
			wantOperations: []OperationRecord{holds(github.UpdateSucceeded), holds(github.UpdateUnknown)},
			wantDesired:    DesiredStateMatched,
			wantResult:     ChangeFailed,
			wantCause:      observation.ErrRedirect,
		},
		{
			name:       "sha_pinning_required changed from the read before the first update fails even if unchanged since the second",
			wantDelays: interval,
			change:     toSelectedChange(),
			responses: join(beforeFirst, []response{noContent},
				[]response{okRepository(1, false, false), okAllowedActions("selected", true), setBack}, []response{noContent},
				[]response{okRepository(1, false, false), okAllowedActions("selected", true), okSelectedActions(false, true, "a/*", "b/*")}),
			wantRequests:   requests(readNotInUse, []string{putActionsPermissions}, readSelected, []string{putSelectedActions}, readSelected),
			wantOperations: []OperationRecord{holds(github.UpdateSucceeded), holds(github.UpdateSucceeded)},
			wantDesired:    DesiredStateMatched,
			wantOutside:    []UnexpectedOutsideChange{boolOutsideChange(setting.SHAPinningRequired, false, true)},
			wantResult:     ChangeFailed,
		},
		{
			name:   "policy read as before the first update and then selected starts the second without sending the first again",
			change: toSelectedChange(),
			responses: join(beforeFirst, []response{noContent},
				[]response{okRepository(1, false, false), okAllowedActions("local_only", false)}, beforeSecond, []response{noContent}, afterBoth),
			wantRequests: requests(readNotInUse, []string{putActionsPermissions},
				readNotInUse, readSelected, []string{putSelectedActions}, readSelected),
			// 間隔の1秒のあとに、観測し直しの1秒が続く
			wantDelays:     []time.Duration{time.Second, time.Second},
			wantOperations: []OperationRecord{holds(github.UpdateSucceeded), holds(github.UpdateSucceeded)},
			wantDesired:    DesiredStateMatched,
			wantResult:     ChangeCompleted,
		},
		{
			// 1つ目の直前は sha_pinning_required が観測不能で比べる観測値がなく、更新後に true でも予期しない変化にしない
			name:       "disabled to selected enables actions with the policy in one update and completes",
			wantDelays: interval,
			change:     enableSelectedChange(),
			responses: join([]response{okRepository(1, false, false), okActionsDisabled(), noContent}, beforeSecond, []response{noContent},
				[]response{okRepository(1, false, false), okAllowedActions("selected", true), okSelectedActions(false, true, "a/*", "b/*")}),
			wantRequests: requests(readNotInUse, []string{putActionsPermissions}, readSelected, []string{putSelectedActions}, readSelected),
			wantBodies: []map[string]any{
				nil, nil, firstBody,
				nil, nil, nil, secondBody,
				nil, nil, nil,
			},
			wantOperations: []OperationRecord{holds(github.UpdateSucceeded), holds(github.UpdateSucceeded)},
			wantDesired:    DesiredStateMatched,
			wantResult:     ChangeCompleted,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			delays := &delayRecorder{}

			got := (&executionRun{client: newClient(baseURL), after: delays.after}).executeChange(context.Background(), newRepositoryPlan(t), tc.change, &createdEnvironments{})

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			if tc.wantBodies != nil && !reflect.DeepEqual(server.Bodies(), tc.wantBodies) {
				t.Errorf("request bodies = %v, want %v", server.Bodies(), tc.wantBodies)
			}
			if !slices.Equal(delays.delays, tc.wantDelays) {
				t.Errorf("delays = %v, want %v", delays.delays, tc.wantDelays)
			}
			if !slices.Equal(summarize(got.operations), summarize(tc.wantOperations)) {
				t.Errorf("operations = %+v, want %+v", got.operations, tc.wantOperations)
			}
			if got.confirmation.outcome != tc.wantDesired {
				t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, tc.wantDesired)
			}
			if !reflect.DeepEqual(got.unexpectedOutsideChanges, tc.wantOutside) {
				t.Errorf("unexpectedOutsideChanges = %v, want %v", got.unexpectedOutsideChanges, tc.wantOutside)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
			if tc.wantCause != nil && !errors.Is(got.Cause(), tc.wantCause) {
				t.Errorf("cause = %v, want it to wrap %v", got.Cause(), tc.wantCause)
			}
			if tc.wantCause == nil && got.Cause() != nil {
				t.Errorf("cause = %v, want nil", got.Cause())
			}
		})
	}

	// 1つ目は成功しているため変更結果は失敗。更新後の観測は一度だけ試みるが、中断を受けているため読み取りも失敗する。
	t.Run("interruption while waiting for the interval before the second update fails without the second update", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, join(beforeFirst, []response{noContent}, beforeSecond)...)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		interrupted := func(time.Duration) <-chan time.Time {
			cancel()
			return make(chan time.Time)
		}
		change := toSelectedChange()

		got := (&executionRun{client: newClient(baseURL), after: interrupted}).executeChange(ctx, newRepositoryPlan(t), change, &createdEnvironments{})

		if want := requests(readNotInUse, []string{putActionsPermissions}); !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		if want := []OperationRecord{holds(github.UpdateSucceeded), unconfirmed(OperationFailure{err: context.Canceled})}; !slices.Equal(summarize(got.operations), summarize(want)) {
			t.Errorf("operations = %+v, want %+v", got.operations, want)
		}
		if got.Result() != ChangeFailed {
			t.Errorf("Result() = %v, want %v", got.Result(), ChangeFailed)
		}
		if !errors.Is(got.Cause(), context.Canceled) {
			t.Errorf("cause = %v, want it to wrap %v", got.Cause(), context.Canceled)
		}
		// 待機の中断は変更前提の確認の失敗で、成功した更新要求の失敗ではない。更新後の観測も中断を受けて失敗する
		if before := got.Operation(1).precondition.operationFailure; !before.interrupted || !errors.Is(before.err, context.Canceled) {
			t.Errorf("precondition failure = %+v, want an interrupted failure wrapping %v", before, context.Canceled)
		}
		if update := got.Operation(0).updateFailure; update != (OperationFailure{}) {
			t.Errorf("updateFailure = %+v, want none", update)
		}
		if after := got.confirmation.operationFailure; !after.interrupted {
			t.Errorf("confirmation failure = %+v, want an interrupted failure", after)
		}
	})
}

// TestExecuteChange_Log は、一つの論理的な設定変更の実行の過程のログが、変更前提の確認、更新操作の結果、期待状態の確認の順に、
// 試みごとと更新要求ごとに1行ずつ出て、最後の期待状態の確認の行が実行の記録の確認結果と合うことを確かめる。
// 行の形と語は TestExecutionLog_* が、観測し直しの判断は TestDecideReobservation が確かめる。
//
//trace:checks FR-010 FR-012
func TestExecuteChange_Log(t *testing.T) {
	redirect := response{status: http.StatusTemporaryRedirect, location: "https://example.com/"}
	noContent := response{status: http.StatusNoContent}
	before, after := okRepository(1, false, false), okRepository(1, true, false)
	precondition := func(operation, attempt int, outcome string, next reobservation) string {
		return fmt.Sprintf("precondition check operation=%d attempt=%d %s %s", operation, attempt, outcome, reobservationWord(next))
	}
	update := func(operation int, outcome string) string {
		return fmt.Sprintf("update result operation=%d %s", operation, outcome)
	}
	confirmation := func(attempt int, outcome string, next reobservation) string {
		return fmt.Sprintf("desired state confirmation attempt=%d %s %s", attempt, outcome, reobservationWord(next))
	}
	mismatchedSix := []string{precondition(1, 1, "held", stopConfirmed), update(1, "succeeded")}
	for attempt := 1; attempt <= 5; attempt++ {
		mismatchedSix = append(mismatchedSix, confirmation(attempt, "mismatched", reobserveAfterDelay))
	}
	mismatchedSix = append(mismatchedSix, confirmation(6, "mismatched", stopLimitReached))
	cases := []struct {
		name      string
		change    changeplan.LogicalChange
		responses []response
		want      []string
	}{
		{
			name:      "completed change logs each step once",
			change:    allowAutoMergeChange(),
			responses: []response{before, after, after},
			want:      []string{precondition(1, 1, "held", stopConfirmed), update(1, "succeeded"), confirmation(1, "matched", stopConfirmed)},
		},
		{
			name:      "mismatch on all six reads logs every attempt and stops at the limit",
			change:    allowAutoMergeChange(),
			responses: []response{before, after, before, before, before, before, before, before},
			want:      mismatchedSix,
		},
		{
			name:      "precondition not holding logs no update result",
			change:    allowAutoMergeChange(),
			responses: []response{after},
			want:      []string{precondition(1, 1, "current_value_changed", stopNotExplainedByDelay)},
		},
		{
			name:      "unknown update logs the diagnosis as a single observation",
			change:    allowAutoMergeChange(),
			responses: []response{before, redirect, before},
			want:      []string{precondition(1, 1, "held", stopConfirmed), update(1, "unknown"), confirmation(1, "mismatched", stopSingleObservation)},
		},
		{
			name:   "two updates log each operation by its number",
			change: toSelectedChange(),
			responses: slices.Concat(
				[]response{okRepository(1, false, false), okAllowedActions("local_only", false), noContent},
				[]response{okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(true, false), noContent},
				[]response{okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(false, true, "b/*", "a/*")},
			),
			want: []string{
				precondition(1, 1, "held", stopConfirmed), update(1, "succeeded"),
				precondition(2, 1, "held", stopConfirmed), update(2, "succeeded"),
				confirmation(1, "matched", stopConfirmed),
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, _ := newSequenceServer(t, tc.responses...)
			var out bytes.Buffer
			run := &executionRun{client: newClient(baseURL), after: elapsedAtOnce, log: executionLog{logger: newDebugLogger(&out)}}

			got := run.executeChange(context.Background(), newRepositoryPlan(t), tc.change, &createdEnvironments{})

			records := decodeLogLines(t, &out)
			if len(records) == 0 {
				t.Fatalf("got no log lines, want %v", tc.want)
			}
			// 期待状態を確かめたなら、最後の行は記録した確認結果を示す
			if got.confirmation.outcome != DesiredStateNotChecked && records[len(records)-1]["outcome"] != confirmationOutcomeWord(got.confirmation.outcome) {
				t.Errorf("last log line = %v, want the recorded confirmation %s", records[len(records)-1], confirmationOutcomeWord(got.confirmation.outcome))
			}
			var lines []string
			for _, record := range records {
				switch record["msg"] {
				case "precondition check":
					lines = append(lines, fmt.Sprintf("%v operation=%v attempt=%v %v %v", record["msg"], record["operation"], record["attempt"], record["outcome"], record["reobservation"]))
				case "update result":
					lines = append(lines, fmt.Sprintf("%v operation=%v %v", record["msg"], record["operation"], record["outcome"]))
				default:
					lines = append(lines, fmt.Sprintf("%v attempt=%v %v %v", record["msg"], record["attempt"], record["outcome"], record["reobservation"]))
				}
			}
			if !slices.Equal(lines, tc.want) {
				t.Errorf("log lines =\n%v\nwant\n%v", strings.Join(lines, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}

	t.Run("interruption while waiting to read again after the update logs the attempt that was not observed", func(t *testing.T) {
		baseURL, _ := newSequenceServer(t, before, after, before)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		interrupted := func(time.Duration) <-chan time.Time {
			cancel()
			return make(chan time.Time)
		}
		var out bytes.Buffer
		run := &executionRun{client: newClient(baseURL), after: interrupted, log: executionLog{logger: newDebugLogger(&out)}}

		run.executeChange(ctx, newRepositoryPlan(t), allowAutoMergeChange(), &createdEnvironments{})

		records := decodeLogLines(t, &out)
		if len(records) != 4 {
			t.Fatalf("got %d log lines, want 4: %s", len(records), out.String())
		}
		last := records[3]
		if last["msg"] != "desired state confirmation" || last["attempt"] != float64(2) || last["outcome"] != "observation_failed" || last["interrupted"] != true || last["reobservation"] != "not_observed" {
			t.Errorf("last log line = %v, want the second attempt failed by the interruption", last)
		}
	})
}

// TestExecuteChange_Progress は、論理的な設定変更の実行が、開始の知らせを一度渡し、観測し直す前の待機ごとに、
// 待機に使う時間と、次の観測が上限のうち何回目かを渡すことを確かめる (変更の実行の設計の進行の知らせ)。
// 開始は変更前提が成立しない論理的な設定変更にも渡し、待機は観測し直さない観測では渡さない。
func TestExecuteChange_Progress(t *testing.T) {
	redirect := response{status: http.StatusTemporaryRedirect, location: "https://example.com/"}
	noContent := response{status: http.StatusNoContent}
	before, after := okRepository(1, false, false), okRepository(1, true, false)
	target := newRepositoryPlan(t).Target
	starting := func(change changeplan.LogicalChange) progressNotice {
		return progressNotice{kind: changeStartingNotice, target: target, units: change.Units()}
	}
	waiting := func(kind string, change changeplan.LogicalChange, delay time.Duration, nextAttempt, limit int) progressNotice {
		return progressNotice{kind: kind, target: target, units: change.Units(), delay: delay, nextAttempt: nextAttempt, limit: limit}
	}
	aam := allowAutoMergeChange()
	// 上限まで観測し直した実行は、最後の待機が示す次の観測が、上限の6回目になる
	mismatchedSix := []progressNotice{starting(aam)}
	for i, delay := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second} {
		mismatchedSix = append(mismatchedSix, waiting(waitingToConfirmDesiredStateNotice, aam, delay, i+2, 6))
	}
	cases := []struct {
		name       string
		change     changeplan.LogicalChange
		responses  []response
		want       []progressNotice
		wantResult ChangeResult
	}{
		{
			name:       "completed change without reading again reports only its start",
			change:     aam,
			responses:  []response{before, after, after},
			want:       []progressNotice{starting(aam)},
			wantResult: ChangeCompleted,
		},
		{
			name:       "mismatch on all six reads reports each wait before reading again after the update",
			change:     aam,
			responses:  []response{before, after, before, before, before, before, before, before},
			want:       mismatchedSix,
			wantResult: ChangeFailed,
		},
		{
			name:       "precondition not holding still reports the start",
			change:     aam,
			responses:  []response{after},
			want:       []progressNotice{starting(aam)},
			wantResult: ChangeNotAttempted,
		},
		{
			name:       "unknown update reports no wait for the single observation",
			change:     aam,
			responses:  []response{before, redirect, before},
			want:       []progressNotice{starting(aam)},
			wantResult: ChangeFailed,
		},
		{
			name:   "second update reading again once reports the start once and the wait for the preceding update",
			change: toSelectedChange(),
			responses: slices.Concat(
				[]response{okRepository(1, false, false), okAllowedActions("local_only", false), noContent},
				[]response{okRepository(1, false, false), okAllowedActions("local_only", false)},
				[]response{okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(true, false), noContent},
				[]response{okRepository(1, false, false), okAllowedActions("selected", false), okSelectedActions(false, true, "b/*", "a/*")},
			),
			want:       []progressNotice{starting(toSelectedChange()), waiting(waitingForPrecedingUpdateNotice, toSelectedChange(), time.Second, 2, 6)},
			wantResult: ChangeCompleted,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, _ := newSequenceServer(t, tc.responses...)
			progress := &progressRecorder{}
			run := &executionRun{client: newClient(baseURL), after: elapsedAtOnce, progress: executionProgress{receiver: progress}}

			got := run.executeChange(context.Background(), newRepositoryPlan(t), tc.change, &createdEnvironments{})

			if !reflect.DeepEqual(progress.notices, tc.want) {
				t.Errorf("progress notices =\n%+v\nwant\n%+v", progress.notices, tc.want)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
		})
	}

	t.Run("interruption while waiting to read again keeps the reported wait and the result of a run without progress", func(t *testing.T) {
		execute := func(progress executionProgress) ChangeRecord {
			baseURL, _ := newSequenceServer(t, before, after, before)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			interrupted := func(time.Duration) <-chan time.Time {
				cancel()
				return make(chan time.Time)
			}
			return (&executionRun{client: newClient(baseURL), after: interrupted, progress: progress}).executeChange(ctx, newRepositoryPlan(t), aam, &createdEnvironments{})
		}
		progress := &progressRecorder{}

		got := execute(executionProgress{receiver: progress})

		if want := []progressNotice{starting(aam), waiting(waitingToConfirmDesiredStateNotice, aam, time.Second, 2, 6)}; !reflect.DeepEqual(progress.notices, want) {
			t.Errorf("progress notices = %+v, want %+v", progress.notices, want)
		}
		without := execute(executionProgress{})
		if got.Result() != without.Result() || got.confirmation.outcome != without.confirmation.outcome || !got.confirmation.OperationFailure().Interrupted() {
			t.Errorf("got result %v and confirmation %+v, want the interrupted confirmation of a run without progress: %v, %+v", got.Result(), got.confirmation, without.Result(), without.confirmation)
		}
	})
}

// TestExecuteChanges は、論理的な設定変更を順に実行し、完了以外の変更結果が出たら残りに要求を送らずに止める規則を確かめる。
// 打ち切りの条件は変更結果が完了かどうかだけで、異常の種類から変更結果への対応は TestExecuteChange が確かめるため、
// 未実行と失敗の代表だけを確かめる。
//
//trace:checks INV-004 INV-005 FR-010 FR-012 FR-013
func TestExecuteChanges(t *testing.T) {
	redirect := response{status: http.StatusTemporaryRedirect, location: "https://example.com/"}
	noContent := response{status: http.StatusNoContent}
	generalChanges := []changeplan.LogicalChange{deleteBranchOnMergeChange(), allowAutoMergeChange()}
	cases := []struct {
		name        string
		changes     []changeplan.LogicalChange
		responses   []response
		wantMethods []string
		wantBodies  []map[string]any
		wantPrecond []PreconditionOutcome
		wantResults []ChangeResult
		wantDelays  []time.Duration
		// wantRequestsAtWait は、待機ごとに、それを求めた時点で GitHub が受けていた要求の数。待機の位置を示す。
		wantRequestsAtWait []int
	}{
		{
			// 間隔は1件目の更新後の観測のあと、2件目の更新直前の観測より前に一度だけ入り、最後の更新のあとには入らない
			name:    "both changes complete with a fresh read before each update and the interval before the second read",
			changes: generalChanges,
			responses: []response{
				okRepository(1, false, false), okRepository(1, false, true), okRepository(1, false, true),
				okRepository(1, false, true), okRepository(1, true, true), okRepository(1, true, true),
			},
			wantMethods:        []string{"GET", "PATCH", "GET", "GET", "PATCH", "GET"},
			wantBodies:         []map[string]any{nil, {"delete_branch_on_merge": true}, nil, nil, {"allow_auto_merge": true}, nil},
			wantPrecond:        []PreconditionOutcome{PreconditionHeld, PreconditionHeld},
			wantResults:        []ChangeResult{ChangeCompleted, ChangeCompleted},
			wantDelays:         []time.Duration{time.Second},
			wantRequestsAtWait: []int{3},
		},
		{
			// 観測し直しで待っても、経過時間を測らずに間隔の1秒を待つ
			name:    "first change read again after the update still waits the interval before the second",
			changes: generalChanges,
			responses: []response{
				okRepository(1, false, false), okRepository(1, false, true), okRepository(1, false, false), okRepository(1, false, true),
				okRepository(1, false, true), okRepository(1, true, true), okRepository(1, true, true),
			},
			wantMethods:        []string{"GET", "PATCH", "GET", "GET", "GET", "PATCH", "GET"},
			wantBodies:         []map[string]any{nil, {"delete_branch_on_merge": true}, nil, nil, nil, {"allow_auto_merge": true}, nil},
			wantPrecond:        []PreconditionOutcome{PreconditionHeld, PreconditionHeld},
			wantResults:        []ChangeResult{ChangeCompleted, ChangeCompleted},
			wantDelays:         []time.Duration{time.Second, time.Second},
			wantRequestsAtWait: []int{3, 4},
		},
		{
			name:    "second current value changed after the first completes is not attempted",
			changes: generalChanges,
			responses: []response{
				okRepository(1, false, false), okRepository(1, false, true), okRepository(1, false, true),
				okRepository(1, true, true),
			},
			wantMethods:        []string{"GET", "PATCH", "GET", "GET"},
			wantBodies:         []map[string]any{nil, {"delete_branch_on_merge": true}, nil, nil},
			wantPrecond:        []PreconditionOutcome{PreconditionHeld, PreconditionCurrentValueChanged},
			wantResults:        []ChangeResult{ChangeCompleted, ChangeNotAttempted},
			wantDelays:         []time.Duration{time.Second},
			wantRequestsAtWait: []int{3},
		},
		{
			name:        "first precondition failure stops the second without a request",
			changes:     generalChanges,
			responses:   []response{okRepository(2, false, false)},
			wantMethods: []string{"GET"},
			wantBodies:  []map[string]any{nil},
			wantPrecond: []PreconditionOutcome{PreconditionIdentityMismatch, PreconditionNotChecked},
			wantResults: []ChangeResult{ChangeNotAttempted, ChangeNotAttempted},
		},
		{
			name:        "first unknown update outcome stops the second without a request",
			changes:     generalChanges,
			responses:   []response{okRepository(1, false, false), redirect, okRepository(1, false, true)},
			wantMethods: []string{"GET", "PATCH", "GET"},
			wantBodies:  []map[string]any{nil, {"delete_branch_on_merge": true}, nil},
			wantPrecond: []PreconditionOutcome{PreconditionHeld, PreconditionNotChecked},
			wantResults: []ChangeResult{ChangeFailed, ChangeNotAttempted},
		},
		{
			name: "general and workflow permissions changes all complete with patches before puts",
			changes: []changeplan.LogicalChange{
				deleteBranchOnMergeChange(), allowAutoMergeChange(), defaultWorkflowPermissionsChange(), canApprovePullRequestReviewsChange(),
			},
			responses: []response{
				okRepository(1, false, false), okRepository(1, false, true), okRepository(1, false, true),
				okRepository(1, false, true), okRepository(1, true, true), okRepository(1, true, true),
				okRepository(1, true, true), okWorkflowPermissions("write", true), noContent, okRepository(1, true, true), okWorkflowPermissions("read", true),
				okRepository(1, true, true), okWorkflowPermissions("read", true), noContent, okRepository(1, true, true), okWorkflowPermissions("read", false),
			},
			wantMethods: []string{
				"GET", "PATCH", "GET",
				"GET", "PATCH", "GET",
				"GET", "GET", "PUT", "GET", "GET",
				"GET", "GET", "PUT", "GET", "GET",
			},
			wantBodies: []map[string]any{
				nil, {"delete_branch_on_merge": true}, nil,
				nil, {"allow_auto_merge": true}, nil,
				nil, nil, {"default_workflow_permissions": "read"}, nil, nil,
				nil, nil, {"can_approve_pull_request_reviews": false}, nil, nil,
			},
			wantPrecond:        []PreconditionOutcome{PreconditionHeld, PreconditionHeld, PreconditionHeld, PreconditionHeld},
			wantResults:        []ChangeResult{ChangeCompleted, ChangeCompleted, ChangeCompleted, ChangeCompleted},
			wantDelays:         []time.Duration{time.Second, time.Second, time.Second},
			wantRequestsAtWait: []int{3, 6, 11},
		},
		{
			name: "unconfirmed general change stops the workflow permissions change without a read or an update",
			changes: []changeplan.LogicalChange{
				deleteBranchOnMergeChange(), allowAutoMergeChange(), defaultWorkflowPermissionsChange(),
			},
			responses: []response{
				okRepository(1, false, false), okRepository(1, false, true), okRepository(1, false, true),
				okRepository(1, false, true), okRepository(1, false, true), {status: http.StatusInternalServerError},
			},
			wantMethods:        []string{"GET", "PATCH", "GET", "GET", "PATCH", "GET"},
			wantBodies:         []map[string]any{nil, {"delete_branch_on_merge": true}, nil, nil, {"allow_auto_merge": true}, nil},
			wantPrecond:        []PreconditionOutcome{PreconditionHeld, PreconditionHeld, PreconditionNotChecked},
			wantResults:        []ChangeResult{ChangeCompleted, ChangeFailed, ChangeNotAttempted},
			wantDelays:         []time.Duration{time.Second},
			wantRequestsAtWait: []int{3},
		},
		{
			name:    "failed change of two updates stops the workflow permissions change without a read or an update",
			changes: []changeplan.LogicalChange{toSelectedChange(), defaultWorkflowPermissionsChange()},
			responses: []response{
				okRepository(1, false, false), okAllowedActions("local_only", false), noContent,
				okRepository(1, false, false), okAllowedActions("all", false),
				okRepository(1, false, false), okAllowedActions("all", false),
			},
			wantMethods: []string{"GET", "GET", "PUT", "GET", "GET", "GET", "GET"},
			wantBodies:  []map[string]any{nil, nil, {"enabled": true, "allowed_actions": "selected"}, nil, nil, nil, nil},
			wantPrecond: []PreconditionOutcome{PreconditionHeld, PreconditionNotChecked},
			wantResults: []ChangeResult{ChangeFailed, ChangeNotAttempted},
			// 2つ目の更新操作の直前の間隔だけで、完了しなかった変更のあとには入らない
			wantDelays:         []time.Duration{time.Second},
			wantRequestsAtWait: []int{3},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			changes := tc.changes
			var delays []time.Duration
			var requestsAtWait []int
			after := func(d time.Duration) <-chan time.Time {
				delays = append(delays, d)
				requestsAtWait = append(requestsAtWait, len(server.RequestLines()))
				return elapsedAtOnce(d)
			}

			got := (&executionRun{client: newClient(baseURL), after: after}).executeChanges(context.Background(), newRepositoryPlan(t), changes)

			if !slices.Equal(delays, tc.wantDelays) {
				t.Errorf("delays = %v, want %v", delays, tc.wantDelays)
			}
			if !slices.Equal(requestsAtWait, tc.wantRequestsAtWait) {
				t.Errorf("requests received at each wait = %v, want %v", requestsAtWait, tc.wantRequestsAtWait)
			}
			if !slices.Equal(server.Methods(), tc.wantMethods) {
				t.Errorf("requests = %v, want %v", server.Methods(), tc.wantMethods)
			}
			if !reflect.DeepEqual(server.Bodies(), tc.wantBodies) {
				t.Errorf("request bodies = %v, want %v", server.Bodies(), tc.wantBodies)
			}
			if len(got) != len(changes) {
				t.Fatalf("executeChanges() returned %d records, want %d", len(got), len(changes))
			}
			for i, record := range got {
				if !reflect.DeepEqual(record.change, changes[i]) {
					t.Errorf("records[%d].change = %+v, want %+v", i, record.change, changes[i])
				}
				if record.Operation(0).precondition.outcome != tc.wantPrecond[i] {
					t.Errorf("records[%d].precondition = %v, want %v", i, record.Operation(0).precondition.outcome, tc.wantPrecond[i])
				}
				if record.Result() != tc.wantResults[i] {
					t.Errorf("records[%d].Result() = %v, want %v", i, record.Result(), tc.wantResults[i])
				}
			}
		})
	}

	// 先行する変更は完了しているため、先行する異常による停止ではなく、次の変更の変更前提の確認不能になる
	t.Run("interruption while waiting for the interval between changes leaves the second not attempted without a request", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, okRepository(1, false, false), okRepository(1, false, true), okRepository(1, false, true))
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		interrupted := func(time.Duration) <-chan time.Time {
			cancel()
			return make(chan time.Time)
		}

		got := (&executionRun{client: newClient(baseURL), after: interrupted}).executeChanges(ctx, newRepositoryPlan(t), generalChanges)

		if want := []string{"GET", "PATCH", "GET"}; !slices.Equal(server.Methods(), want) {
			t.Errorf("requests = %v, want %v", server.Methods(), want)
		}
		if got[0].Result() != ChangeCompleted || got[1].Result() != ChangeNotAttempted {
			t.Errorf("results = %v, %v, want %v, %v", got[0].Result(), got[1].Result(), ChangeCompleted, ChangeNotAttempted)
		}
		if got[1].Operation(0).precondition.outcome != PreconditionUnconfirmed {
			t.Errorf("records[1].precondition = %v, want %v", got[1].Operation(0).precondition.outcome, PreconditionUnconfirmed)
		}
		if !errors.Is(got[1].Cause(), context.Canceled) {
			t.Errorf("records[1].cause = %v, want it to wrap %v", got[1].Cause(), context.Canceled)
		}
	})
}

// TestExecuteChanges_InternalError は、承認のあとで reco の不具合で止まった論理的な設定変更を内部エラーとして記録し、
// 後続の論理的な設定変更に要求を送らないことを確かめる (CLI 仕様の承認後の内部エラー)。
// 変更前提の基準を持たない更新操作は changeplan が作らないため、その形で不具合を起こす。
//
//trace:checks INV-005
func TestExecuteChanges_InternalError(t *testing.T) {
	withoutBases := func(change changeplan.LogicalChange) changeplan.LogicalChange {
		change.Operations[0].PreconditionBases = nil
		return change
	}

	t.Run("internal error before any update is recorded and the next change is stopped without a request", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, okRepository(1, false, false))
		changes := []changeplan.LogicalChange{withoutBases(deleteBranchOnMergeChange()), allowAutoMergeChange()}

		got := (&executionRun{client: newClient(baseURL), after: elapsedAtOnce}).executeChanges(context.Background(), newRepositoryPlan(t), changes)

		if want := []string{"GET"}; !slices.Equal(server.Methods(), want) {
			t.Errorf("requests = %v, want %v", server.Methods(), want)
		}
		if got[0].internalError == nil || len(got[0].operations) != 0 {
			t.Errorf("records[0] = %+v, want an internal error before any operation", got[0])
		}
		if got[1].internalError != nil || len(got[1].operations) != 0 {
			t.Errorf("records[1] = %+v, want a record stopped by the preceding change", got[1])
		}
	})

	t.Run("internal error after a successful update keeps the succeeded update in the record", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, okRepository(1, false, false), okRepository(1, false, true), okRepository(1, false, true))
		first, second := deleteBranchOnMergeChange(), withoutBases(allowAutoMergeChange())
		change := changeplan.LogicalChange{
			ManagedSettings: append(first.ManagedSettings, second.ManagedSettings...),
			Operations:      append(first.Operations, second.Operations...),
		}

		got := (&executionRun{client: newClient(baseURL), after: elapsedAtOnce}).executeChanges(context.Background(), newRepositoryPlan(t), []changeplan.LogicalChange{change})

		if want := []string{"GET", "PATCH", "GET"}; !slices.Equal(server.Methods(), want) {
			t.Errorf("requests = %v, want %v", server.Methods(), want)
		}
		if got[0].internalError == nil {
			t.Error("records[0].internalError = nil, want an internal error")
		}
		if got[0].Operation(0).update != github.UpdateSucceeded || got[0].Operation(1).Started() {
			t.Errorf("operations = %+v, want the first update succeeded and the second not started", got[0].operations)
		}
	})
}

// TestExecuteRepositories は、対象リポジトリを宣言順に実行し、完了以外の変更結果のあとは残りの対象リポジトリへ要求を送らない規則と、
// 更新要求の間隔を対象リポジトリをまたいで保つ規則を確かめる。
// 完了以外の種類ごとの変更結果は executeChange のテストが確かめているため、停止の分岐を誤らせる代表だけを使う。
// 対象リポジトリごとに ID を変え、先頭の計画の ID で変更前提を確かめる実装を失敗させる。
//
//trace:checks INV-004 INV-005 FR-010 FR-013
func TestExecuteRepositories(t *testing.T) {
	forbidden := response{status: http.StatusForbidden, body: `{"message": "Forbidden"}`}
	redirect := response{status: http.StatusTemporaryRedirect, location: "https://example.com/"}
	aam := []changeplan.LogicalChange{allowAutoMergeChange()}
	generalChanges := []changeplan.LogicalChange{deleteBranchOnMergeChange(), allowAutoMergeChange()}
	// completes は、ID が id の対象リポジトリで allowAutoMergeChange が完了する応答。
	completes := func(id int64) []response {
		return []response{okRepository(id, false, false), okRepository(id, true, false), okRepository(id, true, false)}
	}
	completesRequests := func(path string) []string {
		return []string{"GET " + path, "PATCH " + path, "GET " + path}
	}
	const first, second, third = "/repos/owner/first", "/repos/owner/second", "/repos/owner/third"
	type repositoryInput struct {
		name    string
		id      repository.ID
		changes []changeplan.LogicalChange
	}
	cases := []struct {
		name         string
		repositories []repositoryInput
		responses    []response
		wantRequests []string
		// wantRequestsAtWait は、待機ごとに、それを求めた時点で GitHub が受けていた要求の数。待機の位置を示す。
		wantRequestsAtWait []int
		wantResults        []RepositoryResult
	}{
		{
			name:               "both repositories complete in the declared order with one interval between them",
			repositories:       []repositoryInput{{"owner/first", 1, aam}, {"owner/second", 2, aam}},
			responses:          slices.Concat(completes(1), completes(2)),
			wantRequests:       slices.Concat(completesRequests(first), completesRequests(second)),
			wantRequestsAtWait: []int{3},
			wantResults:        []RepositoryResult{RepositoryCompleted, RepositoryCompleted},
		},
		{
			name:         "rejected update in the first stops the second without a request",
			repositories: []repositoryInput{{"owner/first", 1, aam}, {"owner/second", 2, aam}},
			responses:    []response{okRepository(1, false, false), forbidden},
			wantRequests: []string{"GET " + first, "PATCH " + first},
			wantResults:  []RepositoryResult{RepositoryNotCompleted, RepositoryStopped},
		},
		{
			name:         "unknown update outcome in the first stops the second without a request",
			repositories: []repositoryInput{{"owner/first", 1, aam}, {"owner/second", 2, aam}},
			responses:    []response{okRepository(1, false, false), redirect, okRepository(1, true, false)},
			wantRequests: []string{"GET " + first, "PATCH " + first, "GET " + first},
			wantResults:  []RepositoryResult{RepositoryNotCompleted, RepositoryStopped},
		},
		{
			// 原因の error を持たない失敗でも止める
			name:         "unexpected outside change in the first stops the second without a request",
			repositories: []repositoryInput{{"owner/first", 1, aam}, {"owner/second", 2, aam}},
			responses:    []response{okRepository(1, false, false), okRepository(1, true, false), okRepository(1, true, true)},
			wantRequests: []string{"GET " + first, "PATCH " + first, "GET " + first},
			wantResults:  []RepositoryResult{RepositoryNotCompleted, RepositoryStopped},
		},
		{
			// 更新を一つも開始していなくても止める
			name:         "precondition not holding in the first stops the second without a request",
			repositories: []repositoryInput{{"owner/first", 1, aam}, {"owner/second", 2, aam}},
			responses:    []response{okRepository(2, false, false)},
			wantRequests: []string{"GET " + first},
			wantResults:  []RepositoryResult{RepositoryNotCompleted, RepositoryStopped},
		},
		{
			name:         "second change failing after the first completes in the first repository stops the second repository",
			repositories: []repositoryInput{{"owner/first", 1, generalChanges}, {"owner/second", 2, aam}},
			responses: []response{
				okRepository(1, false, false), okRepository(1, false, true), okRepository(1, false, true),
				okRepository(1, false, true), forbidden,
			},
			wantRequests:       []string{"GET " + first, "PATCH " + first, "GET " + first, "GET " + first, "PATCH " + first},
			wantRequestsAtWait: []int{3},
			wantResults:        []RepositoryResult{RepositoryNotCompleted, RepositoryStopped},
		},
		{
			name:         "first change failing in the first repository stops its second change and the second repository",
			repositories: []repositoryInput{{"owner/first", 1, generalChanges}, {"owner/second", 2, generalChanges}},
			responses:    []response{okRepository(1, false, false), forbidden},
			wantRequests: []string{"GET " + first, "PATCH " + first},
			wantResults:  []RepositoryResult{RepositoryNotCompleted, RepositoryStopped},
		},
		{
			name:               "failure in the second of three repositories stops only the third",
			repositories:       []repositoryInput{{"owner/first", 1, aam}, {"owner/second", 2, aam}, {"owner/third", 3, aam}},
			responses:          slices.Concat(completes(1), []response{okRepository(2, false, false), forbidden}),
			wantRequests:       slices.Concat(completesRequests(first), []string{"GET " + second, "PATCH " + second}),
			wantRequestsAtWait: []int{3},
			wantResults:        []RepositoryResult{RepositoryCompleted, RepositoryNotCompleted, RepositoryStopped},
		},
		{
			name:               "repository without changes between two is sent no request and the interval is waited once",
			repositories:       []repositoryInput{{"owner/first", 1, aam}, {"owner/second", 2, nil}, {"owner/third", 3, aam}},
			responses:          slices.Concat(completes(1), completes(3)),
			wantRequests:       slices.Concat(completesRequests(first), completesRequests(third)),
			wantRequestsAtWait: []int{3},
			wantResults:        []RepositoryResult{RepositoryCompleted, RepositoryNoChangeNeeded, RepositoryCompleted},
		},
		{
			name:         "repository without changes after a failure stays no change needed and the next one is stopped",
			repositories: []repositoryInput{{"owner/first", 1, aam}, {"owner/second", 2, nil}, {"owner/third", 3, aam}},
			responses:    []response{okRepository(1, false, false), forbidden},
			wantRequests: []string{"GET " + first, "PATCH " + first},
			wantResults:  []RepositoryResult{RepositoryNotCompleted, RepositoryNoChangeNeeded, RepositoryStopped},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			var repositories []changeplan.RepositoryChanges
			for _, r := range tc.repositories {
				repositories = append(repositories, changeplan.RepositoryChanges{Plan: newRepositoryPlanOf(t, r.name, r.id), Changes: r.changes})
			}
			var requestsAtWait []int
			after := func(d time.Duration) <-chan time.Time {
				requestsAtWait = append(requestsAtWait, len(server.RequestLines()))
				return elapsedAtOnce(d)
			}

			got := Execute(context.Background(), newClient(baseURL), approvedPlan(t, repositories), after, nil, nil)

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			if !slices.Equal(requestsAtWait, tc.wantRequestsAtWait) {
				t.Errorf("requests received at each wait = %v, want %v", requestsAtWait, tc.wantRequestsAtWait)
			}
			if len(got) != len(repositories) {
				t.Fatalf("Execute() returned %d records, want %d", len(got), len(repositories))
			}
			for i, record := range got {
				if record.target != repositories[i].Plan.Target {
					t.Errorf("records[%d].target = %v, want %v", i, record.target, repositories[i].Plan.Target)
				}
				if len(record.changes) != len(repositories[i].Changes) {
					t.Errorf("records[%d] has %d change records, want %d", i, len(record.changes), len(repositories[i].Changes))
				}
				if record.Result() != tc.wantResults[i] {
					t.Errorf("records[%d].Result() = %v, want %v", i, record.Result(), tc.wantResults[i])
				}
			}
		})
	}

	// 先行する対象リポジトリは完了しているため、先行する異常による停止ではなく、次の対象リポジトリの変更前提の確認不能になる
	t.Run("interruption while waiting for the interval between repositories leaves the next not completed and stops the rest", func(t *testing.T) {
		baseURL, server := newSequenceServer(t, completes(1)...)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		interrupted := func(time.Duration) <-chan time.Time {
			cancel()
			return make(chan time.Time)
		}
		repositories := []changeplan.RepositoryChanges{
			{Plan: newRepositoryPlanOf(t, "owner/first", 1), Changes: aam},
			{Plan: newRepositoryPlanOf(t, "owner/second", 2), Changes: aam},
			{Plan: newRepositoryPlanOf(t, "owner/third", 3), Changes: aam},
		}

		got := Execute(ctx, newClient(baseURL), approvedPlan(t, repositories), interrupted, nil, nil)

		if want := completesRequests(first); !slices.Equal(server.RequestLines(), want) {
			t.Errorf("requests = %v, want %v", server.RequestLines(), want)
		}
		want := []RepositoryResult{RepositoryCompleted, RepositoryNotCompleted, RepositoryStopped}
		for i, record := range got {
			if record.Result() != want[i] {
				t.Errorf("records[%d].Result() = %v, want %v", i, record.Result(), want[i])
			}
		}
		if got[1].changes[0].Operation(0).precondition.outcome != PreconditionUnconfirmed {
			t.Errorf("records[1] precondition = %v, want %v", got[1].changes[0].Operation(0).precondition.outcome, PreconditionUnconfirmed)
		}
		if !errors.Is(got[1].changes[0].Cause(), context.Canceled) {
			t.Errorf("records[1] cause = %v, want it to wrap %v", got[1].changes[0].Cause(), context.Canceled)
		}
	})
}

// TestExecute_Log は、Execute が受けたロガーに対象リポジトリごとの実行の過程のログを出すことと、
// ロガーを渡さない実行と渡した実行で、送る要求と実行の記録が変わらないことを確かめる (変更の実行の設計)。
//
//trace:checks FR-010
func TestExecute_Log(t *testing.T) {
	completes := func(id int64) []response {
		return []response{okRepository(id, false, false), okRepository(id, true, false), okRepository(id, true, false)}
	}
	responses := slices.Concat(completes(1), completes(2))
	aam := []changeplan.LogicalChange{allowAutoMergeChange()}
	repositories := []changeplan.RepositoryChanges{
		{Plan: newRepositoryPlanOf(t, "owner/first", 1), Changes: aam},
		{Plan: newRepositoryPlanOf(t, "owner/second", 2), Changes: aam},
	}
	baseURL, server := newSequenceServer(t, responses...)
	withoutLog := Execute(context.Background(), newClient(baseURL), approvedPlan(t, repositories), elapsedAtOnce, nil, nil)
	requestsWithoutLog := server.RequestLines()

	baseURL, server = newSequenceServer(t, responses...)
	var out bytes.Buffer
	withLog := Execute(context.Background(), newClient(baseURL), approvedPlan(t, repositories), elapsedAtOnce, newDebugLogger(&out), nil)

	var gotRepository []string
	for _, record := range decodeLogLines(t, &out) {
		gotRepository = append(gotRepository, fmt.Sprint(record["repository"]))
	}
	if want := []string{"owner/first", "owner/first", "owner/first", "owner/second", "owner/second", "owner/second"}; !slices.Equal(gotRepository, want) {
		t.Errorf("repository of each log line = %v, want %v", gotRepository, want)
	}
	if !slices.Equal(server.RequestLines(), requestsWithoutLog) {
		t.Errorf("requests with the logger = %v, want the same as without it %v", server.RequestLines(), requestsWithoutLog)
	}
	for i := range withLog {
		if withLog[i].Result() != withoutLog[i].Result() {
			t.Errorf("records[%d].Result() with the logger = %v, want %v as without it", i, withLog[i].Result(), withoutLog[i].Result())
		}
	}
}

// TestExecute_Progress は、Execute が、実行に入った論理的な設定変更にだけ、その最初の要求と更新要求の間隔より前に開始の知らせを渡すことと、
// 進行の知らせを受け取る側を渡さない実行と渡した実行で、送る要求と実行の記録が変わらないことを確かめる (変更の実行の設計の進行の知らせ)。
func TestExecute_Progress(t *testing.T) {
	forbidden := response{status: http.StatusForbidden, body: `{"message": "Forbidden"}`}
	completes := func(id int64) []response {
		return []response{okRepository(id, false, false), okRepository(id, true, false), okRepository(id, true, false)}
	}
	aam := []changeplan.LogicalChange{allowAutoMergeChange()}
	// atNotice は、進行の知らせを受けた時点で、GitHub が受けていた要求の数と、求められていた待機の数。
	type atNotice struct {
		requests, waits int
	}
	cases := []struct {
		name         string
		repositories []changeplan.RepositoryChanges
		responses    []response
		wantTargets  []string
		wantUnits    [][]setting.Unit
		wantAtNotice []atNotice
	}{
		{
			// 2件目の開始は、1件目の3つの要求のあと、更新要求の間隔の待機より前である
			name: "start is reported before the first request and the interval of each change, and not for a repository without changes",
			repositories: []changeplan.RepositoryChanges{
				{Plan: newRepositoryPlanOf(t, "owner/first", 1), Changes: aam},
				{Plan: newRepositoryPlanOf(t, "owner/second", 2)},
				{Plan: newRepositoryPlanOf(t, "owner/third", 3), Changes: aam},
			},
			responses:    slices.Concat(completes(1), completes(3)),
			wantTargets:  []string{"owner/first", "owner/third"},
			wantUnits:    [][]setting.Unit{allowAutoMergeChange().Units(), allowAutoMergeChange().Units()},
			wantAtNotice: []atNotice{{requests: 0, waits: 0}, {requests: 3, waits: 0}},
		},
		{
			name: "changes and repositories stopped by a preceding failure report no start",
			repositories: []changeplan.RepositoryChanges{
				{Plan: newRepositoryPlanOf(t, "owner/first", 1), Changes: []changeplan.LogicalChange{deleteBranchOnMergeChange(), allowAutoMergeChange()}},
				{Plan: newRepositoryPlanOf(t, "owner/second", 2), Changes: aam},
			},
			responses:    []response{okRepository(1, false, false), forbidden},
			wantTargets:  []string{"owner/first"},
			wantUnits:    [][]setting.Unit{deleteBranchOnMergeChange().Units()},
			wantAtNotice: []atNotice{{requests: 0, waits: 0}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			without := Execute(context.Background(), newClient(baseURL), approvedPlan(t, tc.repositories), elapsedAtOnce, nil, nil)
			requestsWithout := server.RequestLines()

			baseURL, server = newSequenceServer(t, tc.responses...)
			delays := &delayRecorder{}
			var gotAtNotice []atNotice
			progress := &progressRecorder{onNotice: func() {
				gotAtNotice = append(gotAtNotice, atNotice{requests: len(server.RequestLines()), waits: len(delays.delays)})
			}}
			got := Execute(context.Background(), newClient(baseURL), approvedPlan(t, tc.repositories), delays.after, nil, progress)

			var gotTargets []string
			var gotUnits [][]setting.Unit
			for _, notice := range progress.notices {
				if notice.kind != changeStartingNotice {
					t.Errorf("progress notice = %+v, want only starts of changes", notice)
				}
				gotTargets = append(gotTargets, notice.target.String())
				gotUnits = append(gotUnits, notice.units)
			}
			if !slices.Equal(gotTargets, tc.wantTargets) || !reflect.DeepEqual(gotUnits, tc.wantUnits) {
				t.Errorf("started changes = %v %v, want %v %v", gotTargets, gotUnits, tc.wantTargets, tc.wantUnits)
			}
			if !slices.Equal(gotAtNotice, tc.wantAtNotice) {
				t.Errorf("requests and waits at each start = %+v, want %+v", gotAtNotice, tc.wantAtNotice)
			}
			if !slices.Equal(server.RequestLines(), requestsWithout) {
				t.Errorf("requests with progress = %v, want the same as without it %v", server.RequestLines(), requestsWithout)
			}
			for i := range got {
				if got[i].Result() != without[i].Result() {
					t.Errorf("records[%d].Result() with progress = %v, want %v as without it", i, got[i].Result(), without[i].Result())
				}
			}
		})
	}
}

// TestExecuteChange_CodeScanningDefaultSetup は、受け付けたあとの処理が終わるまで反映しない Query suite の変更で、
// 更新後の観測し直しを延ばした上限まで続けることを確かめる (変更の実行の設計)。延ばす並びの選び方は TestReobservationDelaysAfterUpdate が確かめる。
//
//trace:checks FR-011 FR-012
func TestExecuteChange_CodeScanningDefaultSetup(t *testing.T) {
	const (
		getRepository                 = "GET /repos/owner/repo"
		getCodeScanningDefaultSetup   = "GET /repos/owner/repo/code-scanning/default-setup"
		patchCodeScanningDefaultSetup = "PATCH /repos/owner/repo/code-scanning/default-setup"
	)
	change := singleUpdate(setting.DefaultSetupQuerySuite, setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteExtended),
		basesOf(setting.DefaultSetupQuerySuite, setting.CodeScanningQuerySuiteValue(setting.CodeScanningQuerySuiteDefault)))
	read := func(querySuite string) []response {
		return []response{okRepository(1, false, false), okDefaultSetup(githubtest.CodeScanningDefaultSetupBody{State: "configured", Languages: []string{"go"}, QuerySuite: querySuite})}
	}
	readRequests := []string{getRepository, getCodeScanningDefaultSetup}
	accepted := response{status: http.StatusAccepted, body: `{"run_id": 42, "run_url": "https://api.github.com/repos/owner/repo/actions/runs/42"}`}
	// extendedDelays は、変更の実行の設計が定める、処理を待つ更新操作のあとに観測し直す前に待つ時間。
	extendedDelays := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second, 64 * time.Second, 128 * time.Second}
	cases := []struct {
		name        string
		afterReads  []string
		wantDelays  []time.Duration
		wantDesired ConfirmationOutcome
		wantResult  ChangeResult
	}{
		{
			// 通常の上限 (16 秒の待機のあと) を超え、64 秒の待機のあとの観測で反映される
			name:        "query suite reflected after the 64-second wait completes within the extended re-observation",
			afterReads:  []string{"default", "default", "default", "default", "default", "default", "default", "extended"},
			wantDelays:  extendedDelays[:7],
			wantDesired: DesiredStateMatched,
			wantResult:  ChangeCompleted,
		},
		{
			name:        "query suite not reflected on all nine reads waits through the extended re-observation and fails",
			afterReads:  []string{"default", "default", "default", "default", "default", "default", "default", "default", "default"},
			wantDelays:  extendedDelays,
			wantDesired: DesiredStateMismatched,
			wantResult:  ChangeFailed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			responses := slices.Concat(read("default"), []response{accepted})
			wantRequests := slices.Concat(readRequests, []string{patchCodeScanningDefaultSetup})
			for _, querySuite := range tc.afterReads {
				responses = append(responses, read(querySuite)...)
				wantRequests = append(wantRequests, readRequests...)
			}
			baseURL, server := newSequenceServer(t, responses...)
			delays := &delayRecorder{}
			progress := &progressRecorder{}
			run := &executionRun{client: newClient(baseURL), after: delays.after, progress: executionProgress{receiver: progress}}

			got := run.executeChange(context.Background(), newRepositoryPlan(t), change, &createdEnvironments{})

			if !slices.Equal(server.RequestLines(), wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), wantRequests)
			}
			if !slices.Equal(delays.delays, tc.wantDelays) {
				t.Errorf("delays = %v, want %v", delays.delays, tc.wantDelays)
			}
			// 待機の知らせは、実際の待機と同じ時間を示し、上限は延ばした並びの9回になる
			wantNotices := []progressNotice{{kind: changeStartingNotice, target: newRepositoryPlan(t).Target, units: change.Units()}}
			for i, delay := range tc.wantDelays {
				wantNotices = append(wantNotices, progressNotice{
					kind: waitingToConfirmDesiredStateNotice, target: newRepositoryPlan(t).Target, units: change.Units(), delay: delay, nextAttempt: i + 2, limit: 9,
				})
			}
			if !reflect.DeepEqual(progress.notices, wantNotices) {
				t.Errorf("progress notices =\n%+v\nwant\n%+v", progress.notices, wantNotices)
			}
			if got.Operation(0).update != github.UpdateSucceeded {
				t.Errorf("update = %v, want %v", got.Operation(0).update, github.UpdateSucceeded)
			}
			if got.confirmation.outcome != tc.wantDesired {
				t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, tc.wantDesired)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
		})
	}
}

// TestSendUpdate は、apply が宛先の材料（Environment の一覧と承認時の Ruleset の ID）を渡し分けることを確かめる。
// Environment に宛てる更新操作には更新直前に観測した Environment の一覧を渡し、Ruleset は更新直前の観測から引かず承認時に予定した ID へ送る。
// 一覧から綴りを引いて更新エンドポイントの種類ごとに送る先は、GitHub 連携のテスト (TestUpdate_SendsToObservedEnvironmentSpelling) が確かめる。
//
//trace:checks INV-001 INV-004
func TestSendUpdate(t *testing.T) {
	// 宣言の staging と綴りを変え、観測した一覧を渡すことを宛先の綴りで確かめる
	staging := observedEnvironment(7, "Staging", setting.DeploymentBranchPolicyAll)
	cases := []struct {
		name      string
		operation changeplan.UpdateOperation
		observed  observation.Result
		response  response
		want      githubtest.Request
	}{
		{
			name:      "mode change is sent to the spelling in the observed list of environments",
			operation: modeChange(t, "staging", staging, setting.DeploymentBranchPolicyAll).Operations[0],
			observed:  observationtest.ResultOf(observationtest.Environments(staging)),
			response:  okEnvironment(githubtest.EnvironmentBody{ID: 7, Name: "Staging"}),
			want:      githubtest.Request{Method: http.MethodPut, Path: "/repos/owner/repo/environments/Staging", Body: map[string]any{"deployment_branch_policy": nil}},
		},
		{
			// 宛先は更新直前の観測から引かず、承認時に予定した ID にする。観測の同じ名前を別の ID にし、観測から引く実装を失敗させる
			name:      "ruleset deletion is sent to the approved ID without a body",
			operation: rulesetDeletionChange(t, "protect").Operations[0],
			observed: observationtest.ResultOf(observationtest.Rulesets(
				observation.InterpretedRuleset(99, "protect", protectRuleset(setting.RulesetEnforcementDisabled)),
			)),
			response: noContent(),
			want:     githubtest.Request{Method: http.MethodDelete, Path: "/repos/owner/repo/rulesets/42"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.response)

			got, err := sendUpdate(context.Background(), newClient(baseURL), mustReference(t, "owner/repo"), mustVerify(t, tc.operation, tc.observed))

			if got != github.UpdateSucceeded || err != nil {
				t.Errorf("sendUpdate() = %v, %v, want succeeded without an error", got, err)
			}
			requests := server.Requests()
			if len(requests) != 1 {
				t.Fatalf("requests = %v, want one", server.RequestLines())
			}
			requests[0].Authorization = ""
			if !reflect.DeepEqual(requests[0], tc.want) {
				t.Errorf("request = %+v, want %+v", requests[0], tc.want)
			}
		})
	}
}

// TestVerifyUpdate は、変更前提が成立しなかった更新操作を送れる形にしないことを確かめる。成立した更新操作は TestSendUpdate が mustVerify を通して送る。
//
//trace:checks INV-004
func TestVerifyUpdate(t *testing.T) {
	checked := ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowAutoMerge))
	if _, ok := verifyUpdate(allowAutoMergeChange().Operations[0], observation.Result{}, checked); ok {
		t.Error("verifyUpdate() = true, want false")
	}
}

// mustVerify は、変更前提が成立したものとして operation を observed で送れる形にする。
func mustVerify(t *testing.T, operation changeplan.UpdateOperation, observed observation.Result) verifiedUpdate {
	t.Helper()
	v, ok := verifyUpdate(operation, observed, HeldPrecondition())
	if !ok {
		t.Fatalf("verifyUpdate(%+v) = false, want true", operation)
	}
	return v
}

// TestExecuteChange_Environments は、Environment の作成、方式の変更、削除について、更新直前の観測、更新要求、更新後の確認のつなぎ目を確かめる。
//
//trace:checks INV-001 INV-004 INV-005 FR-010 FR-011 FR-012 FR-013
func TestExecuteChange_Environments(t *testing.T) {
	const (
		getRepository          = "GET /repos/owner/repo"
		getEnvironments        = "GET /repos/owner/repo/environments"
		putProduction          = "PUT /repos/owner/repo/environments/production"
		putStagingTarget       = "PUT /repos/owner/repo/environments/staging"
		getProductionVariables = "GET /repos/owner/repo/environments/production/variables"
		getProductionSecrets   = "GET /repos/owner/repo/environments/production/secrets" //nolint:gosec // G101: 要求のメソッドとパスで、認証情報ではない
		deleteProduction       = "DELETE /repos/owner/repo/environments/production"
	)
	waitTimer := 30
	production := githubtest.EnvironmentBody{ID: 8, Name: "production", DeploymentBranchPolicy: protectedBranchesBody()}
	stagingAll := githubtest.EnvironmentBody{ID: 7, Name: "staging", WaitTimer: &waitTimer}
	stagingProtected := githubtest.EnvironmentBody{ID: 7, Name: "staging", DeploymentBranchPolicy: protectedBranchesBody(), WaitTimer: &waitTimer}
	creation := creationWithModeChange(t, "production", setting.DeploymentBranchPolicyProtectedBranches)
	approvedStaging := observedEnvironment(7, "staging", setting.DeploymentBranchPolicyAll)
	approvedStaging.Protection.WaitTimer = observation.Observed(waitTimer)
	stagingMode := modeChange(t, "staging", approvedStaging, setting.DeploymentBranchPolicyProtectedBranches)
	// productionToDelete は、変数も Secret も持たない production を削除する論理的な設定変更。更新直前の観測は、削除で失われるものまで読む
	productionToDelete := environmentDeletionChange(t, "production", observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll).WithVariables(variables()).WithSecrets(observation.EnvironmentSecrets{}))
	unprotectedProduction := githubtest.EnvironmentBody{ID: 8, Name: "production"}
	cases := []struct {
		name         string
		change       changeplan.LogicalChange
		responses    []response
		wantRequests []string
		wantDelays   []time.Duration
		wantPrecond  PreconditionOutcome
		wantChanged  setting.Unit
		wantUpdate   github.UpdateOutcome
		wantDesired  ConfirmationOutcome
		wantOutside  []UnexpectedOutsideChange
		wantResult   ChangeResult
	}{
		{
			name:   "creation absent before the update is sent once and completes",
			change: creation,
			responses: []response{
				okRepository(1, false, false), okEnvironments(stagingAll), okEnvironment(production),
				okRepository(1, false, false), okEnvironments(production, stagingAll),
			},
			wantRequests: []string{getRepository, getEnvironments, putProduction, getRepository, getEnvironments},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			// 一覧の読み落としで作成と計画しても、更新直前の観測で存在を確かめ、既存の Environment を上書きしない
			name:         "creation with the same name existing before the update sends no update request",
			change:       creation,
			responses:    []response{okRepository(1, false, false), okEnvironments(githubtest.EnvironmentBody{ID: 9, Name: "Production"})},
			wantRequests: []string{getRepository, getEnvironments},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantChanged:  setting.EnvironmentUnit(mustEnvironmentName(t, "production")),
			wantResult:   ChangeNotAttempted,
		},
		{
			name:   "creation answered with 502 is not sent again and is read once for diagnosis",
			change: creation,
			responses: []response{
				okRepository(1, false, false), okEnvironments(), {status: http.StatusBadGateway},
				okRepository(1, false, false), okEnvironments(production),
			},
			wantRequests: []string{getRepository, getEnvironments, putProduction, getRepository, getEnvironments},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateUnknown,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeFailed,
		},
		{
			name:   "creation not yet reflected after the update is read again and completes",
			change: creation,
			responses: []response{
				okRepository(1, false, false), okEnvironments(), okEnvironment(production),
				okRepository(1, false, false), okEnvironments(), okRepository(1, false, false), okEnvironments(production),
			},
			wantRequests: []string{getRepository, getEnvironments, putProduction, getRepository, getEnvironments, getRepository, getEnvironments},
			wantDelays:   []time.Duration{time.Second},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			name:   "mode change with wait_timer changed after the update fails even if the mode matches",
			change: stagingMode,
			responses: []response{
				okRepository(1, false, false), okEnvironments(stagingAll), okEnvironment(stagingProtected),
				okRepository(1, false, false), okEnvironments(githubtest.EnvironmentBody{ID: 7, Name: "staging", DeploymentBranchPolicy: protectedBranchesBody()}),
			},
			wantRequests: []string{getRepository, getEnvironments, putStagingTarget, getRepository, getEnvironments},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantOutside:  []UnexpectedOutsideChange{waitTimerOutsideChange(t, "staging", 30, 0)},
			wantResult:   ChangeFailed,
		},
		{
			name:         "mode change of an environment recreated with another ID sends no update request",
			change:       stagingMode,
			responses:    []response{okRepository(1, false, false), okEnvironments(githubtest.EnvironmentBody{ID: 9, Name: "staging", WaitTimer: &waitTimer})},
			wantRequests: []string{getRepository, getEnvironments},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantChanged:  setting.EnvironmentUnit(mustEnvironmentName(t, "staging")),
			wantResult:   ChangeNotAttempted,
		},
		{
			// 更新後に比べるのは一覧での存在だけのため、一覧に残った削除先の中は読まない。一覧にあった Environment の中への 404 は観測の失敗になり、反映を待てなくなる
			name:   "deletion left in the list by a delayed reflection is read again without its contents and completes",
			change: productionToDelete,
			responses: []response{
				okRepository(1, false, false), okEnvironments(unprotectedProduction, stagingAll), okVariables(), okNoEnvironmentSecrets(), noContent(),
				okRepository(1, false, false), okEnvironments(unprotectedProduction, stagingAll),
				okRepository(1, false, false), okEnvironments(stagingAll),
			},
			wantRequests: []string{
				getRepository, getEnvironments, getProductionVariables, getProductionSecrets, deleteProduction,
				getRepository, getEnvironments, getRepository, getEnvironments,
			},
			wantDelays:  []time.Duration{time.Second},
			wantPrecond: PreconditionHeld,
			wantUpdate:  github.UpdateSucceeded,
			wantDesired: DesiredStateMatched,
			wantResult:  ChangeCompleted,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			delays := &delayRecorder{}

			got := (&executionRun{client: newClient(baseURL), after: delays.after}).executeChange(context.Background(), newRepositoryPlan(t), tc.change, &createdEnvironments{})

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			if !slices.Equal(delays.delays, tc.wantDelays) {
				t.Errorf("delays = %v, want %v", delays.delays, tc.wantDelays)
			}
			if o := got.Operation(0); o.precondition.outcome != tc.wantPrecond || o.precondition.changedSetting != tc.wantChanged {
				t.Errorf("precondition = %v, %+v, want %v, %+v", o.precondition.outcome, o.precondition.changedSetting, tc.wantPrecond, tc.wantChanged)
			}
			if tc.wantPrecond == PreconditionHeld && got.Operation(0).update != tc.wantUpdate {
				t.Errorf("update = %v, want %v", got.Operation(0).update, tc.wantUpdate)
			}
			if got.confirmation.outcome != tc.wantDesired {
				t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, tc.wantDesired)
			}
			if !reflect.DeepEqual(got.unexpectedOutsideChanges, tc.wantOutside) {
				t.Errorf("unexpectedOutsideChanges = %v, want %v", got.unexpectedOutsideChanges, tc.wantOutside)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
		})
	}
}

// TestExecuteChange_RepositoryVariables は、変数の作成、値の変更、削除を、一覧の読み直しで確かめて一度だけ送るつなぎ目を確かめる。
//
//trace:checks INV-001 INV-004 INV-005 FR-010 FR-011 FR-012 FR-013
func TestExecuteChange_RepositoryVariables(t *testing.T) {
	const (
		getRepository  = "GET /repos/owner/repo"
		getVariables   = "GET /repos/owner/repo/actions/variables"
		postVariable   = "POST /repos/owner/repo/actions/variables"
		patchVariable  = "PATCH /repos/owner/repo/actions/variables/GO_VERSION"
		deleteVariable = "DELETE /repos/owner/repo/actions/variables/LEGACY"
	)
	declared := githubtest.VariableBody{Name: "GO_VERSION", Value: "1.27"}
	other := githubtest.VariableBody{Name: "OTHER", Value: "a"}
	legacy := githubtest.VariableBody{Name: "LEGACY", Value: "old"}
	creation := variableCreationChange(t, "GO_VERSION", "1.27")
	deletion := variableDeletionChange(t, "LEGACY", "old")
	cases := []struct {
		name         string
		change       changeplan.LogicalChange
		responses    []response
		wantRequests []string
		wantPrecond  PreconditionOutcome
		wantUpdate   github.UpdateOutcome
		wantDesired  ConfirmationOutcome
		wantResult   ChangeResult
	}{
		{
			name:   "creation absent before the update is sent once and completes",
			change: creation,
			responses: []response{
				okRepository(1, false, false), okVariables(other), createdVariable(),
				okRepository(1, false, false), okVariables(other, declared),
			},
			wantRequests: []string{getRepository, getVariables, postVariable, getRepository, getVariables},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			// GitHub は同じ名前の作成を 409 で拒否するが、拒否に頼らず更新直前の観測で止める
			name:         "creation with the same name existing before the update sends no update request",
			change:       creation,
			responses:    []response{okRepository(1, false, false), okVariables(declared)},
			wantRequests: []string{getRepository, getVariables},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantResult:   ChangeNotAttempted,
		},
		{
			name:   "creation rejected with 409 fails without reading after the update",
			change: creation,
			responses: []response{
				okRepository(1, false, false), okVariables(), {status: http.StatusConflict, body: `{"message":"Already exists - Variable already exists"}`},
			},
			wantRequests: []string{getRepository, getVariables, postVariable},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateRejected,
			wantResult:   ChangeFailed,
		},
		{
			name:   "creation answered with 502 is not sent again and is read once for diagnosis",
			change: creation,
			responses: []response{
				okRepository(1, false, false), okVariables(), {status: http.StatusBadGateway},
				okRepository(1, false, false), okVariables(declared),
			},
			wantRequests: []string{getRepository, getVariables, postVariable, getRepository, getVariables},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateUnknown,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeFailed,
		},
		{
			name:   "value change is sent once and completes",
			change: variableValueChange(t, "GO_VERSION", "1.26", "1.27"),
			responses: []response{
				okRepository(1, false, false), okVariables(githubtest.VariableBody{Name: "GO_VERSION", Value: "1.26"}), noContent(),
				okRepository(1, false, false), okVariables(declared),
			},
			wantRequests: []string{getRepository, getVariables, patchVariable, getRepository, getVariables},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			// 宣言していない OTHER は一覧にあっても宛先にならない
			name:   "deletion of the planned value is sent once only to the declared name and completes when the list lacks it",
			change: deletion,
			responses: []response{
				okRepository(1, false, false), okVariables(legacy, other), noContent(),
				okRepository(1, false, false), okVariables(other),
			},
			wantRequests: []string{getRepository, getVariables, deleteVariable, getRepository, getVariables},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			delays := &delayRecorder{}

			got := (&executionRun{client: newClient(baseURL), after: delays.after}).executeChange(context.Background(), newRepositoryPlan(t), tc.change, &createdEnvironments{})

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			if got.Operation(0).precondition.outcome != tc.wantPrecond {
				t.Errorf("precondition = %v, want %v", got.Operation(0).precondition.outcome, tc.wantPrecond)
			}
			if tc.wantPrecond == PreconditionHeld && got.Operation(0).update != tc.wantUpdate {
				t.Errorf("update = %v, want %v", got.Operation(0).update, tc.wantUpdate)
			}
			if got.confirmation.outcome != tc.wantDesired {
				t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, tc.wantDesired)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
		})
	}
}

// TestExecuteChange_EnvironmentVariables は、Environment Variable の作成と削除を、Environment の一覧と変数の一覧の読み直しで確かめて一度だけ送るつなぎ目と、
// 作成する Environment の中で存在しないことを宣言した変数を、変数への要求を送らずに作成のあとの一覧で確かめるつなぎ目を確かめる。
//
//trace:checks INV-001 INV-004 INV-005 FR-010 FR-011 FR-012 FR-013
func TestExecuteChange_EnvironmentVariables(t *testing.T) {
	const (
		getRepository   = "GET /repos/owner/repo"
		getEnvironments = "GET /repos/owner/repo/environments"
		getVariables    = "GET /repos/owner/repo/environments/production/variables"
		postVariable    = "POST /repos/owner/repo/environments/production/variables"
		deleteVariable  = "DELETE /repos/owner/repo/environments/production/variables/REGION"
		putProduction   = "PUT /repos/owner/repo/environments/production"
	)
	production := githubtest.EnvironmentBody{ID: 8, Name: "production"}
	staging := githubtest.EnvironmentBody{ID: 7, Name: "staging"}
	creation := createdEnvironmentVariableChange(t, "production", "REGION", "ap-northeast-1")
	other := githubtest.VariableBody{Name: "OTHER", Value: "a"}
	approved := observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll).WithVariables(variables(observation.Variable{Name: "REGION", Value: "us"}))
	// created は、creation に先行する論理的な設定変更が作成した production。ほかの変更は計画時の ID と比べるため読まない
	created := createdEnvironments{environments: observation.Environments{Existing: []observation.Environment{observedEnvironment(8, "production", setting.DeploymentBranchPolicyAll)}}}
	cases := []struct {
		name         string
		change       changeplan.LogicalChange
		responses    []response
		wantRequests []string
		wantPrecond  PreconditionOutcome
		wantChanged  setting.Unit
		wantUpdate   github.UpdateOutcome
		wantDesired  ConfirmationOutcome
		wantResult   ChangeResult
	}{
		{
			name:   "creation in the created environment without the variable is sent once and completes",
			change: creation,
			responses: []response{
				okRepository(1, false, false), okEnvironments(production), okVariables(), createdVariable(),
				okRepository(1, false, false), okEnvironments(production), okVariables(githubtest.VariableBody{Name: "REGION", Value: "ap-northeast-1"}),
			},
			wantRequests: []string{getRepository, getEnvironments, getVariables, postVariable, getRepository, getEnvironments, getVariables},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			name:         "creation in the created environment absent before the update sends no update request",
			change:       creation,
			responses:    []response{okRepository(1, false, false), okEnvironments()},
			wantRequests: []string{getRepository, getEnvironments},
			wantPrecond:  PreconditionCurrentValueChanged,
			wantChanged:  setting.EnvironmentUnit(mustEnvironmentName(t, "production")),
			wantResult:   ChangeNotAttempted,
		},
		{
			name:   "deletion in an existing environment is sent once only to the declared name and completes when the list lacks it",
			change: environmentVariableDeletionChange(t, "production", approved, "REGION", "us"),
			responses: []response{
				okRepository(1, false, false), okEnvironments(production), okVariables(githubtest.VariableBody{Name: "REGION", Value: "us"}, other), noContent(),
				okRepository(1, false, false), okEnvironments(production), okVariables(other),
			},
			wantRequests: []string{getRepository, getEnvironments, getVariables, deleteVariable, getRepository, getEnvironments, getVariables},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
		{
			// 作られたばかりの Environment に消す変数はないため、変数への要求を送らず、作成のあとの一覧で存在しないことを確かめる。
			// 一覧にある宣言していない staging の変数は、更新の前にも後にも読まない
			name:   "creation with a declared absence sends only the creation and completes when the list of the created environment lacks the variable",
			change: environmentCreationWithAbsentVariableChange(t, "production", "REGION"),
			responses: []response{
				okRepository(1, false, false), okEnvironments(staging), okEnvironment(production),
				okRepository(1, false, false), okEnvironments(staging, production), okVariables(),
			},
			wantRequests: []string{getRepository, getEnvironments, putProduction, getRepository, getEnvironments, getVariables},
			wantPrecond:  PreconditionHeld,
			wantUpdate:   github.UpdateSucceeded,
			wantDesired:  DesiredStateMatched,
			wantResult:   ChangeCompleted,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)
			created := created

			got := (&executionRun{client: newClient(baseURL), after: (&delayRecorder{}).after}).executeChange(context.Background(), newRepositoryPlan(t), tc.change, &created)

			// Repository Variables の一覧と更新エンドポイントを宛先にしないことも、要求の並びの一致で確かめる
			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			if o := got.Operation(0); o.precondition.outcome != tc.wantPrecond || o.precondition.changedSetting != tc.wantChanged {
				t.Errorf("precondition = %v, %+v, want %v, %+v", o.precondition.outcome, o.precondition.changedSetting, tc.wantPrecond, tc.wantChanged)
			}
			if tc.wantPrecond == PreconditionHeld && got.Operation(0).update != tc.wantUpdate {
				t.Errorf("update = %v, want %v", got.Operation(0).update, tc.wantUpdate)
			}
			if got.confirmation.outcome != tc.wantDesired {
				t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, tc.wantDesired)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
		})
	}
}

// TestExecuteRepositories_CreatedEnvironment は、Environment を作成した論理的な設定変更が観測した ID を、同じ対象リポジトリの後続の論理的な設定変更の変更前提へ渡すつなぎ目と、
// その ID を対象リポジトリをまたいで渡さないことを確かめる。
//
//trace:checks INV-004 INV-005 FR-010 FR-011
func TestExecuteRepositories_CreatedEnvironment(t *testing.T) {
	changes := []changeplan.LogicalChange{creationChange(t, "production"), createdEnvironmentVariableChange(t, "production", "REGION", "ap-northeast-1")}
	production := func(id int64) githubtest.EnvironmentBody {
		return githubtest.EnvironmentBody{ID: id, Name: "production"}
	}
	region := githubtest.VariableBody{Name: "REGION", Value: "ap-northeast-1"}
	// createsWith は、ID が repositoryID の対象リポジトリで、Environment を ID created で作成して完了し、変数の更新直前の観測で ID beforeVariable の Environment を読む応答。
	createsWith := func(repositoryID, created, beforeVariable int64) []response {
		return []response{
			okRepository(repositoryID, false, false), okEnvironments(), okEnvironment(production(created)),
			okRepository(repositoryID, false, false), okEnvironments(production(created)),
			okRepository(repositoryID, false, false), okEnvironments(production(beforeVariable)), okVariables(),
		}
	}
	// variableCompletes は、変数を作成して完了する応答。
	variableCompletes := func(repositoryID, environmentID int64) []response {
		return []response{createdVariable(), okRepository(repositoryID, false, false), okEnvironments(production(environmentID)), okVariables(region)}
	}
	creationRequests := func(path string) []string {
		return []string{
			"GET " + path, "GET " + path + "/environments", "PUT " + path + "/environments/production",
			"GET " + path, "GET " + path + "/environments",
			"GET " + path, "GET " + path + "/environments", "GET " + path + "/environments/production/variables",
		}
	}
	variableRequests := func(path string) []string {
		return []string{"POST " + path + "/environments/production/variables", "GET " + path, "GET " + path + "/environments", "GET " + path + "/environments/production/variables"}
	}
	const first, second = "/repos/owner/first", "/repos/owner/second"
	existence := setting.EnvironmentUnit(mustEnvironmentName(t, "production"))
	cases := []struct {
		name         string
		repositories []changeplan.RepositoryChanges
		responses    []response
		wantRequests []string
		wantResults  [][]ChangeResult
		// wantChanged は、対象リポジトリと論理的な設定変更ごとの、変わっていた設定。変更前提が成立した変更では空。
		wantChanged [][]setting.Unit
	}{
		{
			name:         "variable in the created environment with the ID read after the creation is created and completes",
			repositories: []changeplan.RepositoryChanges{{Plan: newRepositoryPlanOf(t, "owner/first", 1), Changes: changes}},
			responses:    slices.Concat(createsWith(1, 8, 8), variableCompletes(1, 8)),
			wantRequests: slices.Concat(creationRequests(first), variableRequests(first)),
			wantResults:  [][]ChangeResult{{ChangeCompleted, ChangeCompleted}},
			wantChanged:  [][]setting.Unit{{{}, {}}},
		},
		{
			// 作り直された Environment の変数の一覧も空のため、変数だけを比べると作成を始めてしまう
			name:         "variable in the created environment recreated with another ID is not attempted without its creation",
			repositories: []changeplan.RepositoryChanges{{Plan: newRepositoryPlanOf(t, "owner/first", 1), Changes: changes}},
			responses:    createsWith(1, 8, 9),
			wantRequests: creationRequests(first),
			wantResults:  [][]ChangeResult{{ChangeCompleted, ChangeNotAttempted}},
			wantChanged:  [][]setting.Unit{{{}, existence}},
		},
		{
			// 対象リポジトリをまたいで渡すと、別のリポジトリが作成した Environment の ID と比べることになる
			name: "environment of the same name created in another repository is compared with its own ID",
			repositories: []changeplan.RepositoryChanges{
				{Plan: newRepositoryPlanOf(t, "owner/first", 1), Changes: changes},
				{Plan: newRepositoryPlanOf(t, "owner/second", 2), Changes: changes},
			},
			responses:    slices.Concat(createsWith(1, 8, 8), variableCompletes(1, 8), createsWith(2, 9, 9), variableCompletes(2, 9)),
			wantRequests: slices.Concat(creationRequests(first), variableRequests(first), creationRequests(second), variableRequests(second)),
			wantResults:  [][]ChangeResult{{ChangeCompleted, ChangeCompleted}, {ChangeCompleted, ChangeCompleted}},
			wantChanged:  [][]setting.Unit{{{}, {}}, {{}, {}}},
		},
		{
			// 完了しなかった作成の Environment は後続の基準にならず、更新後の観測にないことを reco の不具合として扱わない
			name:         "creation accepted but never read afterwards fails without an internal error and stops the variable",
			repositories: []changeplan.RepositoryChanges{{Plan: newRepositoryPlanOf(t, "owner/first", 1), Changes: changes}},
			responses: slices.Concat(
				[]response{okRepository(1, false, false), okEnvironments(), okEnvironment(production(8))},
				slices.Repeat([]response{okRepository(1, false, false), okEnvironments()}, len(reobservationDelays)+1),
			),
			wantRequests: slices.Concat(
				[]string{"GET " + first, "GET " + first + "/environments", "PUT " + first + "/environments/production"},
				slices.Repeat([]string{"GET " + first, "GET " + first + "/environments"}, len(reobservationDelays)+1),
			),
			wantResults: [][]ChangeResult{{ChangeFailed, ChangeNotAttempted}},
			wantChanged: [][]setting.Unit{{{}, {}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, tc.responses...)

			got := Execute(context.Background(), newClient(baseURL), approvedPlan(t, tc.repositories), elapsedAtOnce, nil, nil)

			if !slices.Equal(server.RequestLines(), tc.wantRequests) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), tc.wantRequests)
			}
			for i, r := range got {
				for j, record := range r.changes {
					if record.internalError != nil {
						t.Errorf("repositories[%d].changes[%d].internalError = %v, want nil", i, j, record.internalError)
					}
					if record.Result() != tc.wantResults[i][j] {
						t.Errorf("repositories[%d].changes[%d].Result() = %v, want %v", i, j, record.Result(), tc.wantResults[i][j])
					}
					if changed := record.Operation(0).precondition.changedSetting; changed != tc.wantChanged[i][j] {
						t.Errorf("repositories[%d].changes[%d] changed setting = %+v, want %+v", i, j, changed, tc.wantChanged[i][j])
					}
				}
			}
		})
	}
}

// TestExecuteChange_DeploymentPatterns は、個別パターンを一つずつ取り除き、加える論理的な設定変更について、
// 更新操作ごとの間隔と更新直前の観測、宛先の ID、止まり方、更新後の確認のつなぎ目を確かめる。
//
//trace:checks INV-001 INV-004 INV-005 FR-010 FR-011 FR-012 FR-013
func TestExecuteChange_DeploymentPatterns(t *testing.T) {
	const (
		getRepository   = "GET /repos/owner/repo"
		getEnvironments = "GET /repos/owner/repo/environments"
		getPatterns     = "GET /repos/owner/repo/environments/production/deployment-branch-policies"
		putProduction   = "PUT /repos/owner/repo/environments/production"
		postPattern     = "POST /repos/owner/repo/environments/production/deployment-branch-policies"
	)
	deletePattern := func(id string) string {
		return "DELETE /repos/owner/repo/environments/production/deployment-branch-policies/" + id
	}
	readSelected := []string{getRepository, getEnvironments, getPatterns}
	readNotInUse := []string{getRepository, getEnvironments}
	waitTimer, changedWaitTimer := 30, 10
	selectedOf := func(id int64, wait *int) githubtest.EnvironmentBody {
		return githubtest.EnvironmentBody{ID: id, Name: "production", DeploymentBranchPolicy: selectedBody(), WaitTimer: wait}
	}
	// observeSelected は、ID id で方式 selected の production を、個別パターン patterns とともに読む観測の応答。
	observeSelected := func(id int64, wait *int, patterns ...githubtest.DeploymentPatternBody) []response {
		return []response{okRepository(1, false, false), okEnvironments(selectedOf(id, wait)), okDeploymentPatterns(patterns...)}
	}
	pattern := func(id int64, p setting.DeploymentPattern) githubtest.DeploymentPatternBody {
		return githubtest.DeploymentPatternBody{ID: id, Name: p.Name, Type: string(p.Type)}
	}
	main, feature, release, version := branchPattern("main"), branchPattern("feature/*"), branchPattern("release/*"), tagPattern("v*")
	existence := setting.EnvironmentUnit(mustEnvironmentName(t, "production"))
	policy := setting.EnvironmentSettingUnit(setting.EnvironmentDeploymentBranchPolicy, mustEnvironmentName(t, "production"))
	approvedAll := observedEnvironment(7, "production", setting.DeploymentBranchPolicyAll)
	// 計画時の ID は main が 10、feature/* が 11
	approvedMainFeature := selectedEnvironment(7, "production", []setting.DeploymentPattern{main, feature}, 10, 11)
	succeeded := OperationRecord{precondition: HeldPrecondition(), update: github.UpdateSucceeded}

	cases := []struct {
		name           string
		change         changeplan.LogicalChange
		responses      [][]response
		wantRequests   [][]string
		wantDelays     []time.Duration
		wantOperations []OperationRecord
		wantDesired    ConfirmationOutcome
		wantOutside    []UnexpectedOutsideChange
		wantResult     ChangeResult
	}{
		{
			name:   "all to selected with two patterns sends the mode and each pattern after a read and the interval and completes",
			change: deploymentPatternsChange(t, "production", approvedAll, selectedPolicy(main, version)),
			responses: [][]response{
				{okRepository(1, false, false), okEnvironments(githubtest.EnvironmentBody{ID: 7, Name: "production"})},
				{okEnvironment(selectedOf(7, nil))},
				observeSelected(7, nil), {okDeploymentPattern(pattern(10, main))},
				observeSelected(7, nil, pattern(10, main)), {okDeploymentPattern(pattern(11, version))},
				observeSelected(7, nil, pattern(10, main), pattern(11, version)),
			},
			wantRequests:   [][]string{readNotInUse, {putProduction}, readSelected, {postPattern}, readSelected, {postPattern}, readSelected},
			wantDelays:     []time.Duration{time.Second, time.Second},
			wantOperations: []OperationRecord{succeeded, succeeded, succeeded},
			wantDesired:    DesiredStateMatched,
			wantResult:     ChangeCompleted,
		},
		{
			name:   "replacement removes the pattern by the ID in the read before the update rather than the ID at planning and completes",
			change: deploymentPatternsChange(t, "production", approvedMainFeature, selectedPolicy(main, release)),
			responses: [][]response{
				observeSelected(7, nil, pattern(10, main), pattern(20, feature)), {noContent()},
				observeSelected(7, nil, pattern(10, main)), {okDeploymentPattern(pattern(30, release))},
				observeSelected(7, nil, pattern(10, main), pattern(30, release)),
			},
			wantRequests:   [][]string{readSelected, {deletePattern("20")}, readSelected, {postPattern}, readSelected},
			wantDelays:     []time.Duration{time.Second},
			wantOperations: []OperationRecord{succeeded, succeeded},
			wantDesired:    DesiredStateMatched,
			wantResult:     ChangeCompleted,
		},
		{
			name:   "undeclared selected environment in the list gets no patterns request before or after the update",
			change: deploymentPatternsChange(t, "production", approvedMainFeature, selectedPolicy(main)),
			responses: [][]response{
				{okRepository(1, false, false), okEnvironments(githubtest.EnvironmentBody{ID: 9, Name: "undeclared", DeploymentBranchPolicy: selectedBody()}, selectedOf(7, nil)), okDeploymentPatterns(pattern(10, main), pattern(20, feature))},
				{noContent()},
				{okRepository(1, false, false), okEnvironments(githubtest.EnvironmentBody{ID: 9, Name: "undeclared", DeploymentBranchPolicy: selectedBody()}, selectedOf(7, nil)), okDeploymentPatterns(pattern(10, main))},
			},
			wantRequests:   [][]string{readSelected, {deletePattern("20")}, readSelected},
			wantOperations: []OperationRecord{succeeded},
			wantDesired:    DesiredStateMatched,
			wantResult:     ChangeCompleted,
		},
		{
			name: "first removal rejected with 404 sends neither the rest nor a read after the update",
			change: deploymentPatternsChange(t, "production", selectedEnvironment(7, "production", []setting.DeploymentPattern{feature, main, release}, 11, 10, 12),
				selectedPolicy(main, version)),
			responses:      [][]response{observeSelected(7, nil, pattern(11, feature), pattern(10, main), pattern(12, release)), {{status: http.StatusNotFound}}},
			wantRequests:   [][]string{readSelected, {deletePattern("11")}},
			wantOperations: []OperationRecord{{precondition: HeldPrecondition(), update: github.UpdateRejected}},
			wantResult:     ChangeFailed,
		},
		{
			name:   "addition answered with 303 after a removal is not sent again, starts no later addition, and is read once for diagnosis",
			change: deploymentPatternsChange(t, "production", approvedMainFeature, selectedPolicy(main, release, version)),
			responses: [][]response{
				observeSelected(7, nil, pattern(10, main), pattern(11, feature)), {noContent()},
				observeSelected(7, nil, pattern(10, main)),
				{{status: http.StatusSeeOther, location: "/repos/owner/repo/environments/production/deployment-branch-policies"}},
				observeSelected(7, nil, pattern(10, main), pattern(12, release)),
			},
			wantRequests:   [][]string{readSelected, {deletePattern("11")}, readSelected, {postPattern}, readSelected},
			wantDelays:     []time.Duration{time.Second},
			wantOperations: []OperationRecord{succeeded, {precondition: HeldPrecondition(), update: github.UpdateUnknown}},
			wantDesired:    DesiredStateMismatched,
			wantResult:     ChangeFailed,
		},
		{
			name:   "pattern added by another party after a removal stops the addition without reading again",
			change: deploymentPatternsChange(t, "production", approvedMainFeature, selectedPolicy(main, release)),
			responses: [][]response{
				observeSelected(7, nil, pattern(10, main), pattern(11, feature)), {noContent()},
				observeSelected(7, nil, pattern(10, main), pattern(12, branchPattern("other/*"))),
				observeSelected(7, nil, pattern(10, main), pattern(12, branchPattern("other/*"))),
			},
			wantRequests:   [][]string{readSelected, {deletePattern("11")}, readSelected, readSelected},
			wantDelays:     []time.Duration{time.Second},
			wantOperations: []OperationRecord{succeeded, {precondition: ChangedPrecondition(policy)}},
			wantDesired:    DesiredStateMismatched,
			wantResult:     ChangeFailed,
		},
		{
			name:   "removal not yet reflected before the addition is read again and completes",
			change: deploymentPatternsChange(t, "production", approvedMainFeature, selectedPolicy(main, release)),
			responses: [][]response{
				observeSelected(7, nil, pattern(10, main), pattern(11, feature)), {noContent()},
				observeSelected(7, nil, pattern(10, main), pattern(11, feature)),
				observeSelected(7, nil, pattern(10, main)), {okDeploymentPattern(pattern(12, release))},
				observeSelected(7, nil, pattern(10, main), pattern(12, release)),
			},
			wantRequests:   [][]string{readSelected, {deletePattern("11")}, readSelected, readSelected, {postPattern}, readSelected},
			wantDelays:     []time.Duration{time.Second, time.Second},
			wantOperations: []OperationRecord{succeeded, succeeded},
			wantDesired:    DesiredStateMatched,
			wantResult:     ChangeCompleted,
		},
		{
			name:           "pattern added since approval before the first update sends no update request",
			change:         deploymentPatternsChange(t, "production", approvedMainFeature, selectedPolicy(main, release)),
			responses:      [][]response{observeSelected(7, nil, pattern(10, main), pattern(11, feature), pattern(12, branchPattern("other/*")))},
			wantRequests:   [][]string{readSelected},
			wantOperations: []OperationRecord{{precondition: ChangedPrecondition(policy)}},
			wantResult:     ChangeNotAttempted,
		},
		{
			name:   "created environment recreated before the second addition stops it as a change of the environment",
			change: creationWithPatternsChange(t, "production", selectedPolicy(main, version)),
			responses: [][]response{
				{okRepository(1, false, false), okEnvironments()}, {okEnvironment(selectedOf(8, nil))},
				observeSelected(8, nil), {okDeploymentPattern(pattern(10, main))},
				observeSelected(9, nil, pattern(20, main)),
				observeSelected(9, nil, pattern(20, main)),
			},
			wantRequests:   [][]string{readNotInUse, {putProduction}, readSelected, {postPattern}, readSelected, readSelected},
			wantDelays:     []time.Duration{time.Second, time.Second},
			wantOperations: []OperationRecord{succeeded, succeeded, {precondition: ChangedPrecondition(existence)}},
			wantDesired:    DesiredStateMismatched,
			wantResult:     ChangeFailed,
		},
		{
			// wait_timer を PUT と POST のあいだで変え、POST の直前とは同じ値にして、PUT の直前と比べることを確かめる
			name:   "wait_timer changed after the mode update is one unexpected change compared with the read before it",
			change: deploymentPatternsChange(t, "production", approvedAll, selectedPolicy(main)),
			responses: [][]response{
				{okRepository(1, false, false), okEnvironments(githubtest.EnvironmentBody{ID: 7, Name: "production", WaitTimer: &waitTimer})},
				{okEnvironment(selectedOf(7, &waitTimer))},
				observeSelected(7, &changedWaitTimer), {okDeploymentPattern(pattern(10, main))},
				observeSelected(7, &changedWaitTimer, pattern(10, main)),
			},
			wantRequests:   [][]string{readNotInUse, {putProduction}, readSelected, {postPattern}, readSelected},
			wantDelays:     []time.Duration{time.Second},
			wantOperations: []OperationRecord{succeeded, succeeded},
			wantDesired:    DesiredStateMatched,
			wantOutside:    []UnexpectedOutsideChange{waitTimerOutsideChange(t, "production", 30, 10)},
			wantResult:     ChangeFailed,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, server := newSequenceServer(t, slices.Concat(tc.responses...)...)
			delays := &delayRecorder{}

			got := (&executionRun{client: newClient(baseURL), after: delays.after}).executeChange(context.Background(), newRepositoryPlan(t), tc.change, &createdEnvironments{})

			if want := slices.Concat(tc.wantRequests...); !slices.Equal(server.RequestLines(), want) {
				t.Errorf("requests = %v, want %v", server.RequestLines(), want)
			}
			if !slices.Equal(delays.delays, tc.wantDelays) {
				t.Errorf("delays = %v, want %v", delays.delays, tc.wantDelays)
			}
			if !slices.Equal(summarize(got.operations), summarize(tc.wantOperations)) {
				t.Errorf("operations = %+v, want %+v", got.operations, tc.wantOperations)
			}
			if got.confirmation.outcome != tc.wantDesired {
				t.Errorf("confirmation = %v, want %v", got.confirmation.outcome, tc.wantDesired)
			}
			if !reflect.DeepEqual(got.unexpectedOutsideChanges, tc.wantOutside) {
				t.Errorf("unexpectedOutsideChanges = %v, want %v", got.unexpectedOutsideChanges, tc.wantOutside)
			}
			if got.Result() != tc.wantResult {
				t.Errorf("Result() = %v, want %v", got.Result(), tc.wantResult)
			}
		})
	}
}
