package apply

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplanjson"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/jsonoutput"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestWords は、列挙の値ごとの JSON の語が、JSON 表示仕様の語であることを確かめる。
func TestWords(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{name: "interactive approval", got: approvalMethodWord(ApprovalInteractive), want: "interactive"},
		{name: "automatic approval", got: approvalMethodWord(ApprovalAutomatic), want: "automatic"},
		{name: "approved", got: approvalResultWord(approvalApproved), want: "approved"},
		{name: "not approved", got: approvalResultWord(approvalNotApproved), want: "not_approved"},
		{name: "not requested", got: approvalResultWord(approvalNotRequested), want: "not_requested"},
		{name: "declined", got: notApprovedReasonWord(ApprovalDeclined), want: "declined"},
		{name: "terminal unavailable", got: notApprovedReasonWord(ApprovalTerminalUnavailable), want: "terminal_unavailable"},
		{name: "interrupted approval", got: notApprovedReasonWord(ApprovalInterrupted), want: "interrupted"},
		{name: "no change needed repository", got: repositoryResultWord(repositoryNoChangeNeeded), want: "no_change_needed"},
		{name: "completed repository", got: repositoryResultWord(repositoryCompleted), want: "completed"},
		{name: "not completed repository", got: repositoryResultWord(repositoryNotCompleted), want: "not_completed"},
		{name: "stopped repository", got: repositoryResultWord(repositoryStopped), want: "not_attempted"},
		{name: "completed change", got: changeResultWord(completed), want: "completed"},
		{name: "failed change", got: changeResultWord(failed), want: "failed"},
		{name: "not attempted change", got: changeResultWord(notAttempted), want: "not_attempted"},
		{name: "preceding change", got: blockingReasonWord(blockingPrecedingChangeNotCompleted), want: "preceding_change_not_completed"},
		{name: "preceding repository", got: blockingReasonWord(blockingPrecedingRepositoryNotCompleted), want: "preceding_repository_not_completed"},
		{name: "identity mismatch", got: blockingReasonWord(blockingIdentityMismatch), want: "identity_mismatch"},
		{name: "current value changed", got: blockingReasonWord(blockingCurrentValueChanged), want: "current_value_changed"},
		{name: "observation failed", got: blockingReasonWord(blockingObservationFailed), want: "observation_failed"},
		{name: "update rejected", got: blockingReasonWord(blockingUpdateRejected), want: "update_rejected"},
		{name: "update outcome unknown", got: blockingReasonWord(blockingUpdateOutcomeUnknown), want: "update_outcome_unknown"},
		{name: "desired state mismatched", got: blockingReasonWord(blockingDesiredStateMismatched), want: "desired_state_mismatched"},
		{name: "desired state not in effect", got: blockingReasonWord(blockingDesiredStateNotInEffect), want: "desired_state_not_in_effect"},
		{name: "desired state not confirmed", got: blockingReasonWord(blockingDesiredStateNotConfirmed), want: "desired_state_not_confirmed"},
		{name: "unexpected change", got: blockingReasonWord(blockingUnexpectedChange), want: "unexpected_change"},
		{name: "interrupted change", got: blockingReasonWord(blockingInterrupted), want: "interrupted"},
		{name: "internal error", got: blockingReasonWord(blockingInternalError), want: "internal_error"},
	}
	for _, tc := range cases {
		t.Run(tc.name+" is "+tc.want, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("got %q, want %q", tc.got, tc.want)
			}
		})
	}
}

// TestWords_ValueOutsideTheListPanics は、全値の一覧の次の値を語にできないことを確かめる。
// 一覧に足し忘れた値は、語への写像に足していなければここで止まり、足していればスキーマとの突き合わせで一覧の外の語として残らない。
func TestWords_ValueOutsideTheListPanics(t *testing.T) {
	cases := []struct {
		name string
		word func()
	}{
		{name: "approval method", word: func() { approvalMethodWord(ApprovalMethod(len(approvalMethods) + 1)) }},
		{name: "approval result", word: func() { approvalResultWord(approvalResult(len(approvalResults) + 1)) }},
		{name: "not approved reason", word: func() { notApprovedReasonWord(NotApprovedReason(len(notApprovedReasons) + 1)) }},
		{name: "repository result", word: func() { repositoryResultWord(repositoryResult(len(repositoryResults))) }},
		{name: "change result", word: func() { changeResultWord(changeResult(len(changeResults))) }},
		{name: "blocking event", word: func() { blockingReasonWord(blockingEventKind(len(blockingEventKinds) + 1)) }},
	}
	for _, tc := range cases {
		t.Run(tc.name+" panics", func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("did not panic")
				}
			}()
			tc.word()
		})
	}
}

