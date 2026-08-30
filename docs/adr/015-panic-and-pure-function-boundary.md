# ADR-015: パニックと純粋関数の境界

## 状態

採用。共有契約への反映を実施する。

## 状況

v1はCLI、SQLite、ファイルシステム、HTTPを境界に持つ。現在の実装は、外部失敗だけでなく、構築済みオブジェクトのnil、読み取り／書き込みモードの誤用、静的レジストリーの不整合など、呼び出し側プログラムだけが作れる状態も通常の`error`として繰り返し伝播している。一方、アプリケーションサービスとウェブ表示の一部は、外部I/Oと値の判断を同じ関数内で行っている。

ADR-014は自動再試行、fallback、fail openを採用せず、`NewServer`のnil読み取りモデルを構築時エラーとした。本ADRは機能範囲を増やさず、その「構築時エラー」をプログラマー不変条件として分類し、外部失敗との境界を明確にする。

## 判断

### 1. 通常のエラーとして維持するもの

次の失敗は、回復、再試行、代替動作を実装しなくても、`error`として境界まで返す。CLI経路では既存の`ExitError`分類へ変換し、HTTP経路では入力エラーまたは読み取り不能の応答へ変換する。パニックへ変換しない。

| 分類 | 現在の具体的な発生箇所 | 維持する失敗 |
|---|---|---|
| CLI・HTTP入力 | `internal/cli.RunWithVersion`、`parseGlobal`、`extractOutputFlags`、`parseID`、`resolveActor`、`internal/web.ValidateLoopbackAddress`、`parseEpicsPageQuery`、`parseIndexFilters` | 未知コマンド／オプション、引数不足、形式・識別子・実行者・アドレス・ポート・カーソル・絞り込みの不正 |
| ドメイン要求 | `internal/domain`の`Validate*`、`Status.Transition`、`NewEvent`、`internal/app.Service`の各ユースケース | 見つからない状態、版競合、担当者競合、許可されない状態遷移、依存待ち、自己／エピック間／循環／取消済み依存、入力長・空白・UTF-8・ペイロード不正 |
| 任意SQL | `internal/store/sqlite.ValidateReadOnlyQuery`、`Store.Query`、`internal/output.newRowReader` | 空文、複文、コメント、非`SELECT`／`WITH`、禁止語、重複列名、負の行上限、SQLiteの構文・実行・列取得・走査失敗 |
| SQLiteと永続データ | `OpenWriter`、`OpenReadOnly`、`configureWriter`、`configureReader`、全repository、`WithWriteTx`の接続・開始・コミット・ロールバック、`doctor*` | オープン・PRAGMA・SQL・`Scan`・`Rows.Err`・`Close`の失敗、`SQLITE_BUSY`、`SQLITE_LOCKED`、取消し、期限切れ、制約違反、破損、未知イベント、無効な保存済み状態・時刻・ペイロード |
| マイグレーション | `internal/migrate.Load`、`RunFS`、`apply` | `fs.FS`の読み取り、ファイル名・連番、SQL適用、保存済みチェックサム・版の不一致。埋め込み元が通常は静的でも、保存済みデータとの不一致は運用・整合性エラーである |
| パス・ファイル | `internal/cli.resolveDB`と`runQuery`、`internal/store/sqlite.Backup`、`absolutePath`、`lstatExists`、予約・同期・清掃関数 | 作業ディレクトリー・`Abs`・`Stat`・`Lstat`・`EvalSymlinks`・読み取り・作成・排他予約・`Sync`・`Close`・`Remove`の失敗、入力と出力の衝突、既存出力、親ディレクトリー不正、清掃失敗 |
| 出力・ネットワーク | `internal/output`の`Rows`操作、JSON／JSONL／CSV／表出力、`writeBytes`、`Server.ListenAndServe`、読み取りモデル呼び出し | 列型取得、行走査・反復・クローズ、JSON／CSV符号化、writerエラーとshort write、listen／serveエラー、要求中の読み取りモデル・データベースエラー |

