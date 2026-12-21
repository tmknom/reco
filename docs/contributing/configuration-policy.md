# 設定ファイルのインターフェイス設計方針

本ドキュメントは、設定ファイルのキー名、値、階層を決めるときの方針と、GitHub REST API の名前と異なる現行の名前の由来と、設定ファイルの JSON Schema の書き方を定めます。キーと値そのものの正本は [YAML 設定仕様](../spec/configuration.md) で、本ドキュメントはそれを決める基準です。キーか値を足すか変える変更と、そのレビューで読みます。

## 1. GitHub REST API の名前に寄せる理由

reco の設定ファイルのキーと値は、GitHub REST API の名前を写すことを基本にします。利用者は、設定を GitHub の Web 画面の項目名で覚えていて、ある値の意味や受け付ける値を調べるときは GitHub の公式ドキュメントを読みます。公式ドキュメントは画面の項目と API の名前を結び付けており、API の名前の大半は画面の項目名と同じ語です。キー名が API の名前と同じなら、画面で見覚えのある語からキーを見つけられ、その名前で公式ドキュメントを検索すれば、値の意味、受け付ける値、制約にそのままたどり着けます。

reco が独自の名前を付けると、この対応が切れます。利用者は reco の名前と GitHub の名前の両方を覚え、両者の対応表を引くことになります。開発者も、[GitHub API 仕様](../research/README.md) と OpenAPI の抜粋が API の名前で書かれているため、仕様とコードを読むたびに名前を読み替えることになります。

このため、 **設定をまたいで語や表記をそろえる一貫性より、GitHub の名前との対応を優先します** 。たとえば真偽値のキーは `allow_auto_merge`、`has_wiki`、`sha_pinning_required`、`enabled` と形がそろいませんが、reco は `is_` や `enable_` のような接頭辞にそろえません。そろえると、一つ一つのキーが API のどのフィールドに当たるかを対応表で引くことになるためです。名前の一貫性は、GitHub に対応する名前がなく reco が名付けるキー（4章）にだけ求めます。名前と別に、項目の省略の扱いと一覧の読み方は、設定をまたいでそろえます（6章）。

一方、画面の表記そのものは、キーの由来にしません。画面の表記は「Allow GitHub Actions to create and approve pull requests」のような文で、GitHub が表記を変えることもあるためです。API の名前が画面の項目名から特定しにくいときに限り、画面の語を使って API の名前から外れます（2.2節）。キーを足すときは、画面の項目名からそのキーにたどり着けるかを確かめます（8章）。

## 2. キーの種類と名前の由来

キーは、GitHub の何に対応するかによって、次の4種類に分かれます。名前の由来の決め方は種類ごとに違います。

- **設定のキー**：GitHub が値を保存している一つの設定を表すキー（`allow_auto_merge`、`days`、`enforcement` など）
- **リポジトリリソースのキー**：リポジトリリソースの一覧を表すキーと、その要素が持つキー（`environments`、`variables`、`rulesets` と、要素の `name`、`value` など）
- **まとまりのキー**：設定のキーをまとめるだけで、GitHub に対応する値を持たないキー（`general`、`actions.permissions`、`squash_merge_commit` など）。名前の決め方は3章が定める
- **reco 固有の概念のキー**：GitHub に対応する設定がなく、reco の宣言の意味だけを表すキー（存在しないことの宣言を表す `state`、宣言の対象を表す `repositories` とリポジトリ指定の `repositories[].name`）。名前の決め方は4章が定める

### 2.1 設定のキーとリポジトリリソースのキー

設定のキーとリポジトリリソースのキーは、次の順に名前の由来を探し、最初に見つかったものを使います。

1. **更新の本文のフィールド名**：reco が更新のために送る本文のフィールド名を、そのまま使う（`delete_branch_on_merge`、`allowed_actions`、`bypass_actors`）
2. **エンドポイントのパス**：更新の本文にフィールドがなく、エンドポイントへの `PUT` で有効に、`DELETE` で無効にする設定は、パスの最後の部分の `-` を `_` にした名前を使う（`/private-vulnerability-reporting` の `private_vulnerability_reporting`）
3. **一覧のエンドポイント**：リポジトリリソースや要素を一つずつ作るエンドポイントがあり、更新の本文に一覧のフィールドがないときは、一覧の応答で要素を並べる配列のフィールド名か、一覧のエンドポイントのパスの最後の部分を使う（`/actions/variables` の `variables`、`/rulesets` の `rulesets`）

