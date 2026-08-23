package domain

import (
	"errors"
	"testing"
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
