# GitHub ブランチ API 仕様

本ドキュメントは、GitHub REST API の「REST API endpoints for branches」のうち、reco が利用するエンドポイントの外部契約を整理します。対象は、名前を指定したブランチの取得に必要な権限、HTTP 応答、フィールド、名前の渡し方です。reco はこの取得を、宣言したデフォルトブランチが存在するかを確かめるためだけに使います。ブランチの一覧、作成、名前の変更、保護と、デフォルトブランチの値そのものは扱いません。デフォルトブランチは [GitHub リポジトリ API 仕様](repositories.md) 10章が、すべてのエンドポイントに共通する仕様は [GitHub REST API 共通仕様](rest-api.md) が扱います。記述の前提（根拠とする API バージョン、注釈の意味）は [Research](README.md) に従います。

## 1. 必要な権限と HTTP 応答

fine-grained personal access token の権限の一覧では、ブランチの取得は Contents の read に分類されています。

| 用途 | メソッド・パス | fine-grained personal access token の権限 |
|---|---|---|
| ブランチの取得 | `GET /repos/{owner}/{repo}/branches/{branch}` | Contents: read |

| メソッド・パス | 正常応答 | ドキュメントに記載されたその他の応答 |
|---|---|---|
| `GET /repos/{owner}/{repo}/branches/{branch}` | `200` | `301`（Moved permanently）、`404` |

パスの `branch` はブランチの名前で、ワイルドカードの文字を含められないと記載されています。名前のエンコードと、`301` を返す条件は記載がありません。

> [!NOTE]
> 次は、reco の開発者が `repo` scope を持つ personal access token (classic) で実際の動作を確認した事項です。対象は、トークン所有者が Admin ロールを持つ個人アカウント所有の公開リポジトリと非公開リポジトリ（GitHub Free）です。
>
> - 存在するブランチ：`200` で、本文の `name` は指定した名前だった
> - 存在しないブランチ：存在しない名前、タグの名前、既存のブランチと大文字小文字だけが違う名前（`main` があるときの `MAIN`）は、どれも `404` で、本文の `message` は `Branch not found` だった。存在しないリポジトリへの `404` の `message` は `Not Found` で、文言が違った
> - 名前を変えたブランチの元の名前：`301` で、`Location` は新しい名前のブランチの取得を指した。転送に従った取得は `200` で、本文の `name` は新しい名前だった。元の名前を `default_branch` に送る `PATCH /repos/{owner}/{repo}` は、存在しないブランチと同じ `422`（`The branch {name} was not found. ...`）だった。名前を変えた要求の直後（数秒以内）の元の名前の取得は、一度 `200` で、本文の `name` は元の名前だった。数十秒後の取得は `301` だった
> - 名前のエンコード：`/` を含む名前は、`/` のままでも `%2F` にしても `200` だった。`#` を含む名前は、`%23` にして `200` だった。エンコードしないと URL の断片になり、名前の途中までしか送られない
> - `.` と `..`：`%2E` の名前は `404`（`Branch not found`）、`%2E%2E` の名前は `404`（`Not Found`）だった。どちらも `default_branch` に送る `PATCH` は `422`（`The branch {name} was not found. ...`）だった
> - アーカイブ済みのリポジトリ（Admin ロールの非公開リポジトリ）：存在するブランチ（`/` を含む名前）は `200` で、本文の `name` は指定した名前だった。存在しない名前は `404` で、`message` は `Branch not found` だった。アーカイブしていないリポジトリと同じだった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get a branch](https://docs.github.com/en/rest/branches/branches?apiVersion=2026-03-10#get-a-branch) | External Document |
| `grounding` | [Permissions required for fine-grained personal access tokens](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens?apiVersion=2026-03-10) | External Document |

## 2. ブランチの取得

### 2.1 `GET /repos/{owner}/{repo}/branches/{branch}`

- 用途：名前を指定したブランチを取得する

| 応答フィールド | 型 | 必須 |
|---|---|---|
| `name` | 文字列 | 必須 |
| `commit` | コミット | 必須 |
| `_links` | オブジェクト | 必須 |
| `protected` | boolean | 必須 |
| `protection` | ブランチ保護の要約 | 必須 |
| `protection_url` | 文字列（URI） | 必須 |

`name` はブランチの名前です。
| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get a branch](https://docs.github.com/en/rest/branches/branches?apiVersion=2026-03-10#get-a-branch) | External Document |