func TestApprovalJSONOf(t *testing.T) {
	errNotApplicable := fmt.Errorf("%w; no changes made", changeplan.ErrNotApplicable)
	cases := []struct {
		name     string
		approval approvalRecord
		want     approvalJSON
	}{
		{name: "approved has no reason", approval: approvalRecord{result: approvalApproved}, want: approvalJSON{Method: "automatic", Result: "approved"}},
		{name: "not requested has no reason", approval: notRequestedRecord(errNotApplicable), want: approvalJSON{Method: "automatic", Result: "not_requested"}},
		{
			name:     "not approved has its reason",
			approval: notApprovedRecord(ApprovalTerminalUnavailable, errors.New("no terminal")),
			want:     approvalJSON{Method: "automatic", Result: "not_approved", Reason: "terminal_unavailable"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := approvalJSONOf("automatic", tc.approval); got != tc.want {
				t.Errorf("approvalJSONOf() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestStatusBeforeExecution は、承認が成立しなかった実行の status を、承認の結果から決めることを確かめる。
// 求めなかった結果は、更新を開始しなかったことを示す error があれば適用不能である。
func TestStatusBeforeExecution(t *testing.T) {
	cases := []struct {
		name     string
		approval approvalRecord
		want     jsonoutput.Status
	}{
		{name: "not requested without an error is succeeded", approval: notRequestedRecord(nil), want: jsonoutput.StatusSucceeded},
		{
			name: "not requested with the not-applicable error is not_applicable", approval: notRequestedRecord(fmt.Errorf("%w; no changes made", changeplan.ErrNotApplicable)),
			want: jsonoutput.StatusNotApplicable,
		},
		{name: "not approved is not_approved", approval: notApprovedRecord(ApprovalDeclined, errors.New("declined")), want: jsonoutput.StatusNotApproved},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := statusBeforeExecution(tc.approval); got != tc.want {
				t.Errorf("statusBeforeExecution() = %q, want %q", got, tc.want)
			}
		})
	}

	for _, result := range []approvalResult{approvalApproved, 0} {
		t.Run(fmt.Sprintf("result %d without a status before execution panics", result), func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("statusBeforeExecution() did not panic")
				}
			}()
			statusBeforeExecution(approvalRecord{result: result})
		})
	}
}

// TestLogicalChangeJSONOf は、論理的な設定変更の結果を、変更結果と完了を妨げた最初の出来事から導くことを確かめる。
// cause は、出来事が GitHub への要求の失敗を伴うときだけ、その失敗から導く。
//
//trace:checks FR-013
func TestLogicalChangeJSONOf(t *testing.T) {
	single := allowAutoMergeChange()
	allowAutoMerge := []jsonoutput.Identifier{jsonoutput.IdentifierOf(setting.RepositorySettingUnit(setting.AllowAutoMerge))}
	errForbidden := fmt.Errorf("update owner/repo: %w", observation.ErrForbidden)
	rejected := changeRecord{change: single, operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: errForbidden})}}
	mismatched := completedRecord(single)
	mismatched.confirmation = confirmationMismatched([]setting.Unit{setting.RepositorySettingUnit(setting.AllowAutoMerge)})
	target := mustReference(t, "owner/repo")

	cases := []struct {
		name   string
		record repositoryRecord
		index  int
		want   logicalChangeJSON
	}{
		{
			name: "completed change has neither a reason nor a cause", record: repositoryRecord{target: target, changes: []changeRecord{completedRecord(single)}},
			want: logicalChangeJSON{Settings: allowAutoMerge, Result: "completed"},
		},
		{
			name: "rejected update has the cause of the failed request", record: repositoryRecord{target: target, changes: []changeRecord{rejected}},
			want: logicalChangeJSON{Settings: allowAutoMerge, Result: "failed", Reason: "update_rejected", Cause: jsonoutput.CauseForbidden},
		},
		{
			name: "mismatched desired state has no cause", record: repositoryRecord{target: target, changes: []changeRecord{mismatched}},
			want: logicalChangeJSON{Settings: allowAutoMerge, Result: "failed", Reason: "desired_state_mismatched"},
		},
		{
			name:   "change of a stopped repository is blocked by the preceding repository",
			record: repositoryRecord{target: target, changes: []changeRecord{{change: single}}},
			want:   logicalChangeJSON{Settings: allowAutoMerge, Result: "not_attempted", Reason: "preceding_repository_not_completed"},
		},
		{
			name:   "change of two settings lists them in the order of the change plan",
			record: repositoryRecord{target: target, changes: []changeRecord{completedRecord(toSelectedChange())}},
			want: logicalChangeJSON{
				Settings: []jsonoutput.Identifier{
					jsonoutput.IdentifierOf(setting.RepositorySettingUnit(setting.AllowedActions)), jsonoutput.IdentifierOf(setting.RepositorySettingUnit(setting.SelectedActions)),
				},
				Result: "completed",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := logicalChangeJSONOf(tc.record, tc.index); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("logicalChangeJSONOf() = %+v, want %+v", got, tc.want)
			}
		})
	}

	t.Run("failed request of no known kind panics", func(t *testing.T) {
		record := changeRecord{change: single, operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: errors.New("update owner/repo: broken")})}}
		defer func() {
			if recover() == nil {
				t.Error("logicalChangeJSONOf() did not panic")
			}
		}()
		logicalChangeJSONOf(repositoryRecord{target: target, changes: []changeRecord{record}}, 0)
	})
}

