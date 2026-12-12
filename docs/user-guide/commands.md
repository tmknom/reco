# Commands

## コマンドの一覧

```bash
reco [--log-level LEVEL] show  --repo OWNER/REPO [--format FORMAT]
reco [--log-level LEVEL] plan  [--config PATH] [--repo OWNER/REPO] [--detailed-exitcode] [--format FORMAT]
reco [--log-level LEVEL] apply [--config PATH] [--repo OWNER/REPO] [--auto-approve] [--format FORMAT]
```

| コマンド | 用途 | GitHub の設定を変えるか |
|---|---|---|
| `show` | 一つのリポジトリの現在の設定を見る | 変えない |
| `plan` | 設定ファイルと現在の設定を比べ、変更計画を見る | 変えない |
| `apply` | 変更計画を見て承認し、設定を変える | 承認したあとに変える |

## オプション

| オプション | 使えるコマンド | 意味 | 省略したとき |
|---|---|---|---|
| `--config PATH` | `plan`、`apply` | 読む設定ファイルのパス | `./reco.yaml` |
| `--repo OWNER/REPO` | すべて | 対象にするリポジトリを一つ指定する。`plan` と `apply` では、設定ファイルに書いたリポジトリだけを指定できる | `plan` と `apply` は設定ファイルに書いた全リポジトリが対象。`show` では省略できない |
| `--log-level LEVEL` | すべて | 診断ログを出すレベル（`debug`、`info`、`warn`、`error` など）。`debug` で、使った認証情報の取得元と、GitHub への要求ごとの記録を出し、`apply` では更新の前後の確認ごとの記録も出す（[Troubleshooting](troubleshooting.md) の「エラーの見方」） | `error`（エラーのほかは出さない） |
| `--auto-approve` | `apply` | 承認を求めずに、変更計画を承認したものとして設定を変える（[承認](#承認)） | 承認を求める |
| `--detailed-exitcode` | `plan` | 変える予定の設定があるかを終了コードで分ける。変える予定があれば `2` で終わる（[変える予定があるかを終了コードで知る](#変える予定があるかを終了コードで知る)） | 変える予定があっても `0` で終わる |
| `--format FORMAT` | すべて | 出力の形。`default`（`show` は設定ファイルと同じ形の YAML、`plan` と `apply` は変更計画と結果の表示）か `json`（スクリプトで読む JSON。[JSON で受け取る](#json-で受け取る)、[変更計画を JSON で受け取る](#変更計画を-json-で受け取る)、[apply の結果を JSON で受け取る](#apply-の結果を-json-で受け取る)）。大文字では書けない | `default` |
| `--help`（`-h`） | すべて | 使い方を表示する | |
| `--version`（`-v`） | コマンドを付けない `reco` | バージョンを表示する | |

## `show`

`--repo` で指定したリポジトリの、設定ファイルに書ける設定の現在の値を表示します。設定ファイルを書く前に、今の値を確かめるときに使います。設定ファイルに書けない設定の一部も、コメントの行で表示します。アーカイブ済みのリポジトリは reco の対象外のため、`show`・`plan`・`apply` はどれもエラー終了します（[Troubleshooting](troubleshooting.md)）。

```bash
$ reco show --repo example/project-a
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: false
      allow_auto_merge: false
      allow_squash_merge: true
      allow_merge_commit: true
      allow_rebase_merge: true
      allow_update_branch: false
      squash_merge_commit:
        title: COMMIT_OR_PR_TITLE
        message: COMMIT_MESSAGES
      merge_commit:
        title: MERGE_MESSAGE
        message: PR_TITLE
      has_issues: true
      has_projects: true
      has_wiki: true
      web_commit_signoff_required: false
      description: "Repository Configurator"
      homepage: ""
      topics: []
      is_template: false
      has_pull_requests: true
      pull_request_creation_policy: all
      default_branch: "main"
    actions:
      permissions:
        enabled: true
        allowed_actions: all
        sha_pinning_required: false
      workflow_permissions:
        default_workflow_permissions: read
        can_approve_pull_request_reviews: false
      access:
        access_level: none
      # fork_pr_contributor_approval:
      #   approval_policy: unavailable (the repository is private)
      fork_pr_workflows_private_repos:
        run_workflows_from_fork_pull_requests: false
        send_write_tokens_to_workflows: false
        send_secrets_and_variables: false
        require_approval_for_fork_pr_workflows: false
      artifact_and_log_retention:
        days: 90 # maximum allowed: 400
      oidc_subject:
        use_default: true
        use_immutable_subject: true
      variables:
        - name: "GO_VERSION"
          value: "1.27"
    environments:
      - name: "production"
        deployment_branch_policy:
          mode: selected
          patterns:
            - type: branch
              name: "main"
            - type: tag
              name: "v*"
        reviewers:
          - type: User
            id: 583231 # octocat
        prevent_self_review: false
        wait_timer: 30 # minutes
        can_admins_bypass: false
        variables:
          - name: "REGION"
            value: "ap-northeast-1"
    security:
      dependabot_alerts: true
      dependabot_security_updates: true
      # secret_scanning: unavailable (the repository is private)
      # secret_scanning_push_protection: unavailable (the repository is private)
      # private_vulnerability_reporting: unavailable (the repository is private)
      # code_scanning_default_setup:
      #   state: unavailable (the repository is private)
    # rulesets: unavailable (the repository is private)
```

表示は設定ファイルと同じ構造で、それぞれの値の位置が、設定ファイルにその設定を書く位置です。表示は、設定ファイルを書く出発点に使えます。管理したい設定だけを残し、値を書き換えて使います。ただし、`unavailable` のコメントが付いた Ruleset や、`enforcement: evaluate` のように設定ファイルに書けない値を持つ Ruleset は、そのままでは設定ファイルとして読めません。その Ruleset を `rulesets` の一覧から消してから使ってください。

表示には、次の行も出ます。`#` から行末まではコメントで、設定ファイルとしては読まれません。

| 行 | 意味 |
|---|---|
| `# <キー>: unavailable (GitHub returned a value that reco does not know)` | GitHub が、reco のまだ知らない値（GitHub が新しく足した選択肢など）をその設定に返したため、その設定を読み取れない。当たるのは、マージ時のコミットメッセージ（`squash_merge_commit`、`merge_commit`）、`allowed_actions`、`default_workflow_permissions`、`access_level`、`approval_policy`、`secret_scanning`、`secret_scanning_push_protection`、Environment の `deployment_branch_policy` と `reviewers`、CodeQL Default setup の `state`、`query_suite`、`threat_model`、`pull_request_creation_policy`。`state` のときは、`languages`、`query_suite`、`threat_model` を示さない。`access_level`、`approval_policy`、`state` は、`# access:`、`# fork_pr_contributor_approval:`、`# code_scanning_default_setup:` から下がまとめてコメントになる。`allowed_actions` のときは `selected_actions` を示さない。値は GitHub の設定画面で確かめる。ほかの設定はいつもどおり使える |
| `# <キー>: unavailable (GitHub did not return the value)`。`<キー>` は、`general` の `web_commit_signoff_required`、`topics`、`is_template`、`has_pull_requests`、`pull_request_creation_policy`、`actions` の `allowed_actions`、`selected_actions`、`sha_pinning_required`、`oidc_subject`、`security` の `secret_scanning`、`secret_scanning_push_protection`、CodeQL Default setup の `state`、`languages`、`query_suite`、`threat_model`、Environment の `deployment_branch_policy`、`reviewers`、`prevent_self_review`、`wait_timer` のどれか | GitHub がこの設定の値を返さなかったため、読み取れない。設定ファイルにそのキーを書くと、`plan` が `Plan cannot be applied.` を表示する。`state` のときは、`# code_scanning_default_setup:` から下がまとめてコメントになり、`languages`、`query_suite`、`threat_model` を示さない。ほかの設定はいつもどおり使える |
| `# variables: none` | `actions` の下では Repository Variables が、Environment の下ではその Environment の変数（Environment Variables）が一つもない |
| `# environments: none` | Environment が一つもない |
| `# access:` と `#   access_level: unavailable (the repository is public)` | 公開リポジトリのため、`access_level` を読み取れない。この設定は非公開リポジトリにだけ書ける |
| `# fork_pr_contributor_approval:` と `#   approval_policy: unavailable (the repository is private)` / `# fork_pr_workflows_private_repos: unavailable (the repository is public)` | Fork からの Pull Request のワークフローの承認ポリシー（`fork_pr_contributor_approval`）は公開リポジトリにだけ、実行条件（`fork_pr_workflows_private_repos`）は非公開リポジトリにだけあるため、非公開リポジトリでは承認ポリシーを、公開リポジトリでは実行条件を読み取れない。読み取れた側は、設定ファイルに書ける行として表示する |
| `id: 583231 # octocat` | Environment のデプロイを承認できる担当者の ID が583231で、その利用者の login が `octocat`。設定ファイルには `id` の数値を書く |
| `reviewers: []` | Environment にデプロイを承認できる担当者がいない |
| `# reviewers: no reviewers (a protection rule without reviewers remains)` | 担当者が1人もいない承認の設定が GitHub 上に残っている。設定ファイルに `reviewers: []` と書くと、この設定をなくす差分が `plan` に出る |
| `wait_timer: 30 # minutes` | Environment のデプロイを30分待たせる。設定ファイルには待機時間を分で書く。待機時間がなければ `wait_timer: 0 # minutes` |
| `days: 90 # maximum allowed: 400` | 保持日数は90日で、このリポジトリで設定できる上限は400日 |
| `dependabot_security_updates: true # paused by GitHub (still enabled)` | Dependabot security updates は有効だが、GitHub が一時停止している。設定ファイルでは `true` と書いたのと同じ |
| `# dependabot_security_updates: unavailable (GitHub returned enabled: false with paused: true, which reco does not know)` | GitHub が、Dependabot security updates を無効で、しかも一時停止中と返した。reco はこの組の意味を知らないため、有効とも無効とも読まない。状態は GitHub の設定画面で確かめる。ほかの設定はいつもどおり使える |
| `# secret_scanning: unavailable (the repository is private)` / `# secret_scanning_push_protection: unavailable (the repository is private)` / `# private_vulnerability_reporting: unavailable (the repository is private)` | 非公開リポジトリのため、Secret scanning、リポジトリの push protection、Private vulnerability reporting の値を読み取れない |
| `languages: [] # none until the default setup run finishes, or none configured` | CodeQL の Default setup は構成済みだが、解析する言語がない。GitHub が構成の検証を終えるまでのあいだか、言語のない構成のどちらかで、reco には区別できない。設定ファイルには `languages: []` を書けないため、この行は言語を書くか消してから使う |
| `# code_scanning_default_setup:` と `#   state: unavailable (the repository is private)` | 非公開リポジトリのため、CodeQL の Default setup の状態を読み取れない |
| `# rulesets: none` | Ruleset が一つもない |
| `# rulesets: unavailable (the repository is private)` | 非公開リポジトリのため、Ruleset を読み取れない |
| `# unavailable (the ruleset contains parts that reco does not interpret)` | 直前の `- name:` の行の Ruleset が、reco の解釈しない部分（ルール型、キー、パラメータ、reco の知らない `enforcement` の値など）を含む。続くコメントの行が、解釈しなかったものを1行に一つずつ示す |

Environment の GitHub App による保護ルールのように、設定ファイルに書けない設定は、上のコメントで示す設定を除いて表示しません。

Ruleset は、ルールを迂回できる主体（`bypass_actors`）も含めて `rulesets` に表示します。Ruleset を持つ公開リポジトリの `show` は、Ruleset への書き込みのアクセスを持たないトークンではエラーになります。GitHub が、そのトークンには迂回できる主体を返さないためです。

Repository Variables と Environment Variables は、名前と値をそのまま表示します。改行や制御文字を含む値は、`\n` のようなエスケープで1行に示し、長い値も省略しません。表示は stdout に出るため、CI で `show` を実行すると値がログに残ります。`plan` と `apply` が表示する変更計画にも、設定ファイルに書いた Repository Variables と Environment Variables のうち、GitHub 上にないものは書いた値が、値が違うものは今の値と書いた値が、`state: absent` を書いたものは消える今の値が出ます。パスワードやトークンのような秘密情報は、Variables ではなく Secrets に入れてください。

### JSON で受け取る

`--format json` を付けると、`show` は同じ設定を、スクリプトや CI で読む JSON で標準出力に書きます。

```bash
$ reco show --repo example/project-a --format json
```

```json
{
  "format_version": "v1alpha2",
  "status": "succeeded",
  "repository": {
    "settings": [
      {"key": "general.delete_branch_on_merge", "value": true},
      {"key": "actions.access.access_level", "unavailable_reason": "public_repository"},
      {"key": "environments.wait_timer", "environment": "staging", "value": 0}
    ],
    "resources": [
      {"key": "actions.variables", "items": [{"variable": "GO_VERSION", "value": "1.26"}]},
      {"key": "environments", "items": [{"environment": "staging"}]},
      {"key": "environments.variables", "environment": "staging", "items": []},
      {"key": "rulesets", "unavailable_reason": "private_repository"}
    ]
  }
}
```

例は要素を減らし、1行にまとめています。

- `settings` は、reco が扱う設定を一つずつ並べる。`key` は設定ファイルのキーを `.` でつないだもので、Environment の中の設定は `environment` に Environment の名前を持つ
- 値を読み取れた設定は `value` を、読み取れなかった設定は理由の `unavailable_reason` を持つ。YAML ではコメントの行になる設定や、ほかの行から分かるため YAML では表示しない設定も、JSON では `unavailable_reason` で示す
- `resources` は、Repository Variables、Environment、Environment ごとの Variables、Ruleset の一覧を持つ。一つもないときは `items: []`、一覧を読み取れなかったときは `items` の代わりに `unavailable_reason` を持つ

JSON を読むときは、次の点に気をつけます。

- 値があるかは `has("value")` で確かめる。jq などで `.value` をそのまま条件にすると、読み取れなかった真偽値の設定を `false` と読み違える。偽であることは `.value == false` と比べる
- `unavailable_reason`、`key`、失敗したときの `cause` には、reco の新しい版で値が足されることがある。知らない値を、成功や問題なしと読まない
- `format_version` が知らない値なら、JSON の形が変わっている。読まずに止める
- Repository Variables と Environment Variables の値も、そのまま含まれる。JSON を保存したり共有したりするときは、YAML の表示と同じく値が残ることに注意する

読み取りに失敗したときは、`status` が `errored` の JSON を書き、終了コード `1` で終わります。途中まで読み取った設定は書きません。

```json
{
  "format_version": "v1alpha2",
  "status": "errored",
  "error": {
    "code": "observation_failed",
    "cause": "not_found",
    "repository": "example/project-a",
    "message": "fetch repository example/project-a: not found or not accessible (HTTP 404)"
  }
}
```

`error.code` で、何をすればよいかを分けられます。`credentials_unavailable` はトークンを用意し直す、`observation_failed` は `cause` を見て、`rate_limited` なら待ってから実行し直し、`unauthorized` や `not_found` ならトークンやリポジトリの指定を直す、`interrupted` は中断した実行です。`message` は人が読むための文で、同じ文が標準エラー出力のエラーにも出ます。文言で分岐しないでください。

オプションの誤り（`--format JSON` のような書き間違いや、`--repo` の書き忘れ）では、JSON を書かずに終了コード `1` で終わります。スクリプトでは、終了コードと、標準出力が JSON として読めることの両方を確かめてください。

## `plan`

設定ファイルと GitHub 上の現在の設定を比べ、変える予定の設定（変更計画）を表示します。

```bash
$ reco plan
Configuration: ./reco.yaml

Repository: example/project-a
  general.delete_branch_on_merge: false -> true

Plan: 1 repository to update, 1 change
Repositories checked: 1
```

変更計画の行は次のように読みます。

| 行 | 意味 |
|---|---|
| `Repository:` | 変える予定のあるリポジトリ。変える予定のないリポジトリは出ない |
| `<設定>: <現在の値> -> <書いた値>` | GitHub の値が設定ファイルの値と違う設定。承認すると右の値に変える |
| `environments.<名前>: absent -> present` | 設定ファイルに書いた Environment が GitHub 上にない。承認すると作成する |
| `environments.<名前>: present -> absent` と、その下の `deployment_branch_policy:` から `can_admins_bypass:` までの行 | `state: absent` を書いた Environment が GitHub 上にある。承認すると削除する。下の行は、削除で失われる今の保護設定で、保護ルールのない Environment でも省かずに示す（`reviewers: []`、`wait_timer: 0 minutes` など）。`can_admins_bypass` は、管理者が保護ルールを迂回できるかの設定である。続く `Side effect:` の行は、一緒に消える Environment Variables の名前と値と、Environment Secrets の名前で、一つもない種類の行は出ない |
| `actions.variables.<名前>: absent -> "<書いた値>"` | 設定ファイルに書いた Repository Variable が GitHub 上にない。値は引用符で囲み、改行などは `\n` のようなエスケープで1行に示す |
| `actions.variables.<名前>: "<現在の値>" -> "<書いた値>"` | Repository Variable の値が設定ファイルの値と違う。値の示し方は `absent -> "<書いた値>"` の行と同じ |
| `actions.variables.<名前>: "<現在の値>" -> absent` | `state: absent` を書いた Repository Variable が GitHub 上にある。承認すると削除する。左の値が、削除で失われる値である。引用符のない `absent` は「ない」ことを示し、値が文字列 `absent` の変数（`"absent"`）とは違う |
| `environments.<Environment の名前>.variables.<名前>: ...` | Environment Variable の作成、値の変更、削除。読み方は `actions.variables.<名前>` の行と同じ。Environment がまだないときは `(environment absent) -> "<書いた値>"` と出て、承認すると Environment を作成してから変数を作る。`state: absent` の変数は `(environment absent) -> absent` と出て、Environment を作成したあとに変数がないことを確かめるだけで、削除はしない |
| `<設定>: (<今の状態>) -> <書いた値>` | 今の値と比べられない設定。括弧の中は、比べられない理由となる今の状態（Actions が無効、Environment がまだない、Environment があるかを確かめられない、など）。承認すると右の値に変える |
| `environments.<名前>.deployment_branch_policy:` の下に、今の値の行と `-> <書いた値>` の行 | 今の値か書いた値が `selected` の `deployment_branch_policy`。読み方は1行の形と同じで、`selected` のパターンは `selected [branch "main"]` のように角括弧の中に並ぶ |
| `environments.<名前>.reviewers:` の下に、今の値の行と `-> <書いた値>` の行 | Environment のデプロイを承認できる担当者が、設定ファイルと違う。担当者は `[User 583231 (octocat), User 1234567]` のように並び、括弧の中は GitHub 上の担当者の login。設定ファイルに書いた利用者のうち、まだ担当者でない利用者は ID だけが出る。`[]` は担当者がいないこと、`[] (protection rule without reviewers)` は担当者が1人もいない承認の設定が GitHub 上に残っていること。承認すると `->` の行の担当者に変える |
| `Reviewers to remove:`、`Reviewers to add:` | 外れる担当者（GitHub 上にいて設定ファイルにない利用者）と、加わる担当者（設定ファイルにあって GitHub 上でまだ担当者でない利用者） |
| `environments.<名前>.prevent_self_review: false -> true` | デプロイジョブを起動した利用者が自分のジョブを承認できないようにするかが、設定ファイルと違う。担当者の承認の設定がない Environment の今の値は `false` |
| `environments.<名前>.wait_timer: 0 minutes -> 30 minutes` | デプロイを待たせる時間（分）が、設定ファイルと違う。待機時間のない Environment の今の値は `0 minutes` |
| `environments.<名前>.can_admins_bypass: true -> false` | 管理者が保護ルールを迂回してデプロイできるかが、設定ファイルと違う |
| `Applicability: not applicable (<理由>)` | 安全に変えるための条件が成り立たないため、reco はすぐ上の変更をしない。括弧の中は、何が成り立っていないかと、設定ファイルの直し方 |
| `Patterns to remove:`、`Patterns to add:` | Environment のデプロイを許可するパターンのうち、設定ファイルにないものと、GitHub 上にないもの |
| `general.topics:` の下に、今の値の行と `-> <書いた値>` の行、続く `Topics to remove:`、`Topics to add:` | Topics が設定ファイルと違う。`Topics to remove:` は外れる名前（GitHub 上にあって設定ファイルにない名前）、`Topics to add:` は加わる名前（設定ファイルにあって GitHub 上にない名前）。並びだけの違いは変更にならない |
| `rulesets.<名前>: absent -> present` と、その下の `target:` から `rules:` までの行 | 設定ファイルに書いた Ruleset が GitHub 上にない。下の行は、作成する Ruleset の内容 |
| `rulesets.<名前>: present -> absent` と、その下の `target:` から `rules:` までの行 | `state: absent` を書いた Ruleset が GitHub 上にある。承認すると削除する。下の行は、削除で失われる今の内容の全体で、GitHub が返した順に示す。対象の条件を持たない Ruleset は、`include:` と `exclude:` の代わりに `conditions: {}` の行が出る |
| `rulesets.<名前>:` と、その下の変わる部分の行 | Ruleset の内容が設定ファイルと違う。`... to remove:` の行は、設定ファイルにないためなくなるパターン、迂回できる主体、ルール。`... to add:` の行は加わるもの。`target: tag -> branch`、`enforcement: disabled -> active`、`Rule pull_request: ...` の行は、値が変わる項目。`target` の行は、同じ名前の Ruleset をブランチの Ruleset とタグの Ruleset のあいだで書き換えることを示す。`Required status checks to remove:` と `Required status checks to add:` の行は、`required_status_checks` のルールでなくなるチェックと加わるチェック。`conditions: {} -> ref_name` の行は、GitHub 上の Ruleset が対象の条件を持たないことを示す |
| `actions.fork_pr_workflows_private_repos:` の下に、今の値の行と `-> <書いた値>` の行 | 非公開リポジトリの Fork からの Pull Request のワークフローの実行条件。4項目をまとめて一つの変更として示す |
| `general.squash_merge_commit:` / `general.merge_commit:` の下に、今の値の行と `-> <書いた値>` の行 | マージ時のコミットメッセージの形。`title: PR_TITLE, message: PR_BODY` のように、タイトルと本文をまとめて一つの変更として示す |
| 今の値が `(unknown value)` の変更 | GitHub が、その設定に reco のまだ知らない値を返している。この変更は適用できない |
| `general.web_commit_signoff_required: (not returned) -> <書いた値>` | GitHub が `web_commit_signoff_required` の値を返していない。この変更は適用できない |
| `actions.oidc_subject:` の下に、今の値の行と `-> <書いた値>` の行 | OIDC トークンの subject の形の設定。`use_default`、`include_claim_keys`、`use_immutable_subject` をまとめて一つの変更として示す。設定ファイルに `use_immutable_subject` を書いていなければ、どちらの行にも出ない |
| `Note:` | すぐ上の変更が GitHub 上で何を意味するか。Fork からの Pull Request で起動したワークフローに、書き込み権限を持つ `GITHUB_TOKEN` が渡るようになること、Secrets と Variables が使えるようになることや、OIDC トークンの subject の形が変わり、外部のクラウドなどの信頼の条件と一致しなくなり得ること、デフォルトブランチを変えると新しい Pull Request の既定の宛先などが新しいブランチに移ること、Environment を消しても、設定ファイルに書いた Ruleset が `required_deployment_environments` にその名前を持ち続けること（Ruleset の名前を挙げる）を示す。変更を止めるものではなく、承認の前に読むための行である |
| `Side effect:` | この変更に伴って GitHub が消すか変える値。今の値を GitHub が返さなかったときは、括弧の中に `GitHub did not return` で始まる文が出て、値は示されない |
| `security.code_scanning_default_setup.state: configured -> not-configured` の下の3つの `Side effect:` | CodeQL の Default setup を未構成にすると、GitHub が捨てる今の解析する言語（`languages`）、Query suite（`query_suite`）、Threat model（`threat_model`）。括弧の中が今の値で、reco の知らない値なら `(reco does not know its current value)`、GitHub が返さなかった値なら `(GitHub did not return the value)` と出る |
| `security.code_scanning_default_setup.<キー>: (default setup not configured) -> <書いた値>` | CodeQL の Default setup が未構成のため、解析する言語、Query suite、Threat model の今の値がない。同じ設定ファイルに `state: configured` があれば、状態と一緒に一つの要求で構成する。なければ `Applicability: not applicable` が出る |
| `actions.permissions.enabled: true -> false` の下の `Side effect:` | 公開リポジトリで CodeQL の Default setup が構成済みなら、GitHub が構成を残したまま Default setup を未構成として扱うこと |
| `Resumed settings:` | Actions を有効に戻すと、設定ファイルに書いていない設定は、無効にする前の値で再開すること。公開リポジトリでは、無効にする前に構成済みだった CodeQL の Default setup も、別の行で再開することを示す |
| `Plan:` | 変える予定のリポジトリの数と、変える設定の数 |
| `Repositories checked:` | 読み取ったリポジトリの数 |
| `No changes.` | 設定ファイルに書いた設定が、すべて GitHub 上でもそのとおりになっている |
| `Plan cannot be applied.` | `Applicability: not applicable` の変更が一つ以上ある。このままでは `apply` で変えられない |

### 変える予定があるかを終了コードで知る

`plan` は、変える予定の設定があってもなくても、終了コード `0` で終わります。`--detailed-exitcode` を付けると、変える予定があるかを終了コードで分けるため、スクリプトは出力を読まずに分岐できます。

| 終了コード | 意味 |
|---:|---|
| `0` | 変える予定の設定がない（`No changes.`）。設定ファイルに書いた設定は、すべて GitHub 上でもそのとおりになっている |
| `2` | 変える予定の設定があり、すべて `apply` で変えられる。今の値と比べられない設定（`(<今の状態>) -> <書いた値>` の行）も、変える予定に数える |
| `1` | `Plan cannot be applied.` が出た（変えられない変更がある）か、オプションの誤りや GitHub から読み取れなかったなどで失敗した |

`2` で終わるときも、変更計画は最後まで表示し、エラーの行は出しません。`--format json` を付けても終了コードは同じです。

```bash
code=0
reco plan --detailed-exitcode || code=$?
case $code in
  0) echo "設定ファイルのとおり" ;;
  2) echo "変える予定がある" ;;
  *) echo "失敗した、または変えられない変更がある" ;;
esac
```

`set -e` を有効にしたスクリプトや CI のステップは、`2` でも止まります。上の例のように `||` で終了コードを受け取ると、`set -e` のもとでも止まらずに分岐できます。
### 変更計画を JSON で受け取る

`--format json` を付けると、`plan` は同じ変更計画を、スクリプトや CI で読む JSON で標準出力に書きます。読み方の注意（`has("value")`、値が足される列挙、`format_version`、Variables の値）は、`show` の [JSON で受け取る](#json-で受け取る) と同じです。

```bash
$ reco plan --format json
```

```json
{
  "format_version": "v1alpha2",
  "status": "not_applicable",
  "repositories": [
    {
      "name": "example/project-a",
      "changes": [
        {
          "key": "general.has_wiki",
          "current": {"value": false},
          "desired": {"value": true},
          "applicability": {"state": "applicable"},
          "side_effects": [],
          "notes": [],
          "resumed_settings": []
        },
        {
          "key": "security.secret_scanning",
          "current": {"unavailable_reason": "private_repository"},
          "desired": {"value": true},
          "applicability": {
            "state": "not_applicable",
            "reason": "private_repository",
            "message": "the repository is private; remove secret_scanning, which reco manages only on public repositories"
          },
          "side_effects": [],
          "notes": [],
          "resumed_settings": []
        }
      ]
    },
    {"name": "example/project-b", "changes": []}
  ]
}
```

- `repositories` は、対象にしたすべてのリポジトリを設定ファイルの順に持つ。変える予定のないリポジトリも `changes: []` で出る
- `changes` の要素が、変更計画の1行に当たる変更。`current` は今の値（読み取れなければ `unavailable_reason`）、`desired` は設定ファイルに書いた値
- `applicability` は、その変更を適用できるか。`not_applicable` のときは、理由の `reason` と、人が読むための `message` を持つ。理由がほかの設定によるとき（前提になる設定が無効、など）は、その設定を `related_settings` に持つ。どの設定を設定ファイルに書けば解消するかを、`message` を読まずに振り分けるときに使う
- `side_effects` は `Side effect:` の行に、`notes` は `Note:` の行に当たり、種類を `kind` で示す。Environment の削除で一緒に消える Environment Variables は `variables` に名前と値、Environment Secrets は `secrets` に名前だけが出る
- `resumed_settings` は `Resumed settings:` の行に当たり、その変更で再び効くようになる、設定ファイルに書いていない設定を並べる。`certainty` は、`certain` なら GitHub が必ず残している前の値で戻ること、`possible` なら GitHub に前の値が残っていれば戻ることを示す。値は出ない
- Actions が無効なリポジトリで `allowed_actions` を書いたときは、`desired.implied_settings` に、Actions も有効になること（`actions.permissions.enabled` が `true`）が出る

`status` は、変える予定がないか、すべての変更を適用できれば `succeeded`、適用できない変更が一つでもあれば `not_applicable` です。`not_applicable` でも、変更計画の全体を書き、標準エラー出力に `default` と同じエラーを出して、終了コード `1` で終わります。`apply --auto-approve` の前に確かめるときは、`status` が `succeeded` であることを確かめ、`not_applicable` なら適用を止めてください。人が変更計画を読まずに適用するなら、`side_effects`、`notes`、`resumed_settings` が空でない変更があるかも確かめ、進めてよいかを決めます。`succeeded` は、差がないことを意味しません。差があるかは、`changes` が空でないリポジトリがあるかで確かめます。`--detailed-exitcode` を付ければ、終了コードでも分かります（[変える予定があるかを終了コードで知る](#変える予定があるかを終了コードで知る)）。

作成、値の変更、削除は、`current` と `desired` の `existence` で見分けます。

| 変更 | 見分け方 |
|---|---|
| 削除 | `desired.existence` が `absent`。削除で失われる値は `current.value`（Variable と Ruleset）か `current.settings`（Environment の保護設定） |
| 作成 | `current.existence` が `absent` で、`desired.existence` が `present` |
| 値の変更 | それ以外 |

GitHub 上に、設定ファイルの名前と同じかを判定できない名前があって、あるかないかを確かめられない変更は、`current.unavailable_reason` が `existence_unknown` になり、必ず適用できない変更（`not_applicable`）になります。Environment がまだないときの Environment Variable に `state: absent` を書いた変更は、削除に数えられますが、何も削除しません。

設定ファイルの誤りや、設定ファイルに書いていないリポジトリを `--repo` で指定したときは、`error.code` が `invalid_input` の JSON を書きます。設定ファイルを直してください。リポジトリの読み取りに失敗したときは、ほかのリポジトリを読み取れていても変更計画を書かず、読み取りに失敗したリポジトリを `error.repository` に持つ JSON だけを書きます。

## `apply`

変更計画を表示して承認を求め、承認されたら設定を変えます。

```bash
$ reco apply
Configuration: ./reco.yaml

Repository: example/project-a
  general.delete_branch_on_merge: false -> true

Plan: 1 repository to update, 1 change
Repositories checked: 1

Apply these changes? [y/N]: y
Applying changes...
  example/project-a: completed

Apply complete.
Repositories completed: 1
```

`apply` は次の順に進みます。

1. 設定ファイルと GitHub 上の設定を比べ直し、変更計画を表示する
2. `Apply these changes? [y/N]:` で承認を求める（`--auto-approve` を付けたときは求めない）
3. 承認されたら、設定ファイルに書いた順にリポジトリを一つずつ更新する
4. リポジトリごとの結果を表示する

結果は次のように読みます。

| 表示 | 意味 |
|---|---|
| `completed` | 変更を反映し、設定ファイルのとおりになったことを確かめた |
| `no change needed` | 変える予定がなかった |
| `failed` | 変更を始めたが、完了を確かめられなかった |
| `not attempted` | 変更を始めなかった |
| `Apply complete.` | すべてのリポジトリが `completed` か `no change needed` だった |

変更計画に `Plan cannot be applied.` が出たときは、承認を求めず、どのリポジトリの設定も変えずにエラーで終わります。直し方は [Troubleshooting](troubleshooting.md#plan-cannot-be-applied-と表示された) にあります。

`apply` は、設定ファイルに書いた Ruleset を、書いた順に一つずつ処理します。GitHub 上になければ作成し、あって内容が違えば、書いた内容で全体を置き換えます。`state: absent` を書いた Ruleset は、GitHub 上にあれば消します。置き換えと削除の直前の確認は [承認のあとで設定が変わったら止まる](safety.md#承認のあとで設定が変わったら止まる) にあります。

`state: absent` を書いた Environment は、GitHub 上にあれば、ほかの Environment の変更と同じく設定ファイルに書いた順に消します。変更計画と結果は次のようになります。

```text
Repository: example/project-a
  environments.legacy: present -> absent
    deployment_branch_policy: all
    reviewers: []
    prevent_self_review: false
    wait_timer: 3 minutes
    can_admins_bypass: true
    Side effect: GitHub also deletes the environment variables "REGION": "ap-northeast-1"
    Side effect: GitHub also deletes the environment secrets "DEPLOY_KEY", "TOKEN" (reco cannot read their values)

Plan: 1 repository to update, 1 change
Repositories checked: 1

Apply these changes? [y/N]: y
Applying changes...
  example/project-a: completed

Apply complete.
Repositories completed: 1
```

削除は、消える保護設定と変数と Secret の数によらず、1件の変更と数えます。結果には、消えた値も変数と Secret の名前も出ません。承認のあとにその Environment か、消える予定の保護設定、変数、Secret が変わっていたら、reco は消さずに止まります（[Troubleshooting](troubleshooting.md#environment-の削除が完了しなかった)）。

リポジトリのすべての変更が完了すれば、結果はリポジトリの行の `completed` だけです。変更が2件以上あり、完了しなかったものがあるときは、リポジトリの行の下に変更ごとの結果が出ます。

マージ方式（`general.allow_squash_merge`、`general.allow_merge_commit`、`general.allow_rebase_merge`）の変更は、変更計画では設定ごとに出ますが、`apply` は変えるマージ方式をまとめて1回の更新で GitHub に送ります。結果が変更ごとに出るときは、`general.allow_squash_merge + general.allow_merge_commit: completed` のように、まとめた設定を ` + ` でつないだ1行になります。マージ方式を無効にする変更と、そのマージ方式のコミットメッセージ（`general.squash_merge_commit` か `general.merge_commit`）の変更があるときは、GitHub が無効のマージ方式のコミットメッセージを変えさせないため、コミットメッセージを先に変えます。

Repository Variables と Environment Variables は、設定ファイルに書いた順に一つずつ作成するか、値を変えるか、削除します。Environment Variables は、その Environment の作成と、`deployment_branch_policy`、`reviewers`、`prevent_self_review`、`wait_timer`、`can_admins_bypass` の変更のあとに変えます。変数の変更ごとの結果は、`actions.variables.<名前>: completed` や `environments.<Environment の名前>.variables.<名前>: not attempted` のように出ます。

どこかの変更が完了しなかったら、reco は残りの変更を始めずに止まります。すでに反映した変更は元に戻りません。`failed` や `not attempted` が出たときにすることは [Troubleshooting](troubleshooting.md#apply-が途中で止まった) にあります。

### 承認

承認として受け付けるのは、小文字の `y` か `yes` だけです。それ以外の入力や、何も入力せずに Enter を押したときは、何も変えずに終わります。

`--auto-approve` を付けないとき、承認は端末でだけ受け付けます。パイプで `y` を流し込んだときのように、標準入力が端末でないときは、変更計画を表示したあと、設定を変えずにエラーで終わります。

`--auto-approve` を付けると、承認を求める行の代わりに `Changes automatically approved (--auto-approve).` のような行を標準エラー出力に出し、そのまま設定を変えます。標準入力は読まないため、端末のない CI などからも使えます。

```bash
$ reco apply --auto-approve --repo example/project-a
Configuration: ./reco.yaml

Repository: example/project-a
  general.delete_branch_on_merge: false -> true

Plan: 1 repository to update, 1 change
Repositories checked: 1

Changes automatically approved (--auto-approve).
Applying changes...
  example/project-a: completed

Apply complete.
Repositories completed: 1
```

`--auto-approve` を付けても、変更計画は省かずに表示します。削除を含め、適用できる変更はすべて人が読む前に実行されるため、使う前に [Safety](safety.md#承認した内容だけを変える) を読みます。

### apply の結果を JSON で受け取る

`--format json` を付けると、`apply` は、変更計画、承認、変更結果を一つの JSON にして、処理の終わりに一度だけ標準出力に書きます。人が読む変更計画と、承認を求める行か `--auto-approve` の行は、標準エラー出力に出ます。`Applying changes...` の行と人が読む結果は出ません。CI などから使うときは、`--auto-approve` と組み合わせます。

```bash
$ reco apply --auto-approve --format json 2>apply.log
```

```json
{
  "format_version": "v1alpha2",
  "status": "not_completed",
  "approval": {"method": "automatic", "result": "approved"},
  "repositories": [
    {
      "name": "example/project-a",
      "changes": [
        {
          "key": "general.delete_branch_on_merge",
          "current": {"value": false},
          "desired": {"value": true},
          "applicability": {"state": "applicable"},
          "side_effects": [],
          "notes": [],
          "resumed_settings": []
        }
      ],
      "result": "not_completed",
      "logical_changes": [
        {
          "settings": [{"key": "general.delete_branch_on_merge"}],
          "result": "failed",
          "reason": "update_rejected",
          "cause": "forbidden"
        }
      ]
    },
    {"name": "example/project-b", "changes": [], "result": "no_change_needed", "logical_changes": []}
  ]
}
```

- `changes` は、`plan` の JSON と同じ変更計画
- `approval.method` は、承認を求める行で承認する `interactive` か、`--auto-approve` の `automatic`。`approval.result` は、承認されたら `approved`、承認されなければ `not_approved`（理由は `approval.reason`）、変える予定がないか適用できない変更があって承認を求めなかったら `not_requested`
- `result` と `logical_changes` は、承認されたときだけ出る。`logical_changes` は、GitHub に送る変更のまとまりごとの結果で、`settings` がまとめた設定を示す
- `logical_changes[].result` が `failed` なら、変更を始めたが完了を確かめられず、GitHub に変更が残っている可能性がある。`not_attempted` なら、変更を始めていない。reco は、変更を元に戻すことも、送り直すこともしない
- `reason` は、完了を妨げた最初の出来事。GitHub への要求が失敗したときは、その種類が `cause` に出る（`rate_limited` なら待って再実行する、`unauthorized` ならトークンを直す、など）

`status` は次のように読みます。

| `status` | 意味 | 変更を始めたか |
|---|---|---|
| `succeeded` | 変える予定がなかったか、すべての変更が完了した | `approval.result` が `approved` のときだけ始めた |
| `not_applicable` | 適用できない変更があった | 始めていない |
| `not_approved` | 承認されなかった | 始めていない |
| `not_completed` | 完了しなかった変更がある | `logical_changes` に `failed` があるか、`result` が `not_determined` のリポジトリがあれば、始めた可能性がある |
| `errored` | 承認の前に失敗した（設定ファイルの誤り、読み取りの失敗、標準エラー出力に書けなかった、など）。`error` だけを持つ | 始めていない |

承認のあとに中断したときや、reco の不具合で止まったときも、それまでの結果を `not_completed` で書きます。reco の不具合で結果を組み立てられなかったリポジトリは、`result` が `not_determined` になり、`logical_changes` を持ちません。変更が残っている可能性があるため、`reco plan` で残りの変更を確かめてください。

## 認証情報の取得元

reco は、GitHub へのアクセスに使うトークンを、次の順で一つだけ選びます（[Authentication](authentication.md)）。

| 取得元 | 使う条件 |
|---|---|
| 環境変数 `GH_TOKEN` | 空でなければ、こちらを使う |
| 環境変数 `GITHUB_TOKEN` | `GH_TOKEN` が未設定か空のときに使う |
| GitHub CLI（`gh auth token --hostname github.com`） | 両方の環境変数が未設定か空のときに使う |

## 出力先

| 出力先 | 出るもの |
|---|---|
| 標準出力（stdout） | `show` の現在の設定、`plan` の変更計画、`apply` の変更計画と変更結果（どれも `--format json` では JSON だけ）、`--help` の使い方、`--version` のバージョン |
| 標準エラー出力（stderr） | 承認を求める行、`--auto-approve` で承認したことを知らせる行、エラー、診断ログ。`apply --format json` では、承認の前の変更計画もここに出る |

## 終了コード

reco は、成功したときは終了コード `0`、失敗したときは `1` で終わります。`plan` も、変更計画に `Plan cannot be applied.` が出たときは、変更計画を最後まで表示したあと `1` で終わります。`plan --detailed-exitcode` だけは、変える予定の設定があり、すべて変えられるときに `2` で終わります（[変える予定があるかを終了コードで知る](#変える予定があるかを終了コードで知る)）。`--format json` を付けても終了コードは変わらず、JSON の `status` が `succeeded` でなければ `1` です。
## References

- [JSON 表示仕様](../spec/json-output.md)：`--format json` の JSON の形、`unavailable_reason` と `error.code`、`cause`、適用できない理由、副作用と注記の種類の値の意味、値が足される列挙、JSON に含まれる値
- [CLI 仕様](../spec/cli.md)：コマンドとオプション、`--format` の値、承認、認証情報の取得元、出力先、JSON を書かない場合、終了コード
- [表示仕様](../spec/output.md)：`show`、`plan`、`apply` の表示の行と、その行が伝えること
