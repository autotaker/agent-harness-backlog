# ウェブ画面仕様

## 1. 目的と設計判断

CLIで管理しているエピックとバックログを、人間がエピックカード、カンバン、タイムライン、一覧、詳細の各視点で確認する。`v1`は可視化専用であり、更新操作はCLIへ限定する。

この画面改善は、承認済みの[ADR-009](../adr/009-read-only-web-ui.md)が定める読み取り専用境界内で、情報階層、ページ分割、内部表示モデル、既存イベントスキーマの表現を具体化するものである。新しい永続状態、公開API、外部依存、セキュリティ境界を導入しないため、新しいADRは作成しない。

## 2. 起動と共通HTTP契約

```bash
backlog serve
backlog serve --addr 127.0.0.1:4783 --open
```

既定URLは`http://127.0.0.1:4783`とする。

HTML経路は`/`、`/epics`、`/backlogs/<id>`、エラー画面とし、静的資産経路は`/static/app.css`と`/static/app.js`だけとする。アイコンはテンプレート内へ固定して埋め込むため、追加の画像経路を作らない。

- HTML、内部JSON API、静的資産、`/healthz`は`GET`と`HEAD`だけを受け付ける。
- `POST`、`PUT`、`PATCH`、`DELETE`は`405 Method Not Allowed`と`Allow: GET, HEAD`を返し、状態を変更しない。
- `HEAD`は対応する`GET`と同じ状態、内容種別、セキュリティヘッダーを返し、本文を返さない。
- HTMLは`text/html; charset=utf-8`、JSONは`application/json; charset=utf-8`を返す。
- すべての経路でコンテンツセキュリティポリシー、`X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`を返す。
- 既定の待受はループバックに限定し、ループバック以外のアドレスを拒否する。
- HTML、CSS、JavaScript、アイコンは単一バイナリへ埋め込み、外部配信網、外部API、外部フォント、外部画像を参照しない。

## 3. HTML経路とクエリー契約

### 3.1 ダッシュボード `/`

`GET /`と`HEAD /`はダッシュボードを返す。許可するクエリーは次のとおりとし、不正な列挙値と不正な識別子は既定値または未指定へ正規化する。生成するリンクは正規化後の値だけを含む。

| 名前 | 値 | 既定値 | 適用先 |
|---|---|---|---|
| `view` | `kanban`、`timeline`、`list` | `kanban` | 表示切り替え |
| `epic` | 正のエピック識別子 | 未指定 | 全表示 |
| `assignee` | 200文字以下 | 未指定 | カンバン、一覧 |
| `status` | `open`、`in_progress`、`done`、`cancelled` | 未指定 | カンバン、一覧 |
| `q` | 200文字以下 | 未指定 | 識別子、題名、説明の検索 |
| `backlog` | 正のバックログ識別子 | 未指定 | タイムライン |
| `actor` | 200文字以下 | 未指定 | タイムライン |
| `event_type` | イベント種別 | 未指定 | タイムライン |
| `from`、`to` | `YYYY-MM-DD` | 未指定 | タイムライン |
| `order` | `asc`、`desc` | `desc` | タイムライン |
| `event_view` | `rich`、`json` | `rich` | タイムライン |
| `kanban_<status>_cursor` | サーバー生成の不透明なカーソル | 未指定 | 該当カンバン列 |
| `list_cursor` | サーバー生成の不透明なカーソル | 未指定 | 一覧 |
| `timeline_cursor` | サーバー生成の不透明なカーソル | 未指定 | タイムライン |

表示切り替え、絞り込み、ページ移動、再読み込みは、関係するクエリーを保持する同一オリジンの`GET`リンクまたは`GET`フォームとする。URLを画面状態の正本とし、ブラウザー保存領域へ本文、コメント、ペイロード、絞り込み状態を保存しない。

サーバーは選択中の表示に必要なコレクションだけを取得する。カンバンは状態ごと、一覧はバックログだけ、タイムラインはイベントだけを取得する。エピック選択肢の取得は共通とする。非表示の二表示を埋めるためにバックログとイベントを同時に最大件数まで取得してはならない。

### 3.2 エピック一覧 `/epics`

`GET /epics`と`HEAD /epics`はエピックカード一覧を返す。

