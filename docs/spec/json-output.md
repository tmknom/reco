# JSON 表示仕様

## 1. 目的と適用範囲

本ドキュメントは、`--format json` を指定した実行（JSON モード）が stdout に書く JSON の外部契約を定めます。対象は、JSON の構造、フィールドとその有無の条件、列挙とその閉じ方、版と互換性、語彙です。`--format` のオプションと、JSON が返らない場合は [CLI 仕様](cli.md) が、`default` の表示は [表示仕様](output.md) が定めます。

[JSON 出力の JSON Schema](../../schema/json-output.schema.json) は、本ドキュメントの構造を機械が検証できる形にしたものです。正本は本ドキュメントで、JSON Schema と reco の出力が食い違えばテストが失敗します。フィールドと列挙を決める原則は [JSON 出力の設計規約](../contributing/json-output-policy.md) が定めます。

`--format json` は、`show`、`plan`、`apply` のすべてが受け付けます。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-014` | Functional Requirement |

## 2. 共通の構造

### 2.1 トップレベル

stdout の JSON は、次のフィールドを持つ一つのオブジェクトです。

| フィールド | 型 | 有無 | 意味 |
|---|---|---|---|
| `format_version` | 文字列 | 常に | JSON の外部契約の版。いまは `v1alpha2`（6章） |
| `status` | 文字列 | 常に | コマンドの終わり方（2.2節） |
| `repository` | オブジェクト | `show` で、`status` が `errored` でないとき | 観測結果（8章） |
| `approval` | オブジェクト | `apply` で、`status` が `errored` でないとき | 承認（10.2節） |
| `repositories` | 配列 | `plan` と `apply` で、`status` が `errored` でないとき | 変更計画（9章）。`apply` では変更結果も持つ（10章） |
| `error` | オブジェクト | `status` が `errored` のとき | 失敗結果（5章） |

実行したコマンドの名前と Repository ID は出しません。受け手は自分が実行したコマンドを知っているためです。`show` は、`--repo` に渡したリポジトリの名前も出しません。`plan` と `apply` は、`--repo` を省くと設定ファイルが対象を決めるため、リポジトリごとにリポジトリ指定を出します（9.1節）。

### 2.2 `status` と終了コード

| `status` | 意味 | 終了コード |
|---|---|---:|
| `succeeded` | 利用者の操作が結果を作った。`show` では観測に成功した（観測不能の設定を含む場合も）。`plan` では、変更予定がないか、すべての変更予定が適用可能だった。`apply` では、変更予定がなかったか、承認のあとすべての論理的な設定変更が完了した | `0`。`--detailed-exitcode` を指定した `plan` で変更予定があれば `2` |
| `not_applicable` | 変更計画に適用不能な変更予定がある（`plan` と `apply` で使う） | `1` |
| `not_approved` | 承認が成立しなかった（`apply` で使う） | `1` |
| `not_completed` | 承認のあとで、完了しなかった論理的な設定変更がある（`apply` で使う） | `1` |
| `errored` | 結果を作れなかった。`error` だけを持つ | `1` |

`status` が `succeeded` でなければ終了コードは `1` で、`succeeded` なら `0` か、`--detailed-exitcode` を指定した `plan` で変更予定があるときの `2` です。受け手は、成否について、終了コードと `status` のどちらを読んでも同じ判断になります。`2` は `succeeded` の中の区別で、変更予定があることは `changes` でも読めるため（9.1節）、`status` に別の値を設けません。結果を作れなかったことは、変更結果の失敗とは別の区別です（[ドメインモデル](../design/domain.md) 4.10節）。そのため、論理的な設定変更の `failed` と違う語（`errored`）にしています。

### 2.3 フィールドと値の規則

- **名前**：フィールド名と列挙値は `snake_case` にする。設定のキーと、設定宣言と同じ形の値の中の名前と列挙値は、設定宣言の綴りのまま（`not-configured`、`RepositoryRole` など）にする
- **`null`**：使わない。値を確かめられなかったことは `unavailable_reason` で表す（3.3節）
- **有無**：フィールドは、常にあるか、本ドキュメントに書いた条件のときだけあるかのどちらかである。フィールドがないことは、その条件が成り立たないことだけを表し、`false` や「存在しない」を表さない
- **配列**：常にある配列は、要素がなくても `[]` で出す
- **真偽値のフィールド**：使わない。設定の値（`value`）が真偽値であることはある
- **整数**：ID（Bypass の `actor_id`、担当者の `id`）は JSON の数値で出す

### 2.4 出力の形

- 文字コードは UTF-8 で、一つの JSON オブジェクトのあとに改行を一つ書く
- 字下げの有無と幅、空白、オブジェクトのキーの順は外部契約にしない
- HTML 向けのエスケープ（`<`、`>`、`&` を `<` などにすること）をしない
- 配列の順は外部契約である。観測した値の中の配列は GitHub が返した順で、重複も残す。期待値の中の配列は宣言した順である。設定、リポジトリリソース、変更予定の配列の順は 8章と 9章が定める

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-014` | Functional Requirement |
| `alignment` | `QR-002` | Quality Requirement |

## 3. 設定の識別と値、観測結果

### 3.1 設定の識別

設定とリポジトリリソースは、キーと、名前で区別する要素ごとのフィールドで識別します。

| フィールド | 意味 |
|---|---|
| `key` | [YAML 設定仕様](configuration.md) のキーを、トップレベルのキーから `.` でつないだもの（`general.allow_auto_merge`、`environments.wait_timer`）。シーケンスの要素を名前で区別するところ（Environment、Variable、Ruleset）の名前と添字は含めない。リポジトリリソースそのものは、その一覧のキー（`environments`、`actions.variables`、`environments.variables`、`rulesets`）で表す |
| `environment` | Environment の名前。`key` が `environments` か `environments.` で始まるときに持つ |
| `variable` | Variable の名前。`key` が `actions.variables` か `environments.variables` のときに持つ |
| `ruleset` | Ruleset の名前。`key` が `rulesets` のときに持つ |

```json
{"key": "general.allow_auto_merge"}
{"key": "environments.wait_timer", "environment": "production"}
{"key": "environments.variables", "environment": "production", "variable": "REGION"}
```

`show` の名前は、GitHub が返した綴りです。名前に `.` が入り得るため、受け手はキーと名前を連結した文字列で設定を識別しないでください。

### 3.2 設定の値

値は、設定宣言の YAML のそのキーの値を JSON にした形です。真偽値は `true` と `false`、整数（`wait_timer` の分、`days` の日数）は数値、文字列と列挙は文字列、集合と一覧は配列、設定グループと Ruleset はオブジェクトにします。値の形は JSON Schema の `*_value` の定義が定めます。

- **宣言と同じ形だけを出す**：担当者の login、Dependabot security updates の一時停止、保持日数の上限のような付随情報は出さない
- **Ruleset の名前**：Ruleset の値は `name` を持たない。名前は識別の `ruleset` が持つ
- **`conditions: {}`**：Ruleset の `conditions` が `ref_name` を持たないことと、空の配列を持つことを区別する（設定宣言と同じ）
- **Variable の値**：Repository Variable と Environment Variable の値は、`default` の表示と同じく、そのまま出す（7章）

