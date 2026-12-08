// Package observationtest は、観測結果を使う package のテストに、GitHub Access が組むのと同じ形の観測結果を渡す。
// 上位の設定の状態と組で決まる設定（Actions の実行許可の4設定、CodeQL Default setup の4設定）は、組の規則を満たす関数でだけ指定でき、
// 利用側のテストが GitHub Access のデコードでは生じない矛盾した組を作れないようにする。
// 組の規則は GitHub Access のデコードの規則の写しで、食い違えば GitHub Access のテストが同じ状態の応答をデコードした結果と比べて検出する。
// 範囲にある領域で指定しなかった設定、一覧、設定できる値の範囲の上限は基準の値になり、範囲の外の領域の設定を指定すると止まる。
// 観測結果は範囲を持つ設定の領域を読めば上限を持つため、上限にも基準の値を置く。
package observationtest

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// Option は、観測結果に含める値の指定。
type Option func(*fixture)

// fixture は、指定を集めたもの。指定しなかったもの（nil と、settings にない Key）は、範囲にあれば基準の値になる。
type fixture struct {
	id repository.ID
	// areas と branch は、ResultOf が範囲を作るための、指定したものが属する領域と名指したブランチ。
	areas               []setting.Area
	branch              string
	settings            map[setting.Key]observation.SettingObservation[setting.Value]
	maximumAllowed      map[setting.Key]int
	repositoryVariables *observation.Variables
	environments        *observation.Environments
	rulesets            *observation.Rulesets
	namedBranchExists   *bool
}

// pairedKeys は、上位の設定の状態と組で決まり、組の規則を持つ関数でだけ指定できる設定である。
var pairedKeys = append([]setting.Key{setting.ActionsEnabled, setting.AllowedActions, setting.SelectedActions, setting.SHAPinningRequired, setting.DefaultSetupState},
	setting.DefaultSetupSettingsUnderState()...)

// ResultOf は、指定した設定とリポジトリリソースが属する領域と General だけを読んだ観測結果を返す。
// 範囲を問わない、規則を持つ関数を直接呼ぶテストが使う。範囲を確かめる使い方（計画の対象に渡すなど）は ResultIn を使う。
func ResultOf(options ...Option) observation.Result {
	f := newFixture(options)
	return f.build(observation.ScopeOf(nil).WithAreas(f.areas...).WithBranch(f.branch))
}

// ResultIn は、範囲 scope で観測した観測結果を返す。範囲の外の領域の設定やリポジトリリソースを指定すると止まる。
func ResultIn(scope observation.Scope, options ...Option) observation.Result {
	return newFixture(options).build(scope)
}

// RepositoryID は、Repository ID を id にする。指定しなければ repository.ID のゼロ値になる。
func RepositoryID(id repository.ID) Option {
	return func(f *fixture) { f.id = id }
}

// Setting は、リポジトリ設定 key を観測値 value にする。組で決まる設定は、組の規則を持つ関数で指定させるため止まる。
func Setting(key setting.Key, value setting.Value) Option {
	requireUnpaired(key)
	return withSetting(key, observation.Observed(value))
}

// Unavailable は、リポジトリ設定 key を理由 reason の観測不能にする。組で決まる設定は、組の規則を持つ関数で指定させるため止まる。
func Unavailable(key setting.Key, reason observation.UnavailableReason) Option {
	requireUnpaired(key)
	return withSetting(key, observation.Unavailable[setting.Value](reason))
}

// MaximumAllowed は、リポジトリ設定 key に GitHub が返した上限を maximum にする。
func MaximumAllowed(key setting.Key, maximum int) Option {
	return func(f *fixture) {
		f.addArea(key.Area())
		f.maximumAllowed[key] = maximum
	}
}

// RepositoryVariables は、Repository Variable の一覧を existing にする。
func RepositoryVariables(existing ...observation.Variable) Option {
	return func(f *fixture) {
		f.addArea(setting.AreaRepositoryVariables)
		f.repositoryVariables = &observation.Variables{Existing: existing}
	}
}

// Environments は、Environment の一覧を existing にする。
func Environments(existing ...observation.Environment) Option {
	return func(f *fixture) {
		f.addArea(setting.AreaEnvironments)
		f.environments = &observation.Environments{Existing: existing}
	}
}

