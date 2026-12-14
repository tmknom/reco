package executionview

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/tmknom/reco/internal/approval"
	"github.com/tmknom/reco/internal/execution"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/jsonoutputtest"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/present/changeplanview"
	"github.com/tmknom/reco/internal/present/jsonresult"
	"github.com/tmknom/reco/internal/present/observationview"
	"github.com/tmknom/reco/internal/setting"
)

// TestWords は、列挙の値ごとの JSON の語が、JSON 表示仕様の語であることを確かめる。
func TestWords(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{name: "interactive approval", got: ApprovalMethodWord(approval.Interactive), want: "interactive"},
		{name: "automatic approval", got: ApprovalMethodWord(approval.Automatic), want: "automatic"},
		{name: "approved", got: approvalResultWord(approval.Approved), want: "approved"},
		{name: "not approved", got: approvalResultWord(approval.NotApproved), want: "not_approved"},
		{name: "not requested", got: approvalResultWord(approval.NotRequested), want: "not_requested"},
		{name: "declined", got: notApprovedReasonWord(approval.Declined), want: "declined"},
		{name: "terminal unavailable", got: notApprovedReasonWord(approval.TerminalUnavailable), want: "terminal_unavailable"},
		{name: "interrupted approval", got: notApprovedReasonWord(approval.Interrupted), want: "interrupted"},
		{name: "no change needed repository", got: repositoryResultWord(execution.RepositoryNoChangeNeeded), want: "no_change_needed"},
		{name: "completed repository", got: repositoryResultWord(execution.RepositoryCompleted), want: "completed"},
		{name: "not completed repository", got: repositoryResultWord(execution.RepositoryNotCompleted), want: "not_completed"},
		{name: "stopped repository", got: repositoryResultWord(execution.RepositoryStopped), want: "not_attempted"},
		{name: "completed change", got: changeResultWord(execution.ChangeCompleted), want: "completed"},
		{name: "failed change", got: changeResultWord(execution.ChangeFailed), want: "failed"},
		{name: "not attempted change", got: changeResultWord(execution.ChangeNotAttempted), want: "not_attempted"},
		{name: "preceding change", got: blockingReasonWord(execution.BlockingPrecedingChangeNotCompleted), want: "preceding_change_not_completed"},
		{name: "preceding repository", got: blockingReasonWord(execution.BlockingPrecedingRepositoryNotCompleted), want: "preceding_repository_not_completed"},
		{name: "identity mismatch", got: blockingReasonWord(execution.BlockingIdentityMismatch), want: "identity_mismatch"},
		{name: "current value changed", got: blockingReasonWord(execution.BlockingCurrentValueChanged), want: "current_value_changed"},
		{name: "observation failed", got: blockingReasonWord(execution.BlockingObservationFailed), want: "observation_failed"},
		{name: "update rejected", got: blockingReasonWord(execution.BlockingUpdateRejected), want: "update_rejected"},
		{name: "update outcome unknown", got: blockingReasonWord(execution.BlockingUpdateOutcomeUnknown), want: "update_outcome_unknown"},
		{name: "desired state mismatched", got: blockingReasonWord(execution.BlockingDesiredStateMismatched), want: "desired_state_mismatched"},
		{name: "desired state not in effect", got: blockingReasonWord(execution.BlockingDesiredStateNotInEffect), want: "desired_state_not_in_effect"},
		{name: "desired state not confirmed", got: blockingReasonWord(execution.BlockingDesiredStateNotConfirmed), want: "desired_state_not_confirmed"},
		{name: "unexpected change", got: blockingReasonWord(execution.BlockingUnexpectedChange), want: "unexpected_change"},
		{name: "interrupted change", got: blockingReasonWord(execution.BlockingInterrupted), want: "interrupted"},
		{name: "internal error", got: blockingReasonWord(execution.BlockingInternalError), want: "internal_error"},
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
		{name: "approval method", word: func() { ApprovalMethodWord(approval.Method(len(approvalMethods) + 1)) }},
		{name: "approval result", word: func() { approvalResultWord(approval.Result(len(approvalResults) + 1)) }},
		{name: "not approved reason", word: func() { notApprovedReasonWord(approval.NotApprovedReason(len(notApprovedReasons) + 1)) }},
		{name: "repository result", word: func() {
			repositoryResultWord(execution.RepositoryResult(len(execution.RepositoryResults()) + 1))
		}},
		{name: "change result", word: func() { changeResultWord(execution.ChangeResult(len(execution.ChangeResults()))) }},
		{name: "blocking event", word: func() {
			blockingReasonWord(execution.BlockingEventKind(len(execution.BlockingEventKinds()) + 1))
		}},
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

func TestApprovalOf(t *testing.T) {
	cases := []struct {
		name   string
		result approval.Result
		reason approval.NotApprovedReason
		want   [3]string
	}{
		{name: "approved has no reason", result: approval.Approved, want: [3]string{"automatic", "approved", ""}},
		{name: "not requested has no reason", result: approval.NotRequested, want: [3]string{"automatic", "not_requested", ""}},
		{name: "not approved has its reason", result: approval.NotApproved, reason: approval.TerminalUnavailable, want: [3]string{"automatic", "not_approved", "terminal_unavailable"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ApprovalOf("automatic", tc.result, tc.reason)
			if fields := [3]string{got.Method, got.Result, got.Reason}; fields != tc.want {
				t.Errorf("ApprovalOf() = %v, want %v", fields, tc.want)
			}
		})
	}
}

// TestStatusBeforeExecution は、承認が成立しなかった実行の status を、承認の結果から決めることを確かめる。
// 求めなかった結果は、適用不能な変更予定があったときに限り not_applicable である。
func TestStatusBeforeExecution(t *testing.T) {
	cases := []struct {
		name          string
		result        approval.Result
		notApplicable bool
		want          jsonresult.Status
	}{
		{name: "not requested without changes that are not applicable is succeeded", result: approval.NotRequested, want: jsonresult.StatusSucceeded},
		{name: "not requested with changes that are not applicable is not_applicable", result: approval.NotRequested, notApplicable: true, want: jsonresult.StatusNotApplicable},
		{name: "not approved is not_approved", result: approval.NotApproved, want: jsonresult.StatusNotApproved},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := statusBeforeExecution(tc.result, tc.notApplicable); got != tc.want {
				t.Errorf("statusBeforeExecution() = %q, want %q", got, tc.want)
			}
		})
	}

	for _, result := range []approval.Result{approval.Approved, 0} {
		t.Run(fmt.Sprintf("result %d without a status before execution panics", result), func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("statusBeforeExecution() did not panic")
				}
			}()
			statusBeforeExecution(result, false)
		})
	}
}

