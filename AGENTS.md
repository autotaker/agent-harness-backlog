# Agent instructions

## Repository purpose

このリポジトリは、エージェントの実行計画をローカルで管理するAgent Backlogを実装する。一般的な課題管理サービスではなく、Epic、Backlog、dependency、状態、イベント履歴を扱う小さなローカル基盤である。

## Before changing code

1. [設計書一覧](docs/design/README.md)を確認する。
2. 関係する設計書と、該当する[ADR](docs/adr/README.md)を読む。
3. 関係する[開発ガイドライン](docs/guidelines/README.md)を読む。
4. 実装範囲が実装計画のどのPhaseに属するかを確認する。
5. 既存の変更を保持し、依頼対象外のファイルを変更しない。

設計書と実装に差異がある場合は、実装で独自判断して黙って仕様を変えず、必要ならADRまたは設計書を先に更新する。

## Architecture rules

- CLIは引数解析・入力検証・出力形式・終了コードの変換を担当する。
- Application Serviceはユースケースとトランザクション境界を担当する。
- Domain層に状態遷移、dependency、assignee、循環禁止などのルールを置く。
- SQLiteへのアクセスは`internal/store/sqlite`へ集約する。
- Backlogのmutationはprojectionとeventを同一トランザクションで更新する。
- mutationは`BEGIN IMMEDIATE`相当の書き込みトランザクションを使う。
- eventはappend-onlyとし、保存済みeventを更新・削除しない。
- Web UIはv1では読み取り専用とし、mutation endpointを追加しない。
- 任意SQLはread-only接続で実行し、直接の変更SQLを許可しない。
- CLIの成功データはstdout、診断・警告・エラーはstderrへ出力する。

## Domain invariants

- Backlogの永続状態は`open`、`in_progress`、`done`、`cancelled`だけとする。
- `actionable`と`blocked`は保存せず、dependencyから導出する。
- dependencyは同一Epic内だけに限定し、自己依存・循環依存を拒否する。
- `done`と`cancelled`だけが`closed_at`を持つ。
- Backlogの変更で生成したeventのsequenceとversionを一致させる。
- title、description、actor、assignee、commentの入力制約は要件定義とDB制約の両方で守る。

## Development commands

```bash
make fmt
make fmt-check
make lint
make vet
make test
make test-race
make build
make check
```

変更後は少なくとも`make fmt-check`、`make vet`、`make test`を実行する。並行処理やSQLite接続を変更した場合は`make test-race`も実行する。

`golangci-lint`が未導入の環境では`make lint`と`make check`が失敗する。Lint設定を弱めて回避せず、ツールを導入してから実行する。

## Go and formatting conventions

- Formatterは標準の`gofmt`を使う。
- パッケージ名は短く、小文字で、責務を表す名前にする。
- 外部依存を追加する場合は、既存の技術選択とADRを確認する。
- SQLite driverはCGO不要のpure Go driverを前提とする。
- ログやエラーにdescription、comment本文、SQL全文を既定で出力しない。

## Current scaffold status

Phase 0の雛形として、`cmd/backlog`、`internal`各パッケージ、migration/assets用ディレクトリ、Makefile、Lint設定を用意している。

現時点では`backlog version`だけが実装済みで、`backlog init`はプレースホルダーである。DB、Epic、Backlog、イベント、dependency、query、Web UIの実装を追加する際は、[実装計画](docs/design/12-implementation-plan.md)の順序を基本とする。
