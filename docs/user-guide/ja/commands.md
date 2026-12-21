# Commands

reco のコマンドは三つです。`show` で今の設定を見て設定ファイルを書き、`plan` で変更計画を確かめ、`apply` で承認して設定を変えます。

| コマンド | 用途 | GitHub の設定を変えるか |
|---|---|---|
| `show` | 一つのリポジトリの今の設定を見る | 変えない |
| `plan` | 設定ファイルと今の設定を比べ、変更計画を見る | 変えない |
| `apply` | 変更計画を見て承認し、設定を変える | 承認したあとに変える |

## `show`

`--repo` で指定したリポジトリの今の設定を表示します。設定ファイルを書く前に、今の値を確かめるときに使います。設定ファイルに書いていないリポジトリも指定できます。

```bash
$ reco show --repo example/project-a
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true
      allow_auto_merge: true
      ...
    actions:
      ...
      artifact_and_log_retention:
        days: 90 # maximum allowed: 400
      ...
      # variables: none
    ...
    security:
      dependabot_alerts: true
      dependabot_security_updates: true
      # secret_scanning: unavailable (the repository is private)
      ...
```

例は途中を `...` で省いています。表示は設定ファイルと同じ構造の YAML です。管理したい設定の行だけを残して値を書き換えれば、設定ファイルになります。

## `plan`

設定ファイルと GitHub 上の今の設定を比べ、変える予定の設定（変更計画）を表示します。GitHub の設定は変えません。

```bash
reco plan                      # ./reco.yaml に書いた全リポジトリを対象にする
reco plan --repo OWNER/REPO    # 設定ファイルに書いたリポジトリのうち、一つに絞る
reco plan --config PATH        # ./reco.yaml 以外の設定ファイルを読む
```

```bash
$ reco plan
Reading example/project-a (1 of 1)...
Configuration: ./reco.yaml

Repository: example/project-a
  general.delete_branch_on_merge: true -> false
  actions.variables.DEPLOY_REGION: absent -> "ap-northeast-1"
  security.dependabot_alerts: true -> false
    Side effect: GitHub also disables the dependency graph
    Side effect: GitHub also disables dependabot_security_updates, which is currently true

Plan: 1 repository to update, 3 changes
Repositories checked: 1
```

先頭の `Reading` の行は、reco がそのリポジトリの設定を GitHub から読み始めたことを示します。変更計画とは別に、標準エラー出力に出ます。

`->` の左が GitHub の今の値、右が設定ファイルに書いた値です。比べるのは設定ファイルに書いた設定だけで、書いていない設定が変わっていても変更計画には出ません。

`Side effect:` のように変更の下に字下げされた行は、その変更に伴って GitHub 上で起きることを示します。承認すると、その内容も含めて実行されます。

### 適用できない変更

今のリポジトリの状態では変えられない変更には、`Applicability: not applicable` の行が付きます。

```bash
$ reco plan
Reading example/project-a (1 of 1)...
Configuration: ./reco.yaml

Repository: example/project-a
  general.delete_branch_on_merge: true -> false
  security.secret_scanning: (private repository) -> true
    Applicability: not applicable (the repository is private; remove secret_scanning, which reco manages only on public repositories)

Plan: 1 repository to update, 2 changes
Repositories checked: 1

Plan cannot be applied.
```

