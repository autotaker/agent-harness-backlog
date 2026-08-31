# `BL-97` 独立受入れ・段階10品質報告

## 判定

独立受入れの判定は`PASS`。指定されたローカルのリリースゲート、既存`Stage 6`・`Stage 7`・`Stage 8`・`Stage 9`の関連証跡、ウェブの境界検査を完了した。`BL-97`は統括役のレビューと証拠記録が終わるまで`in_progress`のまま保持する。

## 対象と独立性

- エピック: `EP-17` 次期リリース品質の確立
- バックログ: `BL-97` 独立受入れと次期リリースゲートを検証する
- 実行者: 安定`qa`
- 開始時の`HEAD`: `885ae1cdb47c409ba4c1fe4cc8e25178f00d64a5`
- 完了済み依存: `BL-92`、`BL-93`、`BL-94`、`BL-95`、`BL-96`

開始時の作業木はクリーンで、開始時と本報告書作成前の`HEAD`は同じだった。本受入れでは本番コード、実装担当のテスト、`internal/`、`cmd/`、`docs/`、`e2e/`、設定、マイグレーションを変更していない。コミットは作成していない。

## 実行したゲート

次のコマンドは、指定された専用ローカルキャッシュを使ったものを含め、実行したコマンドと終了結果を記録する。

```text
npm ci
PASS (exit 0; added 165 packages in 955ms)

npm run lint:docs
PASS (exit 0; QA Markdownを含む診断0件)

git diff --check
PASS (exit 0)

GOCACHE=/private/tmp/agent-harness-bl97-gocache GOLANGCI_LINT_CACHE=/private/tmp/agent-harness-bl97-lint-cache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly make check
PASS (exit 0; Go検査、Goテスト、race、docs test、build testを含む)

GOCACHE=/private/tmp/agent-harness-bl97-gocache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly make build
PASS (exit 0)

GOCACHE=/private/tmp/agent-harness-bl97-gocache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly make test-race
PASS (exit 0; 全Goパッケージ)

GOCACHE=/private/tmp/agent-harness-bl97-gocache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly go test ./internal/cli -run '^TestCLIIntegrationBasicFlow$' -count=1
PASS (exit 0; TestCLIIntegrationBasicFlow)
```

`make check`は全工程を完了し、`test:docs`の9件と`test-build`の8件も成功した。個別の`make build`と`make test-race`も再実行して成功を確認した。

## Markdown静的検査と既存証跡

最初の`npm run lint:docs`は既存の品質保証報告書3件に対する2,921件の診断で失敗した。診断の対象は`qa/stage7/REPORT.md`、`qa/stage8/REPORT.md`、`qa/stage9/BL-88-VERIFICATION.md`だけだった。証拠の意味、識別子、ハッシュ、URL、コマンド、結果を保持したまま、日本語Markdownの表記だけを正規化した。

正規化後の初回`git diff --check`では、`qa/stage9/BL-88-VERIFICATION.md`の既存証跡周辺に残った行末空白を検出した。行末空白だけを除去して再実行し、`git diff --check`と`npm run lint:docs`の両方を`PASS`にした。変更は許可された品質保証報告書3件だけであり、`qa/stage9/REPORT.md`、`qa/stage9/seed_fixture.go`、`qa/stage9/verify_task_commit_evidence.sh`は変更していない。

## 基本フロー、診断、既存段階検証

基本フローを、実装テストを変更せず、次のテスト単体で再実行した。

```text
GOCACHE=/private/tmp/agent-harness-bl97-gocache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly go test ./internal/cli -run '^TestCLIIntegrationBasicFlow$' -count=1
ok github.com/autotaker/agent-harness-backlog/internal/cli 8.585s
```

診断は公開CLIで作成した一時データベースに対して、表形式だけでなく`JSON`出力も確認した。

```text
./bin/backlog --db "$db_path" init
./bin/backlog --db "$db_path" --actor qa epic create --title "BL-97 doctor fixture"
./bin/backlog --db "$db_path" --format json doctor
```

診断の結果は`status=pass`で、次の10項目がすべて`pass`だった。

