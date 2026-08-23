# セキュリティ・運用・配布

## 1. DB配置

既定:

```text
<project-root>/.backlog/backlog.db
```

推奨 `.gitignore`:

```gitignore
.backlog/backlog.db
.backlog/backlog.db-shm
.backlog/backlog.db-wal
.backlog/backlog-backups/

```

- DBはruntime stateであり、Gitへcommitしない。
- Unixでは新規DBをmode `0600`、directoryを `0700` で作成する。
- 既存ファイルのpermissionを勝手に変更しない。

## 2. SQL queryの防御

- queryはread-only接続を使う。
- `query_only` を有効化する。
- statementを一つに限定する。
- extension loadingを無効化する。
- timeoutを設定し、必要に応じて `--max-rows` を指定できる。
- mutationは必ずdomain commandを経由する。

単純な先頭文字列判定だけを安全境界にせず、DB側read-only設定を最終防御とする。

## 3. Web server

- 既定は `127.0.0.1`。
- v1はremote bindを拒否する。
- 認証は持たない。
- reverse proxy配下で公開する運用はサポート外。
- Browser表示ではすべてのユーザー入力をescapeする。
- API responseは `application/json; charset=utf-8`。
- CSP、`X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer` を設定する。

## 4. backup

手動backup:

```bash
backlog backup --output .backlog/backlog-backups/backlog-20260823.db
```

- SQLite online backup APIまたは `VACUUM INTO` を使う。
- active WAL DBのmain fileだけを `cp` しない。
- migration前に自動backupを作る。
- retention管理はv1では利用者側に任せる。

## 5. logging

- 通常CLIは操作結果だけを出力する。
- `--verbose` でDB path、migration version、実行時間をstderrへ出す。
- description、comment、SQL全文をdebug logへ既定で残さない。
- Web access logはloopback requestのmethod/path/status/durationだけを記録する。

## 6. バイナリ配布

正本:

```text
Git tag
  -> CI build/test
  -> GoReleaser
  -> GitHub Releases
     - darwin-arm64
     - darwin-amd64
     - linux-arm64
     - linux-amd64
     - windows-amd64
     - checksums.txt
  -> Homebrew Tap update
```

### Homebrew

- CLIなのでCaskではなくFormulaを使う。
- 利用例:

```bash
brew install <owner>/tap/backlog
```

### npm / PyPI

- v1では配布しない。
- 将来 `npx` 導線が必要になった場合だけ、Release binaryを取得する薄いnpm launcherを追加する。
- npm packageを実装本体にはしない。

## 7. 署名

- 初期版は未署名で配布する。
- ReleaseにSHA-256 checksumを必須とする。
- macOS Developer ID署名とnotarizationは利用者数やGatekeeper問い合わせが増えた段階で追加する。
- Windows code signingも同様に後段とする。

## 8. build

推奨build option:

```bash
CGO_ENABLED=0 go build \
  -trimpath \
  -ldflags "-s -w -X main.version=${VERSION}" \
  ./cmd/backlog
```

- migrationとWeb assetを `embed` する。
- version、commit、build timeを `backlog version --json` で返す。
- reproducible buildを目標とする。

## 9. ライセンス

- プロジェクト本体はMITまたはApache-2.0を推奨する。
- GPL採用は不要。
- Release archiveへ `LICENSE` と `THIRD_PARTY_NOTICES` を含める。
- dependency更新時にlicense inventoryをCIで確認する。
