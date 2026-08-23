# ADR-008: 自由コメントを独立イベントにする

**Status:** Accepted

## Decision

自由文を状態変更payloadへ混ぜず、`commented` eventとして保存する。

## Consequences

- commentだけを容易に抽出できる。
- status eventの構造を安定させられる。

