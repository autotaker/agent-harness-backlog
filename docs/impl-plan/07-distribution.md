# 段階 7: 配布

状態: リポジトリ内の実装と独立受入れ、公開`Homebrew` `Tap`の`Formula`と手動更新作業手順の実装・検査は完了。`PR #1`（`bootstrap/v0.1.1`）は`OPEN`/`REVIEW_REQUIRED`/`BLOCKED`のまま人のレビュー・統合待ちであり、統合後の次の公開版に対する最初の実運用`workflow_dispatch`は未実施・未検証であるため、本番導入は意図的に保留している。

## 現在の実装・受入れ状況

`BL-49`〜`BL-53`と`BL-51`の独立受入れにより、次のリポジトリ内範囲は実装・独立受入れ済みである。

| 範囲 | 状態 | 根拠 |
|---|---|---|
| `.goreleaser.yaml` | 実装・独立受入れ済み | 5対象、`CGO_ENABLED=0`、タグからの版情報、アーカイブ形式・命名を固定し、5対象のビルドと再現性を検証した。 |
| `.github/workflows/release.yml` | 実装・独立受入れ済み | タグ付き`GitHub`リリース、`CI`の事前検査、失敗時停止、公開順序を検証した。 |
| `LICENSE` | 実装・独立受入れ済み | `Apache 2.0`と著作権者`Taku Terao`を確認した。 |
| `THIRD_PARTY_NOTICES` | 実装・独立受入れ済み | 11モジュールの和集合と16件の上流成果物を照合し、通知本文の比較・変異検査を検証した。 |
| 5対象のメタデータ、再現性、アーカイブ、チェックサム | 実装・独立受入れ済み | `qa/stage7/REPORT.md`に独立検査の証跡がある。 |
| 公開`Homebrew` `Tap`と`Formula/backlog.rb` | 実装・独立受入れ済み（運用導入待ち） | 公開先は`autotaker/homebrew-tap`、初期導入版は`v0.1.1`とする。`Formula`と4対象の検査は`bootstrap/v0.1.1`の`PR #1`へ実装済みで、現在の公開成果物として受け入れる。 |
| `Homebrew`の手動同期 | 実装・独立受入れ済み（実運用待ち） | GitHubのリリース公開成功後に、リリースタグ作成者が`Tap`の`Actions`画面から明示タグで`workflow_dispatch`を実行して更新`PR`を作る。現在の`v0.1.1`ブートストラップは既に表現されているため、品質保証担当は実際の`workflow_dispatch`や外部更新`PR`を実行していない。 |
| 4対象の導入・起動確認 | 実装・独立受入れ済み（`PR #1`統合待ち） | `macos-14`、`macos-15-intel`、`ubuntu-24.04`、`ubuntu-24.04-arm`のGitHubホステッドランナーによる`run 33287827511`の5検査を通過した。`kakesu-dev`を含むセルフホステッドランナーは使わない。 |

上表の外部範囲は`PR #1`上の実装と独立受入れまで完了しているが、`PR #1`は`OPEN`/`REVIEW_REQUIRED`/`BLOCKED`であり、公開`Tap`の`main`へはまだ統合されていない。人がレビュー・統合した後、次の公開版についてリリースタグ作成者が最初の実運用`workflow_dispatch`と更新`PR`作成を行うまで、本番導入完了とは扱わない。公開先と実行環境、既存の設計契約と対象行列は変更しない。

## 1. 目的と境界

段階7は、既存のGo単一バイナリを再現可能なリリースアーカイブと`Homebrew`の`Formula`として配布する段階である。実行時のCLI、SQLite、ウェブ画面、データベース形式、イベント形式を変更せず、配布物の構築、公開、導入確認だけを追加する。

本段階は[セキュリティ・運用・配布](../design/10-security-operations-distribution.md)、[ADR-010](../adr/010-github-releases-homebrew.md)、[ADR-011](../adr/011-unsigned-initial-release.md)、[ADR-013](../adr/013-credentialless-github-to-homebrew-updates.md)の判断に従う。GitHubのリリースアーカイブを正本とし、`Homebrew`は導入経路とする。初期版は署名せず、`SHA-256`チェックサムを必須とする。リリース後の同期方法だけをADR-013の手動起動へ置き換え、配布範囲を変更しない。

