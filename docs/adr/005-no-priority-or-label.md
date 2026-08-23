# ADR-005: priorityとlabelを持たない

**Status:** Accepted

## Context

用途は一つの依頼をagentが分解して実行する内部Backlogであり、一般的なissue trackerではない。

## Decision

priority、label、manual sortをv1へ含めない。

## Consequences

- schemaとCLIが小さくなる。
- dependencyは実際の先行条件だけを表し、優先順位や並び順の代用にしない。
- rootがtriage、assignee選択、dispatch順によって運用上の優先順位と実行順を決める。
- 作成順は表示上の決定的なtie-breakに利用できるが、優先順位の意味を持たない。
