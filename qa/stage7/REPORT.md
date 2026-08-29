# 段階7リリース成果物 独立受け入れ報告

## 判定

**合格**。前回の不合格原因だった通知本文12件を修復後、上流ライセンス16件の空白正規化比較、変異回帰、5対象の依存木・ビルド・メタデータ・アーカイブ・チェックサム・再現性、生成・移植ソース監査、リリース自動化、構文、`package-lock.json`、リポジトリ検査を独立に再実行し、すべて合格した。`BL-51`の受け入れ条件を満たしたため、最終確認後に完了操作を行う。

実装担当とは別の安定実行者`qa`として、`BL-49`の成果物、リポジトリの設計契約、モジュールキャッシュ、生成した一時ビルドを独立に確認した。生成物は一時領域だけに置き、リポジトリでは本報告書だけを更新した。`BL-40`と`BL-48`の前回品質保証引き継ぎ、前回の中断・判断待ち引き継ぎ、今回の再接続を参照した。今回の受け入れ条件との差分は、`BL-52`の通知修復と`BL-53`の16件比較・変異回帰追加後に、全検査を再実行することである。

### 前回の不合格履歴

前回は、通知本文が上流ライセンスを忠実に再現せず、リリース前検査もその差分を検出しなかったため、`BL-51`を不合格として完了しなかった。11件では`MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE`が`MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE`に変わり、`modernc.org/sqlite`の`SQLITE-LICENSE`では`and so the licenses`が`and the licenses`になっていた。対象ファイルは次の12件である。

```text
github.com/google/uuid/LICENSE
github.com/remyoudompheng/bigfft/LICENSE
golang.org/x/exp/LICENSE
golang.org/x/sys/LICENSE
modernc.org/libc/LICENSE
modernc.org/libc/LICENSE-GO
modernc.org/mathutil/LICENSE
modernc.org/memory/LICENSE
modernc.org/memory/LICENSE-GO
modernc.org/memory/LICENSE-MMAP-GO
modernc.org/sqlite/LICENSE
modernc.org/sqlite/SQLITE-LICENSE
```

`BL-52`はこの12件を上流モジュールキャッシュの本文へ修復して完了し、`BL-53`は通知16件の空白正規化比較と変異回帰を追加して完了した。今回の再受け入れでは、両方の修正を独立に検証した。

## 対象と実行環境

確認した実装・設定・成果物は次のとおりである。

- リリース設定: `.goreleaser.yaml`
- リリース自動化: `.github/workflows/release.yml`
- ライセンス: `LICENSE`
- 依存通知: `THIRD_PARTY_NOTICES`
- 追加検査: `tools/build-tests/release-artifacts.test.js`
- Node.js設定: `package.json` と `package-lock.json`

実行環境は`Go 1.26.5 darwin/arm64`、`Node.js v24.1.0`、`npm 11.3.0`である。`package.json`が要求する`npm@11.18.0`とはnpmの小版が異なるため、依存導入の確認結果にはこの制約を付記する。ローカルには`GoReleaser`がなく、`Homebrew`、`Docker`、`tar`、`zip`、`unzip`、`shasum`は利用できた。`yq`は利用できなかった。

## 対象行列と成果物名

設定を読み取り、独立スクリプトで各環境を2回ビルドした。期待する対象は次の5つだけであり、`windows/arm64`は対象外である。

| 対象 | 成果物名 | 形式 | 独立結果 |
|---|---|---|---|
| `darwin/arm64` | `backlog_1.2.3_darwin_arm64.tar.gz` | `tar.gz` | `PASS` |
| `darwin/amd64` | `backlog_1.2.3_darwin_amd64.tar.gz` | `tar.gz` | `PASS` |
| `linux/amd64` | `backlog_1.2.3_linux_amd64.tar.gz` | `tar.gz` | `PASS` |
| `linux/arm64` | `backlog_1.2.3_linux_arm64.tar.gz` | `tar.gz` | `PASS` |
| `windows/amd64` | `backlog_1.2.3_windows_amd64.zip` | `zip` | `PASS` |

