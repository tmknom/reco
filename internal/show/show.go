// Package show は、show コマンドの処理の流れを持つ。
package show

import (
	"context"
	"io"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/observation"
	"github.com/tmknom/reco/internal/present/observationview"
	"github.com/tmknom/reco/internal/repository"
)

// Config は Run と RunJSON の入力。
type Config struct {
	Token         string
	Target        repository.Reference
	Out           io.Writer
	GitHubOptions []github.Option
}

// Run は対象リポジトリを観測し、観測結果を Out に書く。
func Run(ctx context.Context, cfg Config) error {
	observed, err := observe(ctx, cfg)
	if err != nil {
		return err
	}
	return observationview.WriteShowYAML(cfg.Out, cfg.Target, observed)
}

// RunJSON は対象リポジトリを観測し、観測結果を機械可読な結果として Out に書く。観測に失敗したら Out に何も書かない。
func RunJSON(ctx context.Context, cfg Config) error {
	observed, err := observe(ctx, cfg)
	if err != nil {
		return err
	}
	return observationview.WriteShowJSON(cfg.Out, observed)
}

// observe は、対象リポジトリのすべての設定の領域を観測する。出力形式が観測の範囲と要求の並びを変えないよう、Run と RunJSON が共有する。
func observe(ctx context.Context, cfg Config) (observation.Result, error) {
	client := github.New(cfg.Token, cfg.GitHubOptions...)
	// 失敗の文言は対象名を含むため、ここでは包み直さない
	return client.Observe(ctx, cfg.Target, observation.EntireScope())
}
