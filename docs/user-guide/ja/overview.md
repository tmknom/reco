# Overview

reco（Repository Configurator）は、GitHub リポジトリの設定値を YAML の設定ファイルに書き、GitHub 上の現在の設定との差を示して、利用者の承認を得てから設定を変える CLI です。

## reco が解決する問題

GitHub の機能やセキュリティの設定は変わり続けます。多数のリポジトリを持つと、どのリポジトリでどの設定が有効になっているかを覚えておくことも、設定画面を一つずつ開いて確かめ続けることも難しくなり、直すべき設定を見落としやすくなります。

reco を使うと、個々のリポジトリの設定を覚えていなくても、設定ファイルを読めば各リポジトリで意図した設定値が分かり、`plan` を実行すれば今の設定がそこからずれていないかを確かめられます。

## 基本の流れ

設定ファイルには、管理したいリポジトリと、そのリポジトリで管理したい設定の値だけを書きます。次の例は、一つのリポジトリで、マージ後の head ブランチの自動削除を有効にしたいという設定です。

```yaml
repositories:
  - name: example/project-a
    general:
      delete_branch_on_merge: true
```

設定ファイルを書いてから適用するまでの流れは次のとおりです。

```mermaid
flowchart TB
    W[設定ファイルに設定値を書く] --> P["plan<br>現在の設定との差（変更計画）を見る"]
    P --> A["apply<br>変更計画を見て承認する"]
    A --> U[反映した結果を確かめる]
```

- **`plan`**：設定ファイルと GitHub 上の現在の設定を比べ、変更計画を表示する。GitHub の設定は変えない
- **`apply`**：変更計画を表示して承認を求める。承認されたら設定を変え、設定ファイルのとおりになったことを確かめて結果を示す
- **`show`**：設定ファイルを使わずに、一つのリポジトリの現在の設定を表示する。設定ファイルを書く前に今の値を確かめるときに使う

## 管理できる設定

設定は、次の5つの分野に分けて設定ファイルに書きます。書いた設定だけを reco が管理するので、一つの設定から始めて、少しずつ増やせます。

| 分野 | 設定ファイルのキー | 管理できる設定 |
|---|---|---|
| 一般設定 | `general` | リポジトリの説明と Topics、Issues や Wiki などの機能、マージの方法とコミットメッセージ、マージ後のブランチの削除、デフォルトブランチ |
| GitHub Actions | `actions` | 実行を許可する Actions、`GITHUB_TOKEN` のデフォルト権限、Fork からの Pull Request のワークフロー、Artifact と Log の保持日数、Repository Variables |
| Environment | `environments` | Environment の作成と削除、デプロイできるブランチとタグ、担当者の承認と待機時間、Environment Variables |
| セキュリティ | `security` | Dependabot、Secret scanning と push protection、Private vulnerability reporting、CodeQL の Default setup |
| Ruleset | `rulesets` | ブランチかタグを保護する Ruleset と、そのルール |

`security` のうち Dependabot のほかの設定と、`rulesets` は、公開リポジトリだけで管理できます。アーカイブ済みのリポジトリは管理できません。

すべての設定と、GitHub の設定画面の項目との対応は、[Configuration Reference](configuration-reference.md) にあります。

## 始め方

1. [Installation](installation.md) に従って、reco をインストールする
2. [Getting Started](getting-started.md) に従って、一つの設定で reco を試す
3. [Configuration](configuration.md) から、管理したい設定の書き方を探す

## References

- [YAML 設定仕様](../../spec/configuration.md)：設定ファイルのキーと、受け付ける値（3章〜13章）
- [CLI 仕様](../../spec/cli.md)：アーカイブ済みのリポジトリでエラー終了すること（2.3節）
