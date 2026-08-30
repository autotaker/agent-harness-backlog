#!/bin/bash

set -euo pipefail

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cli="$root/bin/backlog"
if [ ! -x "$cli" ]; then
	printf 'missing executable: %s\n' "$cli" >&2
	exit 1
fi

tmp=$(mktemp -d /private/tmp/agent-harness-bl88.XXXXXX)
printf 'TEMP_ROOT=%s\n' "$tmp"
json_error_contract_defect=0

fail() {
	printf 'FAIL: %s\n' "$*" >&2
	exit 1
}

run_capture() {
	LAST_LABEL=$1
	shift
	LAST_OUT="$tmp/$LAST_LABEL.stdout"
	LAST_ERR="$tmp/$LAST_LABEL.stderr"
	if "$@" >"$LAST_OUT" 2>"$LAST_ERR"; then
		LAST_CODE=0
	else
		LAST_CODE=$?
	fi
	printf '%s code=%s\n' "$LAST_LABEL" "$LAST_CODE"
}

expect_code() {
	label=$1
	expected=$2
	shift 2
	run_capture "$label" "$@"
	[ "$LAST_CODE" -eq "$expected" ] || fail "$label returned $LAST_CODE, want $expected"
}

expect_json() {
	file=$1
	filter=$2
	shift 2
	if ! jq -e "$@" "$filter" "$file" >/dev/null; then
		printf 'JSON assertion failed: %s\n' "$filter" >&2
		sed -n '1,30p' "$file" >&2
		fail "invalid JSON assertion in $file"
	fi
}

expect_empty() {
	file=$1
	[ ! -s "$file" ] || fail "$file is not empty: $(sed -n '1,3p' "$file")"
}

expect_contains() {
	file=$1
	needle=$2
	if ! grep -F -- "$needle" "$file" >/dev/null; then
		printf 'missing %q in %s\n' "$needle" "$file" >&2
		sed -n '1,30p' "$file" >&2
		fail "content assertion failed"
	fi
}

expect_not_contains() {
	file=$1
	needle=$2
	if grep -F -- "$needle" "$file" >/dev/null; then
		printf 'unexpected %q in %s\n' "$needle" "$file" >&2
		sed -n '1,30p' "$file" >&2
		fail "negative content assertion failed"
	fi
}

expect_single_json() {
	file=$1
	[ "$(wc -l <"$file" | tr -d ' ')" -eq 1 ] || fail "$file is not one JSON document"
	expect_json "$file" '.'
}

expect_json_error() {
	file=$1
	code=$2
	expect_single_json "$file"
	expect_json "$file" '.error.code == $code and (.error.message | type == "string")' --argjson code "$code"
}

state_for() {
	id=$1
	"$cli" --db "$db" --json query "SELECT version, status, (SELECT COUNT(*) FROM backlog_events WHERE backlog_id = $id) AS events FROM backlogs WHERE id = $id" | jq -c '.[0]'
}

assert_unchanged() {
	label=$1
	before=$2
	after=$3
	[ "$before" = "$after" ] || fail "$label changed state: before=$before after=$after"
}

commit_file() {
	file=$1
	message=$2
	mkdir -p "$(dirname -- "$file")"
	touch "$file"
	git add -- "$file"
	git commit -q -m "$message"
	git rev-parse HEAD
}

create_backlog() {
	label=$1
	run_capture "$label-create" "$cli" --db "$db" --actor qa --json create --epic "$epic_arg" --title "$label" --description "$label" --assignee worker
	[ "$LAST_CODE" -eq 0 ] || fail "$label create failed"
	BACKLOG_ID=$(jq -r '.backlog.id' "$LAST_OUT")
	BACKLOG_ARG="BL-$BACKLOG_ID"
}

start_backlog() {
	label=$1
	id=$2
	expect_code "$label-start" 0 "$cli" --db "$db" --actor worker --json start "BL-$id"
	START_HEAD=$(git rev-parse HEAD)
	expect_json "$LAST_OUT" 'any(.events[]; .event_type == "status_changed" and .payload_version == 2 and .payload.start_head == $head)' --arg head "$START_HEAD"
}

repo="$tmp/repo"
mkdir "$repo"
cp "$root/.gitignore" "$repo/.gitignore"
cd "$repo"
git init -q -b main
git config user.email qa-bl88@example.test
git config user.name QA-BL88
touch base.txt
git add -- .gitignore base.txt
git commit -q -m base
base=$(git rev-parse HEAD)
db="$repo/.backlog/backlog.db"

expect_code init 0 "$cli" --db "$db" init
run_capture epic-create "$cli" --db "$db" --actor qa --json epic create --title BL88
[ "$LAST_CODE" -eq 0 ] || fail 'epic create failed'
epic_id=$(jq -r '.id' "$LAST_OUT")
epic_arg="EP-$epic_id"