API が同じ設定に複数の名前を持つときは、GitHub の設定画面と機能の説明文書で使われている機能名に近いほうを選びます。Dependabot security updates は、reco が使うエンドポイントのパスが `automated-security-fixes` で、リポジトリの `security_and_analysis` の項目名が `dependabot_security_updates` です。機能名に近い後者を使います。

### 2.2 API の名前から外れてよい条件

API の名前を使うと利用者が機能を特定しにくい場合に限り、API と異なる名前を使ってよいことにします。外れてよいのは、次の二つをともに満たすときです。

- **API の名前が、利用者の知る機能名と別の語である**：GitHub の設定画面と機能の説明文書が、その機能を API の名前と別の語で呼び、API の名前からは機能を特定しにくい
- **代わりの名前を GitHub の語から作れる**：代わりの名前を、GitHub の設定画面か公式ドキュメントで使われている語から作る。reco が新しく作った語は使わない

2つ目の条件を求めるのは、外れた名前からも公式ドキュメントを検索できる状態を保つためです。もし reco が自分で作った語を許せば、その名前は GitHub のどの文書にも現れず、1章の対応が切れます。

Dependabot alerts は、二つの条件を満たす例です。API のエンドポイントは `vulnerability-alerts` ですが、設定画面と機能の説明文書はこの機能を「Dependabot alerts」と呼びます。利用者は `vulnerability_alerts` という名前から Dependabot alerts を思い浮かべにくく、代わりの `dependabot_alerts` は GitHub の機能名そのものです。

一方、「API の名前が長い」「ほかの設定のキーと語をそろえたい」「設定画面の表記と少し違う」は、どれも外れる理由になりません。たとえば `can_approve_pull_request_reviews` は、設定画面の表記（「Allow GitHub Actions to create and approve pull requests」）と語が違いますが、API の名前のままにしています。API の名前から機能を特定でき、1つ目の条件を満たさないためです。

API の名前から外れた名前は、追加する変更で7章の表に由来と理由を書き足します。

## 3. まとまりのキーと階層

まとまりのキーには API のフィールド名がないため、名前と階層を次の規則で決めます。

- **トップレベルのキーは、GitHub の設定画面か API のまとまりごとに置く**：`general`、`actions`、`environments`、`security`、`rulesets` がある。名前はパスの語を使い（`actions`、`environments`、`rulesets`）、パスに使える語がなければ設定画面のページ名を使う（`general`）。どちらでも決まらない `security` は reco が名付ける（4章）。トップレベルのキーごとに [設定ごとの設計](../design/settings/README.md) の文書が一つあるため、キーを足すことは設計文書を一つ足すことになる
- **トップレベルのキーの下のまとまりは、本文を持つ一つのエンドポイントを単位にする**：トップレベルのキーはエンドポイントではなく設定画面か API のまとまりで分けるため、一つのエンドポイントの設定が二つのトップレベルのキーに分かれることがある（リポジトリのエンドポイントの `security_and_analysis` は `security` に置く）。その下では、項目が一つでもまとまりを作る（`access.access_level`、`artifact_and_log_retention.days`）。複数のエンドポイントを一つのまとまりにしない。設定画面で同じ欄にあるか、パスが同じ語で始まるかは、まとめる理由にならない
- **まとまりは、トップレベルのキー（リポジトリリソースでは要素）の直下に並べる**：別の設定の中に入れ子にするのは、親の設定が特定の値のときにだけ存在する設定に限る（`allowed_actions: selected` のときの `selected_actions`、`mode: selected` のときの `patterns`）。パスの上で別のエンドポイントの下にあるかは、階層に使わない（`/actions/permissions/workflow` の `workflow_permissions` は `permissions` と並べる）
- **名前は、パスの最後の部分の `-` を `_` にして、そのまま使う**：GitHub がパスで略した語も略したまま書く（`/actions/permissions/fork-pr-workflows-private-repos` の `fork_pr_workflows_private_repos`）。キーからそのまま REST API のドキュメントを検索できるようにするためである。最後の部分だけでは設定を特定できないときに限り、reco が名付け（4章）、7章の表に書く。特定できないとは、最後の部分がその親の部分に修飾されて初めて設定を指し、親の部分を外すと、ほかの設定やより広い対象を指すように読める場合をいう（`/actions/oidc/customization/sub` の `sub`、`/actions/permissions/workflow` の `workflow`）。上の規則でまとまりを親のまとまりと並べると、パスの上の親の部分が外れるため、この場合に当たるかを確かめる
- **API の平らなフィールドを入れ子にするのは、設定グループを作るときに限る**：共通の接頭辞をまとまりのキーにし、残りを子のキーにする（`squash_merge_commit_title` と `squash_merge_commit_message` の `squash_merge_commit.title` と `squash_merge_commit.message`）。子のキーに接頭辞を戻せば API の名前になるため、対応表が要らない
- **API が入れ子で持つ構造は、そのまま写す**：`conditions.ref_name.include`、`rules[].parameters` のように、API の本文が入れ子にしているものは同じ階層に置く
- **取得の応答と更新の本文で形が違うときは、更新の本文の形に合わせる**：Environment の `wait_timer` と `prevent_self_review` は、取得の応答では保護ルールの配列の中にあるが、更新の本文では Environment の直下にあるため、Environment の直下に置く
- **リポジトリの取得の応答のフィールドに現れる値は、専用のエンドポイントで更新しても `general` の設定のキーにする**：値の更新がリポジトリのエンドポイントと別のエンドポイントにあっても、同じ値がリポジトリの取得の応答（`GET /repos/{owner}/{repo}`）のフィールドとして現れるなら、エンドポイントのまとまりを作らず、`general` の直下に設定のキーとして置く。名前は、2.1節の「API が同じ設定に複数の名前を持つとき」の規則で選ぶ。この規則は、まとまりを本文を持つエンドポイントの単位で作る規則と、更新の本文の形に合わせる規則より優先する。利用者は、その値をリポジトリの属性として画面で見ている。専用のエンドポイントの本文が値を包むだけのフィールドを持っていても、そのフィールド名は画面に現れない。もし子のキーとして残せば、利用者が覚える語が増える
- **`security` の下では、機能の系統で入れ子にしない**：GitHub は、セキュリティ機能の細目を、`secret_scanning_push_protection` や `secret_scanning_delegated_bypass` のように、機能名を接頭辞にした平らなフィールド名で足している（[GitHub リポジトリ API 仕様](../research/repositories.md) の `security_and_analysis`）。reco も、機能の系統（Secret scanning、Code scanning など）をまとまりのキーにせず、GitHub のフィールド名と同じ `<機能>_<細目>` の形で `security` の直下に並べる。エンドポイントのパスが系統の語で始まり（`/code-scanning/...`）、最後の部分だけでは設定を特定できないときも、系統の語を接頭辞として足した平らな名前にする。もし系統で入れ子にすれば、GitHub があとから `security_and_analysis` に足す細目を API の名前のまま置けず、名前を API から外すか、入れ子と平らな名前を混ぜることになる。同じ系統の設定は、YAML 設定仕様の表と `show` の出力で隣り合わせに並べ、見通しを補う

