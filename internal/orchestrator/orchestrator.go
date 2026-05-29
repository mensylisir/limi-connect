package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/limi/limi-connect/internal/adapter"
	_ "github.com/limi/limi-connect/internal/adapter/providers"
	"github.com/limi/limi-connect/internal/config"
	"github.com/limi/limi-connect/internal/heartbeat"
	"github.com/limi/limi-connect/internal/hooks"
	"github.com/limi/limi-connect/internal/metrics"
	"github.com/limi/limi-connect/internal/models"
	"github.com/limi/limi-connect/internal/policy"
	"github.com/limi/limi-connect/internal/runtime"
	"github.com/limi/limi-connect/internal/store"
	"github.com/limi/limi-connect/pkg/recover"
	"github.com/limi/limi-connect/pkg/ringbuffer"
	"github.com/limi/limi-connect/pkg/terminal"
)

// OutputForwarder 输出转发器回调
type OutputForwarder interface {
	OnOutput(sessionID string, data []byte)
	OnApprovalRequired(sessionID string, rec *models.ApprovalRecord)
	OnSessionStopped(sessionID string)
	OnFileGenerated(sessionID string, filePaths []string)
}

// Orchestrator 会话编排器
type Orchestrator struct {
	store             *store.Store
	cfg               atomic.Pointer[config.Config]
	policy            atomic.Pointer[policy.Interceptor]
	patterns          atomic.Pointer[config.PatternsConfig]
	sessions          map[string]*SessionRuntime
	mu                sync.RWMutex
	heartbeatInterval time.Duration
	forwarder         OutputForwarder
	hbMon             *heartbeat.Monitor
	hooks             *hooks.Hooks
	defaultProject    string // 全局默认项目（简化版）
	recoveryNotified  bool   // after-restart recovery notification sent once to all sessions
}

// SessionRuntime 单个会话的运行时状态
type SessionRuntime struct {
	Session      *models.Session
	PTY          runtime.PTYManager
	Adapter      adapter.AgentAdapter
	RingBuf      *ringbuffer.RingBuffer
	State        models.SessionState
	CommandCh    chan string
	PendingCmd   string         // 等待审批的命令
	busy         bool           // 当前是否正有命令在执行
	cmdQueue     []string       // 命令队列（busy 时排队）
	History      []HistoryEntry // 对话历史
	mu           sync.Mutex
	lastSeen     time.Time
	lastOutputAt time.Time
	cancelCtx    context.CancelFunc
	ctx          context.Context
	outputSubs   []chan []byte
	knownFiles   map[string]struct{} // 已扫描的工作区文件（用于附件自动回传）
	idleWarned   bool                // 本次空闲周期内是否已发送过即将 auto-stop 的警告
}

// HistoryEntry 对话记录
type HistoryEntry struct {
	Role      string    `json:"role"` // user, agent, system
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
}

// TryLock 尝试获取会话锁，防止并发命令竞争
func (rt *SessionRuntime) TryLock() bool {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.busy {
		return false
	}
	rt.busy = true
	return true
}

func (rt *SessionRuntime) Unlock() {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.busy = false
}

func (rt *SessionRuntime) IsBusy() bool {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.busy
}

// toSnapshot creates a serializable state snapshot. Caller must NOT hold rt.mu.
func (rt *SessionRuntime) toSnapshot() *models.SessionStateSnapshot {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.toSnapshotLocked()
}

// toSnapshotLocked creates a serializable state snapshot. Caller MUST hold rt.mu.
func (rt *SessionRuntime) toSnapshotLocked() *models.SessionStateSnapshot {
	snap := &models.SessionStateSnapshot{
		SessionID:  rt.Session.ID,
		State:      rt.State,
		Busy:       rt.busy,
		PendingCmd: rt.PendingCmd,
		CmdQueue:   append([]string(nil), rt.cmdQueue...),
		UpdatedAt:  time.Now(),
	}
	for _, h := range rt.History {
		snap.History = append(snap.History, models.HistorySnapshot{
			Role:      h.Role,
			Content:   h.Content,
			Timestamp: h.Timestamp,
		})
	}
	return snap
}

// AddHistory 添加历史记录
func (rt *SessionRuntime) AddHistory(role, content string) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.History = append(rt.History, HistoryEntry{
		Role:      role,
		Content:   content,
		Timestamp: time.Now(),
	})
	// 限制历史长度防止内存无限增长
	if len(rt.History) > 200 {
		rt.History = rt.History[len(rt.History)-200:]
	}
}

// New 创建编排器，启动时恢复上次未正确关闭的会话
func New(st *store.Store, cfg *config.Config, pol *policy.Interceptor, patterns *config.PatternsConfig) *Orchestrator {
	o := &Orchestrator{
		store:             st,
		sessions:          make(map[string]*SessionRuntime),
		heartbeatInterval: 10 * time.Minute,
		defaultProject:    "default",
	}
	o.cfg.Store(cfg)
	o.policy.Store(pol)
	o.patterns.Store(patterns)
	recover.GoNamed("heartbeatLoop", func() { o.heartbeatLoop() })
	o.recoverSessions()
	// Startup maintenance: prune old session outputs to prevent unbounded DB growth.
	if o.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		keepDays := cfg.OutputKeepDays
		if keepDays <= 0 {
			keepDays = 30
		}
		if n, err := o.store.PruneOutputs(ctx, keepDays); err != nil {
			slog.Warn("startup output prune failed", "error", err)
		} else if n > 0 {
			slog.Info("startup output prune completed", "rows_deleted", n, "keep_days", keepDays)
		}
		cancel()
	}
	return o
}

func (o *Orchestrator) persistState(sessID string, rt *SessionRuntime) {
	if o.store == nil {
		return
	}
	snap := rt.toSnapshot()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := o.store.SaveSessionState(ctx, snap); err != nil {
		slog.Warn("persist session state failed", "session_id", sessID, "error", err)
	}
}

func (o *Orchestrator) persistStateLocked(sessID string, rt *SessionRuntime) {
	if o.store == nil {
		return
	}
	snap := rt.toSnapshotLocked()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := o.store.SaveSessionState(ctx, snap); err != nil {
		slog.Warn("persist session state failed", "session_id", sessID, "error", err)
	}
}

func (o *Orchestrator) deleteState(sessID string) {
	if o.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = o.store.DeleteSessionState(ctx, sessID)
}

