# JavaScriptコーディングガイドライン

## 1. 目的と適用範囲

- 本ガイドは、Agent Backlogの組み込みWeb UIで動くJavaScriptに適用する。
- v1はvanilla JavaScriptとブラウザ標準APIだけを基本とし、UIフレームワークを導入しない。
- JavaScriptはKanban、Timeline、List、詳細画面の読み取りと表示だけを担当する。
- Web UIからBacklogを変更する機能やmutation API呼び出しを追加しない。
- Goの単一バイナリへ静的assetとして埋め込み、実行時のNode.jsや外部CDNを必要としない。
- 外部script、外部font、外部API、第三者analyticsへ接続しない。
- 内部Web APIはv1で外部互換性を保証しないため、応答は利用箇所の境界で検証する。
- セキュリティ、アクセシビリティ、機械的に検証できる振る舞いを見た目より優先する。

## 2. ファイルとモジュール構成

- `<script type="module" src="/static/app.js"></script>`でentry pointを読み込む。
- ES modulesを使い、`window`へのプロパティ追加やグローバル関数の定義をしない。
- import pathは相対pathと`.js`拡張子を明記する。
- 循環importを作らず、依存方向をentry pointから小さなmoduleへ一方向に保つ。
- API通信、状態、URL変換、DOM描画を別の責務として分離する。
- page固有処理はpage moduleへ置き、共通moduleへ画面固有selectorを漏らさない。
- module import時にfetch、timer開始、DOM変更などの副作用を実行しない。
- 初期化は`main()`など明示した関数から行う。

```js
import { createApiClient } from "./api-client.js";
import { readFilters } from "./url-state.js";
import { renderBacklogs } from "./backlog-list.js";

async function main() {
  const api = createApiClient({ baseUrl: window.location.origin });
  const filters = readFilters(window.location);
  renderBacklogs(document.querySelector("[data-backlog-list]"), await api.listBacklogs(filters));
}

void main();
```

## 3. 言語機能と記述形式

- 変更しないbindingには`const`、再代入が必要な場合だけ`let`を使う。
- `var`は使わない。
- 文末semicolonを省略しない。
- 文字列は原則double quoteを使い、補間が必要な場合だけtemplate literalを使う。
- 比較には`===`と`!==`を使い、暗黙の型変換へ依存しない。
- API値やURL値は境界で明示的に変換し、内部では型が確定した値として扱う。
- 数値変換後は`Number.isInteger`や`Number.isFinite`で妥当性を確認する。
- optional chainingで必須fieldの欠落を隠さない。
- 副作用だけを目的に`map`を使わず、反復には`for...of`を使う。
- `for...in`で配列を走査しない。
- 非同期処理は`async`/`await`で記述し、Promiseを意図せず放置しない。

## 4. 命名と関数設計

- 変数と関数は`camelCase`、classは`PascalCase`、定数は必要な場合だけ`UPPER_SNAKE_CASE`とする。
- booleanは`isLoading`、`hasNextPage`、`canRetry`のように真偽が読める名前にする。
- event handlerは`handleReloadClick`、変換関数は`parseBacklog`のように役割を表す。
- `data`、`item`、`obj`のような曖昧な名前は狭いscope以外で使わない。
- DOM要素の変数には`Element`や`Button`など対象が分かる名前を付ける。
- 一つの関数に取得、検証、状態更新、DOM描画を詰め込まない。
- pure functionとして書ける変換、filter、sort、format処理はDOMから分離する。
- 引数が多数になる場合はoption objectを使い、booleanの位置引数を並べない。
- JSDocは引数・戻り値・例外の契約に役立つ箇所へ絞り、実装の言い換えを書かない。

## 5. API応答の検証と表示モデル

- APIレスポンスは同一バイナリ由来でも、JavaScript側の信頼境界として検証する。
- 必須fieldの存在、primitive型、enum、配列要素をDOMへ渡す前に確認する。
- Backlog IDは正の整数、statusは`open`、`in_progress`、`done`、`cancelled`だけを受理する。
- `actionable`と`blocked`は永続statusとして扱わず、availability表示として区別する。
- date文字列はparse可能性を確認し、不正値を`Invalid Date`のまま表示しない。
- 未知fieldは将来互換のため原則無視する。
- 必須field欠落や型不一致はprotocol errorとし、部分的な誤表示で隠さない。
- 未知event typeや未知payload versionは画面全体を壊さず、「未対応イベント」として安全に表示する。
- API objectを直接DOM関数へ渡さず、画面に必要な表示モデルへ正規化する。
- raw event payloadもJSON文字列をtextとして扱い、HTMLへ解釈しない。

```js
const STATUSES = new Set(["open", "in_progress", "done", "cancelled"]);

export function parseBacklog(value) {
  if (typeof value !== "object" || value === null) throw new TypeError("backlog must be an object");
  if (!Number.isInteger(value.id) || value.id < 1) throw new TypeError("invalid backlog.id");
  if (typeof value.title !== "string") throw new TypeError("invalid backlog.title");
  if (!STATUSES.has(value.status)) throw new TypeError("unknown backlog.status");
  return { id: value.id, title: value.title, status: value.status };
}
```

