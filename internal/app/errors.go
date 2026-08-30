package app

import "errors"

var (
	// ErrStartHeadUnavailable identifies a work cycle that has no v2 start head.
	ErrStartHeadUnavailable = errors.New("start head unavailable")
	// ErrCommitEvidenceRequired identifies a completion without current evidence.
	ErrCommitEvidenceRequired = errors.New("commit evidence required")
	// ErrEvidenceKindConflict identifies an invalid mixture of evidence kinds.
	ErrEvidenceKindConflict = errors.New("evidence kind conflict")
	// ErrEvidenceNotFound identifies an evidence sequence that cannot be replaced.
	ErrEvidenceNotFound = errors.New("evidence not found")
	// ErrNoneEvidenceInvalid identifies a no-change claim that fails worktree checks.
	ErrNoneEvidenceInvalid = errors.New("none evidence is invalid")
)
