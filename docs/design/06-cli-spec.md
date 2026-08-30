# CLI仕様

## 1. 基本形

```text
backlog [global options] <command> [arguments]
backlog help [<command-path> ...]
backlog <command-path> --help
backlog <command-path> -h
```

エピック識別子とバックログ識別子は、正の整数と、それぞれ `EP-<id>`、`BL-<id>` の表記を受け付ける。接頭辞の大文字と小文字は区別しない。表形式では接頭辞付き、JSONとSQLでは整数を返す。

本書で実装済みとする経路は、チェックイン済みの `cmd/backlog` と `internal/cli` から到達できる次の経路に限定する。

```text
help
version
init
epic create
epic show
epic list
epic update
create
show
list
update
assign
unassign
start
release
complete
cancel
reopen
dependency add
dependency remove
dependency list
evidence add
evidence none
evidence replace
evidence list
comment
events
backup
doctor
query
serve
```

`dependency graph`、`--description-file`、`comment --file`、`query --timeout`、`query --no-truncate`、`serve --open`は未実装である。実装、試験、本書を同じ変更で更新するまで、ルートヘルプへ表示せず、ヘルプ対象のコマンド経路としても解決しない。公開の`migrate`は段階6から延期しており、公開コマンドとして登録しない。

## 2. 全体オプションと共通規則

全体オプションの正規の位置は最上位コマンドより前とする。`--format` と `--json` は互換性のため末端コマンドの後にも指定できる。同じ意味の出力オプションを複数指定してはならない。

| オプション | 意味 |
|---|---|
| `--db <path>` | データベースファイルを明示する。`help` と `version` は使用しない |
| `--actor <name>` | 更新操作の実行者を明示する |
| `--format <format>` | 出力形式を選ぶ |
| `--json` | `--format json` の別名 |
| `--no-color` | 色を無効化する |
| `--quiet` | 成功メッセージを抑制する。要求したデータは抑制しない |
| `--verbose` | データベースのパス、スキーマの版、処理時間を `stderr` へ表示する |

出力形式の適用範囲は次のとおりとする。

| コマンド群 | 許可形式 |
|---|---|
| `help` とヘルプ別名 | 人間向けプレーンテキストだけ |
| `version` | 既定のプレーンテキスト、またはコマンド固有の `--json` |
| `init`、エピック、型付きバックログ操作、依存関係、完了証跡、コメント、イベント | `table`、`json` |
| `backup`、`doctor` | `table`、`json` |
| `query` | `table`、`json`、`jsonl`、`csv` |
| `serve` | 整形対象となる成功データなし |

適用範囲外の形式は暗黙に別形式へ変換せず、終了値 `2` で拒否する。

### 2.1 データベースの解決

`init`、`help`、`version` を除くデータベース利用コマンドは、次の順で一つのパスを解決する。

1. `--db`
2. `BACKLOG_DB`
3. カレントディレクトリから親方向へ `.backlog/backlog.db` を探索
4. 見つからなければ未初期化エラー

旧パス `.agent/backlog.db` は探索しない。通常の更新操作は書き込み接続、`query` は別の読み取り専用接続を使う。`serve` が提供するHTTP経路は読み取り専用とする。

`init` は探索しない。`--db` があればそのパスを使い、なければ `--root` のディレクトリ、またはカレントディレクトリの `.backlog/backlog.db` を作成する。

### 2.2 実行者の解決

イベントを生成する更新操作は、次の順で実行者を解決する。

1. コマンド固有の `--actor`
2. 全体の `--actor`
3. `BACKLOG_ACTOR`
4. `user:<OS username>`

`events --actor` は読み取り用の絞り込み条件であり、更新操作の実行者指定ではない。

### 2.3 共通入力制約

| 値 | 制約 |
|---|---|
| 題名 | 1〜200文字、空白だけを禁止 |
| エピックの短い説明 | 0〜500文字 |
| バックログの説明 | 0〜65,536文字 |
| 実行者、担当者、作成者 | 1〜128文字、空白だけを禁止 |
| コメント本文 | 1〜65,536文字、空白だけを禁止 |
| ライフサイクル理由 | 指定時は0〜2,000文字 |
| `--if-version <n>` | 正の整数。現在の版と不一致なら競合 |

