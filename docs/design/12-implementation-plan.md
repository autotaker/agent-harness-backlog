# 実装計画

## Phase 0: リポジトリ骨格

- Go module作成
- package構成作成
- CI、lint、test、release skeleton
- version情報埋め込み
- DB path解決

完了条件: `backlog version` と `backlog init` の空実装が各OSでbuild可能。

## Phase 1: DB・Epic・Backlog基本CRUD

- migration runner
- 初期DDLとview
- SQLite connection設定
- Epic create/show/list/update
- Backlog create/show/list/update
- table/JSON出力

完了条件: EpicとBacklogを作成し、再起動後も取得できる。

## Phase 2: lifecycle・event log

- Status型と遷移表
- actor/assignee規則
- event payload v1型
- mutation transaction
- version/sequence
- start/release/complete/cancel/reopen
- assign/unassign/comment/events

完了条件: projectionとeventの原子性、楽観ロックがテストで保証される。

## Phase 3: dependency

- dependency add/remove/list
- same-Epic制約
- recursive CTE循環検出
- actionable/blocked導出
- `list --actionable/--blocked`

完了条件: 直接・間接循環を拒否し、依存完了でactionableが変化する。

## Phase 4: SQL query

- read-only connection
- statement制限
- timeout/row limit
- dynamic column reader
- table/JSON/JSONL/CSV formatter
- public view contract test

完了条件: SELECT/WITHだけが実行でき、mutation SQLを拒否する。

## Phase 5: Web UI

- loopback server
- embedded asset
- read-only internal API
- Kanban
- Timeline
- List
- detail page
- filter/query parameter
- HTML escape/CSP

完了条件: 一つのバイナリで3viewを表示できる。

## Phase 6: 運用機能

- migrate
- backup
- doctor
- verbose diagnostics
- DB permission

完了条件: schema upgrade、backup、integrity診断が動く。

## Phase 7: 配布

- GoReleaser設定
- target matrix
- Release archive
- SHA-256 checksums
- Homebrew Tap/Formula
- install/smoke test

完了条件: cleanなmacOS/Linux環境で1コマンド導入できる。

## 実装優先順位

```text
整合性 > CLI JSON契約 > dependency > query > Web見た目 > 配布導線
```

## v1後の候補

- idempotency key
- state_versionとevent_sequenceの分離
- Web UIのmutation
- signed/notarized release
- thin npm launcher
- export/import
- actor registry
- dependency graph visualization強化

priority、label、deadline、leaseは利用実績が示すまで追加しない。
