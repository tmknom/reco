# Rulesets の設計

設定宣言の `rulesets`（[YAML 設定仕様](../../spec/configuration.md) 13章）に属する、リポジトリの Ruleset の設計を定めます。文書の構成は [設定ごとの設計](README.md) に従います。リポジトリリソースに共通する規則は [ドメインモデル](../domain.md) のリポジトリリソースと存在に従い、ここでは繰り返しません。

## 設定と管理の単位

| 日本語 | 英語 | 意味 |
|---|---|---|
| Rulesets | Rulesets | リポジトリに属する Ruleset からなる設定の領域 |
| Ruleset | Ruleset | ブランチかタグへの操作を制限する、リポジトリに属するリポジトリリソース。値を持つ種類で、GitHub が ID を付ける。名前はリポジトリの中で、`target` をまたいでも一意である |
| Ruleset の値 | Ruleset Value | `target`、`enforcement`、対象の条件、Bypass の集合、ルールの集合の組。名前は値に含めない |
| 対象の条件 | Conditions | Ruleset が効く ref を、含めるパターン（`include`）と除くパターン（`exclude`）で表す `ref_name` |
| Bypass | Bypass Actor | Ruleset のルールを迂回できる主体。主体の種類（`actor_type`）、主体の ID（`actor_id`）、迂回の方式（`bypass_mode`）の組 |
| ルール | Rule | Ruleset が課す制限の一つ。ルール型（`type`）と、型が持つならパラメータ（`parameters`）からなる |

Ruleset は、一覧と取得の応答が ID を含み、同じ名前で作り直すと ID が変わることを確かめた種類です（[GitHub Rules API 仕様](../../research/rules.md) 2章）。そのため、GitHub が ID を付ける種類として扱います（[ドメインモデル](../domain.md) のリポジトリリソースの同一性）。

Ruleset の中身は項目ごとの管理の単位に分けず、値の全体を一つの値とします（ドメインモデルの管理の単位の形）。GitHub の更新は、送った `rules` で全体を置き換えるためです（GitHub Rules API 仕様 4.2）。期待値は「存在し、値が宣言と同じ」か、「存在しない」です。

二つの Ruleset の値は、次のすべての項目が同じときに限り同じ値です。

| 項目 | 比べ方 |
|---|---|
| `target`、`enforcement` | 文字列の一致 |
| 対象の条件 | `ref_name` があるかないか。あれば `include` と `exclude` を、それぞれ文字列の集合として比べる（順序と重複を問わず、大文字小文字を区別する）。`ref_name` のない値（`conditions: {}`）は、`include` と `exclude` がどちらも空の値とも異なる |
| Bypass | `actor_type`、`actor_id`、`bypass_mode` の組の集合 |
| ルール | ルール型とパラメータの値の組の集合。`deletion`、`non_fast_forward`、`required_signatures`、`required_linear_history`、`creation`、`update` は型の一致、`pull_request`、`required_status_checks`、`required_deployments`、`code_scanning` は下のとおり |

`pull_request` の二つのルールは、次のすべてが同じときに限り同じです。

| パラメータ | 比べ方 |
|---|---|
| `required_approving_review_count`、`dismiss_stale_reviews_on_push`、`require_code_owner_review`、`require_last_push_approval`、`required_review_thread_resolution` | 値の一致 |
| `allowed_merge_methods` | 方式の集合の一致（順序と重複を問わない） |
| `require_extra_approval_for_unattributed_changes` | 真偽値の一致 |

`required_status_checks` の二つのルールは、次のすべてが同じときに限り同じです。

| パラメータ | 比べ方 |
|---|---|
| `required_status_checks` | `context` と `integration_id` の組の集合（順序と重複を問わず、`context` は大文字小文字を区別した文字列の一致）。`integration_id` のないチェックは、発行元を限らないという一つの値で、どの ID を持つチェックとも異なる |
| `strict_required_status_checks_policy` | 真偽値の一致 |
| `do_not_enforce_on_create` | 真偽値の一致 |

`required_deployments` の二つのルールは、`required_deployment_environments` を Environment の名前の集合として比べ（順序と重複を問わず、大文字小文字を区別した文字列の一致）、同じときに限り同じです。GitHub がこのルールの名前を綴りの完全一致で比べるためです（GitHub Rules API 仕様 7.7）。Environment の名前の比べ方（大文字小文字を区別しない。[Environments の設計](environments.md)）とは違い、`staging` と `Staging` は別の名前です。

`code_scanning` の二つのルールは、`code_scanning_tools` を `tool`、`alerts_threshold`、`security_alerts_threshold` の組の集合として比べ（順序と重複を問わず、`tool` は大文字小文字を区別した文字列の一致）、同じときに限り同じです。GitHub が `tool` を送ったとおりに保存し、`CodeQL` と `codeql` を別の要素として保存するためです（GitHub Rules API 仕様 7.8）。

宣言の値も観測した値も、どのパラメータも必ず持ちます（宣言は YAML 設定仕様 13.5節）。

- **集合として比べる理由**：GitHub は更新で `rules` の順を保たず、Bypass の順も保つとは限らない（GitHub Rules API 仕様 4.2、6章）。`include` と `exclude` は送った順で返ったが、Ruleset は `include` のどれかに一致し `exclude` のどれにも一致しない ref に効くため、順は意味を持たない（同 5章）
- **`include`、ステータスチェック、許すマージ方式、デプロイを求める Environment、結果を求めるツールの重複**：GitHub は `include`、ステータスチェック、`allowed_merge_methods`、`required_deployment_environments`、`code_scanning_tools` の重複を残して保存する（同 5章、7.1、7.3、7.7、7.8）。重複を問わないため、観測の `[a, a]` と宣言の `[a]` は同じ値で、更新しない。どのチェックも必須という意味も、どの方式を許すかという意味も、どの Environment へのデプロイを求めるかという意味も、どのツールのどのしきい値を求めるかという意味も、順序と重複で変わらない
- **同じ `tool` で、しきい値の違うツール**：GitHub は二つのまま保存する（同 7.8）。観測した値は受け取ったまま、別の組として比べる。宣言では二つ書けない（YAML 設定仕様 13.5節）ため、そうした観測の値は宣言と一致せず、宣言の値で置き換える
- **Bypass の同じ主体**：`actor_type` と `actor_id` が同じ要素を二つ送ると、GitHub は先の要素だけを残す（同 6章）。観測した値は受け取ったまま比べ、宣言では二つ書けない（YAML 設定仕様 13.4節）

値の変更の変更予定は、変わる部分（[表示仕様](../../spec/output.md) 3.3節）を、要素の出入りに加えて次の組で示します。