// recoverSessions 启动时恢复上次未正常关闭的会话
// Running -> 重新启动 PTY；Idle/WaitingApproval -> 恢复运行时但不启动 PTY
func (o *Orchestrator) recoverSessions() {
	ctx := context.Background()
	allSessions, err := o.store.ListSessions(ctx, "")
	if err != nil {
		slog.Error("recover sessions failed", "error", err)
		return
	}
	for _, sess := range allSessions {
		if sess.State == models.StateStopped || sess.State == models.StateInterrupted {
			continue
		}
		adapt, err := adapter.New(sess.AgentType, o.patterns.Load())
		if err != nil {
			slog.Error("recover session failed", "session_id", sess.ID, "error", err)
			_ = o.store.UpdateSessionState(ctx, sess.ID, models.StateInterrupted)
			continue
		}
		adapt.SetMode(sess.Mode)
		rt := &SessionRuntime{
			Session:      &sess,
			Adapter:      adapt,
			State:        models.StateIdle,
			RingBuf:      ringbuffer.New(64 * 1024),
			CommandCh:    make(chan string, 1),
			lastSeen:     time.Now(),
			lastOutputAt: time.Now(),
			knownFiles:   make(map[string]struct{}),
		}

		// Restore persisted runtime state (history, cmdQueue, busy, pendingCmd)
		if snap, err := o.store.GetSessionState(ctx, sess.ID); err == nil && snap != nil {
			rt.State = snap.State
			rt.busy = snap.Busy
			rt.PendingCmd = snap.PendingCmd
			rt.cmdQueue = append([]string(nil), snap.CmdQueue...)
			for _, h := range snap.History {
				rt.History = append(rt.History, HistoryEntry{
					Role:      h.Role,
					Content:   h.Content,
					Timestamp: h.Timestamp,
				})
			}
		}

		switch sess.State {
		case models.StateRunning:
			rt.mu.Lock()
			// State was restored above; temporarily set Idle so startSessionLocked can proceed, then restore.
			wasState := rt.State
			wasBusy := rt.busy
			wasQueue := append([]string(nil), rt.cmdQueue...)
			wasPending := rt.PendingCmd
			if err := o.startSessionLocked(ctx, sess.ID, rt); err != nil {
				rt.mu.Unlock()
				slog.Error("recover session start failed", "session_id", sess.ID, "error", err)
				_ = o.store.UpdateSessionState(ctx, sess.ID, models.StateInterrupted)
				continue
			}
			// Restore persistent runtime state after PTY starts
			rt.State = wasState
			rt.busy = wasBusy
			rt.cmdQueue = wasQueue
			rt.PendingCmd = wasPending
			rt.mu.Unlock()
		case models.StateIdle:
			// 仅注册运行时，等待用户 /attach 或 StartSession
		case models.StateWaitingApproval:
			rt.State = models.StateWaitingApproval
		case models.StateStopped:
			continue
		case models.StateInterrupted:
			continue
		}
		o.mu.Lock()
		o.sessions[sess.ID] = rt
		o.mu.Unlock()
		slog.Info("recovered session", "session_id", sess.ID, "name", sess.Name, "state", rt.State, "queue", len(rt.cmdQueue), "history", len(rt.History))
	}
	o.updateActiveSessions()
}

// Shutdown 优雅关闭：停止所有活跃会话的 PTY 并释放资源
func (o *Orchestrator) Shutdown(ctx context.Context) error {
	o.mu.Lock()
	var wg sync.WaitGroup
	for id, rt := range o.sessions {
		rt.mu.Lock()
		if rt.PTY != nil {
			rt.State = models.StateInterrupted
			if rt.Session != nil {
				rt.Session.State = models.StateInterrupted
			}
			wg.Add(1)
			recover.GoNamed("sessionKill", func() {
				defer wg.Done()
				rt.PTY.Kill()
				_ = o.store.UpdateSessionState(ctx, id, models.StateInterrupted)
			})
		}
		if rt.cancelCtx != nil {
			rt.cancelCtx()
		}
		rt.mu.Unlock()
	}
	o.mu.Unlock()

	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		slog.Warn("shutdown timeout: some sessions force-killed")
	}
	o.updateActiveSessions()
	return nil
}

// SetForwarder 设置输出转发器
func (o *Orchestrator) SetForwarder(f OutputForwarder) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.forwarder = f

	// 如果是重启后恢复的 WaitingApproval 会话，重新推送审批通知到新 forwarder
	if f == nil || o.store == nil {
		return
	}
	ctx := context.Background()
	for id, rt := range o.sessions {
		if rt.State == models.StateWaitingApproval {
			if rec, err := o.store.GetPendingApproval(ctx, id); err == nil && rec != nil {
				f.OnApprovalRequired(id, rec)
			}
		}
	}
	// Send once-only recovery notification after restart so users know service is back.
	if !o.recoveryNotified {
		for id, rt := range o.sessions {
			if rt.State == models.StateStopped || rt.State == models.StateInterrupted {
				continue
			}
			f.OnOutput(id, []byte("[System] Service has recovered and your session has been restored.\n"))
		}
		o.recoveryNotified = true
	}
}

// SetHooks injects the lifecycle-hooks dispatcher.
func (o *Orchestrator) SetHooks(h *hooks.Hooks) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.hooks = h
}

// SetHeartbeatMonitor 设置心跳监控器，用于持久化运行时状态
func (o *Orchestrator) SetHeartbeatMonitor(hb *heartbeat.Monitor) {
	o.hbMon = hb
}

func (o *Orchestrator) updateActiveSessions() {
	o.mu.RLock()
	n := len(o.sessions)
	o.mu.RUnlock()
	metrics.ActiveSessions.Set(float64(n))
	if o.hbMon != nil {
		o.hbMon.SetActiveSessions(n)
	}
}

// CreateSession 创建新会话（自动关联默认项目）
func (o *Orchestrator) CreateSession(ctx context.Context, name, agentType, createdBy string) (*models.Session, error) {
	maxSess := o.cfg.Load().MaxSessionsPerUser
	if maxSess > 0 {
		count, err := o.store.CountUserSessions(ctx, createdBy)
		if err != nil {
			return nil, fmt.Errorf("check session limit: %w", err)
		}
		if count >= maxSess {
			return nil, fmt.Errorf("session limit reached: max %d sessions per user", maxSess)
		}
	}
	adapt, err := adapter.New(agentType, o.patterns.Load())
	if err != nil {
		return nil, err
	}

	if err := adapt.Probe(); err != nil {
		return nil, fmt.Errorf("agent probe failed: %w", err)
	}

	sessID := uuid.New().String()

	o.mu.RLock()
	projName := o.defaultProject
	o.mu.RUnlock()

	// 根据项目决定工作目录
	var wsDir string
	proj, _ := o.store.GetProject(ctx, projName)
	if proj != nil && proj.WorkspaceDir != "" {
		wsDir = filepath.Join(proj.WorkspaceDir, sessID)
	} else {
		wsDir = filepath.Join(o.cfg.Load().Server.WorkspaceDir, sessID)
	}
	if err := os.MkdirAll(wsDir, 0755); err != nil {
		return nil, fmt.Errorf("create workspace: %w", err)
	}

	sess := &models.Session{
		ID:          sessID,
		Name:        name,
		ProjectName: projName,
		State:       models.StateIdle,
		Workspace:   wsDir,
		AgentType:   agentType,
		CreatedBy:   createdBy,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
		LastSeen:    time.Now(),
		Mode:        "default",
	}

	if err := o.store.CreateSession(ctx, sess); err != nil {
		return nil, fmt.Errorf("save session: %w", err)
	}

	rt := &SessionRuntime{
		Session:      sess,
		Adapter:      adapt,
		State:        models.StateIdle,
		RingBuf:      ringbuffer.New(64 * 1024), // 64KB ring buffer
		CommandCh:    make(chan string, 1),
		lastSeen:     time.Now(),
		lastOutputAt: time.Now(),
		knownFiles:   make(map[string]struct{}),
	}

	o.mu.Lock()
	o.sessions[sessID] = rt
	o.mu.Unlock()
	o.updateActiveSessions()

	if o.hooks != nil {
		o.hooks.Fire(ctx, hooks.EventSession, map[string]string{
			"session_id":   sessID,
			"name":         name,
			"agent_type":   agentType,
			"created_by":   createdBy,
			"project_name": projName,
			"event":        "created",
		})
	}

	return sess, nil
}

