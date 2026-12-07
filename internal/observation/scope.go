package observation

import (
	"slices"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/setting"
)

// Scope は観測の範囲。一回の観測で読む設定の領域と、リポジトリリソースごとの読み取りを送るリポジトリリソースと、存在を読むブランチである。
// Environment では個別パターンと変数の一覧、Ruleset では値の詳細の読み取りを、範囲にあるリポジトリリソースにだけ送る。
// environmentDeletionLosses は、削除で失われるものを示すために変数と Secret の一覧まで読む Environment で、allResources に含めない。
// 範囲を変えるメソッドは新しい範囲を返し、元の範囲とそこから作ったほかの範囲を書き換えない。
type Scope struct {
	areas                     []setting.Area
	allResources              bool
	environments              []setting.EnvironmentName
	environmentDeletionLosses []setting.EnvironmentName
	rulesets                  []setting.RulesetName
	branch                    string
}

// EntireScope は、すべての設定の領域と、一覧のすべてのリポジトリリソースを範囲とする。状態確認の範囲である。
// 削除で失われるものまで読む Environment は持たないため、Environment Secret の一覧はどの Environment にも読まない。
func EntireScope() Scope {
	return Scope{areas: setting.Areas(), allResources: true}
}

// ScopeOf は、管理の単位 units が属する設定の領域と、units が名指すリポジトリリソースを範囲とする。
// 管理の単位から引く設定とリポジトリリソースが観測結果に必ずあるよう、計画と実行はどちらもこの関数で範囲を作る。
func ScopeOf(units []setting.Unit) Scope {
	var s Scope
	for _, unit := range units {
		s.areas = appendMissing(s.areas, unit.Key().Area())
		if unit.Key().HasEnvironmentName() {
			s.environments = appendMissing(s.environments, unit.Environment())
		}
		if unit.Key() == setting.RulesetResource {
			s.rulesets = appendMissing(s.rulesets, unit.Ruleset())
		}
	}
	return s
}

// WithAreas は、s に設定の領域 areas を加えた範囲を返す。
func (s Scope) WithAreas(areas ...setting.Area) Scope {
	s.areas = appendMissing(slices.Clone(s.areas), areas...)
	return s
}

// WithEnvironmentDeletionLosses は、s に、削除で失われるものまで読む Environment として names を加えた範囲を返す。
// 削除で失われる値は個別パターンを含むため、names はリポジトリリソースごとの読み取りの範囲にも入れる。
func (s Scope) WithEnvironmentDeletionLosses(names ...setting.EnvironmentName) Scope {
	s.environments = appendMissing(slices.Clone(s.environments), names...)
	s.environmentDeletionLosses = appendMissing(slices.Clone(s.environmentDeletionLosses), names...)
	return s
}

// WithBranch は、s に、存在を読むブランチとして name を名指した範囲を返す。空文字列は、どのブランチも名指さないこと。
// 名指したブランチが観測したデフォルトブランチと同じなら、観測はその存在を読まない。
func (s Scope) WithBranch(name string) Scope {
	s.branch = name
	return s
}

// WithoutResourceReadsOf は、s から、names の Environment をリポジトリリソースごとの読み取りと削除で失われるものまで読む範囲から外した範囲を返す。
// 設定の領域は外さない。外した Environment の存在は、領域を読めば一覧で確かめられる。
// 名前は Environment の同一性と同じく大文字小文字を区別せずに比べる。
// 一覧のすべてを範囲にした範囲からは名前を外せない。外せないまま返すと、外したつもりの読み取りを黙って送るため止まる。
func (s Scope) WithoutResourceReadsOf(names ...setting.EnvironmentName) Scope {
	if s.allResources {
		return invariant.Violated[Scope]("observation: cannot remove environments from a scope of all repository resources")
	}
	excluded := func(name setting.EnvironmentName) bool {
		return slices.ContainsFunc(names, name.EqualFold)
	}
	s.environments = slices.DeleteFunc(slices.Clone(s.environments), excluded)
	s.environmentDeletionLosses = slices.DeleteFunc(slices.Clone(s.environmentDeletionLosses), excluded)
	return s
}

