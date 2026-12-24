# Contributing

## 概要

本ディレクトリでは、reco の開発で従う規約を管理します。

## ドキュメント一覧

| ファイル | 内容 |
|---|---|
| [ドキュメント規約](docs-policy.md) | 文書の分け方と依存の向き、識別子、Relationships、変更時の整合性の確認、規約自体を変える基準 |
| [ユーザーガイドの執筆規約](user-guide-policy.md) | ユーザーガイドとリポジトリ直下の README の読者、正本との関係、書き方、構成 |
| [llms.txt の執筆規約](llms-txt-policy.md) | `llms.txt` の読者と目的、エントリの書き方、`llms.txt` を変える契機 |
| [設定ファイルのインターフェイス設計方針](configuration-policy.md) | 設定ファイルのキー名、値、階層を決める基準と、GitHub REST API の名前と異なる現行の名前の由来、設定ファイルの JSON Schema の書き方と配布の方法 |
| [JSON 出力の設計規約](json-output-policy.md) | `--format json` の JSON のフィールドと列挙を設計し、レビューするときの原則と、JSON 出力の JSON Schema の書き方 |
| [テスト戦略](test-strategy.md) | 自動テストの種別、期待値の出どころと守る性質を検出するテストの対応、変更の種類ごとに書くテスト、受け入れテストの合否と範囲、特性テストの場面と golden の運用、カバレッジの規則 |
| [GitHub のテストダブルの仕様](github-test-doubles.md) | テストが GitHub REST API の代わりに使うテストダブルの役割と使い分け、本物への忠実性の規則、フェイクの振る舞いと本物と違う点 |
| [リリースワークフロー設計](release.md) | タグを起点に GitHub Releases と GHCR へ公開するワークフローのジョブ構成、検証、失敗時のやり直し |
