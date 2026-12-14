package executionview

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/execution"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/present/changeplanview"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// possibleCauseWording は、原因の候補の文言を、原因の可能性と、その候補に当たるときに次にすることに分けたもの。
// 表示仕様がどの候補にも次にすることを同じ行に示すと定めるため、二つを別の項目に持ち、次にすることの書き忘れをテストで検出する。
type possibleCauseWording struct {
	possibility string
	nextStep    string
}

// identityMismatchText は、リポジトリ ID が承認したリポジトリと違うことを示す文。
// identityMismatchCauseText は、その可能性と次にすること。表示仕様は Precondition と not confirmed の行に同じことを示すと定める。
const (
	identityMismatchText      = "repository ID differs from the approved repository"
	identityMismatchCauseText = "; the repository may have been replaced by another repository with the same name; check the repository on GitHub, then run reco again"
)

// detailSeparator は、changeError が理由の行をつなぐ区切り。理由は CLI 仕様の出力先とエラーにある。
const detailSeparator = " | "

// WriteReport は、選択したすべての対象リポジトリの変更結果を、宣言順に表示仕様の apply の形式で書く。
// 注記は、先に完了した対象リポジトリの変更も GitHub に残るため、すべての対象リポジトリの記録から判定する。
// 対象リポジトリの変更結果の組み立てが reco の不具合で止まったら、その対象リポジトリだけを内部エラーの行にし、
// ほかの対象リポジトリの変更結果と注記は書き切って、内部エラーを error で返す。GitHub に適用した変更を示さずに終わらないため。
func WriteReport(w io.Writer, records []execution.RepositoryRecord) error {
	var b strings.Builder
	var all []execution.ChangeRecord
	var reportErr error
	completedRepositories := 0
	for _, r := range records {
		var repository strings.Builder
		if err := invariant.Catch(func() { writeRepositoryReport(&repository, r) }); err != nil {
			fmt.Fprintf(&b, "  %s\n    %s\n", r.Target(), reportInternalErrorLine)
			reportErr = errors.Join(reportErr, fmt.Errorf("show the change result of %s: %w", r.Target(), err))
		} else {
			b.WriteString(repository.String())
		}
		all = append(all, r.Changes()...)
		if r.Result() == execution.RepositoryCompleted {
			completedRepositories++
		}
	}
	if execution.AllCompleted(all) {
		fmt.Fprintf(&b, "\nApply complete.\nRepositories completed: %d\n", completedRepositories)
	}
	if note := changeNote(all); note != "" {
		b.WriteString("\n" + note + "\n")
	}
	_, err := io.WriteString(w, b.String())
	return errors.Join(reportErr, err)
}

// changeInternalErrorLine と reportInternalErrorLine は、reco の不具合で論理的な設定変更の実行が止まったことと、
// 対象リポジトリの変更結果を組み立てられなかったことを示す理由の行。不具合の内容は error が示し、利用者にはその全体を添えた報告を求める。
const (
	changeInternalErrorLine = "Internal error: reco stopped this change because of a bug in reco; the error output shows the details" + bugReportRequest
	reportInternalErrorLine = "Internal error: reco could not show this result because of a bug in reco; the error output shows the details" + bugReportRequest
	bugReportRequest        = "; report this bug at " + invariant.BugReportURL + " with the whole error output"
)

