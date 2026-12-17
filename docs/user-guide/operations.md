# Operations

複数のリポジトリを reco で管理していくときの手順です。

## リポジトリを管理に加える

新しいリポジトリを設定ファイルに足す前に、`show` でそのリポジトリの現在の設定を見ます。`show` が設定を表示できれば、reco がそのリポジトリを読み取れることも確かめられます。

```bash
reco show --repo example/project-d
```

`show` の表示は設定ファイルと同じ構造です。表示の `repositories` の下の要素から、管理したい設定の行を残して値を書き換え、設定ファイルの `repositories` の下に書き足します。

```yaml
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true

  - name: example/project-d
    general:
      delete_branch_on_merge: true
```

`--repo` で足したリポジトリを指定して `plan` を実行し、変更計画が意図どおりかを確かめます。

```text
$ reco plan --repo example/project-d
Configuration: ./reco.yaml

Repository: example/project-d
  general.delete_branch_on_merge: false -> true

Plan: 1 repository to update, 1 change
Repositories checked: 1
```

意図どおりなら、`reco apply --repo example/project-d` で、足したリポジトリだけに適用します。

## 一つのリポジトリに絞って実行する

`plan` と `apply` に `--repo OWNER/REPO` を付けると、設定ファイルに書いたリポジトリのうち一つだけを対象にできます。reco が GitHub から読み取るのも、そのリポジトリだけです。ほかのリポジトリを権限の不足などで読み取れなくても、対象にしたリポジトリの `plan` と `apply` は実行できます。`--repo` を付けても、設定ファイルのどこかに書き方の誤りがあれば止まります。

## リポジトリを並べる順序

reco は、設定ファイルに並べた順にリポジトリを更新し、あるリポジトリの変更が完了しなかったら、それより後ろのリポジトリは更新しません。先に更新したいリポジトリを前に書きます。

途中で止まった `apply` のあとにもう一度 `apply` すると、reco は今の値から変更計画を作り直すため、残りの変更が対象になります。

## スクリプトや CI から apply する

CI のように端末のない環境から設定を変えるときは、`--auto-approve` と `--format json` を付けます。結果は標準出力に一つの JSON で出て、人が読む変更計画は標準エラー出力に出ます。

```bash
reco apply --auto-approve --format json >result.json 2>apply.log
```

成否は、終了コードと JSON の両方で確かめます。終了コードが `0` なのは、JSON の `status` が `succeeded` のときだけです。オプションの誤りや、標準出力に書けなかったときなど、JSON が出ないこともあるため、標準出力が一つの JSON として読めることも確かめます。

`status` が `succeeded` でなかったときは、`plan` を実行して、残っている変更を確かめてから次の手を決めます。`logical_changes` に `failed` があれば、GitHub に変更が残っている可能性があります。reco は変更を元に戻すことも、送り直すこともしません。

