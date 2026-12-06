# GitHub リポジトリ API 仕様

本ドキュメントは、GitHub REST API の「REST API endpoints for repositories」のうち、reco が利用するリポジトリの取得・更新エンドポイントの外部契約を整理します。対象は、リポジトリの名前と ID、必要な権限、HTTP 応答、リポジトリの一般設定のフィールド、デフォルトブランチとアーカイブ状態、Topics の取得・置き換えと、同じページにあるセキュリティ設定（`security_and_analysis`、Dependabot alerts、Dependabot security updates、Private vulnerability reporting）の取得・更新です。すべてのエンドポイントに共通する仕様は [GitHub REST API 共通仕様](rest-api.md) が扱います。記述の前提（根拠とする API バージョン、注釈の意味）は [Research](README.md) に従います。

## 1. 必要な権限と HTTP 応答

| メソッド・パス | 用途 | OAuth app・classic の scope | Fine-grained token permissions |
|---|---|---|---|
| `GET /repos/{owner}/{repo}` | リポジトリと一般設定の取得 | 記載なし | Metadata: read（マージ関連設定には追加の権限が必要。1.1 を参照） |
| `PATCH /repos/{owner}/{repo}` | 一般設定とセキュリティ設定（`security_and_analysis`）の更新 | 記載なし | Administration: write |
| `GET /repos/{owner}/{repo}/topics` | Topics の取得 | 記載なし | Metadata: read |
| `PUT /repos/{owner}/{repo}/topics` | Topics の全件の置き換え | 記載なし | Administration: write |
| `GET /repos/{owner}/{repo}/vulnerability-alerts` | Dependabot alerts の状態の取得 | 記載なし | Administration: read |
| `PUT` / `DELETE /repos/{owner}/{repo}/vulnerability-alerts` | Dependabot alerts の有効化・無効化 | 記載なし | Administration: write |
| `GET /repos/{owner}/{repo}/automated-security-fixes` | Dependabot security updates の状態の取得 | 記載なし | Administration: read |
| `PUT` / `DELETE /repos/{owner}/{repo}/automated-security-fixes` | Dependabot security updates の有効化・無効化 | 記載なし | Administration: write |
| `GET /repos/{owner}/{repo}/private-vulnerability-reporting` | Private vulnerability reporting の状態の取得 | 記載なし | Metadata: read |
| `PUT` / `DELETE /repos/{owner}/{repo}/private-vulnerability-reporting` | Private vulnerability reporting の有効化・無効化 | 記載なし | Administration: write |

| メソッド・パス | 正常応答 | ドキュメントに記載されたその他の応答 |
|---|---|---|
| `GET /repos/{owner}/{repo}` | `200` | `301` Moved permanently、`403` Forbidden、`404` Resource not found |
| `PATCH /repos/{owner}/{repo}` | `200` | `307` Temporary Redirect、`403` Forbidden、`404` Resource not found、`422` Validation failed, or the endpoint has been spammed |
| `GET .../topics` | `200` | `404` Resource not found |
| `PUT .../topics` | `200` | `404` Resource not found、`422` Validation failed, or the endpoint has been spammed |
| `GET .../vulnerability-alerts` | `204`（有効） | `404`（無効） |
| `PUT` / `DELETE .../vulnerability-alerts` | `204` | なし |
| `GET .../automated-security-fixes` | `200`（有効） | `404`（無効） |
| `PUT` / `DELETE .../automated-security-fixes` | `204` | なし |
| `GET .../private-vulnerability-reporting` | `200` | `422` Bad Request |
| `PUT` / `DELETE .../private-vulnerability-reporting` | `204` | `422` Bad Request |

セキュリティ設定のエンドポイントの説明は、Dependabot alerts と Dependabot security updates の取得・更新、Private vulnerability reporting の更新について、認証したユーザーがリポジトリの admin（取得では admin read）のアクセスを持つ必要があると記載しています。Private vulnerability reporting の取得には、この記載がありません。

`301` と `307` がどのような条件で返るかは、エンドポイントのドキュメントに記載がありません。どちらの応答本文も、スキーマは `message`、`documentation_url`、`url`、`status`（いずれも文字列）を持つ Basic Error です。名前変更後に観測した応答は 2章に示します。

