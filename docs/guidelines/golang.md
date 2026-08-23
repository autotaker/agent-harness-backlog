# Goコーディングガイドライン

## 1. 目的と適用範囲

- 本書はAgent BacklogのGoコードに適用する。
- 設計判断は`docs/design`と`docs/adr`を正本とし、本書は実装方法を補足する。
- 実装はGo単一バイナリ、pure Go SQLite driver、`CGO_ENABLED=0`を前提とする。
- 優先順位は、整合性、CLIのJSON契約、dependency、query、Web UI、配布の順とする。
- 設計書とコードが食い違う場合は、コードだけで仕様を変更せず設計書またはADRを更新する。

## 2. Formatter・静的解析・依存管理

- Formatterは標準の`gofmt`を使い、手作業の整形ルールを追加しない。
- importのグループや順序は`gofmt`に従う。
- 変更後は最低限`make fmt-check`、`make vet`、`make test`を実行する。
- 並行処理またはSQLite接続を変更した場合は`make test-race`も実行する。
- `golangci-lint`の指摘を設定の弱化や`nolint`の乱用で回避しない。
- `//nolint:<linter>`には、必要性が分かる理由を同じ行へ記載する。
- 外部依存を追加する前に、標準ライブラリで十分か、単一バイナリ配布を損なわないかを確認する。
- SQLite driverはCGO不要であることを必須とし、driver固有動作をintegration testで固定する。
- `go.mod`と`go.sum`の変更は、採用理由をレビューで説明できる最小範囲にする。
- 生成物、DB、WAL、SHM、backup、coverage結果をGitへ追加しない。

## 3. パッケージと依存方向

- `cmd/backlog`は構築、起動、最終的な終了コード変換だけを担当する。
- `internal/cli`は引数解析、表層の入力検証、出力形式選択、エラー表示を担当する。
- `internal/app`はユースケースの処理順序とトランザクション境界を担当する。
- `internal/domain`は状態遷移、dependency、assignee、payloadの規則を担当する。
- `internal/store/sqlite`はSQL、接続設定、row mapping、repository実装を担当する。
- `internal/migrate`は埋め込みmigrationの検証と適用を担当する。
- `internal/output`はtable、JSON、JSONL、CSVへの変換だけを担当する。
- `internal/web`は読み取り専用handlerとread modelを担当する。
- 依存方向はadapterからapplication、applicationからdomainおよび抽象化されたstoreへ向ける。
- domainからCLI、HTTP、SQLite、formatterへ依存してはならない。
- handlerやcommandからSQLを直接実行してはならない。
- output packageからrepositoryを呼び出したり、ドメイン判断を行ったりしてはならない。
- 循環importを避けるための汎用`common`や`utils` packageを安易に作らない。
- package名は短い小文字の名詞とし、`util`、`misc`、`helper`のような責務不明な名前を避ける。
- packageの公開面は必要最小限にし、内部実装はunexportedに保つ。

## 4. ファイル・型・関数の設計

- 1ファイルには同じ責務の型と処理をまとめ、巨大な`service.go`へ集約しない。
- 型名はドメイン用語に合わせ、同じ概念へ複数の別名を導入しない。
- interfaceは利用側で定義し、将来予測だけを理由に作らない。
- interfaceは小さく保ち、テスト用mockの都合だけで全実装を抽象化しない。
- structのzero valueが無効ならconstructorまたはvalidate処理で明示する。
- optional値は、空文字と未指定を区別する必要がある場合にpointerを使う。
- DBのnullable値はrow mapping境界で扱い、domainへdriver固有型を漏らさない。
- IDは`int64`を基本とし、JSONとSQLでは正の整数として扱う。
- `BL-42`や`EP-3`のprefix解釈はCLI入力境界に限定する。
- lifecycle状態は文字列定数を持つ独自型で表し、任意文字列をdomain内部へ渡さない。
- `actionable`と`blocked`は永続状態のenumへ追加せず、dependencyから導出する。
- timestampは`time.Time`で扱い、永続化境界でUTCの固定ミリ秒RFC 3339へ変換する。
- グローバル変数による可変状態を避け、clockやI/Oは必要な境界で注入する。
- 関数は一つの判断または一つの処理段階を表し、長いboolean引数列を避ける。
- boolean引数で意味が読めない場合はoption型や意図を表す専用型を使う。
- 戻り値は呼び出し側が必要とする情報だけにし、内部DB modelをそのまま公開しない。

