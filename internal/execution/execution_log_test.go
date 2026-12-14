package execution

import (
	"bytes"
	"context"
	"reflect"
	"testing"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/setting"
)

// TestExecutionLog_PreconditionChecked は、変更前提の確認の行が、変更の実行の設計の行の形で、確認結果と打ち切った理由を語で示し、
// 関係する現在値の変化のときだけ変化した管理設定を、中断のときだけ中断を示すことを確かめる。
// 宣言したブランチの不在は、値であるブランチの名前を示さない。
//
//trace:checks FR-010 QR-001
func TestExecutionLog_PreconditionChecked(t *testing.T) {
	const branchMarker = "marker-branch-4e8a"
	allowAutoMerge := setting.RepositorySettingUnit(setting.AllowAutoMerge).String()
	common := func(outcome, next string) map[string]any {
		return map[string]any{
			"level": "DEBUG", "msg": "precondition check", "repository": "owner/repo", "settings": []any{allowAutoMerge},
			"operation": float64(2), "attempt": float64(3), "outcome": outcome, "reobservation": next,
		}
	}
	with := func(record map[string]any, key string, value any) map[string]any {
		record[key] = value
		return record
	}
	cases := []struct {
		name  string
		check PreconditionCheck
		next  reobservation
		want  map[string]any
	}{
		{name: "held shows the outcome and why re-observation stopped", check: HeldPrecondition(), next: stopConfirmed, want: common("held", "confirmed")},
		{name: "identity mismatch shows its word", check: IdentityMismatchedPrecondition(), next: stopNotExplainedByDelay, want: common("identity_mismatch", "not_explained_by_delay")},
		{
			name: "current value change shows the changed setting", check: ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions)), next: stopLimitReached,
			want: with(common("current_value_changed", "limit_reached"), "changed_setting", setting.RepositorySettingUnit(setting.AllowedActions).String()),
		},
		{name: "declared branch absence shows no branch name", check: DeclaredBranchAbsentPrecondition(branchMarker), next: stopNotExplainedByDelay, want: common("declared_branch_absent", "not_explained_by_delay")},
		{name: "a precondition about to be read again shows re-observation", check: ChangedPrecondition(setting.RepositorySettingUnit(setting.AllowedActions)), next: reobserveAfterDelay,
			want: with(common("current_value_changed", "reobserve"), "changed_setting", setting.RepositorySettingUnit(setting.AllowedActions).String())},
		{name: "unconfirmed by a failed read shows no interruption", check: UnconfirmedPrecondition(OperationFailure{err: observation.ErrUnexpectedResponse}), next: stopNotObserved, want: common("unconfirmed", "not_observed")},
		{
			name: "unconfirmed by an interruption shows the interruption", check: UnconfirmedPrecondition(OperationFailure{err: context.Canceled, interrupted: true}), next: stopNotObserved,
			want: with(common("unconfirmed", "not_observed"), "interrupted", true),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer

			executionLog{logger: newDebugLogger(&out)}.preconditionChecked(context.Background(), newRepositoryPlan(t).Target, allowAutoMergeChange(), 1, 3, tc.check, tc.next)

			records := decodeLogLines(t, &out)
			if len(records) != 1 {
				t.Fatalf("got %d log lines, want 1: %s", len(records), out.String())
			}
			delete(records[0], "time")
			if !reflect.DeepEqual(records[0], tc.want) {
				t.Errorf("got %v, want %v", records[0], tc.want)
			}
			if bytes.Contains(out.Bytes(), []byte(branchMarker)) {
				t.Errorf("got a log line containing the branch name %q, want none", branchMarker)
			}
		})
	}
}

// TestExecutionLog_UpdateFinished は、更新操作の結果の行が、何番目の更新操作か (1始まり) と更新操作の結果を語で示し、中断のときだけ中断を示すことを確かめる。
//
//trace:checks FR-010
func TestExecutionLog_UpdateFinished(t *testing.T) {
	allowAutoMerge := setting.RepositorySettingUnit(setting.AllowAutoMerge).String()
	common := func(outcome string) map[string]any {
		return map[string]any{"level": "DEBUG", "msg": "update result", "repository": "owner/repo", "settings": []any{allowAutoMerge}, "operation": float64(1), "outcome": outcome}
	}
	interrupted := common("unknown")
	interrupted["interrupted"] = true
	cases := []struct {
		name    string
		outcome github.UpdateOutcome
		failure OperationFailure
		want    map[string]any
	}{
		{name: "succeeded", outcome: github.UpdateSucceeded, want: common("succeeded")},
		{name: "rejected", outcome: github.UpdateRejected, failure: OperationFailure{err: observation.ErrForbidden}, want: common("rejected")},
		{name: "unknown without an interruption", outcome: github.UpdateUnknown, failure: OperationFailure{err: observation.ErrCommunicationFailure}, want: common("unknown")},
		{name: "unknown by an interruption shows the interruption", outcome: github.UpdateUnknown, failure: OperationFailure{err: context.Canceled, interrupted: true}, want: interrupted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer

			executionLog{logger: newDebugLogger(&out)}.updateFinished(context.Background(), newRepositoryPlan(t).Target, allowAutoMergeChange(), 0, tc.outcome, tc.failure)

			records := decodeLogLines(t, &out)
			if len(records) != 1 {
				t.Fatalf("got %d log lines, want 1: %s", len(records), out.String())
			}
			delete(records[0], "time")
			if !reflect.DeepEqual(records[0], tc.want) {
				t.Errorf("got %v, want %v", records[0], tc.want)
			}
		})
	}
}

