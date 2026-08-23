---
name: agent-backlog-workflow
description: "Coordinate repository work through ./bin/backlog, including bounded root fast-path changes, mandatory role dispatch, root prioritization, peer self-filing, lifecycle updates, and integration gates."
---

# Agent Backlog 作業手順

リポジトリの `./bin/backlog` を、統括役、技術責任者、開発担当、品質保証担当が共有する作業管理システムとして使う。更新操作は CLI に限定し、ウェブ画面と任意 SQL クエリー経路は読み取り専用に保つ。

## 連携契約

- 統括役は依頼を記録し、優先順位と最終判断を所有し、対等な担当者への割り当てと統合を調整する。
- 技術責任者、開発担当、品質保証担当は対等な成果物所有者である。記録済みの統括役短縮経路を除き、各役割は割り当てられた成果物を自ら変更して統括役へ報告し、対等な担当者へ指揮命令しない。
- 利用者が変更・構築作業に合意した後、統括役は、統括役短縮経路を使う場合を除き、役割所有の成果物を編集する前に、すべての作業を適切な役割へ振り分けて起動しなければならない。直接の依頼は合意とみなし、提示した範囲への承認も合意とみなす。統括役所有の項目を作ったことや、起動を遅らせていることだけでは、いずれの条件も満たさない。
- 対等な担当者は、引き継ぎだけに隠すべきでない独立作業を発見した場合、事前承認なしでエピックまたはバックログを作成できる。
- 自律起票したバックログは `open` かつ未割り当てのままにする。統括役が実行対象として選ぶまで開始しない。
- 統括役は、選別、割り当て、起動順によって優先順位を表す。Agent Backlog 第1版には優先順位項目がないため、依存関係を優先順位の代用にしてはならない。
- 統括役だけが優先順位を決めるという規則は、エージェント運用上の規則であり、現行 CLI の認可境界ではない。CLI は実行者の役割を認証しないため、技術的な強制を提案する場合は別の製品作業として記録する。
- 子エージェントは別のエージェントを起動しない。起動できるのは統括役だけであり、起動された所有者は自分の項目を自ら開始して完了する。
- 利用者が急ぎを明示していない限り、統括役は起動したエージェントを急かしたり、作業を中断させたりしない。長時間作業の通常の進捗確認とポーリングは約5分間隔を目安とし、変化がない状態で短い間隔の確認や催促を繰り返さない。利用者からの新しい入力、エージェントの完了・失敗・`needs_decision`・`blocked`、安全上の異常、または明示された締切がある場合だけ、必要な確認や介入を直ちに行う。
- 現在の識別子と、作成または更新したすべての識別子を引き継ぎへ含める。
- 成果物の書き込み範囲は、許可済みの制御領域操作を妨げない。エージェントは、この作業手順に必要な更新に限り、`./bin/backlog` を使って探索済みプロジェクトの `.backlog/backlog.db` と SQLite 管理の WAL・共有メモリーファイルを更新できる。これらを直接編集したり、この例外をソースファイルの変更権限として扱ったりしてはならない。

## 利用者合意後の振り分けと分割

変更・構築依頼では、実際に必要な成果物所有者ごとに作業を分ける。

| 所有者 | バックログの範囲 |
|---|---|
| 技術責任者 | アーキテクチャ、データ構造、アルゴリズム、境界、契約、設計書、ADR 草案、実装計画 |
| 開発担当 | 本番コード、開発者テスト、直接関係する利用者向け文書 |
| 品質保証担当 | 受け入れ・エンドツーエンドテスト、試験データ、品質文書、再現成果物、独立検証。本番コードは修正しない |
| 統括役 | 調整、優先順位、統合、最終承認、競合解決、限定的な保護対象変更、記録済みの統括役短縮経路作業 |

複数の役割に属する成果物を一つの統括役所有バックログへまとめない。所有者単位の成果物ごとに一項目を作り、受け入れ条件と明示的なパスを記載する。依存関係は本当の先行条件にだけ追加する。

役割所有の編集を起動する前に、統括役は次の確認点を観測可能にする。

1. 実行範囲への合意後に、エピックと所有者別バックログを記録する。
2. `git status` を確認し、各実行項目を割り当て、バックログの前提、実行者、成果物、許可パス、禁止パス、保護パスを示して所有者を起動する。
3. 所有者が自分の実行者名で項目を開始したことを確認する。その項目が未完了の間、統括役は同じ成果物を編集しない。

