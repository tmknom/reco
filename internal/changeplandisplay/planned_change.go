// Package changeplandisplay は、複数の操作が同じ形で示す表示のうち、変更計画の概念で決まるものを持つ。
package changeplandisplay

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

const unreadWhileDisabled = "reco cannot read them while GitHub Actions is disabled"

// UnknownValueText は、GitHub が reco の知らない値を返した設定の値の表記。表示仕様は、変更予定の現在値と、変更対象外の設定の予期しない変化の値に同じ表記を使う。
const UnknownValueText = "(unknown value)"

// PlannedChangeText は、変更予定を表示仕様の現在 -> 期待値の形で返し、適用不能の理由、変更予定の注記、再開する設定、副作用をその下に添える。
// 末尾に改行を含む複数行になりうる。一致は空文字列を返す。
func PlannedChangeText(s changeplan.SettingPlan) string {
	if s.Unit.Key == setting.RulesetResource {
		return rulesetChangeText(s)
	}
	var b strings.Builder
	var current string
	switch s.Result {
	case changeplan.Match:
		return ""
	case changeplan.Mismatch:
		observed, _ := s.Observed.Value()
		current = observed.String()
	case changeplan.NotComparable:
		current = repositoryStateText(s.Observed.UnavailableReason())
	}
	desired := s.Desired.String()
	if s.Unit.Key == setting.EnvironmentReviewerSet {
		desired = desiredReviewersWithLogins(s).String()
	}
	if s.EnablesActionsByPolicy() {
		desired += " (enables GitHub Actions)"
	}
	if showsValuesOnSeparateLines(s) {
		fmt.Fprintf(&b, "  %s:\n    %s\n    -> %s\n", s.Unit.String(), current, desired)
	} else {
		fmt.Fprintf(&b, "  %s: %s -> %s\n", s.Unit.String(), current, desired)
	}
	b.WriteString(environmentDeletedValueLines(s))
	b.WriteString(deploymentPatternChangesText(s))
	b.WriteString(reviewerChangesText(s))
	b.WriteString(topicChangesText(s))
	if s.Applicability.IsNotApplicable() {
		fmt.Fprintf(&b, "    Applicability: not applicable (%s)\n", notApplicableReasonText(s))
	}
	b.WriteString(uninterpretedPartsLines(s))
	for _, note := range s.Notes() {
		fmt.Fprintf(&b, "    Note: %s\n", plannedChangeNoteText(note))
	}
	if len(s.ResumedSettings) > 0 {
		fmt.Fprintf(&b, "    Previous settings: %s\n", resumedSettingsText(s.Unit.Key, s.ResumedSettings))
	}
	for _, effect := range s.SideEffects {
		fmt.Fprintf(&b, "    Side effect: %s\n", sideEffectText(s, effect))
	}
	return b.String()
}

// uninterpretedPartsLines は、解釈しなかったものを1行に一つずつ、適用不能の行の下の字下げで返す。
// 解釈しなかったものは、理由が解釈しない部分であることと一つ以上あることが一致しなければ、扱えない部分を示さずに承認を求め得るため止まる。
func uninterpretedPartsLines(s changeplan.SettingPlan) string {
	if (s.Applicability.Reason() == changeplan.NotApplicableUninterpretedParts) != (len(s.UninterpretedParts) > 0) {
		return invariant.Violated[string]("changeplandisplay: %s has %d uninterpreted parts for not-applicable reason %d", s.Unit.String(), len(s.UninterpretedParts), int(s.Applicability.Reason()))
	}
	var b strings.Builder
	for _, part := range s.UninterpretedParts {
		fmt.Fprintf(&b, "      %s\n", part.String())
	}
	return b.String()
}

// repositoryStateText は、比較不能な変更予定の現在に示す、観測不能の理由から分かる状態を返す。
func repositoryStateText(reason github.UnavailableReason) string {
	switch reason {
	case github.UnavailableActionsDisabled:
		return "(GitHub Actions disabled)"
	case github.UnavailableNotSelected:
		return "(not in use)"
	case github.UnavailablePublicRepository:
		return "(public repository)"
	case github.UnavailableEnvironmentAbsent:
		return "(environment absent)"
	case github.UnavailableNameUndetermined:
		return "(existence unknown)"
	case github.UnavailablePrivateRepository:
		return "(private repository)"
	case github.UnavailableUninterpretedParts:
		return "(uninterpreted parts)"
	case github.UnavailableUnknownValue:
		return UnknownValueText
	case github.UnavailableNotReturned:
		return "(not returned)"
	case github.UnavailableDefaultSetupNotConfigured:
		return "(default setup not configured)"
	case github.UnavailableArchivedRepository:
		return "(archived repository)"
	}
	return invariant.UnhandledCase[string](reason)
}

