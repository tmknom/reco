# General の設計

設定宣言の `general`（[YAML 設定仕様](../../spec/configuration.md) 3章）に属する設定の設計を定めます。文書の構成は [設定ごとの設計](README.md) に従います。

## 設定と管理の単位

| 日本語 | 英語 | 意味 |
|---|---|---|
| リポジトリ一般設定 | General | Pull Request の Auto-merge の許可やマージ後のブランチ自動削除など、リポジトリ全般の振る舞いに関する設定の領域 |
| マージ方式 | Merge Method | Pull Request をマージする方法の許可。squash merge（`allow_squash_merge`）、merge commit（`allow_merge_commit`）、rebase merge（`allow_rebase_merge`）の3つ |
| 更新後のマージ方式の値 | Merge Methods After Update | 変更計画を適用したあとの各マージ方式の値。宣言したマージ方式は期待値、宣言していないマージ方式は計画時の観測値 |
| 無効のまま残るマージ方式 | Merge Method Left Disabled | 宣言されておらず、計画時に無効だったマージ方式。更新後にすべてのマージ方式が無効になる変更予定の、適用不能の理由に添える |
| マージメッセージ | Commit Message Default | squash merge と merge commit のそれぞれについて、GitHub がコミットメッセージの既定にするタイトル（title）と本文（message）の選び方の組。squash merge は `squash_merge_commit_title` と `squash_merge_commit_message`、merge commit は `merge_commit_title` と `merge_commit_message`。本文は組の一部で、マージメッセージ全体ではない。rebase merge にはない |
| 対応するマージ方式 | Corresponding Merge Method | マージメッセージごとに一つ決まるマージ方式。squash merge のマージメッセージには `allow_squash_merge`、merge commit のマージメッセージには `allow_merge_commit` |
| リポジトリの機能 | Repository Feature | リポジトリの Issues（`has_issues`）、Projects（`has_projects`）、Wiki（`has_wiki`）を有効にするかの3設定 |
| Web コミットのサインオフ必須 | Web Commit Signoff Requirement | GitHub の Web 画面からのコミットに、作成者のサインオフを求めるかの設定（`web_commit_signoff_required`）。コミットの署名を求める設定とは異なる |
| リポジトリの説明 | Repository Description | リポジトリの短い説明の文字列（`description`） |
| Homepage | Homepage | リポジトリについての情報がある URL として GitHub が示す文字列（`homepage`）。GitHub は URL の形を検証しない |
| 値が自由な文字列の設定 | Free-form Setting | リポジトリリソースではない単独の設定で、列挙でない文字列を値に持ち、空文字列が未設定を表すもの。リポジトリの説明と Homepage が当たる。同じ値かは文字列の完全一致で決める。Variable の値は、空文字列でも存在する Variable の値で、未設定を表さないため当たらない |
| 未設定 | Unset | リポジトリの説明と Homepage に値がない状態 |
| Topics | Topics | リポジトリを分類する名前の集合（`topics`） |
| テンプレートリポジトリ | Template Repository | リポジトリをテンプレートとして使えるようにするかの設定（`is_template`） |
| Pull Request の有効状態 | Pull Requests Enablement | Pull Request を有効にするかの設定（`has_pull_requests`） |
| Pull Request の作成制限 | Pull Request Creation Policy | Pull Request を作成できる人の範囲（`pull_request_creation_policy`）。全員（`all`）か共同作業者だけ（`collaborators_only`） |

General の管理の単位は、単独の16設定と、二つのマージメッセージです。3つのマージ方式は設定グループではなく、一部だけを宣言できます。`allow_update_branch` はマージ方式に数えません。マージメッセージは、squash merge と merge commit のそれぞれがタイトルと本文からなる設定グループで、省略できる項目はありません。GitHub が更新で受け付けるタイトルと本文の組み合わせは限られ（[GitHub リポジトリ API 仕様](../../research/repositories.md) 4章）、受け付けない組み合わせの宣言は入力検証で拒否します（[ドメインモデル](../domain.md) の照合結果と適用可能性）。リポジトリの機能の3設定と Web コミットのサインオフ必須は、互いにも、ほかの General の設定とも依存しない単独の設定で、一部だけを宣言できます。

リポジトリの説明と Homepage も、互いにも、ほかの General の設定とも依存しない単独の設定で、値は自由な文字列です。未設定は空文字列で宣言し、観測値と同じ形で持ちます（[ドメインモデル](../domain.md) の管理の単位と管理設定）。GitHub がそのまま保存しない値は入力検証で拒否します（ドメインモデルの照合結果と適用可能性）。説明では、GitHub が更新を拒否する、ほかの文字と一緒に制御文字を含む値と、GitHub が未設定として保存する空白類だけの値がこれに当たり、Homepage では、GitHub が更新を拒否する UTF-8 で4バイトの文字を含む値がこれに当たります（[GitHub リポジトリ API 仕様](../../research/repositories.md) 4章）。拒否する制御文字と空白類の範囲は、GitHub の扱いを確かめた文字より広く取ります（[YAML 設定仕様](../../spec/configuration.md) 3章）。GitHub が拒否する長さは、公式資料が上限を記載していないため入力検証で確かめず、更新操作の失敗にします（ドメインモデルの照合結果と適用可能性）。

