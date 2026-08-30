# ADR-015: パニックと純粋関数の境界

## 状態

採用。共有契約への反映を実施する。

## 状況

第1版はCLI、SQLite、ファイルシステム、HTTPを境界に持つ。現在の実装は、外部失敗だけでなく、構築済みオブジェクトの`nil`、読み取り／書き込みモードの誤用、静的レジストリーの不整合など、呼び出し側プログラムだけが作れる状態も通常の`error`として繰り返し伝播している。一方、アプリケーションサービスとウェブ表示の一部は、外部入出力と値の判断を同じ関数内で行っている。

ADR-014は自動再試行、代替動作、失敗を隠した処理続行を採用せず、`NewServer`の`nil`読み取りモデルを構築時エラーとした。本ADRは機能範囲を増やさず、その「構築時エラー」をプログラマー不変条件として分類し、外部失敗との境界を明確にする。

## 判断

### 1. 通常のエラーとして維持するもの

次の失敗は、回復、再試行、代替動作を実装しなくても、`error`として境界まで返す。CLI経路では既存の`ExitError`分類へ変換し、HTTP経路では入力エラーまたは読み取り不能の応答へ変換する。パニックへ変換しない。

| 分類 | 現在の具体的な発生箇所 | 維持する失敗 |
|---|---|---|
| CLI・HTTP入力 | `internal/cli.RunWithVersion`、`parseGlobal`、`extractOutputFlags`、`parseID`、`resolveActor`、`internal/web.ValidateLoopbackAddress`、`parseEpicsPageQuery`、`parseIndexFilters` | 未知コマンド／オプション、引数不足、形式・識別子・実行者・アドレス・ポート・カーソル・絞り込みの不正 |
| ドメイン要求 | `internal/domain`の`Validate*`、`Status.Transition`、`NewEvent`、`internal/app.Service`の各ユースケース | 見つからない状態、版競合、担当者競合、許可されない状態遷移、依存待ち、自己／エピック間／循環／取消済み依存、入力長・空白・UTF-8・ペイロード不正 |
| 任意SQL | `internal/store/sqlite.ValidateReadOnlyQuery`、`Store.Query`、`internal/output.newRowReader` | 空文、複文、コメント、非`SELECT`／`WITH`、禁止語、重複列名、負の行上限、SQLiteの構文・実行・列取得・走査失敗 |
| SQLiteと永続データ | `OpenWriter`、`OpenReadOnly`、`configureWriter`、`configureReader`、全リポジトリ操作、`WithWriteTx`の接続・開始・コミット・ロールバック、`doctor*` | オープン・`PRAGMA`・SQL・`Scan`・`Rows.Err`・`Close`の失敗、`SQLITE_BUSY`、`SQLITE_LOCKED`、取消し、期限切れ、制約違反、破損、未知イベント、無効な保存済み状態・時刻・ペイロード |
| マイグレーション | `internal/migrate.Load`、`RunFS`、`apply` | `fs.FS`の読み取り、ファイル名・連番、SQL適用、保存済みチェックサム・版の不一致。埋め込み元が通常は静的でも、保存済みデータとの不一致は運用・整合性エラーである |
| パス・ファイル | `internal/cli.resolveDB`と`runQuery`、`internal/store/sqlite.Backup`、`absolutePath`、`lstatExists`、予約・同期・清掃関数 | 作業ディレクトリー・`Abs`・`Stat`・`Lstat`・`EvalSymlinks`・読み取り・作成・排他予約・`Sync`・`Close`・`Remove`の失敗、入力と出力の衝突、既存出力、親ディレクトリー不正、清掃失敗 |
| 出力・ネットワーク | `internal/output`の`Rows`操作、JSON／JSONL／`CSV`／表出力、`writeBytes`、`Server.ListenAndServe`、読み取りモデル呼び出し | 列型取得、行走査・反復・クローズ、JSON／`CSV`符号化、書き込み先エラーと短い書き込み、待受・提供エラー、要求中の読み取りモデル・データベースエラー |

