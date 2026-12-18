# Configuration Reference

設定ファイルに書けるキーと値、キーに当たる GitHub の設定画面の項目の一覧です。目的に合わせた書き方の例は [Configuration](configuration.md) にあります。

設定ファイルのキーの名前は、ほとんどが GitHub の REST API のフィールド名と同じです。キーの名前で GitHub の REST API のドキュメントを検索すれば、多くの場合、値の意味を確かめられます。

## 表の読み方

- **必須**：「必須」と書いたキーは省けない。それ以外のキーは省け、省いた設定を reco は変えない
- **名前ごとの一覧**：要素を名前で見分ける一覧。書かなかった名前のものを reco は変えず、消すには要素に `state: absent` を書く
- **全体の一覧**：書いた一覧が、GitHub 上の一覧の全体になる一覧。書かなかった要素は `apply` で GitHub 上からなくなる。表に断りがなければ、順序は問わない
- **公開リポジトリだけ、非公開リポジトリだけ**：その公開範囲のリポジトリにだけ書ける設定
- **設定画面の項目**：そのキーに当たる、GitHub のリポジトリの設定画面の項目。節の全体が一つの欄に当たるときは、表の前に書く
- **行の順**：GitHub の設定画面のページと欄ごとにまとめて並べる。Ruleset のルールは、GitHub の公式資料のルールの一覧の順に並べる

## `repositories`

設定ファイルのルートには `repositories` だけを置き、その下にリポジトリごとの設定を並べます。

