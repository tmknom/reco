# As-Is Analysis 記録

本ドキュメントは、reco の現在のソフトウェアが、問題領域の知識をどのようなモデル、責務、境界、依存関係で実現しているかを、基準時点の記録として残します。Subdomain と分類は [問題領域と戦略](../../design/domain-strategy.md)、その根拠は [Problem Space Analysis 記録](domain-discovery.md) にあります。理想像と改善の方式はここでは決めません。

## 1. 分析の対象と方法

| 項目 | 内容 |
|---|---|
| 基準時点 | Pull Request #220 をマージした時点の `main`。この記録群を足したコミットはコードを変えていない |
| 対象 | `cmd/` と `internal/` の本番コード（約2万行）、テスト（根拠として部分的に参照）、`scripts/golangci-lint/.golangci.yml`、設計文書、コミット履歴 |
| 方法 | package の依存と規模を機械的に取得した。Core Domain に関わる4つの領域（観測と GitHub 通信、変更計画、実行と共有の語、宣言と表示）を並行して読み、重要な主張は該当箇所を読み直して確かめた |
| 深さ | `internal/github`、`internal/changeplan`、`internal/apply`、`internal/setting` は詳細な知識の分析、`internal/configuration` と表示の package はモデルと境界の分析、`cmd` は全体の把握にとどめた |
| 確かめていないこと | lint とテストの実行、表示と JSON の一致を確かめるテストのフィクスチャがすべての設定と観測不能の理由を網羅しているか、各デコード関数の振る舞いのテストの網羅 |

根拠は `パス:行` で示します。行番号は基準時点のものです。

## 2. 全体の構成

```mermaid
flowchart TB
    cmd --> plan & apply & show
    plan --> changeplan & changeplandisplay & changeplanjson
    apply --> changeplan & changeplandisplay & changeplanjson & github
    show --> github & jsonoutput
    changeplan --> configuration & github
    changeplandisplay --> changeplan & github
    changeplanjson --> changeplan & changeplandisplay & jsonoutput
    jsonoutput --> github
    configuration --> setting
    github --> setting
    changeplan --> setting
    setting --> invariant
```

図は本番コードの import の向きで、`repository`、`invariant`、`logger` への依存の多くを省いています。意味の依存は4章で扱います。

| package | 本番コードの行数 | 主な責務 |
|---|---|---|
| `internal/github` | 約5,500 | GitHub への要求、応答の解釈、観測結果のモデル、更新操作の結果、更新エンドポイント |
| `internal/changeplan` | 約2,500 | 照合、適用可能性、副作用、論理的な設定変更と更新操作、変更前提の基準 |
| `internal/setting` | 約2,600 | 設定とリポジトリリソースの識別、設定の値と等価、GitHub が定める設定のあいだの関係 |
| `internal/configuration` | 約2,600 | YAML の解析、入力検証、期待状態と管理範囲 |
| `internal/apply` | 約2,400 | 承認の記録、変更前提の確認、更新、期待状態の確認、変更結果、結果の表示と JSON |
| 表示（`show`、`changeplandisplay`、`jsonoutput`、`changeplanjson`） | 約2,800 | `show` の YAML、変更計画の表示、JSON |
| `cmd` | 約700 | コマンド、認証情報の選択、承認の入出力、失敗結果の JSON、終了コード |

package のあいだの依存の制約と呼び出しの制限は lint で検査されています（depguard は `scripts/golangci-lint/.golangci.yml:79-222`、forbidigo は `:229-246`）。宣言は観測に依存しない、観測は宣言と計画に依存しない、共有の語はどの文脈にも依存しない、`show` は宣言と計画に依存しない、更新要求のメソッドは `internal/apply` だけが呼ぶ、`panic` と `recover` は `internal/invariant` だけが呼ぶ、が主な規則です。列挙の網羅は exhaustive lint（`default-signifies-exhaustive: true`）と `invariant.UnhandledCase` で検査します。

## 3. 現行のドメインモデル

### 3.1 現在状態の確かな把握

観測結果は `github.ObservationResult` で、設定ごとの観測結果は `SettingObservation[T]` が観測値と理由を伴う観測不能を排他的に表します（`internal/github/setting_observation.go:45-59`）。フィールドは非公開で、両方を同時に持つ状態は作れません。観測操作の失敗は結果に含めず `*ObservationError` として返し、一つの要求の失敗で観測全体を失敗にします（`internal/github/observation.go:196-203`）。リポジトリリソースの存在は `resourceState` の三つの区別で表し、判定は `lookupResource` の一か所にあります（`internal/github/resource_observation.go:7-40`）。

認識の規則の多くは共通の関数に集まっています。省略を許された値の欠落を観測不能にする規則は `optionalValue`（`internal/github/optional_field.go:9-46`）、知らない列挙値の規則は `enumObservation`（`internal/github/setting_observation.go:86-91`）、更新操作の結果の判定は `updateOutcomeOf`（`internal/github/update_outcome.go:32-44`）、アーカイブ済みのリポジトリでの打ち切りは `internal/github/observation.go:211-213` にあります。一方、どの項目に省略を許すか、どの取得条件を当てるかは、設定ごとのデコード関数（20前後）に分かれています。