// notApplicableReasonText は、適用不能の理由を、成り立っていない条件と設定ファイルの直し方を示す文で返す。
// 公開範囲の理由は複数の設定が持つため、直し方に挙げるキーを s の管理の単位から決める。
func notApplicableReasonText(s changeplan.SettingPlan) string {
	key := s.Unit.Key
	switch s.Applicability.Reason() {
	case changeplan.NotApplicableActionsRemainDisabled:
		return "GitHub Actions is disabled; declare enabled: true or allowed_actions to enable it"
	case changeplan.NotApplicablePublicRepository:
		return "the repository is public; remove " + removalKeyName(key) + ", which applies only to private repositories"
	case changeplan.NotApplicableNameUndetermined:
		if key == setting.RulesetResource {
			return "a ruleset on GitHub has a name reco cannot compare, such as one with non-ASCII characters; remove this ruleset from the configuration"
		}
		return "an environment on GitHub has a name reco cannot compare, such as one with non-ASCII characters; remove this environment from the configuration"
	case changeplan.NotApplicableDependabotAlertsRemainDisabled:
		return "Dependabot alerts is disabled; declare dependabot_alerts: true to enable it"
	case changeplan.NotApplicablePrivateRepository:
		// GitHub が非公開リポジトリに適用しない設定は、reco が管理しないのではなく、適用されないことを示す
		if key == setting.ForkPullRequestApproval {
			return "the repository is private; remove " + removalKeyName(key) + ", which applies only to public repositories"
		}
		return "the repository is private; remove " + unobservableRepositoryRemovalKeyName(key) + ", which reco manages only on public repositories"
	case changeplan.NotApplicableSecretScanningRemainsDisabled:
		return "Secret scanning is disabled; declare secret_scanning: true to enable it"
	case changeplan.NotApplicableSecretScanningUnknown:
		return "GitHub returned a value of secret_scanning that reco does not know; remove secret_scanning_push_protection from the configuration"
	case changeplan.NotApplicableNoMergeMethodEnabled:
		return noMergeMethodEnabledText(s.Applicability.UnmanagedSettings())
	case changeplan.NotApplicableUninterpretedParts:
		if key == setting.EnvironmentResource {
			return "the environment on GitHub has protection rules that reco does not interpret; remove this environment from the configuration"
		}
		return "the ruleset on GitHub contains parts that reco does not interpret; remove this ruleset from the configuration"
	case changeplan.NotApplicableAboveMaximumAllowed:
		maximum := s.Applicability.MaximumAllowed()
		return fmt.Sprintf("%d days exceeds the maximum of %d days that GitHub allows for this repository; declare %s: %d or less", s.Desired.RetentionDays(), maximum, key.DeclaredKeyName(), maximum)
	case changeplan.NotApplicableNoReviewers:
		return "the environment would have no required reviewers, which GitHub requires to set prevent_self_review; declare reviewers with at least one reviewer or remove prevent_self_review"
	case changeplan.NotApplicableMergeMethodRemainsDisabled:
		if method, ok := key.CorrespondingMergeMethod(); ok {
			methodName, name := method.DeclaredKeyName(), key.DeclaredKeyName()
			return methodName + " is disabled, and GitHub does not accept changes to " + name + " while it is disabled; declare " + methodName + ": true or remove " + name
		}
	case changeplan.NotApplicableUnknownValue:
		if key == setting.EnvironmentResource {
			return "the environment on GitHub has a value that reco does not know; remove this environment from the configuration"
		}
		return "GitHub returned a value that reco does not know; remove " + removalKeyName(key) + " from the configuration"
	case changeplan.NotApplicableNotReturned:
		return "GitHub did not return the value; remove " + key.DeclaredKeyName() + " from the configuration"
	case changeplan.NotApplicableDefaultSetupNotConfigured:
		return "the default setup is not configured; declare state: configured to configure it, or remove " + removalKeyName(key)
	case changeplan.NotApplicableAbsentDeploymentEnvironments:
		return "required_deployment_environments has environments that would not exist on GitHub at the update: " + quotedStringsText(s.Applicability.AbsentEnvironments()) +
			"; declare them in environments without state: absent, or remove them from required_deployment_environments"
	case changeplan.NotApplicableDeclaredBranchAbsent:
		return fmt.Sprintf("the branch %s does not exist on GitHub, and reco does not create branches; create the branch and run again, or declare %s with an existing branch", s.Desired.String(), key.DeclaredKeyName())
	case changeplan.NotApplicableArchivedRepository:
		// GitHub が解除のあとに戻す値は解除する前に読めないため、この設定を外して解除だけを先に適用させる
		name := unobservableRepositoryRemovalKeyName(key)
		return "the repository is archived; unarchive it first by applying general.archived: false without " + name + ", then run plan again, or remove " + name
	case changeplan.NotApplicableRepositoryRemainsArchived:
		removal := "remove " + removalKeyName(key)
		if key == setting.RulesetResource {
			removal = "remove this ruleset from the configuration"
		}
		return "the repository is archived, and GitHub rejects this change while it is archived; declare general.archived: false to unarchive it, or " + removal
	}
	return invariant.Violated[string]("changeplandisplay: undefined not-applicable reason %d", int(s.Applicability.Reason()))
}

