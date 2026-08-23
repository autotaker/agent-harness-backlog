# HTMLコーディングガイドライン

## 1. 目的と適用範囲

- 本ガイドラインは、Agent BacklogのWeb UIで返すHTMLとGo templateへ適用する。
- v1のWeb UIは、BacklogをKanban、Timeline、List、詳細画面で確認する読み取り専用UIである。
- HTMLは、JavaScriptやCSSが読み込めない場合にも文書構造と主要情報を理解できるようにする。
- 要件定義、Web UI仕様、セキュリティ設計、ADR-009を本ガイドラインより優先する。
- UIからEpic、Backlog、dependency、assignee、status、commentを変更する機能は追加しない。
- 通常動作で外部ネットワークへ接続せず、HTML、CSS、JavaScript、画像、fontを単一バイナリへ埋め込む。

## 2. 文書の基本構造

- すべての文書を`<!doctype html>`から開始する。
- ルート要素には`<html lang="ja">`を指定する。
- `<meta charset="utf-8">`は`head`の先頭付近に置く。
- viewportは`<meta name="viewport" content="width=device-width, initial-scale=1">`を指定する。
- 各ページに内容を特定できる`title`を設定する。
- `title`は「画面名 - Agent Backlog」の順にし、すべての画面で同じ値にしない。
- `body`直下は、原則として`header`、`main`、必要な場合の`footer`で構成する。
- ページ固有の主要内容は一つの`main`へ置き、複数の`main`を作らない。
- グローバルな画面切り替えには`nav`を使い、`aria-label`で目的を示す。
- 独立して意味を持つBacklogカードやeventには`article`を検討する。
- 内容のまとまりには見出しを伴う`section`を使う。
- 補足情報だけを表す場合は`aside`を使う。
- `div`と`span`は、適切なsemantic要素がない場合のレイアウトまたは短い装飾単位に限る。

## 3. 見出しとランドマーク

- ページごとに、そのページの主題を表す`h1`を一つ置く。
- 見出しレベルは文書階層に従い、見た目を理由に`h2`から`h4`へ飛ばさない。
- 見た目の大きさはCSSで調整し、見出しレベルで調整しない。
- 空の見出しや、アイコンだけの見出しを作らない。
- Kanbanの各status列、Timelineの日付group、詳細画面の各領域には適切な見出しを付ける。
- 同名見出しが繰り返される場合は、支援技術でも対象を識別できる文脈を与える。
- スキップリンクをページ先頭に置き、`main`へ直接移動できるようにする。
- `header`、`nav`、`main`、`footer`をARIA roleで重複指定しない。

## 4. 要素の選択

- 別URLへの移動には`a`を使う。
- 現在のページ内で状態を変える操作には`button type="button"`を使う。
- reloadはbutton、Backlog詳細への移動はlinkとして実装する。
- click handler付きの`div`や`span`を操作要素として使わない。
- linkをbutton風に、buttonをlink風に見せる場合も、要素の意味は実際の動作に合わせる。
- 箇条書きは`ul`または`ol`、用語と値の組は`dl`を使う。
- 日時は`time`要素で表し、`datetime`には機械可読なRFC 3339値を設定する。
- ID、status、event typeなど短い識別子は、必要に応じて`code`で表現する。
- 引用でないテキストを見た目のためだけに`blockquote`へ入れない。
- 改行や余白の調整に`br`や空要素を連続使用しない。

## 5. 命名と属性