現行リポジトリの制約として、構築対象は`./cmd/backlog`、`CGO_ENABLED=0`、純GoのSQLiteドライバー、埋め込み済みのマイグレーション・テンプレート・静的資産とする。リリース後のバイナリは、外部ネットワーク、外部フォント、GoやNode.jsの実行環境に依存せずに起動できなければならない。

## 2. 対応対象マトリクス

Gitタグの`v`を除いた版を`<version>`として、次の5対象をリリースする。`GOOS`と`GOARCH`はGoの値をそのまま使い、未記載の組み合わせは対象外とする。

| `OS` | `GOOS/GOARCH` | リリースアーカイブ | `Homebrew` | 外部`PR`の必須スモーク環境 |
|---|---|---|---|---|
| `macOS` `Apple Silicon` | `darwin/arm64` | `backlog_<version>_darwin_arm64.tar.gz` | 対象 | GitHubホステッド`macos-14` |
| `macOS` `Intel` | `darwin/amd64` | `backlog_<version>_darwin_amd64.tar.gz` | 対象 | GitHubホステッド`macos-15-intel` |
| `Linux` `x86-64` | `linux/amd64` | `backlog_<version>_linux_amd64.tar.gz` | 対象 | GitHubホステッド`ubuntu-24.04` |
| `Linux` `arm64` | `linux/arm64` | `backlog_<version>_linux_arm64.tar.gz` | 対象 | GitHubホステッド`ubuntu-24.04-arm` |
| `Windows` `x86-64` | `windows/amd64` | `backlog_<version>_windows_amd64.zip` | 対象外 | 対象外（アーカイブの`version`確認だけ） |

`Windows`は既存設計に合わせてリリースアーカイブだけを提供する。`Homebrew`の導入確認とクリーン環境の導入・起動確認は、`macOS`と`Linux`の4対象で行う。`darwin/386`、`linux/386`、`windows/arm64`、その他の`GOOS/GOARCH`は構築マトリクスへ追加しない。

この表は契約上の対象行列であり、`Homebrew`列の「対象」と4対象のランナー名は、Windowsやその他の対象を追加できることを意味しない。`Tap`の`Formula`、外部`PR`検査、ローカルの`brew style`/`brew audit`は`PR #1`の`v0.1.1`ブートストラップで実装・独立受入れ済みだが、`PR #1`の`main`統合と、統合後の次の公開版による実運用手動同期は未完了である。

## 3. GoReleaser構築契約

開発担当はリポジトリ直下の`.goreleaser.yaml`で次を固定する。

- プロジェクト名は`backlog`、エントリポイントは`./cmd/backlog`とする。
- 構築環境へ`CGO_ENABLED=0`を設定し、`-trimpath`を使う。既存の純GoのSQLiteドライバー、埋め込み資産、単一バイナリという制約を崩さない。
- `ldflags`へ、次の3値を構築時に注入する。`main.version`は`<version>`、`main.commit`は対象タグのコミット、`main.buildTime`は`UTC`の構築時刻とする。

```text
-s -w -X main.version={{ .Version }} -X main.commit={{ .Commit }} -X main.buildTime={{ .Date }}
```

- 対象は表の5組だけとし、追加の最適化、外部依存のダウンロード、実行時の設定ファイル生成を行わない。
- リリースは、クリーンな既定ブランチへ`v<major>.<minor>.<patch>`形式のGitタグを付けた場合だけ作成する。タグの先頭`v`は成果物の`<version>`から除く。
- 継続的インテグレーションは、公開前に`make check`、`make build`、構築設定の検証を成功させる。失敗時はGitHubのリリースや`Homebrew`の`Formula`を更新しない。

## 4. 成果物と命名

### 4.1 アーカイブ

`GoReleaser`は各対象について、2節の表に示すファイル名を一つだけ作成する。Unix系は`tar.gz`、`Windows`は`zip`を使い、アーカイブ形式を対象ごとに混在させない。

各アーカイブの最上位には、拡張子を除いた同名のディレクトリを一つ置き、その直下に次を含める。

- Unix系は実行可能ファイル`backlog`、`Windows`は`backlog.exe`。
- `LICENSE`。
- `THIRD_PARTY_NOTICES`。