```text
sqlite_integrity, foreign_keys, migrations, backlog_versions,
event_sequences, backlog_state, dependency_self, dependency_epics,
dependency_cycles, event_payloads
```

診断の一時データベースは`mktemp`で作成し、正確な作成先だけを`trap`で削除した。後片付け確認は`TEMP_FIXTURE_CLEANUP=PASS`だった。最初の確認ラッパーは`trap`実行前に残存確認を行ったため終了値1になったが、診断自体のJSON結果は`pass`であり、後片付け順序を修正した同一検査は終了値0で成功した。

既存の品質保証ハーネスの再検証結果は次のとおりである。

```text
GOCACHE=/private/tmp/agent-harness-bl97-gocache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly go run ./qa/stage6
PASS (exit 0; SUMMARY checks=98 failures=0)

GOCACHE=/private/tmp/agent-harness-bl97-gocache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly go test ./qa/stage6 ./qa/stage9
PASS (exit 0; no test files)

GOCACHE=/private/tmp/agent-harness-bl97-gocache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly go vet ./qa/stage6 ./qa/stage9
PASS (exit 0)

bash qa/stage9/verify_task_commit_evidence.sh
PASS (exit 0; JSON_ERROR_OUTPUT=PASS、SHARED_WORKTREE_RULES=PASS explicit-path-staging-only、JSON_ERROR_CONTRACT_DEFECT=0)

GOCACHE=/private/tmp/agent-harness-bl97-gocache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly node --test tools/build-tests/release-artifacts.test.js
PASS (exit 0; 4 tests passed, 0 failed)
```

`qa/stage6/REPORT.md`、`qa/stage7/REPORT.md`、`qa/stage8/REPORT.md`、`qa/stage9/REPORT.md`、`qa/stage9/BL-88-VERIFICATION.md`を読み、既存の受入れ条件と今回の結果を照合した。段階7のリリース行列・成果物契約はローカルの`release-artifacts.test.js`で再確認した。既存の外部サービス、配布用リポジトリ、追加パッケージ形式の証拠については報告書の記録を再利用し、今回新たな外部サービス、配布用リポジトリ、追加パッケージ形式への操作、プッシュ、マージ、`workflow_dispatch`は行っていない。

## ループバック、読み取り専用、スクリプト注入、ブラウザー通信境界

次の既存ウェブテストを、受入れ対象を明示して再実行した。

```text
GOCACHE=/private/tmp/agent-harness-bl97-gocache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly go test ./internal/web -run '^(TestValidateLoopbackAddress|TestServerRoutesAndSecurityHeaders|TestServerDoesNotExposeAPIRoutes|TestServerEscapesUntrustedHTML|TestServerRejectsMutationMethods|TestServerStaticAssetsAreEmbeddedAndLocal|TestServerHeadDoesNotWriteBody|TestReloadUsesGETLinksWithoutAPIRefresh)$' -count=1
PASS (exit 0)
```

確認した境界は次のとおりである。

-- `TestValidateLoopbackAddress`は`127.0.0.1`形式、`::1`形式、ポート自動割当のループバックを確認し、ブラウザー受入れ用サーバーも`127.0.0.1`だけで起動した。
- `TestServerRejectsMutationMethods`と基本フローは`POST`、`PUT`、`PATCH`、`DELETE`を`405`とし、`Allow: GET, HEAD`を返すことを確認した。ブラウザー受入れのフォームは`GET`かつ同一の接続元だけで、更新操作のコントロールは存在しなかった。
- `TestServerRoutesAndSecurityHeaders`、`TestServerDoesNotExposeAPIRoutes`、`TestServerStaticAssetsAreEmbeddedAndLocal`は、読み取り専用画面、API非公開、`Content-Security-Policy`、`X-Content-Type-Options: nosniff`、ローカル埋め込み資産を確認した。
- `TestServerEscapesUntrustedHTML`とブラウザー受入れの不正なスクリプト文字列試験は、題名とコメントをテキストとして表示し、スクリプトを実行しないことを確認した。ブラウザー上のスクリプト要素は`/static/app.js`だけだった。
- ブラウザー受入れのリクエスト監視は、期待する接続元以外または`GET`以外のリクエスト、対話ダイアログ、ページエラーを違反として記録する。二つの実行経路で違反は0件だった。

