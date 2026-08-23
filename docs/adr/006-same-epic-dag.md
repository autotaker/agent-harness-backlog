# ADR-006: dependencyはDAGとして同一Epic内に限定する

**Status:** Accepted

## Decision

`A depends_on B` の一種類だけを保存し、same-Epic、自己参照禁止、循環禁止とする。

## Consequences

- `blocks` は逆引きで得られる。
- cross-Epic orchestrationは扱えない。