> [!NOTE]
> `security` の規則は、CodeQL の Default setup（`/code-scanning/default-setup`）を足すときに、入れ子の `code_scanning.default_setup` と平らな `code_scanning_default_setup` を比べて決めました。入れ子のほうが YAML の上でまとまって見え、Code scanning の設定が増えたときにも整理しやすく見えます。それでも平らな名前を選んだのは、GitHub 自身がセキュリティ機能の細目を平らな接頭辞つきの名前で足し続けているためです。もし入れ子にすれば、GitHub があとから足す細目の名前と reco のキーがずれます。また、`secret_scanning` はすでに真偽値の設定のキーで、まとまりにできないため、Code scanning だけが入れ子になります。
>
> この判断の根拠は、GitHub がその領域の名前を平らに付けているという事実だけです。ほかの領域で、パスが同じ語で始まる設定を `<語>_<細目>` の平らな名前に寄せる理由にはなりません。ほかの領域は、エンドポイントを単位にするまとまりと、パスの最後の部分の名前の規則に従います。ほかの領域に同じ形を当てるのは、GitHub がその領域でも同じように平らな名前を付けていると GitHub API 仕様で確かめ、本ドキュメントに規則を足したときに限ります。

## 4. reco が名付けるキー

3章の規則で名前が決まらないまとまりのキー（`security`、`oidc_subject`）、reco 固有の概念のキー、値の形を変えたために API に対応する名前がないキー（5.2節）は、reco が名付けます。GitHub の名前に寄せられないぶん、reco の中で表記をそろえます。

- **表記**：snake_case で書き、語を略さない。シーケンスのキーは複数形にする
- **衝突の回避**：同じ親の中で、API のフィールド名と同じ語を別の意味で使わない
- **reco 固有の概念は種類をまたいで同じ形にする**：存在しないことの宣言は、Repository Variable、Environment Variable、Ruleset のどれでも `state: absent` と書く。リポジトリリソースの種類を足して存在しないことの宣言を受け付けるときも、同じキーと値を使う
- **識別子は `name` にそろえる**：一覧の要素を名前で指すキーは、リポジトリリソースの要素の `name` と同じ語にする。リポジトリ指定も、値が API の `full_name` に当たる `OWNER/REPO` の形でも、キーは `repositories[].name` とする。要素を指すキーが一覧ごとに違うと、利用者がどのキーで要素を指すかを一覧ごとに覚えることになるため

