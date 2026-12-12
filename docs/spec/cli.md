# CLI 仕様

## 1. 目的と適用範囲

本ドキュメントは、reco のコマンド、オプション、認証情報の選択、承認方法と承認の受け付け方、出力先、エラーの形、終了コードを定めます。対象は、利用者が reco を操作し、その結果を機械的に受け取るための外部契約です。`plan`、`apply`、`show` が表示する内容は [表示仕様](output.md) が、`--format json` で書く JSON の構造は [JSON 表示仕様](json-output.md) が定めます。設定の照合や更新を実現する内部構成・API 操作順序は規定しません。

## 2. コマンドとオプション

### 2.1 コマンド

reco は次のコマンドを提供します。

```text
reco [--log-level LEVEL] plan  [--config PATH] [--repo OWNER/REPO] [--detailed-exitcode] [--format FORMAT]
reco [--log-level LEVEL] apply [--config PATH] [--repo OWNER/REPO] [--auto-approve] [--format FORMAT]
reco [--log-level LEVEL] show  --repo OWNER/REPO [--format FORMAT]
```

| コマンド | 利用者が行うこと | 設定ファイル | GitHub 設定の更新 |
|---|---|---|---|
| `plan` | 期待状態との差、変更予定、適用可否を確認 | 使用 | しない |
| `apply` | 変更予定を確認・承認し、実行結果を確認 | 使用 | 承認後に実施（対話承認、または `--auto-approve` による自動承認） |
| `show` | 指定リポジトリの現在の設定を確認 | 不使用 | しない |

`apply` は `plan` の結果を引き継がず、実行時の設定宣言と観測結果から変更計画を作成します。

### 2.2 オプション

| オプション | 使用可能なコマンド | 省略時・指定条件 |
|---|---|---|
| `--config PATH` | `plan`、`apply` | `./reco.yaml`。相対パスは実行時の作業ディレクトリを基準に解釈 |
| `--repo OWNER/REPO` | 全コマンド | `plan` / `apply` は省略時に宣言された全リポジトリを選択。`show` では必須 |
| `--log-level LEVEL` | 全コマンド | `info`。`debug`、`info`、`warn`、`error` など、Go の `log/slog` が解釈できる値 |
| `--auto-approve` | `apply` | 省略時は対話承認。指定すると自動承認（4章）。`--auto-approve=false` は省略と同じ |
| `--detailed-exitcode` | `plan` | 省略時は、変更予定の有無で終了コードを分けない。指定すると、適用可能な変更予定があるときに `2` を返す（6章）。`--detailed-exitcode=false` は省略と同じ |
| `--format FORMAT` | 全コマンド | `default`。`default`（人が読む表示）か `json`（機械可読な結果。5章）。大文字小文字を区別する |

`--format` は出力形式だけを選び、設定宣言の読み込み、対象の選択、観測の範囲、認証情報の選択、適用可能性の判断、承認の要否と受け付け方、送る更新要求、終了コードを変えません（[要求定義](requirements.md) の FR-014）。短縮形と別名はなく、端末かどうかで形式を切り替えません。一回の実行に一つだけ指定できます。

`--auto-approve` はコマンドラインだけで指定でき、環境変数や設定ファイルからは指定できません。短縮形と別名はありません。利用者がその実行について明示的に選んだときだけ自動承認とするためです（[要求定義](requirements.md) の FR-009）。

`--detailed-exitcode` も、コマンドラインだけで指定でき、短縮形と別名はありません。設定のずれを定期的に確かめるスクリプトが、出力を解析せずに、変更予定がないことと、適用可能な変更予定があることを分岐できるようにするためのオプションです。名前と値は Terraform の `plan -detailed-exitcode` と同じにしています。

`--log-level` はコマンド名の前後に指定できます。ログレベルは診断ログの出力を制御するものであり、コマンドの結果、承認に必要な情報、エラー理由を省略するためには使用しません。

`--help` (`-h`) は `reco` と各コマンドに、`--version` (`-v`) はコマンドを伴わない `reco` に指定でき、使い方またはバージョンを表示して終了します。コマンドを指定せずに `reco` だけを実行した場合も使い方を表示します。これらと `help`、`completion` コマンドの細かな振る舞いは、`--version` の出力を除いて本仕様で規定しません。`--version` は、ビルド時に埋め込んだバージョンだけを1行で表示し、埋め込まれていなければ `dev` を表示します。リリースの工程が、この出力をタグのバージョンと完全一致で照合するためです。

