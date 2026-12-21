package executionview

import (
	"errors"
	"fmt"

	"github.com/tmknom/reco/internal/approval"
	"github.com/tmknom/reco/internal/execution"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/present/changeplanview"
	"github.com/tmknom/reco/internal/present/jsonresult"
	"github.com/tmknom/reco/internal/present/observationview"
)

// ApplyResult は、apply の機械可読な結果。
type ApplyResult struct {
	jsonresult.ResultHeader
	Approval     Approval         `json:"approval"`
	Repositories []repositoryJSON `json:"repositories"`
}

// Approval は、承認の JSON 表現。
type Approval struct {
	Method string `json:"method"`
	Result string `json:"result"`
	// Reason は、承認が成立しなかったときだけ持つ。
	Reason string `json:"reason,omitempty"`
}

// repositoryJSON は、一つの対象リポジトリの変更予定と、承認が成立したときの変更結果の JSON 表現。
type repositoryJSON struct {
	changeplanview.RepositoryPlan
	// Result と LogicalChanges は、承認が成立したときだけ持つ。
	Result string `json:"result,omitempty"`
	// LogicalChanges は、変更結果を組み立てられなかった対象リポジトリでは nil で、出さない。変更不要では長さ 0 で、[] で出す。
	LogicalChanges []logicalChangeJSON `json:"logical_changes,omitzero"`
}

// logicalChangeJSON は、一つの論理的な設定変更の結果の JSON 表現。
type logicalChangeJSON struct {
	Settings []observationview.Identifier `json:"settings"`
	Result   string                       `json:"result"`
	Reason   string                       `json:"reason,omitempty"`
	Cause    jsonresult.Cause             `json:"cause,omitempty"`
}

// resultNotDetermined は、reco の不具合で変更結果を組み立てられなかった対象リポジトリの result の語。
const resultNotDetermined = "not_determined"

// approvalMethods、approvalResults、notApprovedReasons は、承認の区別のすべての値。JSON Schema の列挙と食い違えばテストで検出するために使う。
// 語への写像と並べて置き、値を足したときに一覧への足し忘れに気づけるようにする。
var (
	approvalMethods    = []approval.Method{approval.Interactive, approval.Automatic}
	approvalResults    = []approval.Result{approval.NotRequested, approval.Approved, approval.NotApproved}
	notApprovedReasons = []approval.NotApprovedReason{approval.Declined, approval.TerminalUnavailable, approval.Interrupted}
)

// ApprovalOf は、承認方法の語 method と承認の結果 result の JSON 表現を返す。reason は、result が不成立のときだけ読む。
// 承認方法の語は ApprovalMethodWord で、GitHub への最初の要求より前に導いておく。
func ApprovalOf(method string, result approval.Result, reason approval.NotApprovedReason) Approval {
	a := Approval{Method: method, Result: approvalResultWord(result)}
	if result == approval.NotApproved {
		a.Reason = notApprovedReasonWord(reason)
	}
	return a
}

// ResultBeforeExecution は、承認が成立せず実行しなかった apply の結果を、承認方法の語 method、承認の結果 result と得られない形 reason、
// 変更計画の JSON 表現 plans から返す。notApplicable は、変更計画が適用不能な変更予定を持つかで、承認を求めなかった結果の status を決める。
func ResultBeforeExecution(method string, result approval.Result, reason approval.NotApprovedReason, notApplicable bool, plans []changeplanview.RepositoryPlan) ApplyResult {
	return ApplyResult{
		ResultHeader: jsonresult.NewResultHeader(statusBeforeExecution(result, notApplicable)),
		Approval:     ApprovalOf(method, result, reason),
		Repositories: plannedRepositories(plans),
	}
}

// ResultAfterExecution は、承認が成立して実行した結果を、承認の JSON 表現 a、変更計画の JSON 表現 plans、実行の記録 records から組み立て、
// 実行と組み立ての error とともに返す。status は返す error から決め、succeeded と書いたあとにエラー終了する経路を作らない。
// a は、実行より前に ApprovalOf で作っておく。実行のあとに語を導けない不具合で、結果を示せずに止まらないため。
func ResultAfterExecution(a Approval, plans []changeplanview.RepositoryPlan, records []execution.RepositoryRecord) (ApplyResult, error) {
	repositories, buildErr := executedRepositories(plans, records)
	err := errors.Join(RepositoriesError(records), buildErr)
	status := jsonresult.StatusSucceeded
	if err != nil {
		status = jsonresult.StatusNotCompleted
	}
	return ApplyResult{ResultHeader: jsonresult.NewResultHeader(status), Approval: a, Repositories: repositories}, err
}

// statusBeforeExecution は、承認が成立しなかった実行の status を、承認の結果 result から返す。
// 求めなかった結果は、適用不能な変更予定があったとき (notApplicable) に限り not_applicable にする。
func statusBeforeExecution(result approval.Result, notApplicable bool) jsonresult.Status {
	switch result {
	case approval.NotRequested:
		if notApplicable {
			return jsonresult.StatusNotApplicable
		}
		return jsonresult.StatusSucceeded
	case approval.NotApproved:
		return jsonresult.StatusNotApproved
	case approval.Approved:
		return invariant.Violated[jsonresult.Status]("executionview: the status before execution was asked for an approved change plan")
	}
	return invariant.UnhandledCase[jsonresult.Status](result)
}

// plannedRepositories は、変更計画の JSON 表現を、変更結果を持たない対象リポジトリの並びにする。
func plannedRepositories(plans []changeplanview.RepositoryPlan) []repositoryJSON {
	repositories := make([]repositoryJSON, len(plans))
	for i, plan := range plans {
		repositories[i] = repositoryJSON{RepositoryPlan: plan}
	}
	return repositories
}