// TestExecutedRepositories は、変更計画の JSON 表現に、対象リポジトリごとの変更結果を同じ並びで足すことを確かめる。
// 組み立てが reco の不具合で止まった対象リポジトリだけを not_determined にし、ほかの対象リポジトリは出し切る。
//
//trace:checks FR-013
func TestExecutedRepositories(t *testing.T) {
	single := allowAutoMergeChange()
	rejected := changeRecord{change: single, operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: fmt.Errorf("update: %w", observation.ErrForbidden)})}}
	// 更新操作が成功したのに期待状態を確かめていない記録は、完了でないのに完了を妨げた事実がなく、実行が作らない
	broken := completedRecord(single)
	broken.confirmation = desiredStateConfirmation{}
	plans := func(names ...string) []changeplanjson.RepositoryPlan {
		plans := make([]changeplanjson.RepositoryPlan, len(names))
		for i, name := range names {
			plans[i] = changeplanjson.RepositoryPlan{Name: name}
		}
		return plans
	}
	record := func(name string, changes ...changeRecord) repositoryRecord {
		return repositoryRecord{target: mustReference(t, name), changes: changes}
	}

	t.Run("each repository has its result word and the logical changes in the same order as the plans", func(t *testing.T) {
		records := []repositoryRecord{
			record("owner/first", completedRecord(single)),
			record("owner/second"),
			record("owner/third", rejected),
			record("owner/fourth", changeRecord{change: single}),
		}

		got, err := executedRepositories(plans("owner/first", "owner/second", "owner/third", "owner/fourth"), records)

		if err != nil {
			t.Fatalf("executedRepositories() error = %v", err)
		}
		want := []struct {
			name    string
			result  string
			changes int
		}{{"owner/first", "completed", 1}, {"owner/second", "no_change_needed", 0}, {"owner/third", "not_completed", 1}, {"owner/fourth", "not_attempted", 1}}
		if len(got) != len(want) {
			t.Fatalf("got %d repositories, want %d", len(got), len(want))
		}
		for i, w := range want {
			if got[i].Name != w.name || got[i].Result != w.result || len(got[i].LogicalChanges) != w.changes {
				t.Errorf("repository %d = %s %s with %d changes, want %s %s with %d", i, got[i].Name, got[i].Result, len(got[i].LogicalChanges), w.name, w.result, w.changes)
			}
		}
		if got[1].LogicalChanges == nil {
			t.Error("got nil logical changes for no change needed, want an empty slice written as []")
		}
	})

	t.Run("repository whose result cannot be built is not_determined without logical changes and the others are kept", func(t *testing.T) {
		records := []repositoryRecord{record("owner/first", broken), record("owner/second", changeRecord{change: single})}

		got, err := executedRepositories(plans("owner/first", "owner/second"), records)

		if err == nil {
			t.Error("executedRepositories() error = nil, want the internal error")
		}
		if got[0].Result != "not_determined" || got[0].LogicalChanges != nil {
			t.Errorf("got first %s with %v, want not_determined without logical changes", got[0].Result, got[0].LogicalChanges)
		}
		if got[1].Result != "not_attempted" || len(got[1].LogicalChanges) != 1 {
			t.Errorf("got second %s with %v, want not_attempted with one logical change", got[1].Result, got[1].LogicalChanges)
		}
	})
}

