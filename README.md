# Agent Backlog

Agent Backlogは、ユーザーから受けた大きな依頼をエピックとして登録し、エージェントが実行単位へ分解したバックログをローカルで管理するCLIです。SQLiteを正本とし、変更履歴を追記専用のイベントとして保存します。

最小実行可能版では、エピック／バックログ管理、依存関係、ライフサイクル、読み取り専用SQLクエリー、ローカルのウェブ可視化を提供します。更新操作はCLIに限定し、ウェブ画面は読み取り専用です。

## 設計

- [設計書一覧](docs/design/README.md)
- [ADR一覧](docs/adr/README.md)
- [開発ガイドライン](docs/guidelines/README.md)
- [実装計画](docs/design/12-implementation-plan.md)

主な設計方針:

- Goの単一バイナリとして配布する
- SQLiteをローカルデータの正本にする
- バックログの状態は `open` / `in_progress` / `done` / `cancelled` に限定する
- `actionable` / `blocked` は依存関係から導出する
- 現在状態と追記専用イベントログを同一トランザクションで保存する
- ウェブ画面は第1版では読み取り専用にする
- データベースの既定パスは `.backlog/backlog.db` とする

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

`make check` はフォーマッター、静的検査、`go vet`、通常テスト、競合検出器付きテストを実行します。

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

`--json`、`--format table|json|jsonl|csv`、`--db <path>`を利用できます。`actionable`と`blocked`は依存関係から導出されます。

リポジトリ直下から実行した場合、データベースは常に`.backlog/backlog.db`へ保存されます。旧`.agent/backlog.db`から移行する場合は、サーバーとCLIを停止したうえで利用者が明示的に移動してください。

任意SQLは読み取り専用接続で実行され、`SELECT`または`WITH`で始まる単一の文だけが許可されます。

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

実装時の作業ルールは[実装時の作業ルール](AGENTS.md)を参照してください。