// Covers は、s で観測した結果が、範囲 required で読むものをすべて読んだかを返す。
// 名前は綴りまで同じものだけを同じとする。計画は作った範囲をそのまま観測に渡すため、綴りの違う同じ名前は現れない。
// 一覧のすべてを範囲にした s は名指した Environment と Ruleset を覆うが、削除で失われるものまで読む Environment は覆わない（IncludesEnvironmentDeletionLoss）。
// required がブランチを名指さなければ、s が名指したブランチは比べない。
func (s Scope) Covers(required Scope) bool {
	if !containsAll(s.areas, required.areas) {
		return false
	}
	if required.allResources && !s.allResources {
		return false
	}
	if !s.allResources && (!containsAll(s.environments, required.environments) || !containsAll(s.rulesets, required.rulesets)) {
		return false
	}
	if !containsAll(s.environmentDeletionLosses, required.environmentDeletionLosses) {
		return false
	}
	return required.branch == "" || required.branch == s.branch
}

// IncludesArea は、設定の領域 area が範囲にあるかを返す。
func (s Scope) IncludesArea(area setting.Area) bool {
	return slices.Contains(s.areas, area)
}

// IncludesEnvironmentList は、Environment の一覧を読む範囲かを返す。
// Environment Variables は属する先の Environment を同じ観測で確かめてから読むため、どちらの領域でも一覧を読む。
func (s Scope) IncludesEnvironmentList() bool {
	return s.IncludesArea(setting.AreaEnvironments) || s.IncludesArea(setting.AreaEnvironmentVariables)
}

// IncludesEnvironment は、一覧の綴り observed の Environment が範囲にあるかを返す。
// Environments.Lookup と同じ比較で「同じ」のときだけ含めるため、Lookup が返す Environment は必ず範囲にある。
// 同一性を判定できない名前は含めない。同じ名前がなければ Lookup は観測不能を返し、その中の値を読まないため。
func (s Scope) IncludesEnvironment(observed string) bool {
	if s.allResources {
		return true
	}
	return namesInclude(s.environments, observed)
}

// IncludesEnvironmentDeletionLoss は、一覧の綴り observed の Environment が、削除で失われるものまで読む範囲にあるかを返す。
// allResources を見ないのは、一覧のすべてを読む状態確認（show）に Secret の要求を送らせないためである。
// 比較は IncludesEnvironment と同じく、Environments.Lookup と同じ比較で「同じ」のときだけ含める。
func (s Scope) IncludesEnvironmentDeletionLoss(observed string) bool {
	return namesInclude(s.environmentDeletionLosses, observed)
}

// IncludesRuleset は、一覧の綴り observed の Ruleset が範囲にあるかを返す。
// Rulesets.Lookup と同じ比較で「同じ」のときだけ含めるため、Lookup が存在するとして返す Ruleset は必ず値を読んでいる。
// 同一性を判定できない名前は含めない。同じ名前がなければ Lookup は観測不能を返し、その値を読まないため。
func (s Scope) IncludesRuleset(observed string) bool {
	if s.allResources {
		return true
	}
	return namesInclude(s.rulesets, observed)
}

// Branch は、存在を読むブランチとして名指した名前を返す。どのブランチも名指さなければ空文字列を返す。
func (s Scope) Branch() string {
	return s.branch
}

// comparableName は、一覧の綴りと突き合わせられる、同一性を判定できる名前。
type comparableName interface {
	Compare(observed string) setting.NameComparison
}

// namesInclude は、names のどれかが一覧の綴り observed と「同じ」かを返す。判定できない名前は含めない。
func namesInclude[N comparableName](names []N, observed string) bool {
	return slices.ContainsFunc(names, func(name N) bool {
		return name.Compare(observed) == setting.NameSame
	})
}

// containsAll は、s が values のすべてを持つかを返す。
func containsAll[T comparable](s, values []T) bool {
	for _, v := range values {
		if !slices.Contains(s, v) {
			return false
		}
	}
	return true
}

// appendMissing は、s に values のうちまだないものを加えて返す。範囲の領域と名前は集合で、同じものを二度持たない。
func appendMissing[T comparable](s []T, values ...T) []T {
	for _, v := range values {
		if !slices.Contains(s, v) {
			s = append(s, v)
		}
	}
	return s
}
