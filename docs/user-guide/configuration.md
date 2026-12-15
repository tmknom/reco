# Configuration

reco は、リポジトリごとの設定値を書いた YAML の設定ファイルを読み、GitHub 上の設定と比べて、書いた値になるように設定を変えます。この文書は、設定ファイルの書き方を目的ごとに示します。書けるキーと値のすべては [Configuration Reference](configuration-reference.md) にあります。

## 設定ファイルの場所と構造

reco は、既定ではカレントディレクトリの `reco.yaml` を読みます。別の場所のファイルを使うときは、`reco plan --config path/to/file.yaml` のように指定します。

設定ファイルのルートには `repositories` だけを置き、その下にリポジトリごとに、`OWNER/REPO` の形の `name` と、管理したい設定を書きます。

```yaml
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true

  - name: example/project-b
    general:
      delete_branch_on_merge: false
    security:
      dependabot_alerts: true
```

設定は、次の5つのキーに分けて書きます。リポジトリごとに、管理する設定を別々に選べます。

| キー | 書く設定 |
|---|---|
| `general` | マージの方法、リポジトリの説明や Topics、Issues などの機能、デフォルトブランチ |
| `actions` | GitHub Actions の実行許可、ワークフローの権限、変数 |
| `environments` | デプロイ先の Environment と、その保護ルールや変数 |
| `security` | Dependabot、Secret scanning、CodeQL の Default setup |
| `rulesets` | ブランチかタグを保護する Ruleset |

## どの設定にも共通する決まり

reco が変えるのは、設定ファイルに値を書いた設定だけです。書いていない設定は、今の値のまま残ります。 **設定ファイルから行を消しても、GitHub 上の値は元に戻りません** 。値を変えたいときは、消すのではなく、設定したい値を書きます。

一覧には、要素を消したときの扱いが違う2種類があります。どちらの一覧かは、[Configuration Reference](configuration-reference.md) の表が示します。

| 一覧 | 当てはまるもの | 一覧から要素を消したとき |
|---|---|---|
| **名前ごとの一覧** | Environment、変数、Ruleset | GitHub 上に残る。消すには、要素に `state: absent` を書く |
| **全体の一覧** | Topics、Environment の担当者、Ruleset のルールなど | 書いた一覧が GitHub 上の一覧の全体になるため、`apply` で GitHub 上からもなくなる |

今の値は、`reco show --repo OWNER/REPO` で確かめられます。表示は設定ファイルと同じ構造なので、管理したい設定の行をそのまま書き写せます。

