package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
	"github.com/autotaker/agent-harness-backlog/internal/store/sqlite"
)

func TestEvidenceLifecycleAndOverlapWarning(t *testing.T) {
	root := newEvidenceGitRepository(t)
	t.Chdir(root)

	store, err := sqlite.OpenWriter(filepath.Join(root, ".backlog", "backlog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	service := New(store, nil)
	ctx := context.Background()
	ep, err := service.CreateEpic(ctx, CreateEpicInput{Title: "Evidence"})
	if err != nil {
		t.Fatal(err)
	}
	created, err := service.CreateBacklog(ctx, CreateBacklogInput{EpicID: ep.ID, Title: "tracked", Actor: "worker", Assignee: stringPtr("worker")})
	if err != nil {
		t.Fatal(err)
	}
	started, err := service.Start(ctx, LifecycleInput{BacklogID: created.Backlog.ID, Actor: "worker"})
	if err != nil {
		t.Fatal(err)
	}
	if len(started.Events) != 1 || started.Events[0].PayloadVersion != 2 {
		t.Fatalf("start events = %#v, want one v2 status event", started.Events)
	}
	startPayload, err := domain.DecodePayload(domain.EventStatusChanged, 2, started.Events[0].Payload)
	if err != nil {
		t.Fatal(err)
	}
	start := startPayload.(domain.StatusChangedV2)
	if start.StartHead == "" || start.From != domain.StatusOpen || start.To != domain.StatusInProgress {
		t.Fatalf("start payload = %#v", start)
	}

	writeEvidenceFile(t, root, "one.txt", "one")
	gitOutput(t, root, "add", "one.txt")
	gitOutput(t, root, "commit", "-m", "one")
	commitOne := gitOutput(t, root, "rev-parse", "HEAD")
	first, err := service.AddEvidence(ctx, EvidenceInput{BacklogID: created.Backlog.ID, Actor: "root", Commit: commitOne})
	if err != nil {
		t.Fatal(err)
	}
	if first.Warning != nil {
		t.Fatalf("first evidence warning = %#v, want nil", first.Warning)
	}

	writeEvidenceFile(t, root, "two.txt", "two")
	gitOutput(t, root, "add", "two.txt")
	gitOutput(t, root, "commit", "-m", "two")
	commitTwo := gitOutput(t, root, "rev-parse", "HEAD")
	writeEvidenceFile(t, root, "two.txt", "two with local follow-up")
	second, err := service.AddEvidence(ctx, EvidenceInput{BacklogID: created.Backlog.ID, Actor: "root", Commit: commitTwo})
	if err != nil {
		t.Fatal(err)
	}
	if second.Warning == nil || !reflect.DeepEqual(second.Warning.Paths, []string{"two.txt"}) {
		t.Fatalf("second evidence warning = %#v, want two.txt overlap", second.Warning)
	}

	replaced, err := service.ReplaceEvidence(ctx, EvidenceInput{BacklogID: created.Backlog.ID, Actor: "root", Commit: commitTwo, SupersedesSequences: []int64{first.Events[0].Sequence}})
	if err != nil {
		t.Fatal(err)
	}
	if replaced.Warning == nil || !reflect.DeepEqual(replaced.Warning.Paths, []string{"two.txt"}) {
		t.Fatalf("replacement warning = %#v, want two.txt overlap", replaced.Warning)
	}
	active, err := service.ListEvidence(ctx, created.Backlog.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 2 || active[0].Sequence != second.Events[0].Sequence || active[1].Sequence != replaced.Events[0].Sequence {
		t.Fatalf("active evidence = %#v, want second and replacement", active)
	}
	all, err := service.ListEvidence(ctx, created.Backlog.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || !all[0].Superseded || all[1].Superseded || all[2].Superseded {
		t.Fatalf("all evidence = %#v, want one superseded record", all)
	}

	completed, err := service.Complete(ctx, LifecycleInput{BacklogID: created.Backlog.ID, Actor: "worker", IfVersion: int64Ptr(replaced.Backlog.Version)})
	if err != nil {
		t.Fatal(err)
	}
	if completed.Backlog.Status != domain.StatusDone {
		t.Fatalf("completed backlog = %#v", completed.Backlog)
	}

	gitOutput(t, root, "add", "two.txt")
	gitOutput(t, root, "commit", "-m", "clean-up")
	noChange, err := service.CreateBacklog(ctx, CreateBacklogInput{EpicID: ep.ID, Title: "read only", Actor: "worker", Assignee: stringPtr("worker")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Start(ctx, LifecycleInput{BacklogID: noChange.Backlog.ID, Actor: "worker"}); err != nil {
		t.Fatal(err)
	}
	none, err := service.NoneEvidence(ctx, EvidenceInput{BacklogID: noChange.Backlog.ID, Actor: "worker", Reason: domain.EvidenceReasonReadOnly})
	if err != nil {
		t.Fatal(err)
	}
	if none.Warning != nil || len(none.Events) != 1 {
		t.Fatalf("none result = %#v, want one event without warning", none)
	}
	if _, err := service.Complete(ctx, LifecycleInput{BacklogID: noChange.Backlog.ID, Actor: "worker", IfVersion: int64Ptr(none.Backlog.Version)}); err != nil {
		t.Fatal(err)
	}
}

func TestCompleteRejectsWithoutCurrentCycleEvidence(t *testing.T) {
	root := newEvidenceGitRepository(t)
	t.Chdir(root)
	store, err := sqlite.OpenWriter(filepath.Join(root, ".backlog", "backlog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	service := New(store, nil)
	ep, err := service.CreateEpic(context.Background(), CreateEpicInput{Title: "Evidence"})
	if err != nil {
		t.Fatal(err)
	}
	backlog, err := service.CreateBacklog(context.Background(), CreateBacklogInput{EpicID: ep.ID, Title: "missing", Actor: "worker", Assignee: stringPtr("worker")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Start(context.Background(), LifecycleInput{BacklogID: backlog.Backlog.ID, Actor: "worker"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Complete(context.Background(), LifecycleInput{BacklogID: backlog.Backlog.ID, Actor: "worker"}); !errors.Is(err, ErrCommitEvidenceRequired) {
		t.Fatalf("complete error = %v, want ErrCommitEvidenceRequired", err)
	}
	current, err := service.GetBacklog(context.Background(), backlog.Backlog.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Status != domain.StatusInProgress {
		t.Fatalf("rejected complete status = %s", current.Status)
	}
}

func TestEvidenceInputSyntaxUsesInvalidInput(t *testing.T) {
	fullHash := strings.Repeat("a", 40)
	tests := []struct {
		name  string
		input EvidenceInput
		kind  domain.EvidenceKind
	}{
		{name: "short commit", input: EvidenceInput{Commit: "abc"}, kind: domain.EvidenceKindCommit},
		{name: "commit reason", input: EvidenceInput{Commit: fullHash, Reason: domain.EvidenceReasonQA}, kind: domain.EvidenceKindCommit},
		{name: "missing none reason", input: EvidenceInput{}, kind: domain.EvidenceKindNone},
		{name: "none commit", input: EvidenceInput{Commit: fullHash, Reason: domain.EvidenceReasonQA}, kind: domain.EvidenceKindNone},
		{name: "none supersedes", input: EvidenceInput{Reason: domain.EvidenceReasonQA, SupersedesSequences: []int64{1}}, kind: domain.EvidenceKindNone},
		{name: "unordered supersedes", input: EvidenceInput{Commit: fullHash, SupersedesSequences: []int64{2, 1}}, kind: domain.EvidenceKindCommit},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := validateEvidenceInput(test.input, test.kind, false); !errors.Is(err, domain.ErrInvalidInput) {
				t.Fatalf("validateEvidenceInput() error = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func newEvidenceGitRepository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	gitOutput(t, root, "init", "-q")
	gitOutput(t, root, "config", "user.email", "evidence@example.test")
	gitOutput(t, root, "config", "user.name", "Evidence Test")
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".backlog/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "base.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitOutput(t, root, "add", ".gitignore", "base.txt")
	gitOutput(t, root, "commit", "-m", "base")
	return root
}

func writeEvidenceFile(t *testing.T, root, name, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(contents+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func gitOutput(t *testing.T, root string, args ...string) string {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = root
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func stringPtr(value string) *string { return &value }

func int64Ptr(value int64) *int64 { return &value }