Topics も、ほかの General の設定と依存しない単独の設定です。値は名前の集合で、宣言した名前の一覧を、GitHub 上の Topics の全体の期待値とします（[YAML 設定仕様](../../spec/configuration.md) 3章）。一部の名前だけを管理して、ほかの名前を残す形は採りません。GitHub の更新エンドポイントが集合の全体を置き換え、一部の名前だけを足すか外す更新を持たないため、一部だけを管理すると、更新直前の観測値の残りの名前を併送することになるためです（[アーキテクチャ設計](../architecture.md) 5.3節）。同じ値かは、名前の集合で決め、順序と重複を値の違いにしません。GitHub は送った順を保たずに並べて返し、同じ集合を別の順で送っても同じ並びで返すためです（[GitHub リポジトリ API 仕様](../../research/repositories.md) 9章）。GitHub が拒否するか別の値に変えて保存する名前（大文字を含む名前、重複した名前）と、公式資料が記載する上限を超える名前と件数は、入力検証で拒否します（ドメインモデルの照合結果と適用可能性）。

テンプレートリポジトリも、ほかの General の設定と依存しない単独の設定です。

Pull Request の有効状態と Pull Request の作成制限も、互いにも、ほかの General の設定とも依存しない単独の設定で、片方だけを宣言できます。GitHub は、Pull Request が無効のあいだも作成制限の更新を受け付けて保持し、有効に戻したあとも残します（[GitHub リポジトリ API 仕様](../../research/repositories.md) 4章）。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-005` | Functional Requirement |

## 観測

General は、どの観測も最初に送る `GET /repos/{owner}/{repo}`（[GitHub API 通信の設計](../github-access.md) 2.2節）の応答から読むため、どの観測も General を含みます。取得条件を持たず、General の照合結果に比較不能が生じるのは、マージメッセージか Pull Request の作成制限が知らない値のときと、Web コミットのサインオフ必須、Topics、テンプレートリポジトリ、Pull Request の有効状態、Pull Request の作成制限のどれかの値が返らなかったとき（どれも後述）だけです。

トークン所有者が Write 以上のロールを持たないリポジトリでは、応答から、マージ方式、`allow_update_branch`、`delete_branch_on_merge`、`allow_auto_merge` の6設定と、マージメッセージの4項目がそろって欠けます（[GitHub リポジトリ API 仕様](../../research/repositories.md) 1.1）。この欠落は取得条件による観測不能にせず、観測操作の失敗とします。原因は権限の不足であり、観測不能として `plan` を進めても、同じ権限では更新できないためです。

`has_issues`、`has_projects`、`has_wiki`、`web_commit_signoff_required` は、Write 以上のロールを持たないリポジトリでも値とともに返ります（同 1.1）。公式の仕様で必須の `has_issues`、`has_projects`、`has_wiki` の欠落は、取得契約に適合しない応答です。省略を許される `web_commit_signoff_required` の欠落は、Web コミットのサインオフ必須だけを、省略を許された値が返らなかったことを理由とする観測不能にします（[GitHub API 通信の設計](../github-access.md) 2.1節）。

マージメッセージの4項目は、GitHub が値を足し得る列挙として読みます（GitHub API 通信の設計 2.1節）。タイトルか本文のどちらかが reco の知らない文字列なら、その方式のマージメッセージだけを、値が知らない値であることを理由とする観測不能にします。もう一方の方式のマージメッセージと、ほかの General の設定は観測値を持ちます。General は設定の領域に分かれず、どの観測も、`PATCH` の応答の確かめも同じ応答を読むため、知らない値を観測操作の失敗にすると、その値と関係のない設定の `plan` と `apply` まで止まるためです。

`show` では、知らない値のマージメッセージについて、知らない値でない側の項目も示さず、その方式のマージメッセージの全体をコメントにします。マージメッセージは省略できる項目のない設定グループで、片方の項目だけを示すと設定宣言として読めないためです。

マージメッセージは、対応するマージ方式が無効のあいだも観測値を持ちます。GitHub は、無効のあいだも値を保持して返すためです（同 4章）。GitHub が更新で受け付けるタイトルと本文の組み合わせは限られますが（同 4章）、タイトルと本文がどちらも reco の知る値なら、観測値は返った組のまま持ちます（[ドメインモデル](../domain.md) の現在状態・観測結果・観測失敗）。

`description` と `homepage` は、Write 以上のロールを持たないリポジトリでも値とともに返り（同 1.1）、公式の仕様で必須のため、欠落は取得契約に適合しない応答です。`null` は欠落ではなく、未設定を表す値として読みます。GitHub は未設定の説明を `null` で返し、Homepage は空文字列と `null` を区別して保存しますが、二つのときのリポジトリのページに違いはありません（同 4章）。そのため reco は、`null` と空文字列をどちらも未設定とし、観測値では空文字列の一つの形で持ちます（ドメインモデルの管理の単位と管理設定）。未設定でない値は、前後の空白も制御文字も GitHub が返したまま持ちます。GitHub は Homepage に制御文字を含む値を保存するためです（同 4章）。

`topics`、`is_template`、`has_pull_requests`、`pull_request_creation_policy` も権限によらず値とともに返りますが（同 1.1）、公式の仕様が省略を許すため、欠落は、その設定だけを、省略を許された値が返らなかったことを理由とする観測不能にします（GitHub API 通信の設計 2.1節）。欠落を `false`、`all`、空集合とは読みません。`pull_request_creation_policy` は GitHub が値を足し得る列挙として読み、reco の知らない文字列なら、Pull Request の作成制限だけを、値が知らない値であることを理由とする観測不能にします。

Topics は、`GET /repos/{owner}/{repo}` の `topics` から読み、専用の取得（`GET /repos/{owner}/{repo}/topics`）は送りません。二つの取得は集合が一致し、並びだけが違い得るためです（同 9章）。Topic の名前は列挙にせず文字列のまま、GitHub が返した順と重複を保って持ちます。`null` の要素は取得契約に適合しない応答です。

Pull Request の作成制限は、Pull Request が無効のあいだも観測値を持ちます。GitHub は、無効のあいだも値を保持して返すためです（同 4章）。

`show` は、リポジトリの説明と Homepage を値の行で示し、未設定は `""` と示します。設定宣言は `null` を受け付けず（[YAML 設定仕様](../../spec/configuration.md) 14.1節）、表示をそのまま設定宣言として読めるようにするためです。Topics も値の行で、GitHub が返した順に示し、空集合は `[]` と示します。テンプレートリポジトリ、Pull Request の有効状態、Pull Request の作成制限も値の行で示します。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-004` | Functional Requirement |
| `alignment` | `QR-002` | Quality Requirement |
| `grounding` | [GitHub リポジトリ API 仕様](../../research/repositories.md) | Repository File |