expect_code help-evidence 0 "$cli" help evidence
expect_contains "$LAST_OUT" 'evidence add'
expect_contains "$LAST_OUT" 'evidence none'
expect_contains "$LAST_OUT" 'evidence replace'
expect_contains "$LAST_OUT" 'evidence list'
expect_not_contains "$LAST_OUT" '--file'
expect_not_contains "$LAST_OUT" '--resolve-git'
expect_not_contains "$LAST_OUT" 'task'
expect_not_contains "$LAST_OUT" 'integration'

# One task may relate to multiple commits. Reopening starts a new cycle and
# does not reuse the previous cycle's evidence.
create_backlog tracked-one
bl1=$BACKLOG_ID
start_backlog tracked-one "$bl1"
start1=$START_HEAD
c1=$(commit_file "$repo/one.txt" one)
expect_code bl1-add-one 0 "$cli" --db "$db" --actor root --json evidence add "BL-$bl1" --commit "$c1"
expect_single_json "$LAST_OUT"
expect_empty "$LAST_ERR"
expect_json "$LAST_OUT" '.events | length == 1 and .[0].event_type == "completion_evidence_recorded" and .[0].payload_version == 1 and .[0].payload.kind == "commit" and .[0].payload.commit == $c' --arg c "$c1"
c2=$(commit_file "$repo/two.txt" two)
expect_code bl1-add-two 0 "$cli" --db "$db" --actor root --json evidence add "BL-$bl1" --commit "$c2"
expect_single_json "$LAST_OUT"
expect_empty "$LAST_ERR"
expect_json "$LAST_OUT" '.events | length == 1 and .[0].payload.commit == $c' --arg c "$c2"
expect_code bl1-list 0 "$cli" --db "$db" --json evidence list "BL-$bl1"
bl1_list="$LAST_OUT"
expect_json "$bl1_list" 'length == 2 and all(.[]; .kind == "commit" and has("commit") and has("actor") and has("sequence") and has("occurred_at") and has("superseded") and (has("files") | not) and (has("tree") | not) and (has("parents") | not) and (has("message") | not) and (has("tests") | not))'
expect_code bl1-list-no-git 0 env PATH= "$cli" --db "$db" --json evidence list "BL-$bl1"
cmp "$bl1_list" "$LAST_OUT" || fail 'evidence list changed when Git was unavailable'
before=$(state_for "$bl1")
expect_code bl1-complete 0 "$cli" --db "$db" --actor worker --json complete "BL-$bl1"
expect_single_json "$LAST_OUT"
expect_empty "$LAST_ERR"
after=$(state_for "$bl1")
expect_json <(printf '%s\n' "$after") '.status == "done" and .version == 5 and .events == 5'
[ "$before" != "$after" ] || fail 'complete did not advance the aggregate'

expect_code bl1-reopen 0 "$cli" --db "$db" --actor worker --json reopen "BL-$bl1"
start_backlog tracked-one-cycle-two "$bl1"
start2=$START_HEAD
[ "$start2" = "$c2" ] || fail "second cycle start_head=$start2, want $c2"
expect_code bl1-current-cycle-empty 0 "$cli" --db "$db" --json evidence list "BL-$bl1"
expect_json "$LAST_OUT" 'length == 0'
expect_code bl1-all-cycles 0 "$cli" --db "$db" --json evidence list "BL-$bl1" --all
expect_json "$LAST_OUT" 'length == 2 and all(.[]; .superseded == false)'
cycle_before=$(state_for "$bl1")
expect_code bl1-complete-without-new-cycle-evidence 5 "$cli" --db "$db" --actor worker --json complete "BL-$bl1"
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 5
cycle_after=$(state_for "$bl1")
assert_unchanged 'complete without current-cycle evidence' "$cycle_before" "$cycle_after"
c3=$(commit_file "$repo/cycle-two.txt" cycle-two)
expect_code bl1-add-cycle-two 0 "$cli" --db "$db" --actor root --json evidence add "BL-$bl1" --commit "$c3"
expect_code bl1-complete-cycle-two 0 "$cli" --db "$db" --actor worker complete "BL-$bl1"