- **Bypass の方式だけの違い**：`actor_type` と `actor_id` が同じで `bypass_mode` だけが違う Bypass は、その主体の方式の変更として示す。GitHub は同じ主体の Bypass を一つだけ保存するため（上の「Bypass の同じ主体」）、なくなる Bypass と加わる Bypass に分けると、その主体が迂回できなくなるように読めるため
- **同じ型のルール**：同じ型のルールどうしは、変わるパラメータと、`required_status_checks` では、なくなるチェックと加わるチェックとして、`required_deployments` では、なくなる Environment の名前と加わる名前として、`code_scanning` では、なくなるツールと加わるツールとして示す。ルールの全体を出入りで示すと、何が変わるかを全パラメータとチェックを見比べて探すことになるため。チェックは `context` で組にせず、`integration_id` だけが違うチェックはなくなるチェックと加わるチェックとして示す。`integration_id` のないチェックは、どの ID を持つチェックとも異なる値のため（上の比べ方）。ツールも `tool` で組にせず、しきい値だけが違うツールはなくなるツールと加わるツールとして示す。観測の値は同じ `tool` のツールを二つ以上持ち得て（上の「同じ `tool` で、しきい値の違うツール」）、どれがどれに変わるかを reco が決めることになるため。ルールも同じで、外れるルールか加わるルールに同じ型のルールが二つ以上あれば（GitHub が同じ型のルールを重複して返した場合）、その型のルールは組にせず、外れるルールと加わるルールとして示す
- **対象の条件のない現在値**：現在の値が `conditions: {}` なら、`ref_name` が加わることを示す。`ref_name` のない値は、`include` と `exclude` が空の値とも異なり、パターンの出入りだけでは区別できないため

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-004` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `grounding` | [GitHub Rules API 仕様](../../research/rules.md) | Repository File |

## 観測

### 読み取り要求

Rulesets は、`GET /repos/{owner}/{repo}` の応答の `private` が偽のときだけ、Private vulnerability reporting のあとに読みます。真のときは Ruleset の要求を一つも送らず、Rulesets の一覧を、リポジトリが非公開であることを理由とする観測不能にします（下の取得条件による観測不能）。公開と観測したあとの一覧と取得の失敗は、`403` と `404` を含めて観測操作の失敗です。変更計画の確認と設定変更は、`rulesets` を宣言していないリポジトリでは一覧も送りません。

一覧は `GET /repos/{owner}/{repo}/rulesets?includes_parents=false&per_page=100` で読みます。`includes_parents=false` は、Organization 所有のリポジトリで、上位で構成された Ruleset が一覧に加わるのを避けるためです（GitHub Rules API 仕様 3.1）。一覧は `total_count` を返さないため、`total_count` のない一覧の読み方（[GitHub API 通信の設計](../github-access.md) 2.3節）で読み、ページ数の上限は1ページです。GitHub が一つのリポジトリに置ける Ruleset は75個で（GitHub Rules API 仕様 1章）、`per_page` の上限の100より少ないためです。1ページ目が100件を返したら、最後のページに達しないため観測操作の失敗とします。1ページの本文の上限は既定の値（同 2.1節）です。

一覧の要素は `id` と `name` しか使えません。`conditions`、`rules`、`bypass_actors` を含まないためです（GitHub Rules API 仕様 3.1）。値は、Ruleset ごとに `GET /repos/{owner}/{repo}/rulesets/{ruleset_id}` で読みます。この取得はリポジトリリソースごとの読み取り要求で、範囲は GitHub API 通信の設計 2.4節に従います。状態確認は、一覧のすべての Ruleset に一覧の並びで送ります。変更計画の確認と設定変更は、宣言の名前と同じと判定した Ruleset にだけ送り、同じかどうかを判定できない名前の Ruleset には送りません。詳細の取得は、一覧のすべての要素を読み、名前の重複を確かめてから送ります。

変更計画の確認は、`required_deployment_environments` に名前を1件以上書いた `required_deployments` を、存在を宣言した Ruleset のどれかが持つときに限り、Environments の一覧（[Environments の設計](environments.md) の観測）も読みます。`environments` を宣言していないリポジトリでも読みます。一覧は、その名前の Environment が存在するかを判定するためだけに読み（下の適用可能性と副作用）、Environment ごとの読み取り（個別パターン、変数、Secret）は、`environments` に宣言した Environment のほかには送りません。名前のない `required_deployments` と、`state: absent` の Ruleset では、判定する名前がないため読みません。

一覧の名前の扱いは次のとおりです。

- **一覧の名前の重複**：Unicode の単純な大文字小文字の畳み込みで同じになる名前が二つ以上あれば、取得契約に適合しない応答とする。GitHub は大文字小文字だけが違う名前を同じとみなし、`Ä` と `ä` も同じとみなした（GitHub Rules API 仕様 2章）。二つを同じ Ruleset とみなすはずで、どちらを照合し更新するかが決まらないためである
- **一覧と詳細の食い違い**：ドメインモデルの存在の観測に従う。取得の `name` は、一覧の `name` と綴りの完全一致で比べる

### 取得契約

一覧の要素の取得契約は、`id`（整数）と、空でない `name`（文字列）がそろうことです。

詳細の取得契約は次のとおりです。どれかが成り立たない応答は、取得契約に適合しない応答です。

- `id`（整数）と `name`（文字列）
- `target` があれば文字列
- `enforcement`（文字列）
- `conditions` があればオブジェクト。`ref_name` があれば、オブジェクトで、`include` と `exclude` はあればどちらも文字列の配列
- `bypass_actors`（配列）。要素はオブジェクトで、`actor_type` が文字列。`actor_type` が `RepositoryRole`、`User`、`Integration`、`DeployKey` のどれかなら、`bypass_mode` があれば文字列で、`DeployKey` 以外は `actor_id` があれば整数、`DeployKey` は `actor_id` が欠けるか `null`。ほかの `actor_type` の要素は、ほかの項目の形が主体の種類ごとに違い得るため、契約に含めない（下の解釈しない部分）
- `rules` があれば配列。要素はオブジェクトで、`type` が文字列。`type` が `pull_request`、`required_status_checks`、`required_deployments`、`code_scanning` なら、`parameters` があればオブジェクトで、型ごとに次がそろう。`pull_request` は、`required_approving_review_count`（整数）、`dismiss_stale_reviews_on_push`、`require_code_owner_review`、`require_last_push_approval`、`required_review_thread_resolution`（boolean）。`required_status_checks` は、`required_status_checks` が配列、その要素がオブジェクトで `context` が文字列、`strict_required_status_checks_policy` が boolean。`required_deployments` は、`required_deployment_environments` が文字列の配列（`null` の要素を含まない）。`code_scanning` は、`code_scanning_tools` が配列、その要素がオブジェクトで、`tool`、`alerts_threshold`、`security_alerts_threshold` がどれも文字列

各項目の扱いの理由は次のとおりです。

- **`bypass_actors` の欠落と `null`**：GitHub は、Ruleset への書き込みのアクセスを持たない利用者には `bypass_actors` を返さない（GitHub Rules API 仕様 3.2）。権限の不足による欠落のため、空集合と読まず、観測操作の失敗とする（ドメインモデルの現在状態・観測結果・観測失敗）
- **省略を許された項目の欠落**：`target`、`conditions`、`rules` と、Bypass の `bypass_mode` と `DeployKey` 以外の `actor_id`、`ref_name` の `include` と `exclude`、`pull_request`、`required_status_checks`、`required_deployments`、`code_scanning` の `parameters` は、公式の OpenAPI 記述が必須とせず、実際の応答では常に返った（GitHub Rules API 仕様 3.2）。欠落は取得契約に適合しない応答にせず、下の解釈しない部分とする（ドメインモデルの現在状態・観測結果・観測失敗）。観測操作の失敗にすると、Ruleset を宣言していないリポジトリの `show` と、その Ruleset を宣言していない `plan` まで止まる。欠けた値は補わない。`bypass_mode` を GitHub の既定値（`always`）で、`parameters` を作成で省いたときの既定値（GitHub Rules API 仕様 7章）で補うと、Bypass の方式やルールのパラメータを推測で示すことになるためである
- **`target`、`rules` と、上の中の項目の `null`**：省略ではないため、取得契約に適合しない応答とする。作成で `rules` を省いても `[]` で返った（GitHub Rules API 仕様 4.1）
- **`conditions` の `null`**：公式のスキーマは `null` を取り得るとするが、`conditions` を送らずに作った Ruleset は `{}` を返した（GitHub Rules API 仕様 5章）。`null` を `{}` と同じと読む根拠がない
- **`DeployKey` の `actor_id`**：公式資料が `null` とし、整数を送っても `null` で保存された（GitHub Rules API 仕様 6章）
- **`parameters` の中の、`pull_request` の GitHub の API で必須の5項目と、`required_status_checks`、`required_deployments`、`code_scanning` の必須の項目**：公式の OpenAPI 記述が必須とする、値に含める項目で、欠けると値を作れない。`allowed_merge_methods`、`require_extra_approval_for_unattributed_changes`、`do_not_enforce_on_create` の欠落は、下の解釈しない部分とする

`id`、`name`、`target`、`enforcement`、`conditions`、`bypass_actors`、`rules` のほかのトップレベルのフィールド（`source_type`、`source`、`current_user_can_bypass`、`node_id`、`_links`、`created_at`、`updated_at`、reco の知らないフィールド）は読まず、値にも、解釈しない部分にもしません。Ruleset の値を変える更新で送らないフィールドで、省いても既存の値が残るためです（ドメインモデルの現在状態・観測結果・観測失敗、GitHub Rules API 仕様 4.2）。

### 解釈しない部分

取得契約に適合する応答のうち、次のどれか一つでもあれば、その Ruleset の値は解釈しない部分を含みます（ドメインモデルの現在状態・観測結果・観測失敗）。値を作らず、解釈しなかったものを、種類と、GitHub が返した文字列（値かキーの名前）の組で持ちます。同じ応答が取得契約に適合しない部分も含むときは、取得契約に適合しない応答とします。

| 解釈しなかったもの | 当たる形 |
|---|---|
| 返らなかったフィールド | `target`、`conditions`、`rules`、Bypass の `actor_id`（`DeployKey` 以外）と `bypass_mode`、`ref_name` の `include` と `exclude`、`pull_request`・`required_status_checks`・`required_deployments`・`code_scanning` の `parameters` のどれかがない。名前はそのフィールドの経路（`target`、`bypass_actors.bypass_mode`、`conditions.ref_name.include`、`rules.parameters` など） |
| `target` | `branch`、`tag` 以外の値。Push の Ruleset は、対象の条件とルールの意味が違うため |
| `enforcement` | `disabled`、`active`、`evaluate` 以外の値。GitHub が値を足し得る列挙で（公式の OpenAPI 記述は3値）、足された値の意味を reco は知らないため |
| 対象の条件のキー | `conditions` の `ref_name` 以外のキー、`ref_name` の `include`・`exclude` 以外のキー |
| Bypass の主体の種類 | `actor_type` が `RepositoryRole`、`User`、`Integration`、`DeployKey` 以外。この要素のほかの項目は確かめない |
| Bypass の方式 | `bypass_mode` が `always`、`pull_request`、`exempt` 以外 |
| Bypass のキー | 要素の `actor_type`・`actor_id`・`bypass_mode` 以外のキー |
| ルール型 | `type` が reco の解釈するルール型（`pull_request`、`deletion`、`required_status_checks`、`non_fast_forward`、`required_signatures`、`required_linear_history`、`creation`、`update`、`required_deployments`、`code_scanning`）以外。この要素のほかの項目は確かめない |
| ルールのキー | 解釈するルール型の要素の、`type`・`parameters` 以外のキー。`deletion`、`non_fast_forward`、`required_signatures`、`required_linear_history`、`creation`、`update` の `parameters`（`{}` と `null` を含む） |
| ルールのパラメータ | 下の `pull_request`、`required_status_checks`、`code_scanning` の表で、解釈しないとするもの。`required_deployments` の `required_deployment_environments` 以外のキー |

`update` は、公式資料が `parameters` に `update_allows_fetch_and_merge` を持つとしていますが、reco はパラメータのない型として扱い、`parameters` を持つ `update` を解釈しない部分とします。Fork でない公開リポジトリでは、REST API の取得も GraphQL API も送った値を返さないため（GitHub Rules API 仕様 7.6）、宣言にこの値を持たせても、更新後の観測で確かめられません。Fork のリポジトリでの扱いは確かめていません。そこで GitHub がこの値を返すなら、その値を持つ Ruleset は解釈しない部分を含んで適用不能になり、reco が作成か置き換えをした Ruleset は、更新後の観測が解釈しない部分を含むため確認失敗として報告されます。どちらでも、reco は値を推して読まず、成功とも報告しません。

解釈しなかったものは、`target`、`enforcement`、`conditions`、`bypass_actors`、`rules` の順に（返らなかったフィールドはそのフィールドの位置に）、配列は応答の順に並べ、同じものは最初の一つだけを持ちます。一つの要素の中では、値を確かめる項目（返らなかった `actor_id`、`bypass_mode`、`include`・`exclude`、`pull_request` の `allowed_merge_methods`・`require_extra_approval_for_unattributed_changes`・`required_reviewers`、`required_status_checks` の `do_not_enforce_on_create` と `integration_id`、`code_scanning` の2つのしきい値）を先に、reco が読まないキーを名前の順にあとに並べ、ルールの要素のキーを `parameters` の中と返らなかった `parameters` より先に並べます。JSON のオブジェクトのキーの並びは意味を持たず、応答の並びに合わせる根拠がないためです。`target` が解釈しない値でも、ほかの部分も同じように確かめます。利用者が、その Ruleset のどこを reco が解釈しないかを一度に知るためです。

`enforcement` の `evaluate`、`conditions: {}`（`ref_name` がない）、`2`・`4`・`5` 以外の `RepositoryRole` の `actor_id`、`include` の重複、同じ主体の Bypass と同じ型のルールの重複は、解釈する値として受け取ったまま読みます。宣言では書けない値ですが、どれも Ruleset の値として意味が定まるためです（ドメインモデルの概念が属する文脈）。

`target` に合わない組み合わせ（`target: tag` の `~DEFAULT_BRANCH`、`target` と違う接頭辞のパターン、`target: tag` の `pull_request` と `code_scanning` のルールと Bypass の方式）も、解釈する値として受け取ったまま読みます。観測は、パターンの形と、`target` とルール型や Bypass の方式との組み合わせを確かめません。GitHub が作成で拒否する組み合わせもありますが（GitHub Rules API 仕様 5章、6章、7.10）、返ったときも値の全体を示せば、宣言した値へ置き換えるか削除するかを利用者が承認の前に判断できるためです。

`pull_request` のパラメータは次のとおり読みます。`allowed_merge_methods` と `require_extra_approval_for_unattributed_changes` は宣言できるため、定義された値なら値に含めます（解釈する範囲は宣言で受け付ける範囲をすべて含む）。宣言できない `required_reviewers` は、GitHub が取得で既定値つきで返すため（GitHub Rules API 仕様 7.1）、既定値と同じときに限り解釈できたものとし、値に含めません。宣言の7項目だけを送る更新が、`required_reviewers` を既定値にするためです（同 7.1）。

| パラメータ | 扱い |
|---|---|
| `required_approving_review_count`、`dismiss_stale_reviews_on_push`、`require_code_owner_review`、`require_last_push_approval`、`required_review_thread_resolution` | 値に含める。範囲（承認数の `0`〜`10` など）は確かめない |
| `allowed_merge_methods` | `merge`、`squash`、`rebase` だけからなる空でない配列なら値に含める。応答の順のまま、重複も受け取ったまま読む。`[]`、定義にない値や文字列でない要素を含む配列、欠落、`null`、配列でない値は解釈しない。GitHub は `[]` と定義にない値を拒否したため、返ったときの意味を定める根拠がない |
| `require_extra_approval_for_unattributed_changes` | `true` と `false` を値に含める。欠落、`null`、真偽値でない値は解釈しない |
| `required_reviewers` | `[]` なら解釈できた既定値。空でない配列、欠落、配列でない値は解釈しない |
| `dismissal_restriction` とほかのキー | 解釈しない |

`pull_request` の `allowed_merge_methods`、`require_extra_approval_for_unattributed_changes`、`required_reviewers`（GitHub の API で任意の3項目）の欠落と型違いを取得契約に適合しない応答にせず、解釈しない部分とするのは、どちらでも Ruleset の値を作らず、そのほうが状態確認を止めないためです。

`required_status_checks` のパラメータは次のとおり読みます。`do_not_enforce_on_create` は宣言できるため、どちらの値も解釈できた値として値に含めます。

| パラメータ | 扱い |
|---|---|
| `required_status_checks` | 値に含める。チェックを応答の順のまま、重複も、空文字列の `context` も受け取ったまま読む |
| チェックの `integration_id` | キーがなければ、発行元を限らないチェック。正の整数なら値に含める。`null`、`0` 以下、整数でない値は解釈しない（`required_status_checks.integration_id`）。GitHub は送らなかった `integration_id` を返さず、`null` と `0` を拒否したため、意味を定める根拠がない（GitHub Rules API 仕様 7.3） |
| チェックのほかのキー | 解釈しない（`required_status_checks.<キー>`） |
| `strict_required_status_checks_policy` | 値に含める |
| `do_not_enforce_on_create` | `true` と `false` を値に含める。欠落、`null`、真偽値でない値は解釈しない。取得は常に返したが、`pull_request` の GitHub の API で任意の3項目と同じく、欠落を取得契約に適合しない応答にしない |
| ほかのキー | 解釈しない |

`required_deployments` の `required_deployment_environments` は、名前を応答の順のまま、重複も、存在しない Environment の名前も、宣言の名前の規則（YAML 設定仕様 13.5節）に合わない名前も受け取ったまま値に含めます。GitHub は、Ruleset が指す Environment を消したあとも、取得でその名前を返し続けるためです（GitHub Rules API 仕様 7.7）。ほかのキーは解釈しません。GitHub は `parameters` の未知のキーを拒否したため（同 7.7）、返ったときの意味を定める根拠がありません。

`code_scanning` のパラメータは次のとおり読みます。2つのしきい値は宣言できるため、定義された値なら値に含めます（解釈する範囲は宣言で受け付ける範囲をすべて含む）。

| パラメータ | 扱い |
|---|---|
| `code_scanning_tools` | 値に含める。ツールを応答の順のまま、同じ `tool` のツールも、`[]` も、空文字列の `tool` も受け取ったまま読む。宣言では書けないが、どれも Ruleset の値として意味が定まるため |
| ツールの `tool` | 値に含める。存在しないツールの名前も受け取ったまま読む。GitHub が名前を確かめずに保存するため（GitHub Rules API 仕様 7.8） |
| ツールの `alerts_threshold`、`security_alerts_threshold` | 定義された値（YAML 設定仕様 13.5節）なら値に含める。定義にない値は解釈しない（`code_scanning_tools.alerts_threshold`、`code_scanning_tools.security_alerts_threshold`）。GitHub は定義にない値を拒否したため（同 7.8）、返ったときの意味を定める根拠がない |
| ツールのほかのキー | 解釈しない（`code_scanning_tools.<キー>`）。GitHub がツールの未知のキーを拒否したため（同 7.8） |
| ほかのキー | 解釈しない |

### 取得条件による観測不能

| 取得条件 | 観測不能になる設定 | 根拠 |
|---|---|---|
| リポジトリが非公開（`private: true`） | Rulesets の一覧。どの名前の Ruleset も、同じ理由の観測不能になる（ドメインモデルの存在の観測） | GitHub Free の個人アカウントが所有する非公開リポジトリでは、一覧と取得が `403` を返した（GitHub Rules API 仕様 1章）。送れば観測操作の失敗になり、同じ観測のほかの設定も確認できなくなる |

GitHub Pro 以上のアカウントや Organization が所有する非公開リポジトリで Ruleset を利用できるかは確かめておらず、確かめるまでは非公開を一律に観測不能とします。

`show` は、この観測不能を、`rulesets` のキーを省かずにコメントにして、非公開であることを理由として示します（[表示仕様](../../spec/output.md) 5.2節）。公開範囲は設定宣言に書けない設定で `show` に現れず、ほかの行から分からないためです。

### 確かめていない条件

- GitHub が Ruleset の名前を同じとみなす範囲が、Unicode の単純な大文字小文字の畳み込みより広いか。広ければ、同じとみなされる名前が一覧に二つあることは起きない。狭ければ、別々の Ruleset の名前を重複と誤り、状態確認が観測操作の失敗で止まる
- Organization が所有するリポジトリで、`dismissal_restriction` を設定した Ruleset の取得がそれを返すか。返さないまま保存されるなら、reco はそれを観測できず、宣言の7項目だけを送る更新が外し得る。個人アカウントが所有するリポジトリでは、GitHub は送った値を `200` のまま保存しないと見られ、外す値はない（GitHub Rules API 仕様 7.1）
- Admin 以外の書き込みのアクセス（Write、Maintain）を持つ利用者のトークンで、取得が `bypass_actors` を返すか

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-004` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `QR-002` | Quality Requirement |
| `grounding` | [GitHub Rules API 仕様](../../research/rules.md) | Repository File |

