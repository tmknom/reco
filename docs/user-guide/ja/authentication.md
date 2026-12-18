# Authentication

reco は、GitHub CLI（`gh` コマンド）のトークンか、環境変数 `GH_TOKEN` か `GITHUB_TOKEN` で渡されたトークンで GitHub にアクセスします。どちらの場合も、対象のリポジトリで Admin ロールを持つアカウントのトークンが要ります。

## gh にログインして使う

GitHub CLI にログインしておく方法が、もっとも簡単です。事前に `gh auth login` で github.com にログインしておけば、reco がそのトークンを使います。

```bash
reco show --repo OWNER/REPO
```

`show` が対象のリポジトリの設定を表示すれば、トークンを使えています。

reco が使うのは、`gh` で github.com に対してアクティブなアカウントのトークンです。`gh auth switch` で切り替えたアカウントがそのまま使われ、reco の表示には、どのアカウントで操作しているかが出ません。複数のアカウントを使い分けているときは、`gh auth status` でアクティブなアカウントを確かめます。

## 環境変数で渡す

特定のアカウントや fine-grained personal access token で動かすときと、`gh` が入っていないコンテナイメージで動かすときは、トークンを `GH_TOKEN` 環境変数で渡します。

```bash
export GH_TOKEN=$(gh auth token --user OTHER_ACCOUNT)
reco show --repo OWNER/REPO
```

reco は、`GH_TOKEN`、`GITHUB_TOKEN`、`gh` の順にトークンを探し、最初に見つかったものを使います。環境変数のどちらかに値があれば、`gh` のトークンは使いません。

どこからトークンを得たかは、`--log-level debug` を付けると、標準エラー出力の `token_source` で確かめられます。トークンそのものは出ません。CI などで、渡したつもりの環境変数が空で、別の取得元のトークンが使われていないかを確かめるときに使います。

```text
{"time":"...","level":"DEBUG","msg":"token selected","token_source":"GITHUB_TOKEN"}
```

## トークンに要るロールと権限

トークンでできることは、トークンの持ち主（`gh` にログインしたアカウント）が対象のリポジトリで持つロールを超えません。Admin より下のロールでは、GitHub が値を返さない設定があるため、`show` はエラーで止まり、`plan` と `apply` も、設定ファイルに書いた設定によって止まります。

fine-grained personal access token を渡すときは、対象のリポジトリについて、管理する設定に合わせて次の権限を与えます。読むだけなら read で足り、`apply` で変える設定の権限は write にします。reco が動作を確かめているのは GitHub CLI のトークンで、表は GitHub の公式資料が示す権限です。

| 権限 | 要る設定 |
|---|---|
| Administration | `general`、`security`、`rulesets`、`actions` の `permissions` から `artifact_and_log_retention` まで、Environment の作成、更新、削除 |
| Actions | `environments` の読み取り、`actions.oidc_subject` |
| Variables | `actions.variables` |
| Environments | `environments[].variables`、`state: absent` と書いた Environment の Secret の名前の一覧 |
| Contents | `default_branch` に書いたブランチがあるかの確認。read で足りる |

## References

- [CLI 仕様](../../spec/cli.md)：トークンの選び方、`gh` からの取得の条件、reco が動作を確かめたロール、Environment の削除と Environment Secret の一覧、ブランチの存在の読み取りに要る権限（3章）、診断ログに出す取得元（5.2節）
- [GitHub API 仕様](../../research/README.md)：エンドポイントごとに要る fine-grained personal access token の権限（各文書の1章）