保存済みデータの不整合は、正規CLI以外からの変更、旧版、破損を原因にし得るため、プログラマーだけが作れる「不可能状態」ではない。`doctor`のfail／unknown結果を含め、診断可能な通常結果またはエラーとして維持する。

`SQLITE_BUSY`／`SQLITE_LOCKED`、版競合、取消し、writer失敗、HTTP読み取り失敗に自動再試行、fallback、fail openを追加しない。`resolveDB`の`Getwd`／`Stat`失敗も暗黙に`.`へ切り替えず、実装時に通常のエラーとして返す。

### 2. パニックを許すプログラマー不変条件

パニックは、外部値をすべて検証した後に、同一バイナリーの呼び出し側または静的成果物だけが破れる次の状態に限定する。公開CLI入力、データベース内容、ファイル、ネットワーク、writerの失敗を原因にしてはならない。

| 不変条件 | 対象 | 判断 |
|---|---|---|
| 静的定義が自己矛盾しない | `internal/cli.newFlagSet`の未知／非leafレジストリー（既存panic）、leafのnil `runner`、`internal/migrate.migrationNamePattern`（既存`regexp.MustCompile`） | panicを維持または通常エラーからpanicへ変更する。利用者入力による未知コマンドは従来どおり終了値2である |
| 必須依存を持つ構築済み値だけを使う | `internal/app.New(nil, ...)`、`internal/web.NewServer(nil, ...)`、nil `web.Option`、`internal/cli.newWebProvider`のnil service/store | 構築時にpanicする。`app.New`のnil clockは「既定時計を選ぶ」明示オプションなのでpanic対象外。構築後の各メソッドにある重複nil guardと`Service.now`の時計fallbackは削除する |
| Storeのモードは静的呼び出し経路と一致する | writer専用の`Store.Migrate`／`WithWriteTx`、reader専用の`Store.Query`／`Backup`／`Doctor`、nil transaction callback、`Tx`のnil connection、`migrate.RunFS`のnil DB | モード・callback・内部handleの誤用はpanicする。`OpenWriter`／`OpenReadOnly`自体の失敗、閉じたhandleのDBエラー、`Close(nil)`の冪等な清掃は通常エラーまたはno-opのままにする |
| アプリケーションが生成するイベント仕様は有効 | `Service.CreateBacklog`と`mutateBacklog`が、検証済み入力・検証済み保存値・固定`eventSpec`から呼ぶ`domain.NewEvent` | その限定された呼び出し位置での失敗はpanicする。汎用の`domain.NewEvent`／`EncodePayload`／`DecodePayload`は検証APIとして`error`を返し続ける |
| 内部adapterの行プロトコルは自己整合する | `internal/cli.materializedRows.Scan`の現在行、列数、`*any` destination、`internal/output.writeJSONObject`の列数と値数、nil `output.Rows` | 呼び出し側の実装不具合だけなのでpanicする。`Rows.Columns`／`ColumnTypes`／`Scan`／`Err`／`Close`が返すdriver/providerエラーは通常エラーのままにする |
| 埋め込みウェブ成果物はビルドと一致する | `internal/web.NewServer`の固定テンプレート解析、固定名の静的asset読み取り、`renderTemplate`のテンプレート名・view型不一致 | panicする。`http.ResponseWriter`への書き込み失敗と読み取りモデル失敗は外部失敗なのでpanicしない |
| lifecycle actionは固定呼び出し集合に属する | `domain.Status.Transition`へ渡す未知の`LifecycleAction` | 未知actionだけpanicする。既知actionが現在状態から許可されない場合、および保存済みstatusが不正な場合は通常のドメイン／走査エラーとする |