// removalKeyName は、key の宣言を消すときに消すキーの名前を返す。
// 唯一のキーだけを消すと値のないマッピングが残る設定では、そのマッピングのキーを返す。
// Default setup の状態は、観測できなければ下位の設定も同じ理由で観測できず、マッピングの全体を管理できないため、マッピングのキーを返す。
// 下位の設定は、ほかのキーと一緒に書けるため自分のキーを返し、ほかのキーが残らないときに値のないマッピングを残さないよう、マッピングごと消すことを添える。
func removalKeyName(key setting.Key) string {
	switch {
	case key == setting.ActionsAccessLevel:
		return "access"
	case key == setting.ForkPullRequestApproval:
		return "fork_pr_contributor_approval"
	case key == setting.DefaultSetupState:
		return "code_scanning_default_setup"
	case slices.Contains(setting.DefaultSetupSettingsUnderState(), key):
		return key.DeclaredKeyName() + " (or code_scanning_default_setup if no other key remains)"
	default:
		return key.DeclaredKeyName()
	}
}

// unobservableRepositoryRemovalKeyName は、リポジトリの公開範囲かアーカイブ状態のために観測できない設定 key の宣言を消すときに消すキーの名前を返す。
// このとき Default setup の4設定は同じ理由で観測できず、マッピングの全体を管理できないため、どの設定でもマッピングごと消させる。
func unobservableRepositoryRemovalKeyName(key setting.Key) string {
	if key.Area() == setting.AreaCodeScanningDefaultSetup {
		return "code_scanning_default_setup"
	}
	return removalKeyName(key)
}

// noMergeMethodEnabledText は、更新後に有効なマージ方式が残らない理由を、無効のまま残るマージ方式と、そのどれかを有効にする宣言で返す。
// 変更予定のマージ方式は宣言されているため、無効のまま残るのは 1 つか 2 つである。
func noMergeMethodEnabledText(keys []setting.Key) string {
	names := make([]string, len(keys))
	for i, key := range keys {
		names[i] = key.DeclaredKeyName()
	}
	switch len(names) {
	case 1:
		return names[0] + " is disabled, so no merge method would remain enabled; declare " + names[0] + ": true to enable it"
	case 2:
		return names[0] + " and " + names[1] + " are disabled, so no merge method would remain enabled; declare " +
			names[0] + ": true or " + names[1] + ": true to enable one of them"
	}
	return invariant.Violated[string]("changeplandisplay: %d merge methods left disabled", len(names))
}