- `id`は文書内で一意とし、用途が分かるkebab-caseを使う。
- CSS classは見た目ではなく役割を表すkebab-caseを使う。
- JavaScriptが参照するhookは、CSS classと分離して`data-*`属性で表す。
- 自動テスト用selectorは`data-testid`を必要最小限にし、roleやaccessible nameを優先する。
- Backlog IDは画面表示で`BL-<id>`に統一し、生の整数だけで文脈を失わせない。
- `data-*`へdescription、comment、event payloadなどの長文や機密になり得る値を複製しない。
- boolean属性は`disabled="false"`のように書かず、不要な場合は属性自体を省略する。
- language、direction、状態など標準属性で表せる情報を独自属性で置き換えない。
- class名に永続statusを使う場合は`status-open`のように名前空間を付ける。
- `actionable`と`blocked`を永続statusと同じ属性名で扱わず、availabilityとして区別する。

## 6. Go `html/template`

- HTML生成には`html/template`を使い、`text/template`でHTMLを生成しない。
- templateは起動時にparseし、requestごとのparseを避ける。
- template parse errorは起動または初期化時に検出し、不完全な画面を返さない。
- 共通layout、部分template、ページtemplateの責務を分ける。
- template名は`layout`、`backlog-list`、`backlog-detail`のように用途を明確にする。
- templateへ渡す値は画面専用のview modelへまとめ、DB rowやdomain entityを無制限に公開しない。
- 表示済み文字列を組み立てる処理は可能な限りGo側で型付きにし、template内の分岐を小さく保つ。
- template内でdomain ruleやavailabilityを再計算しない。
- `{{if}}`、`{{range}}`、template呼び出しを中心にし、複雑なtemplate functionを増やさない。
- mapの動的keyへ依存せず、必要なfieldを持つstructを使う。
- 欠損値の表示方針をview modelで明示し、`<no value>`を画面へ出さない。
- URLはserver側で許可した内部pathから生成し、ユーザー入力をschemeやhostとして使わない。

## 7. XSSと出力エスケープ

- title、description、short description、actor、assignee、comment、event payloadは常に未信頼入力として扱う。
- 未信頼入力は通常の`{{.Field}}`で出力し、`html/template`のcontextual escapingを維持する。
- commentやdescriptionをMarkdownまたはHTMLとして解釈しない。
- 改行を保持する場合はplain textをescapeしたまま、CSSの`white-space: pre-wrap`を使う。
- 未信頼入力をHTML属性名、要素名、JavaScript、CSS、template actionへ埋め込まない。
- `template.HTML`、`template.JS`、`template.CSS`、`template.URL`は原則禁止する。
- 安全化型が必要な場合は固定文字列だけを生成する小さな関数に閉じ、レビューで入力経路を確認する。
- `printf`や文字列連結でHTML fragmentを生成してtemplateへ渡さない。
- event payloadのraw表示は`pre`と`code`へplain textとして出力し、HTMLとして展開しない。
- JSONをHTMLへ埋め込むより、内部JSON APIから取得する設計を優先する。
- JSONをscript要素へ直接埋め込まない。
- `href`と`src`へユーザー指定URLをそのまま設定しない。
- `target="_blank"`は原則使わず、必要な場合は`rel="noopener noreferrer"`を付ける。
- inline event handler、`javascript:` URL、`srcdoc`を使わない。
- inline scriptとinline styleを追加せず、埋め込んだ静的assetを参照する。
- CSPでinline scriptを禁止できる構造を保つ。

## 8. 読み取り専用Web UI

- v1ではmutation用のform、button、endpointを追加しない。
- HTTP methodを問わず、HTMLから作成、更新、削除、状態遷移を誘発しない。
- filter、search、view切り替えは読み取り操作として扱い、URL query parameterへ保存する。
- filter formは`method="get"`を明示する。
- formの`action`は同一originの読み取り画面に限定する。
- 「編集」「完了」「assign」など、実行できると誤認させるdisabled buttonを置かない。
- 更新方法を案内する場合は、再利用可能なCLI command例をplain textまたは`code`で示す。
- CLI commandにDB由来の未信頼文字列をshell-escaped済みと誤認させて埋め込まない。
- 手動reloadは現在のfilterとviewを保持する。
- pollingを行う場合は5秒以上の間隔とし、非表示tabでは停止する。
- 読み込み中、空データ、通信失敗、再読み込み後の成功を区別して表示する。
- JavaScriptが無効でも、server-rendered shellと説明から画面の目的が分かるようにする。

