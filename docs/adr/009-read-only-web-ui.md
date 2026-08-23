# ADR-009: Web UIはv1で読み取り専用にする

**Status:** Accepted

## Decision

Kanban/Timeline/Listを提供するが、mutationはCLIだけにする。

## Consequences

- domain invariantを通る更新経路が一つになる。
- Web実装とセキュリティ境界が小さくなる。