> [!NOTE]
> 次は、reco の開発者が `repo` scope を持つトークンで実際の動作を確認した事項です。
>
> - 応答ヘッダー `X-Accepted-OAuth-Scopes` は、`GET /repos/{owner}/{repo}` では `repo`、`PATCH /repos/{owner}/{repo}` では空の値だった。`PATCH` に必要な scope は、このヘッダーからは特定できない

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#get-a-repository) | External Document |
| `grounding` | [Update a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#update-a-repository) | External Document |
| `grounding` | [Get all repository topics](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#get-all-repository-topics) | External Document |
| `grounding` | [Replace all repository topics](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#replace-all-repository-topics) | External Document |
| `grounding` | [Permissions required for fine-grained personal access tokens: Repository permissions for Metadata](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens?apiVersion=2026-03-10#repository-permissions-for-metadata) | External Document |
| `grounding` | [Permissions required for fine-grained personal access tokens: Repository permissions for Administration](https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens?apiVersion=2026-03-10#repository-permissions-for-administration) | External Document |
| `grounding` | [Check if vulnerability alerts are enabled for a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#check-if-vulnerability-alerts-are-enabled-for-a-repository) | External Document |
| `grounding` | [Check if Dependabot security updates are enabled for a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#check-if-dependabot-security-updates-are-enabled-for-a-repository) | External Document |
| `grounding` | [Check if private vulnerability reporting is enabled for a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#check-if-private-vulnerability-reporting-is-enabled-for-a-repository) | External Document |

### 1.1 マージ関連設定の取得条件

`GET /repos/{owner}/{repo}` のドキュメントは、「マージ関連設定を見るには `contents:read` と `contents:write` の権限が必要」と記載しています。この記載は fine-grained personal access token の permissions の表記で書かれており、1章の表が Metadata: read だけを挙げることとも一致しません。OAuth app のトークンと personal access token (classic) で、scope とトークン所有者のロールのどの組み合わせがこの条件にあたるかは記載がありません。また、どのフィールドがマージ関連設定にあたるかと、条件を満たさないときにそのフィールドがどう返るかも記載がありません。

> [!NOTE]
> 次は、reco の開発者が `gh auth token` のトークン（scope は `admin:public_key`、`gist`、`read:org`、`repo`）で実際の動作を確認した事項です。
>
> - トークン所有者が Admin ロールを持つ個人アカウント所有のリポジトリでは、`allow_auto_merge`、`delete_branch_on_merge`、`allow_squash_merge`、`allow_merge_commit`、`allow_rebase_merge`、`allow_update_branch` が値とともに返る（後の4つは公開・非公開の両方で確認）
> - トークン所有者が Write 以上のロールを持たない第三者の公開リポジトリ（応答の `permissions` は `pull` だけが `true`）では、`allow_auto_merge`、`delete_branch_on_merge`、`allow_merge_commit`、`allow_rebase_merge`、`allow_squash_merge`、`allow_update_branch`、`merge_commit_message`、`merge_commit_title`、`squash_merge_commit_message`、`squash_merge_commit_title` の各フィールドが応答から欠け、`false` などの値では返らない。応答は `200` で、`id` は返る
> - Admin ロールのリポジトリでは、マージメッセージの4フィールドも値とともに返る（公開・非公開）
> - `has_issues`、`has_projects`、`has_wiki`、`web_commit_signoff_required` は、マージ関連設定に当たらず、Admin ロールの公開・非公開リポジトリでも、上の第三者の公開リポジトリでも値とともに返る
> - `description`、`homepage`、`topics`、`is_template`、`has_pull_requests`、`pull_request_creation_policy` も、Admin ロールの公開・非公開リポジトリと、第三者の公開リポジトリ（`cli/cli`）で値とともに返る
> - Write・Maintain ロールでの応答は確認していない

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#get-a-repository) | External Document |

## 2. リポジトリの名前と ID

パスの `{owner}` と `{repo}` は名前による指定であり、名前はリポジトリの名前変更や移転で変わります。GitHub は名前変更後も、旧名に対する Web 上の情報と Git の操作を新しい名前へリダイレクトします。ただし、旧名で新しいリポジトリを作るとこのリダイレクトは機能しなくなり、API へのリクエストがリダイレクトされるかは名前変更のドキュメントに記載がありません。`GET /repos/{owner}/{repo}` の応答の `id` について、スキーマには型（int64）以外の説明がありません。

リポジトリ ID の性質は、GitHub Actions の OpenID Connect (OIDC) のドキュメントに記載があります。OIDC トークンの `repository_id` クレームは、リポジトリの名前変更などのあいだで変わらない、システムが生成する識別子とされています。また、名前だけで作る subject クレームは、名前が再利用されると別の所有者が同じ値を作れるため、所有者 ID とリポジトリ ID を含む subject クレームを導入したと記載されています。REST API の `id` と OIDC の `repository_id` が同じ値であることは、記載がありません。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です。
>
> - ID の安定性：リポジトリの名前変更の前後で `GET /repos/{owner}/{repo}` の `id` は変わらず、`GET /repositories/{id}` は同じリポジトリを返す。移転の前後と、旧名で新しいリポジトリを作った場合の `id` は確認していない
> - 旧名へのリダイレクト：名前変更後の旧名で要求すると、`GET /repos/{owner}/{repo}` と `GET /repos/{owner}/{repo}/actions/permissions` に `301`、`PATCH /repos/{owner}/{repo}` に `307` が返る。いずれも `Location` は `https://api.github.com/repositories/{id}` にエンドポイントの残りのパスを続けた URL で、名前ではなくリポジトリ ID を指す。`307` が返った `PATCH` の本文の値は、リポジトリに反映されていなかった。移転や名前の再利用のあとの応答は確認していない
> - リダイレクト応答の本文：`301` と `307` のどちらも、`message` は `Moved Permanently`、`url` は `Location` と同じ URL、`documentation_url` はリダイレクトへの追従を説明するページだった
> - 名前を元に戻した場合：名前変更のあと元の名前へ戻すと、元の名前への `GET /repos/{owner}/{repo}` はリダイレクトされず `200` を返し、`id` も名前変更前と同じだった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#get-a-repository) | External Document |
| `grounding` | [Renaming a repository](https://docs.github.com/en/repositories/creating-and-managing-repositories/renaming-a-repository) | External Document |
| `grounding` | [OpenID Connect reference](https://docs.github.com/en/actions/reference/security/oidc) | External Document |

## 3. `GET /repos/{owner}/{repo}`

- 用途：リポジトリの情報と一般設定の取得
- 主な応答フィールド：`id`（整数、必須）、`name`（文字列、必須）、`full_name`（文字列、必須）、`owner`（必須）、`updated_at`（日時の文字列、必須）、`delete_branch_on_merge`（boolean、必須ではない）、`allow_auto_merge`（boolean、必須ではない）、`allow_squash_merge`、`allow_merge_commit`、`allow_rebase_merge`、`allow_update_branch`（いずれも boolean、必須ではない）、`squash_merge_commit_title`、`squash_merge_commit_message`、`merge_commit_title`、`merge_commit_message`（いずれも列挙値の文字列、必須ではない。値は4章）、`has_issues`、`has_projects`、`has_wiki`（いずれも boolean、必須）、`web_commit_signoff_required`（boolean、必須ではない）、`description`、`homepage`（いずれも文字列で `null` を許す、必須。`homepage` は `format: uri`）、`topics`（文字列の配列、必須ではない）、`is_template`、`has_pull_requests`（いずれも boolean、必須ではない）、`pull_request_creation_policy`（`all` か `collaborators_only` の文字列、必須ではない）、`default_branch`（文字列、必須）、`archived`（boolean、必須）、`private`（boolean、必須）、`visibility`（文字列、必須ではない）、`permissions`（オブジェクト、必須ではない。中の `admin`、`push`、`pull` は boolean で必須）

`permissions` の各値が、認証したユーザーのリポジトリでのロールを表すのか、トークンに与えた権限を表すのかは、スキーマに記載がありません。

`updated_at` がどの変更で更新されるかは、スキーマに記載がありません。

リポジトリの公開範囲は、作成時に公開（public）か非公開（private）から選びます。内部（internal）の公開範囲を持てるのは、GitHub Enterprise Cloud を使い、Enterprise アカウントが所有する Organization のリポジトリだけです。個人アカウント所有のリポジトリは公開か非公開のどちらかで、`private` の真偽で区別できます。

> [!NOTE]
> 次は、reco の開発者が実際の動作で確認した事項です。
>
> - `updated_at` と一般設定の変更：`PATCH /repos/{owner}/{repo}` で `allow_auto_merge` や `delete_branch_on_merge` を変更しても `updated_at` は変わらず、名前を変更すると変わった。`description`、`homepage`、`is_template`、`has_issues`、`has_wiki` の変更と、Topics の置き換え（9章）でも変わった。マージ方式、マージメッセージ、`allow_update_branch`、`has_projects`、`web_commit_signoff_required`、`has_pull_requests`、`pull_request_creation_policy`、`security_and_analysis`、`default_branch` の変更では変わらなかった。`archived` の変更では変わった
> - `private` と `visibility`：トークン所有者が Admin ロールを持つ個人アカウント所有の非公開リポジトリでは `private: true` と `visibility: "private"`、公開リポジトリでは `private: false` と `visibility: "public"` が返った。トークン所有者が Write 以上のロールを持たない第三者の公開リポジトリ（1.1節でマージ関連のフィールドが欠けたもの）でも、`private: false` は欠けずに返った
> - `permissions.admin`：トークン所有者が Admin ロールを持つ公開・非公開のリポジトリでは `true`、第三者の公開リポジトリでは `false` が返った
> - internal のリポジトリの応答は確認していない

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#get-a-repository) | External Document |
| `grounding` | [About repositories: About repository visibility](https://docs.github.com/en/repositories/creating-and-managing-repositories/about-repositories#about-repository-visibility) | External Document |

## 4. `PATCH /repos/{owner}/{repo}`

- 用途：リポジトリの一般設定の更新

| 本文フィールド | 型 | 指定条件 | ドキュメント上の既定値 |
|---|---|---|---|
| `delete_branch_on_merge` | boolean | 任意 | `false` |
| `allow_auto_merge` | boolean | 任意 | `false` |
| `allow_squash_merge` | boolean | 任意 | `true` |
| `allow_merge_commit` | boolean | 任意 | `true` |
| `allow_rebase_merge` | boolean | 任意 | `true` |
| `allow_update_branch` | boolean | 任意 | `false` |
| `squash_merge_commit_title` | string（`PR_TITLE`、`COMMIT_OR_PR_TITLE`） | `squash_merge_commit_message` を指定するときは必須 | 記載なし |
| `squash_merge_commit_message` | string（`PR_BODY`、`COMMIT_MESSAGES`、`BLANK`） | 任意 | 記載なし |
| `merge_commit_title` | string（`PR_TITLE`、`MERGE_MESSAGE`） | `merge_commit_message` を指定するときは必須 | 記載なし |
| `merge_commit_message` | string（`PR_BODY`、`PR_TITLE`、`BLANK`） | 任意 | 記載なし |
| `has_issues` | boolean | 任意 | `true` |
| `has_projects` | boolean | 任意 | `true` |
| `has_wiki` | boolean | 任意 | `true` |
| `web_commit_signoff_required` | boolean | 任意 | `false` |
| `description` | string | 任意 | 記載なし |
| `homepage` | string | 任意 | 記載なし |
| `is_template` | boolean | 任意 | `false` |
| `has_pull_requests` | boolean | 任意 | `true` |
| `pull_request_creation_policy` | string（`all`、`collaborators_only`） | 任意 | 記載なし |
| `default_branch` | string | 任意 | 記載なし |
| `archived` | boolean | 任意 | `false` |

`delete_branch_on_merge` は Pull Request のマージ時に head ブランチを自動で削除するか、`allow_auto_merge` は Pull Request の自動マージを許可するかの設定です。リポジトリ設定のドキュメントは、同じ二つの機能を、設定画面の「General」ページの「Pull Requests」の欄にある「Automatically delete head branches」と「Allow auto-merge」という項目で設定できると記載しています。たとえば、`allow_auto_merge` だけを指定するリクエスト本文は次のとおりです。

```json
{
  "allow_auto_merge": true
}
```

Pull Request の自動マージは、GitHub Free と GitHub Free for organizations では公開リポジトリだけで、GitHub Pro・GitHub Team・GitHub Enterprise Cloud・GitHub Enterprise Server では公開・非公開の両方のリポジトリで利用できると記載されています。この記載は GitHub Enterprise Server 版のドキュメントにあり、GitHub.com 版の同じページには見当たりません。利用できないリポジトリで `allow_auto_merge` を送ったときの応答は記載がありません。

`allow_squash_merge`、`allow_merge_commit`、`allow_rebase_merge` は、Pull Request を squash merge、merge commit、rebase merge でマージすることを許可するかの設定です。リポジトリ設定のドキュメントは、同じ機能を「Pull Requests」の欄の「Allow squash merging」「Allow merge commits」「Allow rebase merging」という項目で設定できると記載しています。`allow_update_branch` は、マージの前に最新であることを求められていなくても、base ブランチより遅れた head ブランチを常に更新できるようにするかの設定です。ドキュメントは、同じ機能を「Pull Requests」の欄の「Always suggest updating pull request branches」という項目で設定できると記載しています。3つのマージ方式をすべて `false` にする要求の応答と、マージ方式の無効化がマージメッセージの設定（`squash_merge_commit_title` など）に及ぼす影響は、記載がありません。

`squash_merge_commit_title` と `squash_merge_commit_message` は、squash merge のコミットメッセージの既定のタイトルと本文です。`PR_TITLE` は Pull Request のタイトル、`COMMIT_OR_PR_TITLE` はコミットが1つならそのコミットのタイトル、2つ以上なら Pull Request のタイトル、`PR_BODY` は Pull Request の本文、`COMMIT_MESSAGES` はブランチのコミットメッセージ、`BLANK` は空の本文を既定にします。`merge_commit_title` と `merge_commit_message` は、merge commit の既定のタイトルと本文で、`MERGE_MESSAGE` は従来のタイトル（`Merge pull request #123 from branch-name` など）、`PR_TITLE` は Pull Request のタイトルを既定にします。設定画面では、「Allow squash merging」と「Allow merge commits」の下の選択肢で既定のメッセージの形を選び、squash merge には既定のメッセージ、Pull Request のタイトルだけ、Pull Request のタイトルとコミットの詳細、Pull Request のタイトルと本文の4つ、merge commit には既定のメッセージ、Pull Request のタイトルだけ、Pull Request のタイトルと本文の3つがあると記載されています。タイトルと本文のどの組み合わせを受け付けるか、対応するマージ方式が無効のときに更新できるかは、記載がありません。

`has_issues`、`has_projects`、`has_wiki` は、リポジトリの Issues、Projects、Wiki を有効にするかの設定です。設定画面では「Features」の欄の「Issues」「Projects」「Wikis」で設定します。ドキュメントは、Issues を無効にしたあと再び有効にすると以前の Issue を利用できること、Wiki を無効にすると内容は隠れるが消えず、再び有効にすると以前のページが戻ることを記載しています。Projects を無効にしたときの扱いは記載がありません。Wiki は、GitHub Free と GitHub Free for organizations では公開リポジトリだけで、GitHub Pro・GitHub Team・GitHub Enterprise Cloud・GitHub Enterprise Server では公開・非公開の両方のリポジトリで利用できると記載されています。利用できないリポジトリで `has_wiki: true` を送ったときの応答は記載がありません。

`web_commit_signoff_required` は、GitHub の Web 画面からのコミットに、作成者のサインオフを自動で付けることを求めるかの設定です。設定画面では「Commits」の欄の「Require contributors to sign off on web-based commits」で設定します。ドキュメントは、この設定が Web 画面からのコミットだけに適用され、コミットのサインオフはコミットの署名とは別のものだと記載しています。

`description` はリポジトリの短い説明、`homepage` はリポジトリについての情報がある URL です。取得の応答ではどちらも `null` を許しますが（3章）、更新で `null` を送れるか、空文字列と `null` が区別して保存されるか、長さと使える文字の制限は記載がありません。`homepage` が URL であることを検証するかも記載がありません。Topics の手順のページは、リポジトリのページの「About」の右の歯車（「Edit repository metadata」）を押して Topics を編集すると記載しています（9章）。説明と Homepage を同じ画面で編集するかと、その欄の名前は、公式資料に記載がありません。

`is_template` は、リポジトリをテンプレートリポジトリとして利用できるようにするかの設定です。テンプレートリポジトリの作成のページは、テンプレートにすると、リポジトリにアクセスできる人は誰でも、デフォルトブランチと同じディレクトリ構成とファイルを持つ新しいリポジトリを生成できると記載しています。設定画面では、リポジトリの「Settings」の「Template repository」を選んで設定します。同じページは、テンプレートリポジトリは Git LFS に格納したファイルを含められないと記載していますが、そうしたファイルがあるリポジトリに `is_template: true` を送ったときの応答は記載がありません。

`has_pull_requests` は Pull Request を有効にするか、`pull_request_creation_policy` は Pull Request を作成できる人を全員（`all`）にするか共同作業者だけ（`collaborators_only`）にするかの設定です。設定画面では、「Features」の欄の「Pull requests」を外すと無効になり、「Pull requests」の下で「Collaborators only」を選ぶと作成を共同作業者に限ります。共同作業者は、個人アカウント所有のリポジトリでは招待された人、Organization 所有のリポジトリでは write、maintain、admin のロールを持つ人と記載されています。Changelog は、無効のあいだは Pull Request のタブが表示されず、既存の Pull Request を見ることも新しく作ることもできなくなると記載し、手順のページは、有効に戻すと以前の Pull Request を利用できると記載しています。同じ Changelog は、二つの設定がすべての公開・非公開リポジトリで利用できると記載しています。Pull Request が無効のあいだに作成制限を更新できるかと、二つを一つの要求で送ったときの扱いは記載がありません。Issues の作成を共同作業者に限る設定画面の選択肢も Changelog に記載がありますが、`PATCH /repos/{owner}/{repo}` の本文にも OpenAPI 記述にも対応するフィールドはありません。

本文フィールドは、マージメッセージのタイトルの条件を除いて任意ですが、省略したフィールドの既存値が保持されるかは記載がありません。上の表の既定値が省略時に適用される値なのかも記載がありません。`200` の応答はリポジトリの表現を返しますが、それが更新後の状態を反映しているかは記載がありません。条件付きリクエストに対応する旨の記載もありません。

> [!NOTE]
> 次は、reco の開発者が `Content-Type: application/json` の本文で送り、実際の動作で確認した事項です。
>
> - 省略したフィールドの保持：`allow_auto_merge` だけを送ると、`allow_auto_merge` だけが変わり、`delete_branch_on_merge` を含む他のトップレベルのフィールドは変わらない（公開リポジトリで確認）。`delete_branch_on_merge` だけを送った場合も同様である（非公開リポジトリで確認）
> - `200` の応答本文：`id`、`allow_auto_merge`、`delete_branch_on_merge` を含み、これらの値は直後の `GET` と一致する。ただし本文全体は `GET` の応答と同じではなく、ネストしたオブジェクトの有無（`security_and_analysis`、`template_repository`）が異なる。`security_and_analysis` は、`GET` が返さない非公開リポジトリでも `PATCH` の応答本文には含まれた（5章）
> - 反映されない更新：GitHub Free のアカウントが所有する非公開リポジトリでは、`allow_auto_merge` だけを送ると `200` が返るが、値は変わらない。応答本文と直後の `GET` は更新前の値を示す。同じリポジトリで `delete_branch_on_merge` は変更できる。自動マージを利用できない条件（上記）に当たるリポジトリで起きたが、ほかの条件で起きないかは確認していない

> [!NOTE]
> 次は、reco の開発者が、トークン所有者が Admin ロールを持つ個人アカウント所有の公開・非公開リポジトリ（GitHub Free）で、実際の動作を確認した事項です。
>
> - 4項目の保持と反映：`allow_squash_merge`、`allow_merge_commit`、`allow_rebase_merge`、`allow_update_branch` のどれか一つだけを `true` か `false` で送ると、`200` が返り、直後の `GET` は送った値を返す。ほかのマージ関連の9フィールド（1.1節）は変わらない（公開・非公開）
> - `200` の応答本文：マージ関連の10フィールドを含み、値は直後の `GET` と一致する（公開・非公開）
> - 3つのマージ方式をすべて無効にする要求：2方式を無効にしたあと、残る1方式に `false` を送ると `422` が返り、値は変わらない（公開・非公開）。1方式を無効にしたあと、残る2方式に `false` を一つの要求で送っても同じ `422` が返り、2つとも変わらない（公開・非公開）。3方式に `false` を一つの要求で送っても同じ `422` が返り、3つとも変わらない（公開）。本文は次のとおりで、`field` は送ったフィールドにかかわらず `merge_commit_allowed` だった
>
>     ```json
>     {"message":"Validation Failed","errors":[{"message":"Sorry, you need to allow at least one merge strategy. (no_merge_method)","resource":"Repository","field":"merge_commit_allowed","code":"invalid"}],"documentation_url":"https://docs.github.com/rest/repos/repos#update-a-repository","status":"422"}
>     ```
>
> - 有効な方式の入れ替え：`allow_merge_commit` だけが有効のとき、`allow_merge_commit: false` と `allow_squash_merge: true` を一つの要求で送ると、`200` が返り、両方が反映される（公開）。3方式がすべて有効のとき、`allow_squash_merge: false`、`allow_merge_commit: true`、`allow_rebase_merge: false` を一つの要求で送ると、`200` が返り、3つとも反映され、ほかのマージ関連のフィールドは変わらない（非公開）
> - マージメッセージの設定への影響：squash merge と merge commit をそれぞれ無効にして有効に戻しても、`squash_merge_commit_title`、`squash_merge_commit_message`、`merge_commit_title`、`merge_commit_message` は変わらない。無効のあいだも `GET` は値を返す（公開・非公開）
> - `allow_auto_merge` と `delete_branch_on_merge`：上のどの要求でも変わらない（公開・非公開）
> - `use_squash_pr_title_as_default`：`GET` の応答にも `PATCH` の応答本文にも含まれない
> - Organization 所有のリポジトリと、Rulesets や Branch protection がマージ方式を求めるリポジトリでの応答は確認していない

> [!NOTE]
> 次は、reco の開発者が、トークン所有者が Admin ロールを持つ個人アカウント所有のリポジトリ（GitHub Free）で、実際の動作を確認した事項です。マージメッセージの設定は公開リポジトリで、リポジトリの機能と `web_commit_signoff_required` は公開・非公開の両方で確かめました。
>
> - タイトルと本文の組み合わせ：タイトルと本文を一つの要求で送ると、squash merge は (`PR_TITLE`, `PR_BODY`)、(`PR_TITLE`, `BLANK`)、(`PR_TITLE`, `COMMIT_MESSAGES`)、(`COMMIT_OR_PR_TITLE`, `COMMIT_MESSAGES`) の4つ、merge commit は (`PR_TITLE`, `PR_BODY`)、(`PR_TITLE`, `BLANK`)、(`MERGE_MESSAGE`, `PR_TITLE`) の3つだけを受け付け、`200` で反映する。ほかの組み合わせ（squash merge の2つ、merge commit の3つ）は `422` で、タイトルも本文も変わらない。`errors[0].message` は受け付ける組み合わせを列挙し、末尾の括弧の識別子は squash merge が `invalid_squash_commit_setting_combo`、merge commit が `invalid_merge_commit_setting_combo` で、`field` は `merge_commit_allowed` だった
>
>     ```json
>     {"message":"Validation Failed","errors":[{"message":"Sorry, invalid setting combination. The following are valid combinations for the merge commit title and message: PR_TITLE and PR_BODY, PR_TITLE and BLANK, MERGE_MESSAGE and PR_TITLE. (invalid_merge_commit_setting_combo)","resource":"Repository","field":"merge_commit_allowed","code":"invalid"}],"documentation_url":"https://docs.github.com/rest/repos/repos#update-a-repository","status":"422"}
>     ```
>
> - 片方だけを送る要求：merge commit では、タイトルだけ、本文だけのどちらの要求も、保存されている値と同じ値を送っても、保存されているもう一方と受け付ける組み合わせになる値を送っても、`422`（`invalid_merge_commit_setting_combo`）だった。squash merge では、タイトルだけの要求は、保存されている本文との組み合わせが受け付けるものなら `200` で反映され、そうでなければ `422` だった。本文だけの要求は、`COMMIT_MESSAGES` だけが `200` で、保存されているタイトルとの組み合わせが受け付けるものでも `PR_BODY` と `BLANK` は `422` だった。どの場合も、`200` の要求は送らなかった側の値を変えなかった
> - ほかの設定の保持：squash merge のタイトルと本文を送る要求は merge commit のタイトルと本文を変えず、逆も同じだった。どちらも、マージ方式の3項目、`allow_auto_merge`、`delete_branch_on_merge`、`allow_update_branch`、リポジトリの機能と `web_commit_signoff_required` を変えなかった。マージメッセージの4フィールドを一つの要求で送っても、`200` で4つとも反映された
> - マージ方式が無効のとき：squash merge が無効のあいだ、`GET` は squash merge のタイトルと本文を値とともに返すが、それらを送る要求は、受け付ける組み合わせでも `422`（`Sorry, you need to allow the squash merge strategy in order to set the default squash commit message title or message. (no_squash_merge_strategy)`）で、値は変わらない。merge commit が無効のときも同じで、`errors[0].message` は `Sorry, you need to allow the merge commit strategy in order to set the default merge commit message title and message. (no_merge_strategy)` だった。どちらも、無効にして有効に戻したあと、タイトルと本文は無効にする前の値だった
> - マージ方式の変更と同じ要求：無効のマージ方式を `true` にするフィールドと、その方式のタイトルと本文を一つの要求で送ると、`200` で3つとも反映された。有効のマージ方式を `false` にするフィールドと、その方式のタイトルと本文を一つの要求で送ると、`no_squash_merge_strategy` の `422` で、マージ方式も含めて何も変わらなかった（squash merge で確認）。GitHub は、要求を反映したあとの状態で検証していると見られる
> - リポジトリの機能と `web_commit_signoff_required`：`has_issues`、`has_projects`、`has_wiki`、`web_commit_signoff_required` のどれか一つだけを `true` か `false` で送ると、`200` が返り、直後の `GET` は送った値を返した。ほかの3つと、マージ関連の10フィールドは変わらなかった（公開・非公開。非公開の `has_wiki` は次の項目）。公開リポジトリで、`secret_scanning` を `enabled`、`secret_scanning_push_protection` を `disabled` にした状態で、4つを一つずつ送る要求は、どちらの値も変えなかった
> - リポジトリの機能と `web_commit_signoff_required` の保持：公開リポジトリで、4つを既定値と逆の値（`has_issues`、`has_projects`、`has_wiki` を `false`、`web_commit_signoff_required` を `true`）にしたあと、マージ方式の3項目と `allow_update_branch` のそれぞれ一つだけ、`allow_squash_merge` と `allow_merge_commit` を一つの要求で、`allow_auto_merge` だけ、`delete_branch_on_merge` だけ、squash merge のタイトルと本文だけ、`security_and_analysis` の `secret_scanning.status` だけ、`secret_scanning_push_protection.status` だけを送る要求は、どれも4つを変えなかった
> - 非公開リポジトリの `has_wiki`：GitHub Free のアカウントが所有する非公開リポジトリで `has_wiki: true` だけを送ると、`200` が返るが、値は `false` のまま変わらない。応答本文と直後の `GET` も `false` を示す。`allow_auto_merge`（上の注釈）と同じ動作である
> - Issues の無効化：`has_issues: false` のあいだ、`GET /repos/{owner}/{repo}/issues/{issue_number}` は `410`（`Issues are disabled for this repo`）を返した。`true` に戻すと、無効にする前の Issue（公開リポジトリで確認用に作ったもの、非公開リポジトリの既存のもの）が同じ状態とタイトルで返った
> - `200` の応答本文：上のどの `200` の本文も、マージメッセージの4フィールド、リポジトリの機能と `web_commit_signoff_required`、マージ方式の3項目を含み、値は直後の `GET` と一致した。`delete_branch_on_merge` だけ（公開・非公開）、`allow_auto_merge` だけ（公開）、`security_and_analysis.secret_scanning.status` だけ（公開）を、保存されている値と同じ値で送った要求の `200` の本文も、マージメッセージの4フィールド、リポジトリの機能と `web_commit_signoff_required` を含んだ
> - Wiki のページと Projects の内容が、無効にして有効に戻したあとに残るかは確認していない。ページのない Wiki の Git リポジトリは `404` で、確認用のページを作れなかった。トークンに `read:project` の scope がなく、リポジトリに関連付けた Project を読めなかった

> [!NOTE]
> 次は、reco の開発者が、トークン所有者が Admin ロールを持つ個人アカウント所有のリポジトリ（GitHub Free）で、マージメッセージの2フィールド、マージ方式、ほかの General の設定を別々の要求で送り、実際の動作で確認した事項です。
>
> - 非公開リポジトリのマージメッセージ：merge commit のタイトルと本文の2フィールドだけを送る要求は `200` で、直後の `GET` は送った値を返し、マージ方式の3項目と squash merge のタイトルと本文は変わらなかった。元の値に戻す要求も同じだった
> - 無効にする前の更新：squash merge が有効のあいだにタイトルと本文の2フィールドを送り、続く別の要求で `allow_squash_merge: false` を送ると、どちらも `200` で、直後の `GET` は squash merge が無効で、タイトルと本文は送った値だった（公開）。merge commit のタイトルと本文と `allow_merge_commit: false` でも同じだった（非公開）
> - 有効にしたあとの更新：squash merge が無効のあいだに `allow_squash_merge: true` を送り、続く別の要求でタイトルと本文の2フィールドを送ると、どちらも `200` で反映された（公開）。`allow_merge_commit: true` と merge commit のタイトルと本文でも同じだった（非公開）
> - 続けて送る要求：変える設定の異なる要求を約1秒の間隔で5つから7つ続けて送っても（General の単独の設定、マージ方式、マージメッセージ、リポジトリの機能、`web_commit_signoff_required` を含む）、どの要求の直後の `GET` も送った値を返し、後の `GET` が先の要求の前の値に戻ることはなかった（公開・非公開）

> [!NOTE]
> 次は、reco の開発者が、トークン所有者が Admin ロールを持つ個人アカウント所有のリポジトリ（GitHub Free）で、`description`、`homepage`、`is_template`、`has_pull_requests`、`pull_request_creation_policy` を送り、実際の動作で確認した事項です。特に断らないものは公開リポジトリで確かめました。
>
> - 空の値：`description` は、`""` を送っても `null` を送っても `null` で保存され、応答本文と直後の `GET` は `null` を返した。`homepage` は、`""` を送ると `""`、`null` を送ると `null` で保存され、二つを区別した（公開・非公開）。`homepage` が `""` のときと `null` のときで、ログインせずに見たリポジトリのページ（キャッシュを避けて取得したもの）は同じ内容で、Website の行はなかった。設定画面で欄を空にしたときにどちらが保存されるかは確かめていない
> - `description` の文字：前後の空白はそのまま保存された。空白類だけの値（`" "`、`"\t"` を含む `" \t "`、`"\n"`、U+00A0、U+3000）は `null` で保存された。タブ、改行、CR、U+0000、U+0001、U+007F、U+0085 を空白類以外の文字と一緒に含む値は `422`（`description control characters are not allowed`）で、値は変わらなかった。U+200B と絵文字（4バイトの UTF-8）は受け付けた。非公開リポジトリでは、U+2003 だけの値が `null` で保存され、U+000B を空白類以外の文字と一緒に含む値が同じ文言の `422` で、U+200B だけの値はそのまま保存された。上限は350文字（コードポイントの数。日本語の文字と絵文字も1文字）で、351文字は `422`（`description cannot be more than 350 characters`）だった
> - `homepage` の文字：URL でない文字列（`not a url`、`example.com`、空白を含む URL、`ftp:`、`javascript:` の URL）、前後の空白、空白だけの値、タブ、改行、U+0000、U+0001、U+007F を含む値を、どれも `200` で受け付け、送った値のまま保存した。4バイトの UTF-8 の文字（絵文字）を含む値は `422`（`homepage doesn't accept 4-byte Unicode`）だった。上限は255文字（コードポイントの数。日本語の文字も1文字）で、256文字は `422`（`homepage is too long (maximum is 255 characters)`）だった
> - Unicode の正規化：`description` と `homepage` に分解形の文字（`e` と U+0301）を送ると、分解形のまま保存された
> - `is_template`：`true` と `false` のどちらも `200` で、直後の `GET` は送った値を返した（公開・非公開）。Git LFS のファイルがあるリポジトリは確かめていない
> - `pull_request_creation_policy`：`all` と `collaborators_only` のどちらも `200` で、直後の `GET` は送った値を返した（公開・非公開）。定義にない値は `422`（`Invalid value for pull_request_creation_policy`。`errors` はない）で、値は変わらなかった
> - `has_pull_requests` の無効化：`false` を送ると `200` で反映された。無効のあいだ、`GET /repos/{owner}/{repo}/pulls`、`GET .../pulls/{pull_number}`、`POST .../pulls` はどれも `404`（`Not Found`）で、Pull Request の番号への `GET .../issues/{issue_number}` は `410`（`Pull requests are disabled for this repo`）だった。`true` に戻すと、無効にする前に開いていた Pull Request 7件が同じ状態で一覧に返り、`POST .../pulls` は `201` で作成できた。無効のあいだも、取得の応答は `pull_request_creation_policy` を返した
> - Pull Request が無効のあいだの作成制限：無効のあいだに `pull_request_creation_policy` だけを送ると、`200` で反映された。無効にして有効に戻しても、作成制限の値は変わらなかった。無効のあいだに変えた値も、有効に戻したあとに残った。`has_pull_requests` と `pull_request_creation_policy` を一つの要求で送ると、無効にする向きでも有効にする向きでも `200` で、二つとも反映された
> - Pull Request を求める Ruleset との食い違い：デフォルトブランチを対象に `pull_request` のルールを持つ `active` の Ruleset があるリポジトリで、`has_pull_requests: false` を送ると `200` で反映され、Ruleset は変わらなかった。無効のあいだに、その Ruleset を `PUT /repos/{owner}/{repo}/rulesets/{ruleset_id}` で更新しても `200` で受け付けられた
> - ほかの設定の保持：上の5フィールドのどれか一つだけを送る要求は、ほかの4つ、Topics（9章）、マージ関連の10フィールド、リポジトリの機能と `web_commit_signoff_required`、`security_and_analysis` を変えなかった（公開・非公開。非公開の `has_pull_requests` と `pull_request_creation_policy` は reco の `apply` の前後の比較で確かめた）。逆に、`has_pull_requests` を除く4フィールドと Topics を既定と異なる値にした状態で、マージ方式、`allow_update_branch`、`allow_auto_merge`、`delete_branch_on_merge`、squash merge のタイトルと本文、リポジトリの機能、`web_commit_signoff_required`、`security_and_analysis` の `secret_scanning_push_protection` のそれぞれ一つだけを送る要求は、5フィールドと Topics を変えなかった
> - `200` の応答本文：上のどの `200` の本文も5フィールドと `topics` を含み、値は直後の `GET` と一致した
> - 本文の `topics`：`PATCH /repos/{owner}/{repo}` の本文に `topics` を入れると、`200` が返るが Topics は変わらなかった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Update a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#update-a-repository) | External Document |
| `grounding` | [Managing auto-merge for pull requests in your repository (GitHub Enterprise Server 3.18)](https://docs.github.com/en/enterprise-server@3.18/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-auto-merge-for-pull-requests-in-your-repository) | External Document |
| `grounding` | [Managing auto-merge for pull requests in your repository](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-auto-merge-for-pull-requests-in-your-repository) | External Document |
| `grounding` | [Managing the automatic deletion of branches](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-the-automatic-deletion-of-branches) | External Document |
| `grounding` | [Configuring commit squashing for pull requests](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/configuring-commit-squashing-for-pull-requests) | External Document |
| `grounding` | [Configuring commit merging for pull requests](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/configuring-commit-merging-for-pull-requests) | External Document |
| `grounding` | [Configuring commit rebasing for pull requests](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/configuring-commit-rebasing-for-pull-requests) | External Document |
| `grounding` | [Managing suggestions to update pull request branches](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-suggestions-to-update-pull-request-branches) | External Document |
| `grounding` | [Disabling issues](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/disabling-issues) | External Document |
| `grounding` | [About wikis](https://docs.github.com/en/communities/documenting-your-project-with-wikis/about-wikis) | External Document |
| `grounding` | [Disabling wikis](https://docs.github.com/en/communities/documenting-your-project-with-wikis/disabling-wikis) | External Document |
| `grounding` | [Managing the commit signoff policy for your repository](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/managing-the-commit-signoff-policy-for-your-repository) | External Document |
| `grounding` | [Classifying your repository with topics](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/classifying-your-repository-with-topics) | External Document |
| `grounding` | [Creating a template repository](https://docs.github.com/en/repositories/creating-and-managing-repositories/creating-a-template-repository) | External Document |
| `grounding` | [Disabling pull requests](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/disabling-pull-requests) | External Document |
| `grounding` | [New repository settings for configuring pull request access](https://github.blog/changelog/2026-02-13-new-repository-settings-for-configuring-pull-request-access/) | External Document |
| `grounding` | [Restrict issue creation to collaborators only](https://github.blog/changelog/2026-06-29-restrict-issue-creation-to-collaborators-only/) | External Document |

## 5. `security_and_analysis`

`GET /repos/{owner}/{repo}` の応答の `security_and_analysis` は、オブジェクトか `null` です。中の項目は、`advanced_security`、`code_security`、`dependabot_security_updates`、`secret_scanning`、`secret_scanning_push_protection`、`secret_scanning_non_provider_patterns`、`secret_scanning_ai_detection`、`secret_scanning_delegated_alert_dismissal`、`secret_scanning_delegated_bypass` が `status`（`enabled` / `disabled`）を持つオブジェクトで、`secret_scanning_delegated_bypass_options` は `reviewers` の配列を持ちます。どの項目も必須ではありません。Dependency graph と Dependabot alerts の項目はありません。

`security_and_analysis` を見るには、リポジトリの admin の権限を持つか、リポジトリを所有する Organization のオーナーかセキュリティマネージャーである必要があると記載されています。条件を満たさないときに `null` を返すのか、フィールドを欠くのかは記載がありません。

`PATCH /repos/{owner}/{repo}` の本文の `security_and_analysis` は、有効・無効にするセキュリティ機能を指定するオブジェクトで、使うには同じ権限が必要と記載されています。中の各項目は `status`（`enabled` か `disabled`）を持ちます。たとえば、Secret scanning だけを有効にする本文は次のとおりです。

```json
{
  "security_and_analysis": {
    "secret_scanning": {
      "status": "enabled"
    }
  }
}
```

省略した中の項目の既存値が保持されるか、項目どうしの依存（ある項目を有効にするのに別の項目が必要か、ある項目を無効にすると別の項目も無効になるか）は記載がありません。`secret_scanning_delegated_bypass_options` についてだけ、`reviewers` を省略すると既存の値を変えないと記載されています。

Secret scanning の利用条件は、Secret scanning の概説に記載があります。公開リポジトリでは無料で自動的に動きます。Organization が所有する非公開・internal のリポジトリでは、GitHub Team か GitHub Enterprise Cloud で GitHub Secret Protection を有効にすると利用できます。ユーザーが所有するリポジトリでは、Enterprise Managed Users の GitHub Enterprise Cloud と、Secret Protection を有効にした GitHub Enterprise Server で利用できます。push protection の有効化の手順は、Secret Protection を有効にしてから push protection を有効にする順序で書かれています。

設定画面では、サイドバーの「Security and quality」の欄から「Advanced Security」ページを開きます。Secret scanning の有効化の手順は、このページの「Secret Protection」の右の **Enable** を押すと記載しています。push protection の有効化の手順は、同じページの「Secret Protection」の欄にある「Push protection」の右の **Enable** を押すと記載しています。

> [!NOTE]
> 次は、reco の開発者が `gh auth token` のトークン（scope は `admin:public_key`、`gist`、`read:org`、`repo`）で実際の動作を確認した事項です。対象は、トークン所有者が Admin ロールを持つ個人アカウント所有の公開リポジトリと非公開リポジトリ（GitHub Free のアカウント）、Write 以上のロールを持たない第三者の公開リポジトリです。
>
> - `GET` の応答：公開リポジトリでは、`security_and_analysis` が `secret_scanning`、`secret_scanning_push_protection`、`dependabot_security_updates`、`secret_scanning_non_provider_patterns`、`secret_scanning_validity_checks`（スキーマにない項目）を含み、どの項目も `status` を持った。非公開リポジトリでは、応答の `permissions.admin` が `true` でもフィールドそのものが欠けた。第三者の公開リポジトリ（`permissions.admin` が `false`）でも欠けた。どちらも `null` では返らなかった
> - 中の項目の保持：公開リポジトリで `secret_scanning` だけ、または `secret_scanning_push_protection` だけを送る `PATCH` は、送った項目だけを変え、もう一方の項目、`dependabot_security_updates`（`enabled` の状態で確認）、ほかの中の項目、トップレベルの一般設定を変えなかった。トップレベルの `delete_branch_on_merge` だけを送る `PATCH` も、`security_and_analysis` の中の項目を変えなかった
> - 項目どうしの依存：公開リポジトリで、`secret_scanning` が `disabled` のときに `secret_scanning_push_protection` を `enabled` にする `PATCH` は、`200` を返したが値を変えなかった（応答本文と直後の `GET` は `disabled`）。`secret_scanning_push_protection` が `enabled` のときに `secret_scanning` を `disabled` にする `PATCH` は、`secret_scanning_push_protection` も `disabled` にした。そのあと `secret_scanning` を `enabled` に戻しても、`secret_scanning_push_protection` は `disabled` のままだった
> - 非公開リポジトリでの更新：`secret_scanning` を `enabled` にする `PATCH` は `422` で、本文の `message` は `Secret scanning is not available for this repository.` だった。`secret_scanning_push_protection` を `enabled` にする `PATCH` は `200` を返したが値を変えなかった。`secret_scanning` を `disabled` にする `PATCH` は `200` を返した
> - `200` の応答本文：公開リポジトリと非公開リポジトリのどちらでも、ネストした項目を送る `PATCH` とトップレベルだけを送る `PATCH` の応答本文が `security_and_analysis` を含み、値は直後の `GET`（公開リポジトリ）と一致した。非公開リポジトリでは、`GET` が返さない `security_and_analysis` が応答本文に現れ、`secret_scanning` と `secret_scanning_push_protection` は `disabled`、`dependabot_security_updates` は 7章の取得と同じ値だった
> - `secret_scanning_non_provider_patterns` を `enabled` にする `PATCH` は、公開リポジトリで `200` を返したが値を変えなかった
> - 反映：公開リポジトリで、`secret_scanning_push_protection` を `disabled` にしてから約1秒おいて `secret_scanning` を `disabled` にする `PATCH`、`secret_scanning` を `enabled` にしてから約1秒おいて `secret_scanning_push_protection` を `enabled` にする `PATCH` は、どちらも応答本文と直後の `GET` が送った値を返した。`secret_scanning` だけを `disabled` にした直後の `GET` では、`secret_scanning_push_protection` もすでに `disabled` だった
> - トップレベルの更新の前後：公開リポジトリで `delete_branch_on_merge` だけを送る `PATCH` の直後と約2秒後の `GET` で、`secret_scanning` と `secret_scanning_push_protection` の値は更新前と変わらなかった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#get-a-repository) | External Document |
| `grounding` | [Update a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#update-a-repository) | External Document |
| `grounding` | [Secret scanning](https://docs.github.com/en/code-security/concepts/secret-security/secret-scanning) | External Document |
| `grounding` | [Enabling secret scanning for your repository](https://docs.github.com/en/code-security/how-tos/secure-your-secrets/detect-secret-leaks/enable-secret-scanning) | External Document |
| `grounding` | [Enabling push protection for your repository](https://docs.github.com/en/code-security/how-tos/secure-your-secrets/prevent-future-leaks/enable-push-protection) | External Document |

## 6. Dependabot alerts

`GET /repos/{owner}/{repo}/vulnerability-alerts` は、Dependabot alerts（dependency alerts）が有効なら本文のない `204` を、無効なら `404` を返すと記載されています。`PUT` は Dependabot alerts と Dependency graph を有効にし、`DELETE` は Dependabot alerts と Dependency graph を無効にすると記載されています。どちらも正常応答は本文のない `204` です。

```text
PUT    /repos/{owner}/{repo}/vulnerability-alerts  Enables dependency alerts and the dependency graph
DELETE /repos/{owner}/{repo}/vulnerability-alerts  Disables dependency alerts and the dependency graph
```

リポジトリの設定画面の解説は、Dependency graph と Dependabot alerts を別々の項目として示し、Dependabot alerts には先に Dependency graph を有効にする必要があると記載しています。Dependency graph、Dependabot alerts、push protection は、公開リポジトリでも既定では有効でないと記載されています。Dependabot alerts の設定の手順は、設定画面の「Advanced Security」ページ（5章）で、「Dependabot alerts」の右の **Enable** か **Disable** を押すと記載しています。

Dependency graph の有効状態を返す操作と、Dependency graph だけを有効・無効にする操作は、REST API の記載にありません。Dependency graph を有効・無効にすると記載された操作は、Dependabot alerts の `PUT` と `DELETE` だけです。`/repos/{owner}/{repo}/dependency-graph/` の下の操作は、SBOM の取得、2つのコミットのあいだの依存関係の差分の取得（dependency review）、依存関係のスナップショットの送信（dependency submission）で、どれも Dependency graph の有効状態を返さず、変えもしません。SBOM を同期で返す `GET /repos/{owner}/{repo}/dependency-graph/sbom` は、2026年11月13日以降は使えなくなると記載され、生成を依頼する `.../sbom/generate-report` と、生成した SBOM を取得する `.../sbom/fetch-report/{sbom_uuid}` への移行が勧められています。`security_and_analysis` にも Dependency graph の項目はありません（5章）。Dependency graph の有効化の手順は、設定画面の操作だけを示し、REST API に触れていません。無効にしたときにほかの機能がどうなるかは記載がありません。

Dependabot security updates は、Dependency graph と Dependabot alerts を有効にしたリポジトリで利用できると記載されています（7章）。Dependabot alerts を無効にしたときに Dependabot security updates がどうなるかは記載がありません。

権限の不足と無効を区別できる応答があるかは記載がありません。

> [!NOTE]
> 次は、reco の開発者が 5章と同じトークンと対象で、実際の動作を確認した事項です。Dependency graph の状態は、`GET /repos/{owner}/{repo}/dependency-graph/sbom` の応答（有効なら `200`、無効なら `404`）と、利用者が設定画面で見た表示で確かめた。
>
> - 取得：有効なら `204`。無効なら `404` で、本文の `message` は `Vulnerability alerts are disabled.` だった。第三者の公開リポジトリと存在しないリポジトリへの取得も `404` で、`message` は `Not Found` だった。ステータスだけでは、無効と権限の不足・存在しないことを区別できない
> - 更新の応答：`PUT` と `DELETE` は `204` で、すでに同じ状態のときも `204` だった。直後の取得は更新後の状態を示した
> - Dependency graph：Dependabot alerts が無効で Dependency graph が有効な公開リポジトリ（確認前の状態）で、`PUT` は Dependency graph を有効のままにした。`DELETE` は Dependency graph を無効にした（SBOM の取得が `404`、設定画面でも無効）。そのあとの `PUT` は Dependency graph を有効に戻した。Dependabot alerts を無効のまま Dependency graph を有効に戻すには、設定画面の操作が要った。非公開リポジトリでも、`DELETE` のあと SBOM の取得が `404`、`PUT` のあと `200` になった
> - Dependency graph を有効に戻した直後の SBOM：`PUT` の直後の SBOM の取得は `200` だったが、含まれるパッケージの数は `DELETE` の前より少なかった（公開リポジトリで 12 から 1、その十数秒後に 2）
> - SBOM の同期の取得：記載された期限を過ぎても `200` を返し、応答は `Deprecation` と `Sunset` のヘッダーを持った。非同期の操作の成否が Dependency graph の状態を示すかは確かめていない
> - 設定画面での Dependency graph の無効化：非公開リポジトリの設定画面で Dependency graph を無効にしようとすると、確認のダイアログが「Disabling the dependency graph will also disable Dependabot alerts and Dependabot security updates.」と示した。無効にしたあと、設定画面で Dependency graph だけを有効に戻せた。戻したあとの Dependabot alerts の取得は `404`（`Vulnerability alerts are disabled.`、`permissions.admin` は `true`）、Dependabot security updates は `enabled: false`、`paused: false`、SBOM の取得は `200` で、Dependabot の2設定は無効のままだった。無効にする前と、無効にしていたあいだの Dependabot の2設定の値は観測していない
> - Dependabot security updates：`DELETE` は、有効だった Dependabot security updates を無効にした（公開リポジトリでは `enabled: true` から、非公開リポジトリでは `enabled: true` と `paused: true` から、`enabled: false` と `paused: false` へ）。`security_and_analysis.dependabot_security_updates` も `disabled` になった。そのあとの `PUT` は Dependabot security updates を有効に戻さなかった。`PUT` は、無効だった Dependabot security updates を有効にしなかった
> - `PUT` と Dependabot security updates の一時停止：有効で一時停止中（`paused: true`）のリポジトリで Dependabot alerts の `PUT` を再び送っても、`paused` は `true` のままだった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Check if vulnerability alerts are enabled for a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#check-if-vulnerability-alerts-are-enabled-for-a-repository) | External Document |
| `grounding` | [Enable vulnerability alerts](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#enable-vulnerability-alerts) | External Document |
| `grounding` | [Disable vulnerability alerts](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#disable-vulnerability-alerts) | External Document |
| `grounding` | [Managing security and analysis settings for your repository](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/enabling-features-for-your-repository/managing-security-and-analysis-settings-for-your-repository) | External Document |
| `grounding` | [Configuring Dependabot alerts](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/secure-your-dependencies/configure-dependabot-alerts) | External Document |
| `grounding` | [Dependabot security updates](https://docs.github.com/en/code-security/concepts/supply-chain-security/dependabot-security-updates) | External Document |
| `grounding` | [Enabling the dependency graph](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/secure-your-dependencies/enable-dependency-graph) | External Document |
| `grounding` | [REST API endpoints for software bill of materials (SBOM)](https://docs.github.com/en/rest/dependency-graph/sboms?apiVersion=2026-03-10) | External Document |
| `grounding` | [REST API endpoints for dependency review](https://docs.github.com/en/rest/dependency-graph/dependency-review?apiVersion=2026-03-10) | External Document |
| `grounding` | [REST API endpoints for dependency submission](https://docs.github.com/en/rest/dependency-graph/dependency-submission?apiVersion=2026-03-10) | External Document |

## 7. Dependabot security updates

`GET /repos/{owner}/{repo}/automated-security-fixes` は、Dependabot security updates が有効か、無効か、一時停止中かを示すと記載されています。有効なら `200` で、本文は `enabled` と `paused`（どちらも boolean、必須）を持ちます。無効なら `404` と記載されています。`PUT` は有効にし、`DELETE` は無効にします。どちらも正常応答は本文のない `204` です。

Dependabot security updates は、Dependency graph と Dependabot alerts を有効にしたリポジトリで利用できると記載されています。メンテナーが Dependabot の Pull Request に反応しなくなると、Dependabot は更新を一時停止して知らせると記載されています。一時停止を API で解除できるかは記載がありません。`security_and_analysis.dependabot_security_updates`（5章）と、このエンドポイントの値の関係は記載がありません。設定の手順は、設定画面の「Advanced Security」ページ（5章）で、「Dependabot security updates」の右の **Enable** か **Disable** を押すと記載しています。

一時停止の条件は、トラブルシューティングのページに記載があります。対象は、Dependabot が開いた Pull Request が90日を超えて開いたままで、利用者が過去90日に次のどれもしていないリポジトリです。Dependabot の Pull Request のマージかクローズ、`dependabot.yml` の変更、Pull Request での `@dependabot` のコマンド、Dependabot security updates の有効化です。一時停止のあいだは、version updates と security updates の Pull Request を作りません。一時停止は API の `paused` でも見えると記載されています。Dependabot が Pull Request を開いていなければ一時停止せず、誰かが Dependabot の Pull Request に再び関わると、自動で再開すると記載されています。アーカイブ済みのリポジトリと、無効の Dependabot security updates の一時停止は記載がありません。`enabled: false` と `paused: true` の組の意味と、その組のリポジトリへの `PUT` と `DELETE` の結果も記載がありません。

これとは別に、GitHub は2026年12月8日から、過去1年に活動のないリポジトリの大半で Dependabot alerts を無効にすると告知しています（Changelog）。活動に数えるのは、ブランチかタグへの push、リポジトリの作成、Dependabot alerts の有効化で、push で自動的に有効に戻ります。Dependabot security updates と `paused` には触れていません。

> [!NOTE]
> 次は、reco の開発者が 5章と同じトークンと対象で、実際の動作を確認した事項です。
>
> - 取得：有効なら `200` で `enabled: true`。無効のときも `404` ではなく `200` で、本文は `enabled: false`、`paused: false` だった。一時停止中の非公開リポジトリでは `enabled: true`、`paused: true` だった。`404`（`message` は `Not Found`）が返ったのは、第三者の公開リポジトリへの取得だった
> - 更新の応答：`PUT` と `DELETE` は `204` で、すでに同じ状態のときも `204` だった。一時停止中に `PUT` を送っても `paused` は `true` のままだった。いったん無効にして有効に戻すと、`paused` は `false` になった
> - Dependabot alerts が無効のとき：`PUT` も `DELETE` も `422` で、本文の `message` は `Vulnerability alerts must be enabled to configure automated security fixes.` だった。Dependabot alerts は無効のままだった
> - Dependabot alerts が有効のときの `DELETE` は、Dependabot alerts を変えなかった。無効にしたあとの `PUT` も `204` で、直後の取得は Dependabot security updates の `enabled: true` を示し、Dependabot alerts は有効のままだった（非公開リポジトリで確認）
> - Dependabot alerts を有効にした直後：Dependabot alerts の `PUT` の約1秒後に送った `PUT` は、公開と非公開のどちらのリポジトリでも `422` ではなく `204` で、直後の取得は `enabled: true` を示した。Dependabot alerts と Dependency graph がどちらも無効だった公開リポジトリでも同じだった
> - `security_and_analysis.dependabot_security_updates` との一致：公開リポジトリでは、すべての観測で、`enabled` が `true` なら `enabled`、`false` なら `disabled` だった。非公開リポジトリでは `GET` が `security_and_analysis` を返さず、`PATCH` の応答本文の値と一致した。`paused` に当たる項目は `security_and_analysis` にない
> - 無効で一時停止中の組：`enabled: false`、`paused: true` を返したアーカイブ済みのリポジトリ（11章）には、Dependabot のブランチが残っていた。組のリポジトリへの `PUT` と `DELETE` の結果は確かめていない

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Check if Dependabot security updates are enabled for a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#check-if-dependabot-security-updates-are-enabled-for-a-repository) | External Document |
| `grounding` | [Enable Dependabot security updates](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#enable-dependabot-security-updates) | External Document |
| `grounding` | [Disable Dependabot security updates](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#disable-dependabot-security-updates) | External Document |
| `grounding` | [Dependabot security updates](https://docs.github.com/en/code-security/concepts/supply-chain-security/dependabot-security-updates) | External Document |
| `grounding` | [Configuring Dependabot security updates](https://docs.github.com/en/code-security/how-tos/secure-your-supply-chain/secure-your-dependencies/configure-security-updates) | External Document |
| `grounding` | [Dependabot updates stopped](https://docs.github.com/en/enterprise-cloud@latest/code-security/reference/supply-chain-security/troubleshoot-dependabot/dependabot-updates-stopped) | External Document |
| `grounding` | [Dependabot alerts will pause on inactive repositories](https://github.blog/changelog/2026-11-10-dependabot-alerts-will-pause-on-inactive-repositories/) | External Document |

## 8. Private vulnerability reporting

`GET /repos/{owner}/{repo}/private-vulnerability-reporting` は、Private vulnerability reporting が有効かを `enabled`（boolean、必須）で返すと記載されています。`PUT` は有効にし、`DELETE` は無効にします。正常応答は、取得が `200`、更新が本文のない `204` です。どれも `422` Bad Request を返し得ると記載されていますが、条件は記載がありません。

設定の手順のページは、公開リポジトリのオーナーと管理者が Private vulnerability reporting を有効にできると記載しています。手順は、設定画面の「Advanced Security」ページ（5章）で、「Private vulnerability reporting」の右の **Enable** か **Disable** を押すと記載しています。非公開リポジトリで利用できるかは記載がありません。

> [!NOTE]
> 次は、reco の開発者が 5章と同じトークンと対象で、実際の動作を確認した事項です。
>
> - 公開リポジトリ：取得は `200` で `enabled` を返した。`PUT` と `DELETE` は `204` で、すでに同じ状態のときも `204` だった。直後の取得は更新後の状態を示した
> - 非公開リポジトリ：取得、`PUT`、`DELETE` のどれも `422` ではなく `404` で、本文の `message` は `Not Found` だった。存在しないリポジトリへの取得も同じ `404` と本文で、区別できない
> - 第三者の公開リポジトリ（`permissions.admin` が `false`）：取得は `200` で `enabled` を返した
> - アーカイブ済みの公開リポジトリ：取得は `422` で、本文の `message` は `Repository must be public and not archived` だった。検証のためにアーカイブしたリポジトリでも、以前からアーカイブ済みのリポジトリでも同じだった。アーカイブを解除すると、取得はアーカイブの前の値を返した（11章）
> - 公開リポジトリで `PUT` と `DELETE` を送った前後で、General、GitHub Actions の権限、Environments、Dependabot alerts と Dependabot security updates（どちらも無効）、Secret scanning と push protection（どちらも有効）の値は変わらなかった。Dependabot alerts と Dependabot security updates がどちらも有効のときも、この2つと Secret scanning、push protection、Dependency graph（SBOM の取得が `200`）の値は変わらなかった

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Check if private vulnerability reporting is enabled for a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#check-if-private-vulnerability-reporting-is-enabled-for-a-repository) | External Document |
| `grounding` | [Enable private vulnerability reporting for a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#enable-private-vulnerability-reporting-for-a-repository) | External Document |
| `grounding` | [Disable private vulnerability reporting for a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#disable-private-vulnerability-reporting-for-a-repository) | External Document |
| `grounding` | [Configuring private vulnerability reporting for a repository](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/configure-vulnerability-reporting/configure-for-a-repository) | External Document |

## 9. Topics

`GET /repos/{owner}/{repo}/topics` は、リポジトリの Topics を `names`（文字列の配列、必須）で返します。クエリパラメータの `page`（既定値 `1`）と `per_page`（既定値 `30`、上限 `100`）が記載されていますが、名前の並び順は記載がありません。`GET /repos/{owner}/{repo}` の応答の `topics`（3章）との関係も記載がありません。

`PUT /repos/{owner}/{repo}/topics` は、本文の `names`（文字列の配列、必須）で、既存の Topics の集合を置き換えます。ドキュメントは、空の配列（`[]`）を送るとすべての Topics を外すこと、名前が小文字で保存されることを記載しています。Topics のページは、名前には小文字、数字、ハイフンを使い、50文字以下にし、20件より多く付けないよう記載していますが、これを満たさない値を送ったときに拒否するか正規化するかは記載がありません。重複した名前の扱いも記載がありません。同じページは、非公開リポジトリで作った Topic の名前も常に公開されること、Topic の検索結果には、アクセスできる非公開リポジトリだけが表示されることを記載しています。

> [!NOTE]
> 次は、reco の開発者が、トークン所有者が Admin ロールを持つ個人アカウント所有のリポジトリ（GitHub Free）で、実際の動作を確認した事項です。特に断らないものは公開リポジトリで確かめました。
>
> - 置き換え：`names` に2件を送ったあと別の1件を送ると、取得は後の1件だけを返した。`[]` を送ると、`GET .../topics` の `names` も `GET /repos/{owner}/{repo}` の `topics` も `[]` になった（公開・非公開）
> - 正規化：大文字を含む名前は小文字にして保存された。同じ名前の重複と、大文字小文字だけが違う名前の重複は、1件にまとめて保存された。どれも `200` だった
> - 拒否する値：51文字の名前、空白・`_`・`.`・日本語の文字を含む名前、先頭がハイフンの名前、空文字列、前後に空白のある名前は `422` で、`errors` は `["must start with a lowercase letter or number, consist of 50 characters or less, and can include hyphens."]` だった。21件は `422`（`["A repository cannot have more than 20 topics."]`）で、重複を含めて21件の場合も同じだった（件数は重複をまとめる前に数えられる）。不正な名前を1件でも含む要求は、全体が拒否され、Topics は変わらなかった
> - 受け付ける値：50文字の名前、20件、末尾がハイフンの名前、ハイフンが続く名前、数字だけの名前は `200` で、送った値のまま保存された
> - 並び順：検証用のリポジトリでは、送った順によらず、`PUT` の応答、`GET .../topics`、`GET /repos/{owner}/{repo}` の `topics` がどれもアルファベット順だった。同じ集合を別の順で送っても、応答は同じ並びだった。第三者の公開リポジトリ6つ（`cli/cli` など）では、`GET /repos/{owner}/{repo}` の `topics` はどれもアルファベット順で、`GET .../topics` の `names` はどれもアルファベット順ではなかった。二つの集合はどのリポジトリでも一致した
> - ほかの設定への影響：`PUT .../topics` は、`GET /repos/{owner}/{repo}` の一般設定、`description`、`homepage`、`is_template`、`has_pull_requests`、`pull_request_creation_policy`、`security_and_analysis` を変えず、`updated_at` を変えた。`PATCH /repos/{owner}/{repo}` は Topics を変えなかった（4章）
> - 反映：`PUT` の `200` のあと、待たずに送った `GET .../topics` と `GET /repos/{owner}/{repo}` は、どの回も更新後の Topics を返した（公開14回、非公開3回）

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get all repository topics](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#get-all-repository-topics) | External Document |
| `grounding` | [Replace all repository topics](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#replace-all-repository-topics) | External Document |
| `grounding` | [Classifying your repository with topics](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/classifying-your-repository-with-topics) | External Document |

## 10. デフォルトブランチ

`GET /repos/{owner}/{repo}` の `default_branch` は必須の文字列です（3章）。`PATCH /repos/{owner}/{repo}` の本文の `default_branch` について、ドキュメントは「Updates the default branch for this repository.」とだけ記載し、受け付けない値と、そのときの応答は記載がありません。

デフォルトブランチの変更のドキュメントは、設定画面の「Settings」の「Default branch」の欄で変えると記載し、変更にはリポジトリに2つ以上のブランチがあることと、リポジトリの admin のアクセスが必要だと記載しています。Organization や Enterprise の Ruleset がリポジトリのブランチを対象にしているときは、Organization か Enterprise の管理者が必要とも記載しています。ブランチの解説は、デフォルトブランチを、別のブランチを指定しない限り新しい Pull Request とコードのコミットの base になるブランチとしています。開いている Pull Request の宛先、Ruleset、ブランチ保護、ワークフローが、変更でどうなるかは、どちらのページにも記載がありません。GitHub Actions のワークフローを起動するイベントの資料は、スケジュールで起動するワークフローがデフォルトブランチの最新のコミットで実行されると記載し、デフォルトブランチを変えた利用者を、スケジュールで起動するワークフローが実行されるブランチを変えた者として、そのワークフローの `actor` にすると記載しています。`issues`、`workflow_dispatch` など多くのイベントは、ワークフローのファイルがデフォルトブランチにあるときだけワークフローを起動すると記載しています。

> [!NOTE]
> 次は、reco の開発者が `repo` scope を持つ personal access token (classic) で実際の動作を確認した事項です。対象は、トークン所有者が Admin ロールを持つ個人アカウント所有の公開リポジトリと非公開リポジトリ（GitHub Free）です。
>
> - 取得：Admin ロールの公開・非公開リポジトリでも、Write 以上のロールを持たない第三者の公開リポジトリ（アーカイブ済みのものを含む）でも、`default_branch` は値とともに返った
> - 更新：存在するブランチの名前を送る `PATCH` は `200` で、応答本文と直後の取得が新しい値を返した。現在の値と同じ名前を送っても `200` だった
> - 受け付けない値：存在しないブランチ、空文字列、タグの名前、既存のブランチと大文字小文字だけが違う名前は、どれも `422` で、`errors` の要素は `field` が `default_branch`、`code` が `invalid`、`message` が `The branch {name} was not found. Please push that ref first or create it via the Git Data API.` だった。`refs/heads/` で始まる名前は `422` で、`message` は `Sorry, branch names starting with 'refs/heads/' are not allowed.` だった。どの場合も値は変わらなかった
> - ほかのフィールドを送る `PATCH` の応答本文：`has_issues` だけ（公開）と `has_projects` だけ（非公開）を、保存されている値と同じ値で送った要求の `200` の本文も、`default_branch` と `archived` を含み、値は取得と一致した
> - 保持：`default_branch` だけを送る `PATCH` は、General のほかの値、`security_and_analysis`、Topics、GitHub Actions の権限と Variables、Environment（デプロイ元パターンを含む）、Ruleset の値を変えず、`updated_at` も変えなかった。ほかの General の値だけを送る `PATCH` は、`default_branch` を変えなかった
> - Ruleset：`include` に `~DEFAULT_BRANCH` を持つ Ruleset の取得の値は、切り替えの前後で変わらなかった。ブランチに効くルールを返す `GET /repos/{owner}/{repo}/rules/branches/{branch}` では、その Ruleset のルールが新しいデフォルトブランチに効き、元のブランチには効かなくなった。名前で指定したクラシックのブランチ保護は、元のブランチに残った
> - 開いている Pull Request：元のデフォルトブランチを宛先にして利用者が開いた Pull Request の宛先は、切り替えのあとも変わらなかった。Dependabot が開いた Pull Request は、切り替えの直後に Dependabot が宛先を新しいデフォルトブランチへ変え（Issue のイベントの `base_ref_changed` の `actor` が `dependabot[bot]`）、元に戻すと元のブランチへ戻した。Dependabot の Pull Request のうち1件は宛先が変わらず、理由は確かめていない
> - ワークフローの実行：公開リポジトリでは、切り替えのたびに、Dependency graph の更新（`dynamic` のイベント）が新しいデフォルトブランチで実行された

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#get-a-repository) | External Document |
| `grounding` | [Update a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#update-a-repository) | External Document |
| `grounding` | [Changing the default branch](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-branches-in-your-repository/changing-the-default-branch) | External Document |
| `grounding` | [About branches](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/proposing-changes-to-your-work-with-pull-requests/about-branches) | External Document |
| `grounding` | [Events that trigger workflows](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows) | External Document |

## 11. アーカイブ状態

`GET /repos/{owner}/{repo}` の `archived` は必須の boolean です（3章）。`PATCH /repos/{owner}/{repo}` の本文の `archived` は、リポジトリをアーカイブするかを指定し、`false` はアーカイブ済みのリポジトリのアーカイブを解除すると記載されています。

アーカイブのドキュメントは、アーカイブしたリポジトリがすべての利用者にとって読み取り専用になると記載しています。読み取り専用になるものとして挙げているのは、Issue、Pull Request、コード、ラベル、マイルストーン、Projects、Wiki、リリース、コミット、タグ、ブランチ、リアクション、Code scanning のアラート、コメント、権限です。共同作業者と Team の追加と削除はできず、アクセスできる利用者は Fork と Star だけができます。変更するには先にアーカイブを解除する必要があり、アーカイブの前に Issue と Pull Request を閉じ、README と説明を更新するよう勧めています。設定画面では、「Settings」の「Danger Zone」の欄の「Archive this repository」からアーカイブすると記載しています。GitHub Secret Protection の利用者は、アーカイブ済みのリポジトリで Secret scanning を有効にできると記載しています。Dependabot alerts のドキュメントは、Dependabot がアーカイブ済みのリポジトリをスキャンしないと記載しています。Code scanning の Default setup の更新は、アーカイブ済みのリポジトリで `403` を返すと記載されています（[GitHub Code scanning API 仕様](code-scanning.md) 1章）。

リポジトリの設定の更新のうち、アーカイブ済みのリポジトリでどれを拒否するかと、アーカイブと解除がリポジトリの設定の値を変えるかは、記載がありません。

> [!NOTE]
> 次は、reco の開発者が 10章と同じトークンと対象で実際の動作を確認した事項です。
>
> - 取得：Admin ロールのリポジトリでも、Write 以上のロールを持たない第三者のアーカイブ済みの公開リポジトリでも、`archived` は値とともに返った
> - 更新：`archived` を `true` にする `PATCH` と `false` にする `PATCH` は、どちらも `200` で、応答本文と直後の取得が送った値を返した。`updated_at` は変わった。ほかの General の値（`description`）と同じ `PATCH` で送ると、どちらの向きでも `200` で、両方が反映された
> - 解除の直後：解除の `200` の約0.6〜2.5秒後に送った、アーカイブのあいだは拒否される種類の更新（General と Ruleset）は、どれも受け付けられた
> - 読み取り：アーカイブのあいだも、reco が読むエンドポイントの取得の大半は、アーカイブの前と同じステータスと値を返した。違ったのは次の値で、どれも解除の直後の取得では、アーカイブの前の値に戻っていた。公開リポジトリでは、Private vulnerability reporting の取得が `422`（`Repository must be public and not archived`）、Code scanning の Default setup の取得が `403`、`secret_scanning_push_protection` が `enabled` から `disabled` になった（`secret_scanning` は `enabled` のまま）。非公開リポジトリでは、有効だった Dependabot alerts の取得が `404`（`Vulnerability alerts are disabled.`）、Dependabot security updates が `enabled: false`、`paused: false` になった。どちらのリポジトリでも、開いている Pull Request の `locked` が `true` になった
> - 長くアーカイブしているリポジトリ：開発者が以前からアーカイブしている非公開リポジトリでは、Dependabot alerts の取得が `404`、Dependabot security updates の取得が `enabled: false`、`paused: true` を返した。同じ開発者のアーカイブ済みの公開リポジトリでは、Private vulnerability reporting の取得が `422`、Default setup の取得が `403` だった。`enabled: false` と `paused: true` の組は、アーカイブしていないリポジトリでは観測しておらず、一時停止がアーカイブによるのか、ほかの理由によるのかは分からない
> - 解除のあと：解除の直後に、公開リポジトリで Dependabot version updates のワークフローが実行された。アーカイブして解除したあとの取得で、アーカイブの前と違う値はなかった（`updated_at` などの時刻を除く）

アーカイブ済みのリポジトリに送った更新の応答は次のとおりです。拒否したものは、どれも値を変えませんでした。

| 更新 | 応答 |
|---|---|
| `PATCH /repos/{owner}/{repo}` の一般設定（`description`、`default_branch`） | `403`（`Repository was archived so is read-only.`） |
| `PATCH /repos/{owner}/{repo}` の `security_and_analysis.secret_scanning`（公開リポジトリ） | `200`。無効にする更新と有効にする更新の両方が反映された |
| `PATCH /repos/{owner}/{repo}` の `security_and_analysis.secret_scanning_push_protection` を `enabled` にする更新（公開リポジトリ） | `403`（`Repository was archived so is read-only.`） |
| Ruleset の作成、更新、削除 | `403`（`Repository was archived so is read-only.`）。削除は存在しない ID でも同じだった |
| Dependabot alerts の `PUT`（非公開リポジトリ） | `422`（`Failed to change dependabot alerts status.`） |
| Dependabot security updates の `PUT`（非公開リポジトリ） | `422`（`Vulnerability alerts must be enabled to configure automated security fixes.`） |
| Private vulnerability reporting の `DELETE`（公開リポジトリ） | `422`（`Repository must be public and not archived`） |
| Code scanning の Default setup の `PATCH`（公開リポジトリ） | `403`（`Code scanning is not enabled for this repository. Please enable code scanning in the repository settings.`） |
| Topics の `PUT` | `200`。値を変える更新も反映された |
| GitHub Actions の Actions permissions、Selected actions、Workflow permissions、リポジトリ外のワークフローからのアクセス、Fork の Pull Request のワークフローの2設定、保持期間の `PUT` | `204`。Actions permissions（`sha_pinning_required`）、Workflow permissions、保持期間は、値を変える更新も反映された。ほかは同じ値を送って確かめた |
| OIDC の subject クレームのカスタマイズの `PUT` | `201`（同じ値を送って確かめた） |
| Repository Variable の作成、更新、削除、Environment の作成と削除、デプロイ元パターンの作成と削除、Environment Variable の作成と削除 | 作成は `201`（デプロイ元パターンと Environment は `200`）、更新と削除は `204`。どれも反映された |

拒否の本文のうち、アーカイブを理由として読めるのは、`Repository was archived so is read-only.` と Private vulnerability reporting の文言だけでした。Dependabot の2設定と Default setup の文言は、アーカイブしていないリポジトリで別の理由により返るものと区別できません。

| Relationship | Target | Target Type |
|---|---|---|
| `grounding` | [Get a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#get-a-repository) | External Document |
| `grounding` | [Update a repository](https://docs.github.com/en/rest/repos/repos?apiVersion=2026-03-10#update-a-repository) | External Document |
| `grounding` | [Archiving repositories](https://docs.github.com/en/repositories/archiving-a-github-repository/archiving-repositories) | External Document |
| `grounding` | [Dependabot alerts](https://docs.github.com/en/code-security/concepts/supply-chain-security/dependabot-alerts) | External Document |