// TestResultAfterExecution は、承認のあとの結果の status を、返す error そのものから決めることを確かめる。
// 組み立ての内部エラーも返す error に含め、succeeded と書いたあとにエラー終了する経路を作らない。
//
//trace:checks FR-013 FR-014
func TestResultAfterExecution(t *testing.T) {
	approval := approvalJSON{Method: "automatic", Result: "approved"}
	broken := completedRecord(allowAutoMergeChange())
	broken.confirmation = desiredStateConfirmation{}
	cases := []struct {
		name       string
		record     changeRecord
		wantStatus jsonoutput.Status
		// wantErr は、返す error が含むべき文。空なら nil を返す。
		wantErr string
	}{
		{name: "all completed is succeeded without an error", record: completedRecord(allowAutoMergeChange()), wantStatus: jsonoutput.StatusSucceeded},
		{
			name: "a change not completed is not_completed with its error",
			record: changeRecord{
				change:     allowAutoMergeChange(),
				operations: []operationRecord{startedFailing(github.UpdateRejected, executionFailure{err: fmt.Errorf("update owner/repo: %w", observation.ErrForbidden)})},
			},
			wantStatus: jsonoutput.StatusNotCompleted, wantErr: "change general.allow_auto_merge failed",
		},
		{name: "a result that cannot be built is not_completed with the internal error", record: broken, wantStatus: jsonoutput.StatusNotCompleted, wantErr: "build the change result of owner/repo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			records := []repositoryRecord{{target: mustReference(t, "owner/repo"), changes: []changeRecord{tc.record}}}

			got, err := resultAfterExecution(approval, []changeplanjson.RepositoryPlan{{Name: "owner/repo"}}, records)

			if got.Status != tc.wantStatus || got.Approval != approval || len(got.Repositories) != 1 {
				t.Errorf("got status %q approval %+v with %d repositories, want %q %+v with 1", got.Status, got.Approval, len(got.Repositories), tc.wantStatus, approval)
			}
			if tc.wantErr == "" {
				if err != nil {
					t.Errorf("resultAfterExecution() error = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("resultAfterExecution() error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

// TestResultAfterExecution_Written は、承認のあとの結果を JSON にしたとき、変更不要の対象リポジトリは logical_changes を [] で持ち、
// 組み立てられなかった対象リポジトリは logical_changes を持たず、全体が厳しい読み方のスキーマに適合することを確かめる。
//
//trace:checks FR-013 FR-014 QR-002
func TestResultAfterExecution_Written(t *testing.T) {
	broken := completedRecord(allowAutoMergeChange())
	broken.confirmation = desiredStateConfirmation{}
	records := []repositoryRecord{
		{target: mustReference(t, "owner/first"), changes: []changeRecord{completedRecord(allowAutoMergeChange())}},
		{target: mustReference(t, "owner/second")},
		{target: mustReference(t, "owner/third"), changes: []changeRecord{broken}},
	}
	plans := []changeplanjson.RepositoryPlan{{Name: "owner/first"}, {Name: "owner/second"}, {Name: "owner/third"}}
	result, _ := resultAfterExecution(approvalJSON{Method: "automatic", Result: "approved"}, plans, records)
	var out bytes.Buffer
	if err := jsonoutput.Write(&out, result); err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("decode %s: %v", out.String(), err)
	}
	// 変更予定の表現は changeplanjson が作るため、計画を持たない要素に [] を補ってからスキーマで読む
	repositories := got["repositories"].([]any)
	for _, r := range repositories {
		r.(map[string]any)["changes"] = []any{}
	}
	if err := jsonoutputtest.Strict(t, schemaPath, nil).Validate(any(got)); err != nil {
		t.Errorf("the result does not conform to the schema: %v", err)
	}
	if changes, ok := repositories[1].(map[string]any)["logical_changes"]; !ok || !reflect.DeepEqual(changes, []any{}) {
		t.Errorf("got logical_changes %v (present %v) of no change needed, want []", changes, ok)
	}
	if changes, ok := repositories[2].(map[string]any)["logical_changes"]; ok {
		t.Errorf("got logical_changes %v of not_determined, want none", changes)
	}
}