`--auto-approve` は、適用できる変更を人が読む前にすべて実行します。使う前に [Safety](safety.md#--auto-approve-を使うとき) を読みます。`apply` の前に `plan --format json` で確かめるときは、`status` に加えて、`side_effects`、`notes`、`resumed_settings` が空でない変更があるかを見ます。

JSON の設定の値を読むときは、値があるかを `has("value")` で確かめます。reco が読み取れなかった設定は `value` を持たないため、jq などで `.value` をそのまま条件にすると、読み取れなかった真偽値の設定を `false` と読み違えます。

## 定期的に差分を確かめる

GitHub の設定画面などで設定が変えられると、設定ファイルと GitHub の値が食い違います。定期的に `plan` を実行すると、この食い違いに気付けます。

```text
$ reco plan
No changes.
Repositories checked: 3
```

`Repository:` の行が出たら、そのリポジトリに食い違いがあるか、今の値を確かめられない設定があります。食い違いがある設定は、GitHub 側の値を残したいなら設定ファイルをその値に書き直し、設定ファイルの値にしたいなら `apply` します。

`plan` が比べるのは、設定ファイルに書いた設定だけです。書いていない設定が変わっても、変更計画には出ません。

CI の定期実行などで、食い違いがあるときだけ知らせたいなら、`--detailed-exitcode` を付けます。食い違いがなければ `0`、`apply` で直せる食い違いがあれば `2`、直せない食い違いがあるか失敗したら `1` で終わります（[Commands](commands.md#終了コード)）。

```bash
code=0
reco plan --detailed-exitcode >plan.txt || code=$?
case $code in
  0) ;;
  2) echo "設定ファイルと GitHub の値が食い違っている（plan.txt を読む）" ;;
  *) echo "plan が失敗したか、apply で直せない食い違いがある"; exit 1 ;;
esac
```

## 変えた値を戻す

reco で変えた設定を元の値に戻すには、設定ファイルにその設定の元の値を書き、`apply` します。設定ファイルから行を消すだけでは、GitHub の値は戻りません。

戻す可能性がある変更は、承認の前に、変更計画で `->` の前に出ている元の値を控えておきます。`->` の前が括弧で示された変更は、reco がその値を読めていないため、変更計画からは控えられません。

書いた設定を変えると GitHub が一緒に変える、書いていない設定の値（`allowed_actions` を `selected` から変えると消える `selected_actions` など）は、`->` の前ではなく、変更計画の `Side effect:` の行に出ます。そのうち設定ファイルに書けない設定は、GitHub の設定画面で元の値に戻します。

## 管理をやめる

ある設定を reco で管理しないようにするには、設定ファイルからその設定の行を消します。リポジトリ全体の管理をやめるときは、`name` を含むそのリポジトリの設定を丸ごと消します。

- `general:` などの下に設定が残らなくなるときは、`general:` などの行も消す
- `allowed_actions` をやめるときは、`selected_actions` もまとめて消す

消しても、GitHub の値はその時点のまま変わりません。値を戻してから管理をやめたいときは、先に元の値を書いて `apply` し、そのあとで消します。

使い終えたリポジトリをアーカイブするときは、GitHub の設定画面か `gh repo archive` でアーカイブし、設定ファイルからそのリポジトリを消します。reco はアーカイブ済みのリポジトリを扱わず、設定ファイルに残すと `plan` と `apply` がエラー終了します。ほかのリポジトリだけを対象にするなら `--repo` でも実行できます。

`environments` から要素を消しても、GitHub 上の Environment はそのまま残り、reco が管理しなくなるだけです。reco が作成した Environment も同じです。

Environment を消すときは、要素を消す前に `name` と `state: absent` だけに書き換えて `apply` します。`plan` が、消える保護設定と、一緒に消える変数の名前と値、Secret の名前を示すので、戻す可能性があるなら控えておきます。Secret の値は控えられず、消えたあとは取り戻せません。消えたことを確かめたら、その要素を消して管理をやめられます（[Configuration](configuration.md#environment-を消す)）。

消す前に、その Environment を参照するワークフローを直します。参照が残ったままワークフローが動くと、GitHub は保護ルールも Secret もない Environment を同じ名前で作り、ジョブはその Environment で動きます。

Repository Variables と Environment Variables も、行を消しただけでは GitHub 上に残ります。変数を消すときは、行を消す前に `value` を `state: absent` に書き換えて `apply` します。`plan` が消える値を示すので、戻す可能性があるなら控えておきます。消えたことを確かめたら、その行を消して管理をやめられます（[Configuration](configuration.md#ワークフローから読む変数を管理する)）。

Ruleset も同じです。`rulesets` から要素を消すと、GitHub 上の Ruleset はそのまま残り、reco が管理しなくなるだけです。Ruleset を消すときは、要素を消す前に `name` と `state: absent` だけに書き換えて `apply` します。`plan` が消える Ruleset の内容の全体を示すので、戻す可能性があるなら控えておきます。消えたことを確かめたら、その要素を消して管理をやめられます（[Configuration](configuration.md#ruleset-を消す)）。

## References

- [CLI 仕様](../spec/cli.md)：`apply` が今の値から変更計画を作り直すこと（2.1節）、`--repo` で選べるリポジトリと、設定ファイル全体の検証（2.2節、2.3節）、更新の順序と、完了しなかったリポジトリのあとの扱い（4章）、JSON モードの出力先と、JSON が出ない場合（5.1節）、終了コード（6章）
- [JSON 表示仕様](../spec/json-output.md)：`apply` の JSON の `status` と変更結果（10章）
- [表示仕様](../spec/output.md)：変更計画の表示（3章）、`show` の表示（5章）
- [要求定義](../spec/requirements.md)：設定ファイルに書いたリポジトリだけを対象にすること（FR-002）、異常のあとに更新を続けないこと（INV-005）
- [YAML 設定仕様](../spec/configuration.md)：未記載の設定を管理しないこと（2章）、空の階層を拒否すること（1章、14.1節）、`allowed_actions` と `selected_actions` の組み合わせ（4.1節）、存在しないことの宣言による変数の削除（10.3節）、存在しないことの宣言による Environment の削除（11.6節）、存在しないことの宣言による Ruleset の削除（13.6節）
- [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md)：存在しない Environment を参照するワークフローを実行すると、GitHub が保護ルールもシークレットもない Environment を作ること（1.1）、削除で変数とシークレットも消えること（5.1）
