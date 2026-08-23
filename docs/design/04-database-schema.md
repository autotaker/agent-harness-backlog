# データベース設計

## 1. 基本方針

- SQLiteを正本とする。
- `epics / backlogs / backlog_dependencies` が現在状態を表す。
- `backlog_events` はappend-onlyの監査ログとする。
- timestampはUTCのRFC 3339文字列で保存する。
- JSON payloadはSQLite JSON関数で問い合わせ可能なTEXTとして保存する。
- hard deleteを行わないため、foreign keyの削除動作は `RESTRICT` とする。

## 2. 初期DDL

```sql
PRAGMA foreign_keys = ON;

CREATE TABLE schema_migrations (
    version     INTEGER PRIMARY KEY,
    name        TEXT NOT NULL,
    checksum    TEXT NOT NULL,
    applied_at  TEXT NOT NULL
);

CREATE TABLE epics (
    id                  INTEGER PRIMARY KEY,
    title               TEXT NOT NULL
                        CHECK (length(trim(title)) BETWEEN 1 AND 200),
    short_description   TEXT
                        CHECK (
                            short_description IS NULL
                            OR length(short_description) <= 500
                        ),
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL
);

CREATE TABLE backlogs (
    id            INTEGER PRIMARY KEY,
    epic_id       INTEGER NOT NULL
                  REFERENCES epics(id) ON DELETE RESTRICT,

    title         TEXT NOT NULL
                  CHECK (length(trim(title)) BETWEEN 1 AND 200),
    description   TEXT NOT NULL DEFAULT ''
                  CHECK (length(description) <= 65536),

    status        TEXT NOT NULL
                  CHECK (status IN (
                      'open',
                      'in_progress',
                      'done',
                      'cancelled'
                  )),

    created_by    TEXT NOT NULL
                  CHECK (length(trim(created_by)) BETWEEN 1 AND 128),
    assignee      TEXT
                  CHECK (
                      assignee IS NULL
                      OR length(trim(assignee)) BETWEEN 1 AND 128
                  ),

    version       INTEGER NOT NULL DEFAULT 1
                  CHECK (version >= 1),

    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    closed_at     TEXT,

    CHECK (
        (status IN ('done', 'cancelled') AND closed_at IS NOT NULL)
        OR
        (status IN ('open', 'in_progress') AND closed_at IS NULL)
    )
);

CREATE TABLE backlog_dependencies (
    backlog_id     INTEGER NOT NULL
                   REFERENCES backlogs(id) ON DELETE RESTRICT,
    depends_on_id  INTEGER NOT NULL
                   REFERENCES backlogs(id) ON DELETE RESTRICT,
    created_by     TEXT NOT NULL
                   CHECK (length(trim(created_by)) BETWEEN 1 AND 128),
    created_at     TEXT NOT NULL,

    PRIMARY KEY (backlog_id, depends_on_id),
    CHECK (backlog_id <> depends_on_id)
);

CREATE TABLE backlog_events (
    id               INTEGER PRIMARY KEY,
    backlog_id       INTEGER NOT NULL
                     REFERENCES backlogs(id) ON DELETE RESTRICT,
    sequence         INTEGER NOT NULL CHECK (sequence >= 1),
    event_type       TEXT NOT NULL
                     CHECK (length(trim(event_type)) BETWEEN 1 AND 64),
    payload_version  INTEGER NOT NULL CHECK (payload_version >= 1),
    actor            TEXT NOT NULL
                     CHECK (length(trim(actor)) BETWEEN 1 AND 128),
    occurred_at      TEXT NOT NULL,
    payload          TEXT NOT NULL DEFAULT '{}'
                     CHECK (json_valid(payload)),

    UNIQUE (backlog_id, sequence)
);

CREATE INDEX idx_backlogs_epic_status
    ON backlogs(epic_id, status, id);

CREATE INDEX idx_backlogs_status_assignee
    ON backlogs(status, assignee, id);

CREATE INDEX idx_backlogs_updated_at
    ON backlogs(updated_at, id);

CREATE INDEX idx_dependencies_depends_on
    ON backlog_dependencies(depends_on_id, backlog_id);

CREATE INDEX idx_events_backlog_sequence
    ON backlog_events(backlog_id, sequence);

CREATE INDEX idx_events_type_time
    ON backlog_events(event_type, occurred_at, id);

CREATE INDEX idx_events_actor_time
    ON backlog_events(actor, occurred_at, id);

CREATE INDEX idx_events_time
    ON backlog_events(occurred_at, id);
```

