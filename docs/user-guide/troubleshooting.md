# Troubleshooting

## エラーの見方

reco のエラーは、標準エラー出力に JSON の1行で出ます。`error` の値が、多くの場合、reco が何をしようとして、どのリポジトリで、なぜ止まったかを示します。

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"fetch repository example/project-a: authentication failed (HTTP 401)"}
```

この例では、`example/project-a` の設定を読み取ろうとして、認証に失敗しています。エラーで止まったときは、`apply` が更新を始めたあとでなければ、GitHub の設定は何も変わっていません。

エラーだけでは原因が分からないときは、`--log-level debug` を付けて実行し直します。標準エラー出力に、使ったトークンの取得元と、GitHub への要求ごとの記録が、エラーと同じ JSON の1行ずつで出ます。`apply` では、更新の前後に値を読み直して確かめた記録も出ます（[`apply` が途中で止まった](#apply-が途中で止まった)）。

```bash
reco --log-level debug plan 2> reco-debug.log
```

```text
{"time":"...","level":"DEBUG","msg":"github request","method":"GET","url":"https://api.github.com/repos/example/project-a","status":401,"duration_ms":152,"response_headers":{"x-github-request-id":"...","x-ratelimit-remaining":"59","x-ratelimit-reset":"1767225600"}}
```

要求の記録には、HTTP メソッド、URL、応答のステータス、かかった時間と、応答ヘッダーのうち要求の識別子（`x-github-request-id`）とレート制限の残り、リセットの時刻、待つ秒数（`retry-after`）が出ます。通信に失敗した要求は、`failure` に、中断（`interrupted`）、時間切れ（`timeout`）、接続の失敗（`connection_failure`）のどれかが出ます。`status` がなければ応答を受け取れず、`status` もあれば本文を受け取る途中で失敗しています。トークン、要求と応答の本文（Variable の値など）、ほかの応答ヘッダーは出ません。取得元の行の読み方は [Authentication](authentication.md) の「使われた取得元を確かめる」にあります。

## 設定ファイルが見つからない

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"load configuration ./reco.yaml: open reco.yaml: no such file or directory"}
```

設定ファイルのあるディレクトリで実行するか、`--config` で設定ファイルのパスを指定します。コンテナイメージで動かしているなら、`-v` と `-w` を付けているかを確かめます。

## 設定ファイルの書き方の誤り

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"load configuration ./reco.yaml: repositories[0].general.allow_auto_merge (line 4, column 25): must be true or false; got the quoted string \"true\"; write true without quotes"}
```

エラーが示す行と列を直します。この例は、真偽値を引用符で囲んだ誤りです。`--repo` で誤りのないリポジトリに絞っていても、設定ファイルのどこかに誤りがあれば止まります。

## `--repo` のリポジトリが設定ファイルにない

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"repository example/other is not declared"}
```

`plan` と `apply` の `--repo` には、設定ファイルに書いたリポジトリだけを指定できます。名前の綴りを設定ファイルの `name` と揃えます。設定ファイルに書いていないリポジトリの設定を見るだけなら、`show` を使います。

## トークンがない、認証に失敗する

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"no token: set GH_TOKEN or GITHUB_TOKEN, or log in to github.com with gh: gh not found in PATH"}
```

`no token` で始まるエラーは、`GH_TOKEN` と `GITHUB_TOKEN` が空で、`gh` からもトークンを得られなかったときに出ます。`gh auth login` で github.com にログインするか、`GH_TOKEN` にトークンを渡します。コンテナイメージには `gh` がないため、`GH_TOKEN` を渡して `-e GH_TOKEN` も付けます。

`no token:` のあとの理由ごとに、次のことを確かめます。`gh` が書いたエラーは、トークンを含み得るため表示しません。

| 理由 | 確かめること |
|---|---|
| `gh not found in PATH` | `gh` をインストールし、PATH の通ったディレクトリに置く |
| `gh found relative to the current directory was not run` | PATH の `.` や相対パスで、カレントディレクトリの `gh` が先に見つかっている。PATH から相対パスを外す |
| `gh auth token failed` | `gh auth status --hostname github.com` で、github.com にログインしているかを確かめる |
| `gh did not respond in time (10s)` | `gh auth token` を自分で実行し、止まらずに終わるかを確かめる。キーチェーンの許可を求める画面が出ていないかも確かめる |
| `gh output is not a token` | `gh` のかわりに別のコマンドが `gh` の名前で PATH にないかを確かめる |

`authentication failed (HTTP 401)` が出るときは、使ったトークンが無効です。`gh` のトークンなら `gh auth login` でログインし直し、環境変数で渡したトークンなら取り直します。

## 権限が足りない

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"fetch repository example/project-a: not found or not accessible (HTTP 404)"}
```