未定義のコマンド・オプション、不要な位置引数、値のないオプション、不正なオプション値（`--format` の `JSON`、`yaml`、空文字列などを含む）は、処理の開始前にエラーとします。`--repo` は一回の実行に一つだけ指定できます。`show` には `--config` を指定できません。指定した設定ファイルが存在しない、または読み取れない場合もエラーとします。

### 2.3 リポジトリ指定と対象選択

`--repo` の値は、[YAML 設定仕様](configuration.md) の第14.2節で定めるリポジトリ指定です。

`plan` / `apply` の `--repo` には、設定ファイルで宣言したリポジトリだけを指定できます。設定宣言全体は対象選択の有無にかかわらず検証します。

選択されなかったリポジトリについては、GitHub 上での実在性を確認しません。

reco はアーカイブ済みのリポジトリを扱いません（[要求定義](requirements.md) のサポート対象外）。`show`・`plan`・`apply` は、対象リポジトリがアーカイブ済みと分かった時点で、そのリポジトリのほかの設定を読まずに観測操作の失敗としてエラー終了します。`plan` と `apply` は、宣言からそのリポジトリを外すか、`--repo` でほかのリポジトリを選べば実行できます。承認のあと、更新の直前にアーカイブ済みと分かった場合は、変更前提を確認できないものとして、その更新操作と後続の更新を開始しません（4章）。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-001` | Functional Requirement |
| `alignment` | `FR-002` | Functional Requirement |
| `alignment` | `FR-004` | Functional Requirement |

## 3. 認証情報

reco は、トークンを次の順で一つだけ選びます。

| 優先順位 | 取得元 | 使う条件 |
|---:|---|---|
| 1 | 環境変数 `GH_TOKEN` | 空でない |
| 2 | 環境変数 `GITHUB_TOKEN` | `GH_TOKEN` が未設定または空で、`GITHUB_TOKEN` が空でない |
| 3 | GitHub CLI（`gh auth token --hostname github.com`） | 両方の環境変数が未設定または空 |

どこからもトークンを得られない場合は、GitHub API へのアクセス前にエラーとします。選択したトークンで認証に失敗しても、別の取得元へ切り替えません。環境変数の優先順位は [GitHub CLI の環境変数仕様](https://cli.github.com/manual/gh_help_environment) と同じです。トークン用のコマンドラインオプションと、GitHub CLI からの取得を止めるオプションは設けません。資格情報ストアの直接の読み取りと、トークンの自動生成・保存も行いません。

GitHub CLI からは、次のように取得します。

- 起動するのは、`show`・`plan`・`apply` が GitHub API にアクセスする前の一度だけである。`plan` と `apply` は、設定ファイルの読み込み、入力検証、`--repo` による対象の選択を終えてから起動し、これらに失敗した実行では起動しない。このため、トークンを得られない実行でも、設定ファイルかオプションに誤りがあれば、入力不正のエラーになる。環境変数を選んだ実行と、`--help`、`--version`、オプションの解析のエラーでは、`gh` を探さず、起動しない
- `gh` は PATH から探し、シェルを介さず、上の固定の引数で起動する。PATH の `.`、空の要素、相対パスの要素（カレントディレクトリに由来する要素）から見つかった実行ファイルは起動しない
- 子プロセスは reco の環境変数を引き継ぎ、`GH_PROMPT_DISABLED` を設定し、標準入力をつながない。アカウントは指定しないため、`gh` のアクティブなアカウントのトークンになる。`gh` は、期限が近く更新できるトークンを、更新してから出力することがある（[gh auth token](https://cli.github.com/manual/gh_auth_token)）
- 終了コードが `0` で、行末を含む stdout 全体が 1024 バイト以下で、行末の LF または CRLF を一つ除いた残りが、空白と制御文字を含まない ASCII の表示可能文字だけからなる空でない1行のときだけ、その1行をトークンとして使う。`gh` が終了したあと、`gh` が起動したプロセスが stdout を開いたままでも、`gh` の終了コードが `0` ならそれまでの出力を使う
- 10秒で終わらないとき、または中断（`SIGINT`、`SIGTERM`）を受けたときは、`gh` を止める

GitHub CLI からトークンを得られない場合のエラーは、次の分類を示します。`gh` の stdout と stderr は、通常出力、エラー、ログに出しません。

| 分類 | 条件 |
|---|---|
| `gh` が見つからない | PATH から `gh` を見つけられない |
| `gh` を起動しない | PATH を前から探して最初に見つかった `gh` が、カレントディレクトリに由来する |
| `gh` が失敗した | 終了コードが `0` でない |
| `gh` が応答しない | 10秒で終わらない |
| `gh` の出力が不正 | 出力が上の形でない |

動作を確かめた `gh` は 2.106.0（macOS）です。ログインしていないホストを指定すると `gh auth token` が終了コード `1` と空の stdout で終わることを確かめましたが、GitHub.com に一度もログインしていない状態は確かめていません。Windows で `gh.exe` を探して起動する動作も確かめていません。

認証トークン・認証ヘッダーの秘密情報は、通常出力、エラー、ログに表示・記録しません。外部 API の応答を診断に使う場合も秘密情報をそのまま出力しません。エラー表示では `401`、`403`、`404` を区別して示し、`404` だけからリポジトリの不存在を断定しません。`403` または `429` がレート制限によるものと判定できる場合は、権限不足ではなくレート制限として示します。

reco は、GitHub CLI のトークンを使う使い方を主に想定し、必要な権限の確認と案内はこのトークンを前提にします（[GitHub REST API 共通仕様](../research/rest-api.md) 7章）。fine-grained personal access token など、ほかのトークンは環境変数で渡せます。トークンの権限が足りず、GitHub が読み取り要求を拒んだときは観測操作の失敗としてエラー終了し、更新要求を拒んだときはその更新操作の失敗になります。権限の不足により GitHub が値を応答に含めない場合も、観測操作の失敗としてエラー終了します。

GitHub CLI のトークンの scope は利用者の権限を超えないため、操作できるかはトークン所有者の対象リポジトリでのロールで決まります。reco が動作を確認した条件は、トークン所有者が対象リポジトリの Admin ロールを持つことです。Write 以上のロールを持たないリポジトリでは、`show`・`plan`・`apply` は観測操作の失敗としてエラー終了します（[GitHub リポジトリ API 仕様](../research/repositories.md) 1章）。Write・Maintain ロールでの動作は確認していません。

Environment に存在しないことを宣言した `plan` と `apply` は、その Environment が存在すれば、宣言を受け付けない種類である Environment Secret の一覧も読みます。`apply` は、承認を得てその Environment を削除します。Secret の一覧の読み取りには、リポジトリの collaborator であることと、personal access token (classic) なら `repo` scope、fine-grained personal access token なら Environments の read の権限が要ります。Environment の削除には、personal access token (classic) なら `repo` scope、fine-grained personal access token なら Administration の write の権限が要ります（[GitHub Actions シークレット API 仕様](../research/actions-secrets.md) 1章、[GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) 1章）。Secret の一覧を読めないトークンでは、Environment の削除を宣言した `plan` と `apply` は観測操作の失敗でエラー終了し、Secret がないとは読みません。fine-grained personal access token での動作は確認していません。

デフォルトブランチを宣言した `plan` と `apply` は、宣言したブランチが今のデフォルトブランチと違えば、そのブランチの存在も読みます（[General の設計](../design/settings/general.md) の観測）。この読み取りには、fine-grained personal access token なら Contents の read の権限が要ります（[GitHub ブランチ API 仕様](../research/branches.md) 1章）。読めないトークンでは観測操作の失敗でエラー終了し、ブランチがないとは読みません。fine-grained personal access token での動作は確認していません。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-003` | Functional Requirement |
| `alignment` | `QR-001` | Quality Requirement |
| `grounding` | [GitHub REST API 共通仕様](../research/rest-api.md) | Repository File |
| `grounding` | [GitHub リポジトリ API 仕様](../research/repositories.md) | Repository File |
| `grounding` | [GitHub Actions シークレット API 仕様](../research/actions-secrets.md) | Repository File |
| `grounding` | [GitHub デプロイ環境 API 仕様](../research/deployment-environments.md) | Repository File |
| `grounding` | [GitHub ブランチ API 仕様](../research/branches.md) | Repository File |

