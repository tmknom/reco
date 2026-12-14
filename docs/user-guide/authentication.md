# Authentication

reco は、GitHub CLI（`gh` コマンド）のトークンか、環境変数 `GH_TOKEN` か `GITHUB_TOKEN` で渡されたトークンで GitHub にアクセスします。

## gh にログインして使う

GitHub CLI にログインしておく方法が、もっとも簡単です。
事前に `gh auth login` で github.com にログインしておけば、reco がそのトークンを使います。

```bash
reco show --repo OWNER/REPO
```

`show` が対象のリポジトリの設定を表示すれば、トークンを使えています。

reco は、`GH_TOKEN` と `GITHUB_TOKEN` がどちらも空のときだけ、`gh auth token --hostname github.com` を一度実行して、トークンを受け取ります。

- `plan` と `apply` は、設定ファイルと `--repo` に誤りがないことを確かめてから `gh` を実行する。誤りがあれば、`gh` を実行せずにエラーで止まる
- 使うのは、`gh` で github.com に対してアクティブなアカウントのトークンである。`gh auth switch` で切り替えたアカウントがそのまま使われ、reco の表示には、どのアカウントで操作しているかが出ない
- `gh` がない、または github.com にログインしていなければ、エラーで止まる
- `gh` が10秒で応答しなければ、エラーで止まる。macOS のキーチェーンが資格情報の利用の許可を求める画面を出したときも、10秒のうちに許可しなければ止まる
- カレントディレクトリにある `gh` は使わない。PATH に `.` などの相対パスがあって、そこで `gh` が先に見つかると、エラーで止まる

## 環境変数で渡す

特定のアカウントや fine-grained personal access token で動かすときは、トークンを `GH_TOKEN` 環境変数で渡します。
`GH_TOKEN` が空のときは `GITHUB_TOKEN` を使います。

```bash
export GH_TOKEN=$(gh auth token --user OTHER_ACCOUNT)
reco show --repo OWNER/REPO
```

コンテナイメージには `gh` が入っていないため、環境変数で渡します（[Installation](installation.md)）。`--auto-approve` と組み合わせるときの注意は [Safety](safety.md#--auto-approve-を使うとき) にあります。

## 使われた取得元を確かめる

reco は、どこからトークンを得たかを通常は表示しません。`--log-level debug` を付けると、標準エラー出力の `token_source` に、使った取得元（`GH_TOKEN`、`GITHUB_TOKEN`、`gh` のどれか）が出ます。トークンそのものは出ません。

```text
{"time":"...","level":"DEBUG","msg":"token selected","token_source":"GITHUB_TOKEN"}
```

CI などで渡したつもりの環境変数が空で、別の取得元のトークンが使われていないかを、この行で確かめられます。

## トークンの持ち主のロール

トークンでできることは、トークンの持ち主（`gh` にログインしたアカウント）が対象のリポジトリで持つロールを超えません。reco には、対象のリポジトリで Admin ロールを持つアカウントのトークンを渡します。

Read など Write より下のロールでは、GitHub がマージ方式などの一般設定（`general`）の値の一部を応答に含めないため、`show`、`plan`、`apply` のどれもエラーで止まります。

Admin より下のロールでは、Dependabot alerts、Dependabot security updates、Secret scanning、リポジトリの push protection の値を読めないため、`show` と、`security` にこれらの設定を書いたリポジトリの `plan` と `apply` がエラーで止まります。公開リポジトリの `apply` は、`general` だけを書いた場合も、更新の前後に Secret scanning の値を読むため、同じく止まります。`general` の設定を変えるにも Admin ロールが要るため、この読み取りで要るロールは増えません。Private vulnerability reporting の値は Admin より下のロールでも読めますが、変えるには Admin ロールが要ります。CodeQL の Default setup は、Admin ロールを持つアカウントの `gh` のトークンなら、読むことも変えることもできます。fine-grained personal access token を渡すときは、読むのに Administration の read の権限を、変えるのに Administration の write の権限を与えます。

## Environment を消すときの権限

Environment に `state: absent` を書いたリポジトリでは、その Environment が GitHub 上にあれば、`plan` と `apply` が Environment Secret の名前の一覧も読み、`apply` が承認のあとに Environment を消します。Admin ロールを持つアカウントの `gh` のトークンなら、どちらもできます。fine-grained personal access token を渡すときは、Secret の一覧を読むのに Environments の read の権限を、Environment を消すのに Administration の write の権限を与えます。Secret の一覧を読めないトークンでは、`plan` と `apply` はエラーで止まります。

## デフォルトブランチを変えるときの権限

`default_branch` を書いたリポジトリでは、書いたブランチが今のデフォルトブランチと違えば、`plan` と `apply` がそのブランチがあるかを読みます。Admin ロールを持つアカウントの `gh` のトークンなら読めます。fine-grained personal access token を渡すときは、Contents の read の権限を与えます。読めないトークンでは、`plan` と `apply` はエラーで止まります。

## References

- [CLI 仕様](../spec/cli.md)：トークンの選び方、`gh` からの取得の条件と失敗の分類、reco が動作を確かめたロール、Environment の削除と Environment Secret の一覧、ブランチの存在の読み取りに要る権限（3章）、診断ログに出す取得元（5.2節）
- [GitHub ブランチ API 仕様](../research/branches.md)：ブランチの取得に要る権限（1章）
- [GitHub Actions シークレット API 仕様](../research/actions-secrets.md)：Environment Secret の一覧に要る権限（1章）
- [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md)：Environment の削除に要る権限（1章）
