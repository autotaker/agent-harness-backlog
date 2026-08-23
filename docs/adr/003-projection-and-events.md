# ADR-003: 現在状態とイベントログを分離する

**Status:** Accepted

## Decision

現在値はprojection table、履歴はappend-only event tableへ保存し、同一transactionで更新する。

## Consequences

- Kanban/Listは現在表を高速に読める。
- Timeline/分析はeventを読める。
- 完全なEvent Sourcingではないため、eventだけからの復元は保証しない。

