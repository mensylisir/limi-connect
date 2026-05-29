package hooks

import (
	"context"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	h := New([]Hook{
		{On: EventMessage, Action: ActionShell, Command: "echo test"},
	})
	if h == nil {
		t.Fatal("expected non-nil hooks")
	}
}

func TestFire_NoPanic(t *testing.T) {
	h := New([]Hook{
		{On: EventMessage, Action: ActionShell, Command: "echo hello"},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Fire is async and must not block.
	h.Fire(ctx, EventMessage, map[string]string{"user": "alice"})
	time.Sleep(100 * time.Millisecond) // allow goroutine to start
}

func TestFire_UnknownEvent(t *testing.T) {
	h := New([]Hook{
		{On: EventMessage, Action: ActionShell, Command: "echo hello"},
	})
	// No hooks for EventError — should be a silent no-op.
	h.Fire(context.Background(), EventError, map[string]string{"msg": "fail"})
}

func TestFire_NilHooks(t *testing.T) {
	var h *Hooks
	// Must not panic when calling Fire on a nil receiver.
	h.Fire(context.Background(), EventMessage, nil)
}

func TestFire_PanicRecovery(t *testing.T) {
	// This test intentionally triggers a bad command to verify fail-open.
	h := New([]Hook{
		{On: EventError, Action: ActionShell, Command: "exit 1"},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	h.Fire(ctx, EventError, map[string]string{"test": "1"})
	time.Sleep(100 * time.Millisecond)
}