## 5. 命名とコメント

- Goの慣例に従い、initialismは`ID`、`URL`、`HTTP`、`SQL`、`JSON`と表記する。
- getterに`Get`を付けず、取得と外部I/Oを区別できる動詞を選ぶ。
- mutationは`Create`、`Assign`、`Start`などユースケースを表す名前にする。
- predicateは`IsTerminal`、`CanStart`のように真偽の意味が読める名前にする。
- error変数は`ErrNotFound`、error型は`ConflictError`のように命名する。
- exportedな型・関数・定数には、識別子名から始まるGoDocコメントを付ける。
- コメントはコードの逐語説明ではなく、不変条件、順序、選択理由を記述する。
- `BEGIN IMMEDIATE`やevent順序など、変更に弱い前提には設計書への参照を添える。
- TODOには目的または追跡先を記載し、曖昧な`TODO: fix`を残さない。

## 6. ドメインルールの実装

- 永続状態は`open`、`in_progress`、`done`、`cancelled`の4つだけに限定する。
- 許可される遷移は設計書の遷移表を一箇所で表現し、commandごとに重複実装しない。
- `start`ではactionable、assignee、versionを同一transaction内で検証する。
- assigneeが未設定の`start`はactorを割り当て、`assigned`の後に`status_changed`を生成する。
- terminal状態ではtitle、description、comment以外の変更を拒否する。
- `done`と`cancelled`だけが`closed_at`を持つ不変条件を維持する。
- dependencyは自己参照、cross-Epic、循環、cancelled先への新規追加を拒否する。
- dependencyの追加・削除は対象Backlogが`open`の場合だけ許可する。
- 循環判定は同一transaction内の最新状態を使い、事前確認だけで済ませない。
- actor、assignee、title、description、commentの長さと空白制約をdomain境界で検証する。
- DBの`CHECK`制約も維持し、アプリケーション検証だけを整合性境界にしない。
- no-op更新はeventを作らず、呼び出し側へ結果を明確に返す。

## 7. Application Serviceとtransaction

- transactionの開始とcommit/rollbackはApplication Serviceのユースケース境界に置く。
- mutationは`BEGIN IMMEDIATE`相当で開始し、通常の遅延transactionで代用しない。
- 処理順序は、現状取得、version確認、domain検証、projection更新、event追加、commitとする。
- projection更新と全event INSERTは必ず同一transactionに含める。
- 操作がN件のeventを作る場合、BacklogのversionをN増やす。
- event sequenceは`oldVersion+1`から連続して割り当てる。
- 一操作内の複数eventには同じoperation timestampを使う。
- event順序は設計書で定義された順序に固定し、map iterationなどへ依存させない。
- `--if-version`未指定でも、transaction内で読んだversionを更新条件へ含める。
- 更新件数0件の場合はnot foundとversion conflictを追加照会で区別する。
- rollbackのerrorで元のerrorを失わないようにし、commit後に成功結果を返す。
- `SQLITE_BUSY`のretryはtransaction全体を対象にし、途中の文だけを再実行しない。
- busy retryは最大3回の短いjitter付きbackoffとし、domain conflictはretryしない。

## 8. SQLite実装

- DBアクセスは`database/sql`を使い、driver APIへの依存を限定したadapter内へ閉じ込める。
- SQL値は必ずplaceholderで渡し、文字列連結でユーザー入力を埋め込まない。
- 識別子を動的に扱う場合はallowlistを使い、parameter化できない値を直接受け入れない。
- writerとreaderの接続設定を分け、接続ごとに必要なPRAGMAを適用する。
- writerでは`foreign_keys`、`busy_timeout`、WAL、`synchronous=NORMAL`を確認する。
- queryとWebのreaderではread-only URIと`query_only=ON`を併用する。
- extension loadingは無効化し、任意SQLを文字列prefix判定だけで防御しない。
- `Rows`は取得直後にcloseを予約し、反復後に`Rows.Err()`を確認する。
- `Stmt`、`Conn`、`Tx`など、所有したresourceのclose責務を明確にする。
- `defer tx.Rollback()`を安全網として置き、成功時だけ明示的にcommitする。
- `SELECT *`はmigration内部の検査を除いて避け、row mappingの列を明示する。
- scan順序とSELECT列順を隣接させ、schema変更時のずれをレビューしやすくする。
- timestampとJSON payloadのdecode失敗を黙ってzero valueへ変換しない。
- migrationは番号とchecksumを検証し、適用済みSQLの変更を許容しない。
- active WAL DBのbackupにmain fileの単純copyを使わない。
- SQLiteの制約違反をdomain errorへ変換する場合は、driver依存判定をstore内に置く。

