# ADR-007: SQLを採用しODataを採用しない

**Status:** Accepted

## Decision

`backlog query` はSQLiteの読み取り専用SQLを受け付ける。

## Consequences

- JSON payloadとjoinを直接扱える。
- OData parser/translatorが不要。
- read-only接続、timeout、row limitが必要。