入力は有効なUTF-8とし、文字数はUnicodeの文字数で数える。

## 3. ヘルプ契約

### 3.1 呼び出し形式と別名

次の各組は同じ本文を返す。

```bash
backlog
backlog help
backlog --help
backlog -h

backlog help epic create
backlog epic create --help
backlog epic create -h
```

`help` は最上位のメタコマンドであり、後続する空白区切りの語を一つのコマンド経路として解決する。正規形は、ルートでは `backlog help`、それ以外では `backlog help <command-path...>` とする。これにより、空のコマンド経路で表すルート、コマンド群、末端コマンドを一つの構文解析器で一貫して扱える。また、各コマンドの文法ごとに位置引数 `help` を予約する必要がなく、発見しやすい `--help` と `-h` を別名として残せる。`backlog <command-path> help` は非対応とする。

`--help` と `-h` はヘルプ別名であり、ルート、コマンド群、末端コマンドの直後に、通常の引数やコマンド固有オプションを伴わず指定する。`-help`、`-?`、`?`、前方一致、省略名、大文字と小文字を無視した名前解決は提供しない。

全体オプションはコマンド経路より前に構文解析してよいが、ヘルプ処理では値を使用しない。未知の全体オプションと値が欠けた全体オプションは、ヘルプ別名が後続していても入力エラーとする。`--format` または `--json` とヘルプを組み合わせた場合は、人間向けだけという契約を守るため終了値 `2` で拒否する。`--quiet` はヘルプ本文を抑制せず、`--verbose` は診断を追加しない。

### 3.2 コマンド経路の解決

ヘルプ対象のコマンド経路は、登録済みコマンド名との小文字の完全一致で、次の順に解決する。

1. 空の経路はルートヘルプとする。
2. 各語を現在の登録簿の直接の子コマンドと照合する。
3. 最後の語がコマンド群なら、子コマンド一覧を含むコマンド群ヘルプを返す。
4. 最後の語が末端コマンドなら、そのコマンドの完全なヘルプを返す。
5. 一語でも一致しなければ、未知のコマンド経路として終了値 `2` で失敗する。

`backlog help help` はヘルプ自身の呼び出し形式を説明する。仮想のルートコマンド経路は設けない。`backlog epic delete --help` は `epic` ヘルプへ後退せず、未知のコマンド経路として失敗する。

ヘルプ対象として登録するコマンド経路はルート、`help`、`version`、`init`、`epic`とその4子、`create`、`show`、`list`、`update`、`assign`、`unassign`、5つのライフサイクル操作、`dependency`とその3子、`evidence`とその4子、`comment`、`events`、`backup`、`doctor`、`query`、`serve`とする。

### 3.3 ルートヘルプ

ルートヘルプは基本形、全体オプション、出力形式、終了値への案内と、次の分類をこの順で表示する。各経路へ日本語の一文要約を付ける。未実装コマンドを将来予定として混在させない。

```text
Help:
  help
Project:
  version
  init
Epics:
  epic create
  epic show
  epic list
  epic update
Backlogs:
  create
  show
  list
  update
  assign
  unassign
Lifecycle:
  start
  release
  complete
  cancel
  reopen
Dependencies:
  dependency add
  dependency remove
  dependency list
History:
  evidence add
  evidence none
  evidence replace
  evidence list
  comment
  events
Operations:
  backup
  doctor
Read-only access:
  query
  serve
```

分類順と分類内の順序は、端末幅、ロケール、登録順、地図の反復順によって変化させない。

### 3.4 コマンド群と末端の本文

コマンド群ヘルプは `Usage`、概要、直接の子コマンド一覧、共通制約、関連コマンド経路を表示する。`epic` は `create`、`show`、`list`、`update`、`dependency` は `add`、`remove`、`list` だけを表示する。

末端ヘルプは次の節を、該当する範囲でこの順に表示する。