## 適用可能性と副作用

Rulesets に固有の適用不能の条件は、リポジトリが非公開であることです。非公開のリポジトリでは、Rulesets が非公開を理由とする観測不能のため、宣言した Ruleset はどれも比較不能になります。取得条件による比較不能は一般には適用可能になり得ますが、GitHub Free の非公開リポジトリでは Ruleset の作成も `403` を返すため（GitHub Rules API 仕様 1章）、適用不能にします。公開範囲を変える宣言は reco にないため、ほかの宣言では解消しません。適用不能の理由には、直し方として `rulesets` のキーを消すことを示します。宣言したどの Ruleset も同じ理由で適用不能になるためです。ほかの設定の照合は続けます。

値が解釈しない部分を含むことと、名前の同一性を判定できないことによる適用不能は、ドメインモデルの照合結果と適用可能性と、照合と変更予定に従います。解釈しない部分による適用不能の理由には、解釈しなかったものを、観測の解釈しない部分の並びで添えます。どちらの適用不能の理由にも、直し方としてその Ruleset を設定宣言から消すことを示します。どちらも GitHub 上の Ruleset によるもので、宣言の値を直しても解消しないためです。存在しないことを宣言した Ruleset の適用不能には、削除したいなら GitHub の画面で消すことも示します（[表示仕様](../../spec/output.md) 3.4節）。`enforcement: evaluate` や `conditions: {}` の Ruleset は、宣言が受け付けない値でも解釈する値のため（観測の解釈しない部分）、照合は Mismatch で、宣言した値へ置き換える変更は適用可能です。