## 4. `apply` の承認と実行

`apply` は、選択された全対象について、設定宣言の検証、必要な観測、照合と適用可能性の判断が完了してから承認へ進みます。事前の検証で問題が見つかった場合は、対象と理由を示し、承認や更新を開始していないことを伝えてエラー終了します。すべて変更不要と確認できた場合は、承認を求めず、更新せずに正常終了します。

選択された対象のどこかに適用不能な変更予定があれば、変更計画を最後まで表示し、承認を求めず、どのリポジトリも更新せずにエラー終了します。適用可能な変更予定だけを持つリポジトリも更新しません。このときのエラーは、適用不能な変更予定のすべての対象と設定を挙げ、更新を開始していないことを伝えます。観測操作に失敗した場合は、その時点で打ち切るため変更計画を表示せず、ほかの対象に適用不能な変更予定があっても観測操作の失敗だけを報告します。

変更がある場合は、変更計画を提示したうえで、その全体を一度だけ承認します。承認方法は、利用者が対話で同意を与える **対話承認** と、利用者が `--auto-approve` で選ぶ **自動承認** の二つです。`--auto-approve` を指定しなければ対話承認を求めます。自動承認は、適用可能と判断したすべての変更予定に及び、リポジトリリソースの削除、副作用を伴う変更、比較不能な変更予定も含みます。