保存済みデータの不整合は、正規CLI以外からの変更、旧版、破損を原因にし得るため、プログラマーだけが作れる「不可能状態」ではない。`doctor`の`fail`／`unknown`結果を含め、診断可能な通常結果またはエラーとして維持する。

`SQLITE_BUSY`／`SQLITE_LOCKED`、版競合、取消し、書き込み先の失敗、HTTP読み取り失敗に自動再試行、代替動作、失敗を隠した処理続行を追加しない。`resolveDB`の`Getwd`／`Stat`失敗も暗黙に`.`へ切り替えず、実装時に通常のエラーとして返す。

### 2. パニックを許すプログラマー不変条件

パニックは、外部値をすべて検証した後に、同一バイナリーの呼び出し側または静的成果物だけが破れる次の状態に限定する。公開CLI入力、データベース内容、ファイル、ネットワーク、書き込み先の失敗を原因にしてはならない。

| 不変条件 | 対象 | 判断 |
|---|---|---|
| 静的定義が自己矛盾しない | `internal/cli.newFlagSet`の未知／非終端レジストリー（既存パニック）、終端の`nil` `runner`、`internal/migrate.migrationNamePattern`（既存`regexp.MustCompile`） | パニックを維持または通常エラーからパニックへ変更する。利用者入力による未知コマンドは従来どおり終了値2である |
| 必須依存を持つ構築済み値だけを使う | `internal/app.New(nil, ...)`、`internal/web.NewServer(nil, ...)`、`nil`の`web.Option`、`internal/cli.newWebProvider`の`nil` `service`／`store` | 構築時にパニックする。`app.New`の`nil` `clock`は「既定時計を選ぶ」明示オプションなのでパニック対象外。構築後の各メソッドにある重複した`nil`検査と`Service.now`の時計代替動作は削除する |
| `Store`のモードは静的呼び出し経路と一致する | 書き込み専用の`Store.Migrate`／`WithWriteTx`、読み取り専用の`Store.Query`／`Backup`／`Doctor`、`nil`のトランザクションコールバック、`Tx`の`nil`接続、`migrate.RunFS`の`nil`データベース | モード・コールバック・内部ハンドルの誤用はパニックする。`OpenWriter`／`OpenReadOnly`自体の失敗、閉じたハンドルのデータベースエラー、`Close(nil)`の冪等な清掃は通常エラーまたは何もしない動作のままにする |
| アプリケーションが生成するイベント仕様は有効 | `Service.CreateBacklog`と`mutateBacklog`が、検証済み入力・検証済み保存値・固定`eventSpec`から呼ぶ`domain.NewEvent` | その限定された呼び出し位置での失敗はパニックする。汎用の`domain.NewEvent`／`EncodePayload`／`DecodePayload`は検証APIとして`error`を返し続ける |
| 内部アダプターの行プロトコルは自己整合する | `internal/cli.materializedRows.Scan`の現在行、列数、`*any`の出力先、`internal/output.writeJSONObject`の列数と値数、`nil`の`output.Rows` | 呼び出し側の実装不具合だけなのでパニックする。`Rows.Columns`／`ColumnTypes`／`Scan`／`Err`／`Close`が返すドライバー・データ提供元のエラーは通常エラーのままにする |
| 埋め込みウェブ成果物はビルドと一致する | `internal/web.NewServer`の固定テンプレート解析、固定名の静的資産読み取り、`renderTemplate`のテンプレート名・表示型不一致 | パニックする。`http.ResponseWriter`への書き込み失敗と読み取りモデル失敗は外部失敗なのでパニックしない |
| ライフサイクル操作は固定呼び出し集合に属する | `domain.Status.Transition`へ渡す未知の`LifecycleAction` | 未知の操作だけパニックする。既知の操作が現在状態から許可されない場合、および保存済み状態が不正な場合は通常のドメイン／走査エラーとする |

パニックをCLIの安定したエラー文言・終了値へ変換する`recover`は追加しない。CLIのプログラマーパニックはプロセスを異常終了させる。HTTPは`net/http`が持つ要求単位の標準隔離を利用するが、アプリケーション独自の`recover`、代替HTML、空読み取りモデル、処理続行は追加しない。