存在しないことを宣言した Ruleset にも、非公開、解釈しない部分、判定できない名前の3つの適用不能が同じく当たります。`enforcement: evaluate` や `conditions: {}` の Ruleset の削除は、消える値の全体を示せるため適用可能です。

宣言と GitHub 上で `target` だけが違う Ruleset も、Mismatch で、値の変更として適用可能です。`target` は同一性ではなく値の項目で（ドメインモデルの管理の単位の形）、GitHub は `PUT` で `target` を変え、`id` を保ちます（GitHub Rules API 仕様 4.2）。`PUT` は値の全体を置き換えるため、元の `target` の対象の条件とルールは残りません。宣言の値は新しい `target` に合うことを入力の検証で確かめているため、別の適用不能の条件は要りません。

宣言の内容から、Pull Request をマージできなくなる設定（承認者のいない個人アカウントのリポジトリで承認数を1以上にするなど）を判定しません。設定の望ましさの評価になるためです（[Constitution](../../CONSTITUTION.md) の Non-Goals）。リポジトリの General で無効にしたマージ方式だけを `allowed_merge_methods` に宣言した場合も同じで、適用可能のまま、注記も添えません。GitHub はこの食い違いをどちら向きにも拒否せず、Ruleset の作成と更新も、General のマージ方式の更新も反映します（GitHub Rules API 仕様 7.1）。General で Squash merge と Rebase merge を無効にしたリポジトリで `required_linear_history` を宣言した場合も同じです。GitHub は、そのリポジトリでのこのルールを持つ Ruleset の作成と `active` への更新も、`active` の Ruleset があるリポジトリでの二つのマージ方式の無効化も反映します（同 7.5）。General で Pull Request を無効にしたリポジトリで `pull_request` のルールを宣言した場合も同じです。GitHub は、Pull Request を求める Ruleset があるリポジトリでの Pull Request の無効化も、無効のあいだの Ruleset の更新も反映します（[GitHub リポジトリ API 仕様](../../research/repositories.md) 4章）。そのため、Ruleset の変更計画の確認と設定変更は General を読みません。

