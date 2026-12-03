# JSON 表示仕様

## 1. 目的と適用範囲

本ドキュメントは、`--format json` を指定した実行（JSON モード）が stdout に書く JSON の外部契約を定めます。対象は、JSON の構造、フィールドとその有無の条件、列挙とその閉じ方、版と互換性、語彙です。`--format` のオプションと、JSON が返らない場合は [CLI 仕様](cli.md) が、`default` の表示は [表示仕様](output.md) が定めます。

[JSON Schema](json-output.schema.json) は、本ドキュメントの構造を機械が検証できる形にしたものです。正本は本ドキュメントで、JSON Schema と reco の出力が食い違えばテストが失敗します。フィールドと列挙を決める原則は [JSON 出力の設計規約](../contributing/json-output-policy.md) が定めます。

`--format json` を受け付けるのは `show` です。`plan` と `apply` の JSON は定めていません。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-014` | Functional Requirement |

## 2. 共通の構造

### 2.1 トップレベル

stdout の JSON は、次のフィールドを持つ一つのオブジェクトです。

| フィールド | 型 | 有無 | 意味 |
|---|---|---|---|
| `format_version` | 文字列 | 常に | JSON の外部契約の版。いまは `v1alpha1`（6章） |
| `status` | 文字列 | 常に | コマンドの終わり方（2.2節） |
| `repository` | オブジェクト | `show` で、`status` が `errored` でないとき | 観測結果（8章） |
| `error` | オブジェクト | `status` が `errored` のとき | 失敗結果（5章） |

実行したコマンドの名前、リポジトリの名前、Repository ID は出しません。受け手は自分が実行したコマンドと、`--repo` に渡したリポジトリを知っているためです。

### 2.2 `status` と終了コード

| `status` | 意味 | 終了コード |
|---|---|---:|
| `succeeded` | 利用者の操作が結果を作った。`show` では観測に成功した（観測不能の設定を含む場合も） | `0` |
| `not_applicable` | 変更計画に適用不能な変更予定がある（`plan` と `apply` で使う） | `1` |
| `not_approved` | 承認が成立しなかった（`apply` で使う） | `1` |
| `not_completed` | 承認のあとで、完了しなかった論理的な設定変更がある（`apply` で使う） | `1` |
| `errored` | 結果を作れなかった。`error` だけを持つ | `1` |

`status` が `succeeded` のときに限り終了コードが `0` です。受け手は、終了コードと `status` のどちらを読んでも同じ判断になります。結果を作れなかったことは、変更結果の失敗とは別の区別です（[ドメインモデル](../design/domain.md) 4.10節）。そのため、論理的な設定変更の `failed` と違う語（`errored`）にしています。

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
- 配列の順は外部契約である。値の中の配列は GitHub が返した順で、重複も残す。設定とリポジトリリソースの配列の順は 8章が定める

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
| `existence` | リポジトリリソースで、存在を確かめられた | `present` か `absent` |

設定は、`value` と `unavailable_reason` のちょうど一方を持ちます。値を持たない種類のリポジトリリソース（Environment）は、存在してもどちらも持ちません。

値を確かめられたかは、`value` と `unavailable_reason` のどちらがあるかで決まります。受け手は `has("value")` で確かめてください。jq や JavaScript では、ないフィールドを読むと `null` になり、偽として扱われます。`if .value then ... end` と書くと、確かめられなかった真偽値の設定を `false` と読み違えます。真偽値の設定が偽であることは、`.value == false` と明示して比べてください。

### 3.4 観測不能の理由

`unavailable_reason` の値は次のとおりです。開いた列挙で、値が足されることがあります（6章）。

| `unavailable_reason` | 意味 | 性質 |
|---|---|---|
| `actions_disabled` | GitHub Actions が無効で、その設定が効いていない | 設定が効いていない |
| `default_setup_not_configured` | CodeQL の Default setup が構成されておらず、その設定が効いていない | 設定が効いていない |
| `not_in_use` | 上位の設定がその設定を使わない値で、その設定が効いていない | 設定が効いていない |
| `public_repository` | 公開リポジトリでは効かない設定である | 設定が効いていない |
| `private_repository` | 非公開リポジトリでは GitHub が値を返さない | 設定が効いていない |
| `environment_absent` | 属する Environment が存在しない | 設定が効いていない |
| `existence_unknown` | 同じかどうかを判定できない名前があり、存在を確かめられなかった | reco が確かめられなかった |
| `uninterpreted_parts` | reco が解釈しない部分を含み、値を確かめられなかった | reco が確かめられなかった |
| `unknown_value` | GitHub が reco の知らない値を返した | reco が確かめられなかった |
| `not_returned` | GitHub がその値を応答に含めなかった | reco が確かめられなかった |

どの設定がどの理由で観測不能になるかは、[設定ごとの設計](../design/settings/README.md) が定めます。

### 3.5 出さないもの

- **解釈しなかった部分と、知らない値の文字列**：解釈しなかった部分の名前と、GitHub が返した reco の知らない値の文字列は出さない。どれに当たるかは `uninterpreted_parts` と `unknown_value` で示し、何を解釈しなかったかは `default` の表示で読む
- **宣言を受け付けない値**：Environment Secret の名前、Environment の保護ルールのうち reco が種類を知らないもの、担当者のいない保護ルールの有無は、`show` の JSON に出さない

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

JSON モードを選べている実行が結果を作れずに終わると、`status` が `errored` で、`error` だけを持つ失敗結果を書きます。途中まで得た観測結果は持ちません。

```json
{
  "format_version": "v1alpha1",
  "status": "errored",
  "error": {
    "code": "observation_failed",
    "cause": "not_found",
    "repository": "example/missing",
    "message": "fetch repository example/missing: not found or not accessible (HTTP 404)"
  }
}
```

| フィールド | 有無 | 意味 |
|---|---|---|
| `code` | 常に | 失敗の分類（5.2節） |
| `cause` | `code` が `observation_failed` のとき | 観測操作の失敗の種類（5.3節） |
| `repository` | `code` が `observation_failed` のとき | 観測に失敗したリポジトリのリポジトリ指定 |
| `message` | 常に | stderr のエラーの1行の `error` と同じ文。外部契約にしない |

### 5.2 失敗の分類

`code` は閉じた列挙です。受け手の取れる行動が変わる単位で分けています。

| `code` | 意味 | 受け手がすること |
|---|---|---|
| `invalid_input` | 設定ファイルの読み込みか入力検証に失敗した。宣言していないリポジトリを `--repo` で選んだ（`plan` と `apply` で使う） | 設定ファイルかオプションを直す |
| `credentials_unavailable` | どこからもトークンを得られない（GitHub CLI からの取得の失敗を含む） | 環境変数を設定するか、`gh` にログインする |
| `observation_failed` | 観測操作に失敗した（GitHub への要求の失敗と、アーカイブ済みのリポジトリ） | `cause` を見て、待って再実行するか、トークンやリポジトリ指定を直す |
| `interrupted` | 結果を作る前に中断（`SIGINT`、`SIGTERM`）を受けた | 止めた事情による |
| `presentation_failed` | 変更計画を提示できなかった（`apply` で使う） | stderr の書き込み先を直す |
| `internal_error` | 結果を作る前に、ほかの分類に当たらない失敗で止まった | 人が調べる |

中断は、ほかの分類より先に判定します。中断によって GitHub への要求が終わらなかった場合も、`observation_failed` ではなく `interrupted` です。受け手が再試行すべき通信の失敗と、利用者が止めた実行を取り違えないためです。

### 5.3 観測操作の失敗の種類

`cause` は、観測操作の失敗の種類を示します。種類は、GitHub への要求の失敗の種類と、アーカイブ済みのリポジトリです。アーカイブ済みのリポジトリでは、GitHub への要求は成功していますが、reco がそこで観測を打ち切ります。`cause` の値は次のとおりです。開いた列挙で、値が足されることがあります（6章）。

| `cause` | 意味 |
|---|---|
| `unauthorized` | 認証情報が受け入れられなかった（HTTP 401） |
| `forbidden` | 操作が拒否された。レート制限と判定できる拒否は含めない |
| `rate_limited` | GitHub の利用枠の超過により拒否された |
| `not_found` | GitHub が対象を見つけられないと応答した。権限のない非公開リポジトリでも返るため、不存在とは限らない |
| `unprocessable` | GitHub が要求の内容を処理できないと応答した |
| `conflict` | GitHub が要求を対象の現在の状態と両立しないと応答した |
| `redirect` | リダイレクト応答を受けて追従しなかった。リポジトリが名前変更か移転された可能性がある |
| `unexpected_response` | 取得の契約に適合しない応答を受けた |
| `communication_failure` | 接続の失敗、時間切れなどで応答を受け取りきれなかった。中断はここに含めず、`code` の `interrupted` で示す |
| `archived_repository` | リポジトリがアーカイブ済みのため、観測を打ち切った |

HTTP ステータスは `message` にだけあり、別のフィールドにしません。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-014` | Functional Requirement |
| `alignment` | `QR-001` | Quality Requirement |
| `alignment` | `QR-002` | Quality Requirement |

