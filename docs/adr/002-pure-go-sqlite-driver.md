# ADR-002: CGO不要のSQLite driverを使う

**Status:** Accepted

## Decision

SQLiteをpure Go driver経由で利用し、`CGO_ENABLED=0` の単一バイナリを作る。

## Consequences

- C toolchainなしでtarget別buildが可能。
- driver固有の性能・互換性をintegration testで確認する必要がある。