`required_deployments` が、更新の時点に存在しない Environment の名前を持つ Ruleset の作成と値の変更は、適用不能です。GitHub が、存在しない Environment の名前を含む作成と更新を `422` で拒否するためです（GitHub Rules API 仕様 7.7）。reco は宣言されていない Environment を作らないため、Ruleset の宣言だけでは解消しません。更新の時点に存在するとみなす名前は、次の二つです。

- **計画時に観測した名前**：Environments の一覧が返した名前と綴りが完全に一致する名前。GitHub がこのルールの名前を綴りの完全一致で比べるためである。ただし、同じ変更計画が削除する Environment の名前（宣言の名前と同じと判定した観測の名前）は除く。削除は Ruleset の更新より先に実行されるためである
- **同じ変更計画が作成する Environment の名前**：`environments` の宣言の綴り。作成は Ruleset の更新より先に実行され（論理的な設定変更と更新操作）、GitHub は宣言の綴りで作るためである。`environments` の宣言が、既存の Environment と大文字小文字だけが違う名前を書いた場合は、同じ Environment とみなして作成しないため（Environments の設計）、GitHub 上の綴りは変わらず、観測の名前と比べる

適用不能の理由には、更新の時点に存在しない名前を挙げ、直し方として、その Environment を `environments` に `state: absent` 以外で宣言するか、`required_deployment_environments` から外すことを示します。同じ変更計画が削除する Environment の名前も挙がるため、直し方は削除の宣言をやめる場合を含めます。宣言の値が GitHub 上の値と同じ一覧のままでも、ほかの部分を変える値の変更は適用不能です。GitHub は、Ruleset が指す Environment を消したあとも名前を残し、その名前を含む一覧をそのまま送る更新は受け付けますが、順を変えるか一度外して足し直す更新は `422` で拒否しました（同 7.7）。reco は送る並びを GitHub 上の並びに合わせないため、受け付けられるかを承認の前に決められません。適用不能にすることで、GitHub が受け付けるはずの更新も止めますが、止める向きで、消えた名前を宣言から外せば解消します。存在しないことを宣言した Ruleset の削除は、名前によらず適用可能です。同じ変更計画が、宣言した Ruleset が名前を持ち続ける Environment を削除するときは、Environment の削除の変更予定に注記を添えます（[Environments の設計](environments.md) の適用可能性と副作用）。Ruleset の変更予定には注記を添えません。

