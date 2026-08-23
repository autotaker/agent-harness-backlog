# イベントスキーマ

## 1. 方針

- `event_type` ごとにペイロードのスキーマを固定する。
- ペイロードは自由JSONにしない。
- 共通属性はデータベースの列へ置き、ペイロードへ重複させない。
- イベントペイロードはGoの型で検証し、未知フィールドを拒否する。
- ペイロードのスキーマ変更時は `payload_version` を増やす。
- 保存済みイベントは更新・削除しない。

## 2. 共通エンベロープ

```json
{
  "id": 103,
  "backlog_id": 42,
  "sequence": 7,
  "event_type": "status_changed",
  "payload_version": 1,
  "actor": "worker-1",
  "occurred_at": "2026-08-23T00:42:31.123Z",
  "payload": {}
}
```

## 3. イベントの種類一覧

| `event_type` | 発生条件 |
|---|---|
| `created` | バックログ作成 |
| `status_changed` | ライフサイクル状態変更 |
| `assigned` | 担当者の設定・変更・解除 |
| `epic_changed` | エピック変更 |
| `metadata_changed` | 題名・説明の変更 |
| `dependency_added` | 依存関係の追加 |
| `dependency_removed` | 依存関係の削除 |
| `commented` | 自由コメント追加 |

## 4. ペイロード `v1`

### 4.1 `created`

```json
{
  "epic_id": 3,
  "title": "OAuth認証を実装する",
  "description": "認可コードフローを追加する",
  "status": "open",
  "assignee": null
}
```

制約:

- `status` は必ず `open`。
- `created_by` はイベントの `actor` と一致し、ペイロードには含めない。
- 作成イベントは `sequence = 1`。

### 4.2 `status_changed`

```json
{
  "from": "open",
  "to": "in_progress",
  "reason": "実装開始"
}
```

制約:

- `from/to` は4状態のいずれか。
- 許可された状態遷移だけを保存する。
- `reason` は任意、最大2,000文字。
- `reason` は `cancel`、`release`、`reopen` などの補足で使える。

### 4.3 `assigned`

```json
{
  "from": null,
  "to": "worker-1"
}
```

解除時:

```json
{
  "from": "worker-1",
  "to": null
}
```

制約:

- `from/to` の少なくとも一方は非 `NULL`。
- `from == to` は拒否する。

### 4.4 `epic_changed`

```json
{
  "from": 3,
  "to": 4
}
```

制約:

- `from != to`。
- 対象バックログは `open`。
- 入力側・出力側の依存関係が存在しない。

### 4.5 `metadata_changed`

```json
{
  "changes": {
    "title": {
      "from": "旧タイトル",
      "to": "新タイトル"
    },
    "description": {
      "from": "旧説明",
      "to": "新説明"
    }
  }
}
```

制約:

- `changes` は1項目以上。
- 第1版で許可するキーは `title / description` のみ。
- `from == to` の変更は保存しない。
- 一回の更新で両方を変更した場合は一つのイベントへまとめる。

### 4.6 `dependency_added`

```json
{
  "depends_on_id": 17
}
```

### 4.7 `dependency_removed`

```json
{
  "depends_on_id": 17
}
```

依存関係イベントの制約:

- 対象バックログはイベントエンベロープの `backlog_id`。
- ペイロードは相手側の識別子だけを持つ。
- 実行者と時刻は共通列を使う。

### 4.8 `commented`

```json
{
  "body": "API仕様を確認。次はエラー応答を実装する",
  "kind": "progress"
}
```

制約:

- `body` は1〜65,536文字のプレーンテキスト。
- `kind` は任意。
- `kind` は `note / progress / decision / warning` のいずれか。
- HTMLやMarkdownとして解釈しない。

## 5. Go型の例

```go
type CreatedV1 struct {
    EpicID      int64   `json:"epic_id"`
    Title       string  `json:"title"`
    Description string  `json:"description"`
    Status      Status  `json:"status"`
    Assignee    *string `json:"assignee"`
}

type StatusChangedV1 struct {
    From   Status  `json:"from"`
    To     Status  `json:"to"`
    Reason *string `json:"reason,omitempty"`
}

type CommentedV1 struct {
    Body string       `json:"body"`
    Kind *CommentKind `json:"kind,omitempty"`
}
```

デコーダーは `DisallowUnknownFields` 相当で未知キーを拒否する。

## 6. バージョンと順序番号

```text
backlogs.version == MAX(backlog_events.sequence)
```

この不変条件をすべての更新操作で維持する。コメントも一つの集約の改訂番号として扱う。

## 7. イベントの互換性

- 既存ペイロード `v1` の意味は変更しない。
- フィールド追加が必要でも、既存デコーダーが未知フィールドを拒否するためペイロード `v2` を作る。
- 読み取り側はイベントの種類とペイロードのバージョンの組でデコーダーを選ぶ。
- 未知のバージョンは生のペイロードを表示できるが、型付き解釈は行わない。