### 3. 純粋関数の抽出候補

入出力を行う関数は、外部事実の取得と永続化だけを担当し、取得済み値から次状態・表示値・経路候補を作る処理を純粋関数へ渡す。次を実装候補とする。

| 現在のファイル／関数 | 抽出する純粋関数 | 効果と受け入れ可能な目安 |
|---|---|---|
| `internal/app/service.go`: `UpdateBacklog` | `planBacklogUpdate(current, input, hasDependencies, now) (next, specs, error)` | エピック存在確認と依存照会をサービスへ残し、題名・説明・エピック変更、無変更、最大2イベントの順序をデータベースなしで決定する。現在の約44行のクロージャからデータベース分岐2か所を除き、計画関数を表駆動で検証できる |
| `internal/app/service.go`: `lifecycle` | `planLifecycle(current, input, action, blocked, now) (next, specs, error)` | 未充足依存の照会だけをサービスへ残し、遷移、`closed_at`、自動割り当て、`release`時の`unassign`、イベント順をデータベースなしで決定する。現在の約37行のクロージャからデータベースエラー経路を分離する |
| `internal/cli/cli.go`: `resolveDB` | `databaseCandidates(explicit, environment, cwd string) []string` | `os.Getenv`、`os.Getwd`、`os.Stat`を薄い境界へ限定し、親探索順を純粋にする。`Getwd`／`Stat`エラーを`.`への代替動作と混同しない |
| `internal/cli/web_adapter.go`: `ListEpics`、`ListBacklogs`、`ListEvents` | `makeEpicPage`、`makeBacklogPage`、`makeEventPage` | サービス／SQL呼び出しと、検索、変換、並べ替え、ページ分割を分離する。各アダプターメソッドの通常エラーは外部呼び出し箇所だけになり、検索・順序・カーソルをデータベースなしで検証できる |
| `internal/web/view.go`: `loadEpicsView`、`loadIndex` | `makeEpicsView(query, page, children)`、`makeIndexView(filters, data)` | データ提供元の呼び出しと、カード作成、状態順、各表示の列・ページリンク・イベントグループ作成を分離する。純粋な表示変換は既存の`make*`関数を再利用し、処理部の503分岐数を増やさない |
| `internal/store/sqlite/backup.go`: `Backup`の経路集合・衝突判定 | `planBackupPaths(source, output string) backupPathPlan` | `Abs`／`Lstat`／予約／同期／削除を境界に残し、正規化済み入力から元・付随・出力先のファイル集合と比較組を作る。清掃エラーを判断ロジックへ混ぜず、既存の安全な同一ファイル確認は維持する |

既に純粋な`ValidateReadOnlyQuery`、`buildBacklogListQuery`、`buildEventQuery`、`presentEvent`、`makeEventGroups`、`paginate`などを、抽象化のためだけに別パッケージへ移さない。汎用`utils`パッケージ、インターフェース追加、ゴルーチン、再試行、キャッシュは非目標とする。

## 実装分割と受け入れ条件

### 実装その1: コア不変条件とアプリケーション計画関数

書き込み範囲は`internal/app/**`、`internal/domain/status.go`、`internal/store/sqlite/**`、`internal/migrate/runner.go`と直接対応する開発者テストだけとする。

受け入れ条件:

1. 上表のコアにおけるプログラマー誤用だけがパニックし、入力、保存済み不整合、SQLite、マイグレーション、バックアップ、取消しは`error`のままである。
2. `planBacklogUpdate`と`planLifecycle`は入出力を行わず、無変更、イベント順、版増分前のイベント数、`closed_at`、`assign`／`unassign`を表駆動テストで固定する。
3. `app.Service`の12個の`store`に対する`nil`検査と時計代替動作をコンストラクター不変条件へ集約し、通常経路の戻り値・イベント・トランザクションを変えない。
4. 自動再試行、代替動作、`recover`を追加しない。

### 実装その2: CLI・出力アダプター境界