## 適用可能性と副作用

マージ方式を無効にする変更予定は、更新後のマージ方式の値が3つとも `false` になるとき、適用不能です。無効にする変更予定が複数あれば、どれも適用不能です。GitHub は3つをすべて無効にする `PATCH` を `422` で拒否し、どのマージ方式の値も変えないためです（[GitHub リポジトリ API 仕様](../../research/repositories.md) 4章）。これは、GitHub が値の組み合わせを受け付けない場合（[ドメインモデル](../domain.md) の照合結果と適用可能性）に当たり、適用不能の理由に無効のまま残るマージ方式を添えます。3つとも `false` の宣言は入力検証で拒否するため、この適用不能は無効のまま残るマージ方式を少なくとも一つ伴います。直し方には、無効のまま残るマージ方式のどれかを有効にする宣言を示します。利用者が宣言した無効化を取り下げずに、全無効を避けられるためです。

マージメッセージの変更予定は、更新する時点で対応するマージ方式が有効と見込めるときに限り適用可能です。GitHub は、対応するマージ方式が無効のあいだもマージメッセージを値とともに返しますが、更新は `422` で拒否して値を変えないためです（GitHub リポジトリ API 仕様 4章）。これは、別の設定が有効なあいだに限って更新を受け付ける場合（[ドメインモデル](../domain.md) の照合結果と適用可能性）に当たり、対応するマージ方式に当てると次の表になります。

| 対応するマージ方式の計画時の観測 | 対応するマージ方式の宣言 | 不一致のマージメッセージの変更予定 |
|---|---|---|
| 有効 | なし、または `true` | 適用可能 |
| 有効 | `false` | 適用可能。マージ方式を無効にする前に更新する（論理的な設定変更と更新操作） |
| 無効 | `true` | 適用可能。マージ方式を有効にしたあとに更新する |
| 無効 | なし、または `false` | 適用不能。理由は対応するマージ方式が無効であること |

対応するマージ方式が無効であることによる適用不能の直し方には、対応するマージ方式を有効にする宣言と、マージメッセージの宣言を消すことの二つを示します。前者は上の表の3行目に当たって適用可能になり、後者は変更予定をなくすためです。