`LICENSE`と`THIRD_PARTY_NOTICES`は配布物の必須入力であり、未整備なら開発担当がリリース自動化と同じ段階で追加する。データベース、`.backlog/`の実行時ファイル、ビルドキャッシュ、ソースツリー全体はアーカイブへ含めない。

### 4.2 チェックサム

GitHubのリリースには、5つのアーカイブと同じ公開単位で`checksums.txt`を一つだけ添付する。内容は各アーカイブの小文字64桁`SHA-256`値、ASCII空白2個、ファイル名の順とし、アーカイブ名の昇順で並べる。

```text
<64 lowercase hex>  backlog_<version>_darwin_amd64.tar.gz
<64 lowercase hex>  backlog_<version>_darwin_arm64.tar.gz
<64 lowercase hex>  backlog_<version>_linux_amd64.tar.gz
<64 lowercase hex>  backlog_<version>_linux_arm64.tar.gz
<64 lowercase hex>  backlog_<version>_windows_amd64.zip
```

`checksums.txt`自身、GitHubが自動生成するソースアーカイブ、署名ファイルは本段階の管理対象に含めない。ハッシュ値とファイル名が一致しない公開は失敗として扱い、`Homebrew`の更新へ進まない。

## 5. GitHubとHomebrewの境界

### 5.1 GitHubのリリース

- リリースのタグ、版、5つのアーカイブ、`checksums.txt`を配布の正本とする。
- リリース説明には版、対象一覧、チェックサムの検証方法、初期版が未署名であること、`macOS`の初回起動時にGatekeeperの確認が必要になり得ることを記載する。
- GitHubのリリース公開後に成果物を差し替えない。修正は新しい版と新しいチェックサムで公開する。
- リリース処理はリポジトリの実行時コード、`migrations/`、`web/`、`.backlog/`を変更しない。

### 5.2 Homebrewの`Formula`

`Homebrew`の`Formula`は、本リポジトリとは分離した公開リポジトリ`autotaker/homebrew-tap`の`Formula/backlog.rb`で管理する。本リポジトリへ`Formula`や`Cask`を複製せず、GitHubのリリースを正本、公開`Tap`を導入経路とする。

- 初期導入版は公開済みリリース`v0.1.1`を使う。`Formula`の版は`0.1.1`とし、同リリースの4つの`macOS`/`Linux`アーカイブを正確なURLと`SHA-256`値で参照する。この初期登録をブートストラップと呼び、以後の手動同期契約を省略する例外にはしない。
- 利用者向けの導入コマンドは`brew install autotaker/tap/backlog`とする。
- `Formula`の版はタグの`v`を除いた`<version>`とし、対象ごとのGitHubリリースURLと`checksums.txt`の値を使う。
- `Formula`は`darwin/arm64`、`darwin/amd64`、`linux/arm64`、`linux/amd64`の4組だけを扱う。`Windows`の導入経路や別のパッケージ管理形式を追加しない。
- `Formula`の更新は、GitHubの5アーカイブと`checksums.txt`の公開および検証が成功した後だけ行う。更新元はリリースアーカイブであり、ソースコードの再構築や別の依存関係取得ではない。
- `Cask`、npm、PyPI、リポジトリ内の独自インストーラーは`v1`の配布契約に含めない。

### 5.3 リリース後の手動同期境界

リリースと`Tap`更新は、ADR-013に従って次の順序と責務で直列化する。

