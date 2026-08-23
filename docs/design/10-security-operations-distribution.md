# セキュリティ・運用・配布

## 1. データベース配置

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

- データベースは実行時状態であり、Gitへコミットしない。
- Unix系オペレーティングシステムでは新規データベースをモード `0600`、ディレクトリを `0700` で作成する。
- 既存ファイルの権限を勝手に変更しない。

## 2. SQL問い合わせの防御

- 問い合わせは読み取り専用接続を使う。
- `query_only` を有効化する。
- SQL文を一つに限定する。
- 拡張機能の読み込みを無効化する。
- タイムアウトを設定し、必要に応じて `--max-rows` を指定できる。
- 更新操作は必ずドメインコマンドを経由する。

単純な先頭文字列判定だけを安全境界にせず、データベース側の読み取り専用設定を最終防御とする。

## 3. ウェブサーバー

- 既定は `127.0.0.1`。
- `v1` は外部アドレスへの待受を拒否する。
- 認証は持たない。
- リバースプロキシ配下で公開する運用はサポート外。
- ブラウザー表示ではすべてのユーザー入力をエスケープする。
- API応答は `application/json; charset=utf-8`。
- コンテンツセキュリティポリシー、`X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer` を設定する。

## 4. バックアップ

手動バックアップ:

```bash
backlog backup --output .backlog/backlog-backups/backlog-20260823.db
```

- SQLiteオンラインバックアップAPIまたは `VACUUM INTO` を使う。
- 稼働中のWALデータベースの主ファイルだけを `cp` しない。
- マイグレーション前に自動バックアップを作る。
- 保持期間の管理は `v1` では利用者側に任せる。

## 5. ログ出力

- 通常CLIは操作結果だけを出力する。
- `--verbose` でデータベースのパス、マイグレーションの版、実行時間を標準エラー出力へ出す。
- 説明、コメント、SQL全文をデバッグログへ既定で残さない。
- ウェブアクセスログはループバック要求のメソッド、パス、状態、所要時間だけを記録する。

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

### Homebrew向け導入

- CLIなのでCaskではなくFormulaを使う。
- 利用例:

```bash
brew install <owner>/tap/backlog
```

### npm / PyPI

- `v1` では配布しない。
- 将来 `npx` 導線が必要になった場合だけ、リリースバイナリを取得する薄いnpmランチャーを追加する。
- npmパッケージを実装本体にはしない。

## 7. 署名

- 初期版は未署名で配布する。
- リリースにSHA-256のチェックサムを必須とする。
- macOSのDeveloper ID署名と公証は利用者数やGatekeeperへの問い合わせが増えた段階で追加する。
- Windowsのコード署名も同様に後段とする。

## 8. ビルド

推奨ビルドオプション:

```bash
CGO_ENABLED=0 go build \
  -trimpath \
  -ldflags "-s -w -X main.version=${VERSION}" \
  ./cmd/backlog
```

- マイグレーションとウェブアセットを `embed` する。
- 版、コミット、ビルド時刻を `backlog version --json` で返す。
- 再現可能なビルドを目標とする。

## 9. ライセンス

- プロジェクト本体はMITまたはApache-2.0を推奨する。
- GPL採用は不要。
- リリースアーカイブへ `LICENSE` と `THIRD_PARTY_NOTICES` を含める。
- 依存関係更新時にライセンス一覧を継続的インテグレーションで確認する。
