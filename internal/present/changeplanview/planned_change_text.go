package changeplanview

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/present/observationview"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

const unreadWhileDisabled = "reco cannot read them while GitHub Actions is disabled"

// UnknownValueText は、GitHub が reco の知らない値を返した設定の値の表記。表示仕様は、変更予定の現在値と、変更対象外の設定の予期しない変化の値に同じ表記を使う。
const UnknownValueText = "(unknown value)"

// plannedChangeText は、変更予定を表示仕様の現在 -> 期待値の形で返し、適用不能の理由、変更予定の注記、再開する設定、副作用をその下に添える。
// 末尾に改行を含む複数行になりうる。一致は空文字列を返す。
func plannedChangeText(s changeplan.SettingPlan) string {
	if s.Unit.Key() == setting.RulesetResource {
		return rulesetChangeText(s)
	}
	var b strings.Builder
	var current string
	switch s.Judgment.Result() {
	case changeplan.Match:
		return ""
	case changeplan.Mismatch:
		observed, _ := s.Observed.Value()
		current = ValueText(s.Unit.Key(), observed)
	case changeplan.NotComparable:
		current = repositoryStateText(s.Observed.UnavailableReason())
	}
	desired := ValueText(s.Unit.Key(), s.Desired)
	if s.Unit.Key() == setting.EnvironmentReviewerSet {
		desired = reviewerSetText(desiredReviewersWithLogins(s))
	}
	desired += impliedChangesText(s.ImpliedChanges())
	if showsValuesOnSeparateLines(s) {
		fmt.Fprintf(&b, "  %s:\n    %s\n    -> %s\n", s.Unit.String(), current, desired)
	} else {
		fmt.Fprintf(&b, "  %s: %s -> %s\n", s.Unit.String(), current, desired)
	}
	b.WriteString(environmentDeletedValueLines(s))
	b.WriteString(deploymentPatternChangesText(s))
	b.WriteString(reviewerChangesText(s))
	b.WriteString(topicChangesText(s))
	b.WriteString(applicabilityLines(s))
	for _, note := range s.Notes {
		fmt.Fprintf(&b, "    Note: %s\n", plannedChangeNoteText(note))
	}
	b.WriteString(resumedSettingsLines(s.ResumedSettings))
	for _, effect := range s.SideEffects {
		fmt.Fprintf(&b, "    Side effect: %s\n", sideEffectText(s, effect))
	}
	return b.String()
}

// impliedChangesText は、変更予定が期待値が含む状態で変える設定 changes を、期待値の後ろに添える文で返す。なければ空文字列を返す。
// 文を持たない設定と値は、ほかの文で黙って示さないよう止まる。setting.Key の switch にすると exhaustive が全キーを求めるため if で比べる。
func impliedChangesText(changes []changeplan.ImpliedChange) string {
	var b strings.Builder
	for _, c := range changes {
		if c.Unit.Key() == setting.ActionsEnabled && c.Value.Equal(setting.BoolValue(true)) {
			b.WriteString(" (enables GitHub Actions)")
			continue
		}
		// 文言の引数の表記で別の理由で止まらないよう、値は表記にせず示す
		return invariant.Violated[string]("changeplanview: implied change of %s to %+v has no text", c.Unit.String(), c.Value)
	}
	return b.String()
}

// resumedSettingsLines は、再開する設定 resumed の Resumed settings: の行を、必ず残るものをまとめた一行、残っていれば戻るものを一つずつの行の順に返す。
// 再開する設定がなければ空文字列を返す。
func resumedSettingsLines(resumed []changeplan.ResumedSetting) string {
	var kept []setting.Key
	var ifKept []string
	for _, r := range resumed {
		switch r.Certainty {
		case changeplan.ResumesWithKeptValue:
			if r.By != setting.ActionsEnabled {
				return invariant.Violated[string]("changeplanview: %s resumed by %s has no text", r.Setting, r.By)
			}
			kept = append(kept, r.Setting)
			continue
		case changeplan.ResumesIfKept:
			ifKept = append(ifKept, resumedIfKeptText(r))
			continue
		}
		return invariant.UnhandledCase[string](r.Certainty)
	}
	var b strings.Builder
	if len(kept) > 0 {
		fmt.Fprintf(&b, "    Resumed settings: %s\n", resumedSettingsText(kept))
	}
	for _, text := range ifKept {
		fmt.Fprintf(&b, "    Resumed settings: %s\n", text)
	}
	return b.String()
}

// resumedIfKeptText は、残っていれば効力が戻る再開する設定 r の文を返す。値を観測できないため、戻ることを可能性として示す。
// 文を持たない組は止まる。setting.Key の switch にすると exhaustive が全キーを求めるため if で比べる。
func resumedIfKeptText(r changeplan.ResumedSetting) string {
	if r.By == setting.ActionsEnabled && r.Setting == setting.DefaultSetupState {
		return "The default setup resumes with the configuration kept from before GitHub Actions was disabled, if it was configured then (reco cannot read it while GitHub Actions is disabled)"
	}
	return invariant.Violated[string]("changeplanview: %s resumed by %s if kept has no text", r.Setting, r.By)
}

