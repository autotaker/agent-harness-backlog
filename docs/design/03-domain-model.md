# ドメインモデル

## 1. 集約

バックログを整合性境界とする。バックログ本体、依存関係、バックログイベントへの変更は一つのトランザクションで扱う。

```mermaid
classDiagram
    class Epic {
      int id
      string title
      string? short_description
      timestamp created_at
      timestamp updated_at
    }

    class Backlog {
      int id
      int epic_id
      string title
      string description
      Status status
      string created_by
      string? assignee
      int version
      timestamp created_at
      timestamp updated_at
      timestamp? closed_at
    }

    class Dependency {
      int backlog_id
      int depends_on_id
      string created_by
      timestamp created_at
    }

    class BacklogEvent {
      int id
      int backlog_id
      int sequence
      string event_type
      int payload_version
      string actor
      timestamp occurred_at
      json payload
    }

    Epic "1" --> "many" Backlog
    Backlog "1" --> "many" BacklogEvent
    Backlog "many" --> "many" Backlog : depends_on
```

## 2. 識別子

- データベース上の正規の識別子は正の整数とする。
- 画面と表形式表示では `EP-<id>`、`BL-<id>` と表示してよい。
- JSONとSQLでは整数の識別子を返す。
- CLI引数では `42` と `BL-42` の両方を受け付ける。
- 識別子はデータベース内でのみ一意とし、データベース間の統合は第1版の対象外とする。

## 3. 状態遷移

```mermaid
stateDiagram-v2
    [*] --> open
    open --> in_progress: start
    open --> cancelled: cancel
    in_progress --> open: release
    in_progress --> done: complete
    in_progress --> cancelled: cancel
    done --> open: reopen
    cancelled --> open: reopen
```

### 遷移規則

| 操作 | 前状態 | 後状態 | 条件 |
|---|---|---|---|
| `start` | `open` | `in_progress` | 着手可能であること |
| `release` | `in_progress` | `open` | なし |
| `complete` | `in_progress` | `done` | なし |
| `cancel` | `open/in_progress` | `cancelled` | なし |
| `reopen` | `done/cancelled` | `open` | なし |

- `start` で担当者が `NULL` なら実行者を設定する。
- 担当者が設定済みで実行者と異なる場合、`start` は競合として拒否する。
- `release` では既定で担当者を保持する。`--unassign` 指定時だけ解除する。
- `complete/cancel` では担当者を保持し、作業者情報を残す。
- `reopen` では `closed_at` を `NULL` へ戻す。
- 終端状態でも題名・説明の訂正とコメント追加は許可する。
- 終端状態では担当者と依存関係の変更を拒否する。

## 4. 導出状態

```text
status = open
  AND NOT EXISTS(dependency.status <> done)
  => actionable

status = open
  AND EXISTS(dependency.status <> done)
  => blocked
```

`in_progress / done / cancelled` に対して `availability` は `NULL` とする。

## 5. 依存関係

`A depends_on B` は、`A` を開始するために `B` の完了が必要という意味である。

### 不変条件

1. `A != B`
2. `A` と `B` は同一エピックに属する。
3. 依存関係グラフは非巡回有向グラフである。
4. `A` が `open` のときだけ辺を追加・削除できる。
5. `B` が `cancelled` のとき、新しい辺を追加できない。
6. `B` が `done` なら辺は充足済みとして保持できる。
7. `blocks` は保存せず、逆引きで導出する。

### 循環検出

`A depends_on B` の追加前に、既存グラフで `B` から `A` へ到達可能なら拒否する。SQLiteの再帰共通表式で検査する。

## 6. エピック

- バックログは必ず一つのエピックへ属する。
- エピック自体の状態は持たない。
- 表示用の導出状態は次とする。

| 導出状態 | 条件 |
|---|---|
| `empty` | バックログが0件 |
| `completed` | すべてのバックログが `done/cancelled` |
| `active` | 上記以外 |

- バックログのエピック変更は `open` かつ、入力側・出力側の依存関係が0件のときだけ許可する。

## 7. 実行者と担当者

- 実行者と担当者は認証主体ではなく、監査・調整用の論理識別子である。
- 実行者の解決順序は次とする。
  1. `--actor`
  2. `BACKLOG_ACTOR`
  3. `user:<OS username>`
- 空白だけの値を拒否する。
- 第1版では実行者登録簿を持たない。

## 8. バージョン

- `version` はバックログ集約で発生したイベント数と一致する。
- 作成時は `version = 1`、`created.sequence = 1` とする。
- コメントを含め、生成された各イベントごとに1増加する。
- 一つのCLI操作が複数イベントを生成する場合、その件数だけ増加する。
- 更新操作は任意で `--if-version` を受け付ける。
- コメント同士の高頻度競合が問題になった場合だけ、将来 `state_version` と `event_sequence` を分離する。