// StartSession 启动 Agent 进程
func (o *Orchestrator) StartSession(ctx context.Context, sessID string) error {
	o.mu.RLock()
	rt, ok := o.sessions[sessID]
	o.mu.RUnlock()
	if !ok {
		return fmt.Errorf("session not found: %s", sessID)
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()

	if rt.State != models.StateIdle {
		return fmt.Errorf("session not idle, current state: %s", rt.State)
	}

	return o.startSessionLocked(ctx, sessID, rt)
}

// startSessionLocked assumes caller holds rt.mu and rt.State is Idle.
func (o *Orchestrator) startSessionLocked(ctx context.Context, sessID string, rt *SessionRuntime) error {
	bin, args := rt.Adapter.GetExecConfig()
	cfg := o.cfg.Load()
	ptyMgr := runtime.NewManager(cfg.Log.Dir, 64*1024, cfg.Log.MaxSize, cfg.Log.MaxBackups)
	ptyMgr.SetID(sessID)

	var runAsUser string
	var projEnv map[string]string
	if proj, _ := o.store.GetProject(ctx, rt.Session.ProjectName); proj != nil {
		runAsUser = proj.RunAsUser
	}
	if cfg != nil {
		for _, p := range cfg.Projects {
			if p.Name == rt.Session.ProjectName {
				projEnv = p.Env
				break
			}
		}
	}

	if err := ptyMgr.Start(bin, args, rt.Session.Workspace, runAsUser, projEnv); err != nil {
		return fmt.Errorf("start pty: %w", err)
	}

	rt.PTY = ptyMgr
	rt.State = models.StateRunning
	rt.Session.State = models.StateRunning
	rt.Session.PID = ptyMgr.PID()

	// Apply stored permission mode to the running agent.
	if rt.Session.Mode == "yolo" && rt.Adapter != nil {
		_ = rt.PTY.Write([]byte("/yolo\n"))
	}

	if err := o.store.UpdateSessionPID(ctx, sessID, ptyMgr.PID()); err != nil {
		slog.Warn("update session pid", "session_id", sessID, "error", err)
	}
	if err := o.store.UpdateSessionState(ctx, sessID, models.StateRunning); err != nil {
		slog.Warn("update session state", "session_id", sessID, "error", err)
	}
	o.persistStateLocked(sessID, rt)

	// 预填充工作区已有文件，避免启动前文件被当作新生成
	if entries, err := os.ReadDir(rt.Session.Workspace); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				rt.knownFiles[e.Name()] = struct{}{}
			}
		}
	}

	// 启动会话 goroutine
	ctx2, cancel := context.WithCancel(context.Background())
	rt.ctx = ctx2
	rt.cancelCtx = cancel
	recover.GoNamed("sessionLoop", func() { o.sessionLoop(sessID, rt) })
	// 启动 PTY 输出读取循环
	recover.GoNamed("ptyReadLoop", func() { o.ptyReadLoop(sessID, rt) })

	if o.hooks != nil {
		o.hooks.Fire(ctx, hooks.EventSession, map[string]string{
			"session_id": sessID,
			"event":      "started",
		})
	}

	return nil
}

// sessionLoop 会话主循环：处理命令、心跳
func (o *Orchestrator) sessionLoop(sessID string, rt *SessionRuntime) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-rt.ctx.Done():
			return

		case cmd, ok := <-rt.CommandCh:
			if !ok {
				return
			}
			o.handleCommand(sessID, rt, cmd)

		case <-ticker.C:
			rt.mu.Lock()
			rt.lastSeen = time.Now()
			rt.mu.Unlock()
			_ = o.store.UpdateSessionLastSeen(context.Background(), sessID)
			o.scanWorkspaceFiles(sessID, rt)
		}
	}
}

func (o *Orchestrator) scanWorkspaceFiles(sessID string, rt *SessionRuntime) {
	wsPath := rt.Session.Workspace
	if wsPath == "" {
		return
	}
	entries, err := os.ReadDir(wsPath)
	if err != nil {
		return
	}

	rt.mu.Lock()
	var newFiles []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if _, ok := rt.knownFiles[name]; !ok {
			rt.knownFiles[name] = struct{}{}
			newFiles = append(newFiles, filepath.Join(wsPath, name))
		}
	}
	rt.mu.Unlock()

	if len(newFiles) > 0 && o.forwarder != nil {
		o.forwarder.OnFileGenerated(sessID, newFiles)
	}
}

// ptyReadLoop 读取 PTY 输出并分发
func (o *Orchestrator) ptyReadLoop(sessID string, rt *SessionRuntime) {
	if rt.PTY == nil {
		return
	}

	cleaner := terminal.NewCleaner()
	var buf strings.Builder
	flushTicker := time.NewTicker(500 * time.Millisecond)
	defer flushTicker.Stop()

	readCh := rt.PTY.ReadStream()

	for {
		select {
		case <-rt.ctx.Done():
			return
		case <-flushTicker.C:
			if buf.Len() > 0 {
				o.processOutputChunk(sessID, rt, buf.String())
				buf.Reset()
			}
		case data, ok := <-readCh:
			if !ok {
				return
			}
			cleaned := cleaner.Process(data)
			if len(cleaned) > 0 {
				buf.Write(cleaned)
			}
		}
	}
}

var thinkingRe = regexp.MustCompile(`(?s)<thinking>.*?</thinking>`)

func (o *Orchestrator) filterOutput(raw string) string {
	cfg := o.cfg.Load()
	disp := cfg.Display

	switch disp.Mode {
	case "compact", "quiet":
		// 完全移除 thinking 块
		raw = thinkingRe.ReplaceAllString(raw, "")
	default:
		// full 模式下仅截断过长 thinking
		raw = thinkingRe.ReplaceAllStringFunc(raw, func(m string) string {
			if disp.ThinkingMaxLen > 0 && len(m) > disp.ThinkingMaxLen+20 {
				return m[:disp.ThinkingMaxLen+10] + "...[truncated]..." + m[len(m)-7:]
			}
			return m
		})
	}

	return strings.TrimSpace(raw)
}

