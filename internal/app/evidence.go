package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
	gitboundary "github.com/autotaker/agent-harness-backlog/internal/git"
	"github.com/autotaker/agent-harness-backlog/internal/store/sqlite"
)

type evidenceEntry struct {
	event      domain.Event
	payload    domain.CompletionEvidenceV1
	superseded bool
}

type evidenceCycle struct {
	startSequence int64
	startHead     string
	entries       []*evidenceEntry
}

// AddEvidence records one commit relation for the current work cycle.
func (s *Service) AddEvidence(ctx context.Context, input EvidenceInput) (EvidenceMutationResult, error) {
	return s.recordEvidence(ctx, input, domain.EvidenceKindCommit, false)
}

// NoneEvidence records a verified no-change work cycle.
func (s *Service) NoneEvidence(ctx context.Context, input EvidenceInput) (EvidenceMutationResult, error) {
	return s.recordEvidence(ctx, input, domain.EvidenceKindNone, false)
}

// ReplaceEvidence supersedes current evidence with a new commit relation.
func (s *Service) ReplaceEvidence(ctx context.Context, input EvidenceInput) (EvidenceMutationResult, error) {
	return s.recordEvidence(ctx, input, domain.EvidenceKindCommit, true)
}

// ListEvidence returns saved evidence without invoking Git.
func (s *Service) ListEvidence(ctx context.Context, backlogID int64, all bool) ([]EvidenceRecord, error) {
	if _, err := s.Store.GetBacklog(ctx, backlogID); err != nil {
		return nil, err
	}
	events, err := s.Store.ListEventsForBacklog(ctx, backlogID)
	if err != nil {
		return nil, err
	}
	cycles, err := evidenceCycles(events)
	if err != nil {
		return nil, err
	}
	if !all {
		if len(cycles) == 0 {
			return []EvidenceRecord{}, nil
		}
		return evidenceRecords(cycles[len(cycles)-1], false), nil
	}
	result := make([]EvidenceRecord, 0)
	for _, cycle := range cycles {
		result = append(result, evidenceRecords(cycle, true)...)
	}
	return result, nil
}

