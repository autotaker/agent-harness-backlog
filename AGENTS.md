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

プロジェクト固有の再利用可能な操作手順は[.agents/skills/](.agents/skills/)に置く。現在の共同作業とBacklog運用手順は[agent-backlog-workflow](.agents/skills/agent-backlog-workflow/SKILL.md)で管理する。`.agents/`はCodexのagent設定領域であり、アプリケーションDBの保存先ではない。

## Current implementation status

Phase 1〜5のAgent Backlog MVPを実装済みとする。現在の対象はSQLite基盤、Epic/Backlog CRUD、assignee、dependency、comment、lifecycle、append-only events、read-only SQL query、loopback限定のread-only Web UIである。Webからのmutation、運用機能、配布機能は対象外とする。

アプリケーションDBの標準パスは`.backlog/backlog.db`である。CLIは`--db`、`BACKLOG_DB`、カレントディレクトリから親方向への`.backlog/backlog.db`探索の順に解決し、旧`.agent/backlog.db`は自動参照しない。通常のドッグフーディングではリポジトリ直下から`./bin/backlog`を実行し、必要なら`./bin/backlog init`で初期化する。

## Agent topology

```text
root  [coordination / priority / final decision]
├── tech lead  [peer / architecture artifacts / gpt-5.6-sol / high / 1]
├── dev × 3    [peer / implementation artifacts / gpt-5.6-luna / max / 最大3]
└── qa         [peer / quality artifacts / gpt-5.6-luna / max / 1]
```

- rootが唯一のコーディネーターであり、ユーザーとのコミュニケーション、Backlogの優先順位、agent dispatch、統合、競合解決、ADRの最終承認、最終判断を担当する。
- tech lead、dev、qaは対等なartifact ownerとしてroot直轄で動く。role間に指揮命令関係を置かず、子agentは別の子agentを起動しない。
- rootの同時実行上限はtech lead 1、dev 3、qa 1とする。これはrootがdispatch時に守る運用規約であり、subagent TOMLには記述しない。
- tech leadはarchitecture、data structure、algorithm、contract、設計書、ADR draft、high-level implementation planを担当し、割り当てられた設計artifactを自ら変更する。
- devは割り当てられた実装、developer test、実装に付随する利用者向け文書を自ら変更する。
- qaは割り当てられたacceptance test、fixture、品質文書、再現artifactを自ら変更し、production codeの不具合は修正せずBacklogへ起票する。
- 各roleは責任範囲内で判断して作業し、rootはrole固有の成果物を代筆・転記しない。判断が必要な場合は同じagentへ返して改訂させる。
- 子agentはユーザーへ直接回答せず、必ずrootへhandoffする。

## Shared workspace and write scope

- workspaceは原則共有する。worktree分離はrootが例外的に必要と判断した場合だけ使う。
- rootはすべての子agent起動時に、Backlog context、actor、deliverables、allowed paths、forbidden paths、他agentの担当pathsをプロンプトへ明示する。
- rootは、子agentへ割り当てた担当範囲を自ら奪わない。担当agentの成果を待ち、rootは優先順位、統合、競合解決、共有契約の最終調整、全体検証に専念する。
- 子agentは指定されたallowed paths以外を変更してはならない。
- artifact write scopeとは独立したcontrol-plane例外として、子agentはBacklog workflowで許可された起票・コメント・lifecycleのために限り、`./bin/backlog`経由で探索済みの標準`.backlog/backlog.db`とSQLite管理のWAL/SHMを更新できる。この例外は直接のSQLite操作、別DB、backup、migration、source artifactの変更を許可しない。
- 範囲外の変更、リネーム、削除、format、generate、module tidyが必要になった場合は停止してrootへ報告する。
- 子agentは他agentの変更を戻したり、範囲外の競合を独自判断で解決したりしてはならない。
- 同じファイルを複数agentへ同時に割り当ててはならない。
- write scopeが重なるタスクはrootが直列化する。
- tech lead、dev、qaのrole別並列上限を超える起動をしてはならない。
- `go.mod`、`Makefile`、`.codex/config.toml`、`.codex/agents/`、`docs/adr/`、migration、共有API、共有domain型は原則rootが所有する。
- rootは保護対象を明示的に割り当てた場合だけその一時的な所有権を子agentへ移す。ADRはtech leadがdraftを変更できるが、採否と最終承認はrootが行う。
- `.codex/config.toml`のPermission Profileはrootが変更・検証する。
- 子agentはコミットを作成しない。
- rootはagent開始前と統合前に`git status`と変更ファイル一覧を確認する。

子agent起動時の最低限のcontextとwrite scope指定:

```text
Backlog context:
- epic: <EP-n>
- current: <BL-n>
- actor: <stable agent identity>
- priority authority: root

Deliverables:
- <role-owned artifacts and acceptance conditions>

Write scope:
- allowed: <paths assigned by root>
- forbidden: <files assigned to other agents>
- forbidden: .codex/config.toml
- forbidden: .codex/agents/
- forbidden: docs/adr/

Control-plane exception:
- ./bin/backlog may update the discovered project .backlog database only for authorized workflow actions.

Do not modify files outside allowed paths.
If an implementation requires an out-of-scope change, stop and report it.
Do not commit.
```

## Backlog coordination

- rootとすべての子agentは[agent-backlog-workflow](.agents/skills/agent-backlog-workflow/SKILL.md)に従い、リポジトリ直下から`./bin/backlog`を使う。
- rootはユーザー依頼をEpicまたはBacklogとして記録し、優先順位と実行順を決め、dispatch時に対象IDとactorをagentへ渡す。
- priorityはv1の永続fieldではない。rootはdispatch順とassignee選択で優先順位を表現し、dependencyを優先順位の代用にしない。
- root-only priorityはagent governanceとして強制する。現行CLIはactorのrole認証を行わないため技術的な認可境界ではなく、CLI enforcementは別Backlogで設計・優先順位付けする。
- tech lead、dev、qaは、作業中に独立した設計課題、実装課題、不具合、テスト不足、技術的負債を発見した場合、rootの事前承認なしでEpicまたはBacklogを起票できる。
- 子agentが自律起票したBacklogは`open`かつ未割り当てのままにし、rootが選択するまで`start`しない。重複を避け、actor、根拠、影響、推奨する次の行動を記録する。
- rootが選択・dispatchしたBacklogは、担当agentが開始、コメント、完了などのlifecycleを進められる。rootは統合結果に問題があればreopenできる。
- 子agentは起票・更新したすべてのEpic/Backlog IDをhandoffに含める。Backlog mutationをSQLiteへの直接書き込みで迂回しない。
- `.backlog/`のCLI mutationはartifact write scope外でも上記control-plane例外に含まれるが、`files_changed`ではなく`backlog_activity`として報告する。

## Handoff contract

すべてのagentは、rootへの報告に次の項目を含める。

- `status`: `ready` / `blocked` / `needs_decision` / `passed` / `failed`
- `summary`
- `write_scope`
- `files_changed`
- `out_of_scope_changes`
- `tests_run`
- `backlog_activity`: current ID、作成・更新したID、lifecycle、actor
- `risks`
- `questions`
- `recommended_next_action`

artifact変更を割り当てられたagentは、要求された成果物を変更・検証するまで`ready`または`passed`を返さない。advisory-onlyまたはreview-onlyの場合はrootがプロンプトへ明記する。

rootはhandoffを確認してから次のagentを起動または成果を統合する。改訂が必要ならrootが代筆せず、同じagentへ判断とfeedbackを返す。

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
