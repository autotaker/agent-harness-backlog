# テスト・受け入れ条件

## 1. テスト戦略

| 層 | 主な対象 |
|---|---|
| Unit | 状態遷移、payload validation、ID解析、actor解決 |
| Repository integration | DDL、migration、transaction、view、JSON query |
| CLI integration | command、stdout/stderr、exit code、golden JSON |
| Concurrency | version conflict、busy retry、serve中のCLI mutation |
| Web | route、filter、HTML escape、read-only保証 |
| Release smoke | 各OS/archの起動、init、create、query、serve |

## 2. Domain unit test

### lifecycle

- `open -> in_progress` が成功する。
- blockedな `open` をstartできない。
- 他actorへassign済みのBacklogをstartできない。
- `in_progress -> done` が成功する。
- `open -> done` を拒否する。
- terminal状態から `reopen` できる。
- terminal状態のassignee変更を拒否する。

### dependency

- 自己依存を拒否する。
- cross-Epic依存を拒否する。
- 直接循環を拒否する。
- 3段以上の間接循環を拒否する。
- dependency先 `cancelled` を未充足として扱う。
- dependency先がすべて `done` のときactionableになる。

### event

- event typeごとのv1 payloadを受理する。
- 未知field、欠落field、不正enumを拒否する。
- comment本文の空文字と上限超過を拒否する。

## 3. DB integration test

- fresh DBへ全migrationが適用できる。
- migrationを二回実行しても結果が変わらない。
- checksum差分を検出する。
- foreign key violationを拒否する。
- mutation失敗時にprojectionとeventの両方がrollbackされる。
- `version == max(sequence)` が維持される。
- public viewが仕様通りの列を返す。
- WAL modeでserve readerとCLI writerが共存する。

## 4. Query security test

次を拒否する。

```sql
INSERT INTO backlogs ...;
UPDATE backlogs SET ...;
DELETE FROM backlogs;
DROP TABLE backlogs;
PRAGMA writable_schema = 1;
ATTACH DATABASE 'x' AS x;
SELECT 1; SELECT 2;
```

次を許可する。

```sql
SELECT * FROM v_backlogs;
WITH x AS (SELECT 1 AS n) SELECT n FROM x;
SELECT json_extract(payload, '$.body') FROM v_backlog_events;
```

## 5. CLI golden test

- table headerと列順
- JSON field名と型
- JSONLの一行一object
- CSV quote/newline
- error JSON
- exit code
- stdoutへ余計なlogを出さないこと

## 6. Web test

- Kanban/List/Timelineが同じDB内容を表示する。
- filterがURLへ反映される。
- `<script>` を含むtitle/commentが実行されず、文字列として表示される。
- POST/PUT/PATCH/DELETE APIが存在しない。
- non-loopback bindを拒否する。

## 7. v1受け入れシナリオ

```bash
backlog init
backlog epic create --title "認証対応" --json
backlog create --epic 1 --title "API調査" --json
backlog create --epic 1 --title "実装" --json
backlog dependency add 2 --on 1
backlog list --actionable --json
backlog start 1 --actor researcher
backlog comment 1 "仕様を確認" --kind progress --actor researcher
backlog complete 1 --actor researcher
backlog list --actionable --json
backlog start 2 --actor worker
backlog complete 2 --actor worker
backlog query 'SELECT * FROM v_backlog_events ORDER BY id' --json
backlog doctor
backlog serve --open
```

期待結果:

1. dependency追加後、1だけactionable。
2. 1の完了後、2がactionable。
3. 各mutationに対応するeventが存在する。
4. event sequenceはBacklogごとに連続する。
5. doctorが成功する。
6. Web UIの3viewで同じ内容を確認できる。

## 8. Definition of Done

- 全必須要件と受け入れシナリオが通る。
- race detectorとstatic analysisが通る。
- 各target archiveをCIで起動確認する。
- README、CLI help、schema documentが同期している。
- Release archiveにchecksum、license、third-party noticeが含まれる。