func (o *Orchestrator) processOutputChunk(sessID string, rt *SessionRuntime, output string) {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	rt.lastOutputAt = time.Now()

	filtered := o.filterOutput(output)

	// 转发给外部订阅者（按 display 设置过滤后）
	if o.forwarder != nil {
		o.forwarder.OnOutput(sessID, []byte(filtered))
	}

	// 持久化非空原始输出到历史记录（保留完整数据供 replay）
	if len(strings.TrimSpace(output)) > 5 {
		go func(id, out string) {
			_ = o.store.CreateOutput(context.Background(), id, out)
		}(sessID, output)
	}

	for _, sub := range rt.outputSubs {
		select {
		case sub <- []byte(filtered):
		default:
		}
	}

	// 检查 Agent 输出是否触发审批（仅在 Running 状态时，yolo 模式跳过）
	if rt.State != models.StateRunning {
		return
	}
	if rt.Session.Mode == "yolo" {
		return
	}

	agentPattern, ok := o.patterns.Load().Agents[rt.Session.AgentType]
	if !ok {
		agentPattern = o.patterns.Load().Agents["shell"]
	}
	res := o.policy.Load().CheckOutputPatterns(output, agentPattern.ApprovalPatterns)
	if !res.Allowed && res.RequiresApproval {
		rt.State = models.StateWaitingApproval
		rt.PendingCmd = "" // L2 语义拦截：审批通过后发送单个回车让 Agent 继续
		if err := o.store.UpdateSessionState(context.Background(), sessID, models.StateWaitingApproval); err != nil {
			slog.Warn("update session state", "session_id", sessID, "error", err)
		}

		rec := &models.ApprovalRecord{
			ID:          uuid.New().String(),
			SessionID:   sessID,
			Content:     output,
			Status:      "pending",
			RequestedBy: rt.Session.CreatedBy,
			CreatedAt:   time.Now(),
		}
		if err := o.store.CreateApprovalRecord(context.Background(), rec); err != nil {
			slog.Warn("create approval record", "session_id", sessID, "error", err)
		}

		if o.forwarder != nil {
			o.forwarder.OnApprovalRequired(sessID, rec)
		}

		if o.hooks != nil {
			o.hooks.Fire(context.Background(), hooks.EventPermission, map[string]string{
				"session_id":   sessID,
				"approval_id":  rec.ID,
				"content":      rec.Content,
				"trigger":      "output_pattern",
				"requested_by": rec.RequestedBy,
			})
		}
		o.persistStateLocked(sessID, rt)
	}
}

// injectSystemOutput sends a system-level message to all output consumers (forwarder, ring buffer, subs).
func (o *Orchestrator) injectSystemOutput(sessID string, rt *SessionRuntime, msg string) {
	line := "[System] " + msg + "\n"
	if rt.RingBuf != nil {
		_, _ = rt.RingBuf.Write([]byte(line))
	}
	if o.forwarder != nil {
		o.forwarder.OnOutput(sessID, []byte(line))
	}
	for _, sub := range rt.outputSubs {
		select {
		case sub <- []byte(line):
		default:
		}
	}
}

// handleCommand 处理用户输入的命令（含 busy 锁和队列）
func (o *Orchestrator) handleCommand(sessID string, rt *SessionRuntime, cmd string) {
	rt.mu.Lock()

	// 状态检查
	if rt.State == models.StateWaitingApproval {
		rt.mu.Unlock()
		return
	}

	// busy 时入队（防止无限堆积）
	if rt.busy {
		depth := o.queueDepth()
		if len(rt.cmdQueue) < depth {
			rt.cmdQueue = append(rt.cmdQueue, cmd)
		} else {
			slog.Warn("command dropped: queue full", "session_id", sessID, "queue_len", len(rt.cmdQueue), "depth", depth)
		}
		rt.mu.Unlock()
		o.persistState(sessID, rt)
		return
	}

	rt.busy = true
	rt.mu.Unlock()

	// 记录历史
	rt.AddHistory("user", cmd)

	// 策略拦截（yolo 模式跳过所有审批）
	res := o.policy.Load().CheckCommand(cmd)
	if rt.Session.Mode == "yolo" {
		res.Allowed = true
		res.RequiresApproval = false
	}
	if !res.Allowed && res.RequiresApproval {
		rt.mu.Lock()
		rt.State = models.StateWaitingApproval
		rt.PendingCmd = cmd
		rt.Session.State = models.StateWaitingApproval
		rt.mu.Unlock()
		_ = o.store.UpdateSessionState(context.Background(), sessID, models.StateWaitingApproval)

		rec := &models.ApprovalRecord{
			ID:          uuid.New().String(),
			SessionID:   sessID,
			Content:     cmd,
			Status:      "pending",
			RequestedBy: rt.Session.CreatedBy,
			CreatedAt:   time.Now(),
		}
		_ = o.store.CreateApprovalRecord(context.Background(), rec)

		if o.forwarder != nil {
			o.forwarder.OnApprovalRequired(sessID, rec)
		}

		if o.hooks != nil {
			o.hooks.Fire(context.Background(), hooks.EventPermission, map[string]string{
				"session_id":   sessID,
				"approval_id":  rec.ID,
				"content":      rec.Content,
				"trigger":      "command",
				"requested_by": rec.RequestedBy,
			})
		}
		o.persistState(sessID, rt)
		return
	}

	if !res.Allowed {
		metrics.CommandsBlocked.Inc()
		if err := o.store.CreateCommand(context.Background(), &models.Command{
			ID:        uuid.New().String(),
			SessionID: sessID,
			Content:   cmd,
			Blocked:   true,
			Reason:    res.Reason,
			CreatedAt: time.Now(),
		}); err != nil {
			slog.Warn("create command record", "session_id", sessID, "error", err)
		}
		o.injectSystemOutput(sessID, rt, fmt.Sprintf("Command blocked: %s", res.Reason))
		o.processQueue(sessID, rt)
		o.persistState(sessID, rt)
		return
	}

	if rt.PTY != nil {
		_ = rt.PTY.Write([]byte(cmd + "\n"))
	}

	if err := o.store.CreateCommand(context.Background(), &models.Command{
		ID:        uuid.New().String(),
		SessionID: sessID,
		Content:   cmd,
		Blocked:   false,
		CreatedAt: time.Now(),
	}); err != nil {
		slog.Warn("create command record", "session_id", sessID, "error", err)
	}
	o.persistState(sessID, rt)
}

// commandDone 通知命令完成，处理队列中排队的命令
func (o *Orchestrator) commandDone(sessID string, rt *SessionRuntime) {
	rt.mu.Lock()
	if len(rt.cmdQueue) > 0 {
		next := rt.cmdQueue[0]
		copy(rt.cmdQueue, rt.cmdQueue[1:])
		rt.cmdQueue = rt.cmdQueue[:len(rt.cmdQueue)-1]
		rt.busy = false
		rt.mu.Unlock()
		o.persistState(sessID, rt)
		recover.GoNamed("handleCommand", func() { o.handleCommand(sessID, rt, next) })
		return
	}
	rt.busy = false
	rt.mu.Unlock()
	o.persistState(sessID, rt)
}

// processQueue 命令处理完成后触发队列处理
func (o *Orchestrator) processQueue(sessID string, rt *SessionRuntime) {
	if rt.IsBusy() {
		recover.GoNamed("processQueue", func() {
			// 简单等待后释放，实际应用应监听 PTY 输出判断 Agent 是否空闲
			time.Sleep(2 * time.Second)
			o.commandDone(sessID, rt)
		})
	}
}

func (o *Orchestrator) queueDepth() int {
	if c := o.cfg.Load(); c != nil && c.QueueDepth > 0 {
		return c.QueueDepth
	}
	return 5
}

// GetMaxSessionsPerUser returns the configured per-user session limit (0 = unlimited).
func (o *Orchestrator) GetMaxSessionsPerUser() int {
	if c := o.cfg.Load(); c != nil && c.MaxSessionsPerUser >= 0 {
		return c.MaxSessionsPerUser
	}
	return 50
}

