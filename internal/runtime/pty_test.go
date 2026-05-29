package runtime

import (
	"testing"
)

func TestManager_New(t *testing.T) {
	m := NewManager("/tmp/logs", 1024, 0, 0)
	if m == nil {
		t.Fatal("expected non-nil manager")
	}
	if m.started {
		t.Error("expected not started")
	}
}

func TestManager_SetID(t *testing.T) {
	m := NewManager("/tmp/logs", 1024, 0, 0)
	m.SetID("sess-abc")
	if m.id != "sess-abc" {
		t.Errorf("unexpected id: %s", m.id)
	}
}

func TestManager_PID_NotStarted(t *testing.T) {
	m := NewManager("/tmp/logs", 1024, 0, 0)
	if m.PID() != 0 {
		t.Error("expected PID 0 when not started")
	}
}

func TestManager_LastOutput_NotStarted(t *testing.T) {
	m := NewManager("/tmp/logs", 1024, 0, 0)
	out := m.LastOutput()
	if len(out) != 0 {
		t.Error("expected empty output when not started")
	}
}

func TestManager_ReadStream_NotStarted(t *testing.T) {
	m := NewManager("/tmp/logs", 1024, 0, 0)
	ch := m.ReadStream()
	if ch == nil {
		t.Error("expected non-nil channel")
	}
}

func TestManager_Write_NotStarted(t *testing.T) {
	m := NewManager("/tmp/logs", 1024, 0, 0)
	err := m.Write([]byte("hello"))
	if err == nil {
		t.Error("expected error when writing to non-started manager")
	}
}
