# ADR-004: ライフサイクルを4状態へ限定する

**状態:** 承認済み

## 判断

`open / in_progress / done / cancelled` だけを保存する。

## 影響

- 状態遷移が小さく、エージェントが誤解しにくい。
- `ready / blocked` は依存関係から導出する。
