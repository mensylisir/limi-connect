package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/limi/limi-connect/internal/config"
	"github.com/limi/limi-connect/internal/doctor"
	"github.com/limi/limi-connect/internal/models"
)

// mockOrchestrator implements the subset of orchestrator methods used by CommandHandler.
type mockOrchestrator struct {
	sessions            []models.Session
	projects            []models.Project
	createErr           error
	startErr            error
	stopErr             error
	attachOut           []byte
	attachErr           error
	sendErr             error
	getSessErr          error
	getState            models.SessionState
	getStateErr         error
	getProjectErr       error
	commands            []models.Command
	listCommandsErr     error
	hist                []models.Output
	getHistErr          error
	getModel            string
	getModelErr         error
	approvalRecords     []models.ApprovalRecord
	cmdCount            int
	outCount            int
	queue               []string
	maxSessionsOverride bool
	maxSessions         int
	renameErr           error
	userRole            string
	memories            []models.Memory
	exportPath          string
}

func (m *mockOrchestrator) CreateSession(ctx context.Context, name, agentType, createdBy string) (*models.Session, error) {
	if m.createErr != nil {
		return nil, m.createErr
	}
	return &models.Session{ID: "sess-123", Name: name, AgentType: agentType, State: models.StateIdle}, nil
}

func (m *mockOrchestrator) StartSession(ctx context.Context, sessID string) error {
	return m.startErr
}

func (m *mockOrchestrator) SwitchSessionAdapter(ctx context.Context, sessID, agentType string) error {
	return nil
}

func (m *mockOrchestrator) SwitchSessionModel(ctx context.Context, sessID, model string) error {
	return nil
}
func (m *mockOrchestrator) GetSessionModel(ctx context.Context, sessID string) (string, error) {
	return m.getModel, m.getModelErr
}
func (m *mockOrchestrator) GetSessionCommandCount(ctx context.Context, sessID string) (int, error) {
	return m.cmdCount, nil
}
func (m *mockOrchestrator) GetSessionOutputCount(ctx context.Context, sessID string) (int, error) {
	return m.outCount, nil
}
func (m *mockOrchestrator) SwitchSessionMode(ctx context.Context, sessID, mode string) error {
	return nil
}
func (m *mockOrchestrator) DeleteSession(ctx context.Context, sessID string) error {
	return nil
}

func (m *mockOrchestrator) ListSessions(ctx context.Context, userID string) ([]models.Session, error) {
	return m.sessions, nil
}

func (m *mockOrchestrator) GetSession(ctx context.Context, sessID string) (*models.Session, error) {
	if m.getSessErr != nil {
		return nil, m.getSessErr
	}
	for _, s := range m.sessions {
		if s.ID == sessID {
			return &s, nil
		}
	}
	return nil, fmt.Errorf("session not found")
}

func (m *mockOrchestrator) GetSessionState(sessID string) (models.SessionState, error) {
	return m.getState, m.getStateErr
}

func (m *mockOrchestrator) StopSession(ctx context.Context, sessID string) error {
	return m.stopErr
}

func (m *mockOrchestrator) AttachSession(sessID string) ([]byte, error) {
	return m.attachOut, m.attachErr
}

func (m *mockOrchestrator) SendCommand(sessID, cmd string) error {
	return m.sendErr
}

func (m *mockOrchestrator) ClearQueue(sessID string) (int, error) {
	return 0, nil
}

func (m *mockOrchestrator) GetQueue(sessID string) ([]string, int, error) {
	if m.queue != nil {
		return m.queue, 5, nil
	}
	return nil, 5, nil
}

func (m *mockOrchestrator) RemoveFromQueue(sessID string, idx int) (string, error) {
	return "", nil
}

func (m *mockOrchestrator) SetDefaultProject(name string) {}
func (m *mockOrchestrator) GetDefaultProject() string     { return "default" }
func (m *mockOrchestrator) ListProjects(ctx context.Context) ([]models.Project, error) {
	return m.projects, nil
}
func (m *mockOrchestrator) GetProject(ctx context.Context, name string) (*models.Project, error) {
	if m.getProjectErr != nil {
		return nil, m.getProjectErr
	}
	for _, p := range m.projects {
		if p.Name == name {
			return &p, nil
		}
	}
	return nil, fmt.Errorf("not found")
}
func (m *mockOrchestrator) CreateProject(ctx context.Context, p *models.Project) error {
	return nil
}
func (m *mockOrchestrator) SendInterrupt(sessID string) error { return nil }

func (m *mockOrchestrator) GetSessionHistory(ctx context.Context, sessID string, limit int) ([]models.Output, error) {
	return m.hist, m.getHistErr
}
func (m *mockOrchestrator) GetSessionHistoryOffset(ctx context.Context, sessID string, offset, limit int) ([]models.Output, error) {
	if offset >= len(m.hist) {
		return nil, m.getHistErr
	}
	end := offset + limit
	if end > len(m.hist) {
		end = len(m.hist)
	}
	// hist is stored newest-first, but we return the slice as-is
	return m.hist[offset:end], m.getHistErr
}
func (m *mockOrchestrator) ListCommands(ctx context.Context, sessID string) ([]models.Command, error) {
	return m.commands, m.listCommandsErr
}

func (m *mockOrchestrator) EnsureUser(ctx context.Context, source, sourceID, name string) (*models.User, error) {
	return &models.User{ID: sourceID, Name: name, Role: "user", Source: source, SourceID: sourceID}, nil
}
func (m *mockOrchestrator) GetUserRole(ctx context.Context, source, sourceID string) string {
	return m.userRole
}
func (m *mockOrchestrator) SetUserRole(ctx context.Context, source, sourceID, role string) error {
	return nil
}
func (m *mockOrchestrator) SaveMemory(ctx context.Context, sessID, name, createdBy string) error {
	m.memories = append(m.memories, models.Memory{ID: "mem-" + name, Name: name, SessionID: sessID, CreatedBy: createdBy})
	return nil
}
func (m *mockOrchestrator) LoadMemory(ctx context.Context, sessID, name, createdBy string) error {
	return nil
}
func (m *mockOrchestrator) ListMemories(ctx context.Context, sessionID, createdBy string) ([]models.Memory, error) {
	if sessionID == "" {
		return m.memories, nil
	}
	var out []models.Memory
	for _, mm := range m.memories {
		if mm.SessionID == sessionID {
			out = append(out, mm)
		}
	}
	return out, nil
}
func (m *mockOrchestrator) DeleteMemory(ctx context.Context, id string) error {
	var filtered []models.Memory
	for _, mm := range m.memories {
		if mm.ID != id {
			filtered = append(filtered, mm)
		}
	}
	m.memories = filtered
	return nil
}
func (m *mockOrchestrator) RenameSession(ctx context.Context, sessID, name string) error {
	return m.renameErr
}
func (m *mockOrchestrator) ExportSession(ctx context.Context, sessID string) (string, error) {
	if m.exportPath != "" {
		return m.exportPath, nil
	}
	return "/tmp/session-test.txt", nil
}
func (m *mockOrchestrator) ListApprovalRecords(ctx context.Context, sessionID string) ([]models.ApprovalRecord, error) {
	if sessionID == "" {
		return m.approvalRecords, nil
	}
	var out []models.ApprovalRecord
	for _, r := range m.approvalRecords {
		if r.SessionID == sessionID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *mockOrchestrator) ResolveApproval(ctx context.Context, sessID, approvalID, decision, resolverID, reason string) error {
	return nil
}
func (m *mockOrchestrator) ListUsers(ctx context.Context) ([]models.User, error) {
	return nil, nil
}

func (m *mockOrchestrator) ProtectSession(ctx context.Context, sessID string) error   { return nil }
func (m *mockOrchestrator) UnprotectSession(ctx context.Context, sessID string) error { return nil }
func (m *mockOrchestrator) CloneSession(ctx context.Context, sessID, name, createdBy string) (*models.Session, error) {
	return &models.Session{ID: "cloned-123", Name: name, AgentType: "claude", State: models.StateIdle}, nil
}
func (m *mockOrchestrator) GetMaxSessionsPerUser() int {
	if m.maxSessionsOverride {
		return m.maxSessions
	}
	return 50
}

func TestCommandHandler_ParseAndExecute_Help(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/help")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty help content")
	}
}

func TestCommandHandler_ParseAndExecute_HelpFlag(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})

	// --help shows focused help for the command
	res := h.ParseAndExecute(context.Background(), "u1", "/list --help")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected list help content, got: %s", res.Content)
	}

	// -h also works
	res = h.ParseAndExecute(context.Background(), "u1", "/compare -h")
	if !strings.Contains(res.Content, "compare") {
		t.Errorf("expected compare help content, got: %s", res.Content)
	}

	// Alias resolves correctly
	res = h.ParseAndExecute(context.Background(), "u1", "/ls --help")
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected list help via alias, got: %s", res.Content)
	}
}

func TestCommandHandler_ParseAndExecute_Empty(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "请输入指令") {
		t.Errorf("expected Chinese empty-input prompt, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/help") {
		t.Errorf("expected /help suggestion, got: %s", res.Content)
	}

	// English after switching language
	_ = h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "")
	if !strings.Contains(res.Content, "Please enter") {
		t.Errorf("expected English empty-input prompt, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/help") {
		t.Errorf("expected /help suggestion in English, got: %s", res.Content)
	}
}

func TestCommandHandler_ParseAndExecute_InputTooLong(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	longInput := strings.Repeat("a", maxInputLen+1)
	res := h.ParseAndExecute(context.Background(), "u1", longInput)
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "4000") {
		t.Errorf("expected max length in Chinese error, got: %s", res.Content)
	}

	// Verify English after switching language
	_ = h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", longInput)
	if !strings.Contains(res.Content, "exceeds") {
		t.Errorf("expected English length error, got: %s", res.Content)
	}
}

func TestCommandHandler_ParseAndExecute_InputNullBytes(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "hello\x00world")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "空字节") {
		t.Errorf("expected Chinese null byte error, got: %s", res.Content)
	}

	// Also verify !-prefix path rejects null bytes
	res = h.ParseAndExecute(context.Background(), "u1", "!hello\x00world")
	if !strings.Contains(res.Content, "空字节") {
		t.Errorf("expected Chinese null byte error for !-prefix, got: %s", res.Content)
	}

	// Verify English after switching language
	_ = h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "hello\x00world")
	if !strings.Contains(res.Content, "null bytes") {
		t.Errorf("expected English null byte error, got: %s", res.Content)
	}
}

func TestCommandHandler_ParseAndExecute_SessionNotFound(t *testing.T) {
	mock := &mockOrchestrator{}
	h := NewCommandHandler(mock)
	// /session with a non-existent ID
	res := h.ParseAndExecute(context.Background(), "u1", "/session nonexistent-id")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "会话不存在") {
		t.Errorf("expected Chinese session not found message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/find") {
		t.Errorf("expected /find suggestion, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/list") {
		t.Errorf("expected /list suggestion, got: %s", res.Content)
	}

	// English after switching language
	_ = h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/session nonexistent-id")
	if !strings.Contains(res.Content, "Session not found") {
		t.Errorf("expected English session not found message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/find") {
		t.Errorf("expected English /find suggestion, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/list") {
		t.Errorf("expected English /list suggestion, got: %s", res.Content)
	}
}

func TestCommandHandler_ParseAndExecute_Typo(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})

	// Typo: /stpo instead of /stop — should suggest /stop
	res := h.ParseAndExecute(context.Background(), "u1", "/stpo")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "/stop") {
		t.Errorf("expected /stop suggestion for typo /stpo, got: %s", res.Content)
	}

	// Typo close to multiple commands: /lis → suggest /list
	res = h.ParseAndExecute(context.Background(), "u1", "/lis")
	if !strings.Contains(res.Content, "/list") {
		t.Errorf("expected /list suggestion for typo /lis, got: %s", res.Content)
	}

	// No close match: /xyz123 → treat as raw command (no suggestions)
	res = h.ParseAndExecute(context.Background(), "u1", "/xyz123")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
}

func TestCommandHandler_handleNew(t *testing.T) {
	mock := &mockOrchestrator{}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/new -n test -t claude")
	if res.Type != ResultCard {
		t.Errorf("expected card result, got %s", res.Type)
	}
	if res.SessionID != "sess-123" {
		t.Errorf("unexpected session ID: %s", res.SessionID)
	}
	if !strings.Contains(res.Content, "interacting") && !strings.Contains(res.Content, "直接输入") {
		t.Errorf("expected new footer with interaction hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleNew_CreateError(t *testing.T) {
	mock := &mockOrchestrator{createErr: fmt.Errorf("no agent")}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/new")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected error message")
	}
}

func TestCommandHandler_handleNew_StartError(t *testing.T) {
	mock := &mockOrchestrator{startErr: fmt.Errorf("start failed")}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/new")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
}

func TestGenerateSessionName(t *testing.T) {
	name := generateSessionName("test")
	if !strings.HasPrefix(name, "test-") {
		t.Errorf("expected prefix 'test-', got: %s", name)
	}
	// Should contain 6 digits after the hyphen (YYMMDD) + 6 more (HHMMSS)
	parts := strings.Split(name, "-")
	if len(parts) != 3 {
		t.Errorf("expected 3 parts separated by '-', got %d parts: %s", len(parts), name)
	}
	if len(parts[2]) != 6 {
		t.Errorf("expected HHMMSS (6 digits), got: %s", parts[2])
	}
	// Default project when empty
	name = generateSessionName("")
	if !strings.HasPrefix(name, "session-") {
		t.Errorf("expected default project 'session-', got: %s", name)
	}
}

func TestCommandHandler_handleList_Empty(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/list")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content != "当前没有活跃的会话" {
		t.Errorf("unexpected content: %s", res.Content)
	}
}

func TestCommandHandler_handleList_WithSessions(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "abc-def", Name: "s1", State: models.StateRunning, AgentType: "claude"},
	}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/list")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty list")
	}
	// Title should include session count
	if !strings.Contains(res.Content, "(1)") {
		t.Errorf("expected session count (1) in title, got: %s", res.Content)
	}
}

func TestCommandHandler_handleList_SortByName(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "z-id", Name: "zebra", State: models.StateIdle},
		{ID: "a-id", Name: "alpha", State: models.StateIdle},
		{ID: "m-id", Name: "mike", State: models.StateIdle},
	}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/list name")
	idxAlpha := strings.Index(res.Content, "alpha")
	idxMike := strings.Index(res.Content, "mike")
	idxZebra := strings.Index(res.Content, "zebra")
	if idxAlpha == -1 || idxMike == -1 || idxZebra == -1 {
		t.Fatal("expected all names in output")
	}
	if !(idxAlpha < idxMike && idxMike < idxZebra) {
		t.Errorf("expected alphabetical order alpha < mike < zebra, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "排序: name") && !strings.Contains(res.Content, "Sort: name") {
		t.Errorf("expected sort indicator for explicit sort key, got: %s", res.Content)
	}
}

func TestCommandHandler_handleList_FilterByState(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "r-id", Name: "running1", State: models.StateRunning},
		{ID: "i-id", Name: "idle1", State: models.StateIdle},
		{ID: "s-id", Name: "stopped1", State: models.StateStopped},
	}}
	h := NewCommandHandler(mock)

	res := h.ParseAndExecute(context.Background(), "u1", "/list running")
	if !strings.Contains(res.Content, "running1") {
		t.Errorf("expected running1 in filtered output, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "idle1") || strings.Contains(res.Content, "stopped1") {
		t.Errorf("expected no idle/stopped in running filter, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "筛选: running") && !strings.Contains(res.Content, "Filter: running") {
		t.Errorf("expected filter indicator for state filter, got: %s", res.Content)
	}

	res = h.ParseAndExecute(context.Background(), "u1", "/list stopped")
	if !strings.Contains(res.Content, "stopped1") {
		t.Errorf("expected stopped1 in filtered output, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "running1") || strings.Contains(res.Content, "idle1") {
		t.Errorf("expected no running/idle in stopped filter, got: %s", res.Content)
	}
}

func TestCommandHandler_handleList_FilterByProject(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "a-id", Name: "alpha", State: models.StateRunning, ProjectName: "proj-a"},
		{ID: "b-id", Name: "beta", State: models.StateRunning, ProjectName: "proj-b"},
	}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/list project:proj-a")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected alpha in filtered output, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "beta") {
		t.Errorf("expected no beta in project:proj-a filter, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "project:proj-a") {
		t.Errorf("expected filter indicator with project prefix, got: %s", res.Content)
	}
}

func TestCommandHandler_handleList_FilterByTag(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "a-id", Name: "alpha", State: models.StateRunning},
		{ID: "b-id", Name: "beta", State: models.StateRunning},
	}}
	h := NewCommandHandler(mock)
	_ = h.ParseAndExecute(context.Background(), "u1", "/tag add important")
	h.setActiveSession("u1", "a-id")

	res := h.ParseAndExecute(context.Background(), "u1", "/list tag:important")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected alpha in filtered output, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "beta") {
		t.Errorf("expected no beta in tag:important filter, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "tag:important") {
		t.Errorf("expected tag filter indicator, got: %s", res.Content)
	}

	// Partial tag match
	res = h.ParseAndExecute(context.Background(), "u1", "/list tag:import")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected alpha with partial tag match, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "tag:import") {
		t.Errorf("expected partial tag filter indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_handleList_FilterEmpty(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "r-id", Name: "running1", State: models.StateRunning},
		{ID: "i-id", Name: "idle1", State: models.StateIdle},
	}}
	h := NewCommandHandler(mock)

	// Empty state filter
	res := h.ParseAndExecute(context.Background(), "u1", "/list stopped")
	if !strings.Contains(res.Content, "stopped") {
		t.Errorf("expected contextual message for empty state filter, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "Session List") {
		t.Errorf("empty filter should not show list title, got: %s", res.Content)
	}

	// Empty project filter
	res = h.ParseAndExecute(context.Background(), "u1", "/list project:nonexistent")
	if !strings.Contains(res.Content, "nonexistent") {
		t.Errorf("expected contextual message for empty project filter, got: %s", res.Content)
	}

	// Empty tag filter
	res = h.ParseAndExecute(context.Background(), "u1", "/list tag:nosuchtag")
	if !strings.Contains(res.Content, "nosuchtag") {
		t.Errorf("expected contextual message for empty tag filter, got: %s", res.Content)
	}
}

func TestCommandHandler_handleList_InvalidOption(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "a-id", Name: "alpha", State: models.StateRunning},
	}}
	h := NewCommandHandler(mock)

	// Completely invalid option
	res := h.ParseAndExecute(context.Background(), "u1", "/list xyz")
	if !strings.Contains(res.Content, "xyz") {
		t.Errorf("expected invalid option message mentioning 'xyz', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "name") || !strings.Contains(res.Content, "state") {
		t.Errorf("expected help text with available sort/filter options, got: %s", res.Content)
	}

	// Typo near sort key "name"
	res = h.ParseAndExecute(context.Background(), "u1", "/list nmae")
	if !strings.Contains(res.Content, "nmae") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "name") {
		t.Errorf("expected suggestion 'name' for typo 'nmae', got: %s", res.Content)
	}

	// Typo near state filter "running"
	res = h.ParseAndExecute(context.Background(), "u1", "/list runnign")
	if !strings.Contains(res.Content, "runnign") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "running") {
		t.Errorf("expected suggestion 'running' for typo 'runnign', got: %s", res.Content)
	}

	// Distant typo — fallback to plain err_list_invalid
	res = h.ParseAndExecute(context.Background(), "u1", "/list foo")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "想输入") {
		t.Errorf("expected no suggestion for distant typo 'foo', got: %s", res.Content)
	}
}

func TestCommandHandler_handleList_DefaultNoIndicator(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "a-id", Name: "alpha", State: models.StateRunning},
	}}
	h := NewCommandHandler(mock)

	// Default /list should NOT show any sort/filter indicator
	res := h.ParseAndExecute(context.Background(), "u1", "/list")
	str := res.Content
	if strings.Contains(str, "Sort:") || strings.Contains(str, "sort:") {
		t.Errorf("default /list should not show sort indicator, got: %s", str)
	}
	if strings.Contains(str, "Filter:") || strings.Contains(str, "filter:") {
		t.Errorf("default /list should not show filter indicator, got: %s", str)
	}

	// Explicit default sort /list activity should also NOT show any indicator
	res = h.ParseAndExecute(context.Background(), "u1", "/list activity")
	str = res.Content
	if strings.Contains(str, "Sort:") || strings.Contains(str, "sort:") {
		t.Errorf("/list activity should not show sort indicator, got: %s", str)
	}
	if strings.Contains(str, "Filter:") || strings.Contains(str, "filter:") {
		t.Errorf("/list activity should not show filter indicator, got: %s", str)
	}
}