## 6. 列挙と互換性

### 6.1 版

版は `format_version` に文字列で出し、reco のリリースバージョンとは独立させます。いまの版は `v1alpha1` です。

- **alpha の間**：互換を約束しない。ただし、非互換の変更をしたら番号を上げる（`v1alpha1` → `v1alpha2`）
- **`v1` に上げるとき**：互換の約束を決め直す。古い版の出力を残す仕組みは、alpha の間は作らない
- **受け手**：知らない `format_version` を拒否する

| 変更 | 扱い |
|---|---|
| 任意のフィールドの追加 | 版を上げない |
| 開いた列挙の値の追加 | 版を上げない |
| フィールドの削除と改名、型の変更、既存のフィールドの意味の変更、常にあるフィールドの追加 | alpha の番号を上げる |
| 閉じた列挙の値の追加と変更 | alpha の番号を上げる |
| オブジェクトのキーの順、字下げ | 外部契約にしない |

### 6.2 閉じた列挙と開いた列挙

| 列挙 | 区分 |
|---|---|
| `status`、`existence`、`error.code` | 閉じた列挙。値の一覧が契約で、値の追加と変更は alpha の番号を上げる |
| `key`、`unavailable_reason`、`cause` | 開いた列挙。GitHub と reco の扱う設定が増えるにつれて値が増え、値の追加では版を上げない |