# The same commit is linked to two tasks. One call uses JSON warning output;
# the other uses table output and --quiet. The shared worktree overlap remains
# a successful, non-persistent warning.
create_backlog shared-one
bl2=$BACKLOG_ID
start_backlog shared-one "$bl2"
create_backlog shared-two
bl3=$BACKLOG_ID
start_backlog shared-two "$bl3"
c4=$(commit_file "$repo/shared.txt" shared)
cp "$repo/.gitignore" "$repo/shared.txt"
expect_code bl2-add-overlap-json 0 "$cli" --db "$db" --actor root --json evidence add "BL-$bl2" --commit "$c4"
expect_single_json "$LAST_OUT"
expect_json "$LAST_OUT" '.events | length == 1 and .[0].payload.commit == $c and (tostring | contains("UNCOMMITTED_PATH_OVERLAP") | not)' --arg c "$c4"
overlap_json=$(cat "$LAST_ERR")
expect_contains "$LAST_ERR" '"code":"UNCOMMITTED_PATH_OVERLAP"'
expect_contains "$LAST_ERR" '"paths":["shared.txt"]'
expect_not_contains "$LAST_OUT" 'UNCOMMITTED_PATH_OVERLAP'
expect_code bl3-add-overlap-table 0 "$cli" --quiet --db "$db" --actor root evidence add "BL-$bl3" --commit "$c4"
expect_contains "$LAST_ERR" 'UNCOMMITTED_PATH_OVERLAP commit='
expect_contains "$LAST_ERR" 'paths=["shared.txt"]'
expect_not_contains "$LAST_OUT" 'UNCOMMITTED_PATH_OVERLAP'
git add -- shared.txt
git commit -q -m shared-follow-up
c5=$(git rev-parse HEAD)
expect_code bl2-complete 0 "$cli" --db "$db" --actor worker complete "BL-$bl2"
expect_empty "$LAST_ERR"
expect_code bl3-complete 0 "$cli" --db "$db" --actor worker complete "BL-$bl3"
expect_empty "$LAST_ERR"
expect_code bl2-list-no-git 0 env PATH= "$cli" --db "$db" --json evidence list "BL-$bl2"
expect_json "$LAST_OUT" 'length == 1 and .[0].commit == $c4' --arg c4 "$c4"

# Both allowed none reasons succeed only on a clean worktree whose HEAD is the
# cycle start. Neither reason stores Git-derived details.
create_backlog none-qa
bl4=$BACKLOG_ID
start_backlog none-qa "$bl4"
none_qa_start=$START_HEAD
expect_code bl4-none-qa 0 "$cli" --db "$db" --actor qa --json evidence none "BL-$bl4" --reason qa
expect_single_json "$LAST_OUT"
expect_empty "$LAST_ERR"
expect_json "$LAST_OUT" '.events | length == 1 and .[0].payload.kind == "none" and .[0].payload.reason == "qa" and (.[0].payload | has("start_head") | not)'
expect_code bl4-list 0 "$cli" --db "$db" --json evidence list "BL-$bl4"
expect_json "$LAST_OUT" 'length == 1 and (.[0] | .kind == "none" and .reason == "qa" and (has("commit") | not))'
expect_code bl4-complete 0 "$cli" --db "$db" --actor qa --json complete "BL-$bl4"
expect_empty "$LAST_ERR"

create_backlog none-read-only
bl5=$BACKLOG_ID
start_backlog none-read-only "$bl5"
none_read_only_start=$START_HEAD
expect_code bl5-none-read-only 0 "$cli" --db "$db" --actor qa evidence none "BL-$bl5" --reason read_only
expect_empty "$LAST_ERR"
expect_code bl5-complete 0 "$cli" --db "$db" --actor qa complete "BL-$bl5"
expect_empty "$LAST_ERR"

# Invalid reason and all none preconditions reject without an event or state
# mutation. This also exercises dirty worktree and HEAD-moved completion paths.
create_backlog none-invalid
bl6=$BACKLOG_ID
start_backlog none-invalid "$bl6"
before=$(state_for "$bl6")
expect_code bl6-invalid-reason 2 "$cli" --db "$db" --actor qa --json evidence none "BL-$bl6" --reason implementation
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 2
after=$(state_for "$bl6")
assert_unchanged 'invalid none reason' "$before" "$after"
expect_code bl6-cancel 0 "$cli" --db "$db" --actor qa cancel "BL-$bl6"

create_backlog none-dirty
bl7=$BACKLOG_ID
start_backlog none-dirty "$bl7"
touch "$repo/none-dirty.txt"
before=$(state_for "$bl7")
expect_code bl7-none-dirty 5 "$cli" --db "$db" --actor qa --json evidence none "BL-$bl7" --reason qa
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 5
after=$(state_for "$bl7")
assert_unchanged 'none with dirty worktree' "$before" "$after"
rm -f "$repo/none-dirty.txt"
none_head_moved=$(commit_file "$repo/none-head-moved.txt" none-head-moved)
before=$(state_for "$bl7")
expect_code bl7-none-head-moved 5 "$cli" --db "$db" --actor qa --json evidence none "BL-$bl7" --reason read_only
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 5
after=$(state_for "$bl7")
assert_unchanged 'none with moved HEAD' "$before" "$after"
expect_code bl7-cancel 0 "$cli" --db "$db" --actor qa cancel "BL-$bl7"

