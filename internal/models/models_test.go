package models

import (
	"testing"
	"time"
)

func TestSessionState_String(t *testing.T) {
	if StateIdle != "Idle" {
		t.Error("unexpected Idle state value")
	}
	if StateRunning != "Running" {
		t.Error("unexpected Running state value")
	}
}

func TestSession_Values(t *testing.T) {
	s := Session{
		ID:        "abc",
		Name:      "test",
		State:     StateRunning,
		Workspace: "/tmp/ws",
		AgentType: "claude",
		CreatedBy: "user1",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		LastSeen:  time.Now(),
		PID:       1234,
	}
	if s.ID != "abc" {
		t.Error("unexpected session ID")
	}
	if s.PID != 1234 {
		t.Errorf("unexpected PID: %d", s.PID)
	}
}

func TestCommand_Values(t *testing.T) {
	c := Command{
		ID:        "cmd-1",
		SessionID: "sess-1",
		Content:   "ls -la",
		Blocked:   true,
		Reason:    "forbidden",
		CreatedAt: time.Now(),
	}
	if !c.Blocked || c.Reason != "forbidden" {
		t.Error("unexpected command blocked state")
	}
}

func TestApprovalRecord_Status(t *testing.T) {
	r := ApprovalRecord{
		ID:          "appr-1",
		SessionID:   "sess-1",
		Content:     "rm -rf /",
		Status:      "pending",
		RequestedBy: "user1",
	}
	if r.Status != "pending" {
		t.Errorf("unexpected status: %s", r.Status)
	}
	if r.ResolvedBy != "" {
		t.Error("expected empty resolved_by")
	}
	if r.ResolvedAt != nil {
		t.Error("expected nil resolved_at")
	}
}

func TestUser_Role(t *testing.T) {
	u := User{
		ID:       "u1",
		Name:     "Admin",
		Role:     "admin",
		Source:   "feishu",
		SourceID: "feishu-123",
	}
	if u.Role != "admin" {
		t.Errorf("unexpected role: %s", u.Role)
	}
}