読まなかった設定の領域は、nil のポインタ、二つの真偽値がどちらも偽の状態、明示的な不変条件の検査の三通りで表され、読んだ値を参照しようとした時点で止まります（`internal/github/observation.go:21-47`、`internal/github/ruleset.go:51-62`、`internal/github/environment.go:188-193`）。領域ごとの観測の構造体はフィールドが公開されており、Actions が無効なのに許可ポリシーが観測値を持つ組のように、矛盾した組を型の上では作れます（`internal/github/actions_permissions.go:15-20`）。整合を保証しているのはデコード処理だけです。

### 3.2 変更の理解と同意

変更計画は `changeplan.Plan` と `RepositoryPlan`、管理設定の計画は `SettingPlan` です（`internal/changeplan/changeplan.go:16-60`）。照合結果と適用可能性の組は `Judgment`、適用可能性は `Applicability` で、どちらもフィールドを公開せず、コンストラクタでだけ作れます（`internal/changeplan/judgment.go:6-24`、`internal/changeplan/applicability.go:15-22`）。承認時に予定した値は観測結果とは別の型 `AnticipatedValue` です（`internal/changeplan/anticipated_value.go:8-13`）。

適用可能性の判断は `mismatchApplicability` と `notComparableApplicability` に集まっています（`internal/changeplan/applicability.go:173-286`）。前者の10の分岐のうち、設定によらないのは削除で失われる値を示せない場合だけで、残りは設定のキーを名指す条件です。後者は観測不能の理由で分岐し、設定によらないのは知らない値と返らなかった値の二つで、ほかは理由ごとに当たる設定のキーを列挙します。適用不能の理由 `NotApplicableReason` の19値のうち、設定によらない理由は4つ（`ExistenceUnknown`、`UninterpretedParts`、`UnknownValue`、`NotReturned`）、リポジトリの公開範囲による理由が2つ（`PublicRepository`、`PrivateRepository`。当たる設定のキーを列挙して判断する）、残りの13は設定に固有です（`internal/changeplan/applicability.go:28-72`）。

再開する設定には型がなく、`[]setting.Key` と別の真偽値 `ResumesDefaultSetup` で表します（`internal/changeplan/changeplan.go:53-57`）。変更予定の注記は保存せず、計画から毎回導きます（`internal/changeplan/planned_change_note.go:27-31`）。

論理的な設定変更は `LogicalChange`、更新操作は `UpdateOperation` で、種類 `UpdateOperationKind` の22値は「送る更新要求の形」で分けられています（`internal/changeplan/logical_change.go:16-112`）。更新操作は「種類ごとに使うフィールドが決まり、残りはゼロ値」という規約で運用され（`internal/changeplan/logical_change.go:27`）、承認の前に不変条件の検査で一部を確かめます（`internal/changeplan/logical_change.go:333-343`）。実行の順序の規則は `executionOrder` に集まっています（`internal/changeplan/logical_change.go:350-401`）。

### 3.3 承認済み変更の確かな実行

変更前提の確認結果、期待状態の確認結果、変更対象外の設定の予期しない変化、変更結果、完了を妨げた最初の出来事、承認の結果には、それぞれ型があります（`internal/apply/precondition.go:18-38`、`internal/apply/desired_state_confirmation.go:15-46`、`internal/apply/outside_change.go:13-38`、`internal/apply/result.go:68-74`、`internal/apply/blocking_event.go:16-32`、`internal/apply/approval.go:28-58`）。変更結果と最初の出来事は保存せず、記録した事実から毎回導きます（`internal/apply/result.go:188-197`、`internal/apply/blocking_event.go:56-76`）。

異常で止める規則、再送しない規則、観測し直しは `internal/apply/execution.go` と `internal/apply/precondition.go` の二つのファイルに集まっています。検証を通った `verifiedUpdate` だけが送られ、送り直すループはありません（`internal/apply/execution.go:32-46`、`:135`）。対象の同一性は、更新直前には値より先に比べ（`internal/apply/precondition.go:82-84`）、更新後にも確かめます（`internal/apply/desired_state_confirmation.go:116-118`）。期待状態の確認は計画の照合と同じ `changeplan.ReconcileSetting` を使い、変更前提の確認は `Value.Equal` に観測不能の理由の一致を加えた別の比較を使います（`internal/apply/precondition.go:127-137`）。

### 3.4 管理意図の表明

設定宣言は `Declaration` と `RepositoryDeclaration{Reference, DesiredState}` で、管理範囲の列挙は `DesiredState.ManagedSettings()` の一か所です（`internal/configuration/configuration.go:14-45`、`:185-235`）。省略と明示値の区別は、単独の設定ではポインタで型として強制されます。一覧ではスライスの nil と空で区別し、型では強制していません（`internal/configuration/configuration.go:99-100`）。存在しないことの宣言は、Environment では真偽値 `DeclaredAbsent`、Variable と Ruleset では値 `setting.Absent()` で表し、`ManagedSettings` で後者に揃えます（`internal/configuration/configuration.go:50-58`、`:202-205`）。

宣言だけで決まる組み合わせの検証は `internal/configuration` にあり、観測が要る判断は `internal/changeplan` にあります。後者は前者の保証が破れた形を不変条件の検査で止めます（`internal/changeplan/merge_method.go:33-35`）。二つの検証は補い合っており、重複ではありません。

### 3.5 GitHub の外部契約と確かめた挙動