// executedRepositories は、変更計画の JSON 表現 plans の各要素に、同じ並びの記録 records から変更結果を足す。
// 対象リポジトリごとの組み立てが reco の不具合で止まったら、その対象リポジトリだけを not_determined にし、
// ほかの対象リポジトリの変更結果は出し切って、内部エラーを error で返す。GitHub に適用した変更を示さずに終わらないため。
func executedRepositories(plans []changeplanview.RepositoryPlan, records []execution.RepositoryRecord) ([]repositoryJSON, error) {
	repositories := plannedRepositories(plans)
	var buildErr error
	for i, r := range records {
		if err := invariant.Catch(func() { repositories[i].Result, repositories[i].LogicalChanges = changeResultsOf(r) }); err != nil {
			repositories[i].Result, repositories[i].LogicalChanges = resultNotDetermined, nil
			buildErr = errors.Join(buildErr, fmt.Errorf("build the change result of %s: %w", r.Target(), err))
		}
	}
	return repositories, buildErr
}

// changeResultsOf は、対象リポジトリの記録 r の result の語と、論理的な設定変更ごとの結果を実行順に返す。
func changeResultsOf(r execution.RepositoryRecord) (string, []logicalChangeJSON) {
	changes := make([]logicalChangeJSON, len(r.Changes()))
	for i := range changes {
		changes[i] = logicalChangeJSONOf(r, i)
	}
	return repositoryResultWord(r.Result()), changes
}

// logicalChangeJSONOf は、対象リポジトリの記録 r の i 番目の論理的な設定変更の結果を返す。
// 要求の失敗の種類を示せない出来事を、cause を省いて黙って出さないため、種類を導けなければ止まる。
func logicalChangeJSONOf(r execution.RepositoryRecord, i int) logicalChangeJSON {
	record := r.Changes()[i]
	units := record.Change().Units()
	change := logicalChangeJSON{Settings: make([]observationview.Identifier, len(units)), Result: changeResultWord(record.Result())}
	for j, unit := range units {
		change.Settings[j] = observationview.IdentifierOf(unit)
	}
	event, blocked := r.FirstBlockingEvent(i)
	if !blocked {
		return change
	}
	change.Reason = blockingReasonWord(event.Kind())
	if failure := event.RequestFailure(); failure != nil {
		cause, ok := jsonresult.CauseOf(failure)
		if !ok {
			return invariant.Violated[logicalChangeJSON]("executionview: change %s failed a request of no known kind: %v", changeplanview.LogicalChangeLabel(record.Change().Units()), failure)
		}
		change.Cause = cause
	}
	return change
}

// ApprovalMethodWord は、承認方法 m の JSON の語を返す。
func ApprovalMethodWord(m approval.Method) string {
	switch m {
	case approval.Interactive:
		return "interactive"
	case approval.Automatic:
		return "automatic"
	}
	return invariant.UnhandledCase[string](m)
}

func approvalResultWord(r approval.Result) string {
	switch r {
	case approval.Approved:
		return "approved"
	case approval.NotApproved:
		return "not_approved"
	case approval.NotRequested:
		return "not_requested"
	}
	return invariant.UnhandledCase[string](r)
}

func notApprovedReasonWord(r approval.NotApprovedReason) string {
	switch r {
	case approval.Declined:
		return "declined"
	case approval.TerminalUnavailable:
		return "terminal_unavailable"
	case approval.Interrupted:
		return "interrupted"
	}
	return invariant.UnhandledCase[string](r)
}

func repositoryResultWord(r execution.RepositoryResult) string {
	switch r {
	case execution.RepositoryNoChangeNeeded:
		return "no_change_needed"
	case execution.RepositoryCompleted:
		return "completed"
	case execution.RepositoryNotCompleted:
		return "not_completed"
	case execution.RepositoryStopped:
		return "not_attempted"
	}
	return invariant.UnhandledCase[string](r)
}

func changeResultWord(r execution.ChangeResult) string {
	switch r {
	case execution.ChangeCompleted:
		return "completed"
	case execution.ChangeFailed:
		return "failed"
	case execution.ChangeNotAttempted:
		return "not_attempted"
	}
	return invariant.UnhandledCase[string](r)
}

func blockingReasonWord(k execution.BlockingEventKind) string {
	switch k {
	case execution.BlockingPrecedingChangeNotCompleted:
		return "preceding_change_not_completed"
	case execution.BlockingPrecedingRepositoryNotCompleted:
		return "preceding_repository_not_completed"
	case execution.BlockingIdentityMismatch:
		return "identity_mismatch"
	case execution.BlockingCurrentValueChanged:
		return "current_value_changed"
	case execution.BlockingObservationFailed:
		return "observation_failed"
	case execution.BlockingUpdateRejected:
		return "update_rejected"
	case execution.BlockingUpdateOutcomeUnknown:
		return "update_outcome_unknown"
	case execution.BlockingDesiredStateMismatched:
		return "desired_state_mismatched"
	case execution.BlockingDesiredStateNotInEffect:
		return "desired_state_not_in_effect"
	case execution.BlockingDesiredStateNotConfirmed:
		return "desired_state_not_confirmed"
	case execution.BlockingUnexpectedChange:
		return "unexpected_change"
	case execution.BlockingInterrupted:
		return "interrupted"
	case execution.BlockingInternalError:
		return "internal_error"
	}
	return invariant.UnhandledCase[string](k)
}