// writeRepositoryReport は、一つの対象リポジトリの変更結果を書く。
// 先行する対象リポジトリの異常で開始しなかった対象リポジトリは、どの論理的な設定変更も同じ理由の未実行で、
// 分けて示しても情報が増えないため、論理的な設定変更の数によらずリポジトリの行に一つ示す。
func writeRepositoryReport(b *strings.Builder, r execution.RepositoryRecord) {
	switch r.Result() {
	case execution.RepositoryNoChangeNeeded:
		fmt.Fprintf(b, "  %s: no change needed\n", r.Target())
	case execution.RepositoryCompleted:
		fmt.Fprintf(b, "  %s: %s\n", r.Target(), resultLabel(execution.ChangeCompleted))
	case execution.RepositoryStopped:
		fmt.Fprintf(b, "  %s: %s\n", r.Target(), resultLabel(execution.ChangeNotAttempted))
		writeDetails(b, "    ", []string{"Stopped: a preceding repository did not complete"})
	case execution.RepositoryNotCompleted:
		changes := r.Changes()
		if len(changes) == 1 {
			fmt.Fprintf(b, "  %s: %s\n", r.Target(), resultLabel(changes[0].Result()))
			writeDetails(b, "    ", details(changes[0]))
			return
		}
		fmt.Fprintf(b, "  %s\n", r.Target())
		for _, record := range changes {
			fmt.Fprintf(b, "    %s: %s\n", changeLabel(record.Change()), resultLabel(record.Result()))
			if record.Result() != execution.ChangeCompleted {
				writeDetails(b, "      ", details(record))
			}
		}
	}
}

// RepositoriesError は、宣言順で最初の完了以外の変更結果を error にする。すべて完了なら nil を返す。
// error を返すかは実行の記録の事実 (execution.AllCompleted) で決め、文言の組み立て (changeError) は必ず error を返す。
// Apply complete. を示す条件と同じ判定にし、示し方の変更で失敗が成功に変わらないようにするため。
// 停止した対象リポジトリは、その原因が先行する対象リポジトリの記録にあるため error を足さない。
// 停止した対象リポジトリより前には必ず完了以外を含む対象リポジトリがあり、最初の error で返せば停止の記録に届かない。
// error の文言の組み立てが reco の不具合で止まったら、その内部エラーを返す。更新のあとで止まらず、失敗の終了コードで終えるため。
func RepositoriesError(records []execution.RepositoryRecord) error {
	var all []execution.ChangeRecord
	var targets []repository.Reference
	for _, r := range records {
		for _, record := range r.Changes() {
			all = append(all, record)
			targets = append(targets, r.Target())
		}
	}
	if execution.AllCompleted(all) {
		return nil
	}
	i := slices.IndexFunc(all, func(record execution.ChangeRecord) bool { return record.Result() != execution.ChangeCompleted })
	var err error
	if caught := invariant.Catch(func() { err = changeError(all[i], targets[i]) }); caught != nil {
		return caught
	}
	return err
}

