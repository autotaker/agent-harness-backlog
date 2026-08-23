# CSSコーディングガイドライン

## 1. 目的と適用範囲

- 本ガイドラインは、Agent Backlogの埋め込みWeb UIで使うCSSに適用する。
- v1のWeb UIはKanban、Timeline、List、詳細画面を提供する読み取り専用UIである。
- CSSはGoの単一バイナリへ埋め込み、ビルド時・実行時とも外部CDNへ依存させない。
- 見た目より、情報の判別、キーボード操作、拡大表示、機械可読なHTML構造の維持を優先する。
- CSSでドメイン状態や表示内容を生成せず、HTMLに存在する意味を補助するために使う。
- priority、label、期限、手動sortなど、v1にない概念を見た目だけで追加しない。

## 2. ファイル構成と記述順

- v1では、依存のない通常のCSSを`web/static`配下へ置き、`embed`対象にする。
- CSS preprocessor、CSS-in-JS、外部reset CSSは、設計判断なしに導入しない。
- 小規模な間は、次の順序で一つのentry CSSへまとめる。
  1. custom properties
  2. 最小限のresetと文書既定値
  3. layout primitive
  4. component
  5. view固有ルール
  6. utility
  7. media query
- ファイルを分割する場合も、読み込み順への暗黙の依存を作らない。
- selectorは同じcomponentの近くへまとめ、同一selectorを離れた場所で何度も上書きしない。

## 3. 命名

- class selectorを基本とし、ID selectorで見た目を指定しない。
- class名は英小文字のkebab-caseとする。
- componentは`.backlog-card`、`.status-badge`のように役割を表す名にする。
- component内部は`.backlog-card__title`のように`__`で関係を表してよい。
- modifierは`.status-badge--done`のように`--`で表し、単独で使わない。
- JavaScript hookを兼用せず、必要なら`data-*`属性をDOM参照用として分離する。
- 見た目だけの名前（`.red-text`、`.left-box`、`.big`）を使わない。
- DOM階層を写した長い名前や`.page main section ul li`のような構造依存selectorを避ける。
- statusやavailabilityは、API・HTMLと同じ語彙を使い、独自の別名を作らない。

```css
.backlog-card {}
.backlog-card__title {}
.status-badge--in-progress {}
[data-availability="blocked"] {}
```

## 4. Selectorと詳細度

- selectorは原則として単一class、またはcomponent classとmodifierの組み合わせにする。
- element selectorは文書既定値、class配下のsemantic element、reset用途に限定する。
- `!important`は原則使わない。
- inline styleを使わず、スタイルは埋め込み対象のCSSへ集約する。
- `style`属性へAPI値やユーザー入力を埋め込まない。
- `nth-child`をドメイン状態や並び順の表現に使わない。
- 詳細度競争が起きた場合はselectorを強めず、component境界や記述順を見直す。

## 5. CSS custom properties

- 色、spacing、font size、line height、radius、shadow、focus ringはcustom propertiesで管理する。
- primitive tokenとsemantic tokenを分け、componentはsemantic tokenを参照する。
- token名は`--color-neutral-900`、`--color-text`、`--space-3`のように階層を明確にする。
- 生の色値をcomponentへ繰り返し直接記述しない。
- status色は一箇所で定義し、Kanban、Timeline、List、詳細画面で共有する。
- JavaScriptで任意のCSS文字列を組み立てず、許可済みclassまたは`data-*`値を切り替える。

```css
:root {
  --color-text: #172033;
  --color-surface: #ffffff;
  --color-border: #c8d0dc;
  --color-focus: #155eef;
  --space-1: 0.25rem;
  --space-2: 0.5rem;
  --space-3: 0.75rem;
  --space-4: 1rem;
  --radius-sm: 0.25rem;
  --focus-ring: 0 0 0 0.1875rem rgb(21 94 239 / 35%);
}
```

## 6. 色とテーマ

- 通常テキストは背景とのコントラスト比4.5:1以上を目安にする。
- 大きな文字、境界、focus indicator、意味を持つアイコンは3:1以上を目安にする。
- 補助テキストを薄くしすぎず、情報の重要度を不十分なコントラストで表現しない。
- 色だけでstatus、availability、error、選択状態を伝えない。
- status badgeには読めるテキストを含め、CSSの`content`だけでラベルを生成しない。
- dark themeを追加する場合はsemantic tokenを上書きし、componentごとの色を個別反転しない。

## 7. Typographyとテキスト

