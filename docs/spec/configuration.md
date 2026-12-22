# YAML 設定仕様

## 1. 目的と基本構造

本ドキュメントは、reco が受け付ける YAML 設定宣言の構造、型、許容値、組み合わせ、管理範囲の解釈、入力検証を定めます。利用者はリポジトリごとに管理する設定と期待状態を明示します。定めるのは、設定ファイルだけを読んで決まることです。入力検証は GitHub を観測しないため、リポジトリの状態を観測したあとに決まる判断（どの宣言が適用不能になるか、どの副作用を伴うかなど）は [設定ごとの設計](../design/settings/README.md) が定めます。キーと値の名前を決める基準は [設定ファイルのインターフェイス設計方針](../contributing/configuration-policy.md) が定めます。

```yaml
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true
      allow_auto_merge: true
      squash_merge_commit:
        title: PR_TITLE
        message: PR_BODY
    actions:
      permissions:
        allowed_actions: selected
        selected_actions:
          github_owned_allowed: true
          verified_allowed: true
          patterns_allowed: []
      workflow_permissions:
        default_workflow_permissions: read
        can_approve_pull_request_reviews: false
      fork_pr_contributor_approval:
        approval_policy: first_time_contributors
      artifact_and_log_retention:
        days: 30
      oidc_subject:
        use_default: false
        include_claim_keys:
          - repo
          - context
      variables:
        - name: GO_VERSION
          value: "1.27"
    environments:
      - name: production
        deployment_branch_policy:
          mode: protected_branches
        reviewers:
          - type: User
            id: 1234567
        prevent_self_review: true
        wait_timer: 30
        can_admins_bypass: false
        variables:
          - name: REGION
            value: ap-northeast-1
      - name: staging
    security:
      dependabot_alerts: true
      dependabot_security_updates: true
      secret_scanning: true
      secret_scanning_push_protection: true
      private_vulnerability_reporting: true
      code_scanning_default_setup:
        state: configured
        languages: ["actions", "go"]
        query_suite: extended
        threat_model: remote
    rulesets:
      - name: protect-default-branch
        target: branch
        enforcement: active
        conditions:
          ref_name:
            include: ["~DEFAULT_BRANCH"]
            exclude: []
        bypass_actors:
          - actor_type: RepositoryRole
            actor_id: 5
            bypass_mode: always
        rules:
          - type: pull_request
            parameters:
              required_approving_review_count: 0
              dismiss_stale_reviews_on_push: false
              require_code_owner_review: false
              require_last_push_approval: false
              required_review_thread_resolution: false
              allowed_merge_methods: [merge, squash, rebase]
              require_extra_approval_for_unattributed_changes: true
          - type: deletion

  - name: example/project-b
    general:
      delete_branch_on_merge: true
    actions:
      access:
        access_level: none
```

| 要素 | 型 | 条件 |
|---|---|---|
| ルート | マッピング | `repositories` だけを持つ |
| `repositories` | シーケンス | 1件以上のリポジトリごとの宣言を含む |
| `repositories[]` | マッピング | `name` と、少なくとも一つの管理設定を含む `general`、`actions`、`environments`、`security`、`rulesets` のいずれかを持つ |
| `repositories[].name` | 文字列 | 必須。空でない `OWNER/REPO` 形式 |
| `general`、`squash_merge_commit`、`merge_commit`、`actions`、`permissions`、`selected_actions`、`workflow_permissions`、`access`、`fork_pr_contributor_approval`、`fork_pr_workflows_private_repos`、`artifact_and_log_retention`、`oidc_subject`、`security`、`code_scanning_default_setup` | マッピング | 使用する場合は、その階層で定義された設定または子のマッピングを一つ以上含む。`actions` は `permissions`、`workflow_permissions`、`access`、`fork_pr_contributor_approval`、`fork_pr_workflows_private_repos`、`artifact_and_log_retention`、`oidc_subject`、`variables` のうち一つ以上を含めばよい |
| `variables`（`actions` 配下） | シーケンス | 使用する場合は、1件以上の変数の宣言を含む（10章） |
| `environments` | シーケンス | 使用する場合は、1件以上の Environment の宣言を含む（11章） |
| `reviewers`（`environments[]` 配下） | シーケンス | 0件以上6件以下の担当者の宣言を含む（11.3節） |
| `variables`（`environments[]` 配下） | シーケンス | 使用する場合は、1件以上の変数の宣言を含む（11.4節） |
| `rulesets` | シーケンス | 使用する場合は、1件以上の Ruleset の宣言を含む（13章） |

定義していないフィールドは、どの階層でも受け付けません。どの位置でも、`null` を指定して省略を表現することはできません。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |

## 2. 管理範囲と期待状態

**設定の省略は管理対象外を意味します。** 省略した値を `false`、空配列、GitHub の既定値、設定の無効化などへ暗黙に補完しません。管理範囲はリポジトリごとに、期待状態が明示された管理設定から導出します。ただし、設定間の組み合わせが必須となる場合は、省略したままでは入力として成立しません。

```yaml
repositories:
  - name: example/project-a
    general:
      allow_auto_merge: false
```

この例で管理するのは `general.allow_auto_merge` だけです。`false` も明示された期待値です。宣言していない `general.delete_branch_on_merge` は管理範囲外です。宣言した設定の現在値が期待値と一致していても管理範囲には含まれますが、更新は不要です。

設定の一部は、意味を確定するために複数の値を一体として宣言します。この場合、個々の値を独立した管理の単位にはせず、一つの設定グループとして扱います。どの値を組み合わせるかは、設定ごとの章で定めます。設定グループの項目のうち、省略できると章が定めた項目を省略した場合、その項目は管理範囲外です。