| 名前 | 値 | 既定値 |
|---|---|---|
| `q` | 200文字以下。`EP-<id>`、題名、短い説明を対象にする | 未指定 |
| `cursor` | サーバー生成の不透明なカーソル | 未指定 |

一ページはエピック12件とする。カーソルがある場合は次ページへのリンクを表示し、先頭以外のページでは`/epics`または検索条件だけを保持した先頭ページへのリンクを表示する。エピックは`id ASC`で並べる。

各カードは次をこの順で表示する。

1. `EP-<id>`と題名
2. 短い説明。未設定の場合は「説明なし」と明示する
3. 更新日時
4. 子バックログ一覧

子バックログ一覧は一カードにつき先頭12件までを、状態順位`open`、`in_progress`、`done`、`cancelled`、同順位では`id ASC`で表示する。各項目は`BL-<id>`、題名、状態を持ち、`/backlogs/<id>`へリンクする。13件以上ある場合は`/?view=list&epic=<id>`への「すべてのバックログを表示」リンクを出す。0件の場合は空状態を明示する。カード内へ更新操作を追加しない。

### 3.3 バックログ詳細 `/backlogs/<id>`

`GET /backlogs/<id>`と`HEAD /backlogs/<id>`は、全属性、依存関係、逆依存関係、イベント履歴、コメント、再利用可能なCLIコマンド例を返す。

`event_view=rich|json`を受け付け、既定値は`rich`とする。旧画面の`raw=1`と`raw=true`は入力互換のため`event_view=json`として受け付けるが、画面が生成するリンクは`event_view`へ正規化する。イベント表示の契約は第7節を共通利用する。

## 4. 内部JSON API

```text
GET|HEAD /api/v1/epics
GET|HEAD /api/v1/backlogs
GET|HEAD /api/v1/backlogs/{id}
GET|HEAD /api/v1/backlogs/{id}/dependencies
GET|HEAD /api/v1/events
GET|HEAD /healthz
```

- 更新操作エンドポイントは作らない。
- APIはウェブ画面実装用の内部契約であり、`v1`では外部互換性を保証しない。
- コレクションは`limit`と`cursor`を使う。`limit`の既定値は100、許容範囲は1〜200とする。
- `items`は0件でも`null`ではなく空配列を返す。続きがある場合だけ`next_cursor`を返す。
- APIの全タイムスタンプは、データベース契約どおり協定世界時、固定ミリ秒のRFC 3339文字列を返す。現地時刻へ変換した文字列をAPI契約へ混ぜない。
- `/epics`のHTMLは既存の`/api/v1/epics`と`/api/v1/backlogs?epic=<id>`に相当する読み取りモデルを合成する。エピック専用の更新APIや重複する子バックログAPIは追加しない。

イベント項目は既存項目に`payload_version`と`presentation`を追加する。`payload`は生のJSON文字列として保持し、HTMLとして解釈しない。

```json
{
  "id": 103,
  "backlog_id": 42,
  "epic_id": 3,
  "backlog_title": "API調査",
  "actor": "worker-1",
  "event_type": "status_changed",
  "payload_version": 1,
  "occurred_at": "2026-08-23T00:42:31.123Z",
  "sequence": 7,
  "payload": "{\"from\":\"open\",\"to\":\"in_progress\"}",
  "presentation": {
    "state": "known",
    "label": "Status changed",
    "summary": "Open → In Progress",
    "fields": [
      {"kind": "change", "label": "Status", "from": "Open", "to": "In Progress", "multiline": false}
    ]
  }
}
```

`presentation`の契約は次のとおりとする。

| 項目 | 型 | 契約 |
|---|---|---|
| `state` | 文字列 | `known`、`unknown`、`invalid` |
| `label` | 文字列 | イベント種別の人間向け表記 |
| `summary` | 文字列 | 生JSONを含まない一文の要約 |
| `fields` | 配列 | 0件でも空配列 |
| `fields[].kind` | 文字列 | `value`、`change`、`link` |
| `fields[].label` | 文字列 | 人間向け項目名 |
| `fields[].value` | 文字列 | `value`または`link`で使用 |
| `fields[].from`、`fields[].to` | 文字列 | `change`で使用。未設定値は`Unassigned`などの表示値へ正規化する |
| `fields[].href` | 文字列 | `link`だけで使う、サーバー生成の同一オリジン相対経路 |
| `fields[].from_href`、`fields[].to_href` | 文字列 | リンク可能な`change`だけで使う、サーバー生成の同一オリジン相対経路 |
| `fields[].multiline` | 真偽値 | 説明、理由、コメントなど改行保持が必要な値 |

