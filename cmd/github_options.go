package cmd

import (
	"log/slog"
	"time"

	"github.com/tmknom/reco/internal/github"
)

func githubClientOptions(log *slog.Logger, deps dependencies) []github.Option {
	return append(deps.githubOptions, github.WithRequestLog(log, time.Now))
}
