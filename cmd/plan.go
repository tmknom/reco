package cmd

import (
	"github.com/spf13/cobra"

	"github.com/tmknom/reco/internal/plan"
)

func newPlanCmd(env Environment, deps dependencies) *cobra.Command {
	var repo repoFlag
	config := newConfigFlag()
	c := &cobra.Command{
		Use:   "plan",
		Short: "Show the changes that would bring the current settings to the configuration",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			token, err := selectToken(c.Context(), env.Getenv, deps.githubCLIToken)
			if err != nil {
				return err
			}
			return plan.Run(c.Context(), plan.Config{
				Token:         token,
				Configuration: config.file(env.WorkDir),
				Selection:     repo.selection(),
				Out:           c.OutOrStdout(),
				GitHubOptions: deps.githubOptions,
			})
		},
	}
	c.Flags().Var(config, "config", "path to the configuration file")
	c.Flags().Var(&repo, "repo", "declared repository to plan")
	return c
}
