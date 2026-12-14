# Troubleshooting

## エラーの見方

reco のエラーは、標準エラー出力に JSON の1行で出ます。`error` の値が、多くの場合、reco が何をしようとして、どのリポジトリで、なぜ止まったかを示します。

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"fetch repository example/project-a: authentication failed (HTTP 401)"}
```

この例では、`example/project-a` の設定を読み取ろうとして、認証に失敗しています。エラーで止まったときは、`apply` が更新を始めたあとでなければ、GitHub の設定は何も変わっていません。

エラーだけでは原因が分からないときは、`--log-level debug` を付けて実行し直します。標準エラー出力に、使ったトークンの取得元と、GitHub への要求ごとの記録（HTTP メソッド、URL、応答のステータスなど）が、エラーと同じ JSON の1行ずつで出ます。トークンと、要求と応答の本文（Variable の値など）は出ません。

```bash
reco --log-level debug plan 2> reco-debug.log
```

取得元の行の読み方は [Authentication](authentication.md) の「使われた取得元を確かめる」にあります。

## トークンがない、認証に失敗する

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"no token: set GH_TOKEN or GITHUB_TOKEN, or log in to github.com with gh: gh not found in PATH"}
```

`no token` で始まるエラーは、`GH_TOKEN` と `GITHUB_TOKEN` が空で、`gh` からもトークンを得られなかったときに出ます。`gh auth login` で github.com にログインするか、`GH_TOKEN` にトークンを渡します。コンテナイメージには `gh` がないため、`GH_TOKEN` を渡して `-e GH_TOKEN` も付けます。

`gh` からトークンを得られなかった理由は、エラーの末尾に出ます。`gh` が書いたエラーは、トークンを含み得るため表示しません。末尾が `gh auth token failed` なら、`gh auth status --hostname github.com` を実行して、github.com にログインしているかを確かめます。reco が `gh` を使う条件は [Authentication](authentication.md) にあります。

`authentication failed (HTTP 401)` が出るときは、使ったトークンが無効です。`gh` のトークンなら `gh auth login` でログインし直し、環境変数で渡したトークンなら取り直します。

## 権限が足りない

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"fetch repository example/project-a: not found or not accessible (HTTP 404)"}
```

`HTTP 404`、`HTTP 403`、`missing fields` のどれかを含むエラーは、トークンの持ち主（`gh` にログインしたアカウント）がそのリポジトリで十分なロールを持っていないときや、トークンの権限が足りないときに出ます。そのリポジトリで Admin ロールを持つアカウントのトークンを使います。`gh` のトークンを使っているなら、`gh auth status` で、github.com のアクティブなアカウントを確かめます。`HTTP 404` は、リポジトリの名前の綴りを誤ったときにも出ます。`apply` の更新が `HTTP 404` で拒否されたときは、[GitHub が更新を拒否した](#github-が更新を拒否した) を見ます。

## `Plan cannot be applied.` と表示された

変更計画に `Applicability: not applicable` の行が付いた変更があると、`plan` と `apply` は変更計画の最後に `Plan cannot be applied.` を表示し、エラーで終わります。`apply` は承認を求めず、ほかのリポジトリも含めて何も変えません。

```text
Repository: example/project-a
  actions.permissions.sha_pinning_required: (GitHub Actions disabled) -> true
    Applicability: not applicable (GitHub Actions is disabled; declare enabled: true or allowed_actions to enable it)

Plan: 1 repository to update, 1 change
Repositories checked: 1

Plan cannot be applied.
```

理由は、`Applicability:` の行の括弧の中にあります。セミコロンの前が成り立っていないこと、後ろが設定ファイルの直し方です。この例では、同じリポジトリに `enabled: true` か `allowed_actions` を書き足します。

設定ファイルを直したら、`plan` で `Plan cannot be applied.` が消えたことを確かめ、`apply` を実行し直します。

## `apply` が途中で止まった

`apply` の結果に `failed` か `not attempted` があるときです。reco は、どこかの変更が完了しなかったら、残りの変更を始めずに止まります。すでに反映した変更は元に戻りません。

```text
Applying changes...
  example/project-a: failed
    Update request: succeeded
    Desired state: does not match
  example/project-b: no change needed
  example/project-c: not attempted
    Stopped: a preceding repository did not complete