`HTTP 404`、`HTTP 403`、`missing fields` のどれかを含むエラーは、トークンの持ち主（`gh` にログインしたアカウント）がそのリポジトリで十分なロールを持っていないときや、トークンの権限が足りないときに出ます。そのリポジトリで Admin ロールを持つアカウントのトークンを使います。`gh` のトークンを使っているなら、`gh auth status` で、github.com のアクティブなアカウントを確かめます。`HTTP 404` は、リポジトリの名前の綴りを誤ったときにも出ます。`delete repository variable`、`delete environment variable`、`delete environment`、`update ruleset`、`delete ruleset` のエラーの `HTTP 404` は、[そのほかのエラーと行](#そのほかのエラーと行) を見ます。

## アーカイブ済みのリポジトリ

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"repository example/project-a: archived repositories are not supported; unarchive it on GitHub to manage it with reco"}
```

reco はアーカイブ済みのリポジトリを扱いません。`show`・`plan`・`apply` は、そのリポジトリのほかの設定を読まずに止まります。`plan` と `apply` では、設定ファイルでそのリポジトリより後ろのリポジトリを読まず、変更計画も表示しません。

使い終えたリポジトリなら、設定ファイルからそのリポジトリを消します。ほかのリポジトリだけを対象にするなら、`--repo` で選んで実行することもできます。reco で管理を続けるなら、GitHub の設定画面か `gh repo unarchive` でアーカイブを解除してから実行し直します。

`apply` の承認のあと、更新を始める前にアーカイブされたときも、同じエラーで止まります。その変更の結果は `not attempted` で、`Precondition: not confirmed (the repository is archived)` の行が出ます。reco はその変更と、そのあとの変更の更新を送っていません。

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

`apply` では、続けて次のエラーが出ます。

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"plan cannot be applied: example/project-a: actions.permissions.sha_pinning_required is not applicable; no changes made"}
```

理由は、変更計画の `Applicability:` の行の括弧の中にあります。セミコロンの前が成り立っていないこと、後ろが設定ファイルの直し方です。理由ごとの直し方は次のとおりです。

| 括弧の中の理由 | 直し方 |
|---|---|
| `GitHub Actions is disabled` | 同じリポジトリに `enabled: true` か `allowed_actions` を書き足す |
| `Dependabot alerts is disabled` | 同じリポジトリに `dependabot_alerts: true` を書き足す。Dependabot security updates を無効にしようとしていたときは、代わりに `dependabot_security_updates` を消してもよい |
| `Secret scanning is disabled` | 同じリポジトリに `secret_scanning: true` を書き足す |
| `the repository is private` | そのリポジトリから、セミコロンの後ろに示されたキー（`secret_scanning` や `fork_pr_contributor_approval` など）を消す |
| `the repository is public` | セミコロンの後ろに示されたキー（`access` か `fork_pr_workflows_private_repos`）を消す |
| `an environment on GitHub has a name reco cannot compare` | 設定ファイルから、`Applicability:` の行のすぐ上の変更に出た Environment の宣言を消す |
| `no merge method would remain enabled` | セミコロンの後ろに示されたキー（`allow_rebase_merge` など）のどれかを `true` と書き足す |
| `exceeds the maximum` | `days` を、セミコロンの後ろに示された上限の日数以下に直す |
| `the environment would have no required reviewers` | その Environment の `reviewers` に担当者を1人以上書き足すか、`prevent_self_review` を消す。GitHub が、担当者のいない Environment の「Prevent self-review」の変更を受け付けないためである |
| `a ruleset on GitHub has a name reco cannot compare`、`the ruleset on GitHub contains parts that reco does not interpret` | 設定ファイルから、`Applicability:` の行の上の `rulesets.<名前>` に出た Ruleset の宣言を消す。後者では、`Applicability:` の行の下に、reco の解釈しない部分（`rule type: "merge_queue"` など）が1行に一つずつ出る。GitHub が Ruleset の項目を返さなかったときは、`field not returned: "bypass_actors.bypass_mode"` のように、その項目の場所が出る |
| `the environment on GitHub has protection rules that reco does not interpret`、`the environment on GitHub has a value that reco does not know` | 設定ファイルから、`Applicability:` の行の上の `environments.<名前>` に出た Environment の `state: absent` の要素を消す。その Environment が、GitHub App による保護ルールなど reco の解釈しない保護ルールか、reco のまだ知らない値を持つため、消える内容の全体を示せず、reco は消さない。前者では、`Applicability:` の行の下に、解釈しない保護ルールの種類が `protection rule type: "<種類>"` の形で1行に一つずつ出る。その Environment を消すなら、GitHub の「Environments」ページで消す |
| `GitHub does not accept changes to squash_merge_commit while it is disabled` | `allow_squash_merge: true` を書き足すか `squash_merge_commit` を消す（`merge_commit` なら `allow_merge_commit`） |
| `GitHub returned a value that reco does not know` | セミコロンの後ろに示されたキー（`merge_commit`、`allowed_actions` など）を消す。今の値は GitHub の設定画面で確かめられる |
| `GitHub returned a value of secret_scanning that reco does not know`、`GitHub did not return the value of secret_scanning` | `secret_scanning_push_protection` を消す。Secret scanning が有効かを reco が確かめられないためである。今の値は GitHub の設定画面で確かめられる |
| `GitHub did not return a value of the environment` | 設定ファイルから、`Applicability:` の行の上の `environments.<名前>` に出た Environment の `state: absent` の要素を消す。GitHub がその Environment の中の設定の値を返さなかったため、消える内容の全体を示せず、reco は消さない。その Environment を消すなら、GitHub の「Environments」ページで消す |
| `GitHub returned enabled: false with paused: true for dependabot_security_updates` | GitHub の設定画面で Dependabot security updates の状態を確かめて直すか、設定ファイルから `dependabot_security_updates` を消す。GitHub が無効で一時停止中という組を返し、reco はその意味を知らないため、`true` と `false` のどちらを書いても適用しない |
| `the default setup is not configured` | 同じ `code_scanning_default_setup` に `state: configured` を書き足すか、セミコロンの後ろに示されたキー（`languages`、`query_suite`、`threat_model`）を消す |
| `enabling GitHub Actions may resume the default setup` | この実行では `code_scanning_default_setup` を消して Actions を有効にし、そのあと `state: not-configured` を書き戻してもう一度実行する |
| `required_deployment_environments has environments that would not exist on GitHub at the update` | コロンの後ろに示された名前の Environment を、同じリポジトリの `environments` に書き足すか、`required_deployment_environments` から外す。その名前を `environments` に `state: absent` で書いていれば、`apply` が先に消すためここに出るので、消すのをやめるか、`required_deployment_environments` から外す。GitHub はこのルールの名前を大文字と小文字まで比べるため、GitHub 上の Environment と綴りが違う名前もここに出る |
| `the branch "<名前>" does not exist on GitHub` | そのブランチを作って push してから実行し直すか、`default_branch` を存在するブランチの名前に直す。名前は大文字と小文字まで比べるため、綴りの違う名前もここに出る |
| `GitHub did not return the value` | 設定ファイルから、セミコロンの後ろに示されたキー（`web_commit_signoff_required`、`topics`、`is_template`、`has_pull_requests`、`pull_request_creation_policy`、`allowed_actions`、`selected_actions`、`sha_pinning_required`、`oidc_subject`、`secret_scanning`、`secret_scanning_push_protection`、`code_scanning_default_setup`、`languages`、`query_suite`、`threat_model`、Environment の `deployment_branch_policy`、`reviewers`、`prevent_self_review`、`wait_timer`）を消す |

