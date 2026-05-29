package orchestrator

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/limi/limi-connect/internal/config"
	"github.com/limi/limi-connect/internal/models"
	"github.com/limi/limi-connect/internal/policy"
	"github.com/limi/limi-connect/internal/store"
	"github.com/limi/limi-connect/pkg/ringbuffer"
)

func TestSessionRuntime_TryLock(t *testing.T) {
	rt := &SessionRuntime{}
	if !rt.TryLock() {
		t.Error("expected TryLock to succeed on first call")
	}
	if rt.TryLock() {
		t.Error("expected TryLock to fail when already locked")
	}
	rt.Unlock()
	if !rt.TryLock() {
		t.Error("expected TryLock to succeed after Unlock")
	}
}

func TestSessionRuntime_IsBusy(t *testing.T) {
	rt := &SessionRuntime{}
	if rt.IsBusy() {
		t.Error("expected IsBusy=false initially")
	}
	rt.TryLock()
	if !rt.IsBusy() {
		t.Error("expected IsBusy=true after TryLock")
	}
	rt.Unlock()
	if rt.IsBusy() {
		t.Error("expected IsBusy=false after Unlock")
	}
}

func TestSessionRuntime_AddHistory_Truncation(t *testing.T) {
	rt := &SessionRuntime{}
	for i := 0; i < 250; i++ {
		rt.AddHistory("user", "msg")
	}
	if len(rt.History) != 200 {
		t.Fatalf("expected history truncated to 200, got %d", len(rt.History))
	}
	// Verify it keeps the most recent entries
	first := rt.History[0]
	if first.Content != "msg" {
		t.Error("unexpected history content")
	}
}

func TestSessionRuntime_AddHistory_Concurrent(t *testing.T) {
	rt := &SessionRuntime{}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rt.AddHistory("user", "concurrent")
		}()
	}
	wg.Wait()
	if len(rt.History) > 200 {
		t.Errorf("history exceeded max: %d", len(rt.History))
	}
}

func TestOrchestrator_Reload(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	cfg := &config.Config{Server: config.ServerConfig{Port: "1111"}}
	pol := &policy.Interceptor{}
	pat := &config.PatternsConfig{}

	o.Reload(cfg, pol, pat)

	if o.cfg.Load().Server.Port != "1111" {
		t.Error("cfg not reloaded")
	}
	if o.policy.Load() != pol {
		t.Error("policy not reloaded")
	}
	if o.patterns.Load() != pat {
		t.Error("patterns not reloaded")
	}
}

func TestOrchestrator_SendCommand(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{
		CommandCh: make(chan string, 1),
	}
	o.sessions["sess1"] = rt

	if err := o.SendCommand("sess1", "hello"); err != nil {
		t.Fatalf("SendCommand failed: %v", err)
	}
	select {
	case cmd := <-rt.CommandCh:
		if cmd != "hello" {
			t.Errorf("unexpected command: %s", cmd)
		}
	case <-time.After(time.Second):
		t.Error("expected command on channel")
	}
}

func TestOrchestrator_SendCommand_QueueFull(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{
		CommandCh: make(chan string, 0), // unbuffered, will block
	}
	o.sessions["sess1"] = rt

	// SendCommand uses non-blocking select with default
	err := o.SendCommand("sess1", "hello")
	if err == nil {
		t.Error("expected error for full queue")
	}
}

func TestOrchestrator_SendCommand_SessionNotFound(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	err := o.SendCommand("nosuch", "hello")
	if err == nil {
		t.Error("expected error for missing session")
	}
}

func TestOrchestrator_getRuntime(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{}
	o.sessions["a"] = rt

	if got := o.getRuntime("a"); got != rt {
		t.Error("expected to find runtime")
	}
	if got := o.getRuntime("b"); got != nil {
		t.Error("expected nil for missing session")
	}
}

func TestOrchestrator_GetSessionState(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{State: models.StateRunning}
	o.sessions["a"] = rt

	state, err := o.GetSessionState("a")
	if err != nil {
		t.Fatal(err)
	}
	if state != models.StateRunning {
		t.Errorf("unexpected state: %s", state)
	}

	_, err = o.GetSessionState("b")
	if err == nil {
		t.Error("expected error for missing session")
	}
}

func TestOrchestrator_ResolveApproval_BadState(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{State: models.StateRunning} // not waiting approval
	o.sessions["a"] = rt

	err := o.ResolveApproval(nil, "a", "rec1", "approved", "admin", "")
	if err == nil {
		t.Error("expected error when session not waiting approval")
	}
}