受け手は、開いた列挙の知らない値を、成功、一致、問題なしと読まないでください。開いた列挙の値は、閉じた列挙のフィールドと一緒に現れ、結論は閉じた列挙のほうで読めます（`unavailable_reason` の値を知らなくても、値を確かめられなかったことは分かる）。

### 6.3 JSON Schema の読み方

公開する JSON Schema は、版を上げない変更（任意のフィールドの追加、開いた列挙の値の追加）を拒否しません。受け手が古いスキーマで新しい出力を検証しても失敗しないようにするためです。開いた列挙は、既知の値と、知らない文字列のどちらも受け入れる形で書きます。reco 自身のテストは、未知のフィールドと開いた列挙の知らない値をどちらも拒否する厳しい読み方で、出力がスキーマと食い違わないことを確かめます。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-014` | Functional Requirement |

## 7. 秘密情報

- 認証情報（トークン、認証ヘッダー、GitHub CLI の出力）は、成功でも失敗でも出さない。`error.message` にも含めない
- Repository Variable と Environment Variable の値は出す。`default` の表示と同じく秘密情報として扱わないが、JSON を保存・共有するときは、値が含まれることに注意する
- GitHub が返した、reco の検証していない文字列は、名前（`environment`、`variable`、`ruleset`）と値のほかに出さない（3.5節）

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `QR-001` | Quality Requirement |

## 8. `show` の結果

### 8.1 構造

```json
{
  "format_version": "v1alpha1",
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
{"key": "actions.permissions.selected_actions", "unavailable_reason": "not_in_use"}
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

## 9. 語彙

JSON に使うフィールド名と列挙値の一覧です。語を足すときは、既存の語と意味が重ならないことを確かめます（[JSON 出力の設計規約](../contributing/json-output-policy.md) 8章）。

| 語 | 種類 | 意味 |
|---|---|---|
| `format_version` | フィールド | JSON の外部契約の版 |
| `status` | フィールド | コマンドの終わり方。トップレベルだけに使う |
| `succeeded`、`not_applicable`、`not_approved`、`not_completed`、`errored` | `status` の値 | 2.2節 |
| `repository` | フィールド | `show` の観測結果。`error` の中では、失敗したリポジトリのリポジトリ指定 |
| `settings` | フィールド | 設定の要素の配列 |
| `resources` | フィールド | リポジトリリソースのまとまりの配列 |
| `items` | フィールド | 存在するリポジトリリソースの一覧 |
| `key`、`environment`、`variable`、`ruleset` | フィールド | 設定とリポジトリリソースの識別（3.1節） |
| `value` | フィールド | 設定宣言と同じ形の値 |
| `existence` | フィールド | リポジトリリソースの存在 |
| `present`、`absent` | `existence` の値 | 存在する、存在しない |
| `unavailable_reason` | フィールド | 値か存在を確かめられなかった理由（3.4節） |
| `error` | フィールド | 失敗結果 |
| `code` | フィールド | 失敗の分類（5.2節） |
| `cause` | フィールド | 観測操作の失敗の種類（5.3節） |
| `message` | フィールド | 人向けの文。外部契約にしない |

## 10. References

- [要求定義](requirements.md)
- [CLI 仕様](cli.md)
- [表示仕様](output.md)
- [YAML 設定仕様](configuration.md)
- [JSON Schema](json-output.schema.json)
- [JSON 出力の設計規約](../contributing/json-output-policy.md)
- [ドメインモデル](../design/domain.md)
- [設定ごとの設計](../design/settings/README.md)
