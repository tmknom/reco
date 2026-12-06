# GitHub Code scanning API 仕様

本ドキュメントは、GitHub REST API の「REST API endpoints for code scanning」のうち、CodeQL の **Default setup** の構成のエンドポイントの外部契約を整理します。対象は、構成の取得・更新に必要な権限、HTTP 応答、フィールド、Default setup を利用できるリポジトリ、Advanced setup との関係、更新の反映です。アラート、解析結果、SARIF のアップロード、CodeQL のデータベースのエンドポイントと、Organization の単位の構成は対象外です。すべてのエンドポイントに共通する仕様は [GitHub REST API 共通仕様](rest-api.md) が扱います。記述の前提（根拠とする API バージョン、注釈の意味）は [Research](README.md) に従います。

## 1. 必要な権限と HTTP 応答

エンドポイントのドキュメントは、OAuth のトークンと personal access token (classic) に、公開・非公開のリポジトリでは `repo` scope、公開リポジトリだけなら `public_repo` scope が必要だと記載しています。必要なリポジトリのロールは記載がありません。fine-grained personal access token に必要な repository permissions は次のとおりです。

| 用途 | メソッド・パス | Fine-grained token permissions |
|---|---|---|
| Default setup の構成の取得 | `GET /repos/{owner}/{repo}/code-scanning/default-setup` | Administration: read |
| Default setup の構成の更新 | `PATCH /repos/{owner}/{repo}/code-scanning/default-setup` | Administration: write |

| メソッド・パス | 正常応答 | ドキュメントに記載されたその他の応答 |
|---|---|---|
| `GET .../code-scanning/default-setup` | `200` | `403` GitHub Advanced Security が有効でない、`404` リソースが見つからない、`503` サービスが利用できない |
| `PATCH .../code-scanning/default-setup` | `200`、`202` 受け付けた | `403` アーカイブ済みか GitHub Advanced Security が有効でない、`404` リソースが見つからない、`409` 別の構成の検証の実行が進行中、`422` リポジトリが必要な状態にないため変更できない、`503` サービスが利用できない |