reco 固有の概念のキーは、概念そのものを [ドメインモデル](../design/domain.md) か YAML 設定仕様が定めてから足します。GitHub に対応がない以上、キーの意味を確かめられる場所は reco の文書だけになるためです。

## 5. 値

値も、キーと同じく API の表記を写すことを基本にします。

- **列挙値は API の表記のまま書く**：大文字小文字と区切りを変えない（`PR_TITLE`、`local_only`、`User`、`RepositoryRole`、`~DEFAULT_BRANCH`）。設定ごとに表記がそろわないのは API を写した結果であり、reco はそろえない
- **受け付ける値を絞っても、値の名前は変えない**：`access_level` の `organization`、`enforcement` の `evaluate`、担当者の `Team` を受け付けないのは YAML 設定仕様の判断であり、受け付ける値は API の値のまま書く
- **ID は API の ID のまま書く**：担当者の `id`、Bypass の `actor_id` のように、API が数値の ID で指すものは、login やロール名に読み替えない

### 5.1 API の表現が YAML の値にならない設定

API が、利用者が YAML に書く値でない形で状態を表すときは、状態を真偽値で表します。キー名は2章の規則で決めた設定の名前のままにします。

- **状態のオブジェクト**：`security_and_analysis` の項目は `status` に `enabled` か `disabled` を持つオブジェクトである。reco は `secret_scanning: true` のように真偽値で書く
- **エンドポイントへの操作**：Dependabot alerts、Dependabot security updates、Private vulnerability reporting は、エンドポイントへの `PUT` で有効に、`DELETE` で無効にし、更新の本文を持たない。reco はこれらも真偽値で書く

### 5.2 API が `null` やフィールドの組で表す状態

reco はどの位置でも `null` を受け付けません（YAML 設定仕様 14.1節）。このため、API が `null` で表す状態には名前のある値を与えます。名前は、公式ドキュメントがその状態を説明する語から取ります。

値が自由な文字列の設定は例外で、API が `null` で表す「値がない」状態を空文字列で書きます。どの文字列も実際の値になり得るため、名前のある値を与えると、その文字列を値にする宣言と区別できなくなるためです。空文字列で書けるのは、GitHub が空文字列と `null` を同じ状態として扱うことを GitHub API 仕様で確かめた設定に限ります。`general.description` と `general.homepage` がこれに当たります（[GitHub リポジトリ API 仕様](../research/repositories.md) 4章）。

API が複数のフィールドの組で一つの状態を表し、組の中に GitHub が受け付けない組み合わせがあるときは、一つの列挙値にまとめてよいことにします。受け付けない組み合わせを、宣言の形の上で書けなくするためです。まとめた列挙のキーは reco が名付け（4章）、値は API のフィールド名から取ります。API のフィールド名が2.2節の1つ目の条件に当たるときは、設定画面の選択肢の名前から取ります。

まとめるときも、設定のキーは API の名前のままにします（`deployment_branch_policy`）。5.1節と同じく、キーが表す設定は変わらず、値の形だけが変わるためです。まとめたフィールドの名前（`protected_branches`、`custom_branch_policies`）は、子のキーとして残しません。もし `protected_branches` を真偽値のキーとして残したまま列挙と並べれば、API と同じ名前のキーが API と違う規則で読まれ、公式ドキュメントで調べた利用者が意味を取り違えます。

`deployment_branch_policy.mode` が、この二つの規則を当てはめた例です。API の `deployment_branch_policy` は、`null`、`protected_branches: true`、`custom_branch_policies: true` のどれかで、二つのフィールドをともに `true` にする組は受け付けません。reco はこれを `mode` の三つの値にまとめます（値の由来は7章）。

## 6. 省略と一覧の読み方

項目を省略したときの扱いと一覧の読み方は、名前と違い、GitHub の名前との対応を切らずにそろえられるため、設定をまたいで次の規則でそろえます。

### 6.1 値を構成する項目の省略

設定の省略は管理範囲外を意味します（YAML 設定仕様 2章）。複数の項目で一つの値を表すもの（設定グループと、Ruleset のように中身の全体を一つの値とするリポジトリリソース）の項目を省略できるのは、次の二つをともに満たすときに限ります。

