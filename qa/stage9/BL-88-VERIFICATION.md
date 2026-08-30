# BL-88 independent verification

Date: 2026-08-31
Reviewer: qa
Epic: EP-15
Backlog: BL-88
Integration HEAD at re-verification: 1c34b6c0901a8366edc117a19657a119afd7d08f

## Decision

Status: **passed**

The task-scoped commit-evidence behavior passed the independent disposable
Git/SQLite runner at the current built binary. The prior JSON-mode error
output defect is fixed in BL-90 and passed re-verification. This run reused
the stable qa actor and did not reuse the dev-1 implementation owner.

BL-88 was completed through the authorized lifecycle after the final
re-verification:

~~~
./bin/backlog --actor qa --json evidence add BL-88 --commit 1c34b6c0901a8366edc117a19657a119afd7d08f
exit=0; completion_evidence_recorded sequence=13
./bin/backlog --actor qa --json complete BL-88
exit=0; status=done; status_changed sequence=14
~~~

The recorded commit is the current HEAD and a strict descendant of this
cycle's original start_head. No QA Git commit was created.

## Contract review

The verification used the adopted
[ADR-016](../../docs/adr/016-task-commit-evidence.md) and
[task commit evidence design](../../docs/design/14-task-commit-evidence.md)
as the acceptance sources. The CLI error-output assertion additionally used
the general error contract in
[docs/design/06-cli-spec.md](../../docs/design/06-cli-spec.md), section 13.
The implementation plan and the repository testing/guideline indexes were
also checked before testing.

## Reproducible runner

The QA-owned runner is
[verify_task_commit_evidence.sh](verify_task_commit_evidence.sh). It creates
disposable repositories and databases below /private/tmp, performs all
mutations through ./bin/backlog except for direct insertion of one unknown
event into a disposable doctor fixture, and never commits in the primary
worktree.

Command:

~~~
bash qa/stage9/verify_task_commit_evidence.sh
~~~

Result from the final run:

~~~
exit=0
JSON_ERROR_OUTPUT=PASS
SHARED_WORKTREE_RULES=PASS explicit-path-staging-only
JSON_ERROR_CONTRACT_DEFECT=0
PASS BL-88 independent evidence contract runner
~~~

The final disposable run was rooted at
/private/tmp/agent-harness-bl88.Btyi1L.

## Acceptance coverage

| Area | Result | Evidence |
| --- | --- | --- |
| Commit evidence, multiple commits, minimal list payload, Git-free list | PASS | tracked-one; list remains identical with PATH= |
| none paths and allowed reasons | PASS | none-qa, none-read-only; both complete |
| One start_head per cycle | PASS | reopen/start cycle records a new HEAD; current-cycle list does not reuse old evidence |
| Full hash/object/strict descendant/current-HEAD reachability | PASS | short hash, missing object, same start, pre-start, and orphaned commit reject with unchanged state |
| Merge commit | PASS | first-parent merge commit records and completes |
| Append-only replacement | PASS | replacement; active list, --all, and done replacement preserve prior events |
| Multi-task hash relation | PASS | one shared commit is recorded for two tasks and both complete |
| Completion rejection | PASS | no current evidence, mixed none/commit, dirty/moved none, and unreachable stored commit reject without mutation |
| Clean worktree and HEAD == start_head for none | PASS | clean qa/read_only success; dirty and moved HEAD rejection |
| --file / --resolve-git absent | PASS | help omits both and command options return input rejection |
| Warning behavior and path union | PASS | JSON/table/--quiet; staged, unstaged, deleted, rename old-path, and untracked cases; warning is non-persistent |
| Git execution failure | PASS | start/add/complete with PATH= return code 6 and preserve state |
| Rollback/version/sequence | PASS | failed mutations preserve version/event count; successful events are contiguous and max sequence equals backlog version |
| Unknown events and doctor | PASS | raw event read remains available, evidence list ignores unknown event, doctor returns code 8/unknown without mutation |
| Shared worktree staging rules | PASS | runner uses explicit git add -- <paths> only; no whole-worktree staging |

## JSON error re-verification

BL-90 (Emit JSON error objects in JSON mode) is done. QA independently
reproduced the prior input/hash error against the fixed binary:

~~~
./bin/backlog --db <fixture-db> --actor qa --json evidence add BL-8 --commit <7-character-prefix>
exit=2
stdout: empty
stderr: {"error":{"code":2,"message":"invalid input: commit must be a complete commit hash"}}
~~~

This satisfies the requirement for one JSON error object on stderr while
keeping stdout empty. Doctor exit 8 remains the result-output exception and
passed in the same runner.

## Other verification commands

All commands were run against the current source at the re-verification HEAD
without changing production files:

~~~
make fmt-check                         PASS
GOCACHE=/private/tmp/agent-harness-bl88-gocache.UgN8Zb make vet
                                         PASS (sandbox stat-cache warning)
GOCACHE=/private/tmp/agent-harness-bl88-gocache.UgN8Zb make test
                                         PASS (all packages, including qa/stage9)
~~~

The default Go build cache was not writable in this sandbox, so the
task-specific cache under /private/tmp was used for vet and test.

## Scope and integrity

QA added only the two new files under qa/stage9/:

- qa/stage9/verify_task_commit_evidence.sh
- qa/stage9/BL-88-VERIFICATION.md

Existing qa/stage9/REPORT.md and qa/stage9/seed_fixture.go were not
modified. No files under internal/, cmd/, migrations/, tests/, docs/,
.agents/, .codex/, or bin/ were changed. No Git commit was created.
Backlog lifecycle/comments and defect filing were performed only through
./bin/backlog.