### 3.3 観測結果

観測結果は、値、値を確かめられなかった理由、リポジトリリソースの存在を、別のフィールドで表します。

| フィールド | 持つとき | 内容 |
|---|---|---|
| `value` | 値を確かめられた | 設定宣言と同じ形の値（3.2節） |
| `unavailable_reason` | 値か存在を確かめられなかった | 観測不能の理由（3.4節） |
| `related_settings` | 観測不能の理由が関わる設定を伴う（3.4節） | 関わる設定の識別（3.1節）の配列。値は持たない |
| `existence` | リポジトリリソースで、存在を確かめられた | `present` か `absent` |

設定は、`value` と `unavailable_reason` のちょうど一方を持ちます。値を持たない種類のリポジトリリソース（Environment）は、存在してもどちらも持ちません。

値を確かめられたかは、`value` と `unavailable_reason` のどちらがあるかで決まります。受け手は `has("value")` で確かめてください。jq や JavaScript では、ないフィールドを読むと `null` になり、偽として扱われます。`if .value then ... end` と書くと、確かめられなかった真偽値の設定を `false` と読み違えます。真偽値の設定が偽であることは、`.value == false` と明示して比べてください。

### 3.4 観測不能の理由

`unavailable_reason` の値は次のとおりです。開いた列挙で、値が足されることがあります（6章）。

| `unavailable_reason` | 意味 | 性質 | `related_settings` |
|---|---|---|---|
| `not_used_by_upper_setting` | 上位の設定が、その設定を使う状態にない（GitHub Actions が無効、CodeQL の Default setup が未構成、上位の設定がその設定を使わない値）。その設定は効いていない | 設定が効いていない | 上位の設定 |
| `public_repository` | 公開リポジトリでは効かない設定である | 設定が効いていない | なし |
| `private_repository` | 非公開リポジトリでは GitHub が値を返さない | 設定が効いていない | なし |
| `parent_absent` | 属する先のリポジトリリソースが存在しない。属する先は、要素の識別のうち、要素自身でなく属する先を名指すフィールドが指す（Environment の中の設定と Environment Variable では `environment`） | 設定が効いていない | なし |
| `existence_unknown` | 同じかどうかを判定できない名前があり、存在を確かめられなかった | reco が確かめられなかった | なし |
| `uninterpreted_parts` | reco が解釈しない部分を含み、値を確かめられなかった | reco が確かめられなかった | なし |
| `unknown_value` | GitHub が reco の知らない値を返した | reco が確かめられなかった | なし |
| `not_returned` | GitHub がその値を応答に含めなかった | reco が確かめられなかった | なし |

理由の語は設定の名前を含みません。どの設定のために観測できなかったかは、`related_settings` が示します。`related_settings` は、表の「`related_settings`」の列が「なし」でない語のときだけ持ち、空の配列にはしません。リポジトリリソースの一覧（8.3節）の要素とまとまりは `related_settings` を持ちません。そこに現れる理由は、関わる設定を伴わないためです。

```json
{"key": "actions.permissions.sha_pinning_required", "unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}]}
```

どの設定がどの理由で観測不能になるかは、[設定ごとの設計](../design/settings/README.md) が定めます。

### 3.5 出さないもの

- **解釈しなかった部分と、知らない値の文字列**：解釈しなかった部分の名前と、GitHub が返した reco の知らない値の文字列は出さない。どれに当たるかは `uninterpreted_parts` と `unknown_value` で示し、何を解釈しなかったかは `default` の表示で読む
- **宣言を受け付けない値**：Environment の保護ルールのうち reco が種類を知らないものと、担当者のいない保護ルールの有無は出さない。Environment Secret の名前は、`show` の JSON に出さず、`plan` の JSON では Environment の削除で消えるものだけを出す（9.7節）

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-004` | Functional Requirement |
| `alignment` | `FR-014` | Functional Requirement |
| `alignment` | `QR-002` | Quality Requirement |

## 4. JSON が返らない場合

JSON モードの stdout は、一つの JSON オブジェクトか、JSON を返さない場合（[CLI 仕様](cli.md) 5.1節）の空か不完全な出力のどちらかです。人向けの表示が stdout に混ざることはありません。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-014` | Functional Requirement |

## 5. 失敗結果

### 5.1 形

JSON モードを選べている実行が結果を作れずに終わると、`status` が `errored` で、`error` だけを持つ失敗結果を書きます。途中まで得た観測結果は持ちません。`plan` で二つ目以降のリポジトリの観測に失敗したときも、観測できたリポジトリの変更計画は書きません。`apply` が失敗結果を書くのは、更新を開始する前（承認が成立する前）に限ります。承認が成立したあとは、中断でも reco の不具合でも、変更結果を持つ結果を書きます（10.5節）。

```json
{
  "format_version": "v1alpha2",
  "status": "errored",
  "error": {
    "code": "observation_failed",
    "cause": "not_found",
    "repository": "example/missing",
    "message": "fetch repository example/missing: not found or not accessible (HTTP 404): the repository name may be misspelled, or the account that owns the token may not have the Admin role on the repository; check the name, and the active account with gh auth status if the token comes from gh"
  }
}
```

| フィールド | 有無 | 意味 |
|---|---|---|
| `code` | 常に | 失敗の分類（5.2節） |
| `cause` | `code` が `observation_failed` のとき | GitHub への要求の失敗の種類（5.3節） |
| `repository` | `code` が `observation_failed` のとき | 観測に失敗したリポジトリのリポジトリ指定。`show` では `--repo` に渡した綴り、`plan` と `apply` では設定宣言の綴り |
| `message` | 常に | エラーの文。stderr のエラーの1行は、同じ文を1行に直して示す（[CLI 仕様](cli.md) 5章）。外部契約にしない |

### 5.2 失敗の分類

`code` は閉じた列挙です。受け手の取れる行動が変わる単位で分けています。

| `code` | 意味 | 受け手がすること |
|---|---|---|
| `invalid_input` | 設定ファイルの読み込みか入力検証に失敗した。宣言していないリポジトリを `--repo` で選んだ（`plan` と `apply` で使う） | 設定ファイルかオプションを直す |
| `credentials_unavailable` | どこからもトークンを得られない（GitHub CLI からの取得の失敗を含む） | 環境変数を設定するか、`gh` にログインする |
| `observation_failed` | 観測操作に失敗した（GitHub への要求の失敗と、アーカイブ済みのリポジトリ） | `cause` を見て、待って再実行するか、トークンやリポジトリ指定を直す |
| `interrupted` | 結果を作る前に中断（`SIGINT`、`SIGTERM`）を受けた | 止めた事情による |
| `presentation_failed` | 変更計画、承認プロンプト、自動承認の通知のどれかを stderr に書けなかった（`apply` で使う）。更新は開始していない | stderr の書き込み先を直す |
| `internal_error` | 結果を作る前に、ほかの分類に当たらない失敗で止まった。reco が自身の不具合（内部の前提の破れ）を検出して止まったときは、この分類の失敗結果も書かず、JSON を返さない（[CLI 仕様](cli.md) 5.1節） | 人が調べる |