- **GitHub が、省略した項目を送らない更新を受け付ける**：マージメッセージの `title` と `message` は、GitHub が片方だけの更新を拒否することがあるため、省略できない
- **宣言を適用しても、省略した項目の値を GitHub が変えない**：`oidc_subject.use_immutable_subject` は、省略しても GitHub が保存された値を保つため、省略できる。`selected_actions` の3項目と `fork_pr_workflows_private_repos` の4項目は、許可ポリシーや Fork からの実行の可否を変える更新で GitHub が残りの項目を変えることがあるため、省略できない。Ruleset のルールの `parameters` は、`rules` を置き換える更新で GitHub が送らなかったパラメータを既定値に戻すため、どれも省略できない

2つ目の条件を求めるのは、省略を管理範囲外と読んだ利用者の期待を守るためです。もし GitHub が適用の中で変える項目の省略を許せば、その項目は管理範囲外にならず、利用者が書かなかった値に変わります。どちらの条件に当たるかは、GitHub API 仕様の確認事項から決め、確かめられない項目は省略できないことにします。

### 6.2 一覧の読み方

シーケンスの値には、YAML 設定仕様 2.1節が定める二つの読み方があり、新しいシーケンスはどちらかに分類します。

- **リポジトリリソースの一覧**：要素の一つ一つが、親の設定から独立して GitHub 上に存在し続けるリポジトリリソースを表す一覧（`environments`、`rulesets` など）。書いた名前だけを管理し、要素を消しても削除しない
- **値の一覧**：一覧の全体が一つの設定の値になる一覧（`patterns_allowed`、`deployment_branch_policy.patterns` など）。宣言した一覧が適用後の一覧になり、宣言にない要素はなくなる

GitHub が要素ごとに作成と削除のエンドポイントを持つかは、分類の基準になりません。`deployment_branch_policy.patterns` の要素は GitHub 上で一つずつ作られますが、方式を `selected` から変えると GitHub がすべて消すため、デプロイ元制限という一つの設定の値の一部として扱い、値の一覧に分類します。

要素が `name` のキーを持つかも、分類の基準になりません。`deployment_branch_policy.patterns[].name` は API のフィールド名で、値の一覧の要素のキーです。読み方の違いはキーの名前に表れないため、利用者ガイドの [Configuration Reference](../user-guide/ja/configuration-reference.md) は、一覧ごとにどちらの読み方かを、キーの表の値の列に示します。

## 7. API の名前と異なる現行のキーと値

次の表は、API の名前と異なる現行のキーと値の由来です。表にない設定のキーとリポジトリリソースのキーは、2.1節の規則で API の名前をそのまま使っています。

| YAML の名前 | API の名前 | 由来と理由 |
|---|---|---|
| `security.dependabot_alerts` | エンドポイント `vulnerability-alerts` | 機能名「Dependabot alerts」（2.2節）。値はエンドポイントへの操作を真偽値にしたもの（5.1節） |
| `security.dependabot_security_updates` | エンドポイント `automated-security-fixes`、`security_and_analysis.dependabot_security_updates` | API の二つの名前のうち、機能名に近い後者（2.1節）。値はエンドポイントへの操作を真偽値にしたもの（5.1節） |
| `security.secret_scanning`、`security.secret_scanning_push_protection` | `security_and_analysis.secret_scanning.status`、`security_and_analysis.secret_scanning_push_protection.status` | 項目名のまま、`status` のオブジェクトを真偽値にしたもの（5.1節） |
| `security.private_vulnerability_reporting` | エンドポイント `private-vulnerability-reporting` | パスの語（2.1節）。値はエンドポイントへの操作を真偽値にしたもの（5.1節） |
| `general.squash_merge_commit.title`、`.message` と `general.merge_commit.title`、`.message` | `squash_merge_commit_title`、`squash_merge_commit_message`、`merge_commit_title`、`merge_commit_message` | 設定グループを作るための入れ子（3章） |
| `environments[].deployment_branch_policy.mode` | `deployment_branch_policy` の `protected_branches` と `custom_branch_policies` の組、または `null` | フィールドの組を一つの列挙にまとめた、reco が名付けたキー（5.2節） |
| `mode` の値 `all` | `deployment_branch_policy: null` | 公式ドキュメントが `null` を「すべてのブランチを許可する」と説明する語（5.2節） |
| `mode` の値 `protected_branches` | `protected_branches: true` | フィールド名（5.2節） |
| `mode` の値 `selected` | `custom_branch_policies: true` | 公式ドキュメントの選択肢は「No restriction」「Protected branches only」「Selected branches and tags」で、`custom_branch_policies` は選択肢に現れず、API の名前から選択肢を特定しにくい（2.2節）。`selected` は選択肢「Selected branches and tags」の語 |
| `general.description` と `general.homepage` の値 `""` | `null`（`homepage` は `""` も） | 自由な文字列の設定の「値がない」状態は、名前のある値を与えず空文字列で書く（5.2節） |
| `general.topics` | 更新の本文の `names`（エンドポイント `PUT /repos/{owner}/{repo}/topics`）、リポジトリの取得の応答の `topics` | 同じ値がリポジトリの取得の応答の `topics` に現れるため、`topics.names` のまとまりを作らず `general` の直下に置いた（3章）。API の二つの名前のうち、機能名「Topics」に近い `topics` を使う（2.1節）。値は値の一覧（6.2節） |
| `environments[].deployment_branch_policy.patterns` | 一覧の応答の `branch_policies`（エンドポイント `deployment-branch-policies`） | `branch_policies` は設定画面と機能の説明文書に現れず、機能の説明文書は要素を「名前のパターン」と呼び、REST API のドキュメントも要素を「name pattern」と説明する（2.2節）。`patterns` はその語から取った |
| `repositories`、`repositories[].name` | 対応するキーはない。`name` の値の `OWNER/REPO` は、リポジトリの取得の応答の `full_name` に当たる | 宣言の対象を表す reco 固有の概念のキー（4章）。`name` は、ほかの一覧の要素を指す `name` と同じ語にそろえた（4章） |

