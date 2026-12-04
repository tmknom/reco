// Package plan は、plan コマンドの処理の流れを持つ。
package plan

import (
	"context"
	"errors"
	"io"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/changeplandisplay"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/repository"
)

// Config は Run と RunJSON の入力。
type Config struct {
	Token string
	// Configuration は設定宣言を読み込む設定ファイル。
	Configuration configuration.File
	// Selection は利用者が明示したリポジトリ指定。明示しなければ nil。
	Selection     *repository.Reference
	Out           io.Writer
	GitHubOptions []github.Option
}

// Run は変更計画を生成し、Out に書く。GitHub の設定は更新しない。
func Run(ctx context.Context, cfg Config) error {
	p, err := generate(ctx, cfg)
	if err != nil {
		return err
	}
	return presentPlan(cfg, p)
}

// RunJSON は変更計画を生成し、機械可読な結果として Out に書く。生成に失敗したら Out に何も書かない。GitHub の設定は更新しない。
func RunJSON(ctx context.Context, cfg Config) error {
	p, err := generate(ctx, cfg)
	if err != nil {
		return err
	}
	return writeJSON(cfg.Out, p)
}

// generate は、変更計画を生成する。出力形式が設定宣言の読み込み、対象の選択、観測の範囲と要求の並びを変えないよう、Run と RunJSON が共有する。
func generate(ctx context.Context, cfg Config) (changeplan.Plan, error) {
	client := github.New(cfg.Token, cfg.GitHubOptions...)
	return changeplan.Generate(ctx, client, cfg.Configuration, cfg.Selection)
}

// presentPlan は、変更計画 p を Out に書く。
// apply が承認の前に行うのと同じく承認の対象を導き、導けない変更計画を plan でも失敗にする。
// 利用者がすべての理由を読めるよう、変更計画を最後まで書いてから error を返す。書けなかったときも、適用不能の理由を失わないよう両方を返す。
func presentPlan(cfg Config, p changeplan.Plan) error {
	_, writeErr := io.WriteString(cfg.Out, changeplandisplay.Text(cfg.Configuration.Path, p))
	_, err := p.ChangesToApprove()
	return errors.Join(writeErr, err)
}
