package cmd

import (
	"context"
	"io"
	"log/slog"

	"github.com/spf13/cobra"

	"github.com/tmknom/reco/internal/plan"
	"github.com/tmknom/reco/internal/present/progressview"
)

func newPlanCmd(env Environment, log *slog.Logger, deps dependencies) *cobra.Command {
	var repo repoFlag
	var format formatFlag
	var detailedExitCode bool
	config := newConfigFlag()
	c := &cobra.Command{
		Use:   "plan",
		Short: "Show the changes that would bring the current settings to the configuration",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// 出力形式は、どちらの入口関数を呼ぶかだけを変え、トークンの選択と変更計画の Config を変えない
			run := func(ctx context.Context, out io.Writer, entry func(context.Context, plan.Config) error) error {
				return entry(ctx, plan.Config{
					Token: func(ctx context.Context) (string, error) {
						return obtainToken(ctx, log, env.Getenv, deps.githubCLIToken)
					},
					Configuration:             config.file(env.WorkDir),
					Selection:                 repo.selection(),
					Out:                       out,
					GitHubOptions:             githubClientOptions(log, deps),
					DistinguishPlannedChanges: detailedExitCode,
					Progress:                  progressview.New(c.ErrOrStderr()),
				})
			}
			return runInFormat(c.Context(), format.format(), c.OutOrStdout(),
				func(ctx context.Context, out io.Writer) error { return run(ctx, out, plan.Run) },
				func(ctx context.Context, out io.Writer) error { return run(ctx, out, plan.RunJSON) })
		},
	}
	c.Flags().Var(config, "config", "path to the configuration file")
	c.Flags().Var(&repo, "repo", "declared repository to plan")
	c.Flags().Var(&format, "format", "output format: default or json")
	c.Flags().BoolVar(&detailedExitCode, "detailed-exitcode", false, "exit with 2 when the plan has changes that can be applied")
	return c
}
