package apply

import (
	"errors"
	"fmt"
	"io"

	"github.com/tmknom/reco/internal/changeplanjson"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/jsonoutput"
)

// applyResult は、apply の機械可読な結果。
type applyResult struct {
	jsonoutput.ResultHeader
	Approval     approvalJSON     `json:"approval"`
	Repositories []repositoryJSON `json:"repositories"`
}

// approvalJSON は、承認の JSON 表現。
type approvalJSON struct {
	Method string `json:"method"`
	Result string `json:"result"`
	// Reason は、承認が成立しなかったときだけ持つ。
	Reason string `json:"reason,omitempty"`
}

// repositoryJSON は、一つの対象リポジトリの変更予定と、承認が成立したときの変更結果の JSON 表現。
type repositoryJSON struct {
	changeplanjson.RepositoryPlan
	// Result と LogicalChanges は、承認が成立したときだけ持つ。
	Result string `json:"result,omitempty"`
	// LogicalChanges は、変更結果を組み立てられなかった対象リポジトリでは nil で、出さない。変更不要では長さ 0 で、[] で出す。
	LogicalChanges []logicalChangeJSON `json:"logical_changes,omitzero"`
}

// logicalChangeJSON は、一つの論理的な設定変更の結果の JSON 表現。
type logicalChangeJSON struct {
	Settings []jsonoutput.Identifier `json:"settings"`
	Result   string                  `json:"result"`
	Reason   string                  `json:"reason,omitempty"`
	Cause    jsonoutput.Cause        `json:"cause,omitempty"`
}

// resultNotDetermined は、reco の不具合で変更結果を組み立てられなかった対象リポジトリの result の語。
const resultNotDetermined = "not_determined"

// approvalJSONOf は、承認方法の語 method と承認の結果 a の JSON 表現を返す。
func approvalJSONOf(method string, a approvalRecord) approvalJSON {
	approval := approvalJSON{Method: method, Result: approvalResultWord(a.result)}
	if a.result == approvalNotApproved {
		approval.Reason = notApprovedReasonWord(a.reason)
	}
	return approval
}

// statusBeforeExecution は、承認が成立しなかった実行の status を返す。
// 求めなかった結果が更新を開始しなかったことを示す error を持つのは、適用不能な変更予定があったときに限る。
func statusBeforeExecution(a approvalRecord) jsonoutput.Status {
	switch a.result {
	case approvalNotRequested:
		if a.err != nil {
			return jsonoutput.StatusNotApplicable
		}
		return jsonoutput.StatusSucceeded
	case approvalNotApproved:
		return jsonoutput.StatusNotApproved
	case approvalApproved:
		return invariant.Violated[jsonoutput.Status]("apply: the status before execution was asked for an approved change plan")
	}
	return invariant.UnhandledCase[jsonoutput.Status](a.result)
}

// resultAfterExecution は、承認が成立して実行した結果を、承認の JSON 表現 approval、変更計画の JSON 表現 plans、実行の記録 records から組み立て、
// 実行と組み立ての error とともに返す。status は返す error から決め、succeeded と書いたあとにエラー終了する経路を作らない。
func resultAfterExecution(approval approvalJSON, plans []changeplanjson.RepositoryPlan, records []repositoryRecord) (applyResult, error) {
	repositories, buildErr := executedRepositories(plans, records)
	err := errors.Join(repositoriesError(records), buildErr)
	status := jsonoutput.StatusSucceeded
	if err != nil {
		status = jsonoutput.StatusNotCompleted
	}
	return applyResult{ResultHeader: jsonoutput.NewResultHeader(status), Approval: approval, Repositories: repositories}, err
}

// plannedRepositories は、変更計画の JSON 表現を、変更結果を持たない対象リポジトリの並びにする。
func plannedRepositories(plans []changeplanjson.RepositoryPlan) []repositoryJSON {
	repositories := make([]repositoryJSON, len(plans))
	for i, plan := range plans {
		repositories[i] = repositoryJSON{RepositoryPlan: plan}
	}
	return repositories
}

// executedRepositories は、変更計画の JSON 表現 plans の各要素に、同じ並びの記録 records から変更結果を足す。
// 対象リポジトリごとの組み立てが reco の不具合で止まったら、その対象リポジトリだけを not_determined にし、
// ほかの対象リポジトリの変更結果は出し切って、内部エラーを error で返す。GitHub に適用した変更を示さずに終わらないため。
func executedRepositories(plans []changeplanjson.RepositoryPlan, records []repositoryRecord) ([]repositoryJSON, error) {
	repositories := plannedRepositories(plans)
	var buildErr error
	for i, r := range records {
		if err := invariant.Catch(func() { repositories[i].Result, repositories[i].LogicalChanges = changeResultsOf(r) }); err != nil {
			repositories[i].Result, repositories[i].LogicalChanges = resultNotDetermined, nil
			buildErr = errors.Join(buildErr, fmt.Errorf("build the change result of %s: %w", r.target, err))
		}
	}
	return repositories, buildErr
}