func (s *Service) recordEvidence(ctx context.Context, input EvidenceInput, kind domain.EvidenceKind, replace bool) (EvidenceMutationResult, error) {
	var result EvidenceMutationResult
	if err := validateActor(input.Actor); err != nil {
		return result, err
	}
	if err := validateEvidenceInput(input, kind, replace); err != nil {
		return result, err
	}
	backlog, err := s.Store.GetBacklog(ctx, input.BacklogID)
	if err != nil {
		return result, err
	}
	if input.IfVersion != nil && *input.IfVersion != backlog.Version {
		return result, &sqlite.VersionConflictError{BacklogID: input.BacklogID, Expected: *input.IfVersion, Actual: backlog.Version}
	}
	if backlog.Status != domain.StatusInProgress && !(replace && backlog.Status == domain.StatusDone) {
		return result, domain.ErrInvalidTransition
	}
	events, err := s.Store.ListEventsForBacklog(ctx, input.BacklogID)
	if err != nil {
		return result, err
	}
	cycle, err := currentEvidenceCycle(events)
	if err != nil {
		return result, err
	}
	if cycle.startHead == "" {
		return result, ErrStartHeadUnavailable
	}
	if err := validateEvidenceRelation(input, kind, replace, backlog.Status, cycle); err != nil {
		return result, err
	}

	var warning *EvidenceWarning
	if kind == domain.EvidenceKindCommit {
		repository, err := gitboundary.Discover(ctx)
		if err != nil {
			return result, err
		}
		if err := repository.ValidateCommit(ctx, cycle.startHead, input.Commit); err != nil {
			return result, err
		}
		commitPaths, err := repository.CommitPaths(ctx, input.Commit)
		if err != nil {
			return result, gitPathError("read commit paths", err)
		}
		uncommittedPaths, err := repository.UncommittedPaths(ctx)
		if err != nil {
			return result, gitPathError("read worktree paths", err)
		}
		if overlap := intersectPaths(commitPaths, uncommittedPaths); len(overlap) > 0 {
			warning = &EvidenceWarning{Commit: input.Commit, Paths: overlap}
		}
	} else {
		repository, err := gitboundary.Discover(ctx)
		if err != nil {
			return result, err
		}
		head, err := repository.Head(ctx)
		if err != nil {
			return result, err
		}
		if !strings.EqualFold(head, cycle.startHead) {
			return result, ErrNoneEvidenceInvalid
		}
		paths, err := repository.UncommittedPaths(ctx)
		if err != nil {
			return result, gitPathError("read worktree paths", err)
		}
		if len(paths) > 0 {
			return result, ErrNoneEvidenceInvalid
		}
	}

	payload := domain.CompletionEvidenceV1{Kind: kind, Commit: input.Commit, Reason: input.Reason, SupersedesSequences: append([]int64(nil), input.SupersedesSequences...)}
	err = s.write(ctx, func(tx *sqlite.Tx) error {
		current, err := tx.GetBacklogTx(ctx, input.BacklogID)
		if err != nil {
			return err
		}
		if input.IfVersion != nil && *input.IfVersion != current.Version {
			return &sqlite.VersionConflictError{BacklogID: input.BacklogID, Expected: *input.IfVersion, Actual: current.Version}
		}
		if current.Status != domain.StatusInProgress && !(replace && current.Status == domain.StatusDone) {
			return domain.ErrInvalidTransition
		}
		currentEvents, err := tx.ListEventsForBacklog(ctx, input.BacklogID)
		if err != nil {
			return err
		}
		currentCycle, err := currentEvidenceCycle(currentEvents)
		if err != nil {
			return err
		}
		if currentCycle.startHead == "" {
			return ErrStartHeadUnavailable
		}
		if err := validateEvidenceRelation(input, kind, replace, current.Status, currentCycle); err != nil {
			return err
		}
		now := s.now()
		if err := tx.UpdateBacklogTimestamp(ctx, current.ID, current.Version, now); err != nil {
			return err
		}
		event := mustNewEvent(current.ID, current.Version+1, domain.EventCompletionEvidenceRecorded, input.Actor, now, payload)
		event, err = tx.InsertEvent(ctx, event)
		if err != nil {
			return err
		}
		updated, err := tx.GetBacklogTx(ctx, current.ID)
		if err != nil {
			return err
		}
		result.Backlog = updated
		result.Events = []domain.Event{event}
		return nil
	})
	if err != nil {
		return EvidenceMutationResult{}, err
	}
	result.Warning = warning
	return result, nil
}

func validateEvidenceInput(input EvidenceInput, kind domain.EvidenceKind, replace bool) error {
	if err := validateEvidenceSyntax(input, kind); err != nil {
		return err
	}
	payload := domain.CompletionEvidenceV1{Kind: kind, Commit: input.Commit, Reason: input.Reason, SupersedesSequences: input.SupersedesSequences}
	if _, err := domain.EncodePayload(domain.EventCompletionEvidenceRecorded, payload); err != nil {
		return err
	}
	if replace && len(input.SupersedesSequences) == 0 {
		return fmt.Errorf("%w: replace requires --supersedes", domain.ErrInvalidInput)
	}
	if !replace && len(input.SupersedesSequences) > 0 {
		return fmt.Errorf("%w: add does not accept superseded evidence", domain.ErrInvalidInput)
	}
	return nil
}

func validateEvidenceSyntax(input EvidenceInput, kind domain.EvidenceKind) error {
	switch kind {
	case domain.EvidenceKindCommit:
		if !isCompleteHexHash(input.Commit) {
			return fmt.Errorf("%w: commit must be a complete commit hash", domain.ErrInvalidInput)
		}
		if input.Reason != "" {
			return fmt.Errorf("%w: commit evidence must not include a reason", domain.ErrInvalidInput)
		}
	case domain.EvidenceKindNone:
		if input.Commit != "" {
			return fmt.Errorf("%w: none evidence must not include a commit", domain.ErrInvalidInput)
		}
		switch input.Reason {
		case domain.EvidenceReasonReadOnly, domain.EvidenceReasonQA:
		default:
			return fmt.Errorf("%w: none evidence reason is invalid", domain.ErrInvalidInput)
		}
		if len(input.SupersedesSequences) != 0 {
			return fmt.Errorf("%w: none evidence must not supersede evidence", domain.ErrInvalidInput)
		}
	default:
		return fmt.Errorf("%w: evidence kind is invalid", domain.ErrInvalidInput)
	}
	previous := int64(0)
	for _, sequence := range input.SupersedesSequences {
		if sequence < 1 || sequence <= previous {
			return fmt.Errorf("%w: superseded sequences must be strictly increasing positive integers", domain.ErrInvalidInput)
		}
		previous = sequence
	}
	return nil
}

