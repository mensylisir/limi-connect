package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/limi/limi-connect/internal/models"
)

func newTestStore(t *testing.T) *Store {
	// 使用临时文件数据库
	tmpFile, err := os.CreateTemp("", "limi-test-*.db")
	if err != nil {
		t.Fatalf("create temp db: %v", err)
	}
	tmpFile.Close()
	defer os.Remove(tmpFile.Name())

	st, err := New(tmpFile.Name() + "?_journal=WAL")
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return st
}

func TestStore_SessionCRUD(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()

	ctx := context.Background()
	now := time.Now()

	sess := &models.Session{
		ID:        "sess-001",
		Name:      "test-sess",
		State:     models.StateIdle,
		Workspace: "/tmp/ws",
		AgentType: "claude",
		CreatedBy: "user-001",
		CreatedAt: now,
		UpdatedAt: now,
		LastSeen:  now,
	}

	if err := st.CreateSession(ctx, sess); err != nil {
		t.Fatalf("create session: %v", err)
	}

	got, err := st.GetSession(ctx, "sess-001")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	if got.Name != "test-sess" {
		t.Fatalf("expected name test-sess, got %s", got.Name)
	}

	if err := st.UpdateSessionState(ctx, "sess-001", models.StateRunning); err != nil {
		t.Fatalf("update state: %v", err)
	}
	got2, _ := st.GetSession(ctx, "sess-001")
	if got2.State != models.StateRunning {
		t.Fatalf("expected state Running, got %s", got2.State)
	}

	list, err := st.ListSessions(ctx, "user-001")
	if err != nil {
		t.Fatalf("list sessions: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 session, got %d", len(list))
	}

	if err := st.DeleteSession(ctx, "sess-001"); err != nil {
		t.Fatalf("delete session: %v", err)
	}
	_, err = st.GetSession(ctx, "sess-001")
	if err == nil {
		t.Fatal("expected error after delete")
	}
}

func TestStore_ListSessionsByProject(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()

	ctx := context.Background()
	now := time.Now()
	for _, sess := range []models.Session{
		{ID: "sess-a1", Name: "a1", ProjectName: "alpha", State: models.StateIdle, Workspace: "/tmp/a1", AgentType: "claude", CreatedBy: "user-001", CreatedAt: now.Add(-2 * time.Minute), UpdatedAt: now.Add(-2 * time.Minute), LastSeen: now},
		{ID: "sess-b1", Name: "b1", ProjectName: "beta", State: models.StateIdle, Workspace: "/tmp/b1", AgentType: "claude", CreatedBy: "user-001", CreatedAt: now.Add(-1 * time.Minute), UpdatedAt: now.Add(-1 * time.Minute), LastSeen: now},
		{ID: "sess-a2", Name: "a2", ProjectName: "alpha", State: models.StateRunning, Workspace: "/tmp/a2", AgentType: "codex", CreatedBy: "user-002", CreatedAt: now, UpdatedAt: now, LastSeen: now},
	} {
		s := sess
		if err := st.CreateSession(ctx, &s); err != nil {
			t.Fatalf("create session %s: %v", sess.ID, err)
		}
	}

	list, err := st.ListSessionsByProject(ctx, "alpha")
	if err != nil {
		t.Fatalf("list sessions by project: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 alpha sessions, got %d: %#v", len(list), list)
	}
	if list[0].ID != "sess-a2" || list[1].ID != "sess-a1" {
		t.Fatalf("expected sessions ordered by updated_at desc, got %#v", list)
	}
}

func TestStore_ApprovalRecord(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()

	ctx := context.Background()

	rec := &models.ApprovalRecord{
		ID:          "app-001",
		SessionID:   "sess-001",
		Content:     "git push",
		Status:      "pending",
		RequestedBy: "user-001",
		CreatedAt:   time.Now(),
	}

	_ = st.CreateSession(ctx, &models.Session{
		ID: "sess-001", Name: "x", Workspace: "/tmp", AgentType: "shell", CreatedBy: "u1",
		CreatedAt: time.Now(), UpdatedAt: time.Now(), LastSeen: time.Now(),
	})

	if err := st.CreateApprovalRecord(ctx, rec); err != nil {
		t.Fatalf("create approval: %v", err)
	}

	got, err := st.GetPendingApproval(ctx, "sess-001")
	if err != nil {
		t.Fatalf("get pending approval: %v", err)
	}
	if got.ID != "app-001" {
		t.Fatalf("expected app-001, got %s", got.ID)
	}

	if err := st.ResolveApprovalRecord(ctx, "app-001", "approved", "admin-001", ""); err != nil {
		t.Fatalf("resolve approval: %v", err)
	}

	_, err = st.GetPendingApproval(ctx, "sess-001")
	if err == nil {
		t.Fatal("expected no pending approval after resolve")
	}
}