読み取り専用の回答、診断、状態報告、選別では起動を必要としない。保護パスの所有権は変わらない。

### 統括役短縮経路

統括役が局所的な単一所有者の変更を直接完了できるのは、次の条件をすべて満たす場合だけである。

- 正確な対象パスと正しい結果が既に明白であり、変更が広範でも生成処理でもない。
- 既存の受け入れ条件と、一つの限定的テストまたは同等の確認によって正しさを判定でき、新しい受け入れ設計を必要としない。
- 編集と限定的検証を合わせて、開始から終了まで5分以内で完了すると見積もられ、一人の成果物所有者だけで完結する。

次のいずれかを含む場合は、見積りにかかわらず不適格とする。アーキテクチャ、契約または公開 API、スキーマまたはマイグレーション、権限、エージェント構成、`AGENTS.md` や技能を含む運用規約、セキュリティ境界、並行処理、状態機械、ドメイン不変条件、複数所有者、広範または生成された編集、既存の限定的検証がない新しい挙動。局所的な誤字やリンクの修正、限定的テストで固定された明白な一行の非契約エラーメッセージ修正、実装済み挙動へ合わせる小さな `README.md` 修正は適格になり得る。公開 CLI 契約、データベースや状態の変更、権限変更、複数所有者にまたがる機能は不適格である。迷う場合は起動する。

統括役へ割り当てた単一の統括役所有バックログを使う。編集前に `git status` を確認し、`root` として項目を開始し、`root-fast-path`、開始から終了までの見積り、正確な対象パス、一つの限定的検証、開始時点から最長5分のタイムアウトをコメントへ記録する。検証の予想時間は5分以内の全体見積りに含める。タイムアウトは開始済み処理の待機上限にすぎず、適格性の時間を延長しない。

5分は統括役の操作時間上限である。5分に達したら、安全な境界で編集と調査を止め、新しい操作を開始しない。時間内に開始した記録済みの検証一件だけは、終了するか記録済みタイムアウトに達するまで継続できる。タイムアウト内に成功した場合は、5分経過後でも結果を記録して `root` として項目を完了できる。失敗、タイムアウト、再実行の必要、新しい範囲や危険の判明、パス・所有権・受け入れ条件の拡大がある場合、統括役は結果、経過時間、現在の変更、残作業をバックログへ記録し、通常どおり分割・割り当て・起動する。統括役短縮経路では、追加修正、再実行、追加検証、追加調査を行わない。起動失敗や利用者による委任禁止は、不適格作業を統括役が続ける例外にならない。迷う場合は起動する。

## 操作前

- コマンドはリポジトリ直下から実行し、通常は探索された `.backlog/backlog.db` を使う。通常のプロジェクト操作へ `--db` を付けない。
- 更新前に `./bin/backlog --verbose list` で選択されたデータベースを確認する。
- 既定のデータベースが存在しない場合は、`./bin/backlog init` で一度だけ初期化する。
- バイナリがない、または古い場合は、最初に `make build` を実行する。
- `--actor`、`--db`、`--format` などの大域フラグはコマンドより前に置く。統括役から渡された `tech-lead`、`dev-1`、`qa` などの安定した実行者名を使う。
- コマンド出力から識別子を読む。既存のデータベースで `EP-<number>` や `BL-<number>` の値を推測しない。

破棄可能な作業手順のテストだけは、隔離したデータベースを使う。

```bash
WORK="$(mktemp -d)"
DB="$WORK/backlog.db"
./bin/backlog --db "$DB" init
```

## 統括役による選別と起動

適切な記録がない場合は、エピックと所有者別項目を作成する。たとえば、ヘルプ機能に契約、実装、独立受け入れ作業が必要なら、三項目に分ける。

```bash
./bin/backlog --actor root --json epic create \
  --title "CLI self-documentation" \
  --short-description "Expose implemented CLI behavior through help"

./bin/backlog --actor root --json create --epic EP-1 \
  --title "Specify human-readable help" \
  --description "Owner: tech-lead. Define the CLI help contract and acceptance conditions."

./bin/backlog --actor root --json create --epic EP-1 \
  --title "Implement human-readable help" \
  --description "Owner: dev. Implement the approved help contract and developer tests."

./bin/backlog --actor root --json create --epic EP-1 \
  --title "Verify human-readable help" \
  --description "Owner: QA. Run independent acceptance checks and record evidence."
```

