package execution

import (
	"context"
	"log/slog"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
)

// executionLog は、実行の過程のログ (変更の実行の設計) を出す。
// ゼロ値は何も出さない。ロガーを渡さない実行が、ログのための分岐なしに同じ経路を通るため。
// フィールドはレベルによらず組み立てる (変更の実行の設計の、実行の過程のログの組み立ての費用)。
type executionLog struct {
	logger *slog.Logger
}

// preconditionChecked は、change の index 番目 (0始まり) の更新操作の更新直前の、attempt 回目の試みの確認結果 check と、観測し直しの判断 next を出す。
func (l executionLog) preconditionChecked(ctx context.Context, target repository.Reference, change changeplan.LogicalChange, index, attempt int, check PreconditionCheck, next reobservation) {
	attrs := append(changeAttrs(target, change),
		slog.Int("operation", index+1), slog.Int("attempt", attempt), slog.String("outcome", preconditionOutcomeWord(check.Outcome())))
	if check.Outcome() == PreconditionCurrentValueChanged {
		attrs = append(attrs, slog.String("changed_setting", check.ChangedSetting().String()))
	}
	attrs = append(attrs, interruptedAttrs(check.OperationFailure())...)
	attrs = append(attrs, slog.String("reobservation", reobservationWord(next)))
	l.write(ctx, "precondition check", attrs)
}

// updateFinished は、change の index 番目 (0始まり) の更新操作の更新要求の結果 outcome と、更新要求の失敗 failure を出す。
func (l executionLog) updateFinished(ctx context.Context, target repository.Reference, change changeplan.LogicalChange, index int, outcome github.UpdateOutcome, failure OperationFailure) {
	attrs := append(changeAttrs(target, change), slog.Int("operation", index+1), slog.String("outcome", updateOutcomeWord(outcome)))
	attrs = append(attrs, interruptedAttrs(failure)...)
	l.write(ctx, "update result", attrs)
}

// desiredStateChecked は、change の更新後の attempt 回目の試みの確認結果 confirmation と、観測し直しの判断 next を出す。
func (l executionLog) desiredStateChecked(ctx context.Context, target repository.Reference, change changeplan.LogicalChange, attempt int, confirmation DesiredStateConfirmation, next reobservation) {
	attrs := append(changeAttrs(target, change), slog.Int("attempt", attempt), slog.String("outcome", confirmationOutcomeWord(confirmation.Outcome())))
	switch confirmation.Outcome() {
	case DesiredStateMismatched:
		var names []string
		for _, unit := range confirmation.Mismatched() {
			names = append(names, unit.String())
		}
		attrs = append(attrs, slog.Any("mismatched_settings", names))
	case DesiredStateUnavailable:
		unit, _ := confirmation.UnavailableSetting()
		attrs = append(attrs, slog.String("unavailable_setting", unit.String()))
	case DesiredStateNotChecked, DesiredStateMatched, DesiredStateObservationFailed, DesiredStateIdentityMismatch:
	}
	attrs = append(attrs, interruptedAttrs(confirmation.OperationFailure())...)
	attrs = append(attrs, slog.String("reobservation", reobservationWord(next)))
	l.write(ctx, "desired state confirmation", attrs)
}

func (l executionLog) write(ctx context.Context, msg string, attrs []slog.Attr) {
	if l.logger == nil {
		return
	}
	l.logger.LogAttrs(ctx, slog.LevelDebug, msg, attrs...)
}

// changeAttrs は、対象リポジトリと論理的な設定変更の管理設定の名前を返す。
func changeAttrs(target repository.Reference, change changeplan.LogicalChange) []slog.Attr {
	names := make([]string, 0, len(change.ManagedSettings))
	for _, s := range change.ManagedSettings {
		names = append(names, s.Unit.String())
	}
	return []slog.Attr{slog.String("repository", target.String()), slog.Any("settings", names)}
}

// interruptedAttrs は、失敗 failure が中断によるときだけ、中断を示すフィールドを返す。中断は実行の記録と同じ値から読み、変更結果の中断と食い違わせない。
func interruptedAttrs(failure OperationFailure) []slog.Attr {
	if !failure.Interrupted() {
		return nil
	}
	return []slog.Attr{slog.Bool("interrupted", true)}
}

func preconditionOutcomeWord(outcome PreconditionOutcome) string {
	switch outcome {
	case PreconditionNotChecked:
		return "not_checked"
	case PreconditionUnconfirmed:
		return "unconfirmed"
	case PreconditionHeld:
		return "held"
	case PreconditionIdentityMismatch:
		return "identity_mismatch"
	case PreconditionCurrentValueChanged:
		return "current_value_changed"
	case PreconditionDeclaredBranchAbsent:
		return "declared_branch_absent"
	}
	return invariant.UnhandledCase[string](outcome)
}

func updateOutcomeWord(outcome github.UpdateOutcome) string {
	switch outcome {
	case github.UpdateUnknown:
		return "unknown"
	case github.UpdateSucceeded:
		return "succeeded"
	case github.UpdateRejected:
		return "rejected"
	}
	return invariant.UnhandledCase[string](outcome)
}

func confirmationOutcomeWord(outcome ConfirmationOutcome) string {
	switch outcome {
	case DesiredStateNotChecked:
		return "not_checked"
	case DesiredStateMatched:
		return "matched"
	case DesiredStateMismatched:
		return "mismatched"
	case DesiredStateObservationFailed:
		return "observation_failed"
	case DesiredStateIdentityMismatch:
		return "identity_mismatch"
	case DesiredStateUnavailable:
		return "unavailable"
	}
	return invariant.UnhandledCase[string](outcome)
}

func reobservationWord(r reobservation) string {
	switch r {
	case reobserveAfterDelay:
		return "reobserve"
	case stopConfirmed:
		return "confirmed"
	case stopNotExplainedByDelay:
		return "not_explained_by_delay"
	case stopSingleObservation:
		return "single_observation"
	case stopLimitReached:
		return "limit_reached"
	case stopNotObserved:
		return "not_observed"
	}
	return invariant.UnhandledCase[string](r)
}