1. `Usage`
2. 概要
3. `Arguments`
4. `Options`
5. 制約
6. 出力と副作用
7. `Examples`
8. 関連コマンド経路

位置引数の必須性と許可形式、オプションの値名、既定値、反復可否、許可値、相互排他、状態前提、版競合、データベースの読み書き、許可出力形式を省略してはならない。例はコピーして実行できる形で一つ以上示す。

本文はUTF-8、改行 `LF`、末尾改行ありの決定的なプレーンテキストとする。端末幅による省略、ページャー、対話入力、色、外部ネットワーク、ロケール別の翻訳を使わない。

### 3.5 出力、終了値、データベース、副作用

正常なヘルプは `stdout` だけへ出力し、`stderr` は空、終了値は `0` とする。引数なしの `backlog` も同じ契約とする。

未知のコマンド経路では `stdout` を空にし、`stderr` の先頭行を次の形にして、終了値 `2` を返す。

```text
backlog: unknown help topic "epic delete"
```

候補を付ける場合は、一致した親の登録済み子コマンドだけから決定的に選ぶ。候補の有無で終了値を変えない。

引数なし、`help`、ヘルプ別名、`help` またはヘルプ別名で未知のコマンド経路を指定した場合は、データベースパスの探索、SQLite接続、マイグレーション、ファイル作成、WALまたは共有メモリーファイル作成、ロック取得、イベント追加、HTTP待受を行わない。存在しない、壊れたデータベースや未設定の実行者によって結果を変えてはならない。コマンド経路の解決と本文生成はアプリケーションサービスより前のCLIアダプター内で完結させる。

### 3.6 人間向けだけとする判断

ヘルプは人間向けプレーンテキストだけとし、ヘルプ用JSONは提供しない。目的は、ソースを読めない人間とエージェントが、コマンド、引数、オプション、制約、例を一回のローカル実行で確認できるようにすることであり、決定的で完全なテキストで満たせる。

機械向けヘルプは、既存の業務データ用JSONとは別に、コマンド木、オプション型、制約表現、スキーマ版を公開契約として保守する必要がある。不完全な別契約を作らず、`--json` は既存の成功データとエラーの契約に専念させる。将来追加する場合は、本書とADRでスキーマ、版管理、互換性を先に決める。

### 3.7 実装済み経路の発見と同期

CLIアダプターは、実装済みコマンド経路ごとに次を持つ単一のコマンド登録簿を正本とする。

- 経路、分類、表示順、要約
- 位置引数の名前、必須性、反復可否、識別子種別
- オプション名、値名、既定値、許可値、反復可否
- 相互排他、状態前提、入力制約、データベース利用方式、副作用
- 許可出力形式、使用例、関連コマンド経路
- 実行処理への参照

実行経路の解決、通常の引数解析、子一覧、末端ヘルプは同じ登録簿から導出する。`cmd/backlog` と `internal/cli` に別々の静的な使用法文字列を持ってはならない。登録簿に完全なヘルプ情報と実行処理の両方がない末端コマンドは登録できないものとする。

次の条件を双方向に試験する。

- 表示したすべての末端経路は実行できる。
- 実行できるすべての末端経路はルート一覧と自身のコマンド経路のヘルプに現れる。
- 表示した公開オプションは解析でき、解析できる公開オプションは表示される。
- コマンド群の子一覧は登録済みの直接の子だけから導出する。
- 各経路で `help <command-path>`、`<command-path> --help`、`<command-path> -h` の本文、終了値、出力先が一致する。
- ヘルプの正常系と異常系がデータベースを開かない。
- 未実装、試験専用、到達不能な処理は表示されない。

基準値試験を使う場合も、経路集合とオプション集合の一致試験を省略してはならない。

現在の作業場所にある既存実行ファイルは、チェックイン済みソースより豊富なヘルプを表示する場合がある。その実行ファイルは仕様の正本ではなく、表示を転記してはならない。受け入れではチェックイン済みソースから新しくビルドし、第1節の経路集合と一致することを確認する。

## 4. 管理コマンド

