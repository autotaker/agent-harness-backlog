# ウェブ画面仕様

## 1. 目的

CLIで管理しているバックログを、人間がカンバン、タイムライン、一覧の3視点で確認する。`v1` は可視化専用であり、更新操作はCLIへ限定する。

## 2. 起動

```bash
backlog serve
backlog serve --addr 127.0.0.1:4783 --open
```

既定URL: `http://127.0.0.1:4783`

## 3. 共通画面

- エピック選択欄
- 担当者の絞り込み
- 状態の絞り込み
- テキスト検索（`ID`、`title`、`description`）
- 表示切り替え: カンバン / タイムライン / 一覧
- 最終更新時刻
- 手動再読み込み
- URLクエリーパラメーターへ絞り込みと表示形式を保存

## 4. カンバン

列:

1. 未着手（`open`）
2. 進行中（`in_progress`）
3. 完了（`done`）
4. 取消済み（`cancelled`）

未着手の列ではカードに次のバッジを表示する。

- `actionable`
- `blocked`（依存関係 `N` 件）

カード項目:

- `BL-<id>`
- `title`
- `assignee`
- 依存関係の充足状況
- `updated_at`

並び順は各列内で `id ASC` とする。優先順位や手動並べ替えは持たない。

## 5. タイムライン

- イベントを `occurred_at`、`id` の昇順または降順で表示できる。
- 日付ごとにまとめる。
- バックログの識別子、題名、実行者、イベント種別、ペイロードの要約を表示する。
- 絞り込み項目:
  - エピック
  - バックログ
  - 実行者
  - イベント種別
  - 日付範囲
- コメント本文は改行を保持してプレーンテキストで表示する。

### イベント表示例

```text
10:42 worker-1 started BL-42
10:51 worker-1 commented(progress): APIの正常系を実装
11:03 reviewer assigned BL-42 to worker-2
```

## 6. 一覧

列:

| 列 | 内容 |
|---|---|
| 識別子 | `BL-42` |
| エピック | エピックの識別子と題名 |
| 題名 | バックログの題名 |
| 状態 | 永続状態 |
| 着手可否 | `actionable` / `blocked` / 空欄 |
| 担当者 | `NULL`許容 |
| 依存関係 | 未充足数 / 全数 |
| 版 | 集約リビジョン |
| 更新日時 | 協定世界時またはブラウザーのローカル時刻 |

既定順は `Epic ID ASC, status rank, Backlog ID ASC`。

## 7. 詳細画面

`/backlogs/<id>` で次を表示する。

- バックログの全属性
- 依存関係と逆依存関係
- ライフサイクル履歴
- コメント
- 生のイベントペイロードの表示切り替え
- 再利用可能なCLIコマンド例

## 8. 読み取り専用内部API

```text
GET /api/v1/epics
GET /api/v1/backlogs
GET /api/v1/backlogs/{id}
GET /api/v1/backlogs/{id}/dependencies
GET /api/v1/events
GET /healthz
```

- 更新操作エンドポイントは作らない。
- APIはウェブ画面実装用の内部契約であり、`v1` では外部互換性を保証しない。
- ページ分割は `limit` と `cursor` を使う。

## 9. 実装

- `html/template` でシェルを返す。
- CSSと標準のJavaScriptを `embed` する。
- 外部配信サービスや外部フォントを使わない。
- データは内部JSON APIから取得する。
- 定期取得する場合は5秒以上の間隔とし、ページ表示状態APIで非表示時に停止する。

## 10. セキュリティ

- 既定の待受はループバック。
- ループバック以外のアドレスは `v1` で拒否する。
- 認証機能は持たない。
- `title`、`description`、`comment`、`actor` を必ずHTMLエスケープする。
- Markdown/HTMLのレンダリングはしない。
- `Content-Security-Policy` でインラインスクリプトを禁止する。