## 9. イベント実装

- eventはappend-onlyとし、保存済み行へのUPDATEとDELETEを実装しない。
- event typeとpayload versionの組ごとに専用のGo型を定義する。
- payloadを`map[string]any`で組み立てず、型付きstructからencodeする。
- decode時は未知fieldを拒否し、不正payloadを正常値として扱わない。
- event envelopeのactor、時刻、Backlog IDをpayloadへ重複保存しない。
- commentは状態変更理由へ混ぜず、独立した`commented` eventにする。
- comment本文はplain textとして扱い、MarkdownやHTMLの意味を付与しない。
- `backlogs.version == MAX(backlog_events.sequence)`を全mutationで維持する。
- 未知のpayload versionはraw表示を許しても、型付き解釈を試みない。
- イベントからの完全再構築を前提にした処理を追加しない。

## 10. エラー設計とログ

- errorは無視せず、操作対象が分かる安全な文脈を`fmt.Errorf("...: %w", err)`で付ける。
- sentinel errorまたはtyped errorは、呼び出し側が`errors.Is`や`errors.As`で分岐する場合だけ使う。
- 入力不正、not found、conflict、前提条件違反、DB障害、schema不整合を区別する。
- storeの生errorをCLIへ直接表示せず、applicationまたはadapter境界で安定したcodeへ変換する。
- panicはprogrammer error以外に使わず、入力、DB、filesystem、HTTPの失敗をpanicにしない。
- error messageにdescription、comment本文、任意SQL全文を既定で含めない。
- `--verbose`でも機密性のある本文を出さず、DB path、schema version、処理時間に限定する。
- CLIの成功データはstdout、warning、診断、errorはstderrへ書く。
- JSON modeのerrorはstderrへ単一のJSON error objectとして出力する。
- library package内で`os.Exit`や`log.Fatal`を呼ばず、`main`までerrorを返す。
- 終了コードはCLI仕様の分類に合わせ、同じerrorを実行経路ごとに別codeへ変換しない。

## 11. contextと並行性

- I/O、DB、HTTPの入口から`context.Context`を伝播し、struct fieldへ保存しない。
- contextは関数の第一引数とし、optional引数として`nil`を許さない。
- timeoutやcancelを受け取った下位処理は、独自のbackground contextへ置き換えない。
- 任意SQLには既定30秒のtimeoutを適用し、cancelがdriver実行を中断することをテストする。
- goroutineを開始するコードは、終了条件、所有者、errorの伝達方法を明示する。
- channelは共有状態を隠す目的で乱用せず、同期I/Oで十分なら同期処理を選ぶ。
- goroutine内のerrorを捨てず、呼び出し元へ返すか明示的に安全な診断として扱う。
- mapやsliceを複数goroutineで共有する場合は、所有権または同期方法を明確にする。
- Web readerとCLI writerの共存はWALとbusy handlingを含むintegration testで確認する。
- network filesystem上の複数writerをサポート対象として実装しない。

## 12. CLIと機械可読出力

- command handlerは引数解析後、application inputへ変換し、結果をformatterへ渡すだけに保つ。
- actorは`--actor`、`BACKLOG_ACTOR`、OS usernameの順で解決する。
- 入力IDは数値と`BL-`または`EP-`表記を受け付け、内部では正の整数へ正規化する。
- `--format json`ではstdoutへ完全なJSON documentを一つだけ出力する。
- JSONLは1行1objectとし、進捗表示やwarningを混在させない。
- CSVは標準の`encoding/csv`を使い、改行やquoteを独自処理しない。
- JSON field名、型、nullabilityを公開契約として扱い、安易に変更しない。
- mutation結果の`events`は0件または1件でも常に配列として返す。
- 大量query結果はrow単位でstreamingし、全行をメモリへ保持しない。
- JSON streamingは途中成功に見えないよう、encode errorと出力破損をテストする。
- `--max-rows`到達時も有効な形式で閉じ、`QUERY_TRUNCATED`をstderrへ出す。
- table表示だけがTTY向け省略を行い、JSON、JSONL、CSVのデータを切り詰めない。
- 出力順序が契約に含まれる場合はSQLの`ORDER BY`で固定し、Goのmap順へ依存しない。

