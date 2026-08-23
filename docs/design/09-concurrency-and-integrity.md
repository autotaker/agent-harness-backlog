# 整合性・並行制御

## 1. SQLite実行モデル

- journal modeはWAL。
- 複数readerと単一writerを想定する。
- CLI mutationとread-only Web serverは同時利用可能とする。
- network filesystem上の同時writerは対象外とする。

## 2. mutation transaction

すべてのmutationは次の順序で処理する。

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

失敗時はすべてrollbackする。

## 3. 楽観ロック

更新SQLはversionを条件へ含める。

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

更新件数が0なら、not foundとversion conflictを追加SELECTで判別する。

- 一つの操作がN件のeventを生成する場合、versionはN増加する。
- `--if-version` を省略してもtransaction内で取得したversionを使う。
- `--if-version` 指定時は呼び出し側が見たrevisionとの一致も検証する。

## 4. event sequence

- 作成時: `backlogs.version = 1`, `created.sequence = 1`
- 変更時: N件のeventへ `old_version + 1 ... old_version + N` を割り当てる。
- event INSERT後にcommitする。
- UNIQUE `(backlog_id, sequence)` が重複を防ぐ。

## 5. dependency追加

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

## 6. start競合

`start` は次を一つのtransaction内で確認する。

1. statusが `open`
2. 未充足dependencyが0
3. assigneeがNULLまたはactorと同じ
4. versionが期待値と一致

条件成立後、必要ならassignee設定とstatus変更を行う。assignee設定とstatus変更は一回の操作だが、イベントは次の2件を発生させる。

1. `assigned`（assigneeがNULLだった場合）
2. `status_changed`

この場合versionは2増加する。CLI応答は最終versionと2件のeventをsequence順で返す。

複数eventを生成する操作は、一つのoperation timestampを共有し、次の順序へ固定する。

| 操作 | event順序 |
|---|---|
| `start` + 自動assign | `assigned` → `status_changed` |
| `release --unassign` | `status_changed` → `assigned` |
| Epic変更 + metadata変更 | `epic_changed` → `metadata_changed` |

### 代替案

一操作一イベントへまとめるとevent typeの意味が曖昧になるため採用しない。

## 7. busy handling

- `busy_timeout = 5000ms`
- `SQLITE_BUSY` は短いjitter付きbackoffで最大3回retryする。
- domain conflictやversion conflictはretryしない。
- retryしても成功しない場合はDB busyとして明示する。

## 8. 整合性診断

`backlog doctor` は次を確認する。

- `PRAGMA integrity_check`
- `PRAGMA foreign_key_check`
- migration checksum
- `backlogs.version == MAX(event.sequence)`
- event sequenceが1から連続している
- statusとclosed_atの整合
- dependencyの自己参照
- dependencyのcross-Epic参照
- dependencyの循環
- event payloadのtype/version別validation

## 9. 障害時原則

- 不明なevent versionがあってもreadは継続できる。
- payloadが壊れている場合はdoctor失敗とし、自動修復しない。
- DB破損時は自動的にeventから再構築しない。
- repair commandはv1に含めない。