```bash
backlog version [--json]
backlog [--db <path>] init [--root <dir>]
```

- `version` はデータベースを使わない。既定では版文字列、`--json` では `version`、`commit`、`build_time` を持つJSON文書を返す。位置引数を受け付けない。
- `init --root <dir>` の既定はカレントディレクトリである。`--db` があれば作成先を上書きする。
- `init` は既存の正しいデータベースを削除せず、表形式ではパス、JSONでは `db` と `initialized` を返す。
- `backup`と`doctor`は実装、試験、ヘルプ登録が完了しており、運用コマンドとして表示する。
- 公開の`migrate`は延期し、段階6完了後も表示しない。前進マイグレーションは`init`を明示的に実行したときだけ、その内部処理として行う。

### 4.1 運用コマンド

```bash
backlog backup --output <path>
backlog doctor
```

両コマンドは第2.1節の規則で既存データベースを解決するが、見つからないパスを作成しない。イベントを生成せず、実行者を必要としない。

第3.3節のルートヘルプで`History`の後、`Read-only access`の前へ次を表示し、両経路を第3.7節の登録簿へ実行処理とともに登録する。

```text
Operations:
  backup
  doctor
```

#### 4.1.1 `backup`

`--output`は必須で一回だけ指定する。空文字、`-`、位置引数、未知のオプションを拒否する。相対パスは実行時のカレントディレクトリを基準に絶対パスへ正規化する。親ディレクトリは既存のディレクトリでなければならず、コマンドは作成しない。

正規化した出力先が、解決した入力データベースまたは入力へ`-wal`、`-shm`、`-journal`を付けたパスと同じ場合は、終了値`2`で拒否する。シンボリックリンクを解決できる既存の親ディレクトリと入力では、その実体を比較して別名による同一パスも拒否する。

出力先と、出力先へ`-wal`、`-shm`、`-journal`を付けたSQLite付随パスは、通常ファイル、ディレクトリ、シンボリックリンク、切れたシンボリックリンクのいずれであっても、実行開始時に一つも存在してはならない。上書きオプションは提供せず、既存パスを削除、切り詰め、移動しない。いずれかが存在する場合は終了値`5`とする。入力一式との競合は、出力の存在による終了値`5`より先に判定して終了値`2`とする。

入力データベースが存在することを確認して読み取り専用で開き、出力先を排他的に新規作成してから、SQLiteオンラインバックアップAPIを256ページ以下の単位で最後まで進める。WALの主ファイルだけを複製せず、開始から終了までのいずれか一時点におけるコミット済み内容の一貫したスナップショットを作る。WAL中のコミット済みページも取り込み、成功した出力は単一のデータベースファイルだけで開けるものとする。同時書き込みは継続でき、`backup`は入力をチェックポイント、切り詰め、マイグレーションしない。`SQLITE_BUSY`または`SQLITE_LOCKED`は即時に返し、運用者がコマンドを手動再実行する。

正常終了前に出力接続を完了して閉じ、出力ファイルを同期する。扱える失敗または取消しでは、接続を閉じた後、この実行が新規作成した未完了の出力と付随ファイルだけを削除する。開始前から存在したパスは削除しない。清掃にも失敗した場合は、元の失敗と残ったパスを`stderr`へ診断し、終了値`6`とする。強制終了や電源断で残った未完了ファイルは上書きせず、利用者が明示的に確認して除去する。

成功時の表形式は`DB`、`OUTPUT`、`BYTES`の列を一行返す。JSONは次の版なしの固定オブジェクトを返す。`db`と`output`は正規化した絶対パス、`bytes`は閉じた出力主ファイルのバイト数とする。

```json
{"db":"/work/project/.backlog/backlog.db","output":"/work/project/.backlog/backlog-backups/snapshot.db","bytes":16384}
```

成功データは`stdout`だけへ出し、通常の成功時は`stderr`を空にして終了値`0`を返す。`--verbose`の診断は共通規則どおり`stderr`へ出す。`--quiet`は要求されたバックアップ結果を抑制しない。入力データベースが存在しない場合は終了値`3`、引数または入出力の競合は前述の`2`または`5`、読み取り、作成、容量、ロック、同期、清掃を含む実行失敗は`6`とする。

