// Package cmd は CLI 層。コマンドを組み立て、実行結果から終了コードを決める。
package cmd

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"time"

	"github.com/spf13/cobra"

	"github.com/tmknom/reco/internal/github"
	"github.com/tmknom/reco/internal/invariant"
	"github.com/tmknom/reco/internal/logger"
	"github.com/tmknom/reco/internal/plan"
)

const exitOK = 0

// ExitFailure は、処理の失敗を表す終了コード。
const ExitFailure = 1

// exitPlannedChanges は、plan --detailed-exitcode が、適用可能な変更予定だけを持つ変更計画を書き終えたことを表す終了コード。
const exitPlannedChanges = 2

// devVersion は、バージョンが埋め込まれていない実行ファイルが --version で表示する値。
// cobra は Version が空だと --version を登録しないため、空のままにしない。
const devVersion = "dev"

// Environment は、CLI の実行環境に由来する依存。
type Environment struct {
	Stdout io.Writer
	Stderr io.Writer
	// Stdin は、承認の入力を読む標準入力。
	Stdin io.Reader
	// StdinIsTerminal は、Stdin が対話端末か。端末の判定は os.Stdin を参照できる main が行う。
	StdinIsTerminal bool
	// Version は、実行ファイルに埋め込まれたバージョン。埋め込まれていなければ空。
	Version string
	// WorkDir は、相対パスの基準にする起動時の作業ディレクトリ。
	WorkDir string
	// Getenv は、環境変数の値を返す。
	// 環境変数の名前は CLI 仕様の約束で、cmd のテストで確かめるため、値ではなく関数で受けて名前を cmd に置く。
	// CLI 仕様が未設定と空を区別しないため、os.LookupEnv ではなく os.Getenv の形にする。
	Getenv func(string) string
}

// dependencies は、実行環境ではなく処理が使う依存。テストは execute からこれを差し替える。
// 差し替える依存が二種類あり可変長引数では並べられないため、GitHub の接続先の Option も struct のフィールドで受ける。
type dependencies struct {
	after         func(time.Duration) <-chan time.Time
	githubOptions []github.Option
	// githubCLIToken は、GitHub CLI からトークンを得る。テストが実行環境の gh と資格情報を使わないよう差し替える。
	githubCLIToken func(context.Context) (string, error)
}

// Dependencies は、ExecuteWith が受け取る、処理が使う依存。どのフィールドも省略できない。
// GitHub の接続先を github.Option ではなく URL で受けるのは、受け入れテストが internal/github に依存せずに渡せるようにするため。
type Dependencies struct {
	After          func(time.Duration) <-chan time.Time
	GitHubBaseURL  *url.URL
	GitHubCLIToken func(context.Context) (string, error)
}

// Execute は args を実行し、終了コードを返す。
func Execute(ctx context.Context, args []string, env Environment) int {
	return execute(ctx, args, env, productionDependencies())
}

// ExecuteWith は、Execute と同じ実行を、本番の依存の代わりに deps で行う。
func ExecuteWith(ctx context.Context, args []string, env Environment, deps Dependencies) int {
	return execute(ctx, args, env, deps.internal())
}

// internal は、省いたフィールドがあれば止まる。省いたまま進めると、そのフィールドを使う実行でだけ、原因の分からない形で止まるため。
func (d Dependencies) internal() dependencies {
	if d.After == nil || d.GitHubBaseURL == nil || d.GitHubCLIToken == nil {
		return invariant.Violated[dependencies]("cmd.Dependencies has a nil field: every field is required")
	}
	return dependencies{
		after:          d.After,
		githubOptions:  []github.Option{github.WithBaseURL(d.GitHubBaseURL)},
		githubCLIToken: d.GitHubCLIToken,
	}
}

// productionDependencies は、Execute が渡す本番の依存を返す。
// execute のテストは待たない after を渡すため、本番の依存が待つことを別に確かめられるよう、Execute の中に書かずに関数に分ける。
func productionDependencies() dependencies {
	return dependencies{after: time.After, githubCLIToken: githubCLI{timeout: githubCLITimeout}.token}
}

// execute は、コマンドの実行の全体を、reco の不具合で止まった処理を拾う境界で包む。
func execute(ctx context.Context, args []string, env Environment, deps dependencies) int {
	level := new(slog.LevelVar)
	level.Set(slog.LevelError)
	log := logger.New(env.Stderr, level)

	var err error
	if caught := invariant.Catch(func() { err = runRoot(ctx, args, env, level, log, deps) }); caught != nil {
		err = caught
	}
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, plan.ErrPlannedChanges):
		return exitPlannedChanges
	}
	writeErrorLine(env.Stderr, err)
	return ExitFailure
}

// runRoot は、コマンドを組み立てて args を実行する。組み立ての不具合も execute の境界で拾えるよう、組み立てから含める。
func runRoot(ctx context.Context, args []string, env Environment, level *slog.LevelVar, log *slog.Logger, deps dependencies) error {
	root := newRootCmd(env, level, log, deps) //nolint:contextcheck // サブコマンドは ExecuteContext に渡した ctx を c.Context() で受け取るため、組み立てに ctx を渡さない
	root.SetArgs(args)
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)
	return root.ExecuteContext(ctx)
}

// newRootCmd は、level と同じ LevelVar で組み立てた log をコマンドに渡す。--log-level の解析が level を変え、log の出力に効く。
func newRootCmd(env Environment, level *slog.LevelVar, log *slog.Logger, deps dependencies) *cobra.Command {
	version := env.Version
	if version == "" {
		version = devVersion
	}
	root := &cobra.Command{
		Use:           "reco",
		Short:         "Declare GitHub repository settings in YAML, review the diff, and apply it",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	// cobra の既定の出力は "reco version X" のため、CLI 仕様が定めるバージョンだけの出力に変える
	root.SetVersionTemplate("{{.Version}}\n")
	root.PersistentFlags().TextVar(level, "log-level", level, "diagnostic log `LEVEL`: debug, info, warn, or error")
	root.AddCommand(newApplyCmd(env, log, deps))
	root.AddCommand(newPlanCmd(env, log, deps))
	root.AddCommand(newShowCmd(env, log, deps))
	return root
}