func TestStore_CommandCRUD(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()

	ctx := context.Background()

	_ = st.CreateSession(ctx, &models.Session{
		ID: "sess-001", Name: "x", Workspace: "/tmp", AgentType: "shell", CreatedBy: "u1",
		CreatedAt: time.Now(), UpdatedAt: time.Now(), LastSeen: time.Now(),
	})

	cmd := &models.Command{
		ID:        "cmd-001",
		SessionID: "sess-001",
		Content:   "ls -la",
		Blocked:   false,
		CreatedAt: time.Now(),
	}
	if err := st.CreateCommand(ctx, cmd); err != nil {
		t.Fatalf("create command: %v", err)
	}

	got, err := st.GetCommand(ctx, "cmd-001")
	if err != nil {
		t.Fatalf("get command: %v", err)
	}
	if got.Content != "ls -la" || got.Blocked {
		t.Fatalf("unexpected command: %+v", got)
	}

	// blocked command
	cmd2 := &models.Command{
		ID:        "cmd-002",
		SessionID: "sess-001",
		Content:   "rm -rf /",
		Blocked:   true,
		Reason:    "forbidden",
		CreatedAt: time.Now(),
	}
	_ = st.CreateCommand(ctx, cmd2)

	list, err := st.ListCommands(ctx, "sess-001")
	if err != nil {
		t.Fatalf("list commands: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 commands, got %d", len(list))
	}
	if !list[0].Blocked && !list[1].Blocked {
		t.Fatal("expected at least one blocked command")
	}

	all, err := st.ListCommands(ctx, "")
	if err != nil {
		t.Fatalf("list all commands: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 commands across all sessions, got %d", len(all))
	}
}

func TestStore_ListApprovalRecords(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()

	ctx := context.Background()
	_ = st.CreateSession(ctx, &models.Session{
		ID: "sess-001", Name: "x", Workspace: "/tmp", AgentType: "shell", CreatedBy: "u1",
		CreatedAt: time.Now(), UpdatedAt: time.Now(), LastSeen: time.Now(),
	})

	rec1 := &models.ApprovalRecord{ID: "app-001", SessionID: "sess-001", Content: "a", Status: "pending", RequestedBy: "u1", CreatedAt: time.Now()}
	rec2 := &models.ApprovalRecord{ID: "app-002", SessionID: "sess-001", Content: "b", Status: "approved", RequestedBy: "u1", CreatedAt: time.Now()}
	_ = st.CreateApprovalRecord(ctx, rec1)
	_ = st.CreateApprovalRecord(ctx, rec2)

	all, err := st.ListApprovalRecords(ctx, "")
	if err != nil {
		t.Fatalf("list all approvals: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 records, got %d", len(all))
	}

	filtered, err := st.ListApprovalRecords(ctx, "sess-001")
	if err != nil {
		t.Fatalf("list filtered approvals: %v", err)
	}
	if len(filtered) != 2 {
		t.Fatalf("expected 2 filtered records, got %d", len(filtered))
	}
}

func TestStore_User(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()

	ctx := context.Background()

	user := &models.User{
		ID:       "user-001",
		Name:     "Admin",
		Role:     "admin",
		Source:   "feishu",
		SourceID: "ou_12345",
	}

	if err := st.CreateUser(ctx, user); err != nil {
		t.Fatalf("create user: %v", err)
	}

	got, err := st.GetUserBySourceID(ctx, "feishu", "ou_12345")
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if got.Name != "Admin" {
		t.Fatalf("expected Admin, got %s", got.Name)
	}

	// EnsureUser idempotency
	u2, err := st.EnsureUser(ctx, &models.User{Source: "feishu", SourceID: "ou_12345", Name: "Admin"})
	if err != nil {
		t.Fatalf("ensure user: %v", err)
	}
	if u2.ID != got.ID {
		t.Error("expected same user on ensure")
	}

	// Update role
	if err := st.UpdateUserRole(ctx, "feishu", "ou_12345", "user"); err != nil {
		t.Fatalf("update role: %v", err)
	}
	u3, err := st.GetUserBySourceID(ctx, "feishu", "ou_12345")
	if err != nil {
		t.Fatalf("get user after role update: %v", err)
	}
	if u3.Role != "user" {
		t.Errorf("expected role user, got %s", u3.Role)
	}

	// ListUsers
	users, err := st.ListUsers(ctx)
	if err != nil {
		t.Fatalf("list users: %v", err)
	}
	if len(users) != 1 {
		t.Errorf("expected 1 user, got %d", len(users))
	}

	// HasAdmin (after role was downgraded to user)
	_ = st.CreateUser(ctx, &models.User{ID: "user-002", Name: "Admin2", Role: "admin", Source: "feishu", SourceID: "ou_admin2"})
	ok, err := st.HasAdmin(ctx)
	if err != nil {
		t.Fatalf("has admin: %v", err)
	}
	if !ok {
		t.Error("expected has admin")
	}
}