中断は、ほかの分類より先に判定します。中断によって GitHub への要求が終わらなかった場合も、`observation_failed` ではなく `interrupted` です。受け手が再試行すべき通信の失敗と、利用者が止めた実行を取り違えないためです。

### 5.3 GitHub への要求の失敗の種類

`cause` は、観測操作か更新要求が失敗した種類を示します。種類は、GitHub への要求の失敗の種類と、観測操作だけに現れるアーカイブ済みのリポジトリです。アーカイブ済みのリポジトリでは、GitHub への要求は成功していますが、reco がそこで観測を打ち切ります。失敗結果の `error.cause` と、`apply` の論理的な設定変更の `cause`（10.4節）は同じ語を使います。`cause` の値は次のとおりです。開いた列挙で、値が足されることがあります（6章）。

| `cause` | 意味 |
|---|---|
| `unauthorized` | 認証情報が受け入れられなかった（HTTP 401） |
| `forbidden` | 操作が拒否された。レート制限と判定できる拒否は含めない |
| `rate_limited` | GitHub の利用枠の超過により拒否された |
| `not_found` | GitHub が対象を見つけられないと応答した。権限のない非公開リポジトリでも返るため、不存在とは限らない |
| `unprocessable` | GitHub が要求の内容を処理できないと応答した |
| `conflict` | GitHub が要求を対象の現在の状態と両立しないと応答した |
| `redirect` | リダイレクト応答を受けて追従しなかった。リポジトリが名前変更か移転された可能性がある |
| `unexpected_response` | 取得か更新の契約に適合しない応答を受けた。トークンの持ち主がそのリポジトリで十分なロールを持たないときにも返る |
| `communication_failure` | 接続の失敗、時間切れなどで応答を受け取りきれなかった。中断はここに含めず、失敗結果では `code` の `interrupted`、論理的な設定変更では `reason` の `interrupted` で示す |
| `archived_repository` | リポジトリがアーカイブ済みのため、観測を打ち切った |

HTTP ステータスは `message` にだけあり、別のフィールドにしません。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-014` | Functional Requirement |
| `alignment` | `QR-001` | Quality Requirement |
| `alignment` | `QR-002` | Quality Requirement |

## 6. 列挙と互換性

### 6.1 版

版は `format_version` に文字列で出し、reco のリリースバージョンとは独立させます。いまの版は `v1alpha2` です。

- **alpha の間**：互換を約束しない。ただし、リリースした版の出力と非互換の変更をしたら番号を上げる（`v1alpha2` → `v1alpha3`）。同じリリースに入る非互換の変更は、一つの番号にまとめる
- **`v1` に上げるとき**：互換の約束を決め直す。古い版の出力を残す仕組みは、alpha の間は作らない
- **受け手**：知らない `format_version` を拒否する

| 変更 | 扱い |
|---|---|
| 任意のフィールドの追加 | 版を上げない |
| 開いた列挙の値の追加 | 版を上げない |
| フィールドの削除と改名、型の変更、既存のフィールドの意味の変更、常にあるフィールドの追加 | alpha の番号を上げる |
| 閉じた列挙の値の追加と変更 | alpha の番号を上げる |
| 開いた列挙の既存の値の削除と、意味の変更 | alpha の番号を上げる |
| オブジェクトのキーの順、字下げ | 外部契約にしない |

### 6.2 閉じた列挙と開いた列挙

| 列挙 | 区分 |
|---|---|
| `status`、`existence`、`error.code`、`applicability.state`、`approval.method`、`approval.result`、`approval.reason`、`apply` のリポジトリの `result`、`logical_changes[].result`、`resumed_settings[].certainty` | 閉じた列挙。値の一覧が契約で、値の追加と変更は alpha の番号を上げる |
| `key`、`unavailable_reason`、`cause`、`applicability.reason`、`side_effects[].kind`、`notes[].kind`、`logical_changes[].reason` | 開いた列挙。GitHub と reco の扱う設定が増えるにつれて値が増え、値の追加では版を上げない |

受け手は、開いた列挙の知らない値を、成功、一致、問題なしと読まないでください。開いた列挙の値は、閉じた列挙のフィールドと一緒に現れ、結論は閉じた列挙のほうで読めます（`unavailable_reason` の値を知らなくても、値を確かめられなかったことは分かる）。

### 6.3 JSON Schema の読み方

公開する JSON Schema は、版を上げない変更（任意のフィールドの追加、開いた列挙の値の追加）を拒否しません。受け手が古いスキーマで新しい出力を検証しても失敗しないようにするためです。開いた列挙は、既知の値と、知らない文字列のどちらも受け入れる形で書きます。reco 自身のテストは、未知のフィールドと開いた列挙の知らない値をどちらも拒否する厳しい読み方で、出力がスキーマと食い違わないことを確かめます。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-014` | Functional Requirement |

## 7. 秘密情報

- 認証情報（トークン、認証ヘッダー、GitHub CLI の出力）は、成功でも失敗でも出さない。`error.message` にも含めない
- Repository Variable と Environment Variable の値は出す。`default` の表示と同じく秘密情報として扱わないが、JSON を保存・共有するときは、値が含まれることに注意する
- GitHub が返した、reco の検証していない文字列は、名前（`environment`、`variable`、`ruleset`、`secret`）と値のほかに出さない（3.5節）
- Environment Secret は名前だけを出し、値と更新日時は出さない。reco は Secret の値を読まない

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `QR-001` | Quality Requirement |

## 8. `show` の結果

### 8.1 構造

```json
{
  "format_version": "v1alpha2",
  "status": "succeeded",
  "repository": {
    "settings": [],
    "resources": []
  }
}
```

- **`settings`**：設定の要素の配列。要素は識別（3.1節）と、`value` か `unavailable_reason`（3.3節）を持つ
- **`resources`**：リポジトリリソースを、種類と属する先ごとにまとめた配列（8.3節）

### 8.2 設定

`settings` は、reco が扱うすべてのリポジトリ設定の管理の単位を一度ずつ持ち、存在する Environment ごとに Environment の中の設定（`environments.deployment_branch_policy`、`environments.reviewers`、`environments.prevent_self_review`、`environments.wait_timer`、`environments.can_admins_bypass`）を持ちます。並びは YAML の `show` と同じ（[YAML 設定仕様](configuration.md) の章と表の並び）で、Environment の中の設定は、GitHub が返した Environment の順に、`actions` の設定と `security` の設定のあいだに置きます。

YAML の `show` は、取得条件がほかの行から分かる設定の行を省きます（[表示仕様](output.md) 5章）。JSON は省かず、`unavailable_reason` で出します。受け手に、ほかの要素から取得条件を推し量らせないためです。

```json
{"key": "general.delete_branch_on_merge", "value": true}
{"key": "actions.permissions.selected_actions", "unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.allowed_actions"}]}
{"key": "environments.wait_timer", "environment": "production", "value": 30}
```

受け手は、`key` と名前で要素を選べます。

```text
jq '.repository.settings[] | select(.key == "environments.wait_timer" and .environment == "production")'
```

### 8.3 リポジトリリソース

