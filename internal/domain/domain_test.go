package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestStatusTransitionTable(t *testing.T) {
	tests := []struct {
		name    string
		from    Status
		action  LifecycleAction
		want    Status
		wantErr error
	}{
		{name: "start", from: StatusOpen, action: ActionStart, want: StatusInProgress},
		{name: "release", from: StatusInProgress, action: ActionRelease, want: StatusOpen},
		{name: "complete", from: StatusInProgress, action: ActionComplete, want: StatusDone},
		{name: "cancel open", from: StatusOpen, action: ActionCancel, want: StatusCancelled},
		{name: "reopen done", from: StatusDone, action: ActionReopen, want: StatusOpen},
		{name: "reject open complete", from: StatusOpen, action: ActionComplete, wantErr: ErrInvalidTransition},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := test.from.Transition(test.action)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("Transition() error = %v, want %v", err, test.wantErr)
			}
			if got != test.want {
				t.Fatalf("Transition() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestDecodePayloadRejectsUnknownFields(t *testing.T) {
	_, err := DecodePayload(EventCommented, 1, []byte(`{"body":"note","unexpected":true}`))
	if !errors.Is(err, ErrInvalidEventPayload) {
		t.Fatalf("DecodePayload() error = %v, want ErrInvalidEventPayload", err)
	}
}

func TestStatusChangedV2AndCompletionEvidenceSchemas(t *testing.T) {
	commit := strings.Repeat("a", 40)
	statusPayload, err := EncodePayload(EventStatusChanged, StatusChangedV2{From: StatusOpen, To: StatusInProgress, StartHead: commit})
	if err != nil {
		t.Fatal(err)
	}
	decodedStatus, err := DecodePayload(EventStatusChanged, 2, statusPayload)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := decodedStatus.(StatusChangedV2); !ok || got.StartHead != commit {
		t.Fatalf("decoded status = %#v, want v2 with start head", decodedStatus)
	}
	event, err := NewEvent(1, 1, EventStatusChanged, "worker", time.Unix(1, 0), StatusChangedV2{From: StatusOpen, To: StatusInProgress, StartHead: commit})
	if err != nil {
		t.Fatal(err)
	}
	if event.PayloadVersion != 2 {
		t.Fatalf("v2 status event version = %d, want 2", event.PayloadVersion)
	}
	legacy, err := NewEvent(1, 2, EventStatusChanged, "worker", time.Unix(1, 0), StatusChangedV1{From: StatusInProgress, To: StatusOpen})
	if err != nil {
		t.Fatal(err)
	}
	if legacy.PayloadVersion != 1 {
		t.Fatalf("v1 status event version = %d, want 1", legacy.PayloadVersion)
	}

	for _, evidence := range []CompletionEvidenceV1{
		{Kind: EvidenceKindCommit, Commit: commit},
		{Kind: EvidenceKindNone, Reason: EvidenceReasonQA},
	} {
		payload, encodeErr := EncodePayload(EventCompletionEvidenceRecorded, evidence)
		if encodeErr != nil {
			t.Fatalf("encode %#v: %v", evidence, encodeErr)
		}
		decoded, decodeErr := DecodePayload(EventCompletionEvidenceRecorded, 1, payload)
		if decodeErr != nil {
			t.Fatalf("decode %#v: %v", evidence, decodeErr)
		}
		if got, ok := decoded.(CompletionEvidenceV1); !ok || got.Kind != evidence.Kind {
			t.Fatalf("decoded evidence = %#v, want %#v", decoded, evidence)
		}
	}
}

func TestCompletionEvidenceSchemaRejectsUnsupportedShapes(t *testing.T) {
	commit := strings.Repeat("a", 40)
	tests := []struct {
		name      string
		eventType EventType
		version   int
		payload   string
	}{
		{name: "unknown kind", eventType: EventCompletionEvidenceRecorded, version: 1, payload: `{"kind":"task","commit":"` + commit + `"}`},
		{name: "none without reason", eventType: EventCompletionEvidenceRecorded, version: 1, payload: `{"kind":"none"}`},
		{name: "commit with reason", eventType: EventCompletionEvidenceRecorded, version: 1, payload: `{"kind":"commit","commit":"` + commit + `","reason":"qa"}`},
		{name: "status v2 on non-start", eventType: EventStatusChanged, version: 2, payload: `{"from":"in_progress","to":"open","start_head":"` + commit + `"}`},
		{name: "status v2 missing start head", eventType: EventStatusChanged, version: 2, payload: `{"from":"open","to":"in_progress"}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := DecodePayload(test.eventType, test.version, []byte(test.payload)); !errors.Is(err, ErrInvalidEventPayload) {
				t.Fatalf("DecodePayload() error = %v, want ErrInvalidEventPayload", err)
			}
		})
	}
}

func TestResolveActorValuesOrder(t *testing.T) {
	actor, err := ResolveActorValues("explicit", "environment", "username")
	if err != nil || actor != "explicit" {
		t.Fatalf("explicit actor = %q, %v", actor, err)
	}
	actor, err = ResolveActorValues("", "environment", "username")
	if err != nil || actor != "environment" {
		t.Fatalf("environment actor = %q, %v", actor, err)
	}
	actor, err = ResolveActorValues("", "", "username")
	if err != nil || actor != "user:username" {
		t.Fatalf("OS actor = %q, %v", actor, err)
	}
}
