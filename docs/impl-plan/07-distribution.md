# 段階 7: 配布

状態: リポジトリ内の実装と独立受入れは完了。外部の`Homebrew` `Tap`/`Formula`と、所有者未指定のクリーンな`macOS`/`Linux`導入・起動確認は未実装・未検証。

## 現在の実装・受入れ状況

`BL-49`〜`BL-53`と`BL-51`の独立受入れにより、次のリポジトリ内範囲は実装・独立受入れ済みである。

| 範囲 | 状態 | 根拠 |
|---|---|---|
| `.goreleaser.yaml` | 実装・独立受入れ済み | 5対象、`CGO_ENABLED=0`、タグからの版情報、アーカイブ形式・命名を固定し、5対象のビルドと再現性を検証した。 |
| `.github/workflows/release.yml` | 実装・独立受入れ済み | タグ付き`GitHub`リリース、`CI`の事前検査、失敗時停止、公開順序を検証した。 |
| `LICENSE` | 実装・独立受入れ済み | `Apache 2.0`と著作権者`Taku Terao`を確認した。 |
| `THIRD_PARTY_NOTICES` | 実装・独立受入れ済み | 11モジュールの和集合と16件の上流成果物を照合し、通知本文の比較・変異検査を検証した。 |
| 5対象のメタデータ、再現性、アーカイブ、チェックサム | 実装・独立受入れ済み | `qa/stage7/REPORT.md`に独立検査の証跡がある。 |
| `Homebrew`の外部分離`tap`/`Formula` | 未実装・未検証 | `<owner>/homebrew-tap`の外部所有者と公開先が未指定である。 |
| 所有者未指定のクリーンな`macOS`/`Linux`導入・起動確認 | 未実装・未検証 | 外部の`Homebrew`導入境界を実行する担当者と環境が未指定である。 |

上表の実装・受入れ済みは本リポジトリ内の範囲に限る。外部の`Homebrew`行とクリーン環境の導入・起動確認を完了したとは扱わず、既存の設計契約と対象行列を変更しない。

## 1. 目的と境界

段階7は、既存のGo単一バイナリを再現可能なリリースアーカイブと`Homebrew`の`Formula`として配布する段階である。実行時のCLI、SQLite、ウェブ画面、データベース形式、イベント形式を変更せず、配布物の構築、公開、導入確認だけを追加する。

本段階は[セキュリティ・運用・配布](../design/10-security-operations-distribution.md)、[ADR-010](../adr/010-github-releases-homebrew.md)、[ADR-011](../adr/011-unsigned-initial-release.md)の判断に従う。GitHubのリリースアーカイブを正本とし、`Homebrew`は導入経路とする。初期版は署名せず、`SHA-256`チェックサムを必須とする。この既存判断で契約を定義できるため、新しいADRは作成しない。

現行リポジトリの制約として、構築対象は`./cmd/backlog`、`CGO_ENABLED=0`、純GoのSQLiteドライバー、埋め込み済みのマイグレーション・テンプレート・静的資産とする。リリース後のバイナリは、外部ネットワーク、外部フォント、GoやNode.jsの実行環境に依存せずに起動できなければならない。

## 2. 対応対象マトリクス

Gitタグの`v`を除いた版を`<version>`として、次の5対象をリリースする。`GOOS`と`GOARCH`はGoの値をそのまま使い、未記載の組み合わせは対象外とする。

| `OS` | `GOOS/GOARCH` | リリースアーカイブ | `Homebrew` | 起動確認 |
|---|---|---|---|---|
| `macOS` `Apple Silicon` | `darwin/arm64` | `backlog_<version>_darwin_arm64.tar.gz` | 対象 | 対象 |
| `macOS` `Intel` | `darwin/amd64` | `backlog_<version>_darwin_amd64.tar.gz` | 対象 | 対象 |
| `Linux` `x86-64` | `linux/amd64` | `backlog_<version>_linux_amd64.tar.gz` | 対象 | 対象 |
| `Linux` `arm64` | `linux/arm64` | `backlog_<version>_linux_arm64.tar.gz` | 対象 | 対象 |
| `Windows` `x86-64` | `windows/amd64` | `backlog_<version>_windows_amd64.zip` | 対象外 | `version`確認 |

