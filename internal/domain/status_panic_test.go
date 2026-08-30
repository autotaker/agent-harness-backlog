package domain

import "testing"

func TestStatusTransitionUnknownActionPanics(t *testing.T) {
	if panicValue := captureStatusPanic(func() { _, _ = StatusOpen.Transition(LifecycleAction("unknown")) }); panicValue == nil {
		t.Fatal("unknown lifecycle action did not panic")
	}
}

func captureStatusPanic(call func()) (panicValue any) {
	defer func() { panicValue = recover() }()
	call()
	return nil
}