// applicabilityLines は、適用不能な変更予定の Applicability: の行と、理由に伴う解釈しなかったものを1行に一つずつ、その行の下の字下げで返す。
// 適用可能な変更予定と一致は空文字列を返す。
func applicabilityLines(s changeplan.SettingPlan) string {
	a, ok := s.Judgment.Applicability()
	if !ok || a.IsApplicable() {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "    Applicability: not applicable (%s)\n", notApplicableReasonText(s, a))
	for _, part := range a.UninterpretedParts() {
		fmt.Fprintf(&b, "      %s\n", observationview.UninterpretedPartText(part))
	}
	return b.String()
}

// repositoryStateText は、比較不能な変更予定の現在に示す、観測不能の理由から分かる状態を返す。
func repositoryStateText(reason observation.UnavailableReason) string {
	switch reason := reason.(type) {
	case observation.UnverifiableReason:
		return unverifiableStateText(reason)
	case observation.UpperSettingStateCondition:
		// setting.Key の switch にすると exhaustive がすべての設定の case を求めるため、if で比べる。
		upper := reason.Upper()
		if upper == setting.ActionsEnabled {
			return "(GitHub Actions disabled)"
		}
		if upper == setting.AllowedActions {
			return "(not in use)"
		}
		if upper == setting.DefaultSetupState {
			return "(default setup not configured)"
		}
	case observation.VisibilityCondition:
		switch reason.Visibility() {
		case repository.VisibilityPublic:
			return "(public repository)"
		case repository.VisibilityPrivate:
			return "(private repository)"
		}
	case observation.ParentExistenceCondition:
		if reason.Parent() == setting.EnvironmentResource {
			return "(environment absent)"
		}
	}
	return invariant.UnhandledCase[string](reason)
}

func unverifiableStateText(reason observation.UnverifiableReason) string {
	switch reason {
	case observation.UnverifiableExistenceUnknown:
		return "(existence unknown)"
	case observation.UnverifiableUninterpretedParts:
		return "(uninterpreted parts)"
	case observation.UnverifiableUnknownValue:
		return UnknownValueText
	case observation.UnverifiableNotReturned:
		return "(not returned)"
	}
	return invariant.UnhandledCase[string](reason)
}

// notApplicableReasonText は、適用不能の理由を、成り立っていない条件と設定ファイルの直し方を示す文で返す。
// 理由は伴う事実か値を持ち、文は理由と事実と s の管理の単位から決める。
func notApplicableReasonText(s changeplan.SettingPlan, a changeplan.Applicability) string {
	switch a.Reason() {
	case changeplan.NotApplicableRetrievalConditionUnresolved:
		c, _ := a.RetrievalCondition()
		return unresolvedConditionText(s, c)
	case changeplan.NotApplicableUnchangeableCondition:
		c, _ := a.VisibilityRetrieval()
		return unchangeableConditionText(c)
	case changeplan.NotApplicableUnverifiable, changeplan.NotApplicableDeletedValueUnshowable:
		reason, _ := a.UnverifiableReason()
		if declaresResourceAbsent(s) {
			return unverifiableAbsenceText(s.Unit.Key(), reason)
		}
		return unverifiableValueText(s.Unit.Key(), reason)
	case changeplan.NotApplicableResumedValueMayDiffer:
		e, _ := a.ResumedBy()
		return resumedValueText(e)
	case changeplan.NotApplicablePrerequisiteUnsatisfied:
		p, _ := a.Prerequisite()
		return unsatisfiedPrerequisiteText(s, p)
	case changeplan.NotApplicablePrerequisiteUnverifiable:
		p, _ := a.Prerequisite()
		return unverifiablePrerequisiteText(p, a.PrerequisiteUnverifiableReason())
	case changeplan.NotApplicableCombinationNotAccepted:
		c, _ := a.Combination()
		return combinationNotAcceptedText(s, c, a.UnmanagedSettings())
	case changeplan.NotApplicableOutOfRange:
		return outOfRangeText(s, a.MaximumAllowed())
	case changeplan.NotApplicableReferenceAbsent:
		return referenceAbsentText(s, a.ReferenceTarget(), a.AbsentNames())
	}
	return invariant.UnhandledCase[string](a.Reason())
}

// declaresResourceAbsent は、変更予定 s が、存在しないことを宣言した Environment か Ruleset そのものかを返す。
// 照合結果は見ない。名前の同一性を判定できず存在を確かめられない変更予定も含めるため。
func declaresResourceAbsent(s changeplan.SettingPlan) bool {
	key := s.Unit.Key()
	return (key == setting.EnvironmentResource || key == setting.RulesetResource) && s.Desired.Equal(setting.Absent())
}