対話承認の承認プロンプトは `Apply these changes? [y/N]: ` です。`y` または `yes` だけを承認として扱い、それ以外の入力、EOF、入力失敗、承認待ちの間の中断（`SIGINT`、`SIGTERM`）は承認しません。標準入力が対話端末でなければ、パイプなどから承認文字列が与えられても更新しません。この場合は変更計画を提示したうえで、承認を求めず、入力を読みません。対話承認が得られないことを理由に、自動承認へ切り替えることはしません。

自動承認では、変更計画を提示したあと、承認プロンプトの代わりに、変更計画を `--auto-approve` の指定により自動で承認したことを示す通知を書きます。自動承認は、この通知を書き終えたときに成立します。通知を書けなければ更新を開始せずにエラー終了し、通知を書き終えるまでに中断（`SIGINT`、`SIGTERM`）を受けていれば更新を開始しません。自動承認では標準入力を読まず、標準入力が対話端末かどうかも問いません。承認へ進まずに止まる場合（変更不要、適用不能な変更予定、観測操作の失敗、変更計画の提示の失敗）と、通知を書く前に中断を受けていた場合は、通知を書きません。通知の文言は外部契約にしません。

対話承認の入力は、標準入力の先頭1行だけを読み、行末の改行（LF）1つを除いた文字列を `y`・`yes` と比べます。大文字、前後の空白、CR を含む入力は承認しません。改行で終わらない入力は EOF として扱います。

承認が得られなければ更新を開始せず、理由と、更新を開始していないことを示すエラーで終了します。一部の更新後に停止した場合は、更新を開始していないとは示しません。

承認後は、承認した対象と変更内容を差し替えません。各更新の直前に変更前提を確認できない場合は、理由を報告して当該操作と後続の更新を開始しません。

複数のリポジトリに変更予定があるときは、設定宣言の `repositories` の並びで一つずつ更新し、あるリポジトリのすべての論理的な設定変更が完了したときだけ、次のリポジトリへ進みます。完了しなかった論理的な設定変更があれば、残りのリポジトリの更新は開始しません。自動ロールバックは行いません。更新中に中断（`SIGINT`、`SIGTERM`）を受けた場合は、次の更新操作を開始しません。一つのリポジトリの論理的な設定変更は、原則として変更計画の表示順に実行します。表示順と異なる実行順は、[設定ごとの設計](../design/settings/README.md) の各文書の「論理的な設定変更と更新操作」が定めます。

承認のあとで reco 自身の不具合（内部の前提の破れ）を検出した場合も、異常として扱います。その論理的な設定変更の残りの更新操作と、後続の更新を開始せず、それまでの変更結果を示してエラー終了します。GitHub に適用した変更を示さないまま終了しないためです。変更結果を組み立て終えたあとの処理で検出した場合は、変更結果を示せません（5.1節）。

JSON モード（5.1節）でも、承認の前の変更計画の提示と、承認の受け付け方は変わりません。変更計画は、承認方法によらず、変更不要と適用不能のときも含めて、`default` と同じ形で stderr に提示します（5.1節）。変更計画、承認プロンプト、自動承認の通知のどれかを書けなければ、更新を開始せずにエラー終了します。

