package changeplan

import (
	"fmt"
	"slices"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/repository"
	"github.com/tmknom/reco/internal/settingdef"
)

// Targets は、設定宣言全体を検証してから選んだ対象リポジトリの宣言。LoadTargets だけが作る。
// 型で分けるのは、GitHub へ要求を送る前に入力の検証を終えたことを、観測と生成の側で確かめ直さずに済ませるため。
// ゼロ値は対象を持たない。
type Targets struct {
	// repositories は、選択した対象リポジトリごとの宣言を設定宣言の並びで持つ。
	repositories []configuration.RepositoryDeclaration
}

// Target は、計画時の観測の前の一つの対象リポジトリ。Targets.All だけが作る。
// 宣言を公開しないのは、入力の検証と対象の選択を経ていない宣言から変更計画を作らせないため。
type Target struct {
	declaration configuration.RepositoryDeclaration
}

// ObservedTarget は、計画時の観測を終えた一つの対象リポジトリで、その宣言と計画時の観測結果の組。Target.WithObservation だけが作る。
// 組で持つのは、宣言と観測結果を別々の並びで渡し、数や対応を食い違わせないため。
type ObservedTarget struct {
	declaration configuration.RepositoryDeclaration
	observed    observation.Result
}

// LoadTargets は、設定ファイルを読み込んで設定宣言全体を検証し、selection で選んだ対象を返す。selection が nil なら宣言された全リポジトリを選ぶ。
// 失敗は ErrInvalidInput として判定できる。文言が設定ファイルのパスか対象名を含むため、文言を変えずに返す。
func LoadTargets(file configuration.File, selection *repository.Reference) (Targets, error) {
	declaration, err := file.Load()
	if err != nil {
		return Targets{}, &invalidInputError{err: err}
	}
	repositories, err := selectTargets(declaration, selection)
	if err != nil {
		return Targets{}, &invalidInputError{err: err}
	}
	return Targets{repositories: repositories}, nil
}

// All は、選んだ対象リポジトリを設定宣言の並びで返す。
func (t Targets) All() []Target {
	targets := make([]Target, 0, len(t.repositories))
	for _, declaration := range t.repositories {
		targets = append(targets, Target{declaration: declaration})
	}
	return targets
}

// Reference は、対象リポジトリの宣言の name を返す。
func (t Target) Reference() repository.Reference {
	return t.declaration.Reference
}

// PlanScope は、この対象リポジトリの計画時の観測の範囲を返す。範囲は観測結果を使う計画が決める。
func (t Target) PlanScope() observation.Scope {
	return planScope(t.declaration.DesiredState, settingdef.All())
}

// WithObservation は、この対象リポジトリを PlanScope の範囲で観測した計画時の観測結果 observed と組にする。
// observed が PlanScope を覆わなければ、判断に要る値を読んでいないため止まる。
func (t Target) WithObservation(observed observation.Result) ObservedTarget {
	if !observed.Covers(t.PlanScope()) {
		return invariant.Violated[ObservedTarget]("changeplan: the observation of %s does not cover the plan scope", t.declaration.Reference)
	}
	return ObservedTarget{declaration: t.declaration, observed: observed}
}

// selectTargets は、対象リポジトリにするリポジトリごとの宣言を設定宣言の並びで返す。
func selectTargets(d configuration.Declaration, selection *repository.Reference) ([]configuration.RepositoryDeclaration, error) {
	if selection == nil {
		return d.Repositories, nil
	}
	i := slices.IndexFunc(d.Repositories, func(r configuration.RepositoryDeclaration) bool {
		return r.Reference.EqualFold(*selection)
	})
	if i < 0 {
		return nil, fmt.Errorf("repository %s is not declared in the configuration file; plan and apply take only declared repositories; run reco show to see its current settings", selection)
	}
	return d.Repositories[i : i+1], nil
}
