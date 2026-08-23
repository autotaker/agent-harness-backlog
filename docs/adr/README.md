# 設計判断記録（ADR）

| ADR | 判断 |
|---|---|
| [ADR-001](001-go.md) | Goを採用する |
| [ADR-002](002-pure-go-sqlite-driver.md) | CGO不要のSQLite driverを使う |
| [ADR-003](003-projection-and-events.md) | 現在状態とイベントログを分離する |
| [ADR-004](004-four-lifecycle-states.md) | lifecycleを4状態へ限定する |
| [ADR-005](005-no-priority-or-label.md) | priorityとlabelを持たない |
| [ADR-006](006-same-epic-dag.md) | dependencyはDAGとして同一Epic内に限定する |
| [ADR-007](007-sql-over-odata.md) | SQLを採用しODataを採用しない |
| [ADR-008](008-comments-as-events.md) | 自由コメントを独立イベントにする |
| [ADR-009](009-read-only-web-ui.md) | Web UIはv1で読み取り専用にする |
| [ADR-010](010-github-releases-homebrew.md) | GitHub Releasesを正本、Homebrew Formulaを導線にする |
| [ADR-011](011-unsigned-initial-release.md) | 初期版を未署名で配布する |
| [ADR-012](012-local-integer-ids.md) | Backlog IDはDBローカル整数とする |