JSON のフィールド名と HTTP のステータスは、`internal/github` の非公開のペイロード型と関数に閉じています（`internal/github/repository_payload.go:12-46`、`internal/github/setting_update.go:314-419`）。ほかの package に出るのは、観測結果、更新操作の結果、更新エンドポイントといったドメインモデルの語と、宛先を指す ID です。例外は、GitHub のエンドポイントの区切りに沿った領域ごとの観測の構造体（`General`、`ActionsPermissions` など）で、`show` がこれを直接読みます。

同じ package に、reco の設定ごとの判断も置かれています。どの設定を変更対象外の設定として比べるか（`internal/github/update_endpoint.go:84-135`）、未管理設定を保つためにどの項目を送り、どれを送らないか（`internal/github/setting_update.go:37-75`、`:189-207`、`:367-372`）、削除で失われる値を示せるか（`internal/github/environment.go:137-173`）がこれに当たります。

### 3.6 結果の伝達と認証情報の利用

`show` の YAML は領域ごとの観測の構造体を設定ごとの関数で書き、`show` の JSON は `setting.RepositorySettingUnits()` と `Setting(unit)` から総当たりで組み立てます（`internal/show/show.go:54-90`、`internal/show/json.go:58-88`）。変更計画の表示は値を `setting.Value.String()` に任せ、設定ごとの分岐は適用不能の理由文などに限られます（`internal/changeplandisplay/planned_change.go:32-37`、`:113-193`）。人が読む表示と JSON は同じ計画か観測結果から導き、適用不能の理由文は JSON が表示から借ります（`internal/changeplanjson/applicability.go:13-22`）。三つのコマンドのそれぞれに、二つの形式の一致を確かめるテストがあります（`cmd/show_test.go:251`、`cmd/plan_test.go:345`、`cmd/apply_test.go:903`）。

認証情報の選択と秘匿は `cmd` に閉じています（`cmd/token.go:14-30`、`cmd/github_cli.go:13-99`）。

### 3.7 言語

コードの識別子の多くはドメインモデルの語と一致します（`Declaration`、`DesiredState`、`ManagedSetting`、`ObservationResult`、`Applicability`、`SideEffect`、`ResumedSettings` など）。ずれは次のとおりです。

| コードの語 | ドメインモデルとの関係 |
|---|---|
| `Judgment` | 照合結果と適用可能性の組。ドメインモデルに対応する語がない |
| `EnablesActionsByPolicy()` | 期待値が含む状態の設定（Implied Setting）の、一つの設定に固有の名前 |
| `DesiredState` | `internal/configuration` では領域ごとの構造体、`changeplan.LogicalChange` では管理設定の並びで、同じ名前で型が違う |
| `jsonoutput.Observation` | 設定の観測結果に当たる。ドメインモデルの観測は行為を指す |
| `UnavailableReason` | ドメインモデルの観測不能の理由に当たるが、reco が定める認識上の理由と GitHub の取得条件の二種類を区別しない（SF-001） |

## 4. 現行のモデル領域

文脈は [ドメインモデル](../../design/domain.md) 4.9節が、package との対応は [アーキテクチャ設計](../../design/architecture.md) 2.3節が定めています。現行のモデル領域を、実態に即して次のように識別しました。名前は分析上の仮称です。

| モデル領域 | 実装 | 境界の状態 | 関連する Subdomain |
|---|---|---|---|
| 宣言のモデル | `internal/configuration` | 明示的。lint が観測への依存を禁じ、意味も一貫している | 管理意図の表明 |
| 共有の語 | `internal/setting`、`internal/repository` | 明示的。lint がほかの文脈への依存を禁じる。ただし文脈ごとの方針と表示の判断が入っている（SF-006） | すべて |
| 観測と GitHub 変換 | `internal/github` | 外側（GitHub）との境界は明示的。内側では、観測結果のモデル、GitHub の事実、設定ごとの更新の判断が一つの package に混在し、有効な境界を識別できない（SF-001、SF-004） | 現在状態の確かな把握、GitHub の外部契約と確かめた挙動、承認済み変更の確かな実行の一部 |
| 計画のモデル | `internal/changeplan` | 明示的。照合と判断に加え、観測の要求と観測の範囲の決定を行う。設定ごとの判断は分岐として散る（SF-002、SF-003） | 変更の理解と同意 |
| 実行のモデル | `internal/apply` | 実行の規則は明示的にまとまる。承認の記録、実行、結果の表示と JSON が同じ package にあり、表示が記録の内部に直接触れる（SF-009） | 承認済み変更の確かな実行、変更の理解と同意（承認）、結果の伝達 |
| 表示 | `internal/show`、`internal/changeplandisplay`、`internal/jsonoutput`、`internal/changeplanjson` | 明示的。表示ごとに設定ごとの書き方を持つ（SF-008） | 結果の伝達 |
| CLI | `cmd` | 明示的。承認の入出力、認証情報、失敗の分類を持つ | 認証情報の利用、変更の理解と同意（承認の入出力）、結果の伝達 |

Subdomain とモデル領域の対応は一対一ではありません。Core Domain の「現在状態の確かな把握」は観測と GitHub 変換の中にあり、Supporting の GitHub の事実と同じ領域に置かれています。「承認済み変更の確かな実行」は実行のモデルを中心に、更新の判断が観測と GitHub 変換に、変更前提の基準の導出が計画のモデルに分かれています。