## 9. フォームとフィルター

- すべての入力に可視labelを関連付ける。
- labelの`for`とcontrolの`id`を一致させる。
- placeholderをlabelの代わりに使わない。
- Epic、assignee、status、event typeの候補が有限なら`select`を優先する。
- text searchには`type="search"`と内容を表す`name`を使う。
- 日付範囲には一貫した入力形式と説明を与える。
- query parameter名は内部APIまたはroute仕様と揃え、画面ごとに別名を作らない。
- filter適用buttonのaccessible nameを具体的にする。
- resetは現在地を失わせず、filter queryだけを除去するlinkとして実装できる。
- validation errorは該当controlの近くと画面上部の要約で識別できるようにする。
- error textを`aria-describedby`でcontrolへ関連付ける。
- invalidな値を受け取っても500にせず、値を安全に表示または既定値へ戻す。
- autofocusは予期せずfocusを奪うため原則使わない。

## 10. 表と一覧

- 行列関係を持つList viewにはtableを使い、CSS gridで表を再実装しない。
- tableには内容を説明する`caption`を付ける。
- column headerは`th scope="col"`、必要なrow headerは`th scope="row"`を使う。
- 見た目のためだけの空columnを作らない。
- ID、Epic、Title、Status、Availability、Assignee、Dependencies、Version、Updatedの意味を維持する。
- sort状態を提供する場合は対象headerへ`aria-sort`を設定する。
- 狭い画面で横scrollさせる場合も、focus indicatorとcolumnの対応を失わせない。
- 表だけに情報を閉じず、空の場合は「該当するBacklogはありません」と明示する。
- Timelineは時系列のlistとして構造化し、日付groupと各eventの順序をDOMでも保つ。
- Kanbanの列順はOpen、In Progress、Done、Cancelledとし、見た目とDOM順を一致させる。
- CSSの視覚的並べ替えで読み上げ順を変更しない。

## 11. statusとavailabilityの表示

- 永続statusは`open`、`in_progress`、`done`、`cancelled`の4種類だけを表示する。
- `actionable`と`blocked`はavailabilityとして表示し、statusと混同しない。
- statusとavailabilityは色だけでなく、必ずテキストでも表す。
- iconを併用する場合は装飾扱いにするか、重複しないaccessible nameを与える。
- `blocked`には可能な範囲で未充足dependency数を併記する。
- assigneeがない場合は空白のままにせず、「未割り当て」など統一した表示を使う。
- nullableな値と読み込み失敗を同じ記号で表さない。
- 日時の画面表示をlocal timeに変換しても、`datetime`には正規化した値を保持する。
- badgeの文言は画面間で統一し、同じ状態に複数の表記を作らない。

## 12. アクセシビリティ

- すべての操作をキーボードだけで実行できるようにする。
- DOM順を自然なfocus順にし、正の`tabindex`を使わない。
- focus indicatorを削除しない。
- modalや独自comboboxは必要性がない限り導入せず、native要素を優先する。
- 現在のviewを示すlinkには`aria-current`を使う。
- iconだけのbuttonには動作を表すaccessible nameを付ける。
- 装飾画像は空の`alt`、意味のある画像は内容を説明する`alt`を付ける。
- 文字色と背景色に十分なコントラストを確保する。
- 色、位置、形だけでstatus、error、選択状態を伝えない。
- `aria-*`はsemantic HTMLだけでは表現できない名前、関係、状態に限って使う。
- native semanticsを不適切な`role`で上書きしない。
- 非同期更新の通知は重要度に応じてlive regionを使い、頻繁なpolling結果を毎回読み上げない。
- reload中にfocusを失わせず、完了後も利用者が操作していた位置を維持する。
- zoom 200%および狭いviewportで内容や操作が欠落しないようにする。
- motionを必須情報の表現に使わず、`prefers-reduced-motion`へ配慮できる構造にする。