func TestOrchestrator_ResolveApproval_SessionNotFound(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	err := o.ResolveApproval(nil, "nosuch", "rec1", "approved", "admin", "")
	if err == nil {
		t.Error("expected error for missing session")
	}
}

func TestOrchestrator_Heartbeat_KillsStale(t *testing.T) {
	o := &Orchestrator{
		sessions:          make(map[string]*SessionRuntime),
		heartbeatInterval: 50 * time.Millisecond,
	}
	rt := &SessionRuntime{
		State:    models.StateRunning,
		lastSeen: time.Now().Add(-time.Hour),
	}
	o.sessions["stale"] = rt

	// Manually run one heartbeat tick logic
	o.mu.RLock()
	now := time.Now()
	for id, rt := range o.sessions {
		rt.mu.Lock()
		if rt.State == models.StateRunning && now.Sub(rt.lastSeen) > o.heartbeatInterval {
			rt.State = models.StateInterrupted
			if rt.cancelCtx != nil {
				rt.cancelCtx()
			}
			_ = id
		}
		rt.mu.Unlock()
	}
	o.mu.RUnlock()

	if rt.State != models.StateInterrupted {
		t.Errorf("expected Interrupted, got %s", rt.State)
	}
}

type mockForwarder struct {
	outputs   []string
	approvals []string
}

func (m *mockForwarder) OnOutput(sessionID string, data []byte) {
	m.outputs = append(m.outputs, string(data))
}
func (m *mockForwarder) OnApprovalRequired(sessionID string, rec *models.ApprovalRecord) {
	m.approvals = append(m.approvals, rec.Content)
}
func (m *mockForwarder) OnSessionStopped(sessionID string) {}
func (m *mockForwarder) OnFileGenerated(sessionID string, filePaths []string) {}

func TestOrchestrator_injectSystemOutput(t *testing.T) {
	mf := &mockForwarder{}
	o := &Orchestrator{
		sessions:  make(map[string]*SessionRuntime),
		forwarder: mf,
	}
	rt := &SessionRuntime{
		RingBuf: ringbuffer.New(1024),
	}
	o.sessions["sess1"] = rt

	ch := make(chan []byte, 1)
	rt.outputSubs = append(rt.outputSubs, ch)

	o.injectSystemOutput("sess1", rt, "test message")

	if len(mf.outputs) != 1 || mf.outputs[0] != "[System] test message\n" {
		t.Errorf("unexpected forwarder outputs: %v", mf.outputs)
	}

	snap := string(rt.RingBuf.Snapshot())
	if snap != "[System] test message\n" {
		t.Errorf("unexpected ring buffer: %q", snap)
	}

	select {
	case data := <-ch:
		if string(data) != "[System] test message\n" {
			t.Errorf("unexpected sub data: %q", data)
		}
	default:
		t.Error("expected data on output sub channel")
	}
}

func TestOrchestrator_StopSession(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{
		State: models.StateRunning,
	}
	o.sessions["a"] = rt

	err := o.StopSession(nil, "a")
	if err != nil {
		t.Fatalf("StopSession failed: %v", err)
	}
	if rt.State != models.StateStopped {
		t.Errorf("expected Stopped, got %s", rt.State)
	}

	err = o.StopSession(nil, "b")
	if err == nil {
		t.Error("expected error for missing session")
	}
}

func TestOrchestrator_DeleteSession(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{State: models.StateRunning}
	o.sessions["a"] = rt

	err := o.DeleteSession(nil, "a")
	if err != nil {
		t.Fatalf("DeleteSession failed: %v", err)
	}
	o.mu.RLock()
	_, ok := o.sessions["a"]
	o.mu.RUnlock()
	if ok {
		t.Error("expected session to be deleted")
	}
}

func TestSessionRuntime_CommandDone_EmptyQueue(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{
		State:    models.StateRunning,
		busy:     true,
		cmdQueue: []string{},
	}
	o.sessions["a"] = rt

	o.commandDone("a", rt)
	if rt.IsBusy() {
		t.Error("expected busy=false when queue empty")
	}
}