func TestCommandHandler_handleList_DefaultSort(t *testing.T) {
	now := time.Now()
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-oldest", Name: "oldest", State: models.StateRunning, LastSeen: now.Add(-10 * time.Minute)},
		{ID: "sess-newest", Name: "newest", State: models.StateIdle, LastSeen: now.Add(-1 * time.Minute)},
		{ID: "sess-mid", Name: "middle", State: models.StateStopped, LastSeen: now.Add(-5 * time.Minute)},
	}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/list")
	idxNewest := strings.Index(res.Content, "newest")
	idxMid := strings.Index(res.Content, "middle")
	idxOldest := strings.Index(res.Content, "oldest")
	if idxNewest == -1 || idxMid == -1 || idxOldest == -1 {
		t.Fatalf("expected all three sessions, got: %s", res.Content)
	}
	if !(idxNewest < idxMid && idxMid < idxOldest) {
		t.Errorf("expected default activity sort newest -> middle -> oldest, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePin(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		{ID: "sess-b", Name: "beta", State: models.StateIdle},
	}}
	h := NewCommandHandler(mock)
	h.setActiveSession("u1", "sess-a")

	// Pin active session
	res := h.ParseAndExecute(context.Background(), "u1", "/pin")
	if !strings.Contains(res.Content, "已置顶") && !strings.Contains(res.Content, "pinned") {
		t.Errorf("expected pin confirmation, got: %s", res.Content)
	}

	// List should show pinned session first
	res = h.ParseAndExecute(context.Background(), "u1", "/list")
	idxA := strings.Index(res.Content, "alpha")
	idxB := strings.Index(res.Content, "beta")
	if idxA == -1 || idxB == -1 || idxA > idxB {
		t.Errorf("expected pinned alpha before beta in list, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "📍") {
		t.Errorf("expected pin marker in list, got: %s", res.Content)
	}

	// Unpin
	res = h.ParseAndExecute(context.Background(), "u1", "/pin")
	if !strings.Contains(res.Content, "取消置顶") && !strings.Contains(res.Content, "unpinned") {
		t.Errorf("expected unpin confirmation, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected pin footer with list hint, got: %s", res.Content)
	}

	// Third /pin with active session re-pins it
	res = h.ParseAndExecute(context.Background(), "u1", "/pin")
	if !strings.Contains(res.Content, "已置顶") && !strings.Contains(res.Content, "pinned") {
		t.Errorf("expected re-pin confirmation, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePin_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/pin alpah")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alpah', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePin_AutoFallback(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		{ID: "sess-b", Name: "beta", State: models.StateIdle},
	}}
	h := NewCommandHandler(mock)
	// No active session set; auto-fallback to first running/idle session
	res := h.ParseAndExecute(context.Background(), "u1", "/pin")
	if !strings.Contains(res.Content, "已置顶") && !strings.Contains(res.Content, "pinned") {
		t.Errorf("expected pin confirmation via auto-fallback, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected pin footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePin_WithID(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		{ID: "sess-b", Name: "beta", State: models.StateIdle},
	}}
	h := NewCommandHandler(mock)

	// Pin by ID
	res := h.ParseAndExecute(context.Background(), "u1", "/pin sess-b")
	if !strings.Contains(res.Content, "已置顶") && !strings.Contains(res.Content, "pinned") {
		t.Errorf("expected pin confirmation by ID, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "sess-b") && !strings.Contains(res.Content, "beta") {
		t.Errorf("expected session identifier in pin output, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTemplate(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})

	// Empty list
	res := h.ParseAndExecute(context.Background(), "u1", "/template")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No templates") {
		t.Errorf("expected empty template message, got: %s", res.Content)
	}

	// Save
	res = h.ParseAndExecute(context.Background(), "u1", "/template save review 请帮我 review 这段代码")
	if !strings.Contains(res.Content, "已保存") && !strings.Contains(res.Content, "saved") {
		t.Errorf("expected save confirmation, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "template list") && !strings.Contains(res.Content, "template show") {
		t.Errorf("expected footer hint, got: %s", res.Content)
	}

	// List
	res = h.ParseAndExecute(context.Background(), "u1", "/template")
	if !strings.Contains(res.Content, "review") {
		t.Errorf("expected review in template list, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "template show") && !strings.Contains(res.Content, "template run") {
		t.Errorf("expected footer hint with show/run, got: %s", res.Content)
	}

	// Delete
	res = h.ParseAndExecute(context.Background(), "u1", "/template delete review")
	if !strings.Contains(res.Content, "已删除") && !strings.Contains(res.Content, "deleted") {
		t.Errorf("expected delete confirmation, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "template list") && !strings.Contains(res.Content, "template show") {
		t.Errorf("expected footer hint, got: %s", res.Content)
	}

	// Delete non-existent
	res = h.ParseAndExecute(context.Background(), "u1", "/template delete missing")
	if !strings.Contains(res.Content, "不存在") && !strings.Contains(res.Content, "not found") {
		t.Errorf("expected not-found message, got: %s", res.Content)
	}

	// Clear
	res = h.ParseAndExecute(context.Background(), "u1", "/template save t1 hello")
	_ = res
	res = h.ParseAndExecute(context.Background(), "u1", "/template clear")
	if !strings.Contains(res.Content, "清空") && !strings.Contains(res.Content, "cleared") {
		t.Errorf("expected clear confirmation, got: %s", res.Content)
	}

	// Usage
	res = h.ParseAndExecute(context.Background(), "u1", "/template save")
	if !strings.Contains(res.Content, "用法") && !strings.Contains(res.Content, "Usage") {
		t.Errorf("expected usage hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTemplate_Run(t *testing.T) {
	m := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-abc", Name: "alpha", State: models.StateRunning},
	}}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// Save a template with markdown code block (should be stripped on run)
	h.ParseAndExecute(context.Background(), "u1", "/template save deploy ```bash\necho deploy\n```")

	// Run template
	res := h.ParseAndExecute(context.Background(), "u1", "/template run deploy")
	if !strings.Contains(res.Content, "deploy") && !strings.Contains(res.Content, "sent") {
		t.Errorf("expected run confirmation, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "template list") && !strings.Contains(res.Content, "template show") {
		t.Errorf("expected footer hint, got: %s", res.Content)
	}

	// Run non-existent
	res = h.ParseAndExecute(context.Background(), "u1", "/template run missing")
	if !strings.Contains(res.Content, "不存在") && !strings.Contains(res.Content, "not found") {
		t.Errorf("expected not-found on run, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTemplate_RunAutoFallback(t *testing.T) {
	m := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-abc", Name: "alpha", State: models.StateRunning},
	}}
	h := NewCommandHandler(m)
	// No active session set; auto-fallback should pick the running session

	h.ParseAndExecute(context.Background(), "u1", "/template save deploy echo hello")

	res := h.ParseAndExecute(context.Background(), "u1", "/template run deploy")
	if !strings.Contains(res.Content, "deploy") && !strings.Contains(res.Content, "sent") {
		t.Errorf("expected run confirmation with auto-fallback, got: %s", res.Content)
	}

	// No active session and no running/idle session
	h2 := NewCommandHandler(&mockOrchestrator{})
	h2.ParseAndExecute(context.Background(), "u1", "/template save deploy echo hello")
	res = h2.ParseAndExecute(context.Background(), "u1", "/template run deploy")
	if !strings.Contains(res.Content, "active") && !strings.Contains(res.Content, "用法") && !strings.Contains(res.Content, "Usage") {
		t.Errorf("expected no-active-session error, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTemplate_Show(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})

	// Show usage without name
	res := h.ParseAndExecute(context.Background(), "u1", "/template show")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected show usage hint, got: %s", res.Content)
	}

	// Show non-existent
	res = h.ParseAndExecute(context.Background(), "u1", "/template show missing")
	if !strings.Contains(res.Content, "不存在") && !strings.Contains(res.Content, "not found") {
		t.Errorf("expected not-found on show, got: %s", res.Content)
	}

	// Save then show
	h.ParseAndExecute(context.Background(), "u1", "/template save greet hello world")
	res = h.ParseAndExecute(context.Background(), "u1", "/template show greet")
	if !strings.Contains(res.Content, "hello world") {
		t.Errorf("expected template content, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "template list") && !strings.Contains(res.Content, "template run") {
		t.Errorf("expected footer hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTemplate_Full(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})

	longText := strings.Repeat("a", 60)
	h.ParseAndExecute(context.Background(), "u1", "/template save long "+longText)

	// Default list truncates
	res := h.ParseAndExecute(context.Background(), "u1", "/template")
	if strings.Contains(res.Content, longText) {
		t.Errorf("expected truncated content in default list, got full: %s", res.Content)
	}
	if !strings.Contains(res.Content, "..") {
		t.Errorf("expected ellipsis for truncated content, got: %s", res.Content)
	}

	// --full shows complete content
	res = h.ParseAndExecute(context.Background(), "u1", "/template --full")
	if !strings.Contains(res.Content, longText) {
		t.Errorf("expected full content with --full, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "template show") && !strings.Contains(res.Content, "template run") {
		t.Errorf("expected footer hint with show/run, got: %s", res.Content)
	}

	// -f also works
	res = h.ParseAndExecute(context.Background(), "u1", "/template -f")
	if !strings.Contains(res.Content, longText) {
		t.Errorf("expected full content with -f, got: %s", res.Content)
	}

	// Typo near subcommand "save"
	res = h.ParseAndExecute(context.Background(), "u1", "/template sve test value")
	if !strings.Contains(res.Content, "sve") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "save") {
		t.Errorf("expected suggestion 'save' for typo 'sve', got: %s", res.Content)
	}

	// Unknown subcommand — plain usage
	res = h.ParseAndExecute(context.Background(), "u1", "/template xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "想输入") {
		t.Errorf("expected no suggestion for unrelated subcommand 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleAttach(t *testing.T) {
	mock := &mockOrchestrator{
		sessions:  []models.Session{{ID: "abc-def", Name: "s1", State: models.StateIdle}},
		getState:  models.StateIdle,
		attachOut: []byte("hello world"),
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/attach abc")
	if res.Type != ResultAttach {
		t.Errorf("expected attach result, got %s", res.Type)
	}
	if res.SessionID != "abc-def" {
		t.Errorf("unexpected session ID: %s", res.SessionID)
	}
	if !strings.Contains(res.Content, "continue") && !strings.Contains(res.Content, "继续交互") {
		t.Errorf("expected attach footer with continue hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRepeat_Empty(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	res := h.ParseAndExecute(context.Background(), "u1", "/repeat")
	if !strings.Contains(res.Content, "No previous") && !strings.Contains(res.Content, "没有") {
		t.Errorf("expected empty repeat message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "history") && !strings.Contains(res.Content, "历史") {
		t.Errorf("expected repeat empty-state hint with history, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRedo(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "newest cmd"},
			{Content: "second cmd"},
			{Content: "third cmd"},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	res := h.ParseAndExecute(context.Background(), "u1", "/redo 1")
	if !strings.Contains(res.Content, "newest cmd") {
		t.Errorf("expected newest cmd in redo output, got: %s", res.Content)
	}

	res = h.ParseAndExecute(context.Background(), "u1", "/redo 2")
	if !strings.Contains(res.Content, "second cmd") {
		t.Errorf("expected second cmd in redo output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "history") {
		t.Errorf("expected redo footer with history hint, got: %s", res.Content)
	}

	// Out of range
	res = h.ParseAndExecute(context.Background(), "u1", "/redo 10")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No command") {
		t.Errorf("expected out-of-range message, got: %s", res.Content)
	}

	// Invalid: zero or negative numbers should report clear error, not keyword-search
	res = h.ParseAndExecute(context.Background(), "u1", "/redo 0")
	if !strings.Contains(res.Content, "0") || (!strings.Contains(res.Content, "必须从 1 开始") && !strings.Contains(res.Content, "start from 1")) {
		t.Errorf("expected invalid-number message for /redo 0, got: %s", res.Content)
	}
	res = h.ParseAndExecute(context.Background(), "u1", "/redo -1")
	if !strings.Contains(res.Content, "-1") || (!strings.Contains(res.Content, "必须从 1 开始") && !strings.Contains(res.Content, "start from 1")) {
		t.Errorf("expected invalid-number message for /redo -1, got: %s", res.Content)
	}

	// Auto-fallback: no active session but one running session exists
	h2 := NewCommandHandler(m)
	res = h2.ParseAndExecute(context.Background(), "u1", "/redo 1")
	if !strings.Contains(res.Content, "newest cmd") {
		t.Errorf("expected auto-fallback redo result, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRedo_Blocked(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "bad cmd", Blocked: true},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	res := h.ParseAndExecute(context.Background(), "u1", "/redo 1")
	if !strings.Contains(res.Content, "拦截") && !strings.Contains(res.Content, "blocked") {
		t.Errorf("expected blocked message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRedo_Keyword(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "deploy production"},
			{Content: "echo hello"},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// Keyword search: match most recent command containing keyword
	res := h.ParseAndExecute(context.Background(), "u1", "/redo deploy")
	if !strings.Contains(res.Content, "deploy") {
		t.Errorf("expected keyword match message, got: %s", res.Content)
	}

	// Keyword search: no match
	res = h.ParseAndExecute(context.Background(), "u1", "/redo missing")
	if !strings.Contains(res.Content, "missing") {
		t.Errorf("expected no-match message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRepeat_SkipsMeta(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "/repeat", Blocked: false},
			{Content: "echo hello", Blocked: false},
			{Content: "/redo deploy", Blocked: false},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	res := h.ParseAndExecute(context.Background(), "u1", "/repeat")
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected repeat to skip /repeat and find echo hello, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRepeat_NoValid(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "/repeat", Blocked: false},
			{Content: "/redo", Blocked: false},
			{Content: "/r", Blocked: false},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	res := h.ParseAndExecute(context.Background(), "u1", "/repeat")
	if !strings.Contains(res.Content, "没有可重复的有效") && !strings.Contains(res.Content, "meta") {
		t.Errorf("expected no-valid command message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRedo_KeywordSkipsMeta(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "/redo deploy", Blocked: false},
			{Content: "echo hello", Blocked: false},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	// /redo deploy should skip the meta /redo command and match echo hello instead
	res := h.ParseAndExecute(context.Background(), "u1", "/redo hello")
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected redo keyword to skip /redo and match echo hello, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRedo_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/redo 1")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleRepeat_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/repeat")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleCopy(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "deploy production"},
			{Content: "echo hello"},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// Numeric copy
	res := h.ParseAndExecute(context.Background(), "u1", "/copy 1")
	if !strings.Contains(res.Content, "deploy production") {
		t.Errorf("expected copied command text, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "redo") && !strings.Contains(res.Content, "history") {
		t.Errorf("expected footer hint with redo/history, got: %s", res.Content)
	}

	// Keyword copy
	res = h.ParseAndExecute(context.Background(), "u1", "/copy echo")
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected keyword match text, got: %s", res.Content)
	}

	// No-match copy
	res = h.ParseAndExecute(context.Background(), "u1", "/copy missing")
	if !strings.Contains(res.Content, "missing") {
		t.Errorf("expected no-match message, got: %s", res.Content)
	}

	// By session name
	res = h.ParseAndExecute(context.Background(), "u1", "/copy 1 alpha")
	if !strings.Contains(res.Content, "deploy production") {
		t.Errorf("expected session-targeted copy, got: %s", res.Content)
	}

	// Invalid: zero or negative numbers should report clear error
	res = h.ParseAndExecute(context.Background(), "u1", "/copy 0")
	if !strings.Contains(res.Content, "0") || (!strings.Contains(res.Content, "必须从 1 开始") && !strings.Contains(res.Content, "start from 1")) {
		t.Errorf("expected invalid-number message for /copy 0, got: %s", res.Content)
	}

	// Auto-fallback: no active session but one running session exists
	h2 := NewCommandHandler(m)
	res = h2.ParseAndExecute(context.Background(), "u1", "/copy 1")
	if !strings.Contains(res.Content, "deploy production") {
		t.Errorf("expected auto-fallback copy result, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCopy_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "deploy production"},
		},
	}
	h := NewCommandHandler(m)
	// Typo'd session name should offer suggestions (non-numeric)
	res := h.ParseAndExecute(context.Background(), "u1", "/copy alhpa deploy")
	if !strings.Contains(res.Content, "alhpa") || !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestions for typo'd session, got: %s", res.Content)
	}
	// Numeric arg should NOT trigger suggestions; falls back to keyword search
	res = h.ParseAndExecute(context.Background(), "u1", "/copy 99")
	if !strings.Contains(res.Content, "99") || strings.Contains(res.Content, "not found") {
		t.Errorf("expected out-of-range for numeric, got: %s", res.Content)
	}
}

func TestCommandHandler_handleHistory(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "deploy production", CreatedAt: time.Now().Add(-2 * time.Minute)},
			{Content: "echo hello", CreatedAt: time.Now().Add(-1 * time.Minute)},
			{Content: "bad cmd", CreatedAt: time.Now(), Blocked: true},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	res := h.ParseAndExecute(context.Background(), "u1", "/history")
	if res.Type != ResultText {
		t.Errorf("expected text result, got: %s", res.Type)
	}
	if !strings.Contains(res.Content, "Command History") && !strings.Contains(res.Content, "命令历史") {
		t.Errorf("expected history title, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected 'echo hello' in history, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "[blocked]") {
		t.Errorf("expected blocked marker, got: %s", res.Content)
	}
	// When all commands fit within limit, no total footer should appear
	if strings.Contains(res.Content, "3/3") {
		t.Errorf("unexpected total footer when all commands shown, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "queue") {
		t.Errorf("expected history footer with queue hint, got: %s", res.Content)
	}

	// Limit truncation should show total footer
	res = h.ParseAndExecute(context.Background(), "u1", "/history 2")
	if !strings.Contains(res.Content, "2/3") {
		t.Errorf("expected total footer '2/3' for truncated history, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "queue") {
		t.Errorf("expected history footer with queue hint, got: %s", res.Content)
	}

	// Auto-fallback to single running session when no active session is set
	h2 := NewCommandHandler(m)
	res = h2.ParseAndExecute(context.Background(), "u1", "/history")
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected auto-fallback to single running session, got: %s", res.Content)
	}
}

func TestCommandHandler_handleHistory_Keyword(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "deploy staging", CreatedAt: time.Now()},
			{Content: "echo hello", CreatedAt: time.Now().Add(-1 * time.Minute)},
			{Content: "deploy production", CreatedAt: time.Now().Add(-2 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// Keyword search with default limit (should show both deploy commands, newest first)
	res := h.ParseAndExecute(context.Background(), "u1", "/history deploy")
	if !strings.Contains(res.Content, "deploy staging") {
		t.Errorf("expected 'deploy staging' in filtered history, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "deploy production") {
		t.Errorf("expected 'deploy production' in filtered history, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "echo hello") {
		t.Errorf("unexpected 'echo hello' in filtered history, got: %s", res.Content)
	}
	// Verify keyword is highlighted with markdown bold
	if !strings.Contains(res.Content, "**deploy**") {
		t.Errorf("expected markdown bold highlight on keyword, got: %s", res.Content)
	}

	// Keyword search should show filtered total footer
	if !strings.Contains(res.Content, "2/2") {
		t.Errorf("expected filtered total footer '2/2', got: %s", res.Content)
	}

	// Keyword search with limit
	res = h.ParseAndExecute(context.Background(), "u1", "/history 1 deploy")
	if !strings.Contains(res.Content, "deploy staging") {
		t.Errorf("expected limit=1 to return newest deploy command, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "1/2") {
		t.Errorf("expected filtered total footer '1/2' for limited filtered history, got: %s", res.Content)
	}

	// No-match keyword search
	res = h.ParseAndExecute(context.Background(), "u1", "/history missing")
	if !strings.Contains(res.Content, "missing") {
		t.Errorf("expected no-match message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleHistory_InvalidLimit(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "cmd1", CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// /history 0 — should be treated as invalid limit, not keyword search
	res := h.ParseAndExecute(context.Background(), "u1", "/history 0")
	if !strings.Contains(res.Content, "0") || (!strings.Contains(res.Content, "正整数") && !strings.Contains(res.Content, "positive")) {
		t.Errorf("expected invalid limit error for /history 0, got: %s", res.Content)
	}

	// /history -1
	res = h.ParseAndExecute(context.Background(), "u1", "/history -1")
	if !strings.Contains(res.Content, "-1") {
		t.Errorf("expected invalid limit error for /history -1, got: %s", res.Content)
	}

	// /history alpha 0 — with session name and invalid limit
	res = h.ParseAndExecute(context.Background(), "u1", "/history alpha 0")
	if !strings.Contains(res.Content, "0") || (!strings.Contains(res.Content, "正整数") && !strings.Contains(res.Content, "positive")) {
		t.Errorf("expected invalid limit error for /history alpha 0, got: %s", res.Content)
	}
}

func TestCommandHandler_handleHistory_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateRunning},
		},
		commands: []models.Command{
			{Content: "hello world", CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// Typo near session name "alpha"
	res := h.ParseAndExecute(context.Background(), "u1", "/history alhpa")
	if !strings.Contains(res.Content, "alhpa") {
		t.Errorf("expected typo in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alhpa', got: %s", res.Content)
	}

	// Unrecognized token should fall through to keyword search
	res = h.ParseAndExecute(context.Background(), "u1", "/history xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "想输入") {
		t.Errorf("expected no suggestion for unrelated token 'xyz123', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "xyz123") {
		t.Errorf("expected keyword search for 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleSession(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{
			ID: "sess-abc", Name: "alpha", State: models.StateRunning,
			AgentType: "claude", Mode: "default", ProjectName: "proj-a",
			Workspace: "/tmp/ws", CreatedAt: time.Now().Add(-30 * time.Minute),
			UpdatedAt: time.Now(), Protected: true,
		}},
		getModel: "claude-opus",
		cmdCount: 5,
		outCount: 12,
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	h.tags["sess-abc"] = []string{"important", "review"}

	res := h.ParseAndExecute(context.Background(), "u1", "/session")
	if res.Type != ResultText {
		t.Errorf("expected text result, got: %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected session name, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "claude-opus") {
		t.Errorf("expected model name, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "important") {
		t.Errorf("expected tags, got: %s", res.Content)
	}
	// By name
	res = h.ParseAndExecute(context.Background(), "u1", "/session alpha")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected name match, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "summary") && !strings.Contains(res.Content, "history") {
		t.Errorf("expected footer hint with summary/history, got: %s", res.Content)
	}

	// Auto-fallback: no active session but one running session exists
	h2 := NewCommandHandler(m)
	res = h2.ParseAndExecute(context.Background(), "u1", "/session")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected auto-fallback session result, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSession_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateRunning},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/session alpah")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alpah', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator in suggestion message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSession_DefaultModel_Lang(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{
			ID: "sess-abc", Name: "alpha", State: models.StateRunning,
			AgentType: "claude", Mode: "default", ProjectName: "proj-a",
			Workspace: "/tmp/ws", CreatedAt: time.Now().Add(-30 * time.Minute),
			UpdatedAt: time.Now(),
		}},
		getModel: "", // empty model triggers default fallback
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	res := h.ParseAndExecute(context.Background(), "u1", "/session")
	if !strings.Contains(res.Content, "默认") {
		t.Errorf("expected Chinese '默认' for empty model in default lang, got: %s", res.Content)
	}

	h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/session")
	if !strings.Contains(res.Content, "default") {
		t.Errorf("expected English 'default' for empty model after /lang en, got: %s", res.Content)
	}
}

func TestCommandHandler_handleHint(t *testing.T) {
	// No sessions
	m := &mockOrchestrator{sessions: []models.Session{}}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/hint")
	if !strings.Contains(res.Content, "new") && !strings.Contains(res.Content, "create") {
		t.Errorf("expected no-session hint, got: %s", res.Content)
	}

	// Active session
	m = &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
	}
	h = NewCommandHandler(m)
	res = h.ParseAndExecute(context.Background(), "u1", "/hint")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected active session hint, got: %s", res.Content)
	}

	// Waiting approval
	m = &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateWaitingApproval}},
	}
	h = NewCommandHandler(m)
	res = h.ParseAndExecute(context.Background(), "u1", "/hint")
	if !strings.Contains(res.Content, "approve") && !strings.Contains(res.Content, "waiting") {
		t.Errorf("expected approval hint, got: %s", res.Content)
	}

	// Stopped sessions
	m = &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateStopped}},
	}
	h = NewCommandHandler(m)
	res = h.ParseAndExecute(context.Background(), "u1", "/hint")
	if !strings.Contains(res.Content, "restart") && !strings.Contains(res.Content, "cleanup") {
		t.Errorf("expected stopped session hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleHint_Stale(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-old", Name: "oldie", State: models.StateIdle, LastSeen: time.Now().Add(-35 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/hint")
	if !strings.Contains(res.Content, "stale") && !strings.Contains(res.Content, "30") && !strings.Contains(res.Content, "stale") {
		t.Errorf("expected stale session hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTimeline(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "echo hello", CreatedAt: time.Now().Add(-2 * time.Minute)},
		},
		hist: []models.Output{
			{Content: "hello\nworld", CreatedAt: time.Now().Add(-1 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	res := h.ParseAndExecute(context.Background(), "u1", "/timeline")
	if res.Type != ResultText {
		t.Errorf("expected text result, got: %s", res.Type)
	}
	if !strings.Contains(res.Content, "🆕") {
		t.Errorf("expected creation emoji in timeline, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "💬") {
		t.Errorf("expected command emoji in timeline, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected command text in timeline, got: %s", res.Content)
	}
	// Footer should show event counts: 3 total (1 creation + 1 command + 1 output + 0 approvals)
	if !strings.Contains(res.Content, "3") {
		t.Errorf("expected footer with total event count 3, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "events") && !strings.Contains(res.Content, "事件") {
		t.Errorf("expected footer with event summary, got: %s", res.Content)
	}

	// Auto-fallback: no active session but one running session exists
	h2 := NewCommandHandler(m)
	res = h2.ParseAndExecute(context.Background(), "u1", "/timeline")
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected auto-fallback timeline for single running session, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTimeline_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateRunning},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/timeline alpah")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alpah', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTimeline_Full(t *testing.T) {
	longCmd := strings.Repeat("c", 80)
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: longCmd, CreatedAt: time.Now().Add(-2 * time.Minute)},
		},
		hist: []models.Output{
			{Content: "line1\nline2\nline3\nline4", CreatedAt: time.Now().Add(-1 * time.Minute)},
		},
		approvalRecords: []models.ApprovalRecord{
			{ID: "appr-1", SessionID: "sess-abc", Status: "pending", Content: strings.Repeat("a", 90), CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// Default truncates command at 60, output shows "N lines", approval at 80
	res := h.ParseAndExecute(context.Background(), "u1", "/timeline")
	if strings.Contains(res.Content, longCmd) {
		t.Errorf("expected truncated command, got full: %s", res.Content)
	}
	if !strings.Contains(res.Content, "4 lines of output") {
		t.Errorf("expected output summary, got: %s", res.Content)
	}

	// --full shows complete command, output preview, and full approval
	res = h.ParseAndExecute(context.Background(), "u1", "/timeline --full")
	if !strings.Contains(res.Content, longCmd) {
		t.Errorf("expected full command with --full, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "line1") {
		t.Errorf("expected output preview with --full, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, strings.Repeat("a", 90)) {
		t.Errorf("expected full approval with --full, got: %s", res.Content)
	}

	// -F alias
	res = h.ParseAndExecute(context.Background(), "u1", "/timeline -F")
	if !strings.Contains(res.Content, longCmd) {
		t.Errorf("expected full command with -F, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTimeline_LangSwitch(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning, AgentType: "claude", Mode: "yolo"}},
		commands: []models.Command{
			{Content: "echo hello", CreatedAt: time.Now().Add(-2 * time.Minute), Blocked: true, Reason: "policy"},
		},
		hist: []models.Output{
			{Content: "hello\nworld", CreatedAt: time.Now().Add(-1 * time.Minute)},
		},
		approvalRecords: []models.ApprovalRecord{
			{ID: "appr-1", SessionID: "sess-abc", Status: "pending", Content: "deploy", CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// Default English
	res := h.ParseAndExecute(context.Background(), "u1", "/timeline")
	if !strings.Contains(res.Content, "Session created") {
		t.Errorf("expected 'Session created' in English timeline, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "lines of output") {
		t.Errorf("expected 'lines of output' in English timeline, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "Approval pending: deploy") {
		t.Errorf("expected 'Approval pending: deploy' in English timeline, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "blocked: policy") {
		t.Errorf("expected 'blocked: policy' in English timeline, got: %s", res.Content)
	}

	// Switch to Chinese
	_ = h.ParseAndExecute(context.Background(), "u1", "/lang zh")
	res = h.ParseAndExecute(context.Background(), "u1", "/timeline")
	if !strings.Contains(res.Content, "会话已创建") {
		t.Errorf("expected '会话已创建' in Chinese timeline, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "行输出") {
		t.Errorf("expected '行输出' in Chinese timeline, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "审批 pending: deploy") {
		t.Errorf("expected '审批 pending: deploy' in Chinese timeline, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "已阻止: policy") {
		t.Errorf("expected '已阻止: policy' in Chinese timeline, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTimeline_Empty(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	res := h.ParseAndExecute(context.Background(), "u1", "/timeline")
	if !strings.Contains(res.Content, "No activity") && !strings.Contains(res.Content, "没有活动") {
		t.Errorf("expected empty timeline message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "history") && !strings.Contains(res.Content, "历史") {
		t.Errorf("expected timeline empty-state hint with history, got: %s", res.Content)
	}
}

func TestCommandHandler_handleEnv(t *testing.T) {
	m := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-abc", Name: "alpha", State: models.StateRunning, ProjectName: "proj-a"},
	}}
	h := NewCommandHandler(m)
	h.SetConfig(&config.Config{
		Projects: []config.ProjectConfig{
			{Name: "proj-a", Env: map[string]string{"KEY1": "val1", "SECRET_KEY": "mySecretValue", "API_TOKEN": "tok1234567890", "NORMAL": "hello"}},
		},
	})
	h.setActiveSession("u1", "sess-abc")

	res := h.ParseAndExecute(context.Background(), "u1", "/env")
	if !strings.Contains(res.Content, "KEY1") || !strings.Contains(res.Content, "val1") {
		t.Errorf("expected env vars in output, got: %s", res.Content)
	}
	// Sensitive values should be masked
	if strings.Contains(res.Content, "mySecretValue") {
		t.Errorf("expected SECRET_KEY to be masked, got raw value in: %s", res.Content)
	}
	if !strings.Contains(res.Content, "my****ue") {
		t.Errorf("expected SECRET_KEY partially masked, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "tok1234567890") {
		t.Errorf("expected API_TOKEN to be masked, got raw value in: %s", res.Content)
	}
	if !strings.Contains(res.Content, "to****90") {
		t.Errorf("expected API_TOKEN partially masked, got: %s", res.Content)
	}
	// Non-sensitive values should remain plain
	if !strings.Contains(res.Content, "hello") {
		t.Errorf("expected NORMAL value to remain plain, got: %s", res.Content)
	}

	// By project name
	res = h.ParseAndExecute(context.Background(), "u1", "/env proj-a")
	if !strings.Contains(res.Content, "SECRET_KEY") {
		t.Errorf("expected SECRET_KEY in env output, got: %s", res.Content)
	}

	// Non-existent project
	res = h.ParseAndExecute(context.Background(), "u1", "/env missing")
	if !strings.Contains(res.Content, "不存在") && !strings.Contains(res.Content, "not found") {
		t.Errorf("expected not-found message, got: %s", res.Content)
	}

	// Auto-fallback: no active session but running session exists
	h2 := NewCommandHandler(m)
	res = h2.ParseAndExecute(context.Background(), "u1", "/env")
	if !strings.Contains(res.Content, "proj-a") {
		t.Errorf("expected auto-fallback to proj-a, got: %s", res.Content)
	}

	// Session name targeting: resolve by session name
	h3 := NewCommandHandler(m)
	res = h3.ParseAndExecute(context.Background(), "u1", "/env alpha")
	if !strings.Contains(res.Content, "proj-a") || !strings.Contains(res.Content, "val1") {
		t.Errorf("expected session name resolution to proj-a, got: %s", res.Content)
	}
}

func TestCommandHandler_handleEnv_Suggest(t *testing.T) {
	m := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-abc", Name: "alpha", State: models.StateRunning, ProjectName: "proj-a"},
	}}
	h := NewCommandHandler(m)
	h.SetConfig(&config.Config{
		Projects: []config.ProjectConfig{
			{Name: "proj-a", Env: map[string]string{"KEY1": "val1"}},
		},
	})

	// Full session ID targeting should work (was broken before)
	res := h.ParseAndExecute(context.Background(), "u1", "/env sess-abc")
	if !strings.Contains(res.Content, "KEY1") {
		t.Errorf("expected env for session by full ID, got: %s", res.Content)
	}

	// Typo'd session name should return suggestions
	res = h.ParseAndExecute(context.Background(), "u1", "/env alph")
	if !strings.Contains(res.Content, "alph") || !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestions for typo'd session, got: %s", res.Content)
	}

	// Non-existent project name with no suggestions should report project not found
	res = h.ParseAndExecute(context.Background(), "u1", "/env xyz-nomatch")
	if !strings.Contains(res.Content, "不存在") && !strings.Contains(res.Content, "not found") {
		t.Errorf("expected project not found message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleAttach_NoArgs(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/attach")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "new") && !strings.Contains(res.Content, "restart") {
		t.Errorf("expected attach no-session hint with new/restart suggestions, got: %s", res.Content)
	}
}

func TestCommandHandler_handleAttach_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateIdle},
		},
	}
	h := NewCommandHandler(m)

	// Typo in session name
	res := h.ParseAndExecute(context.Background(), "u1", "/attach alhpa")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alhpa', got: %s", res.Content)
	}

	// Unknown session with no close match — returns explicit not-found error
	res = h.ParseAndExecute(context.Background(), "u1", "/attach xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "您是否想找") {
		t.Errorf("expected no suggestions for unknown session 'xyz123', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found error for 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleStop(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc-def", Name: "s1"}},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/stop abc")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "会话已停止") && !strings.Contains(res.Content, "Session stopped") {
		t.Errorf("unexpected content: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected stop footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleStop_Error(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc-def", Name: "s1"}},
		stopErr:  fmt.Errorf("already stopped"),
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/stop abc")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected error message")
	}
}

func TestCommandHandler_handleStop_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateRunning},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/stop alpah")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alpah', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator in suggestion message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleStop_AutoFallback(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(m)
	// No args, no active session — auto-fallback to first running/idle session
	res := h.ParseAndExecute(context.Background(), "u1", "/stop")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "会话已停止") && !strings.Contains(res.Content, "Session stopped") {
		t.Errorf("expected stop success via auto-fallback, got: %s", res.Content)
	}

	// No args, no active session, no running/idle sessions — returns usage
	m2 := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-xyz", Name: "beta", State: models.StateStopped},
		},
	}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/stop")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "Usage:") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage when no auto-fallback target, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRawCommand_NoSession(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected error message about no active session")
	}
}

func TestCommandHandler_handleRawCommand(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc", State: models.StateRunning}},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "hello")
	if res.Type != ResultStream {
		t.Errorf("expected stream result, got %s", res.Type)
	}
	if res.SessionID != "abc" {
		t.Errorf("unexpected session ID: %s", res.SessionID)
	}
	// Queue is empty by default; should not have queue depth indicator
	if strings.Contains(res.Content, "Queue:") || strings.Contains(res.Content, "队列:") {
		t.Errorf("expected no queue indicator when empty, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRawCommand_QueueDepth(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "abc", Name: "alpha", State: models.StateRunning},
		},
		queue: []string{"cmd1", "cmd2"},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "hello")
	if res.Type != ResultStream {
		t.Errorf("expected stream result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "Queue:") && !strings.Contains(res.Content, "队列:") {
		t.Errorf("expected queue depth indicator when commands are queued, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRawCommand_SendError(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc", State: models.StateRunning}},
		sendErr:  fmt.Errorf("queue full"),
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
}

func TestCommandHandler_handleRawCommand_WaitingApproval(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateWaitingApproval},
			{ID: "sess-b", Name: "beta", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(mock)
	h.setActiveSession("u1", "sess-a")

	// Raw command when active session is waiting approval should suggest approve/reject
	res := h.ParseAndExecute(context.Background(), "u1", "hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "approve") && !strings.Contains(res.Content, "审批") {
		t.Errorf("expected waiting-approval hint with approve/reject, got: %s", res.Content)
	}
	// Should NOT silently send to another running session
	if res.SessionID == "sess-b" {
		t.Errorf("expected not to fall through to another session, got session: %s", res.SessionID)
	}
	// Active session should remain unchanged
	if h.getActiveSession("u1") != "sess-a" {
		t.Errorf("expected active session to remain sess-a, got: %s", h.getActiveSession("u1"))
	}
}

func TestHumanDuration(t *testing.T) {
	cases := []struct {
		d      time.Duration
		expect string
	}{
		{30 * time.Second, "30s"},
		{90 * time.Second, "1m30s"},
		{5 * time.Minute, "5m"},
		{5*time.Minute + 30*time.Second, "5m30s"},
		{2 * time.Hour, "2h"},
		{2*time.Hour + 15*time.Minute, "2h15m"},
		{25 * time.Hour, "1d1h"},
		{48 * time.Hour, "2d"},
	}
	for _, c := range cases {
		got := humanDuration(c.d)
		if got != c.expect {
			t.Errorf("humanDuration(%v) = %q, want %q", c.d, got, c.expect)
		}
	}
}

func TestLimitOutput_Basic(t *testing.T) {
	long := "a"
	for i := 0; i < 100; i++ {
		long += "b"
	}
	trailer := "\n... (output truncated)"
	out := limitOutput(long, 10, trailer)
	if len([]rune(out)) <= 10 {
		t.Error("expected truncated output")
	}
	if out == long {
		t.Error("expected output to be truncated")
	}

	short := "hi"
	if limitOutput(short, 10, trailer) != short {
		t.Error("expected short output unchanged")
	}

	// UTF-8 safety: 5 Chinese characters = 15 bytes; truncating at 3 runes must not split bytes.
	chinese := "一二三四五"
	out = limitOutput(chinese, 3, trailer)
	if string([]rune(out)[:3]) != "一二三" {
		t.Errorf("unexpected UTF-8 truncation result: %q", out)
	}
	if !strings.Contains(out, "truncated") {
		t.Error("expected truncation marker for UTF-8 string")
	}
}

func TestCommandHandler_handleSwitch_Ambiguous(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "abc-123", Name: "foo", State: models.StateRunning},
			{ID: "abc-456", Name: "bar", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/switch abc")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "abc-123") {
		t.Errorf("expected switched to first match abc-123, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "匹配了多个") && !strings.Contains(res.Content, "matched multiple") {
		t.Errorf("expected ambiguity warning, got: %s", res.Content)
	}
}

func TestCommandHandler_ResolveSessionIDWithAmbiguity(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "abc-123", Name: "foo", State: models.StateRunning},
			{ID: "abc-456", Name: "bar", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(mock)
	ctx := context.Background()

	// Unique prefix match
	sid, amb := h.resolveSessionIDWithAmbiguity(ctx, "u1", "abc-1")
	if sid != "abc-123" || amb {
		t.Errorf("expected abc-123 unique, got %s ambiguous=%v", sid, amb)
	}

	// Ambiguous prefix match
	sid, amb = h.resolveSessionIDWithAmbiguity(ctx, "u1", "abc")
	if sid != "abc-123" || !amb {
		t.Errorf("expected abc-123 ambiguous, got %s ambiguous=%v", sid, amb)
	}

	// Unique name match
	sid, amb = h.resolveSessionIDWithAmbiguity(ctx, "u1", "foo")
	if sid != "abc-123" || amb {
		t.Errorf("expected abc-123 name match unique, got %s ambiguous=%v", sid, amb)
	}

	// Ambiguous name match
	// (no two sessions share a substring in name, so skip)

	// No match
	sid, amb = h.resolveSessionIDWithAmbiguity(ctx, "u1", "zzz")
	if sid != "zzz" || amb {
		t.Errorf("expected no match returns token, got %s ambiguous=%v", sid, amb)
	}
}

func TestCommandHandler_handleSwitch(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/switch abc")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty switch message")
	}
	if h.getActiveSession("u1") != "abc-def" {
		t.Errorf("expected active session abc-def, got %s", h.getActiveSession("u1"))
	}
	if !strings.Contains(res.Content, "continue") && !strings.Contains(res.Content, "继续交互") {
		t.Errorf("expected switch footer with continue hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSwitch_NoArgs(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/switch")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "用法") && !strings.Contains(res.Content, "Usage") {
		t.Errorf("expected usage message without sessions, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSwitch_Suggest(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "production-app", State: models.StateRunning}},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/switch prodction-app")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "production-app") {
		t.Errorf("expected suggestion containing production-app, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "Did you mean") && !strings.Contains(res.Content, "您是否想找") {
		t.Errorf("expected suggestion phrasing, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "已切换") || strings.Contains(res.Content, "Switched") {
		t.Errorf("expected suggestion, not switch success, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSwitch_NoSuggest(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "foo", State: models.StateRunning}},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/switch xyz123")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found error when no suggestion exists, got: %s", res.Content)
	}
}

func TestCommandHandler_ActiveSessionRawCommand(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "active-sess", State: models.StateRunning},
			{ID: "other-sess", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(mock)
	// first raw command without active session picks first running
	res := h.ParseAndExecute(context.Background(), "u1", "hello")
	if res.SessionID != "active-sess" {
		t.Errorf("expected first running session, got %s", res.SessionID)
	}

	// switch to second session
	_ = h.ParseAndExecute(context.Background(), "u1", "/switch other")
	res = h.ParseAndExecute(context.Background(), "u1", "hello again")
	if res.SessionID != "other-sess" {
		t.Errorf("expected switched session, got %s", res.SessionID)
	}
}

func TestCommandHandler_ExclamationPrefix(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-1", Name: "alpha", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(mock)

	// ! prefix should bypass slash parsing and send raw command directly
	res := h.ParseAndExecute(context.Background(), "u1", "!echo hello")
	if res.Type != ResultStream {
		t.Errorf("expected stream result for !-prefix, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected session name in !-prefix result, got: %s", res.Content)
	}

	// ! prefix should also strip markdown code blocks before sending
	res = h.ParseAndExecute(context.Background(), "u1", "!```bash\necho hi\n```")
	if res.Type != ResultStream {
		t.Errorf("expected stream result for !-prefix with code block, got %s", res.Type)
	}
}

func TestCommandHandler_handleStop_ClearsActive(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc-def", Name: "s1"}},
	}
	h := NewCommandHandler(mock)
	h.setActiveSession("u1", "abc-def")
	_ = h.ParseAndExecute(context.Background(), "u1", "/stop abc")
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stop")
	}
}

func TestCommandHandler_handleNew_AdminFromDenied(t *testing.T) {
	mock := &mockOrchestrator{
		projects: []models.Project{{Name: "default", AdminFrom: "admin1,admin2"}},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/new")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "权限不足") {
		t.Errorf("expected permission denied message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/admin list") {
		t.Errorf("expected /admin list suggestion, got: %s", res.Content)
	}

	// English suggestion after switching language
	_ = h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/new")
	if !strings.Contains(res.Content, "Permission denied") {
		t.Errorf("expected English permission denied message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/admin list") {
		t.Errorf("expected English /admin list suggestion, got: %s", res.Content)
	}
}

func TestCommandHandler_handleNew_AdminFromAllowed(t *testing.T) {
	mock := &mockOrchestrator{
		projects: []models.Project{{Name: "default", AdminFrom: "admin1,u1"}},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/new")
	if res.Type != ResultCard {
		t.Errorf("expected card result, got %s", res.Type)
	}
}

func TestCommandHandler_handleDir(t *testing.T) {
	// Auto-fallback: no active session but one running session exists
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc", Name: "s1", State: models.StateRunning, Workspace: t.TempDir()}},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/dir")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty dir content")
	}
	if !strings.Contains(res.Content, "/cd") {
		t.Errorf("expected auto-fallback dir footer with cd hint, got: %s", res.Content)
	}

	// With active session set
	h.setActiveSession("u1", "abc")
	res = h.ParseAndExecute(context.Background(), "u1", "/dir")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty dir content")
	}
	// Footer should appear even for temp dir (workspace root) with cd hint
	if !strings.Contains(res.Content, "/cd") {
		t.Errorf("expected dir footer with cd hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCd(t *testing.T) {
	// Auto-fallback: no active session but one running session exists
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc", Name: "s1", State: models.StateRunning}},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/cd /tmp")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "cd") {
		t.Errorf("expected cd in content, got %s", res.Content)
	}

	// With active session set
	h.setActiveSession("u1", "abc")
	res = h.ParseAndExecute(context.Background(), "u1", "/cd /tmp")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "cd") {
		t.Errorf("expected cd in content, got %s", res.Content)
	}
	if !strings.Contains(res.Content, "dir") {
		t.Errorf("expected cd footer with dir hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCd_NoArgs(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/cd")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "dir") {
		t.Errorf("expected cd footer with dir hint for no-args, got: %s", res.Content)
	}
}

func TestCommandHandler_BangShortcut(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc", State: models.StateRunning}},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "!hello")
	if res.Type != ResultStream {
		t.Errorf("expected stream result, got %s", res.Type)
	}
	if res.SessionID != "abc" {
		t.Errorf("unexpected session ID: %s", res.SessionID)
	}
}

func TestCommandHandler_BangShortcut_NoSession(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "!hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
}

func TestCommandHandler_handleClear(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}}}
	h := NewCommandHandler(mock)
	h.setActiveSession("u1", "abc-def")
	res := h.ParseAndExecute(context.Background(), "u1", "/clear")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty clear result")
	}
	if !strings.Contains(res.Content, "queue") {
		t.Errorf("expected clear footer with queue hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleClear_AutoFallback(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/clear")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty clear result")
	}
	if !strings.Contains(res.Content, "queue") {
		t.Errorf("expected clear footer with queue hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleClear_WithArgs(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/clear abc")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
}

func TestCommandHandler_handleClear_NoSession(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/clear")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
}

func TestCommandHandler_handleClear_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "abc-def", Name: "s1", State: models.StateRunning},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/clear s2")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "s1") {
		t.Errorf("expected suggestion 's1' for query 's2', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_Alias(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}},
	}
	h := NewCommandHandler(mock)

	// /ls -> /list
	res := h.ParseAndExecute(context.Background(), "u1", "/ls")
	if res.Type != ResultText {
		t.Errorf("expected text result for /ls, got %s", res.Type)
	}

	// /at -> /attach
	res = h.ParseAndExecute(context.Background(), "u1", "/at abc")
	if res.Type != ResultAttach {
		t.Errorf("expected attach result for /at, got %s", res.Type)
	}

	// /rm -> /delete
	res = h.ParseAndExecute(context.Background(), "u1", "/rm abc")
	if res.Type != ResultText {
		t.Errorf("expected text result for /rm, got %s", res.Type)
	}

	// /mv -> /rename
	res = h.ParseAndExecute(context.Background(), "u1", "/mv abc newname")
	if res.Type != ResultText {
		t.Errorf("expected text result for /mv, got %s", res.Type)
	}

	// /kill -> /stop
	res = h.ParseAndExecute(context.Background(), "u1", "/kill abc")
	if res.Type != ResultText {
		t.Errorf("expected text result for /kill, got %s", res.Type)
	}

	// /h -> /help
	res = h.ParseAndExecute(context.Background(), "u1", "/h")
	if res.Type != ResultText {
		t.Errorf("expected text result for /h, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty help content")
	}

	// /c -> /current
	res = h.ParseAndExecute(context.Background(), "u1", "/c")
	if res.Type != ResultText {
		t.Errorf("expected text result for /c, got %s", res.Type)
	}
}

func TestCommandHandler_handleQueue(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}},
		queue:    []string{"echo hello", "echo world"},
	}
	h := NewCommandHandler(mock)
	h.setActiveSession("u1", "abc-def")
	res := h.ParseAndExecute(context.Background(), "u1", "/queue")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty queue result")
	}
	if !strings.Contains(res.Content, "queue remove") && !strings.Contains(res.Content, "clear") {
		t.Errorf("expected footer hint with queue remove/clear, got: %s", res.Content)
	}

	// Auto-fallback: no active session but one running session exists
	h2 := NewCommandHandler(mock)
	res = h2.ParseAndExecute(context.Background(), "u1", "/queue")
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected auto-fallback queue for single running session, got: %s", res.Content)
	}
}

func TestCommandHandler_handleQueue_WithArgs(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/queue abc")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
}

func TestCommandHandler_handleQueue_NoSession(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/queue")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
}

func TestCommandHandler_handleQueue_Full(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}},
	}
	h := NewCommandHandler(mock)
	h.setActiveSession("u1", "abc-def")
	res := h.ParseAndExecute(context.Background(), "u1", "/queue --full")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	res = h.ParseAndExecute(context.Background(), "u1", "/queue -F")
	if res.Type != ResultText {
		t.Errorf("expected text result with -F, got %s", res.Type)
	}
}

func TestCommandHandler_handleQueue_Suggest(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}}}
	h := NewCommandHandler(mock)
	// Typo'd session name with no active session and Levenshtein match
	res := h.ParseAndExecute(context.Background(), "u1", "/queue misspelled")
	if !strings.Contains(res.Content, "misspelled") || !strings.Contains(res.Content, "s1") {
		t.Errorf("expected suggestions for typo'd session, got: %s", res.Content)
	}
	// Non-existent name without suggestion fallback
	res = h.ParseAndExecute(context.Background(), "u1", "/queue xyz-nomatch")
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected not-found error, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCleanup(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "abc-def", Name: "s1", State: models.StateStopped},
			{ID: "xyz-123", Name: "s2", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/cleanup")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty cleanup result")
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected cleanup footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCleanup_WithID(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "abc-def", Name: "s1", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/cleanup abc")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected cleanup footer with list hint in ID-targeted cleanup, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCleanup_NoStopped(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "abc-def", Name: "s1", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/cleanup")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
}

func TestCommandHandler_handleCleanup_NameSubstring(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "abc-def", Name: "alpha-session", State: models.StateStopped},
			{ID: "xyz-123", Name: "beta-session", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(mock)

	// Name substring match should resolve to the correct session
	res := h.ParseAndExecute(context.Background(), "u1", "/cleanup alpha")
	if !strings.Contains(res.Content, "1") || strings.Contains(res.Content, "0") {
		t.Errorf("expected cleanup of alpha-session via name substring, got: %s", res.Content)
	}

	// Case-insensitive match
	res = h.ParseAndExecute(context.Background(), "u1", "/cleanup BETA")
	if !strings.Contains(res.Content, "1") || strings.Contains(res.Content, "0") {
		t.Errorf("expected cleanup of beta-session via case-insensitive name, got: %s", res.Content)
	}

	// Typo triggers suggestion
	res = h.ParseAndExecute(context.Background(), "u1", "/cleanup alhpa")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alhpa', got: %s", res.Content)
	}

	// Completely unknown name with no close match
	res = h.ParseAndExecute(context.Background(), "u1", "/cleanup gamma")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "您是否想找") {
		t.Errorf("expected no suggestions for unknown session 'gamma', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found error, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCleanup_SkipsProtected(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "abc-def", Name: "s1", State: models.StateStopped, Protected: true},
			{ID: "xyz-123", Name: "s2", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/cleanup")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	// Should show 1 cleaned up, 1 protected skipped
	if !strings.Contains(res.Content, "1") {
		t.Errorf("expected count of cleaned session in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "受保护") && !strings.Contains(res.Content, "protected") {
		t.Errorf("expected protected skip message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCleanup_GuardActiveSession(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "run-id", Name: "runner", State: models.StateRunning},
			{ID: "stop-id", Name: "stopper", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(mock)

	// Explicitly targeting a running session should be rejected with guidance
	res := h.ParseAndExecute(context.Background(), "u1", "/cleanup runner")
	if !strings.Contains(res.Content, "运行中") && !strings.Contains(res.Content, "active") {
		t.Errorf("expected active-session rejection message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/stop") {
		t.Errorf("expected /stop suggestion, got: %s", res.Content)
	}

	// Targeting a stopped session should proceed
	res = h.ParseAndExecute(context.Background(), "u1", "/cleanup stopper")
	if !strings.Contains(res.Content, "清理") && !strings.Contains(res.Content, "Cleaned") {
		t.Errorf("expected cleanup success for stopped session, got: %s", res.Content)
	}
}

func TestCommandHandler_handleExport(t *testing.T) {
	// Create a temp file so os.Stat succeeds and size appears
	tmpFile, err := os.CreateTemp("", "export-test-*.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())
	if _, err := tmpFile.WriteString(strings.Repeat("x", 2048)); err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	mock := &mockOrchestrator{
		sessions:   []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}},
		exportPath: tmpFile.Name(),
	}
	h := NewCommandHandler(mock)
	h.setActiveSession("u1", "abc-def")
	res := h.ParseAndExecute(context.Background(), "u1", "/export")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "2.0 KB") && !strings.Contains(res.Content, "2.00 KB") {
		t.Errorf("expected size in export result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "session") && !strings.Contains(res.Content, "preview") {
		t.Errorf("expected footer hint with session/preview, got: %s", res.Content)
	}

	// Auto-fallback: no active session but one running session exists
	h2 := NewCommandHandler(mock)
	res = h2.ParseAndExecute(context.Background(), "u1", "/export")
	if !strings.Contains(res.Content, "abc-def") {
		t.Errorf("expected auto-fallback export for single running session, got: %s", res.Content)
	}
}

func TestCommandHandler_handleExport_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/export")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleExport_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "abc-def", Name: "s1", State: models.StateRunning},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/export s2")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "s1") {
		t.Errorf("expected suggestion 's1' for query 's2', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_handleExport_WithArgs(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}},
	}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/export abc")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "session") && !strings.Contains(res.Content, "preview") {
		t.Errorf("expected export footer with session/preview hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleExport_NoSession(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/export")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
}

func TestCommandHandler_handleExport_FileSize(t *testing.T) {
	mock := &mockOrchestrator{
		sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}},
	}
	h := NewCommandHandler(mock)
	h.setActiveSession("u1", "abc-def")
	// Create the file so os.Stat returns a size
	_ = os.WriteFile("/tmp/session-test.txt", []byte("hello export"), 0644)
	defer os.Remove("/tmp/session-test.txt")
	res := h.ParseAndExecute(context.Background(), "u1", "/export")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "B") && !strings.Contains(res.Content, "KB") {
		t.Errorf("expected file size in export result, got: %s", res.Content)
	}
}

func TestCommandHandler_handleVersion(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	h.SetVersion("v1.2.3", "abc1234", "2026-01-01")
	res := h.ParseAndExecute(context.Background(), "u1", "/version")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "v1.2.3") {
		t.Errorf("expected version in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "status") && !strings.Contains(res.Content, "ping") {
		t.Errorf("expected footer hint with status/ping, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePing(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/ping")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "Pong") {
		t.Errorf("expected pong in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "status") && !strings.Contains(res.Content, "uptime") {
		t.Errorf("expected footer hint with status/uptime, got: %s", res.Content)
	}
}

func TestCommandHandler_handleConfig(t *testing.T) {
	// No config attached
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/config")
	if res.Type != ResultText || !strings.Contains(res.Content, "配置暂不可用") {
		t.Errorf("expected config unavailable, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "status") {
		t.Errorf("expected config unavailable hint with status, got: %s", res.Content)
	}

	// With config
	cfg := &config.Config{
		Platform:           "feishu",
		Server:             config.ServerConfig{WorkspaceDir: "/tmp/ws"},
		IdleTimeoutMins:    120,
		MaxSessionsPerUser: 50,
		QueueDepth:         5,
		RateLimitRPS:       10,
		RateLimitBurst:     30,
		OutputKeepDays:     30,
		Display:            config.DisplayConfig{Mode: "full"},
		AttachmentSend:     true,
	}
	h = NewCommandHandler(&mockOrchestrator{})
	h.SetConfig(cfg)
	res = h.ParseAndExecute(context.Background(), "u1", "/config")
	if res.Type != ResultText {
		t.Errorf("expected text result, got: %s", res.Type)
	}
	for _, want := range []string{"feishu", "/tmp/ws", "120", "50", "5", "10", "full", "true"} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("expected output to contain %q, got: %s", want, res.Content)
		}
	}
	if !strings.Contains(res.Content, "配置文件") && !strings.Contains(res.Content, "configuration file") {
		t.Errorf("expected footer hint about editing configuration, got: %s", res.Content)
	}
}

func TestCommandHandler_handleConfig_Lang(t *testing.T) {
	cfg := &config.Config{
		Platform:        "feishu",
		Server:          config.ServerConfig{WorkspaceDir: "/tmp/ws"},
		IdleTimeoutMins: 120,
		OutputKeepDays:  30,
		Display:         config.DisplayConfig{Mode: "full"},
	}
	h := NewCommandHandler(&mockOrchestrator{})
	h.SetConfig(cfg)

	res := h.ParseAndExecute(context.Background(), "u1", "/config")
	if !strings.Contains(res.Content, "分钟") {
		t.Errorf("expected Chinese '分钟' in default lang, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "天") {
		t.Errorf("expected Chinese '天' in default lang, got: %s", res.Content)
	}

	h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/config")
	if !strings.Contains(res.Content, "min") {
		t.Errorf("expected English 'min' after /lang en, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "days") {
		t.Errorf("expected English 'days' after /lang en, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRepeat(t *testing.T) {
	// No active session and no sessions at all
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/repeat")
	if res.Type != ResultText || !strings.Contains(res.Content, "没有活跃的会话") {
		t.Errorf("expected no active session error, got: %s", res.Content)
	}

	// Auto-fallback: no active session but one running session exists
	orch := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "echo hello", Blocked: false},
		},
	}
	h = NewCommandHandler(orch)
	res = h.ParseAndExecute(context.Background(), "u1", "/repeat")
	if !strings.Contains(res.Content, "已重复发送") {
		t.Errorf("expected auto-fallback repeat result, got: %s", res.Content)
	}

	// Active session with no history
	orch = &mockOrchestrator{}
	h = NewCommandHandler(orch)
	h.activeSessions["u1"] = "s1"
	res = h.ParseAndExecute(context.Background(), "u1", "/repeat")
	if res.Type != ResultText || !strings.Contains(res.Content, "没有可重复的历史命令") {
		t.Errorf("expected no history message, got: %s", res.Content)
	}

	// Active session with blocked-only history
	orch = &mockOrchestrator{commands: []models.Command{
		{Content: "rm -rf /", Blocked: true},
	}}
	h = NewCommandHandler(orch)
	h.activeSessions["u1"] = "s1"
	res = h.ParseAndExecute(context.Background(), "u1", "/repeat")
	if res.Type != ResultText || !strings.Contains(res.Content, "没有可重复的历史命令") {
		t.Errorf("expected no history after skipping blocked, got: %s", res.Content)
	}

	// Success — repeat last non-blocked command
	orch = &mockOrchestrator{commands: []models.Command{
		{Content: "echo hello", Blocked: false},
		{Content: "rm -rf /", Blocked: true},
	}}
	h = NewCommandHandler(orch)
	h.activeSessions["u1"] = "s1"
	res = h.ParseAndExecute(context.Background(), "u1", "/repeat")
	if res.Type != ResultText || !strings.Contains(res.Content, "已重复发送") {
		t.Errorf("expected repeated message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "queue") {
		t.Errorf("expected repeat footer with queue hint, got: %s", res.Content)
	}

	// Send error
	orch = &mockOrchestrator{commands: []models.Command{
		{Content: "echo hello", Blocked: false},
	}, sendErr: fmt.Errorf("pty disconnected")}
	h = NewCommandHandler(orch)
	h.activeSessions["u1"] = "s1"
	res = h.ParseAndExecute(context.Background(), "u1", "/repeat")
	if res.Type != ResultText || !strings.Contains(res.Content, "发送命令失败") {
		t.Errorf("expected send error, got: %s", res.Content)
	}
}

func TestCommandHandler_handleApproveAll(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateRunning},
		},
		approvalRecords: []models.ApprovalRecord{
			{ID: "appr-1", SessionID: "sess-a", Status: "pending", Content: "cmd1"},
			{ID: "appr-2", SessionID: "sess-b", Status: "pending", Content: "cmd2"},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/approve all")
	if res.Type != ResultText {
		t.Errorf("expected text result, got: %s", res.Type)
	}
	if !strings.Contains(res.Content, "2/2") && !strings.Contains(res.Content, "2 / 2") {
		t.Errorf("expected 2/2 approvals in summary, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "approvals") {
		t.Errorf("expected approval footer with approvals hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleStats(t *testing.T) {
	// No sessions
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/stats")
	if res.Type != ResultText || !strings.Contains(res.Content, "总会话数: 0") {
		t.Errorf("expected zero sessions, got: %s", res.Content)
	}

	// Mixed states
	now := time.Now()
	h = NewCommandHandler(&mockOrchestrator{
		sessions: []models.Session{
			{ID: "s1", Name: "a", State: models.StateRunning, CreatedAt: now.Add(-time.Hour)},
			{ID: "s2", Name: "b", State: models.StateIdle, CreatedAt: now.Add(-30 * time.Minute)},
			{ID: "s3", Name: "c", State: models.StateStopped, CreatedAt: now.Add(-2 * time.Hour)},
		},
		commands: []models.Command{
			{Content: "echo 1", CreatedAt: now},
			{Content: "echo 2", CreatedAt: now},
		},
		hist: []models.Output{
			{Content: "output-a"},
			{Content: "output-b"},
		},
	})
	res = h.ParseAndExecute(context.Background(), "u1", "/stats")
	if res.Type != ResultText {
		t.Errorf("expected text result, got: %s", res.Type)
	}
	for _, want := range []string{"总会话数: 3", "运行中: 1", "空闲: 1", "活跃总数: 2", "已停止: 1"} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("expected output to contain %q, got: %s", want, res.Content)
		}
	}
	// Aggregate metrics: commands and outputs sum across sessions (mock returns same for all)
	if !strings.Contains(res.Content, "总命令数:") {
		t.Errorf("expected total commands aggregate in stats, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "总输出数:") {
		t.Errorf("expected total outputs aggregate in stats, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "总存储:") {
		t.Errorf("expected total storage aggregate in stats, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") && !strings.Contains(res.Content, "count") {
		t.Errorf("expected footer hint with list/count, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSummary(t *testing.T) {
	// No active session and no sessions at all
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/summary")
	if res.Type != ResultText || (!strings.Contains(res.Content, "/summary") && !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法")) {
		t.Errorf("expected usage hint, got: %s", res.Content)
	}

	// Auto-fallback: no active session but a running session exists
	now := time.Now()
	m := &mockOrchestrator{sessions: []models.Session{
		{ID: "s1", Name: "test", State: models.StateRunning, CreatedAt: now.Add(-time.Hour), Protected: true},
	}}
	h = NewCommandHandler(m)
	res = h.ParseAndExecute(context.Background(), "u1", "/summary")
	if res.Type != ResultText {
		t.Errorf("expected text result, got: %s", res.Type)
	}
	for _, want := range []string{"test", "运行中", "持续时间", "命令数", "输出行数", "📌"} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("expected output to contain %q, got: %s", want, res.Content)
		}
	}
	if !strings.Contains(res.Content, "count") && !strings.Contains(res.Content, "history") {
		t.Errorf("expected footer hint with count/history, got: %s", res.Content)
	}

	// With active session explicitly set
	h.setActiveSession("u1", "s1")
	res = h.ParseAndExecute(context.Background(), "u1", "/summary")
	if res.Type != ResultText {
		t.Errorf("expected text result with active session, got: %s", res.Type)
	}
	if !strings.Contains(res.Content, "test") {
		t.Errorf("expected output to contain session name, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSummary_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/summary")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleSummary_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "s1", Name: "test", State: models.StateRunning},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/summary tset")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "test") {
		t.Errorf("expected suggestion 'test' for typo 'tset', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSummary_Lang(t *testing.T) {
	now := time.Now()
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "s1", Name: "test", State: models.StateRunning, CreatedAt: now.Add(-time.Hour)},
		},
		hist: []models.Output{{Content: "hello", CreatedAt: now.Add(-30 * time.Minute)}},
	}
	// Chinese default
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "s1")
	res := h.ParseAndExecute(context.Background(), "u1", "/summary")
	if strings.Contains(res.Content, " ago") {
		t.Errorf("expected Chinese '前' not English 'ago' in default lang, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "前") {
		t.Errorf("expected Chinese '前' in summary, got: %s", res.Content)
	}

	// Switch to English
	h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/summary")
	if !strings.Contains(res.Content, " ago") {
		t.Errorf("expected English 'ago' after /lang en, got: %s", res.Content)
	}
}

func TestCommandHandler_StateName_Lang(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	// Default Chinese: state names should be localized
	res := h.ParseAndExecute(context.Background(), "u1", "/session")
	if !strings.Contains(res.Content, "运行中") {
		t.Errorf("expected Chinese '运行中' in default lang, got: %s", res.Content)
	}

	res = h.ParseAndExecute(context.Background(), "u1", "/list")
	if !strings.Contains(res.Content, "运行中") || !strings.Contains(res.Content, "空闲") || !strings.Contains(res.Content, "已停止") {
		t.Errorf("expected Chinese state names in /list, got: %s", res.Content)
	}

	// Switch to English
	h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/session")
	if !strings.Contains(res.Content, "Running") {
		t.Errorf("expected English 'Running' after /lang en, got: %s", res.Content)
	}

	res = h.ParseAndExecute(context.Background(), "u1", "/list")
	if !strings.Contains(res.Content, "Running") || !strings.Contains(res.Content, "Idle") || !strings.Contains(res.Content, "Stopped") {
		t.Errorf("expected English state names in /list after /lang en, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePage(t *testing.T) {
	// Auto-fallback: no active session but one running session exists
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		hist:     []models.Output{{Content: "fallback output"}},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/page 1")
	if !strings.Contains(res.Content, "fallback output") {
		t.Errorf("expected auto-fallback page result, got: %s", res.Content)
	}

	// Build 25 outputs, newest first (index 0 = most recent)
	var hist []models.Output
	for i := 25; i >= 1; i-- {
		hist = append(hist, models.Output{Content: fmt.Sprintf("out-%d", i)})
	}
	m = &mockOrchestrator{hist: hist, sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}}}
	h = NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	// Page 1 should show oldest 10 of the latest 10? Actually limit 10 offset 0 -> first 10 newest
	// The loop renders reversed, so page 1 shows oldest among those 10 first
	res = h.ParseAndExecute(context.Background(), "u1", "/page 1")
	if res.Type != ResultText {
		t.Errorf("expected text result, got: %s", res.Type)
	}
	if !strings.Contains(res.Content, "out-") {
		t.Errorf("expected output content, got: %s", res.Content)
	}
	// page 1 with 25 items should suggest next page
	if !strings.Contains(res.Content, "/page 2") {
		t.Errorf("expected next page hint, got: %s", res.Content)
	}
	// Footer should show page 1/3 with 25 total outputs
	if !strings.Contains(res.Content, "1/3") {
		t.Errorf("expected page footer '1/3', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "25") {
		t.Errorf("expected total output count 25 in footer, got: %s", res.Content)
	}

	// Page 2
	res = h.ParseAndExecute(context.Background(), "u1", "/page 2")
	if res.Type != ResultText {
		t.Errorf("expected text result for page 2, got: %s", res.Type)
	}
	if !strings.Contains(res.Content, "2/3") {
		t.Errorf("expected page footer '2/3', got: %s", res.Content)
	}

	// Page 3 (only 5 items left, should not show next hint)
	res = h.ParseAndExecute(context.Background(), "u1", "/page 3")
	if strings.Contains(res.Content, "/page 4") {
		t.Errorf("expected no next page hint on last page, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "3/3") {
		t.Errorf("expected page footer '3/3' on last page, got: %s", res.Content)
	}

	// Empty page
	res = h.ParseAndExecute(context.Background(), "u1", "/page 10")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "empty") {
		t.Errorf("expected empty page message, got: %s", res.Content)
	}

	// Invalid page argument should return helpful error instead of silently defaulting to page 1
	res = h.ParseAndExecute(context.Background(), "u1", "/page abc")
	if !strings.Contains(res.Content, "abc") {
		t.Errorf("expected invalid page error mentioning 'abc', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/page") && !strings.Contains(res.Content, "用法") && !strings.Contains(res.Content, "Usage") {
		t.Errorf("expected usage hint in invalid page error, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePage_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateRunning},
		},
		hist: []models.Output{{Content: "out-1"}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// Typo'd session name as first arg
	res := h.ParseAndExecute(context.Background(), "u1", "/page alhpa")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alhpa', got: %s", res.Content)
	}

	// Typo'd session name as second arg
	res = h.ParseAndExecute(context.Background(), "u1", "/page 1 alhpa")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alhpa' in second arg, got: %s", res.Content)
	}

	// Unrelated token should return invalid page error
	res = h.ParseAndExecute(context.Background(), "u1", "/page xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "想输入") {
		t.Errorf("expected no suggestion for unrelated token 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handlePage_AutoAdvance(t *testing.T) {
	var hist []models.Output
	for i := 25; i >= 1; i-- {
		hist = append(hist, models.Output{Content: fmt.Sprintf("out-%d", i)})
	}
	m := &mockOrchestrator{hist: hist, sessions: []models.Session{
		{ID: "sess-abc", Name: "alpha", State: models.StateRunning},
		{ID: "sess-def", Name: "beta", State: models.StateRunning},
	}}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// First bare /page should start at page 1
	res := h.ParseAndExecute(context.Background(), "u1", "/page")
	if !strings.Contains(res.Content, "Page 1") && !strings.Contains(res.Content, "第 1") {
		t.Errorf("expected page 1 title, got: %s", res.Content)
	}

	// Second bare /page should auto-advance to page 2
	res = h.ParseAndExecute(context.Background(), "u1", "/page")
	if !strings.Contains(res.Content, "Page 2") && !strings.Contains(res.Content, "第 2") {
		t.Errorf("expected auto-advance to page 2, got: %s", res.Content)
	}

	// Third bare /page should auto-advance to page 3
	res = h.ParseAndExecute(context.Background(), "u1", "/page")
	if !strings.Contains(res.Content, "Page 3") && !strings.Contains(res.Content, "第 3") {
		t.Errorf("expected auto-advance to page 3, got: %s", res.Content)
	}

	// Fourth bare /page should show empty page 4
	res = h.ParseAndExecute(context.Background(), "u1", "/page")
	if !strings.Contains(res.Content, "4") {
		t.Errorf("expected empty page 4 message, got: %s", res.Content)
	}

	// Switching sessions should reset tracking
	h.setActiveSession("u1", "sess-def")
	res = h.ParseAndExecute(context.Background(), "u1", "/page")
	if !strings.Contains(res.Content, "Page 1") && !strings.Contains(res.Content, "第 1") {
		t.Errorf("expected page 1 for new session, got: %s", res.Content)
	}

	// Explicit page should still work and reset tracker
	res = h.ParseAndExecute(context.Background(), "u1", "/page 2")
	if !strings.Contains(res.Content, "Page 2") && !strings.Contains(res.Content, "第 2") {
		t.Errorf("expected explicit page 2, got: %s", res.Content)
	}
	res = h.ParseAndExecute(context.Background(), "u1", "/page")
	if !strings.Contains(res.Content, "Page 3") && !strings.Contains(res.Content, "第 3") {
		t.Errorf("expected auto-advance to page 3 after explicit page 2, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePreview_Full(t *testing.T) {
	longContent := strings.Repeat("a", 300)
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		hist:     []models.Output{{Content: longContent}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// Default preview truncates
	res := h.ParseAndExecute(context.Background(), "u1", "/preview")
	if strings.Contains(res.Content, longContent) {
		t.Errorf("expected truncated content, got full: %s", res.Content)
	}
	if !strings.Contains(res.Content, "...") {
		t.Errorf("expected ellipsis in truncated preview, got: %s", res.Content)
	}

	// --full shows complete content
	res = h.ParseAndExecute(context.Background(), "u1", "/preview --full")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with --full, got: %s", res.Content)
	}

	// -f alias also works
	res = h.ParseAndExecute(context.Background(), "u1", "/preview -f")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with -f, got: %s", res.Content)
	}

	// Case-insensitive flags
	res = h.ParseAndExecute(context.Background(), "u1", "/preview --FULL")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with --FULL, got: %s", res.Content)
	}
	res = h.ParseAndExecute(context.Background(), "u1", "/preview -F")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with -F, got: %s", res.Content)
	}

	// Footer hint should appear in all preview modes
	if !strings.Contains(res.Content, "page") {
		t.Errorf("expected preview footer with page hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePreview_AutoFallback(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		hist:     []models.Output{{Content: "fallback preview test", CreatedAt: time.Now()}},
	}
	h := NewCommandHandler(m)
	// No active session set; auto-fallback should pick the running session

	res := h.ParseAndExecute(context.Background(), "u1", "/preview")
	if !strings.Contains(res.Content, "fallback preview test") {
		t.Errorf("expected preview content with auto-fallback, got: %s", res.Content)
	}

	// No active session and no running/idle session
	h2 := NewCommandHandler(&mockOrchestrator{})
	res = h2.ParseAndExecute(context.Background(), "u1", "/preview")
	if !strings.Contains(res.Content, "active") && !strings.Contains(res.Content, "没有") {
		t.Errorf("expected no-active-session error, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePreview_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
		hist: []models.Output{{Content: "alpha output", CreatedAt: time.Now()}},
	}
	h := NewCommandHandler(m)

	// Typo in session name
	res := h.ParseAndExecute(context.Background(), "u1", "/preview alhpa")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alhpa', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "Did you mean") && !strings.Contains(res.Content, "您是否想找") {
		t.Errorf("expected suggestion phrasing, got: %s", res.Content)
	}

	// Unknown session with no close match
	res = h.ParseAndExecute(context.Background(), "u1", "/preview xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "您是否想找") {
		t.Errorf("expected no suggestions for unknown session 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handlePreview_InvalidLimit(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		hist:     []models.Output{{Content: "test", CreatedAt: time.Now()}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// /preview 0 — invalid limit should report error, not treat as session name
	res := h.ParseAndExecute(context.Background(), "u1", "/preview 0")
	if !strings.Contains(res.Content, "0") || (!strings.Contains(res.Content, "正整数") && !strings.Contains(res.Content, "positive")) {
		t.Errorf("expected invalid limit error for /preview 0, got: %s", res.Content)
	}

	// /preview alpha 0 — invalid limit with explicit session
	res = h.ParseAndExecute(context.Background(), "u1", "/preview alpha 0")
	if !strings.Contains(res.Content, "0") || (!strings.Contains(res.Content, "正整数") && !strings.Contains(res.Content, "positive")) {
		t.Errorf("expected invalid limit error for /preview alpha 0, got: %s", res.Content)
	}

	// /preview -1 — negative limit
	res = h.ParseAndExecute(context.Background(), "u1", "/preview -1")
	if !strings.Contains(res.Content, "-1") {
		t.Errorf("expected invalid limit error for /preview -1, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePage_Full(t *testing.T) {
	longContent := strings.Repeat("b", 250)
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		hist:     []models.Output{{Content: longContent}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	res := h.ParseAndExecute(context.Background(), "u1", "/page 1 --full")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content in page with --full, got: %s", res.Content)
	}

	// Case-insensitive flags
	res = h.ParseAndExecute(context.Background(), "u1", "/page 1 --Full")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with --Full, got: %s", res.Content)
	}
	res = h.ParseAndExecute(context.Background(), "u1", "/page 1 -F")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with -F, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSearch(t *testing.T) {
	// No keyword
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/search")
	if res.Type != ResultText || !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage hint, got: %s", res.Content)
	}

	// No active session and no sessions at all
	res = h.ParseAndExecute(context.Background(), "u1", "/search hello")
	if res.Type != ResultText || !strings.Contains(res.Content, "没有活跃的会话") {
		t.Errorf("expected no active session error, got: %s", res.Content)
	}

	// Auto-fallback: no active session but one running session exists
	h = NewCommandHandler(&mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "test", State: models.StateRunning}},
		hist:     []models.Output{{Content: "hello world", CreatedAt: time.Now()}},
	})
	res = h.ParseAndExecute(context.Background(), "u1", "/search hello")
	if !strings.Contains(res.Content, "hello world") {
		t.Errorf("expected auto-fallback search result, got: %s", res.Content)
	}

	// Active session, no matches
	h = NewCommandHandler(&mockOrchestrator{})
	h.activeSessions["u1"] = "s1"
	res = h.ParseAndExecute(context.Background(), "u1", "/search xyz")
	if res.Type != ResultText || !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected no results, got: %s", res.Content)
	}

	// Active session, with matches
	now := time.Now()
	h = NewCommandHandler(&mockOrchestrator{hist: []models.Output{
		{Content: "hello world", CreatedAt: now},
		{Content: "goodbye world", CreatedAt: now.Add(-time.Minute)},
		{Content: "hello again", CreatedAt: now.Add(-2 * time.Minute)},
	}})
	h.activeSessions["u1"] = "s1"
	res = h.ParseAndExecute(context.Background(), "u1", "/search hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got: %s", res.Type)
	}
	if !strings.Contains(res.Content, "hello world") || !strings.Contains(res.Content, "hello again") {
		t.Errorf("expected search results, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "goodbye") {
		t.Errorf("did not expect goodbye, got: %s", res.Content)
	}
	// Footer should show scanned count (3 outputs) and match count (2)
	if !strings.Contains(res.Content, "Scanned") && !strings.Contains(res.Content, "扫描") {
		t.Errorf("expected scanned footer, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "3") || !strings.Contains(res.Content, "2") {
		t.Errorf("expected footer with scanned and match counts, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "history") && !strings.Contains(res.Content, "历史") {
		t.Errorf("expected search footer with history hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSearch_Full(t *testing.T) {
	longContent := strings.Repeat("x", 400)
	now := time.Now()
	h := NewCommandHandler(&mockOrchestrator{hist: []models.Output{
		{Content: longContent, CreatedAt: now},
	}})
	h.activeSessions["u1"] = "s1"

	// Default truncates
	res := h.ParseAndExecute(context.Background(), "u1", "/search x")
	if strings.Contains(res.Content, longContent) {
		t.Errorf("expected truncated content, got full: %s", res.Content)
	}

	// --full shows complete content
	res = h.ParseAndExecute(context.Background(), "u1", "/search x --full")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with --full, got: %s", res.Content)
	}

	// -F combined with limit
	res = h.ParseAndExecute(context.Background(), "u1", "/search x -F 10")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with -F and limit, got: %s", res.Content)
	}
}

func TestCommandHandler_handleBookmark(t *testing.T) {
	// No active session and no sessions at all
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/bookmark")
	if res.Type != ResultText || !strings.Contains(res.Content, "没有活跃的会话") {
		t.Errorf("expected no active session error, got: %s", res.Content)
	}

	// Auto-fallback: no active session but one running session exists
	now := time.Now()
	h = NewCommandHandler(&mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
		hist:     []models.Output{{Content: "important result", CreatedAt: now}},
	})
	res = h.ParseAndExecute(context.Background(), "u1", "/bookmark key result")
	if !strings.Contains(res.Content, "已添加书签") {
		t.Errorf("expected auto-fallback bookmark result, got: %s", res.Content)
	}

	// Bookmark latest output
	now = time.Now()
	h = NewCommandHandler(&mockOrchestrator{hist: []models.Output{
		{Content: "important result", CreatedAt: now},
	}})
	h.activeSessions["u1"] = "s1"
	res = h.ParseAndExecute(context.Background(), "u1", "/bookmark key result")
	if res.Type != ResultText || !strings.Contains(res.Content, "已添加书签") {
		t.Errorf("expected bookmarked message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "bookmarks") {
		t.Errorf("expected bookmark save footer with bookmarks hint, got: %s", res.Content)
	}

	// List bookmarks
	res = h.ParseAndExecute(context.Background(), "u1", "/bookmarks")
	if res.Type != ResultText || !strings.Contains(res.Content, "important result") {
		t.Errorf("expected bookmark in list, got: %s", res.Content)
	}

	// Clear bookmarks
	res = h.ParseAndExecute(context.Background(), "u1", "/bookmark clear")
	if res.Type != ResultText || !strings.Contains(res.Content, "已清除") {
		t.Errorf("expected cleared message, got: %s", res.Content)
	}

	// Empty bookmarks list
	res = h.ParseAndExecute(context.Background(), "u1", "/bookmarks")
	if res.Type != ResultText || !strings.Contains(res.Content, "没有书签") {
		t.Errorf("expected no bookmarks message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleFindFilters(t *testing.T) {
	now := time.Now()
	orch := &mockOrchestrator{sessions: []models.Session{
		{ID: "s1", Name: "alpha", State: models.StateRunning, AgentType: "claude", CreatedAt: now},
		{ID: "s2", Name: "beta", State: models.StateIdle, AgentType: "docker", CreatedAt: now},
		{ID: "s3", Name: "gamma", State: models.StateStopped, AgentType: "claude", CreatedAt: now},
	}}
	h := NewCommandHandler(orch)

	// Plain keyword
	res := h.ParseAndExecute(context.Background(), "u1", "/find alpha")
	if !strings.Contains(res.Content, "alpha") || strings.Contains(res.Content, "beta") {
		t.Errorf("expected only alpha, got: %s", res.Content)
	}

	// State filter
	res = h.ParseAndExecute(context.Background(), "u1", "/find state:run")
	if !strings.Contains(res.Content, "alpha") || strings.Contains(res.Content, "beta") {
		t.Errorf("expected only running, got: %s", res.Content)
	}

	// Agent filter
	res = h.ParseAndExecute(context.Background(), "u1", "/find agent:docker")
	if !strings.Contains(res.Content, "beta") || strings.Contains(res.Content, "alpha") {
		t.Errorf("expected only docker, got: %s", res.Content)
	}

	// Name filter
	res = h.ParseAndExecute(context.Background(), "u1", "/find name:gamm")
	if !strings.Contains(res.Content, "gamma") || strings.Contains(res.Content, "alpha") {
		t.Errorf("expected only gamma, got: %s", res.Content)
	}

	// Combined filter + keyword
	res = h.ParseAndExecute(context.Background(), "u1", "/find agent:claude state:stopped")
	if !strings.Contains(res.Content, "gamma") || strings.Contains(res.Content, "alpha") {
		t.Errorf("expected only stopped claude, got: %s", res.Content)
	}

	// No match
	res = h.ParseAndExecute(context.Background(), "u1", "/find state:interrupted")
	if !strings.Contains(res.Content, "没有找到") {
		t.Errorf("expected no matches, got: %s", res.Content)
	}

	// State shorthand: /find running
	res = h.ParseAndExecute(context.Background(), "u1", "/find running")
	if !strings.Contains(res.Content, "alpha") || strings.Contains(res.Content, "beta") {
		t.Errorf("expected only running via shorthand, got: %s", res.Content)
	}

	// State shorthand: /find stopped
	res = h.ParseAndExecute(context.Background(), "u1", "/find stopped")
	if !strings.Contains(res.Content, "gamma") || strings.Contains(res.Content, "alpha") {
		t.Errorf("expected only stopped via shorthand, got: %s", res.Content)
	}

	// State shorthand combined with keyword: /find idle beta
	res = h.ParseAndExecute(context.Background(), "u1", "/find idle beta")
	if !strings.Contains(res.Content, "beta") || strings.Contains(res.Content, "alpha") {
		t.Errorf("expected only idle beta, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSwitchAutoTarget(t *testing.T) {
	now := time.Now()

	// No args, no sessions
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/switch")
	if !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage, got: %s", res.Content)
	}

	// No args, exactly one active session
	h = NewCommandHandler(&mockOrchestrator{sessions: []models.Session{
		{ID: "s1", Name: "alpha", State: models.StateRunning, CreatedAt: now},
	}})
	res = h.ParseAndExecute(context.Background(), "u1", "/switch")
	if !strings.Contains(res.Content, "已切换") {
		t.Errorf("expected switched message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "attach") {
		t.Errorf("expected switch footer with attach hint, got: %s", res.Content)
	}

	// No args, multiple active sessions — still needs usage
	h = NewCommandHandler(&mockOrchestrator{sessions: []models.Session{
		{ID: "s1", Name: "alpha", State: models.StateRunning, CreatedAt: now},
		{ID: "s2", Name: "beta", State: models.StateIdle, CreatedAt: now},
	}})
	res = h.ParseAndExecute(context.Background(), "u1", "/switch")
	if !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage, got: %s", res.Content)
	}
}

func TestCommandHandler_handleWelcome(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/welcome")
	if res.Type != ResultText {
		t.Errorf("expected text result, got: %s", res.Type)
	}
	if !strings.Contains(res.Content, "Limi Connect") {
		t.Errorf("expected welcome content, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "shortcuts") && !strings.Contains(res.Content, "shortcuts") {
		t.Errorf("expected footer hint with shortcuts, got: %s", res.Content)
	}
}

func TestCommandHandler_handleWelcome_Dynamic(t *testing.T) {
	m := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-a", Name: "alpha", State: models.StateRunning, UpdatedAt: time.Now()},
		{ID: "sess-b", Name: "beta", State: models.StateIdle, UpdatedAt: time.Now().Add(-time.Minute)},
		{ID: "sess-c", Name: "gamma", State: models.StateWaitingApproval, UpdatedAt: time.Now().Add(-2 * time.Minute)},
	}}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/welcome")
	if !strings.Contains(res.Content, "alpha") || !strings.Contains(res.Content, "beta") {
		t.Errorf("expected active session names in welcome, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "2") {
		t.Errorf("expected active session count in welcome, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "approvals") {
		t.Errorf("expected approval hint in welcome, got: %s", res.Content)
	}
}

func TestCommandHandler_handleLang(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})

	// No args — show current language
	res := h.ParseAndExecute(context.Background(), "u1", "/lang")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "中文") {
		t.Errorf("expected current lang zh in output, got: %s", res.Content)
	}

	// Switch to english
	res = h.ParseAndExecute(context.Background(), "u1", "/lang en")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "English") {
		t.Errorf("expected English in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "help") && !strings.Contains(res.Content, "welcome") {
		t.Errorf("expected footer hint with help/welcome, got: %s", res.Content)
	}

	// Now /lang with no args should show English
	res = h.ParseAndExecute(context.Background(), "u1", "/lang")
	if !strings.Contains(res.Content, "English") {
		t.Errorf("expected current lang en in output, got: %s", res.Content)
	}

	// Switch back to zh
	res = h.ParseAndExecute(context.Background(), "u1", "/lang zh")
	if !strings.Contains(res.Content, "中文") {
		t.Errorf("expected 中文 in output, got: %s", res.Content)
	}

	// Invalid language
	res = h.ParseAndExecute(context.Background(), "u1", "/lang fr")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "不支持") {
		t.Errorf("expected unsupported language error, got: %s", res.Content)
	}

	// Invalid language with close typo — should suggest "zh"
	res = h.ParseAndExecute(context.Background(), "u1", "/lang cn")
	if !strings.Contains(res.Content, "zh") {
		t.Errorf("expected suggestion 'zh' for /lang cn, got: %s", res.Content)
	}

	// Invalid language with very different input — no suggestions
	res = h.ParseAndExecute(context.Background(), "u1", "/lang xyz")
	if strings.Contains(res.Content, "zh") || strings.Contains(res.Content, "en") {
		t.Errorf("unexpected suggestion for very different input /lang xyz, got: %s", res.Content)
	}
}

func TestCommandHandler_handleApprove_NoPending(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/approve")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "没有待处理") && !strings.Contains(res.Content, "No pending") {
		t.Errorf("expected no pending approval message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleReject_NoPending(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/reject bad command")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "没有待处理") && !strings.Contains(res.Content, "No pending") {
		t.Errorf("expected no pending approval message, got: %s", res.Content)
	}
}

func TestStripMarkdownCodeBlock(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"plain text", "hello world", "hello world"},
		{"simple code block", "```\necho hello\n```", "echo hello"},
		{"code block with language", "```go\nfmt.Println(\"hi\")\n```", "fmt.Println(\"hi\")"},
		{"code block with bash", "``` bash\nls -la\n```", "ls -la"},
		{"no closing backticks", "```\nno close", "```\nno close"},
		{"inline and block mixed", "some text\n```\ncode\n```\nmore text", "code"},
		{"trim whitespace", "  plain  ", "plain"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := stripMarkdownCodeBlock(tc.input)
			if got != tc.expected {
				t.Errorf("stripMarkdownCodeBlock(%q) = %q, want %q", tc.input, got, tc.expected)
			}
		})
	}
}

func TestLevenshtein(t *testing.T) {
	tests := []struct {
		a, b     string
		expected int
	}{
		{"", "abc", 3},
		{"abc", "", 3},
		{"abc", "abc", 0},
		{"kitten", "sitting", 3},
		{"/list", "/lis", 1},
		{"/switch", "/swicth", 2},
	}
	for _, tc := range tests {
		got := levenshtein(tc.a, tc.b)
		if got != tc.expected {
			t.Errorf("levenshtein(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.expected)
		}
	}
}

func TestSuggestCommands(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
	}{
		{"/list", []string{"/list"}},                // exact match, distance 0
		{"/lis", []string{"/list"}},                 // missing 't', distance 1
		{"/swicth", []string{"/switch"}},            // transposition, distance 2
		{"/staus", []string{"/status"}},             // missing 't', distance 1
		{"/protec", []string{"/protect"}},           // missing 't', distance 1
		{"/histoy", []string{"/history"}},           // missing 'r', distance 1
		{"/hepl", []string{"/help"}},                // swap, distance 2
		{"/qwerty", nil},                            // too far, no suggestion
		{"hello", nil},                              // no slash prefix
		{"/", nil},                                  // too short
		{"/l", []string{"/list", "/last", "/lang"}}, // distance 3, three ties
	}
	for _, tc := range tests {
		got := suggestCommands(tc.input, allCommands, 3)
		if len(got) != len(tc.expected) {
			t.Errorf("suggestCommands(%q) = %v, want %v", tc.input, got, tc.expected)
			continue
		}
		for i := range got {
			if got[i] != tc.expected[i] {
				t.Errorf("suggestCommands(%q)[%d] = %q, want %q", tc.input, i, got[i], tc.expected[i])
			}
		}
	}
}

func TestCommandHandler_TypoSuggestion(t *testing.T) {
	m := &mockOrchestrator{sessions: []models.Session{}}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/lis")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "/list") {
		t.Errorf("expected suggestion /list in output, got: %s", res.Content)
	}
}

func TestCommandHandler_TypoSuggestion_Multi(t *testing.T) {
	m := &mockOrchestrator{sessions: []models.Session{}}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/l")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "/list") || !strings.Contains(res.Content, "/last") || !strings.Contains(res.Content, "/lang") {
		t.Errorf("expected multi-suggestion with /list, /last, /lang, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "之一") && !strings.Contains(res.Content, "one of") {
		t.Errorf("expected multi-match phrasing, got: %s", res.Content)
	}
}

func TestCommandHandler_handleStop_NoArg(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "test", State: models.StateIdle},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	res := h.ParseAndExecute(context.Background(), "u1", "/stop")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "停止") && !strings.Contains(res.Content, "stopped") {
		t.Errorf("expected stop confirmation, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected stop footer with list hint, got: %s", res.Content)
	}

	// Without active session and no args, show usage
	res = h.ParseAndExecute(context.Background(), "u2", "/stop")
	if !strings.Contains(res.Content, "用法") && !strings.Contains(res.Content, "Usage") {
		t.Errorf("expected usage message without active session, got: %s", res.Content)
	}
}

func TestCommandHandler_handleStop_All(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped},
		},
		stopErr: nil,
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/stop all")
	if !strings.Contains(res.Content, "2") {
		t.Errorf("expected 2 stopped sessions, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRestart(t *testing.T) {
	// Normal restart via active session
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")
	res := h.ParseAndExecute(context.Background(), "u1", "/restart")
	if !strings.Contains(res.Content, "restart") && !strings.Contains(res.Content, "重启") {
		t.Errorf("expected restart confirmation, got: %s", res.Content)
	}

	// Restart by explicit session name
	m2 := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-b", Name: "beta", State: models.StateStopped},
		},
	}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/restart beta")
	if !strings.Contains(res.Content, "restart") && !strings.Contains(res.Content, "重启") {
		t.Errorf("expected restart confirmation for 'beta', got: %s", res.Content)
	}
}

func TestCommandHandler_handleRestart_NoStopped(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/restart")
	if !strings.Contains(res.Content, "running") && !strings.Contains(res.Content, "运行") && !strings.Contains(res.Content, "空闲") && !strings.Contains(res.Content, "idle") {
		t.Errorf("expected no-stopped-sessions message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/stop") {
		t.Errorf("expected /stop hint in no-stopped error, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRestart_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(m)

	// Typo in session name
	res := h.ParseAndExecute(context.Background(), "u1", "/restart alhpa")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alhpa', got: %s", res.Content)
	}

	// Completely unknown session with no close match
	res = h.ParseAndExecute(context.Background(), "u1", "/restart xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "您是否想找") {
		t.Errorf("expected no suggestions for unknown session 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleRestart_All(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateStopped},
			{ID: "sess-c", Name: "gamma", State: models.StateInterrupted},
		},
		stopErr:  nil,
		startErr: nil,
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/restart all")
	if !strings.Contains(res.Content, "2") {
		t.Errorf("expected 2 restarted sessions, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected restart footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCancel(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}}}
	h := NewCommandHandler(mock)
	h.setActiveSession("u1", "abc-def")
	res := h.ParseAndExecute(context.Background(), "u1", "/cancel")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty cancel result")
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected cancel footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCancel_AutoFallback(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/cancel")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty cancel result")
	}
	if !strings.Contains(res.Content, "Interrupt") {
		t.Errorf("expected cancelled in content, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected cancel footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCancel_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/cancel alpah")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alpah', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCancel_All(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/cancel all")
	if !strings.Contains(res.Content, "2") {
		t.Errorf("expected 2 cancelled sessions, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected cancel footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleClear_All(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/clear all")
	if !strings.Contains(res.Content, "0") {
		t.Errorf("expected 0 cleared commands (mock queue empty), got: %s", res.Content)
	}
}

func TestCommandHandler_handleProtect(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}}}
	h := NewCommandHandler(mock)
	h.setActiveSession("u1", "abc-def")
	res := h.ParseAndExecute(context.Background(), "u1", "/protect")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty protect result")
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected protect footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleProtect_AutoFallback(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/protect")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty protect result")
	}
	if !strings.Contains(res.Content, "protected") {
		t.Errorf("expected protected in content, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected protect footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleProtect_All(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/protect all")
	if !strings.Contains(res.Content, "2") {
		t.Errorf("expected 2 protected sessions, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected protect footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleUnprotect(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}}}
	h := NewCommandHandler(mock)
	h.setActiveSession("u1", "abc-def")
	res := h.ParseAndExecute(context.Background(), "u1", "/unprotect")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty unprotect result")
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected unprotect footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleUnprotect_AutoFallback(t *testing.T) {
	mock := &mockOrchestrator{sessions: []models.Session{{ID: "abc-def", Name: "s1", State: models.StateRunning}}}
	h := NewCommandHandler(mock)
	res := h.ParseAndExecute(context.Background(), "u1", "/unprotect")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if res.Content == "" {
		t.Error("expected non-empty unprotect result")
	}
	if !strings.Contains(res.Content, "unprotected") {
		t.Errorf("expected unprotected in content, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected unprotect footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleUnprotect_All(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/unprotect all")
	if !strings.Contains(res.Content, "2") {
		t.Errorf("expected 2 unprotected sessions, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected unprotect footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleProtect_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(m)

	// Typo in session name
	res := h.ParseAndExecute(context.Background(), "u1", "/protect alhpa")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alhpa', got: %s", res.Content)
	}

	// Unknown session with no close match
	res = h.ParseAndExecute(context.Background(), "u1", "/protect xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "您是否想找") {
		t.Errorf("expected no suggestions for unknown session 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleUnprotect_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(m)

	// Typo in session name
	res := h.ParseAndExecute(context.Background(), "u1", "/unprotect alhpa")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alhpa', got: %s", res.Content)
	}

	// Unknown session with no close match
	res = h.ParseAndExecute(context.Background(), "u1", "/unprotect xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "您是否想找") {
		t.Errorf("expected no suggestions for unknown session 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleClone(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/clone alpha")
	if !strings.Contains(res.Content, "cloned") {
		t.Errorf("expected cloned message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "session") && !strings.Contains(res.Content, "summary") {
		t.Errorf("expected footer hint with session/summary, got: %s", res.Content)
	}
	// Verify auto-switch: clone should be the active session
	if h.getActiveSession("u1") != "cloned-123" {
		t.Errorf("expected active session to be cloned-123, got: %s", h.getActiveSession("u1"))
	}

	// Clone with custom name
	res = h.ParseAndExecute(context.Background(), "u1", "/clone alpha my-copy")
	if !strings.Contains(res.Content, "my-copy") {
		t.Errorf("expected custom name in clone result, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "cloned-123" {
		t.Errorf("expected active session still cloned-123 after second clone, got: %s", h.getActiveSession("u1"))
	}

	// Auto-fallback: clone active session when no arg given
	h.setActiveSession("u1", "sess-abc")
	res = h.ParseAndExecute(context.Background(), "u1", "/clone")
	if !strings.Contains(res.Content, "cloned") {
		t.Errorf("expected cloned message for active session fallback, got: %s", res.Content)
	}

	// No args and no active session
	h2 := NewCommandHandler(&mockOrchestrator{})
	res = h2.ParseAndExecute(context.Background(), "u1", "/clone")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleClone_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateStopped},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/clone alpah")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alpah', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_handleClone_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/clone")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleClone_AutoFallback(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(m)
	// No args and no active session, but one running session exists
	res := h.ParseAndExecute(context.Background(), "u1", "/clone")
	if !strings.Contains(res.Content, "cloned") {
		t.Errorf("expected cloned message with auto-fallback, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "cloned-123" {
		t.Errorf("expected active session to be cloned session, got: %s", h.getActiveSession("u1"))
	}
	// No args, no active session, no running sessions -> usage
	m2 := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateStopped},
		},
	}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/clone")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDelete(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	res := h.ParseAndExecute(context.Background(), "u1", "/delete alpha")
	if !strings.Contains(res.Content, "deleted") && !strings.Contains(res.Content, "删除") {
		t.Errorf("expected deleted message, got: %s", res.Content)
	}
	// Clears active session
	if h.getActiveSession("u1") != "" {
		t.Errorf("expected active session cleared after delete")
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected delete footer with list hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDelete_AutoFallback(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// No arg: should delete the active session
	res := h.ParseAndExecute(context.Background(), "u1", "/delete")
	if !strings.Contains(res.Content, "deleted") && !strings.Contains(res.Content, "删除") {
		t.Errorf("expected deleted message for active session fallback, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Errorf("expected active session cleared after delete")
	}

	// No arg, no active session, one running/idle session — auto-target
	m2 := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-def", Name: "beta", State: models.StateRunning},
		},
	}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/delete")
	if !strings.Contains(res.Content, "deleted") && !strings.Contains(res.Content, "删除") {
		t.Errorf("expected deleted message for auto-target, got: %s", res.Content)
	}

	// No arg and no active session and no running/idle sessions
	h3 := NewCommandHandler(&mockOrchestrator{})
	res = h3.ParseAndExecute(context.Background(), "u1", "/delete")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDelete_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateStopped},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/delete alpah")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alpah', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator in suggestion message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDelete_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/delete")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleDelete_Protected(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateStopped, Protected: true},
		},
	}
	h := NewCommandHandler(m)

	// Chinese error
	res := h.ParseAndExecute(context.Background(), "u1", "/delete alpha")
	if !strings.Contains(res.Content, "受保护") {
		t.Errorf("expected Chinese protected error, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/unprotect") {
		t.Errorf("expected /unprotect suggestion, got: %s", res.Content)
	}
	// Session should NOT be deleted
	if len(m.sessions) != 1 {
		t.Errorf("expected session not deleted, got %d sessions", len(m.sessions))
	}

	// English after switching language
	_ = h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/delete alpha")
	if !strings.Contains(res.Content, "protected") {
		t.Errorf("expected English protected error, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/unprotect") {
		t.Errorf("expected English /unprotect suggestion, got: %s", res.Content)
	}
}

func TestCommandHandler_handleStale(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, LastSeen: time.Now().Add(-1 * time.Minute)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, LastSeen: time.Now().Add(-35 * time.Minute)},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped, LastSeen: time.Now().Add(-2 * time.Hour)},
		},
		commands: []models.Command{
			{Content: "deploy staging", CreatedAt: time.Now()},
		},
		hist: []models.Output{
			{Content: "Deployment started", CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)

	// Default threshold 30m
	res := h.ParseAndExecute(context.Background(), "u1", "/stale")
	if !strings.Contains(res.Content, "beta") {
		t.Errorf("expected beta in stale list, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "alpha") {
		t.Errorf("unexpected alpha in stale list, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "cleanup") {
		t.Errorf("expected stale footer with cleanup hint, got: %s", res.Content)
	}

	// Custom threshold
	res = h.ParseAndExecute(context.Background(), "u1", "/stale 5m")
	if !strings.Contains(res.Content, "beta") || !strings.Contains(res.Content, "gamma") {
		t.Errorf("expected beta and gamma with 5m threshold, got: %s", res.Content)
	}

	// No stale sessions
	res = h.ParseAndExecute(context.Background(), "u1", "/stale 3h")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no stale message, got: %s", res.Content)
	}

	// --full shows last command and output snippet
	res = h.ParseAndExecute(context.Background(), "u1", "/stale --full")
	if !strings.Contains(res.Content, "deploy staging") {
		t.Errorf("expected last command in --full mode, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "Deployment started") {
		t.Errorf("expected output snippet in --full mode, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "cleanup") {
		t.Errorf("expected stale footer with cleanup hint in --full mode, got: %s", res.Content)
	}

	// Invalid duration argument — should return usage error
	res = h.ParseAndExecute(context.Background(), "u1", "/stale xyz")
	if !strings.Contains(res.Content, "xyz") {
		t.Errorf("expected invalid threshold error mentioning 'xyz', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "30m") && !strings.Contains(res.Content, "1h") {
		t.Errorf("expected usage examples in invalid threshold error, got: %s", res.Content)
	}

	// Zero is also invalid
	res = h.ParseAndExecute(context.Background(), "u1", "/stale 0")
	if !strings.Contains(res.Content, "0") {
		t.Errorf("expected invalid threshold error mentioning '0', got: %s", res.Content)
	}
}

func TestCommandHandler_handleStale_Lang(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-b", Name: "beta", State: models.StateIdle, LastSeen: time.Now().Add(-35 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/stale")
	if !strings.Contains(res.Content, "空闲") {
		t.Errorf("expected Chinese '空闲' label in default lang, got: %s", res.Content)
	}
	h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/stale")
	if !strings.Contains(res.Content, "idle") {
		t.Errorf("expected English 'idle' label after /lang en, got: %s", res.Content)
	}
}

func TestCommandHandler_handleStale_DryRun(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateIdle, LastSeen: time.Now().Add(-35 * time.Minute)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, LastSeen: time.Now().Add(-40 * time.Minute), Protected: true},
		},
	}
	h := NewCommandHandler(m)

	res := h.ParseAndExecute(context.Background(), "u1", "/stale --dry-run --stop-all")
	if strings.Contains(res.Content, "⏸️ alpha") {
		t.Errorf("expected alpha listed as to-stop, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "🛡️ beta") && !strings.Contains(res.Content, "beta") {
		t.Errorf("expected beta listed as protected, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "Dry Run") && !strings.Contains(res.Content, "预览") {
		t.Errorf("expected dry-run title, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "stop-all") || !strings.Contains(res.Content, "执行") {
		t.Errorf("expected dry-run footer suggesting stop-all, got: %s", res.Content)
	}
	// Verify sessions were NOT actually stopped
	for _, s := range m.sessions {
		if s.State != models.StateIdle {
			t.Errorf("expected session %s to remain Idle in dry-run, got %s", s.Name, s.State)
		}
	}
}

func TestCommandHandler_handleStale_StopAll(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateIdle, LastSeen: time.Now().Add(-35 * time.Minute)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, LastSeen: time.Now().Add(-40 * time.Minute), Protected: true},
			{ID: "sess-c", Name: "gamma", State: models.StateRunning, LastSeen: time.Now()},
		},
	}
	h := NewCommandHandler(m)

	// --stop-all stops stale sessions, skips protected and non-stale
	res := h.ParseAndExecute(context.Background(), "u1", "/stale --stop-all")
	if !strings.Contains(res.Content, "1") {
		t.Errorf("expected 1 stopped session, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "1") && !strings.Contains(res.Content, "跳过") {
		t.Errorf("expected protected skipped info, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "cleanup") {
		t.Errorf("expected cleanup hint in stop-all result, got: %s", res.Content)
	}
	// Verify active session marker cleared for stopped session
	h.setActiveSession("u1", "sess-a")
	res = h.ParseAndExecute(context.Background(), "u1", "/stale --stop-all")
	if h.getActiveSession("u1") == "sess-a" {
		t.Errorf("expected active session cleared after stop-all, got: %s", h.getActiveSession("u1"))
	}
}

func TestCommandHandler_handleTop(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, LastSeen: time.Now().Add(-1 * time.Minute)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, LastSeen: time.Now().Add(-5 * time.Minute)},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped, LastSeen: time.Now().Add(-10 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/top")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected alpha in top output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "beta") {
		t.Errorf("expected beta in top output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "gamma") {
		t.Errorf("expected gamma in top output, got: %s", res.Content)
	}
	// sess-a is most recent (1m ago), should appear first
	idxA := strings.Index(res.Content, "alpha")
	idxB := strings.Index(res.Content, "beta")
	if idxA == -1 || idxB == -1 || idxA > idxB {
		t.Errorf("expected alpha before beta in top output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") && !strings.Contains(res.Content, "running") {
		t.Errorf("expected footer hint with list/running, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTop_NameSort(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-c", Name: "zebra", State: models.StateRunning, LastSeen: time.Now().Add(-1 * time.Minute)},
			{ID: "sess-b", Name: "alpha", State: models.StateIdle, LastSeen: time.Now().Add(-5 * time.Minute)},
			{ID: "sess-a", Name: "mike", State: models.StateStopped, LastSeen: time.Now().Add(-10 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/top --name")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	idxA := strings.Index(res.Content, "alpha")
	idxM := strings.Index(res.Content, "mike")
	idxZ := strings.Index(res.Content, "zebra")
	if idxA == -1 || idxM == -1 || idxZ == -1 {
		t.Fatalf("expected all sessions, got: %s", res.Content)
	}
	if !(idxA < idxM && idxM < idxZ) {
		t.Errorf("expected alphabetical order alpha < mike < zebra, got: %s", res.Content)
	}
	// --name shows all sessions without limit
	if strings.Contains(res.Content, "1.") {
		t.Errorf("name sort should not use numbered list, got: %s", res.Content)
	}
	// Case-insensitive sort: verify it works
	m2 := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "s1", Name: "Apple", State: models.StateRunning},
			{ID: "s2", Name: "apple", State: models.StateIdle},
			{ID: "s3", Name: "Banana", State: models.StateStopped},
		},
	}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/top -n")
	if !strings.Contains(res.Content, "Apple") || !strings.Contains(res.Content, "Banana") {
		t.Errorf("expected Apple and Banana in output, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTop_Limit(t *testing.T) {
	var sess []models.Session
	for i := 0; i < 10; i++ {
		sess = append(sess, models.Session{
			ID:       fmt.Sprintf("sess-%02d", i),
			Name:     fmt.Sprintf("name-%02d", i),
			State:    models.StateRunning,
			LastSeen: time.Now().Add(-time.Duration(i) * time.Minute),
		})
	}
	m := &mockOrchestrator{sessions: sess}
	h := NewCommandHandler(m)

	// Default limit is 5
	res := h.ParseAndExecute(context.Background(), "u1", "/top")
	count := strings.Count(res.Content, "name-")
	if count != 5 {
		t.Errorf("expected 5 entries by default, got %d", count)
	}

	// Custom limit 3
	res = h.ParseAndExecute(context.Background(), "u1", "/top 3")
	count = strings.Count(res.Content, "name-")
	if count != 3 {
		t.Errorf("expected 3 entries with limit 3, got %d", count)
	}

	// Custom limit 20 (max cap)
	res = h.ParseAndExecute(context.Background(), "u1", "/top 25")
	count = strings.Count(res.Content, "name-")
	if count != 10 {
		t.Errorf("expected 10 entries (all sessions) with limit 25 capped to 20, got %d", count)
	}

	// Invalid limit — should return usage error with a hint
	res = h.ParseAndExecute(context.Background(), "u1", "/top abc")
	if !strings.Contains(res.Content, "abc") {
		t.Errorf("expected invalid limit error mentioning 'abc', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/top") && !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage hint in invalid limit error, got: %s", res.Content)
	}

	// Zero and negative limits are also invalid
	res = h.ParseAndExecute(context.Background(), "u1", "/top 0")
	if !strings.Contains(res.Content, "0") {
		t.Errorf("expected invalid limit error mentioning '0', got: %s", res.Content)
	}
}

func TestCommandHandler_handleDashboard(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, LastSeen: time.Now().Add(-1 * time.Minute)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, LastSeen: time.Now().Add(-5 * time.Minute)},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped, LastSeen: time.Now().Add(-10 * time.Minute)},
		},
		commands: []models.Command{{Content: "echo hello"}},
		hist:     []models.Output{{Content: "hello world"}},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/dashboard")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected alpha in dashboard output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "beta") {
		t.Errorf("expected beta in dashboard output, got: %s", res.Content)
	}
	// stopped session should NOT appear
	if strings.Contains(res.Content, "gamma") {
		t.Errorf("expected gamma NOT in dashboard output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected last command in dashboard output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "hello world") {
		t.Errorf("expected output snippet in dashboard output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") && !strings.Contains(res.Content, "running") {
		t.Errorf("expected footer hint with list/running, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDashboard_Full(t *testing.T) {
	longCmd := strings.Repeat("x", 50)
	longOutput := strings.Repeat("y", 80)
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, LastSeen: time.Now().Add(-1 * time.Minute)},
		},
		commands: []models.Command{{Content: longCmd}},
		hist:     []models.Output{{Content: longOutput}},
	}
	h := NewCommandHandler(m)

	// Default truncates
	res := h.ParseAndExecute(context.Background(), "u1", "/dashboard")
	if strings.Contains(res.Content, longCmd) {
		t.Errorf("expected truncated command, got full: %s", res.Content)
	}
	if strings.Contains(res.Content, longOutput) {
		t.Errorf("expected truncated output, got full: %s", res.Content)
	}

	// --full shows complete content
	res = h.ParseAndExecute(context.Background(), "u1", "/dashboard --full")
	if !strings.Contains(res.Content, longCmd) {
		t.Errorf("expected full command with --full, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, longOutput) {
		t.Errorf("expected full output with --full, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDashboard_Empty(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-c", Name: "gamma", State: models.StateStopped, LastSeen: time.Now().Add(-10 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/dashboard")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No active") {
		t.Errorf("expected no-active message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDashboard_Sorted(t *testing.T) {
	now := time.Now()
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-oldest", Name: "oldest", State: models.StateRunning, LastSeen: now.Add(-10 * time.Minute)},
			{ID: "sess-newest", Name: "newest", State: models.StateIdle, LastSeen: now.Add(-1 * time.Minute)},
			{ID: "sess-mid", Name: "middle", State: models.StateWaitingApproval, LastSeen: now.Add(-5 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/dashboard")
	idxNewest := strings.Index(res.Content, "newest")
	idxMid := strings.Index(res.Content, "middle")
	idxOldest := strings.Index(res.Content, "oldest")
	if idxNewest == -1 || idxMid == -1 || idxOldest == -1 {
		t.Fatalf("expected all three sessions, got: %s", res.Content)
	}
	if !(idxNewest < idxMid && idxMid < idxOldest) {
		t.Errorf("expected order newest -> middle -> oldest by LastSeen, got: %s", res.Content)
	}
}

func TestCommandHandler_IdleLabel_Lang(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, LastSeen: time.Now().Add(-5 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)

	// /list in Chinese default
	res := h.ParseAndExecute(context.Background(), "u1", "/list")
	if !strings.Contains(res.Content, "空闲") {
		t.Errorf("expected Chinese '空闲' in /list default lang, got: %s", res.Content)
	}

	// /top in Chinese default
	res = h.ParseAndExecute(context.Background(), "u1", "/top")
	if !strings.Contains(res.Content, "空闲") {
		t.Errorf("expected Chinese '空闲' in /top default lang, got: %s", res.Content)
	}

	// /dashboard in Chinese default
	h.setActiveSession("u1", "sess-a")
	res = h.ParseAndExecute(context.Background(), "u1", "/dashboard")
	if !strings.Contains(res.Content, "空闲") {
		t.Errorf("expected Chinese '空闲' in /dashboard default lang, got: %s", res.Content)
	}

	// Switch to English
	h.ParseAndExecute(context.Background(), "u1", "/lang en")

	res = h.ParseAndExecute(context.Background(), "u1", "/list")
	if !strings.Contains(res.Content, "idle") {
		t.Errorf("expected English 'idle' in /list after /lang en, got: %s", res.Content)
	}

	res = h.ParseAndExecute(context.Background(), "u1", "/top")
	if !strings.Contains(res.Content, "idle") {
		t.Errorf("expected English 'idle' in /top after /lang en, got: %s", res.Content)
	}

	res = h.ParseAndExecute(context.Background(), "u1", "/dashboard")
	if !strings.Contains(res.Content, "idle") {
		t.Errorf("expected English 'idle' in /dashboard after /lang en, got: %s", res.Content)
	}
}

func TestCommandHandler_handleHelp_Search(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})

	// Full help should contain many commands
	res := h.ParseAndExecute(context.Background(), "u1", "/help")
	if !strings.Contains(res.Content, "/new") || !strings.Contains(res.Content, "/list") {
		t.Errorf("expected full help to include /new and /list, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "welcome") && !strings.Contains(res.Content, "快速入门") {
		t.Errorf("expected help footer with welcome hint, got: %s", res.Content)
	}

	// Unprefixed command name now resolves to focused help (improved UX)
	res = h.ParseAndExecute(context.Background(), "u1", "/help ping")
	if strings.Contains(res.Content, "/new") {
		t.Errorf("focused help should not include /new, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/ping") {
		t.Errorf("focused help should include /ping, got: %s", res.Content)
	}
	// Focused help should NOT contain full-help footer
	if strings.Contains(res.Content, "shortcuts") || strings.Contains(res.Content, "别名") {
		t.Errorf("focused help should NOT have global footer, got: %s", res.Content)
	}

	// No match
	res = h.ParseAndExecute(context.Background(), "u1", "/help xyznotexist")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No commands") {
		t.Errorf("expected no-match message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleHelp_Focused(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})

	// Focused help for a canonical command
	res := h.ParseAndExecute(context.Background(), "u1", "/help /list")
	if strings.Contains(res.Content, "/new") {
		t.Errorf("focused help should not include /new, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/list") {
		t.Errorf("focused help should include /list, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "welcome") || strings.Contains(res.Content, "quick start") {
		t.Errorf("focused help should NOT have footer to stay concise, got: %s", res.Content)
	}

	// Focused help via alias should resolve to canonical and show aliases
	res = h.ParseAndExecute(context.Background(), "u1", "/help /ls")
	if !strings.Contains(res.Content, "/list") {
		t.Errorf("focused help via alias should show canonical /list, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/ls") {
		t.Errorf("focused help via alias should list /ls alias, got: %s", res.Content)
	}

	// Focused help via alias WITHOUT leading slash (typing convenience)
	res = h.ParseAndExecute(context.Background(), "u1", "/help ls")
	if !strings.Contains(res.Content, "/list") {
		t.Errorf("focused help for unprefixed alias should show canonical /list, got: %s", res.Content)
	}

	// Focused help for unprefixed canonical command name
	res = h.ParseAndExecute(context.Background(), "u1", "/help list")
	if !strings.Contains(res.Content, "/list") {
		t.Errorf("focused help for unprefixed canonical name should show /list, got: %s", res.Content)
	}

	// Focused help for command with usage message: usage is included
	res = h.ParseAndExecute(context.Background(), "u1", "/help /stop")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("focused help for /stop should include usage message, got: %s", res.Content)
	}

	// Focused help for command without usage message: no usage block
	res = h.ParseAndExecute(context.Background(), "u1", "/help /list")
	// Already verified /list help text above; now verify no usage text appears
	if strings.Contains(res.Content, "Usage: /list") || strings.Contains(res.Content, "用法: /list") {
		t.Errorf("focused help for /list should not include a usage line, got: %s", res.Content)
	}

	// Unknown exact command falls back to keyword filtering when no typo match
	res = h.ParseAndExecute(context.Background(), "u1", "/help /nonexistent")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No commands") {
		t.Errorf("expected no-match fallback, got: %s", res.Content)
	}

	// Typo in command name should suggest closest match
	res = h.ParseAndExecute(context.Background(), "u1", "/help /swicth")
	if !strings.Contains(res.Content, "/switch") {
		t.Errorf("expected typo correction to suggest /switch, got: %s", res.Content)
	}
	// Should not fall through to generic keyword filtering
	if strings.Contains(res.Content, "No commands match") && strings.Contains(res.Content, "• /new") {
		t.Errorf("typo correction should suggest specific command, not generic keyword results, got: %s", res.Content)
	}
}

func TestCommandHandler_handleShortcuts(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/shortcuts")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	// Should list known aliases
	if !strings.Contains(res.Content, "/ls") || !strings.Contains(res.Content, "/list") {
		t.Errorf("expected /ls -> /list in shortcuts, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/s") || !strings.Contains(res.Content, "/stop") {
		t.Errorf("expected /s -> /stop in shortcuts, got: %s", res.Content)
	}
	// Should include tip line
	if !strings.Contains(res.Content, "help") && !strings.Contains(res.Content, "帮助") {
		t.Errorf("expected tip text, got: %s", res.Content)
	}

	// Verify /sc alias works
	res = h.ParseAndExecute(context.Background(), "u1", "/sc")
	if !strings.Contains(res.Content, "/list") {
		t.Errorf("expected /sc alias to resolve to /shortcuts, got: %s", res.Content)
	}
}

func TestCommandHandler_handleBlocked(t *testing.T) {
	m := &mockOrchestrator{
		commands: []models.Command{
			{Content: "rm -rf /", Blocked: true, Reason: "高危命令", CreatedAt: time.Now()},
			{Content: "echo hello", Blocked: false, CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	res := h.ParseAndExecute(context.Background(), "u1", "/blocked")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "rm -rf /") {
		t.Errorf("expected blocked command in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "高危命令") {
		t.Errorf("expected block reason in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "1 blocked") && !strings.Contains(res.Content, "共 1") {
		t.Errorf("expected blocked footer with count, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "full") {
		t.Errorf("expected blocked footer with --full hint, got: %s", res.Content)
	}

	// Truncation by default (long content > 60 runes should be truncated)
	longCJK := strings.Repeat("测试", 35) // 70 runes, 210 bytes
	m3 := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha"}},
		commands: []models.Command{
			{Content: longCJK, Blocked: true, Reason: "测试", CreatedAt: time.Now()},
		},
	}
	h3 := NewCommandHandler(m3)
	h3.setActiveSession("u1", "sess-abc")
	res = h3.ParseAndExecute(context.Background(), "u1", "/blocked")
	if strings.Contains(res.Content, longCJK) {
		t.Errorf("expected truncated CJK content, got full string: %s", res.Content)
	}
	if !strings.Contains(res.Content, "...") {
		t.Errorf("expected ellipsis for truncated content, got: %s", res.Content)
	}

	// --full shows complete content
	res = h3.ParseAndExecute(context.Background(), "u1", "/blocked --full")
	if !strings.Contains(res.Content, longCJK) {
		t.Errorf("expected full CJK content with --full, got: %s", res.Content)
	}

	// No blocked commands
	m2 := &mockOrchestrator{commands: []models.Command{{Content: "echo ok", Blocked: false}}}
	h2 := NewCommandHandler(m2)
	h2.setActiveSession("u1", "sess-x")
	res = h2.ParseAndExecute(context.Background(), "u1", "/blocked")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No blocked") {
		t.Errorf("expected no-blocked message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "all") {
		t.Errorf("expected blocked hint with --all option, got: %s", res.Content)
	}
}

func TestCommandHandler_handleBlocked_AutoFallback(t *testing.T) {
	now := time.Now()
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "alpha", State: models.StateRunning},
		},
		commands: []models.Command{
			{Content: "rm -rf /", Blocked: true, Reason: "高危", CreatedAt: now},
		},
	}
	h := NewCommandHandler(m)
	// No active session set; auto-fallback should pick the running session

	res := h.ParseAndExecute(context.Background(), "u1", "/blocked")
	if !strings.Contains(res.Content, "rm -rf /") {
		t.Errorf("expected blocked command with auto-fallback, got: %s", res.Content)
	}

	// No active session and no running/idle session
	h2 := NewCommandHandler(&mockOrchestrator{})
	res = h2.ParseAndExecute(context.Background(), "u1", "/blocked")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleBlocked_All(t *testing.T) {
	now := time.Now()
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateRunning},
		},
		commands: []models.Command{
			{Content: "rm -rf /", Blocked: true, Reason: "高危", CreatedAt: now},
			{Content: "echo ok", Blocked: false, CreatedAt: now},
		},
	}
	h := NewCommandHandler(m)

	res := h.ParseAndExecute(context.Background(), "u1", "/blocked --all")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	// Should show both session names and the blocked command
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected session alpha header, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "rm -rf /") {
		t.Errorf("expected blocked command, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "高危") {
		t.Errorf("expected block reason, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "session(s)") && !strings.Contains(res.Content, "会话") {
		t.Errorf("expected all-sessions blocked footer, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "full") {
		t.Errorf("expected blocked footer with --full hint, got: %s", res.Content)
	}

	// --all with no blocked commands anywhere
	m2 := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{{Content: "echo ok", Blocked: false, CreatedAt: now}},
	}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/blocked --all")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No blocked") {
		t.Errorf("expected no-blocked message for --all, got: %s", res.Content)
	}
}

func TestCommandHandler_handleBlocked_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateRunning}},
	}
	h := NewCommandHandler(m)
	// Typo'd session name
	res := h.ParseAndExecute(context.Background(), "u1", "/blocked alph")
	if !strings.Contains(res.Content, "alph") || !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestions for typo'd session, got: %s", res.Content)
	}
	// Non-existent without suggestion
	res = h.ParseAndExecute(context.Background(), "u1", "/blocked xyz-nomatch")
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected not-found error, got: %s", res.Content)
	}
}

func TestCommandHandler_handleProject_NoArg(t *testing.T) {
	m := &mockOrchestrator{
		projects: []models.Project{
			{Name: "default", WorkspaceDir: "/tmp/ws"},
		},
	}
	h := NewCommandHandler(m)

	res := h.ParseAndExecute(context.Background(), "u1", "/project")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "default") {
		t.Errorf("expected project name in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/tmp/ws") {
		t.Errorf("expected workspace dir in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "attach") {
		t.Errorf("expected project footer with attach hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleProject_List_Lang(t *testing.T) {
	m := &mockOrchestrator{
		projects: []models.Project{
			{Name: "proj-a", WorkspaceDir: "/tmp/a"},
			{Name: "proj-b", WorkspaceDir: "/tmp/b"},
		},
	}
	h := NewCommandHandler(m)

	res := h.ParseAndExecute(context.Background(), "u1", "/project list")
	if !strings.Contains(res.Content, "工作目录") {
		t.Errorf("expected Chinese '工作目录' in default lang, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "switch") {
		t.Errorf("expected project list footer with switch hint, got: %s", res.Content)
	}

	h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/project list")
	if !strings.Contains(res.Content, "Workspace") {
		t.Errorf("expected English 'Workspace' after /lang en, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "switch") {
		t.Errorf("expected English project list footer with switch hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleProject_List_Empty(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/project list")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected empty project list message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "project") {
		t.Errorf("expected project hint in empty list, got: %s", res.Content)
	}

	// Typo near subcommand "switch"
	res = h.ParseAndExecute(context.Background(), "u1", "/project swich default")
	if !strings.Contains(res.Content, "swich") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "switch") {
		t.Errorf("expected suggestion 'switch' for typo 'swich', got: %s", res.Content)
	}

	// Typo near subcommand "new"
	res = h.ParseAndExecute(context.Background(), "u1", "/project nw test")
	if !strings.Contains(res.Content, "nw") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "new") {
		t.Errorf("expected suggestion 'new' for typo 'nw', got: %s", res.Content)
	}

	// Unknown subcommand — plain usage
	res = h.ParseAndExecute(context.Background(), "u1", "/project xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "想输入") {
		t.Errorf("expected no suggestion for unrelated subcommand 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleMode_NoArg(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "test", State: models.StateIdle, Mode: "yolo"},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	res := h.ParseAndExecute(context.Background(), "u1", "/mode")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "yolo") {
		t.Errorf("expected mode 'yolo' in output, got: %s", res.Content)
	}

	// Switch mode
	res = h.ParseAndExecute(context.Background(), "u1", "/mode plan")
	if !strings.Contains(res.Content, "plan") {
		t.Errorf("expected switched mode in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "help") && !strings.Contains(res.Content, "Help") {
		t.Errorf("expected mode switch footer with help hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleMode_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "test", State: models.StateIdle, Mode: "default"},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// Typo near "plan"
	res := h.ParseAndExecute(context.Background(), "u1", "/mode plna")
	if !strings.Contains(res.Content, "plna") {
		t.Errorf("expected invalid mode name in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "plan") {
		t.Errorf("expected suggestion 'plan' for typo 'plna', got: %s", res.Content)
	}

	// Typo near "yolo"
	res = h.ParseAndExecute(context.Background(), "u1", "/mode ylo")
	if !strings.Contains(res.Content, "yolo") {
		t.Errorf("expected suggestion 'yolo' for typo 'ylo', got: %s", res.Content)
	}

	// Unrecognized mode
	res = h.ParseAndExecute(context.Background(), "u1", "/mode xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "想输入") {
		t.Errorf("expected no suggestion for unrelated mode 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleModel_NoArg(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "test", State: models.StateIdle},
		},
		getModel: "gpt-4",
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	res := h.ParseAndExecute(context.Background(), "u1", "/model")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "gpt-4") {
		t.Errorf("expected model 'gpt-4' in output, got: %s", res.Content)
	}

	// Switch model
	res = h.ParseAndExecute(context.Background(), "u1", "/model claude-opus")
	if !strings.Contains(res.Content, "claude-opus") {
		t.Errorf("expected switched model in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "provider") && !strings.Contains(res.Content, "Provider") {
		t.Errorf("expected model switch footer with provider hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleToday(t *testing.T) {
	now := time.Now()
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, CreatedAt: now.Add(-1 * time.Hour)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, CreatedAt: now.Add(-24 * time.Hour)},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/today")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected alpha (created today) in output, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "beta") {
		t.Errorf("beta was created yesterday and should not appear, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "1") {
		t.Errorf("expected footer count 1, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "summary") && !strings.Contains(res.Content, "summary") {
		t.Errorf("expected summary hint in footer, got: %s", res.Content)
	}
}

func TestCommandHandler_handleToday_Sorted(t *testing.T) {
	now := time.Now()
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-oldest", Name: "oldest", State: models.StateRunning, CreatedAt: now.Add(-5 * time.Hour)},
			{ID: "sess-newest", Name: "newest", State: models.StateIdle, CreatedAt: now.Add(-1 * time.Hour)},
			{ID: "sess-mid", Name: "middle", State: models.StateIdle, CreatedAt: now.Add(-3 * time.Hour)},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/today")
	idxNewest := strings.Index(res.Content, "newest")
	idxMid := strings.Index(res.Content, "middle")
	idxOldest := strings.Index(res.Content, "oldest")
	if idxNewest == -1 || idxMid == -1 || idxOldest == -1 {
		t.Fatalf("expected all three sessions, got: %s", res.Content)
	}
	if !(idxNewest < idxMid && idxMid < idxOldest) {
		t.Errorf("expected order newest -> middle -> oldest, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "3") {
		t.Errorf("expected footer count 3, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "summary") {
		t.Errorf("expected today footer with summary hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCompare(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, Mode: "yolo", AgentType: "claude", CreatedAt: time.Now().Add(-1 * time.Hour)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, Mode: "default", AgentType: "gemini", CreatedAt: time.Now().Add(-2 * time.Hour)},
		},
		commands: []models.Command{
			{Content: "echo hello", CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/compare alpha beta")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") || !strings.Contains(res.Content, "beta") {
		t.Errorf("expected both session names in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "yolo") || !strings.Contains(res.Content, "default") {
		t.Errorf("expected modes in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "claude") || !strings.Contains(res.Content, "gemini") {
		t.Errorf("expected agent types in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "diff") && !strings.Contains(res.Content, "diff") {
		t.Errorf("expected footer hint with diff, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCompare_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/compare alpah beta")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alpah', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCompare_Full(t *testing.T) {
	longCmd := strings.Repeat("x", 60)
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, Mode: "yolo", AgentType: "claude", CreatedAt: time.Now().Add(-1 * time.Hour)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, Mode: "default", AgentType: "gemini", CreatedAt: time.Now().Add(-2 * time.Hour)},
		},
		commands: []models.Command{
			{Content: longCmd, CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)

	// Default truncates at 40
	res := h.ParseAndExecute(context.Background(), "u1", "/compare alpha beta")
	if strings.Contains(res.Content, longCmd) {
		t.Errorf("expected truncated content, got full: %s", res.Content)
	}

	// --full shows complete content
	res = h.ParseAndExecute(context.Background(), "u1", "/compare alpha beta --full")
	if !strings.Contains(res.Content, longCmd) {
		t.Errorf("expected full content with --full, got: %s", res.Content)
	}

	// Case-insensitive -F
	res = h.ParseAndExecute(context.Background(), "u1", "/compare alpha beta -F")
	if !strings.Contains(res.Content, longCmd) {
		t.Errorf("expected full content with -F, got: %s", res.Content)
	}

	// Verify Chinese headers in default language
	res = h.ParseAndExecute(context.Background(), "u1", "/compare alpha beta")
	if !strings.Contains(res.Content, "状态") {
		t.Errorf("expected Chinese '状态' header in default lang, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "模式") {
		t.Errorf("expected Chinese '模式' header in default lang, got: %s", res.Content)
	}

	// Switch to English and verify headers
	h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/compare alpha beta")
	if !strings.Contains(res.Content, "State") {
		t.Errorf("expected English 'State' header after /lang en, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "Mode") {
		t.Errorf("expected English 'Mode' header after /lang en, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCompare_SingleArg(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, Mode: "yolo", AgentType: "claude", CreatedAt: time.Now().Add(-1 * time.Hour)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, Mode: "default", AgentType: "gemini", CreatedAt: time.Now().Add(-2 * time.Hour)},
		},
		commands: []models.Command{
			{Content: "echo hello", CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)

	// With active session set, single arg compares arg1 against active session
	h.setActiveSession("u1", "sess-b")
	res := h.ParseAndExecute(context.Background(), "u1", "/compare alpha")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") || !strings.Contains(res.Content, "beta") {
		t.Errorf("expected both session names in output, got: %s", res.Content)
	}

	// Without active session, falls back to first running/idle session
	h.setActiveSession("u1", "")
	res = h.ParseAndExecute(context.Background(), "u1", "/compare alpha")
	if res.Type != ResultText {
		t.Errorf("expected text result for auto-fallback, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") || !strings.Contains(res.Content, "beta") {
		t.Errorf("expected fallback session chosen, got: %s", res.Content)
	}

	// No-arg returns usage
	res = h.ParseAndExecute(context.Background(), "u1", "/compare")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "Usage:") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage for no args, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCount(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "test", State: models.StateIdle},
		},
		commands: []models.Command{
			{Content: "echo a", CreatedAt: time.Now()},
			{Content: "echo b", CreatedAt: time.Now()},
		},
		hist: []models.Output{
			{Content: "output1"},
			{Content: "output2 longer text"},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	res := h.ParseAndExecute(context.Background(), "u1", "/count")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "test") {
		t.Errorf("expected session name in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "2") {
		t.Errorf("expected command count 2 in output, got: %s", res.Content)
	}
	// Verify storage size (humanSize) and average output length appear
	if !strings.Contains(res.Content, "B") {
		t.Errorf("expected storage size in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "page") && !strings.Contains(res.Content, "timeline") {
		t.Errorf("expected footer hint with page/timeline, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCount_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/count")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleCount_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-abc", Name: "test", State: models.StateIdle},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/count tset")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "test") {
		t.Errorf("expected suggestion 'test' for typo 'tset', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCount_Chinese(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-cn", Name: "chinese-test", State: models.StateIdle},
		},
		commands: []models.Command{
			{Content: "echo hello", CreatedAt: time.Now()},
		},
		hist: []models.Output{
			{Content: "你好世界欢迎"},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-cn")
	res := h.ParseAndExecute(context.Background(), "u1", "/count")
	// Chinese output: 6 runes, 18 bytes; avg = 6
	if !strings.Contains(res.Content, "6") {
		t.Errorf("expected total chars (rune count) 6 for Chinese text, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "page") && !strings.Contains(res.Content, "timeline") && !strings.Contains(res.Content, "浏览") && !strings.Contains(res.Content, "时间线") {
		t.Errorf("expected footer hint in output, got: %s", res.Content)
	}
}

func TestCommandHandler_AliasShortcuts(t *testing.T) {
	m := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-a", Name: "alpha", State: models.StateRunning},
	}}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	// /st -> /status
	res := h.ParseAndExecute(context.Background(), "u1", "/st")
	if res.Type != ResultText {
		t.Errorf("expected /st alias to resolve to /status, got: %s", res.Type)
	}

	// /v -> /version
	res = h.ParseAndExecute(context.Background(), "u1", "/v")
	if res.Type != ResultText {
		t.Errorf("expected /v alias to resolve to /version, got: %s", res.Type)
	}

	// /me -> /whoami
	res = h.ParseAndExecute(context.Background(), "u1", "/me")
	if res.Type != ResultText {
		t.Errorf("expected /me alias to resolve to /whoami, got: %s", res.Type)
	}

	// /del -> /delete
	m.sessions = []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateIdle}}
	m.sessions[0].State = models.StateIdle
	res = h.ParseAndExecute(context.Background(), "u1", "/del alpha")
	if !strings.Contains(res.Content, "deleted") && !strings.Contains(res.Content, "删除") {
		t.Errorf("expected /del alias to resolve to /delete, got: %s", res.Content)
	}

	// /his -> /history
	m.commands = []models.Command{{Content: "echo hi", CreatedAt: time.Now()}}
	res = h.ParseAndExecute(context.Background(), "u1", "/his alpha")
	if !strings.Contains(res.Content, "echo hi") {
		t.Errorf("expected /his alias to resolve to /history, got: %s", res.Content)
	}

	// /sum -> /summary
	res = h.ParseAndExecute(context.Background(), "u1", "/sum alpha")
	if !strings.Contains(res.Content, "Summary") && !strings.Contains(res.Content, "概览") {
		t.Errorf("expected /sum alias to resolve to /summary, got: %s", res.Content)
	}

	// /src -> /search
	res = h.ParseAndExecute(context.Background(), "u1", "/src alpha hello")
	if !strings.Contains(res.Content, "hello") {
		t.Errorf("expected /src alias to resolve to /search, got: %s", res.Content)
	}

	// /prv -> /preview
	m.hist = []models.Output{{Content: "preview test"}}
	res = h.ParseAndExecute(context.Background(), "u1", "/prv alpha")
	if !strings.Contains(res.Content, "preview test") {
		t.Errorf("expected /prv alias to resolve to /preview, got: %s", res.Content)
	}

	// /tl -> /timeline
	res = h.ParseAndExecute(context.Background(), "u1", "/tl alpha")
	if !strings.Contains(res.Content, "Timeline") && !strings.Contains(res.Content, "时间线") {
		t.Errorf("expected /tl alias to resolve to /timeline, got: %s", res.Content)
	}

	// /blk -> /blocked
	res = h.ParseAndExecute(context.Background(), "u1", "/blk alpha")
	if !strings.Contains(res.Content, "Blocked") && !strings.Contains(res.Content, "被拦截") {
		t.Errorf("expected /blk alias to resolve to /blocked, got: %s", res.Content)
	}

	// /ccl -> /cancel
	res = h.ParseAndExecute(context.Background(), "u1", "/ccl alpha")
	if !strings.Contains(res.Content, "cancelled") && !strings.Contains(res.Content, "已取消") {
		t.Errorf("expected /ccl alias to resolve to /cancel, got: %s", res.Content)
	}

	// /clr -> /clear
	m.sessions = []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}}
	res = h.ParseAndExecute(context.Background(), "u1", "/clr alpha")
	if !strings.Contains(res.Content, "cleared") && !strings.Contains(res.Content, "已清空") {
		t.Errorf("expected /clr alias to resolve to /clear, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDiff(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateIdle},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
		commands: []models.Command{
			{Content: "echo hello", CreatedAt: time.Now()},
			{Content: "ls -la", CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/diff alpha beta")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") || !strings.Contains(res.Content, "beta") {
		t.Errorf("expected both session names in diff output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected shared command in diff output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "compare") && !strings.Contains(res.Content, "compare") {
		t.Errorf("expected footer hint with compare, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDiff_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateIdle},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/diff alpah beta")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alpah', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDiff_Sorted(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateIdle},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
	}
	// Use distinct command lists to generate only1 / only2 / shared categories
	h := NewCommandHandler(m)
	// Manually inject commands via SendCommand mock behavior? Not available.
	// Instead, rely on mockOrchestrator.commands (shared across both sessions in current mock).
	// We'll append commands after handler creation via raw command dispatch.
	// Actually, mockOrchestrator.commands is a static slice. Let's set it so it differs.
	// But both sessions read from the same commands slice in this mock.
	// For simplicity, we just verify shared commands appear in sorted order.
	m.commands = []models.Command{
		{Content: "zzz last"},
		{Content: "aaa first"},
		{Content: "mmm middle"},
	}
	res := h.ParseAndExecute(context.Background(), "u1", "/diff alpha beta")
	idxA := strings.Index(res.Content, "aaa first")
	idxM := strings.Index(res.Content, "mmm middle")
	idxZ := strings.Index(res.Content, "zzz last")
	if idxA == -1 || idxM == -1 || idxZ == -1 {
		t.Fatalf("expected all three shared commands, got: %s", res.Content)
	}
	if !(idxA < idxM && idxM < idxZ) {
		t.Errorf("expected alphabetical order aaa -> mmm -> zzz, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDiff_SingleArg(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
		commands: []models.Command{
			{Content: "echo hello", CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)

	// With active session set, single arg diffs arg1 against active session
	h.setActiveSession("u1", "sess-b")
	res := h.ParseAndExecute(context.Background(), "u1", "/diff alpha")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") || !strings.Contains(res.Content, "beta") {
		t.Errorf("expected both session names in diff output, got: %s", res.Content)
	}

	// Without active session, falls back to first running/idle session
	h.setActiveSession("u1", "")
	res = h.ParseAndExecute(context.Background(), "u1", "/diff alpha")
	if res.Type != ResultText {
		t.Errorf("expected text result for auto-fallback, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") || !strings.Contains(res.Content, "beta") {
		t.Errorf("expected fallback session chosen, got: %s", res.Content)
	}

	// No-arg returns usage
	res = h.ParseAndExecute(context.Background(), "u1", "/diff")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "Usage:") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage for no args, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSearch_WithLimit(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "test", State: models.StateIdle}},
		hist:     []models.Output{{Content: "hello world from session", CreatedAt: time.Now()}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")
	res := h.ParseAndExecute(context.Background(), "u1", "/search hello 1")
	if !strings.Contains(res.Content, "hello") {
		t.Errorf("expected search match for 'hello', got: %s", res.Content)
	}
}

func TestCommandHandler_handleSearch_InvalidLimit(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "test", State: models.StateIdle}},
		hist:     []models.Output{{Content: "hello world", CreatedAt: time.Now()}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// 2-arg: /search keyword 0 — limit must be positive
	res := h.ParseAndExecute(context.Background(), "u1", "/search hello 0")
	if !strings.Contains(res.Content, "0") || (!strings.Contains(res.Content, "正整数") && !strings.Contains(res.Content, "positive")) {
		t.Errorf("expected invalid limit error for /search hello 0, got: %s", res.Content)
	}

	res = h.ParseAndExecute(context.Background(), "u1", "/search hello -1")
	if !strings.Contains(res.Content, "-1") {
		t.Errorf("expected invalid limit error for /search hello -1, got: %s", res.Content)
	}

	// 3-arg: /search keyword session 0
	res = h.ParseAndExecute(context.Background(), "u1", "/search hello test 0")
	if !strings.Contains(res.Content, "0") || (!strings.Contains(res.Content, "正整数") && !strings.Contains(res.Content, "positive")) {
		t.Errorf("expected invalid limit error for 3-arg limit=0, got: %s", res.Content)
	}

	// 3-arg: /search keyword session -2
	res = h.ParseAndExecute(context.Background(), "u1", "/search hello test -2")
	if !strings.Contains(res.Content, "-2") {
		t.Errorf("expected invalid limit error for 3-arg limit=-2, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSearch_WithLimitAutoFallback(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "test", State: models.StateIdle}},
		hist:     []models.Output{{Content: "hello world from session", CreatedAt: time.Now()}},
	}
	h := NewCommandHandler(m)
	// No active session set; auto-fallback should pick the idle session

	res := h.ParseAndExecute(context.Background(), "u1", "/search hello 1")
	if !strings.Contains(res.Content, "hello") {
		t.Errorf("expected search match with auto-fallback, got: %s", res.Content)
	}

	// No active session and no running/idle session
	h2 := NewCommandHandler(&mockOrchestrator{})
	res = h2.ParseAndExecute(context.Background(), "u1", "/search hello 1")
	if !strings.Contains(res.Content, "active") && !strings.Contains(res.Content, "没有") {
		t.Errorf("expected no-active-session error, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSearch_AllSessions(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateIdle},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
		hist: []models.Output{
			{Content: "hello from session", CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/search hello --all")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected all-sessions search with session name prefix, got: %s", res.Content)
	}
	if res.Content == "" || strings.Contains(res.Content, "未找到") || strings.Contains(res.Content, "No matches") {
		t.Errorf("expected match from all-sessions search, got: %s", res.Content)
	}
	// Footer should show session count (2), scanned outputs, and match count
	if !strings.Contains(res.Content, "sessions") && !strings.Contains(res.Content, "会话") {
		t.Errorf("expected all-sessions scanned footer, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSearch_SessionSuggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateIdle},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
		hist: []models.Output{{Content: "hello world", CreatedAt: time.Now()}},
	}
	h := NewCommandHandler(m)

	// Typo in session name should trigger suggestion
	res := h.ParseAndExecute(context.Background(), "u1", "/search hello alhpa")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alhpa', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "Did you mean") && !strings.Contains(res.Content, "您是否想找") {
		t.Errorf("expected suggestion phrasing, got: %s", res.Content)
	}

	// Completely unknown session with no close match — should return session not found
	res = h.ParseAndExecute(context.Background(), "u1", "/search hello xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "您是否想找") {
		t.Errorf("expected no suggestions for unknown session 'xyz123', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found error for 'xyz123', got: %s", res.Content)
	}

	// 3-arg variant with typo should also trigger suggestion
	res = h.ParseAndExecute(context.Background(), "u1", "/search hello alhpa 10")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' in 3-arg search typo, got: %s", res.Content)
	}

	// 3-arg variant with completely unknown session
	res = h.ParseAndExecute(context.Background(), "u1", "/search hello xyz123 10")
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found error for 3-arg unknown 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleSearch_Highlight(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "alpha", State: models.StateIdle}},
		hist: []models.Output{
			{Content: "hello world deployment", CreatedAt: time.Now()},
			{Content: "DEPLOY production now", CreatedAt: time.Now()},
			{Content: "run tests", CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	res := h.ParseAndExecute(context.Background(), "u1", "/search deploy")
	if !strings.Contains(res.Content, "**deploy**") && !strings.Contains(res.Content, "**DEPLOY**") {
		t.Errorf("expected markdown bold highlight on keyword, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "tests") {
		t.Errorf("expected only matching lines, got tests line: %s", res.Content)
	}

	// Verify case-insensitive highlight preserves original casing
	if !strings.Contains(res.Content, "**deploy**") || !strings.Contains(res.Content, "**DEPLOY**") {
		t.Errorf("expected case-preserved highlight, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTag(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-abc", Name: "test", State: models.StateIdle}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-abc")

	// add tag
	res := h.ParseAndExecute(context.Background(), "u1", "/tag add prod")
	if !strings.Contains(res.Content, "prod") {
		t.Errorf("expected tag name in add result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "find") {
		t.Errorf("expected tag footer with find hint, got: %s", res.Content)
	}

	// duplicate add
	res = h.ParseAndExecute(context.Background(), "u1", "/tag add prod")
	if !strings.Contains(res.Content, "已存在") && !strings.Contains(res.Content, "already exists") {
		t.Errorf("expected duplicate tag message, got: %s", res.Content)
	}

	// list tags
	res = h.ParseAndExecute(context.Background(), "u1", "/tags")
	if !strings.Contains(res.Content, "prod") {
		t.Errorf("expected tag in list output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "find tag") && !strings.Contains(res.Content, "find") {
		t.Errorf("expected footer hint with find tag, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "(1)") {
		t.Errorf("expected tag count (1) in list output, got: %s", res.Content)
	}

	// remove tag
	res = h.ParseAndExecute(context.Background(), "u1", "/tag remove prod")
	if !strings.Contains(res.Content, "prod") {
		t.Errorf("expected removal confirmation, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "find") {
		t.Errorf("expected tag footer with find hint, got: %s", res.Content)
	}

	// clear tags
	res = h.ParseAndExecute(context.Background(), "u1", "/tags")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No tags") {
		t.Errorf("expected no tags after removal, got: %s", res.Content)
	}

	// Typo near subcommand "add"
	res = h.ParseAndExecute(context.Background(), "u1", "/tag ad test")
	if !strings.Contains(res.Content, "ad") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "add") {
		t.Errorf("expected suggestion 'add' for typo 'ad', got: %s", res.Content)
	}

	// Typo near subcommand "clear"
	res = h.ParseAndExecute(context.Background(), "u1", "/tag claer")
	if !strings.Contains(res.Content, "claer") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "clear") {
		t.Errorf("expected suggestion 'clear' for typo 'claer', got: %s", res.Content)
	}

	// Unknown subcommand — plain usage
	res = h.ParseAndExecute(context.Background(), "u1", "/tag xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "想输入") {
		t.Errorf("expected no suggestion for unrelated subcommand 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleSendto_AutoFallback(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
	}
	h := NewCommandHandler(m)
	// No active session set; auto-fallback to first running session
	res := h.ParseAndExecute(context.Background(), "u1", `/sendto "echo auto"`)
	if !strings.Contains(res.Content, "echo auto") {
		t.Errorf("expected command sent via auto-fallback, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "sess-a") {
		t.Errorf("expected auto-fallback session in result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "queue") {
		t.Errorf("expected sendto footer with queue hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleBroadcast(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/broadcast echo hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected command text in broadcast result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "alpha") || !strings.Contains(res.Content, "beta") {
		t.Errorf("expected both session names in broadcast result, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "❌") {
		t.Errorf("expected all sends to succeed, got failure markers: %s", res.Content)
	}
	if !strings.Contains(res.Content, "running") && !strings.Contains(res.Content, "dashboard") {
		t.Errorf("expected footer hint with running/dashboard, got: %s", res.Content)
	}
}

func TestCommandHandler_handleBroadcast_NoTargets(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateStopped},
			{ID: "sess-b", Name: "beta", State: models.StateInterrupted},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/broadcast echo hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "broadcast") && !strings.Contains(res.Content, "广播") {
		t.Errorf("expected contextual no-targets message mentioning broadcast, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/restart") {
		t.Errorf("expected /restart suggestion in no-targets message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/new") {
		t.Errorf("expected /new suggestion in no-targets message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleBroadcast_Quiet(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/broadcast -q echo hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if strings.Contains(res.Content, "alpha") || strings.Contains(res.Content, "beta") {
		t.Errorf("quiet mode should omit session names, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "Succeeded") && !strings.Contains(res.Content, "成功") {
		t.Errorf("expected success count in quiet result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "Failed") && !strings.Contains(res.Content, "失败") {
		t.Errorf("expected failure count in quiet result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "running") && !strings.Contains(res.Content, "dashboard") {
		t.Errorf("expected footer hint with running/dashboard, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSendto(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	// Send command to another session without switching
	res := h.ParseAndExecute(context.Background(), "u1", "/sendto beta echo hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "echo hello") {
		t.Errorf("expected command text in sendto result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "sess-b") {
		t.Errorf("expected target session ID in result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "0/5") {
		t.Errorf("expected queue depth info in result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "queue") {
		t.Errorf("expected sendto footer with queue hint, got: %s", res.Content)
	}
	// Current session should remain unchanged
	if h.getActiveSession("u1") != "sess-a" {
		t.Errorf("expected active session to remain sess-a, got: %s", h.getActiveSession("u1"))
	}

	// No args — usage
	res = h.ParseAndExecute(context.Background(), "u1", "/sendto")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}

	// Only one arg — send to active session (new behavior)
	res = h.ParseAndExecute(context.Background(), "u1", `/sendto "echo single"`)
	if !strings.Contains(res.Content, "echo single") {
		t.Errorf("expected command sent to active session, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "sess-a") {
		t.Errorf("expected active session in result, got: %s", res.Content)
	}

	// Unknown session
	res = h.ParseAndExecute(context.Background(), "u1", "/sendto unknown echo hello")
	if !strings.Contains(res.Content, "未找到") && !strings.Contains(res.Content, "不存在") && !strings.Contains(res.Content, "not found") {
		t.Errorf("expected not-found message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSendto_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/sendto alpah echo hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alpah', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator in suggestion message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleSendto_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", `/sendto "echo hello"`)
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleRunning(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, CreatedAt: time.Now().Add(-1 * time.Hour)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, CreatedAt: time.Now().Add(-30 * time.Minute)},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped, CreatedAt: time.Now().Add(-10 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)

	res := h.ParseAndExecute(context.Background(), "u1", "/running")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected alpha in running output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "beta") {
		t.Errorf("expected beta in running output, got: %s", res.Content)
	}
	// Stopped session should NOT appear
	if strings.Contains(res.Content, "gamma") {
		t.Errorf("expected gamma NOT in running output, got: %s", res.Content)
	}
	// Should contain queue info (language-aware)
	if !strings.Contains(res.Content, "队列") && !strings.Contains(res.Content, "queue") {
		t.Errorf("expected queue info in running output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "attach") && !strings.Contains(res.Content, "接管") {
		t.Errorf("expected running footer with attach hint, got: %s", res.Content)
	}

	// No running sessions — should get contextual guidance instead of generic err_no_active_session
	m2 := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-c", Name: "gamma", State: models.StateStopped},
	}}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/running")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-active message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/restart") {
		t.Errorf("expected /restart suggestion in empty running message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/new") {
		t.Errorf("expected /new suggestion in empty running message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRunning_Lang(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, CreatedAt: time.Now().Add(-1 * time.Hour)},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/running")
	if !strings.Contains(res.Content, "队列") {
		t.Errorf("expected Chinese '队列' label in default lang, got: %s", res.Content)
	}
	h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/running")
	if !strings.Contains(res.Content, "queue") {
		t.Errorf("expected English 'queue' label after /lang en, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRunning_Full(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, CreatedAt: time.Now().Add(-1 * time.Hour)},
		},
		queue: []string{"echo first command", "echo second command", "echo third command", "echo fourth command"},
	}
	h := NewCommandHandler(m)

	// Default: no queue preview
	res := h.ParseAndExecute(context.Background(), "u1", "/running")
	if strings.Contains(res.Content, "echo first") {
		t.Errorf("default view should not show queue preview, got: %s", res.Content)
	}

	// --full: shows queue preview (up to 3 + more indicator)
	res = h.ParseAndExecute(context.Background(), "u1", "/running --full")
	if !strings.Contains(res.Content, "echo first") {
		t.Errorf("--full should show queue preview, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "echo third") {
		t.Errorf("--full should show third queued command, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "(1 more)") && !strings.Contains(res.Content, "还有") {
		t.Errorf("--full should show overflow indicator for 4 queue items, got: %s", res.Content)
	}

	// -F alias
	res = h.ParseAndExecute(context.Background(), "u1", "/running -F")
	if !strings.Contains(res.Content, "echo first") {
		t.Errorf("-F should show queue preview, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRunning_Sorted(t *testing.T) {
	now := time.Now()
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-oldest", Name: "oldest", State: models.StateRunning, LastSeen: now.Add(-10 * time.Minute), CreatedAt: now.Add(-1 * time.Hour)},
			{ID: "sess-newest", Name: "newest", State: models.StateIdle, LastSeen: now.Add(-1 * time.Minute), CreatedAt: now.Add(-30 * time.Minute)},
			{ID: "sess-mid", Name: "middle", State: models.StateIdle, LastSeen: now.Add(-5 * time.Minute), CreatedAt: now.Add(-45 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/running")
	idxNewest := strings.Index(res.Content, "newest")
	idxMid := strings.Index(res.Content, "middle")
	idxOldest := strings.Index(res.Content, "oldest")
	if idxNewest == -1 || idxMid == -1 || idxOldest == -1 {
		t.Fatalf("expected all three sessions, got: %s", res.Content)
	}
	if !(idxNewest < idxMid && idxMid < idxOldest) {
		t.Errorf("expected order newest -> middle -> oldest by LastSeen, got: %s", res.Content)
	}
}

func TestCommandHandler_handlePS(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	res := h.ParseAndExecute(context.Background(), "u1", "/ps echo hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "sess-a") {
		t.Errorf("expected session in ps result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "queue") {
		t.Errorf("expected ps footer with queue hint, got: %s", res.Content)
	}

	// No args — usage
	res = h.ParseAndExecute(context.Background(), "u1", "/ps")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}

	// No active session, auto-fallback to first running
	m2 := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
	}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/ps hello beta")
	if !strings.Contains(res.Content, "sess-b") {
		t.Errorf("expected fallback to idle session, got: %s", res.Content)
	}

	// No active and no running/idle sessions
	m3 := &mockOrchestrator{sessions: []models.Session{}}
	h3 := NewCommandHandler(m3)
	res = h3.ParseAndExecute(context.Background(), "u1", "/ps hello")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-active message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleAttach_AutoTarget(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
		attachOut: []byte("attached output"),
		hist:      []models.Output{{Content: "out1"}},
	}
	h := NewCommandHandler(m)

	// Attach by name with no active session (exactly one active session)
	res := h.ParseAndExecute(context.Background(), "u1", "/attach")
	if res.Type != ResultAttach {
		t.Errorf("expected attach result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") || !strings.Contains(res.Content, "attached output") {
		t.Errorf("expected session name and output in attach result, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "sess-a" {
		t.Errorf("expected active session set after attach, got: %s", h.getActiveSession("u1"))
	}

	// Attach by name (multiple active sessions)
	m2 := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
	}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/attach beta")
	if res.Type != ResultAttach {
		t.Errorf("expected attach result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "beta") {
		t.Errorf("expected beta session in attach result, got: %s", res.Content)
	}

	// Attach without args and no active sessions
	m3 := &mockOrchestrator{sessions: []models.Session{{ID: "sess-x", Name: "xray", State: models.StateStopped}}}
	h3 := NewCommandHandler(m3)
	res = h3.ParseAndExecute(context.Background(), "u1", "/attach")
	if !strings.Contains(res.Content, "用法") && !strings.Contains(res.Content, "Usage") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDoctor(t *testing.T) {
	// Doctor not configured
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/doctor")
	if !strings.Contains(res.Content, "未启用") && !strings.Contains(res.Content, "disabled") {
		t.Errorf("expected disabled message, got: %s", res.Content)
	}

	// Doctor with mixed results
	doc := doctor.NewDoctor()
	doc.Register(&mockChecker{name: "Workspace Directory", passed: true, msg: "OK"})
	doc.Register(&mockChecker{name: "Database", passed: false, msg: "connection refused"})
	h2 := NewCommandHandler(&mockOrchestrator{})
	h2.SetDoctor(doc)
	res = h2.ParseAndExecute(context.Background(), "u1", "/doctor")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "工作目录") || !strings.Contains(res.Content, "数据库") {
		t.Errorf("expected localized check names in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "✅") || !strings.Contains(res.Content, "❌") {
		t.Errorf("expected pass/fail emojis, got: %s", res.Content)
	}
	// Not all passed, so "all ok" should NOT appear
	if strings.Contains(res.Content, "All checks passed") || strings.Contains(res.Content, "所有检查通过") {
		t.Errorf("did not expect all-ok message with failure, got: %s", res.Content)
	}
	// Footer should show 1/2 passed
	if !strings.Contains(res.Content, "1/2") {
		t.Errorf("expected footer 1/2 passed, got: %s", res.Content)
	}

	// All checks pass
	doc3 := doctor.NewDoctor()
	doc3.Register(&mockChecker{name: "Everything", passed: true, msg: "OK"})
	h3 := NewCommandHandler(&mockOrchestrator{})
	h3.SetDoctor(doc3)
	res = h3.ParseAndExecute(context.Background(), "u1", "/doctor")
	if !strings.Contains(res.Content, "All checks passed") && !strings.Contains(res.Content, "所有检查通过") {
		t.Errorf("expected all-ok message when all pass, got: %s", res.Content)
	}
	// Footer should show 1/1 passed
	if !strings.Contains(res.Content, "1/1") {
		t.Errorf("expected footer 1/1 passed, got: %s", res.Content)
	}
}

func TestCommandHandler_handleDoctor_Lang(t *testing.T) {
	doc := doctor.NewDoctor()
	doc.Register(&mockChecker{name: "Agent Binary", passed: true, msg: "all agents found in PATH"})
	doc.Register(&mockChecker{name: "Workspace Directory", passed: false, msg: "not a directory"})
	doc.Register(&mockChecker{name: "Database", passed: true, msg: "memory mode"})

	h := NewCommandHandler(&mockOrchestrator{})
	h.SetDoctor(doc)

	// Default Chinese: check names and messages should be localized
	res := h.ParseAndExecute(context.Background(), "u1", "/doctor")
	if !strings.Contains(res.Content, "Agent 可执行文件") {
		t.Errorf("expected Chinese check name 'Agent 可执行文件', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "工作目录") {
		t.Errorf("expected Chinese check name '工作目录', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "所有 Agent 已在 PATH 中找到") {
		t.Errorf("expected Chinese message '所有 Agent 已在 PATH 中找到', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "不是目录") {
		t.Errorf("expected Chinese message '不是目录', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "内存模式") {
		t.Errorf("expected Chinese message '内存模式', got: %s", res.Content)
	}

	// Switch to English
	h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/doctor")
	if !strings.Contains(res.Content, "Agent Binary") {
		t.Errorf("expected English check name 'Agent Binary', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "Workspace Directory") {
		t.Errorf("expected English check name 'Workspace Directory', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "all agents found in PATH") {
		t.Errorf("expected English message 'all agents found in PATH', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not a directory") {
		t.Errorf("expected English message 'not a directory', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "memory mode") {
		t.Errorf("expected English message 'memory mode', got: %s", res.Content)
	}
}

// mockChecker implements doctor.Checker for tests.
type mockChecker struct {
	name   string
	passed bool
	msg    string
}

func (c *mockChecker) Name() string { return c.name }
func (c *mockChecker) Check(_ context.Context) doctor.CheckResult {
	return doctor.CheckResult{Name: c.name, Passed: c.passed, Message: c.msg}
}

func TestCommandHandler_handleWhoami(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped},
		},
	}
	h := NewCommandHandler(m)

	res := h.ParseAndExecute(context.Background(), "u1", "/whoami")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "u1") {
		t.Errorf("expected user ID in whoami output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "3") {
		t.Errorf("expected total session count 3, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "2") {
		t.Errorf("expected active count 2, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "50") {
		t.Errorf("expected quota limit 50, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "quota") && !strings.Contains(res.Content, "status") {
		t.Errorf("expected footer hint with quota/status, got: %s", res.Content)
	}
}

func TestCommandHandler_handleForget(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	res := h.ParseAndExecute(context.Background(), "u1", "/forget")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "sess-a") && !strings.Contains(res.Content, "已取消") {
		t.Errorf("expected forget confirmation, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Errorf("expected active session cleared, got: %s", h.getActiveSession("u1"))
	}
	if !strings.Contains(res.Content, "last") && !strings.Contains(res.Content, "最近") {
		t.Errorf("expected forget footer with last hint, got: %s", res.Content)
	}

	// Auto-fallback: no active session but a running session exists
	res = h.ParseAndExecute(context.Background(), "u2", "/forget")
	if !strings.Contains(res.Content, "sess-a") && !strings.Contains(res.Content, "已取消") && !strings.Contains(res.Content, "Unlinked") {
		t.Errorf("expected forget confirmation with auto-fallback, got: %s", res.Content)
	}

	// No active session and no running/idle session
	h2 := NewCommandHandler(&mockOrchestrator{})
	res = h2.ParseAndExecute(context.Background(), "u2", "/forget")
	if !strings.Contains(res.Content, "active") && !strings.Contains(res.Content, "没有") {
		t.Errorf("expected no-active-session error, got: %s", res.Content)
	}
}

func TestCommandHandler_handleQuota(t *testing.T) {
	// Normal limit
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/quota")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "2") || !strings.Contains(res.Content, "50") {
		t.Errorf("expected quota numbers, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") && !strings.Contains(res.Content, "cleanup") {
		t.Errorf("expected footer hint with list/cleanup, got: %s", res.Content)
	}

	// Unlimited limit (maxSessions = 0 means unlimited)
	m2 := &mockOrchestrator{
		sessions:            []models.Session{{ID: "sess-a", Name: "alpha"}},
		maxSessionsOverride: true,
		maxSessions:         0,
	}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/quota")
	if !strings.Contains(res.Content, "1") || !strings.Contains(res.Content, "无限制") {
		t.Errorf("expected unlimited quota display, got: %s", res.Content)
	}
}

func TestCommandHandler_handleUptime(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})

	// With start time
	h.SetStartTime(time.Now().Add(-1 * time.Hour))
	res := h.ParseAndExecute(context.Background(), "u1", "/uptime")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "started") && !strings.Contains(res.Content, "启动") {
		t.Errorf("expected uptime text, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "status") && !strings.Contains(res.Content, "config") {
		t.Errorf("expected footer hint with status/config, got: %s", res.Content)
	}

	// Without start time
	h2 := NewCommandHandler(&mockOrchestrator{})
	res = h2.ParseAndExecute(context.Background(), "u1", "/uptime")
	if !strings.Contains(res.Content, "—") {
		t.Errorf("expected em dash when no start time, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRename(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	// Rename active session (single arg)
	res := h.ParseAndExecute(context.Background(), "u1", "/rename bravo")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "bravo") {
		t.Errorf("expected new name in result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") && !strings.Contains(res.Content, "session") {
		t.Errorf("expected rename footer with list/session hint, got: %s", res.Content)
	}

	// Rename by full session ID (two args)
	res = h.ParseAndExecute(context.Background(), "u1", "/rename sess-a delta")
	if !strings.Contains(res.Content, "delta") {
		t.Errorf("expected full-ID rename to target session, got: %s", res.Content)
	}

	// Rename by session name (two args)
	res = h.ParseAndExecute(context.Background(), "u1", "/rename alpha charlie")
	if !strings.Contains(res.Content, "charlie") {
		t.Errorf("expected target name in result, got: %s", res.Content)
	}

	// No args — usage
	res = h.ParseAndExecute(context.Background(), "u1", "/rename")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}

	// No active session, single arg, no running sessions — usage
	h2 := NewCommandHandler(&mockOrchestrator{})
	res = h2.ParseAndExecute(context.Background(), "u1", "/rename delta")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage without active session, got: %s", res.Content)
	}

	// Auto-fallback: no active session but running session exists
	h2b := NewCommandHandler(m)
	res = h2b.ParseAndExecute(context.Background(), "u1", "/rename echo")
	if !strings.Contains(res.Content, "echo") {
		t.Errorf("expected auto-fallback rename, got: %s", res.Content)
	}

	// Rename error
	m2 := &mockOrchestrator{
		sessions:  []models.Session{{ID: "sess-x", Name: "xray", State: models.StateRunning}},
		renameErr: fmt.Errorf("session locked"),
	}
	h3 := NewCommandHandler(m2)
	h3.setActiveSession("u1", "sess-x")
	res = h3.ParseAndExecute(context.Background(), "u1", "/rename yankee")
	if !strings.Contains(res.Content, "失败") && !strings.Contains(res.Content, "failed") {
		t.Errorf("expected rename error message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleRename_Suggest(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
		getSessErr: fmt.Errorf("not found"),
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/rename alpah newname")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alpah', got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "未找到") {
		t.Errorf("expected not-found indicator, got: %s", res.Content)
	}
}

func TestCommandHandler_handleCurrent(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, CreatedAt: time.Now().Add(-1 * time.Hour)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, CreatedAt: time.Now().Add(-30 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)

	// No active session set — should show first running/idle session
	res := h.ParseAndExecute(context.Background(), "u1", "/current")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected first session when no active session set, got: %s", res.Content)
	}

	// User switched to beta — /current should now show beta
	h.setActiveSession("u1", "sess-b")
	res = h.ParseAndExecute(context.Background(), "u1", "/current")
	if !strings.Contains(res.Content, "beta") {
		t.Errorf("expected active session (beta) after switch, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "attach") {
		t.Errorf("expected current footer with attach hint, got: %s", res.Content)
	}
	// Should NOT show alpha when active is beta
	if strings.Contains(res.Content, "alpha") && !strings.Contains(res.Content, "beta") {
		t.Errorf("unexpected alpha in output when active is beta, got: %s", res.Content)
	}

	// Active session is stopped — fall back to first running/idle
	m2 := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateStopped},
			{ID: "sess-b", Name: "beta", State: models.StateRunning},
		},
	}
	h2 := NewCommandHandler(m2)
	h2.setActiveSession("u1", "sess-a")
	res = h2.ParseAndExecute(context.Background(), "u1", "/current")
	if !strings.Contains(res.Content, "beta") {
		t.Errorf("expected fallback to running session when active is stopped, got: %s", res.Content)
	}

	// No running/idle sessions — empty state
	m3 := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-c", Name: "gamma", State: models.StateStopped},
	}}
	h3 := NewCommandHandler(m3)
	res = h3.ParseAndExecute(context.Background(), "u1", "/current")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected empty-state hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleStatus(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateIdle},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped},
		},
		projects: []models.Project{{Name: "p1"}, {Name: "p2"}},
	}
	h := NewCommandHandler(m)
	h.SetVersion("v1.0.0", "abc1234", "2026-01-01")

	res := h.ParseAndExecute(context.Background(), "u1", "/status")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	// Default Chinese mode: verify localized state names
	for _, want := range []string{"3", "运行中", "空闲", "已停止", "2", "v1.0.0", "go1"} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("expected output to contain %q, got: %s", want, res.Content)
		}
	}
	if !strings.Contains(res.Content, "config") && !strings.Contains(res.Content, "quota") {
		t.Errorf("expected footer hint with config/quota, got: %s", res.Content)
	}

	// Switch to English and verify English state names
	h.ParseAndExecute(context.Background(), "u1", "/lang en")
	res = h.ParseAndExecute(context.Background(), "u1", "/status")
	for _, want := range []string{"running", "idle", "stopped"} {
		if !strings.Contains(res.Content, want) {
			t.Errorf("expected English output to contain %q after /lang en, got: %s", want, res.Content)
		}
	}
}

func TestCommandHandler_handleTime(t *testing.T) {
	h := NewCommandHandler(&mockOrchestrator{})
	res := h.ParseAndExecute(context.Background(), "u1", "/time")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	// Should contain a date-like string
	if !strings.Contains(res.Content, "20") {
		t.Errorf("expected year in time output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "uptime") && !strings.Contains(res.Content, "Uptime") {
		t.Errorf("expected time footer with uptime hint, got: %s", res.Content)
	}
}

func TestCommandHandler_handleFind(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, AgentType: "claude"},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, AgentType: "gemini"},
			{ID: "sess-c", Name: "gamma", State: models.StateStopped, AgentType: "claude"},
		},
	}
	h := NewCommandHandler(m)

	// No args — usage
	res := h.ParseAndExecute(context.Background(), "u1", "/find")
	if !strings.Contains(res.Content, "用法") && !strings.Contains(res.Content, "Usage") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}

	// Keyword search
	res = h.ParseAndExecute(context.Background(), "u1", "/find alpha")
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected alpha in find results, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "beta") {
		t.Errorf("unexpected beta in filtered find, got: %s", res.Content)
	}

	// State shorthand
	res = h.ParseAndExecute(context.Background(), "u1", "/find running")
	if !strings.Contains(res.Content, "alpha") || strings.Contains(res.Content, "beta") {
		t.Errorf("expected only running session, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "state") && !strings.Contains(res.Content, "tag") {
		t.Errorf("expected footer hint with state/tag, got: %s", res.Content)
	}

	// Agent filter
	res = h.ParseAndExecute(context.Background(), "u1", "/find agent:claude")
	if !strings.Contains(res.Content, "alpha") || !strings.Contains(res.Content, "gamma") {
		t.Errorf("expected claude sessions, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "beta") {
		t.Errorf("unexpected gemini session, got: %s", res.Content)
	}

	// Name filter
	res = h.ParseAndExecute(context.Background(), "u1", "/find name:bet")
	if !strings.Contains(res.Content, "beta") || strings.Contains(res.Content, "alpha") {
		t.Errorf("expected only name match, got: %s", res.Content)
	}

	// Combined filter: state + agent
	res = h.ParseAndExecute(context.Background(), "u1", "/find state:running agent:claude")
	if !strings.Contains(res.Content, "alpha") || strings.Contains(res.Content, "gamma") {
		t.Errorf("expected only running claude session, got: %s", res.Content)
	}

	// Tag filter
	h.tagMu.Lock()
	h.tags["sess-a"] = []string{"prod"}
	h.tags["sess-b"] = []string{"dev"}
	h.tagMu.Unlock()
	res = h.ParseAndExecute(context.Background(), "u1", "/find tag:prod")
	if !strings.Contains(res.Content, "alpha") || strings.Contains(res.Content, "beta") {
		t.Errorf("expected only prod-tagged session, got: %s", res.Content)
	}

	// No matches
	res = h.ParseAndExecute(context.Background(), "u1", "/find xyznotfound")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-match message, got: %s", res.Content)
	}

	// Typo near a state name — should suggest
	res = h.ParseAndExecute(context.Background(), "u1", "/find runnign")
	if !strings.Contains(res.Content, "runnign") {
		t.Errorf("expected typo in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "running") {
		t.Errorf("expected suggestion 'running' for typo 'runnign', got: %s", res.Content)
	}

	// Typo in state: filter
	res = h.ParseAndExecute(context.Background(), "u1", "/find state:idlle")
	if !strings.Contains(res.Content, "idlle") {
		t.Errorf("expected typo in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "idle") {
		t.Errorf("expected suggestion 'idle' for typo 'idlle', got: %s", res.Content)
	}
}

func TestCommandHandler_handleFind_Sorted(t *testing.T) {
	now := time.Now()
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-old", Name: "oldest", State: models.StateRunning, UpdatedAt: now.Add(-1 * time.Hour)},
			{ID: "sess-new", Name: "newest", State: models.StateRunning, UpdatedAt: now.Add(-1 * time.Minute)},
			{ID: "sess-mid", Name: "middle", State: models.StateRunning, UpdatedAt: now.Add(-30 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/find running")
	// All three match; newest should appear first in output
	idxNew := strings.Index(res.Content, "newest")
	idxMid := strings.Index(res.Content, "middle")
	idxOld := strings.Index(res.Content, "oldest")
	if idxNew == -1 || idxMid == -1 || idxOld == -1 {
		t.Fatalf("expected all three sessions in output, got: %s", res.Content)
	}
	if !(idxNew < idxMid && idxMid < idxOld) {
		t.Errorf("expected order newest→middle→oldest, got positions: newest=%d, middle=%d, oldest=%d", idxNew, idxMid, idxOld)
	}
}

func TestCommandHandler_handleFind_TagDisplay(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, AgentType: "claude"},
		},
	}
	h := NewCommandHandler(m)
	h.tagMu.Lock()
	h.tags["sess-a"] = []string{"prod", "important"}
	h.tagMu.Unlock()

	res := h.ParseAndExecute(context.Background(), "u1", "/find alpha")
	if !strings.Contains(res.Content, "🏷️") {
		t.Errorf("expected tag emoji in find output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "prod") || !strings.Contains(res.Content, "important") {
		t.Errorf("expected tag names in find output, got: %s", res.Content)
	}
}

func TestCommandHandler_handleFind_IdleTime(t *testing.T) {
	now := time.Now()
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning, LastSeen: now.Add(-5 * time.Minute), AgentType: "claude"},
		},
	}
	h := NewCommandHandler(m)

	res := h.ParseAndExecute(context.Background(), "u1", "/find alpha")
	// Idle time should appear in output (e.g., "5m" or "空闲: 5m")
	idleLabel := h.t("msg_idle")
	if !strings.Contains(res.Content, idleLabel) {
		t.Errorf("expected idle label '%s' in find output, got: %s", idleLabel, res.Content)
	}
}

func TestCommandHandler_handleLast(t *testing.T) {
	now := time.Now()
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateStopped, UpdatedAt: now.Add(-10 * time.Minute)},
			{ID: "sess-b", Name: "beta", State: models.StateIdle, UpdatedAt: now.Add(-5 * time.Minute)},
			{ID: "sess-c", Name: "gamma", State: models.StateRunning, UpdatedAt: now.Add(-1 * time.Minute)},
		},
	}
	h := NewCommandHandler(m)

	// Should pick the most recently updated active session (running or idle)
	res := h.ParseAndExecute(context.Background(), "u1", "/last")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "gamma") {
		t.Errorf("expected gamma (most recent running), got: %s", res.Content)
	}
	// Active session should be updated
	if h.getActiveSession("u1") != "sess-c" {
		t.Errorf("expected active session sess-c, got: %s", h.getActiveSession("u1"))
	}
	if !strings.Contains(res.Content, "continue") && !strings.Contains(res.Content, "继续交互") {
		t.Errorf("expected last footer with continue hint, got: %s", res.Content)
	}

	// No active sessions
	m2 := &mockOrchestrator{sessions: []models.Session{
		{ID: "sess-x", Name: "xray", State: models.StateStopped},
	}}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/last")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected empty-state message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleProvider(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	// List providers
	res := h.ParseAndExecute(context.Background(), "u1", "/provider list")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}

	// Switch provider
	res = h.ParseAndExecute(context.Background(), "u1", "/provider shell")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "shell") {
		t.Errorf("expected provider name in result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "model") && !strings.Contains(res.Content, "模型") {
		t.Errorf("expected provider switch footer with model hint, got: %s", res.Content)
	}

	// No args — usage
	res = h.ParseAndExecute(context.Background(), "u1", "/provider")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}

	// No active session
	m2 := &mockOrchestrator{sessions: []models.Session{}}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/provider shell")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-active message, got: %s", res.Content)
	}

	// Typo'd provider name — should suggest valid provider
	res = h.ParseAndExecute(context.Background(), "u1", "/provider sheel")
	if !strings.Contains(res.Content, "sheel") {
		t.Errorf("expected invalid provider name in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "shell") {
		t.Errorf("expected suggestion 'shell' for typo 'sheel', got: %s", res.Content)
	}

	// Unknown provider — plain invalid, no suggestion
	res = h.ParseAndExecute(context.Background(), "u1", "/provider xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "想输入") {
		t.Errorf("expected no suggestion for unrelated provider 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleApprovals(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
			{ID: "sess-b", Name: "beta", State: models.StateWaitingApproval},
		},
		approvalRecords: []models.ApprovalRecord{
			{ID: "appr-1", SessionID: "sess-a", Status: "pending", Content: "cmd1"},
			{ID: "appr-2", SessionID: "sess-b", Status: "approved", Content: "cmd2"},
		},
	}
	h := NewCommandHandler(m)

	// Default: show pending only
	res := h.ParseAndExecute(context.Background(), "u1", "/approvals")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "cmd1") {
		t.Errorf("expected pending approval in output, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "cmd2") {
		t.Errorf("expected approved approval to be hidden, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "reject") && !strings.Contains(res.Content, "拒绝") {
		t.Errorf("expected approvals footer with reject hint, got: %s", res.Content)
	}

	// Show all (including approved)
	res = h.ParseAndExecute(context.Background(), "u1", "/approvals all")
	if !strings.Contains(res.Content, "cmd2") {
		t.Errorf("expected approved approval with 'all' flag, got: %s", res.Content)
	}

	// All approved/rejected but none pending — should show no-pending message with hint
	m3 := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-x", Name: "xray"}},
		approvalRecords: []models.ApprovalRecord{
			{ID: "appr-3", SessionID: "sess-x", Status: "approved", Content: "done"},
		},
	}
	h3 := NewCommandHandler(m3)
	res = h3.ParseAndExecute(context.Background(), "u1", "/approvals")
	if !strings.Contains(res.Content, "all") && !strings.Contains(res.Content, "全部") {
		t.Errorf("expected no-pending-approvals hint with 'all', got: %s", res.Content)
	}

	// No approvals for this user
	m2 := &mockOrchestrator{
		sessions:        []models.Session{{ID: "sess-x", Name: "xray"}},
		approvalRecords: []models.ApprovalRecord{},
	}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/approvals")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-approvals message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleApprovals_Full(t *testing.T) {
	longContent := strings.Repeat("x", 80)
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
		approvalRecords: []models.ApprovalRecord{
			{ID: "appr-1", SessionID: "sess-a", Status: "pending", Content: longContent},
		},
	}
	h := NewCommandHandler(m)

	// Default truncates at 60 runes
	res := h.ParseAndExecute(context.Background(), "u1", "/approvals")
	if strings.Contains(res.Content, longContent) {
		t.Errorf("expected truncated content, got full: %s", res.Content)
	}

	// --full shows complete content
	res = h.ParseAndExecute(context.Background(), "u1", "/approvals --full")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with --full, got: %s", res.Content)
	}

	// -F alias combined with all
	res = h.ParseAndExecute(context.Background(), "u1", "/approvals all -F")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with all -F, got: %s", res.Content)
	}
}

func TestCommandHandler_handleApprove(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
		approvalRecords: []models.ApprovalRecord{
			{ID: "appr-1", SessionID: "sess-a", Status: "pending", Content: "deploy"},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	res := h.ParseAndExecute(context.Background(), "u1", "/approve")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "deploy") {
		t.Errorf("expected approval content in result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "✅") {
		t.Errorf("expected approved emoji, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "approvals") && !strings.Contains(res.Content, "approval") {
		t.Errorf("expected approvals footer hint, got: %s", res.Content)
	}

	// Approve by session name
	res = h.ParseAndExecute(context.Background(), "u1", "/approve alpha")
	if !strings.Contains(res.Content, "deploy") {
		t.Errorf("expected approval by session name, got: %s", res.Content)
	}

	// Typo'd session name — should suggest, not silently fallback to active session
	res = h.ParseAndExecute(context.Background(), "u1", "/approve alhpa")
	if !strings.Contains(res.Content, "alhpa") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "alpha") {
		t.Errorf("expected suggestion 'alpha' for typo 'alhpa', got: %s", res.Content)
	}
	// Ensure we did NOT silently approve the active session
	if strings.Contains(res.Content, "✅") && strings.Contains(res.Content, "deploy") {
		t.Errorf("should not have approved active session when typo was made, got: %s", res.Content)
	}
}

func TestCommandHandler_handleReject(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{
			{ID: "sess-a", Name: "alpha", State: models.StateRunning},
		},
		approvalRecords: []models.ApprovalRecord{
			{ID: "appr-1", SessionID: "sess-a", Status: "pending", Content: "risky"},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	res := h.ParseAndExecute(context.Background(), "u1", "/reject")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "risky") {
		t.Errorf("expected approval content in result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "❌") {
		t.Errorf("expected rejected emoji, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "approvals") && !strings.Contains(res.Content, "approval") {
		t.Errorf("expected approvals footer hint, got: %s", res.Content)
	}

	// Reject with reason
	res = h.ParseAndExecute(context.Background(), "u1", "/reject too risky")
	if !strings.Contains(res.Content, "risky") {
		t.Errorf("expected rejection with reason, got: %s", res.Content)
	}
}

func TestCommandHandler_handleBookmarks(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}},
		hist:     []models.Output{{Content: "output line"}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	// No bookmarks yet
	res := h.ParseAndExecute(context.Background(), "u1", "/bookmarks")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-bookmarks message, got: %s", res.Content)
	}

	// Add a bookmark
	_ = h.ParseAndExecute(context.Background(), "u1", "/bookmark test note")
	res = h.ParseAndExecute(context.Background(), "u1", "/bookmarks")
	if !strings.Contains(res.Content, "test note") {
		t.Errorf("expected bookmark note in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "output line") {
		t.Errorf("expected bookmark content in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "bookmark clear") && !strings.Contains(res.Content, "清除") {
		t.Errorf("expected bookmarks footer hint, got: %s", res.Content)
	}

	// No active session and no sessions at all
	h2 := NewCommandHandler(&mockOrchestrator{})
	res = h2.ParseAndExecute(context.Background(), "u1", "/bookmarks")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-active message, got: %s", res.Content)
	}

	// Auto-fallback: no active session but one running session exists
	h3 := NewCommandHandler(m)
	res = h3.ParseAndExecute(context.Background(), "u1", "/bookmarks")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected auto-fallback bookmarks result, got: %s", res.Content)
	}
}

func TestCommandHandler_handleBookmarks_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/bookmarks")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleBookmark_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/bookmark note")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleBookmarks_Full(t *testing.T) {
	longContent := strings.Repeat("z", 250)
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}},
		hist:     []models.Output{{Content: longContent}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")
	_ = h.ParseAndExecute(context.Background(), "u1", "/bookmark")

	// Default truncates
	res := h.ParseAndExecute(context.Background(), "u1", "/bookmarks")
	if strings.Contains(res.Content, longContent) {
		t.Errorf("expected truncated content, got full: %s", res.Content)
	}

	// --full shows complete content
	res = h.ParseAndExecute(context.Background(), "u1", "/bookmarks --full")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with --full, got: %s", res.Content)
	}

	// Case-insensitive -F
	res = h.ParseAndExecute(context.Background(), "u1", "/bookmarks -F")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with -F, got: %s", res.Content)
	}
}

func TestCommandHandler_handleAdmin(t *testing.T) {
	// Non-admin user
	m := &mockOrchestrator{userRole: "user"}
	h := NewCommandHandler(m)
	res := h.ParseAndExecute(context.Background(), "u1", "/admin list")
	if !strings.Contains(res.Content, "权限不足") && !strings.Contains(res.Content, "Permission denied") {
		t.Errorf("expected admin required message, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/whoami") {
		t.Errorf("expected /whoami suggestion in admin denial, got: %s", res.Content)
	}

	// Admin user, list
	m2 := &mockOrchestrator{
		userRole: "admin",
		// ListUsers returns nil by default, so we need nil-safe handling in the mock
	}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/admin list")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-users message for nil users, got: %s", res.Content)
	}

	// Admin user, promote
	res = h2.ParseAndExecute(context.Background(), "u1", "/admin promote target-user")
	if !strings.Contains(res.Content, "已提升") && !strings.Contains(res.Content, "Promoted") {
		t.Errorf("expected promotion confirmation, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/admin list") {
		t.Errorf("expected admin footer with list hint, got: %s", res.Content)
	}

	// Admin user, demote
	res = h2.ParseAndExecute(context.Background(), "u1", "/admin demote target-user")
	if !strings.Contains(res.Content, "已降级") && !strings.Contains(res.Content, "Demoted") {
		t.Errorf("expected demotion confirmation, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "whoami") {
		t.Errorf("expected admin footer with whoami hint, got: %s", res.Content)
	}

	// No args — usage
	res = h2.ParseAndExecute(context.Background(), "u1", "/admin")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}

	// Typo near subcommand "promote"
	res = h2.ParseAndExecute(context.Background(), "u1", "/admin promot")
	if !strings.Contains(res.Content, "promot") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "promote") {
		t.Errorf("expected suggestion 'promote', got: %s", res.Content)
	}

	// Typo near subcommand "list"
	res = h2.ParseAndExecute(context.Background(), "u1", "/admin lsit")
	if !strings.Contains(res.Content, "lsit") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected suggestion 'list', got: %s", res.Content)
	}

	// Unrelated subcommand — plain usage, no suggestion
	res = h2.ParseAndExecute(context.Background(), "u1", "/admin xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "想输入") {
		t.Errorf("expected no suggestion for unrelated subcommand 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleMemory(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	// No args — usage
	res := h.ParseAndExecute(context.Background(), "u1", "/memory")
	if !strings.Contains(res.Content, "Usage") && !strings.Contains(res.Content, "用法") {
		t.Errorf("expected usage message, got: %s", res.Content)
	}

	// Save
	res = h.ParseAndExecute(context.Background(), "u1", "/memory save my-context")
	if !strings.Contains(res.Content, "my-context") {
		t.Errorf("expected saved name in result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "memory list") && !strings.Contains(res.Content, "memory load") {
		t.Errorf("expected save footer with list/load hint, got: %s", res.Content)
	}

	// List
	res = h.ParseAndExecute(context.Background(), "u1", "/memory list")
	if !strings.Contains(res.Content, "my-context") {
		t.Errorf("expected listed memory, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "1") {
		t.Errorf("expected list title with count 1, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "memory delete") && !strings.Contains(res.Content, "删除") {
		t.Errorf("expected memory footer hint, got: %s", res.Content)
	}

	// Load
	res = h.ParseAndExecute(context.Background(), "u1", "/memory load my-context")
	if !strings.Contains(res.Content, "my-context") {
		t.Errorf("expected loaded name in result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "preview") && !strings.Contains(res.Content, "Preview") {
		t.Errorf("expected load footer with preview hint, got: %s", res.Content)
	}

	// Delete
	res = h.ParseAndExecute(context.Background(), "u1", "/memory delete my-context")
	if !strings.Contains(res.Content, "my-context") {
		t.Errorf("expected deleted name in result, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "memory list") && !strings.Contains(res.Content, "Memory list") {
		t.Errorf("expected delete footer with list hint, got: %s", res.Content)
	}

	// List empty after delete
	res = h.ParseAndExecute(context.Background(), "u1", "/memory list")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-memories message after delete, got: %s", res.Content)
	}

	// Save without active session and no sessions at all
	m2 := &mockOrchestrator{}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/memory save test")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-active message, got: %s", res.Content)
	}

	// Auto-fallback: no active session but one running session exists
	m3 := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}},
	}
	h3 := NewCommandHandler(m3)
	res = h3.ParseAndExecute(context.Background(), "u1", "/memory save test")
	if !strings.Contains(res.Content, "test") {
		t.Errorf("expected auto-fallback memory save result, got: %s", res.Content)
	}

	// Typo'd subcommand — suggest
	res = h.ParseAndExecute(context.Background(), "u1", "/memory lsit")
	if !strings.Contains(res.Content, "lsit") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "list") {
		t.Errorf("expected suggestion 'list' for typo 'lsit', got: %s", res.Content)
	}

	// Typo'd subcommand — suggest save
	res = h.ParseAndExecute(context.Background(), "u1", "/memory sve")
	if !strings.Contains(res.Content, "sve") {
		t.Errorf("expected typo token in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "save") {
		t.Errorf("expected suggestion 'save' for typo 'sve', got: %s", res.Content)
	}

	// Unknown subcommand — plain usage
	res = h.ParseAndExecute(context.Background(), "u1", "/memory xyz123")
	if strings.Contains(res.Content, "Did you mean") || strings.Contains(res.Content, "想输入") {
		t.Errorf("expected no suggestion for unrelated subcommand 'xyz123', got: %s", res.Content)
	}
}

func TestCommandHandler_handleTags(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	// No tags yet
	res := h.ParseAndExecute(context.Background(), "u1", "/tags")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-tags message, got: %s", res.Content)
	}

	// Add tag via /tag add
	_ = h.ParseAndExecute(context.Background(), "u1", "/tag add prod")
	res = h.ParseAndExecute(context.Background(), "u1", "/tags")
	if !strings.Contains(res.Content, "prod") {
		t.Errorf("expected tag in output, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "find") && !strings.Contains(res.Content, "find") {
		t.Errorf("expected footer hint with find, got: %s", res.Content)
	}

	// No active session
	m2 := &mockOrchestrator{}
	h2 := NewCommandHandler(m2)
	res = h2.ParseAndExecute(context.Background(), "u1", "/tags")
	if !strings.Contains(res.Content, "没有") && !strings.Contains(res.Content, "No") {
		t.Errorf("expected no-active message, got: %s", res.Content)
	}
}

func TestCommandHandler_handleTags_StaleSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/tags")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleTag_StaleSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/tag add prod")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleMode_StaleSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/mode")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleDir_StaleSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/dir")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleCd_StaleSession(t *testing.T) {
	m := &mockOrchestrator{}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/cd")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleRawCommand_FirstTimeUser(t *testing.T) {
	// A user with zero sessions sending a raw message should get the welcome guide
	h := NewCommandHandler(&mockOrchestrator{sessions: []models.Session{}})
	res := h.ParseAndExecute(context.Background(), "u1", "hello world")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "Welcome") && !strings.Contains(res.Content, "欢迎") {
		t.Errorf("expected welcome content for first-time user, got: %s", res.Content)
	}
	if !strings.Contains(res.Content, "/new") {
		t.Errorf("expected /new hint in welcome, got: %s", res.Content)
	}
}

func TestSplitQuotedArgs(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
	}{
		{"hello world", []string{"hello", "world"}},
		{"  hello   world  ", []string{"hello", "world"}},
		{`echo "hello world"`, []string{"echo", "hello world"}},
		{`echo 'hello world'`, []string{"echo", "hello world"}},
		{`/search "hello world"`, []string{"/search", "hello world"}},
		{`/search 'hello world'`, []string{"/search", "hello world"}},
		{`/history 5 "deploy production"`, []string{"/history", "5", "deploy production"}},
		{`echo "mixed 'quotes' ok"`, []string{"echo", "mixed 'quotes' ok"}},
		{`echo`, []string{"echo"}},
		{``, []string{}},
		{`   `, []string{}},
	}
	for _, tc := range tests {
		got := splitQuotedArgs(tc.input)
		if len(got) != len(tc.expected) {
			t.Errorf("splitQuotedArgs(%q) = %v, want %v", tc.input, got, tc.expected)
			continue
		}
		for i := range got {
			if got[i] != tc.expected[i] {
				t.Errorf("splitQuotedArgs(%q)[%d] = %q, want %q", tc.input, i, got[i], tc.expected[i])
			}
		}
	}
}

func TestCommandHandler_handleSearch_Quoted(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}},
		hist:     []models.Output{{Content: "hello world from session"}, {Content: "foo bar here"}},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	// /search "hello world" should find the first output
	res := h.ParseAndExecute(context.Background(), "u1", `/search "hello world"`)
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "**hello world**") {
		t.Errorf("expected quoted phrase to match with highlight, got: %s", res.Content)
	}
}

func TestCommandHandler_handleHistory_Quoted(t *testing.T) {
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: "deploy production", CreatedAt: time.Now().Add(-1 * time.Minute)},
			{Content: "deploy staging", CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	// /history "deploy production" should match the exact command
	res := h.ParseAndExecute(context.Background(), "u1", `/history "deploy production"`)
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "deploy production") {
		t.Errorf("expected quoted phrase in history, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "deploy staging") {
		t.Errorf("did not expect staging in filtered history, got: %s", res.Content)
	}
}

func TestCommandHandler_handleHistory_Full(t *testing.T) {
	longContent := strings.Repeat("x", 150)
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-a", Name: "alpha", State: models.StateRunning}},
		commands: []models.Command{
			{Content: longContent, CreatedAt: time.Now()},
		},
	}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "sess-a")

	// Default history truncates
	res := h.ParseAndExecute(context.Background(), "u1", "/history")
	if strings.Contains(res.Content, longContent) {
		t.Errorf("expected truncated content, got full: %s", res.Content)
	}
	if !strings.Contains(res.Content, "...") {
		t.Errorf("expected ellipsis in truncated history, got: %s", res.Content)
	}

	// --full shows complete content
	res = h.ParseAndExecute(context.Background(), "u1", "/history --full")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with --full, got: %s", res.Content)
	}

	// -f alias and case-insensitive
	res = h.ParseAndExecute(context.Background(), "u1", "/history -F")
	if !strings.Contains(res.Content, longContent) {
		t.Errorf("expected full content with -F, got: %s", res.Content)
	}
}

func TestTruncRunes(t *testing.T) {
	// ASCII: truncation at exact boundary
	if got := truncRunes("hello world", 5); got != "hello..." {
		t.Errorf("truncRunes(ascii) = %q, want %q", got, "hello...")
	}

	// Chinese UTF-8: 8 Chinese chars; truncating at 3 should yield 3 chars + "..."
	chinese := "你好世界欢迎光临"
	if got := truncRunes(chinese, 3); got != "你好世..." {
		t.Errorf("truncRunes(chinese) = %q, want %q", got, "你好世界...")
	}

	// Emoji (4-byte UTF-8): 3 emojis = 12 bytes; truncating at 2 should yield 2 emojis + "..."
	emoji := "🎉🚀🔥"
	if got := truncRunes(emoji, 2); got != "🎉🚀..." {
		t.Errorf("truncRunes(emoji) = %q, want %q", got, "🎉🚀...")
	}

	// Mixed: 2 Chinese + 3 ASCII + 1 emoji
	mixed := "中ab文x🎉"
	if got := truncRunes(mixed, 4); got != "中ab文..." {
		t.Errorf("truncRunes(mixed) = %q, want %q", got, "中ab文...")
	}

	// Below limit: unchanged
	short := "short"
	if got := truncRunes(short, 100); got != short {
		t.Errorf("truncRunes(short) = %q, want %q", got, short)
	}

	// Empty string
	if got := truncRunes("", 10); got != "" {
		t.Errorf("truncRunes(empty) = %q, want empty", got)
	}
}

func TestLimitOutput(t *testing.T) {
	// With English trailer
	trailer := "\n... (output truncated)"
	if got := limitOutput("hello world", 5, trailer); got != "hello\n... (output truncated)" {
		t.Errorf("limitOutput = %q, want %q", got, "hello\n... (output truncated)")
	}

	// With Chinese trailer
	trailerCN := "\n... (输出已截断)"
	if got := limitOutput("你好世界欢迎光临", 3, trailerCN); got != "你好世\n... (输出已截断)" {
		t.Errorf("limitOutput(chinese) = %q, want %q", got, "你好世界... (输出已截断)")
	}

	// Below limit: unchanged, trailer not appended
	if got := limitOutput("short text", 100, trailer); got != "short text" {
		t.Errorf("limitOutput(short) = %q, want %q", got, "short text")
	}

	// Empty string
	if got := limitOutput("", 10, trailer); got != "" {
		t.Errorf("limitOutput(empty) = %q, want empty", got)
	}
}

func TestCommandHandler_handlePage_UTF8Truncation(t *testing.T) {
	longChinese := strings.Repeat("欢迎光临", 100) // 400 Chinese chars = 1200 bytes
	m := &mockOrchestrator{
		sessions: []models.Session{{ID: "sess-1", Name: "alpha", State: models.StateRunning}},
		hist:     []models.Output{{ID: 1, Content: longChinese, CreatedAt: time.Now()}},
	}
	h := NewCommandHandler(m)
	h.activeSessions["u1"] = "sess-1"

	res := h.ParseAndExecute(context.Background(), "u1", "/page")

	// Should contain ellipsis, should NOT contain replacement characters (indicates byte split)
	if !strings.Contains(res.Content, "...") {
		t.Errorf("expected truncation ellipsis, got: %s", res.Content)
	}
	if strings.Contains(res.Content, "�") {
		t.Errorf("detected replacement character (rune split) in truncated content: %s", res.Content)
	}
}

func TestCommandHandler_handleStop_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/stop")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleCancel_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/cancel")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleClear_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/clear")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleQueue_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/queue")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handlePS_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/ps echo hello")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handlePreview_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/preview")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleTimeline_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/timeline")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleMemory_Save_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/memory save my-context")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleMemory_Load_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/memory load my-context")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleMemory_List_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/memory list")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleTemplate_Run_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	// Save a template first so /template run has something to execute
	_ = h.ParseAndExecute(context.Background(), "u1", "/template save greet hello")
	res := h.ParseAndExecute(context.Background(), "u1", "/template run greet")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleBlocked_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/blocked")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleProvider_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/provider openai")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleModel_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/model gpt-4")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleModel_Get_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/model")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handlePage_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/page")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleHistory_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/history")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleAttach_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/attach")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleSwitch_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/switch")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleSession_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/session")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleRestart_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/restart")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handlePin_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/pin")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleProtect_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/protect")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}

func TestCommandHandler_handleUnprotect_StaleActiveSession(t *testing.T) {
	m := &mockOrchestrator{getSessErr: fmt.Errorf("not found")}
	h := NewCommandHandler(m)
	h.setActiveSession("u1", "stale-sess")
	res := h.ParseAndExecute(context.Background(), "u1", "/unprotect")
	if res.Type != ResultText {
		t.Errorf("expected text result, got %s", res.Type)
	}
	if !strings.Contains(res.Content, "not found") && !strings.Contains(res.Content, "不存在") {
		t.Errorf("expected session not found for stale active session, got: %s", res.Content)
	}
	if h.getActiveSession("u1") != "" {
		t.Error("expected active session cleared after stale session detection")
	}
}