`state=known`は既知の`event_type`と`payload_version`を対応する固定型で完全に検証できた場合だけ使う。未知の組は生ペイロードを型付き解釈せず`unknown`、既知の組で検証に失敗した場合は最善推測をせず`invalid`とする。`unknown`と`invalid`でもAPI全体を失敗させず、`label`、`summary`、空の`fields`、生の`payload`を返す。

## 5. 共通画面と現地時刻

全画面に次を置く。

- `main`へのスキップリンク
- ダッシュボードとエピック一覧への大域ナビゲーション
- ページを特定できる一つの`h1`
- 現在地を示す`aria-current`
- 手動再読み込み。現在の経路、絞り込み、表示、ページカーソルを保持する
- 「読み取り専用」であることと、表示中の時間帯を示す短い説明

データベースと内部APIの時刻は協定世界時のまま保ち、画面表示だけをブラウザーの現地時刻へ変換する。

1. テンプレートはすべての日時を`time`要素で出し、`datetime`へ正規の協定世界時RFC 3339値を設定する。
2. JavaScript無効時の本文は`YYYY-MM-DD HH:mm:ss UTC`とし、時間帯を省略しない。
3. JavaScriptは`Intl.DateTimeFormat`を一箇所で再利用し、`time[data-local-time]`をブラウザー既定ロケールの年、月、日、時、分、秒、短い時間帯名へ変換する。
4. 画面上部の`[data-time-zone]`へ`Intl.DateTimeFormat().resolvedOptions().timeZone`を表示する。取得できない場合は「ブラウザーの現地時刻」と表示する。
5. タイムラインの日付グループは、各イベントの`occurred_at`を同じ現地時間帯で日付キーへ変換して再編成する。協定世界時の日付境界をそのまま残さない。
6. 変換不能な値は`Invalid Date`へせず「不明な日時」とし、元の値をHTML、属性、ログへ展開しない。

この契約は、最終更新、カンバンカード、一覧、タイムラインの見出しとイベント、エピックカード、バックログ詳細、コメント、生JSON見出しの全日時へ適用する。

## 6. ダッシュボード表示

### 6.1 カンバン

列順は次のとおりとする。

1. `open`（`Open`）
2. `in_progress`（`In Progress`）
3. `done`（`Done`）
4. `cancelled`（`Cancelled`）

`status`絞り込みがある場合は該当列だけを表示する。未着手列では`actionable`と`blocked`を利用可能性として表示し、永続状態の列を増やさない。

各列は独立して40件を取得し、`id ASC`で並べる。続きがある列だけ「次の40件」リンクを表示し、現在の列ページを置き換える。先頭以外では「先頭へ戻る」リンクも表示する。リンクは他の列のカーソル、絞り込み、`view=kanban`を保持し、該当列見出しのフラグメントを付ける。件数表示は全件数と誤認させず「このページの40件」のように表す。

カード項目は次に限定する。

- `BL-<id>`と状態
- 題名と詳細リンク
- `EP-<id>`とエピック題名
- `open`の場合の利用可能性
- 担当者
- 依存関係の未充足数と全数
- 更新日時

デスクトップではカンバン全体だけを横スクロール可能にし、各列のカード領域を`min(65vh, 48rem)`相当までの縦スクロール領域にする。列見出しとページ移動は列内で見失わない位置へ置く。48レム以下では列を文書順の縦積みにし、入れ子の縦スクロールを解除してページ全体で移動する。ページ全体に横スクロールを発生させない。

### 6.2 タイムライン

- 一ページは100イベントとし、`occurred_at`と`id`を`order`に従って決定的に並べる。
- 現地日付ごとにまとめ、各イベントに現地日時、バックログ識別子と題名、実行者、人間向けイベント名、型付き内容を表示する。
- ページの先頭または末尾に、続きがある場合の次ページリンクと、先頭以外の先頭ページリンクを置く。
- コメント本文は改行を保つプレーンテキストとして表示する。
- 既定の`event_view=rich`では第7節の専用表示を使い、生JSONを要約文として表示しない。

