// Package observation は、GitHub について確かめられたことと確かめられなかったことを推測せずに表す、観測結果のモデルと認識の規則を持つ。
// HTTP と GitHub の応答の形を知らず、GitHub と通信する package が応答をこのモデルへ翻訳する。
package observation

import (
	"fmt"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/setting"
)

// Result は、一回の観測で確認できた、リポジトリ指定が指す実体の ID と、読み取った設定の領域の設定ごとの、設定の観測結果である。
// 設定できる値の範囲を GitHub が設定と同じ応答で返す設定については、その範囲も含む。
// リポジトリリソースを読み取った設定の領域については、リポジトリリソースの観測結果も含む。
// 読み取った観測の範囲を伴い、範囲の外の値を引くと補わずに止まる。
// ResultBuilder でだけ組み立てる。ゼロ値は何も読んでいない観測結果で、値を引く操作はどれも止まる。
type Result struct {
	repositoryID reading[repository.ID]
	scope        Scope
	// settings は、範囲にある設定の領域のリポジトリ設定の観測結果を、管理の単位の Key ごとに持つ。範囲の外の設定は持たない。
	settings map[setting.Key]SettingObservation[setting.Value]
	// maximumAllowed は、設定できる値の範囲を GitHub が返す設定の上限を、Key ごとに持つ。
	maximumAllowed      map[setting.Key]int
	repositoryVariables reading[Variables]
	environments        reading[Environments]
	rulesets            reading[Rulesets]
	// namedBranch は、観測を使う側が名指したブランチの存在で、名指したブランチが観測したデフォルトブランチと違うときだけ読み取る。
	namedBranch reading[branchExistence]
}

// branchExistence は、観測を使う側が名指したブランチの存在の観測結果である。
type branchExistence struct {
	name   string
	exists bool
}

// RepositoryID は、リポジトリ指定が指す実体の ID を返す。
func (r Result) RepositoryID() repository.ID {
	return r.repositoryID.get("repository ID")
}

// Covers は、この観測結果を読み取った観測の範囲が、範囲 scope を覆うかを返す。
// 使う側は、判断に要る範囲を覆わない観測結果で判断しないために確かめる（ドメインモデルの観測の範囲）。
// 範囲を比べるだけで、Environment ごとの変数や Ruleset ごとの値を読んだかは確かめない。それらは引いたときに、読んでいなければ止まる。
func (r Result) Covers(scope Scope) bool {
	return r.scope.Covers(scope)
}

// Setting は、管理の単位 unit の設定の観測結果を返す。
// Ruleset、Environment、その中の設定と変数、Repository Variable は、読み取った一覧から引き、一覧を読んでいなければ止まる。
// ほかのリポジトリ設定は、範囲にある設定の領域の観測結果から引き、読み取らなかった領域の設定は補わずに止まる。
// Key を足すたびに直す箇所を作らないよう、定数を列挙せず Key の形で分ける。
func (r Result) Setting(unit setting.Unit) SettingObservation[setting.Value] {
	key := unit.Key()
	switch {
	case key.HasRulesetName():
		return r.Rulesets().Lookup(unit.Ruleset()).SettingObservation()
	case key == setting.EnvironmentResource:
		return r.Environments().Lookup(unit.Environment()).SettingObservation()
	case key.HasEnvironmentName() && key.HasVariableName():
		return r.Environments().Lookup(unit.Environment()).Variable(unit.Variable())
	case key.HasEnvironmentName():
		return r.Environments().Lookup(unit.Environment()).Setting(key)
	case key.HasVariableName():
		return r.RepositoryVariables().Lookup(unit.Variable())
	}
	o, ok := r.settings[key]
	if !ok {
		return invariant.Violated[SettingObservation[setting.Value]]("observation: not read in this observation: %s", key)
	}
	return o
}

// MaximumAllowed は、管理の単位 unit の設定に GitHub が返した上限を返す。
// 上限を読み取らなかった設定では、0 の上限と取り違えないよう止まる。
func (r Result) MaximumAllowed(unit setting.Unit) int {
	maximum, ok := r.maximumAllowed[unit.Key()]
	if !ok {
		return invariant.Violated[int]("observation: maximum allowed of %s is not read in this observation", unit.Key())
	}
	return maximum
}

// NamedBranchExists は、名指したブランチ name が存在すると観測したかを返す。
// name を読んでいない観測では止まる。読んでいないブランチを存在しないとして返すと、確かめていない存在で適用可能性と変更前提を判断するため。
func (r Result) NamedBranchExists(name string) bool {
	subject := fmt.Sprintf("branch %q", name)
	branch := r.namedBranch.get(subject)
	if branch.name != name {
		return invariant.Violated[bool]("observation: not read in this observation: %s", subject)
	}
	return branch.exists
}

// RepositoryVariables は、読み取った Repository Variable の一覧を返す。
func (r Result) RepositoryVariables() Variables {
	return r.repositoryVariables.get("repository variables")
}

// Environments は、読み取った Environment の一覧を返す。
func (r Result) Environments() Environments {
	return r.environments.get("environments")
}

// Rulesets は、読み取った Ruleset の一覧の観測結果を返す。
func (r Result) Rulesets() Rulesets {
	return r.rulesets.get("rulesets")
}