`apply` は、更新要求のあいだを空け、GitHub が更新を取得の結果に反映するまでの遅れに備えて確認し直すため、更新する変更予定や個別パターンの数が多いほど時間がかかります（[変更の実行の設計](../design/execution.md)）。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-008` | Functional Requirement |
| `alignment` | `FR-009` | Functional Requirement |
| `alignment` | `FR-010` | Functional Requirement |
| `alignment` | `FR-011` | Functional Requirement |
| `alignment` | `INV-001` | Invariant |
| `alignment` | `INV-002` | Invariant |
| `alignment` | `INV-003` | Invariant |
| `alignment` | `INV-004` | Invariant |
| `alignment` | `INV-005` | Invariant |

## 5. 出力先とエラー

観測した設定状態、変更計画、変更結果、`--help` と `--version` による使い方・バージョンは標準出力（stdout）へ表示します。エラー、警告、承認プロンプト、自動承認の通知、診断ログは標準エラー出力（stderr）へ表示します。JSON モードの出力先は 5.1節が定めます。承認プロンプトと自動承認の通知は、JSON ではない素の文字列で、`--log-level` の値によらず表示します。変更予定の注記と変更結果の注記は、それぞれ変更計画と変更結果の一部として stdout へ表示します。

エラーは、診断ログと同じ JSON の1行で stderr へ表示します。`msg` は `command failed` とし、`error` に対象と理由を可能な範囲で示します。エラーは `--log-level` の値によらず表示します。`error` の文言は外部契約にしません。

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"apply cancelled: approval declined; no changes made"}
```

`plan` は、適用不能な変更予定があっても変更計画を最後まで stdout へ表示し、そのあとで適用不能な設定を対象ごとに示すエラーを stderr へ表示します。JSON モードでも同じく、変更計画の全体を書いてから、同じエラーを stderr へ表示します。`--detailed-exitcode` を指定した `plan` が変更予定のあるときに返す終了コード `2`（6章）はエラーではなく、エラーの1行を表示しません。`apply` で完了しなかった論理的な設定変更があるときは、変更結果のあとに、宣言順で最初に完了しなかった論理的な設定変更のエラーを stderr へ表示します。更新操作の成否が不明になった原因は、このエラーで示します。リポジトリリソースの更新のエラーは、変更結果と同じくリポジトリリソースの名前だけを示し、値と更新要求の本文を示しません（[表示仕様](output.md) 4.2節）。

stdout か stderr に書けない場合（読み手が先に終了したパイプなど）も、reco はシグナル（`SIGPIPE`）で止まりません。`show`、`plan`、`apply` が stdout に書けなければエラー終了し、そのエラーを stderr に表示します。`apply` が承認のあとに変更結果を書けなかったときは、`default` でも JSON モード（5.1節）と同じく、エラーで、更新操作を一つでも開始したかを示し、開始していれば `reco plan` で残りの変更を確かめられることを添えます。変更計画、承認プロンプト、自動承認の通知を書けなかったときの扱いは4章が定めます。警告、診断ログ、エラーの1行を stderr に書けなくても、表示されないだけで、処理と終了コードは変わりません。

HTTP リダイレクトには追従しません。読み取り要求では観測操作の失敗、更新要求では成否不明として、対象と HTTP ステータスを示します。ただし、宣言したデフォルトブランチの存在の読み取りは、リダイレクト応答を、名前を変えたブランチの元の名前への応答として、そのブランチが存在しないと読みます（[General の設計](../design/settings/general.md) の観測）。`Location` などに含まれる秘密情報は出力しません。更新成功後の再観測がリダイレクトで失敗した場合も、更新の成功と観測の失敗を区別します。

GitHub は、名前変更前の名前で指定したリポジトリへの要求にリダイレクト応答を返します（[GitHub リポジトリ API 仕様](../research/repositories.md) 2章）。このため、リダイレクト応答のエラーでは、リポジトリが名前変更または移転された可能性と、現在の名前で指定し直すことを案内します。転送先の名前は示しません。ただし、更新エンドポイントが名前変更以外の理由でリダイレクト応答を返すと設定ごとの設計が定めている場合は、名前変更の案内ではなく、その理由を示します。この場合も成否不明であり、成功や変更なしとは扱いません。