- system font stackを使い、外部fontを読み込まない。
- 基本文字サイズは`1rem`を基準にし、`px`で固定しない。
- line heightは本文でおおむね1.5以上を確保する。
- 長いtitle、actor、URL相当文字列でlayoutが壊れないよう`overflow-wrap: anywhere`を使う。
- commentの改行保持はescape済みテキストへ`white-space: pre-wrap`を指定して実現する。
- 省略記号で内容を隠す場合は、同じ内容へ到達できる詳細画面などの経路を保証する。
- status名やBacklog IDを疑似要素だけに置かない。

## 8. Spacingとサイズ

- spacingは4px相当を基礎にした一貫したscaleをcustom propertiesで管理する。
- component内余白とcomponent間余白を区別し、場当たり的なmarginを増やさない。
- `margin-block`、`padding-inline`など論理プロパティを優先する。
- viewport幅に依存する固定heightを主要contentへ指定しない。
- input、button、linkなど主要な操作対象は、可能な範囲で44 CSS px程度の操作領域を確保する。
- border幅やfocus ringを含めてもlayoutがずれないよう`box-sizing: border-box`を基本とする。

## 9. Layout

- 主要layoutにはFlexboxまたはGridを使い、absolute positioningへ依存しない。
- containerは`max-inline-size`と可変paddingを組み合わせ、広すぎる本文行を防ぐ。
- Grid列には必要に応じて`minmax(0, 1fr)`を使い、長文によるoverflowを防ぐ。
- Flex itemの縮小が必要な箇所では`min-inline-size: 0`を明示する。
- absolute positioningはbadge、decorative iconなど局所的な重なりに限定する。
- DOM順と視覚順を一致させ、CSSの`order`で意味のある読み順を変更しない。

## 10. Responsive design

- mobile-firstで基本ruleを書き、広い画面向けに`min-width` media queryを追加する。
- breakpointは特定端末名ではなく、contentが崩れる幅を基準に決める。
- 最低320px程度のviewportで主要情報と操作へ到達できるようにする。
- browser zoom 200%でも、情報欠落、重なり、二方向scrollを起こさないことを目標とする。
- 狭い画面でfilterを折り返しても、labelとcontrolの対応を維持する。
- Kanban列は意味を保ったまま縦積みまたは横scrollにし、列自体を黙って非表示にしない。
- 横scrollを使う場合は対象containerへ限定し、page全体を横scrollさせない。
- Listのtableは列見出しとの対応を壊す安易なblock化を避け、scroll containerを基本とする。
- 小画面で情報を省略する場合も、Backlog ID、title、status、availabilityは維持する。

## 11. View別の方針

### Kanban

- `open`、`in_progress`、`done`、`cancelled`の4列を一貫した順序で表現する。
- actionableとblockedはOpen内のavailabilityとして表現し、lifecycle列を増やさない。
- priorityや手動sortを示唆する色、番号、drag handleを追加しない。
- drag-and-drop可能に見えるcursorやshadowを使わない。

### Timeline

- eventの時系列はDOM順でも成立させ、線やdotが消えても読めるようにする。
- 日付group、時刻、actor、event typeの視覚階層をspacingと文字weightでも示す。
- comment本文は改行を保持し、containerからはみ出さないようにする。

### Listと詳細

- table headerを視認可能にし、rowのhoverだけで現在位置を伝えない。
- 数値、version、日時は比較しやすいalignmentを選び、意味なく中央揃えにしない。
- raw event payloadは等幅font、改行、overflowを制御し、page全体を壊さない。
- dependencyとreverse dependencyは色だけで方向を区別しない。

## 12. Statusとavailability

- 永続statusは`open`、`in_progress`、`done`、`cancelled`の4種類だけとする。
- `actionable`と`blocked`はdependencyから導出されるavailabilityとして別軸で表現する。
- `.status-badge--blocked`のようにblockedを永続statusと誤認させる命名は避ける。
- 各badgeは背景色、文字色、border、テキストの組み合わせで識別可能にする。
- `cancelled`をdisabled controlと同じ見た目にせず、読める履歴情報として表示する。
- `done`と`cancelled`を同じ色だけで区別しない。
- blockedには可能なら未充足dependency数をテキストでも表示する。
- unknown値を受けた場合は既知statusへ見せかけず、中立的なfallback表示にする。
- status表現は全viewで同じsemantic tokenとcomponentを再利用する。

## 13. Interaction、hover、focus

- hoverだけで情報や操作を公開しない。
- link、button、form controlには`:focus-visible`で明瞭なfocus indicatorを付ける。
- `outline: none`や`outline: 0`を、代替indicatorなしで指定しない。
- focus ringは背景と3:1以上の差を確保し、2px以上の輪郭または同等の視認性を持たせる。
- mouse hover、keyboard focus、現在選択中のviewをそれぞれ区別する。
- 非interactive要素へ`cursor: pointer`を指定しない。
- v1の読み取り専用UIに、編集可能に見えるcontrolやdisabled mutation buttonを置かない。