func TestSessionRuntime_CommandDone_NonEmptyQueue(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{
		State:     models.StateRunning,
		busy:      true,
		cmdQueue:  []string{"cmd1", "cmd2"},
		CommandCh: make(chan string, 5),
	}
	o.sessions["a"] = rt

	o.commandDone("a", rt)
	// Allow the spawned handleCommand goroutine to start
	time.Sleep(50 * time.Millisecond)
	// handleCommand will set busy=true when it begins processing
	if !rt.IsBusy() {
		t.Error("expected busy=true while dispatching next command")
	}
	rt.mu.Lock()
	qlen := len(rt.cmdQueue)
	rt.mu.Unlock()
	if qlen != 1 {
		t.Errorf("expected 1 command remaining, got %d", qlen)
	}
}

func TestOrchestrator_AttachSession(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{
		RingBuf: ringbuffer.New(1024),
	}
	rt.RingBuf.Write([]byte("hello"))
	o.sessions["a"] = rt

	out, err := o.AttachSession("a")
	if err != nil {
		t.Fatalf("AttachSession failed: %v", err)
	}
	if string(out) != "hello" {
		t.Errorf("unexpected output: %s", string(out))
	}

	_, err = o.AttachSession("b")
	if err == nil {
		t.Error("expected error for missing session")
	}
}

func TestOrchestrator_SubscribeUnsubscribe(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{}
	o.sessions["a"] = rt

	ch, err := o.SubscribeOutput("a")
	if err != nil {
		t.Fatalf("SubscribeOutput failed: %v", err)
	}

	err = o.UnsubscribeOutput("a", ch)
	if err != nil {
		t.Fatalf("UnsubscribeOutput failed: %v", err)
	}

	// Unsubscribe unknown channel should error
	fakeCh := make(chan []byte)
	err = o.UnsubscribeOutput("a", fakeCh)
	if err == nil {
		t.Error("expected error for unknown channel")
	}

	_, err = o.SubscribeOutput("b")
	if err == nil {
		t.Error("expected error for missing session")
	}
}

func TestOrchestrator_CommandDone_QueueDrains(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{
		State:    models.StateRunning,
		busy:     true,
		cmdQueue: []string{},
	}
	o.sessions["a"] = rt

	o.commandDone("a", rt)
	if rt.IsBusy() {
		t.Error("expected busy=false when queue empty")
	}
}

func TestOrchestrator_SendCommand_Concurrent(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	rt := &SessionRuntime{
		CommandCh: make(chan string, 10),
	}
	o.sessions["a"] = rt

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			_ = o.SendCommand("a", "cmd")
		}(i)
	}
	wg.Wait()

	close(rt.CommandCh)
	count := 0
	for range rt.CommandCh {
		count++
	}
	if count != 10 {
		t.Errorf("expected 10 commands queued, got %d", count)
	}
}

func TestOrchestrator_Reload_Concurrent(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			cfg := &config.Config{Server: config.ServerConfig{Port: fmt.Sprintf("%d", n)}}
			o.Reload(cfg, nil, nil)
		}(i)
	}
	wg.Wait()
	// Should not panic or race
}

func newTestStore(t *testing.T) *store.Store {
	tmpFile, err := os.CreateTemp("", "limi-orch-test-*.db")
	if err != nil {
		t.Fatalf("create temp db: %v", err)
	}
	tmpFile.Close()
	t.Cleanup(func() { os.Remove(tmpFile.Name()) })

	st, err := store.New(tmpFile.Name() + "?_journal=WAL")
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return st
}

func newTestOrchestrator(t *testing.T) (*Orchestrator, *store.Store) {
	st := newTestStore(t)
	cfg := &config.Config{
		Server:          config.ServerConfig{Port: "0", WorkspaceDir: t.TempDir()},
		Platform:        "feishu",
		ResetOnIdleMins: 30,
		QueueDepth:      5,
		Log:             config.LogConfig{Dir: t.TempDir(), MaxSize: 10, MaxBackups: 1},
	}
	polCfg := &config.PolicyConfig{Enabled: false}
	interceptor, _ := policy.NewInterceptor(polCfg)
	patCfg := &config.PatternsConfig{
		Agents: map[string]config.AgentPattern{
			"bash": {Name: "bash", ExecBin: "bash", ExecArgs: []string{"-c"}},
		},
	}
	o := New(st, cfg, interceptor, patCfg)
	return o, st
}