入力検証は、宣言だけから決まる誤りを拒否します。入力として有効な宣言でも、リポジトリの状態（公開範囲や、ほかの設定の現在値など）によっては適用できないことがあります。これは観測のあとに適用可能性として判断し、どの宣言がどの状態で適用不能になるかは [設定ごとの設計](../design/settings/README.md) の各文書の「適用可能性と副作用」が定めます。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-006` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |

### 2.1 リポジトリリソースの宣言

Environment、Variable、Ruleset のように、一つのリポジトリに名前の違うものが複数あり得るリポジトリリソースは、名前ごとに宣言します。規則は次のとおりです。

- **書いた名前だけを管理する**：宣言に書かなかった名前のリポジトリリソースは管理範囲外であり、reco は作成も変更も削除もしない
- **書いたリポジトリリソースが存在しなければ作成する**：宣言は、その名前のリポジトリリソースが存在することを期待状態に含む。含まない宣言の形がある場合は、その章で定める
- **名前を消しても削除しない**：設定宣言から名前を消すことは省略であり、削除の宣言ではない。削除するのは、その名前について存在しないことを明示的に宣言した場合に限る。存在しないことを宣言できるリポジトリリソースと書き方は、その章で定める
- **同じ名前を二度書けない**：同じリポジトリの中で、同一とみなされる名前の宣言が複数あれば、入力不正として拒否する。名前が同じかどうかの判定は、リポジトリリソースの種類ごとにその章で定める

要素の一覧を値とする設定（`patterns_allowed`、`deployment_branch_policy.patterns` など）は、リポジトリリソースと読み方が違います。宣言した一覧が期待値の全体であり、GitHub 上の一覧にあって宣言にない要素は、適用するとなくなります。たとえば GitHub 上の一覧が `main` と `feature/*` で、宣言が `main` と `release/*` なら、適用後の一覧は `main` と `release/*` です。どちらの読み方をするかは、設定ごとにその章で定めます。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |

## 3. General

| YAML パス（リポジトリ配下） | 型 | 許容値 | 意味 | 管理の単位 |
|---|---|---|---|---|
| `general.delete_branch_on_merge` | 真偽値 | `true` / `false` | Pull Request のマージ後に head branch を自動削除する設定 | 独立 |
| `general.allow_auto_merge` | 真偽値 | `true` / `false` | Pull Request の Auto-merge を許可する設定 | 独立 |
| `general.allow_squash_merge` | 真偽値 | `true` / `false` | Pull Request の squash merge を許可する設定 | 独立 |
| `general.allow_merge_commit` | 真偽値 | `true` / `false` | Pull Request を merge commit でマージすることを許可する設定 | 独立 |
| `general.allow_rebase_merge` | 真偽値 | `true` / `false` | Pull Request の rebase merge を許可する設定 | 独立 |
| `general.allow_update_branch` | 真偽値 | `true` / `false` | base branch より遅れた head branch の更新を、Pull Request で常に提案する設定 | 独立 |
| `general.squash_merge_commit.title` | 文字列 | `PR_TITLE` / `COMMIT_OR_PR_TITLE`。必須 | squash merge のコミットメッセージの既定のタイトル | squash merge のマージメッセージ（設定グループ） |
| `general.squash_merge_commit.message` | 文字列 | `PR_BODY` / `COMMIT_MESSAGES` / `BLANK`。必須 | squash merge のコミットメッセージの既定の本文 | squash merge のマージメッセージ（設定グループ） |
| `general.merge_commit.title` | 文字列 | `PR_TITLE` / `MERGE_MESSAGE`。必須 | merge commit のコミットメッセージの既定のタイトル | merge commit のマージメッセージ（設定グループ） |
| `general.merge_commit.message` | 文字列 | `PR_BODY` / `PR_TITLE` / `BLANK`。必須 | merge commit のコミットメッセージの既定の本文 | merge commit のマージメッセージ（設定グループ） |
| `general.has_issues` | 真偽値 | `true` / `false` | リポジトリの Issues を有効にする設定 | 独立 |
| `general.has_projects` | 真偽値 | `true` / `false` | リポジトリの Projects を有効にする設定 | 独立 |
| `general.has_wiki` | 真偽値 | `true` / `false` | リポジトリの Wiki を有効にする設定 | 独立 |
| `general.web_commit_signoff_required` | 真偽値 | `true` / `false` | GitHub の Web 画面からのコミットに、作成者のサインオフを求める設定 | 独立 |
| `general.description` | 文字列 | 制御文字を含まない文字列。空白類だけの値は不可。`""` は未設定 | リポジトリの短い説明 | 独立 |
| `general.homepage` | 文字列 | UTF-8 で4バイトになる文字を含まない文字列。`""` は未設定 | リポジトリについての情報がある URL として GitHub が示す文字列 | 独立 |
| `general.topics` | 文字列のシーケンス | 小文字の英字か数字で始まり、小文字の英字、数字、ハイフンだけからなる50文字以下の名前の、重複のない20件以下の一覧。`[]` は Topics を持たない | リポジトリを分類する Topics の名前の集合 | 独立 |
| `general.is_template` | 真偽値 | `true` / `false` | リポジトリをテンプレートリポジトリとして利用できるようにする設定 | 独立 |
| `general.has_pull_requests` | 真偽値 | `true` / `false` | リポジトリの Pull Request を有効にする設定 | 独立 |
| `general.pull_request_creation_policy` | 文字列 | `all` / `collaborators_only` | Pull Request を作成できる人を、全員にするか共同作業者だけにするかの設定 | 独立 |
| `general.default_branch` | 文字列 | ブランチの名前。空文字列、`refs/heads/` で始まる名前、`.`、`..` は不可 | リポジトリのデフォルトブランチ | 独立 |

これらはリポジトリ単位の設定であり、変更しても個々の Pull Request のマージ、ブランチの更新、ブランチの直接削除は行いません。`allow_update_branch` は更新を提案するボタンを表示する設定で、reco も GitHub もブランチを自動では更新しません。

`allow_squash_merge`、`allow_merge_commit`、`allow_rebase_merge` の3つを **マージ方式** と呼びます。3つは独立した管理の単位で、一部だけを宣言できます。`allow_update_branch` はマージ方式に数えず、次の組み合わせの規則に関わりません。

| 宣言したマージ方式 | 判定 |
|---|---|
| 3つとも `false` | エラー |
| 1つ以上が `true` | 有効 |
| 一部を省略し、宣言したものがすべて `false` | 有効 |

3つとも `false` と宣言できないのは、GitHub が、3つのマージ方式をすべて無効にする更新を拒否し（[GitHub リポジトリ API 仕様](../research/repositories.md) 4章）、この状態を実現できないためです。この誤りは、`general` のほかのどの誤りよりも後に示します。一部を省略した宣言では、宣言していないマージ方式の値は宣言に含まれず、reco はそれを有効にしません。

`squash_merge_commit` と `merge_commit` は、squash merge と merge commit のそれぞれについて、コミットメッセージの既定のタイトルと本文を表します。この組を **マージメッセージ** と呼びます。どちらも `title` と `message` を一体で宣言する **一つの設定グループ** で、省略できる項目はありません。二つの設定グループは互いに独立で、片方だけを宣言できます。各値の意味は [GitHub リポジトリ API 仕様](../research/repositories.md) 4章のとおりです。rebase merge にはマージメッセージの設定がありません。

GitHub が更新で受け付けるタイトルと本文の組み合わせは、次の7つだけです（同 4章）。reco は、これ以外の組み合わせを入力不正として拒否します。

| 設定グループ | `title` | `message` |
|---|---|---|
| `squash_merge_commit` | `PR_TITLE` | `PR_BODY`、`BLANK`、`COMMIT_MESSAGES` |
| `squash_merge_commit` | `COMMIT_OR_PR_TITLE` | `COMMIT_MESSAGES` |
| `merge_commit` | `PR_TITLE` | `PR_BODY`、`BLANK` |
| `merge_commit` | `MERGE_MESSAGE` | `PR_TITLE` |

片方だけの宣言を受け付けないのは、GitHub が片方だけを送る更新を、保存されている値と同じ値でも拒否することがあるためです（同 4章）。受け付けない組み合わせを拒否するのは、承認のあとで GitHub が拒否する宣言を、入力の時点で止めるためです。設定グループの中の誤りは、キーの集合（欠けたキーと未知のキー）、`title` の値、`message` の値、組み合わせの順に、最初の一つを示します。`general` の中の誤りは、上の表の並びで最初の一つを示します。

マージメッセージは、対応するマージ方式（`squash_merge_commit` には `allow_squash_merge`、`merge_commit` には `allow_merge_commit`）の宣言によらず宣言でき、`allow_squash_merge: false` と `squash_merge_commit` も同時に宣言できます。

`has_issues`、`has_projects`、`has_wiki`、`web_commit_signoff_required` は、一部だけを宣言でき、マージ方式の組み合わせの規則にもマージメッセージにも関わりません。`web_commit_signoff_required` は、コミットの署名を求める設定とは別の設定です。`has_issues`、`has_projects`、`has_wiki` の `false` は機能を無効にする宣言で、reco は Issue、Project、Wiki のページを作成も削除もしません。

`description` と `homepage` は、それぞれ独立した管理の単位で、片方だけを宣言できます。値は YAML のエスケープ表現を解釈した後の文字列として扱い、トリミング、改行の正規化、Unicode の正規化をしません。GitHub 上の値とは文字列の完全一致で比べ、前後の空白だけが違う値も異なる値とします。GitHub は前後の空白も分解形の文字もそのまま保存するためです（[GitHub リポジトリ API 仕様](../research/repositories.md) 4章）。

- **値がないこと（未設定）は空文字列で宣言する**：`description: ""` と `homepage: ""` が、説明や Homepage を持たないことの宣言である。`null` と値なしは、14.1節のとおり拒否し、`""` を直し方として添える。GitHub は未設定の値を `null` で返すことも空文字列で返すこともあるが、どちらも `""` の宣言と一致する。GitHub のリポジトリのページでは、二つに違いがないためである（同 4章）
- **引用符のない数値、真偽値、日付は拒否する**：変数の `value` と同じく（10.2節）、引用符で囲んだ表記を直し方として添える
- **`description` は、制御文字を含む値と、空でなく空白類だけからなる値を拒否する**：制御文字は Unicode の一般カテゴリ Cc の文字（U+0000〜U+001F、U+007F〜U+009F）で、タブと改行を含む。空白類は Unicode の White_Space の性質を持つ文字である。GitHub は、ほかの文字と一緒に制御文字を含む説明の更新を拒否し、空白類だけの説明（タブや改行だけのものを含む）を未設定として保存する（同 4章）。空白類だけの説明を受け付けると、宣言と保存される値が食い違い、`apply` のたびに同じ変更予定が残る。GitHub の扱いを確かめたのは一部の文字だけだが（同 4章）、reco は Cc と White_Space の全体を拒否する。余分に拒否するのは説明に書く見込みのない文字で、受け付けた値を GitHub が拒否か正規化をすれば、承認のあとに失敗するか、`apply` のたびに失敗が残るためである。制御文字の誤りを、空白類だけの誤りより先に示す
- **`homepage` は、UTF-8 で4バイトになる文字（U+10000 以上。絵文字など）を含む値を拒否する**：GitHub がその更新を拒否するためである（同 4章）。URL の形は検証せず、空白と制御文字も受け付ける。GitHub はどれも送った値のまま保存するためである

値の長さは入力検証で確かめません。GitHub が351文字以上の説明と256文字以上の Homepage を拒否することは確かめていますが（同 4章）、公式資料が記載していない長さや件数の上限は確かめないという、変数の名前と値（10.1節、10.2節）や Ruleset の名前（13.1節）と同じ規則に従います。GitHub の上限は変わり得て、確かめた上限で拒否すると、上限が緩んだあとも GitHub が受け付ける値を reco が拒否し続けるためです。上限を超えた値は、`apply` の更新操作の失敗になり、GitHub 上の値は変わりません。

`topics` は値の一覧（2.1節）で、宣言した名前の一覧が適用後の Topics の全体になります。GitHub 上の Topics にあって宣言にない名前は、適用すると外れます。`[]` は Topics をすべて外す宣言で、`topics` の省略は管理範囲外です。一部の名前だけを宣言し、ほかの名前を残す書き方はありません。要素の順序に意味はなく、順序だけが違う宣言は同じ期待値です。GitHub は送った順を保たずに並べて返すためです（[GitHub リポジトリ API 仕様](../research/repositories.md) 9章）。

名前は、GitHub が拒否するか別の値に変えて保存する形を拒否します（同 9章）。受け付けるのは、公式資料が記載する名前の規則と件数の上限を満たす形です。

- **名前の形**：小文字の英字（`a`〜`z`）か数字で始まり、小文字の英字、数字、ハイフンだけからなる、1文字以上50文字以下の文字列である。末尾のハイフン、続くハイフン、数字だけの名前は受け付ける。GitHub は、51文字以上の名前、空白・`_`・`.`・ASCII 以外の文字を含む名前、先頭がハイフンの名前、空文字列を拒否する
- **大文字は拒否し、小文字の綴りを示す**：GitHub は大文字を小文字にして保存し、大文字の宣言は保存される名前と一致しないためである。大文字を小文字にしても名前の形に合わなければ、名前の形の誤りを示す
- **重複は拒否する**：GitHub は重複した名前を1件にまとめて保存するため、受け付けても宣言と保存される一覧の件数が一致しない。名前の比べ方は綴りの完全一致で、大文字は前の規則で先に拒否する
- **件数は20件以下**：GitHub は20件を超える要求を拒否する
- **文字列でないスカラー（引用符のない数値、真偽値、日付など）は拒否し、引用符で囲んだ表記を示す**：数字だけの名前は、YAML で数値になるためである。引用符で囲んでも名前の形に合わない値（小数など）には、直し方を添えない

誤りは要素ごとに、文字列であること、名前の形、大文字、重複の順に示し、件数の誤りは要素の誤りのあとに示します。名前の50文字と20件の上限は、ほかの値と違い入力検証で確かめます。公式資料が記載している上限で、上の長さの規則の理由に当たらないためです。

`is_template` は、ほかの General の設定に関わらない独立した管理の単位です。`true` はリポジトリをテンプレートにする宣言で、reco はテンプレートからリポジトリを作りません。公式資料は、テンプレートリポジトリが Git LFS に格納したファイルを含められないと記載していますが（[GitHub リポジトリ API 仕様](../research/repositories.md) 4章）、reco は Git LFS の利用の有無を確かめず、宣言を受け付けます。

`has_pull_requests` と `pull_request_creation_policy` は、それぞれ独立した管理の単位で、片方だけを宣言できます。`has_pull_requests: false` と `pull_request_creation_policy` も同時に宣言できます。GitHub は、Pull Request が無効のあいだも作成制限の更新を受け付けて保持し、有効に戻したあとも残すためです（[GitHub リポジトリ API 仕様](../research/repositories.md) 4章）。`has_pull_requests: false` は Pull Request を無効にする宣言で、reco は既存の Pull Request を閉じることも削除することもしません。`pull_request_creation_policy` は、表の許容値のほかの値を拒否します。GitHub が定義にない値の更新を拒否するためです（同 4章）。

`default_branch` は、ほかの General の設定に関わらない独立した管理の単位です。値はブランチの名前で、GitHub 上の値とは大文字小文字を区別した文字列の完全一致で比べます。GitHub は大文字小文字だけが違う名前を別のブランチとして扱うためです（[GitHub ブランチ API 仕様](../research/branches.md) 1章）。reco はブランチを作らず、削除も名前の変更もしません。

入力検証で拒否するのは、次の形だけです。Git の ref の名前の規則を reco は確かめません。

- **空文字列**：GitHub が更新を拒否する（[GitHub リポジトリ API 仕様](../research/repositories.md) 10章）
- **`refs/heads/` で始まる名前**：GitHub が更新を拒否する（同 10章）。接頭辞を除いた名前が空でなければ、その名前を直し方として添える
- **`.` と `..`**：reco はブランチの存在を、名前を一つのパスの要素にした取得で確かめるが、この二つはパスの解決で取り除かれ得て、そのブランチを指せない（RFC 3986 5.2.4）。GitHub も、この二つを送る更新を存在しないブランチとして拒否する（[GitHub ブランチ API 仕様](../research/branches.md) 1章）
- **文字列でないスカラー（引用符のない数値、真偽値、日付など）**：`description` と同じく、引用符で囲んだ表記を直し方として添える

誤りは、文字列であること、空文字列、`refs/heads/` の接頭辞、`.` と `..` の順に示します。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `FR-006` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub リポジトリ API 仕様](../research/repositories.md) | Repository File |

## 4. Actions permissions

| YAML パス（リポジトリ配下） | 型 | 許容値 | 意味 | 管理の単位 |
|---|---|---|---|---|
| `actions.permissions.enabled` | 真偽値 | `true` / `false` | GitHub Actions を有効にするか | Actions の有効状態（独立） |
| `actions.permissions.allowed_actions` | 文字列 | `all` / `local_only` / `selected` | Actions と再利用可能なワークフローの実行許可範囲 | Actions 許可ポリシー（独立） |
| `actions.permissions.selected_actions.github_owned_allowed` | 真偽値 | `true` / `false` | GitHub 所有 Actions の許可 | 選択方式の Actions 許可条件（設定グループ） |
| `actions.permissions.selected_actions.verified_allowed` | 真偽値 | `true` / `false` | Marketplace の認証済み作成者が提供する Actions の許可 | 選択方式の Actions 許可条件（設定グループ） |
| `actions.permissions.selected_actions.patterns_allowed` | シーケンス | 文字列の要素を0件以上（`[]` 可） | 許可する Actions と再利用可能なワークフローのパターン | 選択方式の Actions 許可条件（設定グループ） |
| `actions.permissions.sha_pinning_required` | 真偽値 | `true` / `false` | Actions を完全な長さのコミット SHA に固定することを必須にするか | 独立 |

`selected_actions` の3項目は選択方式の Actions 許可条件を表し、 **一つの設定グループ** として扱います。

`enabled: false` は Actions を無効にする宣言です。reco が Actions を無効にするのは、`enabled: false` を宣言したリポジトリに限ります。

`sha_pinning_required` は独立した管理の単位で、`allowed_actions` を宣言しなくても宣言できます。`sha_pinning_required` だけの宣言は、Actions が有効であることを期待状態に含みません。

`allowed_actions` を宣言した場合は、そのポリシーで Actions が実行できること、つまり Actions が有効であることも期待状態に含めます。Actions が無効のリポジトリでは、reco は宣言したポリシーで Actions を有効にします。そのため、`allowed_actions` とともに宣言した `enabled: true` の意味は、`enabled` を省略した場合と同じです。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub Actions 権限 API 仕様](../research/actions-permissions.md) | Repository File |

### 4.1 入力の組み合わせ

| `enabled` | `allowed_actions` | `selected_actions` | `sha_pinning_required` | 判定 |
|---|---|---|---|---|
| 省略または `true` | `all` または `local_only` | 省略 | 省略または指定 | 有効 |
| 省略または `true` | `selected` | 3項目をすべて指定 | 省略または指定 | 有効 |
| 省略または `true` | `selected` | 省略、または3項目の一部だけを指定 | 省略または指定 | エラー |
| 省略または `true` | `all` または `local_only` | 指定 | 省略または指定 | エラー |
| 省略または `true` | 省略 | 指定 | 省略または指定 | エラー |
| `true` | 省略 | 省略 | 省略または指定 | 有効 |
| `false` | 省略 | 省略 | 省略 | 有効 |
| 省略 | 省略 | 省略 | 指定 | 有効 |
| `false` | 指定 | 省略または指定 | 省略または指定 | エラー |
| `false` | 省略 | 指定 | 省略または指定 | エラー |
| `false` | 省略 | 省略 | 指定 | エラー |
| 省略 | 省略 | 省略 | 省略（`permissions` 自体を宣言） | エラー（空のマッピング） |

`enabled: false` と `allowed_actions`・`selected_actions`・`sha_pinning_required` を同時に宣言できないのは、Actions が無効のあいだ GitHub がこれらの保存された値を返さず（[GitHub Actions 権限 API 仕様](../research/actions-permissions.md) 3.1・4章）、期待状態を確かめられないためです。この組み合わせの誤りは、`allowed_actions` の値や `selected_actions` の中身の誤りより先に示します。`actions.workflow_permissions` の設定は、`enabled` の値によらず同時に宣言できます。

3項目を必須とする点は **reco 固有の入力契約** です。GitHub REST API では Selected actions の3項目は任意パラメータですが、reco は選択方式の Actions 許可条件の期待状態を一意に定めるため、3項目を必須とします。

### 4.2 `patterns_allowed`

`patterns_allowed` は文字列の要素からなるシーケンスで、`[]` は空集合を明示します。空文字列、空白だけの文字列、前後に空白を含む文字列、`null`、文字列以外の要素、および同一文字列の重複は受け付けません。空白は、Unicode の空白文字（改行やノーブレークスペースを含む）を指します。重複は YAML のエスケープ表現を解釈した後の文字列で判定し、大文字小文字だけが異なる文字列は別の要素として扱います。値を自動補完・トリミング・正規化しません。

```yaml
patterns_allowed:
  - "actions/checkout@v7"
  - "actions/setup-go@v6"
```

`patterns_allowed` の値は **文字列の集合** です。要素の順序に意味はなく、順序だけが違う宣言は同じ期待値です。ワイルドカードや異なるパターンの意味的な包含関係は解釈せず、文字列の一致で扱います。

## 5. Workflow permissions

| YAML パス（リポジトリ配下） | 型 | 許容値 | 意味 | 管理の単位 |
|---|---|---|---|---|
| `actions.workflow_permissions.default_workflow_permissions` | 文字列 | `read` / `write` | ワークフローの `GITHUB_TOKEN` の既定権限 | 独立 |
| `actions.workflow_permissions.can_approve_pull_request_reviews` | 真偽値 | `true` / `false` | GitHub Actions による Pull Request の作成と承認の許可 | 独立 |

`default_workflow_permissions: read` は個々のワークフローで明示された権限まで含め、すべての書き込み権限を禁止するものではありません。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub Actions 権限 API 仕様](../research/actions-permissions.md) | Repository File |

## 6. Actions access

| YAML パス（リポジトリ配下） | 型 | 許容値 | 意味 | 管理の単位 |
|---|---|---|---|---|
| `actions.access.access_level` | 文字列 | `none` / `user` | リポジトリの外のワークフローが、このリポジトリの Actions と再利用可能なワークフローを使える範囲 | 独立 |

`none` はリポジトリの外のワークフローからのアクセスを許可しません。`user` は、同じユーザーが所有するほかの非公開リポジトリのワークフローからのアクセスを許可します。

GitHub の値には `organization` もありますが、reco は宣言として受け付けません。`organization` は Organization が所有するリポジトリのための値で、reco がサポートするユーザー所有のリポジトリでは、GitHub がこの値への更新を拒否するためです（[GitHub Actions 権限 API 仕様](../research/actions-permissions.md) 6章）。

`access_level` は非公開リポジトリにだけ適用される設定です。`actions.permissions` の宣言によらず宣言でき、`actions.permissions.enabled: false` と同時にも宣言できます。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-006` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub Actions 権限 API 仕様](../research/actions-permissions.md) | Repository File |

## 7. Fork pull requests

| YAML パス（リポジトリ配下） | 型 | 許容値 | 意味 | 管理の単位 |
|---|---|---|---|---|
| `actions.fork_pr_contributor_approval.approval_policy` | 文字列 | `first_time_contributors_new_to_github` / `first_time_contributors` / `all_external_contributors` | Fork からの Pull Request のワークフローの実行に承認が要るユーザーの範囲 | 独立 |
| `actions.fork_pr_workflows_private_repos.run_workflows_from_fork_pull_requests` | 真偽値 | `true` / `false` | Fork からの Pull Request で起動したワークフローを実行できるか | 非公開リポジトリの Fork Pull Request ワークフローの実行条件（設定グループ） |
| `actions.fork_pr_workflows_private_repos.send_write_tokens_to_workflows` | 真偽値 | `true` / `false` | そのワークフローに、書き込み権限を持つ `GITHUB_TOKEN` を渡すか | 非公開リポジトリの Fork Pull Request ワークフローの実行条件（設定グループ） |
| `actions.fork_pr_workflows_private_repos.send_secrets_and_variables` | 真偽値 | `true` / `false` | そのワークフローで、Secrets と Variables を使えるようにするか | 非公開リポジトリの Fork Pull Request ワークフローの実行条件（設定グループ） |
| `actions.fork_pr_workflows_private_repos.require_approval_for_fork_pr_workflows` | 真偽値 | `true` / `false` | そのワークフローの実行に、書き込み権限を持つユーザーの承認を求めるか | 非公開リポジトリの Fork Pull Request ワークフローの実行条件（設定グループ） |

初めてのコントリビューターは、このリポジトリにコミットか Pull Request がマージされたことのないユーザーです。`first_time_contributors_new_to_github` では、初めてのコントリビューターのうち、GitHub に登録して間もないユーザーに承認が要ります。`first_time_contributors` では、初めてのコントリビューターすべてに承認が要ります。`all_external_contributors` では、リポジトリのメンバーか所有者でも Organization のメンバーでもない、すべてのユーザーに承認が要ります（[GitHub Actions 権限 API 仕様](../research/actions-permissions.md) 7章）。

値は大文字小文字を区別して比べ、`FIRST_TIME_CONTRIBUTORS` のような大文字の表記を受け付けません。GitHub が、大文字の値も定義にない値も拒否するためです（同 7.2）。

`approval_policy` は公開リポジトリにだけ適用される設定です。`actions.permissions` の宣言によらず宣言でき、`actions.permissions.enabled: false` と同時にも宣言できます。

`fork_pr_workflows_private_repos` の4項目は、非公開リポジトリの Fork Pull Request ワークフローの実行条件を表し、 **一つの設定グループ** として扱います（同 8章）。非公開リポジトリにだけ適用される設定で、`approval_policy` と同じく、`actions.permissions` の宣言によらず、`actions.permissions.enabled: false` と同時にも宣言できます。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-006` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub Actions 権限 API 仕様](../research/actions-permissions.md) | Repository File |

### 7.1 `fork_pr_workflows_private_repos` の入力の組み合わせ

| `run_workflows_from_fork_pull_requests` | ほかの3項目 | 判定 |
|---|---|---|
| `true` | すべて指定（値は任意） | 有効 |
| `false` | すべて `false` で指定 | 有効 |
| `false` | すべて指定し、一つ以上が `true` | エラー |
| 4項目のどれかを省略 | 4項目のどれかを省略 | エラー（足りないキーをすべて示す） |

4項目を必須とする点は **reco 固有の入力契約** です。GitHub REST API では `run_workflows_from_fork_pull_requests` 以外の3項目は任意パラメータですが、reco は実行条件の期待状態を一意に定めるため、4項目を必須とします。

`run_workflows_from_fork_pull_requests: false` とほかの3項目の `true` を同時に宣言できないのは、GitHub がこの組み合わせの更新を受け付けたうえで、3項目を `false` で保存するためです（[GitHub Actions 権限 API 仕様](../research/actions-permissions.md) 8.2）。この誤りは、4項目の値の誤り（真偽値でない表記など）より後に示します。組み合わせは4項目の真偽値から決まり、値が真偽値でなければ判定できないためです。

## 8. Retention

| YAML パス（リポジトリ配下） | 型 | 許容値 | 意味 | 管理の単位 |
|---|---|---|---|---|
| `actions.artifact_and_log_retention.days` | 整数 | `1` 以上 | チェック、ワークフローの実行、コミットのステータス、Artifact、Log を保持する日数 | 独立 |

`0` を受け付けないのは、GitHub が `1` 未満の値を拒否するためです（[GitHub Actions 権限 API 仕様](../research/actions-permissions.md) 9.2）。

設定できる日数の上限は、入力検証では確かめません。上限はリポジトリごとに GitHub が決め（同 9章）、観測してはじめて分かるためです。

`actions.permissions` の宣言によらず宣言でき、`actions.permissions.enabled: false` と同時にも宣言できます。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-006` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub Actions 権限 API 仕様](../research/actions-permissions.md) | Repository File |

## 9. OIDC subject

| YAML パス（リポジトリ配下） | 型 | 許容値 | 意味 | 管理の単位 |
|---|---|---|---|---|
| `actions.oidc_subject.use_default` | 真偽値 | `true` / `false`。必須 | OIDC トークンの subject クレームに既定の形を使うか | subject のカスタマイズ（設定グループ） |
| `actions.oidc_subject.include_claim_keys` | シーケンス | 9.1節の claim key を1件以上。`use_default` が `false` のときだけ必須で、`true` では指定できない | subject クレームを組み立てるクレームの key の並び | subject のカスタマイズ（設定グループ） |
| `actions.oidc_subject.use_immutable_subject` | 真偽値 | `true` / `false`。省略できる | subject クレームのリポジトリの部分に、所有者とリポジトリの ID を含める形を使うか | subject のカスタマイズ（設定グループ） |

3項目は subject のカスタマイズを表し、 **一つの設定グループ** として扱います。`use_immutable_subject` は省略できる項目で、省略した場合は管理範囲外です。省略しても、GitHub に保存された値を reco は変えません（[GitHub Actions OIDC API 仕様](../research/actions-oidc.md) 4章）。`use_immutable_subject` は、`use_default` の値によらず書けます。

| `use_default` | `include_claim_keys` | 判定 |
|---|---|---|
| `true` | 省略 | 有効。既定の形を使う |
| `false` | 1件以上を指定 | 有効 |
| `false` | 省略、または `[]` | エラー |
| `true` | 指定（`[]` を含む） | エラー |

`use_default: true` と `include_claim_keys` を同時に宣言できないのは、GitHub がこの組み合わせの更新を受け付けたうえで、key を保存しないためです（同 4章）。`use_default: false` で key のない宣言を受け付けないのは、GitHub はこの状態を保存するものの、発行される subject クレームの形が資料にも確認にもなく、宣言の意味を予想できないためです（同 4章）。この組み合わせの誤りは、`use_default` の値の誤りより後に、`include_claim_keys` の要素の誤りより先に示します。組み合わせは `use_default` の真偽値と `include_claim_keys` を書いたかどうかで決まり、要素の値によらないためです。

`actions.permissions` の宣言によらず宣言でき、`actions.permissions.enabled: false` と同時にも宣言できます。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-006` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub Actions OIDC API 仕様](../research/actions-oidc.md) | Repository File |

### 9.1 claim key

`include_claim_keys` の要素は、ASCII の英数字と `_` だけからなる、空でない文字列です。同じ文字列の要素を二つ以上書くことはできません。重複は YAML のエスケープ表現を解釈した後の文字列で判定し、大文字小文字だけが異なる文字列は別の要素として扱います。`null` と文字列以外の要素は受け付けません。

```yaml
oidc_subject:
  use_default: false
  include_claim_keys:
    - repo
    - context
```

`include_claim_keys` の値は **並び** です。要素の順序に意味があり、宣言の順のまま期待値になります。順序だけが違う宣言は、異なる期待値です。GitHub は key を送った順のまま保存し、資料の例はどれも subject クレームを key の並びの順に組み立てているためです（同 2章・4章）。

reco は、GitHub が受け付ける key の一覧を持たず、形式だけを確かめます。受け付ける key は、リポジトリを所有するのが個人アカウントか Organization か Enterprise かで変わり得るためです（同 2章）。形式に合っても GitHub が受け付けない key（大文字を含む `Repo` や、定義にない key）は、入力検証を通り、`apply` の更新操作の失敗として分かります。GitHub はこの更新を拒否し、値を変えません（同 4章）。

## 10. Repository Variables

`actions.variables` は、リポジトリの Repository Variable を名前ごとに宣言するシーケンスです。Repository Variable はリポジトリリソースであり、2.1節の規則に従います。

| YAML パス（リポジトリ配下） | 型 | 許容値 | 意味 | 管理の単位 |
|---|---|---|---|---|
| `actions.variables` | シーケンス | 変数の宣言を1件以上 | 管理する Repository Variable の一覧 | なし（要素ごとに定まる） |
| `actions.variables[].name` | 文字列 | 10.1節の名前 | 管理する Repository Variable の名前 | Repository Variable（リポジトリリソースそのもの） |
| `actions.variables[].value` | 文字列 | 10.2節の値。`state` を書かない要素では必須 | その名前の Repository Variable が存在し、その値であること | Repository Variable（リポジトリリソースそのもの） |
| `actions.variables[].state` | 文字列 | `absent` | その名前の Repository Variable が存在しないこと | Repository Variable（リポジトリリソースそのもの） |

- **`name` は必須で、`value` か `state` のどちらか一方を書く**：要素が持てるキーはこの3つだけである。組み合わせは 10.3節が定める
- **`value` を書いた要素は、存在と値の宣言を兼ねる**：書いた名前の Repository Variable が存在しなければ作成を計画し、存在して値が違えば値の変更を計画する
- **`state: absent` を書いた要素は、存在しないことの宣言である**：その名前の Repository Variable が存在すれば削除を計画し、存在しなければ変更不要である
- **行を消しても削除しない**：`actions.variables` から要素を消すことは省略であり（2.1節）、その変数は管理範囲外になる
- **`actions` に `variables` だけを書いた宣言は、Actions の許可設定を宣言しない**：`permissions`、`workflow_permissions`、`access` の設定は管理範囲外のままである

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub Actions 変数 API 仕様](../research/actions-variables.md) | Repository File |

### 10.1 変数の名前

`name` は、ASCII の英大文字、数字、`_` だけからなる、空でない文字列です。数字で始まらず、大文字小文字を問わず `GITHUB_` で始まりません。GitHub が受け付ける名前の規則（[GitHub Actions 変数 API 仕様](../research/actions-variables.md) 2章）に、英小文字を含まないという制限を加えたものです。

英小文字を受け付けないのは、GitHub が名前を大文字にして保存するためです（同 2章）。小文字を含む宣言は GitHub 上の綴りと必ず食い違い、`show` と `plan` に二つの綴りが現れます。小文字を含む名前は、大文字にした綴りを示して拒否します。reco が大文字に読み替えて受け付けないのは、利用者が書いた名前を黙って変えないためです。大文字小文字を問わず `GITHUB_` で始まる名前は、小文字の誤りより先に `GITHUB_` の誤りとして示します。大文字にした綴りも受け付けない名前だからです。

名前の長さは入力検証で確かめません。公式資料が上限を記載しておらず、GitHub の上限が変わり得るためです。

二つの名前が同じかどうかは、ASCII の英字の大文字小文字を区別せずに比べます。GitHub が名前を大文字小文字を区別せずに扱うためです（同 2章）。同じリポジトリの `actions.variables` に同じ名前が複数あれば、入力不正として拒否します。

### 10.2 変数の値

`value` は、空でない文字列です。値は YAML のエスケープ表現を解釈した後の文字列として扱い、トリミング、改行の正規化、Unicode の正規化をしません。GitHub 上の値とは文字列の完全一致で比べ、前後の空白や末尾の改行だけが違う値も異なる値とします。GitHub は空文字列のほかの値を送ったとおりに保存するためです（[GitHub Actions 変数 API 仕様](../research/actions-variables.md) 3章）。

- **引用符のない数値、真偽値、日付は拒否する**：`value: 1.27`、`value: 1`、`value: true`、`value: 2026-11-22` などは、YAML が文字列でない値と解釈するため、文字列へ暗黙に変換しない（14.1節）。拒否の理由に、引用符で囲んだ表記（`"1.27"`）を直し方として添える
- **空文字列は拒否する**：`value: ""`、`value: ''`、中身のないブロックスカラーを受け付けない。GitHub が空文字列の値の作成も更新も拒否するため（同 3章）
- **`null` と値なしは、空文字列とは別の誤りとして拒否する**：`value: ~`、`value: null`、値を書かない `value:` は、14.1節の `null` と値なしの誤りである
- **ブロックスカラーの末尾の改行は値に含まれる**：`value: |` で書いた値は末尾に改行を持つ。GitHub 上の値が末尾に改行を持たなければ、異なる値になる

値の長さは入力検証で確かめません。名前の長さと同じく、GitHub の上限が変わり得るためです。

### 10.3 存在しないことの宣言

`state` に書ける値は `absent` だけです。`value` と `state` の組み合わせは次のとおりです。

| `value` | `state` | 判定 |
|---|---|---|
| 10.2節の値 | 省略 | 有効。存在し、値を伴うことの宣言 |
| 省略 | `absent` | 有効。存在しないことの宣言 |
| 省略 | 省略 | エラー |
| 指定（中身を問わない） | `absent` | エラー |
| 省略または指定 | `absent` 以外 | エラー |

`state` は大文字小文字を区別し、`Absent`、`present`、空文字列、文字列でない値、`null` と値なしを受け付けません。`state` の誤りは、`value` との組み合わせの誤りより先に示します。組み合わせの誤りは、`value` の中身の誤りより先に示します。

`value: ~`、`value: ""`、`value` の省略は、どれも存在しないことの宣言になりません（10.2節）。値の書き忘れが削除にならないようにするためです。`value` も `state` もない要素は、`value` がないことを示して拒否し、`state: absent` を案内しません。値を書き忘れた利用者を削除へ誘導しないためです。

```yaml
actions:
  variables:
    - name: LEGACY_FLAG
      state: absent
```

同じ名前の要素を、値の宣言と存在しないことの宣言に分けて書くことはできません。10.1節の名前の重複として拒否します。

## 11. Environments

`environments` は、リポジトリの Environment を名前ごとに宣言するシーケンスです。Environment はリポジトリリソースであり、2.1節の規則に従います。

| YAML パス（リポジトリ配下） | 型 | 許容値 | 意味 | 管理の単位 |
|---|---|---|---|---|
| `environments[].name` | 文字列 | 11.1節の名前 | その名前の Environment が存在すること | Environment（リポジトリリソースそのもの） |
| `environments[].deployment_branch_policy.mode` | 文字列 | `all` / `protected_branches` / `selected` | Environment へデプロイできるブランチとタグの制限の方式 | デプロイ元制限（設定グループ） |
| `environments[].deployment_branch_policy.patterns` | シーケンス | 個別パターンの要素を0件以上（`[]` 可）。`mode` が `selected` のときだけ必須で、ほかの方式では指定できない（11.2節） | デプロイを許可するブランチとタグのパターンの一覧の全体 | デプロイ元制限（設定グループ） |
| `environments[].deployment_branch_policy.patterns[].type` | 文字列 | `branch` / `tag` | パターンがブランチとタグのどちらに一致するか | デプロイ元制限（設定グループ） |
| `environments[].deployment_branch_policy.patterns[].name` | 文字列 | 11.2節の名前 | ブランチ名またはタグ名のパターン | デプロイ元制限（設定グループ） |
| `environments[].reviewers` | シーケンス | 担当者の要素を0件以上6件以下（`[]` 可。11.3節） | その Environment を使うデプロイジョブの実行を承認できる担当者の一覧の全体 | 担当者の集合 |
| `environments[].reviewers[].type` | 文字列 | `User` | 担当者の種類 | 担当者の集合 |
| `environments[].reviewers[].id` | 整数 | 正の整数 | 担当者とする利用者の GitHub 上の ID | 担当者の集合 |
| `environments[].prevent_self_review` | 真偽値 | `true` / `false`（11.5節） | デプロイジョブを起動した利用者が、自分のジョブを承認できないこと | 自己承認の禁止 |
| `environments[].wait_timer` | 整数 | `0` 以上 `43199` 以下（11.5節） | ジョブが起動されてから実行されるまでデプロイを待たせる分数 | デプロイの待機時間 |
| `environments[].can_admins_bypass` | 真偽値 | `true` / `false`（11.5節） | 管理者が、その Environment の保護ルールを迂回してデプロイできること | 管理者による迂回 |
| `environments[].variables` | シーケンス | 変数の宣言を1件以上（11.4節） | その Environment で管理する Environment Variable の一覧 | なし（要素ごとに定まる） |
| `environments[].variables[].name` | 文字列 | 10.1節の名前 | その Environment で管理する Environment Variable の名前 | Environment Variable（リポジトリリソースそのもの） |
| `environments[].variables[].value` | 文字列 | 10.2節の値。`state` を書かない要素では必須 | その Environment に、その名前の Environment Variable が存在し、その値であること | Environment Variable（リポジトリリソースそのもの） |
| `environments[].variables[].state` | 文字列 | `absent` | その Environment に、その名前の Environment Variable が存在しないこと | Environment Variable（リポジトリリソースそのもの） |
| `environments[].state` | 文字列 | `absent`（11.6節） | その名前の Environment が存在しないこと | Environment（リポジトリリソースそのもの） |

- **`name` は必須である**：`name` のない要素は、`deployment_branch_policy` や `variables` を書いていても入力不正として拒否する。どの Environment の宣言かを補わない
- **`state` を書かない要素は存在の宣言を兼ねる**：`environments[]` に書いた名前の Environment が存在しなければ、作成を計画する。`variables` だけを書いた Environment も同じである。`deployment_branch_policy`、`reviewers`、`prevent_self_review`、`wait_timer`、`can_admins_bypass`、`variables` を省略した Environment は、存在だけを管理する
- **`state: absent` を書いた要素は、存在しないことの宣言である**：その名前の Environment が存在すれば、削除を計画する（11.6節）
- **`deployment_branch_policy` は `mode` を必須とする**：`all` はすべてのブランチとタグからのデプロイを許可する。`protected_branches` は、保護ルールのあるブランチからのデプロイだけを許可する。`protected_branches` の宣言は、Branch protection を管理することを意味しない。`selected` は、`patterns` に書いたパターンに一致するブランチとタグからのデプロイだけを許可する

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) | Repository File |

### 11.1 Environment の名前

`name` は、空でなく、255 文字以下で、印字可能な ASCII 文字（U+0020 から U+007E）だけからなる文字列です。前後に空白を持たず、`.` と `..` ではありません。`/` は位置を問わず含められ、空白は前後でなければ含められます。

二つの名前が同じかどうかは、ASCII の英字の大文字小文字を区別せずに比べます。同じリポジトリの宣言に同じとみなされる名前が複数あれば、入力不正として拒否します。たとえば `Production` と `production` を同じリポジトリに並べることはできません。

ASCII 以外の文字と制御文字を受け付けないのは、GitHub が大文字小文字のほかに、アクセントの有無、全角と半角、末尾の空白、制御文字の違いも同じ名前とみなすためです（[GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) 2章）。reco はこの判定を再現できません。受け付けると、GitHub 上で綴りの違う同じ Environment を存在しないと判断し、作成の要求で既存の Environment を変え得ます。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) | Repository File |

### 11.2 デプロイ元制限の入力の組み合わせと `patterns`

`deployment_branch_policy` は、方式と個別パターンの一覧をまとめた一つの設定グループです。`mode` と `patterns` の組み合わせは次のとおりです。

| `mode` | `patterns` | 判定 |
|---|---|---|
| `all` または `protected_branches` | 省略 | 有効 |
| `selected` | 0件以上の要素を指定（`[]` を含む） | 有効 |
| `selected` | 省略 | エラー |
| `all` または `protected_branches` | 指定（`[]` を含む） | エラー |
| 省略 | 省略または指定 | エラー |

`mode` に定義していない値を書いた場合は、`patterns` の有無より先に `mode` の誤りとして示します。組み合わせの誤りは、`patterns` の中身の誤りより先に示します。

`patterns` の要素は、`type` と `name` の両方を持つマッピングです。`type` は省略できず、省略を `branch` と読みません。`name` は文字列で、空文字列、空白だけの文字列、前後に空白を含む文字列を受け付けません。空白は 4.2節と同じく Unicode の空白文字を指します。また、位置を問わず、U+0000 から U+0020 までの文字（C0 制御文字と半角空白。DEL は含まない）を含む文字列を受け付けません。GitHub は、この範囲から確かめた文字（半角空白、タブ、改行など）を含む名前のパターンの作成をどれも拒み、範囲の外で確かめた文字（DEL と ASCII 以外の空白を含む）は受け付けたためです（[GitHub デプロイ元パターン API 仕様](../research/deployment-branch-policies.md) 4.1）。受け付けると、承認のあとの更新で初めて失敗します。それ以外の文字（途中の ASCII 以外の空白、`/`、`*`、ASCII 以外の文字）は受け付け、値を自動補完・トリミング・正規化しません。前後の空白と U+0000 から U+0020 までの文字を拒むほかに、パターンの構文が GitHub に受け付けられるかは、入力検証では確かめません。

```yaml
environments:
  - name: production
    deployment_branch_policy:
      mode: selected
      patterns:
        - type: branch
          name: main
        - type: tag
          name: "v*"
```

同じ一覧に、`type` と `name` の組が同じ要素を二つ書けません。重複は YAML のエスケープ表現を解釈した後の文字列で判定し、大文字小文字だけが異なる名前（`main` と `MAIN`）と、名前が同じで `type` が違う要素は、別の要素として扱います。GitHub がこれらを別のパターンとして扱うためです（[GitHub デプロイ元パターン API 仕様](../research/deployment-branch-policies.md) 2章）。

`patterns` の値は `type` と `name` の組の **集合** です。要素の順序に意味はなく、順序だけが違う宣言は同じ期待値です。ワイルドカードの意味的な包含関係は解釈せず、文字列の一致によって扱います。`patterns` は一覧の全体であり、宣言した一覧が適用後の一覧になります（2.1節）。`patterns: []` は、どのブランチとタグからもデプロイできない状態の宣言です。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub デプロイ元パターン API 仕様](../research/deployment-branch-policies.md) | Repository File |

### 11.3 担当者

`reviewers` は、その Environment を使うデプロイジョブの実行を承認できる担当者の一覧です。

```yaml
environments:
  - name: production
    reviewers:
      - type: User
        id: 1234567
```

要素は、`type` と `id` の両方を持つマッピングです。`type` は `User` だけを受け付け、省略できません。省略を `User` と読まないのは、省略を GitHub が `User` と補う動作に依存しないためです。`Team` は受け付けません。個人アカウント所有のリポジトリでは GitHub が `type: Team` を受け付けず、Organization が所有するリポジトリでの動作は確かめていないためです（[GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) 4.1）。`id` は利用者の GitHub 上の ID で、正の整数です。login では宣言できません。reco が login から ID を解決すると、解決した相手が意図した相手かを確かめる手段がないためです。ID は `show` の表示から書き写せます（[表示仕様](output.md) 5章）。

`reviewers` の値は `type` と `id` の組の **集合** です。要素の順序に意味はなく、順序だけが違う宣言は同じ期待値です。一覧の全体であり、宣言した一覧が適用後の一覧になります（2.1節）。

- **`reviewers: []` は、担当者がいないことの宣言である**：適用すると、担当者の承認を待たずにジョブが進むようになる。省略は管理対象外である
- **7件以上は入力不正である**：GitHub が受け付けるのは6件までである（[GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) 4.1）
- **`type` と `id` の組が同じ要素を二つ書けない**
- **誤りを示す順**：件数の誤りを要素の誤りより先に示す。要素は先頭から順に、キーの過不足（`type` と `id` がそろい、ほかのキーがないこと）、`type`、`id`、先の要素との重複の順に確かめ、最初に見つかった誤りを示す
- **入力検証は、担当者にできるかを確かめない**：`id` の利用者が存在するか、リポジトリの権限を持つかは確かめない

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) | Repository File |

### 11.4 Environment Variables

`environments[].variables` は、その Environment に属する Environment Variable を名前ごとに宣言するシーケンスです。Environment Variable はリポジトリリソースであり、2.1節の規則に従います。2.1節の2つ目の規則（書いたリポジトリリソースが存在しなければ作成する）は、変数にも、属する先の Environment にも当てはまります。変数を書くことは、属する先の Environment が存在することの宣言を兼ねるためです。

```yaml
environments:
  - name: production
    variables:
      - name: REGION
        value: ap-northeast-1
```

- **要素の形は `actions.variables` と同じである**：`name` は必須で、`value` か `state: absent` のどちらか一方を書く。名前は 10.1節、値は 10.2節、存在しないことの宣言は 10.3節の規則に従う
- **`value` を書いた要素は存在と値の宣言を兼ねる**：書いた名前の Environment Variable が存在しなければ作成を計画し、存在して値が違えば値の変更を計画する
- **`state: absent` を書いた要素は、存在しないことの宣言である**：その名前の Environment Variable が存在すれば削除を計画する。`state: absent` の変数だけを書いた Environment も、Environment の存在の宣言を兼ね、存在しなければ作成を計画する
- **重複は一つの Environment の中で判定する**：同じ Environment の `variables` に同じ名前（10.1節の判定）が複数あれば、入力不正として拒否する。別の Environment の同じ名前と、`actions.variables` の同じ名前は、重複ではない
- **同じ名前の Repository Variable とは別の管理設定である**：`actions.variables` と `environments[].variables` に同じ名前を書いても、値を同期しない
- **存在しないことを宣言した Environment には書けない**：`state: absent` の Environment の `variables` は、中身が `state: absent` の変数だけでも入力不正である（11.6節）

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub Actions 変数 API 仕様](../research/actions-variables.md) | Repository File |

### 11.5 自己承認の禁止、デプロイの待機時間、管理者による迂回

`prevent_self_review` は、デプロイジョブを起動した利用者が、担当者であっても自分のジョブを承認できなくする設定です。`wait_timer` は、ジョブが起動されてから実行されるまで待たせる分数です。`can_admins_bypass` は、管理者がその Environment の保護ルールを迂回してデプロイできるかの設定で、GitHub の設定画面の「Allow administrators to bypass configured protection rules」に当たります。どれも、省略すれば管理対象外です。

```yaml
environments:
  - name: production
    reviewers:
      - type: User
        id: 1234567
    prevent_self_review: true
    wait_timer: 30
    can_admins_bypass: false
```

- **`prevent_self_review` と `can_admins_bypass` は真偽値である**：表記は 14.1節の真偽値の規則に従う
- **`reviewers: []` と `prevent_self_review: true` は同時に宣言できない**：GitHub は、担当者がいない Environment に `prevent_self_review` を保存しないためである（[GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) 4.1）。`reviewers: []` と `prevent_self_review: false` は宣言できる
- **`reviewers` を省略した `prevent_self_review` も受け付ける**：GitHub 上の担当者で適用できるかが決まるため、入力検証では確かめない。適用できない場合の扱いは [Environments の設計](../design/settings/environments.md) の適用可能性と副作用に従う
- **`wait_timer` は `0` から `43199` までの整数である**：`0` は待機時間がないことの宣言である。表記は 14.1節の整数の規則に従い、小数（`2.0` を含む）と負の値は受け付けない。`43200` 以上を受け付けないのは、GitHub の公式資料は 43,200 までとするが、`43200` を送ると GitHub が成功を応答して値を変えなかったためである（同 4.1）
- **`can_admins_bypass` は、ほかの設定との組み合わせを問わない**：担当者や待機時間がない Environment にも、非公開リポジトリの Environment にも宣言できる。GitHub はどの場合も値を保存した（[GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) 1.1、4.1）
- **`can_admins_bypass` を省略すれば、作成する Environment にも送らない**：GitHub が作った直後の Environment は `true` を持つが、reco はこの値を省略した宣言に補わない
- **誤りを示す順**：`prevent_self_review`、`wait_timer`、`can_admins_bypass` の値の誤りを、組み合わせの誤りより先に示す。`reviewers` の誤りがあれば、組み合わせより先にそれを示す

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) | Repository File |

### 11.6 存在しないことの宣言

`state` に書ける値は `absent` だけで、値の規則は 10.3節と同じです。`state: absent` を書いた要素が持てるキーは、`name` と `state` だけです。

| `deployment_branch_policy`、`reviewers`、`prevent_self_review`、`wait_timer`、`can_admins_bypass`、`variables` | `state` | 判定 |
|---|---|---|
| 省略または指定 | 省略 | 有効。存在の宣言（11章） |
| すべて省略 | `absent` | 有効。存在しないことの宣言 |
| 一つ以上指定（中身を問わない） | `absent` | エラー |
| 省略または指定 | `absent` 以外 | エラー |

誤りは、`name`、`state`、6つのキーとの組み合わせ、キーの中身の順に示します。組み合わせの誤りは、6つのキーのうち上の並びで最初に書かれたキーを示します。`variables` の中身が `state: absent` の変数だけでも、組み合わせの誤りです。存在しない Environment の中に、期待値を定められるものがないためです。

`name` だけの要素は、存在の宣言です。Variables や Ruleset と違い、ほかのキーを書き忘れても入力不正にならず、削除にもなりません。

```yaml
environments:
  - name: legacy
    state: absent
```

同じ名前の要素を、存在の宣言と存在しないことの宣言に分けて書くことはできません。11.1節の名前の重複として拒否します。

削除すると、その Environment の保護ルールとデプロイ元パターンに加えて、属する Environment Variable と Environment Secret も GitHub が消します。宣言していない変数と Secret も消えます。何が消えるかは承認の前に示します（[Environments の設計](../design/settings/environments.md)）。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-007` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) | Repository File |

## 12. Security

| YAML パス（リポジトリ配下） | 型 | 許容値 | 意味 | 管理の単位 |
|---|---|---|---|---|
| `security.dependabot_alerts` | 真偽値 | `true` / `false` | 依存関係の脆弱性を Dependabot alerts で知らせるか | 独立 |
| `security.dependabot_security_updates` | 真偽値 | `true` / `false` | 脆弱性を直す Pull Request を Dependabot security updates が作るか | 独立 |
| `security.secret_scanning` | 真偽値 | `true` / `false` | リポジトリに push されたシークレットを Secret scanning で検出するか | 独立 |
| `security.secret_scanning_push_protection` | 真偽値 | `true` / `false` | シークレットを含む push を、リポジトリの push protection で拒否するか。利用者が自分のアカウントに設定する push protection とは別の設定 | 独立 |
| `security.private_vulnerability_reporting` | 真偽値 | `true` / `false` | 見つけた脆弱性を、公開せずにメンテナーへ報告できる Private vulnerability reporting を有効にするか | 独立 |
| `security.code_scanning_default_setup.state` | 文字列 | `configured` / `not-configured` | GitHub が構成を決める CodeQL の Code scanning（Default setup）を、構成済みにするか未構成にするか | 独立 |
| `security.code_scanning_default_setup.languages` | シーケンス | 文字列の要素を1件以上 | 構成済みの Default setup が解析する言語 | 独立 |
| `security.code_scanning_default_setup.query_suite` | 文字列 | `default` / `extended` | 構成済みの Default setup が使う CodeQL のクエリのまとまり（Query suite） | 独立 |
| `security.code_scanning_default_setup.threat_model` | 文字列 | `remote` / `remote_and_local` | 構成済みの Default setup が解析の対象にする入力の元（Threat model） | 独立 |

9つの設定は独立した管理の単位で、どれか一つだけを宣言できます。9つとも省略した `security` は、空のマッピングとして拒否します（14.1節）。Dependabot の2設定のどちらの期待値も、もう一方の設定の状態を含みません。Secret scanning の2設定についても同じです。

9つの設定のいずれかの値の誤り（真偽値の設定の値が真偽値でないこと、文字列の設定の値が許容値でないこと、`languages` の要素の誤り）は、次に挙げる組み合わせの誤りより先に示します。Dependabot の2設定の組み合わせの誤り、Secret scanning の2設定の組み合わせの誤り、CodeQL Default setup の組み合わせの誤りが複数あるときは、この順に最初の誤りを示します。CodeQL Default setup と Actions の有効状態の組み合わせの誤り（12.4節）は、同じリポジトリの宣言のほかのどの誤りよりも後に示します。

### 12.1 Dependabot

GitHub が Dependabot security updates を一時停止していても、設定としては有効のままです（[GitHub リポジトリ API 仕様](../research/repositories.md) 7章）。そのため、一時停止中の Dependabot security updates は `dependabot_security_updates: true` と一致します。一時停止は宣言できず、reco は一時停止を解除しません。

2つの設定の組み合わせは次のとおりです。

| `dependabot_alerts` | `dependabot_security_updates` | 判定 |
|---|---|---|
| `true` | 省略、`true`、`false` | 有効 |
| `false` | 省略、`false` | 有効 |
| `false` | `true` | エラー |
| 省略 | `true`、`false` | 有効 |

`dependabot_alerts: false` と `dependabot_security_updates: true` を同時に宣言できないのは、GitHub が、Dependabot alerts が無効のリポジトリで Dependabot security updates の有効化を拒否し（GitHub リポジトリ API 仕様 7章）、この状態を実現できないためです。値の誤りを先に示すのは、組み合わせが2つの値で決まるためです。Dependency graph は宣言を受け付けない設定です。

### 12.2 Secret scanning

2つの設定の組み合わせは次のとおりです。

| `secret_scanning` | `secret_scanning_push_protection` | 判定 |
|---|---|---|
| `true` | 省略、`true`、`false` | 有効 |
| `false` | 省略、`false` | 有効 |
| `false` | `true` | エラー |
| 省略 | `true`、`false` | 有効 |

`secret_scanning: false` と `secret_scanning_push_protection: true` を同時に宣言できないのは、GitHub が、Secret scanning を無効にするとリポジトリの push protection も無効にし、Secret scanning が無効のあいだはリポジトリの push protection を有効にする更新を反映しないため（GitHub リポジトリ API 仕様 5章）、この状態を実現できないためです。

2つの設定は、reco が公開リポジトリでだけ管理する設定です。

### 12.3 Private vulnerability reporting

`private_vulnerability_reporting` は、ほかの設定との組み合わせの規則を持ちません。reco が公開リポジトリでだけ管理する設定です。

### 12.4 CodeQL Default setup

`code_scanning_default_setup` は、`state`、`languages`、`query_suite`、`threat_model` の4つのキーを受け付けます。どのキーも省略でき、省略したキーは管理範囲外です（2章）。4つとも省略した `code_scanning_default_setup` は、空のマッピングとして拒否します（14.1節）。`state`、`query_suite`、`threat_model` の許容値は GitHub REST API の表記のままで、`not_configured` のような別の表記を読み替えません。

`languages` は値の一覧（2.1節）で、宣言した一覧が適用後の解析する言語になります。要素の順序に意味はなく、順序だけが違う宣言は同じ期待値です。要素は、4.2節の `patterns_allowed` と同じく、空文字列、空白だけの文字列、前後に空白を含む文字列、`null`、文字列以外の要素、同一文字列の重複を受け付けません。`patterns_allowed` と違い、空の一覧（`[]`）も受け付けません。構成の検証が終わるまでのあいだも GitHub は空の一覧を返し、言語のない構成と区別できないため、`[]` を期待値にすると適用の完了を確かめられないためです。言語の名前は検証せず、GitHub が受け付けない名前は `apply` で GitHub が拒否します。

`state: not-configured` と、`languages`、`query_suite`、`threat_model` のどれかは同時に宣言できません。未構成の Default setup は3つの値を保存せず（[GitHub Code scanning API 仕様](../research/code-scanning.md) 3章）、宣言した値を実現できないためです。値の誤りを先に示し、組み合わせの誤りはそのあとに示します。

| `state` | `languages`、`query_suite`、`threat_model` | 判定 |
|---|---|---|
| `configured` | 省略、宣言 | 有効 |
| `not-configured` | 省略 | 有効 |
| `not-configured` | どれかを宣言 | エラー |
| 省略 | 宣言 | 有効 |

同じリポジトリで `actions.permissions.enabled: false` を宣言したときは、`state: configured` と、`languages`、`query_suite`、`threat_model` のどれも宣言できません。GitHub は Actions が無効のあいだ Default setup を構成する更新を拒否し、構成済みのまま Actions を無効にすると、Actions を有効に戻すまで Default setup を未構成として扱うため（[GitHub Code scanning API 仕様](../research/code-scanning.md) 1.1）、構成済みの Default setup と無効の Actions は同時に実現できないためです。3つの設定だけの宣言も、構成済みの Default setup を前提にするため同じです。

| `actions.permissions.enabled` | `code_scanning_default_setup` | 判定 |
|---|---|---|
| `false` | 省略、`state: not-configured` だけ | 有効 |
| `false` | `state: configured`、または `languages`、`query_suite`、`threat_model` のどれかを宣言 | エラー |
| `true`、省略 | 問わない | 有効 |

4つの設定は、reco が公開リポジトリでだけ管理する設定です。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `FR-006` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub リポジトリ API 仕様](../research/repositories.md) | Repository File |
| `grounding` | [GitHub Code scanning API 仕様](../research/code-scanning.md) | Repository File |

## 13. Rulesets

`rulesets` は、リポジトリの Ruleset を名前ごとに宣言するシーケンスです。Ruleset はリポジトリリソースであり、2.1節の規則に従います。

| YAML パス（リポジトリ配下） | 型 | 許容値 | 意味 | 管理の単位 |
|---|---|---|---|---|
| `rulesets` | シーケンス | Ruleset の宣言を1件以上 | 管理する Ruleset の一覧 | なし（要素ごとに定まる） |
| `rulesets[].name` | 文字列 | 13.1節の名前 | 管理する Ruleset の名前 | Ruleset（リポジトリリソースそのもの） |
| `rulesets[].target` | 文字列 | `branch` / `tag` | Ruleset が対象にする ref の種類 | Ruleset（リポジトリリソースそのもの） |
| `rulesets[].enforcement` | 文字列 | `active` / `disabled` | ルールを強制するか | Ruleset（リポジトリリソースそのもの） |
| `rulesets[].conditions.ref_name.include` | シーケンス | 13.3節のパターンを0件以上（`[]` 可） | 対象にするブランチかタグのパターン | Ruleset（リポジトリリソースそのもの） |
| `rulesets[].conditions.ref_name.exclude` | シーケンス | 13.3節のパターンを0件以上（`[]` 可） | 対象から外すブランチかタグのパターン | Ruleset（リポジトリリソースそのもの） |
| `rulesets[].bypass_actors` | シーケンス | 13.4節の要素を0件以上（`[]` 可） | ルールを Bypass できる主体の全体 | Ruleset（リポジトリリソースそのもの） |
| `rulesets[].rules` | シーケンス | 13.5節の要素を0件以上（`[]` 可） | Ruleset が強制するルールの全体 | Ruleset（リポジトリリソースそのもの） |
| `rulesets[].state` | 文字列 | `absent` | その名前の Ruleset が存在しないこと | Ruleset（リポジトリリソースそのもの） |

- **`name` は必須で、ほかに Ruleset の値の5つのキー（`target`、`enforcement`、`conditions`、`bypass_actors`、`rules`）か `state` のどちらか一方を書く**：要素が持てるキーはこの7つだけで、`id` は受け付けない。組み合わせは 13.6節が定める
- **`state` を書かない要素では、5つのキーがどれも必須である**：省略を空のシーケンスや GitHub の既定値に補わない
- **5つのキーを書いた要素は、存在と値の宣言を兼ねる**：書いた名前の Ruleset が存在しなければ作成を計画し、存在して値が違えば値の変更を計画する
- **宣言は、その Ruleset の全体である**：`include`、`exclude`、`bypass_actors`、`rules` は一覧の全体として読む（2.1節の、要素の一覧を値とする設定の読み方）。GitHub 上の Ruleset にあって宣言にないルール、Bypass、パターンは、適用するとなくなる
- **`state: absent` を書いた要素は、存在しないことの宣言である**：書いた名前の Ruleset が存在すれば削除を計画し、存在しなければ変更は要らない
- **宣言に書かなかった名前の Ruleset は管理範囲外である**：reco は作成も変更も削除もせず、要求も送らない。`rulesets` から要素を消すことは宣言の省略であり（2.1節）、その Ruleset を削除しない

`include`、`exclude`、`bypass_actors`、`rules` の値は、それぞれ要素の **集合** です。要素の順序に意味はなく、順序だけが違う宣言は同じ期待値です。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub Rules API 仕様](../research/rules.md) | Repository File |

### 13.1 Ruleset の名前

`name` は、空でなく、印字可能な ASCII 文字（U+0020 から U+007E）だけからなり、前後に空白を持たない文字列です。空白は前後でなければ含められ、`/` や `.` も含められます。

二つの名前が同じかどうかは、ASCII の英字の大文字小文字を区別せずに比べます。同じリポジトリの `rulesets` に同じとみなされる名前が複数あれば、入力不正として拒否します。名前は `target` をまたいで一意です。

ASCII 以外の文字と制御文字を受け付けないのは、GitHub が大文字小文字のほかにアクセントの有無も同じ名前とみなし、ほかの文字の規則が分かっていないためです（[GitHub Rules API 仕様](../research/rules.md) 2章）。前後の空白を受け付けないのは、GitHub が黙って除いて保存し、宣言と保存される名前が食い違うためです（同 2章）。名前の長さは入力検証で確かめません。公式資料が上限を記載していないためです。

### 13.2 `target` と `enforcement`

`target` に書ける値は、ブランチの Ruleset の `branch` と、タグの Ruleset の `tag` です。Push の Ruleset は扱わず、`push` を受け付けません。`target` によって、書けるパターン（13.3節）、Bypass の方式（13.4節）、ルール（13.5節）が変わります。

`target` は同一性ではなく Ruleset の値の項目です（13.1節の名前は `target` をまたいで一意です）。

`enforcement` に書ける値は `active` と `disabled` です。GitHub の値には `evaluate` もありますが、reco は宣言として受け付けません。reco がサポートする個人アカウント所有のリポジトリでは、GitHub が `evaluate` を拒否するためです（[GitHub Rules API 仕様](../research/rules.md) 4.2）。

### 13.3 対象の条件

`conditions` は `ref_name` だけを持ち、`ref_name` は `include` と `exclude` の両方を持ちます。どちらも省略できず、`[]` は空集合を明示します。

書けるパターンは `target` ごとに次のとおりです。

| `target` | 書けるパターン |
|---|---|
| `branch` | `~DEFAULT_BRANCH`（デフォルトブランチ）、`~ALL`（すべてのブランチ）、`refs/heads/` で始まる文字列 |
| `tag` | `~ALL`（すべてのタグ）、`refs/tags/` で始まる文字列 |

大文字小文字を区別し、`~default_branch` や、接頭辞のない `main` と `v1` を受け付けません。`target` に合わない接頭辞（`target: branch` の `refs/tags/v1`、`target: tag` の `refs/heads/main`）も受け付けません。GitHub がこれらを拒否し、正規化もしないためです（[GitHub Rules API 仕様](../research/rules.md) 5章）。

`target: tag` の `~DEFAULT_BRANCH` は、GitHub が受け付けますが、reco は受け付けません。公式資料がタグの Ruleset での意味を記載しておらず、何に一致するかを利用者が知らないまま適用することになるためです。GitHub 上の Ruleset がこの値を持つときは、`show` が表示しますが、その表示はそのまま設定ファイルに書けません。

空文字列、空白だけの文字列、前後に空白を含む文字列、`null`、文字列以外の要素、同じ一覧の中の同じ文字列の重複は、4.2節の `patterns_allowed` と同じく受け付けません。これらの誤りは、パターンの形の誤りより先に示し、重複はパターンの形の誤りより後に示します。`include` と `exclude` に同じ文字列を書くことはできます。値を自動補完・トリミング・正規化しません。

```yaml
conditions:
  ref_name:
    include: ["~DEFAULT_BRANCH", "refs/heads/release/*"]
    exclude: []
```

`target: tag` の Ruleset の対象の条件は、たとえば次のように書きます。

```yaml
conditions:
  ref_name:
    include: ["refs/tags/v*"]
    exclude: []
```

### 13.4 Bypass

`bypass_actors` の要素は、`actor_type`、`actor_id`、`bypass_mode` を持つマッピングです。受け付ける組は次のとおりです。

| `actor_type` | `actor_id` | `bypass_mode` |
|---|---|---|
| `RepositoryRole` | `2`、`4`、`5` のどれか | `always` / `pull_request`（`target: branch` だけ） / `exempt` |
| `User` | 正の整数 | `always` / `pull_request`（`target: branch` だけ） / `exempt` |
| `Integration` | 正の整数 | `always` / `pull_request`（`target: branch` だけ） / `exempt` |
| `DeployKey` | 書かない | `always` |

- **`bypass_mode` は必須である**：GitHub の既定値（`always`）に補わない
- **`target: tag` の Ruleset では `bypass_mode` に `pull_request` を書けない**：Pull Request でだけ迂回を許す方式はブランチの Ruleset にだけ当てはまり、GitHub が `target: tag` の Ruleset の `pull_request` を拒否するためである（[GitHub Rules API 仕様](../research/rules.md) 6章）
- **`RepositoryRole` の ID は数値のまま書く**：ID とロールの対応は公開されておらず、reco は対応を持たない。`show` の表示から書き写せる。`2`・`4`・`5` に限るのは、GitHub がほかの ID を拒否するか、成否の分からない応答を返したためである（同 6章）
- **`Team` と `OrganizationAdmin` は受け付けない**：個人アカウント所有のリポジトリでは GitHub が拒否する（同 6章）
- **同じ主体を二度書けない**：`actor_type` と `actor_id` が同じ要素を二つ書くと、`bypass_mode` が違っても拒否する。GitHub は先の要素だけを残すため（同 6章）。`DeployKey` は二つ書けない

誤りは、`actor_type`、`actor_id` の有無、`actor_id` の値、`bypass_mode`（`DeployKey` の制限、`target: tag` の制限の順）、同じ主体の重複の順に示します。

### 13.5 ルール

`rules` の要素は、`type` と、型が持つなら `parameters` を持つマッピングです。受け付ける `type` は `pull_request`、`deletion`、`required_status_checks`、`non_fast_forward`、`required_signatures`、`required_linear_history`、`creation`、`update`、`required_deployments`、`code_scanning` だけです。同じ `type` の要素を二つ書けません。GitHub は、`required_status_checks` と `creation` を二つ含む Ruleset を拒否し、`non_fast_forward`、`required_signatures`、`required_linear_history`、`update` を二つ含む Ruleset を黙って一つにまとめて保存し、`required_deployments` と `code_scanning` を二つ含む Ruleset を後の要素だけで保存するためです（[GitHub Rules API 仕様](../research/rules.md) 7.3、7.4、7.5、7.6、7.7、7.8）。

`pull_request` と `code_scanning` は `target: branch` の Ruleset にだけ書けます。GitHub が `target: tag` の Ruleset の `pull_request` と `code_scanning` を拒否するためです（同 7.10）。ほかの `type` は、どちらの `target` にも書けます。GitHub が `target: tag` の Ruleset でも受け付けるためです（同 7.10）。タグに対して実際にどう効くかを reco の開発者が確かめたのは `deletion`、`creation`、`update` だけで、ほかの型の説明はブランチの Ruleset について書きます。

誤りは、`type`、`type` と `target` の組み合わせ、`parameters` の有無、`parameters` の中身、同じ `type` の重複の順に示します。

`pull_request` は、マージの前に Pull Request を経ることを求めるルールです。`parameters` は必須で、次のキーを持ちます。ほかのキーは受け付けません。GitHub は未知のキーを黙って捨てるためです（[GitHub Rules API 仕様](../research/rules.md) 7.1）。

| `parameters` のキー | 型 | 許容値 |
|---|---|---|
| `required_approving_review_count` | 整数 | `0` から `10` |
| `dismiss_stale_reviews_on_push` | 真偽値 | `true` / `false` |
| `require_code_owner_review` | 真偽値 | `true` / `false` |
| `require_last_push_approval` | 真偽値 | `true` / `false` |
| `required_review_thread_resolution` | 真偽値 | `true` / `false` |
| `allowed_merge_methods` | シーケンス | `merge` / `squash` / `rebase` を1件以上 |
| `require_extra_approval_for_unattributed_changes` | 真偽値 | `true` / `false` |

- **7つのキーはどれも省略できない**：`allowed_merge_methods` と `require_extra_approval_for_unattributed_changes` は GitHub の API では任意だが、`rules` を置き換える更新で送らなかった値を、GitHub が `["merge", "squash", "rebase"]` と `true` に戻すためである（同 7.1）。省略を管理範囲外と読むと、適用で利用者が書かなかった値に変わる
- **`allowed_merge_methods` は Pull Request をマージできる方式の集合である**：順序に意味はなく、順序だけが違う宣言は同じ期待値になる。`[]` は受け付けない。GitHub が拒否するためである（同 7.1）。値は書いたとおりに比べ、大文字小文字の違う `Merge` などを受け付けない。同じ方式を二度書けない。集合として比べるため、二つ目は意味を持たない
- **`require_extra_approval_for_unattributed_changes` は、人間の共同作業者のいない Copilot の Pull Request に、もう一つの承認を求めるか** である
- **`dismissal_restriction` と `required_reviewers` は受け付けない**：個人アカウント所有のリポジトリでは、GitHub が `dismissal_restriction` を保存せず、`required_reviewers` の空でない値を拒否するためである（同 7.1）
- **リポジトリの General のマージ方式とは突き合わせない**：General で無効にした方式だけを `allowed_merge_methods` に書いても受け付ける。GitHub も拒否しないためである（同 7.1）

誤りは、`parameters` のキー、`required_approving_review_count`、4つの真偽値、`allowed_merge_methods`（要素ごとに、値の形、定義された方式であること、同じ方式の重複）、`require_extra_approval_for_unattributed_changes` の順に示します。

`deletion` は、Bypass できる主体にだけ対象のブランチかタグの削除を許すルールです。`non_fast_forward` は、対象のブランチへの Force push を禁じるルールです。`required_signatures` は、対象のブランチに Push するコミットに検証済みの署名を求めるルールです。`required_linear_history` は、対象のブランチへの Merge commit の Push を禁じるルールです。この4つは `parameters` を書けません。GitHub は送った `parameters` を黙って捨てるためです（同 7.2、7.4、7.5）。`required_linear_history` は、リポジトリの General のマージ方式と突き合わせません。Squash merge と Rebase merge を無効にしたリポジトリでも、GitHub がこのルールを受け付けるためです（同 7.5）。

`creation` は、Bypass できる主体にだけ対象のブランチかタグの作成を許すルールです。`update` は、Bypass できる主体にだけ対象のブランチかタグの更新を許すルールです。どちらも `parameters` を書けません。`creation` は GitHub の API でも `parameters` を持たないためです（同 7.6）。`update` は、GitHub の API では `parameters` に `update_allows_fetch_and_merge` を持ちますが、GitHub が送った値を取得で返さないため、宣言しても適用後に確かめられません（同 7.6）。`enforcement: active` の Ruleset に書いても、`bypass_actors` との組み合わせは確かめません。

`required_status_checks` は、対象のブランチを更新する前に、指定したステータスチェックの成功を求めるルールです。`parameters` は必須で、次のキーを持ちます。ほかのキーは受け付けません。

| `parameters` のキー | 型 | 許容値 |
|---|---|---|
| `required_status_checks` | シーケンス | 下のチェックを0件以上（`[]` 可） |
| `strict_required_status_checks_policy` | 真偽値 | `true` / `false` |
| `do_not_enforce_on_create` | 真偽値 | `true` / `false` |

| チェックのキー | 型 | 許容値 | 省略 |
|---|---|---|---|
| `context` | 文字列 | 空でない文字列 | 不可 |
| `integration_id` | 整数 | 正の整数 | 可 |

- **3つの `parameters` のキーはどれも省略できない**：`do_not_enforce_on_create` は GitHub の API では任意だが、`rules` を置き換える更新で送らなかった値を、GitHub が `false` に戻すためである（同 7.3）
- **`context` はチェックの名前をそのまま書く**：前後の空白も大文字小文字も、書いたとおりに比べ、正規化しない。GitHub も送ったとおりに保存し、大文字小文字だけが違う名前を別のチェックとして保存する（同 7.3）。空文字列は、GitHub が拒否するため受け付けない
- **`integration_id` は発行元の GitHub App の ID である**：省略したチェックは、どの発行元のステータスも受け付ける。省略と ID の指定は別のチェックで、同じ `context` で `integration_id` だけが違うチェックは二つ書ける。reco は、その App がリポジトリにインストールされているかを確かめない
- **同じチェックを二度書けない**：`context` と `integration_id`（省略を一つの値とする）の組が同じチェックを二つ書くと拒否する。チェックの集合として比べるため（13章）、二つ目は意味を持たない
- **未知のキーは受け付けない**：GitHub も `parameters` とチェックの未知のキーを拒否する（同 7.3）

誤りは、`parameters` のキー、`required_status_checks` のチェックごとのキーと値、同じチェックの重複、`strict_required_status_checks_policy`、`do_not_enforce_on_create` の順に示します。チェックの数と `context` の長さは確かめません。上限が確かめられていないためです。

`required_deployments` は、対象のブランチに Push する前に、指定した Environment へのデプロイの成功を求めるルールです。`parameters` は必須で、次のキーだけを持ちます。

| `parameters` のキー | 型 | 許容値 |
|---|---|---|
| `required_deployment_environments` | シーケンス | Environment の名前を0件以上（`[]` 可） |

- **`required_deployment_environments` は省略できない**：`rules` を置き換える更新で送らなかった値を、GitHub が `[]` に戻すためである（同 7.7）
- **`required_deployment_environments` は値の一覧である**：宣言した一覧が適用後の一覧になり、宣言にない名前はなくなる（2.1節）。順序に意味はなく、順序だけが違う宣言は同じ期待値になる。名前を書いても、reco はその Environment を作りも消しもしない
- **名前は 11.1節の Environment の名前と同じ規則で書く**：ただし、二つの名前は綴りの完全一致で比べ、大文字小文字を区別する。GitHub がこのルールの名前を、存在する Environment の名前と綴りの完全一致で比べるためである（同 7.7）。同じ綴りの名前を二度書けない。集合として比べるため、二つ目は意味を持たない
- **`[]` は、デプロイを一つも求めないルールの宣言である**：GitHub も受け付けて保存する（同 7.7）
- **未知のキーは受け付けない**：GitHub も `parameters` の未知のキーを拒否する（同 7.7）
- **存在しない Environment の名前も入力では拒否しない**：存在するかは設定ファイルだけでは決まらないためである

誤りは、`parameters` のキー、`required_deployment_environments` の名前ごとの値の形と名前の規則、同じ名前の重複の順に示します。

`code_scanning` は、対象のブランチを更新する前に、指定したツールの Code scanning の結果を求めるルールです。`parameters` は必須で、次のキーだけを持ちます。

| `parameters` のキー | 型 | 許容値 |
|---|---|---|
| `code_scanning_tools` | シーケンス | 下のツールを1件以上 |

| ツールのキー | 型 | 許容値 |
|---|---|---|
| `tool` | 文字列 | 空でない文字列 |
| `alerts_threshold` | 文字列 | `none` / `errors` / `errors_and_warnings` / `all` |
| `security_alerts_threshold` | 文字列 | `none` / `critical` / `high_or_higher` / `medium_or_higher` / `all` |

- **`code_scanning_tools` とツールの3つのキーはどれも省略できない**：`parameters` を送らない更新を、GitHub が既存の値によらず `CodeQL` の既定のツールで保存し、しきい値の欠けたツールを拒否するためである（同 7.8）
- **`code_scanning_tools` は値の一覧である**：宣言した一覧が適用後の一覧になり、宣言にないツールはなくなる（2.1節）。ツールは3つのキーの組の集合として比べ、順序に意味はない。`[]` は受け付けない。GitHub が拒否するためである（同 7.8）
- **`tool` はツールの名前をそのまま書く**：前後の空白も大文字小文字も、書いたとおりに比べ、正規化しない。GitHub も送ったとおりに保存し、`CodeQL` と `codeql` を別のツールとして保存する（同 7.8）。空文字列は、GitHub が拒否するため受け付けない。CodeQL の Default setup の結果は `CodeQL` という名前で記録される（[GitHub Code Scanning API 仕様](../research/code-scanning.md)）
- **存在しないツールの名前も入力では拒否しない**：GitHub も名前を確かめずに保存するため（同 7.8）、reco にも確かめる手段がない。綴りを誤ると、どの結果もそのツールの結果にならない
- **同じ `tool` を二度書けない**：`tool` を綴りの完全一致で比べ、同じ `tool` のツールを二つ書くと、しきい値が違っても拒否する。一つのツールに二組のしきい値を求める宣言は、意味が定まらないためである。GitHub は二つのまま保存する（同 7.8）
- **CodeQL の Default setup（12章）と組み合わせる必要はない**：同じリポジトリに `code_scanning_default_setup` を書かなくても、`code_scanning` を書ける
- **未知のキーは受け付けない**：GitHub も、ツールの未知のキーを拒否する（同 7.8）

誤りは、`parameters` のキー、`code_scanning_tools` の件数、ツールごとのキーと値、同じ `tool` の重複の順に示します。

```yaml
rules:
  - type: pull_request
    parameters:
      required_approving_review_count: 1
      dismiss_stale_reviews_on_push: true
      require_code_owner_review: false
      require_last_push_approval: false
      required_review_thread_resolution: true
      allowed_merge_methods: [squash, rebase]
      require_extra_approval_for_unattributed_changes: true
  - type: deletion
  - type: non_fast_forward
  - type: required_signatures
  - type: required_linear_history
  - type: required_status_checks
    parameters:
      required_status_checks:
        - context: "test"
        - context: "lint"
          integration_id: 15368
      strict_required_status_checks_policy: true
      do_not_enforce_on_create: false
  - type: required_deployments
    parameters:
      required_deployment_environments: ["staging"]
  - type: code_scanning
    parameters:
      code_scanning_tools:
        - tool: "CodeQL"
          alerts_threshold: errors
          security_alerts_threshold: high_or_higher
```

`rules: []` は、ルールを一つも持たない Ruleset の宣言です。

### 13.6 存在しないことの宣言

`state` に書ける値は `absent` だけで、値の規則は 10.3節と同じです。Ruleset の値の5つのキーと `state` の組み合わせは次のとおりです。

| 5つのキー | `state` | 判定 |
|---|---|---|
| すべて指定 | 省略 | 有効。存在し、値を伴うことの宣言 |
| すべて省略 | `absent` | 有効。存在しないことの宣言 |
| 一部またはすべて省略 | 省略 | エラー |
| 一つ以上指定（中身を問わない） | `absent` | エラー |
| 省略または指定 | `absent` 以外 | エラー |

誤りは、`name`、`state`、5つのキーとの組み合わせ、キーの中身の順に示します。組み合わせの誤りは、5つのキーのうち上の並びで最初に書かれたキーを示します。

`state` を書かず、5つのキーのどれかが欠けた要素は、欠けたキーのうち上の並びで最初のものを示して拒否し、`state: absent` を案内しません。キーを書き忘れた利用者を削除へ誘導しないためです。`rules: []` や `bypass_actors: []` は空の集合の宣言であり、存在しないことの宣言になりません。

```yaml
rulesets:
  - name: legacy
    state: absent
```

同じ名前の要素を、値の宣言と存在しないことの宣言に分けて書くことはできません。13.1節の名前の重複として拒否します。

## 14. 入力検証と対象名

入力検証では、YAML の構造・値の形式と、宣言されたリポジトリ名・重複の条件を確認します。不正な入力は、問題の箇所と理由を示して拒否します。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-002` | Functional Requirement |

### 14.1 YAML の形式と値

| 条件 | 判定 |
|---|---|
| マッピングのキー | 定義された文字列のキーだけを受理。未知のキーと文字列以外のキーを拒否 |
| 真偽値 | タグを明示しない、引用符のない小文字の `true` / `false` だけを受理。引用符付き、`True` / `FALSE`、`yes` / `no`、数値などは拒否 |
| 整数 | タグを明示しない、引用符のない10進の表記（`0`、または `0` 以外の数字で始まる数字の列）だけを受理。引用符付き、小数、16進・8進、先頭の `0`、符号付き、`_` を含む表記は拒否 |
| 文字列の列挙値 | 定義された文字列に完全一致する場合だけ受理。引用符の有無は意味を変えない |
| 文字列 | 型が文字列と定められた場所では文字列を要求。数値・真偽値・`null` から暗黙に変換しない。引用符のない `yes`、`no`、`on`、`off` は、`Yes` や `ON` のように大文字を含む綴りも、その綴りの文字列として扱う。変数の `value`、`general.description`、`general.homepage`、`general.default_branch` では、引用符のない数値・真偽値・日付に、引用符で囲んだ表記を直し方として添える。`general.topics` の要素では、引用符で囲めば名前の規則に合うときに限り添える |
| `null` と値なし | どの位置でも拒否 |
| 同一マッピング内の重複キー | 拒否。`name` と `"name"` のように表記が違っても同じキーとみなし、後勝ちで上書きしない |
| 空のシーケンス・マッピング | `repositories: []`、`environments: []`、`variables: []`、空のリポジトリごとの宣言、空の `general` などを拒否。`rulesets: []` と `code_scanning_default_setup.languages: []` も拒否する。`general.topics: []`、`patterns_allowed: []`、`deployment_branch_policy.patterns: []`、`reviewers: []`、Ruleset の `include: []`、`exclude: []`、`bypass_actors: []`、`rules: []`、`required_status_checks: []`、`required_deployment_environments: []` は例外として有効 |
| 関連する設定の欠落・矛盾 | 拒否。必要な設定の組み合わせを示す |
| コメント | 受理し、読み飛ばす。ファイルの先頭に書いた設定ファイルの JSON Schema の指定（`# yaml-language-server: $schema=...` など）も、ほかのコメントと同じく読み飛ばす |
| YAML 文書数 | 1ファイルに1文書だけを許可。文書がない場合（空のファイル、コメントだけのファイル）と複数文書を拒否 |
| YAML のアンカー（anchor）、エイリアス（alias）、マージキー（merge key） | 拒否。宣言の共有・継承を認めない。共有と継承は実装を複雑にするうえ、利用者にとっても扱いにくい概念であるため。便利な場面はあるが、今は扱わない |
| 明示的なタグ（`!!bool`・`!!str` などの標準タグ、`!custom` などの独自タグ、非特定タグ `!`） | 拒否。値の型や受理条件をタグで上書きできないようにする |
| 文字コード | UTF-8 だけを受理。UTF-16 などほかの符号化を拒否 |

真偽値の受理可否は、YAML パーサーが最終的に真偽値へ変換したかどうかだけでは判断しません。たとえば YAML 1.1 の解釈により `yes` が真偽値となるパーサーであっても、reco は受け付けません。

型が文字列と定められた場所で `yes`、`no`、`on`、`off` を引用符なしでも文字列として扱うのは、YAML 1.2 のコアスキーマ（Core Schema）が、これらを真偽値ではなく文字列と解釈するためです。引用符のない数値や `true` の拒否は、文字列でない値を暗黙に文字列へ変換しないための規則で、初めから文字列と解釈されるこれらの値には当たりません。

真偽値を書くつもりだったと読める表記は、拒否の理由に直し方を添えます。引用符で囲んだ `true` / `false`（大文字小文字を問わない）には引用符を外した小文字の値を、引用符のない `True` / `TRUE` / `False` / `FALSE` には小文字の値を示します。`yes` や数値などには直し方を添えません。どの真偽値を意図したかが表記から決まらないためです。

次の例は、必要な親要素とほかの設定が適正に存在する場合の個々の値の判定です。

| 部分例 | 判定 |
|---|---|
| `allow_auto_merge: true` | 有効 |
| `allow_auto_merge: "true"` | エラー（文字列） |
| `allow_auto_merge: TRUE` | エラー（受理する表記ではない） |
| `allow_auto_merge: !!bool "true"` | エラー（明示タグ） |
| `allow_squash_merge: false`、`allow_merge_commit: false`、`allow_rebase_merge: false` を同時に宣言 | エラー（3つのマージ方式をすべて無効にできない） |
| `squash_merge_commit: {title: PR_TITLE}` | エラー（`message` が必要） |
| `squash_merge_commit: {title: COMMIT_OR_PR_TITLE, message: PR_BODY}` | エラー（GitHub が受け付けない組み合わせ） |
| `squash_merge_commit: {title: pr_title, message: PR_BODY}` | エラー（定義された文字列に完全一致しない） |
| `description: ""` | 有効（説明を持たないことの宣言） |
| `description: yes` | 有効（`"yes"` と同じ値） |
| `description: ~` | エラー（`null`。`""` を直し方として示す） |
| `description: " "` | エラー（空白類だけ） |
| `description: "a\nb"` | エラー（制御文字） |
| `homepage: "not a url"` | 有効（URL の形は検証しない） |
| `homepage: 2026` | エラー（文字列ではない。`"2026"` を直し方として示す） |
| `allowed_actions: "selected"` | 値の形式は有効。ただし `selected_actions` の3項目も必要 |
| `access_level: organization` | エラー（宣言で受け付ける値ではない） |
| `approval_policy: FIRST_TIME_CONTRIBUTORS` | エラー（定義された文字列に完全一致しない） |
| `days: 30` | 有効 |
| `days: "30"` | エラー（引用符付き） |
| `days: 0` | エラー（正の整数ではない） |
| `run_workflows_from_fork_pull_requests: false` と `send_secrets_and_variables: true` を同時に宣言 | エラー（実行を許可しないまま、Secrets と Variables の送信を有効にできない） |
| `reviewers: []` | 有効（担当者がいないことの宣言） |
| `reviewers: [{type: Team, id: 42}]` | エラー（`Team` は受け付けない） |
| `reviewers: [{type: User, id: "1234567"}]` | エラー（引用符付き） |
| `reviewers` に7件の要素 | エラー（6件まで） |
| `reviewers: []` と `prevent_self_review: true` を同時に宣言 | エラー（担当者がいない Environment に `prevent_self_review` を設定できない） |
| `wait_timer: 0` | 有効（待機時間がないことの宣言） |
| `wait_timer: 43200` | エラー（`43199` まで） |
| `wait_timer: 2.0` | エラー（小数） |
| `can_admins_bypass: false` | 有効（管理者による迂回を禁止することの宣言） |
| `can_admins_bypass: "false"` | エラー（文字列） |
| `value: "1.27"`（変数の値） | 有効 |
| `value: 1.27`（変数の値） | エラー（文字列ではない。`"1.27"` を直し方として示す） |
| `value: ""`（変数の値） | エラー（空文字列） |
| `value: ~`（変数の値） | エラー（`null`） |
| `use_default: false` だけ（`oidc_subject`） | エラー（key が必要） |
| `use_default: true` と `include_claim_keys: [repo]`（`oidc_subject`） | エラー（既定の形を使うときは key を指定できない） |
| `include_claim_keys: [repo, job-workflow]` | エラー（`-` は claim key の形式に合わない） |
| `include_claim_keys: [Repo]` | 値の形式は有効。GitHub が受け付けないため、`apply` の更新操作が失敗する |
| `enabled: false`（`actions.permissions`）と `code_scanning_default_setup: {state: configured}` を同時に宣言 | エラー（Actions が無効のあいだ Default setup を構成できない） |
### 14.2 リポジトリ名と重複

`name` は、`OWNER` と `REPO` を一つの `/` で区切った `OWNER/REPO` 形式の文字列です。`OWNER` と `REPO` はともに空ではなく、ASCII の英数字と `-`、`_`、`.` だけからなり、`.` と `..` ではありません。このため、空白、制御文字、ASCII 以外の文字を含む名前は受け付けません。URL や、末尾に `.git` を付けたクローン用の表記（`.GIT` のように大文字小文字が異なるものを含む）は受け付けません。この値は名前による **リポジトリ指定** であり、GitHub のリポジトリ ID や、実体の存在確認を表すものではありません。

GitHub は所有者名・リポジトリ名を大文字小文字非依存で扱います。このため、reco はリポジトリ指定どうしを、所有者名とリポジトリ名の大文字小文字を区別せずに比較し、一致するものを同一とみなします。同一の設定宣言に同一とみなされる `name` が複数ある場合は、同一文字列か **大文字小文字だけが異なるか** を問わず入力時に拒否します。たとえば `Example/Project-A` と `example/project-a` を同一の設定宣言に並べることはできません。

表記が異なる名前がリネーム・移転などによって GitHub 上の同一リポジトリ ID を指すかどうかは、YAML の検証では判定しません。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `grounding` | [GitHub REST API 共通仕様](../research/rest-api.md) | Repository File |
| `grounding` | [GitHub リポジトリ API 仕様](../research/repositories.md) | Repository File |

## 15. References

- [要求定義](requirements.md)
- [設定ごとの設計](../design/settings/README.md)
- [GitHub REST API 共通仕様](../research/rest-api.md)
- [GitHub リポジトリ API 仕様](../research/repositories.md)
- [GitHub Actions 権限 API 仕様](../research/actions-permissions.md)
- [GitHub Actions OIDC API 仕様](../research/actions-oidc.md)
- [GitHub Actions 変数 API 仕様](../research/actions-variables.md)
- [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md)
- [GitHub Rules API 仕様](../research/rules.md)
- [YAML 1.2.2 Specification](https://yaml.org/spec/1.2.2/)