`code_scanning` を宣言した Ruleset は、リポジトリで Code scanning が構成されているかによらず適用可能です。GitHub は、CodeQL の Default setup が未構成で解析が一つもないリポジトリでも、このルールを持つ Ruleset の作成と更新を受け付けるためです（GitHub Rules API 仕様 7.8）。そのため、Ruleset の変更計画の確認と設定変更は、Default setup の状態（[Security の設計](security.md)）を読みません。`tool` に GitHub 上にないツールの名前を書いた宣言も、GitHub が名前を確かめずに保存するため（同 7.8）、適用可能のまま注記も添えません。どちらの場合も、このルールが求める結果がそろわず、対象のブランチを更新できなくなることがありますが、それは宣言された変更そのものの効果で、解析が走り結果がしきい値を満たすかは reco の確かめる範囲の外です。

`creation` と `update` を `active` の Ruleset に宣言した場合も、適用可能のまま、注記も添えません。二つのルールは Bypass を持たない利用者による対象の ref の作成と更新を拒むため（GitHub Rules API 仕様 7.6）、reco の利用者自身が Bypass にいなければ、その利用者の Push も拒否され得ます。それでも、これは宣言された変更そのものの効果で、どの主体を Bypass に置くかの妥当性を評価することになるため、reco は判定しません。

Ruleset の変更予定に、変更に伴う副作用と再開する設定はありません。`PUT` と削除がリポジトリのマージ方式と Branch protection を変えないことを確かめています（GitHub Rules API 仕様 1章、4.2）。宣言にないルールや Bypass がなくなることは、Ruleset という一つの管理設定の値の変更です（ドメインモデルの一覧の全体を宣言する設定との違い）。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-006` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub Rules API 仕様](../../research/rules.md) | Repository File |

## 論理的な設定変更と更新操作

Ruleset の変更予定は、Ruleset ごとに、一つの更新操作からなる一つの論理的な設定変更です。作成は値を一つの要求で設定するため、作成と値の設定を分けません。削除も一つの更新操作です。論理的な設定変更は、Security の論理的な設定変更のあとに、宣言の `rulesets` の並びで実行します。この並びでは、Environments の論理的な設定変更（作成と削除）が Ruleset の変更より先に実行されます。`required_deployments` が同じ変更計画で作成する Environment を指すとき、GitHub が Environment のない名前を拒否するため（GitHub Rules API 仕様 7.7）、作成を先に済ませておく必要があります。

| 変更予定 | 更新操作 | 関係する現在値と承認時に予定した値 | 期待状態 |
|---|---|---|---|
| 作成 | `POST /repos/{owner}/{repo}/rulesets` | 宣言の名前の Ruleset が存在しないこと | 存在し、値が宣言と同じであること |
| 値の変更 | `PUT /repos/{owner}/{repo}/rulesets/{ruleset_id}` | 宣言の名前の Ruleset が存在し、`id` が計画時と同じで、値の全体が計画時の観測値と同じであること | 存在し、値が宣言と同じであること |
| 削除 | `DELETE /repos/{owner}/{repo}/rulesets/{ruleset_id}` | 値の変更と同じ | 存在しないと確かめられること |

名前は、GitHub と同じく ASCII の大文字小文字を区別せずに比べます。作成の「存在しないこと」も、値の変更で引く Ruleset も、この比べ方で決まります。綴りだけが承認のあとに変わった Ruleset は、`id` と値の全体が同じなら同じ Ruleset として値を変えます。`PUT` は `name` を送らないため、綴りは GitHub 上のまま残ります。

値の変更の `PUT` の宛先は、承認時に予定した `id`（計画時の観測で、その名前の Ruleset が持っていた `id`）です。更新直前の観測では、値の全体を計画時の観測値と比べます。`PUT` は Ruleset の全体を置き換え、宣言が変えない部分を承認のあとに外部主体が足していても消すため、変える予定の部分だけを比べることはしません。宣言の名前の Ruleset が消されたか名前を変えられて存在しない場合と、`id` が計画時と違う（作り直された）場合は、関係する現在値の変化として `PUT` を送りません。

削除の `DELETE` の宛先も、承認時に予定した `id` です。変更前提は値の変更と同じで、更新直前の観測の値の全体を計画時の観測値と比べます。計画時の観測値は、承認の前に消える値として示した全体です。

解釈しない部分を含む Ruleset と判定できない名前の扱いは、ドメインモデルの変更前提と期待状態の確認に従います。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-010` | Functional Requirement |
| `alignment` | `FR-012` | Functional Requirement |
| `alignment` | `INV-004` | Invariant |
| `alignment` | `INV-005` | Invariant |
| `grounding` | [GitHub Rules API 仕様](../../research/rules.md) | Repository File |

## 更新方式

作成の `POST` には、`name`（設定宣言の綴り）、`target`、`enforcement`、`conditions`（`{"ref_name": {"include": [...], "exclude": [...]}}`）、`bypass_actors`、`rules` をすべて送ります。トップレベルのフィールドを省略しないのは、省略したときの既定値を reco が値として持たないためです。本文の細則は次のとおりです。

- **空の集合**：`include`、`exclude`、`bypass_actors`、`rules` が空なら `[]` を送る。`[]` を明示した `POST` が空の配列で作ることを確かめている（GitHub Rules API 仕様 4.1）
- **並び**：`include`、`exclude`、`bypass_actors`、`rules` は宣言の並びで送る。比較は並びを問わないため、GitHub が並びを保つことには依拠しない
- **`DeployKey`**：`actor_id: null` を送る。公式資料が `DeployKey` では `null` にするとし、`null` の `POST` が受け付けられることを確かめている（同 6章）
- **`pull_request`**：`parameters` に宣言の7項目を必ず送る。`allowed_merge_methods` は宣言の並びで送る。どれかを送らないと、GitHub がその項目を既定値で保存するため（同 7.1）。`required_reviewers` は送らず、既定値の `[]` で保存される
- **`deletion`、`non_fast_forward`、`required_signatures`、`required_linear_history`、`creation`、`update`**：`{"type": "deletion"}` のように `type` だけを送り、`parameters` を持たせない（同 7.2、7.4、7.5、7.6）。`update` も `update_allows_fetch_and_merge` を送らない。GitHub は `parameters` のない `update` を受け付ける（同 7.6）
- **`required_status_checks`**：`parameters` に、`required_status_checks`（空なら `[]`）、`strict_required_status_checks_policy`、`do_not_enforce_on_create` を必ず送る。`do_not_enforce_on_create` を送らないと、GitHub が `false` で保存するため（同 7.3）。チェックは `context` と、宣言したときだけ `integration_id` を送る。インストールされていない App の `integration_id` は、GitHub が `422` で拒否し（同 7.3）、更新操作の失敗になる
- **`required_deployments`**：`parameters` に `required_deployment_environments`（空なら `[]`）を必ず宣言の並びで送る。送らないと、GitHub が `[]` で保存するため（同 7.7）
- **`code_scanning`**：`parameters` に `code_scanning_tools` を必ず宣言の並びで送り、ツールごとに `tool`、`alerts_threshold`、`security_alerts_threshold` を送る。`parameters` を送らないと、GitHub が `CodeQL` の既定のツールで保存するため（同 7.8）

