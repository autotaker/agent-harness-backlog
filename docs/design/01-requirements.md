# 要件定義

## 1. 機能要件

### FR-001: Epic管理

- Epicは次の属性を持つ。
  - `id`
  - `title`
  - `short_description`（任意）
  - `created_at`
  - `updated_at`
- Epicの作成、取得、一覧表示を提供する。
- Epicの状態は保存しない。
- Epicの完了状況は子Backlogから導出する。

### FR-002: Backlog管理

- Backlogは次の属性を持つ。
  - `id`
  - `epic_id`
  - `title`
  - `description`
  - `status`
  - `created_by`
  - `assignee`（任意）
  - `version`
  - `created_at`
  - `updated_at`
  - `closed_at`（任意）
- Backlogは必ず一つのEpicに属する。
- hard deleteは提供しない。

### FR-003: ライフサイクル

永続状態は次の4種類のみとする。

| 状態 | 意味 |
|---|---|
| `open` | 未着手 |
| `in_progress` | 着手中 |
| `done` | 完了 |
| `cancelled` | 実施せず終了 |

- `start / release / complete / cancel / reopen` を提供する。
- 不正な状態遷移は拒否する。
- `done` と `cancelled` のときだけ `closed_at` を持つ。

### FR-004: 依存関係

- `A depends_on B` を表現できる。
- 自己依存と循環依存を拒否する。
- v1では同一Epic内の依存関係だけを許可する。
- 依存関係を変更できるのは対象Backlogが `open` のときだけとする。
- dependency先が `done` のときだけ、その依存は充足済みとみなす。
- dependency先が `cancelled` の場合は未充足とみなす。

### FR-005: 導出状態

- `open` かつ未完了dependencyがないBacklogを `actionable` とする。
- `open` かつ未完了dependencyがあるBacklogを `blocked` とする。
- `actionable / blocked` はDBへ保存しない。

### FR-006: assignee

- assigneeは任意の非空文字列とする。
- `assign / unassign` を提供する。
- terminal状態ではassignee変更を拒否する。title/description修正とcomment追加は許可する。
- `start` 時にassigneeが空ならactorを自動設定する。
- assigneeがactorと異なる場合の `start` は拒否する。

### FR-007: コメント

- Backlogに自由文コメントを追加できる。
- コメントは独立した `commented` イベントとして保存する。
- コメント本文はUTF-8 plain textとして扱う。
- 任意の `kind` として `note / progress / decision / warning` を許可する。

### FR-008: イベントログ

- Backlog作成後のすべての変更をイベントとして記録する。
- イベントは更新・削除しない。
- イベントには `backlog_id / sequence / event_type / payload_version / actor / occurred_at / payload` を持たせる。
- 現在状態と、その操作が生成する1件以上のイベントを同一トランザクションで保存する。

### FR-009: クエリ

- イベントログおよびBacklog情報をSQLで問い合わせられる。
- SQLは読み取り専用とする。
- ODataは実装しない。
- table / JSON / JSONL / CSV形式を提供する。

### FR-010: Web UI

- `backlog serve` でローカルHTTPサーバを起動する。
- Kanban、Timeline、Listを切り替えられる。
- v1のUIは読み取り専用とする。
- UIアセットはバイナリに埋め込む。

## 2. 非機能要件

### NFR-001: 配布性

- Goの単一バイナリとして配布する。
- SQLite実装はCGO不要とする。
- macOS arm64/amd64、Linux arm64/amd64、Windows amd64を対象とする。

### NFR-002: ローカル性

- 通常動作で外部ネットワークへ接続しない。
- DBはプロジェクトローカルへ保存する。
- ネットワークファイルシステム上の同時書き込みはサポートしない。

### NFR-003: 整合性

- foreign keyを常に有効にする。
- mutationは `BEGIN IMMEDIATE` 相当のトランザクションで実行する。
- 楽観ロック用の `version` を提供する。
- dependency循環を登録前に検出する。

### NFR-004: 機械可読性

- stdoutには結果だけを出力する。
- 診断情報はstderrへ出力する。
- JSON出力とエラーコードを安定した契約として扱う。

### NFR-005: セキュリティ

- SQLクエリは読み取り専用接続で実行する。
- SQLite extension loadingを無効化する。
- Webサーバは既定でloopbackだけにbindする。
- UIでユーザー入力をHTMLとして解釈しない。

## 3. データ制約

| 項目 | 制約 |
|---|---|
| title | 1〜200文字 |
| short_description | 0〜500文字 |
| description | 最大65,536文字 |
| actor / assignee / created_by | 1〜128文字 |
| comment body | 1〜65,536文字 |
| status | 4種類の固定値 |
| timestamp | UTC、固定ミリ秒のRFC 3339文字列 |

例: `2026-08-23T00:42:31.123Z`