## 5. 現行の Context Map

```mermaid
flowchart LR
    GH[(GitHub REST API)]
    ACC[観測と GitHub 変換]
    SH[共有の語]
    DECL[宣言のモデル]
    PLAN[計画のモデル]
    EXEC[実行のモデル]
    VIEW[表示]

    GH -->|外部契約| ACC
    SH -.共有.- DECL
    SH -.共有.- ACC
    SH -.共有.- PLAN
    ACC -->|観測結果と観測不能の理由、更新エンドポイント| PLAN
    ACC -->|観測結果、更新操作の結果| EXEC
    DECL -->|期待値と管理範囲| PLAN
    PLAN -->|承認した論理的な設定変更、変更前提の基準、照合の判定| EXEC
    PLAN -->|変更計画| VIEW
    ACC -->|観測結果| VIEW
```

矢印は意味の上流から下流を表します。上流が語の意味や契約を定め、下流がそれに合わせます。

| 関係 | 共有する意味と契約 | 変換 | 根拠 |
|---|---|---|---|
| GitHub から観測と GitHub 変換 | REST API の契約と実際の挙動 | ペイロード型から観測結果と更新操作の結果へ。JSON とステータスは外へ漏れない | `internal/github/repository_payload.go:12-46`、`internal/github/update_outcome.go:32-44` |
| 観測と GitHub 変換から計画 | 観測結果、観測不能の理由、解釈しない部分、更新エンドポイント、リソースの ID | 変換しない。計画は `github` の型をそのまま判断の分岐に使い、取得条件の理由ごとに設定を列挙する。計画は上流の語に従う（Conformist に近い） | `internal/changeplan/applicability.go:217-286`、`internal/changeplan/logical_change.go:178-195` |
| 観測と GitHub 変換から実行 | 観測結果、更新操作の結果、変更対象外の設定の候補 | 変換しない。変更対象外として比べる設定は上流が決める | `internal/apply/outside_change.go:45-86`、`internal/github/update_endpoint.go:84-135` |
| 計画から実行 | 論理的な設定変更、更新操作、変更前提の基準、照合の判定 | 変換しない。実行は更新操作の種類で振り分け、期待状態の確認に計画の照合をそのまま使う。下流は上流の決めたことを比べるだけで、何を比べるかを決めない | `internal/apply/execution.go:196-253`、`internal/apply/desired_state_confirmation.go:124-135` |
| 共有の語 | 設定の識別、設定の値と等価、GitHub が定める設定のあいだの関係 | 共有。変更はすべての文脈に及ぶ | `internal/setting/key.go`、`internal/setting/value.go` |
| 計画から表示 | 変更計画、適用不能の理由 | 表示が文言を決め、JSON は表示の理由文を借りる | `internal/changeplanjson/applicability.go:13-22` |

計画と実行のあいだの承認時に予定した値と変更前提の基準は、上流の計画が意味を定め、下流の実行が従う契約で、関係として明確です。観測と GitHub 変換から計画への関係では、観測不能の理由という Core Domain の語を、Supporting の事実を扱う package が定義しています（SF-001）。

## 6. 実装との対応

| 知識 | 定義・判断する箇所 |
|---|---|
| 観測値と観測不能の排他 | `internal/github/setting_observation.go:45-73` |
| 観測不能の理由の列挙 | `internal/github/setting_observation.go:9-40` |
| 省略を許された値と知らない値の読み方 | `internal/github/optional_field.go:9-46`、`internal/github/setting_observation.go:86-110` |
| リポジトリリソースの存在 | `internal/github/resource_observation.go:7-40` |
| 解釈しない部分 | `internal/github/uninterpreted_part.go:11-46`、`internal/github/ruleset.go:28-62`、`internal/github/ruleset_payload.go:612-650` |
| 更新操作の結果 | `internal/github/update_outcome.go:32-44` |
| リダイレクトに追従しない、`404` を不存在と読まない | `internal/github/client.go:48-51`、`internal/github/errors.go:19-21`、`:66-67` |
| 管理範囲の列挙 | `internal/configuration/configuration.go:185-235` |
| 宣言だけで決まる組み合わせ | `internal/configuration/general.go:95-177`、`internal/configuration/security.go:40-47`、`internal/configuration/declaration.go:85-104` |
| 照合 | `internal/changeplan/reconciliation.go:24-33`、`internal/setting/value.go:230-265` |
| 適用可能性 | `internal/changeplan/applicability.go:173-307` |
| 副作用 | `internal/changeplan/side_effect.go:82-145` |
| 再開する設定 | `internal/changeplan/resumed_settings.go:13-36` |
| 論理的な設定変更と実行の順序 | `internal/changeplan/logical_change.go:251-401` |
| 変更対象外の設定の候補 | `internal/github/update_endpoint.go:84-135` |
| 未管理設定を保つ送り方 | `internal/github/setting_update.go:37-75`、`:189-207`、`:367-372`、`internal/github/environment_update.go:45-65` |
| 変更前提の確認 | `internal/apply/precondition.go:82-225` |
| 期待状態の確認と観測し直し | `internal/apply/desired_state_confirmation.go:116-135`、`internal/apply/execution.go:174-305` |
| 異常で止める、再送しない | `internal/apply/execution.go:32-46`、`:69-140` |
| 変更結果と最初の出来事 | `internal/apply/result.go:188-197`、`internal/apply/blocking_event.go:56-76` |
| 原因の候補 | `internal/apply/report.go:278-296` |
| 承認の入出力 | `cmd/approval.go:21-84`、`internal/apply/approval.go:66-96` |
| 認証情報 | `cmd/token.go:14-30`、`cmd/github_cli.go:13-99` |