// unresolvedConditionText は、変更予定 s の上位の設定の状態の取得条件 c が成り立たない理由を、上位の設定ごとの文で返す。
// 上位の設定ごとに成り立たせる宣言が違うため、上位の設定から選ぶ。setting.Key の switch にすると exhaustive が全キーを求めるため if で分ける。
// 文を持たない上位の設定 (Actions 許可ポリシー) は、宣言の入力検証が下位の宣言にポリシーの宣言を求めるため適用不能の理由に当たらず、止まる。
func unresolvedConditionText(s changeplan.SettingPlan, c settingdef.RetrievalUnderUpperState) string {
	upper := c.Upper()
	if upper == setting.ActionsEnabled {
		return "GitHub Actions is disabled; declare " + setting.ActionsEnabled.DeclaredKeyName() + ": true or " + setting.AllowedActions.DeclaredKeyName() + " to enable it"
	}
	if upper == setting.DefaultSetupState {
		return "the default setup is not configured; declare " + setting.DefaultSetupState.DeclaredKeyName() + ": configured to configure it, or remove " + removalKeyName(s.Unit.Key())
	}
	return invariant.Violated[string]("changeplanview: %s has no text for its unresolved retrieval condition under %s", s.Unit.String(), upper)
}

// unchangeableConditionText は、公開範囲の取得条件 c のために設定を変えられない理由を、取得条件の意味の文で返す。
// GitHub がその公開範囲に適用しない設定は、reco が扱わないのではなく適用されないことを示す。消させるキーは取得条件を持つ設定のもので、
// 上位の設定から取得条件を引き継いだ下位の設定でも、上位の設定のキーになる。
func unchangeableConditionText(c settingdef.RetrievalInVisibility) string {
	text := "the repository is " + visibilityText(c.UnavailableIn) + "; remove " + removalKeyName(c.Setting)
	switch c.Meaning {
	case settingdef.VisibilityNotAppliedByGitHub:
		return text + ", which applies only to " + visibilityText(otherVisibility(c.UnavailableIn)) + " repositories"
	case settingdef.VisibilityNotManagedByReco:
		return text + ", which reco manages only on " + visibilityText(otherVisibility(c.UnavailableIn)) + " repositories"
	}
	return invariant.UnhandledCase[string](c.Meaning)
}

// visibilityText は、公開範囲 v の語を返す。
func visibilityText(v repository.Visibility) string {
	switch v {
	case repository.VisibilityPublic:
		return "public"
	case repository.VisibilityPrivate:
		return "private"
	}
	return invariant.UnhandledCase[string](v)
}

// otherVisibility は、公開範囲 v でないほうの公開範囲を返す。公開範囲は公開と非公開の二つである。
func otherVisibility(v repository.Visibility) repository.Visibility {
	if v == repository.VisibilityPublic {
		return repository.VisibilityPrivate
	}
	return repository.VisibilityPublic
}

// unverifiableValueText は、管理の単位の形 key の現在の値か、削除で失われる値を、値を確かめられない理由 reason で確かめられない理由を返す。
// Environment と Ruleset そのものは、名前の同一性と解釈しない部分を理由にでき、宣言の名前ごと外させる。文を持たない組は止まる。
func unverifiableValueText(key setting.Key, reason observation.UnverifiableReason) string {
	if clause, ok := resourceUnverifiableClause(key, reason); ok {
		return clause + "; remove this " + resourceNoun(key) + " from the configuration"
	}
	switch reason {
	case observation.UnverifiableUnknownValue:
		// 知らない値になる応答が一つに限られる設定は、汎用の文言の代わりに GitHub が返したものと設定画面での確かめ方を示す (Security の設計)
		if n, ok := settingdef.All().UnknownValueNotationOf(key); ok {
			name := key.DeclaredKeyName()
			return "GitHub returned " + n.Notation + " for " + name + ", which reco does not know; check it in the repository settings on GitHub, or remove " + name + " from the configuration"
		}
		return "GitHub returned a value that reco does not know; remove " + removalKeyName(key) + " from the configuration"
	case observation.UnverifiableNotReturned:
		return "GitHub did not return the value; remove " + removalKeyName(key) + " from the configuration"
	case observation.UnverifiableUninterpretedParts, observation.UnverifiableExistenceUnknown:
		// Environment と Ruleset 以外は、名前の同一性と解釈しない部分を理由にできず、文を持たない
	}
	return invariant.Violated[string]("changeplanview: %s has no text for the unverifiable reason %v", key, reason)
}

