# `BL-71` 品質保証受入報告: `YAGNI`境界に沿う失敗閉鎖型`Tap`作業手順

## 判定

`BL-71`は合格。`BL-70`で実装された現行`Tap`作業手順は、承認済みの失敗閉鎖型かつ`YAGNI`の境界を満たす。一度だけ公開情報を読み、失敗時に停止し、自動再試行、代替動作、失敗の見逃し、ブランチ・`PR`の復旧や再利用を行わない。公開ブートストラップ`PR`と必須検査は成功かつ保護された状態である。`QA`は作業手順の割り当てと起動、プッシュ、マージ、GitHub設定変更を行わず、本番、ソース、`Tap`ファイルを編集していない。

公開`PR`と今回のローカル受入れ対象は意図的に分けて記録する。`PR #1`はコミット済みブートストラップ`ab677206b2cfdb4955e6589c7f58e3e7057c9a35`のままであり、`BL-70`で減らした作業手順と`README`は`Tap`作業木の未コミット変更である。ホステッド結果が証明するのはコミット済みの基準版であり、`YAGNI`削減は下記のローカル静的検査と範囲限定の模擬実行で証明する。統括役は人手レビュー用の`PR`更新へ`BL-70`の差分を保持し、マージ前に必須検査を再実行する。

## 範囲、ライフサイクル、受入れ差分

- リポジトリ: `/Users/autotaker/git/agent-harness-backlog`
- 独立した`Tap`チェックアウト: `/Users/autotaker/git/homebrew-tap`
- バックログ: `EP-13`の`BL-71`、安定実行者`qa`へ割り当て
- `WARMUP`: 統括役は`BL-70`後も、`dev-1`とは独立した安定`qa`実行者を再利用すること、`QA`専用の証拠範囲、外部割り当てと起動および書き込み権限がないことを記録した。
- 前回引き継ぎ: `BL-70`（`dev-1`）は、再試行、`Retry-After`、複数回試行、ブランチと`PR`の復旧経路を削除して完了した。実装範囲は`Tap`作業手順と、手動の失敗・再実行手順を説明する`README`だった。
- `BL-64`からの受入れ差分: `BL-69`で承認された`YAGNI`判断により、従来の再試行と復旧の契約を削除した。後方互換性は既定にせず、具体的な障害や必要性がない限り、代替動作、失敗の見逃し、自動再試行、自動復旧を許可しない。同じ`workflow_dispatch`のタグを人が再実行することは運用手順であり、作業手順の代替動作ではない。

ライフサイクルで使用したコマンドは次のとおりである。

```text
./bin/backlog --actor qa --json start BL-71
./bin/backlog --actor qa --json comment BL-71 "..." --kind progress
./bin/backlog --actor qa --json complete BL-71
```

`start`と進捗コメントは実行者`qa`が記録した。最終完了は報告書の範囲証明後に記録した。不具合項目は不要だった。

## ソース側リリース境界

ローカルと公開ソースの`.github/workflows/release.yml`について、次を確認して合格した。

- `YAML`を正常に解析できた。
- `repository_dispatch`、`HOMEBREW_TAP_TOKEN`、`PAT`、`Tap`リポジトリ参照、自動`Tap`通知が存在しない。
- 既存のタグ検証、文書・ツール検査、`Go`検査、ビルド、`GoReleaser`検証、リリース公開動作を維持している。
- `GitHub`リリース公開が最終処理である。使うトークンは`GoReleaser`の通常の`secrets.GITHUB_TOKEN`であり、`Tap`同期用資格情報ではない。
- 公開内容の走査でも同じ公開処理末尾を確認した。
- ソースのリリース作業手順には`QA`のチェックアウト差分がなく、`QA`は変更していない。

## 公開`PR`、ホステッド検査、保護

範囲を限定した読み取り専用の`GitHub` `API`確認結果は次のとおりである。

| 項目 | 確認結果 |
| --- | --- |
| `PR #1` | `OPEN`、基準`main`、先端`bootstrap/v0.1.1`、`ab677206b2cfdb4955e6589c7f58e3e7057c9a35` |
| マージ状態 | `merged_at`は`null`、`auto_merge`は`null`、`mergeable_state`は`blocked` |
| ホステッド実行 | `33287827511`、`pull_request`、完了・成功、試行1回、同じ先端`SHA` |
| 必須レビュー | 承認1件 |
| 必須状態検査 | `formula-audit`、`smoke-macos-arm64`、`smoke-macos-amd64`、`smoke-linux-amd64`、`smoke-linux-arm64` |
| 保護 | 厳格な検査、`enforce_admins=true`、強制プッシュ無効、削除無効 |

実行`33287827511`の5ジョブはすべて、`GitHub Actions`のグループで成功した。

- `formula-audit`: `GitHub Actions 1000002963`
- `smoke-macos-arm64`: `GitHub Actions 1000002960`、`macos-14`
- `smoke-macos-amd64`: `GitHub Actions 1000002962`、`macos-15-intel`
- `smoke-linux-amd64`: `GitHub Actions 1000002961`、`ubuntu-24.04`
- `smoke-linux-arm64`: `GitHub Actions 1000002964`、`ubuntu-24.04-arm`