書き方に誤りがあれば、reco は GitHub にアクセスする前に、誤りの箇所と理由を示して終了します。書き方が正しくても、リポジトリの今の状態では適用できない設定があれば、`plan` が理由と直し方を示します（[Troubleshooting](troubleshooting.md#plan-cannot-be-applied-と表示された)）。書いた設定と一緒に GitHub が変えるほかの設定も、`plan` が `Side effect:` の行で示します。組み合わせの決まりを先に覚える必要はなく、書いて `plan` を実行すれば確かめられます。

## エディターで補完と誤りの指摘を使う

設定ファイルの先頭に次のコメントを書くと、YAML Language Server を使うエディター（Visual Studio Code の YAML 拡張など）が、キーを補完し、キーの説明を表示し、キーの綴りや値の型の誤りを指摘します。reco はこの行を読み飛ばします。

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/tmknom/reco/vX.Y.Z/docs/spec/configuration.schema.json
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true
```

`vX.Y.Z` は、使っている reco のバージョンに書き換えます。`reco --version` が `1.2.3` と表示するなら `v1.2.3` です。バージョンが reco より古いと、エディターは新しいキーを誤りと示し、新しいと、reco が受け付けないキーを補完に出すため、reco を更新したらこの行も書き換えます。

JetBrains の IDE では、同じ URL を `# $schema: <URL>` の形で書きます。

エディターに指摘が出なくても、reco が拒否する書き方があります。`state: absent` を書いた要素にほかのキーを書く、一つの Ruleset に同じ `type` のルールを二つ書く、といった誤りは、`reco plan` が箇所と理由を示します。

## 目的から書き方を探す

| やりたいこと | 書くキー |
|---|---|
| [マージの方法を絞る](#マージの方法を絞る) | `general.allow_squash_merge` など |
| [マージ時のコミットメッセージを決める](#マージ時のコミットメッセージを決める) | `general.squash_merge_commit`、`general.merge_commit` |
| [マージ後のブランチの削除と自動マージ](#マージ後のブランチの削除と自動マージ) | `general.delete_branch_on_merge`、`general.allow_auto_merge` |
| [デフォルトブランチを変える](#デフォルトブランチを変える) | `general.default_branch` |
| [説明、Homepage、Topics を書く](#説明homepagetopics-を書く) | `general.description`、`general.homepage`、`general.topics` |
| [使わない機能を無効にする](#使わない機能を無効にする) | `general.has_issues` など |
| [実行できる Actions を限る](#実行できる-actions-を限る) | `actions.permissions` |
| [`GITHUB_TOKEN` の権限を読み取りに限る](#github_token-の権限を読み取りに限る) | `actions.workflow_permissions` |
| [Fork からの Pull Request のワークフローを制限する](#fork-からの-pull-request-のワークフローを制限する) | `actions.fork_pr_contributor_approval`、`actions.fork_pr_workflows_private_repos` |
| [Artifact と Log の保持期間を決める](#artifact-と-log-の保持期間を決める) | `actions.artifact_and_log_retention` |
| [ワークフローから読む変数を管理する](#ワークフローから読む変数を管理する) | `actions.variables` |
| [OIDC トークンの subject の形を変える](#oidc-トークンの-subject-の形を変える) | `actions.oidc_subject` |
| [Environment を作り、デプロイできるブランチを限る](#environment-を作りデプロイできるブランチを限る) | `environments[].deployment_branch_policy` |
| [デプロイに承認を求める](#デプロイに承認を求める) | `environments[].reviewers` など |
| [Environment ごとに変数を持たせる](#environment-ごとに変数を持たせる) | `environments[].variables` |
| [Environment を消す](#environment-を消す) | `environments[].state` |
| [依存関係の脆弱性を知らせ、修正の Pull Request を作らせる](#依存関係の脆弱性を知らせ修正の-pull-request-を作らせる) | `security.dependabot_alerts`、`security.dependabot_security_updates` |
| [シークレットの push を防ぐ](#シークレットの-push-を防ぐ) | `security.secret_scanning`、`security.secret_scanning_push_protection` |
| [脆弱性の報告を非公開で受け付ける](#脆弱性の報告を非公開で受け付ける) | `security.private_vulnerability_reporting` |
| [CodeQL でコードを解析する](#codeql-でコードを解析する) | `security.code_scanning_default_setup` |
| [デフォルトブランチを保護する](#デフォルトブランチを保護する) | `rulesets` |
| [リリースのタグを保護する](#リリースのタグを保護する) | `rulesets` |
| [すでにある Ruleset を管理に加える](#すでにある-ruleset-を管理に加える) | `rulesets` |
| [Ruleset を消す](#ruleset-を消す) | `rulesets[].state` |

ここにない設定のキーは、[Configuration Reference](configuration-reference.md) から探します。以下の例は、リポジトリの要素の中だけを示します。実際の設定ファイルでは、`repositories` の下の `- name: OWNER/REPO` に続けて書きます。

## Pull Request とマージ

`general` に書きます。キーの一覧は [Configuration Reference の `general`](configuration-reference.md#general) にあります。

### マージの方法を絞る

Pull Request をマージできる方法を、squash merge、merge commit、rebase merge のそれぞれについて決めます。次は、squash merge だけを許可する例です。

```yaml
    general:
      allow_squash_merge: true
      allow_merge_commit: false
      allow_rebase_merge: false
```

GitHub は3つをすべて無効にすることを受け付けないため、少なくとも一つは `true` にします。

### マージ時のコミットメッセージを決める

squash merge と merge commit でマージするときに、GitHub が最初に入れておくコミットメッセージの形を、タイトル（`title`）と本文（`message`）の組で書きます。次は、squash merge のコミットメッセージを Pull Request のタイトルと本文にする例です。

```yaml
    general:
      allow_squash_merge: true
      squash_merge_commit:
        title: PR_TITLE
        message: PR_BODY
```

merge commit の形は `merge_commit` に同じ形で書きます。書ける値の組み合わせは [Configuration Reference](configuration-reference.md#squash_merge_commit-と-merge_commit) にあります。

### マージ後のブランチの削除と自動マージ

```yaml
    general:
      delete_branch_on_merge: true
      allow_auto_merge: true
      allow_update_branch: true
```

`delete_branch_on_merge` はマージしたあとの head ブランチを自動で削除し、`allow_auto_merge` は Pull Request の自動マージを許可します。`allow_update_branch` は、base ブランチより遅れた Pull Request にブランチの更新を提案します。

### デフォルトブランチを変える

```yaml
    general:
      default_branch: main
```

reco はブランチを作りません。書いた名前のブランチを、先に GitHub へ push しておきます。

デフォルトブランチを変えると、新しい Pull Request の宛先や、スケジュールで起動するワークフローが動くブランチも変わります。`plan` は、この変更に `Note:` の行を付けて知らせます。

## リポジトリの紹介と機能

`general` に書きます。キーの一覧は [Configuration Reference の `general`](configuration-reference.md#general) にあります。

### 説明、Homepage、Topics を書く

```yaml
    general:
      description: "Declare GitHub repository settings in YAML"
      homepage: "https://example.com/project-a"
      topics:
        - cli
        - github
```

説明や Homepage をなくすときは `""`、Topics をすべて外すときは `topics: []` と書きます。`topics` は全体の一覧で、GitHub 上にあって書いていない名前は `apply` で外れます。

> [!WARNING]
> GitHub の仕様上、Topics の名前は、非公開リポジトリに付けたものでも公開されます。非公開にしておきたい情報を名前にしないでください。

### 使わない機能を無効にする

```yaml
    general:
      has_issues: true
      has_projects: false
      has_wiki: false
```

`false` にした機能は、GitHub の画面から使えなくなります。Issues と Wiki は、無効にしても既存の Issue とページが消えず、`true` に戻すとまた使えます。

## GitHub Actions

`actions` に書きます。キーの一覧は [Configuration Reference の `actions`](configuration-reference.md#actions) にあります。

### 実行できる Actions を限る

次は、GitHub が作った Actions と、個別に挙げた Actions だけを許可し、コミット SHA への固定を必須にする例です。

```yaml
    actions:
      permissions:
        allowed_actions: selected
        selected_actions:
          github_owned_allowed: true
          verified_allowed: false
          patterns_allowed:
            - "example/deploy-action@*"
        sha_pinning_required: true
```

`allowed_actions` は、`all`（すべて）、`local_only`（ローカルのものだけ）、`selected`（選んだものだけ）から選びます。`selected_actions` は `selected` のときだけ書き、3つのキーをすべて書きます。

GitHub Actions そのものを無効にするときは、`permissions` に `enabled: false` だけを書きます。

```yaml
    actions:
      permissions:
        enabled: false
```

### `GITHUB_TOKEN` の権限を読み取りに限る

```yaml
    actions:
      workflow_permissions:
        default_workflow_permissions: read
        can_approve_pull_request_reviews: false
```

`default_workflow_permissions` はワークフローの `GITHUB_TOKEN` のデフォルト権限、`can_approve_pull_request_reviews` は GitHub Actions に Pull Request の作成と承認を許すかです。

### Fork からの Pull Request のワークフローを制限する

書くキーは、リポジトリの公開範囲で違います。公開リポジトリでは、実行に承認が要るユーザーの範囲を書きます。

```yaml
    actions:
      fork_pr_contributor_approval:
        approval_policy: all_external_contributors
```

非公開リポジトリでは、実行するか、何を渡すか、承認を求めるかの4つを、すべて書きます。

```yaml
    actions:
      fork_pr_workflows_private_repos:
        run_workflows_from_fork_pull_requests: true
        send_write_tokens_to_workflows: false
        send_secrets_and_variables: false
        require_approval_for_fork_pr_workflows: true
```

### Artifact と Log の保持期間を決める

```yaml
    actions:
      artifact_and_log_retention:
        days: 30
```

設定できる日数の上限はリポジトリごとに違い、`reco show` が `days` の行末に示します。日数を短くしても、新しい日数が適用されるのは、変更のあとに作られる Artifact や Log だけです。

### ワークフローから読む変数を管理する

ワークフローから `vars.<名前>` で読む Repository Variables を、名前ごとに並べます。

```yaml
    actions:
      variables:
        - name: GO_VERSION
          value: "1.27"
        - name: DEPLOY_REGION
          value: ap-northeast-1
        - name: LEGACY_FLAG
          state: absent
```

名前は英大文字、数字、`_` で書きます。`1.27` や `true` のように数値、真偽値、日付に見える値は、引用符で囲みます。

変数を消すには、行を消すのではなく、`value` の代わりに `state: absent` を書きます。行を消しただけでは、GitHub 上の変数は残ります。

値は `show` と `plan` の表示にそのまま出ます。トークンやパスワードのような秘密情報は、Variables ではなく Secrets に入れます。

### OIDC トークンの subject の形を変える

ワークフローが外部のクラウドなどへ認証するときに示す OIDC トークンの subject（`sub`）を、既定の形から変えます。

```yaml
    actions:
      oidc_subject:
        use_default: false
        include_claim_keys:
          - repo
          - context
```

`include_claim_keys` は書いた順が意味を持ちます。書けるのは GitHub が受け付ける key だけで、受け付けられることを確かめた key の一覧は [Configuration Reference](configuration-reference.md#書ける-key) にあります。既定の形に戻すときは、`use_default: true` と書き、`include_claim_keys` を外します。

> [!WARNING]
> subject の形を変えると、今の subject に合わせて設定した外部の信頼の条件と一致しなくなり、ワークフローが認証できなくなることがあります。先に外部の信頼の条件を直してから `apply` してください。

## デプロイ先の Environment

`environments` に、Environment を名前ごとに並べます。キーの一覧は [Configuration Reference の `environments`](configuration-reference.md#environments) にあります。

### Environment を作り、デプロイできるブランチを限る

書いた名前の Environment が GitHub 上になければ、reco が作成します。次は、`production` へのデプロイを保護ルールのあるブランチに、`staging` へのデプロイを `main` ブランチと `v` で始まるタグに限る例です。

```yaml
    environments:
      - name: production
        deployment_branch_policy:
          mode: protected_branches
      - name: staging
        deployment_branch_policy:
          mode: selected
          patterns:
            - type: branch
              name: "main"
            - type: tag
              name: "v*"
```

`mode` は、`all`（制限なし）、`protected_branches`（保護ルールのあるブランチだけ）、`selected`（`patterns` に一致するブランチとタグだけ）から選びます。`patterns` は全体の一覧です。`*` で始まる名前は引用符で囲まないと読めないため、パターンの名前は引用符で囲んで書きます。

GitHub の仕様上、保護ルールのあるブランチが一つもないリポジトリでは、`protected_branches` でもすべてのブランチからデプロイできます。

### デプロイに承認を求める

その Environment を使うデプロイジョブの実行に、担当者の承認を求めます。

```yaml
    environments:
      - name: production
        reviewers:
          - type: User
            id: 583231
          - type: User
            id: 1234567
        prevent_self_review: true
        wait_timer: 30
        can_admins_bypass: false
```

`reviewers` は全体の一覧で、担当者のうち1人が承認すればデプロイジョブは進みます。`id` には、login ではなく数値の ID を書きます。いまの担当者の ID は `reco show` の表示から書き写せ、まだ担当者でない人の ID は `gh api users/<login> --jq .id` で調べられます。

ほかの3つのキーは、必要なものだけを書きます。

- **`prevent_self_review`**：デプロイジョブを起動した人が、自分のジョブを承認できないようにする。担当者が1人だけのときに `true` にすると、その人が起動したジョブを承認できる人がいなくなる
- **`wait_timer`**：デプロイジョブを実行するまで待たせる時間を、分で書く
- **`can_admins_bypass`**：`false` にすると、管理者もこれらの保護ルールを迂回できなくなる

GitHub の仕様上、GitHub Free、Pro、Team のアカウントが所有する非公開リポジトリでは、担当者の承認と待機時間を設定できません。

### Environment ごとに変数を持たせる

その Environment を使うジョブから `vars.<名前>` で読む Environment Variables を、Environment ごとに並べます。

```yaml
    environments:
      - name: production
        variables:
          - name: REGION
            value: ap-northeast-1
      - name: staging
        variables:
          - name: REGION
            value: us-west-2
```

書き方と消し方は、[Repository Variables](#ワークフローから読む変数を管理する) と同じです。

### Environment を消す

要素を消しただけでは、GitHub 上の Environment は残ります。消すには、`name` と `state: absent` だけを書きます。

```yaml
    environments:
      - name: legacy
        state: absent
```

> [!WARNING]
> GitHub は、Environment と一緒に、その Environment の変数と Secret も消します。`plan` が、消える変数の名前と値、Secret の名前を `Side effect:` の行で示します。Secret の値は、消えたあとは取り戻せません。

消す前に、その Environment を参照するワークフローを直します（[Operations](operations.md#管理をやめる)）。

## セキュリティ

`security` に書きます。キーの一覧は [Configuration Reference の `security`](configuration-reference.md#security) にあります。Dependabot の2つのキーのほかは、公開リポジトリにだけ書けます。

### 依存関係の脆弱性を知らせ、修正の Pull Request を作らせる

```yaml
    security:
      dependabot_alerts: true
      dependabot_security_updates: true
```

Dependabot security updates は Dependabot alerts が有効なリポジトリでだけ有効にできるため、2つを一緒に書きます。

### シークレットの push を防ぐ

```yaml
    security:
      secret_scanning: true
      secret_scanning_push_protection: true
```

`secret_scanning` は push されたシークレットを検出し、`secret_scanning_push_protection` はシークレットを含む push を拒否します。push protection は Secret scanning が有効なリポジトリでだけ有効にできるため、2つを一緒に書きます。

### 脆弱性の報告を非公開で受け付ける

```yaml
    security:
      private_vulnerability_reporting: true
```

### CodeQL でコードを解析する

GitHub が構成を決める CodeQL の Code scanning（Default setup）を構成します。

```yaml
    security:
      code_scanning_default_setup:
        state: configured
```

`state: configured` だけを書くと、解析する言語などは GitHub が選びます。自分で決めるときは、`languages`、`query_suite`、`threat_model` を書き足します。

```yaml
    security:
      code_scanning_default_setup:
        state: configured
        languages: ["actions", "go"]
        query_suite: extended
```

`languages` は全体の一覧で、書かなかった言語は解析しなくなります。GitHub Actions が無効のリポジトリでは構成できません。未構成から `languages` を書いて構成する `apply` と、言語を足すか `query_suite`、`threat_model` を変える `apply` は、GitHub が構成を検証するあいだ、1〜2分ほどかかります。

Default setup を構成すると、GitHub は、自分で用意したワークフローなど（Advanced setup）からアップロードされる CodeQL の解析結果を処理しなくなります。Advanced setup で CodeQL を使っているリポジトリでは、構成する前に GitHub の設定画面で確かめます。

## ブランチとタグの保護

`rulesets` に、ブランチかタグへの操作を制限する Ruleset を、名前ごとに並べます。キーの一覧は [Configuration Reference の `rulesets`](configuration-reference.md#rulesets) にあります。Ruleset は公開リポジトリにだけ書けます。

**Ruleset は、書いた内容がその Ruleset の全体になります** 。GitHub 上の Ruleset にあって設定ファイルにないルールや迂回できる主体は、`apply` でなくなります。reco は書き忘れを既定値で補わないため、Ruleset のキーとルールのパラメータは、Configuration Reference の表で必須としたものをすべて書きます。

### デフォルトブランチを保護する

次は、デフォルトブランチへの変更に、1件の承認を得た Pull Request と `test` のチェックの成功を必須にし、ブランチの削除と Force push を止める例です。

```yaml
    rulesets:
      - name: protect-default-branch
        target: branch
        enforcement: active
        conditions:
          ref_name:
            include: ["~DEFAULT_BRANCH"]
            exclude: []
        bypass_actors: []
        rules:
          - type: pull_request
            parameters:
              required_approving_review_count: 1
              dismiss_stale_reviews_on_push: true
              require_code_owner_review: false
              require_last_push_approval: false
              required_review_thread_resolution: true
              allowed_merge_methods: [squash]
              require_extra_approval_for_unattributed_changes: false
          - type: required_status_checks
            parameters:
              required_status_checks:
                - context: "test"
              strict_required_status_checks_policy: true
              do_not_enforce_on_create: false
          - type: deletion
          - type: non_fast_forward
```

この例から、自分のリポジトリに合わせて直すのは次の点です。

- **対象のブランチ**：`include` に書く。`~DEFAULT_BRANCH` はデフォルトブランチ、`~ALL` はすべてのブランチで、個別のブランチは `refs/heads/release/*` のように `refs/heads/` から書く
- **ルール**：要らないルールは要素ごと外し、ほかのルールは [Configuration Reference の `rules`](configuration-reference.md#rulesetsrules) から選んで足す
- **チェックの名前**：`context` に、そのブランチへの Pull Request で実際に実行されたチェックの名前を書き写す
- **マージの方法**：`allowed_merge_methods` を、`general` で有効にしているマージの方法に合わせる

> [!WARNING]
> reco は、書いた名前のチェックが実際に実行されるかと、許可したマージの方法が `general` で有効かを確かめません。実行されないチェックを必須にすると、対象のブランチへの Pull Request をマージできなくなります。`general` で無効にしたマージの方法だけを許可した場合も、マージできないことがあります。

### リリースのタグを保護する

タグの Ruleset は `target: tag` と書き、パターンを `refs/tags/` から書きます。次は、`v` で始まるタグを対象に、`deletion` と `non_fast_forward` のルールを課す例です。

```yaml
    rulesets:
      - name: protect-release-tags
        target: tag
        enforcement: active
        conditions:
          ref_name:
            include: ["refs/tags/v*"]
            exclude: []
        bypass_actors: []
        rules:
          - type: deletion
          - type: non_fast_forward
```

### すでにある Ruleset を管理に加える

GitHub 上にある Ruleset は、`reco show` の `rulesets` の表示から、その Ruleset の要素を設定ファイルに書き写します。表示は設定ファイルと同じキーと値なので、書き写したあとの `plan` は、その Ruleset に差分を示しません。ただし、表示に `unavailable` のコメントが付いた Ruleset と、`enforcement: evaluate` のように設定ファイルに書けない値を持つ Ruleset は、そのままでは取り込めません。

### Ruleset を消す

要素を消しただけでは、GitHub 上の Ruleset は残ります。消すには、`name` と `state: absent` だけを書きます。

```yaml
    rulesets:
      - name: legacy
        state: absent
```

## よくある書き方の誤り

設定ファイルに誤りがあると、reco は GitHub にアクセスする前に、誤りの箇所（行と列）と理由を示して終了します。出会いやすい誤りは次のとおりです。

| 誤り | 例 | 直し方 |
|---|---|---|
| 真偽値を引用符で囲む | `allow_auto_merge: "true"` | 引用符なしで `true` と書く |
| 文字列の値が数値や真偽値に見える | `value: 1.27`、`topics: [2026]` | `"1.27"`、`"2026"` のように引用符で囲む |
| `:` や `#` を含む値を引用符で囲まない | `description: reco: a CLI` | `"reco: a CLI"` のように引用符で囲む |
| `*` で始まる値を引用符で囲まない | `name: *-release` | `"*-release"` のように引用符で囲む |
| 組で書くキーの一部を書き忘れる | `selected_actions` に `patterns_allowed` がない | エラーが示す足りないキーを書き足す |
| 一覧を空にするつもりでキーを空にする | `topics:`、`description:` | `topics: []`、`description: ""` と書く |
| YAML のアンカー（`&`）、エイリアス（`*`）、マージキー（`<<`）を使う | `general: *defaults` | reco はサポートしていないため、リポジトリごとに値を書く |

## References

- [YAML 設定仕様](../spec/configuration.md)：キーと値、組み合わせの規則、一覧の読み方（2.1節）、Environment の `state: absent` と一緒に書けないキー（11.6節）、Ruleset のパラメータを省略できないこと（13.5節）
- [設定ファイルの JSON Schema](../spec/configuration.schema.json)：エディターが読む、キー、型、選べる値の定義
- [設定ファイルのインターフェイス設計方針](../contributing/configuration-policy.md)：設定ファイルの JSON Schema の配布の方法と、Schema が表す規則と表さない規則（9章）
- [YAML Language Server](https://github.com/redhat-developer/yaml-language-server)：先頭のコメントでの Schema の指定
- [設定ごとの設計](../design/settings/README.md)：適用できない条件、書いた設定と一緒に変わる設定、`plan` が `Note:` を付ける変更
- [GitHub API 仕様](../research/README.md)：公開範囲ごとに使える設定、Topics の名前が公開されること、非公開リポジトリで担当者の承認と待機時間を設定できる料金プラン、Environment の削除で変数と Secret も消えること、Ruleset が受け付けるルールと対象