対応するマージ方式を無効にする宣言が、全無効のために適用不能になる場合も、マージメッセージの変更予定は上の表のとおり判断します。マージ方式の変更予定が適用不能なため、変更計画の全体は承認の対象になりません。rebase merge の状態は、マージメッセージの適用可能性に関わりません。

マージメッセージと Pull Request の作成制限が、値が知らない値であることを理由に比較不能なら、その変更予定は適用不能です（ドメインモデルの照合結果と適用可能性）。Web コミットのサインオフ必須、Topics、テンプレートリポジトリ、Pull Request の有効状態、Pull Request の作成制限が、省略を許された値が返らなかったことを理由に比較不能なときも、その変更予定は適用不能です（同）。更新後の観測でも値が返らなければ、期待状態と一致したかを確かめられないためです。

`has_wiki` を `true` にする変更予定は適用可能です。GitHub Free のアカウントが所有する非公開リポジトリでは Wiki を利用できず、`has_wiki: true` を送る `PATCH` は `200` を返して値を変えませんが（GitHub リポジトリ API 仕様 4章）、取得の応答は料金プランを含まず、利用できないことを計画の時点で根拠づけられないためです。更新操作の成功のあとの不一致の扱いは、更新方式が定めます。

`is_template` を `true` にする変更予定は適用可能です。公式資料はテンプレートリポジトリが Git LFS に格納したファイルを含められないと記載していますが、そうしたファイルがあるリポジトリへの `is_template: true` の応答は記載がなく、確かめていません（GitHub リポジトリ API 仕様 4章）。reco は Git LFS の利用の有無を観測しないため、計画の時点で根拠づけられないためです。

Pull Request の作成制限の変更予定は、Pull Request が無効のあいだも適用可能です。計画時に無効のときも、同じ `apply` で無効にするときも同じです。GitHub は、無効のあいだの作成制限の更新を `200` で反映し、有効に戻したあとも残すためです（GitHub リポジトリ API 仕様 4章）。そのため、マージメッセージと対応するマージ方式のような、別の設定が有効なあいだに限る適用可能性と実行順の規則を持ちません。

Pull Request の有効状態を無効にする変更予定は、`active` の Ruleset が Pull Request を求めていても適用可能で、注記も添えません。GitHub はこの食い違いをどちら向きにも拒否せず、Pull Request の無効化も、無効のあいだの Ruleset の更新も反映するためです（GitHub リポジトリ API 仕様 4章）。そのため、General の変更計画の確認と設定変更は Ruleset を読みません。食い違いを止めることは、設定の望ましさの評価にもなります（[Constitution](../../CONSTITUTION.md) の Non-Goals。[Rulesets の設計](rulesets.md) のマージ方式との食い違いと同じ扱い）。

ほかの General の変更予定は、ほかの宣言と観測によらず適用可能です。

適用不能の理由は、宣言と計画時の観測値から組み立て、GitHub の応答からは組み立てません。`422` の応答本文の `errors[0].field` は、送ったフィールドにかかわらず `merge_commit_allowed` で、原因のマージ方式を示さないためです（GitHub リポジトリ API 仕様 4章）。対応するマージ方式が無効のときのマージメッセージの拒否でも同じです。

宣言していないマージ方式は、変更前提に含めません。承認のあとに外部主体が宣言していないマージ方式を無効にしていて全無効になる場合も、GitHub が `422` で拒否して値を変えないことを、残る1方式・2方式・3方式を無効にする要求で確かめているためです（GitHub リポジトリ API 仕様 4章）。変更結果は失敗になります。

General の変更予定に、変更に伴う副作用はありません。マージ方式の無効化は、マージメッセージの設定、`allow_auto_merge`、`delete_branch_on_merge` を変えませんでした。マージメッセージを送る要求も、もう一方の方式のマージメッセージ、マージ方式の3項目、ほかの General の設定を変えませんでした（GitHub リポジトリ API 仕様 4章）。リポジトリの機能と Web コミットのサインオフ必須のどれか一つだけを送る要求も、ほかの3つ、マージ関連の10フィールド、Secret scanning の2設定を変えませんでした（同 4章）。リポジトリの説明、Homepage、`is_template`、`has_pull_requests`、`pull_request_creation_policy` のどれか一つだけを送る要求も、ほかの General の設定、`security_and_analysis`、Topics を変えませんでした（同 4章）。

Issues、Projects、Wiki を無効にすると、既存の Issue、Project、Wiki のページを GitHub の画面から利用できなくなります。これは宣言した設定の値が表す状態そのもので、宣言していない設定の値は変わらないため、変更に伴う副作用にも変更予定の注記にも当たらず、変更計画には何も添えません。無効にした Issues を有効に戻すと、無効にする前の Issue が残っていました（同 4章）。Wiki は、無効のあいだも内容が消えず、有効に戻すとページが戻ると公式資料が記載しています。Projects は、無効にしたときの扱いの記載がなく、確かめていません。

