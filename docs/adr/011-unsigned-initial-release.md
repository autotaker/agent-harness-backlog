# ADR-011: 初期版を未署名で配布する

**Status:** Accepted

## Decision

利用者が少ない初期段階ではコード署名を必須にせず、SHA-256 checksumを提供する。

## Consequences

- macOSで初回または更新時にGatekeeper操作が必要になる場合がある。
- 利用拡大時にDeveloper ID署名とnotarizationを追加する。