// resumedSettingsText は、変更予定の設定 changed が再開させる設定 keys を、Previous settings: の行の文で返す。
// 設定の名前は英語の列挙にし、値を示せない理由の代名詞を挙げる設定の数に合わせる。
func resumedSettingsText(changed setting.Key, keys []setting.Key) string {
	names := make([]string, len(keys))
	for i, key := range keys {
		names[i] = key.DeclaredKeyName()
	}
	var listed string
	switch len(names) {
	case 1:
		listed = names[0]
	case 2:
		listed = strings.Join(names, " and ")
	default:
		listed = strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1]
	}
	values, pronoun := "values", "them"
	if len(names) == 1 {
		values, pronoun = "value", "it"
	}
	if changed == setting.Archived {
		return "GitHub resumes " + listed + " with the " + values + " from before the repository was archived (reco cannot read " + pronoun + " while the repository is archived)"
	}
	return "GitHub Actions resumes with " + listed + " kept from before it was disabled (reco cannot read " + pronoun + " while GitHub Actions is disabled)"
}

// sideEffectText は、副作用を Side effect: の行の文で返す。
// 失われる値を観測できなかったときは、値を推測せずに失われる可能性だけを示す。
// Dependency graph は reco が観測しない設定のため、現在値を示さない。
// 変数と Secret の副作用は、一覧を持たない副作用の種類のため、s の失われるものから読む。
func sideEffectText(s changeplan.SettingPlan, effect changeplan.SideEffect) string {
	switch effect.Kind {
	case changeplan.SideEffectSelectedActionsDiscarded:
		if lost, ok := effect.Observed.Value(); ok {
			return "GitHub discards the current selected_actions (" + lost.String() + ")"
		}
		return `GitHub may discard selected_actions if allowed_actions was "selected" before GitHub Actions was disabled (` + unreadWhileDisabled + `)`
	case changeplan.SideEffectPreventSelfReviewDiscarded:
		// 計画時に真と観測した値だけを副作用にするため、観測値は必ずある
		current, _ := effect.Observed.Value()
		return "GitHub also discards prevent_self_review, which is currently " + current.String()
	case changeplan.SideEffectDependencyGraphEnabled:
		return "GitHub also enables the dependency graph"
	case changeplan.SideEffectDependencyGraphDisabled:
		return "GitHub also disables the dependency graph"
	case changeplan.SideEffectSecurityUpdatesDisabled:
		// 計画時に有効と観測した値だけを副作用にするため、観測値は必ずある
		current, _ := effect.Observed.Value()
		return "GitHub also disables dependabot_security_updates, which is currently " + current.String()
	case changeplan.SideEffectPushProtectionDisabled:
		// 観測値は計画時に有効と観測した値である
		if current, ok := effect.Observed.Value(); ok {
			return "GitHub also disables secret_scanning_push_protection, which is currently " + current.String()
		}
		reason := effect.Observed.UnavailableReason()
		if reason == github.UnavailableArchivedRepository {
			return "GitHub may also disable secret_scanning_push_protection (reco cannot read it while the repository is archived)"
		}
		if reason == github.UnavailableUnknownValue {
			return "GitHub may also disable secret_scanning_push_protection (reco does not know its current value)"
		}
		return invariant.Violated[string]("changeplandisplay: push protection side effect is unavailable for an unexpected reason %d", int(reason))
	case changeplan.SideEffectDependabotAlertsStoppedWhileArchived:
		return stoppedWhileArchivedText("dependabot_alerts", effect.Observed)
	case changeplan.SideEffectSecurityUpdatesStoppedWhileArchived:
		return stoppedWhileArchivedText("dependabot_security_updates", effect.Observed)
	case changeplan.SideEffectPushProtectionStoppedWhileArchived:
		return stoppedWhileArchivedText("secret_scanning_push_protection", effect.Observed)
	case changeplan.SideEffectDefaultSetupLanguagesDiscarded:
		return defaultSetupDiscardedText("languages", effect.Observed)
	case changeplan.SideEffectDefaultSetupQuerySuiteDiscarded:
		return defaultSetupDiscardedText("query_suite", effect.Observed)
	case changeplan.SideEffectDefaultSetupThreatModelDiscarded:
		return defaultSetupDiscardedText("threat_model", effect.Observed)
	case changeplan.SideEffectEnvironmentVariablesDeleted:
		return "GitHub also deletes the environment variables " + environmentVariablesText(sideEffectEnvironmentDeletionLoss(s).Variables)
	case changeplan.SideEffectEnvironmentSecretsDeleted:
		return "GitHub also deletes the environment secrets " + environmentSecretsText(sideEffectEnvironmentDeletionLoss(s).Secrets) + " (reco cannot read their values)"
	}
	return invariant.UnhandledCase[string](effect.Kind)
}

