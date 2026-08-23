# 段階 2: ライフサイクル・イベントログ

## 実装項目

- `Status` 型と遷移表
- 実行者・担当者規則
- イベントペイロード `v1` 型
- 更新操作のトランザクション
- 版・連番
- `start`/`release`/`complete`/`cancel`/`reopen`
- `assign`/`unassign`/`comment`/`events`

## 完了条件

現在状態表とイベントの原子性、楽観ロックがテストで保証される。