Pull Request を無効にしたときも同じで、変更計画には何も添えません。無効のあいだは Pull Request を利用できませんが、有効に戻すと、無効にする前の Pull Request が同じ状態で返りました（同 4章）。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-005` | Functional Requirement |
| `alignment` | `FR-006` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub リポジトリ API 仕様](../../research/repositories.md) | Repository File |

## 論理的な設定変更と更新操作

同じ対象リポジトリのマージ方式の変更予定（1つから3つ）は、一つの更新操作からなる一つの論理的な設定変更にまとめ、期待値を一つの `PATCH` で送ります。merge commit だけが有効なリポジトリで有効な方式を入れ替える宣言（`allow_merge_commit` を `false`、`allow_squash_merge` を `true`）を変更予定ごとに送ると、先に送る無効化が全無効の要求になって `422` で拒否されますが、一つの `PATCH` なら `200` で両方が反映されるためです（GitHub リポジトリ API 仕様 4章）。有効にする方式を先に送る順序で解く案は採りません。後の `PATCH` が完了しなかったとき、変更前にも宣言にもない組み合わせ（両方が有効）が残るためです。変更前提で比べる関係する現在値は、まとめた各マージ方式です。

`delete_branch_on_merge`、`allow_auto_merge`、`allow_update_branch`、リポジトリの機能の3設定、Web コミットのサインオフ必須、リポジトリの説明、Homepage、Topics、テンプレートリポジトリ、Pull Request の有効状態、Pull Request の作成制限の変更予定は、それぞれ一つの更新操作からなる一つの論理的な設定変更です。マージ方式とも互いにも依存せず、まとめる理由がないためです。実行順は YAML 設定仕様の表の並びで、マージ方式をまとめた論理的な設定変更は、まとめたうちで最初のマージ方式の位置に並びます。

二つのマージメッセージの変更予定は、それぞれ一つの更新操作からなる一つの論理的な設定変更です。実行順は原則として表の並び（マージ方式と `allow_update_branch` のあと）ですが、対応するマージ方式を無効にする変更予定があるときは、そのマージメッセージの変更を、マージ方式をまとめた論理的な設定変更の直前へ移します。マージメッセージの更新を、対応するマージ方式が有効な時点に置くためです。対応するマージ方式を有効にする変更予定があるときは、表の並びのままで、マージ方式の変更のあとに実行されます。

| 宣言の例 | 実行順 |
|---|---|
| `allow_squash_merge` を有効にし、`squash_merge_commit` を変える | マージ方式、`squash_merge_commit` |
| `allow_squash_merge` を無効にし、`squash_merge_commit` を変える | `squash_merge_commit`、マージ方式 |
| `allow_squash_merge` を有効、`allow_merge_commit` を無効にし、両方のマージメッセージを変える | `merge_commit`、マージ方式、`squash_merge_commit` |
| `allow_squash_merge` と `allow_merge_commit` を無効にし、両方のマージメッセージを変える | `squash_merge_commit`、`merge_commit`、マージ方式 |

移す先を、対応するマージ方式の位置ではなく、マージ方式をまとめた論理的な設定変更の位置にするのは、まとめた変更が最初のマージ方式の位置に並ぶためです。対応するマージ方式の直前に移すと、3つ目の例で `merge_commit` の変更が、`allow_merge_commit` を無効にしたあとに回ります。

マージメッセージをマージ方式と同じ `PATCH` にまとめる案は採りません。無効の方式を有効にするフィールドとその方式のマージメッセージは一つの要求で反映されますが、有効の方式を無効にするフィールドとその方式のマージメッセージを一つの要求で送ると `422` で何も変わりません（GitHub リポジトリ API 仕様 4章）。まとめると、方向によって要求を組み分けることになり、マージ方式の論理的な設定変更の更新方式と変更前提も変わります。順序で解けば、どちらも変えずに済みます。

変更前提で比べる関係する現在値は、そのマージメッセージだけで、対応するマージ方式は含めません。承認のあとに外部主体が対応するマージ方式を無効にしていても、GitHub が `422` で拒否して値を変えないためです（同 4章。[ドメインモデル](../domain.md) の承認と変更前提）。変更結果は失敗になります。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-010` | Functional Requirement |
| `alignment` | `FR-011` | Functional Requirement |
| `alignment` | `FR-012` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `alignment` | `INV-004` | Invariant |
| `alignment` | `INV-005` | Invariant |
| `grounding` | [GitHub リポジトリ API 仕様](../../research/repositories.md) | Repository File |

## 更新方式