func TestStore_ProjectCRUD(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()

	ctx := context.Background()

	p := &models.Project{
		Name:         "proj1",
		WorkspaceDir: "/tmp/proj1",
		AdminFrom:    "admin1",
	}
	if err := st.CreateProject(ctx, p); err != nil {
		t.Fatalf("create project: %v", err)
	}

	got, err := st.GetProject(ctx, "proj1")
	if err != nil {
		t.Fatalf("get project: %v", err)
	}
	if got.WorkspaceDir != "/tmp/proj1" {
		t.Errorf("workspace mismatch")
	}

	p.WorkspaceDir = "/tmp/proj2"
	if err := st.UpdateProject(ctx, p); err != nil {
		t.Fatalf("update project: %v", err)
	}

	list, err := st.ListProjects(ctx)
	if err != nil {
		t.Fatalf("list projects: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("expected 1 project, got %d", len(list))
	}

	if err := st.DeleteProject(ctx, "proj1"); err != nil {
		t.Fatalf("delete project: %v", err)
	}

	_, err = st.GetProject(ctx, "proj1")
	if err == nil {
		t.Error("expected error after delete")
	}
}

func TestStore_OutputAndPrune(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()

	ctx := context.Background()

	_ = st.CreateSession(ctx, &models.Session{
		ID: "sess-001", Name: "x", Workspace: "/tmp", AgentType: "shell", CreatedBy: "u1",
		CreatedAt: time.Now(), UpdatedAt: time.Now(), LastSeen: time.Now(),
	})

	for i := 0; i < 5; i++ {
		if err := st.CreateOutput(ctx, "sess-001", "line"); err != nil {
			t.Fatalf("create output: %v", err)
		}
	}

	outs, err := st.ListOutputs(ctx, "sess-001", 10)
	if err != nil {
		t.Fatalf("list outputs: %v", err)
	}
	if len(outs) != 5 {
		t.Errorf("expected 5 outputs, got %d", len(outs))
	}

	// Prune with keepDays=1 should not delete brand new outputs
	n, err := st.PruneOutputs(ctx, 1)
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if n != 0 {
		t.Errorf("expected 0 pruned for 1-day keep on new data, got %d", n)
	}

	outs, err = st.ListOutputs(ctx, "sess-001", 10)
	if err != nil {
		t.Fatalf("list outputs after prune: %v", err)
	}
	if len(outs) != 5 {
		t.Errorf("expected 5 outputs after no-op prune, got %d", len(outs))
	}
}

func TestStore_SessionState(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()

	ctx := context.Background()

	_ = st.CreateSession(ctx, &models.Session{
		ID: "sess-001", Name: "x", Workspace: "/tmp", AgentType: "shell", CreatedBy: "u1",
		CreatedAt: time.Now(), UpdatedAt: time.Now(), LastSeen: time.Now(),
	})

	snap := &models.SessionStateSnapshot{
		SessionID:  "sess-001",
		State:      models.StateRunning,
		Busy:       true,
		PendingCmd: "git push",
		CmdQueue:   []string{"a", "b"},
		History:    []models.HistorySnapshot{{Role: "user", Content: "hello", Timestamp: time.Now()}},
	}
	if err := st.SaveSessionState(ctx, snap); err != nil {
		t.Fatalf("save state: %v", err)
	}

	got, err := st.GetSessionState(ctx, "sess-001")
	if err != nil {
		t.Fatalf("get state: %v", err)
	}
	if got.State != models.StateRunning {
		t.Errorf("expected Running, got %s", got.State)
	}
	if got.PendingCmd != "git push" {
		t.Errorf("pending cmd mismatch")
	}

	if err := st.DeleteSessionState(ctx, "sess-001"); err != nil {
		t.Fatalf("delete state: %v", err)
	}

	_, err = st.GetSessionState(ctx, "sess-001")
	if err == nil {
		t.Error("expected error after delete")
	}
}