## 3. 公開SQL view

物理テーブルは実装詳細とし、外部SQLでは次のviewを推奨する。

```sql
CREATE VIEW v_epics AS
SELECT
    e.id,
    e.title,
    e.short_description,
    e.created_at,
    e.updated_at,
    COUNT(b.id) AS backlog_count,
    COALESCE(SUM(CASE WHEN b.status = 'done' THEN 1 ELSE 0 END), 0) AS done_count,
    COALESCE(SUM(CASE WHEN b.status = 'cancelled' THEN 1 ELSE 0 END), 0) AS cancelled_count,
    CASE
        WHEN COUNT(b.id) = 0 THEN 'empty'
        WHEN SUM(CASE WHEN b.status IN ('done', 'cancelled') THEN 1 ELSE 0 END)
             = COUNT(b.id) THEN 'completed'
        ELSE 'active'
    END AS derived_state
FROM epics e
LEFT JOIN backlogs b ON b.epic_id = e.id
GROUP BY e.id;

CREATE VIEW v_backlogs AS
SELECT
    b.id,
    b.epic_id,
    e.title AS epic_title,
    b.title,
    b.description,
    b.status,
    CASE
        WHEN b.status <> 'open' THEN NULL
        WHEN EXISTS (
            SELECT 1
            FROM backlog_dependencies d
            JOIN backlogs dep ON dep.id = d.depends_on_id
            WHERE d.backlog_id = b.id
              AND dep.status <> 'done'
        ) THEN 'blocked'
        ELSE 'actionable'
    END AS availability,
    (
        SELECT COUNT(*)
        FROM backlog_dependencies d
        JOIN backlogs dep ON dep.id = d.depends_on_id
        WHERE d.backlog_id = b.id
          AND dep.status <> 'done'
    ) AS unsatisfied_dependency_count,
    b.created_by,
    b.assignee,
    b.version,
    b.created_at,
    b.updated_at,
    b.closed_at
FROM backlogs b
JOIN epics e ON e.id = b.epic_id;

CREATE VIEW v_backlog_dependencies AS
SELECT
    d.backlog_id,
    b.title AS backlog_title,
    d.depends_on_id,
    dep.title AS depends_on_title,
    dep.status AS depends_on_status,
    CASE WHEN dep.status = 'done' THEN 1 ELSE 0 END AS satisfied,
    d.created_by,
    d.created_at
FROM backlog_dependencies d
JOIN backlogs b ON b.id = d.backlog_id
JOIN backlogs dep ON dep.id = d.depends_on_id;

CREATE VIEW v_backlog_events AS
SELECT
    ev.id,
    ev.backlog_id,
    b.epic_id,
    b.title AS backlog_title,
    ev.sequence,
    ev.event_type,
    ev.payload_version,
    ev.actor,
    ev.occurred_at,
    ev.payload
FROM backlog_events ev
JOIN backlogs b ON b.id = ev.backlog_id;
```

## 4. 接続時PRAGMA

初期化・mutation用の書き込み可能接続では次を設定する。

```sql
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;
PRAGMA journal_mode = WAL;
PRAGMA synchronous = NORMAL;
```

queryおよびWeb用のread-only接続では、永続化済みのWAL設定を利用し、次だけを設定する。

```sql
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;
PRAGMA query_only = ON;
```

## 5. timestamp

- アプリケーション側で生成する。
- UTCへ正規化する。
- 固定ミリ秒で保存する。
- グローバルなイベント順序は `(occurred_at, id)` で決定する。
- 同一Backlog内の正しい順序は `sequence` で決定する。

## 6. migration

- migration SQLは連番とchecksumを持つ。
- バイナリへ `embed` する。
- 適用済みファイルのchecksumが異なる場合は破損として停止する。
- `backlog init` は最新schemaを作成する。
- `backlog migrate` は明示的に前進migrationを適用する。
- 通常コマンドは古いschemaを自動変更せず、migration要求を返す。
- migration前のbackupはraw file copyではなくSQLite backup APIまたは `VACUUM INTO` を使う。
