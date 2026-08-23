---
name: agent-backlog-dogfooding
description: "Use when dogfooding Agent Backlog through ./bin/backlog: create or update Epics and Backlogs, exercise lifecycle and dependencies, run read-only queries, or inspect the local read-only Web UI."
---

# Agent Backlog Dogfooding

Use the repository's `./bin/backlog` CLI as the primary interface for local backlog operations. Keep mutations in the CLI; the Web UI is read-only.

## Before operating

- Run commands from the repository root. Normal dogfooding uses the default `.backlog/backlog.db`; do not add `--db` to ordinary project commands.
- If the default database does not exist yet, initialize it once with `./bin/backlog init`.
- If the binary is missing or stale, run `make build` first.
- For a destructive or disposable trial, use an isolated database instead of the project database:

  ```bash
  WORK="$(mktemp -d)"
  DB="$WORK/backlog.db"
  ./bin/backlog --db "$DB" init
  ```

- Use an explicit `--db` only for an isolated database or when intentionally operating on a different database. Global flags such as `--db`, `--actor`, and `--format` go before the command. `--json` may be used for machine-readable output.
- IDs are printed as `EP-<number>` and `BL-<number>`. Read IDs from command output instead of assuming numbers when using an existing database.
- Use an explicit actor for reproducible dogfooding, for example `--actor tester`.

## Core workflows

Create and update an Epic:

```bash
./bin/backlog epic create --title "MVP dogfooding" \
  --short-description "CLI acceptance checks" --json
./bin/backlog epic update EP-1 --title "MVP dogfooding complete" \
  --short-description "Updated description" --json
./bin/backlog epic show EP-1 --json
./bin/backlog epic list --json
```

Create, inspect, update, assign, and comment on a Backlog:

```bash
./bin/backlog create --epic EP-1 --title "Verify query" \
  --description "Run the read-only query path" \
  --actor tester --assignee tester --json
./bin/backlog show BL-1 --json
./bin/backlog update BL-1 --description "Updated acceptance note" --actor tester --json
./bin/backlog assign BL-1 tester --actor tester --json
./bin/backlog comment BL-1 "Checked manually" --actor tester --json
./bin/backlog list --epic EP-1 --format table
```

Use only the lifecycle commands; do not set an arbitrary status directly:

```bash
./bin/backlog start BL-1 --actor tester --json
./bin/backlog release BL-1 --actor tester --json
./bin/backlog complete BL-1 --actor tester --json
./bin/backlog cancel BL-1 --actor tester --reason "No longer needed" --json
./bin/backlog reopen BL-1 --actor tester --json
```

Add a dependency and observe `blocked`/`actionable` derivation:

```bash
./bin/backlog dependency add BL-2 --on BL-1 --actor tester --json
./bin/backlog dependency list BL-2 --format table
./bin/backlog list --blocked --format table
./bin/backlog complete BL-1 --actor tester --json
./bin/backlog list --actionable --format table
./bin/backlog dependency remove BL-2 --on BL-1 --actor tester --json
```

Dependencies must remain within one Epic. Self-dependencies and cycles are rejected. A blocked Backlog cannot be started until its dependencies are done.

## Read-only query and events

`query` accepts one `SELECT` or `WITH` statement only. Use the published views for stable dogfooding queries:

```bash
./bin/backlog query --format table \
  'SELECT id, epic_id, title, status, availability FROM v_backlogs ORDER BY id'
./bin/backlog query --json \
  'SELECT * FROM v_backlog_events ORDER BY occurred_at, id'
./bin/backlog events --epic EP-1 --format json
```

Use `--max-rows` when testing bounded output. Mutation SQL, DDL, `PRAGMA`, `ATTACH`, and multiple statements must be rejected; do not bypass the CLI with a writable SQLite connection.

## Read-only Web UI

Start the server on loopback only. From the repository root it uses the same default `.backlog/backlog.db` as the CLI:

```bash
./bin/backlog serve --addr 127.0.0.1:4783
curl http://127.0.0.1:4783/healthz
curl http://127.0.0.1:4783/api/v1/epics
curl http://127.0.0.1:4783/api/v1/backlogs
curl http://127.0.0.1:4783/api/v1/events
```

When using the optional isolated database, pass `--db "$DB"` to both the CLI and `serve` commands.

Use the browser for Kanban, Timeline, List, filters, and detail inspection. Do not expect POST/PUT/PATCH/DELETE endpoints; all updates belong in the CLI.

## Safety and reporting

- Treat the project database as real local state. Confirm the default path before mutations with `./bin/backlog --verbose list`; use explicit `--db` only when intentionally selecting another database.
- Keep successful data on stdout and diagnostics on stderr when scripting or recording evidence.
- Preserve command output, IDs, actor, and database path in a dogfooding report.
- If a command fails, report its exit code and whether it was an input, domain invariant, database, or server error. Do not work around a rejected lifecycle or dependency rule by editing SQLite directly.
