package recover

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestGo_RecoversPanic(t *testing.T) {
	var called atomic.Bool
	Go(func() {
		called.Store(true)
		panic("test panic")
	})
	time.Sleep(50 * time.Millisecond)
	if !called.Load() {
		t.Fatal("expected fn to be called")
	}
	// if we reach here without crashing, recover worked
}

func TestGoNamed_RecoversPanic(t *testing.T) {
	var called atomic.Bool
	GoNamed("testNamed", func() {
		called.Store(true)
		panic("named panic")
	})
	time.Sleep(50 * time.Millisecond)
	if !called.Load() {
		t.Fatal("expected fn to be called")
	}
}

func TestTry(t *testing.T) {
	err := Try(func() {
		panic("oops")
	})
	if err == nil {
		t.Fatal("expected error from Try")
	}

	err = Try(func() {
		// no panic
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRecoverFn(t *testing.T) {
	defer RecoverFn("test")()
	panic("should recover") //nolint:revive // intentional panic for test
}