#### 4.1.2 `doctor`

位置引数とコマンド固有オプションを受け付けない。入力データベースが存在することを確認してURIの読み取り専用接続で開き、`query_only`を有効にする。固定された全検査を一つの読み取りトランザクションで実行し、同時書き込みの途中状態を混在させない。チェックポイント、マイグレーション、修復、イベント追加、バックアップ作成を行わない。

JSONは次の固定スキーマ`1`を使う。`status`は全体で`pass`、`fail`、`unknown`のいずれか、各検査ではこれらに`skipped`を加えた値とする。検査が`pass`なら`issues`と`unknown`はともに`0`、`fail`なら`issues`は1以上、`unknown`なら`issues`は`0`かつ`unknown`は1以上とする。`fail`でも別に検出した未知イベントの件数を`unknown`へ保持できる。前提不足の`skipped`だけ両方を`null`とする。`checks`は[整合性・並行制御](09-concurrency-and-integrity.md)第8節の識別子と順序で必ず全件を含める。

```json
{
  "schema": 1,
  "db": "/work/project/.backlog/backlog.db",
  "status": "pass",
  "checks": [
    {"id": "sqlite_integrity", "status": "pass", "issues": 0, "unknown": 0},
    {"id": "foreign_keys", "status": "pass", "issues": 0, "unknown": 0},
    {"id": "migrations", "status": "pass", "issues": 0, "unknown": 0},
    {"id": "backlog_versions", "status": "pass", "issues": 0, "unknown": 0},
    {"id": "event_sequences", "status": "pass", "issues": 0, "unknown": 0},
    {"id": "backlog_state", "status": "pass", "issues": 0, "unknown": 0},
    {"id": "dependency_self", "status": "pass", "issues": 0, "unknown": 0},
    {"id": "dependency_epics", "status": "pass", "issues": 0, "unknown": 0},
    {"id": "dependency_cycles", "status": "pass", "issues": 0, "unknown": 0},
    {"id": "event_payloads", "status": "pass", "issues": 0, "unknown": 0}
  ]
}
```

表形式は`CHECK`、`STATUS`、`ISSUES`、`UNKNOWN`の列を同じ固定順で返し、`null`を`-`で表示する。個々の行、識別子、ペイロード、SQLiteの生診断は列挙しない。別の詳細診断コマンドは段階6に含めない。

全検査が`pass`なら全体も`pass`で終了値`0`とする。一件以上が`fail`なら全体を`fail`、`fail`がなく一件以上が`unknown`なら全体を`unknown`とし、どちらも終了値`8`とする。前提検査の`fail`により後続が`skipped`になった場合も全体は`fail`である。不明なイベント種別またはペイロード版は破損と断定せず`unknown`へ数え、生ペイロードを解釈しない。

検査を完了して`fail`または`unknown`を返す場合は、終了値が`8`でも結果を`stdout`へ出し、通常は`stderr`を空にする。これは第14節のエラー出力規則に対する`doctor`固有の例外であり、検査結果そのものを機械可読に保つためである。入力データベースがない場合は結果を出さず終了値`3`、権限、入出力、ロックなどにより判定を作れない実行失敗は結果を出さず終了値`6`とする。SQLiteが破損またはデータベースでないと判定した既存ファイルは`sqlite_integrity`を`fail`、前提を満たせない後続検査を`skipped`とする結果を返し、終了値`8`とする。`--quiet`は診断結果を抑制しない。

## 5. エピック

```bash
backlog epic create --title <title> [--short-description <text>]
backlog epic show <epic-id>
backlog epic list
backlog epic update <epic-id> [--title <title>] [--short-description <text>]
```

- `epic create` は `--title` が必須で、短い説明は任意とする。
- `epic show` は一件を返し、存在しなければ終了値 `3` とする。
- `epic list` は識別子の昇順で返す。
- `epic update` は指定した項目だけを変更する。空文字の短い説明を指定できる。同じ値なら成功し、値を変えない。
- エピック操作はバックログイベントと版を変更しない。

