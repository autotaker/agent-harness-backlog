# テスト・受け入れ条件

## 1. テスト戦略

| 層 | 主な対象 |
|---|---|
| 単体 | 状態遷移、ペイロード検証、識別子解析、実行者解決 |
| リポジトリ統合 | データ定義言語、マイグレーション、トランザクション、ビュー、JSON問い合わせ |
| CLI統合 | コマンド、標準出力・標準エラー出力、終了コード、基準値JSON |
| 並行性 | 版の競合、ビジー状態の再試行、`serve` 中のCLI更新操作 |
| ウェブ画面 | 経路、絞り込み、HTMLエスケープ、読み取り専用保証 |
| リリース起動確認 | 各オペレーティングシステム・アーキテクチャの起動、初期化、作成、問い合わせ、`serve` |

## 2. ドメイン単体テスト

### ライフサイクル

- `open -> in_progress` が成功する。
- `blocked` な `open` を `start` できない。
- 他の実行者へ `assign` 済みのバックログを `start` できない。
- `in_progress -> done` が成功する。
- `open -> done` を拒否する。
- 終端状態から `reopen` できる。
- 終端状態の `assignee` 変更を拒否する。

### 依存関係

- 自己依存を拒否する。
- 同一エピック外への依存を拒否する。
- 直接循環を拒否する。
- 3段以上の間接循環を拒否する。
- 依存先 `cancelled` を未充足として扱う。
- 依存先がすべて `done` のとき着手可能になる。

### イベント

- イベント種別ごとの `v1` ペイロードを受理する。
- 未知の項目、欠落項目、不正な列挙値を拒否する。
- コメント本文の空文字と上限超過を拒否する。

## 3. データベース統合テスト

- 新規データベースへ全マイグレーションを適用できる。
- マイグレーションを二回実行しても結果が変わらない。
- チェックサム差分を検出する。
- 外部キー違反を拒否する。
- 更新操作失敗時に現在状態表とイベントの両方がロールバックされる。
- `version == max(sequence)` が維持される。
- 公開ビューが仕様通りの列を返す。
- WALモードで `serve` の読み取り側とCLIの書き込み側が共存する。

## 4. クエリーの安全性テスト

次を拒否する。

```sql
INSERT INTO backlogs ...;
UPDATE backlogs SET ...;
DELETE FROM backlogs;
DROP TABLE backlogs;
PRAGMA writable_schema = 1;
ATTACH DATABASE 'x' AS x;
SELECT 1; SELECT 2;
```

次を許可する。

```sql
SELECT * FROM v_backlogs;
WITH x AS (SELECT 1 AS n) SELECT n FROM x;
SELECT json_extract(payload, '$.body') FROM v_backlog_events;
```

## 5. CLIの基準値テスト

- 表形式の見出しと列順
- JSONの項目名と型
- JSONLの一行一オブジェクト
- `CSV` の引用符と改行
- エラーJSON
- 終了コード
- 標準出力へ余計なログを出さないこと

## 6. ウェブ画面テスト

- カンバン・一覧・タイムラインが同じデータベース内容を表示する。
- 絞り込みがURLへ反映される。
- `<script>` を含む `title` と `comment` が実行されず、文字列として表示される。
- `POST`、`PUT`、`PATCH`、`DELETE` のAPIが存在しない。
- ループバック以外の待受を拒否する。

## 7. `v1`受け入れシナリオ

```bash
backlog init
backlog epic create --title "認証対応" --json
backlog create --epic 1 --title "API調査" --json
backlog create --epic 1 --title "実装" --json
backlog dependency add 2 --on 1
backlog list --actionable --json
backlog start 1 --actor researcher
backlog comment 1 "仕様を確認" --kind progress --actor researcher
backlog complete 1 --actor researcher
backlog list --actionable --json
backlog start 2 --actor worker
backlog complete 2 --actor worker
backlog query 'SELECT * FROM v_backlog_events ORDER BY id' --json
backlog doctor
backlog serve --open
```

期待結果:

1. 依存関係追加後、1だけ着手可能。
2. 1の完了後、2が着手可能。
3. 各更新操作に対応するイベントが存在する。
4. イベント連番はバックログごとに連続する。
5. `doctor` が成功する。
6. ウェブ画面の3つの表示で同じ内容を確認できる。

## 8. 完了条件

- 全必須要件と受け入れシナリオが通る。
- レース検出器と静的解析が通る。
- 各対象環境のアーカイブを継続的インテグレーションで起動確認する。
- `README`、CLIヘルプ、スキーマ文書が同期している。
- リリースアーカイブにチェックサム、ライセンス、第三者告知が含まれる。