`1.2.3`は独立ビルドで固定した検査用バージョンであり、公開済み版を意味しない。全アーカイブは最上位ディレクトリを持ち、その直下にUnix系では`backlog`、Windowsでは`backlog.exe`、`LICENSE`、`THIRD_PARTY_NOTICES`だけを含むことを確認した。5行の`SHA-256`チェックサムはアーカイブ名の昇順、英小文字16進数64桁、二つの空白、ファイル名の形式で生成され、照合に合格した。

## ライセンスとアーカイブ同梱

`LICENSE`の著作権者は`Taku Terao`で、本文は`Apache License 2.0`の形式である。5つの一時アーカイブの構成を個別に検査し、両方の通知ファイルが全対象に入ることを確認した。代表して`darwin/arm64`の`tar.gz`と`windows/amd64`の`zip`から展開した`LICENSE`と`THIRD_PARTY_NOTICES`は、リポジトリの同名ファイルとバイト列が一致した。この同梱とコピーの検査は`PASS`である。

上流モジュールから解決した16個のライセンス関連ファイルはすべて存在し、空白正規化後の本文比較に全件合格した。修復内容には11件の`MERCHANTABILITY AND FITNESS`復元と、`modernc.org/sqlite`の`SQLITE-LICENSE`における`and so the licenses`復元が含まれる。この本文比較は`PASS`である。`LICENSE`は`Taku Terao`の著作権表示と`Apache License 2.0`を維持している。

## 依存木と通知の網羅性

各対象について、次の読み取り専用条件で`go list -mod=readonly -deps`を実行し、対象ごとのモジュール集合を独立に導出した。

```text
CGO_ENABLED=0 GOFLAGS=-mod=readonly GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local GOWORK=off go list -mod=readonly -deps ./cmd/backlog
```

5対象の依存木の和集合は11モジュールで、対象間のバージョンは一致した。`THIRD_PARTY_NOTICES`のモジュール一覧、バージョン、根拠ファイルの有無も照合し、集合とバージョンの検査は`PASS`である。通知本文16件の忠実性検査も`PASS`である。

確認したモジュールは次のとおりである。

```text
github.com/dustin/go-humanize v1.0.1
github.com/google/uuid v1.6.0
github.com/mattn/go-isatty v0.0.20
github.com/ncruces/go-strftime v0.1.9
github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec
golang.org/x/exp v0.0.0-20250620022241-b7579e27df2b
golang.org/x/sys v0.34.0
modernc.org/libc v1.66.3
modernc.org/mathutil v1.7.1
modernc.org/memory v1.11.0
modernc.org/sqlite v1.38.2
```

## 生成・移植ソースの監査

依存木から到達するGoソースを上流モジュールのバージョン付きディレクトリへ解決し、空ファイルでないこと、モジュール根の外へ逸脱していないこと、ライセンス関連ファイルが存在することを確認した。監査対象は325件のリンク参照、実ファイルは200件で、内訳は`modernc.org/libc`が247参照、`modernc.org/memory`が25参照、`modernc.org/sqlite`が53参照である。特に`modernc.org/sqlite`の生成・移植ソースも根のライセンスファイルだけに限定せず確認し、到達性と帰属の目印を確認した。この監査は`PASS`である。

## バイナリメタデータと再現性

各対象は`CGO_ENABLED=0`、`-trimpath`、固定したバージョン・コミット・ビルド時刻を指定して2回ずつ作成し、バイト列を比較した。5対象すべてで再現性が`PASS`となった。各バイナリに対して`go version -m`を実行し、対象の`GOOS`、`GOARCH`、`CGO_ENABLED`、`-trimpath`相当の情報と、その対象の依存バージョンがメタデータに含まれることを確認した。5対象すべてでメタデータ検査も`PASS`である。

実際の`GoReleaser`実行は、ローカルツールがないため実施できなかった。代わりに設定を静的に照合し、同じ入力条件で作ったバイナリと一時アーカイブについて、名前、配置、チェックサム、再現性を独立に検査した。

## リリース自動化と保護条件

次の検査は`PASS`である。

