package observation

import (
	"maps"
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
	"github.com/tmknom/reco/internal/settingdef"
)

// ResultBuilder は、一回の観測で読み取ったものを受け取り、観測結果を組み立てる。
// 観測結果の内容をその観測の範囲と一致させる（範囲にある領域の設定はすべてあり、範囲にない領域の設定はない）ため、範囲の外のものを受け取らずに止まり、
// Build は範囲の内のものが揃わなければ止まる。上位の設定の状態と下位の設定の組が矛盾しないかは確かめない。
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
func (b *ResultBuilder) SetMaximumAllowed(key setting.Key, maximum int) {
	b.requireRepositorySetting(key)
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
// 返した観測結果は、このあとに ResultBuilder へ渡した値で変わらない。
func (b *ResultBuilder) Build() Result {
	scope := b.result.scope
	for _, key := range setting.RepositorySettingUnits() {
		if _, ok := b.result.settings[key]; scope.IncludesArea(key.Area()) && !ok {
			return invariant.Violated[Result]("observation: %s is in the scope but not set", key)
		}
	}
	for _, r := range settingdef.All().ValueRanges {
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
	// settings は、Build のあとに受け取れる Key が残らない（範囲の内はすべて受け取り済みで、範囲の外と二度目は止まる）ため複製しない。
	// 上限は値の範囲を持たない設定の Key もあとから受け取れるため、複製して返した観測結果と切り離す
	result := b.result
	result.maximumAllowed = maps.Clone(b.result.maximumAllowed)
	return result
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
