# ADR-004: lifecycleを4状態へ限定する

**Status:** Accepted

## Decision

`open / in_progress / done / cancelled` だけを保存する。

## Consequences

- 状態遷移が小さく、agentが誤解しにくい。
- `ready / blocked` はdependencyから導出する。

