# GitHub Rules API 仕様

本ドキュメントは、GitHub REST API の「REST API endpoints for rules」のうち、reco が利用するリポジトリ単位の Ruleset のエンドポイントの外部契約を整理します。対象は、Ruleset の一覧・取得・作成・更新に必要な権限、HTTP 応答、フィールドと、Ruleset が持つ対象の条件、Bypass、ルールの形です。すべてのエンドポイントに共通する仕様は [GitHub REST API 共通仕様](rest-api.md) が扱います。記述の前提（根拠とする API バージョン、注釈の意味）は [Research](README.md) に従います。

## 1. 必要な権限と HTTP 応答

GitHub App の権限の一覧では、一覧と取得が Metadata の read、作成・更新・削除が Administration の write に分類されています。OAuth app のトークンと personal access token (classic) に要る scope は、エンドポイントのドキュメントに記載がありません。

| 用途 | メソッド・パス | GitHub App の権限 |
|---|---|---|
| Ruleset の一覧 | `GET /repos/{owner}/{repo}/rulesets` | Metadata: read |
| Ruleset の取得 | `GET /repos/{owner}/{repo}/rulesets/{ruleset_id}` | Metadata: read |
| Ruleset の作成 | `POST /repos/{owner}/{repo}/rulesets` | Administration: write |
| Ruleset の更新 | `PUT /repos/{owner}/{repo}/rulesets/{ruleset_id}` | Administration: write |
| Ruleset の削除 | `DELETE /repos/{owner}/{repo}/rulesets/{ruleset_id}` | Administration: write |

| メソッド・パス | 正常応答 | ドキュメントに記載されたその他の応答 |
|---|---|---|
| `GET .../rulesets` | `200` | `404`、`500` |
| `GET .../rulesets/{ruleset_id}` | `200` | `404`、`500` |
| `POST .../rulesets` | `201` | `404`、`422` 検証の失敗、`500` |
| `PUT .../rulesets/{ruleset_id}` | `200` | `404`、`422` 検証の失敗、`500` |
| `DELETE .../rulesets/{ruleset_id}` | `204` | `404`、`500` |

Ruleset を利用できる料金プランとリポジトリの公開範囲は、エンドポイントのドキュメントに記載がありません。Ruleset の概要のドキュメントは、一つのリポジトリに Ruleset を75個まで置けると記載しています。

Ruleset の作成と管理の手順は、設定画面の左のサイドバーの「Code, planning, and automation」の欄で **Rulesets** を押し、さらに **Rulesets** を押して Ruleset の一覧のページを開くと記載しています。同じ管理の手順のうち Insights を開く手順は、「Code and automation」の欄の **Rules** から **Insights** を開くと記載しており、サイドバーの欄と項目の名前は手順によって違います。

> [!NOTE]
> 次は、reco の開発者が `repo` scope を持つ personal access token (classic) で実際の動作を確認した事項です（個人アカウント所有のリポジトリで、所有者のトークンで確認）。
>
> - 非公開リポジトリ：GitHub Free の個人アカウントが所有する非公開リポジトリでは、一覧、取得、作成（`enforcement` が `disabled` でも `active` でも）、ブランチに適用されるルールの取得（`GET .../rules/branches/{branch}`）が、どれも `403` を返した。本文の `message` は `Upgrade to GitHub Pro or make this repository public to enable this feature.` だった
> - 公開リポジトリ：一覧、取得、作成、更新、削除ができた。削除は `204` を返した
> - 存在しない `ruleset_id`：取得は `404`（`message` は `Not Found`）を返した。削除した Ruleset の取得も `404` だった。削除した Ruleset の `id` への削除も `404`（`message` は `Not Found`）を返した
> - 削除の応答と影響：本文を送らない削除は `204` を返し、応答に本文はなかった。削除の前後で、同じリポジトリのほかの Ruleset の取得の本文、`GET /repos/{owner}/{repo}` のマージ方式、マージメッセージ、リポジトリ機能のフィールド、デフォルトブランチの Branch protection の取得の本文は変わらなかった
> - `500` の応答：`bypass_actors` に `actor_type: RepositoryRole`、`actor_id: 999` を含む更新は `500` を返し、本文はなかった。同じ要求で送ったほかの変更（`rules`）も反映されず、直後の取得は要求の前と一致した

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [REST API endpoints for rules](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10) | External Document |
| `grounding` | [Permissions required for GitHub Apps](https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps?apiVersion=2026-03-10) | External Document |
| `grounding` | [About rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/about-rulesets) | External Document |
| `grounding` | [Creating rulesets for a repository](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/creating-rulesets-for-a-repository) | External Document |
| `grounding` | [Managing rulesets for a repository](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/managing-rulesets-for-a-repository) | External Document |

## 2. Ruleset の名前と ID

Ruleset は、GitHub が付ける整数の `id` と、作成で必須の `name` を持ちます。名前がリポジトリの中で一意か、大文字小文字を区別するか、更新で `id` が変わるかは、記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで確認）。
>
> - 同じ名前：すでにある名前で作成すると `422` を返し、本文の `errors` は `["Name must be unique"]` だった。Ruleset は作られなかった
> - 大文字小文字：大文字小文字だけが違う名前（`reco-check-001-a` に対する `RECO-CHECK-001-A`、`reco-check-001-ÄÖ` に対する `reco-check-001-äö`）の作成も、同じ `422` だった。ほかの Ruleset と大文字小文字だけが違う名前への名前の変更も `422` だった。自分自身の名前の大文字小文字を変える名前の変更は `200` で反映された
> - `target` の違い：`target` が `branch` の Ruleset と同じ名前と、大文字だけが違う名前で、`target` が `tag` の Ruleset を作ると、どちらも同じ `422` を返した
> - 前後の空白：先頭か末尾に半角空白を付けた名前は、空白を除いた名前で作られた。空白を除くとすでにある名前と同じになる名前の作成は `422`（`Name must be unique`）だった。途中の連続した半角空白は、送ったとおりに保存された
> - 空の名前：`422` を返し、`errors` は `["Name cannot be empty"]` だった
> - `id`：作成の応答の `id` は、直後の取得、一覧と一致した。`enforcement` だけの更新と、名前の変更の前後で、`id` は変わらなかった。Ruleset を削除して同じ名前で作り直すと、別の `id` になり、元の `id` の取得は `404` を返した

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |

## 3. Ruleset の一覧と取得

### 3.1 `GET .../rulesets`

- 用途：リポジトリの Ruleset の一覧の取得
- クエリパラメータ：`per_page`（既定 `30`、最大 `100`）、`page`（既定 `1`）、`includes_parents`（既定 `true`。リポジトリより上位で構成され、リポジトリに適用される Ruleset を含める）、`targets`（`branch`、`tag`、`push` をカンマで区切って絞る）
- 応答：3.2 の Ruleset の配列

