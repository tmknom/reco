package apply

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// updateIntervalDelay は、更新要求の間隔として待つ時間。観測し直しの待ち時間 (reobservationDelays) とは理由の違う待機のため、別に持つ。
const updateIntervalDelay = 1 * time.Second

// updateInterval は、一回の実行で更新操作を開始したかを持ち、更新要求の間隔を待つ。
// 実行の中の2つ目以降の更新操作の前だけで待つため、論理的な設定変更と対象リポジトリをまたいで同じ値を使う。
type updateInterval struct {
	updateStarted bool
}

func (u *updateInterval) wait(ctx context.Context, after func(time.Duration) <-chan time.Time) error {
	if !u.updateStarted {
		return nil
	}
	return waitFor(ctx, after, updateIntervalDelay)
}

// verifiedUpdate は、更新直前の観測 observed で変更前提が成立した更新操作 operation。
// 送る内容は承認の前に決めており、observed から得るのは Environment の宛先 (綴りと取り除く個別パターンの ID) だけである。
// sendUpdate はこの値だけを受け、変更前提を確かめずに送る経路を作らない。verifyUpdate でだけ作る。
type verifiedUpdate struct {
	operation changeplan.UpdateOperation
	observed  observation.Result
}

// verifyUpdate は、operation の変更前提を更新直前の観測 observed で確かめた結果 checked が成立したときだけ、送れる更新を返す。
func verifyUpdate(operation changeplan.UpdateOperation, observed observation.Result, checked preconditionCheck) (verifiedUpdate, bool) {
	if !checked.held() {
		return verifiedUpdate{}, false
	}
	return verifiedUpdate{operation: operation, observed: observed}, true
}

// destination は、Environment を宛先にする更新操作の宛先を、更新直前の観測から引く。
func (u verifiedUpdate) destination() github.EnvironmentDestination {
	return github.EnvironmentDestinationOf(u.observed.Environments(), u.operation.Unit.Environment())
}

// patternID は、個別パターンを取り除く更新操作の宛先の ID を、更新直前の観測から引く。
// 取り方はドメインモデルの一覧の全体を宣言する設定との違いに従う。
// 変更前提が成立した観測は、基準のデプロイ元制限が取り除く要素を含むため必ずその要素を持ち、なければ止まる。宛先を決め直して別の要素へ送らないため。
func (u verifiedUpdate) patternID() observation.DeploymentPatternID {
	existing, _ := u.observed.Environments().Lookup(u.operation.Unit.Environment()).Existing()
	id, ok := existing.DeploymentPatternID(u.operation.Pattern)
	if !ok {
		return invariant.Violated[observation.DeploymentPatternID]("apply: deployment pattern %s %q to remove is not in the read of environment %q before the update", u.operation.Pattern.Type, u.operation.Pattern.Name, u.operation.Unit.Environment().String())
	}
	return id
}

// executeRepositories は、承認した論理的な設定変更を、対象リポジトリの宣言順に実行する。
// INV-005 は一回の実行の全体を範囲にするため、完了以外の変更結果が出たら、残りの対象リポジトリにも要求を一つも送らず、
// change だけを持つ記録 (先行する異常による停止) を並べる。変更不要の対象リポジトリは、停止のあとでも記録を持たないまま並ぶ。
// 戻り値は repositories と同じ長さ、同じ並びになる。
func executeRepositories(ctx context.Context, client *github.Client, repositories []changeplan.RepositoryChanges, after func(time.Duration) <-chan time.Time) []repositoryRecord {
	interval := &updateInterval{}
	records := make([]repositoryRecord, len(repositories))
	stopped := false
	for i, r := range repositories {
		records[i].target = r.Plan.Target
		if stopped {
			for _, change := range r.Changes {
				records[i].changes = append(records[i].changes, changeRecord{change: change})
			}
			continue
		}
		records[i].changes = executeChanges(ctx, client, r.Plan, r.Changes, after, interval)
		stopped = !allCompleted(records[i].changes)
	}
	return records
}

// executeChanges は、一つの対象リポジトリについて、承認した論理的な設定変更を順に実行する。
// INV-005 のため、完了以外の変更結果が出たら、残りには要求を一つも送らず、
// change だけを持つ記録 (先行する異常による停止) を返す。戻り値は changes と同じ長さ、同じ並びになる。
func executeChanges(ctx context.Context, client *github.Client, r changeplan.RepositoryPlan, changes []changeplan.LogicalChange, after func(time.Duration) <-chan time.Time, interval *updateInterval) []changeRecord {
	records := make([]changeRecord, len(changes))
	created := &createdEnvironments{}
	stopped := false
	for i, change := range changes {
		if stopped {
			records[i] = changeRecord{change: change}
			continue
		}
		records[i] = executeChange(ctx, client, r, change, after, interval, created)
		stopped = records[i].result() != completed
	}
	return records
}