# Hash syntax, absent Git objects, equality with start_head, pre-start commits,
# and commits outside the current HEAD are all distinct rejection paths.
create_backlog commit-validation
bl8=$BACKLOG_ID
start_backlog commit-validation "$bl8"
start8=$START_HEAD
before=$(state_for "$bl8")
expect_code bl8-short-hash 2 "$cli" --db "$db" --actor qa --json evidence add "BL-$bl8" --commit "${start8:0:7}"
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 2
expect_json "$LAST_ERR" '.error.message == "invalid input: commit must be a complete commit hash"'
printf 'JSON_ERROR_OUTPUT=PASS\n'
after=$(state_for "$bl8")
assert_unchanged 'short commit hash' "$before" "$after"

expect_code bl8-missing-object 3 "$cli" --db "$db" --actor qa evidence add "BL-$bl8" --commit 0000000000000000000000000000000000000000
expect_empty "$LAST_OUT"
expect_contains "$LAST_ERR" 'backlog:'
expect_code bl8-same-as-start 5 "$cli" --db "$db" --actor qa evidence add "BL-$bl8" --commit "$start8"
expect_empty "$LAST_OUT"
expect_contains "$LAST_ERR" 'backlog:'
expect_code bl8-before-start 5 "$cli" --db "$db" --actor qa evidence add "BL-$bl8" --commit "$base"
expect_empty "$LAST_OUT"
expect_contains "$LAST_ERR" 'backlog:'

git switch -q -c bl88-unreachable
unreachable=$(commit_file "$repo/unreachable.txt" unreachable)
git switch -q main
git branch -D -q bl88-unreachable
expect_code bl8-unreachable 5 "$cli" --db "$db" --actor qa evidence add "BL-$bl8" --commit "$unreachable"
expect_empty "$LAST_OUT"
expect_contains "$LAST_ERR" 'backlog:'
expect_code bl8-cancel 0 "$cli" --db "$db" --actor qa cancel "BL-$bl8"

# The unsupported path-oriented options are absent from the command contract
# and rejected as input rather than being silently accepted.
create_backlog option-absence
bl9=$BACKLOG_ID
start_backlog option-absence "$bl9"
start9=$START_HEAD
before=$(state_for "$bl9")
expect_code bl9-file-option 2 "$cli" --db "$db" --actor qa --json evidence add "BL-$bl9" --commit "$start9" --file /tmp/ignored
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 2
after=$(state_for "$bl9")
assert_unchanged 'absent --file option' "$before" "$after"
expect_code bl9-resolve-git-option 2 "$cli" --db "$db" --actor qa --json evidence add "BL-$bl9" --commit "$start9" --resolve-git
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 2
after=$(state_for "$bl9")
assert_unchanged 'absent --resolve-git option' "$before" "$after"
expect_code bl9-cancel 0 "$cli" --db "$db" --actor qa cancel "BL-$bl9"

# Replacement is append-only: the old event remains in --all history while
# the active projection points at the replacement. A done task can also append
# an explicit replacement without rewriting its lifecycle event.
create_backlog replacement
bl10=$BACKLOG_ID
start_backlog replacement "$bl10"
c6=$(commit_file "$repo/replacement-old.txt" replacement-old)
expect_code bl10-add-old 0 "$cli" --db "$db" --actor root --json evidence add "BL-$bl10" --commit "$c6"
seq6=$(jq -r '.events[0].sequence' "$LAST_OUT")
[ "$seq6" -gt 0 ] || fail 'replacement source sequence was not returned'
c7=$(commit_file "$repo/replacement-new.txt" replacement-new)
expect_code bl10-replace 0 "$cli" --db "$db" --actor root --json evidence replace "BL-$bl10" --supersedes "$seq6" --commit "$c7"
expect_single_json "$LAST_OUT"
expect_empty "$LAST_ERR"
expect_json "$LAST_OUT" '.events | length == 1 and .[0].payload.kind == "commit" and .[0].payload.commit == $commit and .[0].payload.supersedes_sequences == [$sequence]' --arg commit "$c7" --argjson sequence "$seq6"
seq7=$(jq -r '.events[0].sequence' "$LAST_OUT")
[ "$seq7" -gt "$seq6" ] || fail 'replacement sequence did not advance'
expect_code bl10-active-list 0 "$cli" --db "$db" --json evidence list "BL-$bl10"
expect_json "$LAST_OUT" 'length == 1 and .[0].commit == $commit and .[0].superseded == false' --arg commit "$c7"
expect_code bl10-all-list 0 "$cli" --db "$db" --json evidence list "BL-$bl10" --all
expect_json "$LAST_OUT" 'length == 2 and .[0].commit == $old and .[0].superseded == true and .[1].commit == $new and .[1].superseded == false' --arg old "$c6" --arg new "$c7"
expect_code bl10-complete 0 "$cli" --db "$db" --actor worker complete "BL-$bl10"
c8=$(commit_file "$repo/replacement-done.txt" replacement-done)
expect_code bl10-replace-done 0 "$cli" --db "$db" --actor root --json evidence replace "BL-$bl10" --supersedes "$seq7" --commit "$c8"
expect_single_json "$LAST_OUT"
expect_empty "$LAST_ERR"
expect_json "$LAST_OUT" '.events | length == 1 and .[0].payload.supersedes_sequences == [$sequence] and .[0].payload.commit == $commit' --argjson sequence "$seq7" --arg commit "$c8"
expect_json <(state_for "$bl10") '.status == "done" and .version == 6 and .events == 6'
expect_code bl10-done-active-list 0 "$cli" --db "$db" --json evidence list "BL-$bl10"
expect_json "$LAST_OUT" 'length == 1 and .[0].commit == $commit and .[0].superseded == false' --arg commit "$c8"
expect_code bl10-done-all-list 0 "$cli" --db "$db" --json evidence list "BL-$bl10" --all
expect_json "$LAST_OUT" 'length == 3 and .[0].superseded == true and .[1].superseded == true and .[2].commit == $commit and .[2].superseded == false' --arg commit "$c8"