panicをCLIの安定したエラー文言・終了値へ変換する`recover`は追加しない。CLIのプログラマーpanicはプロセスを異常終了させる。HTTPは`net/http`が持つ要求単位の標準隔離を利用するが、アプリケーション独自の`recover`、代替HTML、空読み取りモデル、処理続行は追加しない。

### 3. 純粋関数の抽出候補

I/Oを行う関数は、外部事実の取得と永続化だけを担当し、取得済み値から次状態・表示値・経路候補を作る処理を純粋関数へ渡す。次を実装候補とする。

| 現在のファイル／関数 | 抽出する純粋関数 | 効果と受け入れ可能な目安 |
|---|---|---|
| `internal/app/service.go`: `UpdateBacklog` | `planBacklogUpdate(current, input, hasDependencies, now) (next, specs, error)` | Epic存在確認と依存照会をserviceへ残し、題名・説明・Epic変更、no-op、最大2イベントの順序をDBなしで決定する。現在の約44行のclosureからDB分岐2か所を除き、plannerを表駆動で検証できる |
| `internal/app/service.go`: `lifecycle` | `planLifecycle(current, input, action, blocked, now) (next, specs, error)` | 未充足依存の照会だけをserviceへ残し、遷移、closed_at、auto-assign、release時unassign、イベント順をDBなしで決定する。現在の約37行のclosureからDBエラー経路を分離する |
| `internal/cli/cli.go`: `resolveDB` | `databaseCandidates(explicit, environment, cwd string) []string` | `os.Getenv`、`os.Getwd`、`os.Stat`を薄い境界へ限定し、親探索順を純粋にする。`Getwd`／`Stat`エラーを`.`へのfallbackと混同しない |
| `internal/cli/web_adapter.go`: `ListEpics`、`ListBacklogs`、`ListEvents` | `makeEpicPage`、`makeBacklogPage`、`makeEventPage` | service／SQL呼び出しと、検索、変換、並べ替え、paginationを分離する。各adapterメソッドの通常エラーは外部呼び出し箇所だけになり、検索・順序・cursorをDBなしで検証できる |
| `internal/web/view.go`: `loadEpicsView`、`loadIndex` | `makeEpicsView(query, page, children)`、`makeIndexView(filters, data)` | provider呼び出しと、カード作成、status順、各表示の列・ページリンク・event group作成を分離する。純粋な表示変換は既存の`make*`関数を再利用し、handlerの503分岐数を増やさない |
| `internal/store/sqlite/backup.go`: `Backup`の経路集合・衝突判定 | `planBackupPaths(source, output string) backupPathPlan` | `Abs`／`Lstat`／予約／同期／削除を境界に残し、正規化済み入力からsource・sidecar・destination集合と比較組を作る。清掃エラーを判断ロジックへ混ぜず、既存の安全な同一file確認は維持する |

既に純粋な`ValidateReadOnlyQuery`、`buildBacklogListQuery`、`buildEventQuery`、`presentEvent`、`makeEventGroups`、`paginate`などを、抽象化のためだけに別パッケージへ移さない。汎用`utils`パッケージ、interface追加、goroutine、再試行、cacheは非目標とする。

## 実装分割と受け入れ条件

### 実装A: core不変条件とアプリケーションplanner

書き込み範囲は`internal/app/**`、`internal/domain/status.go`、`internal/store/sqlite/**`、`internal/migrate/runner.go`と直接対応する開発者テストだけとする。

受け入れ条件:

1. 上表のcoreプログラマー誤用だけがpanicし、入力、保存済み不整合、SQLite、マイグレーション、バックアップ、取消しは`error`のままである。
2. `planBacklogUpdate`と`planLifecycle`はI/Oを行わず、no-op、イベント順、版増分前のevent数、closed_at、assign/unassignを表駆動テストで固定する。
3. `app.Service`の12個のstore nil guardと時計fallbackをコンストラクター不変条件へ集約し、通常経路の戻り値・イベント・トランザクションを変えない。
4. 自動再試行、fallback、`recover`を追加しない。

