# Spec

## 概要

本ディレクトリでは、reco が満たす要求と、CLI の操作・表示・YAML 設定の外部契約を定める文書と、そこから導いた二つの JSON Schema を管理します。

## ドキュメント一覧

| ファイル | 内容 |
|---|---|
| [要求定義](requirements.md) | 提供する機能、必要な振る舞い、品質、不変条件、適用範囲 |
| [CLI 仕様](cli.md) | コマンド、オプション、認証情報の選択、承認方法（対話承認と自動承認）、出力先、エラーの形、終了コード |
| [表示仕様](output.md) | `plan`・`apply`・`show` の `default` の表示の構造、固定の語、各行が伝える情報、並びと数え方 |
| [JSON 表示仕様](json-output.md) | `--format json` の JSON の構造、`status` と終了コード、設定の識別と値、観測結果、失敗結果、列挙と互換性、秘密情報、`show` の結果、`plan` の結果、語彙 |
| [YAML 設定仕様](configuration.md) | 設定宣言の構造、型、許容値、組み合わせ、管理範囲の解釈、入力検証 |
| [設定ファイルの JSON Schema](../../schema/configuration.schema.json) | YAML 設定仕様のキー、型、許容値を、エディターが補完、説明の表示、誤りの指摘に使える形にしたもの。正本は YAML 設定仕様 |
| [JSON 出力の JSON Schema](../../schema/json-output.schema.json) | JSON 表示仕様の構造を機械が検証できる形にしたもの。正本は JSON 表示仕様 |