// SendCommand 向会话发送命令，若会话繁忙且队列已满则返回 error
func (o *Orchestrator) SendCommand(sessID, cmd string) error {
	o.mu.RLock()
	rt, ok := o.sessions[sessID]
	o.mu.RUnlock()
	if !ok {
		return fmt.Errorf("session not found: %s", sessID)
	}

	rt.mu.Lock()
	busy := rt.busy
	queueFull := len(rt.cmdQueue) >= o.queueDepth()
	rt.mu.Unlock()
	if busy && queueFull {
		return fmt.Errorf("command queue full")
	}

	select {
	case rt.CommandCh <- cmd:
		return nil
	default:
		return fmt.Errorf("command queue full")
	}
}

// ClearQueue drains the pending command queue for a session and returns how many items were removed.
func (o *Orchestrator) ClearQueue(sessID string) (int, error) {
	o.mu.RLock()
	rt, ok := o.sessions[sessID]
	o.mu.RUnlock()
	if !ok {
		return 0, fmt.Errorf("session not found: %s", sessID)
	}

	rt.mu.Lock()
	dropped := len(rt.cmdQueue)
	rt.cmdQueue = rt.cmdQueue[:0]
	// Also drain anything already pushed to the channel
	drained := 0
	for {
		select {
		case <-rt.CommandCh:
			drained++
		default:
			goto done
		}
	}
done:
	rt.mu.Unlock()
	if dropped > 0 || drained > 0 {
		o.persistState(sessID, rt)
	}
	return dropped + drained, nil
}

// GetQueue returns the pending commands and max depth for a session.
func (o *Orchestrator) GetQueue(sessID string) ([]string, int, error) {
	o.mu.RLock()
	rt, ok := o.sessions[sessID]
	o.mu.RUnlock()
	if !ok {
		return nil, 0, fmt.Errorf("session not found: %s", sessID)
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	cmds := append([]string(nil), rt.cmdQueue...)
	return cmds, o.queueDepth(), nil
}

// RemoveFromQueue removes a single pending command at the given 1-based index.
// It returns the removed command or an error if the session or index is invalid.
func (o *Orchestrator) RemoveFromQueue(sessID string, idx int) (string, error) {
	o.mu.RLock()
	rt, ok := o.sessions[sessID]
	o.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("session not found: %s", sessID)
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if idx < 1 || idx > len(rt.cmdQueue) {
		return "", fmt.Errorf("invalid queue index %d (queue length %d)", idx, len(rt.cmdQueue))
	}
	removed := rt.cmdQueue[idx-1]
	rt.cmdQueue = append(rt.cmdQueue[:idx-1], rt.cmdQueue[idx:]...)
	o.persistState(sessID, rt)
	return removed, nil
}

// SendInterrupt sends Ctrl+C to the session PTY to cancel the current command.
func (o *Orchestrator) SendInterrupt(sessID string) error {
	o.mu.RLock()
	rt, ok := o.sessions[sessID]
	o.mu.RUnlock()
	if !ok {
		return fmt.Errorf("session not found: %s", sessID)
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.PTY == nil {
		return fmt.Errorf("session not running")
	}
	// Ctrl+C == ASCII ETX (0x03)
	_ = rt.PTY.Write([]byte("\x03"))
	return nil
}

// ResolveApproval 处理审批结果
func (o *Orchestrator) ResolveApproval(ctx context.Context, sessID, approvalID, decision, resolverID, reason string) error {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return fmt.Errorf("session not found: %s", sessID)
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()

	if rt.State != models.StateWaitingApproval {
		return fmt.Errorf("session not waiting for approval")
	}

	status := "rejected"
	if decision == "approved" {
		status = "approved"
	}
	_ = o.store.ResolveApprovalRecord(ctx, approvalID, status, resolverID, reason)

	if decision == "approved" && rt.PTY != nil {
		if rt.PendingCmd != "" {
			// L1 命令拦截：执行被拦截的命令
			_ = rt.PTY.Write([]byte(rt.PendingCmd + "\n"))
		} else {
			// L2 语义拦截：发送回车让 Agent 继续
			_ = rt.PTY.Write([]byte("\n"))
		}
	}

	rt.State = models.StateRunning
	rt.Session.State = models.StateRunning
	rt.PendingCmd = ""
	_ = o.store.UpdateSessionState(ctx, sessID, models.StateRunning)
	o.persistStateLocked(sessID, rt)
	return nil
}

// AttachSession 接管会话，返回最近的输出
func (o *Orchestrator) AttachSession(sessID string) ([]byte, error) {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return nil, fmt.Errorf("session not found: %s", sessID)
	}

	if rt.PTY != nil {
		return rt.PTY.LastOutput(), nil
	}
	return rt.RingBuf.Snapshot(), nil
}

// SubscribeOutput 订阅会话输出，返回一个可用于取消订阅的 channel
func (o *Orchestrator) SubscribeOutput(sessID string) (<-chan []byte, error) {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return nil, fmt.Errorf("session not found: %s", sessID)
	}

	ch := make(chan []byte, 32)
	rt.mu.Lock()
	rt.outputSubs = append(rt.outputSubs, ch)
	rt.mu.Unlock()

	if rt.PTY != nil {
		recover.GoNamed("subscribeOutput", func() {
			src := rt.PTY.ReadStream()
			for data := range src {
				ch <- data
			}
			close(ch)
		})
	}

	return ch, nil
}

