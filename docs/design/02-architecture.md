# アーキテクチャ

## 1. 構成

```mermaid
flowchart LR
    A[Human / Agent] --> CLI[CLI Adapter]
    CLI --> APP[Application Service]
    APP --> DOMAIN[Domain Rules]
    APP --> STORE[SQLite Store]
    STORE --> DB[(SQLite DB)]

    Q[query command] --> QRY[Read-only Query Service]
    QRY --> DB

    B[Browser] --> WEB[Embedded HTTP Server]
    WEB --> READ[Read Model Service]
    READ --> DB

    MIG[Embedded Migrations] --> STORE
    ASSET[Embedded HTML/CSS/JS] --> WEB
```

## 2. レイヤー責務

| レイヤー | 責務 |
|---|---|
| CLIアダプター | 引数解析、入力検証、出力形式選択、終了コード変換 |
| アプリケーションサービス | ユースケースの処理順序、トランザクション境界 |
| ドメインルール | 状態遷移、依存充足、循環禁止、担当者規則 |
| SQLite保存層 | SQL実行、行の対応付け、マイグレーション、データベース設定 |
| クエリーサービス | 読み取り専用SQLの検証・実行・動的行出力 |
| 読み取りモデルサービス | カンバン・一覧・時系列画面への問い合わせ |
| HTTPサーバー | ループバックHTTP、HTML画面、静的アセット、ヘルスチェック |

## 3. 書き込み処理

```mermaid
sequenceDiagram
    participant C as CLI
    participant A as Application Service
    participant D as Domain Rules
    participant S as SQLite

    C->>A: command + actor + if-version
    A->>S: BEGIN IMMEDIATE
    A->>S: 現在状態・dependency取得
    A->>D: 遷移と入力を検証
    D-->>A: next state / event payload
    A->>S: UPDATE projection WHERE version = expected
    A->>S: INSERT 1..N events, sequence = old version + 1..N
    A->>S: COMMIT
    A-->>C: updated entity + event metadata
```

## 4. 読み取り処理

- 通常の `show/list/events` は型付きリポジトリを使う。
- `query` は型へ対応付けず、SQLiteの動的な列集合を整形器へ渡す。
- ウェブ画面は書き込みAPIを持たず、HTMLの読み取りモデルを利用する。
- 物理テーブルより互換性のあるSQLビューを公開契約とする。

### 4.1 機能コアと命令型シェル

- CLI、HTTP、SQLite、ファイルシステム、writerなどの外部境界は命令型シェル（imperative shell）に置き、入力・I/O・永続化・応答の順序とエラー伝播を担当する。
- 検証済み入力と取得済みの事実から次状態、イベント仕様、経路候補、HTML表示モデルを作る処理は機能コア（functional core）の純粋関数へ分離する。純粋関数はI/O、`context.Context`、グローバル可変状態に依存しない。
- 入力、I/O、データベース、永続データ、マイグレーション、運用失敗は通常の`error`として境界へ返し、自動再試行、fallback、fail open、アプリケーション独自の`recover`を行わない。
- パニックは、同一バイナリーの呼び出し側または固定された静的成果物だけが作れるプログラマー不変条件・不可能状態に限定する。外部値や外部障害をパニックへ変換しない。

## 5. ソース構成案

```text
cmd/backlog/
  main.go
internal/
  app/                 # ユースケース
  domain/              # entity、状態遷移、payload型
  store/sqlite/        # repository、transaction、query
  migrate/             # migration runner
  output/              # table/json/jsonl/csv
  cli/                 # command定義
  web/                 # HTTP handler、read model
migrations/            # go:embed対象
web/
  templates/           # go:embed対象
  static/              # CSS、vanilla JS
```

## 6. 技術選択

| 項目 | 選択 |
|---|---|
| 言語 | Go |
| データベースAPI | `database/sql` |
| SQLiteドライバー | ネイティブコード連携不要の純粋なGo製ドライバー |
| CLIパーサー | Cobra相当のサブコマンド対応ライブラリ |
| ウェブ | `net/http` + `html/template` + 少量の標準JavaScript |
| アセット | `embed` |
| マイグレーション | バイナリ内の番号付きSQL |
| リリース | GoReleaser相当の自動化 |

## 7. 設計境界

- SQLiteは正本だが、外部プログラムによる直接書き込みはサポートしない。
- イベントログは監査・分析用であり、第1版では完全なイベントソーシングを保証しない。
- CLIのJSONと公開SQLビューを互換性契約とする。
- ウェブ内部HTTP APIは第1版へ含めない。画面の再読み込みはHTMLのGETで行う。
