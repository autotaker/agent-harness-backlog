# 全体概要

## 1. 目的

Agent Backlogは、ユーザーからエージェントへ依頼された大きな作業をEpicとして登録し、エージェントがその作業を複数のBacklogへ分解して、依存関係・担当・進行状態・変更履歴をローカルで管理するためのツールである。

一般的な課題管理サービスの代替ではなく、エージェントの実行計画を保持する小さなローカル基盤を目指す。

## 2. 想定利用フロー

```mermaid
flowchart TD
    U[User request] --> E[Epic作成]
    E --> D[AgentがBacklogへ分解]
    D --> R[依存関係を登録]
    R --> Q[actionableなBacklogを取得]
    Q --> S[Agentがstart]
    S --> C{結果}
    C -->|完了| DONE[complete]
    C -->|中断| OPEN[release]
    C -->|実施しない| CANCEL[cancel]
    DONE --> Q
    OPEN --> Q
```

## 3. v1の提供機能

- Epicの作成・取得・一覧表示
- Backlogの作成・更新・取得・一覧表示
- Backlogのライフサイクル管理
- assigneeの設定・解除
- Backlog間の依存関係管理と循環検出
- 自由コメントの記録
- 不変のイベントログ記録・取得
- 読み取り専用SQLクエリ
- table / JSON / JSONL / CSV出力
- Kanban / Timeline / Listを切り替えるローカルWeb UI
- schema migration、整合性診断
- 単一バイナリ配布

## 4. v1の非対象

- priority、label、milestone、期限、見積工数
- 添付ファイル、Markdownレンダリング、通知
- 複数ユーザー向け認証・認可
- リモートサーバ、マルチホスト同期
- lease、heartbeat、自動再割り当て
- OData、GraphQL
- Web UIからの更新操作
- イベントから状態を再構築する完全なEvent Sourcing
- npm / PyPIを正本とした配布

## 5. 成功条件

1. エージェントがCLIのJSON出力だけで計画を読み書きできる。
2. `actionable` な作業をSQLなしでも取得できる。
3. 変更とイベントログが常に原子的に保存される。
4. 依存関係に循環が入らない。
5. SQLiteへ直接変更SQLを発行できない。
6. バイナリ一つでCLIとWeb UIが動作する。
7. macOS/LinuxではHomebrewまたはRelease archiveから導入できる。