func isCompleteHexHash(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	for _, char := range value {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') && (char < 'A' || char > 'F') {
			return false
		}
	}
	return true
}

func validateEvidenceRelation(input EvidenceInput, kind domain.EvidenceKind, replace bool, status domain.Status, cycle *evidenceCycle) error {
	active := activeEvidence(cycle)
	if kind == domain.EvidenceKindNone {
		if status != domain.StatusInProgress {
			return domain.ErrInvalidTransition
		}
		if replace {
			return fmt.Errorf("%w: none evidence cannot replace evidence", domain.ErrInvalidInput)
		}
		if len(active) != 0 {
			return ErrEvidenceKindConflict
		}
		return nil
	}
	if !replace {
		for _, entry := range active {
			if entry.payload.Kind == domain.EvidenceKindNone {
				return ErrEvidenceKindConflict
			}
		}
		return nil
	}
	if len(input.SupersedesSequences) == 0 {
		return fmt.Errorf("%w: replace requires evidence targets", domain.ErrInvalidInput)
	}
	bySequence := make(map[int64]*evidenceEntry, len(active))
	for _, entry := range active {
		bySequence[entry.event.Sequence] = entry
	}
	for _, sequence := range input.SupersedesSequences {
		entry, ok := bySequence[sequence]
		if !ok {
			return ErrEvidenceNotFound
		}
		if status == domain.StatusDone && entry.payload.Kind != domain.EvidenceKindCommit {
			return ErrEvidenceKindConflict
		}
	}
	return nil
}

func validateCompleteEvidence(cycle *evidenceCycle) error {
	if cycle == nil || cycle.startHead == "" {
		return ErrStartHeadUnavailable
	}
	active := activeEvidence(cycle)
	if len(active) == 0 {
		return ErrCommitEvidenceRequired
	}
	none := 0
	for _, entry := range active {
		if entry.payload.Kind == domain.EvidenceKindNone {
			none++
		}
	}
	if none > 0 {
		if none != 1 || len(active) != 1 {
			return ErrEvidenceKindConflict
		}
	}
	return nil
}

func (s *Service) validateCompleteGit(ctx context.Context, backlogID int64) error {
	backlog, err := s.Store.GetBacklog(ctx, backlogID)
	if err != nil {
		return err
	}
	if backlog.Status != domain.StatusInProgress {
		return nil
	}
	events, err := s.Store.ListEventsForBacklog(ctx, backlogID)
	if err != nil {
		return err
	}
	cycle, err := currentEvidenceCycle(events)
	if err != nil {
		return err
	}
	if err := validateCompleteEvidence(cycle); err != nil {
		return err
	}
	repository, err := gitboundary.Discover(ctx)
	if err != nil {
		return err
	}
	active := activeEvidence(cycle)
	if active[0].payload.Kind == domain.EvidenceKindNone {
		head, err := repository.Head(ctx)
		if err != nil {
			return err
		}
		if !strings.EqualFold(head, cycle.startHead) {
			return ErrNoneEvidenceInvalid
		}
		paths, err := repository.UncommittedPaths(ctx)
		if err != nil {
			return gitPathError("read worktree paths", err)
		}
		if len(paths) != 0 {
			return ErrNoneEvidenceInvalid
		}
		return nil
	}
	for _, entry := range active {
		if err := repository.ValidateCommit(ctx, cycle.startHead, entry.payload.Commit); err != nil {
			return err
		}
	}
	return nil
}