## 6. DOM操作とXSS対策

- title、description、comment、actor、assignee、event payloadはすべて未信頼textとして扱う。
- 未信頼textの挿入には`textContent`を使う。
- `innerHTML`、`outerHTML`、`insertAdjacentHTML`、`document.write`を使わない。
- `eval`、`Function` constructor、文字列を渡す`setTimeout`を使わない。
- Markdownやユーザー入力HTMLをrenderしない。
- 改行保持はHTML生成ではなく、`textContent`とCSSの`white-space`で実現する。
- 要素生成は`document.createElement`、属性設定、`append`を使う。
- 固定した大量markupはGoの`html/template`またはHTMLの`template`要素に置く。
- templateをcloneした後も、可変箇所は安全なDOM APIで設定する。
- `href`は`URL`で組み立て、許可するprotocolと同一originを確認する。
- `javascript:` URL、data URL、未検証のredirect先をDOMへ設定しない。
- 未信頼値をclass名やselectorへ直接連結しない。
- `data-*`属性へdescription、comment全文、機密情報を保持しない。
- event delegationでは`closest()`の結果が対象container内にあることを確認する。

```js
export function createBacklogLink(backlog) {
  const link = document.createElement("a");
  link.href = `/backlogs/${encodeURIComponent(String(backlog.id))}`;
  link.textContent = `BL-${backlog.id}: ${backlog.title}`;
  return link;
}
```

## 7. イベント処理

- inlineの`onclick`、`onchange`などは使わず、`addEventListener`を使う。
- event listenerは初期化時に一度だけ登録し、再描画のたびに重複登録しない。
- listener解除が必要なcomponentはcleanup関数または`AbortSignal`を提供する。
- 操作はsemantic HTMLの`button`や`a`へ紐付け、`div`のclickで代用しない。
- keyboard eventで標準button動作を再実装しない。
- `preventDefault()`は標準動作を置き換える理由が明確な場合だけ使う。
- text searchをdebounceしても、最後の入力とURLを必ず同期する。

## 8. fetchと内部API

- API呼び出しは共通client moduleへ集約し、画面ごとにfetch処理を複製しない。
- v1のWeb UIは`GET`と`HEAD`だけを使用する。
- `POST`、`PUT`、`PATCH`、`DELETE`や汎用mutation helperを追加しない。
- endpointは同一originの固定pathから構築し、外部hostを入力から受け取らない。
- requestには`Accept: application/json`を指定する。
- `response.ok`と`Content-Type`を確認してからJSONを解釈する。
- HTTP error、network error、timeout、abort、JSON parse error、schema errorを区別する。
- 204応答や空bodyをJSONとしてparseしない。
- query parameterは`URLSearchParams`で構築し、文字列連結でescapeしない。
- `limit`には妥当な上限を設け、cursorを使って無制限の全件取得を避ける。
- timeout、画面遷移、filter変更時のcancelには`AbortController`を使う。
- retryはGETに限り、上限回数とbackoffを設ける。4xxを自動retryしない。
- 古いresponseが新しいfilter結果を上書きしないよう、request sequenceまたはabortを使う。
- error response、SQL全文、comment本文を無条件にconsoleへ出さない。

## 9. 状態管理と描画

- 状態は`loading`、`loaded`、`empty`、`error`を明示し、booleanの組み合わせで矛盾状態を作らない。
- filter、view、cursor、取得データ、request状態を一つの状態モデルとして把握する。
- 状態変更は専用関数へ集約し、共有objectを任意のmoduleから直接変更しない。
- 更新時は新しいobjectや配列を作り、変更箇所を追跡可能にする。
- server response、表示モデル、DOM nodeを同じobjectへ混在させない。
- emptyは正常な0件結果、errorは取得失敗として別のmessageを表示する。
- loading中に既存データを残す場合は、更新中であることを画面上で示す。
- 部分描画と`DocumentFragment`を使い、不要な全画面再構築を避ける。
- 長いevent一覧は`limit/cursor`でページングし、全件を無制限にDOMへ追加しない。
- sort順は設計仕様に従い、APIの取得順へ暗黙に依存しない。
- `hidden`属性とaria stateを整合させ、古いerrorを読み上げ対象へ残さない。

## 10. URLとの状態同期

- viewとfilterの共有・復元可能な正本はURL query parameterとする。
- parameter名と値は固定のallowlistで定義する。
- 不正な値は安全な既定値へ正規化し、画面とURLの不一致を残さない。
- 空filterはparameterを削除し、同じ意味のURLを複数作らない。
- 複数値は順序と重複除去を決め、canonicalなURLを生成する。
- 通常のfilter変更は`pushState`、入力途中の正規化は`replaceState`を使い分ける。
- `popstate`でURLを再読込し、戻る・進む操作に合わせて再取得・再描画する。
- 初回表示、direct link、履歴移動で同じURLから同じ状態を復元する。
- Backlog ID、`limit`、date rangeはparse後に範囲を検証する。
- URLへdescription、comment本文、内部errorなどの機微な内容を保存しない。