実行環境と必須検査の契約は、更新済みの`ADR`、段階7計画、以前の独立した段階7証拠にも記録されている。`main`への直接プッシュ、マージ、自動マージはない。

## 削減後の作業手順に対する受入れ

現行`Tap`作業手順は`/Users/autotaker/git/homebrew-tap/.github/workflows/update-formula.yml`である。

### 起動、入力、ソース、権限、同時実行

- `workflow_dispatch`だけが起動条件であり、`push`、`repository_dispatch`、定期実行、ウェブフック、ソース側起動はない。
- 入力は必須の文字列`tag`だけで、正規表現`^v[0-9]+\.[0-9]+\.[0-9]+$`を厳密に検証する。
- `SOURCE_REPOSITORY`は公開`autotaker/agent-harness-backlog`に固定し、入力からソースリポジトリやリリースを選ばない。
- `Tap`ジョブの権限は`contents: write`と`pull-requests: write`だけで、`GH_TOKEN`は`github.token`に束縛する。`HOMEBREW_TAP_TOKEN`、`PAT`、`GitHub App`、秘密トークン、ソースリポジトリの書き込み資格情報はない。
- 同時実行グループは`backlog-formula-update`に固定し、`cancel-in-progress=false`である。作業手順の待ち行列や復旧経路は実装しない。

### 一度だけ読み、失敗時に閉じる検査

リリース`API`の読み取り、`checksums.txt`の読み取り、5アーカイブの各読み取り、未完了`PR`の読み取り、`main`の取得は、`set -euo pipefail`下の直接コマンドである。それぞれ実行経路は一つだけである。削減後の作業手順には`public_fetch`や`public_gh_api`の補助関数、`Retry-After`、`sleep`、待機配列、試行ループ、再試行状態処理、代替動作、失敗の見逃し、自動復旧がない。

禁止された復旧語と古い復旧経路、残すべき起動・権限・ブランチ・`PR`保護の静的走査はすべて合格した。再利用に関する唯一の文字列一致は、意図的な拒否診断「再利用を拒否する」に相当する文言であり、再利用動作はない。

リリースと資産の検証は失敗時に閉じる。

1. タグ、リリースタグ名、`draft=false`、`prerelease=false`、空でない公開時刻を一致させる。
2. リリースには版付きアーカイブ5個と`checksums.txt` 1個だけを要求し、並べ替えた名前と個数の比較で欠落、重複、余分、混在版を拒否する。
3. `checksums.txt`は、64桁小文字の`SHA-256`、`ASCII`空白2個、対応するアーカイブ名を持つ順序付き5行だけを要求する。
4. 5つのアーカイブをすべてハッシュ化して行と比較し、`curl`、`JSON`、チェックサム、`SHA`のどの失敗でも停止する。

実際のブランチ検査を範囲限定で模擬した結果は次のとおりである。

- `git ls-remote`の状態2（該当ブランチなし）: 新規ブランチ経路へ進む。
- 状態0（ブランチあり）: 拒否して失敗時に閉じる。
- 状態128（`API`またはネットワークエラー）: 拒否して失敗時に閉じる。

したがって、`API`またはネットワークエラーをブランチなしと解釈できない。実際の作業手順の割り当てと起動は行わず、遠隔ブランチや`PR`も作成していない。

### `Formula`、版、ブランチ、`PR`の保護

- `Formula`検査はURLと`SHA`の組を正確に4個、共通の現行版を一つ、`darwin_amd64`、`darwin_arm64`、`linux_amd64`、`linux_arm64`の正確なアーカイブ名を要求し、同じか古い要求版を拒否する。
- ほかの未完了`automation/backlog-*`更新`PR`と、要求ブランチ上の未完了`PR`を拒否する。
- 既存の専用ブランチを拒否する。全履歴の走査、親の再検証、比較結果やブランチ内容の検査による復旧は行わない。同じ未完了`PR`を見つけても冪等な成功とはしない。
- クリーンな状態では`origin/main`を取得し、`automation/backlog-<version>`だけを作り、決定的な候補を`Formula/backlog.rb`へ複製し、無変更を拒否し、`Formula`だけをコミットし、専用ブランチを強制せずにプッシュして`main`向け`PR`を作る。
- `main`への直接プッシュ、強制プッシュ、自動マージ、ブランチ再利用、`PR`再利用、復旧、自動再起動、自動再試行はない。

## 手動運用文書と根拠文書

`Tap`の`README.md`は、リリースタグ作成者、`Actions > Update Formula`、`Run workflow`、既定`main`、必須入力欄へ公開済みタグを入力すること、生成される`PR`、`GITHUB_TOKEN`で作った検査に人の承認が必要になる可能性、必須検査と人手レビュー後の保護マージを説明する。失敗時には停止し、原因を診断・解消してから同じタグを手動で再実行すると明記する。

