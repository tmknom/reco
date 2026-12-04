package cmd

import (
	"context"
	"io"

	"github.com/spf13/cobra"

	"github.com/tmknom/reco/internal/apply"
	"github.com/tmknom/reco/internal/invariant"
)

func newApplyCmd(env Environment, deps dependencies) *cobra.Command {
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
			method := apply.ApprovalInteractive
			approve := func(ctx context.Context) error {
				return requestApproval(ctx, env.Stdin, env.StdinIsTerminal, c.ErrOrStderr())
			}
			if autoApprove {
				method = apply.ApprovalAutomatic
				approve = func(ctx context.Context) error {
					return approveAutomatically(ctx, c.ErrOrStderr())
				}
			}
			// 出力形式は、どちらの入口関数を呼ぶかと、変更計画の提示と結果を書く先だけを変え、トークンの選択、承認、変更計画の Config を変えない
			run := func(ctx context.Context, presentation, out io.Writer, entry func(context.Context, apply.Config) error) error {
				token, err := selectToken(ctx, env.Getenv, deps.githubCLIToken)
				if err != nil {
					return err
				}
				return entry(ctx, apply.Config{
					Token:           token,
					Configuration:   config.file(env.WorkDir),
					Selection:       repo.selection(),
					Out:             out,
					PresentationOut: presentation,
					ApprovalMethod:  method,
					Approve:         approve,
					After:           deps.after,
					GitHubOptions:   deps.githubOptions,
				})
			}
			switch format.format() {
			case formatDefault:
				return run(c.Context(), c.OutOrStdout(), c.OutOrStdout(), apply.Run)
			case formatJSON:
				return writeFailureResultOnError(c.Context(), c.OutOrStdout(), func(ctx context.Context, out io.Writer) error {
					// stdout を一つの JSON オブジェクトに保つため、人が読む変更計画は stderr に提示する
					return run(ctx, c.ErrOrStderr(), out, apply.RunJSON)
				})
			}
			return invariant.UnhandledCase[error](format.format())
		},
	}
	c.Flags().Var(config, "config", "path to the configuration file")
	c.Flags().Var(&repo, "repo", "declared repository to apply")
	c.Flags().BoolVar(&autoApprove, "auto-approve", false, "approve the change plan automatically without prompting")
	c.Flags().Var(&format, "format", "output format: default or json")
	return c
}