Note: Some changes may already have been applied. No automatic rollback was performed. Run reco plan to see the remaining changes.
```

結果の下の行は、止まった理由を示します。

- **`Update request:`**：GitHub が更新を受け付けたか。`unknown` は、受け付けたか分からないことを示す。reco は要求を送り直さないため、変更が済んだかは `plan` で確かめる
- **`Desired state:`**：更新のあとに読み直した値が、設定ファイルのとおりだったか
- **`Precondition:`**：承認のあとに GitHub 上の値が変わった、今の値を読めなかったなどの理由で、reco が更新を始める前の確認で止まり、その更新を送らなかった

次の順に進めます。

1. 結果のあとに出るエラーの行と、結果の下の行から、止まった原因を確かめて取り除く
2. `plan` を実行し、残っている変更を確かめる。完了した変更は、変更計画に出ない
3. `apply` を実行し直して、残りの変更を適用する

`apply` に `--log-level debug` を付けると、更新の前後に値を読み直して確かめるたびの記録も、標準エラー出力に出ます。結果の行は最後に確かめた内容だけを示すため、何回読み直したか、なぜ読み直しをやめたか（`reobservation`）は、この記録で確かめます。`limit_reached` でやめていたなら、GitHub の反映が、reco の読み直す上限より遅かった可能性があります。時間をおいて `plan` で確かめます。

### 更新は受け付けられたが、設定ファイルのとおりにならない

`Update request: succeeded` と `Desired state: does not match` が並ぶときです。`Possible cause:` の行があれば、その行が原因の候補を示します。次の設定では、`Possible cause:` の行は出ませんが、原因の候補が分かっています。

| 変えた設定 | 原因の候補と、次にすること |
|---|---|
| `actions.oidc_subject` の `use_immutable_subject: false` | `apply` が数十秒かかってからこの結果になったときである。GitHub は、2026年7月15日より後に作られたリポジトリと、その日より後に名前を変えたか移転したリポジトリに、`use_immutable_subject: true` の形を強制する。そのようなリポジトリでは、`false` への更新を受け付けても値を `true` のまま保つことがある。`plan` で今の値が `true` のままかを確かめ、変わっていなければ、設定ファイルの `use_immutable_subject` を `true` に直すか、行を消して reco がこの値を変えないようにする |
| Environment の `reviewers` | GitHub は、担当者にできない ID（存在しない利用者の ID など）を、担当者にできる利用者と一緒に受け取ると、更新を受け付けたうえで、担当者にできない ID を黙って除く。リポジトリへの権限を持たない利用者だけを書いたときは、担当者が1人もいない承認の設定が残る（`plan` には `[] (protection rule without reviewers)` と出る）。`plan` で今の担当者を見て除かれた利用者を特定し、その ID が正しいか、その利用者がリポジトリへの権限を持つかを確かめる。ID を直すか権限を与えてから、`apply` し直す |

### GitHub が更新を拒否した

`Update request: rejected` のときは、結果のあとに出るエラーの行が、拒否された操作（`set wait_timer of environment` など）と HTTP ステータスを示します。エラーの行は原因を示しませんが、次の組み合わせでは、原因の候補が分かっています。

| エラーの行に含まれるもの | 次にすること |
|---|---|
| `request not processable (HTTP 422)`（`set required reviewers of environment` のエラー） | GitHub が担当者の変更を受け付けなかった。担当者は変わっていない。書いた ID がどれも存在しない利用者の ID だったか、非公開リポジトリで担当者を設定できない料金プラン（公式資料は GitHub Free、Pro、Team を挙げる）だった可能性がある。そのような非公開リポジトリでは、担当者を外す変更（`reviewers: []`）も `422` になることがある。ID を直すか、その Environment の `reviewers` を設定ファイルから外してから `apply` し直す |
| `request not processable (HTTP 422)`（`set wait_timer of environment` のエラー） | GitHub が待機時間の変更を受け付けなかった。待機時間は変わっていない。非公開リポジトリで待機時間を設定できない料金プラン（公式資料は GitHub Free、Pro、Team を挙げる）だった可能性がある。GitHub Free の非公開リポジトリでは、`0` にする変更も `422` になる。その Environment の `wait_timer` を設定ファイルから外してから `apply` し直す |
| `request not processable (HTTP 422)`（`set prevent_self_review of environment` のエラー） | GitHub が「Prevent self-review」の変更を受け付けなかった。承認のあとに担当者が外されたか Environment が削除されたため、更新の時点で担当者がいなかった可能性がある。`plan` で担当者と `prevent_self_review` を確かめてから `apply` し直す |
| `request not processable (HTTP 422)`（`set can_admins_bypass of environment` のエラー） | GitHub が管理者による迂回の変更を受け付けなかった。reco が確かめた範囲では、GitHub は公開と非公開のどちらのリポジトリでもこの変更を受け付けた。`can_admins_bypass` は GitHub の公式の REST API のドキュメントに記載のない項目のため、GitHub が扱いを変えた可能性がある。`plan` で今の値を確かめ、その Environment の `can_admins_bypass` を設定ファイルから外して、GitHub の画面の「Allow administrators to bypass configured protection rules」で設定する |
| `not found or not accessible (HTTP 404)`（`delete environment` のエラー） | 削除する予定の Environment が、更新の直前の確認のあとに消された可能性がある。`plan` で今の状態を確かめる。`environments.<名前>` の行が出なければ、その Environment はもうない |
| `request conflicts with the current state (HTTP 409)`（`create repository variable` か `create environment variable` のエラー） | 作ろうとした名前（大文字と小文字だけが違う名前を含む）の変数が、GitHub 上にすでにある。更新の直前の確認のあとに作られた可能性がある。`plan` で今の値を確かめてから、`apply` し直す |
| `request not processable (HTTP 422)`（`create repository variable`、`update repository variable`、`create environment variable`、`update environment variable` のエラー） | GitHub が変数の作成か値の変更を受け付けなかった。値が上限（48,000 バイト）を超えたか、作成では変数の数が上限（リポジトリに500件、一つの Environment に100件）に達していた可能性がある。値が長すぎれば短くし、変数が多すぎれば GitHub 上の不要な変数を減らしてから `apply` し直す |
| `not found or not accessible (HTTP 404)`（`delete repository variable` か `delete environment variable` のエラー） | 消そうとした変数が、GitHub 上になかった可能性がある。更新の直前の確認のあとに消されたときに出る。`plan` で今の状態を確かめる。変数がなければ、その変数の行は変更計画に出ない |
| `request not processable (HTTP 422)`（`update code scanning default setup` のエラー） | GitHub が CodeQL の Default setup の更新を受け付けなかった。拒否された更新は Default setup も Actions も変えない。原因は次のどれかの可能性がある。`languages` に、GitHub の綴りでない言語の名前か、リポジトリにない言語を書いた。GitHub Actions が無効のリポジトリで構成しようとした（同じ `apply` で `enabled: false` を先に適用した場合も含む）。更新の直前の確認のあとに、Default setup が未構成にされた。`languages` の綴りとリポジトリの言語、GitHub の設定画面で Actions が有効かを確かめ、直してから、`plan` で確かめて `apply` し直す |
| `request conflicts with the current state (HTTP 409)`（`update code scanning default setup` のエラー） | CodeQL の Default setup で、別の構成の検証が進んでいる可能性がある。誰かが設定画面で構成を変えた直後か、少し前の `apply` の検証が終わっていない場合に起きる。GitHub の設定画面か Actions の `CodeQL Setup` の実行で終わったことを確かめ、`plan` で今の状態を確かめてから、`apply` し直す |
| `request not processable (HTTP 422)`（`create ruleset` のエラー） | GitHub が Ruleset の作成を受け付けなかった。`plan` で今の状態を確かめる。その Ruleset の行が作成（`absent -> present`）でなくなっていれば、作ろうとした名前（大文字と小文字だけが違う名前を含む）の Ruleset が、更新の直前の確認のあとに作られた可能性がある。まだ作成として出れば、書いた値（`Integration` の `actor_id` や、リポジトリにインストールされていない App の `integration_id` など）を GitHub が受け付けなかった可能性がある。値を直してから `apply` し直す |
| `request not processable (HTTP 422)`（`update ruleset` のエラー） | GitHub が Ruleset の内容の置き換えを受け付けなかった。書いた値（`Integration` の `actor_id` や、リポジトリにインストールされていない App の `integration_id` など）を GitHub が受け付けなかった可能性がある。値を直してから `apply` し直す |
| `not found or not accessible (HTTP 404)`（`update ruleset` のエラー） | 内容を置き換える予定の Ruleset が、更新の直前の確認のあとに消された可能性がある。`plan` で今の状態を確かめる。Ruleset がなければ、その Ruleset は作成（`absent -> present`）として出る |
| `not found or not accessible (HTTP 404)`（`delete ruleset` のエラー） | 削除する予定の Ruleset が、更新の直前の確認のあとに消された可能性がある。`plan` で今の状態を確かめる。`rulesets.<名前>` の行が出なければ、その Ruleset はもうない |
| `unexpected response (HTTP 400)`（`update oidc subject` のエラー） | GitHub が `include_claim_keys` の key を受け付けなかった可能性が高い。reco は key の形式（英数字と `_`）だけを確かめ、GitHub が受け付ける key は確かめない。大文字を含む key（`Repo` など）や、定義にない key がないかを確かめ、直してから `apply` し直す。GitHub 上の値は変わっていない |

## reco の不具合で止まった

エラーの行の `error` が `internal error:` で始まるか、`apply` の結果に `Internal error:` の行があるときは、reco の不具合です。エラーの行の全体（不具合の場所を示すスタックを含む）を添えて不具合を報告します。

`show`、`plan`、承認する前の `apply` では、GitHub の設定を変えていません。`apply` で承認したあと（`--auto-approve` を含む）に出たときは、変更を始めていることがあるため、`plan` でどこまで反映されたかを確かめます。

## References

- [CLI 仕様](../spec/cli.md)：トークンの選び方と `gh` からの取得の失敗の分類（3章）、適用できない変更があるときに `apply` が止まること（4章）、エラーの形式（5章）、診断ログに出す情報と出さない情報（5.2節）
- [表示仕様](../spec/output.md)：適用できない変更の表示（3.4節）、変更結果の表示と各行（4.2節、4.3節）
- [要求定義](../spec/requirements.md)：適用できない変更をまとめて報告すること（FR-008）、変更結果の報告（FR-013）、異常のあとに更新を続けないこと（INV-005）
- [GitHub REST API 共通仕様](../research/rest-api.md)：`404` だけでは不存在を断定できないこと
- [GitHub Actions OIDC API 仕様](../research/actions-oidc.md)：immutable subject の強制と、`false` への更新が反映されなかった確認（2章、4章）、受け付けない key の `400`（4章）
- [GitHub Actions 変数 API 仕様](../research/actions-variables.md)：変数の値の大きさと件数の上限、変数の作成、更新、削除の応答
- [GitHub Rules API 仕様](../research/rules.md)：同じ名前（大文字と小文字だけが違う名前を含む）の Ruleset の作成の拒否、Bypass の主体など書いた値の作成と内容の置き換えの拒否、消された Ruleset の内容の置き換えと削除の `404`
- [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md)：担当者にできない ID を送ったときの `422` と、黙って除かれる場合、権限を持たない利用者だけのときに残る担当者のいない承認の設定、非公開リポジトリで担当者と待機時間を設定できる料金プランと、設定できないときの `422`、担当者のいない Environment で「Prevent self-review」を変えたときの `422`、消された Environment の削除の `404`（5.1）
- [GitHub Code scanning API 仕様](../research/code-scanning.md)：Actions が無効のリポジトリへの構成の `422`（1.1）、定義にない言語とリポジトリにない言語の `422`、構成の検証の実行中の Default setup の更新の `409`（4章）
