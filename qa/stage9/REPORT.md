# `BL-40` 品質保証報告

判定: `BL-47` 修正後の再検証は合格。初回の `BL-40` 実行では、永続化された不正イベントがタイムラインの読み取りを中断したが、修正版の `CLI` は既知・未知・不正なイベントの外枠を保持し、必要なブラウザー確認がすべて成功した。記録された本番修正項目は `BL-47` であり、完了済みである。

## 範囲と試験用データ

`qa/stage9/seed_fixture.go` は、明示的な `--db` パスを指定した場合だけ新しい `SQLite` データベースを作る。エピックとバックログの通常行は公開 `CLI` で作成する。分離したイベントモードとして `unknown`、`invalid`、`all` を持つ。

```text
go run ./qa/stage9 --db /tmp/<new-directory>/backlog.db --event-state unknown|invalid|all
```

各モードの生成結果は次のとおりである。

| モード | エピック数 | `Done` バックログ数 | `EP-1` 関連バックログ数 | イベント数 | 追加行 |
| --- | ---: | ---: | ---: | ---: | --- |
| `all` | `13` | `45` | `45` | `143` | `fixture_unknown_event:v1`、`status_changed:v99`、`status_changed:v1` |
| `unknown` | `13` | `45` | `45` | `142` | `fixture_unknown_event:v99`、`status_changed:v99` |
| `invalid` | `13` | `45` | `45` | `141` | `status_changed:v1`、`{"from":"open","to":"not-a-status"}` |

`invalid` の追加イベントは、既知の `status_changed:v1` のペイロードであり、`to` に許可されていない値を持つ。試験用データの作成には標準の `.backlog/backlog.db` を使っていない。

## ブラウザーによる証跡

アプリ内ブラウザーでページを開き、リンクとページ移動をクリックして確認した。URLを直接開くだけの確認にはしていない。

| 確認対象 | 結果 |
| --- | --- |
| `Done` のページ分割 | `45` 件が最初の `40` 件と次の `5` 件に分かれた。`Next` をクリックして次ページを表示し、戻る操作も確認した。`1280` 幅で横方向のはみ出しはなかった。 |
| `/epics` のページ分割 | `13` 件が `12` 件と `1` 件に分かれた。`Next` と戻る操作を確認した。 |
| `EP-1` の関連タスク | `12` 件を超える関連タスクのリンクと `View all tasks` を確認した。全タスク一覧は `45` 行で、表は `5` 列だった。 |
| `unknown` のタイムライン | `Rich` で `100` 枚を表示し、未知状態を `2` 件確認した。各カードに未対応理由と生のペイロードの通知があり、次ページの `42` 件も確認した。`JSON` では `100` 個の二スペース整形ブロックを表示し、`json-key`、`json-string`、`json-number`、`json-null`、`json-punctuation` の各クラスを確認した。 |
| `invalid` のタイムライン | `BL-47` 後の `Rich` は `100` 枚で、既知 `99` 件と不正 `1` 件を含み、警告画面にはならなかった。次ページは既知 `41` 件を表示した。 |
| `all` のタイムライン | 新しい試験用データで既知 `97` 件、未知 `2` 件、不正 `1` 件を表示し、読み取り失敗にならないことを確認した。 |
| 不正イベントの安全な表示 | 不正カードの理由は `The known event payload is invalid.`、生のペイロードの通知は `Raw payload shown because the known event payload is invalid.` だった。カードの生の `JSON` は次のとおりだった。 |

```json
{
  "from": "open",
  "to": "not-a-status"
}
```

未知イベントでは、理由 `This event type or payload version is not supported.` と通知 `Raw payload shown because this event type or payload version is not supported.` を確認した。既知イベントの表示を維持したまま、未知・不正の分類と生の `JSON` を分離して表示している。

詳細画面 `/backlogs/1` では、文字列 `&lt;script&gt;alert("qa")&lt;/script&gt;` を文字どおり安全に表示し、HTML風の説明も安全に扱った。新しい `all` データベースの詳細画面では `Rich` のイベントカード `6` 枚（未知 `2` 件、不正 `1` 件を含む）を確認し、`JSON` の固定トークンクラスも再確認した。

## `BL-38` の再確認

前回の `BL-40` で合格した項目と `BL-47` 修正後の差分を照合し、新しい `unknown` および `all` データベースで再確認した。