// changeResultsOf は、対象リポジトリの記録 r の result の語と、論理的な設定変更ごとの結果を実行順に返す。
func changeResultsOf(r repositoryRecord) (string, []logicalChangeJSON) {
	changes := make([]logicalChangeJSON, len(r.changes))
	for i := range r.changes {
		changes[i] = logicalChangeJSONOf(r, i)
	}
	return repositoryResultWord(r.result()), changes
}

// logicalChangeJSONOf は、対象リポジトリの記録 r の i 番目の論理的な設定変更の結果を返す。
// 要求の失敗の種類を示せない出来事を、cause を省いて黙って出さないため、種類を導けなければ止まる。
func logicalChangeJSONOf(r repositoryRecord, i int) logicalChangeJSON {
	record := r.changes[i]
	units := record.change.Units()
	change := logicalChangeJSON{Settings: make([]jsonoutput.Identifier, len(units)), Result: changeResultWord(record.result())}
	for j, unit := range units {
		change.Settings[j] = jsonoutput.IdentifierOf(unit)
	}
	event, blocked := r.firstBlockingEvent(i)
	if !blocked {
		return change
	}
	change.Reason = blockingReasonWord(event.kind)
	if event.requestFailure != nil {
		cause, ok := jsonoutput.CauseOf(event.requestFailure)
		if !ok {
			return invariant.Violated[logicalChangeJSON]("apply: change %s failed a request of no known kind: %v", changeLabel(record.change), event.requestFailure)
		}
		change.Cause = cause
	}
	return change
}

// writeApplyResult は、result を w に書き、実行の error runErr を返す。書けなければ、開始した更新操作の区分 started を添えた書き込みの失敗を足す。
// jsonoutput.Write の error を書き込みの失敗として扱うのは、出力用の型が文字列、整数、真偽値とその構造体とスライスだけで、
// encoding/json が符号化に失敗する型 (浮動小数点数、chan、func、MarshalJSON を持つ型) を持たないため。
func writeApplyResult(w io.Writer, result applyResult, runErr error, started startedUpdates) error {
	if err := jsonoutput.Write(w, result); err != nil {
		return errors.Join(runErr, resultWriteError(err, started))
	}
	return runErr
}

func approvalMethodWord(m ApprovalMethod) string {
	switch m {
	case ApprovalInteractive:
		return "interactive"
	case ApprovalAutomatic:
		return "automatic"
	}
	return invariant.UnhandledCase[string](m)
}

func approvalResultWord(r approvalResult) string {
	switch r {
	case approvalApproved:
		return "approved"
	case approvalNotApproved:
		return "not_approved"
	case approvalNotRequested:
		return "not_requested"
	}
	return invariant.UnhandledCase[string](r)
}

func notApprovedReasonWord(r NotApprovedReason) string {
	switch r {
	case ApprovalDeclined:
		return "declined"
	case ApprovalTerminalUnavailable:
		return "terminal_unavailable"
	case ApprovalInterrupted:
		return "interrupted"
	}
	return invariant.UnhandledCase[string](r)
}

func repositoryResultWord(r repositoryResult) string {
	switch r {
	case repositoryNoChangeNeeded:
		return "no_change_needed"
	case repositoryCompleted:
		return "completed"
	case repositoryNotCompleted:
		return "not_completed"
	case repositoryStopped:
		return "not_attempted"
	}
	return invariant.UnhandledCase[string](r)
}

func changeResultWord(r changeResult) string {
	switch r {
	case completed:
		return "completed"
	case failed:
		return "failed"
	case notAttempted:
		return "not_attempted"
	}
	return invariant.UnhandledCase[string](r)
}

func blockingReasonWord(k blockingEventKind) string {
	switch k {
	case blockingPrecedingChangeNotCompleted:
		return "preceding_change_not_completed"
	case blockingPrecedingRepositoryNotCompleted:
		return "preceding_repository_not_completed"
	case blockingIdentityMismatch:
		return "identity_mismatch"
	case blockingCurrentValueChanged:
		return "current_value_changed"
	case blockingObservationFailed:
		return "observation_failed"
	case blockingUpdateRejected:
		return "update_rejected"
	case blockingUpdateOutcomeUnknown:
		return "update_outcome_unknown"
	case blockingDesiredStateMismatched:
		return "desired_state_mismatched"
	case blockingDesiredStateNotInEffect:
		return "desired_state_not_in_effect"
	case blockingDesiredStateNotConfirmed:
		return "desired_state_not_confirmed"
	case blockingUnexpectedChange:
		return "unexpected_change"
	case blockingInterrupted:
		return "interrupted"
	case blockingInternalError:
		return "internal_error"
	}
	return invariant.UnhandledCase[string](k)
}
