# `BL-88` 独立検証

日付: 2026-08-31
検証者: `qa`
エピック: `EP-15`
バックログ: `BL-88`
再検証時の統合`HEAD`: `1c34b6c0901a8366edc117a19657a119afd7d08f`

## 判定

状態: **合格**

タスク単位のコミット証跡は、構築済みバイナリを使う独立した破棄可能な`Git`・`SQLite`実行器で合格した。`BL-90`で修正された`JSON`モードのエラー出力不具合も再検証に合格した。今回の検証は安定実行者`qa`を再利用し、実装所有者`dev-1`は再利用していない。

最終再検証後、承認済みのライフサイクルを通じて`BL-88`を完了した。

```text
./bin/backlog --actor qa --json evidence add BL-88 --commit 1c34b6c0901a8366edc117a19657a119afd7d08f
exit=0; completion_evidence_recorded sequence=13
./bin/backlog --actor qa --json complete BL-88
exit=0; status=done; status_changed sequence=14
```

記録したコミットは現在の`HEAD`であり、この作業周期の開始`start_head`の厳密な子孫である。`QA`の`Git`コミットは作成していない。

## 契約確認

採用済みの[ADR-016](../../docs/adr/016-task-commit-evidence.md)と[タスク単位のコミット証跡設計](../../docs/design/14-task-commit-evidence.md)を受入れの根拠とした。`JSON`エラー出力の確認には、一般的なエラー契約である[CLI仕様](../../docs/design/06-cli-spec.md)第13節も使った。実装計画とリポジトリの試験・ガイドライン索引も事前に確認した。

## 再現可能な実行器

`QA`が所有する実行器は[`verify_task_commit_evidence.sh`](verify_task_commit_evidence.sh)である。`/private/tmp`以下に破棄可能なリポジトリとデータベースを作り、未知イベントを一件注入する破棄可能な`doctor`用フィクスチャを除き、すべての更新を`./bin/backlog`で行う。主作業木ではコミットを作成しない。

コマンド:

```text
bash qa/stage9/verify_task_commit_evidence.sh
```

最終実行結果:

```text
exit=0
JSON_ERROR_OUTPUT=PASS
SHARED_WORKTREE_RULES=PASS explicit-path-staging-only
JSON_ERROR_CONTRACT_DEFECT=0
PASS BL-88 independent evidence contract runner
```

最終の破棄可能な実行は`/private/tmp/agent-harness-bl88.Btyi1L`を起点にした。

## 受入れ範囲

| 対象 | 結果 | 証拠 |
| --- | --- | --- |
| 複数コミットのコミット証跡、最小の一覧項目、`Git`なしの一覧 | `PASS` | `tracked-one`。`PATH=`でも一覧が同一 |
| `none`経路と許可理由 | `PASS` | `none-qa`、`none-read-only`。両方を完了 |
| 周期ごとの一つの`start_head` | `PASS` | `reopen`・`start`周期で新しい`HEAD`を記録。現周期の一覧は旧証跡を再利用しない |
| 完全ハッシュ、オブジェクト、厳密な子孫、現在`HEAD`からの到達可能性 | `PASS` | 短縮ハッシュ、欠落オブジェクト、開始値と同一、開始前、孤立コミットを変更なしで拒否 |
| マージコミット | `PASS` | 第一親を持つマージコミットを記録して完了 |
| 追記専用の置換 | `PASS` | 置換後も有効一覧、`--all`、完了済み置換が旧イベントを保持 |
| 一つのコミットを複数バックログへ関連付け | `PASS` | 同じコミットを2項目へ記録し、両方を完了 |
| 完了拒否 | `PASS` | 現周期の証跡なし、`none`と`commit`の混在、汚れた・移動した`none`、到達不能な記録済みコミットを拒否し、状態を不変に保持 |
| `none`のクリーンな作業木と`HEAD == start_head` | `PASS` | クリーンな`qa`・読み取り専用経路、汚れた作業木と移動した`HEAD`の拒否 |
| `--file`と`--resolve-git`の不存在 | `PASS` | ヘルプから除外し、コマンド引数を入力エラーとして拒否 |
| 警告動作と経路集合 | `PASS` | `JSON`・表形式・`--quiet`、ステージ済み・未ステージ・削除・改名・未追跡を確認。警告は永続化しない |
| `Git`実行失敗 | `PASS` | `PATH=`で`start`・`add`・`complete`を終了値6とし、状態を保持 |
| ロールバック、版、連番 | `PASS` | 失敗した更新で状態を保持し、成功イベントの連番を連続させ、最大連番とバックログ版を一致 |
| 未知イベントと`doctor` | `PASS` | 生イベントの読み取りを維持し、`evidence list`は未知イベントを無視し、`doctor`は終了値8・`unknown`を返す |
| 共有作業木のステージ規則 | `PASS` | 実行器は明示した経路だけを`git add -- <paths>`し、作業木全体をステージしない |

## `JSON`エラーの再検証

`BL-90`（`JSON`モードで`JSON`エラーオブジェクトを出力）は完了している。修正済みバイナリに対し、以前の入力・ハッシュエラーを`QA`が独立して再現した。

```text
./bin/backlog --db <fixture-db> --actor qa --json evidence add BL-8 --commit <7-character-prefix>
exit=2
stdout: empty
stderr: {"error":{"code":2,"message":"invalid input: commit must be a complete commit hash"}}
```

これは、標準出力を空に保ちながら、標準エラー出力へ一つの`JSON`エラーオブジェクトを出す条件を満たす。`doctor`の終了値8は結果出力の例外であり、同じ実行器で合格した。

## その他の検証コマンド

本番ファイルを変更せず、再検証時のソースで次を実行した。

```text
make fmt-check                         PASS
GOCACHE=/private/tmp/agent-harness-bl88-gocache.UgN8Zb make vet
                                         PASS (sandbox stat-cache warning)
GOCACHE=/private/tmp/agent-harness-bl88-gocache.UgN8Zb make test
                                         PASS (all packages, including qa/stage9)
```

サンドボックスでは既定の`Go`ビルドキャッシュへ書き込めなかったため、`/private/tmp`以下の作業専用キャッシュを使った。

## 範囲と完全性

`QA`が追加したのは`qa/stage9/`以下の次の2ファイルだけである。

- `qa/stage9/verify_task_commit_evidence.sh`
- `qa/stage9/BL-88-VERIFICATION.md`

既存の`qa/stage9/REPORT.md`と`qa/stage9/seed_fixture.go`は変更していない。`internal/`、`cmd/`、`migrations/`、`tests/`、`docs/`、`.agents/`、`.codex/`、`bin/`以下は変更していない。`Git`コミットは作成していない。バックログのライフサイクル、コメント、不具合起票は`./bin/backlog`だけで行った。
