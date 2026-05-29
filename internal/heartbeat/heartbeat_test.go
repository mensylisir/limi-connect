package heartbeat

import (
	"testing"
	"time"
)

func TestMonitor_Basic(t *testing.T) {
	dir := t.TempDir()
	m := NewMonitor(dir, 100*time.Millisecond)
	m.SetCallback(func() {})
	m.Start()
	defer m.Stop()

	time.Sleep(250 * time.Millisecond)
	status := m.GetStatus()
	if status.RunCount < 2 {
		t.Fatalf("expected at least 2 beats, got %d", status.RunCount)
	}
}

func TestMonitor_ErrorTracking(t *testing.T) {
	dir := t.TempDir()
	m := NewMonitor(dir, time.Hour)
	m.MarkError()
	m.MarkError()

	status := m.GetStatus()
	if status.ErrorCount != 2 {
		t.Fatalf("expected 2 errors, got %d", status.ErrorCount)
	}
}

func TestMonitor_Persistence(t *testing.T) {
	dir := t.TempDir()
	m1 := NewMonitor(dir, time.Hour)
	m1.MarkError()

	m2 := NewMonitor(dir, time.Hour)
	status := m2.GetStatus()
	if status.ErrorCount != 1 {
		t.Fatalf("expected 1 error after reload, got %d", status.ErrorCount)
	}
}