General は、論理的な設定変更が変える設定だけを `PATCH /repos/{owner}/{repo}` に送り、省略したフィールドの保持に依拠して部分更新します。宣言して期待値と一致したマージ方式も送りません。マージ方式と `allow_update_branch` のどれか一つだけを送る要求と、3方式を一度に送る要求で、送らなかったマージ関連のフィールドが変わらないことを確かめており（[GitHub リポジトリ API 仕様](../../research/repositories.md) 4章）、これを保全の根拠とします。リポジトリの機能と Web コミットのサインオフ必須のどれか一つだけを送る要求が、ほかの3つとマージ関連のフィールドを変えないことを公開と非公開のリポジトリで確かめており（同 4章）、これを保全の根拠とします。リポジトリの説明、Homepage、`is_template`、`has_pull_requests`、`pull_request_creation_policy` のどれか一つだけを送る要求がほかの General の設定を変えず、既存の General の設定を送る要求がこの五つを変えないことも確かめており（同 4章）、これを保全の根拠とします。既存の General の設定を送る要求は `has_pull_requests` が既定の `true` のときだけ確かめていますが、どの要求の前後でも `has_pull_requests` を変更対象外の設定として比べるため、変われば予期しない変化として検出します。

リポジトリの説明と Homepage を未設定にする更新操作は、空文字列を送り、`null` を送りません。更新後の取得は、説明を `null`、Homepage を空文字列で返し、どちらも観測値の空文字列になって期待値と一致します（同 4章）。

`PATCH` の `200` の本文に `description` か `homepage` が欠けていれば、どの General の更新操作でも更新の契約に適合せず（[GitHub API 通信の設計](../github-access.md) 3.2節）、成否不明とします。二つは取得契約で必須のフィールドで、どの General の更新操作でも、変える設定か変更対象外の設定として更新の前後で比べる値のためです。`200` の本文は二つを含むことを確かめています（同 4章）。

マージメッセージの更新操作は、その方式のタイトルと本文の2フィールドを必ず両方送り、ほかのフィールドは送りません。GitHub は、片方だけを送る要求を、保存されている値と同じ値でも `422` で拒否することがあるためです。タイトルと本文を送る要求が、もう一方の方式のマージメッセージとほかの General の設定を変えないことを確かめており（同 4章）、これを保全の根拠とします。

この更新エンドポイントで reco が観測する設定のうち、更新の前後で比べるのは、Topics を除く General の単独の15設定と二つのマージメッセージと、Secret scanning の2設定（[Security の設計](security.md)）です。そのため、General を変える更新操作の更新直前と更新後の観測は Secret scanning の領域も読み、変えない General の設定と Secret scanning の2設定を更新直前の値と比べます。Pull Request の有効状態だけを変える更新の前後でも、作成制限はほかの変更対象外の設定と同じく比べます。GitHub は、無効にしても有効に戻しても作成制限の値を変えなかったためです（GitHub リポジトリ API 仕様 4章）。Topics は同じ取得の応答から読みますが、別の更新エンドポイント（`PUT /repos/{owner}/{repo}/topics`）の設定で、`PATCH` の本文に `topics` を入れても Topics は変わらないため（GitHub リポジトリ API 仕様 4章）、比べません。テンプレートリポジトリ、Pull Request の有効状態、Pull Request の作成制限の値が更新直前か更新後に返らなければ、その設定は比べられませんが、既存の General の設定と `security_and_analysis` の項目のそれぞれ一つだけを送る `PATCH` がこの3設定を変えなかったこと（同 4章）を保全の根拠とします。公開リポジトリで応答が `security_and_analysis` を含まなければ、Secret scanning の領域の取得契約に適合せず、更新要求を送る前に止まります。非公開リポジトリでは Secret scanning の2設定が観測不能で比べられませんが、トップレベルだけを送る `PATCH` が `security_and_analysis` の中の項目を変えなかったことを公開リポジトリで確かめており（GitHub リポジトリ API 仕様 5章）、これを保全の根拠とします。公開リポジトリで Secret scanning の2設定のどちらかが更新直前と更新後の両方で知らない値のときも、同じ確認結果を保全の根拠とします。知らない値の `status` で同じ保持が成り立つかは、確かめていません。片方が知らない値で、もう片方が観測値なら、予期しない変化とします。名前など reco が読まないフィールドも、同じ確認結果を根拠に保全されるとみなします。マージメッセージが更新直前と更新後の両方で知らない値なら、そのマージメッセージは比べられませんが、マージメッセージを送らない `PATCH` がマージメッセージを変えなかったこと（同 4章）を保全の根拠とします。片方が知らない値で、もう片方が観測値なら、予期しない変化とします（[ドメインモデル](../domain.md) の変更計画・論理的な設定変更・変更結果）。Web コミットのサインオフ必須の値が更新直前か更新後に返らなければ、その設定は比べられませんが、ほかの General の設定と Secret scanning の項目だけを送る `PATCH` がその値を変えなかったこと（同 4章）を保全の根拠とします。

