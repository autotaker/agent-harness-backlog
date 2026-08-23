# Agent Backlog 設計書一式

## 文書情報

| 項目 | 内容 |
|---|---|
| 対象 | エージェントが依頼を分解・実行するためのローカルBacklog管理CLI |
| 仮称 | Agent Backlog |
| 実行ファイル名 | `backlog` |
| 設計版 | v1.0-draft |
| 実装言語 | Go |
| 正本データ | SQLite |
| 配布 | GitHub Releases + Homebrew Formula |

## 文書一覧

1. [全体概要](00-overview.md)
2. [要件定義](01-requirements.md)
3. [アーキテクチャ](02-architecture.md)
4. [ドメインモデル](03-domain-model.md)
5. [データベース設計](04-database-schema.md)
6. [イベントスキーマ](05-event-schema.md)
7. [CLI仕様](06-cli-spec.md)
8. [SQLクエリ仕様](07-query-spec.md)
9. [Web UI仕様](08-web-ui-spec.md)
10. [整合性・並行制御](09-concurrency-and-integrity.md)
11. [セキュリティ・運用・配布](10-security-operations-distribution.md)
12. [テスト・受け入れ条件](11-testing-and-acceptance.md)
13. [実装計画](12-implementation-plan.md)
14. [設計判断記録（ADR）](../adr/README.md)

## 設計の要点

- `Epic` はユーザーから受けた大きな依頼、`Backlog` はエージェントが分解した実行単位とする。
- Backlogの永続状態は `open / in_progress / done / cancelled` の4種類に限定する。
- `actionable / blocked` は依存関係から導出し、状態として保存しない。
- priority、label、期限、工数、添付、lease、heartbeatはv1に含めない。
- 現在状態と不変のイベントログを同一トランザクションで更新する。
- 任意クエリはODataではなく読み取り専用SQLを採用する。
- Web UIは単一バイナリに埋め込み、v1では読み取り専用とする。
- DB、migration、Webアセットを含むCGO不要の単一バイナリとして配布する。

## 用語

| 用語 | 意味 |
|---|---|
| Epic | ユーザーから受けた一つの大きな依頼 |
| Backlog | Epicを分解して得られた実行可能な作業単位 |
| dependency | `A depends_on B` の向きで表す先行関係 |
| actionable | `open` かつ、すべての依存先が `done` |
| blocked | `open` かつ、未完了の依存先が一つ以上ある |
| actor | 変更やコメントを実行した人間またはエージェント識別子 |
| assignee | 現在そのBacklogを担当する人間またはエージェント識別子 |
| event | Backlogに対して発生した不変の監査ログ |