`resources` は、リポジトリリソースを種類と属する先ごとにまとめます。並びは、Repository Variable（`actions.variables`）、Environment（`environments`）、Environment ごとの Environment Variable（`environments.variables`。Environment は GitHub が返した順）、Ruleset（`rulesets`）です。

| フィールド | 有無 | 意味 |
|---|---|---|
| `key` | 常に | リポジトリリソースの種類（3.1節） |
| `environment` | `key` が `environments.variables` のとき | 属する Environment の名前 |
| `items` | 一覧を確かめられたとき | 存在するリポジトリリソースを、GitHub が返した順に持つ。ないときは `[]` |
| `unavailable_reason` | 一覧を確かめられなかったとき | 観測不能の理由（3.4節） |

`items` と `unavailable_reason` は、ちょうど一方を持ちます。`items: []` は存在するリポジトリリソースがないことを、`unavailable_reason` は一覧を確かめられなかったことを示し、受け手はこの二つを取り違えないでください。

`items` の要素は、自分の名前のフィールド（`variable`、`environment`、`ruleset`）を持ちます。値を持つ種類（Variable、Ruleset）は、`value` か `unavailable_reason` のちょうど一方も持ちます。一覧にあることが存在を示すため、要素は `existence` を持ちません。

```json
{
  "resources": [
    {"key": "actions.variables", "items": [{"variable": "GO_VERSION", "value": "1.26"}]},
    {"key": "environments", "items": [{"environment": "staging"}]},
    {"key": "environments.variables", "environment": "staging", "items": []},
    {"key": "rulesets", "items": [
      {"ruleset": "main", "value": {"target": "branch", "enforcement": "active", "conditions": {}, "bypass_actors": [], "rules": [{"type": "deletion"}]}},
      {"ruleset": "strict-review", "unavailable_reason": "uninterpreted_parts"}
    ]}
  ]
}
```

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-004` | Functional Requirement |
| `alignment` | `FR-014` | Functional Requirement |
| `alignment` | `QR-002` | Quality Requirement |

## 9. `plan` の結果

### 9.1 構造

```json
{
  "format_version": "v1alpha2",
  "status": "succeeded",
  "repositories": [
    {"name": "example/project", "changes": []}
  ]
}
```

- **`repositories`**：選択したすべてのリポジトリを、設定宣言の `repositories` の並びで持つ。変更予定のないリポジトリも `changes: []` で持つ
- **`name`**：リポジトリ指定（設定宣言の綴り）
- **`changes`**：変更予定の配列（9.2節）

変更予定のないリポジトリも持つのは、`--repo` を省くと設定ファイルが選択したリポジトリを決めるため、出てこないリポジトリが「差がない」のか「確かめていない」のかを、受け手が設定ファイルを読まずに区別できるようにするためです。一致した管理設定は出しません。全体の状態は `show` の JSON か設定ファイルで読めます。

`status` が `not_applicable`（適用不能な変更予定が一つでもある）でも、変更計画の全体を書きます。`succeeded` は、差分がないことも、あとの `apply` の成功も意味しません（[CLI 仕様](cli.md) 6章）。差分の有無は `changes` が空かどうかで読んでください。`--detailed-exitcode` を指定した `plan` では、`status` が `succeeded` のとき、終了コードが `2` であることと、どれかのリポジトリの `changes` が空でないことが一致します。

集計（変更予定の数、変更予定のあるリポジトリの数、選択したリポジトリの数）は出しません。どれも配列から数えられ、変更予定一つを要素一つにしているため、数え方に reco の規則の知識が要りません。`changes` の要素の数の和は、`default` の表示の `Plan:` の変更予定の数と同じです。

### 9.2 変更予定

変更予定は、識別（3.1節）に次のフィールドを足したオブジェクトです。並びは `default` の表示と同じです（[表示仕様](output.md) 3.5節）。

| フィールド | 有無 | 意味 |
|---|---|---|
| `current` | 常に | 計画時の観測結果（3.3節の形）。Environment の削除では `settings` も持つ（9.6節） |
| `desired` | 常に | 期待値（9.4節） |
| `applicability` | 常に | 適用可能性（9.5節） |
| `side_effects` | 常に（空の配列を含む） | 変更に伴う副作用（9.7節） |
| `notes` | 常に（空の配列を含む） | 変更予定の注記（9.8節） |
| `resumed_settings` | 常に（空の配列を含む） | 再開する設定（9.9節） |

識別の名前は、設定宣言の綴りです。

確認済みの差分と比較不能な変更予定を区別するフィールドは設けません。比較不能は `current` が `unavailable_reason` を持つときに限って生じるため、受け手が導けます。照合結果と適用可能性は独立しており、比較不能かつ適用可能、不一致かつ適用不能の変更予定もあります。

`current.value` と `desired.value` が同じ形に見える変更予定もあります。担当者のいない保護ルールが残る Environment に `reviewers: []` を宣言した変更予定は、どちらも `[]` です（3.5節のとおり、担当者のいない保護ルールの有無は出さないため）。変更予定かどうかは `changes` にあることで決まり、受け手は値を比べて決めないでください。

### 9.3 変更の種類

作成、値の変更、削除を示すフィールドは設けず、`current` と `desired` の `existence` で区別します。

| 変更予定 | `current` | `desired` |
|---|---|---|
| リポジトリリソースの作成 | `existence: "absent"` | `existence: "present"`（値を持つ種類は `value` も） |
| リポジトリリソースの削除 | `existence: "present"`（失われるもの。9.6節） | `existence: "absent"` |
| リポジトリリソースの値の変更 | `existence: "present"` と `value` | `existence: "present"` と `value` |
| 解釈しない部分を含むリポジトリリソース | `existence: "present"` と `unavailable_reason` | `existence` は `present` か `absent` |
| 存在を判定できないリポジトリリソース | `unavailable_reason: "existence_unknown"` だけ | `existence` は `present` か `absent` |
| 存在しない Environment の中のリポジトリリソース | `unavailable_reason: "parent_absent"` だけ | `existence` は `present` か `absent` |
| 設定の変更 | `value` か `unavailable_reason` | `value` |

受け手は、次の順で種類を導けます。

1. `desired.existence` が `absent` なら削除
2. `current.existence` が `absent` で、`desired.existence` が `present` なら作成
3. それ以外は値の変更

存在を判定できない変更予定は、作成でも存在しないことの宣言でも必ず適用不能で（9.5節）、`status` が `not_applicable` になります。そのため、この導き方で、作成や削除を見落としたまま適用してよいと判断することはありません。

存在しない Environment に属する Variable に `state: absent` を宣言した変更予定は、この導き方では削除に数えられますが、何も削除しません。Environment を作成したあとに、その Variable がないことを確かめるだけです。削除で失われる値は、`current.value` か `current.settings` にあるものだけです。

```json
{"key": "environments", "environment": "new", "current": {"existence": "absent"}, "desired": {"existence": "present"}}
{"key": "environments.wait_timer", "environment": "new", "current": {"unavailable_reason": "parent_absent"}, "desired": {"value": 2}}
{"key": "actions.variables", "variable": "OLD", "current": {"existence": "present", "value": "1"}, "desired": {"existence": "absent"}}
{"key": "environments", "environment": "cafe", "current": {"unavailable_reason": "existence_unknown"}, "desired": {"existence": "absent"}}
```

例では、変更予定のほかのフィールドを省いています。

### 9.4 期待値

| 対象 | 形 |
|---|---|
| リポジトリ設定、リポジトリリソースの中の設定 | `{"value": <値>}` |
| 値を持つリポジトリリソースが存在すること | `{"existence": "present", "value": <値>}` |
| 値を持たないリポジトリリソース（Environment）が存在すること | `{"existence": "present"}` |
| リポジトリリソースが存在しないこと | `{"existence": "absent"}` |

値の形は 3.2節に従い、宣言した値のとおりに出します。省略できる項目を省いた宣言では、その項目を持ちません。

期待値が宣言した設定のほかに上位の設定の状態を含むときは、`desired.implied_settings` に、その設定の識別と値を持たせます。Actions が無効なリポジトリで `allowed_actions` を宣言した変更予定（`default` の表示が `(enables GitHub Actions)` を添えるもの）が、Actions を有効にすることを含みます。

```json
{"desired": {"value": "local_only", "implied_settings": [{"key": "actions.permissions.enabled", "value": true}]}}
```

`actions.permissions.enabled` は別の変更予定として出しません。同じ状態の変化を二つの変更予定として数えないためです。

### 9.5 適用可能性

```json
{"applicability": {"state": "applicable"}}
{"applicability": {"state": "not_applicable", "reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}], "message": "GitHub Actions is disabled; ..."}}
```

| フィールド | 有無 | 意味 |
|---|---|---|
| `state` | 常に | `applicable` か `not_applicable` |
| `reason` | `state` が `not_applicable` のとき | 適用不能の理由（下の表） |
| `related_settings` | `reason` が関わる設定を伴う語のとき（下の表） | 関わる設定の識別（3.1節）の配列。値は持たない。変更予定と同じ Environment の中の設定は、その Environment の名前を持つ |
| `message` | `state` が `not_applicable` のとき | `default` の表示の `Applicability:` の行の理由と同じ文。外部契約にしない |

`reason` の値は次のとおりです。開いた列挙で、値が足されることがあります（6章）。観測不能の理由と同じ事実は、同じ語と同じ `related_settings` にしています。

| `reason` | 意味 | `related_settings` |
|---|---|---|
| `not_used_by_upper_setting` | 上位の設定が、その設定を使う状態になく（GitHub Actions が無効、CodeQL の Default setup が未構成など）、期待値がその状態を成り立たせない | 上位の設定 |
| `public_repository` | 公開リポジトリには適用されない設定である | なし |
| `private_repository` | 非公開リポジトリでは変えられない設定である | なし |
| `existence_unknown` | 同じかどうかを判定できない名前があり、宣言した名前のリポジトリリソースが存在するかを確かめられない | なし |
| `uninterpreted_parts` | リポジトリリソースの値か、削除で失われる中の設定が、reco の解釈しない部分を含む | なし |
| `unknown_value` | 今の値が reco の知らない値である | なし |
| `not_returned` | GitHub が今の値を返さなかった | なし |
| `prerequisite_not_satisfied` | 更新の前提（前提の設定が有効であること、担当者がいることなど）が、更新の時点に成り立たない見込みで、期待値もそれを成り立たせない | 前提の設定 |
| `prerequisite_unknown_value` | 前提の設定の今の値が reco の知らない値で、更新の前提が成り立つと確かめられない | 前提の設定 |
| `prerequisite_not_returned` | GitHub が前提の設定の今の値を返さず、更新の前提が成り立つと確かめられない | 前提の設定 |
| `combination_not_accepted` | 更新後の値の組み合わせが、GitHub の受け付けない組み合わせになる（有効なマージ方式が一つも残らない、など） | 組み合わせの制約のすべての設定（変更予定自身の設定を含む） |
| `above_maximum_allowed` | 期待値が、設定できる値の上限を超える | なし |
| `kept_value_resumable` | 変更が、GitHub が残していた別の設定の値の効力を戻し得て、その設定の期待値を確かめられない | 効力が戻り得る設定 |
| `referenced_branch_absent` | 期待値が参照するブランチが存在しない | なし |
| `referenced_environment_absent` | 期待値が参照する Environment が、更新の時点に存在しない見込みである | なし |

どの設定のために適用できないかは `related_settings` が示し、受け手は、何を直せば解消するか（どの設定を宣言するか）で適用不能の変更予定を振り分けられます。有無の規則は 3.4節と同じです。上位の設定のために比較不能かつ適用不能な変更予定では、`current` と `applicability` が同じ `related_settings` を持ちます。

```json
{
  "key": "environments.prevent_self_review",
  "environment": "production",
  "applicability": {
    "state": "not_applicable",
    "reason": "prerequisite_not_satisfied",
    "related_settings": [{"key": "environments.reviewers", "environment": "production"}],
    "message": "..."
  }
}
```

理由に伴うそのほかの付随情報（組み合わせの制約を満たさないまま残る設定、上限、存在しない参照先の名前、解釈しなかった部分）は出しません。適用不能のときに受け手がすることは、適用を止めて人に知らせることで、これらで分岐しないためです。人は `message` か `default` の表示で読みます。

### 9.6 削除で失われるもの

削除の変更予定では、`current` が、削除で失われる値の全体です。

- **値を持つ種類（Variable、Ruleset）**：`current.value`
- **値を持たない種類（Environment）**：`current.settings` に、中の設定の値をキーごとに持つ

```json
{
  "current": {
    "existence": "present",
    "settings": {
      "deployment_branch_policy": {"mode": "all"},
      "reviewers": [],
      "prevent_self_review": false,
      "wait_timer": 2,
      "can_admins_bypass": false
    }
  }
}
```

`settings` のフィールドは設定宣言の Environment の要素のキーと同じで、値の形は 3.2節に従います。`current.settings` を持つのは、Environment の削除で、失われる値の全体を示せるときだけです。示せない削除は適用不能で、`settings` を持ちません。

削除に伴って消える、それに属するリポジトリリソース（Environment Variable、Environment Secret）は、`side_effects` に置きます（9.7節）。

### 9.7 副作用

副作用は、種類と、影響を受けるものです。

| フィールド | 有無 | 意味 |
|---|---|---|
| `kind` | 常に | 副作用の種類（下の表） |
| `setting` | reco が観測する設定に及ぶ種類 | 影響を受ける設定の識別（3.1節） |
| `current` | `setting` を持つとき | その設定の計画時の `value` か `unavailable_reason`。`unavailable_reason` が関わる設定を伴う語なら `related_settings` も持つ（3.4節） |
| `variables` | `environment_variables_deleted` | 消える Environment Variable の `variable`（名前）と `value` の配列。観測した並び |
| `secrets` | `environment_secrets_deleted` | 消える Environment Secret の `secret`（名前）の配列。観測した並び |

`kind` の値は次のとおりです。開いた列挙で、値が足されることがあります（6章）。

| `kind` | 意味 | `setting` |
|---|---|---|
| `selected_actions_discarded` | 選択方式の Actions 許可条件が失われる（失われる可能性を含む） | `actions.permissions.selected_actions` |
| `dependency_graph_enabled` | Dependency graph が有効になる | なし |
| `dependency_graph_disabled` | Dependency graph が無効になる | なし |
| `dependabot_security_updates_disabled` | Dependabot security updates が無効になる（`current` が観測不能のときは可能性） | `security.dependabot_security_updates` |
| `push_protection_disabled` | push protection が無効になる（`current` が観測不能のときは可能性） | `security.secret_scanning_push_protection` |
| `prevent_self_review_discarded` | 担当者をすべて外す変更で、自己承認の禁止が失われる（`current` が観測不能のときは可能性） | `environments.prevent_self_review`（変更予定と同じ Environment） |
| `environment_variables_deleted` | Environment の削除で、その Environment Variable が消える | なし |
| `environment_secrets_deleted` | Environment の削除で、その Environment Secret が消える | なし |
| `default_setup_languages_discarded` | Default setup を未構成にする変更で、解析する言語が失われる | `security.code_scanning_default_setup.languages` |
| `default_setup_query_suite_discarded` | Default setup を未構成にする変更で、Query suite が失われる | `security.code_scanning_default_setup.query_suite` |
| `default_setup_threat_model_discarded` | Default setup を未構成にする変更で、Threat model が失われる | `security.code_scanning_default_setup.threat_model` |
| `default_setup_treated_as_not_configured` | Actions を無効にする変更で、Default setup が未構成として扱われる（可能性を含む）。構成は GitHub が保ち、Actions を有効に戻すと再開する | `security.code_scanning_default_setup.state` |

```json
{"side_effects": [{"kind": "selected_actions_discarded", "setting": {"key": "actions.permissions.selected_actions"}, "current": {"unavailable_reason": "not_used_by_upper_setting", "related_settings": [{"key": "actions.permissions.enabled"}]}}]}
{"side_effects": [{"kind": "environment_variables_deleted", "variables": [{"variable": "REGION", "value": "ap-northeast-1"}]}, {"kind": "environment_secrets_deleted", "secrets": [{"secret": "DEPLOY_KEY"}]}]}
```

起きることが確かか、起きる可能性があるかは、上の表のとおり種類と `current` から読めるため出しません。`default` の表示の `Side effect:` の文も出しません。消えるものが一つもない種類の副作用は出しません。

### 9.8 注記

注記は、種類の配列です。

```json
{"notes": [{"kind": "write_tokens_sent_to_fork_workflows"}]}
```

`kind` の値は次のとおりです。開いた列挙で、値が足されることがあります（6章）。注記は、`default` の表示が `Note:` を添える変更予定に限って出し、並びも同じです。

| `kind` | 意味 |
|---|---|
| `write_tokens_sent_to_fork_workflows` | Fork からの Pull Request で起動したワークフローに、書き込み権限を持つ `GITHUB_TOKEN` が渡る |
| `secrets_and_variables_sent_to_fork_workflows` | Fork からの Pull Request で起動したワークフローが、Secrets と Variables を使える |
| `oidc_subject_changed` | OIDC トークンの subject クレームの組み立て方が変わる |
| `default_branch_changed` | デフォルトブランチを前提にするものが、新しいブランチに移る |
| `environment_still_required_by_rulesets` | 削除する Environment の名前を、設定宣言に書いた Ruleset が `required_deployments` で持ち続ける |

reco は注記で事実を示し、どの種類で適用を止めるかは受け手が決めます。`environment_still_required_by_rulesets` は、名前を持ち続ける Ruleset の名前を出しません。受け手は種類で適用を止めて人に知らせ、Ruleset の名前では分岐しないためです。名前は `default` の表示の `Note:` が示します。

### 9.9 再開する設定

再開する設定は、変更予定が、宣言していない設定の値を変えずに、GitHub が残していた値の効力を戻すときに、効力を取り戻す設定です（[ドメインモデル](../design/domain.md) 4.4節）。Actions を有効に戻す変更予定が持ちます。`actions.permissions.enabled` の変更予定のほか、`desired.implied_settings` が Actions を有効にする変更予定（Actions が無効なリポジトリで `allowed_actions` を宣言したもの）も当たるため、受け手は `key` で絞らずに読んでください。要素は、設定の識別（3.1節）に `certainty` を足したオブジェクトです。

```json
{
  "resumed_settings": [
    {"key": "actions.permissions.allowed_actions", "certainty": "certain"},
    {"key": "security.code_scanning_default_setup.state", "certainty": "possible"}
  ]
}
```

`certainty` は、効力が戻ることの確からしさで、閉じた列挙です（6章）。

| `certainty` | 意味 |
|---|---|
| `certain` | GitHub が値を必ず残しており、残していた値で再開する |
| `possible` | GitHub が値を残している場合に限り再開する。残っているかを reco は計画時に確かめられない |

並びは `default` の表示と同じで、`certain` のものを先に持ちます。変更予定と同じ Environment の中の設定は、その Environment の名前を持ちます。

再開する設定を出すのは、どの設定が再開するかを、受け手が `current` と `desired` から導けないためです。導くには GitHub と reco の知識が要ります。reco は事実を示し、再開する設定を持つ変更予定で適用を止めるかは受け手が決めます。

値は出しません。いまの再開する設定は、どれも計画時に値を読めないためです。効力を戻す設定も出しません。変更予定自身の `key` か、`desired.implied_settings` から読めます。

### 9.10 出さないもの

9.1節から 9.9節で出さないとしたもののほかに、次を出しません。

- **設定ファイルのパス、Repository ID**：受け手は設定ファイルのパスを自分で渡しており、Repository ID で判断を変えない
- **`default` の表示の `Resumed settings:` と `Note:` の文**

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `FR-006` | Functional Requirement |
| `alignment` | `FR-007` | Functional Requirement |
| `alignment` | `FR-014` | Functional Requirement |
| `alignment` | `QR-001` | Quality Requirement |
| `alignment` | `QR-002` | Quality Requirement |

## 10. `apply` の結果

### 10.1 構造

```json
{
  "format_version": "v1alpha2",
  "status": "succeeded",
  "approval": {"method": "automatic", "result": "approved"},
  "repositories": [
    {"name": "example/project", "changes": [], "result": "no_change_needed", "logical_changes": []}
  ]
}
```

- **`approval`**：承認（10.2節）
- **`repositories`**：`plan` と同じ変更計画（9章）。承認が成立したときに限り、リポジトリの要素が変更結果（`result` と `logical_changes`、10.3節）も持つ

リポジトリの要素が変更予定と変更結果を一緒に持つのは、受け手が「このリポジトリの何を変える予定で、どうなったか」を一か所で読めるようにするためです。変更予定の形と、出さないもの（9.10節）は `plan` と同じです。

### 10.2 承認

| フィールド | 有無 | 値 |
|---|---|---|
| `method` | 常に | `interactive`（対話承認）か `automatic`（自動承認）。承認を求めなかったときも、利用者が選んだ方法を示す |
| `result` | 常に | `approved`、`not_approved`、`not_requested` |
| `reason` | `result` が `not_approved` のとき | `declined`、`terminal_unavailable`、`interrupted` |

| `result` | `reason` | 意味 | `status` |
|---|---|---|---|
| `approved` | | 承認が成立した | `succeeded` か `not_completed` |
| `not_approved` | `declined` | 対話承認で、利用者が承認以外の入力を与えたか、入力が終わったか、入力を読めなかった | `not_approved` |
| `not_approved` | `terminal_unavailable` | 対話承認で、標準入力が対話端末でない | `not_approved` |
| `not_approved` | `interrupted` | 承認が成立する前に中断を受けた | `not_approved` |
| `not_requested` | | 変更不要か、適用不能な変更予定があったため、承認を求めなかった | `succeeded` か `not_applicable` |

`reason` を分けるのは、受け手がすることが違うためです。拒否は利用者の意思で何もしなくてよく、端末がないときは呼び出し方を直し（`--auto-approve` を付けるなど）、中断は止めた事情によります。承認を求めなかった理由（変更不要か適用不能か）は、`status` と `repositories` が示すため出しません。

変更計画、承認プロンプト、自動承認の通知のどれかを stderr に書けなかったときは、承認を求める前の失敗で、承認の結果を持ちません。失敗結果（`presentation_failed`、5.2節）を書きます。

### 10.3 リポジトリの変更結果

| `result` | 意味 |
|---|---|
| `completed` | すべての論理的な設定変更が完了した |
| `no_change_needed` | 変更不要だった。先行するリポジトリが完了しなかった場合も同じ |
| `not_completed` | 完了しなかった論理的な設定変更がある |
| `not_attempted` | 先行するリポジトリが完了しなかったため、どの論理的な設定変更も開始しなかった |
| `not_determined` | reco の不具合で、このリポジトリの変更結果を組み立てられなかった |

`logical_changes` は、論理的な設定変更を実行順に並べた配列です。`result` が `not_determined` のときは持たず、それ以外では常に持ちます（`no_change_needed` では `[]`）。`not_attempted` のリポジトリも、論理的な設定変更をすべて `not_attempted` として持ちます。

`not_determined` のリポジトリは、GitHub に変更が残っている可能性があります。`reco plan` で残りの変更を確かめてください。

リポジトリの単位の結果を出すのは、[表示仕様](output.md) 4.2節の規則（変更不要は先行するリポジトリが止まっても変更不要のまま、など）を受け手に再実装させないためです。

### 10.4 論理的な設定変更

| フィールド | 有無 | 意味 |
|---|---|---|
| `settings` | 常に | 変える管理設定の識別（3.1節）の配列。変更計画に示す順 |
| `result` | 常に | `completed`、`failed`（更新操作を開始したが完了しなかった）、`not_attempted`（更新操作を一度も開始しなかった） |
| `reason` | `result` が `completed` でないとき | 完了を妨げた最初の出来事（下の表） |
| `cause` | `reason` が `observation_failed`、`update_rejected`、`update_outcome_unknown` のとき | GitHub への要求の失敗の種類（5.3節） |

`result` が `failed` なら GitHub に変更が残り得て、`not_attempted` なら残りません。reco は、失敗した論理的な設定変更を自動でロールバックせず、更新要求を再送もしません。残った変更と残りの変更は `reco plan` で確かめてください。

`reason` は、実行の順に最初に起きた、完了を妨げた出来事です。開いた列挙で、値が足されることがあります（6章）。

| `reason` | 起きたこと | 取り得る `result` | `cause` |
|---|---|---|---|
| `preceding_change_not_completed` | 同じリポジトリの先行する論理的な設定変更が完了しなかったため、止めた | `not_attempted` | なし |
| `preceding_repository_not_completed` | 先行するリポジトリが完了しなかったため、止めた | `not_attempted` | なし |
| `identity_mismatch` | 変更前提で、名前が指す実体が承認したリポジトリと違った | `not_attempted`、`failed` | なし |
| `current_value_changed` | 変更前提で、関係する現在値が承認時に予定した値と違った。宣言したブランチが存在しなかった場合を含む | `not_attempted`、`failed` | なし |
| `observation_failed` | 更新直前か更新後の観測操作が失敗した | `not_attempted`、`failed` | あり |
| `update_rejected` | GitHub が更新要求を拒否した | `failed` | あり |
| `update_outcome_unknown` | 更新要求の成否が分からない | `failed` | あり |
| `desired_state_mismatched` | 更新後に、期待値と異なる値か、存在しないはずのリポジトリリソースを観測した | `failed` | なし |
| `desired_state_not_in_effect` | 更新後に、期待値と比べる設定が、取得条件（属する先のリポジトリリソースが存在することを含む）が成り立たないため観測不能だった | `failed` | なし |
| `desired_state_not_confirmed` | 更新後に、期待値と比べる設定を reco が確かめられなかった | `failed` | なし |
| `unexpected_change` | 変更対象外の設定の予期しない変化を観測した | `failed` | なし |
| `interrupted` | 実行の中止を求められた | `not_attempted`、`failed` | なし |
| `internal_error` | reco の不具合で実行を続けられなかった | `not_attempted`、`failed` | なし |

最初の出来事に絞るのは、受け手の行動が最初の出来事で決まるためです。二つ目の更新操作が拒否されたあと、更新後の観測で期待値と異なる値を観測したときは、拒否が原因で、異なる値はその結果です（`update_rejected`）。更新後の観測で同時に分かる、期待状態の確認結果と変更対象外の設定の予期しない変化は、期待状態の確認結果を先にします。更新要求の成否が分からなかったあと、更新後の観測で期待値を観測しても、`update_outcome_unknown` で `failed` です（[表示仕様](output.md) 4.3節の「`completed` にしない」）。更新要求の途中で中断を受けた場合は、成否が分からなくても `interrupted` です。

### 10.5 `status` の流れ

| 実行の経過 | `status` | `approval.result` | 変更結果 |
|---|---|---|---|
| 入力不正、認証情報の取得不能、観測操作の失敗、観測中の中断 | `errored` | なし | なし |
| 変更計画、承認プロンプト、自動承認の通知のどれかを stderr に書けなかった | `errored`（`presentation_failed`） | なし | なし |
| 変更不要 | `succeeded` | `not_requested` | なし |
| 適用不能な変更予定がある | `not_applicable`（変更計画の全体を書く） | `not_requested` | なし |
| 拒否、端末がない、承認の成立の前の中断 | `not_approved` | `not_approved` | なし |
| すべての論理的な設定変更が完了した | `succeeded` | `approved` | あり |
| 完了しなかった論理的な設定変更がある（承認のあとの中断と、reco の不具合を含む） | `not_completed` | `approved` | あり |

`errored`、`not_applicable`、`not_approved` と、`approval.result` が `not_requested` の `succeeded` は、どれも更新を開始していません。`not_completed` は、`result` が `not_determined` のリポジトリがなく、`logical_changes` の `result` がすべて `not_attempted` のときに限り、更新を開始していないと読めます。承認の成立の直後に中断を受けた場合が当たります。`not_determined` のリポジトリは、変更結果を示せないだけで、更新を開始していることがあります。

### 10.6 出さないもの

`default` の表示の変更結果のうち、次は出しません。人は `default` の表示と stderr のエラーで読みます。

- **`Applying changes...` の行と、人向けの変更結果**：進捗の表示で、終わったあとに残る情報ではないため
- **更新操作の一覧（`Update request`）**：更新を何回に分けて送るかは内部の手順で、変更が残り得るかは `result` で分かる
- **変更前提の付随情報**：変わった設定、いつからの変化か、存在しないブランチ
- **期待状態の確認結果の付随情報**：異なる値の設定、観測不能の理由
- **変更対象外の設定の予期しない変化の一覧（`Other settings:`）**
- **原因の候補（`Possible cause:`）**
- **論理的な設定変更ごとのエラーの文**：要求の失敗の種類は `cause` が示す
- **変更結果の注記（`Note:`）**：述べる内容は reco の固定の振る舞いで、10.4節に書いた

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-008` | Functional Requirement |
| `alignment` | `FR-013` | Functional Requirement |
| `alignment` | `FR-014` | Functional Requirement |
| `alignment` | `INV-003` | Invariant |
| `alignment` | `INV-005` | Invariant |
| `alignment` | `QR-001` | Quality Requirement |
| `alignment` | `QR-002` | Quality Requirement |

## 11. 語彙

JSON に使うフィールド名と列挙値の一覧です。語を足すときは、既存の語と意味が重ならないことを確かめます（[JSON 出力の設計規約](../contributing/json-output-policy.md) 8章）。

| 語 | 種類 | 意味 |
|---|---|---|
| `format_version` | フィールド | JSON の外部契約の版 |
| `status` | フィールド | コマンドの終わり方。トップレベルだけに使う |
| `succeeded`、`not_applicable`、`not_approved`、`not_completed`、`errored` | `status` の値 | 2.2節 |
| `repository` | フィールド | `show` の観測結果。`error` の中では、失敗したリポジトリのリポジトリ指定 |
| `repositories` | フィールド | `plan` と `apply` の、リポジトリごとの変更計画の配列。`apply` では変更結果も持つ |
| `name` | フィールド | `repositories` の要素の、リポジトリ指定 |
| `changes` | フィールド | 変更予定の配列 |
| `settings` | フィールド | `show` では設定の要素の配列。`plan` の `current` の中では、Environment の削除で失われる中の設定を、設定宣言のキーごとに持つオブジェクト。`logical_changes` の要素の中では、変える管理設定の識別の配列 |
| `approval` | フィールド | `apply` の承認（10.2節） |
| `method` | フィールド | 承認方法 |
| `interactive`、`automatic` | `method` の値 | 対話承認、自動承認 |
| `approved`、`not_approved`、`not_requested` | `approval.result` の値 | 承認が成立した、成立しなかった、求めなかった |
| `declined`、`terminal_unavailable`、`interrupted` | `approval.reason` の値 | 承認が成立しなかった形（10.2節） |
| `result` | フィールド | `approval` の中では承認の結果。`repositories` の要素ではリポジトリの変更結果（10.3節）。`logical_changes` の要素では論理的な設定変更の結果（10.4節） |
| `completed`、`no_change_needed`、`not_completed`、`not_attempted`、`not_determined` | リポジトリの `result` の値 | 10.3節 |
| `completed`、`failed`、`not_attempted` | `logical_changes[].result` の値 | 完了した、更新操作を開始したが完了しなかった、更新操作を一度も開始しなかった |
| `logical_changes` | フィールド | 論理的な設定変更の結果の、実行順の配列 |
| `resources` | フィールド | リポジトリリソースのまとまりの配列 |
| `items` | フィールド | 存在するリポジトリリソースの一覧 |
| `key`、`environment`、`variable`、`ruleset` | フィールド | 設定とリポジトリリソースの識別（3.1節） |
| `value` | フィールド | 設定宣言と同じ形の値 |
| `existence` | フィールド | リポジトリリソースの存在 |
| `present`、`absent` | `existence` の値 | 存在する、存在しない |
| `unavailable_reason` | フィールド | 値か存在を確かめられなかった理由（3.4節） |
| `related_settings` | フィールド | 観測不能の理由か適用不能の理由が関わる設定の識別の配列（3.4節、9.5節） |
| `upper_setting` | 理由の語の部分 | 上位の設定。その設定を使うかどうかを状態で決める設定（GitHub Actions の有効状態、CodeQL の Default setup の状態、Actions 許可ポリシーなど） |
| `parent` | 理由の語の部分 | 属する先。設定やリポジトリリソースが属するリポジトリリソース（Environment など） |
| `prerequisite` | 理由の語の部分 | 更新の前提。ある設定を更新するために、ほかの設定が更新の時点に成り立たせている必要のある状態 |
| `combination` | 理由の語の部分 | 組み合わせの制約。いくつかの設定の値の組み合わせに GitHub が課す制約 |
| `kept_value` | 理由の語の部分 | GitHub が、効力を止めたまま残していた設定の値 |
| `referenced` | 理由の語の部分 | 期待値が名前で参照するもの（ブランチ、Environment） |
| `error` | フィールド | 失敗結果 |
| `code` | フィールド | 失敗の分類（5.2節） |
| `cause` | フィールド | GitHub への要求の失敗の種類（5.3節） |
| `message` | フィールド | 人向けの文。外部契約にしない |
| `current` | フィールド | 計画時の観測結果 |
| `desired` | フィールド | 期待値 |
| `implied_settings` | フィールド | 期待値が含む、上位の設定の状態 |
| `applicability` | フィールド | 適用可能性 |
| `state` | フィールド | `applicability` の、適用できるか |
| `applicable`、`not_applicable` | `state` の値 | 適用可能、適用不能 |
| `reason` | フィールド | `applicability` の中では適用不能の理由（9.5節）。`approval` の中では承認が成立しなかった形（10.2節）。`logical_changes` の要素では完了を妨げた最初の出来事（10.4節） |
| `side_effects` | フィールド | 変更に伴う副作用の配列 |
| `notes` | フィールド | 変更予定の注記の配列 |
| `resumed_settings` | フィールド | 再開する設定の配列（9.9節） |
| `certainty` | フィールド | 再開する設定の効力が戻ることの確からしさ |
| `certain`、`possible` | `certainty` の値 | 必ず戻る、GitHub が値を残していれば戻る |
| `kind` | フィールド | 副作用か注記の種類（9.7節、9.8節） |
| `setting` | フィールド | 副作用が及ぶ設定の識別 |
| `variables`、`secrets` | フィールド | Environment の削除で消える Environment Variable と Environment Secret の配列 |
| `secret` | フィールド | Environment Secret の名前 |

## 12. References

- [要求定義](requirements.md)
- [CLI 仕様](cli.md)
- [表示仕様](output.md)
- [YAML 設定仕様](configuration.md)
- [JSON 出力の JSON Schema](../../schema/json-output.schema.json)
- [JSON 出力の設計規約](../contributing/json-output-policy.md)
- [ドメインモデル](../design/domain.md)
- [設定ごとの設計](../design/settings/README.md)