// Rulesets は、読めた Ruleset の一覧を existing にする。
func Rulesets(existing ...observation.Ruleset) Option {
	return withRulesets(observation.Rulesets{Existing: observation.Observed(existing)})
}

// RulesetsUnavailable は、Ruleset の一覧を理由 reason の観測不能にする。
func RulesetsUnavailable(reason observation.UnavailableReason) Option {
	return withRulesets(observation.Rulesets{Existing: observation.Unavailable[[]observation.Ruleset](reason)})
}

// NamedBranch は、名指したブランチ name の存在を exists にする。ResultIn では、範囲が name を名指していなければ止まる。
func NamedBranch(name string, exists bool) Option {
	return func(f *fixture) {
		f.branch = name
		f.namedBranchExists = &exists
	}
}

// newFixture は、options を順に当てた指定を返す。同じものを二度指定したら、後の指定にする。
func newFixture(options []Option) *fixture {
	f := &fixture{settings: map[setting.Key]observation.SettingObservation[setting.Value]{}, maximumAllowed: map[setting.Key]int{}}
	for _, option := range options {
		option(f)
	}
	return f
}

// build は、範囲 scope の観測結果を、指定したものと、範囲にあって指定しなかったものの基準の値で組む。
// 範囲にない指定は ResultBuilder が止める。General は範囲によらず読むため、General の設定は常に組む。
func (f *fixture) build(scope observation.Scope) observation.Result {
	b := observation.NewResultBuilder(f.id, scope)
	read := scope.WithAreas(setting.AreaGeneral)
	for key, o := range f.settings {
		b.SetSetting(key, o)
	}
	for key, o := range baselineSettings() {
		if _, specified := f.settings[key]; !specified && read.IncludesArea(key.Area()) {
			b.SetSetting(key, o)
		}
	}
	for key, maximum := range f.maximumAllowed {
		b.SetMaximumAllowed(key, maximum)
	}
	for key, maximum := range baselineMaximumAllowed() {
		if _, specified := f.maximumAllowed[key]; !specified && read.IncludesArea(key.Area()) {
			b.SetMaximumAllowed(key, maximum)
		}
	}
	if f.repositoryVariables != nil {
		b.SetRepositoryVariables(*f.repositoryVariables)
	} else if read.IncludesArea(setting.AreaRepositoryVariables) {
		b.SetRepositoryVariables(baselineRepositoryVariables())
	}
	if f.environments != nil {
		b.SetEnvironments(*f.environments)
	} else if read.IncludesEnvironmentList() {
		b.SetEnvironments(baselineEnvironments())
	}
	if f.rulesets != nil {
		b.SetRulesets(*f.rulesets)
	} else if read.IncludesArea(setting.AreaRulesets) {
		b.SetRulesets(baselineRulesets())
	}
	if f.namedBranchExists != nil {
		b.SetNamedBranch(f.branch, *f.namedBranchExists)
	}
	return b.Build()
}

// addArea は、ResultOf の範囲に設定の領域 area を加える。
func (f *fixture) addArea(area setting.Area) {
	if !slices.Contains(f.areas, area) {
		f.areas = append(f.areas, area)
	}
}

// requireUnpaired は、key が組で決まる設定なら止まる。
func requireUnpaired(key setting.Key) {
	if slices.Contains(pairedKeys, key) {
		invariant.Violated[struct{}]("observationtest: %s is paired with its upper setting and is given only through its pair function", key)
	}
}

// withSetting は、リポジトリ設定 key を観測結果 o にする指定を返す。組の規則を確かめないため、組の規則を持つ関数と Setting、Unavailable からだけ呼ぶ。
func withSetting(key setting.Key, o observation.SettingObservation[setting.Value]) Option {
	return func(f *fixture) {
		f.addArea(key.Area())
		f.settings[key] = o
	}
}

// combined は、options を順に当てる一つの指定を返す。
func combined(options ...Option) Option {
	return func(f *fixture) {
		for _, option := range options {
			option(f)
		}
	}
}

// withRulesets は、Ruleset の一覧の観測結果を rulesets にする指定を返す。
func withRulesets(rulesets observation.Rulesets) Option {
	return func(f *fixture) {
		f.addArea(setting.AreaRulesets)
		f.rulesets = &rulesets
	}
}