// unverifiableAbsenceText は、存在しないことを宣言した Environment か Ruleset そのもの (管理の単位の形 key) の、失われる値か存在を、値を確かめられない理由 reason で確かめられない理由を返す。
// GitHub 上で消す操作と設定ファイルの直しの両方を示す理由は、表示仕様の Applicability にある。
// 文を持たない組 (Ruleset の観測が作らない、知らない値と返らなかった値) は止まる。
func unverifiableAbsenceText(key setting.Key, reason observation.UnverifiableReason) string {
	clause, ok := resourceUnverifiableClause(key, reason)
	if !ok {
		return invariant.Violated[string]("changeplanview: %s declared absent has no text for the unverifiable reason %v", key, reason)
	}
	deletion := "to delete it"
	if reason == observation.UnverifiableExistenceUnknown {
		deletion = "if it exists"
	}
	return clause + "; " + deletion + ", delete it in the repository settings on GitHub, then remove this " + resourceNoun(key) + " from the configuration"
}

// resourceUnverifiableClause は、Environment と Ruleset の管理の単位の形 key の値を、値を確かめられない理由 reason で確かめられない理由を、直し方を含まない節で返す。
// 文を持たない組は false を返す。
func resourceUnverifiableClause(key setting.Key, reason observation.UnverifiableReason) (string, bool) {
	switch reason {
	case observation.UnverifiableExistenceUnknown:
		if key == setting.RulesetResource {
			return "a ruleset on GitHub has a name reco cannot compare, such as one with non-ASCII characters", true
		}
		if key.HasEnvironmentName() {
			return "an environment on GitHub has a name reco cannot compare, such as one with non-ASCII characters", true
		}
	case observation.UnverifiableUninterpretedParts:
		if key == setting.EnvironmentResource {
			return "the environment on GitHub has protection rules that reco does not interpret", true
		}
		if key == setting.RulesetResource {
			return "the ruleset on GitHub contains parts that reco does not interpret", true
		}
	case observation.UnverifiableUnknownValue:
		if key == setting.EnvironmentResource {
			return "the environment on GitHub has a value that reco does not know", true
		}
	case observation.UnverifiableNotReturned:
		if key == setting.EnvironmentResource {
			return "GitHub did not return a value of the environment", true
		}
	}
	return "", false
}

// resourceNoun は、Ruleset の管理の単位の形 key には ruleset を、Environment の中の設定を含むそれ以外には environment を返す。
func resourceNoun(key setting.Key) string {
	if key == setting.RulesetResource {
		return "ruleset"
	}
	return "environment"
}

// resumedValueText は、戻る副作用 e の受ける設定の効力が戻り得て、宣言した値を確かめられない理由を、起こす設定と受ける設定の組ごとの文で返す。
// 文を持たない組は止まる。setting.Key の switch にすると exhaustive が全キーを求めるため if で比べる。
func resumedValueText(e settingdef.ValueSideEffect) string {
	if e.Cause() == setting.ActionsEnabled && e.Affected() == setting.DefaultSetupState {
		return "enabling GitHub Actions may resume the default setup that GitHub kept while it was disabled, so reco cannot confirm " + setting.DefaultSetupState.DeclaredKeyName() + ": not-configured; remove " +
			removalKeyName(setting.DefaultSetupState) + " to enable GitHub Actions in this run, then declare it again and run again"
	}
	return invariant.Violated[string]("changeplanview: %s resumed by %s has no text", e.Affected(), e.Cause())
}

// removalKeyName は、key の宣言を消すときに消すキーの名前を返す。
// 唯一のキーだけを消すと値のないマッピングが残る設定では、そのマッピングのキーを返す。
// Default setup の状態は、観測できなければマッピングのほかのキーの設定も同じ理由で観測できず、マッピングの全体を管理できないため、マッピングのキーを返す。
// マッピングのほかのキーの設定は、ほかのキーと一緒に書けるため自分のキーを返し、ほかのキーが残らないときに値のないマッピングを残さないよう、マッピングごと消すことを添える。
func removalKeyName(key setting.Key) string {
	switch {
	case key == setting.ActionsAccessLevel:
		return setting.ActionsAccessMappingKey
	case key == setting.ForkPullRequestApproval:
		return setting.ForkPullRequestApprovalMappingKey
	case key == setting.DefaultSetupState:
		return setting.DefaultSetupMappingKey
	case key.Area() == setting.AreaCodeScanningDefaultSetup:
		return key.DeclaredKeyName() + " (or " + setting.DefaultSetupMappingKey + " if no other key remains)"
	default:
		return key.DeclaredKeyName()
	}
}