## 13. エラー、空状態、進行状態

- HTTP error pageにも文書title、`h1`、戻り先を用意する。
- error messageへdescription、comment本文、SQL全文、内部stack traceを出さない。
- 通信失敗時は失敗した対象と再試行方法を明示する。
- empty stateとfilter結果0件を区別する。
- loading表示だけに依存せず、長時間継続した場合の失敗状態を用意する。
- skeleton UIを使う場合も、実データと誤認させず支援技術へ不要に読み上げさせない。
- 404では存在しないBacklog IDを安全に表示し、HTMLとして解釈しない。
- 予期しないenum値は無言で既知statusへ変換せず、不明であることを安全に表す。

## 14. 禁止事項

- 外部CDN、外部font、tracking pixel、外部画像へ依存しない。
- mutation endpointへ送信するformを作らない。
- 未信頼入力へ`template.HTML`を適用しない。
- comment、description、event payloadをMarkdown変換しない。
- inline script、inline style、inline event handlerを追加しない。
- keyboard操作できないclick領域を作らない。
- ARIAだけでnative button、link、tableを再実装しない。
- ID、status、availabilityをiconや色だけで示さない。
- `tabindex`の正値でfocus順を手動管理しない。
- 画面表示目的で内部JSON APIの外部互換性を仮定しない。

## 15. 推奨例

```html
<form method="get" action="/backlogs" aria-labelledby="filter-heading">
  <h2 id="filter-heading">絞り込み</h2>
  <label for="status-filter">状態</label>
  <select id="status-filter" name="status">
    <option value="">すべて</option>
    <option value="open">Open</option>
    <option value="in_progress">In Progress</option>
    <option value="done">Done</option>
    <option value="cancelled">Cancelled</option>
  </select>
  <button type="submit">絞り込む</button>
</form>
```

```html
<article aria-labelledby="backlog-42-title">
  <p><code>BL-42</code> <span class="status status-open">Open</span></p>
  <h2 id="backlog-42-title"><a href="/backlogs/42">{{.Title}}</a></h2>
  <p>Availability: <span class="availability">Blocked (2 dependencies)</span></p>
  <time datetime="{{.UpdatedAtRFC3339}}">{{.UpdatedAtDisplay}}</time>
</article>
```

## 16. レビューと検証

- HTML parserまたはvalidatorで、重複ID、誤った入れ子、欠落属性を確認する。
- templateの正常系、空値、長文、未知値をhandler testまたはgolden testで確認する。
- title、comment、actorへ`<script>alert(1)</script>`を入れ、文字列として表示されることを確認する。
- 属性注入文字列、引用符、`&`、`<`、`>`、Unicodeを含む入力を確認する。
- raw event payloadへ`</script>`やHTML fragmentを含めても実行されないことを確認する。
- response headerのContent-Type、CSP、`X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`を確認する。
- POST、PUT、PATCH、DELETEのmutation routeが存在しないことをroute testで確認する。
- linkとbuttonの役割、見出し階層、landmark、label関連付けを確認する。
- キーボードだけでskip link、filter、view切り替え、reload、詳細移動を操作する。
- focus順、focus indicator、200% zoom、狭い画面幅、長いtitleとcommentを確認する。
- screen readerまたはaccessibility treeで表、status、error、非同期通知の名前と関係を確認する。
- JavaScript無効時とAPI失敗時に、意味のある文書と回復方法が残ることを確認する。
- browserのNetworkで外部originへのrequestが発生しないことを確認する。
- Kanban、Timeline、Listが同じDB内容を表し、filterがURLへ反映されることを確認する。
- 変更後は`make fmt-check`、`make vet`、`make test`を実行し、Web testも併せて通す。