`Windows`は既存設計に合わせてリリースアーカイブだけを提供する。`Homebrew`の導入確認とクリーン環境の導入・起動確認は、`macOS`と`Linux`の4対象で行う。`darwin/386`、`linux/386`、`windows/arm64`、その他の`GOOS/GOARCH`は構築マトリクスへ追加しない。

この表は契約上の対象行列であり、`Homebrew`列の「対象」は外部の`tap`/`Formula`が実装済みであることを意味しない。5対象のリポジトリ内ビルド、アーカイブ、チェックサム、メタデータ、再現性は実装・独立受入れ済みだが、外部の`Homebrew`導入経路とクリーン環境の導入・起動確認は未実装・未検証である。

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

`Homebrew`の`Formula`は、リポジトリとは分離した`<owner>/homebrew-tap`の`Formula/backlog.rb`で管理する。`<owner>`はリリース対象のGitHubリポジトリ所有者を設定値として与え、推測しない。

現時点では、分離した`tap`/`Formula`の実装、公開先、外部所有者が未指定である。そのため本リポジトリの実装・独立受入れ済み範囲に`Homebrew`の導入経路は含めず、この節の契約は将来の外部所有者が満たすべき境界として保持する。

- 利用者向けの導入コマンドは`brew install <owner>/tap/backlog`とする。
- `Formula`の版はタグの`v`を除いた`<version>`とし、対象ごとのGitHubリリースURLと`checksums.txt`の値を使う。
- `Formula`は`darwin/arm64`、`darwin/amd64`、`linux/arm64`、`linux/amd64`の4組だけを扱う。`Windows`の導入経路や別のパッケージ管理形式を追加しない。
- `Formula`の更新は、GitHubの5アーカイブと`checksums.txt`の公開および検証が成功した後だけ行う。更新元はリリースアーカイブであり、ソースコードの再構築や別の依存関係取得ではない。
- `Cask`、npm、PyPI、リポジトリ内の独自インストーラーは`v1`の配布契約に含めない。

## 6. クリーン環境の導入・起動確認

品質保証担当は、既存のGo、Node.js、リポジトリ作業木、`.backlog/`を持たない使い捨ての`macOS`および`Linux`環境で、2節の4対象を確認する。リリース取得に必要なGitHubと`Homebrew`への通信以外に、アプリケーションの実行時通信を要求しない。

現時点では、所有者未指定の外部`Homebrew`導入経路とクリーンな`macOS`/`Linux`環境の導入・起動確認は未実装・未検証である。この節は受入れ契約として残す。5対象のリポジトリ内成果物の構築、展開、チェックサム、メタデータ、再現性の検証と、これらの独立証跡は完了しているが、外部導入境界の完了を代替しない。

### 6.1 `Homebrew`経由

導入は次の一コマンドで完了しなければならない。

```bash
brew install <owner>/tap/backlog
```

導入後、品質保証担当は次を確認する。

1. `backlog version --json`が成功し、`version`、`commit`、`build_time`を持つJSONを返す。
2. 一時ディレクトリを作業場所として`backlog init`を実行し、既定の`.backlog/backlog.db`を作成できる。
3. `backlog serve --addr 127.0.0.1:<port>`を起動し、ループバックの`GET /`へHTTP 200を返す。サーバー終了後、作業場所に予期しない配布管理ファイルを残さない。
4. `Formula`のテストは、インストールした`backlog`がリリース対象の版を返すことと、実行可能ファイルが対象`OS`の形式であることを確認する。

### 6.2 リリースアーカイブ経由

`Homebrew`を使わない利用者向けに、品質保証担当は各アーカイブを展開し、`checksums.txt`で検証してから、同じ`version`、`init`、`serve`の確認を行う。チェックサム不一致、対象外のアーカイブ名、対象外の実行環境は成功とみなさない。

