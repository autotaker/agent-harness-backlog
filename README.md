# Agent Backlog

Agent Backlogは、ユーザーから受けた大きな依頼をEpicとして登録し、エージェントが実行単位へ分解したBacklogをローカルで管理するためのCLIです。

現在は設計書とGoプロジェクトのPhase 0雛形を整備しています。実際のSQLite管理やBacklog操作はこれから実装します。

## 設計

- [設計書一覧](docs/design/README.md)
- [ADR一覧](docs/adr/README.md)
- [開発ガイドライン](docs/guidelines/README.md)
- [実装計画](docs/design/12-implementation-plan.md)

主な設計方針:

- Goの単一バイナリとして配布する
- SQLiteをローカルデータの正本にする
- Backlogの状態は `open` / `in_progress` / `done` / `cancelled` に限定する
- `actionable` / `blocked` はdependencyから導出する
- 現在状態とappend-onlyイベントログを同一トランザクションで保存する
- Web UIはv1では読み取り専用にする

## 必要なツール

- Go 1.26系
- `golangci-lint`

## ビルドと確認

```bash
make fmt
make check
make build
bin/backlog version
bin/backlog version --json
```

`make check` はFormatter、Lint、`go vet`、通常テスト、race detector付きテストを実行します。

## 現在のCLI

```bash
backlog version
backlog version --json
backlog init
```

`version` は実装済みです。`init` はPhase 0のプレースホルダーで、DB初期化は未実装です。

## パッケージ構成

```text
cmd/backlog/          CLI entrypoint
internal/app/         application services
internal/cli/         command definitions
internal/domain/      domain entities and rules
internal/migrate/     migration runner
internal/output/      output formatters
internal/store/sqlite SQLite repositories
internal/web/         read-only HTTP server
migrations/           embedded SQL migrations
web/                  embedded templates and static assets
```

実装時の作業ルールは [AGENTS.md](AGENTS.md) を参照してください。
