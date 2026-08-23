# CLI仕様

## 1. 基本形

```text
backlog [global options] <command> [arguments]
```

### 全体オプション

| オプション | 意味 |
|---|---|
| `--db <path>` | データベースファイルを明示 |
| `--actor <name>` | 更新操作の実行者 |
| `--format <format>` | `table/json/jsonl/csv` |
| `--json` | `--format json` の別名 |
| `--no-color` | 色を無効化 |
| `--quiet` | 成功メッセージを抑制 |
| `--verbose` | データベースのパス、スキーマのバージョン、処理時間を `stderr` へ表示 |

データベースの解決順序:

1. `--db`
2. `BACKLOG_DB`
3. カレントディレクトリから親方向へ `.backlog/backlog.db` を探索
4. 見つからなければ未初期化エラー

## 2. 管理コマンド

```bash
backlog init [--root <dir>]
backlog migrate
backlog doctor
backlog backup --output <path>
backlog version
```

- `init` は `<root>/.backlog/backlog.db` を作成する。
- `.backlog/` がなければ作成する。
- `doctor` は整合性、外部キー、マイグレーションのチェックサム、イベントの順序番号を検証する。
- `backup` はSQLiteバックアップAPIまたは `VACUUM INTO` で整合したスナップショットを作る。

## 3. エピック

```bash
backlog epic create --title <title> [--short-description <text>]
backlog epic show <epic-id>
backlog epic list
backlog epic update <epic-id> [--title <title>] [--short-description <text>]
```

例:

```bash
backlog epic create \
  --title "認証機能を追加する" \
  --short-description "ユーザー依頼を実装単位へ分解する"
```

## 4. バックログ作成・取得

```bash
backlog create \
  --epic <epic-id> \
  --title <title> \
  [--description <text> | --description-file <path|->] \
  [--assignee <name>]

backlog show <backlog-id>
backlog list [filters]
```

### 一覧の絞り込み条件

| オプション | 意味 |
|---|---|
| `--epic <id>` | エピックで絞る |
| `--status <status>` | 複数指定可 |
| `--assignee <name>` | 担当者で絞る |
| `--unassigned` | 未割当だけ |
| `--actionable` | `actionable` だけ |
| `--blocked` | `blocked` だけ |
| `--active` | `open/in_progress` の別名 |

既定の並び順は `epic_id ASC, status rank, id ASC` とする。

## 5. メタデータ更新

```bash
backlog update <id> \
  [--title <title>] \
  [--description <text> | --description-file <path|->] \
  [--epic <epic-id>] \
  [--if-version <n>]
```

- `title`/`description` は一つの `metadata_changed` イベントへまとめる。
- エピック変更は依存関係がない `open` バックログだけに許可する。

## 6. 担当者

```bash
backlog assign <id> <assignee> [--if-version <n>]
backlog unassign <id> [--if-version <n>]
```

## 7. ライフサイクル

```bash
backlog start <id> [--if-version <n>]
backlog release <id> [--unassign] [--reason <text>] [--if-version <n>]
backlog complete <id> [--reason <text>] [--if-version <n>]
backlog cancel <id> [--reason <text>] [--if-version <n>]
backlog reopen <id> [--reason <text>] [--if-version <n>]
```

- `start` は依存関係が未充足のときに失敗する。
- `start` は担当者が `NULL` なら実行者を設定する。
- `start` は他の実行者へ割り当て済みなら競合エラーとする。

## 8. 依存関係

```bash
backlog dependency add <id> --on <dependency-id> [--if-version <n>]
backlog dependency remove <id> --on <dependency-id> [--if-version <n>]
backlog dependency list <id>
backlog dependency graph --epic <epic-id> [--format mermaid|json]
```

`graph --format mermaid` は可視化・デバッグ用であり、ウェブ画面の必須実装には含めない。

## 9. コメントとイベント

```bash
backlog comment <id> <body> [--kind note|progress|decision|warning]
backlog comment <id> --file <path|-> [--kind ...]

backlog events [<id>] \
  [--epic <epic-id>] \
  [--type <event-type>] \
  [--actor <actor>] \
  [--since <timestamp>] \
  [--until <timestamp>]
```

## 10. SQLクエリー

```bash
backlog query '<select-or-with-statement>' [--format <format>]
backlog query --file <path|-> [--format <format>]
```

詳細は [SQLクエリー仕様](07-query-spec.md) を参照する。

## 11. ウェブ画面

```bash
backlog serve [--addr 127.0.0.1:4783] [--open]
```

## 12. `stdout` / `stderr`

- 成功データは `stdout`。
- 警告、診断、エラーは `stderr`。
- `--format json` の成功結果は `stdout` へJSON文書を一つだけ出す。更新操作の結果の `events` は常に配列とする。
- JSONモードのエラーは `stderr` へJSONエラーオブジェクトを一つ出す。

成功例:

```json
{
  "backlog": {
    "id": 42,
    "epic_id": 3,
    "title": "OAuth認証を実装する",
    "status": "in_progress",
    "availability": null,
    "assignee": "worker-1",
    "version": 5
  },
  "events": [
    {
      "id": 102,
      "sequence": 4,
      "event_type": "assigned"
    },
    {
      "id": 103,
      "sequence": 5,
      "event_type": "status_changed"
    }
  ]
}
```

エラー例:

```json
{
  "error": {
    "code": "DEPENDENCIES_UNSATISFIED",
    "message": "backlog 42 has unfinished dependencies",
    "details": {
      "backlog_id": 42,
      "dependency_ids": [17, 18]
    }
  }
}
```

## 13. 終了コード

| 終了値 | 意味 |
|---:|---|
| 0 | 成功 |
| 2 | 引数・入力検証エラー |
| 3 | 対象が存在しない |
| 4 | `version`・`assignee` 競合 |
| 5 | 状態遷移・依存関係の前提条件違反 |
| 6 | データベース・SQL実行エラー |
| 7 | スキーマのマイグレーション不整合 |
| 8 | 整合性検査失敗 |