1. 本リポジトリの`.github/workflows/release.yml`が既存の事前検査、5アーカイブと`checksums.txt`の整合性検査、GitHubのリリース公開を成功させる。送信元作業手順は公開で責務を終え、`Tap`へ自動通知しない。
2. 公開成功後だけ、そのリリースタグを作成した人が`autotaker/homebrew-tap`の`Actions`画面で`Update Formula`を開く。既定ブランチ`main`を選び、公開タグと完全一致する`v<major>.<minor>.<patch>`形式の必須`tag`だけを入力して`Run workflow`を実行する。公開前、公開失敗時、下書き、事前公開版では実行しない。
3. `Tap`作業手順は固定送信元の公開リリース、厳密なタグ形式、5アーカイブ、5行だけの`checksums.txt`、全5アーカイブの`SHA-256`を変更前に再検証する。URLやハッシュを入力から受け取らない。入力の欠落、不正なタグ、公開リリース不在、資産の欠落・重複・別版、チェックサム不一致、統合済み同版、古い版、既存ブランチまたは`PR`の存在を、`Formula`を変更せず拒否する。
4. 既存の専用ブランチまたは更新`PR`がある場合は、内容が一致していても再利用・更新・再開せず失敗する。作業手順内の自動リトライ、`Retry-After`待機、全`PR`履歴の走査、既存ブランチの親・`compare`・内容を検証して復旧する経路を持たない。失敗からの復旧は、運用者が原因を確認・解消した後に同じ`tag`で手動再実行する。
5. 全実行を固定排他グループ`backlog-formula-update`へ入れ、`cancel-in-progress: false`で実行中の作業手順を取り消さずに一度に一つずつ処理する。GitHubの作業手順では、一つの排他グループにつき実行中1件と待機中1件までを保持し、新しい待機実行が古い待機実行を置き換えることがある。目的のタグの待機実行が置き換えられた場合、リリースタグ作成者は必要に応じて同じタグをもう一度手動実行する。待機順は版順を保証しないため、各実行で版と開いた`PR`を再検証する。
6. 検証成功後、`Tap`のジョブごとの`GITHUB_TOKEN`だけを`contents: write`と`pull-requests: write`へ限定して使い、`main`の現在先端から専用ブランチ`automation/backlog-<version>`へ決定的な`Formula/backlog.rb`更新を作り、`main`向け`PR`を作る。`main`へ直接プッシュせず、自動マージしない。
7. `GITHUB_TOKEN`が作成または更新した`PR`の検査は承認待ちになるため、`Tap`への書き込み権限を持つ人が`Approve workflows to run`を選ぶ。その後、6節の5必須検査と1人以上の人によるレビューが成功してから、人が統合を判断する。

送信元または`Tap`に同期用の`HOMEBREW_TAP_TOKEN`、`PAT`、`GitHub App`秘密鍵を置かない。送信元からの`repository_dispatch`、遠隔`workflow_dispatch`、定期照合、ウェブフックを使わない。公開リリースは無認証で読み取り、`Tap`の`GITHUB_TOKEN`を送信元へ送らない。手動実行を忘れた場合、送信元作業手順は未同期を検出しないため、リリースタグ作成者が更新`PR`作成までを追跡する。作業手順の失敗時は自動で再試行・復旧せず、運用者が同じ`tag`を手動再実行する。

## 6. GitHubホステッド環境の導入・起動確認

`autotaker/homebrew-tap`の`PR`ワークフローは、`main`へ入る全`PR`で、2節の4対象をGitHubホステッドランナーだけで確認する。品質保証担当は外部リポジトリの設定、`PR`、検査結果を独立して照合し、同じ4対象の証拠を受入れ報告へ残す。`kakesu-dev`を含むセルフホステッドランナー、開発者のローカル作業場所、既存のGoやNode.js環境を受入れ証拠として使わない。リリース取得に必要なGitHubと`Homebrew`への通信以外に、インストール済み`backlog`の実行時通信を要求しない。

`PR`検査は、`formula-audit`、`smoke-macos-arm64`、`smoke-macos-amd64`、`smoke-linux-amd64`、`smoke-linux-arm64`を一意な名前の5必須検査にする。`darwin/arm64`を`macos-14`、`darwin/amd64`を`macos-15-intel`、`linux/amd64`を`ubuntu-24.04`、`linux/arm64`を`ubuntu-24.04-arm`へ一対一で割り当てる。対象の代替、失敗時の許容、セルフホステッドランナーへのフォールバックを認めない。`Tap`のブランチ保護またはルールセットは、5検査すべてを`main`向け`PR`の必須マージゲートにする。

現時点では、公開`Tap`の`Formula`、手動同期作業手順、4対象の`PR`検査は`PR #1`へ実装され、ローカルの`brew style`/`brew audit`、GitHubホステッド5検査、独立した品質保証を通過している。ただし`PR #1`は`OPEN`/`REVIEW_REQUIRED`/`BLOCKED`のまま人のレビュー・統合待ちであり、品質保証担当は実際の`workflow_dispatch`や外部更新`PR`を実行していないため、本番導入の完了とは扱わない。この節は実装と受入れの契約として残し、5対象のリポジトリ内成果物の構築、展開、チェックサム、メタデータ、再現性の検証と、これらの独立証跡も完了として計上する。

### 6.1 `Homebrew`経由