## 13. Web実装との境界

- v1のWeb UIにPOST、PUT、PATCH、DELETEによるmutation endpointを追加しない。
- HTTP serverはloopback以外へのbindを拒否し、認証なしのremote公開を許可しない。
- templateは`html/template`を使い、`text/template`でHTMLを生成しない。
- ユーザー入力をsafe HTMLへcastせず、title、description、actor、commentをescapeする。
- migration、template、CSS、JavaScriptは`embed`し、外部CDNや外部fontへ依存しない。
- security headerとCSPをhandler testで検証する。
- JSON APIは正しいContent-Typeを返し、内部契約であっても安定したshapeを保つ。
- accessibility上必要な意味構造をtemplate helperで壊さず、JSなしでも基本情報を読めるようにする。

## 14. テスト方針

- domain testはtable-driven testを基本とし、成功と拒否理由を同じ表で明確にする。
- test名は`TestStart_RejectsBlockedBacklog`のように対象と期待結果を表す。
- domain testでは実DBを使わず、状態遷移、入力制約、payload validationを高速に検証する。
- repository integration testでは実SQLiteを使い、DDL、migration、transaction、viewを検証する。
- DB testは一時directoryごとに独立DBを作り、実行順や共有状態へ依存させない。
- rollback testはprojectionとeventの両方が未変更であることを確認する。
- event testはsequence連続性、version一致、複数eventの順序と共通時刻を確認する。
- dependency testは自己参照、cross-Epic、直接循環、間接循環、cancelled先を網羅する。
- CLI integration testはstdout、stderr、exit codeを別々にcaptureする。
- JSONは文字列全体だけでなくdecode後のfield、型、nullabilityも検証する。
- JSONLは各行、CSVはheader、quote、改行、NULL表現を検証する。
- query security testは書き込みSQL、複文、PRAGMA、ATTACH、DDLの拒否を確認する。
- Web testはHTML escape、security header、read-only route、non-loopback拒否を確認する。
- 時刻依存testにはclockを注入し、sleepによる同期待ちを避ける。
- race testで不具合を隠すために並列testを外さず、共有状態そのものを修正する。
- fixtureとgolden fileは読みやすい最小データにし、意図しない大量差分を避ける。

## 15. レビュー観点

- 変更が正しいPhaseに属し、設計書とADRの境界を守っているか確認する。
- CLI、application、domain、store、output、webの責務が混ざっていないか確認する。
- すべてのmutationが`BEGIN IMMEDIATE`相当の一transactionに収まっているか確認する。
- projection更新とevent追加の片方だけがcommitされる経路がないか確認する。
- version増分、sequence、複数event順序が生成件数と一致するか確認する。
- dependencyと状態遷移の検証が競合可能なtransaction外へ漏れていないか確認する。
- SQLがparameter化され、read-only接続とPRAGMAが接続単位で有効か確認する。
- `Rows.Err()`、close、rollback、context cancelの扱いに漏れがないか確認する。
- error分類、終了コード、stdout/stderr、JSON shapeが既存契約を壊していないか確認する。
- ログやerrorにdescription、comment、SQL全文が漏れていないか確認する。
- Webに書き込み経路、外部asset、escape回避、remote bindが追加されていないか確認する。
- 新しい公開API、SQL view、event payloadを追加した場合、互換性とversioningを確認する。
- 正常系だけでなく、rollback、競合、busy、破損入力、cancelのtestがあるか確認する。
- `CGO_ENABLED=0 go build ./cmd/backlog`が維持されるか確認する。
- 最終確認として`make fmt-check`、`make vet`、`make test`の結果をレビューへ記載する。

## 16. 禁止事項

- domain ruleをCLIやWebだけで検証し、DBまたはtransaction境界を迂回してはならない。
- SQLiteへ外部から直接書き込む機能や、Web mutation APIをv1へ追加してはならない。
- eventを更新・削除したり、壊れたeventを自動修復したりしてはならない。
- `actionable`、`blocked`、`blocks`を正本データとして保存してはならない。
- active WAL DBのmain fileだけをbackupとしてcopyしてはならない。
- user inputをSQL、HTML、shell commandへ未検証のまま連結してはならない。
- library codeでprocess終了、標準出力、global loggerへの副作用を発生させてはならない。
- testを通すために不変条件、lint、race検出、security headerを弱めてはならない。
