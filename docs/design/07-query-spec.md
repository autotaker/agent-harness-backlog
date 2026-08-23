# SQLクエリ仕様

## 1. 採用方針

OData変換層は持たず、SQLiteの読み取り専用SQLを直接提供する。AIエージェントにとってSQLは表現力が高く、イベントpayloadのJSONも `json_extract` で扱えるためである。

## 2. 実行制約

- 一回の呼び出しにつきSQL statementは一つだけ。
- `SELECT` または `WITH` で始まるstatementだけを受け付ける。
- DBはURIのread-only modeで別接続として開く。
- `PRAGMA query_only = ON` を設定する。
- extension loadingを無効化する。
- `ATTACH / DETACH / PRAGMA / INSERT / UPDATE / DELETE / DDL` を拒否する。
- 既定30秒のcontext timeoutを設定し、`--timeout` で変更可能とする。
- 暗黙のrow limitは設けない。呼び出し側はSQLの `LIMIT` を利用できる。
- 任意の `--max-rows <N>` を指定した場合は先頭N行までを有効な形式で出力し、truncation warningをstderrへ出す。

## 3. 公開契約

次のviewを安定した問い合わせ契約とする。

- `v_epics`
- `v_backlogs`
- `v_backlog_dependencies`
- `v_backlog_events`

物理テーブルも読み取れるが、migrationをまたぐ互換性は保証しない。

## 4. 例

### actionable一覧

```sql
SELECT id, epic_id, title, assignee, version
FROM v_backlogs
WHERE availability = 'actionable'
ORDER BY epic_id, id;
```

### blocked理由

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

### status変更履歴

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

### Epic別リードタイム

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

### table

- 人間が端末で読む既定形式。
- headerを表示する。
- NULLは `NULL` と表示する。
- 長いセルはTTY表示だけ省略し、`--no-truncate` で完全表示する。

### JSON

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

- row objectの配列。
- 全件をメモリへ保持せずstreaming encoderで配列を生成する。
- 重複column名がある場合は `DUPLICATE_COLUMN_NAME` として拒否する。

### JSONL

```jsonl
{"backlog_id":42,"event_type":"created"}
{"backlog_id":42,"event_type":"status_changed"}
```

- 1行1row。
- 大量結果とパイプ処理向け。
- 重複column名は拒否する。

### CSV

- RFC 4180互換。
- 先頭行はheader。
- NULLは空フィールドとして出力する。
- データの内容は変更しない。

## 6. SQLite型からの変換

| SQLite値 | table/CSV | JSON/JSONL |
|---|---|---|
| NULL | `NULL` / 空欄 | `null` |
| INTEGER | 10進数 | JSON number |
| REAL | 10進数 | JSON number |
| TEXT | 文字列 | JSON string |
| BLOB | `<blob:N bytes>` | `{"$base64":"..."}` |

- timestamp TEXTを自動的に日時型へ変換しない。
- SQLが返した型を可能な限り保持する。

## 7. 大量結果

- JSON、JSONL、CSVはrow単位でstreaming出力する。
- JSONは `[`、row間comma、`]` を逐次出力し、単純なrow object配列という契約を維持する。
- `--max-rows` に達した場合もJSONを正しく閉じる。stderrへ `QUERY_TRUNCATED` warningを出す。
- 完全性が必要なagentはSQL側へ明示的な `LIMIT` と件数確認を入れる。

## 8. 既定出力

- `query` の既定は常に `table` とする。
- TTY判定で形式を自動変更しない。
- エージェントは明示的に `--format json` または `--json` を使う。