まとまりのキーのうち、名前がパスの最後の部分のままでないものの由来は次のとおりです。表にないまとまりのキー（`actions`、`actions.permissions`、`actions.access`、`actions.artifact_and_log_retention` など）は、3章の規則でパスの最後の部分をそのまま使っています。

| YAML の名前 | 由来 |
|---|---|
| `general` | 設定画面の「General」ページ。設定はリポジトリのエンドポイント（`/repos/{owner}/{repo}`）の本文にあり、パスに使える語がない |
| `actions.oidc_subject` | パス `/actions/oidc/customization/sub` の最後の部分 `sub` だけでは設定を特定できないため、`oidc` を足し、`sub` を略さずに書いた（4章） |
| `actions.workflow_permissions` | パス `/actions/permissions/workflow` の最後の部分 `workflow` は、親の部分 `permissions` を外すとワークフロー全般の設定に読めるため、外れた `permissions` を後ろに足した。設定画面の欄の名前「Workflow permissions」と同じ語で、REST API の操作の題名「Set default workflow permissions for a repository」にも現れる |
| `security` | reco が名付けた。リポジトリのエンドポイントの `security_and_analysis`、`vulnerability-alerts`、`automated-security-fixes`、`private-vulnerability-reporting`、`code-scanning/default-setup` にまたがるセキュリティ機能の設定をまとめる |
| `security.code_scanning_default_setup` | パス `/code-scanning/default-setup` の最後の部分 `default-setup` は、親の部分 `code-scanning` を外すと、どの機能の既定の構成かを特定できないため、`security` の下の規則（3章）で系統の語 `code_scanning` を接頭辞として足した。公式ドキュメントの題名「Configuring default setup for code scanning」と、設定画面の「CodeQL analysis」の行で選ぶ「Default」に現れる語である |

## 8. キーか値を足すか変えるときの確認

キーか値を足すか変えるときは、YAML 設定仕様を直す同じ変更で、次の点を確かめます。レビューでも同じ点を確かめます。

1. 2章のどの種類のキーかを決め、その種類の規則で名前を決めたか
2. Web 画面の項目名から、そのキーにたどり着けるか。たどり着けなければ、2.2節に当たるかを確かめる
3. 設定のキーとリポジトリリソースのキーが API の名前と違うなら、2.2節の二つの条件をともに満たすか。満たさなければ API の名前に戻す
4. 列挙値が API の表記のままか。値の形を変えたなら、5.1節か5.2節のどちらに当たるか
5. reco が名付けたキーが、4章の表記に従い、既存の reco 固有の概念のキーと同じ形か
6. 値を構成する項目に省略できるものを定めたなら、6.1節の二つの条件をともに満たすか。シーケンスを足したなら、6.2節のどちらの一覧かを決め、YAML 設定仕様と利用者ガイドに書いたか
7. API の名前と異なる名前を足したなら、7章の表に由来と理由を足したか。名前を API の名前に戻したなら、表から消したか

API の名前を確かめるときは [GitHub API 仕様](../research/README.md) を読み、必要な名前が書かれていなければ、公式ドキュメントか GitHub REST API の実際の動作で確かめて、GitHub API 仕様に追記してから使います（[ドキュメント規約](docs-policy.md) の「GitHub の事実と reco の判断を分ける」）。公式ドキュメントに記載のないフィールドの名前を確かめられることと、そのフィールドを管理の単位として安全に扱えることは別で、後者は設定ごとに人間が決めます。由来に書く設定画面の項目名も、GitHub API 仕様に書かれたものを使います。