```text
{"time":"...","level":"ERROR","msg":"command failed","error":"fetch repository example/old-name: redirect not followed (HTTP 301): the repository may have been renamed or transferred; specify its current name"}
```

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-013` | Functional Requirement |
| `alignment` | `QR-001` | Quality Requirement |
| `alignment` | `QR-002` | Quality Requirement |
| `grounding` | [GitHub リポジトリ API 仕様](../research/repositories.md) | Repository File |

### 5.1 JSON モード

`--format json` を指定した実行（**JSON モード**）は、stdout に一つの JSON オブジェクトだけを書きます。構造は [JSON 表示仕様](json-output.md) が定めます。結果（`show` の観測結果、`plan` の変更計画、`apply` の変更計画と承認と変更結果）を作れたときはその結果を、結果を作れずに終わったときは失敗結果（`status` が `errored` で、処理を続けられない理由だけを持つ）を書き、途中まで得た観測結果は書きません。適用不能な変更予定を含む変更計画も結果です。複数のリポジトリを選択した `plan` で一つでも観測に失敗したら、観測できたリポジトリの変更計画は書かずに失敗結果を書きます。警告と診断ログは stderr のままで、stdout に混ぜません。

| 情報 | `default` | `json` |
|---|---|---|
| 観測結果、変更計画、変更結果 | stdout | stdout（一つの JSON オブジェクト） |
| `apply` の承認の前の人が読む変更計画 | stdout | stderr（`default` と同じ形） |
| 承認プロンプト、自動承認の通知 | stderr | stderr |
| `apply` の `Applying changes...` の行と、人が読む変更結果 | stdout | 書かない |
| エラーの1行、警告、診断ログ | stderr | stderr |

`apply` の JSON は、処理の終わりに一度だけ書きます。承認が成立したあとは、中断でも reco の不具合でも、失敗結果ではなく、それまでの変更結果を持つ結果を書きます。承認が成立する前に結果を作れなかった場合（変更計画、承認プロンプト、自動承認の通知のどれかを stderr に書けなかった場合を含む）は、失敗結果を書きます。

設定ファイルが存在しない、読み取れない、入力検証で拒否される場合と、宣言していないリポジトリを `--repo` で選んだ場合は、処理の開始後に分かる失敗で、失敗結果（`error.code` が `invalid_input`）を書きます。

エラーの1行（`command failed`）は、JSON モードでも `default` と同じく stderr に表示します。失敗結果の `error.message` は、この1行の `error` と同じ文です。

次の場合は、`--format json` を指定していても stdout に JSON が返りません。

- **オプションの解析の失敗**：未定義のオプション、`--format` の不正な値、`--repo` の欠落や不正な値、`--config` の空文字列、不要な位置引数など、処理の開始前に止まった場合。stdout は空で、stderr にエラーの1行が出る
- **stdout への書き込みの失敗**：JSON は処理の終わりに一度だけ書くため、書き込みに失敗すると stdout は空か不完全になる。エラー終了する。`apply` では、この時点で GitHub 上の変更が済んでいることがある。stderr のエラーは、更新操作を一つでも開始したかを示し、開始していれば `reco plan` で残りの変更を確かめられることを添える。変更結果を stderr に書き直さない
- **reco の不具合の検出**：`show`、`plan`、承認の前の `apply` が、reco 自身の不具合（内部の前提の破れ）を検出した場合。stdout には、それまでに書いた分だけが残り、JSON モードでは空である。stderr のエラーの1行が、内部エラーであることと、不具合の報告に使うスタックを示し、終了コード `1` で終わる。承認のあとは、上のとおりそれまでの変更結果を持つ結果を書く。ただし、変更結果を組み立て終えたあとの処理（結果の書き出しなど）で不具合を検出したときは、`default` でも JSON モードでも変更結果を示さず、エラーの1行は更新操作を開始したかも示さない。このときは `reco plan` で残りの変更を確かめる必要がある
- **異常終了**：`SIGKILL` などで reco が止められた場合と、メモリ不足などの Go のランタイムの致命的なエラーのように、reco が検出できない形で止まった場合（6章）

このため、JSON を読む呼び出し元は、終了コードと、stdout が一つの妥当な JSON オブジェクトであることの両方を確かめる必要があります。`--help` と `--version` の出力は、`--format` によって変わりません。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-013` | Functional Requirement |
| `alignment` | `FR-014` | Functional Requirement |
| `alignment` | `INV-003` | Invariant |
| `alignment` | `QR-001` | Quality Requirement |
| `alignment` | `QR-002` | Quality Requirement |