// UnsubscribeOutput 从会话输出订阅列表中移除指定 channel
func (o *Orchestrator) UnsubscribeOutput(sessID string, ch <-chan []byte) error {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return fmt.Errorf("session not found: %s", sessID)
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()
	for i, sub := range rt.outputSubs {
		if sub == ch {
			// 不关闭 channel，只是从列表移除；关闭由发送方负责
			rt.outputSubs = append(rt.outputSubs[:i], rt.outputSubs[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("channel not found in subscriptions")
}

// StopSession 停止会话
func (o *Orchestrator) StopSession(ctx context.Context, sessID string) error {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return fmt.Errorf("session not found: %s", sessID)
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()

	if rt.cancelCtx != nil {
		rt.cancelCtx()
	}

	if rt.PTY != nil {
		_ = rt.PTY.Kill()
	}

	// Auto-reject pending approval when session is stopped
	if rt.State == models.StateWaitingApproval {
		if recs, err := o.store.ListApprovalRecords(ctx, sessID); err == nil {
			for _, rec := range recs {
				if rec.Status == "pending" {
					_ = o.store.ResolveApprovalRecord(ctx, rec.ID, "rejected", "system", "session stopped")
					break
				}
			}
		}
	}

	rt.State = models.StateStopped
	if rt.Session != nil {
		rt.Session.State = models.StateStopped
	}
	if o.store != nil {
		_ = o.store.UpdateSessionState(ctx, sessID, models.StateStopped)
	}

	if o.forwarder != nil {
		o.forwarder.OnSessionStopped(sessID)
	}

	if o.hooks != nil {
		o.hooks.Fire(ctx, hooks.EventSession, map[string]string{
			"session_id": sessID,
			"event":      "stopped",
		})
	}

	return nil
}

// DeleteSession 删除会话
func (o *Orchestrator) DeleteSession(ctx context.Context, sessID string) error {
	_ = o.StopSession(ctx, sessID)

	o.mu.Lock()
	rt, ok := o.sessions[sessID]
	var ws string
	if ok && rt != nil && rt.Session != nil {
		ws = rt.Session.Workspace
	}
	delete(o.sessions, sessID)
	o.mu.Unlock()
	o.updateActiveSessions()

	if ws != "" {
		if err := os.RemoveAll(ws); err != nil {
			slog.Warn("delete session workspace failed", "session_id", sessID, "workspace", ws, "error", err)
		}
	}

	if o.store != nil {
		_ = o.store.DeleteSession(ctx, sessID)
		o.deleteState(sessID)
	}

	if o.hooks != nil {
		o.hooks.Fire(ctx, hooks.EventSession, map[string]string{
			"session_id": sessID,
			"event":      "deleted",
		})
	}

	return nil
}

// ListSessions 列出用户的会话
func (o *Orchestrator) ListSessions(ctx context.Context, userID string) ([]models.Session, error) {
	return o.store.ListSessions(ctx, userID)
}

// ListSessionsByProject lists sessions scoped to a project.
func (o *Orchestrator) ListSessionsByProject(ctx context.Context, projectName string) ([]models.Session, error) {
	return o.store.ListSessionsByProject(ctx, projectName)
}

// GetSession 获取会话
func (o *Orchestrator) GetSession(ctx context.Context, sessID string) (*models.Session, error) {
	return o.store.GetSession(ctx, sessID)
}

// GetSessionHistory 获取会话持久化输出历史
func (o *Orchestrator) GetSessionHistory(ctx context.Context, sessID string, limit int) ([]models.Output, error) {
	return o.store.ListOutputs(ctx, sessID, limit)
}

// GetSessionHistoryOffset 分页获取会话输出历史
func (o *Orchestrator) GetSessionHistoryOffset(ctx context.Context, sessID string, offset, limit int) ([]models.Output, error) {
	return o.store.ListOutputsOffset(ctx, sessID, offset, limit)
}

// ListCommands returns commands for a session.
func (o *Orchestrator) ListCommands(ctx context.Context, sessID string) ([]models.Command, error) {
	return o.store.ListCommands(ctx, sessID)
}

// GetSessionCommandCount returns the number of commands for a session.
func (o *Orchestrator) GetSessionCommandCount(ctx context.Context, sessID string) (int, error) {
	return o.store.CountSessionCommands(ctx, sessID)
}

// GetSessionOutputCount returns the number of outputs for a session.
func (o *Orchestrator) GetSessionOutputCount(ctx context.Context, sessID string) (int, error) {
	return o.store.CountSessionOutputs(ctx, sessID)
}

// ExportSession writes a transcript of all commands and outputs for a session to a temp file.
func (o *Orchestrator) ExportSession(ctx context.Context, sessID string) (string, error) {
	outputs, err := o.store.ListOutputs(ctx, sessID, 0)
	if err != nil {
		return "", fmt.Errorf("list outputs: %w", err)
	}
	cmds, err := o.store.ListCommands(ctx, sessID)
	if err != nil {
		return "", fmt.Errorf("list commands: %w", err)
	}

	type entry struct {
		ts   time.Time
		line string
	}
	var entries []entry

	for _, c := range cmds {
		status := ""
		if c.Blocked {
			status = " [BLOCKED: " + c.Reason + "]"
		}
		entries = append(entries, entry{ts: c.CreatedAt, line: fmt.Sprintf("[CMD]%s %s", status, c.Content)})
	}
	for i := len(outputs) - 1; i >= 0; i-- {
		entries = append(entries, entry{ts: outputs[i].CreatedAt, line: "[OUT] " + outputs[i].Content})
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].ts.Before(entries[j].ts)
	})

	var sb strings.Builder
	for _, e := range entries {
		sb.WriteString(fmt.Sprintf("[%s] %s\n", e.ts.Format("2006-01-02 15:04:05"), e.line))
	}

	f, err := os.CreateTemp("", fmt.Sprintf("session-%s-*.txt", sessID[:8]))
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	defer f.Close()
	if _, err := f.WriteString(sb.String()); err != nil {
		return "", fmt.Errorf("write temp file: %w", err)
	}

	if o.forwarder != nil {
		o.forwarder.OnFileGenerated(sessID, []string{f.Name()})
	}
	return f.Name(), nil
}

// GetSessionModel returns the current model for a session.
func (o *Orchestrator) GetSessionModel(ctx context.Context, sessID string) (string, error) {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return "", fmt.Errorf("session not found")
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if rt.Adapter != nil {
		return rt.Adapter.GetModel(), nil
	}
	return "", nil
}

// SwitchSessionModel 更换会话的 Agent 模型（杀掉当前 PTY，带 --model 参数重启）
func (o *Orchestrator) SwitchSessionModel(ctx context.Context, sessID, model string) error {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return fmt.Errorf("session not found")
	}

	rt.mu.Lock()
	if rt.cancelCtx != nil {
		rt.cancelCtx()
		rt.cancelCtx = nil
	}
	if rt.PTY != nil {
		_ = rt.PTY.Kill()
		rt.PTY = nil
	}
	rt.State = models.StateIdle
	if rt.Session != nil {
		rt.Session.State = models.StateIdle
	}
	if rt.Adapter != nil {
		rt.Adapter.SetModel(model)
	}
	rt.mu.Unlock()

	_ = o.store.UpdateSessionState(ctx, sessID, models.StateIdle)
	return o.StartSession(ctx, sessID)
}

// SwitchSessionAdapter 更换会话的 Agent Adapter（杀掉当前 PTY，重启新 Adapter）
func (o *Orchestrator) SwitchSessionAdapter(ctx context.Context, sessID, agentType string) error {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return fmt.Errorf("session not found")
	}

	adapt, err := adapter.New(agentType, o.patterns.Load())
	if err != nil {
		return fmt.Errorf("unsupported adapter %q: %w", agentType, err)
	}

	rt.mu.Lock()
	if rt.cancelCtx != nil {
		rt.cancelCtx()
		rt.cancelCtx = nil
	}
	if rt.PTY != nil {
		_ = rt.PTY.Kill()
		rt.PTY = nil
	}
	rt.State = models.StateIdle
	if rt.Session != nil {
		rt.Session.State = models.StateIdle
		rt.Session.AgentType = agentType
	}
	rt.Adapter = adapt
	rt.mu.Unlock()

	_ = o.store.UpdateSessionState(ctx, sessID, models.StateIdle)
	if err := o.store.UpdateSessionAgentType(ctx, sessID, agentType); err != nil {
		return fmt.Errorf("update session db: %w", err)
	}
	return o.StartSession(ctx, sessID)
}

// SwitchSessionMode 切换会话的权限模式（运行时，无需重启 PTY）
func (o *Orchestrator) SwitchSessionMode(ctx context.Context, sessID, mode string) error {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return fmt.Errorf("session not found")
	}

	rt.mu.Lock()
	if rt.Session != nil {
		rt.Session.Mode = mode
	}
	if rt.Adapter != nil {
		rt.Adapter.SetMode(mode)
	}
	// Send runtime mode command to the agent if it is running.
	if rt.PTY != nil {
		switch mode {
		case "yolo":
			_ = rt.PTY.Write([]byte("/yolo\n"))
		case "default":
			_ = rt.PTY.Write([]byte("/default\n"))
		}
	}
	rt.mu.Unlock()

	if err := o.store.UpdateSessionMode(ctx, sessID, mode); err != nil {
		return fmt.Errorf("update session mode: %w", err)
	}
	return nil
}