設定を一つ足したコミットで変わったファイルの数は次のとおりです（`git show --stat`）。

| 足した設定 | 計 | 文書 | `configuration` | `setting` | `github` | `changeplan` | `apply` | `show` | `changeplandisplay` |
|---|---|---|---|---|---|---|---|---|---|
| Environment の `can_admins_bypass` | 56 | 13 | 4 | 7 | 12 | 4 | 10 | 2 | 3 |
| `is_template` | 29 | 12 | 4 | 2 | 6 | 0 | 2 | 3 | 0 |
| `has_pull_requests` ほか | 32 | 13 | 4 | 4 | 6 | 0 | 2 | 3 | 0 |
| Ruleset の `code_scanning` ルール | 23 | 9 | 2 | 4 | 4 | 0 | 0 | 2 | 2 |

四つとも JSON の出力を足すより前のコミットです。現在同じ変更をすると、`internal/jsonoutput/value.go` の `EncodeValue` と JSON Schema も変わります。特別な判断を持たないリポジトリ設定の追加では、計画のモデルは変わっていません。

## 7. 構造上の問題

各項目は、観測した事実、関係する知識、原因の分析（推論）、影響、確かめていないことの順に書きます。影響の大きさは、Core Domain の知識の保護と変更の局所化に照らした評価です。

### SF-001 観測不能の理由が、認識上の理由と GitHub の取得条件を区別しない

- **事実**：`UnavailableReason` の10値は一つの平らな列挙で、reco が定める認識上の理由（`ExistenceUnknown`、`UninterpretedParts`、`UnknownValue`、`NotReturned`）と、GitHub の取得条件（`ActionsDisabled`、`NotInUse`、`PublicRepository`、`PrivateRepository`、`EnvironmentAbsent`、`DefaultSetupNotConfigured`）を並べている（`internal/github/setting_observation.go:9-34`）。定義は `internal/github` にあり、計画は理由ごとに当たる設定のキーを列挙して適用可能性を決める（`internal/changeplan/applicability.go:220-284`）。どの設定にどの理由が起こり得るかは、`internal/github` の生成、`show` の書き手の不変条件の検査、計画の分岐の三か所が別々に持つ
- **知識**：現在状態の確かな把握（Core）、GitHub の外部契約と確かめた挙動（Supporting）
- **分析**：前者は設定によらず判断が決まり（知らない値なら適用不能）、後者は取得条件を解消する宣言があるかで判断が変わる。性質の違う二つが同じ型にあるため、Core の一般規則を、型の上で GitHub の事実から切り離せない
- **影響**：中。GitHub が新しい取得条件を持つ設定を足すと、`internal/github`、計画、`show`、`jsonoutput` が同時に変わる。どの設定にどの理由が起こり得るかの食い違いは、実行時の不変条件の検査で止まるまで分からず、lint では検出できない
- **確かめていないこと**：理由の組み合わせを網羅するテストがあるか

### SF-002 適用可能性の一般規則が、設定ごとの条件に分解されている

- **事実**：`mismatchApplicability` の10の分岐のうち9が設定のキーを名指す（`internal/changeplan/applicability.go:173-212`）。ドメインモデル 4.4節の一般規則（前提の設定が更新の時点で有効と見込めなければ適用不能、組み合わせを解消できるのが未管理設定の変更だけなら適用不能）は、`DependabotAlertsDisabled`、`SecretScanningDisabled`、`MergeMethodDisabled`、`ActionsDisabled`、`DefaultSetupNotConfigured` などの設定ごとの理由に分かれ、共通の部品は `enabledAtUpdate` だけである（`internal/changeplan/applicability.go:437-444`）。依存関係の表 `setting.Dependencies()` があるのに（`internal/setting/dependency.go:12-16`）、適用可能性は Dependabot と push protection の組を直接書いている（`internal/changeplan/applicability.go:179`、`:183`）
- **知識**：変更の理解と同意（Core）の一般規則
- **分析**：一般規則は文書には一般の形で書かれているが、コードでは設定ごとの if の並びとしてだけ現れる。依存関係の表を参照しないのは、更新を拒否するか、成功を応答して値を変えないかという GitHub の応答の違いを、設定ごとに書き分けているためと推測する
- **影響**：中。Core Domain の一般規則を独立して読めず、評価もできない。前提を持つ設定を足すとき、表と分岐の両方を直す必要があり、片方だけを直すと食い違う
- **確かめていないこと**：依存関係の表と分岐が食い違った場合に検出するテストがあるか

### SF-003 一つの設定の判断が、多くのファイルと package に分かれている