func evidenceCycles(events []domain.Event) ([]*evidenceCycle, error) {
	cycles := make([]*evidenceCycle, 0)
	for _, event := range events {
		if event.EventType == domain.EventStatusChanged {
			decoded, err := domain.DecodePayload(event.EventType, event.PayloadVersion, event.Payload)
			if err != nil {
				return nil, err
			}
			var from, to domain.Status
			var startHead string
			switch value := decoded.(type) {
			case domain.StatusChangedV1:
				from, to = value.From, value.To
			case domain.StatusChangedV2:
				from, to, startHead = value.From, value.To, value.StartHead
			default:
				return nil, fmt.Errorf("%w: status changed payload type", domain.ErrInvalidEventPayload)
			}
			if from == domain.StatusOpen && to == domain.StatusInProgress {
				cycles = append(cycles, &evidenceCycle{startSequence: event.Sequence, startHead: startHead})
			}
		}
		if event.EventType != domain.EventCompletionEvidenceRecorded || len(cycles) == 0 {
			continue
		}
		decoded, err := domain.DecodePayload(event.EventType, event.PayloadVersion, event.Payload)
		if err != nil {
			return nil, err
		}
		payload, ok := decoded.(domain.CompletionEvidenceV1)
		if !ok {
			return nil, fmt.Errorf("%w: completion evidence payload type", domain.ErrInvalidEventPayload)
		}
		cycle := cycles[len(cycles)-1]
		cycle.entries = append(cycle.entries, &evidenceEntry{event: event, payload: payload})
	}
	for _, cycle := range cycles {
		if err := applySuperseded(cycle); err != nil {
			return nil, err
		}
	}
	return cycles, nil
}

func applySuperseded(cycle *evidenceCycle) error {
	bySequence := make(map[int64]*evidenceEntry, len(cycle.entries))
	for _, entry := range cycle.entries {
		for _, sequence := range entry.payload.SupersedesSequences {
			target, ok := bySequence[sequence]
			if !ok {
				return fmt.Errorf("%w: superseded evidence sequence %d", ErrEvidenceNotFound, sequence)
			}
			target.superseded = true
		}
		bySequence[entry.event.Sequence] = entry
	}
	return nil
}

func currentEvidenceCycle(events []domain.Event) (*evidenceCycle, error) {
	cycles, err := evidenceCycles(events)
	if err != nil {
		return nil, err
	}
	if len(cycles) == 0 {
		return &evidenceCycle{}, nil
	}
	return cycles[len(cycles)-1], nil
}

func activeEvidence(cycle *evidenceCycle) []*evidenceEntry {
	if cycle == nil {
		return nil
	}
	result := make([]*evidenceEntry, 0, len(cycle.entries))
	for _, entry := range cycle.entries {
		if !entry.superseded {
			result = append(result, entry)
		}
	}
	return result
}

func evidenceRecords(cycle *evidenceCycle, includeSuperseded bool) []EvidenceRecord {
	if cycle == nil {
		return []EvidenceRecord{}
	}
	result := make([]EvidenceRecord, 0, len(cycle.entries))
	for _, entry := range cycle.entries {
		if !includeSuperseded && entry.superseded {
			continue
		}
		result = append(result, EvidenceRecord{
			ID:                  entry.event.ID,
			BacklogID:           entry.event.BacklogID,
			Sequence:            entry.event.Sequence,
			Kind:                entry.payload.Kind,
			Commit:              entry.payload.Commit,
			Reason:              entry.payload.Reason,
			Actor:               entry.event.Actor,
			OccurredAt:          entry.event.OccurredAt,
			SupersedesSequences: append([]int64(nil), entry.payload.SupersedesSequences...),
			Superseded:          entry.superseded,
		})
	}
	return result
}

func gitPathError(operation string, err error) error {
	if errors.Is(err, gitboundary.ErrExecution) {
		return err
	}
	return fmt.Errorf("%w: %s: %v", gitboundary.ErrExecution, operation, err)
}

func intersectPaths(left, right []string) []string {
	set := make(map[string]struct{}, len(left))
	for _, path := range left {
		set[path] = struct{}{}
	}
	result := make([]string, 0)
	for _, path := range right {
		if _, ok := set[path]; ok {
			result = append(result, path)
		}
	}
	sort.Strings(result)
	return result
}