// GetSessionChatHistory 获取会话对话历史（user + agent）
func (o *Orchestrator) GetSessionChatHistory(sessID string) ([]models.HistorySnapshot, error) {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return nil, fmt.Errorf("session not found")
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	out := make([]models.HistorySnapshot, len(rt.History))
	for i, h := range rt.History {
		out[i] = models.HistorySnapshot{
			Role:      h.Role,
			Content:   h.Content,
			Timestamp: h.Timestamp,
		}
	}
	return out, nil
}

// GetSessionState 获取会话运行时状态
func (o *Orchestrator) GetSessionState(sessID string) (models.SessionState, error) {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return "", fmt.Errorf("session not found")
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.State, nil
}

// RenameSession updates a session's display name.
func (o *Orchestrator) RenameSession(ctx context.Context, sessID, name string) error {
	if name == "" {
		return fmt.Errorf("name cannot be empty")
	}
	if err := o.store.UpdateSessionName(ctx, sessID, name); err != nil {
		return err
	}
	rt := o.getRuntime(sessID)
	if rt != nil {
		rt.mu.Lock()
		rt.Session.Name = name
		rt.mu.Unlock()
	}
	return nil
}

func (o *Orchestrator) ProtectSession(ctx context.Context, sessID string) error {
	if err := o.store.UpdateSessionProtected(ctx, sessID, true); err != nil {
		return fmt.Errorf("update protected flag: %w", err)
	}
	rt := o.getRuntime(sessID)
	if rt != nil {
		rt.mu.Lock()
		rt.Session.Protected = true
		rt.mu.Unlock()
	}
	return nil
}

func (o *Orchestrator) UnprotectSession(ctx context.Context, sessID string) error {
	if err := o.store.UpdateSessionProtected(ctx, sessID, false); err != nil {
		return fmt.Errorf("update protected flag: %w", err)
	}
	rt := o.getRuntime(sessID)
	if rt != nil {
		rt.mu.Lock()
		rt.Session.Protected = false
		rt.mu.Unlock()
	}
	return nil
}

func (o *Orchestrator) CloneSession(ctx context.Context, sessID, name, createdBy string) (*models.Session, error) {
	sess, err := o.store.GetSession(ctx, sessID)
	if err != nil {
		return nil, fmt.Errorf("source session not found: %w", err)
	}
	// Create new session with same agent and project config
	newSess, err := o.CreateSession(ctx, name, sess.AgentType, createdBy)
	if err != nil {
		return nil, err
	}
	// Copy mode if source had a non-default mode
	if sess.Mode != "" && sess.Mode != "default" {
		_ = o.SwitchSessionMode(ctx, newSess.ID, sess.Mode)
	}
	return newSess, nil
}

func (o *Orchestrator) getRuntime(sessID string) *SessionRuntime {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.sessions[sessID]
}

// Reload 热重载配置、策略和特征库（指针替换是并发安全的）
func (o *Orchestrator) Reload(cfg *config.Config, pol *policy.Interceptor, patterns *config.PatternsConfig) {
	o.cfg.Store(cfg)
	o.policy.Store(pol)
	o.patterns.Store(patterns)
}

// heartbeatLoop 心跳检测循环：
// 1. 超过 heartbeatInterval（10分钟）无活动的 Running 会话标记为 Interrupted（处理卡死 goroutine）
// 2. 超过 idleTimeout 无 Agent 输出的 Running 会话标记为 Interrupted（检测 Agent 卡住）
// 3. 超过 resetOnIdle（默认30分钟）无用户活动的会话自动 Stop（idle auto-reset 防止上下文漂移）
func (o *Orchestrator) heartbeatLoop() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		cfg := o.cfg.Load()
		resetOnIdle := time.Duration(cfg.ResetOnIdleMins) * time.Minute
		idleTimeout := time.Duration(cfg.IdleTimeoutMins) * time.Minute

		o.mu.RLock()
		now := time.Now()
		for id, rt := range o.sessions {
			rt.mu.Lock()
			idle := now.Sub(rt.lastSeen)

			// 1. 卡死检测：Running 状态超过 10 分钟无活动（goroutine 级）
			if rt.State == models.StateRunning && idle > o.heartbeatInterval {
				rt.State = models.StateInterrupted
				if rt.PTY != nil {
					_ = rt.PTY.Kill()
				}
				if rt.cancelCtx != nil {
					rt.cancelCtx()
				}
				_ = o.store.UpdateSessionState(context.Background(), id, models.StateInterrupted)
				slog.Warn("session force-interrupted due to inactivity", "session_id", id, "idle", idle)
				if o.forwarder != nil {
					o.forwarder.OnOutput(id, []byte(fmt.Sprintf("[System] Session force-interrupted due to inactivity (%d min).\n", int(idle.Minutes()))))
				}
			}

			// 2. Agent 输出空闲超时：Running 状态长时间无 Agent 输出（Agent 卡住）
			if cfg.IdleTimeoutMins > 0 && rt.State == models.StateRunning {
				outputIdle := now.Sub(rt.lastOutputAt)
				if outputIdle > idleTimeout {
					rt.State = models.StateInterrupted
					if rt.PTY != nil {
						_ = rt.PTY.Kill()
					}
					if rt.cancelCtx != nil {
						rt.cancelCtx()
					}
					_ = o.store.UpdateSessionState(context.Background(), id, models.StateInterrupted)
					slog.Warn("session force-interrupted: agent idle timeout", "session_id", id, "idle_mins", int(outputIdle.Minutes()), "threshold_mins", cfg.IdleTimeoutMins)
					if o.forwarder != nil {
						o.forwarder.OnOutput(id, []byte(fmt.Sprintf("\n[System] Agent idle timeout after %d minutes. Session interrupted.\n", cfg.IdleTimeoutMins)))
					}
				}
			}

			// 3a. Idle warning: notify user 5 minutes before auto-stop so they can keep alive.
			if rt.State != models.StateStopped && rt.State != models.StateInterrupted && !rt.idleWarned && idle > resetOnIdle-5*time.Minute && idle < resetOnIdle {
				remaining := int((resetOnIdle - idle).Minutes())
				slog.Info("idle warning sent", "session_id", id, "remaining_mins", remaining)
				if o.forwarder != nil {
					o.forwarder.OnOutput(id, []byte(fmt.Sprintf("[System] Session will auto-stop in %d minute(s) due to inactivity. Send any command to keep it alive.\n", remaining)))
				}
				rt.idleWarned = true
			}
			// Reset warning flag when idle drops well below threshold, so next idle cycle can warn again.
			if rt.idleWarned && idle < resetOnIdle-10*time.Minute {
				rt.idleWarned = false
			}

			// 3b. Idle auto-reset
			if rt.State != models.StateStopped && rt.State != models.StateInterrupted && idle > resetOnIdle {
				if rt.cancelCtx != nil {
					rt.cancelCtx()
				}
				if rt.PTY != nil {
					_ = rt.PTY.Kill()
				}
				rt.State = models.StateStopped
				if rt.Session != nil {
					rt.Session.State = models.StateStopped
				}
				_ = o.store.UpdateSessionState(context.Background(), id, models.StateStopped)
				slog.Info("session auto-stopped after idle", "session_id", id, "idle_mins", int(idle.Minutes()))
				if o.forwarder != nil {
					o.forwarder.OnOutput(id, []byte(fmt.Sprintf("[System] Session auto-stopped after %d minutes of inactivity.\n", int(idle.Minutes()))))
				}
				rt.idleWarned = false

				if o.hooks != nil {
					o.hooks.Fire(context.Background(), hooks.EventSession, map[string]string{
						"session_id": id,
						"event":      "auto_stopped",
						"idle_mins":  fmt.Sprintf("%d", int(idle.Minutes())),
					})
				}
			}

			rt.mu.Unlock()
		}
		o.mu.RUnlock()
	}
}