## 6. 終了コード

| 状況 | 終了コード |
|---|---:|
| 使い方・バージョンの表示 (`--help`、`--version`、コマンドを伴わない `reco`) | `0` |
| `plan`：変更不要、または適用可能な変更予定（比較不能な変更予定を含む）。`--detailed-exitcode` を指定したときは変更不要だけ | `0` |
| `plan --detailed-exitcode`：変更予定が一つ以上あり、すべて適用可能（比較不能な変更予定を含む） | `2` |
| `apply`：変更完了、または変更不要 | `0` |
| `show`：観測成功（観測不能な値を含み得る） | `0` |
| `plan`：適用不能な変更・観測操作の失敗 | `1` |
| `apply`：適用不能な変更・承認拒否・承認不能・変更失敗・更新操作の成否不明・変更前提の不成立・承認後の内部エラー | `1` |
| 入力不正、認証情報を得られない、認証・権限・API 通信の失敗、対象の不一致や確認不能 | `1` |
| GitHub API の HTTP リダイレクト応答（読み取り・更新） | `1` |
| 更新成功応答後の再観測失敗・期待状態との不一致・変更対象外の設定の予期しない変化 | `1` |
| `show`、`plan`、`apply`：stdout への書き込みの失敗（5章） | `1` |
| `show`、`plan`、`apply`：reco の不具合（内部の前提の破れ）の検出（5.1節） | `1` |

複数のリポジトリを選択した `apply` は、すべてのリポジトリが変更完了または変更不要のときに限り `0` を返します。`--detailed-exitcode` を指定した `plan` は、選択したリポジトリのどれかに適用不能な変更予定があるか、処理に失敗すれば `1` を返します。そうでなく、どれかのリポジトリに変更予定があれば `2`、どのリポジトリにも変更予定がなければ `0` です。適用不能な変更予定を `2` にしないのは、`apply` が更新を開始しない計画を、適用できる変更がある計画と同じに扱わせないためです。

`--detailed-exitcode` の `2` は「変更予定がある」ことを示し、同じ宣言と観測結果で `apply` を実行したときに承認を求めることに対応します。比較不能な変更予定も含むため、「差分を確認した」ことは示しません。`0` は、その観測の時点で変更予定がないこと、つまり管理範囲のすべての設定が一致したことを示します。不一致と比較不能の設定は、すべて変更予定になるためです（[要求定義](requirements.md) の FR-006）。

出力形式によって終了コードは変わりません。JSON モードでは、JSON の `status` が `succeeded` でなければ終了コードは `1` です。`succeeded` なら `0` で、`--detailed-exitcode` を指定した `plan` で変更予定があるときだけ `2` です（[JSON 表示仕様](json-output.md)）。

`plan` の終了コード `0` は、後の `apply` が成功することを保証しません。`--detailed-exitcode` を指定しなければ、差分がないことも保証しません。`apply` の変更失敗時には、既に実行された操作の影響が GitHub 上に残る可能性があります。終了コード `1` だけから、変更が一切行われなかったとは判断できません。

reco が検出した不具合は `1` で終わりますが、reco が検出できない異常終了は残ります。メモリ不足などの Go のランタイムの致命的なエラーと、reco が起動した別の goroutine の panic では、Go のランタイムが終了コード `2` で終わり、stdout の変更計画が完結していないことがあります。このため、`--detailed-exitcode` の `2` を受け取った呼び出し元が変更計画も読む場合は、出力が完結していること（JSON モードなら stdout が一つの妥当な JSON オブジェクトであること）も確かめる必要があります。

| Relationship | Target | Target Type |
|---|---|---|
| `alignment` | `FR-004` | Functional Requirement |
| `alignment` | `FR-006` | Functional Requirement |
| `alignment` | `FR-007` | Functional Requirement |
| `alignment` | `FR-013` | Functional Requirement |
| `alignment` | `FR-014` | Functional Requirement |
| `alignment` | `QR-002` | Quality Requirement |

## 7. References

- [表示仕様](output.md)
- [JSON 表示仕様](json-output.md)
- [要求定義](requirements.md)
- [YAML 設定仕様](configuration.md)
- [変更の実行の設計](../design/execution.md)
- [設定ごとの設計](../design/settings/README.md)
- [GitHub REST API 共通仕様](../research/rest-api.md)
- [GitHub リポジトリ API 仕様](../research/repositories.md)
