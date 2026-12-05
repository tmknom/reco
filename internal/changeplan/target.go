package changeplan

import (
	"fmt"
	"slices"

	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/repository"
)

// Targets は、設定宣言全体を検証してから選んだ対象リポジトリの宣言。LoadTargets が返した値を Generate に渡す。
// 型で分けるのは、GitHub へ要求を送る前に入力の検証を終えたことを、生成の側で確かめ直さずに済ませるため。
// ゼロ値は対象を持たず、Generate は空の変更計画を返す。
type Targets struct {
	// repositories は、選択した対象リポジトリごとの宣言を設定宣言の並びで持つ。
	repositories []configuration.RepositoryDeclaration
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

// selectTargets は、対象リポジトリにするリポジトリごとの宣言を設定宣言の並びで返す。
func selectTargets(d configuration.Declaration, selection *repository.Reference) ([]configuration.RepositoryDeclaration, error) {
	if selection == nil {
		return d.Repositories, nil
	}
	i := slices.IndexFunc(d.Repositories, func(r configuration.RepositoryDeclaration) bool {
		return r.Reference.EqualFold(*selection)
	})
	if i < 0 {
		return nil, fmt.Errorf("repository %s is not declared", selection)
	}
	return d.Repositories[i : i+1], nil
}
