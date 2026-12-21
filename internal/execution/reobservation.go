package execution

import (
	"slices"
	"time"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
)

// reobservation は、確認の試み (更新直前か更新後の観測) のあとに観測し直すか、打ち切るならその理由。
// 二つの観測し直しのループと実行の過程のログが同じ値を使う (変更の実行の設計の、確認の試みと打ち切った理由)。
// 観測できなかった試み (観測操作の失敗か、待機中の中断) は、観測し直しを判断せずに stopNotObserved で打ち切る。
type reobservation int

const (
	reobserveAfterDelay reobservation = iota + 1
	stopConfirmed
	stopNotExplainedByDelay
	stopSingleObservation
	stopLimitReached
	stopNotObserved
)

// attemptResult は、観測できた確認の試みの結果を、観測し直すかの判断に要る区別に写したもの。
// 確認できたことと反映の遅れで説明できることを別々の真偽値で持つと、両方が真の起きない組み合わせを作れるため、一つの列挙にする。
type attemptResult int

const (
	attemptConfirmed attemptResult = iota + 1
	// attemptDelayMayExplain は、反映の遅れで説明でき、観測し直せば変わり得る結果。
	attemptDelayMayExplain
	attemptNotExplainedByDelay
)

// reobservationDelays は、GitHub の反映の遅れを待って観測し直す前に待つ時間を、観測し直す順に並べたもの。
var reobservationDelays = [...]time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}

// extendedReobservationDelays は、受け付けたあとの GitHub の処理が終わるまで取得の結果に値を反映しない更新操作を含む論理的な設定変更で、
// 更新後に観測し直す前に待つ時間を並べたもの (変更の実行の設計)。
var extendedReobservationDelays = [...]time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second, 64 * time.Second, 128 * time.Second}

// decideReobservation は、attempt 回目 (1始まり) の確認の試みの結果 result のあと、観測し直すか、打ち切るならその理由を返す。
// delays は観測し直す前に待つ時間の並び。判断は変更の実行の設計の実行の過程のログに従う。
func decideReobservation(result attemptResult, attempt int, delays []time.Duration) reobservation {
	switch result {
	case attemptConfirmed:
		return stopConfirmed
	case attemptNotExplainedByDelay:
		return stopNotExplainedByDelay
	case attemptDelayMayExplain:
		if attempt <= len(delays) {
			return reobserveAfterDelay
		}
		if len(delays) == 0 {
			return stopSingleObservation
		}
		return stopLimitReached
	}
	return invariant.UnhandledCase[reobservation](result)
}

// observationLimit は、観測し直す前に待つ時間の並び delays を使うループの、観測の回数の上限を返す。
// 最初の観測に、待ったあとの観測が delays の数だけ続く。
func observationLimit(delays []time.Duration) int {
	return len(delays) + 1
}

// preconditionAttempt は、更新直前の試みの変更前提の確認結果 check と、観測が先行する更新操作の直前の状態のままか precedingNotReflected から、試みの結果を返す。
// 先行する更新操作の直前の状態は後続の更新操作の基準を満たさないため、変更前提の成立と同時には起きない。成立を先に見る。
func preconditionAttempt(check PreconditionCheck, precedingNotReflected bool) attemptResult {
	switch {
	case check.held():
		return attemptConfirmed
	case precedingNotReflected:
		return attemptDelayMayExplain
	}
	return attemptNotExplainedByDelay
}

// confirmationAttempt は、更新後の試みの期待状態の確認結果 confirmation から、試みの結果を返す。
// 一致しない観測値は、GitHub が値を変えない場合と反映の遅れを区別できないため、常に反映の遅れで説明できる結果とする。
// 観測できなかった確認結果は、観測し直しを判断せずに打ち切るため、ここには来ない。
func confirmationAttempt(confirmation DesiredStateConfirmation) attemptResult {
	switch confirmation.outcome {
	case DesiredStateMatched:
		return attemptConfirmed
	case DesiredStateMismatched:
		return attemptDelayMayExplain
	case DesiredStateUnavailable:
		if reflectionMayResolve(confirmation.unavailable.reason) {
			return attemptDelayMayExplain
		}
		return attemptNotExplainedByDelay
	case DesiredStateIdentityMismatch:
		return attemptNotExplainedByDelay
	case DesiredStateNotChecked, DesiredStateObservationFailed:
		return invariant.Violated[attemptResult]("execution: re-observation decided for a desired state confirmation without an observation")
	}
	return invariant.UnhandledCase[attemptResult](confirmation.outcome)
}

// reobservationDelaysAfterUpdate は、change の更新後の観測し直しで待つ時間の並びを返す。
// 後続の更新操作の直前の観測し直しは、延ばさずに reobservationDelays を使う。
func reobservationDelaysAfterUpdate(change changeplan.LogicalChange) []time.Duration {
	if slices.ContainsFunc(change.Operations, changeplan.UpdateOperation.ReflectsAfterProcessing) {
		return extendedReobservationDelays[:]
	}
	return reobservationDelays[:]
}

// reflectionMayResolve は、更新後の観測の観測不能の理由 reason が、GitHub の反映の遅れで解消し得るかを返す。分け方は変更の実行の設計の更新後の観測し直しに従う。
func reflectionMayResolve(reason observation.UnavailableReason) bool {
	switch reason := reason.(type) {
	case observation.UnverifiableReason:
		return unverifiableReflectionMayResolve(reason)
	case observation.UpperSettingStateCondition:
		return true
	case observation.ParentExistenceCondition:
		return true
	case observation.VisibilityCondition:
		return false
	}
	return invariant.UnhandledCase[bool](reason)
}

// unverifiableReflectionMayResolve は、値を確かめられない理由 reason が、GitHub の反映の遅れで解消し得るかを返す。
func unverifiableReflectionMayResolve(reason observation.UnverifiableReason) bool {
	switch reason {
	case observation.UnverifiableExistenceUnknown:
		return true
	case observation.UnverifiableUninterpretedParts, observation.UnverifiableUnknownValue, observation.UnverifiableNotReturned:
		return false
	}
	return invariant.UnhandledCase[bool](reason)
}