| キー | 値 | 意味 |
|---|---|---|
| `name` | `OWNER/REPO` の形の文字列（必須） | 対象のリポジトリ |
| `general` | [`general`](#general) のキー | リポジトリの一般設定 |
| `actions` | [`actions`](#actions) のキー | GitHub Actions の設定 |
| `environments` | [`environments`](#environments) の要素の、名前ごとの一覧 | デプロイ先の Environment |
| `security` | [`security`](#security) のキー | セキュリティの設定 |
| `rulesets` | [`rulesets`](#rulesets) の要素の、名前ごとの一覧 | ブランチかタグを保護する Ruleset |

## `general`

| キー | 値 | 意味 | 設定画面の項目 |
|---|---|---|---|
| `description` | 文字列 | リポジトリの短い説明。`""` で説明なし | |
| `homepage` | 文字列 | リポジトリのページに示す Web サイトの URL。`""` で Homepage なし | |
| `topics` | 文字列の、全体の一覧（20件まで） | リポジトリを分類する Topics の名前。`[]` で Topics なし。名前は小文字の英字、数字、ハイフンで書く | リポジトリのページの「About」の右の歯車（「Edit repository metadata」） |
| `is_template` | `true` / `false` | リポジトリをテンプレートリポジトリにするか | 「Settings」の「Template repository」 |
| `default_branch` | 文字列 | デフォルトブランチにするブランチの名前。`main` のように `refs/heads/` を付けずに書く | 「Settings」の「Default branch」 |
| `has_issues` | `true` / `false` | Issues を使えるようにするか | 「Features」の欄の「Issues」 |
| `has_projects` | `true` / `false` | Projects を使えるようにするか | 「Features」の欄の「Projects」 |
| `has_wiki` | `true` / `false` | Wiki を使えるようにするか | 「Features」の欄の「Wikis」 |
| `has_pull_requests` | `true` / `false` | Pull Request を使えるようにするか。`false` のあいだは、既存の Pull Request も見られない | 「Features」の欄の「Pull requests」 |
| `pull_request_creation_policy` | `all` / `collaborators_only` | Pull Request を作成できる人。`all` は全員、`collaborators_only` は共同作業者だけ | 「Features」の欄の「Pull requests」の下の「Collaborators only」 |
| `allow_merge_commit` | `true` / `false` | Pull Request を merge commit でマージできるようにするか | 「General」ページの「Pull Requests」の欄の「Allow merge commits」 |
| `allow_squash_merge` | `true` / `false` | Pull Request を squash merge でマージできるようにするか | 「General」ページの「Pull Requests」の欄の「Allow squash merging」 |
| `allow_rebase_merge` | `true` / `false` | Pull Request を rebase merge でマージできるようにするか | 「General」ページの「Pull Requests」の欄の「Allow rebase merging」 |
| `merge_commit` | [`title` と `message` の組](#squash_merge_commit-と-merge_commit) | merge commit でマージするときに、GitHub が最初に入れておくコミットメッセージの形 | 「Allow merge commits」の下の選択肢 |
| `squash_merge_commit` | [`title` と `message` の組](#squash_merge_commit-と-merge_commit) | squash merge でマージするときに、GitHub が最初に入れておくコミットメッセージの形 | 「Allow squash merging」の下の選択肢 |
| `allow_update_branch` | `true` / `false` | base ブランチより遅れた Pull Request に、ブランチの更新を常に提案するか | 「General」ページの「Pull Requests」の欄の「Always suggest updating pull request branches」 |
| `allow_auto_merge` | `true` / `false` | Pull Request の自動マージを許可するか | 「General」ページの「Pull Requests」の欄の「Allow auto-merge」 |
| `delete_branch_on_merge` | `true` / `false` | Pull Request をマージしたあと、head ブランチを自動で削除するか | 「General」ページの「Pull Requests」の欄の「Automatically delete head branches」 |
| `web_commit_signoff_required` | `true` / `false` | GitHub の Web 画面からのコミットに、作成者のサインオフを求めるか。コミットの署名を求める設定ではない | 「Commits」の欄の「Require contributors to sign off on web-based commits」 |

### `squash_merge_commit` と `merge_commit`

どちらのキーにも、コミットメッセージのタイトルと本文に何を入れるかを、次の2つのキーで書きます。

| キー | 値 | 意味 |
|---|---|---|
| `title` | 下の「値の意味」の表の値（必須） | コミットメッセージのタイトルに入れるもの |
| `message` | 下の「値の意味」の表の値（必須） | コミットメッセージの本文に入れるもの |

```yaml
    general:
      squash_merge_commit:
        title: PR_TITLE
        message: PR_BODY
```

#### 値の意味

`title` と `message` に書く値は、それぞれ次のものを表します。

| 値 | コミットメッセージに入るもの |
|---|---|
| `PR_TITLE` | Pull Request のタイトル |
| `COMMIT_OR_PR_TITLE` | コミットが1つならそのコミットのタイトル、2つ以上なら Pull Request のタイトル |
| `MERGE_MESSAGE` | `Merge pull request #123 from branch-name` のような従来のタイトル |
| `PR_BODY` | Pull Request の本文 |
| `COMMIT_MESSAGES` | ブランチのコミットメッセージ |
| `BLANK` | 空の本文 |

#### 書ける組み合わせ

`title` と `message` の値は、自由には組み合わせられません。GitHub が受け付けるのは、次の表の組み合わせだけです。たとえば `squash_merge_commit` の `title` を `COMMIT_OR_PR_TITLE` にしたら、`message` は `COMMIT_MESSAGES` にします。

| キー | `title` に書いた値 | 一緒に書ける `message` の値 |
|---|---|---|
| `squash_merge_commit` | `PR_TITLE` | `PR_BODY`、`BLANK`、`COMMIT_MESSAGES` のどれか |
| `squash_merge_commit` | `COMMIT_OR_PR_TITLE` | `COMMIT_MESSAGES` |
| `merge_commit` | `PR_TITLE` | `PR_BODY`、`BLANK` のどちらか |
| `merge_commit` | `MERGE_MESSAGE` | `PR_TITLE` |

## `actions`

| キー | 値 | 意味 |
|---|---|---|
| `permissions` | [`actions.permissions`](#actionspermissions) のキー | Actions の実行許可 |
| `workflow_permissions` | [`actions.workflow_permissions`](#actionsworkflow_permissions) のキー | ワークフローの権限 |
| `access` | [`actions.access`](#actionsaccess) のキー | ほかのリポジトリのワークフローからのアクセス。非公開リポジトリだけ |
| `fork_pr_contributor_approval` | [`actions.fork_pr_contributor_approval`](#actionsfork_pr_contributor_approval) のキー | Fork からの Pull Request のワークフローの承認。公開リポジトリだけ |
| `fork_pr_workflows_private_repos` | [`actions.fork_pr_workflows_private_repos`](#actionsfork_pr_workflows_private_repos) のキー | Fork からの Pull Request のワークフローの実行条件。非公開リポジトリだけ |
| `artifact_and_log_retention` | [`actions.artifact_and_log_retention`](#actionsartifact_and_log_retention) のキー | Artifact や Log などの保持期間 |
| `oidc_subject` | [`actions.oidc_subject`](#actionsoidc_subject) のキー | OIDC トークンの subject の形 |
| `variables` | [`variables`](#variables) の要素の、名前ごとの一覧 | Repository Variables |

### `actions.permissions`

| キー | 値 | 意味 | 設定画面の項目 |
|---|---|---|---|
| `enabled` | `true` / `false` | このリポジトリで GitHub Actions を有効にするか。`false` のときは、ほかの3つのキーを書けない | 「Actions」の「General」ページの「Actions permissions」の欄 |
| `allowed_actions` | `all` / `local_only` / `selected` | 実行を許可する Actions と再利用可能なワークフローの範囲。書くと Actions も有効になる | 「Actions permissions」の欄。`selected` に当たる選択肢は「Allow *OWNER*, and select non-*OWNER*, actions and reusable workflows」 |
| `selected_actions` | 下の3つのキー（すべて必須） | `allowed_actions: selected` のときに許可するもの。`selected` のときだけ書き、そのときは必須 | |
| `selected_actions.github_owned_allowed` | `true` / `false` | GitHub が作った Actions を許可するか | 「Allow actions created by GitHub」 |
| `selected_actions.verified_allowed` | `true` / `false` | Marketplace で認証済みの作成者が提供する Actions を許可するか | 「Allow actions by Marketplace verified creators」 |
| `selected_actions.patterns_allowed` | 文字列の、全体の一覧 | 許可する Actions と再利用可能なワークフローのパターン。何も許可しないときは `[]` | 「Allow or block specified actions and reusable workflows」 |
| `sha_pinning_required` | `true` / `false` | Actions を完全な長さのコミット SHA に固定することを必須にするか | 「Actions permissions」の欄の「Require actions to be pinned to a full-length commit SHA」 |

`allowed_actions` の値は、それぞれ次の範囲を許可します。

| `allowed_actions` の値 | 許可するもの |
|---|---|
| `all` | すべての Actions と再利用可能なワークフロー |
| `local_only` | ローカルの Actions と再利用可能なワークフローだけ |
| `selected` | `selected_actions` に書いた条件に合うものだけ |

### `actions.workflow_permissions`

| キー | 値 | 意味 | 設定画面の項目 |
|---|---|---|---|
| `default_workflow_permissions` | `read` / `write` | ワークフローの `GITHUB_TOKEN` に与えるデフォルト権限 | 「Actions」の「General」ページの「Workflow permissions」の欄 |
| `can_approve_pull_request_reviews` | `true` / `false` | GitHub Actions が Pull Request を作成し、承認することを許可するか | 「Workflow permissions」の欄の「Allow GitHub Actions to create and approve pull requests」 |

### `actions.access`

非公開リポジトリだけに書けます。GitHub の設定画面では、「Actions」の「General」ページの「Access」の欄に当たります。

| キー | 値 | 意味 |
|---|---|---|
| `access_level` | `none` / `user` | ほかのリポジトリのワークフローが、このリポジトリの Actions と再利用可能なワークフローを使える範囲。`none` は許可しない。`user` は、同じユーザーが所有するほかの非公開リポジトリに許可する |

### `actions.fork_pr_contributor_approval`

公開リポジトリだけに書けます。GitHub の設定画面では、「Actions」の「General」ページの「Approval for running fork pull request workflows from contributors」の欄に当たります。

| キー | 値 | 意味 |
|---|---|---|
| `approval_policy` | 下の表の3つの値のどれか | Fork からの Pull Request のワークフローの実行に承認が要るユーザーの範囲。承認できるのは、リポジトリへの書き込み権限を持つユーザー |

`approval_policy` の値は、それぞれ次のユーザーに承認を求めます。

| `approval_policy` の値 | 承認が要るユーザー |
|---|---|
| `first_time_contributors_new_to_github` | このリポジトリにコミットか Pull Request がマージされたことがなく、GitHub に登録して間もないユーザー |
| `first_time_contributors` | このリポジトリにコミットか Pull Request がマージされたことのないユーザー |
| `all_external_contributors` | リポジトリのメンバーか所有者でも、Organization のメンバーでもない、すべてのユーザー |

### `actions.fork_pr_workflows_private_repos`

非公開リポジトリだけに書けます。4つのキーはすべて必須です。GitHub の設定画面では、「Actions」の「General」ページの「Fork pull request workflows」の欄に当たります。

| キー | 値 | 意味 |
|---|---|---|
| `run_workflows_from_fork_pull_requests` | `true` / `false` | Fork からの Pull Request で起動したワークフローを実行できるか。`true` だけなら、ワークフローは読み取り専用の `GITHUB_TOKEN` で、Secrets を使わずに動く。`false` のときは、ほかの3つも `false` と書く |
| `send_write_tokens_to_workflows` | `true` / `false` | そのワークフローに、書き込み権限を持つ `GITHUB_TOKEN` を渡すか |
| `send_secrets_and_variables` | `true` / `false` | そのワークフローで、Secrets と Variables を使えるようにするか |
| `require_approval_for_fork_pr_workflows` | `true` / `false` | そのワークフローの実行に、書き込み権限を持つユーザーの承認を求めるか |

### `actions.artifact_and_log_retention`

GitHub の設定画面では、「Actions」の「General」ページの「Check, workflow run, status, artifact and log retention」の欄に当たります。

| キー | 値 | 意味 |
|---|---|---|
| `days` | `1` 以上の整数 | チェック、ワークフローの実行、コミットのステータス、Artifact、Log を保持する日数。上限はリポジトリごとに違い、個人アカウントが所有するリポジトリでは公開で90日、非公開で400日。`reco show` が `days` の行末に示す |

### `actions.oidc_subject`

ワークフローが外部のクラウドなどへの認証に使う OIDC トークンの subject の形です。GitHub の設定画面に項目はなく、GitHub の REST API の「Set the customization template for an OIDC subject claim for a repository」で設定する値に当たります。

| キー | 値 | 意味 |
|---|---|---|
| `use_default` | `true` / `false`（必須） | GitHub の既定の形の subject を使うか |
| `include_claim_keys` | 下の「書ける key」の、全体の一覧（1件以上） | subject を組み立てるクレームの key。書いた順が意味を持つ。`use_default: false` のときだけ書き、そのときは必須 |
| `use_immutable_subject` | `true` / `false` | subject のリポジトリの部分に、所有者とリポジトリの ID を含める形を使うか |

#### 書ける key

`include_claim_keys` に書けるのは、GitHub が受け付ける key だけです。GitHub は key の一覧を公開していないため、次の表は、reco の開発者が個人アカウントの公開リポジトリで受け付けられることを確かめた key です。reco は key の名前を確かめないので、GitHub が受け付けない key は `plan` では分からず、`apply` が `failed` になります。そのとき GitHub 上の値は変わりません。

| 分類 | key |
|---|---|
| GitHub の公式資料の例が使う key | `repo`、`context` |
| リポジトリ | `repository`、`repository_id`、`repository_owner`、`repository_owner_id`、`repository_visibility` |
| ブランチ、タグ、Environment | `ref`、`ref_type`、`base_ref`、`head_ref`、`environment`、`environment_node_id` |
| ワークフロー | `workflow`、`workflow_ref`、`workflow_sha`、`job_workflow_ref`、`job_workflow_sha` |
| 実行 | `event_name`、`run_id`、`run_number`、`run_attempt`、`check_run_id`、`runner_environment` |
| 実行した人 | `actor`、`actor_id` |
| トークン | `aud`、`iss` |

GitHub の公式資料は、リポジトリの key を `repository` ではなく `repo` と書くよう案内しています。

### `variables`

`actions.variables`（Repository Variables）と `environments[].variables`（Environment Variables）の要素は、同じキーを持ちます。GitHub の設定画面では、Repository Variables は「Secrets and variables」の「Actions」ページの「Variables」タブに、Environment Variables は「Environments」ページの Environment の「Environment variables」の欄に当たります。

| キー | 値 | 意味 |
|---|---|---|
| `name` | 文字列（必須） | 変数の名前。半角の英大文字、数字、`_` で書く |
| `value` | 文字列 | 変数の値。`state` を書かない要素では必須。`""` は書けない |
| `state` | `absent` | その名前の変数がないこと。`value` と同時には書けない |

## `environments`

GitHub の設定画面では、「Environments」ページの Environment の一覧と、それぞれの Environment の項目に当たります。

| キー | 値 | 意味 | 設定画面の項目 |
|---|---|---|---|
| `name` | 文字列（必須） | Environment の名前 | 「Environments」ページの Environment の一覧 |
| `deployment_branch_policy.mode` | `all` / `protected_branches` / `selected`（`deployment_branch_policy` を書くなら必須） | Environment へデプロイできるブランチとタグの制限。`all` は制限なし、`protected_branches` は保護ルールのあるブランチだけ、`selected` は `patterns` に一致するブランチとタグだけ | 「Deployment branches」の選択肢の「No restriction」、「Protected branches only」、「Selected branches and tags」 |
| `deployment_branch_policy.patterns` | 下の2つのキーを持つ要素の、全体の一覧 | デプロイを許可するブランチとタグのパターン。`mode: selected` のときだけ書き、そのときは必須。一つも許可しないときは `[]` | 「Selected branches and tags」で追加するパターンの一覧 |
| `deployment_branch_policy.patterns[].type` | `branch` / `tag`（必須） | パターンがブランチとタグのどちらに一致するか | |
| `deployment_branch_policy.patterns[].name` | 文字列（必須） | ブランチ名またはタグ名のパターン（`release/*` など） | |
| `reviewers` | 下の2つのキーを持つ要素の、全体の一覧（6件まで） | その Environment を使うデプロイジョブの実行を承認できる担当者。担当者なしは `[]` | 「Required reviewers」 |
| `reviewers[].type` | `User`（必須） | 担当者の種類 | |
| `reviewers[].id` | 正の整数（必須） | 担当者の数値の ID | |
| `prevent_self_review` | `true` / `false` | デプロイジョブを起動した利用者が、担当者であっても自分のデプロイジョブを承認できないようにするか | 「Required reviewers」の下の「Prevent self-review」 |
| `wait_timer` | `0` から `43199` までの整数 | デプロイジョブが起動されてから実行されるまで待たせる時間（分）。`0` は待たせない | 「Wait timer」 |
| `can_admins_bypass` | `true` / `false` | 管理者が、Environment の保護ルール（担当者の承認や待機時間など）を迂回してデプロイできるか | 「Allow administrators to bypass configured protection rules」 |
| `variables` | [`variables`](#variables) の要素の、名前ごとの一覧 | Environment Variables | 「Environment variables」の欄 |
| `state` | `absent` | その名前の Environment がないこと。`name` 以外のキーと同時に書けない | |

## `security`

`dependabot_alerts` と `dependabot_security_updates` のほかは、公開リポジトリだけに書けます。

| キー | 値 | 意味 | 設定画面の項目 |
|---|---|---|---|
| `dependabot_alerts` | `true` / `false` | 依存関係の脆弱性を Dependabot alerts で知らせるか | 「Advanced Security」ページの「Dependabot alerts」の項目 |
| `dependabot_security_updates` | `true` / `false` | 脆弱性を直す Pull Request を Dependabot security updates に作らせるか | 「Advanced Security」ページの「Dependabot security updates」の項目 |
| `secret_scanning` | `true` / `false` | リポジトリに push されたシークレットを Secret scanning で検出するか | 「Advanced Security」ページの「Secret Protection」の項目 |
| `secret_scanning_push_protection` | `true` / `false` | シークレットを含む push を、リポジトリの push protection で拒否するか | 「Advanced Security」ページの「Secret Protection」の欄の「Push protection」の項目 |
| `private_vulnerability_reporting` | `true` / `false` | 見つけた脆弱性を、公開せずにメンテナーへ報告できるようにするか | 「Advanced Security」ページの「Private vulnerability reporting」の項目 |
| `code_scanning_default_setup.state` | `configured` / `not-configured` | GitHub が構成を決める CodeQL の Code scanning（Default setup）を、構成済みにするか未構成にするか | 「Advanced Security」ページの「CodeQL analysis」の行 |
| `code_scanning_default_setup.languages` | 言語の名前の、全体の一覧（1件以上） | Default setup が解析する言語。`actions`、`c-cpp`、`csharp`、`go`、`java-kotlin`、`javascript-typescript`、`python`、`ruby`、`swift` のように GitHub の綴りで書く | 「CodeQL analysis」の行の「View CodeQL configuration」で開く画面の「Languages」の欄 |
| `code_scanning_default_setup.query_suite` | `default` / `extended` | Default setup が使う CodeQL のクエリのまとまり（Query suite） | 同じ画面の「Scan settings」の欄の「Query suite」の行 |
| `code_scanning_default_setup.threat_model` | `remote` / `remote_and_local` | Default setup が解析の対象にする入力の元（Threat model）。`remote_and_local` はローカルの入力（ファイル、コマンドライン引数、環境変数など）も含める | 同じ画面の「Scan settings」の欄の「Threat model」の行 |

## `rulesets`

公開リポジトリだけに書けます。`state` を書かない要素では、`state` 以外のキーはすべて必須です。GitHub の設定画面では、「Rulesets」ページに当たります。

| キー | 値 | 意味 |
|---|---|---|
| `name` | 文字列（必須） | Ruleset の名前 |
| `target` | `branch` / `tag`（必須） | Ruleset を適用する対象。`branch` はブランチ、`tag` はタグ |
| `enforcement` | `active` / `disabled`（必須） | ルールを強制するか |
| `conditions.ref_name.include` | パターンの、全体の一覧（必須。`[]` 可） | 対象にするブランチかタグ。`target: branch` では `~DEFAULT_BRANCH`（デフォルトブランチ）、`~ALL`（すべてのブランチ）、`refs/heads/` で始まるパターン（`refs/heads/release/*` など）。`target: tag` では `~ALL`（すべてのタグ）、`refs/tags/` で始まるパターン（`refs/tags/v*` など） |
| `conditions.ref_name.exclude` | パターンの、全体の一覧（必須。`[]` 可） | 対象から外すブランチかタグ。書けるパターンは `include` と同じ |
| `bypass_actors` | [`bypass_actors`](#rulesetsbypass_actors) の要素の、全体の一覧（必須。`[]` 可） | ルールを迂回できる主体 |
| `rules` | [`rules`](#rulesetsrules) の要素の、全体の一覧（必須。`[]` 可） | 課すルール。同じ `type` は一つだけ |
| `state` | `absent` | その名前の Ruleset がないこと。`name` 以外のキーと同時に書けない |

### `rulesets[].bypass_actors`

| キー | 値 | 意味 |
|---|---|---|
| `actor_type` | `RepositoryRole` / `User` / `Integration` / `DeployKey`（必須） | 主体の種類 |
| `actor_id` | 整数（`DeployKey` 以外では必須） | 主体の数値の ID。`RepositoryRole` では `2`、`4`、`5` のどれか。`DeployKey` には書かない |
| `bypass_mode` | `always` / `pull_request` / `exempt`（必須） | 迂回のしかた。`pull_request` は `target: branch` だけ。`DeployKey` は `always` だけ |

### `rulesets[].rules`

要素には `type` を書き、表で `parameters` が「必須」の `type` には `parameters` も書きます。「設定画面の名前」は、GitHub の Ruleset の設定画面でのルールの名前です。

| `type` | 設定画面の名前 | 課すルール | `parameters` | 書ける `target` |
|---|---|---|---|---|
| `creation` | Restrict creations | `bypass_actors` に書いた主体だけが、ブランチかタグを作成できる。リポジトリの所有者も、書いていなければ作成できない | 書かない | `branch`、`tag` |
| `update` | Restrict updates | `bypass_actors` に書いた主体だけが、ブランチかタグを更新できる。リポジトリの所有者も、書いていなければ更新できない | 書かない | `branch`、`tag` |
| `deletion` | Restrict deletions | ブランチかタグの削除を制限する | 書かない | `branch`、`tag` |
| `required_linear_history` | Require linear history | Merge commit を Push できない | 書かない | `branch`、`tag` |
| `required_deployments` | Require deployments to succeed before merging | Environment へのデプロイの成功を必須にする | [必須](#required_deployments-の-parameters) | `branch`、`tag` |
| `required_signatures` | Require signed commits | 検証済みの署名のあるコミットだけを Push できる | 書かない | `branch`、`tag` |
| `pull_request` | Require a pull request before merging | Pull Request を経ることを必須にする | [必須](#pull_request-の-parameters) | `branch` |
| `required_status_checks` | Require status checks to pass before merging | ステータスチェックの成功を必須にする | [必須](#required_status_checks-の-parameters) | `branch`、`tag` |
| `non_fast_forward` | Block force pushes | Force push を制限する | 書かない | `branch`、`tag` |
| `code_scanning` | Require code scanning results | Code scanning の結果を必須にする | [必須](#code_scanning-の-parameters) | `branch` |

### `required_deployments` の `parameters`

| キー | 値 | 意味 |
|---|---|---|
| `required_deployment_environments` | Environment の名前の、全体の一覧（必須。`[]` 可） | 対象のブランチに Push する前に、デプロイの成功を求める Environment。名前は、GitHub 上の Environment と大文字と小文字まで同じに書く |

### `pull_request` の `parameters`

| キー | 値 | 意味 |
|---|---|---|
| `required_approving_review_count` | `0` から `10` の整数（必須） | マージの前に要る承認の数 |
| `dismiss_stale_reviews_on_push` | `true` / `false`（必須） | 新しいコミットが push されたら、それまでの承認を取り消すか |
| `require_code_owner_review` | `true` / `false`（必須） | Code owner が指定されたファイルを変える Pull Request に、その Code owner の承認を求めるか |
| `require_last_push_approval` | `true` / `false`（必須） | 最後の push を、push した人以外が承認することを求めるか |
| `required_review_thread_resolution` | `true` / `false`（必須） | コードについての会話をすべて解決してからマージさせるか |
| `allowed_merge_methods` | `merge` / `squash` / `rebase` の、全体の一覧（必須。1件以上） | Pull Request をマージできる方式 |
| `require_extra_approval_for_unattributed_changes` | `true` / `false`（必須） | 人間の共同作業者のいない Copilot の Pull Request に、もう一つの承認を求めるか |

### `required_status_checks` の `parameters`

| キー | 値 | 意味 |
|---|---|---|
| `required_status_checks` | 下の2つのキーを持つ要素の、全体の一覧（必須。`[]` 可） | 成功を必須にするステータスチェック |
| `required_status_checks[].context` | 文字列（必須） | ステータスチェックの名前。Pull Request のチェックの一覧に出る名前を、そのまま書く |
| `required_status_checks[].integration_id` | 正の整数 | そのチェックを送ってよい GitHub App の ID。GitHub Actions は `15368`。省くと、どの発行元のチェックでも受け付ける |
| `strict_required_status_checks_policy` | `true` / `false`（必須） | Pull Request のブランチを、対象のブランチの最新の内容で検証し直すことを求めるか |
| `do_not_enforce_on_create` | `true` / `false`（必須） | チェックが成功していなくても、対象のブランチの作成を許すか |

### `code_scanning` の `parameters`

| キー | 値 | 意味 |
|---|---|---|
| `code_scanning_tools` | 下の3つのキーを持つ要素の、全体の一覧（必須。1件以上） | 対象のブランチを更新する前に、結果を求める Code scanning のツール |
| `code_scanning_tools[].tool` | 文字列（必須） | ツールの名前。CodeQL の Default setup の結果を求めるなら `CodeQL`。大文字と小文字を区別する。reco も GitHub も名前を確かめないため、綴りを誤るとそのツールの結果がそろわず、対象のブランチを更新できなくなることがある |
| `code_scanning_tools[].alerts_threshold` | `none` / `errors` / `errors_and_warnings` / `all`（必須） | アラートを出す結果のうち、どの重大度から更新を止めるか |
| `code_scanning_tools[].security_alerts_threshold` | `none` / `critical` / `high_or_higher` / `medium_or_higher` / `all`（必須） | セキュリティアラートを出す結果のうち、どの重大度から更新を止めるか |

## References

- [YAML 設定仕様](../../spec/configuration.md)：キーと値、必須と省略、一覧の読み方（2.1節）
- [GitHub API 仕様](../../research/README.md)：設定ファイルのキーに当たる REST API のフィールドと、GitHub の設定画面の項目名の出典
- [Update a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#update-a-repository)：`general` と、`security` の `secret_scanning`、`secret_scanning_push_protection` の値の意味
- [REST API endpoints for GitHub Actions permissions](https://docs.github.com/en/rest/actions/permissions?apiVersion=2026-03-10)：`actions` の `permissions`、`workflow_permissions`、`access`、`fork_pr_contributor_approval`、`fork_pr_workflows_private_repos`、`artifact_and_log_retention` の値の意味
- [Set the customization template for an OIDC subject claim for a repository](https://docs.github.com/en/rest/actions/oidc?apiVersion=2026-03-10#set-the-customization-template-for-an-oidc-subject-claim-for-a-repository)：`actions.oidc_subject` の値の意味
- [GitHub Actions OIDC API 仕様](../../research/actions-oidc.md)：`include_claim_keys` に GitHub が受け付ける key と受け付けない key（2章）
- [REST API endpoints for GitHub Actions variables](https://docs.github.com/en/rest/actions/variables?apiVersion=2026-03-10)：`actions.variables` と `environments[].variables` の名前と値の規則
- [Create or update an environment](https://docs.github.com/en/rest/deployments/environments?apiVersion=2026-03-10#create-or-update-an-environment)：`environments` の値の意味
- [Create a deployment branch policy](https://docs.github.com/en/rest/deployments/branch-policies?apiVersion=2026-03-10#create-a-deployment-branch-policy)：`deployment_branch_policy.patterns` の要素の `name` と `type`
- [Enable vulnerability alerts](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#enable-vulnerability-alerts)：`security.dependabot_alerts` に当たる操作。キーは機能名の「Dependabot alerts」から取っており、API の名前（`vulnerability-alerts`）とは違う
- [Enable Dependabot security updates](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#enable-dependabot-security-updates)：`security.dependabot_security_updates` に当たる操作
- [Enable private vulnerability reporting for a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#enable-private-vulnerability-reporting-for-a-repository)：`security.private_vulnerability_reporting` に当たる操作
- [Update a code scanning default setup configuration](https://docs.github.com/en/rest/code-scanning/code-scanning?apiVersion=2026-03-10#update-a-code-scanning-default-setup-configuration)：`security.code_scanning_default_setup` の4つのキーに当たる操作と、`languages` に書ける言語の名前
- [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset)：`rulesets` の値の意味
- [GitHub Rules API 仕様](../../research/rules.md)：ルールの設定画面の名前の出典（8.2節）
