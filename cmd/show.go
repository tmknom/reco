package cmd

import (
	"context"
	"io"
	"log/slog"

	"github.com/spf13/cobra"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/show"
)

func newShowCmd(env Environment, log *slog.Logger, deps dependencies) *cobra.Command {
	var repo repoFlag
	var format formatFlag
	c := &cobra.Command{
		Use:   "show",
		Short: "Show the current settings of a repository",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// 出力形式は、どちらの入口関数を呼ぶかだけを変え、トークンの選択と観測の Config を変えない
			run := func(ctx context.Context, out io.Writer, entry func(context.Context, show.Config) error) error {
				token, err := obtainToken(ctx, log, env.Getenv, deps.githubCLIToken)
				if err != nil {
					return err
				}
				return entry(ctx, show.Config{
					Token:         token,
					Target:        repo.reference,
					Out:           out,
					GitHubOptions: githubClientOptions(log, deps),
				})
			}
			return runInFormat(c.Context(), format.format(), c.OutOrStdout(),
				func(ctx context.Context, out io.Writer) error { return run(ctx, out, show.Run) },
				func(ctx context.Context, out io.Writer) error { return run(ctx, out, show.RunJSON) })
		},
	}
	c.Flags().Var(&repo, "repo", "repository to show")
	c.Flags().Var(&format, "format", "output format: default or json")
	markFlagRequired(c, "repo")
	return c
}

// markFlagRequired は、c の flag name を必須にする。
// MarkFlagRequired が失敗するのは、定義していない flag の名前を渡したときだけである。
func markFlagRequired(c *cobra.Command, name string) {
	if err := c.MarkFlagRequired(name); err != nil {
		invariant.Violated[struct{}]("cmd: %v", err)
	}
}
