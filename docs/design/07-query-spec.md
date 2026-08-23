# SQLクエリ仕様

## 1. 採用方針

OData変換層は持たず、SQLiteの読み取り専用SQLを直接提供する。人工知能エージェントにとってSQLは表現力が高く、イベントペイロードのJSONも `json_extract` で扱えるためである。

## 2. 実行制約

- 一回の呼び出しにつきSQL文は一つだけ。
- `SELECT` または `WITH` で始まるSQL文だけを受け付ける。
- データベースは URI形式の読み取り専用モードで別接続として開く。
- `PRAGMA query_only = ON` を設定する。
- 拡張機能の読み込みを無効化する。
- `ATTACH / DETACH / PRAGMA / INSERT / UPDATE / DELETE / DDL` を拒否する。
- 既定30秒のコンテキストタイムアウトを設定し、`--timeout` で変更可能とする。
- 暗黙の行数上限は設けない。呼び出し側はSQLの `LIMIT` を利用できる。
- 任意の `--max-rows <N>` を指定した場合は先頭の指定行数までを有効な形式で出力し、切り詰め警告を標準エラー出力へ出す。

## 3. 公開契約

次のビューを安定した問い合わせ契約とする。

- `v_epics`
- `v_backlogs`
- `v_backlog_dependencies`
- `v_backlog_events`

物理テーブルも読み取れるが、マイグレーションをまたぐ互換性は保証しない。

## 4. 例

### `actionable`一覧

```sql
SELECT id, epic_id, title, assignee, version
FROM v_backlogs
WHERE availability = 'actionable'
ORDER BY epic_id, id;
```

### `blocked`理由

```sql
SELECT
    d.backlog_id,
    d.depends_on_id,
    d.depends_on_title,
    d.depends_on_status
FROM v_backlog_dependencies d
JOIN v_backlogs b ON b.id = d.backlog_id
WHERE b.availability = 'blocked'
  AND d.satisfied = 0
ORDER BY d.backlog_id, d.depends_on_id;
```

### 状態変更履歴

```sql
SELECT
    backlog_id,
    occurred_at,
    actor,
    json_extract(payload, '$.from') AS from_status,
    json_extract(payload, '$.to') AS to_status,
    json_extract(payload, '$.reason') AS reason
FROM v_backlog_events
WHERE event_type = 'status_changed'
ORDER BY occurred_at, id;
```

### エピック別リードタイム

```sql
SELECT
    b.epic_id,
    b.id AS backlog_id,
    b.title,
    b.created_at,
    b.closed_at,
    ROUND((julianday(b.closed_at) - julianday(b.created_at)) * 24, 2)
        AS lead_time_hours
FROM v_backlogs b
WHERE b.status = 'done'
ORDER BY b.epic_id, b.id;
```

## 5. 出力形式

### `table`

- 人間が端末で読む既定形式。
- ヘッダーを表示する。
- `NULL` は `NULL` と表示する。
- 長いセルは端末表示だけ省略し、`--no-truncate` で完全表示する。

### `JSON`

```json
[
  {
    "backlog_id": 42,
    "actor": "worker-1",
    "event_type": "status_changed",
    "occurred_at": "2026-08-23T00:42:31.123Z"
  }
]
```

- 行オブジェクトの配列。
- 全件をメモリへ保持せずストリーミングエンコーダーで配列を生成する。
- 重複する列名がある場合は `DUPLICATE_COLUMN_NAME` として拒否する。

### `JSONL`

```jsonl
{"backlog_id":42,"event_type":"created"}
{"backlog_id":42,"event_type":"status_changed"}
```

- 1行1件。
- 大量結果とパイプ処理向け。
- 重複する列名は拒否する。

### `CSV`

- RFC 4180互換。
- 先頭行はヘッダー。
- `NULL` は空の項目として出力する。
- データの内容は変更しない。

## 6. SQLite型からの変換

| SQLite値 | `table`/`CSV` | `JSON`/`JSONL` |
|---|---|---|
| `NULL` | `NULL` / 空欄 | `null` |
| `INTEGER` | 10進数 | JSONの数値 |
| `REAL` | 10進数 | JSONの数値 |
| `TEXT` | 文字列 | JSONの文字列 |
| `BLOB` | `<blob:N bytes>` | `{"$base64":"..."}` |

- `timestamp` 型の `TEXT` を自動的に日時型へ変換しない。
- SQLが返した型を可能な限り保持する。

## 7. 大量結果

- `JSON`、`JSONL`、`CSV` は行単位でストリーミング出力する。
- `JSON` は `[`、行間のカンマ、`]` を逐次出力し、単純な行オブジェクト配列という契約を維持する。
- `--max-rows` に達した場合も `JSON` を正しく閉じる。標準エラー出力へ `QUERY_TRUNCATED` の警告を出す。
- 完全性が必要なエージェントはSQL側へ明示的な `LIMIT` と件数確認を入れる。

## 8. 既定出力

- `query` の既定は常に `table` とする。
- 端末判定で形式を自動変更しない。
- エージェントは明示的に `--format json` または `--json` を使う。
