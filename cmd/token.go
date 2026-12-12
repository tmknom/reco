package cmd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// errNoToken は、どこからもトークンを得られなかったことを表す。JSON モードの失敗結果が、認証情報の取得不能を文言ではなく値で判別するために使う。
var errNoToken = errors.New("no token")

// obtainToken は、selectToken でトークンを選び、選んだ取得元を診断ログに出す。
func obtainToken(ctx context.Context, log *slog.Logger, getenv func(string) string, githubCLIToken func(context.Context) (string, error)) (string, error) {
	token, source, err := selectToken(ctx, getenv, githubCLIToken)
	if err != nil {
		return "", err
	}
	log.DebugContext(ctx, "token selected", "token_source", source)
	return token, nil
}

// selectToken は CLI 仕様の認証情報の選択規則に従ってトークンを選び、トークンと取得元を返す。
// 値をトリムしないのは、空白だけの値も利用者が明示した値として扱い、補完しないため。
// トークンと取得元を struct にまとめないのは、トークンを持つ値をまるごとログに渡す経路を作らないため。
func selectToken(ctx context.Context, getenv func(string) string, githubCLIToken func(context.Context) (string, error)) (token, source string, err error) {
	if token := getenv("GH_TOKEN"); token != "" {
		return token, "GH_TOKEN", nil
	}
	if token := getenv("GITHUB_TOKEN"); token != "" {
		return token, "GITHUB_TOKEN", nil
	}
	token, err = githubCLIToken(ctx)
	// 中断は認証情報の問題ではないため、トークンの用意を案内しない
	if err != nil && ctx.Err() != nil {
		return "", "", err
	}
	if err != nil {
		return "", "", fmt.Errorf("%w: set GH_TOKEN or GITHUB_TOKEN, or log in to github.com with gh: %w", errNoToken, err)
	}
	return token, "gh", nil
}