## 6. バックログの作成と読み取り

```bash
backlog create --epic <epic-id> --title <title>
  [--description <text>] [--assignee <name>] [--actor <name>]
backlog show <backlog-id>
backlog list [filters]
```

`create` の `--epic` と `--title` は必須である。`--description` の既定は空文字、`--assignee` は任意とする。新しいバックログは `open`、版 `1` で作成し、連番 `1` の `created` イベントを同じトランザクションで追加する。

`show` は現在の一件と導出した着手可否を返す。

`list` の絞り込み条件は次のとおりである。

| オプション | 意味 |
|---|---|
| `--epic <epic-id>` | エピックで絞る |
| `--status <status>` | `open`、`in_progress`、`done`、`cancelled`。複数回指定可 |
| `--assignee <name>` | 担当者で絞る |
| `--unassigned` | 未割り当てだけ |
| `--actionable` | 着手可能だけ |
| `--blocked` | 依存待ちだけ |
| `--active` | `open` または `in_progress` だけ |

`--actionable` と `--blocked` は相互排他とする。反復した `--status` は論理和、異なる種類の条件は論理積で適用する。並び順は `epic_id ASC`、状態順位 `open`、`in_progress`、`done`、`cancelled`、`id ASC` とする。

## 7. メタデータと担当者

```bash
backlog update <backlog-id>
  [--title <title>] [--description <text>] [--epic <epic-id>]
  [--actor <name>] [--if-version <n>]
backlog assign <backlog-id> <assignee> [--actor <name>] [--if-version <n>]
backlog assign <backlog-id> --assignee <name> [--actor <name>] [--if-version <n>]
backlog unassign <backlog-id> [--actor <name>] [--if-version <n>]
```

- 題名と説明の変更は一つの `metadata_changed` イベントへまとめる。
- エピック変更とメタデータ変更を同時に行う場合は、`epic_changed`、`metadata_changed` の順とする。
- エピック変更は `open` で、入力側と出力側の依存関係がない場合だけ許可する。
- 終端状態でも題名と説明は訂正できる。
- 現在のCLIでは空文字の `--description` を変更指定として表現できない。実装するまでヘルプに逆の説明を載せない。
- `assign` の位置引数と `--assignee` は同じ意味で、同時指定を拒否する。
- 終端状態では担当者を変更できない。
- 同じ値への変更は成功し、イベントと版を変更しない。担当者変更は `assigned` イベントを追加する。

## 8. ライフサイクル

```bash
backlog start <backlog-id> [--actor <name>] [--if-version <n>]
backlog release <backlog-id> [--unassign] [--reason <text>] [--actor <name>] [--if-version <n>]
backlog complete <backlog-id> [--reason <text>] [--actor <name>] [--if-version <n>]
backlog cancel <backlog-id> [--reason <text>] [--actor <name>] [--if-version <n>]
backlog reopen <backlog-id> [--reason <text>] [--actor <name>] [--if-version <n>]
```

| 操作 | 前状態 | 後状態 | 条件 |
|---|---|---|---|
| `start` | `open` | `in_progress` | 依存先がすべて`done`。担当者があれば実行者と一致。Gitの完全な`HEAD`を解決可能 |
| `release` | `in_progress` | `open` | `--unassign` のときだけ担当解除 |
| `complete` | `in_progress` | `done` | 現在の作業周期に有効な完了証跡がある。`closed_at`を設定 |
| `cancel` | `open` または `in_progress` | `cancelled` | `closed_at` を設定 |
| `reopen` | `done` または `cancelled` | `open` | `closed_at` を消去 |

`start`で未割り当てなら`assigned`、`status_changed`の順に追加する。`start`の`status_changed v2`は作業周期開始時の完全な`HEAD`を`start_head`へ記録する。Gitリポジトリ、`HEAD`、コミットを解決できなければ状態を変更せず終了値`6`とする。`release --unassign`は`status_changed`の後に`assigned`を追加する。`--reason`は`release`、`complete`、`cancel`、`reopen`だけ、`--unassign`は`release`だけで受け付ける。