### 6.3 一覧

一覧は一ページ100件とし、既定順を`Epic ID ASC, status rank, Backlog ID ASC`とする。表の列は次の5列だけとする。

| 列 | 内容 |
|---|---|
| `Backlog` | `BL-<id>`と題名。両方を同じ詳細リンクへ含める |
| `Epic` | `EP-<id>`とエピック題名 |
| `State` | 永続状態と、`open`の場合だけ利用可能性 |
| `Assignee` | 担当者。未設定は`Unassigned` |
| `Updated` | 現地時刻 |

依存関係数と版は詳細画面で確認できるため一覧から除く。識別子、状態、利用可能性、担当者の短いラベル、日時は途中で改行しない。題名とエピック題名だけは折り返しを許可し、長い連続文字列には`overflow-wrap: anywhere`相当を適用する。狭い画面では列を意味不明なカードへ変形せず、表だけを横スクロール領域にする。バックログ識別子、題名、状態、利用可能性を非表示にしない。

## 7. 型付きイベント表示とJSON切り替え

`event_view=rich`と`event_view=json`はページ単位の`GET`リンクとして実装し、絞り込み、並び順、ページカーソルを保持する。切り替えには可視ラベル`Rich`と`JSON`を置き、現在値を`aria-current`で示す。

### 7.1 既知スキーマの専用表示

既知の`v1`イベントは[イベントスキーマ](05-event-schema.md)の型で検証し、次の固定順で表示項目を作る。

| イベント | 表示名 | 要約と項目 |
|---|---|---|
| `created` | `Backlog created` | 要約は`Created in Open`。`Epic`を`/epics#epic-<id>`へのリンク、`Title`、改行保持の`Description`、`Status`、`Assignee` |
| `status_changed` | `Status changed` | `Status`を`from`から`to`への変更として表示し、任意の`Reason`を改行保持で追加 |
| `assigned` | `Assignee changed` | `Assignee`を`from`から`to`への変更として表示。`null`は`Unassigned` |
| `epic_changed` | `Epic changed` | `Epic`を`EP-<from>`から`EP-<to>`への変更として表示し、両方を`/epics`の該当カードへリンクできる表示値にする |
| `metadata_changed` | `Metadata changed` | `Title`、`Description`の順で、存在する変更だけを変更前と変更後で表示。説明は改行保持 |
| `dependency_added` | `Dependency added` | `Dependency`を`/backlogs/<depends_on_id>`へのリンクとして表示 |
| `dependency_removed` | `Dependency removed` | `Dependency`を`/backlogs/<depends_on_id>`へのリンクとして表示 |
| `commented` | `Comment added` | 任意の`Kind`と、改行保持の`Comment`を表示 |

状態、利用可能性、コメント種別は機械値をそのまま主要ラベルにせず、一箇所の表示対応表から人間向け表記へ変換する。監査に必要な機械値は、イベント種別とペイロード版として補助表示してよい。未信頼文字列からHTML断片、クラス名、URLを作らない。

### 7.2 未知または不正なイベント

- `unknown`は「このイベント種別またはペイロード版の専用表示には未対応」と示し、生JSONを自動表示する。
- `invalid`は「既知イベントのペイロードがスキーマに適合しない」と示し、生JSONを自動表示する。
- どちらも既知項目を推測表示せず、イベント列の実行者、時刻、識別子、種別、版は保持する。
- 一件の未知または不正なイベントでページ全体を取得失敗にしない。

### 7.3 JSON表示

- ペイロードをJSONとして解析できる場合は二空白字下げ、複数行、末尾改行なしへ整形する。
- 解析できない場合は元のプレーンテキストを変更せず表示し、不正であることを明示する。
- `pre > code`へエスケープ済みテキストとして置き、ページ全体ではなくコード領域だけを横スクロール可能にする。
- JavaScriptによる構文強調は`textContent`を読み、`document.createTextNode`と固定クラスの`span`だけで再構築する。`innerHTML`を使わない。
- 強調の固定クラスは`json-key`、`json-string`、`json-number`、`json-boolean`、`json-null`、`json-punctuation`とする。色だけに依存せず、JavaScript失敗時にも整形済みJSONを読めるようにする。
- 題名、説明、コメント、ペイロードをコンソールへ出力しない。