## 9. 設定ファイルの JSON Schema

[設定ファイルの JSON Schema](../../schema/configuration.schema.json) は、YAML 設定仕様のキー、型、許容値を、エディターが補完、説明の表示、誤りの指摘に使える形にしたものです。正本は YAML 設定仕様で、Schema はそこから手で導きます。入力検証は YAML のノードを手続きで読み、キーの集合と許容値が Go の型から決まらないため、Schema を生成しません。

Schema が約束するのは一つで、 **reco が受け付ける設定ファイルを、Schema は拒否しません** 。逆は約束しません。Schema に通る設定ファイルを reco が拒否することはあり、最終の検証は `reco plan` が行います。この約束のもとで、規則ごとの扱いを次のとおりにします。

| 規則 | Schema での扱い |
|---|---|
| マッピングのキーの集合 | 表す。すべてのマッピングに `additionalProperties: false` を付ける |
| 値の型と `null` の拒否 | 表す。すべての値に `type` を一つだけ書き、型に `null` を含めない。シーケンスには `items` を書き、要素の型も決める。ルールの要素の `parameters` だけは `type` を書かず、ルール型ごとの `then` が型を決める |
| 許容値の一覧、整数の範囲、`state: absent` | 表す。整数の範囲は、入力検証が確かめる範囲だけを書き、リポジトリごとに決まる上限（保持する日数など）は書かない。リポジトリリソースの要素の `state` は、`absent` だけの `enum` で書く |
| 必須のキー | 無条件に必須のキーは表す。リポジトリリソースの要素で、`state` を書かないときだけ必須になるキー（Variable の `value` など）は、`if` と `else` で表す。ほかのキーの値で必須かどうかが変わるキー（`use_default` が `false` のときの `include_claim_keys` など）は、必須にしない。Ruleset のルールの `parameters` だけは例外で、ルール型（`type` の値）ごとの `if` と `then` で、必須か書けないかを表す |
| 空を拒否するシーケンスとマッピング、同じ要素の重複 | 表せるものは表す（`minItems`、`minProperties`、`uniqueItems`）。マッピングを要素に持つシーケンスの `uniqueItems` は、入力検証が要素の全体の一致で重複を判定するときだけ書く。一部のキーで判定する重複（Ruleset の同じ `type` のルールなど）は表さない |
| 名前と値の形（空白、文字の種類、長さ） | 規則ごとに、正規表現一つで正確に書ける規則だけ表す。書けない規則は表さない。長さだけの規則は `maxLength` で書く |
| 複数のキーにまたがる組み合わせ | 表さない。ほかのキーの値で受け付ける値が変わるキー（Ruleset の `target` で変わる ref 名のパターンや `bypass_mode` など）には、場合ごとに受け付ける値をすべて合わせた集合を書く |
| 大文字小文字や正規化を経て同じとみなす名前の重複 | 表さない |
| YAML の書き方の規則（真偽値の表記、アンカー、エイリアス、マージキー、タグ、キーの重複） | 表せない。エディターの YAML パーサーが決める |

組み合わせを表さないのは、Schema と入力検証の二か所で同じ規則を保つ費用が、エディターで得られる指摘に見合わないためです。組み合わせの誤りは、`reco plan` が対象と理由を示して拒否します。

Schema は、リポジトリのファイルの URL で配布します。リリースのタグを指す URL が、そのバージョンの reco に合う Schema です。

```text
https://raw.githubusercontent.com/tmknom/reco/<タグ>/schema/configuration.schema.json
```

利用者は、設定ファイルの先頭のコメント（`# yaml-language-server: $schema=<URL>`。JetBrains の IDE では `# $schema: <URL>`）でこの URL を指定します。バージョンを固定しない URL を案内しないのは、Schema が未知のキーを拒否し、バージョンがずれると誤った指摘が出るためです。Schema が古いと新しいキーを誤りと示し、新しいと reco が受け付けないキーを補完に出します。

Schema は次の規則で書きます。

