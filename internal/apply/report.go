package apply

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplandisplay"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// writeChangeReport は、選択したすべての対象リポジトリの変更結果を、宣言順に表示仕様の apply の形式で書く。
// 注記は、先に完了した対象リポジトリの変更も GitHub に残るため、すべての対象リポジトリの記録から判定する。
// 対象リポジトリの変更結果の組み立てが reco の不具合で止まったら、その対象リポジトリだけを内部エラーの行にし、
// ほかの対象リポジトリの変更結果と注記は書き切って、内部エラーを error で返す。GitHub に適用した変更を示さずに終わらないため。
func writeChangeReport(w io.Writer, records []repositoryRecord) error {
	var b strings.Builder
	var all []changeRecord
	var reportErr error
	completedRepositories := 0
	for _, r := range records {
		var repository strings.Builder
		if err := invariant.Catch(func() { writeRepositoryReport(&repository, r) }); err != nil {
			fmt.Fprintf(&b, "  %s\n    %s\n", r.target, reportInternalErrorLine)
			reportErr = errors.Join(reportErr, fmt.Errorf("show the change result of %s: %w", r.target, err))
		} else {
			b.WriteString(repository.String())
		}
		all = append(all, r.changes...)
		if r.result() == repositoryCompleted {
			completedRepositories++
		}
	}
	if allCompleted(all) {
		fmt.Fprintf(&b, "\nApply complete.\nRepositories completed: %d\n", completedRepositories)
	}
	if note := changeNote(all); note != "" {
		b.WriteString("\n" + note + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return errors.Join(reportErr, err)
}

// changeInternalErrorLine と reportInternalErrorLine は、reco の不具合で論理的な設定変更の実行が止まったことと、
// 対象リポジトリの変更結果を組み立てられなかったことを示す理由の行。不具合の内容は error が示す。
const (
	changeInternalErrorLine = "Internal error: reco stopped this change because of a bug in reco; the error output shows the details"
	reportInternalErrorLine = "Internal error: reco could not show this result because of a bug in reco; the error output shows the details"
)

// writeRepositoryReport は、一つの対象リポジトリの変更結果を書く。
// 先行する対象リポジトリの異常で開始しなかった対象リポジトリは、どの論理的な設定変更も同じ理由の未実行で、
// 分けて示しても情報が増えないため、論理的な設定変更の数によらずリポジトリの行に一つ示す。
func writeRepositoryReport(b *strings.Builder, r repositoryRecord) {
	switch r.result() {
	case repositoryNoChangeNeeded:
		fmt.Fprintf(b, "  %s: no change needed\n", r.target)
	case repositoryCompleted:
		fmt.Fprintf(b, "  %s: %s\n", r.target, resultLabel(completed))
	case repositoryStopped:
		fmt.Fprintf(b, "  %s: %s\n", r.target, resultLabel(notAttempted))
		writeDetails(b, "    ", []string{"Stopped: a preceding repository did not complete"})
	case repositoryNotCompleted:
		if len(r.changes) == 1 {
			fmt.Fprintf(b, "  %s: %s\n", r.target, resultLabel(r.changes[0].result()))
			writeDetails(b, "    ", details(r.changes[0]))
			return
		}
		fmt.Fprintf(b, "  %s\n", r.target)
		for _, record := range r.changes {
			fmt.Fprintf(b, "    %s: %s\n", changeLabel(record.change), resultLabel(record.result()))
			if record.result() != completed {
				writeDetails(b, "      ", details(record))
			}
		}
	}
}

// repositoriesError は、宣言順で最初の完了以外の変更結果を error にする。
// 停止した対象リポジトリは、その原因が先行する対象リポジトリの記録にあるため error を足さない。
// 停止した対象リポジトリより前には必ず完了以外を含む対象リポジトリがあり、最初の error で返せば停止の記録に届かない。
// error の文言の組み立てが reco の不具合で止まったら、その内部エラーを返す。更新のあとで止まらず、失敗の終了コードで終えるため。
func repositoriesError(records []repositoryRecord) (err error) {
	if caught := invariant.Catch(func() {
		for _, r := range records {
			if err = changesError(r.changes, r.target); err != nil {
				return
			}
		}
	}); caught != nil {
		return caught
	}
	return err
}

// changesError は、最初の完了以外の変更結果を error にする。
// 先行する異常による停止の記録は、その原因が先行する記録にあるため error を足さない。
// cause の文言は対象名と失敗した操作を含むため、設定と変更結果だけを前置する。cause がなければ対象名と理由を書く。
func changesError(records []changeRecord, target repository.Reference) error {
	for _, record := range records {
		result := record.result()
		if result == completed {
			continue
		}
		if cause := errors.Join(record.cause(), record.internalError); cause != nil {
			return fmt.Errorf("change %s %s: %w", changeLabel(record.change), resultLabel(result), cause)
		}
		return fmt.Errorf("%s: change %s %s: %s", target, changeLabel(record.change), resultLabel(result), strings.Join(details(record), "; "))
	}
	return nil
}

// changeLabel は、変更結果で論理的な設定変更を示す名前を返す。変える管理設定の名前を、期待状態の並びで " + " でつなぐ。
func changeLabel(change changeplan.LogicalChange) string {
	units := change.Units()
	names := make([]string, len(units))
	for i, unit := range units {
		names[i] = unit.String()
	}
	return strings.Join(names, " + ")
}

func resultLabel(r changeResult) string {
	switch r {
	case completed:
		return "completed"
	case failed:
		return "failed"
	default:
		return "not attempted"
	}
}

// details は、完了以外の変更結果の理由を表示の 1 行ずつで返す。
func details(record changeRecord) []string {
	var lines []string
	switch {
	case record.updateStarted():
		lines = append(lines, updateRequestLines(record)...)
		lines = append(lines, "Desired state: "+confirmationText(record))
	case len(record.operations) > 0 || record.stoppedByPrecedingAnomaly():
		lines = append(lines, notAttemptedReason(record))
	}
	if record.internalError != nil {
		lines = append(lines, changeInternalErrorLine)
	}
	if cause := possibleCause(record); cause != "" {
		lines = append(lines, "Possible cause: "+cause)
	}
	for _, c := range record.unexpectedOutsideChanges {
		lines = append(lines, outsideChangeText(c))
	}
	return lines
}

// outsideChangeText は、変更対象外の設定の予期しない変化を Other settings: の行で返す。
func outsideChangeText(c unexpectedOutsideChange) string {
	return fmt.Sprintf("Other settings: %s changed %s -> %s (cause not determined)", outsideSettingName(c.setting), outsideObservationText(c.setting, c.before), outsideObservationText(c.setting, c.after))
}

// outsideSettingName は、比べた変更対象外の設定の名前を返す。省略した項目だけを比べたときは、設定の名前の下に項目のキーを続ける。
func outsideSettingName(s outsideSetting) string {
	if s.item == "" {
		return s.unit.String()
	}
	return s.unit.String() + "." + string(s.item)
}

// outsideObservationText は、変更対象外の設定 s の観測結果 o を、変更予定の現在値と同じ表記で返す。
// デプロイ元制限の方式は方式の名前で示し、担当者の集合は login を示さない。
func outsideObservationText(s outsideSetting, o outsideObservation) string {
	switch {
	case !o.observed:
		return changeplandisplay.UnknownValueText
	case o.value.mode != "":
		return string(o.value.mode)
	case s.unit.Key() == setting.EnvironmentReviewerSet:
		return o.value.value.ReviewerSet().WithoutLogins().String()
	default:
		return o.value.value.String()
	}
}

// updateRequestRow は、変更結果の Update request の 1 行が表す、続けて並ぶ更新操作のまとまり。
// operation は先頭の更新操作で、patterns は個別パターンの更新操作のときだけ意味を持つ、まとめた要素の実行順の並び。
// precondition は、まとまりの中に変更前提の不成立で開始しなかった更新操作があるときの、その理由の行である。
type updateRequestRow struct {
	operation    changeplan.UpdateOperation
	patterns     []setting.DeploymentPattern
	outcome      string
	precondition string
}

// updateRequestLines は、開始した論理的な設定変更の更新操作の結果を表示の行で返す。
// 更新操作が一つなら、どの更新操作かを示さずに 1 行で示す。
// 二つ以上なら更新操作の結果を実行順に示し、開始しなかった更新操作は、変更前提を確かめていれば、それを含む行の次に不成立の理由の行を続ける。
// 個別パターンの更新操作は数が多くなり得るため、加えるか取り除くかと結果が同じで続けて並ぶものを 1 行にまとめる。
func updateRequestLines(record changeRecord) []string {
	if len(record.change.Operations) == 1 {
		return []string{"Update request: " + updateOutcomeText(record.operation(0).update)}
	}
	var rows []updateRequestRow
	for i, operation := range record.change.Operations {
		o := record.operation(i)
		outcome := "not started"
		if o.started() {
			outcome = updateOutcomeText(o.update)
		}
		last := len(rows) - 1
		switch {
		case !changesDeploymentPattern(operation):
			rows = append(rows, updateRequestRow{operation: operation, outcome: outcome})
		case last >= 0 && rows[last].operation.Kind == operation.Kind && rows[last].outcome == outcome:
			rows[last].patterns = append(rows[last].patterns, operation.Pattern)
		default:
			rows = append(rows, updateRequestRow{operation: operation, patterns: []setting.DeploymentPattern{operation.Pattern}, outcome: outcome})
		}
		if !o.started() && o.precondition.outcome != preconditionNotChecked {
			rows[len(rows)-1].precondition = preconditionText(record, i)
		}
	}
	var lines []string
	for _, row := range rows {
		lines = append(lines, fmt.Sprintf("Update request (%s): %s", updateRequestLabel(row.operation, row.patterns), row.outcome))
		if row.precondition != "" {
			lines = append(lines, row.precondition)
		}
	}
	return lines
}

// updateRequestLabel は、Update request の行の括弧の中に示す対象を返す。
// 個別パターンの更新操作は、変える管理設定がまとまりの中で同じため、加えるか取り除くかと要素 patterns で示す。要素は plan と同じ表記にする。
// それ以外の更新操作は、更新操作の管理の単位の名前で示す。
func updateRequestLabel(operation changeplan.UpdateOperation, patterns []setting.DeploymentPattern) string {
	switch operation.Kind {
	case changeplan.SettingUpdate, changeplan.EnvironmentCreation, changeplan.EnvironmentCreationWithMode, changeplan.DeploymentBranchPolicyModeUpdate,
		changeplan.ReviewerSetUpdate, changeplan.PreventSelfReviewUpdate, changeplan.WaitTimerUpdate, changeplan.AdminBypassUpdate,
		changeplan.RepositoryVariableCreation, changeplan.RepositoryVariableValueUpdate, changeplan.RepositoryVariableDeletion,
		changeplan.EnvironmentVariableCreation, changeplan.EnvironmentVariableValueUpdate, changeplan.EnvironmentVariableDeletion,
		changeplan.RulesetCreation, changeplan.RulesetValueUpdate, changeplan.RulesetDeletion, changeplan.EnvironmentDeletion:
		return operation.Unit.String()
	case changeplan.MergeMethodsUpdate, changeplan.DefaultSetupUpdate:
		// マージ方式と Default setup をまとめた論理的な設定変更は更新操作が一つで、Update request の行に対象を示さないため、ここに届かない
	case changeplan.DeploymentPatternAddition:
		return "patterns to add " + setting.DeploymentPatternsString(patterns)
	case changeplan.DeploymentPatternRemoval:
		return "patterns to remove " + setting.DeploymentPatternsString(patterns)
	}
	return invariant.Violated[string]("apply: undefined kind %d of an update operation", int(operation.Kind))
}

// changesDeploymentPattern は、operation が個別パターンを一つ加えるか取り除く更新操作かを返す。
func changesDeploymentPattern(operation changeplan.UpdateOperation) bool {
	switch operation.Kind {
	case changeplan.DeploymentPatternAddition, changeplan.DeploymentPatternRemoval:
		return true
	case changeplan.SettingUpdate, changeplan.MergeMethodsUpdate, changeplan.DefaultSetupUpdate,
		changeplan.EnvironmentCreation, changeplan.EnvironmentCreationWithMode, changeplan.DeploymentBranchPolicyModeUpdate,
		changeplan.ReviewerSetUpdate, changeplan.PreventSelfReviewUpdate, changeplan.WaitTimerUpdate, changeplan.AdminBypassUpdate,
		changeplan.RepositoryVariableCreation, changeplan.RepositoryVariableValueUpdate, changeplan.RepositoryVariableDeletion,
		changeplan.EnvironmentVariableCreation, changeplan.EnvironmentVariableValueUpdate, changeplan.EnvironmentVariableDeletion,
		changeplan.RulesetCreation, changeplan.RulesetValueUpdate, changeplan.RulesetDeletion, changeplan.EnvironmentDeletion:
		return false
	}
	return invariant.UnhandledCase[bool](operation.Kind)
}

// possibleCause は、設定に既知の原因の候補を返す。候補がなければ空文字列を返す。
// 候補を添える条件は、General の設計、Environments の設計、Security の設計の更新方式が定める。
func possibleCause(record changeRecord) string {
	if !record.updatesSucceeded() || record.confirmation.outcome != desiredStateMismatched {
		return ""
	}
	switch units := record.change.Units(); {
	case slices.Equal(units, []setting.Unit{setting.RepositorySettingUnit(setting.AllowAutoMerge)}) && record.change.ManagedSettings[0].Desired.Bool():
		return "auto-merge is not available for private repositories on GitHub Free, where GitHub may accept the update without applying it"
	case slices.Equal(units, []setting.Unit{setting.RepositorySettingUnit(setting.HasWiki)}) && record.change.ManagedSettings[0].Desired.Bool():
		return "wikis are not available for private repositories on GitHub Free, where GitHub may accept the update without applying it"
	case record.change.Operations[0].Kind == changeplan.EnvironmentDeletion:
		return "a workflow that references the environment may have run after the deletion, where GitHub creates an environment of the same name"
	case slices.ContainsFunc(record.confirmation.mismatched, func(unit setting.Unit) bool {
		return slices.Contains(settingdef.All().LowerSettingsOf(setting.DefaultSetupState), unit.Key())
	}):
		// 状態は構成の途中でも直後に反映されるため、状態だけの不一致には添えない
		return "GitHub may not have finished the code scanning default setup run, after which it applies the change"
	}
	return ""
}

// notAttemptedReason は、未実行の理由を、先行する異常による停止と変更前提の不成立に分けて表示の 1 行で返す。
func notAttemptedReason(record changeRecord) string {
	if len(record.operations) == 0 {
		return "Stopped: a preceding change did not complete"
	}
	return preconditionText(record, 0)
}

// preconditionText は、record の index 番目の更新操作の変更前提が成立しなかった理由を表示の 1 行で返す。
// 後続の更新操作の関係する現在値の変化は、先行する更新操作の反映の遅れでも外部主体の変更でも起き、
// 値が承認のあとに変わったとは限らないため、予定どおりの値でないことを示す。
// 先頭の更新操作の承認時に予定した値が、先行する論理的な設定変更の結果 (有効にした Actions) の場合も、
// その変更は完了を確かめていて観測し直しの対象にしないため、原因を断定せずに関係する現在値の変化として示す。
// ただし、後続の更新操作でも、承認時に観測した Environment そのものを基準にした変化は、先行する更新操作が変えるものではないため、承認のあとの変化として示す。
// この実行が先に作成した Environment の基準 (同じ論理的な設定変更か、先行する論理的な設定変更による作成) は、
// 値ではなく作成した Environment の存在と同一性のため、先頭の更新操作でも、予定どおりの値ではなく、予定どおりの Environment でないことを示す。
// 不成立の記録だけを受け取るため、変更前提が成立した記録と確かめていない記録は止まる。
func preconditionText(record changeRecord, index int) string {
	change := record.change
	o := record.operation(index)
	changed := o.precondition.changedSetting
	switch o.precondition.outcome {
	case preconditionUnconfirmed:
		return "Precondition: " + observationFailureText(o.precondition.executionFailure)
	case preconditionIdentityMismatch:
		return "Precondition: repository ID differs from the approved repository"
	case preconditionCurrentValueChanged:
		switch {
		case changed.Key() == setting.EnvironmentResource && expectsEnvironmentCreatedInRun(change.Operations[index]):
			return "Precondition: " + changed.String() + " is not the environment expected after the preceding update"
		case index == 0:
			return "Precondition: " + changed.String() + " changed since approval"
		case changed.Key() == setting.EnvironmentResource:
			return "Precondition: " + changed.String() + " changed since approval"
		default:
			return "Precondition: " + changed.String() + " is not the value expected after the preceding update"
		}
	case preconditionDeclaredBranchAbsent:
		return "Precondition: branch " + strconv.Quote(anticipatedExistingBranchOfOperation(change.Operations[index])) + " does not exist on GitHub"
	default:
		return invariant.Violated[string]("apply: %s has no reason for not starting the update", change.Operations[index].Unit.String())
	}
}

// expectsEnvironmentCreatedInRun は、operation の変更前提が、この実行が先に作成した Environment を基準にするかを返す。
func expectsEnvironmentCreatedInRun(operation changeplan.UpdateOperation) bool {
	return slices.ContainsFunc(operation.PreconditionBases, func(basis changeplan.PreconditionBasis) bool {
		return basis.EnvironmentIdentityBasis.IsCreatedByPrecedingOperation() || basis.EnvironmentIdentityBasis.IsCreatedByPrecedingChange()
	})
}

// observationFailureText は、変更前提か期待状態を確かめる観測操作の失敗 f の表示を、原因で分けて返す。
// 中断かどうかは、JSON の完了を妨げた最初の出来事と食い違わないよう、同じ判定から選ぶ。
// アーカイブ済みのリポジトリでは読み取りが成功したうえで観測を打ち切っているため、読み取りの失敗と分ける。
func observationFailureText(f executionFailure) string {
	event := failureBlockingEvent(f, blockingObservationFailed)
	if event.kind == blockingInterrupted {
		return "not confirmed (interrupted)"
	}
	if errors.Is(event.requestFailure, observation.ErrArchivedRepository) {
		return "not confirmed (the repository is archived)"
	}
	return "not confirmed (read failed)"
}

// updateOutcomeText は、更新操作の結果の表示を返す。成否不明の原因は error が示すため、ここでは区別しない。
func updateOutcomeText(u github.UpdateOutcome) string {
	switch u {
	case github.UpdateSucceeded:
		return "succeeded"
	case github.UpdateRejected:
		return "rejected"
	default:
		return "unknown"
	}
}

// confirmationText は、更新操作の結果に応じた期待状態の確認結果の表示を返す。
// 成否不明のときの一致は、更新操作の成否が判明したことにならないため、その旨を添える。
// 二つ以上の管理設定をまとめた論理的な設定変更の不一致にだけ、一致しなかった管理設定を添える (表示仕様の Desired state: の区分)。
func confirmationText(record changeRecord) string {
	switch record.confirmation.outcome {
	case desiredStateMatched:
		if record.hasUnknownOutcome() {
			return "matches (update outcome still unknown)"
		}
		return "matches"
	case desiredStateMismatched:
		if len(record.change.ManagedSettings) == 1 {
			return "does not match"
		}
		return "does not match (" + mismatchedSettingsText(record.confirmation.mismatched) + ")"
	case desiredStateObservationFailed:
		return observationFailureText(record.confirmation.executionFailure)
	case desiredStateIdentityMismatch:
		return "not confirmed (repository ID changed)"
	case desiredStateUnavailable:
		return unavailableConfirmationText(record.confirmation)
	default:
		return "not checked"
	}
}

// mismatchedSettingsText は、一致しなかった管理設定の名前を、並びのまま ", " でつないで返す。
func mismatchedSettingsText(units []setting.Unit) string {
	names := make([]string, len(units))
	for i, unit := range units {
		names[i] = unit.String()
	}
	return strings.Join(names, ", ")
}

// unavailableConfirmationText は、期待値と比べる設定が観測不能だったことによる確認失敗 c の表示を、確認失敗の形で分けて返す。
func unavailableConfirmationText(c desiredStateConfirmation) string {
	switch c.failure {
	case confirmationFailureNotInEffect:
		return notInEffectText(c.unavailable)
	case confirmationFailureNotConfirmed:
		return notConfirmedText(c.unavailable)
	}
	return invariant.UnhandledCase[string](c.failure)
}

// notInEffectText は、設定が効いていないことが確定した確認失敗の表示を返す。
// 理由だけでは文言が決まらないため、観測不能だった管理設定の種類からも選び、観測が作らない組は既定の文言で埋めずに止まる。
func notInEffectText(u unavailableManagedSetting) string {
	switch reason := u.reason.(type) {
	case observation.UnverifiableReason:
		switch reason {
		case observation.UnverifiableUninterpretedParts:
			// 削除した名前の Ruleset が残っていた場合で、値は比べられなくても、存在することで削除が効いていないと分かる
			if u.unit.Key() == setting.RulesetResource {
				return "not in effect (the ruleset contains parts that reco does not interpret)"
			}
		case observation.UnverifiableExistenceUnknown, observation.UnverifiableUnknownValue, observation.UnverifiableNotReturned:
		}
	case observation.UpperSettingStateCondition:
		// setting.Key の switch にすると exhaustive がすべての設定の case を求めるため、if で比べる。
		upper := reason.Upper()
		if upper == setting.ActionsEnabled {
			return "not in effect (GitHub Actions is disabled)"
		}
		if upper == setting.AllowedActions {
			return "not in effect (" + setting.AllowedActions.DeclaredKeyName() + ` is not "selected")`
		}
		if upper == setting.DefaultSetupState {
			return "not in effect (default setup not configured)"
		}
	case observation.VisibilityCondition:
		switch reason.Visibility() {
		case repository.VisibilityPublic:
			return "not in effect (the repository is public)"
		case repository.VisibilityPrivate:
			return "not in effect (the repository is private)"
		}
	case observation.ParentExistenceCondition:
		if reason.Parent() == setting.EnvironmentResource {
			return "not in effect (the environment does not exist)"
		}
	}
	return invariant.Violated[string]("apply: no not-in-effect text for unavailable reason %v of %s", u.reason, u.unit.String())
}

// notConfirmedText は、reco が確かめられなかった確認失敗の表示を返す。観測が作らない組は既定の文言で埋めずに止まる。
func notConfirmedText(u unavailableManagedSetting) string {
	switch reason := u.reason.(type) {
	case observation.UnverifiableReason:
		switch reason {
		case observation.UnverifiableExistenceUnknown:
			switch {
			case u.unit.Key() == setting.RulesetResource:
				return "not confirmed (ruleset existence unknown)"
			case u.unit.Key().HasEnvironmentName():
				return "not confirmed (environment existence unknown)"
			}
		case observation.UnverifiableUninterpretedParts:
			if u.unit.Key() == setting.RulesetResource {
				return "not confirmed (the ruleset contains parts that reco does not interpret)"
			}
		case observation.UnverifiableUnknownValue:
			return "not confirmed (GitHub returned a value that reco does not know)"
		case observation.UnverifiableNotReturned:
			return "not confirmed (GitHub did not return the value)"
		}
	case observation.UpperSettingStateCondition, observation.VisibilityCondition, observation.ParentExistenceCondition:
		// 取得条件による観測不能は効いていないことが確定するため、確かめられなかった確認失敗にならない
	}
	return invariant.Violated[string]("apply: no not-confirmed text for unavailable reason %v of %s", u.reason, u.unit.String())
}

func writeDetails(b *strings.Builder, indent string, lines []string) {
	for _, line := range lines {
		b.WriteString(indent + line + "\n")
	}
}

// changeNote は、変更結果の末尾に添える注記を返す。添えないときは空文字列を返す。
// 状態を変えた可能性のある更新操作がなければ、更新後の観測をしないのと同じ判断で、適用済みの変更が残らないとして添えない。
// 先に完了した変更のあとで止まった場合も適用済みの変更が残るため、最後の記録だけでなく、すべての記録から選ぶ。
func changeNote(records []changeRecord) string {
	changed, unknown := false, false
	for _, record := range records {
		changed = changed || record.mayHaveChangedState()
		unknown = unknown || record.hasUnknownOutcome()
	}
	if !changed || allCompleted(records) {
		return ""
	}
	const nextStep = " Run reco plan to see the remaining changes."
	if unknown {
		return "Note: No automatic retry was performed." + nextStep
	}
	return "Note: Some changes may already have been applied. No automatic rollback was performed." + nextStep
}
