package cmd

import (
	"github.com/spf13/cobra"

	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/show"
)

func newShowCmd(env Environment, deps dependencies) *cobra.Command {
	var repo repoFlag
	c := &cobra.Command{
		Use:   "show",
		Short: "Show the current settings of a repository",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			token, err := selectToken(c.Context(), env.Getenv, deps.githubCLIToken)
			if err != nil {
				return err
			}
			return show.Run(c.Context(), show.Config{
				Token:         token,
				Target:        repo.reference,
				Out:           c.OutOrStdout(),
				GitHubOptions: deps.githubOptions,
			})
		},
	}
	c.Flags().Var(&repo, "repo", "repository to show")
	// MarkFlagRequired が失敗するのは、直前に定義した flag の名前を誤ったときだけである
	if err := c.MarkFlagRequired("repo"); err != nil {
		invariant.Violated[struct{}]("cmd: %v", err)
	}
	return c
}