// stoppedWhileArchivedText は、アーカイブする変更で、アーカイブのあいだ止まる設定 name の副作用の文を返す。
// 計画時に有効と観測した値は現在の値として示し、知らない値の観測不能は、値を推測せずに止まる可能性だけを示す。
// 止まる設定の副作用は、観測値か知らない値の観測不能のどちらかのため、ほかの理由は別の文言で黙って示さないよう止まる。
func stoppedWhileArchivedText(name string, observed github.SettingObservation[setting.Value]) string {
	if current, ok := observed.Value(); ok {
		return "GitHub stops " + name + ", which is currently " + current.String() + ", until the repository is unarchived"
	}
	if reason := observed.UnavailableReason(); reason != github.UnavailableUnknownValue {
		return invariant.Violated[string]("changeplandisplay: %s stopped while archived is unavailable for an unexpected reason %d", name, int(reason))
	}
	return "GitHub may stop " + name + " until the repository is unarchived (reco does not know its current value)"
}

// defaultSetupDiscardedText は、Default setup を未構成にする変更で失われる設定 name の副作用の文を返す。
// 知らない値の観測不能は、値を推測せずに失われることだけを示す。
// 構成済みと観測した Default setup の3設定は、観測値か知らない値の観測不能のどちらかのため、ほかの理由は別の文言で黙って示さないよう止まる。
func defaultSetupDiscardedText(name string, observed github.SettingObservation[setting.Value]) string {
	if current, ok := observed.Value(); ok {
		return "GitHub discards the current " + name + " of the default setup (" + current.String() + ")"
	}
	if reason := observed.UnavailableReason(); reason != github.UnavailableUnknownValue {
		return invariant.Violated[string]("changeplandisplay: %s of the default setup is unavailable for an unexpected reason %d", name, int(reason))
	}
	return "GitHub discards the current " + name + " of the default setup (reco does not know its current value)"
}

// sideEffectEnvironmentDeletionLoss は、一覧を持たない副作用の種類を示す計画 s から、一覧を読む削除で失われるものを返す。
// 持たない計画の副作用は、一覧を示せないため止まる。
func sideEffectEnvironmentDeletionLoss(s changeplan.SettingPlan) changeplan.EnvironmentDeletionLoss {
	if s.EnvironmentDeletionLoss == nil {
		return invariant.Violated[changeplan.EnvironmentDeletionLoss]("changeplandisplay: %s has an environment side effect without the environment deletion loss", s.Unit.String())
	}
	return *s.EnvironmentDeletionLoss
}

// plannedChangeNoteText は、変更予定の注記を Note: の行の文で返す。文言は設定の意味の事実だけを述べ、評価を含めない。
func plannedChangeNoteText(note changeplan.PlannedChangeNote) string {
	switch note {
	case changeplan.NoteForkWorkflowsGetWriteTokens:
		return "Workflows triggered by pull requests from forks get a GITHUB_TOKEN with write permissions"
	case changeplan.NoteForkWorkflowsGetSecretsAndVariables:
		return "Workflows triggered by pull requests from forks can use secrets and variables"
	case changeplan.NoteOIDCSubjectChanges:
		return "This changes how the subject claim of OIDC tokens is composed; trust conditions in external cloud providers that match the current subject claim may stop matching"
	case changeplan.NoteDefaultBranchChanges:
		// 移ると確かめたものと公式資料が記載するものだけを挙げる。開いている Pull Request の宛先は移らないため挙げない (General の設計の適用可能性と副作用)
		return "New pull requests target the new default branch unless another branch is specified, rulesets that include ~DEFAULT_BRANCH apply to it instead of the current default branch, and scheduled workflows run on it"
	}
	return invariant.UnhandledCase[string](note)
}

