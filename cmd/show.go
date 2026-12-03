package cmd

import (
	"context"
	"io"

	"github.com/spf13/cobra"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/show"
)

func newShowCmd(env Environment, deps dependencies) *cobra.Command {
	var repo repoFlag
	var format formatFlag
	c := &cobra.Command{
		Use:   "show",
		Short: "Show the current settings of a repository",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// 出力形式は、どちらの入口関数を呼ぶかだけを変え、トークンの選択と観測の Config を変えない
			run := func(ctx context.Context, out io.Writer, entry func(context.Context, show.Config) error) error {
				token, err := selectToken(ctx, env.Getenv, deps.githubCLIToken)
				if err != nil {
					return err
				}
				return entry(ctx, show.Config{
					Token:         token,
					Target:        repo.reference,
					Out:           out,
					GitHubOptions: deps.githubOptions,
				})
			}
			switch format.format() {
			case formatDefault:
				return run(c.Context(), c.OutOrStdout(), show.Run)
			case formatJSON:
				return writeFailureResultOnError(c.Context(), c.OutOrStdout(), repo.reference, func(ctx context.Context, out io.Writer) error {
					return run(ctx, out, show.RunJSON)
				})
			}
			return invariant.UnhandledCase[error](format.format())
		},
	}
	c.Flags().Var(&repo, "repo", "repository to show")
	c.Flags().Var(&format, "format", "output format: default or json")
	// MarkFlagRequired が失敗するのは、直前に定義した flag の名前を誤ったときだけである
	if err := c.MarkFlagRequired("repo"); err != nil {
		invariant.Violated[struct{}]("cmd: %v", err)
	}
	return c
}