この行が一つでもあると、`plan` はエラーで終わり、`apply` は承認を求めず、ほかの変更も含めて何も変えません。括弧の中の直し方に従って設定ファイルを直し、実行し直します（[Troubleshooting](troubleshooting.md#plan-cannot-be-applied-と表示された)）。

## `apply`

変更計画を表示して承認を求め、承認されたら設定を変えます。`--repo` と `--config` は `plan` と同じように使えます。

```bash
$ reco apply
Reading example/project-a (1 of 1)...
Configuration: ./reco.yaml

Repository: example/project-a
  general.delete_branch_on_merge: false -> true

Plan: 1 repository to update, 1 change
Repositories checked: 1

Apply these changes? [y/N]: y
Applying changes...
example/project-a: applying general.delete_branch_on_merge...
  example/project-a: completed

Apply complete.
Repositories completed: 1
```

`apply` は、先に実行した `plan` の結果を使わず、変更計画を作り直して表示します。承認するのは、このとき表示された内容です。

`reading again in 8s (attempt 5 of 9)` のような行が出ているあいだは、reco が GitHub の反映を待っています。中断せずに待ちます（[Troubleshooting](troubleshooting.md#apply-が止まって見える)）。

どこかの変更が完了しなかったら、reco は残りの変更を始めずに止まり、すでに反映した変更は元に戻しません。結果が `failed` の変更は、GitHub に一部が反映されている可能性があります。`failed` や `not attempted` が出たときにすることは [Troubleshooting](troubleshooting.md#apply-が途中で止まった) にあります。

### 承認

承認として受け付けるのは、小文字の `y` か `yes` だけです。それ以外の入力や、何も入力せずに Enter を押したときは、何も変えずに終わります。

承認は端末でだけ受け付けます。パイプで `y` を流し込んだときのように、標準入力が端末でないときは、変更計画を表示したあと、設定を変えずにエラーで終わります。

CI のように端末のない環境で使うときは、`--auto-approve` を付けます。reco は承認を求めず、`Changes automatically approved (--auto-approve).` の行を標準エラー出力に出して、そのまま設定を変えます。削除を含め、適用できる変更はすべて人が読む前に実行されるため、使う前に [Safety](safety.md#--auto-approve-を使うとき) を読みます。

## 終了コード

| 終了コード | 意味 |
|---:|---|
| `0` | 成功した。`plan` は、変える予定の設定があっても `0` で終わる |
| `1` | 失敗した。`plan` に `Plan cannot be applied.` が出たときと、`apply` で完了しなかった変更があるときを含む |
| `2` | `plan` に `--detailed-exitcode` を付けたときだけ使う。変える予定の設定があり、すべて `apply` で変えられる |

## オプションの一覧

```bash
reco [--log-level LEVEL] show  --repo OWNER/REPO [--format FORMAT]
reco [--log-level LEVEL] plan  [--config PATH] [--repo OWNER/REPO] [--detailed-exitcode] [--no-progress] [--format FORMAT]
reco [--log-level LEVEL] apply [--config PATH] [--repo OWNER/REPO] [--auto-approve] [--no-progress] [--format FORMAT]
```

| オプション | 使えるコマンド | 意味 | 省略したとき |
|---|---|---|---|
| `--repo OWNER/REPO` | すべて | 対象にするリポジトリを一つ指定する。`plan` と `apply` では、設定ファイルに書いたリポジトリだけを指定できる | `plan` と `apply` は設定ファイルに書いた全リポジトリが対象。`show` では省略できない |
| `--config PATH` | `plan`、`apply` | 読む設定ファイルのパス | `./reco.yaml` |
| `--auto-approve` | `apply` | 承認を求めずに設定を変える（[承認](#承認)） | 承認を求める |
| `--detailed-exitcode` | `plan` | 変える予定の設定があれば、終了コード `2` で終わる（[終了コード](#終了コード)） | 変える予定があっても `0` で終わる |
| `--no-progress` | `plan`、`apply` | `Reading` の行や待っているあいだの行など、実行の途中経過を示す行を標準エラー出力に出さない（[スクリプトや CI から実行する](operations.md#スクリプトや-ci-から実行する)） | 出す |
| `--format FORMAT` | すべて | 出力の形。`default` か `json`。`json` では、結果を一つの JSON にして標準出力に書く。大文字では書けない | `default` |
| `--log-level LEVEL` | すべて | 診断ログを出すレベル（`debug`、`info`、`warn`、`error` など）。エラーの原因を調べるときに `debug` を付ける（[Troubleshooting](troubleshooting.md#エラーの見方)） | `error`（エラーのほかは出さない） |
| `--help`（`-h`） | すべて | 使い方を表示する | |
| `--version`（`-v`） | コマンドを付けない `reco` | バージョンを表示する | |

## References

- [CLI 仕様](../../spec/cli.md)：コマンドとオプション、`--format` の値、承認、進行ログ、終了コード
- [表示仕様](../../spec/output.md)：`show`、`plan`、`apply` の表示の行と、その行が伝えること
- [JSON 出力の JSON Schema](../../../schema/json-output.schema.json)：`--format json` の JSON の形と、フィールドごとの説明
- [JSON 表示仕様](../../spec/json-output.md)：JSON のフィールドと列挙値の意味、値が足される列挙、`format_version` と互換性
