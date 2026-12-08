package observation

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// ResultBuilder は、一回の観測で読み取ったものを受け取り、観測結果を組み立てる。
// 観測結果の内容をその観測の範囲と一致させる（範囲にある領域の設定はすべてあり、範囲にない領域の設定はない）ため、範囲の外のものを受け取らずに止まり、
// Build は範囲の内のものが揃わなければ止まる。上位の設定の状態と下位の設定の組が矛盾しないかも、Build が設定の定義の取得条件の事実で確かめる。
type ResultBuilder struct {
	result Result
}

// NewResultBuilder は、Repository ID が id のリポジトリを範囲 scope で観測した結果の ResultBuilder を作る。
// General は範囲によらず読むため、範囲に General を加えて持つ。
func NewResultBuilder(id repository.ID, scope Scope) *ResultBuilder {
	return &ResultBuilder{result: Result{
		repositoryID:   readingOf(id),
		scope:          scope.WithAreas(setting.AreaGeneral),
		settings:       map[setting.Key]SettingObservation[setting.Value]{},
		maximumAllowed: map[setting.Key]int{},
	}}
}

// SetSetting は、リポジトリ設定 key の観測結果 o を受け取る。
// リポジトリ設定でない Key、範囲の外の領域の設定、同じ設定の二度目は、範囲と内容を食い違わせるか観測結果を上書きするため止まる。
// use_immutable_subject を持たない OIDC の subject の観測値も止まる。観測値がこの項目を持たないと、同じ値の判定が項目を比べずに一致とするため。
func (b *ResultBuilder) SetSetting(key setting.Key, o SettingObservation[setting.Value]) {
	b.requireRepositorySetting(key)
	if _, ok := b.result.settings[key]; ok {
		invariant.Violated[struct{}]("observation: %s is set twice", key)
	}
	if v, ok := o.Value(); ok && key == setting.OIDCSubject && v.OIDCSubjectCustomization().UseImmutableSubject == nil {
		invariant.Violated[struct{}]("observation: observed oidc subject has no use_immutable_subject")
	}
	b.result.settings[key] = o
}

// SetMaximumAllowed は、リポジトリ設定 key に GitHub が返した上限 maximum を受け取る。
// SetSetting と同じく、リポジトリ設定でない Key、範囲の外の領域の設定、同じ設定の二度目では止まる。
// 上限は設定できる値の範囲を持つ設定 (設定の定義の値の範囲) だけが持つため、範囲を持たない設定でも止まる。
func (b *ResultBuilder) SetMaximumAllowed(key setting.Key, maximum int) {
	b.requireRepositorySetting(key)
	if _, ok := settingdef.All().ValueRangeOf(key); !ok {
		invariant.Violated[struct{}]("observation: %s has no value range", key)
	}
	if _, ok := b.result.maximumAllowed[key]; ok {
		invariant.Violated[struct{}]("observation: maximum allowed of %s is set twice", key)
	}
	b.result.maximumAllowed[key] = maximum
}

// SetRepositoryVariables は、読み取った Repository Variable の一覧 v を受け取る。範囲が一覧を読まなければ止まる。
func (b *ResultBuilder) SetRepositoryVariables(v Variables) {
	b.requireArea(setting.AreaRepositoryVariables)
	b.result.repositoryVariables = readingOf(v)
}

// SetEnvironments は、読み取った Environment の一覧 e を受け取る。範囲が一覧を読まなければ止まる。
func (b *ResultBuilder) SetEnvironments(e Environments) {
	if !b.result.scope.IncludesEnvironmentList() {
		invariant.Violated[struct{}]("observation: environments are outside the scope")
	}
	b.result.environments = readingOf(e)
}

// SetRulesets は、読み取った Ruleset の一覧の観測結果 r を受け取る。範囲が一覧を読まなければ止まる。
func (b *ResultBuilder) SetRulesets(r Rulesets) {
	b.requireArea(setting.AreaRulesets)
	b.result.rulesets = readingOf(r)
}

// SetNamedBranch は、範囲が名指したブランチ name の存在 exists を受け取る。範囲が名指していないブランチでは止まる。
func (b *ResultBuilder) SetNamedBranch(name string, exists bool) {
	if name != b.result.scope.Branch() {
		invariant.Violated[struct{}]("observation: branch %q is not named in the scope", name)
	}
	b.result.namedBranch = readingOf(branchExistence{name: name, exists: exists})
}