正常応答は `201` で、本文は詳細の取得と同じ形です（同 4.1）。更新の契約は詳細の取得契約で、本文が適合しなければ成否不明とします。解釈しない部分を含む本文は契約に適合する応答として成功とし、作成した値は更新後の観測で確かめます。存在しない `RepositoryRole` の ID に GitHub は `500` を返して変更を反映しませんが（同 1章）、`5xx` の一般の扱いどおり成否不明とします。

値の変更の `PUT` には、作成の `POST` から `name` を除いた5つのフィールドを、同じ細則ですべて送ります。名前を送らないのは、reco が Ruleset の名前を変えないためです（ドメインモデルのリポジトリリソースの同一性）。ほかのフィールドを省略しないのは、`PUT` が省略したフィールドの既存の値を保持するためです（GitHub Rules API 仕様 4.2）。省略すると、承認の前に示した値と違う値が残ります。`name` を除いた5つを送る `PUT` が `name` と `id` を保ったまま値を置き換えることを確かめています（同 4.2）。`pull_request` の `required_reviewers` は、送らない更新で既定値に戻るため（同 7.1）、期待状態と一致します。

`PUT` の正常応答は `200` で、本文は詳細の取得と同じ形です（同 4.2）。更新の契約と、解釈しない部分を含む本文、`5xx` の扱いは作成と同じです。

削除の `DELETE` は本文を送りません。正常応答は本文のない `204` です（同 1章）。存在しない `id` への `DELETE` に GitHub が返す `404`（同 1章）は、`4xx` の一般の扱いどおり更新操作の失敗で、存在しないことの確認に読み替えません。

作成、値の変更、削除のどの更新エンドポイントでも、reco が観測するのは宛先の Ruleset だけのため、ほかの設定は変更対象外の設定として比べません。削除が同じリポジトリのほかの Ruleset を変えないことを確かめています（同 1章）。更新操作の成功後の不一致に添える `Possible cause:` の候補もありません。GitHub が `200` を返しながら送った値を変えて保存した事例（同じ種類のルールをまとめる、名前の前後の空白を除くなど）は、どれも宣言の検証で送らない形です。

拒否には、`Possible cause:` に次の候補を挙げます。

- **作成の `422`**：同じ名前（大文字小文字だけが違う名前を含む）の Ruleset が更新直前の観測のあとに作られた可能性（下の防げない競合）と、書いた値を GitHub が受け付けなかった可能性
- **値の変更の `422`**：書いた値を GitHub が受け付けなかった可能性。受け付けない値には、Bypass の主体（`Integration` の `actor_id` など）、リポジトリにインストールされていない App の `integration_id`（同 7.3）、`required_deployments` が指す、消された Environment（下の防げない競合）がある
- **値の変更と削除の `404`**：Ruleset が更新直前の観測のあとに消された可能性

### 防げない競合

更新直前の観測と `POST` のあいだに外部主体が同じ名前（大文字小文字だけが違う名前を含む）の Ruleset を作った場合、GitHub は `422` で作成を拒否し、Ruleset を作りません（GitHub Rules API 仕様 2章）。同じ名前の Ruleset が二つになることはなく、作成は更新操作の失敗になります。

計画時の観測と `POST` か `PUT` のあいだに、外部主体が `required_deployments` の指す Environment を消した場合、GitHub は `422` で拒否し（同 7.7）、作成と値の変更は更新操作の失敗になります。更新直前の観測は Environment を読まないため、この変化を変更前提の不成立としては扱わず、`4xx` の一般の扱いどおり要求を送り直しません。

更新直前の観測と `PUT` のあいだに外部主体が Ruleset を変えた場合、`PUT` はその変更も置き換えます。このあいだに Ruleset が消された場合、GitHub は `404` を返し（同 4.2）、値の変更は更新操作の失敗になります。このあいだに名前を変えられた場合は、`id` が変わらないため（同 2章）、`PUT` は宣言にない名前になった Ruleset の値を置き換えます。`PUT` の宛先は `id` でしか示せず、名前を条件にした更新要求がないためです。更新後の観測では宣言の名前の Ruleset が存在しないため、期待状態との不一致で失敗になり、利用者は `plan` でその Ruleset が作成として出ることから気づけます。

更新直前の観測と `DELETE` のあいだに外部主体が Ruleset を変えた場合、`DELETE` はその変更ごと Ruleset を消します。このあいだに Ruleset が消された場合、GitHub は `404` を返し（同 1章）、削除は更新操作の失敗になります。このあいだに名前を変えられた場合は、`id` が変わらないため（同 2章）、`DELETE` は宣言にない名前になった Ruleset を消します。`DELETE` の宛先も `id` でしか示せず、名前を条件にした削除の要求がないためです。消えるのは、承認の前に値の全体を示し、更新直前の観測で `id` と値を確かめた Ruleset そのものです。