## ブラウザー受入れ

ブラウザー実行環境を先に明示導入した。

```text
npm exec playwright install chromium
PASS (exit 0)
```

その後、二つの実行経路を別のループバックポートで実行した。

```text
GOCACHE=/private/tmp/agent-harness-bl97-gocache GOLANGCI_LINT_CACHE=/private/tmp/agent-harness-bl97-lint-cache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly BACKLOG_E2E_PORT=14783 npm run test:e2e
PASS (exit 0; Running 5 tests using 1 worker、5 passed、temporary fixture cleaned up)

GOCACHE=/private/tmp/agent-harness-bl97-gocache GOLANGCI_LINT_CACHE=/private/tmp/agent-harness-bl97-lint-cache GOPROXY=off GOSUMDB=off GOFLAGS=-mod=readonly BACKLOG_E2E_PORT=14784 make test-e2e
PASS (exit 0; Running 5 tests using 1 worker、5 passed、temporary fixture cleaned up)
```

5件の内訳は、画面状態と表示切替、エピックの子リンクとページ制御、詳細画面の証跡とイベント形式、不正な題名・コメントの文字表示と読み取り専用、キーボードナビゲーションである。実行器は一時試験データ、データベース、サーバーを終了時に削除し、成功時に`test-results/`と`playwright-report/`も削除する。

## 残留物と作業範囲

次の確認で、リポジトリ内のテスト成果物、今回作成した既知の一時試験データ、ブラウザー試験用一時ディレクトリが残っていないことを確認した。

```text
REPO_TEST_ARTIFACTS=NONE
KNOWN_TEMP_FIXTURES=NONE
UNSCOPED_E2E_TEMP_DIRECTORIES=0
```

今回の品質保証成果物の変更は次の4ファイルだけである。

- `qa/stage10/REPORT.md`（本報告書）
- `qa/stage7/REPORT.md`（既存品質保証Markdownの静的検査向け正規化）
- `qa/stage8/REPORT.md`（既存品質保証Markdownの静的検査向け正規化）
- `qa/stage9/BL-88-VERIFICATION.md`（既存品質保証Markdownの静的検査向け正規化）

`make build`が生成した無追跡の`bin/backlog`はビルド実行に必要な無視対象成果物であり、品質保証成果物の変更には含めていない。ほかの範囲外ファイルに変更はない。実装不具合は再現されなかったため、新しいバックログ項目は起票していない。

## バックログ活動

- 現在の項目: `BL-97`、担当`qa`、状態`in_progress`。
- `qa`として再開確認と進捗コメントを記録した。直近の進捗イベントは、診断合格、ビルド系・基本フロー・段階6/9合格、ブラウザー実行環境とブラウザー受入れが残作業であること、障害がないことを記録している。
- `BL-97`の`start`、`complete`、`release`、`cancel`は今回追加していない。統括役のレビュー前に状態を完了へ進めていない。
- 不具合用の新規バックログ項目、エピック、依存関係は作成していない。

## リスクと質問

- 非エスカレーションの一部コマンドでは、サンドボックスがGoの既定保存領域への書き込みまたはループバック待受けを拒否した。専用保存領域とローカル限定エスカレーションで同じ検査を再実行し、`make check`、ブラウザー受入れ、境界テストはすべて成功した。これは実装不具合を示すものではない。
- 段階7・段階8のホステッドサービスや配布用リポジトリの新規操作は、今回の「外部サービス操作を行わない」という範囲により実施していない。既存の独立証拠とローカルのリリース成果物契約検査を使用した。
- 追加の質問はない。

## 推奨する次の行動

統括役は本報告書、4ファイルの差分、コマンド結果、`BL-97`の進捗履歴をレビューし、受入れ証拠をバックログへ記録する。そのレビューが完了するまで`BL-97`は`in_progress`として保持する。