// unsatisfiedPrerequisiteText は、変更予定 s の更新の前提 p が成り立たない理由を、前提の設定ごとの文で返す。
// 前提の設定を名指す文は、前提の設定ごとに成り立たせる宣言が違うため、前提の設定から選ぶ。setting.Key の switch にすると exhaustive が全キーを求めるため if で分ける。
// 文を持たない前提の設定は、適用不能の理由に当たらない (取得条件の上位の設定として別の理由になる) ため止まる。
func unsatisfiedPrerequisiteText(s changeplan.SettingPlan, p settingdef.UpdatePrerequisite) string {
	prerequisite, name := p.Prerequisite(), s.Unit.Key().DeclaredKeyName()
	if prerequisite == setting.DependabotAlerts {
		// 宣言を消す直し方は、依存する設定を無効にする変更予定にだけ示す (Security の設計)
		if d, ok := settingdef.All().DependencyOn(prerequisite); ok && s.Desired.Equal(d.DisabledDependent) {
			return "Dependabot alerts is disabled; declare " + prerequisite.DeclaredKeyName() + ": true to enable it, or remove " + removalKeyName(s.Unit.Key())
		}
		return "Dependabot alerts is disabled; declare " + prerequisite.DeclaredKeyName() + ": true to enable it"
	}
	if prerequisite == setting.SecretScanningEnabled {
		return "Secret scanning is disabled; declare " + prerequisite.DeclaredKeyName() + ": true to enable it"
	}
	if prerequisite == setting.AllowSquashMerge || prerequisite == setting.AllowMergeCommit {
		methodName := prerequisite.DeclaredKeyName()
		return methodName + " is disabled, and GitHub does not accept changes to " + name + " while it is disabled; declare " + methodName + ": true or remove " + name
	}
	if prerequisite == setting.EnvironmentReviewerSet {
		return "the environment would have no required reviewers, which GitHub requires to set " + name + "; declare " + prerequisite.DeclaredKeyName() + " with at least one reviewer or remove " + name
	}
	return invariant.Violated[string]("changeplanview: %s has no text for its unsatisfied prerequisite %s", s.Unit.String(), prerequisite)
}

// unverifiablePrerequisiteText は、更新の前提 p の前提の設定を、値を確かめられない理由 reason で確かめられない理由を、前提の設定と依存する設定を名指す文で返す。
// 直し方は依存する設定の宣言を消すことで、前提の設定を成り立たせる宣言は示さない。宣言しても変更計画を承認の対象にしないため (Security の設計の適用可能性と副作用)。
// 知らない値と返らなかった値のほかの理由は、前提を確かめられない理由にならないため止まる。
func unverifiablePrerequisiteText(p settingdef.UpdatePrerequisite, reason observation.UnverifiableReason) string {
	prerequisite, dependent := p.Prerequisite().DeclaredKeyName(), p.Dependent().DeclaredKeyName()
	switch reason {
	case observation.UnverifiableUnknownValue:
		return "GitHub returned a value of " + prerequisite + " that reco does not know; remove " + dependent + " from the configuration"
	case observation.UnverifiableNotReturned:
		return "GitHub did not return the value of " + prerequisite + "; remove " + dependent + " from the configuration"
	case observation.UnverifiableUninterpretedParts, observation.UnverifiableExistenceUnknown:
	}
	return invariant.Violated[string]("changeplanview: prerequisite %s is unverifiable for an unexpected reason %v", p.Prerequisite(), reason)
}

// combinationNotAcceptedText は、変更予定 s の組み合わせの制約 c を満たさない理由を、制約ごとの文で返す。文を持たない制約は止まる。
func combinationNotAcceptedText(s changeplan.SettingPlan, c settingdef.CombinationConstraint, unmanaged []setting.Key) string {
	if slices.Equal(c.Members, settingdef.MergeMethodsConstraint().Members) {
		return noMergeMethodEnabledText(unmanaged)
	}
	return invariant.Violated[string]("changeplanview: %s has no text for its combination constraint %v", s.Unit.String(), c.Members)
}

// outOfRangeText は、変更予定 s の期待値が上限 maximum を超える理由を、範囲を持つ設定ごとの文で返す。文を持たない設定は止まる。
func outOfRangeText(s changeplan.SettingPlan, maximum int) string {
	if key := s.Unit.Key(); key == setting.RetentionDays {
		return fmt.Sprintf("%d days exceeds the maximum of %d days that GitHub allows for this repository; declare %s: %d or less", s.Desired.RetentionDays(), maximum, key.DeclaredKeyName(), maximum)
	}
	return invariant.Violated[string]("changeplanview: %s has no text for its value range", s.Unit.String())
}

