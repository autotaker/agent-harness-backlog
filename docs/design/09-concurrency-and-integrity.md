# 整合性・並行制御

## 1. SQLite実行モデル

- ジャーナルモードはWAL。
- 複数の読み取り側と単一の書き込み側を想定する。
- CLIの更新操作と読み取り専用ウェブサーバーは同時利用可能とする。
- ネットワークファイルシステム上の同時書き込みは対象外とする。

## 2. 更新操作のトランザクション

すべての更新操作は次の順序で処理する。

```text
1. BEGIN IMMEDIATE
2. Backlogとdependencyを取得
3. --if-versionを確認
4. domain ruleを検証
5. 生成するevent列を確定する
6. 現在状態またはdependencyを更新
7. `backlogs.version` をevent件数Nだけ増やす
8. `old_version + 1 ... old_version + N` のsequenceでeventをINSERT
9. COMMIT
```

失敗時はすべてロールバックする。

## 3. 楽観ロック

更新SQLは `version` を条件へ含める。

```sql
UPDATE backlogs
SET
    status = ?,
    version = version + :event_count,
    updated_at = :updated_at,
    closed_at = :closed_at
WHERE id = :id
  AND version = :expected_version;
```

更新件数が0なら、見つからない場合と版の競合を追加の `SELECT` で判別する。

- 一つの操作が `N` 件のイベントを生成する場合、`version` は `N` 増加する。
- `--if-version` を省略してもトランザクション内で取得した `version` を使う。
- `--if-version` 指定時は呼び出し側が見たリビジョンとの一致も検証する。

## 4. イベント連番

- 作成時: `backlogs.version = 1`, `created.sequence = 1`
- 変更時: `N` 件のイベントへ `old_version + 1 ... old_version + N` を割り当てる。
- イベントを `INSERT` した後にコミットする。
- `UNIQUE` `(backlog_id, sequence)` が重複を防ぐ。

## 5. 依存関係の追加

```mermaid
flowchart TD
    A[add A depends_on B] --> B{A == B?}
    B -->|yes| X[reject]
    B -->|no| C{same Epic?}
    C -->|no| X
    C -->|yes| D{A.status == open?}
    D -->|no| X
    D -->|yes| E{B.status == cancelled?}
    E -->|yes| X
    E -->|no| F{B reaches A?}
    F -->|yes| X
    F -->|no| G[insert dependency]
    G --> H[increment A.version]
    H --> I[append dependency_added]
```

循環検出SQLの概念例:

```sql
WITH RECURSIVE reachable(id) AS (
    SELECT depends_on_id
    FROM backlog_dependencies
    WHERE backlog_id = :depends_on_id

    UNION

    SELECT d.depends_on_id
    FROM backlog_dependencies d
    JOIN reachable r ON d.backlog_id = r.id
)
SELECT 1
FROM reachable
WHERE id = :backlog_id
LIMIT 1;
```

## 6. `start` 競合

`start` は次を一つのトランザクション内で確認する。

1. `status` が `open`
2. 未充足依存関係が0
3. `assignee` が `NULL` または `actor` と同じ
4. `version` が期待値と一致

条件成立後、必要なら `assignee` 設定と `status` 変更を行う。`assignee` 設定と `status` 変更は一回の操作だが、イベントは次の2件を発生させる。

1. `assigned`（`assignee` が `NULL` だった場合）
2. `status_changed`

この場合 `version` は2増加する。CLI応答は最終 `version` と2件のイベントを連番順で返す。

複数のイベントを生成する操作は、一つの操作時刻を共有し、次の順序へ固定する。

| 操作 | イベント順序 |
|---|---|
| `start` + 自動割り当て | `assigned` → `status_changed` |
| `release --unassign` | `status_changed` → `assigned` |
| エピック変更 + `metadata` 変更 | `epic_changed` → `metadata_changed` |

### 代替案

一操作一イベントへまとめるとイベント種別の意味が曖昧になるため採用しない。

## 7. ビジー状態の処理

