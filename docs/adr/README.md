# 設計判断記録（ADR）

| ADR | 判断 |
|---|---|
| [ADR-001](001-go.md) | Goを採用する |
| [ADR-002](002-pure-go-sqlite-driver.md) | CGO不要のSQLiteドライバーを使う |
| [ADR-003](003-projection-and-events.md) | 現在状態とイベントログを分離する |
| [ADR-004](004-four-lifecycle-states.md) | ライフサイクルを4状態へ限定する |
| [ADR-005](005-no-priority-or-label.md) | 優先順位とラベルを持たない |
| [ADR-006](006-same-epic-dag.md) | 依存関係を非巡回有向グラフとして同一エピック内に限定する |
| [ADR-007](007-sql-over-odata.md) | SQLを採用しODataを採用しない |
| [ADR-008](008-comments-as-events.md) | 自由コメントを独立イベントにする |
| [ADR-009](009-read-only-web-ui.md) | ウェブ画面は`v1`で読み取り専用にする |
| [ADR-010](010-github-releases-homebrew.md) | GitHubのリリースを正本、HomebrewのFormulaを導線にする |
| [ADR-011](011-unsigned-initial-release.md) | 初期版を未署名で配布する |
| [ADR-012](012-local-integer-ids.md) | バックログの識別子はデータベースローカル整数とする |
| [ADR-013](013-credentialless-github-to-homebrew-updates.md) | GitHubリリース後にHomebrew更新を手動で起動する |
| [ADR-014](014-yagni-v1-scope.md) | v1は要求された読み取り機能だけを持ち、互換性専用・自動回復専用の機能を持たない |
| [ADR-015](015-panic-and-pure-function-boundary.md) | 外部失敗は境界へ返し、内部不変条件だけをpanicにし、判断を純粋関数へ分離する |
| [ADR-016](016-task-commit-evidence.md) | 完了を最小のコミット証跡で検証する |
| [ADR-017](017-browser-e2e.md) | 読み取り専用ウェブ画面を実ブラウザーで検証する（統括役承認待ち草案） |