更新された`ADR-013`と段階7計画も、手動割り当てと起動だけが同期の開始であること、ソース通知や同期資格情報を使わないこと、一度の公開読み取り失敗で停止し`Retry-After`待機や再試行をしないこと、既存ブランチと`PR`を再利用・復旧せず拒否することを記載する。同じタグの人手による再実行は運用手順であり、作業手順の代替動作ではない。固定同時実行、資格情報を追加しない`Tap`の`GITHUB_TOKEN`、`PR`専用書き込み、必須検査、人手レビュー、保護も維持する。

## `Formula`と以前の独立した配布証拠

現行`Formula`は版`0.1.1`のままで、今回のローカル静的忠実性検査も合格した。4対象の組は次のとおりである。

| 対象 | アーカイブ | `SHA-256` |
| --- | --- | --- |
| `darwin_arm64` | `backlog_0.1.1_darwin_arm64.tar.gz` | `3bf748392762ed7ab2f906645ae0eb5f188684afb356312b10117f54c0bdfb43` |
| `darwin_amd64` | `backlog_0.1.1_darwin_amd64.tar.gz` | `196e15ccf9c3245144d77eb1a2b0acc1d5f6909be1edc7178e3e4817275cf10d` |
| `linux_arm64` | `backlog_0.1.1_linux_arm64.tar.gz` | `2478ca1748c158b3ceb54b01d98639ccc15eb37b2eca4a3ccbeebb10c410a02c` |
| `linux_amd64` | `backlog_0.1.1_linux_amd64.tar.gz` | `ece6e40836dd59698fe46845e96df3c2de28033fecdcb5e176a54afabde4f0ad`

リリース集合は`darwin_amd64`、`darwin_arm64`、`linux_amd64`、`linux_arm64`、`windows_amd64.zip`の5アーカイブと`checksums.txt`であり、`Formula`が参照するのは`Homebrew`向け4対象だけである。以前の独立した段階7証拠は、公開`v0.1.1`のURLとチェックサム比較、`brew style`、厳格なオンライン`brew audit`、`Homebrew`導入、`brew test backlog`、`version --json`、`init`、ループバック`serve`と`GET /`、ローカル起動確認を`PASS`として記録する。`Formula`は受入れ済みブートストラップのコミットから変わっていない。今回の範囲では、サンドボックスが`github.com`を遮断したため公開チェックサムを新たに`curl`で取得せず、既存の正確な段階7証拠を引用した。

## 変更を伴わない検査と失敗経路

次の範囲限定検査はすべて合格した。

- `Ruby`による`update-formula.yml`の`YAML.parse_file`。
- 埋め込み作業手順の各`run`ブロックに対する`bash -n`。
- `YAGNI`禁止語と古い復旧経路の静的走査。
- 残すべき起動、権限、ブランチ、`PR`保護の静的走査。
- ブランチ状態0、2、128の失敗閉鎖型模擬実行。
- `Formula` `v0.1.1`の4対象URLと`SHA`の静的忠実性。
- ソースのリリース作業手順と同期結合の走査。
- ソースと`Tap`の差分検査。
- 範囲限定の読み取り専用`GitHub` `PR`、実行、保護確認。
- 以前の段階7の`brew`、導入、試験、ローカル起動確認の証拠確認。

実際の`workflow_dispatch`、作業手順の再実行、プッシュ、`PR`作成、マージ、自動マージ、`GitHub`設定変更は行っていない。異常なタグ、利用できないリリース、下書き・プレリリース、資産、チェックサム、`SHA`、`Formula`、競合、ブランチ、`API`・ネットワーク失敗は、直接コマンド失敗と明示的な`jq`・テスト防御で停止し、作業手順内の代替動作はない。

## 範囲証明と保持した変更

編集前の確認結果は次のとおりである。

```text
Source:

    M docs/adr/README.md
    M docs/impl-plan/07-distribution.md
    M qa/stage7/REPORT.md
    ?? docs/adr/013-credentialless-github-to-homebrew-updates.md
    ?? qa/stage8/REPORT.md

Tap:

    M .github/workflows/update-formula.yml
    M README.md
```

ソースのリリース作業手順には差分がなかった。`Tap`の変更は`BL-70`による既存の作業手順と`README`の変更であり、`QA`は保持した。`QA`が変更したのは`qa/stage8/REPORT.md`だけである。ソース、本番、`Tap`の`Formula`または作業手順、`README`、`ADR`（`ADR-013`を含む）、実装計画、`.codex`、`.agents`、段階7報告書は変更していない。

## 制限とリスク

- リリースタグ作成者が手動手順を忘れる可能性があり、ソースは未同期を検出しない。
- `GITHUB_TOKEN`で作成した`PR`は、人が作業手順の実行を承認するまで検査が停止する可能性がある。
- `PR #1`は人手レビューとマージを要する。ブートストラップ`v0.1.1`の`Formula`はすでに表現されているため、`QA`は実際の更新`PR`や作業手順を実行していない。
- 公開ホステッド実行はコミット済み先端`ab677206`に対するものである。未コミットの`BL-70`削減差分は人手レビュー用の公開`PR`へ反映し、マージ前に再検査が必要である。これは今回の範囲で見つかった本番不具合ではなく、統合・ホスティング上の制限である。