Topics の更新操作は、`PATCH /repos/{owner}/{repo}` ではなく `PUT /repos/{owner}/{repo}/topics` に、本文の `names` で、宣言した名前の一覧の全体を宣言の順のまま送ります。`[]` の宣言は空の配列を送り、GitHub はすべての Topics を外します。専用のエンドポイントに送るのは、`PATCH` では Topics が変わらないためです（前の段落）。置き換える範囲は Topics の全体で、一つの管理の単位のため、観測した名前を併送しません（[アーキテクチャ設計](../architecture.md) 5.3節）。正常応答は `200` で、本文は Topics の表現を返すため、更新の契約は、本文を解釈でき、`names` が文字列の配列であることです（[GitHub API 通信の設計](../github-access.md) 3.2節）。`names` の値は比べず、更新後の値は期待状態の確認で確かめます。

Topics の更新操作の変更前提で比べる関係する現在値は、Topics の集合だけです。全体を置き換えるため、承認のあとに外部主体が足した名前があれば、送ると承認していない名前を外すことになります。変更前提が成り立たなければ更新要求を送りません（[ドメインモデル](../domain.md) の承認と変更前提）。集合として比べるため、GitHub が並びだけを変えても成り立ちます。

変更前提、期待状態の確認、更新後の観測し直しも、Topics を `GET /repos/{owner}/{repo}` の `topics` から読みます（観測）。`PUT` の `200` のあと待たずに送った取得は、どの回も更新後の Topics を返しましたが（同 9章）、ほかの設定と同じく観測し直しの対象にします（[実行の設計](../execution.md) 2章）。

Topics の更新エンドポイントで reco が観測する設定は Topics だけで、更新の前後で比べる変更対象外の設定はありません。`PUT .../topics` が `GET /repos/{owner}/{repo}` の一般設定、説明、Homepage、テンプレートリポジトリ、Pull Request の有効状態と作成制限、`security_and_analysis` を変えず、`updated_at` だけを変えることを確かめており（GitHub リポジトリ API 仕様 9章）、これを保全の根拠とします。

GitHub Free のアカウントが所有する非公開リポジトリでは、`allow_auto_merge` を送る `PATCH` が `200` を返しても値が変わりません（GitHub リポジトリ API 仕様 4章）。`allow_auto_merge` を変える論理的な設定変更が、更新操作の成功のあとに期待状態と一致しなかったときは、原因の候補として、GitHub Free の非公開リポジトリでは自動マージを利用できず、GitHub が更新を反映しないまま成功を応答する場合があることを添えます。公式資料が自動マージを利用できない条件として挙げるのはこの場合だけで、ほかの条件で同じ応答が起きないかは確かめていません。

