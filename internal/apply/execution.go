package apply

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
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
	observed  github.ObservationResult
}

// verifyUpdate は、operation の変更前提を更新直前の観測 observed で確かめた記録 checked が成立したときだけ、送れる更新を返す。
func verifyUpdate(operation changeplan.UpdateOperation, observed github.ObservationResult, checked operationRecord) (verifiedUpdate, bool) {
	if !checked.started() {
		return verifiedUpdate{}, false
	}
	return verifiedUpdate{operation: operation, observed: observed}, true
}

// destination は、Environment を宛先にする更新操作の宛先を、更新直前の観測から引く。
func (u verifiedUpdate) destination() github.EnvironmentDestination {
	return u.observed.Environments.Destination(u.operation.Unit.Environment())
}

// patternID は、個別パターンを取り除く更新操作の宛先の ID を、更新直前の観測から引く。
// 取り方はドメインモデルの一覧の全体を宣言する設定との違いに従う。
// 変更前提が成立した観測は、基準のデプロイ元制限が取り除く要素を含むため必ずその要素を持ち、なければ止まる。宛先を決め直して別の要素へ送らないため。
func (u verifiedUpdate) patternID() github.DeploymentPatternID {
	existing, _ := u.observed.Environments.Lookup(u.operation.Unit.Environment()).Existing()
	id, ok := existing.DeploymentPatternID(u.operation.Pattern)
	if !ok {
		return invariant.Violated[github.DeploymentPatternID]("apply: deployment pattern %s %q to remove is not in the read of environment %q before the update", u.operation.Pattern.Type, u.operation.Pattern.Name, u.operation.Unit.Environment().String())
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
	var before []github.ObservationResult
	for i, operation := range change.Operations {
		observed, checked, err := observeBeforeUpdate(ctx, client, r, change, i, scope, before, *created, after, interval)
		update, verified := verifyUpdate(operation, observed, checked)
		record.operations = append(record.operations, checked)
		if err != nil {
			record.beforeUpdateFailure = executionFailureOf(ctx, err)
		}
		if !verified {
			break
		}
		before = append(before, observed)
		// 更新要求の結果によらず、送ったあとの次の更新操作は間隔を待つ。
		interval.updateStarted = true
		var updateErr error
		record.operations[i].update, updateErr = sendUpdate(ctx, client, r.Target, update)
		record.updateFailure = executionFailureOf(ctx, updateErr)
		if record.operations[i].update != github.UpdateSucceeded {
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
	observed, confirmation, err := observeAfterUpdate(ctx, client, r, change, scopeAfterUpdate(change), retryDelays, after)
	record.confirmation = confirmation
	if err != nil {
		record.afterUpdateFailure = executionFailureOf(ctx, err)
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

// observeBeforeUpdate は、change の index 番目の更新操作の直前に観測し、変更前提を確かめた記録と、それを与えた観測を返す。
// 更新要求の間隔を観測より前に待つ理由は、変更の実行の設計の更新要求の間隔が定める。
// 先行する更新操作の正常応答のあと、GitHub がすぐには更新を反映しないことがあるため、
// 観測が先行する更新操作の直前の状態のままのあいだに限り、reobservationDelays の時間ずつ待って観測し直す。
// その状態は後続の更新操作の基準 (予定どおりの変化) を満たさないため、観測し直すのは変更前提が成立しないときだけになる。
// 観測し直すのは読み取りだけで、返す確認結果は常に最後の観測に対する checkPrecondition の結果である。
func observeBeforeUpdate(ctx context.Context, client *github.Client, r changeplan.RepositoryPlan, change changeplan.LogicalChange, index int, scope github.ObservationScope, before []github.ObservationResult, createdByPrecedingChanges createdEnvironments, after func(time.Duration) <-chan time.Time, interval *updateInterval) (github.ObservationResult, operationRecord, error) {
	operation := change.Operations[index]
	bases := createdEnvironmentBases{inChange: environmentCreatedIn(change, before), byPrecedingChanges: createdByPrecedingChanges}
	if err := interval.wait(ctx, after); err != nil {
		return github.ObservationResult{}, operationRecord{precondition: preconditionOf(preconditionUnconfirmed)}, fmt.Errorf("wait for the interval between update requests before reading %s: %w", r.Target, err)
	}
	for i := 0; ; i++ {
		observed, err := client.Observe(ctx, r.Target, scope)
		if err != nil {
			return github.ObservationResult{}, operationRecord{precondition: preconditionOf(preconditionUnconfirmed)}, err
		}
		check := checkPrecondition(r.RepositoryID, operation, observed, bases)
		if !precedingUpdateNotReflected(r.RepositoryID, change.Operations[:index], observed, bases) || i == len(reobservationDelays) {
			return observed, operationRecord{precondition: check}, nil
		}
		if err := waitFor(ctx, after, reobservationDelays[i]); err != nil {
			return github.ObservationResult{}, operationRecord{precondition: preconditionOf(preconditionUnconfirmed)}, fmt.Errorf("wait before reading %s again before the next update: %w", r.Target, err)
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

// scopeBeforeUpdate は、change の更新直前の観測の範囲を返す。
// 比べる管理の単位から範囲を作る。変更前提と更新要求の宛先は、どれもこの単位の設定とリポジトリリソースしか引かないため、ほかを読まなくても判断は変わらない。
// 比べる変更対象外の設定を読むため、更新操作の更新エンドポイントで観測する設定の領域を加える。
// Environment の削除の宛先は、変更前提で削除で失われるものを比べるため、変数と Secret の一覧まで読む。
// 変更前提が存在を予定するブランチは、その存在を読む。
func scopeBeforeUpdate(change changeplan.LogicalChange) github.ObservationScope {
	return github.ScopeOf(comparedUnits(change)).
		WithAreas(endpointAreas(change)...).
		WithEnvironmentDeletionLosses(environmentDeletionDestinations(change)...).
		WithBranch(anticipatedExistingBranch(change))
}

// anticipatedExistingBranch は、change の更新操作の変更前提が存在を予定するブランチの名前を、実行順で最初のものから返す。予定しなければ空文字列を返す。
// 一つの論理的な設定変更が予定するのは、デフォルトブランチの一つの宣言から決まる一つのブランチである。
func anticipatedExistingBranch(change changeplan.LogicalChange) string {
	for _, operation := range change.Operations {
		if name := anticipatedExistingBranchOfOperation(operation); name != "" {
			return name
		}
	}
	return ""
}

// scopeAfterUpdate は、change の更新後の観測の範囲を返す。
// 期待状態の確認と変更対象外の設定の比較は、更新直前と同じく、比べる管理の単位と更新エンドポイントで観測する設定しか引かない。
// ただし Environment の削除の宛先は、期待状態を一覧での存在だけで確かめ、変更対象外の設定として比べるものもないため、リポジトリリソースごとの読み取りの範囲から外す。
// 一覧の反映が遅れて残った Environment の中を読むと、一覧にあった Environment への 404 が観測の失敗になり、観測し直しに進まないため。
// 一覧で存在を確かめるため、設定の領域は外さない。
func scopeAfterUpdate(change changeplan.LogicalChange) github.ObservationScope {
	return github.ScopeOf(comparedUnits(change)).
		WithAreas(endpointAreas(change)...).
		WithoutResourceReadsOf(environmentDeletionDestinations(change)...)
}

// endpointAreas は、change の更新操作の更新エンドポイントで観測する設定の領域を返す。
// 一つの更新エンドポイントが複数の設定の領域の設定を受け付けることがある (General と Secret scanning)。
func endpointAreas(change changeplan.LogicalChange) []setting.Area {
	var areas []setting.Area
	for _, operation := range change.Operations {
		if endpoint, ok := operation.Endpoint(); ok {
			for _, observed := range endpoint.ObservedSettings() {
				areas = append(areas, observed.Unit().Key().Area())
			}
		}
	}
	return areas
}

// environmentDeletionDestinations は、change の Environment の削除の宛先の宣言の名前を返す。
func environmentDeletionDestinations(change changeplan.LogicalChange) []setting.EnvironmentName {
	var names []setting.EnvironmentName
	for _, operation := range change.Operations {
		if operation.Kind == changeplan.EnvironmentDeletion {
			names = append(names, operation.Unit.Environment())
		}
	}
	return names
}

// comparedUnits は、change の更新直前と更新後の観測で比べる管理の単位を、重複を除かずに返す。
// 更新直前と更新後の観測の範囲が同じ単位から作られ、片方だけに単位を足して範囲が食い違わないようにするため。
func comparedUnits(change changeplan.LogicalChange) []setting.Unit {
	var units []setting.Unit
	for _, operation := range change.Operations {
		units = append(units, operation.Unit)
		for _, basis := range operation.PreconditionBases {
			units = append(units, basis.Unit)
		}
	}
	return append(units, change.Units()...)
}

// observeAfterUpdate は、更新後の観測を行い、期待状態の確認結果と、それを与えた観測を返す。
// GitHub は正常応答のあとすぐには更新を反映しないことがあるため、観測し直せば確認結果が変わり得るあいだは、
// retryDelays の時間ずつ待って、retryDelays を使い切るまで観測し直す。
func observeAfterUpdate(ctx context.Context, client *github.Client, r changeplan.RepositoryPlan, change changeplan.LogicalChange, scope github.ObservationScope, retryDelays []time.Duration, after func(time.Duration) <-chan time.Time) (github.ObservationResult, desiredStateConfirmation, error) {
	for i := 0; ; i++ {
		observed, err := client.Observe(ctx, r.Target, scope)
		if err != nil {
			return github.ObservationResult{}, confirmationObservationFailed(), err
		}
		confirmation := confirmDesiredState(r.RepositoryID, change, observed)
		// 一致しない観測値は、GitHub が値を変えない場合と反映の遅れを区別できないため、常に観測し直す
		mayChange := confirmation.outcome == desiredStateMismatched ||
			(confirmation.outcome == desiredStateUnavailable && reflectionMayResolve(confirmation.unavailable.reason))
		if !mayChange || i == len(retryDelays) {
			return observed, confirmation, nil
		}
		if err := waitFor(ctx, after, retryDelays[i]); err != nil {
			return github.ObservationResult{}, confirmationObservationFailed(), fmt.Errorf("wait before reading %s again after the update: %w", r.Target, err)
		}
	}
}

// reflectionMayResolve は、更新後の観測の観測不能の理由 reason が、GitHub の反映の遅れで解消し得るかを返す。分け方は変更の実行の設計の更新後の観測し直しに従う。
func reflectionMayResolve(reason github.UnavailableReason) bool {
	switch reason {
	case github.UnavailableActionsDisabled, github.UnavailableNotInUse, github.UnavailableEnvironmentAbsent, github.UnavailableDefaultSetupNotConfigured,
		github.UnavailableExistenceUnknown:
		return true
	case github.UnavailablePublicRepository, github.UnavailablePrivateRepository,
		github.UnavailableUninterpretedParts, github.UnavailableUnknownValue, github.UnavailableNotReturned:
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
