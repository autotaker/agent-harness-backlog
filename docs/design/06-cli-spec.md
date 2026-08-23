# CLI仕様

## 1. 基本形

```text
backlog [global options] <command> [arguments]
```

### global options

| option | 意味 |
|---|---|
| `--db <path>` | DBファイルを明示 |
| `--actor <name>` | mutation実行者 |
| `--format <format>` | `table/json/jsonl/csv` |
| `--json` | `--format json` の別名 |
| `--no-color` | 色を無効化 |
| `--quiet` | 成功メッセージを抑制 |
| `--verbose` | DB path、schema version、処理時間をstderrへ表示 |

DB解決順序:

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
- `doctor` はintegrity、foreign key、migration checksum、event sequenceを検証する。
- `backup` はSQLite backup APIまたは `VACUUM INTO` で整合したsnapshotを作る。

## 3. Epic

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

## 4. Backlog作成・取得

```bash
backlog create \
  --epic <epic-id> \
  --title <title> \
  [--description <text> | --description-file <path|->] \
  [--assignee <name>]

backlog show <backlog-id>
backlog list [filters]
```

### list filters

| option | 意味 |
|---|---|
| `--epic <id>` | Epicで絞る |
| `--status <status>` | 複数指定可 |
| `--assignee <name>` | assigneeで絞る |
| `--unassigned` | 未割当だけ |
| `--actionable` | actionableだけ |
| `--blocked` | blockedだけ |
| `--active` | `open/in_progress` の別名 |

既定の並び順は `epic_id ASC, status rank, id ASC` とする。

## 5. metadata更新

```bash
backlog update <id> \
  [--title <title>] \
  [--description <text> | --description-file <path|->] \
  [--epic <epic-id>] \
  [--if-version <n>]
```

- title/descriptionは一つの `metadata_changed` イベントへまとめる。
- Epic変更はdependencyがない `open` Backlogだけに許可する。

## 6. assignee

```bash
backlog assign <id> <assignee> [--if-version <n>]
backlog unassign <id> [--if-version <n>]
```

## 7. lifecycle

```bash
backlog start <id> [--if-version <n>]
backlog release <id> [--unassign] [--reason <text>] [--if-version <n>]
backlog complete <id> [--reason <text>] [--if-version <n>]
backlog cancel <id> [--reason <text>] [--if-version <n>]
backlog reopen <id> [--reason <text>] [--if-version <n>]
```

- `start` はdependency未充足時に失敗する。
- `start` はassigneeがNULLならactorを設定する。
- `start` は他actorへ割り当て済みなら競合エラーとする。

## 8. dependency

```bash
backlog dependency add <id> --on <dependency-id> [--if-version <n>]
backlog dependency remove <id> --on <dependency-id> [--if-version <n>]
backlog dependency list <id>
backlog dependency graph --epic <epic-id> [--format mermaid|json]
```

`graph --format mermaid` は可視化・デバッグ用であり、Web UIの必須実装には含めない。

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

## 10. SQLクエリ

```bash
backlog query '<select-or-with-statement>' [--format <format>]
backlog query --file <path|-> [--format <format>]
```

詳細は [SQLクエリ仕様](07-query-spec.md) を参照する。

## 11. Web UI

```bash
backlog serve [--addr 127.0.0.1:4783] [--open]
```

## 12. stdout / stderr

- 成功データはstdout。
- warning、診断、エラーはstderr。
- `--format json` の成功結果はstdoutへJSON documentを一つだけ出す。mutation結果の `events` は常に配列とする。
- JSON modeのエラーはstderrへJSON error objectを一つ出す。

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

## 13. exit code

| code | 意味 |
|---:|---|
| 0 | 成功 |
| 2 | 引数・入力検証エラー |
| 3 | 対象が存在しない |
| 4 | version・assignee競合 |
| 5 | 状態遷移・dependency前提条件違反 |
| 6 | DB・SQL実行エラー |
| 7 | schema migration不整合 |
| 8 | integrity check失敗 |
