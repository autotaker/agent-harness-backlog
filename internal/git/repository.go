// Package git contains the small Git boundary used by task evidence.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

var (
	// ErrExecution identifies a Git process, repository, or output failure.
	ErrExecution = errors.New("git execution failed")
	// ErrInvalidHash identifies a hash that is not a complete object ID for the repository.
	ErrInvalidHash = errors.New("invalid commit hash")
	// ErrCommitNotFound identifies a missing or non-commit object.
	ErrCommitNotFound = errors.New("commit not found")
	// ErrBeforeStart identifies a commit that is not a strict descendant of the cycle start.
	ErrBeforeStart = errors.New("commit is not after start head")
	// ErrNotReachable identifies a commit that is not reachable from the current HEAD.
	ErrNotReachable = errors.New("commit is not reachable from current HEAD")
)

// Repository is a discovered Git worktree and its object-format boundary.
type Repository struct {
	root       string
	hashLength int
}

// Discover resolves the Git repository containing the current directory.
func Discover(ctx context.Context) (*Repository, error) {
	directory, err := os.Getwd()
	if err != nil {
		return nil, executionError("get current directory", err)
	}
	rootOutput, err := run(ctx, directory, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, executionError("discover repository", err)
	}
	root := strings.TrimSpace(string(rootOutput))
	if root == "" {
		return nil, executionError("discover repository", errors.New("empty repository root"))
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, executionError("resolve repository root", err)
	}
	formatOutput, err := run(ctx, root, nil, "rev-parse", "--show-object-format")
	if err != nil {
		return nil, executionError("read object format", err)
	}
	var hashLength int
	switch strings.TrimSpace(string(formatOutput)) {
	case "sha1":
		hashLength = 40
	case "sha256":
		hashLength = 64
	default:
		return nil, executionError("read object format", errors.New("unsupported object format"))
	}
	return &Repository{root: filepath.Clean(root), hashLength: hashLength}, nil
}

// Head returns the current HEAD as a complete commit object ID.
func (r *Repository) Head(ctx context.Context) (string, error) {
	return r.canonicalCommit(ctx, "read HEAD", "HEAD", false)
}

// ValidateCommit verifies the complete commit object and its relationship to the current cycle.
func (r *Repository) ValidateCommit(ctx context.Context, startHead, commit string) error {
	if err := r.validateHash(startHead); err != nil {
		return err
	}
	if err := r.validateHash(commit); err != nil {
		return err
	}
	canonicalStart, err := r.canonicalCommit(ctx, "read start head", startHead, true)
	if err != nil {
		return err
	}
	if canonicalStart != strings.ToLower(startHead) {
		return ErrCommitNotFound
	}
	canonicalCommit, err := r.canonicalCommit(ctx, "read commit", commit, true)
	if err != nil {
		return err
	}
	if canonicalCommit != strings.ToLower(commit) {
		return ErrCommitNotFound
	}
	if canonicalStart == canonicalCommit {
		return ErrBeforeStart
	}
	isDescendant, err := r.isAncestor(ctx, canonicalStart, canonicalCommit)
	if err != nil {
		return err
	}
	if !isDescendant {
		return ErrBeforeStart
	}
	head, err := r.Head(ctx)
	if err != nil {
		return err
	}
	isReachable, err := r.isAncestor(ctx, canonicalCommit, head)
	if err != nil {
		return err
	}
	if !isReachable {
		return ErrNotReachable
	}
	return nil
}

// CommitPaths returns the first-parent change paths for a commit.
func (r *Repository) CommitPaths(ctx context.Context, commit string) ([]string, error) {
	if err := r.validateHash(commit); err != nil {
		return nil, err
	}
	if err := r.ensureCommit(ctx, commit); err != nil {
		return nil, err
	}
	parents, err := r.command(ctx, "read commit parents", "rev-list", "--parents", "-n", "1", commit)
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(string(parents))
	if len(fields) == 0 {
		return nil, executionError("read commit parents", errors.New("empty parent list"))
	}
	base := ""
	if len(fields) > 1 {
		base = fields[1]
	} else {
		base, err = r.emptyTree(ctx)
		if err != nil {
			return nil, err
		}
	}
	output, err := r.command(ctx, "read commit paths", "diff", "--no-ext-diff", "--no-renames", "--name-only", "-z", base, commit)
	if err != nil {
		return nil, err
	}
	paths, err := sortedUniqueNULPathsChecked(output)
	if err != nil {
		return nil, executionError("parse commit paths", err)
	}
	return paths, nil
}

// UncommittedPaths returns all non-ignored paths currently changed in the worktree.
func (r *Repository) UncommittedPaths(ctx context.Context) ([]string, error) {
	output, err := r.command(ctx, "read worktree paths", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return nil, err
	}
	paths, err := parseStatusPathsChecked(output)
	if err != nil {
		return nil, executionError("parse worktree paths", err)
	}
	return paths, nil
}

func (r *Repository) ensureCommit(ctx context.Context, hash string) error {
	if err := r.validateHash(hash); err != nil {
		return err
	}
	canonical, err := r.canonicalCommit(ctx, "check commit object", hash, true)
	if err != nil {
		return err
	}
	if canonical != strings.ToLower(hash) {
		return ErrCommitNotFound
	}
	return nil
}