OpenAPI 記述は、`200` の本文を空のオブジェクト、`202` の本文を `run_id`（整数）と `run_url`（文字列）とし、`run_url` で実行の状態を追えるが、それが常に Actions のワークフローの実行のオブジェクトだとは限らないと記載しています。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（`repo` scope を持つ personal access token (classic) で確認）。
>
> - 権限のないリポジトリへの取得：トークン所有者が Write 以上のロールを持たない第三者の公開リポジトリ（`cli/cli`）では、`403`（`You are not authorized to read code scanning default setup.`）だった
> - アーカイブ済みのリポジトリへの取得と更新：アーカイブ済みの公開リポジトリでは、取得も、`state: not-configured` を送る更新も `403`（`Code scanning is not enabled for this repository. Please enable code scanning in the repository settings.`）だった。アーカイブする前は、同じリポジトリで取得が `200`、同じ更新が `200` だった。アーカイブを解除すると、取得はアーカイブの前と同じ値を返した

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [REST API endpoints for code scanning](https://docs.github.com/en/rest/code-scanning/code-scanning?apiVersion=2026-03-10) | External Document |
| `grounding` | [Permissions required for fine-grained personal access tokens: Repository permissions for Administration](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens?apiVersion=2026-03-10#repository-permissions-for-administration) | External Document |
| `grounding` | [GitHub OpenAPI Excerpt](openapi.json) | Repository File |

### 1.1 Default setup を利用できるリポジトリ

Default setup の構成のドキュメントは、リポジトリが Default setup の対象になる条件として、GitHub Actions が有効であることと、公開リポジトリであるか GitHub Code Security が有効であることを挙げています。

同じドキュメントは、リポジトリの設定画面で Default setup を構成する手順を、リポジトリの「Settings」を開き、サイドバーの「Security and quality」の「Advanced Security」を選び、「Code Security」の見出しの下の「CodeQL analysis」の行で「Set up」、「Default」の順に選んで「Enable CodeQL」を押す、と記載しています。

構成を変えるドキュメントは、構成済みの Default setup の編集を、同じ「CodeQL analysis」の行のメニューから「View CodeQL configuration」を選び、「CodeQL default configuration」の画面で「Edit」を押す、と記載しています。解析する言語は「Languages」の欄で選び、Query suite と Threat model は「Scan settings」の欄の「Query suite」と「Threat model」の行で選びます。Threat model の「Remote and local sources」は public preview で、Java/Kotlin と C# だけに効くと記載しています。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です。
>
> - GitHub Free の個人アカウントが所有する非公開リポジトリでは、取得も、`state: configured` を送る更新も `403`（`Code scanning is not enabled for this repository. Please enable code scanning in the repository settings.`）だった。アーカイブ済みの公開リポジトリの取得と同じ文言で、本文からはどちらの理由かを区別できない
> - GitHub Actions を無効にした公開リポジトリでも、取得は `200` で、Actions が有効なときと同じ形の本文（未構成の `state: not-configured` と、リポジトリにある言語、`default`、`remote`）を返した。未構成のまま `state: configured` だけを送る更新は `422`（`Code scanning default setup can only be enabled if Actions is enabled. GitHub Actions is disabled on this repository, please enable it.`）で、Actions は無効のまま、Default setup も未構成のままだった。`state: configured` と `languages`、`query_suite`、`threat_model` を一つの要求で送っても、同じ文言の `422` で何も変わらなかった
> - 構成済みのまま Actions を無効にしたとき：無効にした直後から数秒のうちに、取得は未構成のときと同じ形（`state: not-configured`、リポジトリにある言語、`default`、`remote`、`updated_at` は `null`）を返すようになった。このあいだの `query_suite` だけ、または言語を減らすだけの更新は `422`（`Repository is currently not configured for default setup.`）で、何も変わらなかった。Actions を有効に戻すと、数秒のうちに取得は以前の構成（`extended`、`remote_and_local` を含む）を返し、`updated_at` も以前の値のままだった
> - Actions が無効で取得が未構成を返すあいだに `state: not-configured` を送ると `200` で、そのあと Actions を有効に戻しても未構成のままだった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Configuring default setup for code scanning](https://docs.github.com/en/code-security/code-scanning/enabling-code-scanning/configuring-default-setup-for-code-scanning) | External Document |
| `grounding` | [Editing your configuration of default setup](https://docs.github.com/en/code-security/code-scanning/managing-your-code-scanning-configuration/editing-your-configuration-of-default-setup) | External Document |

## 2. Default setup と Advanced setup の関係

Code scanning の構成には、GitHub が構成を決める Default setup と、リポジトリにワークフローファイルを置いて構成する Advanced setup があります。Default setup の構成のドキュメントは、Advanced setup から Default setup に切り替えると「Default setup は既存の Code scanning の構成を上書きする」という警告が出ると記載しています。上書きとは、既存のワークフローファイルを無効にし、API による CodeQL の解析のアップロードを拒むことだとしています。ワークフローファイルを消すか書き換えるかと、GitHub が Advanced setup の有無を何で判定するかは記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です。
>
> - Advanced setup の解析があるときの更新：公開リポジトリに、ツール名を `CodeQL` とした SARIF を API でアップロードし（`category` は `/language:` で始まらない値）、その状態で `state: configured` を送ると、`202` で受け付けられ、構成も完了した。拒否されなかった
> - 構成した後の Advanced setup の解析のアップロード：Default setup の構成中に同じ SARIF をアップロードすると、受付は `202` だったが、処理の結果が `failed`（`CodeQL analyses from advanced configurations cannot be processed when the default setup is enabled`）になった
> - 取得の応答には、Advanced setup の解析やワークフローファイルがあることを示すフィールドがない
> - Default setup の解析の記録：解析のない公開リポジトリで構成すると、解析の一覧（`GET .../code-scanning/analyses`）に、ツール名（`tool.name`）が `CodeQL`、`category` が `/language:<言語>`（`/language:go`、`/language:actions`）の解析が言語ごとに加わった
> - CodeQL のワークフローファイルがあるリポジトリでの更新と、ワークフローファイルが変わるかは確かめていない。`workflow` scope を持たないトークンでは、ワークフローファイルを作る要求が `404` になったためである

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Configuring default setup for code scanning](https://docs.github.com/en/code-security/code-scanning/enabling-code-scanning/configuring-default-setup-for-code-scanning) | External Document |

## 3. `GET /repos/{owner}/{repo}/code-scanning/default-setup`

- 用途：Default setup の構成の取得

OpenAPI 記述は、応答のどのフィールドも必須としていません。

| 応答フィールド | 型 | 意味 |
|---|---|---|
| `state` | string | `configured`（構成済み）か `not-configured`（未構成） |
| `languages` | array of string | 解析する言語。`actions`、`c-cpp`、`csharp`、`go`、`java-kotlin`、`javascript-typescript`、`python`、`ruby`、`swift` |
| `query_suite` | string | CodeQL のクエリのまとまり。`default` か `extended` |
| `threat_model` | string | 解析の対象にする入力の元。`remote` はネットワークからの入力だけ、`remote_and_local` はファイルシステム、コマンドライン引数、データベースの読み取り、環境変数、標準入力も含める |
| `runner_type` | string または null | 解析に使うランナーの種類。`standard` か `labeled` |
| `runner_label` | string または null | `runner_type` が `labeled` のときのランナーのラベル |
| `updated_at` | string または null | 構成を最後に更新した日時 |
| `schedule` | string または null | 定期的な解析の頻度。`weekly` |

Default setup の構成のドキュメントは、定期的な解析を週1回とし、リポジトリに活動がない期間が続くと、Actions の利用時間を節約するために週1回の解析を止めると記載しています。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です。
>
> - 未構成のとき：`state` は `not-configured`、`updated_at` と `schedule` と `runner_label` は `null`、`runner_type` は `standard` だった。`languages` はリポジトリにある言語（`["actions", "go"]`）を返し、`query_suite` は `default`、`threat_model` は `remote` を返した。以前に `extended` と `remote_and_local` で構成していたリポジトリでも、未構成に戻したあとは `default` と `remote` を返した。未構成のときのこれらの値は、構成として保存された値ではない
> - 構成済みのとき：`runner_label` は `null` ではなく `""` を返した。`schedule` は `weekly` だった
> - 構成の途中：未構成から構成したとき、構成の検証の実行が終わるまで、`state` は `configured`、`languages` は `[]`、`updated_at` と `schedule` は `null` を返した。この形は、`languages: []` を送って構成したとき（4章）の取得と同じで、取得だけでは区別できない
> - `languages` の順序：送った順によらず、アルファベット順（`["actions", "go"]`）で返した
> - フィールドの欠落：未構成、構成済み、構成の途中のどの取得も、`state`、`languages`、`query_suite`、`threat_model` を返した。未構成から構成し、構成の検証の実行が終わるまで2秒ごとに読んだときも、未構成に戻した直後に読んだときも、4つのどれかが欠けた応答はなかった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [REST API endpoints for code scanning](https://docs.github.com/en/rest/code-scanning/code-scanning?apiVersion=2026-03-10) | External Document |
| `grounding` | [Configuring default setup for code scanning](https://docs.github.com/en/code-security/code-scanning/enabling-code-scanning/configuring-default-setup-for-code-scanning) | External Document |
| `grounding` | [GitHub OpenAPI Excerpt](openapi.json) | Repository File |

## 4. `PATCH /repos/{owner}/{repo}/code-scanning/default-setup`

- 用途：Default setup の構成の更新

| リクエストフィールド | 型 | 意味 |
|---|---|---|
| `state` | string | 求める状態。`configured` か `not-configured` |
| `languages` | array of string | 解析する言語。値は取得の `languages` と同じ |
| `query_suite` | string | `default` か `extended` |
| `threat_model` | string | `remote` か `remote_and_local` |
| `runner_type` | string | `standard` か `labeled` |
| `runner_label` | string または null | `runner_type` が `labeled` のときのランナーのラベル |

OpenAPI 記述は、リクエストに上の6つ以外のフィールドを認めず、どのフィールドも必須としていません。省略したフィールドの扱いは記載がありません。Default setup の構成のドキュメントは、Default setup を有効にすると、新しい構成を試すワークフローが走ると記載しています。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで確認）。
>
> - 応答：`state: not-configured` を送ると `200` で、本文は `{}` だった。構成の検証の実行が走る更新は `202` で、`run_id` と `run_url` は Actions のワークフローの実行（名前は `CodeQL Setup`）を指していた。実行の走らない更新も `202` で、本文は `{"run_id":0,"run_url":""}` だった
> - 省略したフィールド：`query_suite` だけ、`languages` だけ、`threat_model` だけを送ると、送らなかったフィールドは保持された。`state` を省略しても受け付けられ、`configured` のままだった
> - 未構成のリポジトリに `state` を省略して `query_suite` だけを送ると `422`（`Repository is currently not configured for default setup.`）で、未構成のままだった
> - 未構成から `state: configured`、`query_suite: extended`、`threat_model: remote_and_local` を一つの要求で送ると `202` で、送った値で構成された
> - 構成するときの既定値：未構成から `state: configured` だけを送ると、`languages` はリポジトリにあるすべての言語（`["actions", "go"]`）、`query_suite` は `default`、`threat_model` は `remote` になった。以前の構成の値は引き継がなかった
> - 言語：定義にない言語（`cobol`）は `422`（``Invalid property /languages/0: `cobol` is not a possible value. Must be one of the following: ...``）、リポジトリにない言語（`python`）は `422`（`One or more languages you selected are not present in the repository.`）だった。`languages: []` は `202` で受け付けられ、`state` が `configured` のまま、解析する言語のない構成になった
> - すでに同じ構成のとき：構成済みのリポジトリに同じ `state: configured` を送ると、`202` で前回の `run_id`（完了済み）を返し、新しい実行は走らず、`updated_at` も変わらなかった
> - 競合：構成の検証の実行中に、別の構成（`query_suite` を変える）を送ると `409`（`Configuration update already in progress.`）だった。`threat_model` を変える要求が始めた実行の途中に `query_suite` を変える要求を送った場合も `409` で、実行の完了後も `query_suite` は変わらなかった。同じ構成を送ると `202` で実行中の `run_id` を返した。`state: not-configured` を送ると `200` で受け付けられ、直後から未構成になった。走っていた実行はそのまま完了し、完了後も未構成のままだった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [REST API endpoints for code scanning](https://docs.github.com/en/rest/code-scanning/code-scanning?apiVersion=2026-03-10) | External Document |
| `grounding` | [Configuring default setup for code scanning](https://docs.github.com/en/code-security/code-scanning/enabling-code-scanning/configuring-default-setup-for-code-scanning) | External Document |
| `grounding` | [GitHub OpenAPI Excerpt](openapi.json) | Repository File |

### 4.1 更新が取得に反映される時期

ドキュメントは、`202` を返した更新がいつ取得に反映されるかを記載していません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで、Go と GitHub Actions のワークフローだけを持つ小さなリポジトリで確認）。反映の時期は、構成の検証の実行の長さによる。実行の長さは、リポジトリの大きさと言語によって変わり得る。
>
> - `state`：`configured` も `not-configured` も、正常応答の直後（数秒以内）の取得に反映された
> - 未構成から構成したとき：`query_suite` と `threat_model` は直後の取得から送った値を返した。`languages` は、構成の検証の実行が完了するまで `[]` を返し、完了と同時に構成した言語を返した。`PATCH` から完了まで51〜67秒だった
> - 構成済みのリポジトリで `query_suite`、`threat_model` を変えるか、言語を足したとき：構成の検証の実行が完了するまで、取得は変更前の値を返し続けた。`PATCH` から反映まで63〜88秒だった
> - 構成済みのリポジトリで言語を減らすか `[]` にしたとき：実行は走らず、直後の取得に反映された
> - `updated_at`：構成の検証の実行が完了した時刻（実行の走らない更新では更新の時刻）になった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [REST API endpoints for code scanning](https://docs.github.com/en/rest/code-scanning/code-scanning?apiVersion=2026-03-10) | External Document |

### 4.2 ほかの設定と解析結果への影響

ドキュメントは、Default setup の更新がリポジトリのほかの設定を変えるかを記載していません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です（公開リポジトリで確認）。
>
> - ほかの設定：構成と未構成のどちらに変えても、`GET /repos/{owner}/{repo}` の `security_and_analysis` と一般設定、Dependabot alerts、Dependabot security updates、Private vulnerability reporting、Actions の権限・Selected actions・Workflow permissions は変わらなかった
> - Actions のワークフローの一覧：最初に構成したとき、パスが `dynamic/github-code-scanning/codeql` の `CodeQL` というワークフローが一覧に加わり、未構成に戻しても残った。`.github/workflows/` のファイルは変わらなかった
> - 解析結果とアラート：未構成に戻しても、それまでの解析結果と開いているアラートは残った

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [REST API endpoints for code scanning](https://docs.github.com/en/rest/code-scanning/code-scanning?apiVersion=2026-03-10) | External Document |
