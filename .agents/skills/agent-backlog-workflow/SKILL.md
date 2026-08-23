---
name: agent-backlog-workflow
description: "Track and coordinate repository work through ./bin/backlog, including root prioritization, peer-agent self-filing, lifecycle updates, dependencies, queries, and read-only Web inspection."
---

# Agent Backlog Workflow

Use the repository's `./bin/backlog` CLI as the shared work system for root, tech-lead, dev, and QA. Keep mutations in the CLI; the Web UI and arbitrary SQL query path are read-only.

## Coordination contract

- Root records the user request, selects the active Epic and Backlog, decides execution priority, and supplies each agent with an actor identity and current IDs.
- Tech-lead, dev, and QA are peer artifact owners. Each role changes its assigned artifacts directly and reports to root; peers do not direct one another.
- Any peer may create an Epic or Backlog without prior approval when it discovers distinct work that should not be hidden in a handoff.
- Leave a self-filed Backlog `open` and unassigned. Do not start it until root selects it for execution.
- Root expresses priority through triage, assignment, and dispatch order. Agent Backlog v1 has no priority field; never use dependency as a priority substitute.
- Root-only priority is an agent-governance rule, not a current CLI authorization boundary. The CLI does not authenticate actor roles; track any proposed technical enforcement as separate product work.
- After root dispatches an item, its owner may run lifecycle commands, add comments, and complete it after the assigned artifacts and checks are finished.
- Include the current ID and every created or updated ID in the agent handoff.
- Artifact write scopes do not block authorized control-plane actions. An agent may use `./bin/backlog` to update the discovered project `.backlog/backlog.db` and SQLite-managed WAL/SHM for this workflow, but must never edit those files directly or treat the exception as source-file authority.

## Before operating

- Run commands from the repository root and normally use the discovered `.backlog/backlog.db`; do not add `--db` to ordinary project commands.
- Confirm the selected database before mutation with `./bin/backlog --verbose list`.
- If the default database does not exist, initialize it once with `./bin/backlog init`.
- If the binary is missing or stale, run `make build` first.
- Global flags such as `--actor`, `--db`, and `--format` go before the command. Use the stable actor identity supplied by root, such as `tech-lead`, `dev-1`, or `qa`.
- Read IDs from command output. Do not assume `EP-<number>` or `BL-<number>` values in an existing database.

Use an isolated database only for destructive or disposable workflow tests:

```bash
WORK="$(mktemp -d)"
DB="$WORK/backlog.db"
./bin/backlog --db "$DB" init
```

## Root triage and dispatch

Create an Epic and the initial work item when no suitable records exist:

```bash
./bin/backlog --actor root --json epic create \
  --title "CLI self-documentation" \
  --short-description "Expose implemented CLI behavior through help"

./bin/backlog --actor root --json create --epic EP-1 \
  --title "Implement human-readable help" \
  --description "Design, implement, and verify CLI help"
```

Root selects work by assigning and dispatching it. Root may start it before dispatch, or explicitly authorize the assigned peer to start it:

```bash
./bin/backlog --actor root --json assign BL-1 dev-1
./bin/backlog --actor dev-1 --json start BL-1
```

Do not encode priority with dependency, title prefixes, labels, or undocumented fields. Use dependency only for a real prerequisite.

## Peer-agent self-filing

Before filing, inspect the relevant Epic and existing open work to avoid duplicates:

```bash
./bin/backlog --format table epic list
./bin/backlog --format table list --epic EP-1
```

Create a narrowly scoped, open, unassigned item. The description should state the evidence, impact, and recommended next action:

```bash
./bin/backlog --actor qa --json create --epic EP-1 \
  --title "Cover unknown help topic" \
  --description "Evidence: unknown topics are untested. Impact: exit-code regressions may pass unnoticed. Recommended: add an acceptance case."
```

If no Epic fits the discovered work, the peer may create one and report both IDs. Self-filing grants authority only to record the work; root still decides whether and when it runs.

When a discovery relates to the current assignment, comment on the current item with the new ID:

```bash
./bin/backlog --actor qa --json comment BL-1 "Filed follow-up BL-2 for the uncovered error path"
```

## Assigned-work lifecycle

Use only lifecycle commands; do not set status directly:

```bash
./bin/backlog --actor dev-1 --json start BL-1
./bin/backlog --actor dev-1 --json comment BL-1 "Implemented assigned artifacts; running validation"
./bin/backlog --actor dev-1 --json complete BL-1
```

Use `release`, `cancel`, or `reopen` only when their domain meaning applies. A blocked item cannot be started until its dependencies are done. Dependencies must stay within one Epic and cannot be self-referential or cyclic.

```bash
./bin/backlog --actor tech-lead --json dependency add BL-2 --on BL-1
./bin/backlog --format table dependency list BL-2
```

## Inspection and reporting

Use published views for stable read-only queries:

```bash
./bin/backlog --format table query \
  'SELECT id, epic_id, title, status, availability, assignee FROM v_backlogs ORDER BY id'
./bin/backlog --format json events --epic EP-1
```

For visual inspection, run `./bin/backlog serve --addr 127.0.0.1:4783`. Do not expect Web mutation endpoints.

- Treat the default database as real project state.
- Report control-plane mutations under `backlog_activity`, not `files_changed`.
- Keep successful data on stdout and diagnostics on stderr.
- Preserve IDs, actor, database path, lifecycle actions, and command evidence in the handoff.
- If a command fails, report its exit code and classify the failure. Do not bypass a rejected rule by editing SQLite directly.
