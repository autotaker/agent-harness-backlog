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
| `completion_evidence_recorded` | 完了に必要なコミットまたは無変更の証跡を記録 |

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

### 4.9 `completion_evidence_recorded`

コミット証跡:

```json
{
  "kind": "commit",
  "commit": "8f34a2b2a7f6388d6ea58b7ca7cbfcd8d7679e82"
}
```

無変更の証跡:

```json
{
  "kind": "none",
  "reason": "qa"
}
```

履歴書換えによる置換では、同じ作業周期の現在有効な証跡連番を追加する。

```json
{
  "kind": "commit",
  "commit": "b14d6d12a063d9ba625cbd9e6a599f93f4f3dbcf",
  "supersedes_sequences": [12, 13]
}
```

制約:

- `kind`は`commit`または`none`だけとし、両方の項目を混在させない。
- `commit`は現在のGitリポジトリで検証済みの完全なコミットハッシュとする。
- `none`の`reason`は`read_only`または`qa`だけとする。
- `supersedes_sequences`は指定時に一件以上の昇順かつ重複なしとし、同じバックログ、同じ作業周期の現在有効な証跡だけを指す。
- 変更経路、試験結果、警告、Gitの著者や日時は保存しない。

## 5. ペイロード `v2`

### 5.1 `status_changed`

`open`から`in_progress`へ移る`start`だけは、作業周期の開始時点を固定するため`v2`を使う。

```json
{
  "from": "open",
  "to": "in_progress",
  "start_head": "179d4da1ba7bbeaa532fe35278b427673abe1370"
}
```

制約:

- `from`は`open`、`to`は`in_progress`とする。
- `start_head`は`start`前にGitから解決した完全なコミットハッシュとする。
- `release`または`reopen`後の次の`start`は、新しい作業周期として新しい`v2`イベントを追加する。
- 既存の`status_changed v1`を補完または書き換えない。

## 6. Go型の例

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

type StatusChangedV2 struct {
    From      Status  `json:"from"`
    To        Status  `json:"to"`
    StartHead string  `json:"start_head"`
    Reason    *string `json:"reason,omitempty"`
}

type CommentedV1 struct {
    Body string       `json:"body"`
    Kind *CommentKind `json:"kind,omitempty"`
}

type CompletionEvidenceV1 struct {
    Kind                EvidenceKind   `json:"kind"`
    Commit              string         `json:"commit,omitempty"`
    Reason              EvidenceReason `json:"reason,omitempty"`
    SupersedesSequences []int64        `json:"supersedes_sequences,omitempty"`
}
```

デコーダーは `DisallowUnknownFields` 相当で未知キーを拒否する。

## 7. バージョンと順序番号

```text
backlogs.version == MAX(backlog_events.sequence)
```

この不変条件をすべての更新操作で維持する。コメントも一つの集約の改訂番号として扱う。

## 8. イベントの互換性

- 既存ペイロード `v1` の意味は変更しない。
- フィールド追加が必要でも、既存デコーダーが未知フィールドを拒否するためペイロード `v2` を作る。
- 読み取り側はイベントの種類とペイロードのバージョンの組でデコーダーを選ぶ。
- 未知のバージョンは生のペイロードを表示できるが、型付き解釈は行わない。
- `status_changed v2`と`completion_evidence_recorded v1`を認識しない旧読み取り側は、未知の組として外枠と生ペイロードを保持する。
