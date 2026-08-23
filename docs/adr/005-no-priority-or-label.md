# ADR-005: priorityとlabelを持たない

**Status:** Accepted

## Context

用途は一つの依頼をagentが分解して実行する内部Backlogであり、一般的なissue trackerではない。

## Decision

priority、label、manual sortをv1へ含めない。

## Consequences

- schemaとCLIが小さくなる。
- 実行順序はdependencyと作成順で表現する。