- `busy_timeout = 5000ms`
- `SQLITE_BUSY` と `SQLITE_LOCKED` は自動再試行せず、呼び出し側へ返す。
- `busy_timeout` はSQLite接続の待機設定として維持する。
- ドメイン競合、版の競合、ビジー状態のいずれもアプリケーション側で自動再試行しない。

## 8. 整合性診断

`backlog doctor`はURIの読み取り専用接続と`query_only`を使い、最初の検査前に読み取りトランザクションを開始する。すべての検査を同じSQLiteスナップショットで実行してから終了する。同時書き込みはWALの規則どおり継続できるが、診断結果へ複数時点を混在させない。

検査は次の識別子と順序へ固定する。

| 順序 | 識別子 | 検査と件数 |
|---:|---|---|
| 1 | `sqlite_integrity` | `PRAGMA integrity_check`。正確に一行の`ok`以外は、返された行ごとに一件 |
| 2 | `foreign_keys` | `PRAGMA foreign_key_check`。返された外部キー違反行ごとに一件 |
| 3 | `migrations` | 埋め込み済みマイグレーションと`schema_migrations`の版、名前、チェックサム。欠落版、余分な版、不一致の版ごとに一件 |
| 4 | `backlog_versions` | 各バックログの`version`が最大イベント`sequence`と一致し、イベントが一件以上あること。違反バックログごとに一件 |
| 5 | `event_sequences` | 各バックログのイベントが`1`から最大値まで重複なく連続すること。違反バックログごとに一件 |
| 6 | `backlog_state` | `done`と`cancelled`だけが`closed_at`を持ち、`open`と`in_progress`は持たないこと。違反バックログごとに一件 |
| 7 | `dependency_self` | 自己依存。違反する辺ごとに一件 |
| 8 | `dependency_epics` | 依存元と依存先のエピックが異なる辺。違反する辺ごとに一件 |
| 9 | `dependency_cycles` | 再帰クエリーで自分自身へ到達できるバックログ。循環へ参加する異なるバックログ識別子ごとに一件 |
| 10 | `event_payloads` | 既知のイベント種別とペイロード版の厳密なスキーマ検証。壊れた既知イベントごとに一件 |

同じ違反を実行計画や地図の反復順に依存して重複計上しない。結果は上表の順、各検査内部では主キーの昇順で評価し、表形式とJSONで同じ件数にする。

`sqlite_integrity`がSQLiteの破損または非データベース形式を検出した場合は`fail`とする。必要な表または列が存在せず後続の安全な実行ができない場合は、その原因となる`migrations`を`fail`、依存する検査を`skipped`とする。権限、入出力、ロックなどの運用上の失敗で検査結果自体を構築できない場合は診断結果ではなくCLI実行エラーとする。

`event_payloads`は[イベントスキーマ](05-event-schema.md)に登録済みのイベント種別と版だけを型付き検証する。未知のイベント種別、または既知の種別に対する未知の`payload_version`は、JSONとして保存されている生ペイロードを解釈せず、破損件数ではなく未知件数へイベントごとに一件を数える。既知イベントのスキーマ違反があれば検査は`fail`、違反がなく未知件数だけがあれば`unknown`とする。未知イベントを読み取り不能や破損へ読み替えないが、現在のバイナリでは整合性を確定できないため`doctor`全体は終了値`8`とする。

`doctor`は結果の作成だけを行い、マイグレーション、修復、イベント追加、依存関係変更、チェックポイント、WAL切り詰めを実行しない。読み取り側としてSQLiteのロックと共有メモリーによる調整へ参加することはあるが、主データベースまたはWALの論理内容を変更しない。欠落パスをデータベースとして作成しない。

## 9. 障害時原則

- 不明なイベント版があっても読み取りは継続できる。
- 不明なイベント種別または版は`doctor`で`unknown`とし、既知のペイロードが壊れている場合は`fail`とする。いずれも自動修復しない。
- データベース破損時は自動的にイベントから再構築しない。
- 修復コマンドと別の詳細診断コマンドは段階6に含めない。