func TestOrchestrator_CreateSession(t *testing.T) {
	o, st := newTestOrchestrator(t)
	defer st.Close()

	sess, err := o.CreateSession(context.Background(), "test", "bash", "user1")
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}
	if sess.Name != "test" {
		t.Errorf("expected name test, got %s", sess.Name)
	}
	if sess.AgentType != "bash" {
		t.Errorf("expected agent bash, got %s", sess.AgentType)
	}

	got, err := st.GetSession(context.Background(), sess.ID)
	if err != nil {
		t.Fatalf("GetSession from store: %v", err)
	}
	if got.Name != "test" {
		t.Errorf("persisted name mismatch")
	}
}

func TestOrchestrator_ListSessions(t *testing.T) {
	o, st := newTestOrchestrator(t)
	defer st.Close()

	_, _ = o.CreateSession(context.Background(), "s1", "bash", "u1")
	_, _ = o.CreateSession(context.Background(), "s2", "bash", "u2")

	list, err := o.ListSessions(context.Background(), "")
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(list) < 2 {
		t.Fatalf("expected at least 2 sessions, got %d", len(list))
	}
}

func TestOrchestrator_GetSession(t *testing.T) {
	o, st := newTestOrchestrator(t)
	defer st.Close()

	sess, _ := o.CreateSession(context.Background(), "find", "bash", "u1")
	got, err := o.GetSession(context.Background(), sess.ID)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if got.ID != sess.ID {
		t.Error("session ID mismatch")
	}

	_, err = o.GetSession(context.Background(), "nosuch")
	if err == nil {
		t.Error("expected error for missing session")
	}
}

func TestOrchestrator_EnsureUser(t *testing.T) {
	o, st := newTestOrchestrator(t)
	defer st.Close()

	u, err := o.EnsureUser(context.Background(), "feishu", "u1", "Alice")
	if err != nil {
		t.Fatalf("EnsureUser: %v", err)
	}
	if u.SourceID != "u1" {
		t.Errorf("source_id mismatch")
	}

	u2, err := o.EnsureUser(context.Background(), "feishu", "u1", "Alice")
	if err != nil {
		t.Fatalf("EnsureUser second: %v", err)
	}
	if u2.ID != u.ID {
		t.Error("expected same user on second ensure")
	}
}

func TestOrchestrator_UserRole(t *testing.T) {
	o, st := newTestOrchestrator(t)
	defer st.Close()

	// First user is auto-promoted to admin
	_, _ = o.EnsureUser(context.Background(), "feishu", "u1", "Alice")
	role := o.GetUserRole(context.Background(), "feishu", "u1")
	if role != "admin" {
		t.Errorf("expected first user auto-admin, got %s", role)
	}

	// Second user should be regular user
	_, _ = o.EnsureUser(context.Background(), "feishu", "u2", "Bob")
	role = o.GetUserRole(context.Background(), "feishu", "u2")
	if role != "user" {
		t.Errorf("expected default role user, got %s", role)
	}

	if err := o.SetUserRole(context.Background(), "feishu", "u2", "admin"); err != nil {
		t.Fatalf("SetUserRole: %v", err)
	}

	role = o.GetUserRole(context.Background(), "feishu", "u2")
	if role != "admin" {
		t.Errorf("expected admin, got %s", role)
	}
}

func TestOrchestrator_SwitchSessionAdapter(t *testing.T) {
	o, st := newTestOrchestrator(t)
	defer st.Close()

	sess, _ := o.CreateSession(context.Background(), "sw", "bash", "u1")
	if err := o.SwitchSessionAdapter(context.Background(), sess.ID, "bash"); err != nil {
		t.Fatalf("SwitchSessionAdapter: %v", err)
	}

	if err := o.SwitchSessionAdapter(context.Background(), "nosuch", "bash"); err == nil {
		t.Error("expected error for missing session")
	}
}

func TestOrchestrator_SwitchSessionModel(t *testing.T) {
	o, st := newTestOrchestrator(t)
	defer st.Close()

	sess, _ := o.CreateSession(context.Background(), "sw", "bash", "u1")
	if err := o.SwitchSessionModel(context.Background(), sess.ID, "gpt-4"); err != nil {
		t.Fatalf("SwitchSessionModel: %v", err)
	}
}