// TestResultBeforeExecution は、承認が成立しなかった結果が、承認の結果から決めた status と承認の表現と、変更結果を持たない変更計画の表現を持つことを確かめる。
//
//trace:checks FR-014
func TestResultBeforeExecution(t *testing.T) {
	got := ResultBeforeExecution("interactive", approval.NotApproved, approval.Declined, false, []changeplanview.RepositoryPlan{{Name: "owner/repo"}})

	want := Approval{Method: "interactive", Result: "not_approved", Reason: "declined"}
	if got.Status != jsonresult.StatusNotApproved || got.Approval != want {
		t.Errorf("got status %q approval %+v, want %q %+v", got.Status, got.Approval, jsonresult.StatusNotApproved, want)
	}
	if len(got.Repositories) != 1 || got.Repositories[0].Name != "owner/repo" || got.Repositories[0].Result != "" || got.Repositories[0].LogicalChanges != nil {
		t.Errorf("got repositories %+v, want owner/repo without a change result", got.Repositories)
	}
}

// TestLogicalChangeJSONOf は、論理的な設定変更の結果を、変更結果と完了を妨げた最初の出来事から導くことを確かめる。
// cause は、出来事が GitHub への要求の失敗を伴うときだけ、その失敗から導く。
//
//trace:checks FR-013
func TestLogicalChangeJSONOf(t *testing.T) {
	single := allowAutoMergeChange()
	allowAutoMerge := []observationview.Identifier{observationview.IdentifierOf(setting.RepositorySettingUnit(setting.AllowAutoMerge))}
	errForbidden := fmt.Errorf("update owner/repo: %w", &github.UpdateRejection{Status: http.StatusForbidden, Err: observation.ErrForbidden})
	rejected := recordOf(single, startedFailing(github.UpdateRejected, failureOf(errForbidden)))
	mismatched := mismatchedRecord(single, setting.BoolValue(false), started(github.UpdateSucceeded))
	target := mustReference(t, "owner/repo")

	cases := []struct {
		name   string
		record execution.RepositoryRecord
		index  int
		want   logicalChangeJSON
	}{
		{
			name: "completed change has neither a reason nor a cause", record: repositoryOf(target, completedRecord(single)),
			want: logicalChangeJSON{Settings: allowAutoMerge, Result: "completed"},
		},
		{
			name: "rejected update has the cause of the failed request", record: repositoryOf(target, rejected),
			want: logicalChangeJSON{Settings: allowAutoMerge, Result: "failed", Reason: "update_rejected", Cause: jsonresult.CauseForbidden},
		},
		{
			name: "mismatched desired state has no cause", record: repositoryOf(target, mismatched),
			want: logicalChangeJSON{Settings: allowAutoMerge, Result: "failed", Reason: "desired_state_mismatched"},
		},
		{
			name:   "change of a stopped repository is blocked by the preceding repository",
			record: repositoryOf(target, stoppedRecord(single)),
			want:   logicalChangeJSON{Settings: allowAutoMerge, Result: "not_attempted", Reason: "preceding_repository_not_completed"},
		},
		{
			name:   "change of two settings lists them in the order of the change plan",
			record: repositoryOf(target, completedRecord(toSelectedChange())),
			want: logicalChangeJSON{
				Settings: []observationview.Identifier{
					observationview.IdentifierOf(setting.RepositorySettingUnit(setting.AllowedActions)), observationview.IdentifierOf(setting.RepositorySettingUnit(setting.SelectedActions)),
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
		// 拒否の記録は応答のステータスを持つため、失敗の種類だけを欠いた形にする
		record := recordOf(single, startedFailing(github.UpdateRejected, failureOf(&github.UpdateRejection{Status: http.StatusBadRequest, Err: errors.New("update owner/repo: broken")})))
		defer func() {
			if recover() == nil {
				t.Error("logicalChangeJSONOf() did not panic")
			}
		}()
		logicalChangeJSONOf(repositoryOf(target, record), 0)
	})
}

// TestExecutedRepositories は、変更計画の JSON 表現に、対象リポジトリごとの変更結果を同じ並びで足すことを確かめる。
// 組み立てが reco の不具合で止まった対象リポジトリだけを not_determined にし、ほかの対象リポジトリは出し切る。
//
//trace:checks FR-013
func TestExecutedRepositories(t *testing.T) {
	single := allowAutoMergeChange()
	rejected := recordOf(single, rejectedWith(http.StatusForbidden, observation.ErrForbidden))
	// 更新操作が成功したのに期待状態を確かめていない記録は、完了でないのに完了を妨げた事実がなく、実行が作らない
	broken := uncheckedRecord(single)
	plans := func(names ...string) []changeplanview.RepositoryPlan {
		plans := make([]changeplanview.RepositoryPlan, len(names))
		for i, name := range names {
			plans[i] = changeplanview.RepositoryPlan{Name: name}
		}
		return plans
	}
	record := func(name string, changes ...execution.ChangeRecord) execution.RepositoryRecord {
		return repositoryOf(mustReference(t, name), changes...)
	}

	t.Run("each repository has its result word and the logical changes in the same order as the plans", func(t *testing.T) {
		records := []execution.RepositoryRecord{
			record("owner/first", completedRecord(single)),
			record("owner/second"),
			record("owner/third", rejected),
			record("owner/fourth", stoppedRecord(single)),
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
		records := []execution.RepositoryRecord{record("owner/first", broken), record("owner/second", stoppedRecord(single))}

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
	approved := ApprovalOf("automatic", approval.Approved, 0)
	broken := uncheckedRecord(allowAutoMergeChange())
	cases := []struct {
		name       string
		record     execution.ChangeRecord
		wantStatus jsonresult.Status
		// wantErr は、返す error が含むべき文。空なら nil を返す。
		wantErr string
	}{
		{name: "all completed is succeeded without an error", record: completedRecord(allowAutoMergeChange()), wantStatus: jsonresult.StatusSucceeded},
		{
			name:       "a change not completed is not_completed with its error",
			record:     recordOf(allowAutoMergeChange(), rejectedWith(http.StatusForbidden, observation.ErrForbidden)),
			wantStatus: jsonresult.StatusNotCompleted, wantErr: "change general.allow_auto_merge failed",
		},
		{name: "a result that cannot be built is not_completed with the internal error", record: broken, wantStatus: jsonresult.StatusNotCompleted, wantErr: "build the change result of owner/repo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			records := []execution.RepositoryRecord{repositoryOf(mustReference(t, "owner/repo"), tc.record)}

			got, err := ResultAfterExecution(approved, []changeplanview.RepositoryPlan{{Name: "owner/repo"}}, records)

			if got.Status != tc.wantStatus || got.Approval != approved || len(got.Repositories) != 1 {
				t.Errorf("got status %q approval %+v with %d repositories, want %q %+v with 1", got.Status, got.Approval, len(got.Repositories), tc.wantStatus, approved)
			}
			if tc.wantErr == "" {
				if err != nil {
					t.Errorf("ResultAfterExecution() error = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("ResultAfterExecution() error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

// TestResultAfterExecution_Written は、承認のあとの結果を JSON にしたとき、変更不要の対象リポジトリは logical_changes を [] で持ち、
// 組み立てられなかった対象リポジトリは logical_changes を持たず、全体が厳しい読み方のスキーマに適合することを確かめる。
//
//trace:checks FR-013 FR-014 QR-002
func TestResultAfterExecution_Written(t *testing.T) {
	broken := uncheckedRecord(allowAutoMergeChange())
	records := []execution.RepositoryRecord{
		repositoryOf(mustReference(t, "owner/first"), completedRecord(allowAutoMergeChange())),
		repositoryOf(mustReference(t, "owner/second")),
		repositoryOf(mustReference(t, "owner/third"), broken),
	}
	plans := []changeplanview.RepositoryPlan{{Name: "owner/first"}, {Name: "owner/second"}, {Name: "owner/third"}}
	result, _ := ResultAfterExecution(ApprovalOf("automatic", approval.Approved, 0), plans, records)
	var out bytes.Buffer
	if err := jsonresult.Write(&out, result); err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("decode %s: %v", out.String(), err)
	}
	// 変更予定の表現は changeplanview が作るため、計画を持たない要素に [] を補ってからスキーマで読む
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