- **事実**：Actions を有効にすると CodeQL Default setup が再開し得るという判断は、`internal/changeplan/applicability.go:208-209`、`:248-253`、`:341-352`、`internal/changeplan/side_effect.go:228-244`、`internal/changeplan/resumed_settings.go:31-36`、`internal/changeplan/logical_change.go:364-382`、`internal/changeplan/reconciliation.go:113-115`、`internal/apply/report.go:289-293`、`internal/configuration/declaration.go:96-104` に分かれている。適用不能の理由文も、理由で分岐したうえで設定のキーで分岐する（`internal/changeplandisplay/planned_change.go:113-193`）
- **知識**：変更の理解と同意（Core）の設定ごとの判断
- **分析**：計画のモデルは判断の種類（適用可能性、副作用、再開、順序）でファイルを分けており、設定ごとの判断は種類ごとの関数の中の分岐として置かれる。判断の種類で分けることは一般規則を書く場所としては自然だが、設定ごとの判断をまとめる単位がない
- **影響**：中。特別な判断を持つ設定を変えるとき、関係する箇所を設定ごとの設計の文書から探すしかない。Environment の保護項目の表（`internal/changeplan/environment.go:12-18`）のように、一つの定義から複数の判断を導く例もあり、局所化の方法は既にコードの中にある

### SF-004 GitHub の事実と reco の設定ごとの判断が、同じ関数に同居している

- **事実**：変更対象外として比べる設定の一覧（`internal/github/update_endpoint.go:84-135`）、送る項目と送らない項目の選択（`internal/github/setting_update.go:37-75`、`:189-207`、`:367-372`）、削除で失われる値を示せるかの判定（`internal/github/environment.go:137-173`）が、要求の組み立てと応答の解釈と同じ package と関数にある。たとえば `internal/github/setting_update.go:367-372` は「selected を送り直すと GitHub が `github_owned_allowed` を `true` にする」という事実と、「だから送らない」という判断を一緒に持つ
- **知識**：GitHub の外部契約と確かめた挙動（Supporting）と、承認済み変更の確かな実行と変更の理解と同意の設定ごとの判断（Core）
- **分析**：ドキュメント規約は、GitHub API 仕様（事実）と設定ごとの設計（判断）を文書として分けているが、コードには対応する境界がない。更新エンドポイントの概念を GitHub の要求の単位と変更対象外の設定の範囲の両方に使っているため、判断が要求の側に寄った
- **影響**：中。INV-001（未管理設定の保全）を支える判断が、GitHub の要求の組み立ての中にあり、重点の確認対象として独立に読み取りにくい。GitHub の挙動が変わったとき、事実の訂正と判断の訂正を区別せずに一緒に直すことになる
- **確かめていないこと**：Phase 1 の分類（GitHub の事実は Supporting、判断は Core）を、コードのどの関数まで当てはめるべきか。境界は To-Be Design で決める

### SF-005 更新操作の種類の列挙が、計画と実行と表示に広がる

- **事実**：`UpdateOperationKind` の22値を網羅する分岐が、計画に4か所（`internal/changeplan/logical_change.go:141-195`、`:496-529`）、実行に1か所（`internal/apply/execution.go:196-253`）、結果の表示に2か所（`internal/apply/report.go:242-274`）ある。種類は送る更新要求の形で分けられている（`internal/changeplan/logical_change.go:46-47`）。Environment の `can_admins_bypass` を足したコミットでは、種類を一つ足すために、この7か所すべてに書き足している
- **知識**：変更の理解と同意、承認済み変更の確かな実行
- **分析**：網羅の分岐は exhaustive lint で足し忘れを検出できる防御であり、重複そのものは問題ではない。問題は、GitHub の要求の形という外部の区切りが、計画の語と結果の表示にまで現れていること
- **影響**：小。安全は保たれているが、更新エンドポイントの追加が表示まで波及する

### SF-006 共有の語に、文脈ごとの方針と表示の判断が入っている

- **事実**：`Value.Equal` は「省略できる項目は両方が持つときだけ比べる」ため推移的でないと、コメント自身が書いている（`internal/setting/value.go:230-234`）。これは照合、変更前提、期待状態の確認のための方針である。`Value.String` は表示の表記を決め（`internal/setting/value.go:267-347`）、`RulesetDifference` を使うのは変更計画の表示だけである（`internal/setting/ruleset_difference.go`、`internal/changeplandisplay/ruleset.go:71-262`）。`Area` の並びは表示順を決める（`internal/setting/area.go:8`）
- **知識**：すべての文脈が共有する語（[ドメインモデル](../../design/domain.md) 4.9節）
- **分析**：ドメインモデル 4.9節は、共有する語を「値が同じかどうかの判定」まで含めて定めており、等価の共有は設計どおりである。一方、比較の方針（省略の扱い）と表示の表記は、4.9節の共有の範囲の外にある。`RulesetDifference` は、等価と表示の差分の行を同じ導出から作り、食い違いを防ぐ理由で共有の語に置かれている（`internal/setting/ruleset_difference.go:38-59`）
- **影響**：小から中。等価が推移的でないことは、共有の語を使うどの文脈でも前提にしなければならない性質で、知らずに使うと誤る。表示の判断が共有の語にあると、表示の変更がすべての文脈の依存先を変える

### SF-007 設定の値が、すべての設定の値の直積になっている

- **事実**：`setting.Value` は27の種別と26のフィールドを持つ一つの構造体で、`Equal` は全フィールドを比べ、`String` は27の分岐を持つ（`internal/setting/value.go:18-78`、`:239-346`）。種別を外に出さないため、`internal/jsonoutput/value.go:41-123` は設定のキーごとの分岐で値を取り出す
- **知識**：共有の語
- **分析**：値の比較を一か所に集め、ゼロ値で止める性質（`internal/setting/value.go:236-238`）は直積の形から得ている。新しい値の種別を足すと、フィールド、種別、コンストラクタ、`Equal`、`String`、取り出しの6か所が変わる
- **影響**：小。巨大な共通モデルの傾向はあるが、設定の追加で最も多く変わるのは宣言、GitHub 変換、`show` で、ここの変更は小さい