## 8. アイコンと視覚階層

アイコンは外部ライブラリーや外部画像を使わず、テンプレート内の固定した線画`svg`として埋め込む。`viewBox="0 0 24 24"`、`fill="none"`、`stroke="currentColor"`、丸い線端と接合、約2の線幅を共通とする。未信頼値から`svg`を生成しない。

| 用途 | 形 |
|---|---|
| ダッシュボード | 四つの区画 |
| エピック一覧 | 重なった層 |
| カンバン | 三つの縦列 |
| タイムライン | 時計と戻る向きの矢印 |
| 一覧 | 横線付きの三行 |
| 再読み込み | 円形矢印 |
| 担当者 | 人物 |
| 依存関係 | 分岐線 |
| 更新日時 | 時計 |
| `Rich` | 項目付きカード |
| `JSON` | 波括弧 |

アイコンはテキストを補助し、識別子、状態、利用可能性、操作名の代わりにしない。テキスト付きアイコンは`aria-hidden="true"`かつ`focusable="false"`とする。将来アイコンだけの操作を追加する場合は、可視ツールチップに依存せずアクセシブルな名前を必須とする。

## 9. テンプレート表示モデル契約

開発担当間で推測を生じさせないため、Go側がテンプレートへ渡す追加または変更表示モデルを次へ固定する。スライスは0件でも`nil`にせず空スライスとする。

### 9.1 共通型

| 型 | 必須項目 |
|---|---|
| `timeView` | `RFC3339`、`FallbackUTC` |
| `pageLinksView` | `HasNext`、`NextURL`、`HasCursor`、`FirstURL` |
| `eventModeURLs` | `Rich`、`JSON` |
| `eventFieldView` | `Kind`、`Label`、`Value`、`From`、`To`、`Href`、`FromHref`、`ToHref`、`Multiline` |
| `eventView` | 既存の識別子、題名、実行者、種別、時刻、連番に加えて`PayloadVersion`、`EventTypeLabel`、`PresentationState`、`Summary`、`Fields`、`RawJSON` |

`timeView.RFC3339`は`datetime`と現地時刻変換の入力、`FallbackUTC`はJavaScript無効時の可視文字列とする。`eventView.RawJSON`は二空白字下げ済みのプレーンテキストであり、安全化HTML型にしない。

### 9.2 ダッシュボード

| 型 | 必須項目 |
|---|---|
| `indexView` | 既存の絞り込みと選択肢に加えて`ActiveView`、`EventView`、`EventModeURLs`、`Columns`、`Backlogs`、`Events`または現地日付へ再編成可能な`EventGroups`、`ListPage`、`TimelinePage`、`LastUpdated` |
| `columnView` | `Status`、`Label`、`Items`、`Page`、`Anchor` |
| `backlogView` | `DisplayID`、エピック表示、題名、状態、利用可能性、担当者、依存関係要約、更新日時、詳細URL |

カンバンの`columnView.Page.NextURL`と`FirstURL`は他列のカーソルを保持する。タイムラインをサーバーで協定世界時日付へ仮分類する場合も、各イベント要素へ完全な`occurred_at`を残し、JavaScriptが現地日付で再編成できる構造にする。

### 9.3 エピック一覧

| 型 | 必須項目 |
|---|---|
| `epicsView` | `PageTitle`、`Search`、`HasSearch`、`Cards`、`Page`、`ReloadURL` |
| `epicCardView` | `ID`、`DisplayID`、`Anchor`、`Title`、`Description`、`HasDescription`、`UpdatedAt`、`Backlogs`、`HasMoreBacklogs`、`AllBacklogsURL` |
| `epicBacklogView` | `DisplayID`、`Title`、`StatusLabel`、`StatusClass`、`DetailURL` |

`epicCardView.Anchor`は`epic-<id>`とし、イベントと一覧から同一ページ内リンクを生成できるようにする。

### 9.4 バックログ詳細

`detailView`は既存項目に`EventView`と`EventModeURLs`を持つ。旧`ShowRawPayload`、`RawPayloadURL`、`HideRawPayloadURL`は新規テンプレートから使用せず、生成リンクを`event_view`へ統一する。

## 10. アクセシビリティとレスポンシブ契約