導入は次の一コマンドで完了しなければならない。

```bash
brew install autotaker/tap/backlog
```

導入後、品質保証担当は次を確認する。

1. `backlog version --json`が成功し、`version`、`commit`、`build_time`を持つJSONを返す。
2. 一時ディレクトリを作業場所として`backlog init`を実行し、既定の`.backlog/backlog.db`を作成できる。
3. `backlog serve --addr 127.0.0.1:<port>`を起動し、ループバックの`GET /`へHTTP 200を返す。サーバー終了後、作業場所に予期しない配布管理ファイルを残さない。
4. `Formula`のテストは、インストールした`backlog`がリリース対象の版を返すことと、実行可能ファイルが対象`OS`/`ARCH`の形式であることを確認する。
5. `brew style Formula/backlog.rb`と`brew audit`が成功し、`Formula`の各URLと`SHA-256`がGitHubのリリース資産と`checksums.txt`へバイト単位で対応する。
6. `brew test backlog`が成功し、`version --json`、`init`、`serve`、`GET /`の検査中に、GitHubと`Homebrew`からの取得を除く予期しない実行時ネットワーク通信がない。

### 6.2 リリースアーカイブ経由

`Homebrew`を使わない利用者向けに、品質保証担当は各アーカイブを展開し、`checksums.txt`で検証してから、同じ`version`、`init`、`serve`の確認を行う。チェックサム不一致、対象外のアーカイブ名、対象外の実行環境は成功とみなさない。

## 7. 開発担当と品質保証担当の成果物

### 7.1 開発担当

- `.goreleaser.yaml`: 2節の5対象、構築条件、アーカイブ形式、命名、`checksums.txt`、ライセンスファイルを固定する。
- `.github/workflows/release.yml`: タグ検証、`make check`、`GoReleaser`実行、GitHubのリリース公開、失敗時停止を定義する。リリース公開を最終処理とし、`Tap`への`repository_dispatch`、遠隔`workflow_dispatch`、同期用秘密情報を追加しない。
- `LICENSE`および`THIRD_PARTY_NOTICES`: 各アーカイブへ同じ内容を格納できる配布必須ファイルとする。
- 必要な開発者テスト: 構築設定、対象名、アーカイブ内容、チェックサム並び、`CGO_ENABLED=0`、`version --json`の埋め込み値を、外部サービスへ公開せず検査する。
- 外部`autotaker/homebrew-tap`: `Formula/backlog.rb`の`v0.1.1`ブートストラップ、必須`tag`入力だけを持つ手動`workflow_dispatch`、公開成果物の再検証、決定的な更新`PR`、4対象のGitHubホステッド`PR`検査を実装する。`repository_dispatch`、定期照合、同期用秘密情報、`main`への直接プッシュ、自動マージ、`Cask`、`kakesu-dev`を追加しない。

### 7.2 品質保証担当

- `qa/stage7/REPORT.md`: 使用した版、公開`Tap`と`PR`、4つのランナー、取得元、チェックサム結果、導入コマンド、起動結果、必須ゲート、失敗時の診断を記録する。
- `qa/stage7/verify_stage7.go`または同等の再現可能な検証実体: 5対象のアーカイブとチェックサム、`Formula`のURL/ハッシュ忠実性、`Homebrew`の4対象、`brew style`、`brew audit`、`brew test`、`version --json`、`init`、`serve`、`GET /`、予期しない実行時通信がないことを検証する。
- 手動同期について、公開成功前の実行拒否、タグ入力、5アーカイブとチェックサムの再検証、重複・古い版・不一致の拒否、自動リトライ・`Retry-After`待機・既存ブランチ/`PR`再利用がないこと、運用者による同じタグの手動再実行、排他、`GITHUB_TOKEN`権限、更新`PR`、検査開始の人手承認、直接プッシュと自動マージがないことを独立に確認する。
- 品質保証担当は開発担当の構築設定や配布自動化を修正せず、不備はバックログへ起票する。実装所有者と独立した取得、展開、ハッシュ検証、起動判定を残す。

## 8. 完了条件

現時点の完了会計は、リポジトリ内の実装・独立受入れ、`PR #1`上の外部実装・検査済みの範囲、統合後に残る本番導入を分けて扱う。