# A none record cannot be mixed with a later commit record. The add and the
# subsequent complete both reject after HEAD moves, leaving the prior event.
create_backlog mixed-kinds
bl11=$BACKLOG_ID
start_backlog mixed-kinds "$bl11"
expect_code bl11-none 0 "$cli" --db "$db" --actor qa --json evidence none "BL-$bl11" --reason qa
expect_empty "$LAST_ERR"
c9=$(commit_file "$repo/mixed-follow-up.txt" mixed-follow-up)
before=$(state_for "$bl11")
expect_code bl11-mixed-add 5 "$cli" --db "$db" --actor root --json evidence add "BL-$bl11" --commit "$c9"
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 5
after=$(state_for "$bl11")
assert_unchanged 'mixed none and commit evidence' "$before" "$after"
expect_code bl11-mixed-complete 5 "$cli" --db "$db" --actor worker --json complete "BL-$bl11"
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 5
after=$(state_for "$bl11")
assert_unchanged 'complete after mixed evidence attempt' "$before" "$after"
expect_code bl11-cancel 0 "$cli" --db "$db" --actor worker cancel "BL-$bl11"

# Version preconditions reject before Git or SQLite mutation. Successful
# mutations retain one event version per per-backlog sequence.
create_backlog version-sequence
bl12=$BACKLOG_ID
start_backlog version-sequence "$bl12"
c10=$(commit_file "$repo/versioned.txt" versioned)
before=$(state_for "$bl12")
expect_code bl12-wrong-version 4 "$cli" --db "$db" --actor root --json evidence add "BL-$bl12" --commit "$c10" --if-version 1
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 4
after=$(state_for "$bl12")
assert_unchanged 'wrong evidence version' "$before" "$after"
expect_code bl12-add-correct-version 0 "$cli" --db "$db" --actor root --json evidence add "BL-$bl12" --commit "$c10" --if-version 2
expect_single_json "$LAST_OUT"
expect_empty "$LAST_ERR"
expect_json "$LAST_OUT" '.backlog.version == 3 and .events[0].sequence == 3'
expect_code bl12-sequence-query 0 "$cli" --db "$db" --json query "SELECT MIN(sequence) AS first_sequence, MAX(sequence) AS last_sequence, COUNT(*) AS event_count, (SELECT version FROM backlogs WHERE id = $bl12) AS backlog_version FROM backlog_events WHERE backlog_id = $bl12"
expect_json "$LAST_OUT" 'length == 1 and .[0].first_sequence == 1 and .[0].last_sequence == 3 and .[0].event_count == 3 and .[0].backlog_version == 3'
expect_code bl12-complete 0 "$cli" --db "$db" --actor worker complete "BL-$bl12"
expect_code bl12-sequence-query-after-complete 0 "$cli" --db "$db" --json query "SELECT MIN(sequence) AS first_sequence, MAX(sequence) AS last_sequence, COUNT(*) AS event_count, (SELECT version FROM backlogs WHERE id = $bl12) AS backlog_version FROM backlog_events WHERE backlog_id = $bl12"
expect_json "$LAST_OUT" 'length == 1 and .[0].first_sequence == 1 and .[0].last_sequence == 4 and .[0].event_count == 4 and .[0].backlog_version == 4'

