# ADR-012: Backlog IDはDBローカル整数とする

**Status:** Accepted

## Context

v1は一つのプロジェクトローカルDBで動き、DB mergeや分散同期を行わない。

## Decision

canonical IDをSQLite INTEGER PRIMARY KEYとし、表示時だけ `BL-` / `EP-` prefixを付ける。

## Consequences

- CLIとSQLが単純になる。
- DB間export/importでID collisionが起きうる。
- 将来syncが必要ならexternal UUID列を追加する。