この場合、更新後の観測では宣言の名前の Ruleset が存在しないため、期待状態と一致し、変更結果は完了になります。値の変更と違い、名前の変更は reco の表示に現れません。reco はこの競合を防がず、検出もしません。reco が変更対象に選んだのは、更新直前の観測で宣言の名前を持つと確かめた Ruleset で、そのあとの名前の変更は外部主体による同時変更に当たり、INV-001 が防ぐ対象に含みません。名前を変えられた Ruleset を reco は同じものとして追わないため、更新後の観測でも区別できません（ドメインモデルのリポジトリリソースの同一性）。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-011` | Functional Requirement |
| `alignment` | `FR-013` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub Rules API 仕様](../../research/rules.md) | Repository File |

## シナリオと反例

| 状況 | 解釈 | 誤った解釈 |
|---|---|---|
| 非公開リポジトリの状態確認 | Ruleset の要求を送らず、Rulesets を非公開を理由とする観測不能として示す。ほかの設定を示して成り立つ | 一覧を送り、`403` で観測操作の失敗にする。または、Ruleset が一つもないと示す |
| 公開リポジトリで一覧が `403` を返した | 観測操作の失敗 | 非公開と同じ観測不能にする |
| `pull_request` の `allowed_merge_methods` が `["squash"]` | 解釈できた値。`allowed_merge_methods` を値に含める | 既定値でないので解釈しない部分とする |
| `pull_request` の `required_reviewers` が空でない | 解釈しない部分を含み、値を作らない | ほかの7項目が読めたので値を作る |
| `allowed_merge_methods` を3方式で宣言し、GitHub 上は `["squash"]` で、ほかは宣言と同じ | Mismatch で適用可能。`allowed_merge_methods` の差を示し、宣言の値で置き換える | GitHub 上の値を保つため適用不能にする |
| `allowed_merge_methods` が宣言と順序だけ違う | Match | 並びが違うので更新する |
| General で `allow_squash_merge` を無効にしたリポジトリで、`allowed_merge_methods: [squash]` を宣言した | 適用可能で、注記も添えない | マージできなくなるので適用不能にする。または、警告を添える |
| Squash merge と Rebase merge を無効にしたリポジトリで、`required_linear_history` を宣言した | 適用可能で、注記も添えない | Merge commit しか残らないので適用不能にする。または、警告を添える |
| 取得の応答に `bypass_actors` がない | 観測操作の失敗 | Bypass がないとして空集合で読む |
| `target` が `push` の Ruleset | 解釈しない部分を含み、値を作らない。存在はするため、名前は示す | 一覧から省く |
| `target` が `tag` の Ruleset | 解釈できた値。`show` は値の行で示し、設定ファイルとして読み戻せる | Push と同じく解釈しない部分にする |
| 一覧が100件を返した | 観測操作の失敗 | 100件をすべての Ruleset とする |
| `target: branch` で宣言した名前の Tag Ruleset がある | Mismatch で適用可能。`target: tag -> branch` と、変わる対象の条件とルールを示し、同じ `id` へ `PUT` を送る | 別の `target` なので Branch Ruleset を作成する。または、種類が違うので適用不能にする |
| 宣言と同じ名前の Push Ruleset がある | 解釈しない部分を含む観測不能で、適用不能。作成も計画しない（名前は `target` をまたいで一意） | 別の `target` なので作成する。または、`push` から宣言の `target` へ変える |
| GitHub 上の Tag Ruleset が `~DEFAULT_BRANCH` を持つ | 解釈できた値。宣言した値への置き換えも、削除も適用可能 | 宣言できない値なので適用不能 |
| GitHub 上に `merge_queue` を持つ Ruleset を、`pull_request` と `deletion` だけで宣言した | 解釈しない部分を含む観測不能で、適用不能 | 宣言にないルールなので外す |
| GitHub 上の `update` が `parameters` に `update_allows_fetch_and_merge` を持つ | 解釈しない部分を含み、値を作らない | 宣言できない値なので無視して `update` と読む。または、`false` と読む |
| `active` の Ruleset に、Bypass を置かずに `creation` と `update` を宣言した | 適用可能で、注記も添えない | reco の利用者自身も Push できなくなるので適用不能にする。または、警告を添える |
| `required_deployment_environments: [staging]` を宣言し、GitHub 上に `staging` の Environment がない | 適用不能。理由に `staging` を挙げる。Environments の一覧は、`environments` を宣言していなくても読む | Environment を作る。または、GitHub に送って `422` で失敗させる |
| `required_deployment_environments: [staging]` を宣言し、同じリポジトリの `environments` が `staging` を作成する | 適用可能。Environment の作成のあとに Ruleset を作成か変更する | Environment がまだないので適用不能にする |
| `required_deployment_environments: [Staging]` を宣言し、GitHub 上の Environment は `staging` | 適用不能。理由に `Staging` を挙げる | Environment の名前は大文字小文字を区別しないので、存在するとみなす |
| GitHub 上の Ruleset の `required_deployment_environments` が、消された Environment の名前を持ち、宣言もその名前を持ち、`enforcement` だけが違う | 適用不能。理由に消えた名前を挙げる | GitHub 上と同じ一覧を送れば受け付けられるので、適用可能にする |
| GitHub 上の Ruleset の `required_deployment_environments` が、消された Environment の名前を持ち、宣言と値が一致する | Match。変更予定がないため適用可能性を判断しない。同じ変更計画がその Environment を削除するなら、削除の変更予定に注記を添える | 存在しない名前を指すので適用不能にする |
| CodeQL の Default setup が未構成のリポジトリで `code_scanning` を宣言した | 適用可能で、注記も添えない。Default setup の状態は読まない | 結果がそろわないので適用不能にする。または、Default setup を構成してから Ruleset を作る |
| `tool: CodeQL` を宣言し、GitHub 上のツールは `codeql` | Mismatch で適用可能。なくなるツールと加わるツールとして示す | ツールの名前は大文字小文字を区別しないので Match にする |
| GitHub 上の `code_scanning` が、同じ `tool` でしきい値の違うツールを二つ持つ | 解釈できた値。宣言とは一致せず、宣言の値で置き換える | 宣言できない値なので解釈しない部分にする |
| GitHub 上のツールの `alerts_threshold` が定義にない値 | 解釈しない部分を含み、値を作らない | 既定値の `errors` と読む |
| GitHub 上に `required_signatures` を持つ Ruleset を、それを書かずに宣言した | Mismatch で適用可能。外れるルールとして示し、宣言の値で置き換える | 解釈しない部分として適用不能にする |
| GitHub 上のステータスチェックが宣言と順序だけ違う | Match | 並びが違うので更新する |
| 取得の `integration_id` が `null` | 解釈しない部分を含み、値を作らない | 発行元を限らないチェックと読む |
| 非公開リポジトリで `rulesets` を宣言した | 比較不能で適用不能。Ruleset の要求を送らない。ほかの設定の照合は続ける | 一覧を送り、`403` で観測操作の失敗にする |
| 作成を承認したあと、外部主体が大文字小文字だけが違う名前の Ruleset を作った | 関係する現在値の変化。`POST` を送らず未実行 | 綴りが違うので作成する。または、同じ値なので完了 |
| 値の変更を承認したあと、外部主体がその Ruleset の名前を変えた | 宣言の名前の Ruleset が存在しなくなり、関係する現在値の変化。未実行 | `id` が同じなので、新しい名前の Ruleset へ `PUT` を送る |
| 存在しないことを宣言した Ruleset が `conditions: {}` で存在する | Mismatch で適用可能。`conditions: {}` を含む値の全体を示して削除する | 宣言できない値なので適用不能 |
| 存在しないことを宣言した Ruleset が `merge_queue` のルールを持つ | 解釈しない部分を含む観測不能で、適用不能。消える値の全体を示せない | 存在するので削除する |

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-004` | Functional Requirement |
| `alignment` | `QR-002` | Quality Requirement |
| `grounding` | [GitHub Rules API 仕様](../../research/rules.md) | Repository File |
