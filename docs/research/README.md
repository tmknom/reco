# Research

## 目的と適用範囲

本ディレクトリでは、reco が利用する外部仕様を公式資料から抽出し、整理した文書を管理します。現在の対象は GitHub.com REST API であり、以下ではこれらの文書をまとめて **GitHub API 仕様** と呼びます。GitHub API 仕様が扱うのは、reco が利用するエンドポイントの外部契約と、それらに共通する認証、API バージョン、リダイレクト、失敗応答、レート制限、条件付きリクエストです。エンドポイントのフィールドが GitHub の設定画面のどの項目に当たるかも扱い、項目名は、そのフィールドを扱うエンドポイントの文書に、項目名を記載した公式資料を出典として書きます。

## 記述の前提

記述は、GitHub REST API `2026-03-10` 版と、版を持たない GitHub の公開ドキュメントに基づきます。各セクションの根拠は、そのセクションの Relationship テーブルに示します。公開ドキュメントに記載のない挙動は「記載がない」と明示し、GitHub の保証として扱いません。公開ドキュメントの記載が不十分で、reco の開発者が実際の動作を確認した事項に限り、そのセクションの「実際の動作の確認」という見出しの下に書き、公開ドキュメントの記載と区別して示します。

「実際の動作の確認」の見出しは、属するセクションより一段深くし、セクションの本文と Relationship テーブルの後ろに置きます。Relationship テーブルが示すのは公開ドキュメントの記載の根拠で、確認した事項の根拠ではないためです。見出しには番号を付けません。ほかの文書がセクションを番号で参照しており、番号を動かさないためです。確認した事項を指すときは「4.1 の実際の動作の確認」のように、属するセクションの番号で指します。

## 文書の分け方

GitHub API 仕様は、全エンドポイントに共通する仕様と、エンドポイントの仕様に分けます。エンドポイントの文書は、GitHub REST API ドキュメントのカテゴリのページ（「REST API endpoints for repositories」など）ごとに一つ作り、そのページのエンドポイントについて、必要な権限、HTTP 応答、フィールド、更新結果の確認方法、実際の動作の確認結果を一つの文書にまとめます。サポートする設定項目を増やすときに、変更が原則としてそのページの文書だけで済むようにするためです。

| 変更 | 変更する文書 |
|---|---|
| 既存のページのエンドポイントやフィールドを追加する | そのページの文書 |
| 新しいページのエンドポイントを追加する | 新しい文書を作り、本 README の一覧に加える |
| 全エンドポイントに共通する仕様を追加する | GitHub REST API 共通仕様 |

共通仕様は個々のエンドポイントの文書を参照しません。エンドポイントの文書は、共通仕様とほかのエンドポイントの文書を参照してよいものとします。

## OpenAPI 記述の抜粋

GitHub は REST API の OpenAPI 3.0 記述を [github/rest-api-description](https://github.com/github/rest-api-description) で公開しています。[OpenAPI 記述の抜粋](openapi.json) は、その `2026-03-10` 版から、エンドポイントの文書が扱う操作と、それらが参照する `components` だけを抜き出したものです。リクエストとレスポンスのフィールドの型や列挙値を機械的に確認するときに使います。

抜粋は [OpenAPI 記述の更新スクリプト](../../scripts/openapi/update.sh) で生成し、手で編集しません。スクリプトは取得元のコミットを固定しているため、取得元を新しくするときはスクリプトのコミット SHA を書き換えて再実行します。エンドポイントの文書に操作を追加したときは、スクリプトの抽出対象にも同じ操作を追加します。

`GET /repositories/{id}` は OpenAPI 記述に含まれていないため、抜粋にもありません。

## ドキュメント一覧

| ファイル | 内容 |
|---|---|
| [GitHub REST API 共通仕様](rest-api.md) | リクエストの形式、API バージョン、リダイレクト、失敗応答、レート制限、条件付きリクエスト、認証とトークン |
| [GitHub リポジトリ API 仕様](repositories.md) | リポジトリの取得・一般設定の更新、デフォルトブランチとアーカイブ状態の取得・更新（アーカイブ済みのリポジトリで拒否される更新と、アーカイブのあいだ止まるセキュリティ機能）、Topics の取得・置き換え、リポジトリの名前と ID、セキュリティ設定（`security_and_analysis`、Dependabot alerts、Dependabot security updates、Private vulnerability reporting）の取得・更新 |
| [GitHub ブランチ API 仕様](branches.md) | 名前を指定したブランチの取得、存在しないブランチと名前を変えたブランチの元の名前への応答、名前のエンコード |
| [GitHub Code scanning API 仕様](code-scanning.md) | CodeQL の Default setup の構成の取得・更新、利用できるリポジトリ、Advanced setup との関係、`202` を返した更新が取得に反映される時期 |
| [GitHub Actions 権限 API 仕様](actions-permissions.md) | Actions permissions・Selected actions・Workflow permissions・リポジトリ外のワークフローからのアクセス・Fork からの Pull Request のワークフローの承認と実行の条件・保持期間の取得・更新、それぞれを利用できる公開範囲 |
| [GitHub Actions OIDC API 仕様](actions-oidc.md) | リポジトリの OIDC トークンの subject クレームのカスタマイズの取得・設定、subject の形の決まり方、受け付けるクレームの key、immutable subject |
| [GitHub Actions 変数 API 仕様](actions-variables.md) | Repository Variables と Environment Variables の一覧・取得・作成・更新・削除、名前と値の規則、利用できるリポジトリ |
| [GitHub Actions シークレット API 仕様](actions-secrets.md) | Environment Secrets の一覧、名前の規則と件数の上限 |
| [GitHub デプロイ環境 API 仕様](deployment-environments.md) | Environment の一覧・取得・作成と更新・削除、名前の扱い、利用できる料金プラン、削除で失われるもの |
| [GitHub デプロイ元パターン API 仕様](deployment-branch-policies.md) | Environment のデプロイ元パターンの一覧・取得・作成・削除 |
| [GitHub Rules API 仕様](rules.md) | リポジトリの Ruleset の一覧・取得・作成・更新、名前と ID、対象の条件（`target: tag` を含む）、Bypass、ルール（`pull_request`、`deletion`、`required_status_checks`、`non_fast_forward`、署名、線形履歴、`creation`、`update`、`required_deployments`、`code_scanning`、パターン）、`target` ごとに受け付けるルール型、利用できるリポジトリとプラン、設定画面の項目名（Ruleset の項目、ルールの名前、ルールの追加の設定） |