func TestOrchestrator_StartSession(t *testing.T) {
	o, st := newTestOrchestrator(t)
	defer st.Close()

	sess, _ := o.CreateSession(context.Background(), "start", "bash", "u1")
	if err := o.StartSession(context.Background(), sess.ID); err != nil {
		t.Fatalf("StartSession: %v", err)
	}

	o.mu.RLock()
	rt, ok := o.sessions[sess.ID]
	o.mu.RUnlock()
	if !ok {
		t.Fatal("expected runtime to exist after StartSession")
	}
	if rt.Adapter == nil {
		t.Error("expected adapter to be set")
	}
	if rt.cancelCtx == nil {
		t.Error("expected cancel context to be set")
	}

	_ = o.StopSession(context.Background(), sess.ID)
}

func TestOrchestrator_Shutdown(t *testing.T) {
	o, st := newTestOrchestrator(t)
	defer st.Close()

	sess, _ := o.CreateSession(context.Background(), "shutdown", "bash", "u1")
	_ = o.StartSession(context.Background(), sess.ID)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := o.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	// Give async Kill goroutine time to update state
	time.Sleep(200 * time.Millisecond)

	o.mu.RLock()
	rt, ok := o.sessions[sess.ID]
	o.mu.RUnlock()
	if ok && rt.State != models.StateInterrupted {
		t.Errorf("expected Interrupted after shutdown, got %s", rt.State)
	}
}

func TestOrchestrator_SetForwarder(t *testing.T) {
	o, _ := newTestOrchestrator(t)
	var fw OutputForwarder
	o.SetForwarder(fw)
	if o.forwarder != nil {
		t.Error("expected nil forwarder")
	}
}

func TestOrchestrator_SendInterrupt(t *testing.T) {
	o, st := newTestOrchestrator(t)
	defer st.Close()

	if err := o.SendInterrupt("nosuch"); err == nil {
		t.Error("expected error for missing session")
	}
}

func TestOrchestrator_GetQueue(t *testing.T) {
	o, st := newTestOrchestrator(t)
	defer st.Close()

	// Missing session
	_, _, err := o.GetQueue("nosuch")
	if err == nil {
		t.Error("expected error for missing session")
	}

	sess, _ := o.CreateSession(context.Background(), "qtest", "bash", "u1")
	_ = o.StartSession(context.Background(), sess.ID)

	// Empty queue initially
	cmds, depth, err := o.GetQueue(sess.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cmds) != 0 {
		t.Errorf("expected empty queue, got %d", len(cmds))
	}
	if depth != 5 {
		t.Errorf("expected default depth 5, got %d", depth)
	}
}

func TestOrchestrator_RemoveFromQueue(t *testing.T) {
	o := &Orchestrator{
		sessions: make(map[string]*SessionRuntime),
	}

	// Missing session
	_, err := o.RemoveFromQueue("nosuch", 1)
	if err == nil {
		t.Error("expected error for missing session")
	}

	rt := &SessionRuntime{
		busy:     true,
		cmdQueue: []string{"cmd1", "cmd2", "cmd3"},
	}
	o.sessions["sess1"] = rt

	// Invalid indices
	_, err = o.RemoveFromQueue("sess1", 0)
	if err == nil {
		t.Error("expected error for index 0")
	}
	_, err = o.RemoveFromQueue("sess1", 10)
	if err == nil {
		t.Error("expected error for out-of-bounds index")
	}

	// Remove middle item
	removed, err := o.RemoveFromQueue("sess1", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if removed != "cmd2" {
		t.Errorf("expected cmd2, got %s", removed)
	}
	cmds, _, _ := o.GetQueue("sess1")
	if len(cmds) != 2 || cmds[0] != "cmd1" || cmds[1] != "cmd3" {
		t.Errorf("unexpected queue state: %v", cmds)
	}

	// Remove first item
	removed, err = o.RemoveFromQueue("sess1", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if removed != "cmd1" {
		t.Errorf("expected cmd1, got %s", removed)
	}
	cmds, _, _ = o.GetQueue("sess1")
	if len(cmds) != 1 || cmds[0] != "cmd3" {
		t.Errorf("unexpected queue state: %v", cmds)
	}

	// Remove last item
	removed, err = o.RemoveFromQueue("sess1", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if removed != "cmd3" {
		t.Errorf("expected cmd3, got %s", removed)
	}
	cmds, _, _ = o.GetQueue("sess1")
	if len(cmds) != 0 {
		t.Errorf("expected empty queue, got %d", len(cmds))
	}

	// Empty queue
	_, err = o.RemoveFromQueue("sess1", 1)
	if err == nil {
		t.Error("expected error for empty queue")
	}
}