1. 【リポジトリ内・実装／独立受入れ済み】`GoReleaser`設定と継続的インテグレーションが、2節の5対象だけを`CGO_ENABLED=0`で構築し、既存の`make check`を公開前に成功させる。
2. 【リポジトリ内・実装／独立受入れ済み】Gitタグ`v<major>.<minor>.<patch>`から、2節の5アーカイブと`checksums.txt`を正確な名前・内容・昇順で生成する。
3. 【リポジトリ内・実装／独立受入れ済み】各アーカイブに対象`OS`の`backlog`実行可能ファイル、`LICENSE`、`THIRD_PARTY_NOTICES`だけを含む最小配布構成を確認できる。
4. 【外部境界・実装／独立受入れ済み、運用導入待ち】公開`autotaker/homebrew-tap`の`Formula/backlog.rb`が、`v0.1.1`をブートストラップし、4つの`macOS`/`Linux`対象だけをGitHubのリリースURLと同一の`SHA-256`で導入できることを`PR #1`上で確認した。現在の受入れ済み成果物は`bootstrap/v0.1.1`の`PR #1`であり、まだ`main`へ統合されていない。GitHubのリリースを正本として維持し、`Cask`、npm、PyPI、独自インストーラーを追加しない。
5. 【外部境界・契約実装済み、実運用未実施】GitHubのリリース公開成功後だけ、リリースタグ作成者が`Tap`の`Actions`画面から明示タグで`workflow_dispatch`を実行する。`Tap`が公開済み5アーカイブと`checksums.txt`を再検証し、重複・古い版・不一致を変更前に拒否し、決定的な`Formula`更新`PR`を作る。現在の`v0.1.1`ブートストラップは既にFormulaへ表現されているため、品質保証担当は実際の`workflow_dispatch`や外部更新`PR`を実行していない。作業手順は自動リトライ、`Retry-After`待機、既存ブランチ/`PR`の復旧・再利用を行わず、失敗からの復旧は運用者が原因を確認・解消した後に同じ`tag`を手動再実行する。`PR #1`の統合後、後続の公開版でこれを最初に実施する。自動通知、同期用秘密情報、`main`への直接プッシュ、自動マージを許容しない。
6. 【外部境界・実装／独立受入れ済み、`PR #1`統合待ち】`formula-audit`と、`macos-14`、`macos-15-intel`、`ubuntu-24.04`、`ubuntu-24.04-arm`の4スモーク検査で、`brew install autotaker/tap/backlog`、URL/チェックサム忠実性、`brew style`、`brew audit`、`brew test`、`version --json`、`init`、ループバック限定の`serve`、`GET /`が成功することを`PR #1`のGitHubホステッド`run 33287827511`の5検査で確認した。5検査すべてを`PR`の必須マージゲートとし、`kakesu-dev`やその他のセルフホステッドランナーを使わない。
7. 【独立受入れ済み、実運用シナリオ未実施】品質保証担当が`qa/stage7/REPORT.md`へ5対象のチェックサム、アーカイブ、メタデータ、再現性、`PR #1`とGitHubホステッド5検査を含む独立検査の証拠を記録し、開発担当とは独立した判定を行った。`PR #1`は`OPEN`/`REVIEW_REQUIRED`/`BLOCKED`で人のレビュー・統合待ちであり、品質保証担当は実際の`workflow_dispatch`や外部更新`PR`を実行していないため、統合後の本番導入は未完了である。
8. 【維持】段階6までのCLI契約と読み取り専用ウェブ画面を変更せず、`migrate`、復元、保持期間、圧縮、遠隔保存、署名、公証など、既存設計で延期した機能を公開しない。

したがって、段階7は公開`Homebrew`導入経路、手動同期による更新`PR`、4対象のGitHubホステッド必須検査、独立した外部受入れの実装・検査を完了している。一方、`PR #1`が`OPEN`/`REVIEW_REQUIRED`/`BLOCKED`で人のレビュー・統合待ちであり、統合後の次の公開版による最初の実運用手動`workflow_dispatch`と更新`PR`は未実施のため、本番導入完了とは扱わない。所有者、公開先、初期版、実行環境は決定済みであり、リポジトリ内の実装・独立受入れも完了として計上する。

この段階の完了後も、GitHubのリリースと`Homebrew`の`Formula`が同じ版・同じチェックサムを指し、再現可能な導入・起動確認を繰り返せることを維持する。