要素の並び順、ページの終わりの判定方法、一覧の要素が 3.2 のどのフィールドを含むかは、記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで確認）。
>
> - 要素のフィールド：一覧の要素は `id`、`name`、`target`、`source_type`、`source`、`enforcement`、`node_id`、`_links`、`created_at`、`updated_at` だけを含み、`conditions`、`rules`、`bypass_actors`、`current_user_can_bypass` を含まなかった
> - ページング：`per_page=2` で Ruleset が11個のとき、各ページが2件（最後のページは1件）を返した。応答ヘッダー `Link` は `/repositories/{repository_id}/rulesets?...` の形の URL を持ち、最後のページには `next` がなかった。全ページの要素を合わせると、`per_page=100` の一覧と同じ要素が同じ順に並び、重複はなかった
> - 並び順：名前の順だった。大文字で始まる名前が、小文字で始まる名前より先に並んだ（11件の1例）
> - `includes_parents`：個人アカウント所有のリポジトリでは、指定しない一覧と `includes_parents=false` の一覧が一致し、どの要素も `source_type` が `Repository`、`source` が `{owner}/{repo}` だった。Organization 所有の第三者の公開リポジトリでは、指定しない一覧に `source_type` が `Organization`、`source` が Organization の名前の要素が加わり、`includes_parents=false` の一覧はそれを含まなかった
> - `targets`：`targets=tag` は、`target` が `branch` の Ruleset だけを持つリポジトリで空の配列を返した

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get all repository rulesets](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#get-all-repository-rulesets) | External Document |

### 3.2 `GET .../rulesets/{ruleset_id}`

- 用途：一つの Ruleset の取得
- クエリパラメータ：`includes_parents`（既定 `true`）

| 応答フィールド | 型・値 | 必須 |
|---|---|---|
| `id` | integer | 必須 |
| `name` | 文字列 | 必須 |
| `target` | `branch` / `tag` / `push` / `repository` | 任意 |
| `source_type` | `Repository` / `Organization` / `Enterprise` | 任意 |
| `source` | 文字列（所有元の名前） | 必須 |
| `enforcement` | `disabled` / `active` / `evaluate` | 必須 |
| `bypass_actors` | 6章の Bypass の配列 | 任意 |
| `current_user_can_bypass` | `always` / `pull_requests_only` / `never` / `exempt` | 任意 |
| `conditions` | 5章の対象の条件。`null` を取り得る | 任意 |
| `rules` | 7章のルールの配列 | 任意 |
| `node_id`、`_links`、`created_at`、`updated_at` | 文字列ほか | 任意 |

ドキュメントは、機密の漏洩を防ぐため、`bypass_actors` は要求した利用者が Ruleset への書き込みのアクセスを持つ場合に限り返すと記載しています。`current_user_can_bypass` は、要求した利用者がその Ruleset を Bypass できる種類を表し、リポジトリ単位のエンドポイントでだけ返ります。`enforcement` の `evaluate` は GitHub Enterprise でだけ利用できると記載されています。OpenAPI 記述は、応答の中の項目について、Bypass の要素では `actor_type` だけを、ルールの要素では `type` だけを必須とし（`parameters` を必須としない）、`ref_name` の `include` と `exclude` も必須としません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで確認）。
>
> - 所有者のトークン：Admin ロールの所有者のトークンでは、取得の本文は `bypass_actors` を含んだ。Bypass がないときは、フィールドが欠けず `[]` を返した
> - 書き込みのアクセスがないとき：第三者の公開リポジトリ（`cli/cli`、`microsoft/vscode`、`github/docs`）の Ruleset の取得は `200` を返し、本文は `bypass_actors` のフィールドを含まなかった。`current_user_can_bypass` は `never` だった。`conditions` と `rules` は含んだ
> - 上位の Ruleset：Organization が所有する Ruleset を、それが適用されるリポジトリのこのエンドポイントで取得すると、`includes_parents` を指定しなければ `200`、`includes_parents=false` では `404` を返した
> - `conditions` の形：`conditions` を送らずに作った Ruleset の取得は、`conditions` に `{}` を返した（5章）
> - フィールドの欠落：所有者のトークンでの取得は、`target`、`conditions`、`rules` を含んだ。作成の直後と、`rules` を置き換える更新の直後に3回ずつ続けて読んだ取得でも、`id`、`name`、`target`、`enforcement`、`conditions`、`rules`、`bypass_actors` のどれも欠けなかった
> - 中の項目の欠落：`RepositoryRole`、`User`、`Integration`、`DeployKey` の Bypass と、`pull_request`、`required_status_checks`、`required_deployments`、`code_scanning` のルールを持つ Ruleset の、作成の応答と取得は、Bypass のどの要素も `actor_id`、`actor_type`、`bypass_mode` を含み（`DeployKey` は `actor_id: null`）、`ref_name` は `include` と `exclude` を、4つのルールは `parameters` を含んだ。既存の2つの Ruleset の取得も同じだった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#get-a-repository-ruleset) | External Document |

## 4. Ruleset の作成と更新

### 4.1 `POST .../rulesets`

- 用途：リポジトリへの Ruleset の追加

| 本文フィールド | 型・値 | 指定条件 | 意味 |
|---|---|---|---|
| `name` | 文字列 | 必須 | Ruleset の名前 |
| `target` | `branch` / `tag` / `push` | 任意（既定 `branch`） | Ruleset の対象 |
| `enforcement` | `disabled` / `active` / `evaluate` | 必須 | 強制の段階 |
| `bypass_actors` | 6章の Bypass の配列 | 任意 | ルールを Bypass できる主体 |
| `conditions` | 5章の対象の条件 | 任意 | Ruleset を適用する ref |
| `rules` | 7章のルールの配列 | 任意 | Ruleset のルール |

応答の本文は 3.2 と同じ形です。省略したフィールドの扱いは記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで確認）。
>
> - 作成の応答：`201` を返し、本文は Ruleset の全体（`bypass_actors` と `current_user_can_bypass` を含む）だった。本文は、直後の取得の本文と `updated_at` を含めて一致した
> - 省略したフィールド：`name` と `enforcement` だけで作成すると、`target` は `branch`、`bypass_actors` は `[]`、`conditions` は `{}`、`rules` は `[]` で作られた。`bypass_actors` だけを省略した作成でも `bypass_actors` は `[]` だった
> - 空の配列の明示：`include: []`、`exclude: []`、`bypass_actors: []`、`rules: []` を送った作成は `201` を返し、どれも `[]` で作られた
> - ルールの順序：作成の応答と取得は、送った `rules` の順を保った（2例）
> - 作成直後の取得：作成（5回）の直後の取得と一覧は、どれも作成した Ruleset を含み、取得の本文は作成の応答と一致した。reco の `apply` による作成（3回）は、どれも更新後の観測で作成した Ruleset を確かめて完了した。要求を数えた1回では、`201` の直後の一覧と取得が作成した Ruleset を返し、観測し直しは起きなかった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |

### 4.2 `PUT .../rulesets/{ruleset_id}`

- 用途：Ruleset の更新
- 本文フィールド：4.1 と同じフィールドを持ち、どれも任意である。`target` に既定値はない

応答の本文は 3.2 と同じ形です。省略したフィールドを保持するか、送った配列が既存の配列を置き換えるかは、記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで確認）。
>
> - 更新の応答：`200` を返し、本文は Ruleset の全体だった。本文は、直後の取得の本文と一致した。更新（10回）の直後の取得と一覧は、どれも更新後の値（一覧は `updated_at`）を返した。reco の `apply` による `name` を除いた全体の更新（6回）は、どれも更新後の観測で宣言した値を確かめて完了した。要求を数えた1回では、`200` の直後の取得が更新後の値を返し、観測し直しは起きなかった
> - 省略したフィールド：`rules`、`bypass_actors`、`conditions` のいずれか一つを省略した更新は、省略したフィールドの既存の値を保持した。`rules` を省略した更新では、`pull_request` の任意のパラメータ（7.1）の既定でない値も保持された。`enforcement` だけ、`name` だけの更新も、ほかのフィールドを保持した
> - 送った配列：`rules` は既存の配列を置き換えた。`pull_request` と `deletion` を持つ Ruleset に `deletion` だけを送ると、`pull_request` は消えた。`rules: []` と `bypass_actors: []` は、どちらも空の配列を保存した
> - ルールの順序：取得が返す `rules` の順は、送った順と違う場合があった。`[deletion, pull_request]` を送って `[pull_request, deletion]` を返した例と、`[pull_request, deletion]` を送って `[deletion, pull_request]` を返した例がある。`[non_fast_forward, deletion, creation]` を送ると、`[deletion, non_fast_forward, creation]` を返した例と `[deletion, creation, non_fast_forward]` を返した例がある。更新の応答と直後の取得の順は一致した
> - `evaluate`：個人アカウント所有のリポジトリで `enforcement: evaluate` を送ると `422` を返し、`errors` は `["Enforcement evaluate option is not supported on this plan. Please upgrade to Enterprise to enable it."]` だった
> - 同じ種類のルール：`deletion` を二つ送ると `200` を返し、一つにまとめて保存した。`pull_request` を二つ送ると `422` を返し、`errors` は `["Invalid rule 'pull_request': "]` だった
> - 未知のルールの種類：`type: no_such_rule` のルールは `422` を返し、`message` は `Invalid request.\n\nInvalid property /rules/0: data matches no possible input. See \`documentation_url\`.` だった
> - リポジトリのほかの設定：`pull_request` の `allowed_merge_methods` を `["squash"]` にする更新と、`enforcement` を `active` にして `deletion` だけを送る更新の前後で、`GET /repos/{owner}/{repo}` のマージ方式（`allow_squash_merge`、`allow_merge_commit`、`allow_rebase_merge`）、`allow_auto_merge`、`delete_branch_on_merge`、`allow_update_branch`、マージメッセージの4つのフィールドと、デフォルトブランチの Branch protection の取得の本文は変わらなかった
> - `name` を除いた全体：`name` を送らず、`target`、`enforcement`、`conditions`、`bypass_actors`（`DeployKey` の `actor_id: null` を含む）、`rules`（必須の5項目だけの `pull_request` と `parameters` のない `deletion`）をすべて送った更新は `200` を返し、`name` と `id` を保ったまま、送った値で置き換えた
> - 存在しない `ruleset_id`：削除した Ruleset の `id` への更新は `404`（`message` は `Not Found`）を返した
> - `target` の変更：`target` を `branch` から `tag`（`conditions` を `refs/tags/` の名前に変えて）へ、`tag` から `branch` へ変える更新は、どちらも `200` で反映され、`id` は変わらなかった。`tag` から `branch` へ変えながら `target: tag` では受け付けない `code_scanning`（7.10）を足す更新と、`branch` から `tag` へ戻しながら `code_scanning` を外す更新も、どちらも `200` で反映され、`id` は変わらなかった。`refs/heads/` の名前の `conditions` のまま `tag` に変える更新と、`deletion` と `pull_request` を持つまま `push` に変える更新は `422` だった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Update a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#update-a-repository-ruleset) | External Document |

## 5. 対象の条件

`conditions.ref_name` は、`include` と `exclude` の文字列の配列を持ちます。`include` のパターンのどれかに一致し、`exclude` のパターンのどれにも一致しない ref が対象です。`include` は、デフォルトブランチを表す `~DEFAULT_BRANCH` と、すべてのブランチを表す `~ALL` も受け付けます。Ruleset の作成のドキュメントは、パターンに `fnmatch` の構文を使え、`*` はディレクトリの区切り（`/`）に一致しないと記載しています。`include` と `exclude` が必須か、`refs/heads/` のない名前を正規化するかは、記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで、`target: branch` で確認）。
>
> - 特別な値：`~DEFAULT_BRANCH` と `~ALL` は、送ったとおりに保存され、取得で返った。`~default_branch` は `422` を返し、`errors` は `["Invalid target patterns: '~default_branch'"]` だった
> - `refs/heads/` のない名前：`include` の `reco-check-001`、`exclude` の `reco-check-x` は、どちらも `422`（`Invalid target patterns: '...'`）を返し、正規化されなかった
> - `refs/tags/` の名前：`include` の `refs/tags/reco-check-017-*` は `422`（`Invalid target patterns: 'refs/tags/reco-check-017-*'`）を返した
> - 空の配列：`include: []` と `exclude: []` は `200` を返し、どちらも `[]` で保存された
> - `exclude` の欠落：`ref_name` に `include` だけを送ると `422` を返し、`errors` は ``["Missing required parameter `exclude`"]`` だった
> - `conditions: {}`：`200` を返し、`conditions` は `{}` で保存された
> - 順序と重複：`include` と `exclude` は送った順のまま返った。`include` に同じ名前を二つ送ると、二つのまま保存された
> - デフォルトブランチの切り替え：`include` に `~DEFAULT_BRANCH` を持つ Ruleset の取得の値は、`PATCH /repos/{owner}/{repo}` でデフォルトブランチを切り替えた前後で変わらなかった。ブランチに効くルールを返す `GET /repos/{owner}/{repo}/rules/branches/{branch}` では、その Ruleset のルールが新しいデフォルトブランチに効き、元のブランチには効かなくなった（[GitHub リポジトリ API 仕様](repositories.md) 10章）
> - アーカイブ済みのリポジトリ：Ruleset の一覧と取得は、アーカイブの前と同じ値を返した。作成、更新、削除は `403`（`Repository was archived so is read-only.`）で、削除は存在しない ID でも同じだった（[GitHub リポジトリ API 仕様](repositories.md) 11章）

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで、`target: tag` で確認）。
>
> - `refs/tags/` の名前：`include` の `refs/tags/reco-check-014-*` は `201` で作成され、送ったとおりに保存された。作成、取得、`include`・`exclude` と `rules` を変える更新、削除は、`target: branch` と同じ応答（`201`、`200`、`200`、`204`）だった
> - 特別な値：`~ALL` と `~DEFAULT_BRANCH` は、どちらも `201` で保存された
> - `~ALL` の一致：`include: ["~ALL"]` と `deletion` を持ち、Bypass のない `active` の Ruleset があると、`refs/tags/reco-check-all-1` の削除（`DELETE .../git/refs/tags/...`）は `422`（`Repository rule violations found` と `Cannot delete this tag`）だった。同じ Ruleset の `include` を一致しない `refs/tags/reco-check-none-*` に変えると、削除は `204` だった。作成と取得の応答の本文は、`target` の値のほかは `target: branch` と同じ形だった
> - 接頭辞のない名前と `refs/heads/` の名前：`reco-check-014-*` と `refs/heads/reco-check-014-*` は、どちらも `422`（`Invalid target patterns: '...'`）だった
> - `conditions: {}`：`201` で、`{}` のまま保存された

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |
| `grounding` | [Creating rulesets for a repository](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/creating-rulesets-for-a-repository) | External Document |

## 6. Bypass

`bypass_actors` の要素は、次のフィールドを持ちます。

| フィールド | 型・値 | 指定条件 | 意味 |
|---|---|---|---|
| `actor_type` | `Integration` / `OrganizationAdmin` / `RepositoryRole` / `Team` / `DeployKey` / `User` | 必須 | Bypass できる主体の種類 |
| `actor_id` | integer、`null` を取り得る | `Integration`、`RepositoryRole`、`Team`、`User` で必須 | 主体の ID。`OrganizationAdmin` では無視され、`DeployKey` では `null` にする |
| `bypass_mode` | `always` / `pull_request` / `exempt` | 任意（既定 `always`） | Bypass できる場面 |

ドキュメントは、`OrganizationAdmin` は個人アカウントのリポジトリには当てはまらないと記載しています。`bypass_mode` の `pull_request` は、Pull Request でだけ Bypass できることを表し、`DeployKey` には当てはまらず、ブランチの Ruleset にだけ当てはまります。`exempt` は、その主体にルールを実行せず、Bypass の監査記録も作らないことを表します。`RepositoryRole` の `actor_id` がどのロールを指すかは、記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（個人アカウント所有の公開リポジトリで確認）。
>
> - `RepositoryRole`：`actor_id` が `2`、`4`、`5` は `200` で保存された。`1` と `3` は `422`（`Actor base role does not have write permissions`）、`6` は `422`（`Invalid bypass actor: ...`）、`999` は `500` を返した（1章）。`actor_id` を省略すると `422`（`actor_id is required for RepositoryRole`）だった。Admin ロールの所有者のトークンでの取得では、`actor_id: 5`、`bypass_mode: always` の Bypass を持つ Ruleset の `current_user_can_bypass` が `always`、Bypass のない Ruleset では `never` だった
> - `Integration`：同じリポジトリの既存の Ruleset に登録されていた `actor_id`（`29110`）は `200` で保存された。GitHub Actions の App の ID（`15368`）と存在しない ID は `422`（`Actor ... integration must be part of the ruleset source or owner organization`）だった
> - `DeployKey`：`bypass_mode: always` は `200` で保存され、取得は `actor_id: null` を返した。`actor_id: 1` を送っても `null` で保存された。作成で `actor_id: null` を送ると `201` を返し、`null` で保存された。`bypass_mode: pull_request` は `422`（`deploy key bypass mode must not be 'PULL_REQUEST'`）だった
> - `User`：トークンの所有者の ID は `200` で保存された
> - `Team` と `OrganizationAdmin`：`Team` は `422`（`Actor  team must be part of the ruleset source or owner organization` ほか）、`OrganizationAdmin` は `actor_id` の有無によらず `422`（`ruleset source must be in an organization`）だった
> - `bypass_mode`：`RepositoryRole` の `pull_request` と `exempt` は `200` で保存された。`bypass_mode` を省略すると `always` で保存された
> - `target: tag` の `bypass_mode`：`RepositoryRole`（`5`）の `pull_request` を持つ `target: tag` の Ruleset の作成は `422`（`bypass mode must not be 'PULL_REQUEST' for tag rulesets`）だった。同じ主体の `exempt` は `201` で、送ったとおりに保存された
> - 重複：同じ `actor_type` と `actor_id` の要素を二つ送ると、`bypass_mode` が同じでも違っても `200` を返し、先の要素だけを保存した
> - 順序：3つの要素は、送った順のまま返った（1例）。`RepositoryRole`（`5`）、`DeployKey` の順で作成した Ruleset の取得は、`DeployKey`、`RepositoryRole` の順で返した（1例）。送った順を保つとは限らない

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |

## 7. ルール

`rules` の要素は、ルールの種類を表す `type` と、種類ごとの `parameters` を持ちます。種類ごとの形は OpenAPI 記述の `repository-rule` の各要素が定めます。

### 7.1 `pull_request`

マージの前に、対象でないブランチからの Pull Request を経ることを求めるルールです。

| `parameters` のフィールド | 型・値 | 指定条件 | 意味 |
|---|---|---|---|
| `required_approving_review_count` | integer（`0`〜`10`） | 必須 | マージの前に要る承認の数 |
| `dismiss_stale_reviews_on_push` | boolean | 必須 | レビュー可能な新しいコミットの Push で、以前の承認を取り消す |
| `require_code_owner_review` | boolean | 必須 | Code owner が指定されたファイルを変える Pull Request に、承認を求める |
| `require_last_push_approval` | boolean | 必須 | 最後のレビュー可能な Push を、Push した人以外が承認することを求める |
| `required_review_thread_resolution` | boolean | 必須 | コードについての会話をすべて解決してからマージさせる |
| `allowed_merge_methods` | `merge` / `squash` / `rebase` の配列 | 任意 | 許すマージの方法。少なくとも一つを有効にする |
| `dismissal_restriction` | object | 任意 | レビューを取り消せる人、Team、App を限る |
| `require_extra_approval_for_unattributed_changes` | boolean | 任意 | 人間の共同作業者のいない Copilot の Pull Request に、承認の数が0でなければ、もう一つの承認を求める |
| `required_reviewers` | 配列 | 任意 | ファイルのパターンと、そのレビューを求める Team の組 |

Ruleset で使えるルールのドキュメントは、`require_extra_approval_for_unattributed_changes` に当たる設定が、新しい Ruleset でも既存の Ruleset でも既定で有効だと記載しています。ほかの任意のフィールドを省略したときの値は、記載がありません。同じドキュメントは、リポジトリが無効にしたマージの方法と違う方法を Ruleset が求めると、マージが止まると記載しています。その組み合わせを作成・更新で拒否するかは、記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで確認）。
>
> - 必須の5項目だけ：作成と更新は `200` / `201` を返した。応答と取得は、送っていない `allowed_merge_methods: ["merge", "squash", "rebase"]`、`require_extra_approval_for_unattributed_changes: true`、`required_reviewers: []` を加えて返した。`dismissal_restriction` は返らなかった
> - 任意のフィールドの既定値への戻り：`allowed_merge_methods: ["squash"]` と `require_extra_approval_for_unattributed_changes: false` を持つ Ruleset に、必須の5項目だけの `pull_request` を含む `rules` を送ると、二つは上の値に戻った
> - 往復：取得した `parameters` をそのまま `rules` に入れて送る更新の後、Ruleset の取得の本文は `updated_at` を除いて更新の前と一致した
> - 必須の項目の欠落：5項目のうち一つを欠くと `422`（`Invalid property /rules/0: data matches no possible input.`）だった。`parameters` そのものを省略すると `200` を返し、5項目と任意のフィールドはどれも上の既定の値（`required_approving_review_count` は `0`）で保存された。`required_approving_review_count: 3` の Ruleset でも `0` に戻った
> - 未知のキーと `null`：未知のキーを加えると `200` を返し、そのキーは保存されなかった。必須の項目に `null` を送ると `422` だった
> - `required_approving_review_count` の範囲：`0`、`1`、`6`、`10` は `200` で保存された。`-1`、`11`、`100`、文字列の `"1"` は `422` だった
> - `allowed_merge_methods`：`[]` は `422`（`Invalid parameter allowed_merge_methods: Expected at least 1 elements, got 0`）だった。`["rebase", "merge"]`、`["rebase", "squash"]`、`["squash", "merge", "rebase"]`、`["rebase", "merge", "squash"]` は、送った順のまま返った。`["squash", "squash"]` は `200` を返し、二つのまま保存された。定義にない値（`fast_forward`）と `null` は `422` だった
> - `require_extra_approval_for_unattributed_changes`：`false` は保存され、取得で返った。`null` は `422` だった
> - `dismissal_restriction`：個人アカウント所有のリポジトリでは、`enabled` が `false` でも `true` でも、`allowed_actors` が欠けても空でも、`User`（トークンの所有者）、`RepositoryRole`（`2`、`5`）、`Team`（`id: 1`）、`IntegrationInstallation` を含んでも、`200` を返した。値は、どの場合も Ruleset の取得に現れなかった。`User` を送ったあとの、ブランチに適用されるルールの取得（`GET .../rules/branches/{branch}`）と Ruleset の履歴の版の取得（`GET .../rulesets/{ruleset_id}/history/{version_id}`）にも現れなかった。GraphQL API の `PullRequestParameters` の `dismissalRestriction` は、`User` と `RepositoryRole` を送った直後でも `enabled: false`、`allowedActors: []` を返した（確認の前からある Ruleset も同じ）。送った値は、REST API と GraphQL API のどちらでも観測できなかった。`enabled` を欠く値は `422` だった
> - `required_reviewers`：`Team` の `id: 1` を持つ要素は `422`（`Invalid node ID format, Reviewer 1 not found, Repository must be in an organization`）だった。`[]` は `200` だった
> - リポジトリのマージ方式との組み合わせ：`allow_squash_merge` が `false` のリポジトリで、`allowed_merge_methods: ["squash"]` の Ruleset の作成と更新は `201` / `200` を返し、送った値で保存された（確認用のブランチを対象にした `active` と `disabled`、`~DEFAULT_BRANCH` を対象にした `active` で確認）。`allow_squash_merge` と `allow_rebase_merge` が `false` のリポジトリで、`["squash", "rebase"]` にする更新も `200` だった。逆に、`allowed_merge_methods: ["squash"]` の `active` の Ruleset があるリポジトリで、`PATCH /repos/{owner}/{repo}` で `allow_squash_merge` を `false` にする更新は `200` で反映され、Ruleset は変わらなかった。`allow_rebase_merge` が `false` のリポジトリでも、`allowed_merge_methods` を送らない `PUT` は、`["merge", "squash", "rebase"]` で保存した（リポジトリで無効の方式を外さなかった）

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |
| `grounding` | [Available rules for rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets) | External Document |

### 7.2 `deletion`

Bypass の権限を持つ利用者にだけ、対象の ref の削除を許すルールです。`parameters` を持ちません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで確認）。
>
> - 取得の形：`{"type": "deletion"}` を返し、`parameters` のフィールドはなかった
> - `parameters` を送ったとき：`parameters` に `{}`、`{"x": 1}`、`null` を送ると、どれも `200` を返し、`parameters` は保存されなかった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |

### 7.3 `required_status_checks`

対象の ref を更新する前に、指定したステータスチェックが成功していることを求めるルールです。コミットは、先にチェックが成功する別の ref へ Push しておく必要があります。

| `parameters` のフィールド | 型・値 | 指定条件 | 意味 |
|---|---|---|---|
| `required_status_checks` | 下の要素の配列 | 必須 | 必須のステータスチェック |
| `strict_required_status_checks_policy` | boolean | 必須 | 対象のブランチへの Pull Request を最新のコードで検証することを求める。チェックが一つもなければ効かない |
| `do_not_enforce_on_create` | boolean | 任意 | チェックが禁じる場合でも、リポジトリとブランチの作成を許す |

| `required_status_checks` の要素のフィールド | 型・値 | 指定条件 | 意味 |
|---|---|---|---|
| `context` | 文字列 | 必須 | コミットにあるべきステータスチェックの名前 |
| `integration_id` | integer | 任意 | ステータスチェックの発行元に限る App の ID |

Ruleset で使えるルールのドキュメントは、発行元に指定する App が、`statuses:write` の権限でリポジトリにインストールされ、最近チェックの実行を送っていることを求めると記載しています。発行元を指定しなければ、どの発行元のステータスも受け付けます。任意のフィールドを省略したときの値と、配列の順序と重複の扱いは、記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで確認）。
>
> - 取得の形：`parameters` は3つのフィールドをすべて返した。`integration_id` を送らなかった要素は、取得でこのフィールドを持たなかった（`null` も返さなかった）
> - `do_not_enforce_on_create`：省略した作成は `false` で保存された。`true` は保存された。`true` の Ruleset に、このフィールドを省略した `rules` を送ると `false` に戻った。`rules` を省略した更新では `true` が保持された
> - 往復：取得した `rules` をそのまま送る更新の後、Ruleset の取得の本文は `updated_at` を除いて更新の前と一致した（このルールだけの例と、`deletion`、`non_fast_forward`、既定でない任意のパラメータを持つ `pull_request` と組み合わせた例）
> - 必須の項目の欠落：`required_status_checks`、`strict_required_status_checks_policy`、要素の `context` のどれかを欠くと `422`（`Invalid property /rules/0: data matches no possible input.`）だった。`parameters` そのものを省略した作成と更新は `201` / `200` を返し、`required_status_checks: []`、`strict_required_status_checks_policy: false`、`do_not_enforce_on_create: false` で保存された
> - `null` と型違い：`strict_required_status_checks_policy`、`do_not_enforce_on_create`、`integration_id` の `null` と、文字列の `integration_id`（`"15368"`）は `422` だった
> - 空の配列：`required_status_checks: []` は、`strict_required_status_checks_policy` が `false` でも `true` でも `200` を返し、`[]` で保存された
> - `context`：空文字列は `422`（`Invalid array contents. Errors at index 0: Expected context to be present`）だった。前後に半角空白を付けた名前は、送ったとおりに保存された。大文字小文字だけが違う `CI/A` と `ci/a` は、別の要素として二つとも保存された
> - `integration_id`：GitHub Actions の App の ID（`15368`）と Dependabot の App の ID（`29110`）は `200` で保存された。リポジトリにインストールされていない App（Codecov の `254`、Renovate の `2740`）、`0`、存在しない ID は `422`（`Invalid parameter required_status_checks: Invalid integration ids`）だった
> - 未知のキー：`parameters` の未知のキーは `422`（`Unexpected parameter`）、要素の未知のキーも `422`（`Invalid array contents. Errors at index 0: Unexpected parameter`）だった。`pull_request` と違い、黙って捨てなかった
> - 要素の重複：同じ `context` の要素を二つ送ると、`integration_id` がどちらにもない場合、同じ場合、違う場合、片方だけにある場合のどれも `200` を返し、二つのまま保存された
> - 要素の順序：作成と更新の応答と取得は、送った順を保った（5例）
> - 同じ種類のルール：`required_status_checks` を二つ送ると `422` を返し、`errors` は `["Invalid rule 'required_status_checks': "]` だった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |
| `grounding` | [Available rules for rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets) | External Document |

### 7.4 `non_fast_forward`

Push の権限を持つ利用者に、対象の ref への Force push を禁じるルールです。`parameters` を持ちません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで確認）。
>
> - 取得の形：`{"type": "non_fast_forward"}` を返し、`parameters` のフィールドはなかった
> - `parameters` を送ったとき：`parameters` に `{}`、`{"x": 1}`、`null` を送ると、どれも `200` を返し、`parameters` は保存されなかった
> - 同じ種類のルール：`non_fast_forward` を二つ送ると `200` を返し、一つにまとめて保存した

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |

### 7.5 `required_signatures` と `required_linear_history`

`required_signatures` は、対象の ref に Push するコミットに検証済みの署名を求めるルールです。`required_linear_history` は、対象の ref への Merge commit の Push を禁じるルールです。どちらも `parameters` を持ちません。Ruleset で使えるルールのドキュメントは、線形の履歴を求める前に、リポジトリが Squash merge か Rebase merge を許している必要があると記載しています。その条件を満たさない作成・更新を拒否するかは、記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（GitHub Free の個人アカウントが所有する公開リポジトリで確認）。
>
> - 取得の形：作成と取得は `{"type": "required_signatures"}`、`{"type": "required_linear_history"}` を返し、`parameters` のフィールドはなかった。取得した本文のまま送る `PUT` のあと、取得は `updated_at` を除いて一致した
> - `parameters` を送ったとき：`{}`、`{"x": 1}`、`null` は、どれも `200` を返し、`parameters` は保存されなかった
> - 同じ種類のルール：どちらも、二つ送ると `200` を返し、一つにまとめて保存した
> - リポジトリのマージ方式との組み合わせ：`allow_squash_merge` と `allow_rebase_merge` が `false` のリポジトリで、`required_linear_history` を持つ Ruleset の作成（確認用のブランチを対象にした `active`、`~DEFAULT_BRANCH` を対象にした `disabled`）と、`~DEFAULT_BRANCH` を対象にした Ruleset を `active` にする更新は、`201` / `200` で反映された。逆に、確認用のブランチを対象にした `active` の `required_linear_history` の Ruleset があるリポジトリで、`PATCH /repos/{owner}/{repo}` で二つを `false` にする更新も `200` で反映され、Ruleset は変わらなかった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |
| `grounding` | [Available rules for rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets) | External Document |

### 7.6 `creation` と `update`

`creation` と `update` は、Bypass の権限を持つ利用者にだけ、対象の ref の作成と更新をそれぞれ許すルールです。`creation` は `parameters` を持ちません。`update` の `parameters` は、`update_allows_fetch_and_merge`（boolean、必須。上流のリポジトリから変更を取り込めることを表す）を持ちます。`update` の `parameters` そのものが必須かと、省略したときの値は、記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（GitHub Free の個人アカウントが所有する公開リポジトリで確認。Fork ではない）。
>
> - `creation` の取得の形：`{"type": "creation"}` を返し、`parameters` のフィールドはなかった。`parameters` に未知のキー（`{"x": 1}`）を送ると `422`（`Rule configurations contain invalid rule with type creation: Parameters is invalid for this rule type: Unexpected parameter` に続けてキーの名前）だった
> - `update` の取得の形：`update_allows_fetch_and_merge` に `true` を送っても `false` を送っても、`parameters` を省略しても、作成と更新の応答と取得は `{"type": "update"}` を返し、`parameters` のフィールドはなかった。Ruleset の履歴の版の取得（`GET .../rulesets/{ruleset_id}/history/{version_id}`）と、ブランチに適用されるルールの取得（`GET .../rules/branches/{branch}`）にも現れなかった。GraphQL API の `UpdateParameters` の `updateAllowsFetchAndMerge` は、`true` を送った直後でも `false` を返した。送った値は、REST API と GraphQL API のどちらでも観測できなかった
> - `update` の `parameters` の検証：`{}`、`update_allows_fetch_and_merge` の `null` と文字列の `"true"` は `422`（`Invalid property /rules/0: data matches no possible input.`）、未知のキーは `422`（`creation` と同じ文言）だった
> - 同じ種類のルール：`update` を二つ送ると `200` を返し、一つにまとめて保存した。`creation` を二つ送ると `422`（`Invalid rule 'creation': `）だった
> - 効き方：`creation` と `update` の二つを持ち、`bypass_actors` が空の `active` の Ruleset を、`target: branch` と `target: tag` のそれぞれで作り、リポジトリの所有者のトークンで Git の参照のエンドポイントを呼んだ。対象の ref の作成（`POST /repos/{owner}/{repo}/git/refs`）は `422`（`Reference update failed`）、既存の対象の ref を別のコミットへ動かす更新（`PATCH /repos/{owner}/{repo}/git/refs/{ref}`）は `422`（`Repository rule violations found` と `Cannot update this protected ref.`）で、ブランチとタグのどちらでも拒否された。リポジトリの所有者でも、Bypass にいなければ拒否された。パターンに当たらない ref の作成は成功し、既存の対象の ref の削除（`DELETE`）は成功した

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |
| `grounding` | [Available rules for rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets) | External Document |

### 7.7 `required_deployments`

対象の ref に Push する前に、指定した Environment へのデプロイが成功していることを求めるルールです。`parameters` は `required_deployment_environments`（Environment の名前の配列、必須）を持ちます。Ruleset で使えるルールのドキュメントは、このルールを Organization の単位の Ruleset では使えないと記載しています。存在しない Environment の名前を受け付けるか、名前の大文字小文字の扱い、配列の順序と重複の扱いは、記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（GitHub Free の個人アカウントが所有する公開リポジトリで確認）。
>
> - 取得の形：`parameters` は `required_deployment_environments` だけを返した。取得した本文のまま送る `PUT` のあと、取得は `updated_at` を除いて一致した
> - 存在しない Environment：存在しない名前を含む作成と更新は `422`（`Invalid rule 'required_deployments': Invalid parameter required_deployment_environments: Invalid deployment environments`）だった
> - 名前の比べ方：`staging` という Environment があるリポジトリで、`STAGING`、`Staging`、前後に半角空白を付けた名前、空文字列は、どれも同じ `422` だった。`reco-check-014-aa` に対する `Reco-Check-014-AA` も `422` だった。Environment の名前（大文字小文字を区別しない。GitHub デプロイ環境 API 仕様）と違い、綴りの完全一致で比べた
> - 空の配列：`[]` は `200` で保存された。`parameters` を省略した更新も `200` で、`[]` で保存された（既存の値は消えた）
> - 順序と重複：送った順のまま返った（2例）。同じ名前を二つ送ると、二つのまま保存された
> - Environment の削除：Ruleset が指す Environment を消しても、Ruleset の取得はその名前を返し続けた。その状態で、取得した一覧と同じ一覧を送る更新は `200` だったが、消した名前を含む一覧の順を変える更新、消した名前を外して足し直す更新は `422` だった
> - 未知のキーと `null`：`parameters` の未知のキーは `422`（`Unexpected parameter`）、`required_deployment_environments` の `null` は `422` だった
> - 同じ種類のルール：存在する Environment を指す `required_deployments` を二つ送ると `200` を返し、後の要素だけを保存した
> - `rules` を省略した更新：`required_deployment_environments` は保持された

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |
| `grounding` | [Available rules for rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets) | External Document |
| `grounding` | [GitHub デプロイ環境 API 仕様](deployment-environments.md) | Repository File |

### 7.8 `code_scanning`

対象の ref を更新する前に、指定したツールの Code scanning の結果を求めるルールです。OpenAPI 記述は、このルールを構成すると、Code scanning が有効で、コミットと更新する ref の両方に結果があることが必要になると記載しています。Ruleset で使えるルールのドキュメントは、必須のツールがリポジトリに構成されていなければマージを止めると記載しています。Code scanning が構成されていないリポジトリで Ruleset の作成・更新を拒否するかは、記載がありません。

| `parameters` のフィールド | 型・値 | 指定条件 | 意味 |
|---|---|---|---|
| `code_scanning_tools` | 下の要素の配列 | 必須 | 結果を求めるツール |

| `code_scanning_tools` の要素のフィールド | 型・値 | 指定条件 | 意味 |
|---|---|---|---|
| `tool` | 文字列 | 必須 | Code scanning のツールの名前 |
| `alerts_threshold` | `none` / `errors` / `errors_and_warnings` / `all` | 必須 | アラートを出す結果が ref の更新を止める重大度 |
| `security_alerts_threshold` | `none` / `critical` / `high_or_higher` / `medium_or_higher` / `all` | 必須 | セキュリティアラートを出す結果が ref の更新を止める重大度 |

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（GitHub Free の個人アカウントが所有する公開リポジトリで確認）。
>
> - 構成されていないリポジトリ：CodeQL の Default setup が未構成で、解析が一つもない（`GET .../code-scanning/analyses` が `404`）リポジトリで、作成と更新は `201` / `200` で保存された
> - `tool`：GitHub に存在しないツールの名前（`reco-check-014-no-such-tool`）も `200` で保存された。空文字列は `422`（`Expected tool to be present`）だった。大文字小文字だけが違う `CodeQL` と `codeql` は、別の要素として二つとも保存された。前後に空白を付けた `" CodeQL "` と、空白だけの `" "` も、送ったまま保存され、取得も送ったままの値を返した
> - しきい値：定義された値はどれも保存された。定義にない値と、しきい値の欠落は `422`（`Invalid property /rules/0: data matches no possible input.`）だった
> - 取得の形：要素は3つのフィールドをすべて返した。取得した本文のまま送る `PUT` のあと、取得は `updated_at` を除いて一致した
> - 空の配列：`code_scanning_tools: []` は `422`（`Please select at least one code scanning tool`）だった
> - 順序と重複：要素は送った順のまま返った（2例）。同じ `tool` の要素を二つ送ると、しきい値が違っても二つのまま保存された
> - `parameters` の省略：`parameters` を省略した更新は `200` を返し、既存の値によらず `[{"tool": "CodeQL", "alerts_threshold": "errors", "security_alerts_threshold": "high_or_higher"}]` で保存された。`parameters: {}` は `422` だった。`rules` を省略した更新では、既存の値が保持された
> - 未知のキー：要素の未知のキーは `422`（`Invalid array contents. Errors at index 0: Unexpected parameter`）だった
> - 同じ種類のルール：`code_scanning` を二つ送ると `200` を返し、後の要素だけを保存した

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |
| `grounding` | [Available rules for rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets) | External Document |

### 7.9 コミットのメタデータと ref の名前のパターン

`commit_message_pattern`、`commit_author_email_pattern`、`committer_email_pattern`、`branch_name_pattern`、`tag_name_pattern` は、コミットメッセージ、Author と Committer のメールアドレス、ブランチ名、タグ名を、パターンに合うものに限るルールです。5つは同じ形の `parameters` を持ちます。GitHub Enterprise Cloud の Ruleset で使えるルールのドキュメントは、これらのメタデータの制限を、GitHub Enterprise のプランの Organization が使える追加のルールと記載しています。GitHub Free の個人アカウントが所有するリポジトリで使えるかは、記載がありません。

| `parameters` のフィールド | 型・値 | 指定条件 | 意味 |
|---|---|---|---|
| `name` | 文字列 | 任意 | 設定画面でのルールの表示名 |
| `negate` | boolean | 任意 | 真なら、パターンに一致したときにルールが失敗する |
| `operator` | `starts_with` / `ends_with` / `contains` / `regex` | 必須 | 一致の方法 |
| `pattern` | 文字列 | 必須 | 一致させるパターン |

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（GitHub Free の個人アカウントが所有する公開リポジトリで確認）。
>
> - 利用条件：5つのルール型のどれか一つだけを持つ Ruleset の作成は、どれも `422` を返し、`errors` は `["Invalid rule '<type>': "]` だった。`name` と `negate` を加えて4つのパラメータをそろえても、`enforcement` が `disabled` でも同じだった。`target: tag` の `tag_name_pattern` も、`target: branch` の `tag_name_pattern` も同じ `422` だった
> - 定義にない `operator`：`422`（`Invalid property /rules/0: data matches no possible input.`）だった
> - 取得の形、`name` と `negate` の既定値、同じ種類のルールの複数指定、`PUT` での省略したパラメータの扱いは、作成できず確かめられなかった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |
| `grounding` | [Available rules for rulesets (GitHub Enterprise Cloud)](https://docs.github.com/en/enterprise-cloud@latest/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets) | External Document |

### 7.10 `target` ごとに受け付けるルール型

ルール型ごとに使える `target` は、エンドポイントのドキュメントに記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（GitHub Free の個人アカウントが所有する公開リポジトリで、ルール型を一つだけ持つ `target: tag` の Ruleset の作成で確認）。
>
> - 受け付けた：`deletion`、`non_fast_forward`、`creation`、`update`、`required_signatures`、`required_linear_history`、`required_status_checks`、`required_deployments`
> - 拒否した：`pull_request` と `code_scanning` は `422`（`Invalid rule '<type>': `）だった。`tag_name_pattern` は 7.9 の利用条件で拒否され、`target` による違いは確かめられなかった
> - `required_status_checks` のパラメータ：`strict_required_status_checks_policy: true` と `do_not_enforce_on_create: true` を持つ `target: tag` の作成は `201` で、どちらも送ったとおりに保存された。タグに対してどう効くかは確かめていない

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |

## 8. 設定画面の項目名

Ruleset の設定画面の項目名は、エンドポイントのドキュメントに記載がありません。記載しているのは、Ruleset の作成の手順、Ruleset で使えるルールのドキュメント、Code scanning の結果でマージを止める手順の3つです。どれも、項目と REST API のフィールドの対応を記載していません。この章の対応は、項目の説明と、OpenAPI 記述のフィールドの説明を突き合わせて導いたものです。

### 8.1 Ruleset の項目

Ruleset の作成の手順は、次の項目を記載しています。

| フィールド | 設定画面の項目 |
|---|---|
| `target` | Ruleset の一覧のページの **New ruleset** から選ぶ **New branch ruleset**（`branch`）と **New tag ruleset**（`tag`） |
| `name` | 「Ruleset name」 |
| `enforcement` | 強制の段階（enforcement status）の選択肢の **Active**（`active`）と **Disabled**（`disabled`） |
| `bypass_actors` | 「Bypass list」の欄。 **Add bypass** で主体を足す |
| `bypass_actors[].bypass_mode` | 足した主体に付く「Always allow」（`always`）と、その右のメニューで選ぶ **For pull requests only**（`pull_request`） |
| `conditions.ref_name` | 「Target branches」か「Target tags」の欄。 **Add a target** で、含めるか除くブランチかタグを足す |
| `rules` | 「Branch protections」か「Tag protections」の欄。選んだルールが追加の設定を持てば「Additional settings」の欄で設定する |

`bypass_mode` の `exempt` に当たる項目、`actor_type` の値ごとの項目、 **Add a target** が示す選択肢の名前（`~DEFAULT_BRANCH`、`~ALL`、`include`、`exclude` に当たるもの）は、記載がありません。

### 8.2 ルールの名前

Ruleset で使えるルールのドキュメントは、ルールごとの見出しにルールの名前を記載しています。次の表は、reco が扱うルール型に当たる見出しを、同じドキュメントの並び順で示します。

| 見出し | `type` | 突き合わせた OpenAPI 記述の説明 |
|---|---|---|
| Restrict creations | `creation` | Only allow users with bypass permission to create matching refs. |
| Restrict updates | `update` | Only allow users with bypass permission to update matching refs. |
| Restrict deletions | `deletion` | Only allow users with bypass permissions to delete matching refs. |
| Require linear history | `required_linear_history` | Prevent merge commits from being pushed to matching refs. |
| Require deployments to succeed before merging | `required_deployments` | Choose which environments must be successfully deployed to before refs can be pushed into a ref that matches this rule. |
| Require signed commits | `required_signatures` | Commits pushed to matching refs must have verified signatures. |
| Require a pull request before merging | `pull_request` | Require all commits be made to a non-target branch and submitted via a pull request before they can be merged. |
| Require status checks to pass before merging | `required_status_checks` | Choose which status checks must pass before the ref is updated. |
| Block force pushes | `non_fast_forward` | Prevent users with push access from force pushing to refs. |
| Require code scanning results | `code_scanning` | Choose which tools must provide code scanning results before the reference is updated. |

同じドキュメントは **Require status checks to pass before merging** をチェックボックスの名前としても記載しています。Ruleset の作成の手順は、同じルールを **Require status checks before merging** と記載しており、名前はドキュメントによって違います。Code scanning の結果でマージを止める手順は、「Branch protections」の欄で **Require code scanning results** を選ぶと記載しています。

### 8.3 ルールの追加の設定

| フィールド | 設定画面の項目 | 記載しているドキュメント |
|---|---|---|
| `pull_request` の `require_extra_approval_for_unattributed_changes` | **Require an additional approval for unattributed Copilot pull requests** | Ruleset で使えるルール |
| `required_status_checks` の `strict_required_status_checks_policy` | **Require branches to be up to date before merging** のチェックボックス | Ruleset で使えるルール、Ruleset の作成の手順 |
| `required_status_checks` の `do_not_enforce_on_create` | 「Do not require status checks on creation」 | GitHub Enterprise Cloud の Ruleset で使えるルール |
| `code_scanning` の `code_scanning_tools` | 「Required tools and alert thresholds」の欄。 **Add tool** でツールを足す | Code scanning の結果でマージを止める手順 |
| `code_scanning_tools` の要素の `alerts_threshold` | ツールの名前の隣の **Alerts** 。選択肢は「None」、「Errors」、「Errors and Warnings」、「All」 | Code scanning の結果でマージを止める手順 |
| `code_scanning_tools` の要素の `security_alerts_threshold` | ツールの名前の隣の **Security alerts** 。選択肢は「None」、「Critical」、「High or higher」、「Medium or higher」、「All」 | Code scanning の結果でマージを止める手順 |

「Do not require status checks on creation」は、GitHub Enterprise Cloud のドキュメントだけが記載しており、GitHub Free、Pro、Team のドキュメントには記載がありません。GitHub Free の設定画面にこの項目があるかは、記載がありません。REST API は、GitHub Free の個人アカウントが所有するリポジトリでも `do_not_enforce_on_create` を保存します（7.3）。

`pull_request` のほかのパラメータ（承認の数、古い承認の取り消し、Code owner のレビュー、最後の Push の承認、会話の解決、マージの方法）は、Ruleset で使えるルールのドキュメントが文で説明するだけで、項目名の記載がありません。`required_status_checks` のチェックの一覧と発行元、`required_deployments` の Environment の一覧も同じです。

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Creating rulesets for a repository](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/creating-rulesets-for-a-repository) | External Document |
| `grounding` | [Available rules for rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets) | External Document |
| `grounding` | [Available rules for rulesets (GitHub Enterprise Cloud)](https://docs.github.com/en/enterprise-cloud@latest/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets) | External Document |
| `grounding` | [Set code scanning merge protection](https://docs.github.com/en/code-security/how-tos/find-and-fix-code-vulnerabilities/manage-your-configuration/set-merge-protection) | External Document |
| `grounding` | [Create a repository ruleset](https://docs.github.com/en/rest/repos/rules?apiVersion=2026-03-10#create-a-repository-ruleset) | External Document |