// referenceAbsentText は、変更予定 s の期待値が参照する種類 target のもののうち、名前 absent のものが存在しない見込みである理由を、参照先の種類ごとの文で返す。
func referenceAbsentText(s changeplan.SettingPlan, target settingdef.ReferenceTarget, absent []string) string {
	switch target {
	case settingdef.ReferenceBranch:
		return fmt.Sprintf("the branch %s does not exist on GitHub, and reco does not create branches; create the branch and run again, or declare %s with an existing branch", ValueText(s.Unit.Key(), s.Desired), s.Unit.Key().DeclaredKeyName())
	case settingdef.ReferenceEnvironment:
		return "required_deployment_environments has environments that would not exist on GitHub at the update: " + quotedStringsText(absent) +
			"; declare them in " + setting.EnvironmentResource.DeclaredKeyName() + " without state: absent, or remove them from required_deployment_environments"
	}
	return invariant.UnhandledCase[string](target)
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
	return invariant.Violated[string]("changeplanview: %d merge methods left disabled", len(names))
}

// resumedSettingsText は、再開する設定のうち、GitHub が必ず値を残す Actions の設定 keys を、Resumed settings: の行の文で返す。
// 設定の名前は英語の列挙にし、値を示せない理由の代名詞を挙げる設定の数に合わせる。
func resumedSettingsText(keys []setting.Key) string {
	names := make([]string, len(keys))
	for i, key := range keys {
		names[i] = key.DeclaredKeyName()
	}
	var listed, unread string
	switch len(names) {
	case 1:
		listed, unread = names[0], "reco cannot read it while GitHub Actions is disabled"
	case 2:
		listed, unread = strings.Join(names, " and "), unreadWhileDisabled
	default:
		listed, unread = strings.Join(names[:len(names)-1], ", ")+", and "+names[len(names)-1], unreadWhileDisabled
	}
	return "GitHub Actions resumes with " + listed + " kept from before it was disabled (" + unread + ")"
}

// sideEffectText は、副作用を Side effect: の行の文で返す。
// 失われるかが分からないときは可能性だけを示し、失われることは確かで値を観測できなかったときは、値を推測せずに失われることを示す。
// Dependency graph は reco が観測しない設定のため、現在値を示さない。
// 変数と Secret の副作用は、一覧を持たない副作用の種類のため、s の失われるものから読む。
func sideEffectText(s changeplan.SettingPlan, effect changeplan.SideEffect) string {
	switch effect.Kind {
	case settingdef.SideEffectSelectedActionsDiscarded:
		selectedActions := setting.SelectedActions.DeclaredKeyName()
		if lost, ok := effect.Observed.Value(); ok {
			return "GitHub discards the current " + selectedActions + " (" + ValueText(setting.SelectedActions, lost) + ")"
		}
		switch reason := effect.Observed.UnavailableReason(); reason {
		case observation.UpperSettingState(setting.ActionsEnabled):
			return "GitHub may discard " + selectedActions + " if " + setting.AllowedActions.DeclaredKeyName() + ` was "selected" before GitHub Actions was disabled (` + unreadWhileDisabled + `)`
		case observation.UnverifiableNotReturned:
			// ポリシーは selected と観測しており、許可条件の値だけが返らなかった
			return "GitHub discards the current " + selectedActions + " (GitHub did not return the value)"
		default:
			return invariant.Violated[string]("changeplanview: selected actions side effect is unavailable for an unexpected reason %v", reason)
		}
	case settingdef.SideEffectPreventSelfReviewDiscarded:
		preventSelfReview := setting.EnvironmentPreventSelfReview.DeclaredKeyName()
		// 観測値は計画時に真と観測した値である
		if current, ok := effect.Observed.Value(); ok {
			return "GitHub also discards " + preventSelfReview + ", which is currently " + ValueText(setting.EnvironmentPreventSelfReview, current)
		}
		requireUnavailableReason("prevent self review side effect", effect.Observed.UnavailableReason(), observation.UnverifiableNotReturned)
		return "GitHub may also discard " + preventSelfReview + " (GitHub did not return its current value)"
	case settingdef.SideEffectDependencyGraphEnabled:
		return "GitHub also enables the dependency graph"
	case settingdef.SideEffectDependencyGraphDisabled:
		return "GitHub also disables the dependency graph"
	case settingdef.SideEffectDependabotSecurityUpdatesDisabled:
		securityUpdates := setting.DependabotSecurityUpdates.DeclaredKeyName()
		// 観測値は計画時に有効と観測した値である
		if current, ok := effect.Observed.Value(); ok {
			return "GitHub also disables " + securityUpdates + ", which is currently " + ValueText(setting.DependabotSecurityUpdates, current)
		}
		// 観測は Dependabot security updates を知らない値でだけ観測不能にする
		requireUnavailableReason("security updates side effect", effect.Observed.UnavailableReason(), observation.UnverifiableUnknownValue)
		return "GitHub may also disable " + securityUpdates + " (reco does not know its current value)"
	case settingdef.SideEffectPushProtectionDisabled:
		pushProtection := setting.RepositoryPushProtection.DeclaredKeyName()
		// 観測値は計画時に有効と観測した値である
		if current, ok := effect.Observed.Value(); ok {
			return "GitHub also disables " + pushProtection + ", which is currently " + ValueText(setting.RepositoryPushProtection, current)
		}
		return "GitHub may also disable " + pushProtection + " (" +
			unknownOrNotReturnedText("push protection side effect", effect.Observed.UnavailableReason(), "reco does not know its current value", "GitHub did not return its current value") + ")"
	case settingdef.SideEffectDefaultSetupLanguagesDiscarded:
		return defaultSetupDiscardedText(setting.DefaultSetupLanguages, effect.Observed)
	case settingdef.SideEffectDefaultSetupQuerySuiteDiscarded:
		return defaultSetupDiscardedText(setting.DefaultSetupQuerySuite, effect.Observed)
	case settingdef.SideEffectDefaultSetupThreatModelDiscarded:
		return defaultSetupDiscardedText(setting.DefaultSetupThreatModel, effect.Observed)
	case settingdef.SideEffectDefaultSetupTreatedAsNotConfigured:
		// 観測値は計画時に構成済みと観測した状態である
		if current, ok := effect.Observed.Value(); ok {
			return "GitHub treats the default setup as not configured until GitHub Actions is enabled again, keeping its configuration (currently " + ValueText(setting.DefaultSetupState, current) + ")"
		}
		return "GitHub may treat the default setup as not configured until GitHub Actions is enabled again, keeping its configuration (" +
			unknownOrNotReturnedText("default setup side effect", effect.Observed.UnavailableReason(), "reco does not know its current state", "GitHub did not return its current state") + ")"
	case settingdef.SideEffectEnvironmentVariablesDeleted:
		return "GitHub also deletes the environment variables " + environmentVariablesText(s.SideEffectEnvironmentDeletionLoss().Variables)
	case settingdef.SideEffectEnvironmentSecretsDeleted:
		return "GitHub also deletes the environment secrets " + environmentSecretsText(s.SideEffectEnvironmentDeletionLoss().Secrets) + " (reco cannot read their values)"
	}
	return invariant.UnhandledCase[string](effect.Kind)
}

