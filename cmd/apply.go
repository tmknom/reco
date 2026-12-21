package cmd

import (
	"context"
	"io"
	"log/slog"

	"github.com/spf13/cobra"

	"github.com/tmknom/reco/internal/apply"
	"github.com/tmknom/reco/internal/approval"
	"github.com/tmknom/reco/internal/present/progressview"
)

func newApplyCmd(env Environment, log *slog.Logger, deps dependencies) *cobra.Command {
	var repo repoFlag
	var autoApprove bool
	var format formatFlag
	config := newConfigFlag()
	c := &cobra.Command{
		Use:   "apply",
		Short: "Apply the changes that bring the current settings to the configuration after approval",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			// 承認の手段と承認方法は同じ分岐で決め、結果に示す承認方法と実際の承認の手段を食い違わせない
			method := approval.Interactive
			approve := func(ctx context.Context) error {
				return requestApproval(ctx, env.Stdin, env.StdinIsTerminal, c.ErrOrStderr())
			}
			if autoApprove {
				method = approval.Automatic
				approve = func(ctx context.Context) error {
					return approveAutomatically(ctx, c.ErrOrStderr())
				}
			}
			// 出力形式は、どちらの入口関数を呼ぶかと、変更計画の提示と結果を書く先だけを変え、トークンの選択、承認、変更計画の Config を変えない
			run := func(ctx context.Context, presentation, out io.Writer, entry func(context.Context, apply.Config) error) error {
				return entry(ctx, apply.Config{
					Token: func(ctx context.Context) (string, error) {
						return obtainToken(ctx, log, env.Getenv, deps.githubCLIToken)
					},
					Configuration:   config.file(env.WorkDir),
					Selection:       repo.selection(),
					Out:             out,
					PresentationOut: presentation,
					ApprovalMethod:  method,
					Approve:         approve,
					After:           deps.after,
					GitHubOptions:   githubClientOptions(log, deps),
					Log:             log,
					Progress:        progressview.New(c.ErrOrStderr()),
				})
			}
			return runInFormat(c.Context(), format.format(), c.OutOrStdout(),
				func(ctx context.Context, out io.Writer) error {
					return run(ctx, out, out, apply.Run)
				},
				func(ctx context.Context, out io.Writer) error {
					// stdout を一つの JSON オブジェクトに保つため、人が読む変更計画は stderr に提示する
					return run(ctx, c.ErrOrStderr(), out, apply.RunJSON)
				})
		},
	}
	c.Flags().Var(config, "config", "path to the configuration file")
	c.Flags().Var(&repo, "repo", "declared repository to apply")
	c.Flags().BoolVar(&autoApprove, "auto-approve", false, "approve the change plan automatically without prompting")
	c.Flags().Var(&format, "format", "output format: default or json")
	return c
}