# A merge commit is accepted using the same start/reachability rules and its
# first-parent change set is used only for the transient overlap warning.
create_backlog merge-commit
bl13=$BACKLOG_ID
start_backlog merge-commit "$bl13"
git switch -q -c bl88-merge-side
merge_side=$(commit_file "$repo/merge-side.txt" merge-side)
git switch -q main
merge_main=$(commit_file "$repo/merge-main.txt" merge-main)
git merge -q --no-ff bl88-merge-side -m merge-commit
merge_commit=$(git rev-parse HEAD)
git branch -D -q bl88-merge-side
expect_code bl13-add-merge 0 "$cli" --db "$db" --actor root --json evidence add "BL-$bl13" --commit "$merge_commit"
expect_empty "$LAST_ERR"
expect_json "$LAST_OUT" '.events | length == 1 and .[0].payload.commit == $commit' --arg commit "$merge_commit"
expect_code bl13-complete-merge 0 "$cli" --db "$db" --actor worker complete "BL-$bl13"

# Verify the complete Git path union: staged, unstaged, deleted, and renamed
# paths are all compared with the target commit, while an unrelated untracked
# path is excluded from the overlap. Rename detection is intentionally off, so
# gone.txt is retained as an overlapping old path and moved.txt is not.
create_backlog path-status-one
bl14=$BACKLOG_ID
start_backlog path-status-one "$bl14"
create_backlog path-status-two
bl15=$BACKLOG_ID
start_backlog path-status-two "$bl15"
touch "$repo/a.txt" "$repo/b.txt" "$repo/old.txt" "$repo/gone.txt"
git add -- a.txt b.txt old.txt gone.txt
git commit -q -m path-target
path_target=$(git rev-parse HEAD)
cp "$repo/.gitignore" "$repo/a.txt"
git add -- a.txt
cp "$repo/.gitignore" "$repo/b.txt"
rm -f "$repo/old.txt"
git mv -- gone.txt moved.txt
touch unrelated-untracked.txt
expect_code bl14-add-path-status-json 0 "$cli" --db "$db" --actor root --json evidence add "BL-$bl14" --commit "$path_target"
expect_single_json "$LAST_OUT"
expect_json "$LAST_OUT" '.events | length == 1 and .[0].payload.commit == $commit and (tostring | contains("a.txt") | not)' --arg commit "$path_target"
expect_single_json "$LAST_ERR"
expect_json "$LAST_ERR" '.code == "UNCOMMITTED_PATH_OVERLAP" and .commit == $commit and .paths == ["a.txt", "b.txt", "gone.txt", "old.txt"]' --arg commit "$path_target"
expect_code bl15-add-path-status-table 0 "$cli" --db "$db" --actor root evidence add "BL-$bl15" --commit "$path_target"
expect_contains "$LAST_OUT" "BL-$bl15"$'\tin_progress\tversion'
expect_contains "$LAST_ERR" 'UNCOMMITTED_PATH_OVERLAP commit='
expect_contains "$LAST_ERR" 'paths=["a.txt","b.txt","gone.txt","old.txt"]'
expect_not_contains "$LAST_OUT" 'UNCOMMITTED_PATH_OVERLAP'
expect_code bl14-list-no-warning 0 env PATH= "$cli" --db "$db" --json evidence list "BL-$bl14"
expect_json "$LAST_OUT" 'length == 1 and .[0].commit == $commit and (tostring | contains("a.txt") | not)' --arg commit "$path_target"
expect_empty "$LAST_ERR"

git add -- a.txt b.txt moved.txt unrelated-untracked.txt
git rm -q -- old.txt
git commit -q -m path-follow-up
touch gone.txt
expect_code bl15-add-path-status-follow-up 0 "$cli" --db "$db" --actor root --json evidence add "BL-$bl15" --commit "$path_target"
expect_single_json "$LAST_ERR"
expect_json "$LAST_ERR" '.code == "UNCOMMITTED_PATH_OVERLAP" and .commit == $commit and .paths == ["gone.txt"]' --arg commit "$path_target"
rm -f gone.txt
expect_code bl14-complete-path-status 0 "$cli" --db "$db" --actor worker complete "BL-$bl14"
expect_empty "$LAST_ERR"
expect_code bl15-complete-path-status 0 "$cli" --db "$db" --actor worker complete "BL-$bl15"
expect_empty "$LAST_ERR"

# Git discovery and path collection failures are hard failures, never a
# warning downgrade or a partially written evidence event.
create_backlog git-start-failure
bl16=$BACKLOG_ID
before=$(state_for "$bl16")
expect_code bl16-start-without-git 6 env PATH= "$cli" --db "$db" --actor worker --json start "BL-$bl16"
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 6
after=$(state_for "$bl16")
assert_unchanged 'start without Git' "$before" "$after"
expect_code bl16-cancel 0 "$cli" --db "$db" --actor worker cancel "BL-$bl16"

