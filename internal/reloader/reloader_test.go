package reloader

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestReloader_DetectsChange(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(f, []byte("v1"), 0644); err != nil {
		t.Fatal(err)
	}

	var triggered atomic.Bool
	r := New([]string{f}, 100*time.Millisecond, func() {
		triggered.Store(true)
	})
	r.Start()
	defer r.Stop()

	// Wait for initial snapshot
	time.Sleep(200 * time.Millisecond)

	// Modify file
	if err := os.WriteFile(f, []byte("v2"), 0644); err != nil {
		t.Fatal(err)
	}

	// Wait for detection
	time.Sleep(300 * time.Millisecond)
	if !triggered.Load() {
		t.Error("expected onChange to be triggered")
	}
}

func TestReloader_NoChange_NoTrigger(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(f, []byte("v1"), 0644); err != nil {
		t.Fatal(err)
	}

	var triggered atomic.Bool
	r := New([]string{f}, 100*time.Millisecond, func() {
		triggered.Store(true)
	})
	r.Start()
	defer r.Stop()

	time.Sleep(400 * time.Millisecond)
	if triggered.Load() {
		t.Error("expected no trigger when file unchanged")
	}
}

func TestReloader_MissingFile(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "missing.txt")

	var triggered atomic.Bool
	r := New([]string{f}, 100*time.Millisecond, func() {
		triggered.Store(true)
	})
	r.Start()
	defer r.Stop()

	// Create the file after starting
	time.Sleep(200 * time.Millisecond)
	if err := os.WriteFile(f, []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}

	time.Sleep(300 * time.Millisecond)
	// File creation from missing to existing should trigger because mtime changes from zero to non-zero
	if !triggered.Load() {
		t.Error("expected trigger when missing file appears")
	}
}

func TestReloader_Stop(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(f, []byte("v1"), 0644); err != nil {
		t.Fatal(err)
	}

	var count atomic.Int32
	r := New([]string{f}, 50*time.Millisecond, func() {
		count.Add(1)
	})
	r.Start()

	// Wait a bit then stop
	time.Sleep(150 * time.Millisecond)
	r.Stop()

	before := count.Load()
	time.Sleep(200 * time.Millisecond)
	after := count.Load()

	if after != before {
		t.Error("expected no triggers after Stop")
	}
}