// defaultSetupDiscardedText は、Default setup を未構成にする変更で失われる設定 key の副作用の文を返す。
// 知らない値と返らなかった値の観測不能は、値を推測せずに失われることだけを示す。
func defaultSetupDiscardedText(key setting.Key, observed observation.SettingObservation[setting.Value]) string {
	name := key.DeclaredKeyName()
	if current, ok := observed.Value(); ok {
		return "GitHub discards the current " + name + " of the default setup (" + ValueText(key, current) + ")"
	}
	return "GitHub discards the current " + name + " of the default setup (" +
		unknownOrNotReturnedText(name+" of the default setup", observed.UnavailableReason(), "reco does not know its current value", "GitHub did not return the value") + ")"
}

// unknownOrNotReturnedText は、副作用が及ぶ設定 subject の観測不能の理由 reason から、値を示せない理由の文として、知らない値なら unknown を、返らなかった値なら notReturned を返す。
// 観測はその副作用の設定をこの二つの理由でだけ観測不能にするため、ほかの理由を別の理由の文言で黙って示さないよう止まる。
func unknownOrNotReturnedText(subject string, reason observation.UnavailableReason, unknown, notReturned string) string {
	switch reason {
	case observation.UnverifiableUnknownValue:
		return unknown
	case observation.UnverifiableNotReturned:
		return notReturned
	default:
		return invariant.Violated[string]("changeplanview: %s is unavailable for an unexpected reason %v", subject, reason)
	}
}

// requireUnavailableReason は、副作用が及ぶ設定 subject の観測不能の理由 reason が、観測がその設定を観測不能にする唯一の理由 want であることを確かめる。
// ほかの理由を want の文言で黙って示さないよう止まる。
func requireUnavailableReason(subject string, reason, want observation.UnavailableReason) {
	if reason != want {
		invariant.Violated[struct{}]("changeplanview: %s is unavailable for an unexpected reason %v", subject, reason)
	}
}

