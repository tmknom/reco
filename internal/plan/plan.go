// Package plan は、plan コマンドの処理の流れを持つ。
package plan

import (
	"context"
	"errors"
	"io"

	"github.com/tmknom/reco/internal/changeplan"
	"github.com/tmknom/reco/internal/configuration"
	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/planobservation"
	"github.com/tmknom/reco/internal/present/changeplanview"
	"github.com/tmknom/reco/internal/present/progressview"
	"github.com/tmknom/reco/internal/repository"
)

// Config は Run と RunJSON の入力。
type Config struct {
	// Token は、GitHub API へのアクセスに使うトークンを返す。外部プロセスを起動し得るため、入力の検証を終えてから一度だけ呼ぶ。
	Token func(ctx context.Context) (string, error)
	// Configuration は設定宣言を読み込む設定ファイル。
	Configuration configuration.File
	// Selection は利用者が明示したリポジトリ指定。明示しなければ nil。
	Selection     *repository.Reference
	Out           io.Writer
	GitHubOptions []github.Option
	// DistinguishPlannedChanges は、変更予定のある変更計画を書き終えたとき、ErrPlannedChanges を返して変更予定のない変更計画と区別するか。
	DistinguishPlannedChanges bool
	// Progress は、進行ログの書き手。ゼロ値なら出さず、ほかは変わらない。
	Progress progressview.Writer
}

// Run は変更計画を生成し、Out に書く。GitHub の設定は更新しない。
func Run(ctx context.Context, cfg Config) error {
	p, err := generate(ctx, cfg)
	if err != nil {
		return err
	}
	if err := presentPlan(cfg, p); err != nil {
		return err
	}
	return plannedChangesError(cfg, p)
}

// RunJSON は変更計画を生成し、機械可読な結果として Out に書く。入力の検証か計画時の観測に失敗して変更計画を作れなければ、Out に何も書かない。GitHub の設定は更新しない。
func RunJSON(ctx context.Context, cfg Config) error {
	p, err := generate(ctx, cfg)
	if err != nil {
		return err
	}
	if err := writeJSON(cfg.Out, p); err != nil {
		return err
	}
	return plannedChangesError(cfg, p)
}

// generate は、選んだ全対象を計画時に観測してから、変更計画を生成する。出力形式が設定宣言の読み込み、対象の選択、観測の範囲と要求の並びを変えないよう、Run と RunJSON が共有する。
func generate(ctx context.Context, cfg Config) (changeplan.Plan, error) {
	targets, err := changeplan.LoadTargets(cfg.Configuration, cfg.Selection)
	if err != nil {
		return changeplan.Plan{}, err
	}
	token, err := cfg.Token(ctx)
	if err != nil {
		return changeplan.Plan{}, err
	}
	observed, err := planobservation.ObserveTargets(ctx, github.New(token, cfg.GitHubOptions...), targets, cfg.Progress.PlanObservationStarting)
	if err != nil {
		return changeplan.Plan{}, err
	}
	return changeplan.Generate(observed), nil
}

// presentPlan は、変更計画 p を Out に書く。
// apply が承認の前に行うのと同じく承認の対象を導き、導けない変更計画を plan でも失敗にする。
// 利用者がすべての理由を読めるよう、変更計画を最後まで書いてから error を返す。書けなかったときも、適用不能の理由を失わないよう両方を返す。
func presentPlan(cfg Config, p changeplan.Plan) error {
	_, writeErr := io.WriteString(cfg.Out, changeplanview.Text(cfg.Configuration.Path, p))
	_, err := p.ChangesToApprove()
	return errors.Join(writeErr, err)
}

// plannedChangesError は、変更計画 p を書き終えたあとに呼び、区別を求められていて p が変更予定を持てば ErrPlannedChanges を返す。
func plannedChangesError(cfg Config, p changeplan.Plan) error {
	if cfg.DistinguishPlannedChanges && p.HasPlannedChanges() {
		return ErrPlannedChanges
	}
	return nil
}