- 各ページに一つの`h1`、自然な見出し階層、`header`、`nav`、`main`を置く。
- リンクは移動、ボタンはページ内操作に使い、クリック処理付き`div`を作らない。
- すべての入力に可視ラベルを関連付け、絞り込みは`GET`フォームとする。
- 状態、利用可能性、エラー、現在値を色やアイコンだけで伝えない。
- すべての操作をキーボードで実行でき、明瞭な`focus-visible`を維持する。
- 320 CSSピクセル程度、200%拡大、長い題名、長い担当者、改行を含むコメントで、内容や操作を切り捨てない。
- `prefers-reduced-motion: reduce`では非必須の動きを停止する。
- 読み込み中、0件、絞り込み結果0件、取得失敗を区別し、取得失敗には同じURLへの再読み込み手段を置く。
- JavaScript無効時も、協定世界時を明示した日時、型付きイベント内容、ページ移動、絞り込み、詳細リンクを読めるようにする。現地時刻変換と構文色分けだけを段階的拡張とする。

## 11. セキュリティ

- `title`、`description`、短い説明、`comment`、`actor`、`assignee`、イベント項目、生ペイロードを未信頼入力としてHTMLエスケープする。
- コメント、説明、ペイロードをMarkdownまたはHTMLとして解釈しない。
- `template.HTML`、`innerHTML`、インラインスクリプト、インラインイベント処理、`javascript:` URLを使わない。
- コンテンツセキュリティポリシーで少なくとも`default-src 'self'`、`script-src 'self'`、`style-src 'self'`、`connect-src 'self'`、`font-src 'self'`、`object-src 'none'`、`base-uri 'none'`、`frame-ancestors 'none'`、`form-action 'self'`を維持する。`unsafe-inline`と`unsafe-eval`を追加しない。
- JavaScriptの取得先と生成リンクは同一オリジンの固定経路に限定する。
- 定期取得を維持する場合は10秒以上の間隔とし、非表示時に停止し、手動再読み込みと要求を重複させない。

## 12. 受け入れ条件

1. `GET`と`HEAD`だけでダッシュボード、`/epics`、バックログ詳細、内部API、静的資産を利用でき、更新メソッドは`405`で状態を変更しない。
2. 内部APIはすべてのタイムスタンプを協定世界時の正規値で返し、JavaScript有効時は全画面の可視日時とタイムライン日付グループがブラウザー現地時刻になる。JavaScript無効時は`UTC`を明記する。
3. 41件以上の`done`を含むデータで、カンバン列は40件単位の続きリンクを持ち、デスクトップでは列内縦スクロール、小画面では縦積みになり、ページ全体へ横あふれを起こさない。
4. カンバン、一覧、タイムラインは選択中の表示だけをページ表示モデルへ変換し、初回HTMLと文書オブジェクトモデルへ全イベントまたは全完了バックログを無制限に含めない。
5. 既知8種の`v1`イベントが専用ラベルと固定項目で表示され、既定の`rich`表示へ生JSON文字列が要約として現れない。
6. `event_view=json`ではペイロードが二空白字下げで整形され、JavaScript有効時は固定クラスで構文強調される。`</script>`、引用符、HTML断片を含む値が実行されない。
7. 未知のイベント種別、未知のペイロード版、既知スキーマ不適合の各一件でページ全体が壊れず、理由と生ペイロードを安全に確認できる。
8. 一覧は5列だけを表示し、版と依存関係数を含めず、短いラベルが途中改行せず、長い題名だけが安全に折り返される。
9. `/epics`は12件単位でページ分割され、各カードに識別子、題名、短い説明、現地更新日時、最大12件の詳細リンク付き子バックログを表示する。13件以上では全件一覧へのリンクを表示する。
10. 大域ナビゲーション、表示切り替え、再読み込み、イベント表示切り替えは、固定したローカル線画アイコンと可視テキストを併用し、キーボードと支援技術で名前と現在地を判別できる。
11. 320 CSSピクセル程度と200%拡大で、主要情報、ページ移動、絞り込み、詳細リンクへ到達でき、フォーカス表示が切れない。
12. すべての資産が埋め込みかつ同一オリジンで、外部ネットワーク要求、外部フォント、インラインスクリプト、コンテンツセキュリティポリシーの緩和がない。