書き込み範囲は`internal/cli/cli.go`、`internal/output/**`と直接対応する開発者テストだけとし、実装その1・その3のファイルを編集しない。

受け入れ条件:

1. 終端の`nil` `runner`、非公開の実体化済み行プロトコル、`nil`の`output.Rows`だけをパニック対象とし、フラグ、SQLファイル、データベース探索、書き込み先、`Rows`のデータ提供元の失敗は既存のCLI分類へ返す。
2. `resolveDB`は入出力境界と`databaseCandidates`へ分離し、探索順を維持しつつ`Getwd`／`Stat`の非`NotExist`失敗を隠さない。
3. `serve`はレジストリーの`databaseServer`契約どおり読み取り専用の`Store`を開き、`query-only`設定を維持する。この監査で確認した現在の書き込み接続を残さない。
4. `stdout`、`stderr`、JSON、終了値の既存契約を維持する。

### 実装その3: ウェブ構築不変条件と純粋表示変換

書き込み範囲は`internal/web/**`、`internal/cli/web_adapter.go`と直接対応する開発者テストだけとし、実装その1・その2のファイルを編集しない。

受け入れ条件:

1. `nil`のデータ提供元／オプション、固定テンプレート・資産・表示型不整合だけがパニックし、URL入力、待受処理、データ提供元、データベース、`ResponseWriter`の失敗は通常のエラー／HTTP応答のままである。
2. `loadEpicsView`／`loadIndex`とウェブ用データ提供元の外部呼び出しを、純粋なページ／表示変換から分離する。HTML、順序、ページ分割、未知／不正イベント表示を変えない。
3. 独自`recover`、空のデータ提供元、代替テンプレート、再試行を追加しない。

### 独立品質保証

品質保証担当は本番コードを変更せず、必要な成果物がある場合だけ統括役が指定する`qa/panic-pure/**`を使う。

受け入れ条件:

1. 各許容パニックを子プロセスまたはHTTP要求単位で独立検証し、外部入力、データベース破損、ビジー／ロック状態、取消し、ファイル・書き込み先・待受処理の失敗がパニックしないことを反例として確認する。
2. CLIの終了値2〜8、`stdout`／`stderr`、JSON、`doctor`結果、バックアップ清掃、HTTPの`4xx`／`503`、未知／不正イベント表示を回帰確認する。
3. `go test ./...`、`go vet ./...`、`make fmt-check`、`make test-race`を実行し、データ競合またはパニックの握り潰しがないことを確認する。
4. 実装前後で、通常エラーを返す重複した`nil`／モード検査数、計画関数内の入出力呼び出し数、対象関数の分岐数を記録する。行数増加だけを成功条件にしない。

## 設計同期

新しいADRが必要である。ADR-014は自動回復を削除するが、プログラマー不変条件、パニックの上端、純粋関数境界を決めていない。本ADRの承認後、既存ADR-014を改変せず、次を別の統括役または技術責任者所有作業で同期する。

- `docs/adr/README.md`へADR-015を追加する。
- `docs/guidelines/golang.md`のエラー設計へ、外部失敗とプログラマー不変条件、`recover`禁止を反映する。
- `docs/design/02-architecture.md`へ、入出力の処理順序制御と純粋な判断／現在状態表の分離を反映する。
- `docs/design/11-testing-and-acceptance.md`へ、子プロセスのパニック試験と外部失敗がパニックしない反例を追加する。

設計同期が承認されるまで実装を開始しない。ウェブ設計の内部JSON APIに関する既存の同期漏れは`BL-76`の別問題であり、本ADRのパニック判断へ混ぜない。

## 影響

- 予期した外部失敗のCLI／HTTP契約は変わらない。
- プログラマー不変条件は早く、回復不能として失敗し、通常エラーの伝播分岐を減らせる。
- パニックは可用性機構ではない。CLIは異常終了し、HTTPは標準ライブラリーの要求隔離を超えて回復しない。
- 純粋関数化は副作用の件数自体を増減させず、外部事実の取得、判断、永続化／表示を別々に検証可能にする。
