# Web UI仕様

## 1. 目的

CLIで管理しているBacklogを、人間がKanban、Timeline、Listの3視点で確認する。v1は可視化専用であり、更新操作はCLIへ限定する。

## 2. 起動

```bash
backlog serve
backlog serve --addr 127.0.0.1:4783 --open
```

既定URL: `http://127.0.0.1:4783`

## 3. 共通UI

- Epic selector
- assignee filter
- status filter
- text search（ID、title、description）
- view switcher: Kanban / Timeline / List
- 最終更新時刻
- 手動reload
- URL query parameterへfilter/viewを保存

## 4. Kanban

列:

1. Open
2. In Progress
3. Done
4. Cancelled

Open内ではカードに次のbadgeを表示する。

- `actionable`
- `blocked (N dependencies)`

カード項目:

- `BL-<id>`
- title
- assignee
- dependency充足状況
- updated_at

並び順は各列内で `id ASC` とする。priorityや手動sortは持たない。

## 5. Timeline

- eventを `(occurred_at, id)` の昇順または降順で表示できる。
- 日付でgroup化する。
- Backlog ID、title、actor、event type、payload要約を表示する。
- filter:
  - Epic
  - Backlog
  - actor
  - event type
  - date range
- comment本文は改行を保持してplain text表示する。

### event表示例

```text
10:42 worker-1 started BL-42
10:51 worker-1 commented(progress): APIの正常系を実装
11:03 reviewer assigned BL-42 to worker-2
```

## 6. List

列:

| 列 | 内容 |
|---|---|
| ID | `BL-42` |
| Epic | Epic IDとtitle |
| Title | Backlog title |
| Status | 永続状態 |
| Availability | actionable / blocked / 空欄 |
| Assignee | nullable |
| Dependencies | 未充足数 / 全数 |
| Version | aggregate revision |
| Updated | UTCまたはブラウザlocal time |

既定順は `Epic ID ASC, status rank, Backlog ID ASC`。

## 7. 詳細画面

`/backlogs/<id>` で次を表示する。

- Backlog全属性
- dependencyとreverse dependency
- lifecycle履歴
- comments
- raw event payload表示切り替え
- 再利用可能なCLI command例

## 8. 読み取り専用内部API

```text
GET /api/v1/epics
GET /api/v1/backlogs
GET /api/v1/backlogs/{id}
GET /api/v1/backlogs/{id}/dependencies
GET /api/v1/events
GET /healthz
```

- mutation endpointは作らない。
- APIはWeb実装用の内部契約であり、v1では外部互換性を保証しない。
- paginationは `limit/cursor` を使う。

## 9. 実装

- `html/template` でshellを返す。
- CSSとvanilla JSを `embed` する。
- CDNや外部fontを使わない。
- データは内部JSON APIから取得する。
- pollingする場合は5秒以上の間隔とし、Page Visibility APIで非表示時に停止する。

## 10. セキュリティ

- 既定bindはloopback。
- 非loopback addressはv1で拒否する。
- 認証機能は持たない。
- title、description、comment、actorを必ずHTML escapeする。
- Markdown/HTMLレンダリングはしない。
- Content-Security-Policyでinline scriptを禁止する。