// executeChange は、承認した論理的な設定変更を実行し、変更結果を導く事実を返す。
// 実行が reco の不具合で止まったら、それまでの記録に内部エラーを添えて返す。
// 先行する対象リポジトリや論理的な設定変更で GitHub に適用した変更を、変更結果に示さないまま終わらないため (CLI 仕様の承認後の内部エラー)。
func executeChange(ctx context.Context, client *github.Client, r changeplan.RepositoryPlan, change changeplan.LogicalChange, after func(time.Duration) <-chan time.Time, interval *updateInterval, created *createdEnvironments) changeRecord {
	record := changeRecord{change: change}
	if err := invariant.Catch(func() { runChange(ctx, client, r, after, interval, created, &record) }); err != nil {
		record.internalError = err
	}
	return record
}

// runChange は、record の論理的な設定変更を実行し、変更結果を導く事実を record に書く。
// 途中で止まっても、それまでに確かめた更新操作が record に残るよう、事実を得るたびに書く。
// 更新操作を順に、直前に観測して変更前提を確かめ、成立したときだけ更新要求を一度だけ送る。再送はしない。
// INV-005 のため、先行する更新操作が成功したときだけ後続の更新操作の変更前提を確かめる。
func runChange(ctx context.Context, client *github.Client, r changeplan.RepositoryPlan, after func(time.Duration) <-chan time.Time, interval *updateInterval, created *createdEnvironments, record *changeRecord) {
	change := record.change
	scope := scopeBeforeUpdate(change)
	// before[i] は change.Operations[i] の直前の観測。変更対象外の設定の更新前の値と、作成した Environment の ID の基準を与える。
	var before []observation.Result
	for i, operation := range change.Operations {
		observed, checked := observeBeforeUpdate(ctx, client, r, change, i, scope, before, *created, after, interval)
		update, verified := verifyUpdate(operation, observed, checked)
		record.operations = append(record.operations, operationRecord{precondition: checked})
		if !verified {
			break
		}
		before = append(before, observed)
		// 更新要求の結果によらず、送ったあとの次の更新操作は間隔を待つ。
		interval.updateStarted = true
		outcome, err := sendUpdate(ctx, client, r.Target, update)
		record.operations[i].update, record.operations[i].updateFailure = outcome, executionFailureOf(ctx, err)
		if outcome != github.UpdateSucceeded {
			break
		}
	}

	// 更新後の観測は、GitHub の状態を変えた可能性のある更新操作 (成功か成否不明) があるときに行う。
	// 先行する更新操作が成功していれば、後続を開始しなかったか拒否されたときも、先行する更新操作の更新エンドポイントの設定を比べるために観測する。
	if !record.mayHaveChangedState() {
		return
	}
	// 観測し直すのは、すべての更新操作が成功したときだけにする。
	// それ以外は完了を確認できないことが決まっており、観測し直しても判断を変えないため、一度だけ観測する。
	var retryDelays []time.Duration
	if record.updatesSucceeded() {
		retryDelays = reobservationDelaysAfterUpdate(change)
	}
	observed, confirmation := observeAfterUpdate(ctx, client, r, change, scopeAfterUpdate(change), retryDelays, after)
	record.confirmation = confirmation
	if confirmation.outcome == desiredStateObservationFailed {
		return
	}
	// ID が変わった観測は別のリポジトリの値のため、更新直前の値と比べない。
	if record.confirmation.outcome != desiredStateIdentityMismatch {
		record.unexpectedOutsideChanges = unexpectedOutsideChanges(change, before, observed)
	}
	if record.result() == completed {
		created.add(change, before, observed)
	}
}