統括役は対等な担当者の作業を割り当てて起動する。起動された所有者が自分で項目を開始し、所有権をライフサイクルのイベントから確認できるようにする。

```bash
./bin/backlog --actor root --json assign BL-1 dev-1
./bin/backlog --actor dev-1 --json start BL-1
```

依存関係、題名の接頭辞、ラベル、文書化されていない項目で優先順位を表してはならない。依存関係は本当の先行条件にだけ使う。

## 対等な担当者による自律起票

起票前に、該当するエピックと既存の未完了作業を確認して重複を避ける。

```bash
./bin/backlog --format table epic list
./bin/backlog --format table list --epic EP-1
```

範囲を絞った、`open` かつ未割り当ての項目を作る。説明には根拠、影響、推奨する次の行動を記載する。

```bash
./bin/backlog --actor qa --json create --epic EP-1 \
  --title "Cover unknown help topic" \
  --description "Evidence: unknown topics are untested. Impact: exit-code regressions may pass unnoticed. Recommended: add an acceptance case."
```

発見した作業に合うエピックがない場合、対等な担当者はエピックを作成し、両方の識別子を報告できる。自律起票で得る権限は作業の記録だけであり、実行の可否と時期は引き続き統括役が決める。

発見が現在の割り当てに関係する場合は、新しい識別子を現在の項目へコメントする。

```bash
./bin/backlog --actor qa --json comment BL-1 "Filed follow-up BL-2 for the uncovered error path"
```

## 割り当て済み作業のライフサイクル

状態を直接設定せず、ライフサイクルコマンドだけを使う。

```bash
./bin/backlog --actor dev-1 --json start BL-1
./bin/backlog --actor dev-1 --json comment BL-1 "Implemented assigned artifacts; running validation"
./bin/backlog --actor dev-1 --json complete BL-1
```

`release`、`cancel`、`reopen` は、そのドメイン上の意味に該当する場合だけ使う。依存待ちの項目は、依存先が完了するまで開始できない。依存関係は同じエピック内に限定し、自己参照や循環を許可しない。

```bash
./bin/backlog --actor tech-lead --json dependency add BL-2 --on BL-1
./bin/backlog --format table dependency list BL-2
```

## 引き継ぎと統合確認

成果物所有者は、割り当てられた成果物を更新し、必要な検査を実行した後にだけ `ready` または `passed` を報告する。引き継ぎには `status`、`summary`、`write_scope`、`files_changed`、`out_of_scope_changes`、`tests_run`、`backlog_activity`、`risks`、`questions`、`recommended_next_action` を含めなければならない。

統合前に、統括役は引き継ぎが完全であること、変更パスが書き込み範囲と一致すること、ライフサイクル証跡があること、必要な検査が成功したことを確認する。統括役は統合前の `git status` と差分も記録し、必要な統合検証を実行する。不具合や判断不足は同じ所有者へ返すか、項目を再開する。役割所有の成果物を統括役が転記したり、黙って修正したりしてはならない。必要な対等担当者の項目がすべて `done` になり、統合検証が成功するまで、変更・構築作業の完了を利用者へ報告しない。統括役短縮経路でも、記録済みパス、限定的検証、操作時間上限、検証タイムアウトへ同じ確認を適用する。最終報告には、起動したバックログ識別子と実行者、または短縮経路の分類、および統合確認結果を示す。

## 確認と報告

安定した読み取り専用クエリーには、公開ビューを使う。

```bash
./bin/backlog --format table query \
  'SELECT id, epic_id, title, status, availability, assignee FROM v_backlogs ORDER BY id'
./bin/backlog --format json events --epic EP-1
```

画面で確認する場合は、`./bin/backlog serve --addr 127.0.0.1:4783` を実行する。ウェブの更新 API は存在しないものとして扱う。

- 既定のデータベースを実際のプロジェクト状態として扱う。
- 制御領域の更新は `files_changed` ではなく `backlog_activity` として報告する。
- 成功データは標準出力、診断は標準エラー出力へ分ける。
- 識別子、実行者、データベースパス、ライフサイクル操作、コマンド証跡を引き継ぎで保持する。
- コマンドが失敗した場合は終了コードを報告し、失敗を分類する。拒否された規則を SQLite の直接編集で迂回してはならない。