func (r *Repository) canonicalCommit(ctx context.Context, operation, value string, missingIsNotFound bool) (string, error) {
	output, err := r.command(ctx, operation, "rev-parse", "--verify", value+"^{commit}")
	if err != nil {
		if missingIsNotFound {
			if _, ok := commandExitCode(err); ok {
				return "", ErrCommitNotFound
			}
		}
		return "", err
	}
	hash := strings.TrimSpace(string(output))
	if err := r.validateHash(hash); err != nil {
		return "", executionError(operation, err)
	}
	return strings.ToLower(hash), nil
}

func (r *Repository) isAncestor(ctx context.Context, ancestor, descendant string) (bool, error) {
	if _, err := r.command(ctx, "check commit ancestry", "merge-base", "--is-ancestor", ancestor, descendant); err == nil {
		return true, nil
	} else if exitCode, ok := commandExitCode(err); ok && exitCode == 1 {
		return false, nil
	} else {
		return false, executionError("check commit ancestry", err)
	}
}

func (r *Repository) emptyTree(ctx context.Context) (string, error) {
	output, err := r.commandWithInput(ctx, "read empty tree", strings.NewReader(""), "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return "", err
	}
	hash := strings.TrimSpace(string(output))
	if err := r.validateHash(hash); err != nil {
		return "", executionError("read empty tree", err)
	}
	return hash, nil
}

func (r *Repository) validateHash(hash string) error {
	if len(hash) != r.hashLength {
		return ErrInvalidHash
	}
	for _, char := range hash {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') && (char < 'A' || char > 'F') {
			return ErrInvalidHash
		}
	}
	return nil
}

func (r *Repository) command(ctx context.Context, operation string, args ...string) ([]byte, error) {
	output, err := run(ctx, r.root, nil, args...)
	if err != nil {
		return nil, annotateCommandError(operation, err)
	}
	return output, nil
}

func (r *Repository) commandWithInput(ctx context.Context, operation string, input io.Reader, args ...string) ([]byte, error) {
	output, err := run(ctx, r.root, input, args...)
	if err != nil {
		return nil, annotateCommandError(operation, err)
	}
	return output, nil
}

type commandError struct {
	operation string
	exitCode  int
}

func (e *commandError) Error() string { return fmt.Sprintf("git %s failed", e.operation) }
func (e *commandError) Unwrap() error { return ErrExecution }

func annotateCommandError(operation string, err error) error {
	var commandErr *commandError
	if errors.As(err, &commandErr) {
		commandErr.operation = operation
		return commandErr
	}
	return executionError(operation, err)
}

func run(ctx context.Context, directory string, input io.Reader, args ...string) ([]byte, error) {
	if len(args) == 0 {
		return nil, executionError("run Git", errors.New("empty command"))
	}
	command := exec.CommandContext(ctx, "git", args...)
	command.Dir = directory
	command.Stdin = input
	command.Stderr = io.Discard
	var stdout bytes.Buffer
	command.Stdout = &stdout
	if err := command.Run(); err != nil {
		exitCode := -1
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
		return nil, &commandError{operation: "run Git", exitCode: exitCode}
	}
	return stdout.Bytes(), nil
}

func executionError(operation string, _ error) error {
	return fmt.Errorf("%w: %s", ErrExecution, operation)
}

func commandExitCode(err error) (int, bool) {
	var commandErr *commandError
	if errors.As(err, &commandErr) {
		if commandErr.exitCode < 0 {
			return 0, false
		}
		return commandErr.exitCode, true
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return 0, false
	}
	return exitErr.ExitCode(), true
}

func sortedUniqueNULPaths(output []byte) []string {
	paths, _ := sortedUniqueNULPathsChecked(output)
	return paths
}

func sortedUniqueNULPathsChecked(output []byte) ([]string, error) {
	if len(output) > 0 && output[len(output)-1] != 0 {
		return nil, errors.New("NUL-delimited path output is not terminated")
	}
	paths := make(map[string]struct{})
	for _, path := range bytes.Split(output, []byte{0}) {
		if len(path) == 0 {
			continue
		}
		paths[string(path)] = struct{}{}
	}
	return sortedPaths(paths), nil
}

func parseStatusPaths(output []byte) []string {
	paths, _ := parseStatusPathsChecked(output)
	return paths
}

func parseStatusPathsChecked(output []byte) ([]string, error) {
	if len(output) > 0 && output[len(output)-1] != 0 {
		return nil, errors.New("NUL-delimited status output is not terminated")
	}
	paths := make(map[string]struct{})
	records := bytes.Split(output, []byte{0})
	for index := 0; index < len(records)-1; index++ {
		record := records[index]
		if len(record) < 4 || record[2] != ' ' {
			return nil, errors.New("malformed porcelain status record")
		}
		statusIndex, statusWorktree := record[0], record[1]
		path := record[3:]
		if len(path) == 0 {
			return nil, errors.New("porcelain status record has no path")
		}
		paths[string(path)] = struct{}{}
		if (statusIndex == 'R' || statusIndex == 'C' || statusWorktree == 'R' || statusWorktree == 'C') && index+1 < len(records) {
			index++
			if index >= len(records)-1 || len(records[index]) == 0 {
				return nil, errors.New("rename status record has no source path")
			}
			paths[string(records[index])] = struct{}{}
		}
	}
	return sortedPaths(paths), nil
}

func sortedPaths(paths map[string]struct{}) []string {
	result := make([]string, 0, len(paths))
	for path := range paths {
		result = append(result, path)
	}
	sort.Strings(result)
	return result
}