// changeError は、対象リポジトリ target の完了以外の変更結果 record を error にする。
// cause の文言は対象名と失敗した操作を含むため、設定と変更結果だけを前置する。cause がなければ対象名と理由を書く。
func changeError(record execution.ChangeRecord, target repository.Reference) error {
	result := record.Result()
	if cause := errors.Join(record.Cause(), record.InternalError()); cause != nil {
		return fmt.Errorf("change %s %s: %w", changeLabel(record.Change()), resultLabel(result), cause)
	}
	return fmt.Errorf("%s: change %s %s: %s", target, changeLabel(record.Change()), resultLabel(result), strings.Join(details(record), detailSeparator))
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

func resultLabel(r execution.ChangeResult) string {
	switch r {
	case execution.ChangeCompleted:
		return "completed"
	case execution.ChangeFailed:
		return "failed"
	case execution.ChangeNotAttempted:
		return "not attempted"
	}
	return invariant.UnhandledCase[string](r)
}

// details は、完了以外の変更結果の理由を表示の 1 行ずつで返す。
func details(record execution.ChangeRecord) []string {
	var lines []string
	switch {
	case record.UpdateStarted():
		lines = append(lines, updateRequestLines(record)...)
		lines = append(lines, "Desired state: "+confirmationText(record))
	case record.StoppedByPrecedingAnomaly():
		lines = append(lines, "Stopped: a preceding change did not complete")
	case record.Operation(0).Precondition().Outcome() != execution.PreconditionNotChecked:
		lines = append(lines, preconditionText(record.Change(), 0, record.Operation(0).Precondition()))
	}
	if record.InternalError() != nil {
		lines = append(lines, changeInternalErrorLine)
	}
	for _, cause := range record.PossibleCauses() {
		lines = append(lines, "Possible cause: "+possibleCauseText(cause))
	}
	for _, c := range record.UnexpectedOutsideChanges() {
		lines = append(lines, outsideChangeText(c))
	}
	return lines
}

// outsideChangeText は、変更対象外の設定の予期しない変化を Other settings: の行で返す。
func outsideChangeText(c execution.UnexpectedOutsideChange) string {
	return fmt.Sprintf("Other settings: %s changed %s -> %s (cause not determined)", outsideSettingName(c), outsideObservationText(c, c.Before()), outsideObservationText(c, c.After()))
}

// outsideSettingName は、比べた変更対象外の設定の名前を返す。省略した項目だけを比べたときは、設定の名前の下に項目のキーを続ける。
func outsideSettingName(c execution.UnexpectedOutsideChange) string {
	if c.Item() == "" {
		return c.Setting().String()
	}
	return c.Setting().String() + "." + string(c.Item())
}

// outsideObservationText は、変更対象外の設定の予期しない変化 c の観測結果 o を、変更予定の現在値と同じ表記で返す。
// 省略した項目だけを比べたときは、その項目の値で示す。デプロイ元制限の方式は方式の名前で示し、担当者の集合は login を示さない。
func outsideObservationText(c execution.UnexpectedOutsideChange, o execution.OutsideObservation) string {
	if !o.Observed() {
		return changeplanview.UnknownValueText
	}
	if mode, ok := o.Mode(); ok {
		return string(mode)
	}
	if c.Item() != "" {
		return changeplanview.ItemValueText(c.Item(), o.Value())
	}
	key := c.Setting().Key()
	if key == setting.EnvironmentReviewerSet {
		return changeplanview.ValueText(key, setting.ReviewerSetValue(o.Value().ReviewerSet().WithoutLogins()))
	}
	return changeplanview.ValueText(key, o.Value())
}

// updateRequestRow は、変更結果の Update request の 1 行が表す、続けて並ぶ更新操作のまとまり。
// operation は先頭の更新操作で、sends はその更新エンドポイントの契約の送る部分、patterns は個別パターンの更新操作のときだけ意味を持つ、まとめた要素の実行順の並び。
// precondition は、まとまりの中に変更前提の不成立で開始しなかった更新操作があるときの、その理由の行である。
type updateRequestRow struct {
	operation    changeplan.UpdateOperation
	sends        settingdef.SentPart
	patterns     []setting.DeploymentPattern
	outcome      string
	precondition string
}

// updateRequestLines は、開始した論理的な設定変更の更新操作の結果を表示の行で返す。
// 更新操作が一つなら、どの更新操作かを示さずに 1 行で示す。
// 二つ以上なら更新操作の結果を実行順に示し、開始しなかった更新操作は、変更前提を確かめていれば、それを含む行の次に不成立の理由の行を続ける。
// 個別パターンの更新操作は数が多くなり得るため、加えるか取り除くかと結果が同じで続けて並ぶものを 1 行にまとめる。
func updateRequestLines(record execution.ChangeRecord) []string {
	change := record.Change()
	if len(change.Operations) == 1 {
		return []string{"Update request: " + updateOutcomeText(record.Operation(0).Update())}
	}
	definitions := settingdef.All()
	var rows []updateRequestRow
	for i, operation := range change.Operations {
		o := record.Operation(i)
		outcome := "not started"
		if o.Started() {
			outcome = updateOutcomeText(o.Update())
		}
		last := len(rows) - 1
		sends := definitions.ContractOf(operation.Endpoint).Sends
		// 個別パターンの更新操作は、個別パターンを一つだけ送る (changeplan が承認の前に確かめる)
		pattern, changesPattern := operation.SentValues[0].DeploymentPattern()
		switch {
		case !changesPattern:
			rows = append(rows, updateRequestRow{operation: operation, sends: sends, outcome: outcome})
		case last >= 0 && rows[last].operation.Endpoint.Same(operation.Endpoint) && rows[last].outcome == outcome:
			rows[last].patterns = append(rows[last].patterns, pattern)
		default:
			rows = append(rows, updateRequestRow{operation: operation, sends: sends, patterns: []setting.DeploymentPattern{pattern}, outcome: outcome})
		}
		if !o.Started() && o.Precondition().Outcome() != execution.PreconditionNotChecked {
			rows[len(rows)-1].precondition = preconditionText(change, i, o.Precondition())
		}
	}
	var lines []string
	for _, row := range rows {
		lines = append(lines, fmt.Sprintf("Update request (%s): %s", updateRequestLabel(row.operation, row.sends, row.patterns), row.outcome))
		if row.precondition != "" {
			lines = append(lines, row.precondition)
		}
	}
	return lines
}

// updateRequestLabel は、Update request の行の括弧の中に示す対象を返す。
// 個別パターンの更新操作は、変える管理設定がまとまりの中で同じため、加えるか取り除くかと要素 patterns で示す。要素は plan と同じ表記にする。
// それ以外の更新操作は、更新操作の管理の単位の名前で示す。どちらかは、更新エンドポイントの契約の送る部分 sends で決まる。
func updateRequestLabel(operation changeplan.UpdateOperation, sends settingdef.SentPart, patterns []setting.DeploymentPattern) string {
	switch sends {
	case settingdef.SentWholeValue:
		return operation.Unit().String()
	case settingdef.SentElementToAdd:
		return "patterns to add " + changeplanview.DeploymentPatternsText(patterns)
	case settingdef.SentElementToRemove:
		return "patterns to remove " + changeplanview.DeploymentPatternsText(patterns)
	}
	return invariant.UnhandledCase[string](sends)
}

// possibleCauseText は、原因の候補の種類 kind の文言を、原因の可能性と次にすることを 1 行につないで返す。
func possibleCauseText(kind settingdef.PossibleCauseKind) string {
	wording := possibleCauseWordingOf(kind)
	return wording.possibility + "; " + wording.nextStep
}

// possibleCauseWordingOf は、原因の候補の種類 kind の文言を返す。候補を添える条件は実行が設定の定義から導く。
// 処理が終わっていない候補は、受け付けたあとも処理を続ける設定を持つ更新エンドポイントが CodeQL の Default setup だけのため、その構成の検証の実行を名指す。
func possibleCauseWordingOf(kind settingdef.PossibleCauseKind) possibleCauseWording {
	switch kind {
	case settingdef.CauseAutoMergeUnavailable:
		return possibleCauseWording{
			"auto-merge is not available for private repositories on GitHub Free, where GitHub may accept the update without applying it",
			"if so, set allow_auto_merge to false or remove it from the configuration file",
		}
	case settingdef.CauseWikiUnavailable:
		return possibleCauseWording{
			"wikis are not available for private repositories on GitHub Free, where GitHub may accept the update without applying it",
			"if so, set has_wiki to false or remove it from the configuration file",
		}
	case settingdef.CauseEnvironmentCreatedByWorkflow:
		return possibleCauseWording{
			"a workflow that references the environment may have run after the deletion, where GitHub creates an environment of the same name",
			"remove the references to the environment from the workflows, then run reco plan and apply again",
		}
	case settingdef.CauseProcessingNotFinished:
		return possibleCauseWording{
			"GitHub may not have finished the code scanning default setup run, after which it applies the change",
			"wait for the CodeQL Setup run in GitHub Actions to finish, then run reco plan to check",
		}
	case settingdef.CauseNoEligibleReviewer:
		return possibleCauseWording{
			"the declared reviewers may include no one who can review deployments, such as only IDs of users that do not exist",
			"correct the IDs and apply again",
		}
	case settingdef.CauseProtectionRuleUnavailableOnPlan:
		return possibleCauseWording{
			"the plan of the repository owner may not allow required reviewers or wait timers on private repositories, where GitHub rejects even an update that removes them",
			"if so, remove this setting of the environment from the configuration file",
		}
	case settingdef.CauseAdminBypassHandlingChanged:
		return possibleCauseWording{
			"GitHub may have changed how it handles can_admins_bypass, which its REST API documentation does not list",
			"remove can_admins_bypass from the configuration file and set it in the environment settings on GitHub",
		}
	case settingdef.CauseVariableNameTaken:
		return possibleCauseWording{
			"a variable of the same name, ignoring case, may have been created after reco read the variables just before the update",
			"run reco plan to see the current value",
		}
	case settingdef.CauseVariableLimitReached:
		return possibleCauseWording{
			"the value may exceed 48,000 bytes, or the variables may have reached the limit of GitHub (500 for a repository, 100 for an environment)",
			"shorten the value or remove unneeded variables on GitHub, then apply again",
		}
	case settingdef.CauseVariableValueTooLarge:
		return possibleCauseWording{
			"the value may exceed 48,000 bytes, the limit of GitHub",
			"shorten the value and apply again",
		}
	case settingdef.CauseOIDCClaimKeyNotAccepted:
		return possibleCauseWording{
			"include_claim_keys may contain a key that GitHub does not accept, such as a key with uppercase letters or one that GitHub does not define",
			"correct the keys and apply again",
		}
	case settingdef.CauseDefaultSetupLanguageNotAccepted:
		return possibleCauseWording{
			"languages may contain a name that GitHub does not use or a language that the repository does not contain",
			"correct languages and apply again",
		}
	case settingdef.CauseDefaultSetupNeedsActions:
		return possibleCauseWording{
			"GitHub Actions may be disabled for the repository, where GitHub rejects configuring default setup",
			"enable GitHub Actions, then run reco plan and apply again",
		}
	case settingdef.CauseDefaultSetupRunInProgress:
		return possibleCauseWording{
			"another default setup configuration may still be running, during which GitHub rejects a different configuration",
			"wait for the CodeQL Setup run in GitHub Actions to finish, then run reco plan and apply again",
		}
	case settingdef.CauseRulesetNameTaken:
		return possibleCauseWording{
			"a ruleset of the same name, ignoring case, may have been created after reco read the rulesets just before the update",
			"run reco plan, which then no longer shows this ruleset as a creation",
		}
	case settingdef.CauseRulesetValueNotAccepted:
		return possibleCauseWording{
			"GitHub may not accept a declared value, such as a bypass actor, the integration_id of an app not installed on the repository, " +
				"or a required deployment environment that no longer exists",
			"correct the value and apply again",
		}
	case settingdef.CausePrerequisiteNotSatisfied:
		return possibleCauseWording{
			"a setting that this update requires may have changed after approval, and GitHub rejects the update until that setting is restored",
			"run reco plan to see whether the change can still be applied",
		}
	case settingdef.CauseDestinationRemoved:
		return possibleCauseWording{
			"the target of this update, or the environment it belongs to, may have been deleted after reco read it just before the update",
			"run reco plan to see the current state",
		}
	case settingdef.CauseImmutableSubjectEnforced:
		return possibleCauseWording{
			"GitHub may enforce the immutable subject on this repository, as it does for repositories created, renamed, or transferred after July 15, 2026, " +
				"and keep use_immutable_subject true while accepting false",
			"run reco plan to check that use_immutable_subject is still true, and if so, set it to true or remove it from the configuration file",
		}
	case settingdef.CauseIneligibleReviewersDropped:
		return possibleCauseWording{
			"GitHub may have dropped declared reviewers who cannot review deployments, such as IDs of users that do not exist or users without access to the repository",
			"run reco plan to see the current reviewers, check those IDs and the access of those users to the repository, then apply again",
		}
	}
	return invariant.UnhandledCase[possibleCauseWording](kind)
}

// preconditionText は、論理的な設定変更 change の index 番目の更新操作の変更前提が成立しなかった理由 check を表示の 1 行で返す。
// 後続の更新操作の関係する現在値の変化は、先行する更新操作の反映の遅れでも外部主体の変更でも起き、
// 値が承認のあとに変わったとは限らないため、予定どおりの値でないことを示す。
// 先頭の更新操作の承認時に予定した値が、先行する論理的な設定変更の結果 (有効にした Actions) の場合も、
// その変更は完了を確かめていて観測し直しの対象にしないため、原因を断定せずに関係する現在値の変化として示す。
// ただし、後続の更新操作でも、承認時に観測した Environment そのものを基準にした変化は、先行する更新操作が変えるものではないため、承認のあとの変化として示す。
// この実行が先に作成した Environment の基準 (同じ論理的な設定変更か、先行する論理的な設定変更による作成) は、
// 値ではなく作成した Environment の存在と同一性のため、先頭の更新操作でも、予定どおりの値ではなく、予定どおりの Environment でないことを示す。
// 不成立の確認結果だけを受け取るため、変更前提が成立した確認結果と確かめていない確認結果は止まる。
func preconditionText(change changeplan.LogicalChange, index int, check execution.PreconditionCheck) string {
	changed := check.ChangedSetting()
	switch check.Outcome() {
	case execution.PreconditionUnconfirmed:
		return "Precondition: " + observationFailureText(check.OperationFailure())
	case execution.PreconditionIdentityMismatch:
		return "Precondition: " + identityMismatchText + identityMismatchCauseText
	case execution.PreconditionCurrentValueChanged:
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
	case execution.PreconditionDeclaredBranchAbsent:
		return "Precondition: branch " + strconv.Quote(check.AbsentBranch()) + " does not exist on GitHub"
	default:
		return invariant.Violated[string]("executionview: %s has no reason for not starting the update", change.Operations[index].Unit().String())
	}
}

// expectsEnvironmentCreatedInRun は、operation の変更前提が、この実行が先に作成した Environment を基準にするかを返す。
func expectsEnvironmentCreatedInRun(operation changeplan.UpdateOperation) bool {
	return slices.ContainsFunc(operation.PreconditionBases, func(basis changeplan.PreconditionBasis) bool {
		return basis.EnvironmentIdentityBasis.IsCreatedByPrecedingOperation() || basis.EnvironmentIdentityBasis.IsCreatedByPrecedingChange()
	})
}

// observationFailureText は、変更前提か期待状態を確かめる観測操作の失敗 f の表示を、原因で分けて返す。
// 中断かどうかは、JSON の完了を妨げた最初の出来事と食い違わないよう、同じ失敗の中断の有無から選ぶ。
// アーカイブ済みのリポジトリでは読み取りが成功したうえで観測を打ち切っているため、読み取りの失敗と分ける。
func observationFailureText(f execution.OperationFailure) string {
	if f.Interrupted() {
		return "not confirmed (interrupted)"
	}
	if errors.Is(f.Err(), observation.ErrArchivedRepository) {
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
	case github.UpdateUnknown:
		return "unknown"
	}
	return invariant.UnhandledCase[string](u)
}

// confirmationText は、更新操作の結果に応じた期待状態の確認結果の表示を返す。
// 成否不明のときの一致は、更新操作の成否が判明したことにならないため、その旨を添える。
// 二つ以上の管理設定をまとめた論理的な設定変更の不一致にだけ、一致しなかった管理設定を添える (表示仕様の Desired state: の区分)。
func confirmationText(record execution.ChangeRecord) string {
	confirmation := record.Confirmation()
	switch confirmation.Outcome() {
	case execution.DesiredStateMatched:
		if record.HasUnknownOutcome() {
			return "matches (update outcome still unknown)"
		}
		return "matches"
	case execution.DesiredStateMismatched:
		if len(record.Change().ManagedSettings) == 1 {
			return "does not match"
		}
		return "does not match (" + mismatchedSettingsText(confirmation.Mismatched()) + ")"
	case execution.DesiredStateObservationFailed:
		return observationFailureText(confirmation.OperationFailure())
	case execution.DesiredStateIdentityMismatch:
		return "not confirmed (" + identityMismatchText + ")" + identityMismatchCauseText
	case execution.DesiredStateUnavailable:
		unit, reason := confirmation.UnavailableSetting()
		return unavailableConfirmationText(confirmation.FailureKind(), unit, reason)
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

// unavailableConfirmationText は、期待値と比べる管理設定 unit が理由 reason で観測不能だったことによる確認失敗の表示を、確認失敗の形 failure で分けて返す。
func unavailableConfirmationText(failure execution.ConfirmationFailureKind, unit setting.Unit, reason observation.UnavailableReason) string {
	switch failure {
	case execution.ConfirmationFailureNotInEffect:
		return notInEffectText(unit, reason)
	case execution.ConfirmationFailureNotConfirmed:
		return notConfirmedText(unit, reason)
	}
	return invariant.UnhandledCase[string](failure)
}

// notInEffectText は、管理設定 unit が理由 reason で観測不能で、設定が効いていないことが確定した確認失敗の表示を返す。
// 理由だけでは文言が決まらないため、観測不能だった管理設定の種類からも選び、観測が作らない組は既定の文言で埋めずに止まる。
func notInEffectText(unit setting.Unit, reason observation.UnavailableReason) string {
	switch reason := reason.(type) {
	case observation.UnverifiableReason:
		switch reason {
		case observation.UnverifiableUninterpretedParts:
			// 削除した名前の Ruleset が残っていた場合で、値は比べられなくても、存在することで削除が効いていないと分かる
			if unit.Key() == setting.RulesetResource {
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
	return invariant.Violated[string]("executionview: no not-in-effect text for unavailable reason %v of %s", reason, unit.String())
}

// notConfirmedText は、管理設定 unit が理由 reason で観測不能で、reco が確かめられなかった確認失敗の表示を返す。観測が作らない組は既定の文言で埋めずに止まる。
func notConfirmedText(unit setting.Unit, reason observation.UnavailableReason) string {
	switch reason := reason.(type) {
	case observation.UnverifiableReason:
		switch reason {
		case observation.UnverifiableExistenceUnknown:
			switch {
			case unit.Key() == setting.RulesetResource:
				return existenceUnknownText("a", "ruleset")
			case unit.Key().HasEnvironmentName():
				return existenceUnknownText("an", "environment")
			}
		case observation.UnverifiableUninterpretedParts:
			if unit.Key() == setting.RulesetResource {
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
	return invariant.Violated[string]("executionview: no not-confirmed text for unavailable reason %v of %s", reason, unit.String())
}

// existenceUnknownText は、GitHub に宣言した名前と比べられない名前の kind (ruleset か environment) があり、その存在を確かめられない確認失敗の表示を返す。
// article は kind に付ける不定冠詞 (a か an)。
func existenceUnknownText(article, kind string) string {
	return "not confirmed (" + article + " " + kind + " on GitHub has a name that reco cannot compare with the declared one, such as one with non-ASCII characters, so reco cannot tell whether this " + kind + " exists)"
}

func writeDetails(b *strings.Builder, indent string, lines []string) {
	for _, line := range lines {
		b.WriteString(indent + line + "\n")
	}
}

// changeNote は、変更結果の末尾に添える注記を返す。添えないときは空文字列を返す。
// 状態を変えた可能性のある更新操作がなければ、更新後の観測をしないのと同じ判断で、適用済みの変更が残らないとして添えない。
// 先に完了した変更のあとで止まった場合も適用済みの変更が残るため、最後の記録だけでなく、すべての記録から選ぶ。
func changeNote(records []execution.ChangeRecord) string {
	changed, unknown := false, false
	for _, record := range records {
		changed = changed || record.MayHaveChangedState()
		unknown = unknown || record.HasUnknownOutcome()
	}
	if !changed || execution.AllCompleted(records) {
		return ""
	}
	const nextStep = " Run reco plan to see the remaining changes."
	if unknown {
		return "Note: No automatic retry was performed." + nextStep
	}
	return "Note: Some changes may already have been applied. No automatic rollback was performed." + nextStep
}