// showsValuesOnSeparateLines は、現在と期待値を別の行に書くかを返す。
// 選択方式の Actions 許可条件、非公開リポジトリの Fork Pull Request ワークフローの実行条件、OIDC subject のカスタマイズ、マージメッセージ、リポジトリの説明と Homepage、Topics、個別パターンを並べる selected のデプロイ元制限、Environment の担当者の集合は値が長く、1 行では -> を見つけにくい。
func showsValuesOnSeparateLines(s changeplan.SettingPlan) bool {
	if slices.Contains([]setting.Key{setting.SelectedActions, setting.PrivateForkPullRequestWorkflows, setting.OIDCSubject, setting.SquashMergeCommit, setting.MergeCommit, setting.Description, setting.Homepage, setting.Topics, setting.EnvironmentReviewerSet}, s.Unit.Key) {
		return true
	}
	if s.Unit.Key != setting.EnvironmentDeploymentBranchPolicy {
		return false
	}
	if s.Desired.DeploymentBranchPolicy().Mode == setting.DeploymentBranchPolicySelected {
		return true
	}
	observed, ok := s.Observed.Value()
	return ok && observed.DeploymentBranchPolicy().Mode == setting.DeploymentBranchPolicySelected
}

// deploymentPatternChangesText は、現在と期待値の両方が selected の確認済みの差分について、なくなるパターンと加わるパターンの行を返す。
func deploymentPatternChangesText(s changeplan.SettingPlan) string {
	if s.Unit.Key != setting.EnvironmentDeploymentBranchPolicy {
		return ""
	}
	observedValue, ok := s.Observed.Value()
	if !ok {
		return ""
	}
	observed, desired := observedValue.DeploymentBranchPolicy(), s.Desired.DeploymentBranchPolicy()
	if observed.Mode != setting.DeploymentBranchPolicySelected || desired.Mode != setting.DeploymentBranchPolicySelected {
		return ""
	}
	var b strings.Builder
	if removed := observed.PatternsNotIn(desired); len(removed) > 0 {
		fmt.Fprintf(&b, "    Patterns to remove: %s\n", patternListText(removed))
	}
	if added := desired.PatternsNotIn(observed); len(added) > 0 {
		fmt.Fprintf(&b, "    Patterns to add: %s\n", patternListText(added))
	}
	return b.String()
}

// desiredReviewersWithLogins は、担当者の集合の期待値を、観測値にいる担当者へ観測した login を添えて返す。
// 観測値がなければ、login を持たない期待値のままにする。reco は ID から login を解決しないため。
func desiredReviewersWithLogins(s changeplan.SettingPlan) setting.ReviewerSet {
	desired := s.Desired.ReviewerSet()
	if observed, ok := s.Observed.Value(); ok {
		return desired.WithLoginsFrom(observed.ReviewerSet())
	}
	return desired
}

// reviewerChangesText は、なくなる担当者と加わる担当者の行を返す。
// 比較不能な変更予定には添えない。現在の担当者を確かめておらず、差を示せないため。
func reviewerChangesText(s changeplan.SettingPlan) string {
	if s.Unit.Key != setting.EnvironmentReviewerSet {
		return ""
	}
	observedValue, ok := s.Observed.Value()
	if !ok {
		return ""
	}
	observed, desired := observedValue.ReviewerSet(), desiredReviewersWithLogins(s)
	var b strings.Builder
	if removed := observed.NotIn(desired); len(removed.Reviewers()) > 0 {
		fmt.Fprintf(&b, "    Reviewers to remove: %s\n", removed.String())
	}
	if added := desired.NotIn(observed); len(added.Reviewers()) > 0 {
		fmt.Fprintf(&b, "    Reviewers to add: %s\n", added.String())
	}
	return b.String()
}

// topicChangesText は、外れる Topics の名前と加わる名前の行を返す。
// 比較不能な変更予定には添えない。現在の Topics を確かめておらず、差を示せないため。
func topicChangesText(s changeplan.SettingPlan) string {
	if s.Unit.Key != setting.Topics {
		return ""
	}
	observedValue, ok := s.Observed.Value()
	if !ok {
		return ""
	}
	observed, desired := observedValue.Topics(), s.Desired.Topics()
	var b strings.Builder
	if removed := setting.TopicsNotIn(observed, desired); len(removed) > 0 {
		fmt.Fprintf(&b, "    Topics to remove: %s\n", setting.TopicsValue(removed).String())
	}
	if added := setting.TopicsNotIn(desired, observed); len(added) > 0 {
		fmt.Fprintf(&b, "    Topics to add: %s\n", setting.TopicsValue(added).String())
	}
	return b.String()
}

// patternListText は、個別パターンの一覧を、デプロイ元制限の値の中と同じ表記で返す。
func patternListText(patterns []setting.DeploymentPattern) string {
	return setting.DeploymentBranchPolicy{Patterns: patterns}.PatternsString()
}