create_backlog git-evidence-failure
bl17=$BACKLOG_ID
start_backlog git-evidence-failure "$bl17"
c12=$(commit_file "$repo/git-failure.txt" git-failure)
before=$(state_for "$bl17")
expect_code bl17-add-without-git 6 env PATH= "$cli" --db "$db" --actor root --json evidence add "BL-$bl17" --commit "$c12"
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 6
after=$(state_for "$bl17")
assert_unchanged 'evidence add without Git' "$before" "$after"
expect_code bl17-add 0 "$cli" --db "$db" --actor root --json evidence add "BL-$bl17" --commit "$c12"
expect_empty "$LAST_ERR"
before=$(state_for "$bl17")
expect_code bl17-complete-without-git 6 env PATH= "$cli" --db "$db" --actor worker --json complete "BL-$bl17"
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 6
after=$(state_for "$bl17")
assert_unchanged 'complete without Git' "$before" "$after"
expect_code bl17-complete 0 "$cli" --db "$db" --actor worker complete "BL-$bl17"
expect_empty "$LAST_ERR"

# Completion revalidates stored commit reachability. This separate disposable
# repository replaces its current root after recording a valid commit; the
# completion attempt rejects without mutating the backlog, then succeeds after
# returning to the preserved reachable branch.
rewrite_repo="$tmp/rewrite-repo"
mkdir "$rewrite_repo"
cp "$root/.gitignore" "$rewrite_repo/.gitignore"
cd "$rewrite_repo"
git init -q -b main
git config user.email qa-bl88-rewrite@example.test
git config user.name QA-BL88-Rewrite
touch base.txt
git add -- .gitignore base.txt
git commit -q -m base
rewrite_db="$rewrite_repo/.backlog/backlog.db"
expect_code rewrite-init 0 "$cli" --db "$rewrite_db" init
run_capture rewrite-epic-create "$cli" --db "$rewrite_db" --actor qa --json epic create --title BL88-rewrite
[ "$LAST_CODE" -eq 0 ] || fail 'rewrite fixture epic create failed'
rewrite_epic=$(jq -r '.id' "$LAST_OUT")
run_capture rewrite-backlog-create "$cli" --db "$rewrite_db" --actor qa --json create --epic "EP-$rewrite_epic" --title rewritten-commit --description rewritten-commit --assignee worker
[ "$LAST_CODE" -eq 0 ] || fail 'rewrite fixture backlog create failed'
rewrite_bl=$(jq -r '.backlog.id' "$LAST_OUT")
expect_code rewrite-start 0 "$cli" --db "$rewrite_db" --actor worker --json start "BL-$rewrite_bl"
rewrite_start=$(git rev-parse HEAD)
expect_json "$LAST_OUT" 'any(.events[]; .payload.start_head == $head)' --arg head "$rewrite_start"
rewrite_commit=$(commit_file "$rewrite_repo/rewrite-evidence.txt" rewrite-evidence)
expect_code rewrite-add 0 "$cli" --db "$rewrite_db" --actor root --json evidence add "BL-$rewrite_bl" --commit "$rewrite_commit"
expect_empty "$LAST_ERR"
rewrite_before=$( "$cli" --db "$rewrite_db" --json query "SELECT version, status, (SELECT COUNT(*) FROM backlog_events WHERE backlog_id = $rewrite_bl) AS events FROM backlogs WHERE id = $rewrite_bl" | jq -c '.[0]' )
git branch preserve
git switch -q --orphan rewrite-unreachable
touch rewritten-root.txt
git add -- rewritten-root.txt
git commit -q -m rewritten-root
git clean -fd -- .gitignore base.txt rewrite-evidence.txt
expect_code rewrite-complete-unreachable 5 "$cli" --db "$rewrite_db" --actor worker --json complete "BL-$rewrite_bl"
expect_empty "$LAST_OUT"
expect_json_error "$LAST_ERR" 5
rewrite_after=$( "$cli" --db "$rewrite_db" --json query "SELECT version, status, (SELECT COUNT(*) FROM backlog_events WHERE backlog_id = $rewrite_bl) AS events FROM backlogs WHERE id = $rewrite_bl" | jq -c '.[0]' )
assert_unchanged 'complete with unreachable evidence' "$rewrite_before" "$rewrite_after"
git switch -q preserve
git branch -D -q rewrite-unreachable
expect_code rewrite-complete-reachable 0 "$cli" --db "$rewrite_db" --actor worker complete "BL-$rewrite_bl"
cd "$repo"

