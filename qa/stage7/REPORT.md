# `BL-59` 品質保証受入報告: `Homebrew Tap` とホステッド検査マトリクス

## 判定

`BL-59`は合格。公開済みの`autotaker/homebrew-tap`ブートストラップ・プルリクエスト、その`v0.1.1` `Formula`、最終の`GitHub`ホステッド検査マトリクスは、対象とした受入条件を満たす。これは未統合のブートストラップ`PR`とその証拠に対する受入れであり、次期リリースの割り当てと起動を実行済みとは扱わない。

## 公開対象と正確な識別子

- `Tap`リポジトリ: `autotaker/homebrew-tap`
- プルリクエスト: [#1](https://github.com/autotaker/homebrew-tap/pull/1)、先端は`bootstrap/v0.1.1`。確認時の状態は`OPEN`かつ`CLEAN`で、未統合だった。
- 最終`CI`実行: [33281656996](https://github.com/autotaker/homebrew-tap/actions/runs/33281656996)
- `Formula`: [`bootstrap/v0.1.1`の`Formula/backlog.rb`](https://github.com/autotaker/homebrew-tap/blob/bootstrap/v0.1.1/Formula/backlog.rb)
- リリース: [`v0.1.1`](https://github.com/autotaker/agent-harness-backlog/releases/tag/v0.1.1)
- チェックサム: [`checksums.txt`](https://github.com/autotaker/agent-harness-backlog/releases/download/v0.1.1/checksums.txt)

`Formula`の版はリテラル`0.1.1`であり、次の4つのリリース資産だけを参照する。各`URL`と`SHA-256`は公開済み`checksums.txt`の項目と一致した。

```text
https://github.com/autotaker/agent-harness-backlog/releases/download/v0.1.1/backlog_0.1.1_darwin_arm64.tar.gz
https://github.com/autotaker/agent-harness-backlog/releases/download/v0.1.1/backlog_0.1.1_darwin_amd64.tar.gz
https://github.com/autotaker/agent-harness-backlog/releases/download/v0.1.1/backlog_0.1.1_linux_amd64.tar.gz
https://github.com/autotaker/agent-harness-backlog/releases/download/v0.1.1/backlog_0.1.1_linux_arm64.tar.gz
```

## 受入れ証拠

以前に記録された独立検査はすべて合格した。

| 対象 | コマンドまたは確認内容 | 結果 |
| --- | --- | --- |
| `Formula`の書式と監査 | `brew style Formula/backlog.rb`、`Formula`に対する`brew audit` | `PASS` |
| リリース忠実性 | 4資産の`SHA-256`を`checksums.txt`および`Formula`の値と比較 | `PASS` |
| 導入と`Formula`試験 | `backlog`の`Homebrew`導入、`brew test backlog` | `PASS` |
| ローカル起動確認 | 導入済み`backlog version --json`、`init`、`serve`、`GET /` | `PASS`。予期しない実行時ネットワーク通信なし |
| ホステッド`CI` | 最終実行`33281656996` | `PASS`。下記の必須5検査すべてが合格 |

実行`33281656996`の必須検査はすべて成功した。

```text
formula-audit
smoke-macos-arm64  -> macos-14, arm64
smoke-macos-amd64  -> macos-15-intel, x86_64
smoke-linux-amd64  -> ubuntu-24.04, amd64
smoke-linux-arm64  -> ubuntu-24.04-arm, arm64
```

`Formula`更新作業手順の確認では、`PR`だけで更新する動作も確認した。`Formula`を`main`へ直接プッシュせず、自動マージを行わず、`Tap`の`main`保護には厳格な状態検査と管理者への強制を含む必須5コンテキストだけが設定されていた。`Cask`、`kakesu-dev`、自己ホステッド実行環境、`Tap`の`main`への直接更新は使っていない。

## 範囲限定の検証と範囲証明

今回の最終実行では、新しいネットワーク、ビルド、依存導入、その他の長時間処理を開始していない。上記の独立証拠を使い、短時間のローカル検査だけを行った。編集前のコマンドと結果は次のとおりである。

```text
git status --short
 M .github/workflows/release.yml
 M docs/impl-plan/07-distribution.md

./bin/backlog --verbose list
db: /Users/autotaker/git/agent-harness-backlog/.backlog/backlog.db
BL-59 ... in_progress ... qa

./bin/backlog --json show BL-59
status=in_progress, assignee=qa, availability=null, unsatisfied_dependency_count=0

./bin/backlog --json events --backlog BL-59
prior qa progress, root decisions for instances
01a04fea-b85d-7661-8cbb-74593aa601c6 and 01a04ff7-2998-7e62-b77b-d8f4b0fb2622
```

この報告書の編集後、`git status --short`、`git diff --name-only`、`git diff --check`を実行し、`qa/stage7/REPORT.md`だけが`QA`の成果物変更であることを確認した。次の既存変更は保持し、触れていない。

```text
M .github/workflows/release.yml
M docs/impl-plan/07-distribution.md
M qa/stage7/REPORT.md
```

## 制限と未完了条件

- `PR #1`は意図どおり未統合かつクリーンな状態である。以後のマージ判断は統括役が行う。この受入れではマージや`Tap`の`main`への直接プッシュをしていない。
- ソースリポジトリには`HOMEBREW_TAP_TOKEN`が設定されていない。そのため、ソース側の`repository_dispatch`経路と次期リリースの起動は利用者側の後続作業であり、実行済みとして扱っていない。
- ソース作業木の`.github/workflows/release.yml`と`docs/impl-plan/07-distribution.md`の変更は既存だった。`QA`はそれらを保持し、この報告書以外のソース、`Tap`、`Cask`、設定、文書を変更していない。

`dispatch`とトークンの未完了条件は、`BL-59`の範囲限定されたブートストラップ`PR`と最終ホステッド検査の受入れを不合格にはしない。ただし、次期リリース自動化を端から端まで完了したと主張する前に解消が必要である。