```css
:where(a, button, select, input):focus-visible {
  outline: 0.125rem solid var(--color-focus);
  outline-offset: 0.125rem;
  box-shadow: var(--focus-ring);
}
```

## 14. Loading、empty、error状態

- loading、empty、error、loadedを見た目でも明確に区別する。
- loading中に既存contentを不用意に点滅させず、layout shiftを抑える。
- spinnerだけでloadingを伝えず、HTML側に状態テキストを用意する。
- empty stateはerrorの色を使わず、「該当なし」と「取得失敗」を区別する。
- errorは色に加えて見出しまたは説明文で示し、再読込手段を識別可能にする。
- skeleton UIを使う場合は実データと誤認させず、reduced motionへ対応する。

## 15. Motion

- motionは状態変化の理解を助ける短いtransitionに限定する。
- 常時animation、背景animation、不要なparallaxを追加しない。
- transformで読み順やfocus位置を分かりにくくしない。
- loading animationは停止不能な長時間motionを避ける。
- `prefers-reduced-motion: reduce`を尊重し、非必須animationとsmooth scrollを停止する。

```css
@media (prefers-reduced-motion: reduce) {
  *,
  *::before,
  *::after {
    scroll-behavior: auto;
    animation-duration: 0.01ms;
    animation-iteration-count: 1;
    transition-duration: 0.01ms;
  }
}
```

## 16. Securityと外部依存

- 外部font、外部stylesheet、remote image、CSS内の外部URLを使わない。
- `data:` URLやbase64 assetの追加は、容量とCSPへの影響を確認する。
- ユーザー入力をclass名、custom property値、`url()`、`content`へ直接埋め込まない。
- CSSでユーザー入力を隠してsecurity対策とせず、HTML escapeとCSPを維持する。
- inline styleを前提にせず、CSPでinline styleを許可する変更を安易に行わない。
- status iconなどは埋め込みassetまたはCSS装飾を使い、外部network requestを発生させない。

## 17. 保守性と禁止事項

- 同じcomponentをviewごとに複製せず、共通classとsemantic tokenを再利用する。
- 一度しか使わない値まで無差別にtoken化せず、意味と再利用性がある値を抽出する。
- browser既定のsemanticな挙動を、見た目の統一だけを理由に壊さない。
- 固定座標、magic number、負marginで構造上の問題を隠さない。
- `float`を主要layoutへ使わない。
- `100vw`によるscrollbar幅込みのoverflowに注意し、通常containerでは`100%`を優先する。
- `overflow: hidden`でfocus ringや長文を切り捨てない。
- statusごとに別componentを作らず、modifierまたは`data-*`属性で差分を表す。
- 未使用rule、古いvendor prefix、到達不能なmedia queryを残さない。
- CSS変更に伴ってHTMLの意味やAPI契約を変える必要が出た場合は、対応する設計を先に確認する。

## 18. レビューと検証

- 変更後は対象pageをKanban、Timeline、List、詳細の各viewで確認する。
- 320px程度、標準desktop幅、広い画面でoverflowと情報欠落を確認する。
- browser zoom 200%と文字サイズ拡大で、重なりや操作不能がないことを確認する。
- keyboardだけで全interactive要素へ移動し、focus indicatorと順序を確認する。
- mouseなし、hoverなしの環境でも情報へ到達できることを確認する。
- `open`、`in_progress`、`done`、`cancelled`、`actionable`、`blocked`を並べて判別性を確認する。
- 色覚差を想定し、grayscaleでもstatusとavailabilityをテキストで判別できることを確認する。
- 通常文、補助文、badge、border、focus ringのcontrastを検証する。
- loading、empty、error、長いtitle、長いactor、改行を含むcomment、未知statusを確認する。
- `prefers-reduced-motion`有効時に非必須motionが停止することを確認する。
- page全体ではなく、必要なtableやKanban containerだけが横scrollすることを確認する。
- DevToolsのnetwork panelで、外部CDN、font、imageへのrequestがないことを確認する。
- JavaScript無効・失敗時も、server-rendered shellと利用可能な基本情報が読めることを確認する。
- HTMLのescape、CSP、読み取り専用APIはCSSだけでは保証できないため、関連テストも併せて確認する。
- formatterやvalidatorを導入する場合は、設定をrepositoryで共有し、個人環境だけの自動修正へ依存しない。