- **draft-07 で書く**：読み手はエディターで、SchemaStore の規約は IDE の対応を理由に draft-07 を勧めている。[JSON 出力の JSON Schema](../../schema/json-output.schema.json)（draft 2020-12）とは読み手が違うため、draft が分かれる
- **`$id` を書かない**：配布の URL はバージョンごとに違い、コミットの時点のファイルに、その URL を書けない
- **すべてのマッピングに `additionalProperties: false` を付ける**：SchemaStore の規約は機械的に付けないよう求めるが、その理由は Schema がツールの版に遅れることにある。reco は未知のキーを拒否し、Schema はバージョンを合わせて使うため、綴りの誤りを指摘できるほうを選ぶ
- **`description` を英語で書く**：内容は、そのキーが決めること、GitHub の設定画面の項目名、GitHub REST API のドキュメントの URL である。項目名と URL は GitHub API 仕様に書かれたものだけを使う（[ユーザーガイドの執筆規約](user-guide-policy.md) の「出力例と設定画面の項目名」と同じ規則である）。英語にするのは、reco のメッセージと JSON 出力の Schema の説明が英語のためである。エディター固有のキーワード（`markdownDescription` など）は使わない
- **`pattern` は、draft-07 の仕様が勧める書き方だけを使う**：文字、文字クラスと範囲、否定の文字クラス、量指定子、`^` と `$`、グループと選択に限り、先読み、`\s`、`\x` などのエスケープ、Unicode の性質を使わない。制御文字は、JSON の文字列のエスケープ（`\u0000` など）で書く。仕様は `pattern` を ECMA 262 の正規表現として読むよう定め、この書き方に限ることを勧めている。エディターの正規表現と、reco のテストが使う Go の正規表現は方言が違い、勧められた書き方の外では読み方が分かれ得るためである
- **`state` を書かないときだけ必須になるキーは、`if` と `else` で表す**：要素のスキーマに `"if": {"required": ["state"]}` と、必須になるキーを挙げた `"else": {"required": [...]}` を書き、`then` は書かない。条件を `state` の値ではなくキーの有無で書くのは、入力検証が `state` を書いたかどうかで必須のキーを決め、値は `state` そのものの誤りとして別に確かめるためである。必須にしない書き方を選ばないのは、値を書き忘れた要素を Schema が拒否できなくなるためである
- **ルールの `parameters` は、ルール型ごとの `if` と `then` で表す**：ルールの要素のスキーマの `allOf` に、ルール型ごとに一つ、`"if": {"required": ["type"], "properties": {"type": {"const": "<ルール型>"}}}` と `then` の組を書く。`parameters` を持つルール型の `then` は、`parameters` を必須にし、そのルール型のキーだけを持つマッピングを書く。持たないルール型の `then` は、`"properties": {"parameters": false}` で `parameters` を拒否する。ほかのキーの値による条件をここだけ書くのは、ルール型が `parameters` のキーの集合を決めるためである。全部のルール型のキーを一つのマッピングにまとめると、ルール型に合わないキーを未知のキーとして拒否できなくなる。`if` に `required` を書くのは、書かないと、`type` を書き忘れたルールにすべての `then` が当たるためである。ルールの要素のスキーマの `properties` には、`parameters` を `description` だけで置く。`additionalProperties: false` は同じスキーマの `properties` だけを見るため、名前を置かないと、`then` が受け付けた `parameters` も未知のキーとして拒否される
- **同じ形を `$ref` と `definitions` で共有しない**：Repository Variable と Environment Variable の要素のように同じ形が二か所にあっても、それぞれの位置に書く。draft-07 は `$ref` の隣のキーワードを無視するため、共有すると、位置ごとに違う `description`（何の Variable か、REST API のドキュメントの URL）を書けなくなる

Schema とキーの集合、許容値が食い違えば、`internal/configuration` のテストが失敗します。

## 10. References

- [YAML 設定仕様](../spec/configuration.md)：キー、型、許容値の正本
- [設定ファイルの JSON Schema](../../schema/configuration.schema.json)：YAML 設定仕様のキー、型、許容値をエディター向けにしたもの
- [Constitution](../CONSTITUTION.md)：現在の状態と変更内容の理解を優先する原則
- [ドキュメント規約](docs-policy.md)：情報の置き場所を決める原則と、GitHub API の事実を参照する向き
- [GitHub リポジトリ API 仕様](../research/repositories.md)：`general` と `security` の API の名前
- [GitHub Actions 権限 API 仕様](../research/actions-permissions.md)：`actions` のエンドポイントのパスとフィールド名
- [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md)：`deployment_branch_policy`、`reviewers`、保護ルールの `type`、設定画面の選択肢
- [GitHub デプロイ元パターン API 仕様](../research/deployment-branch-policies.md)：パターンの `name` と `type`
- [GitHub Actions OIDC API 仕様](../research/actions-oidc.md)：`use_immutable_subject` を省略した更新での値の保持
- [GitHub Rules API 仕様](../research/rules.md)：`rules` を置き換える更新で、送らなかったパラメータが既定値に戻ること