`complete`は今回の作業周期の有効な`commit`証跡、または正確に一件の`none`証跡を要求する。証跡なし、種別の混在、到達不能なコミット、汚れた作業木または`HEAD != start_head`の`none`では状態を変えず終了値`5`とする。詳細は[タスク単位のコミット証跡](14-task-commit-evidence.md)に従う。

## 9. 依存関係

```bash
backlog dependency add <backlog-id> --on <dependency-id> [--actor <name>] [--if-version <n>]
backlog dependency remove <backlog-id> --on <dependency-id> [--actor <name>] [--if-version <n>]
backlog dependency list <backlog-id>
```

- 追加と削除は対象が `open` の場合だけ許可する。
- 追加は同一エピック内に限定し、自己依存、循環、`cancelled` の依存先、重複を拒否する。
- 削除は既存の辺だけを対象とする。
- 追加と削除は `dependency_added`、`dependency_removed` イベントを追加する。
- `list` は依存先の状態と充足状態を含め、依存先識別子の昇順で返す。
- `dependency graph` は表示しない。

## 10. 完了証跡

```bash
backlog evidence add <backlog-id> --commit <full-hash>
  [--actor <name>] [--if-version <n>]
backlog evidence none <backlog-id> --reason read_only|qa
  [--actor <name>] [--if-version <n>]
backlog evidence replace <backlog-id>
  --supersedes <event-sequence>... --commit <full-hash>
  [--actor <name>] [--if-version <n>]
backlog evidence list <backlog-id> [--all]
```

- `add`と`none`は`in_progress`だけ、`replace`は`in_progress`または条件を満たす`done`で使う。
- `add`と`replace`は完全なコミットハッシュ、コミットオブジェクト、`start_head`より後の厳密な子孫、現在の`HEAD`からの到達可能性を検証する。
- `none`は`reason`が`read_only`または`qa`で、作業木全体が無差分かつ現在の`HEAD == start_head`の場合だけ記録する。
- `list`は保存済みイベントだけを読み、Gitを起動しない。既定は現在有効な証跡、`--all`は置換済み履歴も返す。
- `add`または`replace`のコミット変更経路と現在の未コミット経路が重なる場合も、証跡を一件追記して終了値`0`を返す。成功データは`stdout`、`UNCOMMITTED_PATH_OVERLAP`警告は`stderr`へ分離する。
- Git検証または警告対象経路を確定できない場合は許可継続せず、イベントを追加せず終了値`6`とする。

詳細なペイロード、置換、作業周期、警告、履歴書換えは[タスク単位のコミット証跡](14-task-commit-evidence.md)に従う。

## 11. コメントとイベント

```bash
backlog comment <backlog-id> <body>
  [--kind note|progress|decision|warning] [--actor <name>] [--if-version <n>]
backlog events
  [--epic <epic-id>] [--backlog <backlog-id>] [--type <event-type>]
  [--actor <actor>] [--since <timestamp>] [--until <timestamp>]
```

`comment` はUTF-8のプレーンテキストを終端状態にも追加できる。`--kind` を省略した場合は種別なしとし、`commented` イベントを一件追加する。ファイルまたは標準入力から本文を読む機能は表示しない。

`events` の条件は論理積で適用する。`--since` は指定時刻以上、`--until` は指定時刻以下を含む。時刻は協定世界時の `RFC 3339` 文字列とする。並び順は `occurred_at ASC, id ASC` とする。位置引数は受け付けない。

現在生成するイベント種別は`created`、`status_changed`、`assigned`、`epic_changed`、`metadata_changed`、`dependency_added`、`dependency_removed`、`commented`、`completion_evidence_recorded`である。

## 12. SQLクエリー

```bash
backlog query '<select-or-with-statement>' [query options]
backlog query --sql '<select-or-with-statement>' [query options]
backlog query --file <path> [query options]
```