// SyncProjectsFromConfig 从配置同步项目列表到数据库
func (o *Orchestrator) SyncProjectsFromConfig(ctx context.Context) error {
	cfg := o.cfg.Load()
	for _, pc := range cfg.Projects {
		p := &models.Project{
			Name:            pc.Name,
			WorkspaceDir:    pc.WorkspaceDir,
			AdminFrom:       pc.AdminFrom,
			ResetOnIdleMins: pc.ResetOnIdleMins,
			RunAsUser:       pc.RunAsUser,
		}
		if p.Name == "" {
			continue
		}
		if err := o.store.CreateProject(ctx, p); err != nil {
			slog.Error("sync project failed", "name", p.Name, "error", err)
		}
	}
	if len(cfg.Projects) == 0 {
		_ = o.store.CreateProject(ctx, &models.Project{
			Name:            "default",
			WorkspaceDir:    cfg.Server.WorkspaceDir,
			ResetOnIdleMins: cfg.ResetOnIdleMins,
		})
	}
	if o.defaultProject == "" {
		o.defaultProject = "default"
	}
	return nil
}

// SetDefaultProject 设置默认项目
func (o *Orchestrator) SetDefaultProject(name string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.defaultProject = name
}

// GetDefaultProject 获取默认项目
func (o *Orchestrator) GetDefaultProject() string {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.defaultProject
}

// CreateProject creates a new project.
func (o *Orchestrator) CreateProject(ctx context.Context, p *models.Project) error {
	if p.Name == "" {
		return fmt.Errorf("project name is required")
	}
	return o.store.CreateProject(ctx, p)
}

// GetProject retrieves a project by name.
func (o *Orchestrator) GetProject(ctx context.Context, name string) (*models.Project, error) {
	return o.store.GetProject(ctx, name)
}

// ListProjects lists all projects.
func (o *Orchestrator) ListProjects(ctx context.Context) ([]models.Project, error) {
	return o.store.ListProjects(ctx)
}

// DeleteProject deletes a project.
func (o *Orchestrator) DeleteProject(ctx context.Context, name string) error {
	return o.store.DeleteProject(ctx, name)
}

// UpdateProject updates an existing project.
func (o *Orchestrator) UpdateProject(ctx context.Context, p *models.Project) error {
	if p.Name == "" {
		return fmt.Errorf("project name is required")
	}
	return o.store.UpdateProject(ctx, p)
}

// EnsureUser ensures a platform user exists in the DB with default role 'user'.
// The first user ever created is auto-promoted to admin for bootstrap convenience.
func (o *Orchestrator) EnsureUser(ctx context.Context, source, sourceID, name string) (*models.User, error) {
	u, err := o.store.EnsureUser(ctx, &models.User{
		ID:       sourceID,
		Name:     name,
		Role:     "user",
		Source:   source,
		SourceID: sourceID,
	})
	if err != nil {
		return nil, err
	}
	if u.Role == "user" {
		// Bootstrap: if no admin exists yet, promote the newly created user.
		// Count users quickly; on first run this makes the first interacting user admin.
		if hasAdmin, _ := o.store.HasAdmin(ctx); !hasAdmin {
			_ = o.store.UpdateUserRole(ctx, source, sourceID, "admin")
			u.Role = "admin"
		}
	}
	return u, nil
}

// GetUserRole retrieves a user's role, defaulting to "user" if not found.
func (o *Orchestrator) GetUserRole(ctx context.Context, source, sourceID string) string {
	u, err := o.store.GetUserBySourceID(ctx, source, sourceID)
	if err != nil || u == nil {
		return "user"
	}
	return u.Role
}

// SetUserRole updates a user's role.
func (o *Orchestrator) SetUserRole(ctx context.Context, source, sourceID, role string) error {
	return o.store.UpdateUserRole(ctx, source, sourceID, role)
}

// ListApprovalRecords returns approval records for a session (empty = all).
func (o *Orchestrator) ListApprovalRecords(ctx context.Context, sessionID string) ([]models.ApprovalRecord, error) {
	return o.store.ListApprovalRecords(ctx, sessionID)
}

// ListUsers returns all registered users.
func (o *Orchestrator) ListUsers(ctx context.Context) ([]models.User, error) {
	return o.store.ListUsers(ctx)
}

// SaveMemory persists the current session state as a named memory.
func (o *Orchestrator) SaveMemory(ctx context.Context, sessID, name, createdBy string) error {
	rt := o.getRuntime(sessID)
	if rt == nil {
		return fmt.Errorf("session not found")
	}
	snap := rt.toSnapshot()
	data, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	m := &models.Memory{
		ID:        uuid.New().String(),
		Name:      name,
		SessionID: sessID,
		CreatedBy: createdBy,
		StateJSON: string(data),
		CreatedAt: time.Now(),
	}
	return o.store.SaveMemory(ctx, m)
}

// LoadMemory restores a named memory into the session state.
func (o *Orchestrator) LoadMemory(ctx context.Context, sessID, name, createdBy string) error {
	m, err := o.store.GetMemoryByName(ctx, name, createdBy)
	if err != nil {
		return fmt.Errorf("memory not found: %w", err)
	}
	var snap models.SessionStateSnapshot
	if err := json.Unmarshal([]byte(m.StateJSON), &snap); err != nil {
		return fmt.Errorf("unmarshal state: %w", err)
	}
	snap.SessionID = sessID
	snap.UpdatedAt = time.Now()
	if err := o.store.SaveSessionState(ctx, &snap); err != nil {
		return fmt.Errorf("save session state: %w", err)
	}
	rt := o.getRuntime(sessID)
	if rt != nil {
		rt.mu.Lock()
		rt.cmdQueue = append([]string(nil), snap.CmdQueue...)
		rt.History = nil
		for _, h := range snap.History {
			rt.History = append(rt.History, HistoryEntry{
				Role:      h.Role,
				Content:   h.Content,
				Timestamp: h.Timestamp,
			})
		}
		rt.mu.Unlock()
	}
	return nil
}

// ListMemories returns memories for a session and/or user.
func (o *Orchestrator) ListMemories(ctx context.Context, sessionID, createdBy string) ([]models.Memory, error) {
	return o.store.ListMemories(ctx, sessionID, createdBy)
}

// DeleteMemory removes a memory by ID.
func (o *Orchestrator) DeleteMemory(ctx context.Context, id string) error {
	return o.store.DeleteMemory(ctx, id)
}