// observeBeforeUpdate は、change の index 番目の更新操作の直前に観測し、変更前提を確かめた結果と、それを与えた観測を返す。
// 待機か観測が失敗したら、その失敗を伴う確認不能を返す。
// 更新要求の間隔を観測より前に待つ理由は、変更の実行の設計の更新要求の間隔が定める。
// 先行する更新操作の正常応答のあと、GitHub がすぐには更新を反映しないことがあるため、
// 観測が先行する更新操作の直前の状態のままのあいだに限り、reobservationDelays の時間ずつ待って観測し直す。
// その状態は後続の更新操作の基準 (予定どおりの変化) を満たさないため、観測し直すのは変更前提が成立しないときだけになる。
// 観測し直すのは読み取りだけで、返す確認結果は常に最後の観測に対する checkPrecondition の結果である。
func observeBeforeUpdate(ctx context.Context, client *github.Client, r changeplan.RepositoryPlan, change changeplan.LogicalChange, index int, scope observation.Scope, before []observation.Result, createdByPrecedingChanges createdEnvironments, after func(time.Duration) <-chan time.Time, interval *updateInterval) (observation.Result, preconditionCheck) {
	operation := change.Operations[index]
	bases := createdEnvironmentBases{inChange: environmentCreatedIn(change, before), byPrecedingChanges: createdByPrecedingChanges}
	if err := interval.wait(ctx, after); err != nil {
		return observation.Result{}, unconfirmedPrecondition(executionFailureOf(ctx, fmt.Errorf("wait for the interval between update requests before reading %s: %w", r.Target, err)))
	}
	for i := 0; ; i++ {
		observed, err := client.Observe(ctx, r.Target, scope)
		if err != nil {
			return observation.Result{}, unconfirmedPrecondition(executionFailureOf(ctx, err))
		}
		check := checkPrecondition(r.RepositoryID, operation, observed, bases)
		if !precedingUpdateNotReflected(r.RepositoryID, change.Operations[:index], observed, bases) || i == len(reobservationDelays) {
			return observed, check
		}
		if err := waitFor(ctx, after, reobservationDelays[i]); err != nil {
			return observation.Result{}, unconfirmedPrecondition(executionFailureOf(ctx, fmt.Errorf("wait before reading %s again before the next update: %w", r.Target, err)))
		}
	}
}

// sendUpdate は、変更前提を確かめた更新 update の更新要求を一度だけ送る。
func sendUpdate(ctx context.Context, client *github.Client, target repository.Reference, update verifiedUpdate) (github.UpdateOutcome, error) {
	operation := update.operation
	switch operation.Kind {
	case changeplan.SettingUpdate:
		return client.UpdateSetting(ctx, target, operation.Unit.Key(), operation.Value)
	case changeplan.MergeMethodsUpdate:
		allowed := make(map[setting.Key]bool, len(operation.Settings))
		for _, s := range operation.Settings {
			allowed[s.Unit.Key()] = s.Desired.Bool()
		}
		return client.UpdateMergeMethods(ctx, target, allowed)
	case changeplan.DefaultSetupUpdate:
		values := make(map[setting.Key]setting.Value, len(operation.Settings))
		for _, s := range operation.Settings {
			values[s.Unit.Key()] = s.Desired
		}
		return client.UpdateCodeScanningDefaultSetup(ctx, target, values)
	case changeplan.EnvironmentCreation:
		return client.CreateEnvironment(ctx, target, update.destination())
	case changeplan.EnvironmentCreationWithMode:
		return client.CreateEnvironmentWithDeploymentBranchPolicy(ctx, target, update.destination(), operation.Mode)
	case changeplan.DeploymentBranchPolicyModeUpdate:
		return client.UpdateEnvironmentDeploymentBranchPolicy(ctx, target, update.destination(), operation.Mode)
	case changeplan.DeploymentPatternAddition:
		return client.AddDeploymentPattern(ctx, target, update.destination(), operation.Pattern)
	case changeplan.DeploymentPatternRemoval:
		return client.RemoveDeploymentPattern(ctx, target, update.destination(), operation.Pattern, update.patternID())
	case changeplan.ReviewerSetUpdate:
		return client.UpdateEnvironmentReviewerSet(ctx, target, update.destination(), operation.Value.ReviewerSet())
	case changeplan.PreventSelfReviewUpdate:
		return client.UpdateEnvironmentPreventSelfReview(ctx, target, update.destination(), operation.Value.Bool())
	case changeplan.WaitTimerUpdate:
		return client.UpdateEnvironmentWaitTimer(ctx, target, update.destination(), operation.Value.WaitTimer())
	case changeplan.AdminBypassUpdate:
		return client.UpdateEnvironmentAdminBypass(ctx, target, update.destination(), operation.Value.Bool())
	case changeplan.RepositoryVariableCreation:
		return client.CreateRepositoryVariable(ctx, target, operation.Unit.Variable(), operation.Value.VariableValue())
	case changeplan.RepositoryVariableValueUpdate:
		return client.UpdateRepositoryVariableValue(ctx, target, operation.Unit.Variable(), operation.Value.VariableValue())
	case changeplan.RepositoryVariableDeletion:
		return client.DeleteRepositoryVariable(ctx, target, operation.Unit.Variable())
	case changeplan.EnvironmentVariableCreation:
		return client.CreateEnvironmentVariable(ctx, target, update.destination(), operation.Unit.Variable(), operation.Value.VariableValue())
	case changeplan.EnvironmentVariableValueUpdate:
		return client.UpdateEnvironmentVariableValue(ctx, target, update.destination(), operation.Unit.Variable(), operation.Value.VariableValue())
	case changeplan.EnvironmentVariableDeletion:
		return client.DeleteEnvironmentVariable(ctx, target, update.destination(), operation.Unit.Variable())
	case changeplan.RulesetCreation:
		return client.CreateRuleset(ctx, target, operation.Unit.Ruleset(), operation.Value.Ruleset())
	case changeplan.RulesetValueUpdate:
		return client.UpdateRulesetValue(ctx, target, operation.AnticipatedRulesetID(), operation.Unit.Ruleset(), operation.Value.Ruleset())
	case changeplan.RulesetDeletion:
		return client.DeleteRuleset(ctx, target, operation.AnticipatedRulesetID(), operation.Unit.Ruleset())
	case changeplan.EnvironmentDeletion:
		return client.DeleteEnvironment(ctx, target, update.destination())
	}
	return invariant.UnhandledCase[github.UpdateOutcome](operation.Kind), nil
}