- `release.yml`の`YAML`構文、埋め込みシェルの構文、参照ファイルの存在を確認した。
- `release-artifacts.test.js`の`JavaScript`構文を確認した。
- タグ形式`v<major>.<minor>.<patch>`の受理・拒否を一時Gitリポジトリで確認した。
- 既定ブランチの先祖関係と、`git status --porcelain`によるクリーンツリー保護を一時Gitリポジトリで確認した。
- 依存取得、成果物検査、`make check`、`make build`、`GoReleaser`の設定検査、公開処理の順序と参照先を確認した。
- `npm ci --ignore-scripts --dry-run --offline`を実行し、`package-lock.json`が変更されないことを確認した。
- リポジトリ対象ファイルの末尾空白と`git diff --check`を確認した。

リリース自動化は、依存木・バージョン・根拠ファイル・帰属目印を検査してから公開処理へ進む。`node --test tools/build-tests/release-artifacts.test.js`は通知16件を上流ファイルと空白正規化後に比較し、修復済み本文を`PASS`と判定した。11件の保証文変異とSQLite本文変異を一時的に適用した独立回帰でも、すべて不一致として拒否された。これにより、`BL-53`の通知本文検査不足は解消済みであり、`BL-53`は完了している。

`Homebrew`の実インストール確認は、設定上の配布先が外部境界であり、所有者や公開タップが指定されていないため実施していない。ローカルの`Homebrew`コマンドが利用可能であることだけを確認した。初回版を署名なしで配布する方針は`docs/adr/011-unsigned-initial-release.md`に沿うため、今回の判定を阻害しない。

## 実行コマンド

主要な独立検査とリポジトリ検査に使ったコマンドは次のとおりである。ビルドと展開の一時生成物、Goキャッシュ、リンターキャッシュは`/tmp`に置き、終了後に削除した。

```text
GOCACHE=/tmp/agent-harness-bl51-stage1-cache GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local GOWORK=off GOFLAGS=-mod=readonly node -
GOCACHE=/tmp/agent-harness-bl51-stage2-cache GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local GOWORK=off GOFLAGS=-mod=readonly node -
GOCACHE=/tmp/agent-harness-bl51-resume-focused-cache-2 GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local GOWORK=off GOFLAGS=-mod=readonly node --test tools/build-tests/release-artifacts.test.js
GOCACHE=/tmp/agent-harness-bl51-final-make-cache GOLANGCI_LINT_CACHE=/tmp/agent-harness-bl51-final-lint-cache GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local GOWORK=off GOFLAGS=-mod=readonly make check
npm run lint:docs
npm run test:docs
npm ci --ignore-scripts --dry-run --offline
node --check tools/build-tests/release-artifacts.test.js
ruby -e 'require "yaml"; YAML.parse_file(".github/workflows/release.yml")'
git diff --check
```

段階1と段階2の`node -`は、各段階の独立検査スクリプトを標準入力へ渡す実行である。全追加検査は終了コード0だった。`make check`は8件中8件、文書テストは9件中9件が合格した。ただし、`make check`中に既存のGoモジュールキャッシュへ一時的な統計ファイルを書けない旨の診断が出た。これは隔離された実行環境のキャッシュ権限制約であり、検査自体は終了コード0で完了した。依存木、上流ライセンス、ソース監査、2回ビルド、展開、チェックサム、メタデータ、タグ保護については別の一時領域を使う独立スクリプトでも確認した。

## バックログと残存リスク

- `BL-51`: `done`。全受け入れ検査と報告書更新を完了した。
- `BL-52`: `done`、担当者`dev-1`。上流ライセンス16件の修復を完了した。
- `BL-53`: `done`、担当者`dev-1`。通知16件比較と変異回帰を完了した。

残存する実行環境上の制約は、`GoReleaser`不在、`npm`の要求版との差、`Homebrew`の外部配布先未指定、Goモジュールキャッシュの権限制約である。これらは今回の独立判定を阻害しなかったが、実際の公開環境では再確認する。

## 推奨する次の行動

統括役が最終作業木と変更範囲を確認し、`BL-51`を完了にする。以後の公開前には、`BL-53`の16件本文比較と変異回帰を含む検査、5対象のビルド・アーカイブ・メタデータ・チェックサム・構文検査を維持する。