# A clean primary database passes doctor, exposes no evidence-specific table,
# and preserves one contiguous event sequence per backlog.
expect_code primary-doctor 0 "$cli" --db "$db" --json doctor
expect_single_json "$LAST_OUT"
expect_empty "$LAST_ERR"
expect_json "$LAST_OUT" '.schema == 1 and .status == "pass" and (.checks | length == 10) and all(.checks[]; .status == "pass" and .unknown == 0)'
expect_code primary-sequence-query 0 "$cli" --db "$db" --json query 'SELECT b.id, b.version, MAX(e.sequence) AS max_sequence, COUNT(e.id) AS event_count FROM backlogs b JOIN backlog_events e ON e.backlog_id = b.id GROUP BY b.id, b.version ORDER BY b.id'
expect_json "$LAST_OUT" 'all(.[]; .version == .max_sequence and .version == .event_count)'
expect_code no-evidence-table-query 0 "$cli" --db "$db" --json query "SELECT name FROM sqlite_master WHERE type = 'table' AND name LIKE '%evidence%'"
expect_json "$LAST_OUT" 'length == 0'

# Build a disposable database-only corruption fixture to prove that raw event
# reads remain available, evidence list ignores unknown events, and doctor
# reports unknown rather than treating the event as a malformed known payload.
unknown_repo="$tmp/unknown-repo"
mkdir "$unknown_repo"
cp "$root/.gitignore" "$unknown_repo/.gitignore"
cd "$unknown_repo"
git init -q -b main
git config user.email qa-bl88-unknown@example.test
git config user.name QA-BL88-Unknown
touch base.txt
git add -- .gitignore base.txt
git commit -q -m base
unknown_db="$unknown_repo/.backlog/backlog.db"
expect_code unknown-init 0 "$cli" --db "$unknown_db" init
run_capture unknown-epic-create "$cli" --db "$unknown_db" --actor qa --json epic create --title BL88-unknown
[ "$LAST_CODE" -eq 0 ] || fail 'unknown fixture epic create failed'
unknown_epic=$(jq -r '.id' "$LAST_OUT")
run_capture unknown-backlog-create "$cli" --db "$unknown_db" --actor qa --json create --epic "EP-$unknown_epic" --title unknown-event --description unknown-event --assignee worker
[ "$LAST_CODE" -eq 0 ] || fail 'unknown fixture backlog create failed'
unknown_bl=$(jq -r '.backlog.id' "$LAST_OUT")
unknown_now=$(date -u +%Y-%m-%dT%H:%M:%S.000Z)
sqlite3 "$unknown_db" "INSERT INTO backlog_events(backlog_id, sequence, event_type, payload_version, actor, occurred_at, payload) VALUES ($unknown_bl, 2, 'future_event', 99, 'qa', '$unknown_now', '{\"future\":true}'); UPDATE backlogs SET version = 2, updated_at = '$unknown_now' WHERE id = $unknown_bl;"
expect_code unknown-events 0 "$cli" --db "$unknown_db" --json events --backlog "BL-$unknown_bl"
expect_json "$LAST_OUT" 'length == 2 and any(.[]; .event_type == "future_event" and .payload_version == 99 and .payload.future == true)'
expect_code unknown-list-without-git 0 env PATH= "$cli" --db "$unknown_db" --json evidence list "BL-$unknown_bl"
expect_json "$LAST_OUT" 'length == 0'
expect_empty "$LAST_ERR"
unknown_before=$(sqlite3 "$unknown_db" 'SELECT version || ":" || (SELECT COUNT(*) FROM backlog_events) FROM backlogs WHERE id = 1')
expect_code unknown-doctor 8 "$cli" --db "$unknown_db" --json doctor
expect_single_json "$LAST_OUT"
expect_empty "$LAST_ERR"
expect_json "$LAST_OUT" '.status == "unknown" and any(.checks[]; .id == "event_payloads" and .status == "unknown" and .unknown == 1 and .issues == 0)'
unknown_after=$(sqlite3 "$unknown_db" 'SELECT version || ":" || (SELECT COUNT(*) FROM backlog_events) FROM backlogs WHERE id = 1')
[ "$unknown_before" = "$unknown_after" ] || fail "unknown doctor mutated fixture: before=$unknown_before after=$unknown_after"

cd "$repo"

# The fixture itself follows the shared-worktree staging rules: every commit
# stages an explicit path list and never sweeps another owner's changes.
if rg -n -- 'git add -A|git add \\.($|[[:space:]])|git add -u' "$root/qa/stage9/verify_task_commit_evidence.sh" | grep -v -- 'if rg -n --' >/dev/null; then
	fail 'fixture contains an implicit whole-worktree staging command'
fi
printf 'SHARED_WORKTREE_RULES=PASS explicit-path-staging-only\n'
printf 'JSON_ERROR_CONTRACT_DEFECT=%s\n' "$json_error_contract_defect"
printf 'PASS BL-88 independent evidence contract runner\n'