// reobservationDelays は、GitHub の反映の遅れを待って観測し直す前に待つ時間を、観測し直す順に並べたもの。
var reobservationDelays = [...]time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}

// extendedReobservationDelays は、受け付けたあとの GitHub の処理が終わるまで取得の結果に値を反映しない更新操作を含む論理的な設定変更で、
// 更新後に観測し直す前に待つ時間を並べたもの (変更の実行の設計)。
var extendedReobservationDelays = [...]time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second, 64 * time.Second, 128 * time.Second}

// reobservationDelaysAfterUpdate は、change の更新後の観測し直しで待つ時間の並びを返す。
// 後続の更新操作の直前の観測し直しは、延ばさずに reobservationDelays を使う。
func reobservationDelaysAfterUpdate(change changeplan.LogicalChange) []time.Duration {
	if slices.ContainsFunc(change.Operations, changeplan.UpdateOperation.ReflectsAfterProcessing) {
		return extendedReobservationDelays[:]
	}
	return reobservationDelays[:]
}

// observeAfterUpdate は、更新後の観測を行い、期待状態の確認結果と、それを与えた観測を返す。
// 待機か観測が失敗したら、その失敗を伴う確認失敗を返す。
// GitHub は正常応答のあとすぐには更新を反映しないことがあるため、観測し直せば確認結果が変わり得るあいだは、
// retryDelays の時間ずつ待って、retryDelays を使い切るまで観測し直す。
func observeAfterUpdate(ctx context.Context, client *github.Client, r changeplan.RepositoryPlan, change changeplan.LogicalChange, scope observation.Scope, retryDelays []time.Duration, after func(time.Duration) <-chan time.Time) (observation.Result, desiredStateConfirmation) {
	for i := 0; ; i++ {
		observed, err := client.Observe(ctx, r.Target, scope)
		if err != nil {
			return observation.Result{}, confirmationObservationFailed(executionFailureOf(ctx, err))
		}
		confirmation := confirmDesiredState(r.RepositoryID, change, observed)
		// 一致しない観測値は、GitHub が値を変えない場合と反映の遅れを区別できないため、常に観測し直す
		mayChange := confirmation.outcome == desiredStateMismatched ||
			(confirmation.outcome == desiredStateUnavailable && reflectionMayResolve(confirmation.unavailable.reason))
		if !mayChange || i == len(retryDelays) {
			return observed, confirmation
		}
		if err := waitFor(ctx, after, retryDelays[i]); err != nil {
			return observation.Result{}, confirmationObservationFailed(executionFailureOf(ctx, fmt.Errorf("wait before reading %s again after the update: %w", r.Target, err)))
		}
	}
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

func waitFor(ctx context.Context, after func(time.Duration) <-chan time.Time, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-after(d):
		return nil
	}
}
