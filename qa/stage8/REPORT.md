# BL-71 QA acceptance report: fail-closed YAGNI Tap workflow

## Verdict

**PASS for BL-71.** The current Tap working-tree implementation from BL-70 satisfies
the approved fail-closed/YAGNI boundary: it performs one-attempt public reads, stops on
failure, and has no automatic retry, fallback, fail-open, branch/PR recovery, or reuse
logic. The public bootstrap PR and its required checks remain green and protected. QA
did not dispatch a workflow, push, merge, change GitHub settings, or edit production,
source, or Tap files.

The public PR is intentionally recorded separately from the local acceptance subject:
PR #1 remains at committed bootstrap
ab677206b2cfdb4955e6589c7f58e3e7057c9a35, while BL-70's reduced workflow and README
are uncommitted working-tree changes in the Tap checkout. The hosted result proves the
committed bootstrap baseline; the YAGNI reduction is proven below by local static
inspection and bounded emulation. Root must preserve the BL-70 diff when preparing the
human-reviewed PR update and rerun the required checks before merging.

## Scope, lifecycle, and acceptance delta

- Repository: /Users/autotaker/git/agent-harness-backlog.
- Independent Tap checkout: /Users/autotaker/git/homebrew-tap.
- Backlog: BL-71 in EP-13, assigned to stable actor qa.
- WARMUP: root recorded reuse of the stable qa actor after BL-70, independently from
  dev-1, with QA-only evidence scope and no external dispatch/write authority.
- Predecessor handoff: BL-70 (dev-1) completed after removing retry, Retry-After,
  multi-attempt, and branch/PR recovery paths; its implementation scope was the Tap
  workflow and the manual failure/rerun README wording.
- Acceptance delta from BL-64: BL-69's root-approved YAGNI decision removes the prior
  retry/recovery contract. Backward compatibility is not a default; no fallback,
  fail-open behavior, automatic retry, or automatic recovery is permitted until a
  concrete incident or need exists. A human rerun of the same workflow_dispatch tag is
  operational procedure, not workflow fallback.
- Lifecycle commands used:

  ./bin/backlog --actor qa --json start BL-71
  ./bin/backlog --actor qa --json comment BL-71 "..." --kind progress
  ./bin/backlog --actor qa --json complete BL-71

  The start and progress events were recorded by actor qa. Final completion is recorded
  after this report's scope proof. No defect item was required.

## Source release boundary

The local and public source .github/workflows/release.yml checks passed:

- YAML parsed successfully.
- No repository_dispatch, HOMEBREW_TAP_TOKEN, PAT, Tap repository reference, or
  automatic Tap notification is present.
- Existing tag validation, documentation/tooling and Go checks, build, GoReleaser
  validation, and release publication behavior remain.
- Publish the GitHub release is the final step. Its token is the normal
  secrets.GITHUB_TOKEN used by GoReleaser, not a Tap synchronization credential.
- The public content scan showed the same publication tail.
- The source release workflow has no QA checkout diff, so QA did not alter it.

## Public PR, hosted checks, and protection

Bounded read-only GitHub API inspection returned:

| Item | Observed result |
| --- | --- |
| PR #1 | OPEN, base main, head bootstrap/v0.1.1 at ab677206b2cfdb4955e6589c7f58e3e7057c9a35 |
| Merge state | merged_at null, auto_merge null, mergeable_state blocked |
| Hosted run | 33287827511, pull_request, completed success, attempt 1, same head SHA |
| Required review | 1 approval |
| Required status checks | formula-audit, smoke-macos-arm64, smoke-macos-amd64, smoke-linux-amd64, smoke-linux-arm64 |
| Protection | strict checks, enforce_admins true, force pushes disabled, deletions disabled |

All five jobs in run 33287827511 completed successfully in the GitHub Actions group:

- formula-audit: GitHub Actions 1000002963
- smoke-macos-arm64: GitHub Actions 1000002960, mapped to macos-14
- smoke-macos-amd64: GitHub Actions 1000002962, mapped to macos-15-intel
- smoke-linux-amd64: GitHub Actions 1000002961, mapped to ubuntu-24.04
- smoke-linux-arm64: GitHub Actions 1000002964, mapped to ubuntu-24.04-arm

The runner-label mapping and required-check contract are also recorded in the revised
ADR/Stage 7 plan and prior independent Stage 7 evidence. There is no direct main push,
merge, or automerge.

## Reduced workflow acceptance

The current Tap workflow is
/Users/autotaker/git/homebrew-tap/.github/workflows/update-formula.yml.

### Trigger, input, source, permissions, and concurrency

- workflow_dispatch is the only trigger; there is no push, repository_dispatch,
  schedule, webhook, or source-side trigger.
- The only input is required string tag; validation is exact
  ^v[0-9]+\.[0-9]+\.[0-9]+$.
- SOURCE_REPOSITORY is fixed to public autotaker/agent-harness-backlog; no source
  repository or release is selected from user input.
