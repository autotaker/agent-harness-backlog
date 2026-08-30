# BL-59 QA acceptance report: Homebrew Tap and hosted smoke matrix

## Verdict

**PASS for BL-59.** The published `autotaker/homebrew-tap` bootstrap pull request, its
`v0.1.1` Formula, and the final GitHub-hosted smoke matrix satisfy the scoped acceptance
conditions. This is an acceptance of the open bootstrap PR and its evidence; it is not a
claim that the next-release dispatch has been exercised.

## Public target and exact identifiers

- Tap repository: `autotaker/homebrew-tap`
- Pull request: [#1](https://github.com/autotaker/homebrew-tap/pull/1), head
  `bootstrap/v0.1.1`; observed `OPEN` and `CLEAN`, not merged.
- Final CI run: [33281656996](https://github.com/autotaker/homebrew-tap/actions/runs/33281656996)
- Formula: [Formula/backlog.rb at bootstrap/v0.1.1](https://github.com/autotaker/homebrew-tap/blob/bootstrap/v0.1.1/Formula/backlog.rb)
- Release: [v0.1.1](https://github.com/autotaker/agent-harness-backlog/releases/tag/v0.1.1)
- Checksums: [checksums.txt](https://github.com/autotaker/agent-harness-backlog/releases/download/v0.1.1/checksums.txt)

The Formula version is the literal `0.1.1` and references exactly these four release
assets, with each URL and SHA-256 matching the published `checksums.txt` entry:

```text
https://github.com/autotaker/agent-harness-backlog/releases/download/v0.1.1/backlog_0.1.1_darwin_arm64.tar.gz
https://github.com/autotaker/agent-harness-backlog/releases/download/v0.1.1/backlog_0.1.1_darwin_amd64.tar.gz
https://github.com/autotaker/agent-harness-backlog/releases/download/v0.1.1/backlog_0.1.1_linux_amd64.tar.gz
https://github.com/autotaker/agent-harness-backlog/releases/download/v0.1.1/backlog_0.1.1_linux_arm64.tar.gz
```

## Acceptance evidence

Previously recorded independent checks all passed:

| Area | Command or observed check | Result |
| --- | --- | --- |
| Formula style and audit | `brew style Formula/backlog.rb`; `brew audit` for the Formula | PASS |
| Release fidelity | SHA-256 of the four Formula assets compared with `checksums.txt` and Formula values | PASS |
| Install and Formula test | Homebrew install of `backlog`; `brew test backlog` | PASS |
| Local smoke | Installed `backlog version --json`, `init`, `serve`, and `GET /` checks | PASS; no unexpected runtime network access |
| Hosted CI | Final run `33281656996` | PASS: all five required checks below |

The required checks in run `33281656996` are all green:

```text
formula-audit
smoke-macos-arm64  -> macos-14, arm64
smoke-macos-amd64  -> macos-15-intel, x86_64
smoke-linux-amd64  -> ubuntu-24.04, amd64
smoke-linux-arm64  -> ubuntu-24.04-arm, arm64
```

The Formula/update workflow inspection also confirmed PR-only update behavior: the
Formula is not directly pushed to `main`, no automatic merge is performed, and the Tap
`main` protection has exactly the five required contexts with strict status checks and
administrator enforcement. No `Cask`, `kakesu-dev`, self-hosted runner, or direct Tap
`main` update was used.

## Bounded verification and scope proof

This final execution did not start a new network, build, dependency-install, or other
long-running operation. It used the existing independent evidence above and performed
only quick local inspection. The pre-edit commands and results were:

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

After this report was written, `git status --short`, `git diff --name-only`, and
`git diff --check` showed that the only QA artifact change is
`qa/stage7/REPORT.md`; the two pre-existing source/documentation modifications remain
present and untouched:

```text
M .github/workflows/release.yml
M docs/impl-plan/07-distribution.md
M qa/stage7/REPORT.md
```

## Limitations and pending conditions

- PR #1 intentionally remains open and clean. Root must perform any later merge decision;
  this QA execution did not merge it or direct-push to Tap `main`.
- The source repository does not have `HOMEBREW_TAP_TOKEN` configured. Therefore the
  source `repository_dispatch` path and next-release activation remain user follow-up;
  they were not exercised or represented as completed by this report.
- The source worktree changes in `.github/workflows/release.yml` and
  `docs/impl-plan/07-distribution.md` were pre-existing and were preserved. No source,
  Tap, Cask, config, or documentation file outside this report was modified by QA.

The pending dispatch/token condition does not fail BL-59’s bounded bootstrap PR and final
hosted-matrix acceptance, but it must be resolved before claiming end-to-end next-release
automation.