## 7. 開発担当と品質保証担当の成果物

### 7.1 開発担当

- `.goreleaser.yaml`: 2節の5対象、構築条件、アーカイブ形式、命名、`checksums.txt`、ライセンスファイルを固定する。
- `.github/workflows/release.yml`: タグ検証、`make check`、`GoReleaser`実行、GitHubのリリース公開、失敗時停止を定義する。秘密情報をログへ出さない。
- `LICENSE`および`THIRD_PARTY_NOTICES`: 各アーカイブへ同じ内容を格納できる配布必須ファイルとする。
- 必要な開発者テスト: 構築設定、対象名、アーカイブ内容、チェックサム並び、`CGO_ENABLED=0`、`version --json`の埋め込み値を、外部サービスへ公開せず検査する。

### 7.2 品質保証担当

- `qa/stage7/REPORT.md`: 使用した版、対象、取得元、チェックサム結果、導入コマンド、起動結果、失敗時の診断を記録する。
- `qa/stage7/verify_stage7.go`または同等の再現可能な検証実体: 5対象のアーカイブとチェックサム、`Homebrew`の4対象、クリーン環境の`init`・`serve`・`GET /`を検証する。
- 品質保証担当は開発担当の構築設定や配布自動化を修正せず、不備はバックログへ起票する。実装所有者と独立した取得、展開、ハッシュ検証、起動判定を残す。

## 8. 完了条件

現時点の完了会計は、リポジトリ内の実装・独立受入れと、外部導入境界の未実装・未検証を分けて扱う。

1. 【リポジトリ内・実装／独立受入れ済み】`GoReleaser`設定と継続的インテグレーションが、2節の5対象だけを`CGO_ENABLED=0`で構築し、既存の`make check`を公開前に成功させる。
2. 【リポジトリ内・実装／独立受入れ済み】Gitタグ`v<major>.<minor>.<patch>`から、2節の5アーカイブと`checksums.txt`を正確な名前・内容・昇順で生成する。
3. 【リポジトリ内・実装／独立受入れ済み】各アーカイブに対象`OS`の`backlog`実行可能ファイル、`LICENSE`、`THIRD_PARTY_NOTICES`だけを含む最小配布構成を確認できる。
4. 【外部境界・未完了】GitHubのリリースを正本とし、分離した`Homebrew`の`Formula`が4つの`macOS`/`Linux`対象だけをリリースURLとチェックサムで導入できる。`Cask`、npm、PyPI、独自インストーラーは追加しない。`Formula`の外部所有者と公開先が未指定のため、導入確認は未実装・未検証である。
5. 【外部境界・未完了】クリーンな`macOS`/`Linux`環境で`brew install <owner>/tap/backlog`が一コマンドで成功し、`version --json`、`init`、ループバック限定の`serve`、`GET /`が成功する。実行環境と所有者が未指定のため、未実装・未検証である。
6. 【リポジトリ内証跡は完了、外部境界は未完了】品質保証担当が`qa/stage7/REPORT.md`へ5対象のチェックサム、アーカイブ、メタデータ、再現性、独立検査の証拠を記録し、開発担当とは独立した判定を行った。4対象の`Homebrew`導入とクリーン環境の起動証拠は外部境界の未実装・未検証により未完了である。
7. 【維持】段階6までのCLI契約と読み取り専用ウェブ画面を変更せず、`migrate`、復元、保持期間、圧縮、遠隔保存、署名、公証など、既存設計で延期した機能を公開しない。

したがって、段階7全体は外部の`Homebrew`導入経路とクリーン環境の導入・起動確認が未完了であり、完了とは扱わない。リポジトリ内の実装・独立受入れは完了として計上する。

この段階の完了後も、GitHubのリリースと`Homebrew`の`Formula`が同じ版・同じチェックサムを指し、再現可能な導入・起動確認を繰り返せることを維持する。
