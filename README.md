# Agent Backlog

Agent Backlogは、ユーザーから受けた大きな依頼をEpicとして登録し、エージェントが実行単位へ分解したBacklogをローカルで管理するCLIです。SQLiteを正本とし、変更履歴をappend-only eventとして保存します。

MVPでは、Epic/Backlog管理、依存関係、ライフサイクル、read-only SQL query、ローカルWeb可視化を提供します。更新操作はCLIに限定し、Web UIは読み取り専用です。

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
- DBの既定パスは `.backlog/backlog.db` とする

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

## CLI

```bash
backlog version
backlog version --json
backlog init [--root <dir>]
backlog epic create --title "認証対応" --json
backlog create --epic 1 --title "API調査" --actor researcher --json
backlog start 1 --actor researcher --json
backlog complete 1 --actor researcher --json
backlog query 'SELECT * FROM v_backlogs' --json
backlog serve
```

`--json`、`--format table|json|jsonl|csv`、`--db <path>`を利用できます。`actionable`と`blocked`はdependencyから導出されます。

リポジトリ直下から実行した場合、DBは常に`.backlog/backlog.db`へ保存されます。旧`.agent/backlog.db`から移行する場合は、サーバーとCLIを停止したうえで利用者が明示的に移動してください。

任意SQLはread-only接続で実行され、`SELECT`または`WITH`で始まる単一statementだけが許可されます。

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
