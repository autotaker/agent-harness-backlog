# Agent instructions

## Repository purpose

このリポジトリは、エージェントの実行計画をローカルで管理するAgent Backlogを実装する。一般的な課題管理サービスではなく、Epic、Backlog、dependency、状態、イベント履歴を扱う小さなローカル基盤である。

## Before changing code

1. [設計書一覧](docs/design/README.md)を確認する。
2. 関係する設計書と、該当する[ADR](docs/adr/README.md)を読む。
3. 関係する[開発ガイドライン](docs/guidelines/README.md)を読む。
4. 実装範囲が実装計画のどのPhaseに属するかを確認する。
5. 既存の変更を保持し、依頼対象外のファイルを変更しない。

サブエージェントとPermission Profileの機械可読な設定は、Codexのproject-scoped設定である[.codex/config.toml](.codex/config.toml)と[.codex/agents/](.codex/agents/)を正本とする。`.codex/config.toml`は`default_permissions`と`[permissions.<name>]`でプロジェクトのローカル実行境界を定義し、`[agents.<name>]`でrole registryを定義する。各role TOMLはmodel・reasoning effort・developer instructionsだけを定義する。rootは現在のCodex実行セッションであり、サブエージェントregistryへ登録せず、モデルはユーザー指定に従う。

プロジェクト固有の再利用可能な操作手順は[.agents/skills/](.agents/skills/)に置く。現在のドッグフーディング手順は[agent-backlog-dogfooding](.agents/skills/agent-backlog-dogfooding/SKILL.md)で管理する。`.agents/`はCodexのagent設定領域であり、アプリケーションDBの保存先ではない。

## Current implementation status

Phase 1〜5のAgent Backlog MVPを実装済みとする。現在の対象はSQLite基盤、Epic/Backlog CRUD、assignee、dependency、comment、lifecycle、append-only events、read-only SQL query、loopback限定のread-only Web UIである。Webからのmutation、運用機能、配布機能は対象外とする。

アプリケーションDBの標準パスは`.backlog/backlog.db`である。CLIは`--db`、`BACKLOG_DB`、カレントディレクトリから親方向への`.backlog/backlog.db`探索の順に解決し、旧`.agent/backlog.db`は自動参照しない。通常のドッグフーディングではリポジトリ直下から`./bin/backlog`を実行し、必要なら`./bin/backlog init`で初期化する。

## Agent topology

```text
root
├── tech lead  [gpt-5.6-sol / high / 1]
├── dev × 3    [gpt-5.6-luna / max / 最大3]
└── qa         [gpt-5.6-luna / max / 1]
```

- rootが唯一のオーケストレーターであり、ユーザーとのコミュニケーション、タスク管理、agent dispatch、統合、競合解決、ADR管理、最終判断を担当する。
- tech lead、dev、qaはroot直轄とする。子agentは別の子agentを起動しない。
- rootの同時実行上限はtech lead 1、dev 3、qa 1とする。これはrootがdispatch時に守る運用規約であり、subagent TOMLには記述しない。
- tech leadはarchitecture、data structure、algorithm、high-level implementation planを担当する。
- devはrootが割り当てたwrite scope内で実装とテストを担当する。
- qaはrootが起動を判断し、原則として統合後の共有workspaceをread-onlyで検査する。
- 子agentはユーザーへ直接回答せず、必ずrootへhandoffする。

## Shared workspace and write scope

- workspaceは原則共有する。worktree分離はrootが例外的に必要と判断した場合だけ使う。
- rootはdev起動時に、allowed paths、forbidden paths、他agentの担当pathsをプロンプトへ明示する。
- rootは、devまたはqaへ割り当てた担当範囲の実装・テストを自ら奪わない。担当agentの成果を待ち、rootは統合、競合解決、共有契約の調整、全体検証に専念する。
- devは指定されたallowed paths以外を変更してはならない。
- 範囲外の変更、リネーム、削除、format、generate、module tidyが必要になった場合は停止してrootへ報告する。
- devは他agentの変更を戻したり、範囲外の競合を独自判断で解決したりしてはならない。
- 同じファイルを複数devへ同時に割り当ててはならない。
- write scopeが重なるタスクはrootが直列化する。
- tech lead、dev、qaのrole別並列上限を超える起動をしてはならない。QAはrootが必要と判断したときだけ起動する。
- `go.mod`、`Makefile`、`.codex/config.toml`、`.codex/agents/`、`docs/adr/`、migration、共有API、共有domain型は原則rootが所有する。
- `.codex/config.toml`のPermission Profileはrootが変更・検証し、dev・qaへ割り当てた担当範囲をrootが奪わない。
- devはコミットを作成しない。
- rootはdev開始前と統合前に`git status`と変更ファイル一覧を確認する。

dev起動時の最低限のwrite scope指定:

```text
Write scope:
- allowed: <paths assigned by root>
- forbidden: <files assigned to other agents>
- forbidden: .codex/config.toml
- forbidden: .codex/agents/
- forbidden: docs/adr/

Do not modify files outside allowed paths.
If an implementation requires an out-of-scope change, stop and report it.
Do not commit.
```

## Handoff contract

すべてのagentは、rootへの報告に次の項目を含める。

- `status`: `ready` / `blocked` / `needs_decision` / `passed` / `failed`
- `summary`
- `write_scope`
- `files_changed`
- `out_of_scope_changes`
- `tests_run`
- `risks`
- `questions`
- `recommended_next_action`

rootはhandoffを確認してから次のagentを起動または成果を統合する。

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
- SQLiteの実行時状態は`.backlog/`に保存し、DB、WAL、SHM、backupをGitへ追加しない。
- `serve`の既定bindは`127.0.0.1`であり、Web APIはGETのみとする。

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

`make lint`は`go.mod`の`tool github.com/golangci/golangci-lint/cmd/golangci-lint`で固定した`golangci-lint v1.64.8`を`go tool`経由で実行する。Go 1.26系を使用し、Lint設定を弱めて回避しない。依存変更後は`go mod tidy -diff`も実行する。

## Go and formatting conventions

- Formatterは標準の`gofmt`を使う。
- パッケージ名は短く、小文字で、責務を表す名前にする。
- 外部依存を追加する場合は、既存の技術選択とADRを確認する。
- SQLite driverはCGO不要のpure Go driverを前提とする。
- ログやエラーにdescription、comment本文、SQL全文を既定で出力しない。

## Implementation guidance

新しい機能や修正は、[実装計画](docs/design/12-implementation-plan.md)のPhaseと対応する設計書・ADRを確認してから行う。仕様と実装の差分を見つけた場合は、コードだけを黙って仕様へ合わせず、設計書またはADRの更新要否をrootが判断する。

CLIの通常動作確認は、明示的な別DBを指定せず標準の`.backlog/backlog.db`で行う。破棄可能な試験だけ`mktemp`で一時DBを作り、`--db`を指定する。既存の`.agent/backlog.db`を移行する場合は、CLIとWeb serverを停止し、SQLiteの整合性を確認したうえで利用者が明示的に移動する。自動fallbackや直接SQLによる迂回は追加しない。