// plannedChangeNoteText は、変更予定の注記を Note: の行の文で返す。文言は設定の意味の事実だけを述べ、評価を含めない。
func plannedChangeNoteText(note changeplan.PlannedChangeNote) string {
	switch note.Kind {
	case settingdef.NoteWriteTokensSentToForkWorkflows:
		return "Workflows triggered by pull requests from forks get a GITHUB_TOKEN with write permissions"
	case settingdef.NoteSecretsAndVariablesSentToForkWorkflows:
		return "Workflows triggered by pull requests from forks can use secrets and variables"
	case settingdef.NoteOIDCSubjectChanged:
		return "This changes how the subject claim of OIDC tokens is composed; trust conditions in external cloud providers that match the current subject claim may stop matching"
	case settingdef.NoteDefaultBranchChanged:
		// 移ると確かめたものと公式資料が記載するものだけを挙げる。開いている Pull Request の宛先は移らないため挙げない (General の設計の適用可能性と副作用)
		return "New pull requests target the new default branch unless another branch is specified, rulesets that include ~DEFAULT_BRANCH apply to it instead of the current default branch, and scheduled workflows run on it"
	case settingdef.NoteEnvironmentStillRequiredByRulesets:
		// 名前が残った Ruleset が Push やマージを止めるかは確かめていないため、名前が残る事実だけを述べる (Environments の設計の適用可能性と副作用)
		names := make([]string, len(note.ReferringUnits))
		for i, u := range note.ReferringUnits {
			names[i] = u.Ruleset().String()
		}
		return "Declared rulesets keep this environment's name in required_deployment_environments after the deletion: " + quotedStringsText(names)
	}
	return invariant.UnhandledCase[string](note.Kind)
}

// showsValuesOnSeparateLines は、現在と期待値を別の行に書くかを返す。
// 選択方式の Actions 許可条件、非公開リポジトリの Fork Pull Request ワークフローの実行条件、OIDC subject のカスタマイズ、マージメッセージ、リポジトリの説明と Homepage、Topics、個別パターンを並べる selected のデプロイ元制限、Environment の担当者の集合は値が長く、1 行では -> を見つけにくい。
func showsValuesOnSeparateLines(s changeplan.SettingPlan) bool {
	if slices.Contains([]setting.Key{setting.SelectedActions, setting.PrivateForkPullRequestWorkflows, setting.OIDCSubject, setting.SquashMergeCommit, setting.MergeCommit, setting.Description, setting.Homepage, setting.Topics, setting.EnvironmentReviewerSet}, s.Unit.Key()) {
		return true
	}
	if s.Unit.Key() != setting.EnvironmentDeploymentBranchPolicy {
		return false
	}
	if s.Desired.DeploymentBranchPolicy().Mode() == setting.DeploymentBranchPolicySelected {
		return true
	}
	observed, ok := s.Observed.Value()
	return ok && observed.DeploymentBranchPolicy().Mode() == setting.DeploymentBranchPolicySelected
}

// deploymentPatternChangesText は、現在と期待値の両方が selected の確認済みの差分について、なくなるパターンと加わるパターンの行を返す。
func deploymentPatternChangesText(s changeplan.SettingPlan) string {
	if s.Unit.Key() != setting.EnvironmentDeploymentBranchPolicy {
		return ""
	}
	observedValue, ok := s.Observed.Value()
	if !ok {
		return ""
	}
	observed, desired := observedValue.DeploymentBranchPolicy(), s.Desired.DeploymentBranchPolicy()
	if observed.Mode() != setting.DeploymentBranchPolicySelected || desired.Mode() != setting.DeploymentBranchPolicySelected {
		return ""
	}
	var b strings.Builder
	if removed := observed.PatternsNotIn(desired); len(removed) > 0 {
		fmt.Fprintf(&b, "    Patterns to remove: %s\n", DeploymentPatternsText(removed))
	}
	if added := desired.PatternsNotIn(observed); len(added) > 0 {
		fmt.Fprintf(&b, "    Patterns to add: %s\n", DeploymentPatternsText(added))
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
	if s.Unit.Key() != setting.EnvironmentReviewerSet {
		return ""
	}
	observedValue, ok := s.Observed.Value()
	if !ok {
		return ""
	}
	observed, desired := observedValue.ReviewerSet(), desiredReviewersWithLogins(s)
	var b strings.Builder
	if removed := observed.NotIn(desired); len(removed.Reviewers()) > 0 {
		fmt.Fprintf(&b, "    Reviewers to remove: %s\n", reviewerSetText(removed))
	}
	if added := desired.NotIn(observed); len(added.Reviewers()) > 0 {
		fmt.Fprintf(&b, "    Reviewers to add: %s\n", reviewerSetText(added))
	}
	return b.String()
}

// topicChangesText は、外れる Topics の名前と加わる名前の行を返す。
// 比較不能な変更予定には添えない。現在の Topics を確かめておらず、差を示せないため。
func topicChangesText(s changeplan.SettingPlan) string {
	if s.Unit.Key() != setting.Topics {
		return ""
	}
	observedValue, ok := s.Observed.Value()
	if !ok {
		return ""
	}
	observed, desired := observedValue.Topics(), s.Desired.Topics()
	var b strings.Builder
	if removed := setting.TopicsNotIn(observed, desired); len(removed) > 0 {
		fmt.Fprintf(&b, "    Topics to remove: %s\n", quotedStringsText(removed))
	}
	if added := setting.TopicsNotIn(desired, observed); len(added) > 0 {
		fmt.Fprintf(&b, "    Topics to add: %s\n", quotedStringsText(added))
	}
	return b.String()
}
