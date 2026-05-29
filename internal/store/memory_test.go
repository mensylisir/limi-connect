package store

import (
	"context"
	"testing"
	"time"

	"github.com/limi/limi-connect/internal/models"
)

func TestMemoryCRUD(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()

	// Need a session to exist for FK
	sess := &models.Session{ID: "mem-sess-1", Name: "test", Workspace: "/tmp", CreatedBy: "u1", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := st.CreateSession(ctx, sess); err != nil {
		t.Fatalf("create session: %v", err)
	}

	m := &models.Memory{
		ID:        "mem-1",
		Name:      "checkpoint-a",
		SessionID: "mem-sess-1",
		CreatedBy: "u1",
		StateJSON: `{"session_id":"mem-sess-1","state":"Idle"}`,
		CreatedAt: time.Now(),
	}

	if err := st.SaveMemory(ctx, m); err != nil {
		t.Fatalf("save memory: %v", err)
	}

	got, err := st.GetMemoryByName(ctx, "checkpoint-a", "u1")
	if err != nil {
		t.Fatalf("get memory: %v", err)
	}
	if got.Name != "checkpoint-a" {
		t.Errorf("name = %q, want checkpoint-a", got.Name)
	}

	list, err := st.ListMemories(ctx, "mem-sess-1", "u1")
	if err != nil {
		t.Fatalf("list memories: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("len(list) = %d, want 1", len(list))
	}

	if err := st.DeleteMemory(ctx, "mem-1"); err != nil {
		t.Fatalf("delete memory: %v", err)
	}

	_, err = st.GetMemoryByName(ctx, "checkpoint-a", "u1")
	if err == nil {
		t.Error("expected error after delete")
	}
}