// Build は、受け取ったものから観測結果を返す。範囲にある領域の設定と、範囲が読む一覧のどれかを受け取っていなければ止まる。
// 設定できる値の範囲を持つ設定 (設定の定義の値の範囲) の領域を読んだ観測結果は、その上限を受け取っていなければ止まる。
// 計画が上限を引いたときではなく、観測結果を組むときに渡し忘れを示すため。
// 取得条件を理由とする観測不能が設定の定義の取得条件の事実と食い違う観測結果も、組まずに止まる (checkRetrievalConditions)。
// 返した観測結果は、このあとに ResultBuilder へ渡した値で変わらない。
func (b *ResultBuilder) Build() Result {
	scope := b.result.scope
	for _, key := range setting.RepositorySettingUnits() {
		if _, ok := b.result.settings[key]; scope.IncludesArea(key.Area()) && !ok {
			return invariant.Violated[Result]("observation: %s is in the scope but not set", key)
		}
	}
	definitions := settingdef.All()
	for _, r := range definitions.ValueRanges {
		if _, ok := b.result.maximumAllowed[r.Setting]; scope.IncludesArea(r.Setting.Area()) && !ok {
			return invariant.Violated[Result]("observation: maximum allowed of %s is in the scope but not set", r.Setting)
		}
	}
	if scope.IncludesArea(setting.AreaRepositoryVariables) && !b.result.repositoryVariables.read {
		return invariant.Violated[Result]("observation: repository variables are in the scope but not set")
	}
	if scope.IncludesEnvironmentList() && !b.result.environments.read {
		return invariant.Violated[Result]("observation: environments are in the scope but not set")
	}
	if scope.IncludesArea(setting.AreaRulesets) && !b.result.rulesets.read {
		return invariant.Violated[Result]("observation: rulesets are in the scope but not set")
	}
	b.checkRetrievalConditions(definitions)
	return b.result
}

// checkRetrievalConditions は、範囲にある設定の観測結果が、設定の定義 d の取得条件の事実と食い違えば止まる。
// 上位の設定の状態の取得条件ごとに、下位の観測結果が上位の観測結果と矛盾しないか (lowerAgreesWithUpper) を確かめ、
// 取得条件を理由とする観測不能ごとに、その設定が理由の取得条件の事実を持つか (retrievalReasonHeld) を確かめる。
// Ruleset の一覧の観測不能は、Ruleset の事実で確かめる。
func (b *ResultBuilder) checkRetrievalConditions(d settingdef.Definitions) {
	for _, c := range d.UpperStateRetrievals {
		lower, lowerRead := b.result.settings[c.Lower()]
		upper, upperRead := b.result.settings[c.Upper()]
		if lowerRead && upperRead && !lowerAgreesWithUpper(c, upper, lower) {
			invariant.Violated[struct{}]("observation: %s contradicts the observation of its upper setting %s", c.Lower(), c.Upper())
		}
	}
	for key, o := range b.result.settings {
		if !o.observed && !retrievalReasonHeld(d, key, o.reason) {
			invariant.Violated[struct{}]("observation: %s is unavailable for a retrieval condition it does not have: %#v", key, o.reason)
		}
	}
	if rulesets := b.result.rulesets; rulesets.read && !rulesets.value.Existing.observed && !retrievalReasonHeld(d, setting.RulesetResource, rulesets.value.Existing.reason) {
		invariant.Violated[struct{}]("observation: rulesets are unavailable for a retrieval condition they do not have: %#v", rulesets.value.Existing.reason)
	}
}

// lowerAgreesWithUpper は、取得条件 c の下位の観測結果 lower が、上位の観測結果 upper と矛盾しないかを返す。
// 上位が観測不能なら、下位は同じ理由の観測不能である。上位が求める状態を満たさない観測値なら、下位は上位を理由とする観測不能で、
// 満たす観測値なら、下位は上位を理由とする観測不能でない。観測値は理由を持たないため、理由を比べれば観測値でないことも確かめられる。
func lowerAgreesWithUpper(c settingdef.RetrievalUnderUpperState, upper, lower SettingObservation[setting.Value]) bool {
	v, observed := upper.Value()
	if !observed {
		return lower.reason == upper.reason
	}
	byUpper := lower.reason == UnavailableReason(UpperSettingStateCondition{upper: c.Upper()})
	return c.Required().SatisfiedBy(v) != byUpper
}

// retrievalReasonHeld は、設定 key の観測不能の理由 reason が取得条件なら、key がその取得条件の事実を設定の定義 d に持つかを返す。値を確かめられない理由は、どの設定にも付くため真を返す。
// 上位の設定の状態は、上位の連なりにその上位があれば持つ。公開範囲は、key か上位の連なりがその公開範囲で観測できない事実を持てば持つ。
func retrievalReasonHeld(d settingdef.Definitions, key setting.Key, reason UnavailableReason) bool {
	switch r := reason.(type) {
	case UnverifiableReason:
		return true
	case UpperSettingStateCondition:
		_, ok := d.UpperStateRetrievalExplaining(key, r.upper)
		return ok
	case VisibilityCondition:
		// 公開範囲の取得条件を持たない設定はゼロ値の条件になり、その公開範囲はどの理由の公開範囲とも一致しない
		c, _ := d.VisibilityRetrievalOf(key)
		return c.UnavailableIn == r.visibility
	case ParentExistenceCondition:
		return slices.Contains(d.ParentRetrievals, settingdef.RetrievalUnderParent{Setting: key, Parent: r.parent})
	}
	return invariant.UnhandledCase[bool](reason)
}

// requireRepositorySetting は、key がリポジトリ設定でないか、その領域が範囲の外なら止まる。
func (b *ResultBuilder) requireRepositorySetting(key setting.Key) {
	if !slices.Contains(setting.RepositorySettingUnits(), key) {
		invariant.Violated[struct{}]("observation: %s is not a repository setting", key)
	}
	b.requireArea(key.Area())
}

// requireArea は、設定の領域 area が範囲の外なら止まる。
func (b *ResultBuilder) requireArea(area setting.Area) {
	if !b.result.scope.IncludesArea(area) {
		invariant.Violated[struct{}]("observation: %v is outside the scope", area)
	}
}