// TestExecutionLog_DesiredStateChecked は、期待状態の確認の行が、確認結果と打ち切った理由を語で示し、
// 不一致のときだけ一致しなかった管理設定を、観測不能のときだけ観測不能だった管理設定を、中断のときだけ中断を示すことを確かめる。
// どの区別でも、期待値と観測値は示さない。
//
//trace:checks FR-012 QR-001
func TestExecutionLog_DesiredStateChecked(t *testing.T) {
	const valueMarker = "marker-value-7d21"
	allowAutoMerge := setting.RepositorySettingUnit(setting.AllowAutoMerge).String()
	common := func(outcome, next string) map[string]any {
		return map[string]any{
			"level": "DEBUG", "msg": "desired state confirmation", "repository": "owner/repo", "settings": []any{allowAutoMerge},
			"attempt": float64(6), "outcome": outcome, "reobservation": next,
		}
	}
	with := func(record map[string]any, key string, value any) map[string]any {
		record[key] = value
		return record
	}
	description := setting.RepositorySettingUnit(setting.Description)
	cases := []struct {
		name         string
		confirmation DesiredStateConfirmation
		next         reobservation
		want         map[string]any
	}{
		{name: "matched", confirmation: ConfirmationMatched(), next: stopConfirmed, want: common("matched", "confirmed")},
		{
			name: "mismatched shows the mismatched settings", confirmation: ConfirmationMismatched([]MismatchedSetting{{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: setting.BoolValue(false)}}), next: stopLimitReached,
			want: with(common("mismatched", "limit_reached"), "mismatched_settings", []any{allowAutoMerge}),
		},
		{name: "mismatched on a single observation", confirmation: ConfirmationMismatched([]MismatchedSetting{{Unit: setting.RepositorySettingUnit(setting.AllowAutoMerge), Observed: setting.BoolValue(false)}}), next: stopSingleObservation,
			want: with(common("mismatched", "single_observation"), "mismatched_settings", []any{allowAutoMerge})},
		{name: "identity mismatch", confirmation: ConfirmationIdentityMismatch(), next: stopNotExplainedByDelay, want: common("identity_mismatch", "not_explained_by_delay")},
		{
			name:         "unavailable shows the unavailable setting without the desired value",
			confirmation: ConfirmationUnavailable(description, observation.UnverifiableUnknownValue, setting.FreeFormValue(valueMarker)), next: stopNotExplainedByDelay,
			want: with(common("unavailable", "not_explained_by_delay"), "unavailable_setting", description.String()),
		},
		{name: "observation failure shows no interruption", confirmation: ConfirmationObservationFailed(OperationFailure{err: observation.ErrUnexpectedResponse}), next: stopNotObserved, want: common("observation_failed", "not_observed")},
		{
			name: "observation failure by an interruption shows the interruption", confirmation: ConfirmationObservationFailed(OperationFailure{err: context.Canceled, interrupted: true}), next: stopNotObserved,
			want: with(common("observation_failed", "not_observed"), "interrupted", true),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer

			executionLog{logger: newDebugLogger(&out)}.desiredStateChecked(context.Background(), newRepositoryPlan(t).Target, allowAutoMergeChange(), 6, tc.confirmation, tc.next)

			records := decodeLogLines(t, &out)
			if len(records) != 1 {
				t.Fatalf("got %d log lines, want 1: %s", len(records), out.String())
			}
			delete(records[0], "time")
			if !reflect.DeepEqual(records[0], tc.want) {
				t.Errorf("got %v, want %v", records[0], tc.want)
			}
			if bytes.Contains(out.Bytes(), []byte(valueMarker)) {
				t.Errorf("got a log line containing the value %q, want none", valueMarker)
			}
		})
	}
}

// TestExecutionLogWords は、語の対応に載っていない値で止まり、既定の語で埋めないことを確かめる。
// 載っている値の語は、行の形のテストが確かめる。
func TestExecutionLogWords(t *testing.T) {
	cases := []struct {
		name string
		word func()
	}{
		{name: "undefined precondition outcome", word: func() { preconditionOutcomeWord(PreconditionOutcome(-1)) }},
		{name: "undefined update outcome", word: func() { updateOutcomeWord(github.UpdateOutcome(-1)) }},
		{name: "undefined confirmation outcome", word: func() { confirmationOutcomeWord(ConfirmationOutcome(-1)) }},
		{name: "undefined reobservation", word: func() { reobservationWord(reobservation(0)) }},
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
	// 確かめていない値 (ゼロ値) にも語を与え、止まらない
	if got := preconditionOutcomeWord(PreconditionNotChecked); got != "not_checked" {
		t.Errorf("preconditionOutcomeWord(PreconditionNotChecked) = %q, want not_checked", got)
	}
	if got := confirmationOutcomeWord(DesiredStateNotChecked); got != "not_checked" {
		t.Errorf("confirmationOutcomeWord(DesiredStateNotChecked) = %q, want not_checked", got)
	}
}