- The Tap job uses only contents: write and pull-requests: write, with GH_TOKEN bound
  to github.token. No HOMEBREW_TAP_TOKEN, PAT, GitHub App, secret token, or
  source-repository write credential is present.
- Concurrency is fixed group backlog-formula-update with cancel-in-progress false; it
  does not implement a workflow queue or recovery path.

### One-attempt, fail-closed reads

The release API read, checksums.txt read, each of the five archive reads, open-PR read,
and main fetch are direct commands under set -euo pipefail. Each has one execution
path. The reduced workflow contains no public_fetch or public_gh_api helper,
Retry-After, sleep, wait array, attempt loop, retry status handling, fallback,
fail-open path, or automatic recovery.

The bounded static scan passed for all forbidden recovery markers and for old state=all,
compare, parent, content-revalidation, and existing-branch fetch/switch paths. The only
textual reuse match is the intentional rejection diagnostic “refusing to reuse it”; no
reuse action exists.

Release and asset validation is fail closed:

1. The tag, release tag name, draft=false, prerelease=false, and nonempty publication
   time must match.
2. The release must contain exactly five versioned archives plus exactly one
   checksums.txt; sorted name/count comparison rejects missing, duplicate, extra, or
   mixed-version assets.
3. checksums.txt must have exactly five ordered lines, each with a lowercase 64-digit
   SHA-256, two ASCII spaces, and the corresponding archive name.
4. All five downloaded archives are hashed and compared to those lines; any curl,
   JSON, checksum, or SHA failure stops the job.

Bounded emulation of the actual branch guard produced:

- git ls-remote status 2 (no matching branch): proceed to new-branch path.
- status 0 (branch exists): reject and fail closed.
- status 128 (API/network error): reject and fail closed.

Therefore an API/network error cannot be interpreted as branch absence. No real
workflow was run and no remote branch or PR was created.

### Formula, version, branch, and PR guards

- The Formula guard requires exactly four URL/SHA pairs, one common current version,
  exactly darwin_amd64, darwin_arm64, linux_amd64, and linux_arm64 archive names, and
  rejects equal or older requested versions.
- It rejects any other open automation/backlog-* update PR and rejects an open PR on
  the requested branch.
- It rejects an existing dedicated branch. It does not scan all PR history and does
  not inspect/revalidate branch parents, compare results, or branch contents for
  recovery. A same-open-PR match is never idempotent success.
- On a clean status, it fetches current origin/main, creates only
  automation/backlog-<version>, copies the deterministic candidate into
  Formula/backlog.rb, rejects a no-op, commits the Formula-only change, pushes the
  dedicated branch non-force, and creates a PR targeting main.
- There is no direct main push, force push, automatic merge, branch reuse, PR reuse,
  recovery, automatic restart, or automatic retry.

## Manual operator documentation and governing documents

Tap README.md identifies the release-tag creator, Actions > Update Formula, Run
workflow, default main, the exact published tag in the required tag field, the
resulting PR, possible GITHUB_TOKEN workflow-check approval, and protected merge after
required checks and human review. It explicitly says a failure stops, the cause must
be diagnosed/resolved, and the same tag must then be manually rerun.

Revised ADR-013 and Stage 7 plan independently state that manual dispatch is the sole
synchronization start; no source notification or synchronization credential is used;
one failed public read stops without retry or Retry-After handling; existing branches
and PRs are rejected rather than reused or recovered; a human same-tag rerun is
operator procedure, not workflow fallback; and fixed concurrency, tokenless Tap
GITHUB_TOKEN, PR-only write, required checks, human review, and protection remain.

## Formula and prior independent distribution evidence

The current Formula remains version 0.1.1 and the fresh local static fidelity check
passed. Its exact four target pairs are:

| Target | Archive | SHA-256 |
| --- | --- | --- |
| darwin_arm64 | backlog_0.1.1_darwin_arm64.tar.gz | 3bf748392762ed7ab2f906645ae0eb5f188684afb356312b10117f54c0bdfb43 |
| darwin_amd64 | backlog_0.1.1_darwin_amd64.tar.gz | 196e15ccf9c3245144d77eb1a2b0acc1d5f6909be1edc7178e3e4817275cf10d |
| linux_arm64 | backlog_0.1.1_linux_arm64.tar.gz | 2478ca1748c158b3ceb54b01d98639ccc15eb37b2eca4a3ccbeebb10c410a02c |
| linux_amd64 | backlog_0.1.1_linux_amd64.tar.gz | ece6e40836dd59698fe46845e96df3c2de28033fecdcb5e176a54afabde4f0ad |