設定ファイルを直したら、`plan` で `Plan cannot be applied.` が消えたことを確かめ、`apply` を実行し直します。

## 承認できない

承認を求められずに `approval not available` で終わるときは、標準入力が端末になっていません。端末から直接 `apply` を実行します。コンテナイメージでは `-it` を付けます。CI のように端末のない環境で変更計画を承認してよいときは、`--auto-approve` を付けます（[Safety](safety.md#承認した内容だけを変える)）。

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"apply cancelled: approval not available: standard input is not a terminal; no changes made"}
```

入力したのに `approval declined` で終わるときは、受け付けない入力をしています。もう一度 `apply` を実行し、小文字の `y` か `yes` を入力します。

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

変更が2件以上あるリポジトリで完了しなかった変更があると、リポジトリの行の下に変更ごとの結果が出ます。マージ方式のように reco がまとめて1回で更新する設定は、`general.allow_squash_merge + general.allow_merge_commit: failed` のように ` + ` でつないだ1行になります。

末尾の `Note:` の行は、GitHub が受け付けたか、受け付けたか分からない更新があったときに出ます。GitHub が拒否した更新（`Update request: rejected`）しかなければ出ません。

`failed` の下の行は、次のことを示します。

| 行 | 意味 |
|---|---|
| `Update request: succeeded` | GitHub は更新を受け付けた |
| `Update request: rejected` | GitHub は更新を拒否した |
| `Update request: unknown` | GitHub が更新を受け付けたか分からない |
| `Desired state: matches` | 読み直した値は設定ファイルのとおりだった |
| `Desired state: matches (update outcome still unknown)` | 読み直した値は設定ファイルのとおりだったが、更新の成否が分からないため完了としなかった |
| `Desired state: does not match` | 読み直した値が設定ファイルのとおりでなかった |
| `Desired state: does not match (<設定>, ...)` | 複数の設定をまとめた変更（マージ方式など）で、括弧の中の設定の値が設定ファイルのとおりでなかった。ほかの設定が設定ファイルのとおりでも、変更全体は `failed` になる |
| `Desired state: not confirmed (read failed)` | 更新のあとで値を読み直せず、設定ファイルのとおりになったか確かめられなかった。読み直せなかった原因は、結果のあとに出るエラーの行に出る |
| `Desired state: not confirmed (interrupted)` | 更新のあとで値を読み直し終える前に、Ctrl+C などで `apply` を止めた。設定ファイルのとおりになったかは、`plan` で確かめる |
| `Desired state: not confirmed (the repository is archived)` | 更新のあとで値を読み直そうとしたとき、リポジトリがアーカイブされていた。[アーカイブ済みのリポジトリ](#アーカイブ済みのリポジトリ) を見る |
| `Desired state: not confirmed (environment existence unknown)` | 宣言した名前と同じかどうかを判定できない名前の Environment が現れ、宣言した Environment があるか、削除した Environment がないかを確かめられなかった |
| `Desired state: not confirmed (ruleset existence unknown)` | 宣言した名前と同じかどうかを判定できない名前の Ruleset が現れ、作成したか内容を置き換えた Ruleset があるか、削除した Ruleset がないかを確かめられなかった |
| `Desired state: not confirmed (the ruleset contains parts that reco does not interpret)` | 作成したか内容を置き換えた Ruleset が、reco の解釈しない部分を含んでいたため、設定ファイルのとおりか確かめられなかった。`plan` が、解釈しなかったものを示す |
| `Desired state: not confirmed (GitHub returned a value that reco does not know)` | 設定を変えたあと、GitHub がその設定に reco のまだ知らない値を返したため、設定ファイルのとおりか確かめられなかった。値は GitHub の設定画面で確かめる |
| `Desired state: not confirmed (GitHub did not return the value)` | 設定を変えたあと、GitHub がその値を返さなかったため、設定ファイルのとおりか確かめられなかった。値は GitHub の設定画面で確かめる |
| `Desired state: not confirmed (repository ID changed)` | 読み直したリポジトリが、承認したときとは別のリポジトリだった。同じ名前のリポジトリが、削除して作り直すなどして入れ替わった可能性がある |
| `Desired state: not in effect (<理由>)` | 書いた設定が GitHub で効いていなかった。括弧の中は効いていない理由（`GitHub Actions is disabled` など） |
| `Desired state: not in effect (the ruleset contains parts that reco does not interpret)` | Ruleset を削除したあと、消したはずの名前の Ruleset が、reco の解釈しない部分を含んで存在していた。削除は効いていない。削除の前後に、ほかの誰かが同じ名前の Ruleset を変えたか作った可能性がある。`plan` が、解釈しなかったものを示す |
| `Desired state: not checked` | GitHub が最初の更新を拒否したため、値を読み直さなかった |

次の順に進めます。

1. 結果のあとに出るエラーの行と、`failed` の下の行から、止まった原因を確かめる。エラーの行の内容に応じて、このページの該当するセクションで原因を取り除く
2. `plan` を実行し、残っている変更を確かめる。完了した変更は、変更計画に出ない
3. `apply` を実行し直して、残りの変更を適用する

`apply` に `--log-level debug` を付けると、[エラーの見方](#エラーの見方) の記録に加えて、更新の前後に値を読み直して確かめるたびの記録と、更新ごとの結果が、標準エラー出力に出ます。結果の行は最後に確かめた内容だけを示すため、何回読み直したか、なぜ読み直しをやめたかは、この記録で確かめます。

```text
{"time":"...","level":"DEBUG","msg":"desired state confirmation","repository":"example/project-a","settings":["security.code_scanning_default_setup.query_suite"],"attempt":1,"outcome":"mismatched","mismatched_settings":["security.code_scanning_default_setup.query_suite"],"reobservation":"reobserve"}
{"time":"...","level":"DEBUG","msg":"desired state confirmation","repository":"example/project-a","settings":["security.code_scanning_default_setup.query_suite"],"attempt":8,"outcome":"matched","reobservation":"confirmed"}
```

`attempt` は何回目に読んだか、`outcome` はそのときに確かめた結果、`reobservation` は読み直しを続けたか（`reobserve`）、やめた理由です。やめた理由は、確かめられた（`confirmed`。更新の前なら更新を始めてよい状態、更新のあとなら設定ファイルのとおり）、待っても変わらない結果だった（`not_explained_by_delay`）、更新が成功しなかったため一度だけ読んで読み直さない場面だった（`single_observation`）、読み直しの上限に達した（`limit_reached`）、読めなかった（`not_observed`）のどれかです。`limit_reached` で止まったなら、GitHub の反映が上限より遅かった可能性があります。時間をおいて `plan` で確かめます。設定の値は、この記録には出ません。

### 一つの変更の途中で止まった

一つの変更が複数の更新に分かれるときは、`Update request (...)` の行が更新の順に並びます。`allowed_actions` を `selected` に変えて `selected_actions` も変える変更と、`mode: selected` の Environment でパターンを取り除くか加える変更が当たります。Environment の作成や、`mode` を `selected` に変える更新は、その変更の最初の更新として並びます。

```text
Applying changes...
  example/project-a: failed
    Update request (environments.production.deployment_branch_policy): succeeded
    Update request (patterns to add [branch "main"]): succeeded
    Update request (patterns to add [branch "release/*"]): rejected
    Update request (patterns to add [tag "v*"]): not started
    Desired state: does not match