| オプション | 意味 |
|---|---|
| `--sql <statement>` | SQL文を明示する |
| `--file <path>` | SQL文をファイルから読む。`-` による標準入力は未実装 |
| `--max-rows <n>` | 最大行数。正の整数、または上限なしの `0` |
| `--db <path>` | このクエリーのデータベースを明示する |
| `--format <format>` | 出力形式。`table`、`json`、`jsonl`、`csv` を許可し、既定は `table` |
| `--json` | `--format json` の別名 |

位置引数、`--sql`、`--file` は一つだけ指定する。ファイル読み取り失敗は終了値 `2`、SQLの検証または実行失敗は終了値 `6` とする。

詳細は [SQLクエリー仕様](07-query-spec.md) に従う。一回につき一つの `SELECT` または `WITH` 文だけを受け付け、SQLコメント、複文、更新文、データ定義文、`PRAGMA`、`ATTACH`、`DETACH` を拒否する。URIの読み取り専用接続と `PRAGMA query_only = ON` を使い、拡張機能の読み込みを無効化する。

`--max-rows` で切り詰めた場合も有効な出力を閉じ、`stderr` へ `QUERY_TRUNCATED` を出す。重複する列名を拒否し、暗黙の行数上限は設けない。ヘルプは公開ビュー `v_epics`、`v_backlogs`、`v_backlog_dependencies`、`v_backlog_events` を案内する。

## 13. ウェブ画面

```bash
backlog serve [--addr 127.0.0.1:4783]
```

- `--addr` の既定値は `127.0.0.1:4783` とする。
- ループバック以外への待受を拒否する。
- 起動先を `stderr` へ表示し、停止されるまで継続する。
- HTTPは `GET` だけを提供し、更新操作の経路を追加しない。
- `--open` は未実装であり表示しない。

## 14. 出力と終了値

- 成功データは `stdout`、警告、診断、エラーは `stderr` へ出力する。
- `--format json` の成功結果は `stdout` へJSON文書を一つだけ出す。更新結果の `events` は常に配列とする。
- JSONモードのエラーは `stderr` へJSONエラーオブジェクトを一つ出し、`stdout` は空にする。
- JSONLとカンマ区切り形式は `query` だけで提供する。
- ヘルプは第3節の人間向け契約に従い、業務データ用JSON契約へ含めない。

| 終了値 | 意味 |
|---:|---|
| 0 | 成功。正常なヘルプを含む |
| 2 | 引数・入力検証エラー、未知のコマンド経路、ヘルプと出力形式の競合 |
| 3 | 対象が存在しない |
| 4 | `version` または担当者の競合 |
| 5 | 操作の前提条件違反。状態遷移、依存関係、完了証跡、既存バックアップ出力を含む |
| 6 | データベース、SQL、ファイルシステム、Git実行のエラー |
| 7 | 埋め込み済みマイグレーションの不整合。`init`の適用失敗を含む |
| 8 | `doctor`が不整合を検出したか、未知のイベントのため整合性を確定できない |

`doctor`が検査を完了して終了値`8`を返す場合は、第4.1.2節の結果を`stdout`へ出す。それ以外の異常終了では`stdout`を空にし、表形式では人間向け診断、JSONではJSONエラーオブジェクトを`stderr`へ一つ出す。

## 15. 文書、ADR、実装計画の同期

コマンド、位置引数、公開オプション、既定値、許可値、制約、出力、副作用を変更する場合は、同じ変更で本書と第3.7節の登録簿を更新する。実装だけ、ヘルプだけ、設計書だけを先行させてはならない。

この判断はCLIアダプターの既存責務内にあり、新しい永続データ、公開SQLビュー、イベントスキーマ、セキュリティ境界を追加しないため、現在のADRの追加または変更は不要である。将来、機械向けヘルプの公開スキーマを追加する場合はADRを先に作成する。

[CLIヘルプ実装計画](../impl-plan/05-5-cli-help.md)は、単一登録簿、`help`、`--help`、`-h`、データベース無接続、経路集合とオプション集合の同期試験を定める。段階6と段階8の実装済み経路も同じ登録簿と同期試験へ追加済みである。