The release set is the exact five archives darwin_amd64, darwin_arm64, linux_amd64,
linux_arm64, and windows_amd64.zip, plus checksums.txt; the Formula references only
the four Homebrew targets. Prior independent evidence in qa/stage7/REPORT.md records
the published v0.1.1 URL/checksum comparison as PASS, including brew style, strict
online brew audit, Homebrew install, brew test backlog, version --json, init,
loopback serve/GET, and local smoke. The Formula is unchanged from the accepted
bootstrap commit. A fresh public checksum curl was not repeated because the bounded
sandbox blocked github.com; the exact Stage 7 evidence was preserved and cited rather
than extending this acceptance with a new network operation.

## Non-mutating tests and failure paths

Passed bounded checks:

- Ruby YAML.parse_file of update-formula.yml.
- All embedded workflow run blocks through bash -n.
- YAGNI forbidden-marker and old recovery-path static scan.
- Retained trigger, permission, branch, and PR guard static scan.
- Branch status 0/2/128 fail-closed emulation.
- Formula v0.1.1 four-target URL/SHA static fidelity.
- Source release YAML/coupling scan.
- Source and Tap git diff checks.
- Bounded read-only GitHub PR, run, and protection inspection.
- Prior Stage 7 brew/install/test/local-smoke evidence cited.

No live workflow_dispatch, workflow rerun, push, PR creation, merge, automerge, or
GitHub settings mutation was performed. Malformed tag, unavailable release,
draft/prerelease, asset, checksum, SHA, Formula, conflict, branch, and API/network
failure paths stop through direct command failure and explicit jq/test guards; no
in-workflow fallback exists to exercise.

## Scope proof and preserved changes

Pre-edit inspection recorded:

Source:

    M docs/adr/README.md
    M docs/impl-plan/07-distribution.md
    M qa/stage7/REPORT.md
    ?? docs/adr/013-credentialless-github-to-homebrew-updates.md
    ?? qa/stage8/REPORT.md

Tap:

    M .github/workflows/update-formula.yml
    M README.md

The source release workflow had no diff. The Tap changes were the BL-70 workflow and
README changes already present before QA; QA preserved them. The only QA artifact is
this file at qa/stage8/REPORT.md. No source production/workflow file, Tap Formula or
workflow, README, ADR (including ADR-013), implementation plan, .codex, .agents, or
Stage 7 report was edited by QA.

## Limitations and risks

- A release-tag creator can forget the manual step; the source release workflow no
  longer detects or reports missing Tap synchronization.
- A workflow-created PR may pause its checks until a person approves workflow runs
  created with GITHUB_TOKEN.
- PR #1 is still open and must be reviewed and merged by a human before this workflow
  exists on default main. The bootstrap v0.1.1 Formula is already represented, so QA
  did not create a real update PR or run the workflow.
- The public hosted run is for committed head ab677206; the uncommitted BL-70
  reduction must be carried into the human-reviewed public PR and checked there before
  merge. This is an explicit integration/hosting limitation, not a production defect
  found by this bounded QA acceptance.

## Handoff

status: passed

summary: BL-71 PASS. Independently accepted the reduced Tap workflow as manual-only, one-attempt, fail-closed, no-fallback/no-recovery/no-reuse, while confirming retained release/checksum/SHA/Formula/version/competing-PR/new-main-branch/PR-only/tokenless/protection safeguards. Public PR #1 and run 33287827511 remain open/green/protected at ab677206.

write_scope: QA-only; /Users/autotaker/git/agent-harness-backlog/qa/stage8/REPORT.md

files_changed: /Users/autotaker/git/agent-harness-backlog/qa/stage8/REPORT.md only by QA

out_of_scope_changes: Pre-existing source docs/ADR/plan/Stage 7 changes and pre-existing Tap BL-70 workflow/README changes were preserved; no QA changes outside the allowed report.

tests_run: YAML parse; embedded bash -n; forbidden/recovery and retained-guard static scans; branch status 0/2/128 fail-closed emulation; Formula v0.1.1 URL/SHA static fidelity; source coupling scan; source/Tap diff checks; bounded read-only GitHub PR/run/protection inspection; prior Stage 7 brew/install/test/local-smoke evidence cited.

backlog_activity: Resumed stable actor qa after WARMUP and the completed BL-70 dev-1 handoff; reviewed root-approved BL-69 YAGNI decision and prior BL-64/Stage 7 evidence; started BL-71 with ./bin/backlog --actor qa --json start BL-71; recorded qa progress at start and the five-minute boundary; final completion follows this report and scope proof. No defects filed.

risks: Manual synchronization can be forgotten; source no longer detects it; GITHUB_TOKEN-created PR checks may need human approval; PR #1 requires human review/merge; BL-70 local reduction must be propagated to the public PR and rechecked before merge.

questions: None blocking acceptance. Root should confirm how the preserved uncommitted BL-70 Tap diff will be carried into the public PR branch.

recommended_next_action: Preserve and publish the BL-70 workflow/README diff through the normal human-reviewed PR path, rerun the five required checks after that public update, merge PR #1 only after protection/review pass, then have the release-tag creator manually dispatch the same-tag workflow for a later release and audit the resulting PR.