### 実装B: CLI・出力adapter境界

書き込み範囲は`internal/cli/cli.go`、`internal/output/**`と直接対応する開発者テストだけとし、実装A・Cのファイルを編集しない。

受け入れ条件:

1. leafのnil runner、private materialized-row protocol、nil `output.Rows`だけをpanic対象とし、flag、SQLファイル、DB探索、writer、Rows providerの失敗は既存のCLI分類へ返す。
2. `resolveDB`はI/O境界と`databaseCandidates`へ分離し、探索順を維持しつつ`Getwd`／`Stat`の非`NotExist`失敗を隠さない。
3. `serve`はレジストリーの`databaseServer`契約どおり読み取り専用Storeを開き、query-only設定を維持する。この監査で確認した現在のwriter openを残さない。
4. stdout、stderr、JSON、終了値の既存契約を維持する。

### 実装C: ウェブ構築不変条件と純粋表示変換

書き込み範囲は`internal/web/**`、`internal/cli/web_adapter.go`と直接対応する開発者テストだけとし、実装A・Bのファイルを編集しない。

受け入れ条件:

1. nil provider／option、固定テンプレート・asset・view不整合だけがpanicし、URL入力、listener、provider、DB、ResponseWriterの失敗は通常のエラー／HTTP応答のままである。
2. `loadEpicsView`／`loadIndex`とweb providerの外部呼び出しを、純粋なpage／view変換から分離する。HTML、順序、pagination、unknown／invalid event表示を変えない。
3. 独自`recover`、空provider、代替テンプレート、再試行を追加しない。

### 独立QA

QAは本番コードを変更せず、必要な成果物がある場合だけ統括役が指定する`qa/panic-pure/**`を使う。

受け入れ条件:

1. 各許可panicを子プロセスまたはHTTP要求単位で独立検証し、外部入力、DB破損、busy／locked、取消し、ファイル・writer・listener失敗がpanicしないことを反例として確認する。
2. CLIの終了値2〜8、stdout／stderr、JSON、doctor結果、バックアップ清掃、HTTP 4xx／503、unknown／invalid event表示を回帰確認する。
3. `go test ./...`、`go vet ./...`、`make fmt-check`、`make test-race`を実行し、raceまたはpanicの握り潰しがないことを確認する。
4. 実装前後で、通常エラーを返す重複nil／mode guard数、planner内のI/O呼び出し数、対象関数の分岐数を記録する。行数増加だけを成功条件にしない。

## 設計同期

新しいADRが必要である。ADR-014は自動回復を削除するが、プログラマー不変条件、panicの上端、純粋関数境界を決めていない。本ADRの承認後、既存ADR-014を改変せず、次を別の統括役または技術責任者所有作業で同期する。

- `docs/adr/README.md`へADR-015を追加する。
- `docs/guidelines/golang.md`のエラー設計へ、外部失敗とプログラマー不変条件、`recover`禁止を反映する。
- `docs/design/02-architecture.md`へ、I/O orchestrationと純粋なdecision／projectionの分離を反映する。
- `docs/design/11-testing-and-acceptance.md`へ、子プロセスpanic試験と外部失敗がpanicしない反例を追加する。

設計同期が承認されるまで実装を開始しない。ウェブ設計の内部JSON APIに関する既存の同期漏れはBL-76の別問題であり、本ADRのpanic判断へ混ぜない。

## 影響

- 予期した外部失敗のCLI／HTTP契約は変わらない。
- プログラマー不変条件は早く、回復不能として失敗し、通常エラーの伝播分岐を減らせる。
- panicは可用性機構ではない。CLIは異常終了し、HTTPは標準ライブラリーの要求隔離を超えて回復しない。
- 純粋関数化は副作用の件数自体を増減させず、外部事実の取得、判断、永続化／表示を別々に検証可能にする。