GitHub Free のアカウントが所有する非公開リポジトリでは、`has_wiki: true` を送る `PATCH` も `200` を返して値を変えません（GitHub リポジトリ API 仕様 4章）。`has_wiki` を `true` にする論理的な設定変更が、更新操作の成功のあとに期待状態と一致しなかったときは、原因の候補として、GitHub Free の非公開リポジトリでは Wiki を利用できず、GitHub が更新を反映しないまま成功を応答する場合があることを添えます。`false` にする変更には添えません。`false` を送る要求は公開リポジトリで反映され、Wiki を利用できない非公開リポジトリでは値がもともと `false` のため、この原因では不一致を説明できないためです。GitHub Pro 以上のアカウントの非公開リポジトリでの応答は確かめていません。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-011` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `grounding` | [GitHub リポジトリ API 仕様](../../research/repositories.md) | Repository File |

## シナリオと反例

以下は General の設定に固有の事実に依拠する解釈の例です。独立した入力条件や実行規則を定義するものではありません。

| 状況 | 解釈 | 誤った解釈 |
|---|---|---|
| `allow_merge_commit` を `false`、`allow_squash_merge` を `true` と宣言し、merge commit だけが有効だった | 2つの変更予定を一つの論理的な設定変更にまとめ、一つの `PATCH` で送る | 変更予定ごとに `PATCH` を送る。または、有効にする方式を先に送る |
| `allow_rebase_merge` を宣言して一致し、ほかの2方式の変更予定がある | `allow_rebase_merge` はまとめず、送らない。更新後には変更対象外の設定として比べる | 同じマージ方式なので、一致していても送る |
| 承認のあとに、宣言していないマージ方式を外部主体が無効にしていて、送ると全無効になる | 変更前提は成立し、`PATCH` を送る。GitHub が `422` で拒否して値を変えず、変更結果は失敗 | 更新直前に全無効になることを確かめ、未実行にする |
| マージ方式をまとめた `PATCH` が `200` を返し、一部の方式だけが期待値と違った | 期待状態は不一致で、変更結果は失敗。違ったマージ方式を示す | 一部は反映されたので完了。または、方式ごとに完了と失敗を分ける |
| マージ方式と `allow_update_branch` の変更予定がある | 2つの論理的な設定変更で、マージ方式をまとめた変更、`allow_update_branch` の変更の順に実行する | `allow_update_branch` もマージ方式とまとめる |
| `delete_branch_on_merge` だけを変える更新の前後で、マージメッセージが変わった | 変更対象外の設定の予期しない変化で、変更結果は失敗 | 宣言していない設定なので比べない |
| マージメッセージを変える更新の前後で、マージ方式かもう一方のマージメッセージが変わった | 変更対象外の設定の予期しない変化で、変更結果は失敗 | 送っていないので変わらない |
| `has_issues` だけを変える更新の前後で、`has_wiki` が変わった | 変更対象外の設定の予期しない変化で、変更結果は失敗 | 宣言していない設定なので比べない |
| GitHub Free の非公開リポジトリで `has_wiki: true` を宣言した | 変更予定は適用可能。更新操作は成功し、期待状態は不一致で、変更結果は失敗。原因の候補を添える | 非公開リポジトリなので適用不能。または、`200` が返ったので完了 |
| `web_commit_signoff_required` を宣言せず、GitHub がその値を返さなかった | 変更計画は変わらない。General を変える更新の前後でも、この設定は比べない | 値を確かめられないので、General の変更をすべて適用不能にする |
| GitHub が Homepage を `null` で返した | 未設定の観測値で、空文字列と同じ値。`show` は `""` と示す | `null` と空文字列を別の値として持つ。または、値を確認できなかったとして観測不能にする |
| `has_issues` だけを変える更新の前後で、Homepage が変わった | 変更対象外の設定の予期しない変化で、変更結果は失敗 | 宣言していない設定なので比べない |
| `description: ""` を宣言し、GitHub が説明を `null` で返した | 一致。変更予定はない | `null` と空文字列は形が違うので不一致 |
| 説明を未設定にする更新のあと、GitHub が説明を `null` で返した | 期待状態と一致し、変更結果は完了 | 送った空文字列と違う値が返ったので失敗 |
| 説明を `" "` と宣言した | 入力不正。GitHub は未設定として保存し、宣言と一致しない | 受け付けて送り、未設定になったことを期待状態と一致したとみなす |
| 説明を351文字で宣言した | 入力検証を通り、変更予定は適用可能。GitHub が `422` で拒否し、変更結果は失敗 | 承認の前に長さを確かめて拒否する |
| 承認のあとに、外部主体が Topics に名前を足していた | 変更前提の不成立で、更新要求を送らない | 宣言どおりに置き換え、足された名前を外す |
| Topics だけを変える更新の前後で、`has_issues` が変わった | 比べない。Topics の更新エンドポイントの変更対象外の設定ではない | General の設定なので比べ、予期しない変化とする |
| 応答に `topics` がなく、`topics` を宣言した | 変更予定は適用不能 | 空集合とみなして、宣言した名前を足す |
| 応答に `is_template` がなかった | テンプレートリポジトリだけが観測不能。ほかの設定は観測値を持つ。`is_template` を宣言していれば、その変更予定は適用不能 | `false` とみなす。または、取得契約に適合しない応答として観測の全体を失敗にする |
| Git LFS のファイルを持つリポジトリに `is_template: true` を宣言した | 変更予定は適用可能 | 公式資料がテンプレートに含められないと記載するので、適用不能にする |
| Pull Request が無効のリポジトリで、`pull_request_creation_policy` が返った | Pull Request の作成制限は観測値を持つ。有効状態は取得条件ではない | 上位の設定が無効なので、作成制限を観測不能にする |
| `has_pull_requests: false` と `pull_request_creation_policy: collaborators_only` を宣言し、どちらも不一致だった | 二つの論理的な設定変更で、どちらも適用可能。表の並びのとおり、有効状態を無効にしてから作成制限を変える | 無効になった Pull Request の作成制限は変えられないので、作成制限を適用不能にする。または、作成制限を先に変える |
| `has_pull_requests` だけを無効にする更新の前後で、`pull_request_creation_policy` が変わった | 変更対象外の設定の予期しない変化で、変更結果は失敗 | 有効状態に従う設定なので、変わっても比べない |
| 開いた Pull Request があるリポジトリで、`has_pull_requests: false` を宣言した | 変更予定は適用可能で、変更計画に何も添えない。有効に戻せば同じ Pull Request が返る | 既存の Pull Request が失われるとして、変更予定に注記を添える |

## References

- [設定ごとの設計](README.md)
- [ドメインモデル](../domain.md)
- [GitHub API 通信の設計](../github-access.md)
- [YAML 設定仕様](../../spec/configuration.md)
- [GitHub リポジトリ API 仕様](../../research/repositories.md)
