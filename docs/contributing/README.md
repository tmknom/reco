# Contributing

## 概要

本ディレクトリでは、reco の開発で従う規約を管理します。

## ドキュメント一覧

| ファイル | 内容 |
|---|---|
| [ドキュメント規約](docs-policy.md) | 文書の責務と正本、識別子、Relationships、変更時の整合性の確認、ユーザーガイドの書き方 |
| [設定ファイルのインターフェイス設計方針](configuration-policy.md) | 設定ファイルのキー名、値、階層を決める基準と、GitHub REST API の名前と異なる現行の名前の由来、設定ファイルの JSON Schema の書き方と配布の方法 |
| [JSON 出力の設計規約](json-output-policy.md) | `--format json` の JSON のフィールドと列挙を設計し、レビューするときの原則と、JSON 出力の JSON Schema の書き方 |
| [テスト戦略](test-strategy.md) | テストの層ごとの保証、守る性質と検出する層の対応、変更の種類ごとに直すテスト、特性テストの場面と golden の運用 |
| [リリースワークフロー設計](release.md) | タグを起点に GitHub Releases と GHCR へ公開するワークフローのジョブ構成、検証、失敗時のやり直し |