### SF-008 同じ設定の書き方が、表現ごとに独立して実装されている

- **事実**：Ruleset のルールの種類の分岐が、宣言（`internal/configuration/ruleset.go`）、`show`（`internal/show/rulesets.go:72-92`）、変更計画の表示（`internal/changeplandisplay/ruleset.go:214-235`）、JSON（`internal/jsonoutput/ruleset.go:111-128`）、GitHub の変換にある。設定宣言のキーの名前も、`setting.Key`、宣言の解析、`show`、変更計画の表示（`internal/changeplandisplay/planned_change.go:199-212`）、JSON の構造体タグに書かれている
- **知識**：結果の伝達、管理意図の表明
- **分析**：表現ごとに変わる理由が違う（表示仕様、JSON 表示仕様、YAML 設定仕様）ため、別々に持つことには理由がある。キーの名前は一つの外部契約であり、複数の箇所に書く理由はない
- **影響**：小。網羅の検査とテストで足し忘れは検出されやすい。`show` の YAML は型付きの構造体を読むため、新しい設定の書き忘れはコンパイルでは検出されず、読み戻しのテストと一致のテストに頼る

### SF-009 実行の規則と、結果の表示が同じ package にある

- **事実**：`internal/apply` は、実行（`execution.go`、`precondition.go`）と、結果の表示（`report.go`、494行）と JSON（`json.go`、243行）を持つ。表示は記録の非公開フィールドに直接触れ（`internal/apply/report.go:439-458`）、原因の候補として設定ごとの知識（Auto-merge と Wiki が GitHub Free で反映されないこと、Default setup の実行の途中であること）を持つ（`internal/apply/report.go:278-296`）。この配置はアーキテクチャ設計 2.3節の判断で、記録を package の外に出さないためである（[アーキテクチャ設計](../../design/architecture.md) 2.3節）
- **知識**：承認済み変更の確かな実行（Core）、結果の伝達（Supporting）、GitHub の外部契約と確かめた挙動（原因の候補の根拠）
- **分析**：記録を外に出さない利点（表示と JSON が同じ導出を使い、変更結果の語が漏れない）を得る代わりに、Core の実行の規則と表示の文言が同じ名前空間で変わる
- **影響**：小から中。記録の内部の表現を変えると表示も変わる。原因の候補は GitHub の事実に依存するが、事実を扱う場所から離れた表示の中にある

### SF-010 同じ概念に、二つの判定か二つの表現がある

- **事実**
    - Default setup の下位の3設定の一覧が、宣言ではハードコードで（`internal/configuration/declaration.go:103`、`internal/configuration/security.go:107`）、計画と表示では `setting.DefaultSetupSettingsUnderState()` で書かれている
    - 「Default setup が構成済みであること」に、宣言は「`state: configured` か下位の3設定のどれかを宣言した」（`internal/configuration/declaration.go:96-104`）、計画は「`state: configured` と宣言した」（`internal/changeplan/applicability.go:335-339`）という二つの判定を使う
    - 存在しないことの宣言が、Environment では真偽値、ほかの種類では値で表される（`internal/configuration/configuration.go:50-58`）
    - `DesiredState` が二つの型の名前になっている（3.7節）
- **知識**：管理意図の表明、変更の理解と同意
- **分析**：二つ目の判定の違いは、宣言が「構成済みを前提とする宣言」を、計画が「構成済みにする宣言」を見ているためで、意味は別である。別の概念が似た名前と一覧を持つため、取り違えの余地がある
- **影響**：小。現状の振る舞いは、どちらの判定でも誤らないと推測する（下位の3設定だけの宣言は、Actions を無効と宣言すれば入力検証で拒否され、未構成のリポジトリでは適用不能になり、構成済みのリポジトリでは通常どおり照合される）。片方だけを変えると食い違う
- **確かめていないこと**：この推測をテストで確かめていない

### SF-011 計画のモデルが観測を要求する

- **事実**：`changeplan.Generate` が `github.Client` を受け取り、観測の範囲を決めて `Observe` を呼ぶ（`internal/changeplan/changeplan.go:64`、`:142`、`internal/changeplan/reconciliation.go:104-117`）
- **知識**：変更の理解と同意
- **分析**：観測の範囲は観測結果を使う側が決めるというドメインモデル 4.3節の規則に従った配置である。その結果、計画の判断は、観測の I/O から切り離して評価するために GitHub のスタブを要する
- **影響**：小。テストはスタブ（`internal/githubtest`）で書けており、評価の妨げは確認していない

### 問題として扱わなかったもの

- **Ruleset だけ省略された項目を解釈しない部分にすること**（`internal/github/ruleset_payload.go:612-638`）：ドメインモデル 4.3節が、値が解釈しない部分を含み得る設定では返らなかった項目を解釈しない部分に数えると定めており、設計どおりである
- **宣言と計画の両方にある組み合わせの検証**：宣言だけで決まるものと観測が要るものを分けた補完関係で、計画は前者の保証を不変条件の検査で確かめている（`internal/changeplan/merge_method.go:33-35`）
- **観測不能の示し方が表示ごとに違うこと**：アーキテクチャ設計 2.3節が、利用者の操作ごとの表示が決めると定めている