```

| 行 | 意味 |
|---|---|
| `Update request (<設定>): ...` | その設定を変える更新の結果 |
| `Update request (patterns to remove [...]): ...`、`Update request (patterns to add [...]): ...` | 括弧の中のパターンを取り除く更新と、加える更新の結果。取り除く更新どうし、または加える更新どうしで、同じ結果の更新が続くと、1行にまとめて並べる |
| `not started` | その更新を始めなかった。前の更新が完了しなかったか、すぐ下の `Precondition:` の行の理由で始められなかった |

この例では、`mode` を `selected` に変えて `main` のパターンまで加え、`release/*` を加える更新が拒否されて止まっています。`v*` はまだ加えていません。

### 自動マージの設定が反映されない

```text
Applying changes...
  example/project-a: failed
    Update request: succeeded
    Desired state: does not match
    Possible cause: auto-merge is not available for private repositories on GitHub Free, where GitHub may accept the update without applying it
```

GitHub Free のアカウントが所有する非公開リポジトリでは、自動マージを使えません。GitHub は更新を受け付けても、値を変えないことがあります。そのようなリポジトリには、`allow_auto_merge: true` を書かないようにします。

### Wiki の設定が反映されない

```text
Applying changes...
  example/project-a: failed
    Update request: succeeded
    Desired state: does not match
    Possible cause: wikis are not available for private repositories on GitHub Free, where GitHub may accept the update without applying it
```

GitHub Free のアカウントが所有する非公開リポジトリでは、Wiki を使えません。GitHub は更新を受け付けても、値を変えないことがあります。そのようなリポジトリには、`has_wiki: true` を書かないようにします。

### CodeQL の Default setup の言語や Query suite が反映されない

```text
Applying changes...
  example/project-a: failed
    Update request: succeeded
    Desired state: does not match
    Possible cause: GitHub may not have finished the code scanning default setup run, after which it applies the change
```

`code_scanning_default_setup` の `languages`、`query_suite`、`threat_model` を変えた `apply` が、約4分かかってからこの結果になったときです。GitHub は、構成の検証（Actions の `CodeQL Setup` の実行）を終えるまで、これらの値を変えません。大きなリポジトリや、ビルドを伴う言語では、検証が4分より長くかかることがあります。GitHub は変更を受け付けているため、検証が終わると反映されることがあります。Actions の `CodeQL Setup` の実行が終わるのを待ってから `plan` で確かめ、差分が残っていれば、実行が失敗していないかを確かめてから `apply` し直します。

### OIDC トークンの subject の `use_immutable_subject` が `false` にならない

```text
Applying changes...
  example/project-a: failed
    Update request: succeeded
    Desired state: does not match
```

`actions.oidc_subject` に `use_immutable_subject: false` を書いた `apply` が、数十秒かかってからこの結果になったときです。GitHub は、2026年7月15日より後に作られたリポジトリと、その日より後に名前を変えたか移転したリポジトリに、`use_immutable_subject: true` の形を強制します。そのようなリポジトリでは、`false` への更新を受け付けても値を `true` のまま保つことがあります。`plan` で今の値が `true` のままかを確かめ、変わっていなければ、設定ファイルの `use_immutable_subject` を `true` に直すか、行を消して reco がこの値を変えないようにします。

### Environment の担当者が設定ファイルのとおりにならない

```text
Applying changes...
  example/project-a: failed
    Update request: succeeded
    Desired state: does not match
```

`reviewers` を変えた `apply` がこの結果になったときです。GitHub は、担当者にできない ID（存在しない利用者の ID など）を、担当者にできる利用者と一緒に受け取ると、更新を受け付けたうえで、担当者にできない ID を黙って除きます。リポジトリへの権限を持たない利用者だけを書いたときは、担当者が1人もいない承認の設定が残ります（`plan` には `[] (protection rule without reviewers)` と出ます）。`plan` で今の担当者を見て除かれた利用者を特定し、その ID が正しいか、その利用者がリポジトリへの権限を持つかを確かめます。ID を直すか権限を与えてから、`apply` し直します。

### Environment の削除が完了しなかった

```text
Applying changes...
  example/project-a: not attempted
    Precondition: environments.legacy changed since approval
```

`state: absent` を書いた Environment の削除を承認したあとで、その Environment か、承認の前に示した消えるものが変わったため、reco が削除を始めずに止まったときです。Environment がなくなったか作り直された、保護設定が変わった、変数か Secret が足されたか消された、変数の値が変わった、Secret が登録し直された、のどれでもこの行になります。reco は Environment を消していません。`plan` で、消える保護設定、変数、Secret を示し直させ、消してよいかを確かめてから `apply` し直します。`plan` に `environments.legacy` の行が出なければ、その Environment はもうありません。

```text
Applying changes...
  example/project-a: failed
    Update request: succeeded
    Desired state: does not match
    Possible cause: a workflow that references the environment may have run after the deletion, where GitHub creates an environment of the same name
```

GitHub は削除を受け付けたが、そのあとの確認で、同じ名前の Environment が GitHub 上にあったときです。その Environment を参照するワークフローが削除のあとに動き、GitHub が保護ルールも Secret もない Environment を同じ名前で作った可能性があります。消す前の保護設定、変数、Secret は戻っていません。参照しているワークフローを直してから、`plan` で確かめて `apply` し直し、もう一度消します。

## `apply` の結果が標準出力に出なかった

`apply --format json` の標準出力が空か、JSON として読めないときは、標準エラー出力のエラーの行を見ます。

- オプションの誤り（`--format JSON` のような書き間違いなど）では、何も始めずに終わっている
- エラーの行に `write the result` を含むときは、結果を標準出力に書けなかった。完了しなかった変更があったときは、その変更のエラーのあとに続く。`no update was started` が続けば、設定は変わっていない。`updates were started` が続き、`some changes may already have been applied` を含めば、GitHub の設定が変わっている可能性がある。`GitHub rejected all of them` を含めば、GitHub は更新をすべて拒否しており、設定は変わっていない。どの場合も、`plan` で残っている変更を確かめる

`--format json` を付けない `apply` でも、変更結果を標準出力に書けなかったとき（`reco apply --auto-approve | head` で、`head` が先に終わったときなど）は、同じ `write the result` の行が出ます。読み方は同じです。

JSON の `status` が `errored` で `error.code` が `presentation_failed` のときは、変更計画か承認の行を標準エラー出力に書けなかったため、設定を変えずに終わっています。標準エラー出力の書き込み先（閉じたパイプ、容量の尽きたファイルなど）を直してから実行し直します。

## そのほかのエラーと行

| 見えたもの | 次にすること |
|---|---|
| `request not processable (HTTP 422)`（`set required reviewers of environment` のエラー） | GitHub が担当者の変更を受け付けなかった。担当者は変わっていない。書いた ID がどれも存在しない利用者の ID だったか、非公開リポジトリで担当者を設定できない料金プラン（公式資料は GitHub Free、Pro、Team を挙げる）だった可能性がある。そのような非公開リポジトリでは、担当者を外す変更（`reviewers: []`）も `422` になることがある。ID を直すか、その Environment の `reviewers` を設定ファイルから外してから `apply` し直す |
| `request not processable (HTTP 422)`（`set wait_timer of environment` のエラー） | GitHub が待機時間の変更を受け付けなかった。待機時間は変わっていない。非公開リポジトリで待機時間を設定できない料金プラン（公式資料は GitHub Free、Pro、Team を挙げる）だった可能性がある。GitHub Free の非公開リポジトリでは、`0` にする変更も `422` になる。その Environment の `wait_timer` を設定ファイルから外してから `apply` し直す |
| `request not processable (HTTP 422)`（`set prevent_self_review of environment` のエラー） | GitHub が「Prevent self-review」の変更を受け付けなかった。承認のあとに担当者が外されたか Environment が削除されたため、更新の時点で担当者がいなかった可能性がある。`plan` で担当者と `prevent_self_review` を確かめてから `apply` し直す |
| `request not processable (HTTP 422)`（`set can_admins_bypass of environment` のエラー） | GitHub が管理者による迂回の変更を受け付けなかった。reco が確かめた範囲では、GitHub は公開と非公開のどちらのリポジトリでもこの変更を受け付けた。`can_admins_bypass` は GitHub の公式の REST API のドキュメントに記載のない項目のため、GitHub が扱いを変えた可能性がある。`plan` で今の値を確かめ、その Environment の `can_admins_bypass` を設定ファイルから外して、GitHub の画面の「Allow administrators to bypass configured protection rules」で設定する |
| `rate limit exceeded` | GitHub の API の利用回数の上限を超えた。少なくとも1分待ってから実行し直す（上限の種類によっては、GitHub が上限をリセットする時刻まで解除されない）。同じエラーが続くなら、さらに間隔を空ける |
| `communication failed`、`unexpected response (HTTP 5xx)` | 通信の失敗か、GitHub 側の障害。時間をおいて実行し直す |
| `unsupported value` | GitHub の応答に、reco の受け付けない値（`null` など）があった。権限の不足では起きにくく、トークンを替えても変わらない。時間をおいて実行し直し、続くならエラーの行を添えて不具合を報告する。同じエラーの行に `missing fields` もあれば、先に [権限が足りない](#権限が足りない) を見る |
| `redirect not followed`（下の `HTTP 303` の行を除く） | リポジトリの名前が変わったか、移転した可能性がある。設定ファイルの `name` と `--repo` に、今の名前を書く |
| `redirect not followed (HTTP 303): GitHub returns this when the pattern already exists` | Environment に加えようとしたパターンが、GitHub 上にすでにあった可能性が高い。`plan` で今のパターンを確かめてから、`apply` し直す |
| `Precondition: ... changed since approval` | 承認したあとに、その設定の値、Environment そのもの、変数、Ruleset そのもの、Ruleset の内容のどれかが変わった。reco が値を確かめられるかどうかが変わった場合（リポジトリが公開になり `access_level` を読めなくなった、GitHub が reco の知らない値を返すようになったなど）も、変化として示す。Environment そのものの変化は、作成する予定の名前の Environment が作られた、変える予定の Environment がなくなった、作り直されたなどの場合に当たる。`actions.variables.<名前>` では、作る予定の名前の変数が作られた、値を変えるか削除する予定の変数の値が変わった、その変数がなくなった場合に当たる。`environments.<Environment の名前>.variables.<名前>` も同じである。`rulesets.<名前>` では、作る予定の名前（大文字と小文字だけが違う名前を含む）の Ruleset が作られた場合と、内容を置き換える予定の Ruleset の内容が変わった（変える予定のない部分だけが変わった場合や、ルールや迂回できる主体が足されただけの場合を含む）、なくなった、別の名前に変えられた、作り直された場合に当たる。削除する予定の Ruleset も同じで、内容が変わった、なくなった、別の名前に変えられた、作り直された場合に当たる。`security.code_scanning_default_setup.state` では、承認したあとに CodeQL の Default setup が構成されたか未構成にされた場合に当たる。`languages`、`query_suite`、`threat_model` を変える変更では、承認したあとにその値が変わった場合と、Default setup が未構成にされた（Actions が無効にされた場合を含む）場合に当たる。未構成にする変更では、`plan` が `Side effect:` に示した解析する言語、Query suite、Threat model が変わった場合も、その設定の名前で示す。構成の検証が進んでいる最中にとった `plan` は言語を `[]` と示すため、検証が終わると言語が変わってこの行が出る。削除する予定の Environment は `environments.<名前>` と示し、[Environment の削除が完了しなかった](#environment-の削除が完了しなかった) に当たる場合がある。`plan` で今の値を確かめてから、`apply` し直す |
| `Precondition: branch "<名前>" does not exist on GitHub` | `default_branch` に書いたブランチが、承認したあと、更新を始める前に GitHub からなくなった。reco はデフォルトブランチを変えていない。ブランチを作り直してから `apply` し直すか、`default_branch` を存在するブランチの名前に直す |
| `Precondition: not confirmed (read failed)` | 更新を始める前に今の値を読めず、承認したときから変わっていないかを確かめられなかった。reco はその更新を送っていない。読めなかった原因は、結果のあとに出るエラーの行に出る。原因を取り除き、`plan` で確かめてから `apply` し直す |
| `Precondition: not confirmed (interrupted)` | 更新を始める前に、Ctrl+C などで `apply` を止めた。reco はその更新と、そのあとの更新を送っていない。`plan` で残っている変更を確かめてから、`apply` し直す |
| `Precondition: not confirmed (the repository is archived)` | 承認したあと、更新を始める前に、リポジトリがアーカイブされた。[アーカイブ済みのリポジトリ](#アーカイブ済みのリポジトリ) を見る |
| `Precondition: environments.<名前> is not the environment expected after the preceding update` | 同じ `apply` で作った Environment が、その中の設定か変数を変える前に、なくなったか作り直された。reco は作り直された Environment を変えていない。`plan` で Environment を確かめてから `apply` し直す |
| そのほかの `Precondition:` | 一つ前の更新のあとの値が予定した値と違ったときなど、更新を始める前の確認で止まった。エラーの行があれば原因を取り除き、`plan` で確かめてから `apply` し直す |
| `request conflicts with the current state (HTTP 409)`（`create repository variable` か `create environment variable` のエラー） | 作ろうとした名前（大文字と小文字だけが違う名前を含む）の変数が、GitHub 上にすでにある。更新の直前の確認のあとに作られた可能性がある。`plan` で今の値を確かめてから、`apply` し直す |
| `request not processable (HTTP 422)`（`update code scanning default setup` のエラー） | GitHub が CodeQL の Default setup の更新を受け付けなかった。拒否された更新は Default setup も Actions も変えない。原因は次のどれかの可能性がある。`languages` に、GitHub の綴りでない言語の名前か、リポジトリにない言語を書いた。GitHub Actions が無効のリポジトリで構成しようとした（同じ `apply` で `enabled: false` を先に適用した場合も含む）。更新の直前の確認のあとに、Default setup が未構成にされた。`languages` の綴りとリポジトリの言語、GitHub の設定画面で Actions が有効かを確かめ、直してから、`plan` で確かめて `apply` し直す |
| `request conflicts with the current state (HTTP 409)`（`update code scanning default setup` のエラー） | CodeQL の Default setup で、別の構成の検証が進んでいる可能性がある。誰かが設定画面で構成を変えた直後か、少し前の `apply` の検証が終わっていない場合に起きる。GitHub の設定画面か Actions の `CodeQL Setup` の実行で終わったことを確かめ、`plan` で今の状態を確かめてから、`apply` し直す |
| `not found or not accessible (HTTP 404)`（`delete repository variable` か `delete environment variable` のエラー） | 消そうとした変数が、GitHub 上になかった可能性がある。更新の直前の確認のあとに消されたときに出る。`plan` で今の状態を確かめる。変数がなければ、その変数の行は変更計画に出ない |
| `request not processable (HTTP 422)`（`create repository variable`、`update repository variable`、`create environment variable`、`update environment variable` のエラー） | GitHub が変数の作成か値の変更を受け付けなかった。値が上限（48,000 バイト）を超えたか、作成では変数の数が上限（リポジトリに500件、一つの Environment に100件）に達していた可能性がある。値が長すぎれば短くし、変数が多すぎれば GitHub 上の不要な変数を減らしてから `apply` し直す |
| `request not processable (HTTP 422)`（`create ruleset` のエラー） | GitHub が Ruleset の作成を受け付けなかった。`plan` で今の状態を確かめる。その Ruleset の行が作成（`absent -> present`）でなくなっていれば、作ろうとした名前（大文字と小文字だけが違う名前を含む）の Ruleset が、更新の直前の確認のあとに作られた可能性がある。まだ作成として出れば、書いた値（`Integration` の `actor_id` や、リポジトリにインストールされていない App の `integration_id` など）を GitHub が受け付けなかった可能性がある。値を直してから `apply` し直す |
| `request not processable (HTTP 422)`（`update ruleset` のエラー） | GitHub が Ruleset の内容の置き換えを受け付けなかった。書いた値（`Integration` の `actor_id` や、リポジトリにインストールされていない App の `integration_id` など）を GitHub が受け付けなかった可能性がある。値を直してから `apply` し直す |
| `not found or not accessible (HTTP 404)`（`update ruleset` のエラー） | 内容を置き換える予定の Ruleset が、更新の直前の確認のあとに消された可能性がある。`plan` で今の状態を確かめる。Ruleset がなければ、その Ruleset は作成（`absent -> present`）として出る |
| `not found or not accessible (HTTP 404)`（`delete ruleset` のエラー） | 削除する予定の Ruleset が、更新の直前の確認のあとに消された可能性がある。`plan` で今の状態を確かめる。`rulesets.<名前>` の行が出なければ、その Ruleset はもうない |
| `not found or not accessible (HTTP 404)`（`delete environment` のエラー） | 削除する予定の Environment が、更新の直前の確認のあとに消された可能性がある。`plan` で今の状態を確かめる。`environments.<名前>` の行が出なければ、その Environment はもうない |
| `Update request: unknown`（`rulesets.<名前>` の変更） | GitHub が Ruleset の作成、内容の置き換え、削除を受け付けたか分からない。reco は要求を送り直さない。`plan` を実行し、`Applicability: not applicable` の行が出たら、[`Plan cannot be applied.` と表示された](#plan-cannot-be-applied-と表示された) に従う。出なければ、その Ruleset の行が変更計画にあるかを見る。なければ変更は済んでいる。あれば差分を確かめてから `apply` し直す |
| `unexpected response (HTTP 400)`（`update oidc subject` のエラー） | GitHub が `include_claim_keys` の key を受け付けなかった可能性が高い。reco は key の形式（英数字と `_`）だけを確かめ、GitHub が受け付ける key は確かめない。大文字を含む key（`Repo` など）や、定義にない key がないかを確かめ、直してから `apply` し直す。GitHub 上の値は変わっていない |
| `Other settings: ... (cause not determined)` | 変えようとしていない設定が、更新の前後で変わっていた。誰かが変えたものかを確かめ、`plan` で今の値を確かめる |
| `Internal error: ...` | reco の不具合で、変更を続けられなかったか、結果を表示できなかった。残りの変更は始めていない。結果のあとに出るエラーの行を添えて不具合を報告し、`plan` でどこまで反映されたかを確かめる。`Update request: unknown` の行があれば、その更新は GitHub に届いた可能性がある |
| エラーの行の `error` が `internal error:` で始まる（`Internal error:` の行がない） | reco の不具合で止まった。`show`、`plan`、承認する前の `apply` では、GitHub の設定を変えていない。`apply` で承認したあと（`--auto-approve` を含む）に出たときは、変更を始めていることがあるため、`plan` でどこまで反映されたかを確かめる。`--format json` でも JSON は出ない。エラーの行の全体（不具合の場所を示すスタックを含む）を添えて不具合を報告する |

## References

- [CLI 仕様](../spec/cli.md)：エラーの形式と各エラーの示し方（2章、3章、5章）、JSON が出ない場合（5.1節）、診断ログに出す情報と出さない情報（5.2節）、アーカイブ済みのリポジトリで止まること（2.3節）、適用できない変更があるときに `apply` が止まることと、承認（4章）
- [表示仕様](../spec/output.md)：適用できない変更の表示（3.4節）、変更結果の表示と各行（4.2節、4.3節）
- [要求定義](../spec/requirements.md)：適用できない変更をまとめて報告すること（FR-008）、リダイレクトに従わないこと（FR-004）、変更結果の報告（FR-013）、異常のあとに更新を続けないこと（INV-005）
- [GitHub REST API 共通仕様](../research/rest-api.md)：`404` だけでは不存在を断定できないこと、レート制限と待つべき時間
- [GitHub リポジトリ API 仕様](../research/repositories.md)：名前を変えたリポジトリへのリダイレクト、GitHub Free の非公開リポジトリでの自動マージと Wiki
- [GitHub Actions 変数 API 仕様](../research/actions-variables.md)：変数の値の大きさと件数の上限、変数の作成、更新、削除の応答
- [GitHub Rules API 仕様](../research/rules.md)：同じ名前（大文字と小文字だけが違う名前を含む）の Ruleset の作成の拒否、Bypass の主体など書いた値の作成と内容の置き換えの拒否、消された Ruleset の内容の置き換えと削除の `404`
- [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md)：担当者にできない ID を送ったときの `422` と、黙って除かれる場合、権限を持たない利用者だけのときに残る担当者のいない承認の設定、非公開リポジトリで担当者と待機時間を設定できる料金プランと、設定できないときの `422`、担当者のいない Environment で「Prevent self-review」を変えたときの `422`、存在しない Environment を参照するワークフローを実行すると GitHub が Environment を作ること（1.1）、消された Environment の削除の `404`（5.1）
- [GitHub Code scanning API 仕様](../research/code-scanning.md)：Actions が無効のリポジトリへの構成の `422` と、Actions が無効のあいだ未構成に見えること（1.1）、定義にない言語とリポジトリにない言語の `422`、構成の検証の実行中の Default setup の更新の `409`（4章）、構成の検証の実行中に解析する言語が `[]` になることと、3項目の変更が検証の完了まで反映されないこと（4.1）
- [Environments の設計](../design/settings/environments.md)：Environment の削除が適用できない場合、削除の直前に確かめること、削除のあとの `Possible cause:` の候補
