package cmd

import (
	"context"
	"errors"
	"fmt"
)

// errNoToken は、どこからもトークンを得られなかったことを表す。JSON モードの失敗結果が、認証情報の取得不能を文言ではなく値で判別するために使う。
var errNoToken = errors.New("no token")

// selectToken は CLI 仕様の認証情報の選択規則に従ってトークンを選ぶ。
// 値をトリムしないのは、空白だけの値も利用者が明示した値として扱い、補完しないため。
func selectToken(ctx context.Context, getenv func(string) string, githubCLIToken func(context.Context) (string, error)) (string, error) {
	if token := getenv("GH_TOKEN"); token != "" {
		return token, nil
	}
	if token := getenv("GITHUB_TOKEN"); token != "" {
		return token, nil
	}
	token, err := githubCLIToken(ctx)
	// 中断は認証情報の問題ではないため、トークンの用意を案内しない
	if err != nil && ctx.Err() != nil {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("%w: set GH_TOKEN or GITHUB_TOKEN, or log in to github.com with gh: %w", errNoToken, err)
	}
	return token, nil
}
