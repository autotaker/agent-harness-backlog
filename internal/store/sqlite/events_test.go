package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/autotaker/agent-harness-backlog/internal/domain"
)

func TestListEventsPreservesUnknownAndInvalidPayloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.db")
	writer := openMigratedStore(t, path)
	defer writer.Close()

	now := timestampForTest()
	if _, err := writer.DB().Exec(`INSERT INTO epics(id, title, created_at, updated_at) VALUES (1, 'Epic', ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.DB().Exec(`INSERT INTO backlogs(id, epic_id, title, description, status, created_by, version, created_at, updated_at, closed_at) VALUES (1, 1, 'Backlog', '', 'open', 'worker', 4, ?, ?, NULL)`, now, now); err != nil {
		t.Fatal(err)
	}

	const validPayload = `{"from":"open","to":"in_progress"}`
	events := []struct {
		id             int
		sequence       int
		eventType      string
		payloadVersion int
		payload        string
	}{
		{id: 1, sequence: 1, eventType: "future_event", payloadVersion: 1, payload: `{"future":true}`},
		{id: 2, sequence: 2, eventType: "status_changed", payloadVersion: 99, payload: `{"future":true}`},
		{id: 3, sequence: 3, eventType: "status_changed", payloadVersion: 1, payload: `{"from":"open"}`},
		{id: 4, sequence: 4, eventType: "status_changed", payloadVersion: 1, payload: validPayload},
	}
	for _, event := range events {
		if _, err := writer.DB().Exec(`INSERT INTO backlog_events(id, backlog_id, sequence, event_type, payload_version, actor, occurred_at, payload) VALUES (?, 1, ?, ?, ?, 'worker', ?, ?)`, event.id, event.sequence, event.eventType, event.payloadVersion, now, event.payload); err != nil {
			t.Fatalf("insert event %d: %v", event.id, err)
		}
	}

	reader, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	backlogID := int64(1)
	got, err := reader.ListEvents(context.Background(), EventFilter{BacklogID: &backlogID})
	if err != nil {
		t.Fatalf("ListEvents() error = %v", err)
	}
	if len(got) != len(events) {
		t.Fatalf("ListEvents() returned %d events, want %d", len(got), len(events))
	}
	for index, want := range events {
		event := got[index]
		if event.ID != int64(want.id) || event.BacklogID != 1 || event.EpicID != 1 || event.BacklogTitle != "Backlog" || event.Sequence != int64(want.sequence) || event.EventType != domain.EventType(want.eventType) || event.PayloadVersion != want.payloadVersion || event.Actor != "worker" {
			t.Errorf("event %d metadata = %#v", want.id, event)
		}
		if string(event.Payload) != want.payload {
			t.Errorf("event %d payload = %q, want %q", want.id, event.Payload, want.payload)
		}
	}
}