- `1280x720`、`390x844`、`320x844` で表示を確認した。
- `390` 幅ではページの表示領域幅とスクロール領域幅がともに `375`、グリッド幅が `359` で一列になった。
- `320` 幅ではページの表示領域幅とスクロール領域幅がともに `305`、グリッド幅が `289` で一列になった。列は縦に積み重なり、操作対象が画面外へ出なかった。
- `320` 幅の `/epics` は `12` 枚のカードと次ページへのリンクを表示し、横方向のはみ出しがなかった。
- タイムスタンプは `Pacific/Guam` のローカル環境で `GMT+10` として表示され、`UTC` の `datetime` 値も保持した。
- 外部の画像、スクリプト、スタイルシートを読み込まず、画面は読み取り専用だった。
- ブラウザーの警告・エラーログはなく、クリックを含む対話操作が成功した。

前回からの差分は、不正な永続イベントを含むタイムラインが読み取り不能にならず、既知イベントの表示、理由、生の `JSON` を保った点だけである。ページ分割、レスポンシブ表示、`Rich`／`JSON`、読み取り専用、エスケープの合格結果に差分はなかった。

## `BL-47` 修正後の再検証

次の新しい一時データベースを使い、修正版の `CLI`／`serve` をループバックで起動した。

```text
/tmp/agent-harness-stage9-rerun.u5GKWa/backlog.db        invalid, 141 events, port 4792
/tmp/agent-harness-stage9-rerun-unknown.Lg5a40/backlog.db unknown, 142 events, port 4793
/tmp/agent-harness-stage9-rerun-all.aD5YWI/backlog.db     all, 143 events, port 4794
```

`invalid` では、`127.0.0.1:4792` のタイムラインが `100` 枚を返し、`Data unavailable` の通知がなく、既知 `99` 件と不正 `1` 件を表示した。不正な `status_changed` の `v1` イベントは、イベント識別子、連番、実行者、時刻、種別、版、理由、生の `JSON` を保持した。`Next` のクリック後は既知 `41` 件を表示した。

`unknown` では `127.0.0.1:4793` で `100` 枚、未知状態 `2` 件、生のペイロード通知、次ページへのリンクを確認した。`all` では `127.0.0.1:4794` で既知 `97` 件、未知 `2` 件、不正 `1` 件を確認した。

修正はイベントの外枠と生のペイロードを保持し、表示時に分類する。既知イベントの挿入時に行う厳密な検証は維持されている。

## 過去の不具合証跡と追跡項目

初回の不合格は、`internal/store/sqlite/events.go:118-143` が `v1` ペイロード検証エラーを読み取り時の走査エラーとして返していたことが原因だった。`internal/cli/web_adapter.go:159-175` はそのエラーを `toWebEvent` と `web.PresentEvent` の前に伝播させていた。一方、`internal/web/view.go:995-1003` には未知・不正状態の表示処理がすでに存在していた。

品質保証担当が `BL-47` を起票し、統括役が選択して `dev-1` に割り当てた。`BL-47` はストア側の読み取り拒否を除き、異常な永続イベント三種と正常イベントの可視性を固定する集中的なストア試験を追加して完了した。品質保証担当は本番コードを変更していない。

## 検証コマンド

次のコマンドは、分離したキャッシュとオフライン設定で実行し、すべて成功した。

```text
GOCACHE=/tmp/agent-harness-stage9-go-cache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly go test ./qa/stage9
GOCACHE=/tmp/agent-harness-stage9-go-cache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly go vet ./qa/stage9
make fmt-check
make vet
make test
```

品質保証担当が変更した成果物は `qa/stage9/REPORT.md` と `qa/stage9/seed_fixture.go` である。今回の用語正規化では `REPORT.md` だけを編集し、`seed_fixture.go` は保持した。対等担当者の変更は次のとおり保持した。

- `docs/impl-plan/06-operations.md`
- `docs/impl-plan/07-distribution.md`
- `docs/impl-plan/README.md`
- `internal/store/sqlite/events.go`
- `internal/store/sqlite/events_test.go`

標準の `.backlog/backlog.db` に試験用データを書き込んでいない。バックログのライフサイクルとコメントだけは、許可された `./bin/backlog` 経由で記録した。
