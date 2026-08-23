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
- `SQLITE_BUSY` は短いジッター付きバックオフで最大3回再試行する。
- ドメイン競合や版の競合は再試行しない。
- 再試行しても成功しない場合はデータベースが使用中であることを明示する。

## 8. 整合性診断

`backlog doctor` は次を確認する。

- `PRAGMA integrity_check`
- `PRAGMA foreign_key_check`
- マイグレーションのチェックサム
- `backlogs.version == MAX(event.sequence)`
- イベントの連番が1から連続している
- `status` と `closed_at` の整合
- 依存関係の自己参照
- 依存関係のエピックをまたぐ参照
- 依存関係の循環
- イベントペイロードの種別と版ごとの検証

## 9. 障害時原則

- 不明なイベント版があっても読み取りは継続できる。
- ペイロードが壊れている場合は `doctor` が失敗したものとし、自動修復しない。
- データベース破損時は自動的にイベントから再構築しない。
- 修復コマンドは `v1` に含めない。