## 8. 維持すべき性質

| 性質 | 根拠 | 成立条件 | 関係する要求・設計 |
|---|---|---|---|
| 判断の結果を検証済みの値の型で表し、矛盾した値を作らせない | `Judgment`、`Applicability`、`AnticipatedValue`、`SettingObservation`、`UpdateEndpoint` のコンストラクタ | フィールドを公開しないこと | QR-002、ドメインモデル 4.4節 |
| 列挙を網羅し、黙った既定値を作らない | exhaustive lint、`invariant.UnhandledCase`、列挙はゼロ値を使わない（`internal/github/setting_observation.go:8`） | lint が CI で実行されること（`.github/workflows/go.yml:70-74` で確認） | INV-001、ドキュメント規約の網羅の方針 |
| 変更結果と最初の出来事を保存せず、記録した事実から導く | `internal/apply/result.go:188-197`、`internal/apply/blocking_event.go:56-76` | 記録が事実だけを持つこと | FR-013、QR-002 |
| 検証を通った更新だけを送り、再送しない | `internal/apply/execution.go:32-46`、`:135`、forbidigo の規則 | 更新要求のメソッドを `internal/apply` だけが呼ぶこと | INV-003、INV-004、INV-005 |
| 異常で止める規則と同一性の確認が、二つのファイルにまとまる | `internal/apply/execution.go`、`internal/apply/precondition.go` | | INV-004、INV-005 |
| 更新操作の結果の判定と存在の判定が一か所にある | `internal/github/update_outcome.go:32-44`、`internal/github/resource_observation.go:25-40` | | FR-004、FR-013 |
| 宣言は観測を知らず、観測は管理範囲を知らない | depguard の規則（`scripts/golangci-lint/.golangci.yml:159-174`） | | ドメインモデル 4.9節 |
| 管理範囲の列挙が一か所にある | `internal/configuration/configuration.go:185-235` | | FR-001、INV-001 |
| 承認する内容と確かめる内容を、同じ計画から導く | 変更前提の基準を計画が導き、実行は比べるだけ（アーキテクチャ設計 3.3節）。`EnvironmentDeletionLoss` を提示と確認で共有する（`internal/changeplan/environment.go:50-51`） | | FR-010、INV-004 |
| 人が読む表示と JSON を同じ結果から導き、一致をテストで確かめる | `cmd/show_test.go:251`、`cmd/plan_test.go:345`、`cmd/apply_test.go:903` | フィクスチャの網羅（確かめていない） | FR-014 |
| 一つの定義から複数の判断を導く表 | Environment の保護項目の表（`internal/changeplan/environment.go:12-18`） | | |
| 認証情報を入力検証のあとに取得し、`gh` の出力を表に出さない | `internal/plan/plan.go:18-52`、`cmd/github_cli.go:13-99` | | FR-003、QR-001 |
| 承認の前に、止まり得る形を検査する | `internal/changeplan/logical_change.go:333-343` | | アーキテクチャ設計 2.3節 |

## 9. Problem Space Analysis への訂正

次の3件を、作者の判断を得て [問題領域と戦略](../../design/domain-strategy.md) に反映しました。1件目は 3.1節と 5.2節に、2件目は 3.3節と 3.6節に、3件目は 3.3節に反映しています。

| 対象 | 訂正 | 根拠 |
|---|---|---|
| [問題領域と戦略](../../design/domain-strategy.md) 5.2節 | 本質的な区別に「reco が定める認識上の理由による観測不能と、GitHub の取得条件による観測不能」を加える。前者は設定によらず判断が決まり、後者は取得条件を解消する宣言があるかで判断が変わる | SF-001。ドメインモデル 4.4節も、取得条件による比較不能は適用可能になり得て、解釈しない部分などによる比較不能は適用不能と、二つを分けて扱っている |
| 同 3.6節 | 結果の伝達に属するのは示し方だけで、更新が反映されなかったときに示す原因の候補は、GitHub の事実を根拠にした設定ごとの判断であることを明記する | `internal/apply/report.go:278-296`。ドキュメント規約も、原因の候補を設定ごとの設計に書くと定めている |
| 同 3.3節 | 承認済み変更の確かな実行に、GitHub が ID を付けるリポジトリリソースの同一性（作成したものが作り直されていないか）を確かめることを含めると明記する | `internal/apply/precondition.go:114-225`、`internal/apply/created_environments.go:9-40` |

## 10. 未確認事項

| 事項 | 影響する判断 | 確かめ方 |
|---|---|---|
| 表示と JSON の一致のテストのフィクスチャが、すべての設定と観測不能の理由を網羅しているか | SF-008 の影響の大きさ | テストのフィクスチャの確認 |
| デプロイ元の個別パターンの追加への `303` を成否不明とすることが意図どおりか | 更新操作の結果の判定の一貫性 | `internal/github/environment_update.go:83-86` と GitHub API 仕様の照合 |
| 特別な判断を持つ設定（Default setup、保持日数）を足したコミットで、計画のどこが変わったか | SF-003 の影響の大きさ | 該当するコミットの差分の確認 |
