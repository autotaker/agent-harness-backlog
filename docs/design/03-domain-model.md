# ドメインモデル

## 1. 集約

Backlogを整合性境界とする。Backlog本体、dependency、Backlog eventへの変更は一つのトランザクションで扱う。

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

## 2. ID

- DB上のcanonical IDは正の整数とする。
- UIとtable表示では `EP-<id>`、`BL-<id>` と表示してよい。
- JSONとSQLでは整数IDを返す。
- CLI引数では `42` と `BL-42` の両方を受け付ける。
- IDはDB内でのみ一意とし、DB間のmergeはv1の対象外とする。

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
| `start` | `open` | `in_progress` | actionableであること |
| `release` | `in_progress` | `open` | なし |
| `complete` | `in_progress` | `done` | なし |
| `cancel` | `open/in_progress` | `cancelled` | なし |
| `reopen` | `done/cancelled` | `open` | なし |

- `start` でassigneeがNULLならactorを設定する。
- assigneeが設定済みでactorと異なる場合、`start` は競合として拒否する。
- `release` では既定でassigneeを保持する。`--unassign` 指定時だけ解除する。
- `complete/cancel` ではassigneeを保持し、作業者情報を残す。
- `reopen` では `closed_at` をNULLへ戻す。
- terminal状態でもtitle/descriptionの訂正とcomment追加は許可する。
- terminal状態ではassigneeとdependencyの変更を拒否する。

## 4. 導出状態

```text
status = open
  AND NOT EXISTS(dependency.status <> done)
  => actionable

status = open
  AND EXISTS(dependency.status <> done)
  => blocked
```

`in_progress / done / cancelled` に対してavailabilityはNULLとする。

## 5. dependency

`A depends_on B` は、Aを開始するためにBの完了が必要という意味である。

### 不変条件

1. `A != B`
2. AとBは同一Epicに属する。
3. dependencyグラフはDAGである。
4. Aが `open` のときだけ辺を追加・削除できる。
5. Bが `cancelled` のとき、新しい辺を追加できない。
6. Bが `done` なら辺は充足済みとして保持できる。
7. `blocks` は保存せず、逆引きで導出する。

### 循環検出

`A depends_on B` の追加前に、既存グラフで `B` から `A` へ到達可能なら拒否する。SQLiteのrecursive CTEで検査する。

## 6. Epic

- Backlogは必ず一つのEpicへ属する。
- Epic自体のstatusは持たない。
- 表示用の導出状態は次とする。

| 導出状態 | 条件 |
|---|---|
| `empty` | Backlogが0件 |
| `completed` | すべてのBacklogが `done/cancelled` |
| `active` | 上記以外 |

- BacklogのEpic変更は `open` かつ、incoming/outgoing dependencyが0件のときだけ許可する。

## 7. actorとassignee

- actorとassigneeは認証主体ではなく、監査・調整用の論理識別子である。
- actorの解決順序は次とする。
  1. `--actor`
  2. `BACKLOG_ACTOR`
  3. `user:<OS username>`
- 空白だけの値を拒否する。
- v1ではactor registryを持たない。

## 8. version

- `version` はBacklog集約で発生したイベント数と一致する。
- 作成時は `version = 1`、`created.sequence = 1` とする。
- コメントを含め、生成された各eventごとに1増加する。
- 一つのCLI操作が複数イベントを生成する場合、その件数だけ増加する。
- mutationは任意で `--if-version` を受け付ける。
- コメント同士の高頻度競合が問題になった場合だけ、将来 `state_version` と `event_sequence` を分離する。
