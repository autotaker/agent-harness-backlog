# 段階 3: 依存関係

## 実装項目

- 依存関係の `add`/`remove`/`list`
- 同一エピック制約
- 再帰共通表式による循環検出
- `actionable`/`blocked` の導出
- `list --actionable/--blocked`

## 完了条件

直接・間接循環を拒否し、依存完了で着手可能状態が変化する。
