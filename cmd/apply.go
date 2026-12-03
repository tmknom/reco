package cmd

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/tmknom/reco/internal/apply"
)

func newApplyCmd(env Environment, deps dependencies) *cobra.Command {
	var repo repoFlag
	var autoApprove bool
	config := newConfigFlag()
	c := &cobra.Command{
		Use:   "apply",
		Short: "Apply the changes that bring the current settings to the configuration after approval",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			token, err := selectToken(c.Context(), env.Getenv, deps.githubCLIToken)
			if err != nil {
				return err
			}
			approve := func(ctx context.Context) error {
				return requestApproval(ctx, env.Stdin, env.StdinIsTerminal, c.ErrOrStderr())
			}
			if autoApprove {
				approve = func(ctx context.Context) error {
					return approveAutomatically(ctx, c.ErrOrStderr())
				}
			}
			return apply.Run(c.Context(), apply.Config{
				Token:         token,
				Configuration: config.file(env.WorkDir),
				Selection:     repo.selection(),
				Out:           c.OutOrStdout(),
				Approve:       approve,
				After:         deps.after,
				GitHubOptions: deps.githubOptions,
			})
		},
	}
	c.Flags().Var(config, "config", "path to the configuration file")
	c.Flags().Var(&repo, "repo", "declared repository to apply")
	c.Flags().BoolVar(&autoApprove, "auto-approve", false, "approve the change plan automatically without prompting")
	return c
}
