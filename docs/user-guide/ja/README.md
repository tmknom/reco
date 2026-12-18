# reco ユーザーガイド

[English](../en/README.md)

reco は、GitHub リポジトリの設定を YAML で書き、現在の設定との差を示して、承認を得てから変更する CLI です。このガイドは、GitHub の個人アカウントで複数のリポジトリを持ち、リポジトリの設定画面の項目をある程度知っている人に向けて、reco の使い方を説明します。

## 目的から選ぶ

初めて使うときは、次の3つを上から順に読みます。

| 目的 | 読む文書 |
|---|---|
| reco で何ができるか、管理したい設定を扱えるかを知りたい | [Overview](overview.md) |
| reco をインストールしたい | [Installation](installation.md) |
| 一つの設定で reco を試したい | [Getting Started](getting-started.md) |

使いながら、必要な箇所を探す文書は次のとおりです。

| 目的 | 読む文書 |
|---|---|
| 管理したい設定を設定ファイルにどう書くかを知りたい | [Configuration](configuration.md) |
| 設定ファイルに書けるキーと値、GitHub の設定画面の項目との対応を調べたい | [Configuration Reference](configuration-reference.md) |
| コマンドの使い方とオプションを調べたい | [Commands](commands.md) |
| エラーのあとや、`apply` が途中で止まったあと、何をすればよいかを知りたい | [Troubleshooting](troubleshooting.md) |

必要になったときに読む文書は次のとおりです。

| 目的 | 読む文書 |
|---|---|
| GitHub CLI のトークン以外で動かしたい、トークンに要るロールと権限を知りたい | [Authentication](authentication.md) |
| リポジトリを増やす、定期的に確かめる、変えた値を戻す、管理をやめる、スクリプトや CI から実行する方法を知りたい | [Operations](operations.md) |
| reco が設定を変えるときにどう安全を保つかを知りたい | [Safety](safety.md) |
| 取得したアーティファクトが reco のリリース用ワークフローで作られたものかを確かめたい | [Verification](verification.md) |
