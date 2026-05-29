package trace

import (
	"context"
	"testing"
)

func TestNewID(t *testing.T) {
	id1 := NewID()
	id2 := NewID()
	if id1 == "" {
		t.Error("expected non-empty trace ID")
	}
	if id1 == id2 {
		t.Error("expected unique trace IDs")
	}
}

func TestWithID(t *testing.T) {
	ctx := context.Background()
	ctx = WithID(ctx, "abc123")
	if got := ID(ctx); got != "abc123" {
		t.Errorf("expected abc123, got %s", got)
	}
}

func TestID_Missing(t *testing.T) {
	ctx := context.Background()
	if got := ID(ctx); got != "" {
		t.Errorf("expected empty, got %s", got)
	}
}
