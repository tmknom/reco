# Troubleshooting

エラーが出たときや、`apply` が途中で止まったときに、どこを見て、何をするかを説明します。

## エラーの見方

reco のエラーは、標準エラー出力に JSON の1行で出ます。`error` の値が、多くの場合、reco が何をしようとして、どのリポジトリで、なぜ止まったかを示し、末尾に次にすることを示します。

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"fetch repository example/project-a: authentication failed (HTTP 401): the token may be invalid or expired; set a new token in GH_TOKEN or GITHUB_TOKEN, or log in again with gh auth login if the token comes from gh"}
```

この例では、`example/project-a` の設定を読み取ろうとして、認証に失敗しています。エラーで止まったときは、`apply` が更新を始めたあとでなければ、GitHub の設定は何も変わっていません。

エラーだけでは原因が分からないときは、`--log-level debug` を付けて実行し直します。標準エラー出力に、使ったトークンの取得元と、GitHub への要求ごとの記録（HTTP メソッド、URL、応答のステータスなど）が、エラーと同じ JSON の1行ずつで出ます。トークンと、要求と応答の本文（Variable の値など）は出ません。

```bash
reco --log-level debug plan 2> reco-debug.log
```

取得元の行の読み方は [Authentication](authentication.md) の「環境変数で渡す」にあります。

## トークンがない、認証に失敗する

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"no token: GH_TOKEN and GITHUB_TOKEN are empty, and gh not found in PATH; install gh and log in with gh auth login, or set GH_TOKEN"}
```

reco がトークンを選ぶ順と `gh` を使う条件は [Authentication](authentication.md) にあります。

## 権限が足りない

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"fetch repository example/project-a: not found or not accessible (HTTP 404): the repository name may be misspelled, or the account that owns the token may not have the Admin role on the repository; check the name, and the active account with gh auth status if the token comes from gh"}
```

`HTTP 404`、`HTTP 403`、`missing fields` のどれかを含むエラーは、多くの場合、トークンの持ち主（`gh` にログインしたアカウント）がそのリポジトリで Admin ロールを持っていないときに出ます。reco が動作を確かめたのは、Admin ロールを持つアカウントのトークンを使う場合です。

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

## `apply` が止まって見える

`apply` は、更新のあとに値を読み直し、設定ファイルのとおりになったかを確かめます。GitHub が更新をすぐに反映しないあいだは、次の行を出してから待ち、読み直します。

```text
example/project-a: security.code_scanning_default_setup.query_suite: desired state not confirmed yet; reading again in 8s (attempt 5 of 9)
```

待つ時間は回を追って長くなり、一つの変更で最長およそ4分かかります。`--no-progress` を付けた `apply` は、この行を出さずに待ちます。

この行が出ているあいだは、中断せずに待ちます。待っているあいだに中断すると、その変更は確かめられないまま `failed` になり、GitHub に反映されたかを `plan` で確かめ直すことになります。

## `apply` が途中で止まった

`apply` の結果に `failed` か `not attempted` があるときです。reco は、どこかの変更が完了しなかったら、残りの変更を始めずに止まります。すでに反映した変更は元に戻りません。

```text
Applying changes...
example/project-a: applying general.delete_branch_on_merge...
example/project-a: general.delete_branch_on_merge: desired state not confirmed yet; reading again in 1s (attempt 2 of 6)
example/project-a: general.delete_branch_on_merge: desired state not confirmed yet; reading again in 2s (attempt 3 of 6)
example/project-a: general.delete_branch_on_merge: desired state not confirmed yet; reading again in 4s (attempt 4 of 6)
example/project-a: general.delete_branch_on_merge: desired state not confirmed yet; reading again in 8s (attempt 5 of 6)
example/project-a: general.delete_branch_on_merge: desired state not confirmed yet; reading again in 16s (attempt 6 of 6)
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

## reco の不具合で止まった

エラーの行の `error` が `internal error:` で始まるか、`apply` の結果に `Internal error:` の行があるときは、reco の不具合です。報告先と報告の仕方は、エラーの行と `Internal error:` の行が示します。

`show`、`plan`、承認する前の `apply` では、GitHub の設定を変えていません。`apply` で承認したあと（`--auto-approve` を含む）に出たときは、変更を始めていることがあるため、`plan` でどこまで反映されたかを確かめます。

## References

- [CLI 仕様](../../spec/cli.md)：トークンの選び方と `gh` からの取得の失敗の分類（3章）、適用できない変更があるときに `apply` が止まること（4章）、エラーの形式（5章）、診断ログに出す情報と出さない情報（5.2節）、待っているあいだに出る進行ログ（5.3節）
- [変更の実行の設計](../../design/execution.md)：更新のあとに読み直す間隔と回数、待っているあいだに中断したときの扱い（2章）
- [表示仕様](../../spec/output.md)：適用できない変更の表示（3.4節）、変更結果の表示と各行（4.2節、4.3節）
- [要求定義](../../spec/requirements.md)：適用できない変更をまとめて報告すること（FR-008）、変更結果の報告（FR-013）、異常のあとに更新を続けないこと（INV-005）
- [GitHub REST API 共通仕様](../../research/rest-api.md)：`404` だけでは不存在を断定できないこと