## 11. Pollingと非同期競合

- pollingを導入する場合、通常間隔は5秒以上とする。
- `setInterval`によるrequest重複を避け、完了後に次の`setTimeout`を予約する。
- `document.visibilityState !== "visible"`の間はpollingを停止する。
- `visibilitychange`で表示へ戻ったときは一度更新し、その後のtimerを再開する。
- page離脱、component破棄、filter変更時は進行中requestをabortする。
- manual reloadとpollingを一つのschedulerへ統合し、同時実行を避ける。
- response到着順が逆転しても、最新requestだけが状態を更新できるようにする。
- 一時的失敗では指数backoffに上限を設け、成功時に通常間隔へ戻す。
- pollのたびにfocus、scroll位置、展開状態を失わせない。
- データ差分がない場合は不要な再描画やlive region通知を行わない。
- 最終更新時刻はresponseを適用した時点で更新する。

## 12. 日付と表示文字列

- APIのUTC timestampは文字列で受け取り、表示直前に`Date`へ変換する。
- date format処理は共通関数へ集約し、`Intl.DateTimeFormat`を再利用する。
- UTC表示かbrowser local timeかを画面内で明示する。
- invalid dateには代替表示を出し、`Invalid Date`を露出しない。
- statusやevent typeの機械可読値と表示labelの対応表を一箇所に置く。
- 未知値を空文字へ潰さず、未対応であることが分かる安全なlabelを使う。
- titleやcommentをJavaScript側で改変して正本の内容を変えない。
- commentの改行はplain textとして保持し、HTMLへ変換しない。

## 13. アクセシビリティ

- 操作対象はnativeの`button`、`a`、`select`、`input`を優先する。
- clickだけに依存せず、すべての操作をkeyboardで実行可能にする。
- focus indicatorを消さず、再描画後もfocusを不必要に移動しない。
- view切り替えは選択状態を`aria-current`など適切なstateで伝える。
- loading状態は可視textで示し、必要な範囲へ`aria-busy`を設定する。
- errorと手動reload結果は適切なlive regionで通知する。
- polling成功のたびにlive regionを更新して読み上げを妨げない。
- modalや独自comboboxよりnative要素を優先する。
- DOM順を視覚順と一致させ、CSSだけで意味のある順序を逆転しない。
- status、availability、errorを色だけで表現せず、text labelも表示する。
- iconだけのbuttonには明確なaccessible nameを付ける。
- `aria-*`で壊れたsemanticを補修せず、まずHTML要素を正しく選ぶ。

## 14. Error処理、logging、性能

- 利用者が回復できるerrorにはreloadなど次の行動を示す。
- errorをconsoleだけへ記録して画面をloadingのまま残さない。
- `console.log`は一時診断に限り、commit前に除去する。
- description、comment本文、SQL全文、API response全体を既定でlogへ出さない。
- exceptionを握り潰さず、画面状態の更新または上位への再throwを選ぶ。
- DOM queryは必要なscopeへ限定し、loop内で同じselectorを繰り返し検索しない。
- event一覧やraw payloadの大きさに上限を設け、browserを固めない。

## 15. 禁止事項

- UIフレームワーク、bundler、runtime packageをADRなしで追加しない。
- 外部CDN、外部module URL、外部telemetryを追加しない。
- mutation endpointの存在を仮定したclient codeを先行実装しない。
- API responseやURL値をHTML文字列として連結しない。
- CSPを緩和してinline script、`unsafe-eval`、任意origin接続を許可しない。
- browser storageをURL同期の代替正本にしない。
- `localStorage`へBacklog本文、comment、event payloadを保存しない。
- testを通すためにschema検証やXSS防御を弱めない。

## 16. テストとレビュー

- URL parse、filter正規化、sort、format、API schema検証はpure functionとしてunit testする。
- fetchの200、204、不正JSON、非JSON、4xx、5xx、network error、abortを確認する。
- requestを逆順で完了させ、古いresponseが画面を上書きしないことを確認する。
- `<script>`、属性注入文字列、引用符、改行、Unicodeをtitleとcommentに含める。
- XSS入力が文字列として見え、script実行や外部requestが発生しないことを確認する。
- 未知event type、未知payload version、必須field欠落をそれぞれ確認する。
- loading、empty、error、loadedの各状態を確認する。
- filter/viewのURL復元、direct link、戻る・進むを確認する。
- pollingが5秒以上で、非表示時に停止し、再表示で再開することを確認する。
- pollingとmanual reloadが競合してもrequestが重複適用されないことを確認する。
- keyboardだけでview変更、filter、reload、詳細移動ができることを確認する。
- focus順、accessible name、live region、色以外の状態表現を確認する。
- Kanban、Timeline、Listが同じDB内容を一貫して表示することを確認する。
- clientがmutation methodを呼ばず、serverにもmutation APIが存在しないことを確認する。
- CSP、`X-Content-Type-Options`、`Referrer-Policy`下で正常に動作することを確認する。
- 外部network依存がなく、Go単一バイナリにassetが埋め込まれることを確認する。
