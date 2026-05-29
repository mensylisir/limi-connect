package app

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/limi/limi-connect/internal/adapter"
	"github.com/limi/limi-connect/internal/config"
	"github.com/limi/limi-connect/internal/doctor"
	"github.com/limi/limi-connect/internal/i18n"
	"github.com/limi/limi-connect/internal/metrics"
	"github.com/limi/limi-connect/internal/models"
	"github.com/limi/limi-connect/internal/ratelimit"
)

// Orchestrator defines the subset of orchestrator methods used by CommandHandler.
type Orchestrator interface {
	CreateSession(ctx context.Context, name, agentType, createdBy string) (*models.Session, error)
	StartSession(ctx context.Context, sessID string) error
	SwitchSessionAdapter(ctx context.Context, sessID, agentType string) error
	SwitchSessionModel(ctx context.Context, sessID, model string) error
	GetSessionModel(ctx context.Context, sessID string) (string, error)
	SwitchSessionMode(ctx context.Context, sessID, mode string) error
	ListSessions(ctx context.Context, userID string) ([]models.Session, error)
	GetSession(ctx context.Context, sessID string) (*models.Session, error)
	GetSessionState(sessID string) (models.SessionState, error)
	StopSession(ctx context.Context, sessID string) error
	DeleteSession(ctx context.Context, sessID string) error
	AttachSession(sessID string) ([]byte, error)
	SendCommand(sessID, cmd string) error
	ClearQueue(sessID string) (int, error)
	GetQueue(sessID string) ([]string, int, error)
	RemoveFromQueue(sessID string, idx int) (string, error)
	SetDefaultProject(name string)
	GetDefaultProject() string
	ListProjects(ctx context.Context) ([]models.Project, error)
	GetProject(ctx context.Context, name string) (*models.Project, error)
	CreateProject(ctx context.Context, p *models.Project) error
	EnsureUser(ctx context.Context, source, sourceID, name string) (*models.User, error)
	GetUserRole(ctx context.Context, source, sourceID string) string
	SetUserRole(ctx context.Context, source, sourceID, role string) error
	GetSessionHistory(ctx context.Context, sessionID string, limit int) ([]models.Output, error)
	GetSessionHistoryOffset(ctx context.Context, sessionID string, offset, limit int) ([]models.Output, error)
	ListCommands(ctx context.Context, sessionID string) ([]models.Command, error)
	ExportSession(ctx context.Context, sessionID string) (string, error)
	RenameSession(ctx context.Context, sessID, name string) error
	SendInterrupt(sessID string) error
	SaveMemory(ctx context.Context, sessID, name, createdBy string) error
	LoadMemory(ctx context.Context, sessID, name, createdBy string) error
	ListMemories(ctx context.Context, sessionID, createdBy string) ([]models.Memory, error)
	DeleteMemory(ctx context.Context, id string) error
	ProtectSession(ctx context.Context, sessID string) error
	UnprotectSession(ctx context.Context, sessID string) error
	ListApprovalRecords(ctx context.Context, sessionID string) ([]models.ApprovalRecord, error)
	ResolveApproval(ctx context.Context, sessID, approvalID, decision, resolverID, reason string) error
	ListUsers(ctx context.Context) ([]models.User, error)
	CloneSession(ctx context.Context, sessID, name, createdBy string) (*models.Session, error)
	GetMaxSessionsPerUser() int
	GetSessionCommandCount(ctx context.Context, sessID string) (int, error)
	GetSessionOutputCount(ctx context.Context, sessID string) (int, error)
}

// Bookmark 表示一条用户书签
type Bookmark struct {
	Content   string
	Note      string
	CreatedAt time.Time
}

// CommandHandler 处理飞书指令
type CommandHandler struct {
	orch           Orchestrator
	locale         *i18n.I18n
	activeSessions map[string]string // userID -> sessionID
	activeMu       sync.RWMutex
	bookmarks      map[string][]Bookmark // sessionID -> bookmarks
	bookmarkMu     sync.RWMutex
	tags           map[string][]string // sessionID -> tags
	tagMu          sync.RWMutex
	pinned         map[string]struct{} // sessionID -> pinned
	pinMu          sync.RWMutex
	lastPages      map[string]int // userID:sessID -> last viewed page
	lastPageMu     sync.RWMutex
	templates      map[string]string // name -> command text
	templateMu     sync.RWMutex
	limiter        *ratelimit.Limiter
	version        string
	commit         string
	buildTime      string
	startTime      time.Time
	doc            *doctor.Doctor
	cfg            *config.Config
}

// NewCommandHandler 创建命令处理器
func NewCommandHandler(orch Orchestrator, lang ...string) *CommandHandler {
	l := "zh"
	if len(lang) > 0 && lang[0] != "" {
		l = lang[0]
	}
	return &CommandHandler{
		orch:           orch,
		locale:         i18n.New(l),
		activeSessions: make(map[string]string),
		bookmarks:      make(map[string][]Bookmark),
		tags:           make(map[string][]string),
		pinned:         make(map[string]struct{}),
		lastPages:      make(map[string]int),
		templates:      make(map[string]string),
	}
}

// SetVersion sets build version metadata.
func (h *CommandHandler) SetVersion(ver, commit, buildTime string) {
	h.version = ver
	h.commit = commit
	h.buildTime = buildTime
}

// SetLimiter attaches a per-user rate limiter.
func (h *CommandHandler) SetLimiter(l *ratelimit.Limiter) { h.limiter = l }

// SetDoctor attaches a diagnostic checker.
func (h *CommandHandler) SetDoctor(d *doctor.Doctor) { h.doc = d }

// SetStartTime records the service start time (used by /uptime).
func (h *CommandHandler) SetStartTime(t time.Time) { h.startTime = t }

// SetConfig attaches the loaded config for runtime inspection commands.
func (h *CommandHandler) SetConfig(cfg *config.Config) { h.cfg = cfg }

func (h *CommandHandler) t(key string) string               { return h.locale.T(key) }
func (h *CommandHandler) tf(key string, args ...any) string { return h.locale.Tf(key, args...) }

func (h *CommandHandler) setActiveSession(userID, sessionID string) {
	h.activeMu.Lock()
	defer h.activeMu.Unlock()
	h.activeSessions[userID] = sessionID
}

func (h *CommandHandler) getActiveSession(userID string) string {
	h.activeMu.RLock()
	defer h.activeMu.RUnlock()
	return h.activeSessions[userID]
}

func (h *CommandHandler) clearActiveSession(userID string) {
	h.activeMu.Lock()
	defer h.activeMu.Unlock()
	delete(h.activeSessions, userID)
}

// resolveSessionID tries to match the provided token against session IDs (prefix)
// and then session names (substring). It falls back to the original token if no match.
func (h *CommandHandler) resolveSessionID(ctx context.Context, userID, token string) string {
	sessions, _ := h.orch.ListSessions(ctx, userID)
	for _, s := range sessions {
		if strings.HasPrefix(s.ID, token) {
			return s.ID
		}
	}
	for _, s := range sessions {
		if strings.Contains(strings.ToLower(s.Name), strings.ToLower(token)) {
			return s.ID
		}
	}
	return token
}

// resolveSessionIDWithAmbiguity resolves a token and reports whether the
// match was unique or ambiguous. Callers that want to warn users about
// ambiguous short-prefix matches can use this variant.
func (h *CommandHandler) resolveSessionIDWithAmbiguity(ctx context.Context, userID, token string) (sessionID string, ambiguous bool) {
	sessions, _ := h.orch.ListSessions(ctx, userID)
	var idMatches, nameMatches []models.Session
	for _, s := range sessions {
		if strings.HasPrefix(s.ID, token) {
			idMatches = append(idMatches, s)
		}
	}
	for _, s := range sessions {
		if strings.Contains(strings.ToLower(s.Name), strings.ToLower(token)) {
			nameMatches = append(nameMatches, s)
		}
	}
	if len(idMatches) == 1 {
		return idMatches[0].ID, false
	}
	if len(idMatches) > 1 {
		return idMatches[0].ID, true
	}
	if len(nameMatches) == 1 {
		return nameMatches[0].ID, false
	}
	if len(nameMatches) > 1 {
		return nameMatches[0].ID, true
	}
	return token, false
}

func (h *CommandHandler) sendErrorResult(err error) *CommandResult {
	if strings.Contains(err.Error(), "queue full") {
		return &CommandResult{Type: ResultText, Content: h.t("err_queue_full")}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("err_send_command", err)}
}

func (h *CommandHandler) canAdminProject(ctx context.Context, userID, projectName string) bool {
	// Global admin role supersedes project-level whitelist.
	if h.orch.GetUserRole(ctx, "feishu", userID) == "admin" {
		return true
	}
	proj, err := h.orch.GetProject(ctx, projectName)
	if err != nil || proj == nil {
		return true // 项目不存在时放行，由后续逻辑处理
	}
	if proj.AdminFrom == "" {
		return true // 未设置白名单时放行
	}
	for _, u := range strings.Split(proj.AdminFrom, ",") {
		if strings.TrimSpace(u) == userID {
			return true
		}
	}
	return false
}

const maxInputLen = 4000

// ParseAndExecute 解析并执行 slash 命令
func (h *CommandHandler) ParseAndExecute(ctx context.Context, userID, text string) *CommandResult {
	if h.limiter != nil {
		ok, _, err := h.limiter.Allow(userID)
		if !ok {
			metrics.RateLimitDenied.Inc()
			return &CommandResult{Type: ResultText, Content: h.tf("err_rate_limited", err)}
		}
	}
	if len(text) > maxInputLen {
		return &CommandResult{Type: ResultText, Content: h.tf("err_input_too_long", maxInputLen)}
	}
	if strings.Contains(text, "\x00") {
		return &CommandResult{Type: ResultText, Content: h.t("err_input_null")}
	}
	// ! 前缀作为快捷方式，直接发送原始命令绕过 slash 解析
	if strings.HasPrefix(text, "!") {
		text = strings.TrimSpace(strings.TrimPrefix(text, "!"))
		if len(text) > maxInputLen {
			return &CommandResult{Type: ResultText, Content: h.tf("err_input_too_long", maxInputLen)}
		}
		if strings.Contains(text, "\x00") {
			return &CommandResult{Type: ResultText, Content: h.t("err_input_null")}
		}
		return h.handleRawCommand(ctx, userID, text)
	}

	parts := splitQuotedArgs(text)
	if len(parts) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("err_unknown_cmd")}
	}

	cmd := strings.ToLower(parts[0])
	cmd = resolveAlias(cmd)
	args := parts[1:]

	// --help / -h flag: redirect to focused help for this command
	if len(args) > 0 {
		low := strings.ToLower(args[0])
		if low == "--help" || low == "-h" {
			return h.handleHelp([]string{cmd})
		}
	}

	switch cmd {
	case "/new":
		return h.handleNew(ctx, userID, args)
	case "/list":
		return h.handleList(ctx, userID, args)
	case "/attach":
		return h.handleAttach(ctx, userID, args)
	case "/stop":
		return h.handleStop(ctx, userID, args)
	case "/switch":
		return h.handleSwitch(ctx, userID, args)
	case "/rename":
		return h.handleRename(ctx, userID, args)
	case "/current":
		return h.handleCurrent(ctx, userID)
	case "/session":
		return h.handleSession(ctx, userID, args)
	case "/dir":
		return h.handleDir(ctx, userID, args)
	case "/cd":
		return h.handleCd(ctx, userID, args)
	case "/project":
		return h.handleProject(ctx, userID, args)
	case "/admin":
		return h.handleAdmin(ctx, userID, args)
	case "/provider":
		return h.handleProvider(ctx, userID, args)
	case "/model":
		return h.handleModel(ctx, userID, args)
	case "/mode":
		return h.handleMode(ctx, userID, args)
	case "/delete":
		return h.handleDelete(ctx, userID, args)
	case "/forget":
		return h.handleForget(ctx, userID)
	case "/cleanup":
		return h.handleCleanup(ctx, userID, args)
	case "/restart":
		return h.handleRestart(ctx, userID, args)
	case "/cancel":
		return h.handleCancel(ctx, userID, args)
	case "/clear":
		return h.handleClear(ctx, userID, args)
	case "/queue":
		return h.handleQueue(ctx, userID, args)
	case "/ps":
		return h.handlePS(ctx, userID, args)
	case "/memory":
		return h.handleMemory(ctx, userID, args)
	case "/preview":
		return h.handlePreview(ctx, userID, args)
	case "/page":
		return h.handlePage(ctx, userID, args)
	case "/history":
		return h.handleHistory(ctx, userID, args)
	case "/export":
		return h.handleExport(ctx, userID, args)
	case "/whoami":
		return h.handleWhoami(ctx, userID)
	case "/status":
		return h.handleStatus(ctx)
	case "/version":
		return h.handleVersion()
	case "/ping":
		return h.handlePing()
	case "/approvals":
		return h.handleApprovals(ctx, userID, args)
	case "/approve":
		return h.handleApprove(ctx, userID, args)
	case "/reject":
		return h.handleReject(ctx, userID, args)
	case "/protect":
		return h.handleProtect(ctx, userID, args)
	case "/unprotect":
		return h.handleUnprotect(ctx, userID, args)
	case "/find":
		return h.handleFind(ctx, userID, args)
	case "/clone":
		return h.handleClone(ctx, userID, args)
	case "/running":
		return h.handleRunning(ctx, userID, args)
	case "/stats":
		return h.handleStats(ctx, userID)
	case "/last":
		return h.handleLast(ctx, userID)
	case "/lang":
		return h.handleLang(args)
	case "/doctor":
		return h.handleDoctor(ctx)
	case "/uptime":
		return h.handleUptime()
	case "/quota":
		return h.handleQuota(ctx, userID)
	case "/hint":
		return h.handleHint(ctx, userID)
	case "/time":
		return h.handleTime()
	case "/config":
		return h.handleConfig()
	case "/summary":
		return h.handleSummary(ctx, userID, args)
	case "/search":
		return h.handleSearch(ctx, userID, args)
	case "/bookmark":
		return h.handleBookmark(ctx, userID, args)
	case "/bookmarks":
		return h.handleBookmarks(ctx, userID, args)
	case "/repeat":
		return h.handleRepeat(ctx, userID)
	case "/redo":
		return h.handleRedo(ctx, userID, args)
	case "/copy":
		return h.handleCopy(ctx, userID, args)
	case "/blocked":
		return h.handleBlocked(ctx, userID, args)
	case "/today":
		return h.handleToday(ctx, userID)
	case "/stale":
		return h.handleStale(ctx, userID, args)
	case "/compare":
		return h.handleCompare(ctx, userID, args)
	case "/count":
		return h.handleCount(ctx, userID, args)
	case "/diff":
		return h.handleDiff(ctx, userID, args)
	case "/broadcast":
		return h.handleBroadcast(ctx, userID, args)
	case "/sendto":
		return h.handleSendto(ctx, userID, args)
	case "/pin":
		return h.handlePin(ctx, userID, args)
	case "/tag":
		return h.handleTag(ctx, userID, args)
	case "/tags":
		return h.handleTags(ctx, userID)
	case "/top":
		return h.handleTop(ctx, userID, args)
	case "/dashboard":
		return h.handleDashboard(ctx, userID, args)
	case "/welcome":
		return h.handleWelcome(ctx, userID)
	case "/template":
		return h.handleTemplate(ctx, userID, args)
	case "/timeline":
		return h.handleTimeline(ctx, userID, args)
	case "/env":
		return h.handleEnv(ctx, userID, args)
	case "/help":
		return h.handleHelp(args)
	case "/shortcuts":
		return h.handleShortcuts()
	default:
		// Check for common typos before treating as raw command
		if suggestions := suggestCommands(cmd, allCommands, 3); len(suggestions) > 0 {
			if len(suggestions) == 1 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_suggest_cmd", cmd, suggestions[0])}
			}
			return &CommandResult{Type: ResultText, Content: h.tf("msg_suggest_multi_cmd", cmd, "`"+strings.Join(suggestions, "`, `")+"`")}
		}
		return h.handleRawCommand(ctx, userID, text)
	}
}

func (h *CommandHandler) handleNew(ctx context.Context, userID string, args []string) *CommandResult {
	name := ""
	agentType := "claude"

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-n", "--name":
			if i+1 < len(args) {
				name = args[i+1]
				i++
			}
		case "-t", "--type":
			if i+1 < len(args) {
				agentType = args[i+1]
				i++
			}
		}
	}

	projName := h.orch.GetDefaultProject()
	if !h.canAdminProject(ctx, userID, projName) {
		return &CommandResult{Type: ResultText, Content: h.t("err_permission_denied")}
	}

	if name == "" {
		name = generateSessionName(projName)
	}

	sess, err := h.orch.CreateSession(ctx, name, agentType, userID)
	if err != nil {
		msg := h.tf("err_create_session", err)
		if strings.Contains(err.Error(), "unsupported adapter") || strings.Contains(err.Error(), "agent probe failed") {
			msg = h.tf("err_create_session_agent", agentType, strings.Join(adapter.Names(), ", "))
		}
		return &CommandResult{Type: ResultText, Content: msg}
	}

	if err := h.orch.StartSession(ctx, sess.ID); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_start_session", err)}
	}

	h.setActiveSession(userID, sess.ID)
	return &CommandResult{
		Type:      ResultCard,
		Content:   h.tf("msg_session_created", name, sess.ID, agentType) + "\n\n" + h.t("msg_new_footer"),
		SessionID: sess.ID,
	}
}

func generateSessionName(proj string) string {
	now := time.Now()
	if proj == "" {
		proj = "session"
	}
	return fmt.Sprintf("%s-%02d%02d%02d-%02d%02d%02d", proj,
		now.Year()%100, now.Month(), now.Day(),
		now.Hour(), now.Minute(), now.Second())
}

func (h *CommandHandler) handleList(ctx context.Context, userID string, args []string) *CommandResult {
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}

	if len(sessions) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_sessions")}
	}

	sortKey := "activity"
	filterKey := ""
	if len(args) > 0 {
		sortKey = strings.ToLower(args[0])
		// Filter by state if arg matches a known state name (and is not a sort key)
		validStates := map[string]models.SessionState{
			"running": models.StateRunning, "idle": models.StateIdle,
			"stopped": models.StateStopped, "interrupted": models.StateInterrupted,
			"waitingapproval": models.StateWaitingApproval, "waiting_approval": models.StateWaitingApproval,
		}
		if st, ok := validStates[sortKey]; ok {
			var filtered []models.Session
			for _, s := range sessions {
				if s.State == st {
					filtered = append(filtered, s)
				}
			}
			sessions = filtered
			filterKey = sortKey
		}
		// Filter by project if arg has "project:" prefix
		if strings.HasPrefix(sortKey, "project:") {
			proj := strings.TrimPrefix(sortKey, "project:")
			var filtered []models.Session
			for _, s := range sessions {
				if strings.EqualFold(s.ProjectName, proj) {
					filtered = append(filtered, s)
				}
			}
			sessions = filtered
			filterKey = sortKey
		}
		// Filter by tag if arg has "tag:" prefix
		if strings.HasPrefix(sortKey, "tag:") {
			tagQuery := strings.TrimPrefix(sortKey, "tag:")
			var filtered []models.Session
			h.tagMu.RLock()
			for _, s := range sessions {
				for _, t := range h.tags[s.ID] {
					if strings.Contains(strings.ToLower(t), tagQuery) {
						filtered = append(filtered, s)
						break
					}
				}
			}
			h.tagMu.RUnlock()
			sessions = filtered
			filterKey = sortKey
		}
		// Contextual empty-state for filter results that yield zero sessions
		if len(sessions) == 0 && filterKey != "" {
			switch {
			case strings.HasPrefix(filterKey, "project:"):
				return &CommandResult{Type: ResultText, Content: h.tf("msg_list_none_project", strings.TrimPrefix(filterKey, "project:"))}
			case strings.HasPrefix(filterKey, "tag:"):
				return &CommandResult{Type: ResultText, Content: h.tf("msg_list_none_tag", strings.TrimPrefix(filterKey, "tag:"))}
			default:
				return &CommandResult{Type: ResultText, Content: h.tf("msg_list_none_state", filterKey)}
			}
		}
	}

	// Default to activity sort unless an explicit sort key was requested
	if sortKey != "name" && sortKey != "state" && sortKey != "oldest" && sortKey != "activity" {
		if len(args) > 0 && filterKey == "" {
			validList := []string{"name", "state", "oldest", "activity", "running", "idle", "stopped", "interrupted", "waitingapproval", "waiting_approval"}
			var candidates []string
			for _, v := range validList {
				if levenshtein(sortKey, v) <= 2 {
					candidates = append(candidates, v)
				}
			}
			if len(candidates) > 0 {
				sort.Strings(candidates)
				return &CommandResult{Type: ResultText, Content: h.tf("msg_list_invalid_suggest", args[0], strings.Join(candidates, ", "))}
			}
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_invalid", args[0])}
		}
		sortKey = "activity"
	}

	// Sort keys (applied after any filtering)
	switch sortKey {
	case "name":
		sort.Slice(sessions, func(i, j int) bool {
			return sessions[i].Name < sessions[j].Name
		})
	case "state":
		stateOrder := map[models.SessionState]int{
			models.StateRunning: 0, models.StateIdle: 1, models.StateWaitingApproval: 2,
			models.StateStopped: 3, models.StateInterrupted: 4,
		}
		sort.Slice(sessions, func(i, j int) bool {
			oi, oj := stateOrder[sessions[i].State], stateOrder[sessions[j].State]
			if oi != oj {
				return oi < oj
			}
			return sessions[i].Name < sessions[j].Name
		})
	case "oldest":
		sort.Slice(sessions, func(i, j int) bool {
			return sessions[i].CreatedAt.Before(sessions[j].CreatedAt)
		})
	case "activity":
		sort.Slice(sessions, func(i, j int) bool {
			return sessions[i].LastSeen.After(sessions[j].LastSeen)
		})
	}

	// Move pinned sessions to the front regardless of sort order
	h.pinMu.RLock()
	var pinnedFirst []models.Session
	var rest []models.Session
	for _, s := range sessions {
		if _, ok := h.pinned[s.ID]; ok {
			pinnedFirst = append(pinnedFirst, s)
		} else {
			rest = append(rest, s)
		}
	}
	h.pinMu.RUnlock()
	sessions = append(pinnedFirst, rest...)

	activeID := h.getActiveSession(userID)
	var sb strings.Builder
	sb.WriteString(h.tf("msg_session_list_title", len(sessions)))
	if filterKey != "" {
		sb.WriteString("\n")
		sb.WriteString(h.tf("msg_list_filter", filterKey))
	} else if len(args) > 0 && strings.ToLower(args[0]) == sortKey && sortKey != "activity" {
		sb.WriteString("\n")
		sb.WriteString(h.tf("msg_list_sort", sortKey))
	}
	sb.WriteString("\n\n")
	for _, s := range sessions {
		marker := ""
		if s.ID == activeID {
			marker = h.t("msg_active_marker")
		}
		uptime := humanDuration(time.Since(s.CreatedAt))
		idleSince := humanDuration(time.Since(s.LastSeen))
		emoji := stateEmoji(s.State)
		protectedMark := ""
		if s.Protected {
			protectedMark = " 📌"
		}
		pinMark := ""
		h.pinMu.RLock()
		if _, ok := h.pinned[s.ID]; ok {
			pinMark = " 📍"
		}
		h.pinMu.RUnlock()
		tagStr := ""
		h.tagMu.RLock()
		if tags := h.tags[s.ID]; len(tags) > 0 {
			tagStr = " 🏷️ " + strings.Join(tags, ", ")
		}
		h.tagMu.RUnlock()
		sb.WriteString(fmt.Sprintf("• %s%s %s%s%s (`%s`) [%s] %s | %s | %s %s%s\n", pinMark, emoji, s.Name, protectedMark, tagStr, shortID(s.ID, 8), h.stateName(s.State), uptime, s.AgentType, h.t("msg_idle"), idleSince, marker))
	}
	return &CommandResult{Type: ResultText, Content: "```\n" + sb.String() + "\n```\n\n" + h.t("msg_list_footer")}
}

func (h *CommandHandler) handleAttach(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := ""
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
		if sessID == "" {
			suggestions := h.suggestSessions(ctx, userID, args[0])
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[0], strings.Join(suggestions, ", "))}
			}
			return &CommandResult{Type: ResultText, Content: h.t("msg_switch_usage")}
		}
	} else {
		// Auto-target the only active session if exactly one exists.
		sessions, _ := h.orch.ListSessions(ctx, userID)
		var active []models.Session
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				active = append(active, s)
			}
		}
		if len(active) == 1 {
			sessID = active[0].ID
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_attach_usage")}
	}

	sess, err := h.orch.GetSession(ctx, sessID)
	if err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}

	state, _ := h.orch.GetSessionState(sessID)
	if state == models.StateIdle {
		if err := h.orch.StartSession(ctx, sessID); err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_start_failed", err)}
		}
	}

	output, err := h.orch.AttachSession(sessID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_attach_failed", err)}
	}

	hist, _ := h.orch.GetSessionHistory(ctx, sessID, 200)
	var histText strings.Builder
	for i := len(hist) - 1; i >= 0; i-- {
		histText.WriteString(hist[i].Content)
	}
	combined := histText.String() + string(output)

	h.setActiveSession(userID, sessID)
	content := h.tf("msg_attached", sess.Name, shortID(sessID, 8), h.stateName(sess.State), limitOutput(combined, 2000, h.t("msg_output_truncated"))) + "\n\n" + h.t("msg_attach_footer")
	return &CommandResult{Type: ResultAttach, Content: content, SessionID: sessID}
}

func (h *CommandHandler) handleStop(ctx context.Context, userID string, args []string) *CommandResult {
	// Bulk stop: /stop all
	if len(args) > 0 && strings.ToLower(args[0]) == "all" {
		sessions, err := h.orch.ListSessions(ctx, userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
		}
		var stopped []string
		var failed []string
		for _, s := range sessions {
			if s.State != models.StateRunning && s.State != models.StateIdle {
				continue
			}
			if !h.canAdminProject(ctx, userID, s.ProjectName) {
				continue
			}
			if err := h.orch.StopSession(ctx, s.ID); err != nil {
				failed = append(failed, s.Name)
			} else {
				stopped = append(stopped, s.Name)
				if h.getActiveSession(userID) == s.ID {
					h.clearActiveSession(userID)
				}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_bulk_stopped", len(stopped), len(failed)) + "\n\n" + h.t("msg_stop_footer")}
	}

	sessID := ""
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	} else {
		sessID = h.getActiveSession(userID)
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_stop_usage")}
	}

	sess, err := h.orch.GetSession(ctx, sessID)
	if err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if !h.canAdminProject(ctx, userID, sess.ProjectName) {
		return &CommandResult{Type: ResultText, Content: h.t("err_permission_denied")}
	}

	if err := h.orch.StopSession(ctx, sessID); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_stop_failed", err)}
	}

	if h.getActiveSession(userID) == sessID {
		h.clearActiveSession(userID)
	}

	return &CommandResult{Type: ResultText, Content: h.t("msg_stopped") + "\n\n" + h.t("msg_stop_footer")}
}

func (h *CommandHandler) handleSwitch(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := ""
	ambiguous := false
	if len(args) > 0 {
		sessID, ambiguous = h.resolveSessionIDWithAmbiguity(ctx, userID, args[0])
	} else {
		// Auto-target the only active session if exactly one exists.
		sessions, _ := h.orch.ListSessions(ctx, userID)
		var active []models.Session
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				active = append(active, s)
			}
		}
		if len(active) == 1 {
			sessID = active[0].ID
		}
	}
	if sessID == "" {
		if len(args) > 0 {
			suggestions := h.suggestSessions(ctx, userID, args[0])
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[0], strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.t("msg_switch_usage")}
	}

	sess, err := h.orch.GetSession(ctx, sessID)
	if err != nil {
		h.clearActiveSession(userID)
		if len(args) > 0 && sessID == args[0] {
			suggestions := h.suggestSessions(ctx, userID, args[0])
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[0], strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}

	h.setActiveSession(userID, sessID)
	result := h.tf("msg_switched", sess.Name, shortID(sessID, 8), h.stateName(sess.State)) + "\n\n" + h.t("msg_switch_footer")
	if ambiguous {
		result += "\n\n" + h.t("msg_switch_ambiguous")
	}
	return &CommandResult{Type: ResultText, Content: result}
}

func (h *CommandHandler) handleRename(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_rename_usage")}
	}
	sessID := h.getActiveSession(userID)
	nameStart := 0
	if len(args) >= 2 {
		resolved := h.resolveSessionID(ctx, userID, args[0])
		if _, err := h.orch.GetSession(ctx, resolved); err == nil {
			sessID = resolved
			nameStart = 1
		} else if resolved == args[0] {
			suggestions := h.suggestSessions(ctx, userID, args[0])
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[0], strings.Join(suggestions, ", "))}
			}
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
		}
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_rename_usage")}
	}
	name := strings.Join(args[nameStart:], " ")
	if err := h.orch.RenameSession(ctx, sessID, name); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_rename_failed", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_renamed", shortID(sessID, 8), name) + "\n\n" + h.t("msg_rename_footer")}
}

var cmdAliases = map[string]string{
	"/ls":   "/list",
	"/rm":   "/delete",
	"/mv":   "/rename",
	"/at":   "/attach",
	"/kill": "/stop",
	"/h":    "/help",
	"/c":    "/current",
	"/n":    "/new",
	"/s":    "/stop",
	"/sw":   "/switch",
	"/a":    "/attach",
	"/q":    "/queue",
	"/m":    "/memory",
	"/p":    "/preview",
	"/ex":   "/export",
	"/rst":  "/restart",
	"/r":    "/repeat",
	"/bm":   "/bookmark",
	"/bms":  "/bookmarks",
	"/sc":   "/shortcuts",
	"/st":   "/status",
	"/v":    "/version",
	"/me":   "/whoami",
	"/del":  "/delete",
	"/his":  "/history",
	"/sum":  "/summary",
	"/src":  "/search",
	"/prv":  "/preview",
	"/tl":   "/timeline",
	"/blk":  "/blocked",
	"/ccl":  "/cancel",
	"/clr":  "/clear",
}

var allCommands = []string{
	"/new", "/list", "/attach", "/stop", "/switch", "/rename",
	"/current", "/session", "/dir", "/cd", "/project", "/admin", "/provider",
	"/model", "/mode", "/delete", "/cleanup", "/restart", "/cancel",
	"/clear", "/queue", "/ps", "/memory", "/preview", "/page", "/history",
	"/export", "/whoami", "/status", "/version", "/ping", "/approvals",
	"/approve", "/reject", "/clone", "/find", "/running",
	"/protect", "/unprotect", "/last", "/lang", "/doctor",
	"/uptime", "/quota", "/hint", "/time", "/config", "/summary", "/search", "/bookmark", "/bookmarks", "/repeat", "/redo", "/copy", "/blocked", "/stats", "/top", "/today", "/stale", "/compare", "/count", "/diff", "/broadcast", "/sendto", "/pin", "/tag", "/tags", "/dashboard", "/welcome", "/template", "/timeline", "/env", "/forget", "/help", "/shortcuts",
}

func resolveAlias(cmd string) string {
	if alias, ok := cmdAliases[cmd]; ok {
		return alias
	}
	return cmd
}

// splitQuotedArgs splits a string into fields, respecting single and double quotes.
// Example: `hello "world peace" 'foo bar'` -> ["hello", "world peace", "foo bar"]
func splitQuotedArgs(s string) []string {
	var fields []string
	var current strings.Builder
	var inQuote rune
	for _, r := range s {
		if inQuote != 0 {
			if r == inQuote {
				inQuote = 0
				fields = append(fields, current.String())
				current.Reset()
			} else {
				current.WriteRune(r)
			}
		} else {
			if r == '"' || r == '\'' {
				inQuote = r
				if current.Len() > 0 {
					fields = append(fields, current.String())
					current.Reset()
				}
			} else if unicode.IsSpace(r) {
				if current.Len() > 0 {
					fields = append(fields, current.String())
					current.Reset()
				}
			} else {
				current.WriteRune(r)
			}
		}
	}
	if current.Len() > 0 {
		fields = append(fields, current.String())
	}
	return fields
}

// levenshtein computes the edit distance between two strings.
func levenshtein(a, b string) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr := make([]int, lb+1)
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			curr[j] = min3(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev = curr
	}
	return prev[lb]
}

func min3(a, b, c int) int {
	return min(min(a, b), c)
}

// suggestCommands returns the closest known commands if the typo is within tolerance.
// When multiple commands tie for the shortest edit distance, all are returned.
func suggestCommands(input string, candidates []string, maxDist int) []string {
	if len(input) < 3 || !strings.HasPrefix(input, "/") {
		return nil
	}
	var matches []struct {
		cmd string
		d   int
	}
	for _, cmd := range candidates {
		d := levenshtein(input, cmd)
		if d <= maxDist {
			matches = append(matches, struct {
				cmd string
				d   int
			}{cmd, d})
		}
	}
	if len(matches) == 0 {
		return nil
	}
	bestDist := matches[0].d
	for _, c := range matches {
		if c.d < bestDist {
			bestDist = c.d
		}
	}
	var results []string
	for _, c := range matches {
		if c.d == bestDist {
			results = append(results, c.cmd)
		}
	}
	return results
}

// suggestSessions returns session names closest to the query using Levenshtein distance.
func (h *CommandHandler) suggestSessions(ctx context.Context, userID, query string) []string {
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return nil
	}
	if len(sessions) == 0 {
		return nil
	}
	tolerance := 3
	qLower := strings.ToLower(query)
	var candidates []struct {
		name string
		d    int
	}
	for _, s := range sessions {
		d := levenshtein(qLower, strings.ToLower(s.Name))
		if d <= tolerance {
			candidates = append(candidates, struct {
				name string
				d    int
			}{s.Name, d})
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].d < candidates[j].d
	})
	bestDist := candidates[0].d
	var results []string
	for _, c := range candidates {
		if c.d == bestDist {
			results = append(results, c.name)
		}
	}
	return results
}

// isMetaCommand returns true for commands that are control/meta
// and should be skipped when repeating or redoing.
func isMetaCommand(cmd string) bool {
	trimmed := strings.TrimSpace(cmd)
	if trimmed == "" {
		return true
	}
	switch strings.ToLower(trimmed) {
	case "/repeat", "/r", "/redo":
		return true
	}
	return false
}

// maskSensitive partially masks values that look like secrets (API keys, tokens, passwords).
func maskSensitive(key, value string) string {
	lower := strings.ToLower(key)
	if !strings.Contains(lower, "key") && !strings.Contains(lower, "secret") &&
		!strings.Contains(lower, "token") && !strings.Contains(lower, "password") &&
		!strings.Contains(lower, "pass") && !strings.Contains(lower, "auth") &&
		!strings.Contains(lower, "api_key") && !strings.Contains(lower, "credential") {
		return value
	}
	// Keep first 2 and last 2 runes visible; mask middle with ****
	runes := []rune(value)
	if len(runes) <= 4 {
		return "****"
	}
	return string(runes[:2]) + "****" + string(runes[len(runes)-2:])
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func stateEmoji(state models.SessionState) string {
	switch state {
	case models.StateRunning:
		return "🟢"
	case models.StateIdle:
		return "⚪"
	case models.StateStopped:
		return "⏹️"
	case models.StateInterrupted:
		return "⚠️"
	case models.StateWaitingApproval:
		return "⏳"
	default:
		return "❓"
	}
}

func (h *CommandHandler) stateName(state models.SessionState) string {
	switch state {
	case models.StateRunning:
		return h.t("msg_state_name_running")
	case models.StateIdle:
		return h.t("msg_state_name_idle")
	case models.StateStopped:
		return h.t("msg_state_name_stopped")
	case models.StateInterrupted:
		return h.t("msg_state_name_interrupted")
	case models.StateWaitingApproval:
		return h.t("msg_state_name_waiting_approval")
	default:
		return string(state)
	}
}

func highlightKeyword(text, keyword string) string {
	if keyword == "" {
		return text
	}
	lowerText := strings.ToLower(text)
	lowerKeyword := strings.ToLower(keyword)
	var sb strings.Builder
	i := 0
	for {
		idx := strings.Index(lowerText[i:], lowerKeyword)
		if idx == -1 {
			sb.WriteString(text[i:])
			break
		}
		idx += i
		sb.WriteString(text[i:idx])
		sb.WriteString("**")
		sb.WriteString(text[idx : idx+len(keyword)])
		sb.WriteString("**")
		i = idx + len(keyword)
	}
	return sb.String()
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for n := n / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// humanSize is an alias for humanBytes for backward compatibility with earlier naming.
func humanSize(n int64) string {
	return humanBytes(n)
}

// stripMarkdownCodeBlock extracts inner code content from triple-backtick code blocks.
// If no code block is found, it returns the original text trimmed.
func stripMarkdownCodeBlock(text string) string {
	start := strings.Index(text, "\x60\x60\x60")
	if start == -1 {
		return strings.TrimSpace(text)
	}
	end := strings.Index(text[start+3:], "\x60\x60\x60")
	if end == -1 {
		return strings.TrimSpace(text)
	}
	content := text[start+3 : start+3+end]
	content = strings.TrimSpace(content)
	// Strip optional leading language tag line (e.g. "go\ncode..." or " bash\ncode...")
	if idx := strings.Index(content, "\n"); idx != -1 {
		firstLine := strings.TrimSpace(content[:idx])
		// Heuristic: first line is a language tag if it has no spaces and is short
		if !strings.Contains(firstLine, " ") && len(firstLine) < 20 {
			content = content[idx+1:]
		}
	}
	return strings.TrimSpace(content)
}

func humanDuration(d time.Duration) string {
	if d < time.Second {
		return "<1s"
	}
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		m := int(d.Minutes())
		s := int(d.Seconds()) % 60
		if s > 0 {
			return fmt.Sprintf("%dm%ds", m, s)
		}
		return fmt.Sprintf("%dm", m)
	}
	if d < 24*time.Hour {
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		if m > 0 {
			return fmt.Sprintf("%dh%dm", h, m)
		}
		return fmt.Sprintf("%dh", h)
	}
	days := int(d.Hours()) / 24
	h := int(d.Hours()) % 24
	if h > 0 {
		return fmt.Sprintf("%dd%dh", days, h)
	}
	return fmt.Sprintf("%dd", days)
}

func (h *CommandHandler) handleCurrent(ctx context.Context, userID string) *CommandResult {
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}

	// Prefer the user's explicitly-set active session if it's still usable
	var active *models.Session
	if activeID := h.getActiveSession(userID); activeID != "" {
		for _, s := range sessions {
			if s.ID == activeID && (s.State == models.StateRunning || s.State == models.StateIdle) {
				active = &s
				break
			}
		}
	}

	// Fall back to the first running/idle session
	if active == nil {
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				active = &s
				break
			}
		}
	}

	if active == nil {
		lines := []string{
			h.t("err_no_active_session"),
			"",
			h.t("hint_no_session"),
		}
		return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
	}

	proj := h.orch.GetDefaultProject()
	uptime := humanDuration(time.Since(active.CreatedAt))
	queueInfo := "0/5"
	if cmds, depth, err := h.orch.GetQueue(active.ID); err == nil {
		queueInfo = fmt.Sprintf("%d/%d", len(cmds), depth)
	}
	protectedInfo := ""
	if active.Protected {
		protectedInfo = " 📌 (protected)"
	}
	content := h.tf("msg_current", active.Name, shortID(active.ID, 8), protectedInfo, h.stateName(active.State), active.AgentType, proj, active.Workspace, uptime, queueInfo)
	return &CommandResult{Type: ResultText, Content: content + "\n\n" + h.t("msg_current_footer")}
}

func (h *CommandHandler) handleSession(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := h.getActiveSession(userID)
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}

	sess, err := h.orch.GetSession(ctx, sessID)
	if err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}

	cmdCount, _ := h.orch.GetSessionCommandCount(ctx, sessID)
	outCount, _ := h.orch.GetSessionOutputCount(ctx, sessID)
	queueInfo := "0/5"
	if cmds, depth, err := h.orch.GetQueue(sessID); err == nil {
		queueInfo = fmt.Sprintf("%d/%d", len(cmds), depth)
	}
	modelName, _ := h.orch.GetSessionModel(ctx, sessID)
	if modelName == "" {
		modelName = h.t("msg_default")
	}

	stateEmoji := stateEmoji(sess.State)
	protectedBadge := ""
	if sess.Protected {
		protectedBadge = " 📌"
	}

	lines := []string{
		h.tf("msg_session_title", sess.Name, protectedBadge, stateEmoji),
		h.tf("msg_session_id", shortID(sess.ID, 8)),
		h.tf("msg_session_state", h.stateName(sess.State)),
		h.tf("msg_session_agent", sess.AgentType),
		h.tf("msg_session_model", modelName),
		h.tf("msg_session_mode", sess.Mode),
		h.tf("msg_session_project", sess.ProjectName),
		h.tf("msg_session_workspace", sess.Workspace),
		h.tf("msg_session_created_at", sess.CreatedAt.Format("2006-01-02 15:04:05")),
		h.tf("msg_session_updated_at", sess.UpdatedAt.Format("2006-01-02 15:04:05")),
		h.tf("msg_session_age", humanDuration(time.Since(sess.CreatedAt))),
		h.tf("msg_session_commands", cmdCount),
		h.tf("msg_session_outputs", outCount),
		h.tf("msg_session_queue", queueInfo),
	}

	// Tags
	tags := h.tags[sessID]
	if len(tags) > 0 {
		lines = append(lines, h.tf("msg_session_tags", strings.Join(tags, ", ")))
	}

	lines = append(lines, "", h.t("msg_session_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleClone(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := ""
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	} else {
		sessID = h.getActiveSession(userID)
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_clone_usage")}
	}
	_, err := h.orch.GetSession(ctx, sessID)
	if err != nil {
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	name := "cloned-" + shortID(sessID, 4)
	if len(args) > 1 {
		name = strings.Join(args[1:], " ")
	}
	newSess, err := h.orch.CloneSession(ctx, sessID, name, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_clone_failed", err)}
	}
	h.setActiveSession(userID, newSess.ID)
	content := h.tf("msg_cloned", name, shortID(newSess.ID, 8), newSess.AgentType)
	content += "\n\n" + h.t("msg_clone_footer")
	return &CommandResult{Type: ResultText, Content: content}
}

func (h *CommandHandler) handleFind(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_find_usage")}
	}
	type filter struct {
		key   string
		value string
	}
	var filters []filter
	var plain []string
	for _, a := range args {
		idx := strings.Index(a, ":")
		if idx > 0 {
			key := strings.ToLower(a[:idx])
			val := a[idx+1:]
			filters = append(filters, filter{key: key, value: val})
		} else {
			low := strings.ToLower(a)
			switch low {
			case "running", "idle", "stopped", "interrupted", "waitingapproval", "waiting_approval":
				filters = append(filters, filter{key: "state", value: low})
			default:
				plain = append(plain, a)
			}
		}
	}
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}
	var matches []models.Session
	for _, s := range sessions {
		ok := true
		for _, f := range filters {
			val := strings.ToLower(f.value)
			switch f.key {
			case "state":
				if !strings.Contains(strings.ToLower(string(s.State)), val) {
					ok = false
				}
			case "agent":
				if !strings.Contains(strings.ToLower(s.AgentType), val) {
					ok = false
				}
			case "name":
				if !strings.Contains(strings.ToLower(s.Name), val) {
					ok = false
				}
			case "tag":
				h.tagMu.RLock()
				tags := h.tags[s.ID]
				h.tagMu.RUnlock()
				found := false
				for _, t := range tags {
					if strings.Contains(strings.ToLower(t), val) {
						found = true
						break
					}
				}
				if !found {
					ok = false
				}
			default:
				ok = false
			}
			if !ok {
				break
			}
		}
		if len(filters) > 0 && !ok {
			continue
		}
		// If plain keyword is provided, require at least one field match.
		if len(plain) > 0 {
			keyword := strings.ToLower(strings.Join(plain, " "))
			text := strings.ToLower(s.Name + " " + s.ID + " " + string(s.State) + " " + s.AgentType)
			if !strings.Contains(text, keyword) {
				continue
			}
		}
		matches = append(matches, s)
	}
	if len(matches) == 0 {
		// Check for state-name typos that yield no results
		states := []string{"running", "idle", "stopped", "interrupted", "waitingapproval", "waiting_approval"}
		var candidates []string
		for _, p := range plain {
			for _, st := range states {
				if levenshtein(strings.ToLower(p), st) <= 2 {
					candidates = append(candidates, st)
				}
			}
		}
		for _, f := range filters {
			if f.key == "state" {
				for _, st := range states {
					if levenshtein(strings.ToLower(f.value), st) <= 2 && strings.ToLower(f.value) != st {
						candidates = append(candidates, st)
					}
				}
			}
		}
		if len(candidates) > 0 {
			sort.Strings(candidates)
			return &CommandResult{Type: ResultText, Content: h.tf("msg_find_none_suggest", strings.Join(args, " "), strings.Join(candidates, ", "))}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_find_none", strings.Join(args, " "))}
	}
	// Sort by recency (most recently updated first) so users see the most relevant sessions
	sort.Slice(matches, func(i, j int) bool {
		return matches[i].UpdatedAt.After(matches[j].UpdatedAt)
	})
	var lines []string
	lines = append(lines, h.tf("msg_find_title", len(matches), strings.Join(args, " ")))
	for _, s := range matches {
		emoji := stateEmoji(s.State)
		protectedMark := ""
		if s.Protected {
			protectedMark = " 📌"
		}
		tagMark := ""
		h.tagMu.RLock()
		if tags := h.tags[s.ID]; len(tags) > 0 {
			tagMark = " 🏷️" + strings.Join(tags, ", ")
		}
		h.tagMu.RUnlock()
		idleSince := humanDuration(time.Since(s.LastSeen))
		lines = append(lines, fmt.Sprintf("• %s **%s**%s (`%s`) [%s] %s | %s: %s%s", emoji, s.Name, protectedMark, shortID(s.ID, 8), h.stateName(s.State), s.AgentType, h.t("msg_idle"), idleSince, tagMark))
	}
	lines = append(lines, "", h.t("msg_find_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleProject(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		projName := h.orch.GetDefaultProject()
		if projName == "" {
			return &CommandResult{Type: ResultText, Content: h.t("msg_no_default_project")}
		}
		proj, err := h.orch.GetProject(ctx, projName)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_project_not_found", err)}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_current_project", proj.Name, proj.WorkspaceDir)}
	}

	subCmd := strings.ToLower(args[0])
	switch subCmd {
	case "list":
		projects, err := h.orch.ListProjects(ctx)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_projects", err)}
		}
		if len(projects) == 0 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_no_projects")}
		}
		var sb strings.Builder
		sb.WriteString(h.t("msg_project_list_title"))
		sb.WriteString("\n\n")
		for _, p := range projects {
			mark := ""
			if p.Name == h.orch.GetDefaultProject() {
				mark = h.t("msg_project_current_default")
			}
			sb.WriteString(fmt.Sprintf("• %s%s\n  %s: %s\n", p.Name, mark, h.t("msg_project_workspace"), p.WorkspaceDir))
		}
		return &CommandResult{Type: ResultText, Content: sb.String() + "\n\n" + h.t("msg_project_list_footer")}

	case "switch":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_project_switch_usage")}
		}
		projName := args[1]
		if _, err := h.orch.GetProject(ctx, projName); err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_project_not_found", err)}
		}
		h.orch.SetDefaultProject(projName)
		return &CommandResult{Type: ResultText, Content: h.tf("msg_project_switched", projName)}

	case "new":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_project_new_usage")}
		}
		projName := args[1]
		wsDir := ""
		for i := 2; i < len(args); i++ {
			if args[i] == "-d" && i+1 < len(args) {
				wsDir = args[i+1]
				i++
			}
		}
		p := &models.Project{Name: projName, WorkspaceDir: wsDir}
		if err := h.orch.CreateProject(ctx, p); err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_create_project", err)}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_project_created", projName)}

	default:
		validProject := []string{"list", "switch", "new"}
		var candidates []string
		for _, v := range validProject {
			if levenshtein(subCmd, v) <= 2 {
				candidates = append(candidates, v)
			}
		}
		if len(candidates) > 0 {
			sort.Strings(candidates)
			return &CommandResult{Type: ResultText, Content: h.tf("msg_project_invalid_suggest", subCmd, strings.Join(candidates, ", "))}
		}
		return &CommandResult{Type: ResultText, Content: h.t("msg_project_usage")}
	}
}

func (h *CommandHandler) handleProvider(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		sessID := h.getActiveSession(userID)
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					sessID = s.ID
					break
				}
			}
		}
		if sessID == "" {
			return &CommandResult{Type: ResultText, Content: h.t("msg_provider_usage")}
		}
		sess, err := h.orch.GetSession(ctx, sessID)
		if err != nil {
			h.clearActiveSession(userID)
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_current_provider", sess.AgentType, shortID(sessID, 8))}
	}
	if args[0] == "list" {
		names := adapter.Names()
		return &CommandResult{Type: ResultText, Content: h.tf("msg_provider_list", names)}
	}
	agentType := args[0]
	validProviders := adapter.Names()
	found := false
	for _, n := range validProviders {
		if n == agentType {
			found = true
			break
		}
	}
	if !found {
		var candidates []string
		for _, n := range validProviders {
			if levenshtein(agentType, n) <= 2 {
				candidates = append(candidates, n)
			}
		}
		if len(candidates) > 0 {
			sort.Strings(candidates)
			return &CommandResult{Type: ResultText, Content: h.tf("msg_provider_invalid_suggest", agentType, strings.Join(candidates, ", "), strings.Join(validProviders, ", "))}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_provider_invalid", agentType, strings.Join(validProviders, ", "))}
	}
	sessID := h.getActiveSession(userID)
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if err := h.orch.SwitchSessionAdapter(ctx, sessID, agentType); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_provider_switch", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_provider_switched", agentType, shortID(sessID, 8)) + "\n\n" + h.t("msg_provider_switch_footer")}
}

func (h *CommandHandler) handleModel(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		sessID := h.getActiveSession(userID)
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					sessID = s.ID
					break
				}
			}
		}
		if sessID == "" {
			return &CommandResult{Type: ResultText, Content: h.t("msg_model_usage")}
		}
		if _, err := h.orch.GetSession(ctx, sessID); err != nil {
			h.clearActiveSession(userID)
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
		}
		model, err := h.orch.GetSessionModel(ctx, sessID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_model_switch", err)}
		}
		if model == "" {
			return &CommandResult{Type: ResultText, Content: h.tf("msg_current_model", h.t("msg_default"), shortID(sessID, 8))}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_current_model", model, shortID(sessID, 8))}
	}
	model := args[0]
	sessID := h.getActiveSession(userID)
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if err := h.orch.SwitchSessionModel(ctx, sessID, model); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_model_switch", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_model_switched", model, shortID(sessID, 8)) + "\n\n" + h.t("msg_model_switch_footer")}
}

func (h *CommandHandler) handleMode(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		sessID := h.getActiveSession(userID)
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					sessID = s.ID
					break
				}
			}
		}
		if sessID == "" {
			return &CommandResult{Type: ResultText, Content: h.t("msg_mode_usage")}
		}
		sess, err := h.orch.GetSession(ctx, sessID)
		if err != nil {
			h.clearActiveSession(userID)
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_current_mode", sess.Mode, shortID(sessID, 8))}
	}
	mode := strings.ToLower(args[0])
	validModes := map[string]bool{"default": true, "yolo": true, "edit": true, "plan": true, "auto": true, "dontask": true}
	if !validModes[mode] {
		var suggestions []string
		for vm := range validModes {
			if levenshtein(mode, vm) <= 2 {
				suggestions = append(suggestions, vm)
			}
		}
		if len(suggestions) > 0 {
			sort.Strings(suggestions)
			return &CommandResult{Type: ResultText, Content: h.tf("msg_mode_invalid_suggest", mode, strings.Join(suggestions, ", "))}
		}
		return &CommandResult{Type: ResultText, Content: h.t("msg_mode_invalid")}
	}
sessID := h.getActiveSession(userID)
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if err := h.orch.SwitchSessionMode(ctx, sessID, mode); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_mode_switch", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_mode_switched", mode, shortID(sessID, 8)) + "\n\n" + h.t("msg_mode_switch_footer")}
}

func (h *CommandHandler) handleDelete(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := ""
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	} else {
		sessID = h.getActiveSession(userID)
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_delete_usage")}
	}
	sess, err := h.orch.GetSession(ctx, sessID)
	if err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if !h.canAdminProject(ctx, userID, sess.ProjectName) {
		return &CommandResult{Type: ResultText, Content: h.t("err_permission_denied")}
	}
	if sess.Protected {
		return &CommandResult{Type: ResultText, Content: h.t("err_delete_protected")}
	}
	if err := h.orch.DeleteSession(ctx, sessID); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_delete_failed", err)}
	}
	if h.getActiveSession(userID) == sessID {
		h.clearActiveSession(userID)
	}
	h.tagMu.Lock()
	delete(h.tags, sessID)
	h.tagMu.Unlock()
	h.bookmarkMu.Lock()
	delete(h.bookmarks, sessID)
	h.bookmarkMu.Unlock()
	return &CommandResult{Type: ResultText, Content: h.t("msg_deleted") + "\n\n" + h.t("msg_delete_footer")}
}

func (h *CommandHandler) handleForget(ctx context.Context, userID string) *CommandResult {
	sessID := h.getActiveSession(userID)
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	h.clearActiveSession(userID)
	return &CommandResult{Type: ResultText, Content: h.tf("msg_forgotten", shortID(sessID, 8)) + "\n\n" + h.t("msg_forget_footer")}
}

func (h *CommandHandler) handleCleanup(ctx context.Context, userID string, args []string) *CommandResult {
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}

	var targets []models.Session
	if len(args) > 0 {
		token := args[0]
		resolved := h.resolveSessionID(ctx, userID, token)
		for _, s := range sessions {
			if s.ID == resolved {
				if s.State != models.StateStopped && s.State != models.StateInterrupted {
					return &CommandResult{Type: ResultText, Content: h.tf("msg_cleanup_not_stopped", shortID(s.ID, 8), s.Name, shortID(s.ID, 8))}
				}
				targets = append(targets, s)
				break
			}
		}
		if len(targets) == 0 {
			if resolved == token {
				suggestions := h.suggestSessions(ctx, userID, token)
				if len(suggestions) > 0 {
					return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
				}
				return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", token)}
			}
		}
	} else {
		for _, s := range sessions {
			if s.State == models.StateStopped || s.State == models.StateInterrupted {
				targets = append(targets, s)
			}
		}
	}

	if len(targets) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_cleanup_none")}
	}

	var deleted int
	var skippedProtected int
	var errs []string
	for _, s := range targets {
		if !h.canAdminProject(ctx, userID, s.ProjectName) {
			continue
		}
		if s.Protected {
			skippedProtected++
			continue
		}
		if err := h.orch.DeleteSession(ctx, s.ID); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", shortID(s.ID, 8), err))
		} else {
			deleted++
			if h.getActiveSession(userID) == s.ID {
				h.clearActiveSession(userID)
			}
			h.tagMu.Lock()
			delete(h.tags, s.ID)
			h.tagMu.Unlock()
			h.bookmarkMu.Lock()
			delete(h.bookmarks, s.ID)
			h.bookmarkMu.Unlock()
		}
	}

	if len(errs) > 0 {
		content := h.tf("msg_cleanup_partial", deleted, len(targets), strings.Join(errs, "; "))
		if skippedProtected > 0 {
			content += "\n" + h.tf("msg_cleanup_skipped_protected", skippedProtected)
		}
		content += "\n\n" + h.t("msg_cleanup_footer")
		return &CommandResult{Type: ResultText, Content: content}
	}
	content := h.tf("msg_cleanup_done", deleted)
	if skippedProtected > 0 {
		content += "\n" + h.tf("msg_cleanup_skipped_protected", skippedProtected)
	}
	content += "\n\n" + h.t("msg_cleanup_footer")
	return &CommandResult{Type: ResultText, Content: content}
}

func (h *CommandHandler) handleRestart(ctx context.Context, userID string, args []string) *CommandResult {
	// Bulk restart: /restart all
	if len(args) > 0 && strings.ToLower(args[0]) == "all" {
		sessions, err := h.orch.ListSessions(ctx, userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
		}
		var restarted []string
		var failed []string
		for _, s := range sessions {
			if s.State != models.StateStopped && s.State != models.StateInterrupted {
				continue
			}
			if !h.canAdminProject(ctx, userID, s.ProjectName) {
				continue
			}
			if err := h.orch.StopSession(ctx, s.ID); err != nil {
				failed = append(failed, s.Name)
				continue
			}
			if err := h.orch.StartSession(ctx, s.ID); err != nil {
				failed = append(failed, s.Name)
			} else {
				restarted = append(restarted, s.Name)
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_bulk_restarted", len(restarted), len(failed))}
	}

	token := ""
	sessID := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	} else {
		sessID = h.getActiveSession(userID)
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateStopped || s.State == models.StateInterrupted {
					sessID = s.ID
					break
				}
			}
		}
	}
	if sessID == "" {
		if token != "" {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		if token == "" {
			return &CommandResult{Type: ResultText, Content: h.t("msg_no_stopped_sessions")}
		}
		return &CommandResult{Type: ResultText, Content: h.t("msg_restart_usage")}
	}
	sess, err := h.orch.GetSession(ctx, sessID)
	if err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if !h.canAdminProject(ctx, userID, sess.ProjectName) {
		return &CommandResult{Type: ResultText, Content: h.t("err_permission_denied")}
	}
	if err := h.orch.StopSession(ctx, sessID); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_stop_failed", err)}
	}
	if err := h.orch.StartSession(ctx, sessID); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_start_failed", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_restarted", sess.Name, shortID(sessID, 8)) + "\n\n" + h.t("msg_restart_footer")}
}

func (h *CommandHandler) handleCancel(ctx context.Context, userID string, args []string) *CommandResult {
	// Bulk cancel: /cancel all
	if len(args) > 0 && strings.ToLower(args[0]) == "all" {
		sessions, err := h.orch.ListSessions(ctx, userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
		}
		var cancelled []string
		var failed []string
		for _, s := range sessions {
			if s.State != models.StateRunning && s.State != models.StateIdle {
				continue
			}
			if err := h.orch.SendInterrupt(s.ID); err != nil {
				failed = append(failed, s.Name)
			} else {
				cancelled = append(cancelled, s.Name)
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_bulk_cancelled", len(cancelled), len(failed)) + "\n\n" + h.t("msg_cancel_footer")}
	}

	sessID := ""
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	} else {
		sessID = h.getActiveSession(userID)
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					sessID = s.ID
					break
				}
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_cancel_usage")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if err := h.orch.SendInterrupt(sessID); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_cancel_failed", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_cancelled", shortID(sessID, 8)) + "\n\n" + h.t("msg_cancel_footer")}
}

func (h *CommandHandler) handleClear(ctx context.Context, userID string, args []string) *CommandResult {
	// Bulk clear: /clear all
	if len(args) > 0 && strings.ToLower(args[0]) == "all" {
		sessions, err := h.orch.ListSessions(ctx, userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
		}
		totalCount := 0
		var cleared []string
		var failed []string
		for _, s := range sessions {
			if !h.canAdminProject(ctx, userID, s.ProjectName) {
				continue
			}
			count, err := h.orch.ClearQueue(s.ID)
			if err != nil {
				failed = append(failed, s.Name)
			} else if count > 0 {
				totalCount += count
				cleared = append(cleared, s.Name)
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_bulk_cleared", totalCount, len(cleared), len(failed)) + "\n\n" + h.t("msg_clear_footer")}
	}

	sessID := ""
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	} else {
		sessID = h.getActiveSession(userID)
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					sessID = s.ID
					break
				}
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_clear_usage")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	count, err := h.orch.ClearQueue(sessID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_clear_failed", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_cleared", count, shortID(sessID, 8)) + "\n\n" + h.t("msg_clear_footer")}
}

func (h *CommandHandler) handleQueue(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered

	removeIdx := 0
	argOffset := 0
	if len(args) > 0 && args[0] == "remove" {
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_queue_remove_usage")}
		}
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 1 {
			return &CommandResult{Type: ResultText, Content: h.t("err_queue_remove_invalid")}
		}
		removeIdx = n
		argOffset = 2
	}

	sessID := ""
	token := ""
	if len(args) > argOffset {
		token = args[argOffset]
		sessID = h.resolveSessionID(ctx, userID, token)
	} else {
		sessID = h.getActiveSession(userID)
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		if token != "" {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", token)}
		}
		return &CommandResult{Type: ResultText, Content: h.t("msg_queue_usage")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}

	if removeIdx > 0 {
		removed, err := h.orch.RemoveFromQueue(sessID, removeIdx)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_queue_remove_failed", err)}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_queue_removed", removeIdx, removed, shortID(sessID, 8))}
	}

	cmds, depth, err := h.orch.GetQueue(sessID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_queue_failed", err)}
	}
	if len(cmds) == 0 {
		return &CommandResult{Type: ResultText, Content: h.tf("msg_queue_empty", len(cmds), depth)}
	}
	var lines []string
	lines = append(lines, h.tf("msg_queue_title", len(cmds), depth))
	for i, c := range cmds {
		preview := c
		if !full && len([]rune(preview)) > 40 {
			preview = string([]rune(preview)[:40]) + "..."
		}
		lines = append(lines, fmt.Sprintf("%d. `%s`", i+1, preview))
	}
	lines = append(lines, "", h.t("msg_queue_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handlePS(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_ps_usage")}
	}
	text := strings.Join(args, " ")
	text = stripMarkdownCodeBlock(text)
	sessID := h.getActiveSession(userID)
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if err := h.orch.SendCommand(sessID, text); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_ps_failed", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_ps_sent", shortID(sessID, 8)) + "\n\n" + h.t("msg_ps_footer")}
}

func (h *CommandHandler) handlePreview(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered

	sessID := h.getActiveSession(userID)
	limit := 10
	if len(args) > 0 {
		// First arg might be session ID or name; try to resolve it.
		if resolved := h.resolveSessionID(ctx, userID, args[0]); resolved != args[0] {
			sessID = resolved
			if len(args) > 1 {
				if n, err := strconv.Atoi(args[1]); err == nil {
					if n < 1 {
						return &CommandResult{Type: ResultText, Content: h.tf("err_limit_invalid", n)}
					}
					limit = n
					if limit > 50 {
						limit = 50
					}
				}
			}
		} else {
			// Not a session identifier.
			if n, err := strconv.Atoi(args[0]); err == nil {
				if n < 1 {
					return &CommandResult{Type: ResultText, Content: h.tf("err_limit_invalid", n)}
				}
				limit = n
				if limit > 50 {
					limit = 50
				}
			} else {
				// Single non-numeric, non-session arg — likely a typo'd session name.
				suggestions := h.suggestSessions(ctx, userID, args[0])
				if len(suggestions) > 0 {
					return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[0], strings.Join(suggestions, ", "))}
				}
				return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", args[0])}
			}
		}
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	outputs, err := h.orch.GetSessionHistory(ctx, sessID, limit)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_preview_failed", err)}
	}
	if len(outputs) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_preview")}
	}
	var lines []string
	lines = append(lines, h.t("msg_preview_title"))
	lineNum := 1
	for i := len(outputs) - 1; i >= 0; i-- {
		o := outputs[i]
		content := o.Content
		if !full && len([]rune(content)) > 200 {
			content = truncRunes(content, 200)
		}
		lines = append(lines, fmt.Sprintf("[%d] [%s] %s", lineNum, o.CreatedAt.Format("15:04:05"), content))
		lineNum++
	}
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n") + "\n\n" + h.t("msg_preview_footer")}
}

func (h *CommandHandler) handlePage(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered

	sessID := h.getActiveSession(userID)
	page := 1
	pageExplicit := false
	argIdx := 0
	if len(args) > 0 {
		if resolved := h.resolveSessionID(ctx, userID, args[0]); resolved != args[0] {
			sessID = resolved
			argIdx = 1
		}
		if argIdx == 0 {
			if n, err := strconv.Atoi(args[0]); err == nil && n > 0 {
				page = n
				pageExplicit = true
			} else {
				suggestions := h.suggestSessions(ctx, userID, args[0])
				if len(suggestions) > 0 {
					return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[0], strings.Join(suggestions, ", "))}
				}
				return &CommandResult{Type: ResultText, Content: h.tf("err_page_invalid", args[0])}
			}
		} else if len(args) > 1 {
			if n, err := strconv.Atoi(args[1]); err == nil && n > 0 {
				page = n
				pageExplicit = true
			} else {
				suggestions := h.suggestSessions(ctx, userID, args[1])
				if len(suggestions) > 0 {
					return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[1], strings.Join(suggestions, ", "))}
				}
				return &CommandResult{Type: ResultText, Content: h.tf("err_page_invalid", args[1])}
			}
		}
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if !pageExplicit {
		key := userID + ":" + sessID
		h.lastPageMu.RLock()
		if last := h.lastPages[key]; last > 0 {
			page = last + 1
		}
		h.lastPageMu.RUnlock()
	}
	pageSize := 10
	offset := (page - 1) * pageSize
	outputs, err := h.orch.GetSessionHistoryOffset(ctx, sessID, offset, pageSize)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_page_failed", err)}
	}
	if len(outputs) == 0 {
		return &CommandResult{Type: ResultText, Content: h.tf("msg_no_page", page)}
	}
	// Track this as the last viewed page for auto-advance
	h.lastPageMu.Lock()
	h.lastPages[userID+":"+sessID] = page
	h.lastPageMu.Unlock()

	var lines []string
	lines = append(lines, h.tf("msg_page_title", page))
	lineNum := offset + 1
	for i := len(outputs) - 1; i >= 0; i-- {
		o := outputs[i]
		content := o.Content
		if !full && len([]rune(content)) > 200 {
			content = truncRunes(content, 200)
		}
		lines = append(lines, fmt.Sprintf("[%d] [%s] %s", lineNum, o.CreatedAt.Format("15:04:05"), content))
		lineNum++
	}
	if len(outputs) == pageSize {
		lines = append(lines, h.tf("msg_page_next", page+1))
	}
	allOutputs, _ := h.orch.GetSessionHistory(ctx, sessID, 0)
	total := len(allOutputs)
	totalPages := total / pageSize
	if total%pageSize > 0 {
		totalPages++
	}
	if totalPages < 1 {
		totalPages = 1
	}
	lines = append(lines, h.tf("msg_page_footer", page, totalPages, total))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleHistory(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered

	sessID := h.getActiveSession(userID)
	limit := 10
	var keyword string
	argIdx := 0
	if len(args) > 0 {
		if resolved := h.resolveSessionID(ctx, userID, args[0]); resolved != args[0] {
			sessID = resolved
			argIdx = 1
		} else {
			// Not a session identifier.
			if n, err := strconv.Atoi(args[0]); err == nil {
				if n < 1 {
					return &CommandResult{Type: ResultText, Content: h.tf("err_limit_invalid", n)}
				}
				limit = n
				if limit > 50 {
					limit = 50
				}
				argIdx = 1
			} else {
				suggestions := h.suggestSessions(ctx, userID, args[0])
				if len(suggestions) > 0 {
					return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[0], strings.Join(suggestions, ", "))}
				}
			}
		}
		remaining := args[argIdx:]
		if len(remaining) > 0 {
			if n, err := strconv.Atoi(remaining[0]); err == nil {
				if n < 1 {
					return &CommandResult{Type: ResultText, Content: h.tf("err_limit_invalid", n)}
				}
				limit = n
				if limit > 50 {
					limit = 50
				}
				remaining = remaining[1:]
			}
		}
		if len(remaining) > 0 {
			keyword = strings.ToLower(strings.Join(remaining, " "))
		}
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	cmds, err := h.orch.ListCommands(ctx, sessID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_history_failed", err)}
	}
	if len(cmds) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_history")}
	}

	var lines []string
	if keyword != "" {
		lines = append(lines, h.tf("msg_history_filtered_title", keyword))
	} else {
		lines = append(lines, h.t("msg_history_title"))
	}

	count := 0
	matched := 0
	for i, c := range cmds {
		if keyword != "" && !strings.Contains(strings.ToLower(c.Content), keyword) {
			continue
		}
		matched++
		if count >= limit {
			continue
		}
		content := c.Content
		if !full && len([]rune(content)) > 100 {
			content = truncRunes(content, 100)
		}
		if keyword != "" {
			content = highlightKeyword(content, keyword)
		}
		status := ""
		if c.Blocked {
			status = h.t("msg_blocked_badge")
		}
		lines = append(lines, fmt.Sprintf("[%d] [%s]%s %s", i+1, c.CreatedAt.Format("15:04:05"), status, content))
		count++
	}

	if keyword != "" && matched == 0 {
		return &CommandResult{Type: ResultText, Content: h.tf("msg_history_no_match", keyword, keyword)}
	}

	if count < len(cmds) || keyword != "" {
		if keyword != "" {
			lines = append(lines, h.tf("msg_history_total_filtered", count, matched))
		} else {
			lines = append(lines, h.tf("msg_history_total", count, len(cmds)))
		}
	}
	lines = append(lines, "", h.t("msg_history_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleExport(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := ""
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	} else {
		sessID = h.getActiveSession(userID)
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_export_usage")}
	}
	_, err := h.orch.GetSession(ctx, sessID)
	if err != nil {
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	path, err := h.orch.ExportSession(ctx, sessID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_export_failed", err)}
	}
	sizeStr := ""
	if fi, err := os.Stat(path); err == nil {
		sizeStr = " (" + humanSize(fi.Size()) + ")"
	}
	content := h.tf("msg_exported", shortID(sessID, 8), path) + sizeStr
	content += "\n\n" + h.t("msg_export_footer")
	return &CommandResult{Type: ResultText, Content: content}
}

func (h *CommandHandler) handleRunning(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			break
		}
	}
	var running []models.Session
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}
	for _, s := range sessions {
		if s.State == models.StateRunning || s.State == models.StateIdle {
			running = append(running, s)
		}
	}
	if len(running) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_running_empty")}
	}
	sort.Slice(running, func(i, j int) bool {
		return running[i].LastSeen.After(running[j].LastSeen)
	})
	var lines []string
	lines = append(lines, h.tf("msg_running_title", len(running)))
	for _, s := range running {
		uptime := humanDuration(time.Since(s.CreatedAt))
		queueInfo := "0/5"
		var queuePreview []string
		if cmds, depth, err := h.orch.GetQueue(s.ID); err == nil {
			queueInfo = fmt.Sprintf("%d/%d", len(cmds), depth)
			if full {
				for i, c := range cmds {
					if i >= 3 {
						break
					}
					text := truncRunes(c, 40)
					queuePreview = append(queuePreview, fmt.Sprintf("    • %s", text))
				}
				if len(cmds) > 3 {
					queuePreview = append(queuePreview, fmt.Sprintf("    %s", h.tf("msg_queue_more", len(cmds)-3)))
				}
			}
		}
		protectedMark := ""
		if s.Protected {
			protectedMark = " 📌"
		}
		lines = append(lines, fmt.Sprintf("• `%s` **%s**%s [%s] %s | %s: %s", shortID(s.ID, 8), s.Name, protectedMark, h.stateName(s.State), uptime, h.t("msg_queue_abbr"), queueInfo))
		lines = append(lines, queuePreview...)
	}
	lines = append(lines, "", h.t("msg_running_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleToday(ctx context.Context, userID string) *CommandResult {
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}
	now := time.Now()
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var today []models.Session
	for _, s := range sessions {
		if !s.CreatedAt.Before(startOfDay) {
			today = append(today, s)
		}
	}
	if len(today) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_today_sessions")}
	}
	sort.Slice(today, func(i, j int) bool {
		return today[i].CreatedAt.After(today[j].CreatedAt)
	})
	activeID := h.getActiveSession(userID)
	var lines []string
	lines = append(lines, "**"+h.tf("msg_today_title", len(today))+"**")
	lines = append(lines, "")
	for _, s := range today {
		marker := ""
		if s.ID == activeID {
			marker = h.t("msg_active_marker")
		}
		age := humanDuration(time.Since(s.CreatedAt))
		emoji := stateEmoji(s.State)
		lines = append(lines, fmt.Sprintf("• %s **%s** (`%s`) [%s] | %s%s", emoji, s.Name, shortID(s.ID, 8), h.stateName(s.State), age, marker))
	}
	lines = append(lines, "", h.tf("msg_today_footer", len(today)))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleStale(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	stopAll := false
	dryRun := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			continue
		}
		if low == "--stop-all" || low == "-s" {
			stopAll = true
			continue
		}
		if low == "--dry-run" || low == "-d" {
			dryRun = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered

	threshold := 30 * time.Minute
	if len(args) > 0 {
		if d, err := time.ParseDuration(args[0]); err == nil && d > 0 {
			threshold = d
		} else if n, err := strconv.Atoi(args[0]); err == nil && n > 0 {
			// Bare number interpreted as minutes
			threshold = time.Duration(n) * time.Minute
		} else {
			return &CommandResult{Type: ResultText, Content: h.tf("err_stale_invalid", args[0])}
		}
	}

	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}

	var stale []models.Session
	for _, s := range sessions {
		if s.LastSeen.IsZero() {
			continue
		}
		if time.Since(s.LastSeen) >= threshold {
			stale = append(stale, s)
		}
	}

	if len(stale) == 0 {
		return &CommandResult{Type: ResultText, Content: h.tf("msg_no_stale", humanDuration(threshold))}
	}

	// Sort by idle time descending
	sort.Slice(stale, func(i, j int) bool {
		return stale[i].LastSeen.Before(stale[j].LastSeen)
	})

	// Bulk stop mode (or dry-run preview)
	if stopAll {
		var toStop, toSkip int
		for _, s := range stale {
			if s.Protected {
				toSkip++
				continue
			}
			toStop++
		}
		if dryRun {
			var lines []string
			lines = append(lines, h.tf("msg_stale_dry_run", len(stale), toStop, toSkip))
			for _, s := range stale {
				icon := "⏸️"
				if s.Protected {
					icon = "🛡️"
				}
				lines = append(lines, fmt.Sprintf("%s **%s** (%s) — idle %s", icon, s.Name, shortID(s.ID, 8), humanDuration(time.Since(s.LastSeen))))
			}
			lines = append(lines, "", h.t("msg_stale_dry_run_footer"))
			return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
		}
		stopped := 0
		failed := 0
		for _, s := range stale {
			if s.Protected {
				continue
			}
			if err := h.orch.StopSession(ctx, s.ID); err != nil {
				failed++
				continue
			}
			stopped++
			if h.getActiveSession(userID) == s.ID {
				h.clearActiveSession(userID)
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_stale_stopped", stopped, failed, toSkip) + "\n\n" + h.t("msg_stale_cleanup_hint")}
	}

	activeID := h.getActiveSession(userID)
	var lines []string
	lines = append(lines, h.tf("msg_stale_title", len(stale), humanDuration(threshold)))
	for _, s := range stale {
		marker := ""
		if s.ID == activeID {
			marker = h.t("msg_active_marker")
		}
		idle := humanDuration(time.Since(s.LastSeen))
		emoji := stateEmoji(s.State)
		protectedMark := ""
		if s.Protected {
			protectedMark = " 📌"
		}
		lines = append(lines, fmt.Sprintf("• %s **%s**%s (`%s`) [%s] %s %s%s", emoji, s.Name, protectedMark, shortID(s.ID, 8), h.stateName(s.State), h.t("msg_idle"), idle, marker))
		if full {
			cmds, _ := h.orch.ListCommands(ctx, s.ID)
			if len(cmds) > 0 {
				lastCmd := cmds[0].Content
				if len([]rune(lastCmd)) > 40 {
					lastCmd = truncRunes(lastCmd, 40)
				}
				lines = append(lines, fmt.Sprintf("  ➜ `%s`", lastCmd))
			}
			outputs, _ := h.orch.GetSessionHistory(ctx, s.ID, 1)
			if len(outputs) > 0 {
				snippet := strings.TrimSpace(outputs[0].Content)
				if len([]rune(snippet)) > 60 {
					snippet = truncRunes(snippet, 60)
				}
				lines = append(lines, fmt.Sprintf("  📄 `%s`", snippet))
			}
		}
	}
	lines = append(lines, "")
	lines = append(lines, h.t("msg_stale_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleCompare(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered

	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_compare_usage")}
	}
	sid1 := h.resolveSessionID(ctx, userID, args[0])
	sid2 := h.getActiveSession(userID)
	if len(args) >= 2 {
		sid2 = h.resolveSessionID(ctx, userID, args[1])
	}
	if sid2 == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sid2 = s.ID
				break
			}
		}
	}
	if sid2 == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_compare_usage")}
	}
	s1, err := h.orch.GetSession(ctx, sid1)
	if err != nil {
		if sid1 == args[0] {
			suggestions := h.suggestSessions(ctx, userID, args[0])
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[0], strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	s2, err := h.orch.GetSession(ctx, sid2)
	if err != nil {
		if len(args) >= 2 && sid2 == args[1] {
			suggestions := h.suggestSessions(ctx, userID, args[1])
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[1], strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	cmds1, _ := h.orch.ListCommands(ctx, sid1)
	cmds2, _ := h.orch.ListCommands(ctx, sid2)
	last1, last2 := "-", "-"
	if len(cmds1) > 0 {
		last1 = cmds1[0].Content
		if !full && len([]rune(last1)) > 40 {
			last1 = truncRunes(last1, 40)
		}
	}
	if len(cmds2) > 0 {
		last2 = cmds2[0].Content
		if !full && len([]rune(last2)) > 40 {
			last2 = truncRunes(last2, 40)
		}
	}
	age1 := humanDuration(time.Since(s1.CreatedAt))
	age2 := humanDuration(time.Since(s2.CreatedAt))
	idle1 := humanDuration(time.Since(s1.LastSeen))
	idle2 := humanDuration(time.Since(s2.LastSeen))
	var lines []string
	lines = append(lines, "**"+h.t("msg_compare_title")+"**")
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf("| | **%s** | **%s** |", s1.Name, s2.Name))
	lines = append(lines, fmt.Sprintf("| ID | `%s` | `%s` |", shortID(s1.ID, 8), shortID(s2.ID, 8)))
	lines = append(lines, fmt.Sprintf("| %s | %s %s | %s %s |", h.t("msg_compare_state"), stateEmoji(s1.State), h.stateName(s1.State), stateEmoji(s2.State), h.stateName(s2.State)))
	lines = append(lines, fmt.Sprintf("| %s | %s | %s |", h.t("msg_compare_mode"), s1.Mode, s2.Mode))
	lines = append(lines, fmt.Sprintf("| %s | %s | %s |", h.t("msg_compare_agent"), s1.AgentType, s2.AgentType))
	lines = append(lines, fmt.Sprintf("| %s | %s | %s |", h.t("msg_compare_age"), age1, age2))
	lines = append(lines, fmt.Sprintf("| %s | %s | %s |", h.t("msg_compare_idle"), idle1, idle2))
	lines = append(lines, fmt.Sprintf("| %s | `%s` | `%s` |", h.t("msg_compare_last_cmd"), last1, last2))
	lines = append(lines, "", h.t("msg_compare_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleCount(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := h.getActiveSession(userID)
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_count_usage")}
	}
	sess, err := h.orch.GetSession(ctx, sessID)
	if err != nil {
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	cmds, err := h.orch.ListCommands(ctx, sessID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_commands", err)}
	}
	outputs, err := h.orch.GetSessionHistory(ctx, sessID, 0)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_preview_failed", err)}
	}
	var totalBytes, totalRunes int
	for _, o := range outputs {
		totalBytes += len(o.Content)
		totalRunes += len([]rune(o.Content))
	}
	avgLen := 0
	if len(outputs) > 0 {
		avgLen = totalRunes / len(outputs)
	}
	content := h.tf("msg_count_result", sess.Name, shortID(sessID, 8), len(cmds), len(outputs), totalRunes, humanSize(int64(totalBytes)), avgLen)
	content += "\n\n" + h.t("msg_count_footer")
	return &CommandResult{Type: ResultText, Content: content}
}

func (h *CommandHandler) handleDiff(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_diff_usage")}
	}
	sid1 := h.resolveSessionID(ctx, userID, args[0])
	sid2 := h.getActiveSession(userID)
	if len(args) >= 2 {
		sid2 = h.resolveSessionID(ctx, userID, args[1])
	}
	if sid2 == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sid2 = s.ID
				break
			}
		}
	}
	if sid2 == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_diff_usage")}
	}
	s1, err := h.orch.GetSession(ctx, sid1)
	if err != nil {
		if sid1 == args[0] {
			suggestions := h.suggestSessions(ctx, userID, args[0])
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[0], strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	s2, err := h.orch.GetSession(ctx, sid2)
	if err != nil {
		if len(args) >= 2 && sid2 == args[1] {
			suggestions := h.suggestSessions(ctx, userID, args[1])
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[1], strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	cmds1, err := h.orch.ListCommands(ctx, sid1)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_commands", err)}
	}
	cmds2, err := h.orch.ListCommands(ctx, sid2)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_commands", err)}
	}

	// Build normalized command sets for comparison
	set1 := make(map[string]bool)
	set2 := make(map[string]bool)
	for _, c := range cmds1 {
		set1[strings.TrimSpace(c.Content)] = true
	}
	for _, c := range cmds2 {
		set2[strings.TrimSpace(c.Content)] = true
	}

	var shared, only1, only2 []string
	for c := range set1 {
		if set2[c] {
			shared = append(shared, c)
		} else {
			only1 = append(only1, c)
		}
	}
	for c := range set2 {
		if !set1[c] {
			only2 = append(only2, c)
		}
	}
	sort.Strings(shared)
	sort.Strings(only1)
	sort.Strings(only2)

	var lines []string
	lines = append(lines, "**"+h.tf("msg_diff_title", s1.Name, s2.Name)+"**")
	lines = append(lines, "")
	lines = append(lines, fmt.Sprintf(h.t("msg_diff_shared"), len(shared)))
	for _, c := range shared {
		lines = append(lines, "  • `"+c+"`")
	}
	if len(only1) > 0 {
		lines = append(lines, "")
		lines = append(lines, fmt.Sprintf(h.t("msg_diff_only"), s1.Name, len(only1)))
		for _, c := range only1 {
			lines = append(lines, "  • `"+c+"`")
		}
	}
	if len(only2) > 0 {
		lines = append(lines, "")
		lines = append(lines, fmt.Sprintf(h.t("msg_diff_only"), s2.Name, len(only2)))
		for _, c := range only2 {
			lines = append(lines, "  • `"+c+"`")
		}
	}
	if len(shared) == 0 && len(only1) == 0 && len(only2) == 0 {
		lines = append(lines, h.t("msg_diff_empty"))
	}
	lines = append(lines, "", h.t("msg_diff_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleBroadcast(ctx context.Context, userID string, args []string) *CommandResult {
	quiet := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--quiet" || low == "-q" {
			quiet = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_broadcast_usage")}
	}
	cmdText := strings.Join(args, " ")
	cmdText = stripMarkdownCodeBlock(cmdText)
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}
	var targets []string
	for _, s := range sessions {
		if s.State == models.StateRunning || s.State == models.StateIdle {
			targets = append(targets, s.ID)
		}
	}
	if len(targets) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_broadcast_no_targets")}
	}
	var failed []string
	for _, sessID := range targets {
		if err := h.orch.SendCommand(sessID, cmdText); err != nil {
			failed = append(failed, shortID(sessID, 8))
		}
	}
	var lines []string
	lines = append(lines, h.tf("msg_broadcast_sent", cmdText, len(targets)))
	if quiet {
		lines = append(lines, "")
		lines = append(lines, h.tf("msg_broadcast_ok", len(targets)-len(failed), len(failed)))
		lines = append(lines, "", h.t("msg_broadcast_footer"))
		return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
	}
	for _, sessID := range targets {
		sess, _ := h.orch.GetSession(ctx, sessID)
		name := sessID
		if sess != nil {
			name = sess.Name
		}
		icon := "✅"
		for _, f := range failed {
			if f == shortID(sessID, 8) {
				icon = "❌"
				break
			}
		}
		lines = append(lines, fmt.Sprintf("%s **%s** (`%s`)", icon, name, shortID(sessID, 8)))
	}
	if len(failed) > 0 {
		lines = append(lines, "")
		lines = append(lines, h.tf("msg_broadcast_failed", len(failed)))
	}
	lines = append(lines, "", h.t("msg_broadcast_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleSendto(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_sendto_usage")}
	}
	// Single argument: treat as command text and send to active session
	sessID := ""
	cmdText := ""
	if len(args) == 1 {
		sessID = h.getActiveSession(userID)
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					sessID = s.ID
					break
				}
			}
		}
		cmdText = args[0]
	} else {
		sessID = h.resolveSessionID(ctx, userID, args[0])
		cmdText = strings.Join(args[1:], " ")
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_sendto_usage")}
	}
	if len(args) == 1 {
		if _, err := h.orch.GetSession(ctx, sessID); err != nil {
			h.clearActiveSession(userID)
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
		}
	} else if len(args) > 1 && sessID == args[0] {
		// If resolve didn't change it, maybe it's a literal ID we should still try
		sess, err := h.orch.GetSession(ctx, sessID)
		if err != nil || sess == nil {
			suggestions := h.suggestSessions(ctx, userID, args[0])
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[0], strings.Join(suggestions, ", "))}
			}
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", sessID)}
		}
	}
	cmdText = stripMarkdownCodeBlock(cmdText)
	if err := h.orch.SendCommand(sessID, cmdText); err != nil {
		return h.sendErrorResult(err)
	}
	content := h.tf("msg_sendto_sent", cmdText, shortID(sessID, 8))
	if cmds, depth, err := h.orch.GetQueue(sessID); err == nil {
		content += "\n" + h.tf("msg_sendto_queue", len(cmds), depth)
	}
	return &CommandResult{Type: ResultText, Content: content + "\n\n" + h.t("msg_sendto_footer")}
}

func (h *CommandHandler) handlePin(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := h.getActiveSession(userID)
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	} else {
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					sessID = s.ID
					break
				}
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_pin_usage")}
	}
	// Verify session exists
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}

	h.pinMu.Lock()
	if _, ok := h.pinned[sessID]; ok {
		delete(h.pinned, sessID)
		h.pinMu.Unlock()
		return &CommandResult{Type: ResultText, Content: h.tf("msg_unpinned", shortID(sessID, 8)) + "\n\n" + h.t("msg_pin_footer")}
	}
	h.pinned[sessID] = struct{}{}
	h.pinMu.Unlock()
	return &CommandResult{Type: ResultText, Content: h.tf("msg_pinned", shortID(sessID, 8)) + "\n\n" + h.t("msg_pin_footer")}
}

func (h *CommandHandler) handleTag(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_tag_usage")}
	}
	sessID := h.getActiveSession(userID)
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}

	sub := strings.ToLower(args[0])
	switch sub {
	case "add":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_tag_add_usage")}
		}
		tag := strings.TrimSpace(args[1])
		h.tagMu.Lock()
		for _, t := range h.tags[sessID] {
			if t == tag {
				h.tagMu.Unlock()
				return &CommandResult{Type: ResultText, Content: h.tf("msg_tag_exists", tag)}
			}
		}
		h.tags[sessID] = append(h.tags[sessID], tag)
		h.tagMu.Unlock()
		return &CommandResult{Type: ResultText, Content: h.tf("msg_tag_added", tag) + "\n\n" + h.t("msg_tag_footer")}
	case "remove", "rm":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_tag_remove_usage")}
		}
		tag := strings.TrimSpace(args[1])
		h.tagMu.Lock()
		var filtered []string
		removed := false
		for _, t := range h.tags[sessID] {
			if t == tag {
				removed = true
				continue
			}
			filtered = append(filtered, t)
		}
		h.tags[sessID] = filtered
		h.tagMu.Unlock()
		if removed {
			return &CommandResult{Type: ResultText, Content: h.tf("msg_tag_removed", tag) + "\n\n" + h.t("msg_tag_footer")}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_tag_not_found", tag)}
	case "clear":
		h.tagMu.Lock()
		delete(h.tags, sessID)
		h.tagMu.Unlock()
		return &CommandResult{Type: ResultText, Content: h.t("msg_tag_cleared") + "\n\n" + h.t("msg_tag_footer")}
	case "list":
		h.tagMu.RLock()
		list := h.tags[sessID]
		h.tagMu.RUnlock()
		if len(list) == 0 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_no_tags")}
		}
		return &CommandResult{Type: ResultText, Content: fmt.Sprintf("🏷️ %s\n\n%s", h.tf("msg_tags_title", len(list), strings.Join(list, ", ")), h.t("msg_tag_list_footer"))}
	default:
		validTag := []string{"add", "remove", "clear", "list"}
		var candidates []string
		for _, v := range validTag {
			if levenshtein(sub, v) <= 2 {
				candidates = append(candidates, v)
			}
		}
		if len(candidates) > 0 {
			sort.Strings(candidates)
			return &CommandResult{Type: ResultText, Content: h.tf("msg_tag_invalid_suggest", sub, strings.Join(candidates, ", "))}
		}
		return &CommandResult{Type: ResultText, Content: h.t("msg_tag_usage")}
	}
}

func (h *CommandHandler) handleTags(ctx context.Context, userID string) *CommandResult {
	sessID := h.getActiveSession(userID)
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	h.tagMu.RLock()
	list := h.tags[sessID]
	h.tagMu.RUnlock()
	if len(list) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_tags")}
	}
	return &CommandResult{Type: ResultText, Content: fmt.Sprintf("🏷️ %s\n\n%s", h.tf("msg_tags_title", len(list), strings.Join(list, ", ")), h.t("msg_tag_list_footer"))}
}

func (h *CommandHandler) handleTop(ctx context.Context, userID string, args []string) *CommandResult {
	sortByName := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--name" || low == "-n" {
			sortByName = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered

	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}
	if len(sessions) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_sessions")}
	}

	activeID := h.getActiveSession(userID)

	if sortByName {
		sort.Slice(sessions, func(i, j int) bool {
			return strings.ToLower(sessions[i].Name) < strings.ToLower(sessions[j].Name)
		})
		var lines []string
		lines = append(lines, "**"+h.t("msg_top_title_name")+"**")
		lines = append(lines, "")
		for _, s := range sessions {
			marker := ""
			if s.ID == activeID {
				marker = h.t("msg_active_marker")
			}
			emoji := stateEmoji(s.State)
			lines = append(lines, fmt.Sprintf("• %s **%s** (`%s`) [%s]%s", emoji, s.Name, shortID(s.ID, 8), h.stateName(s.State), marker))
		}
		lines = append(lines, "", h.t("msg_top_footer"))
		return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
	}

	// Default: Sort by activity
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[j].LastSeen.After(sessions[i].LastSeen)
	})

	var lines []string
	lines = append(lines, "**"+h.tf("msg_top_title", len(sessions))+"**")
	lines = append(lines, "")
	limit := 5
	if len(args) > 0 {
		if n, err := strconv.Atoi(args[0]); err == nil && n > 0 {
			limit = n
			if limit > 20 {
				limit = 20
			}
		} else {
			return &CommandResult{Type: ResultText, Content: h.tf("err_top_invalid", args[0])}
		}
	}
	if len(sessions) < limit {
		limit = len(sessions)
	}
	for i := 0; i < limit; i++ {
		s := sessions[i]
		marker := ""
		if s.ID == activeID {
			marker = h.t("msg_active_marker")
		}
		idleSince := humanDuration(time.Since(s.LastSeen))
		emoji := stateEmoji(s.State)
		lines = append(lines, fmt.Sprintf("%d. %s **%s** (`%s`) [%s] | %s %s%s", i+1, emoji, s.Name, shortID(s.ID, 8), h.stateName(s.State), h.t("msg_idle"), idleSince, marker))
	}
	lines = append(lines, "", h.t("msg_top_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleDashboard(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
		}
	}

	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}
	var active []models.Session
	for _, s := range sessions {
		if s.State == models.StateRunning || s.State == models.StateIdle || s.State == models.StateWaitingApproval {
			active = append(active, s)
		}
	}
	if len(active) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_active_dashboard")}
	}
	sort.Slice(active, func(i, j int) bool {
		return active[i].LastSeen.After(active[j].LastSeen)
	})
	activeID := h.getActiveSession(userID)
	var lines []string
	lines = append(lines, "**"+h.tf("msg_dashboard_title", len(active))+"**")
	lines = append(lines, "")
	for _, s := range active {
		marker := ""
		if s.ID == activeID {
			marker = h.t("msg_active_marker")
		}
		idleSince := humanDuration(time.Since(s.LastSeen))
		emoji := stateEmoji(s.State)
		// Last command
		lastCmd := "—"
		cmds, _ := h.orch.ListCommands(ctx, s.ID)
		if len(cmds) > 0 {
			lastCmd = cmds[0].Content
			if !full && len([]rune(lastCmd)) > 40 {
				lastCmd = truncRunes(lastCmd, 40)
			}
		}
		// Last output snippet
		snippet := ""
		outputs, _ := h.orch.GetSessionHistory(ctx, s.ID, 1)
		if len(outputs) > 0 {
			snippet = strings.TrimSpace(outputs[0].Content)
			if !full && len([]rune(snippet)) > 60 {
				snippet = truncRunes(snippet, 60)
			}
		}
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("%s **%s** (`%s`) [%s] %s %s%s\n", emoji, s.Name, shortID(s.ID, 8), h.stateName(s.State), h.t("msg_idle"), idleSince, marker))
		sb.WriteString(fmt.Sprintf("  ➜ `%s`\n", lastCmd))
		if snippet != "" {
			sb.WriteString(fmt.Sprintf("  📄 `%s`\n", snippet))
		}
		lines = append(lines, sb.String())
	}
	lines = append(lines, "", h.t("msg_dashboard_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleStats(ctx context.Context, userID string) *CommandResult {
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}
	var (
		total                = len(sessions)
		running, idle        int
		stopped, interrupted int
		waiting              int
		active               int
		oldest, newest       time.Time
	)
	if total > 0 {
		oldest = sessions[0].CreatedAt
		newest = sessions[0].CreatedAt
	}
	for _, s := range sessions {
		switch s.State {
		case models.StateRunning:
			running++
			active++
		case models.StateIdle:
			idle++
			active++
		case models.StateStopped:
			stopped++
		case models.StateInterrupted:
			interrupted++
		case models.StateWaitingApproval:
			waiting++
		}
		if s.CreatedAt.Before(oldest) {
			oldest = s.CreatedAt
		}
		if s.CreatedAt.After(newest) {
			newest = s.CreatedAt
		}
	}
	// Aggregate command/output/storage metrics across all sessions
	var totalCmds, totalOuts, totalBytes int
	for _, s := range sessions {
		if cmds, err := h.orch.ListCommands(ctx, s.ID); err == nil {
			totalCmds += len(cmds)
		}
		if outputs, err := h.orch.GetSessionHistory(ctx, s.ID, 0); err == nil {
			totalOuts += len(outputs)
			for _, o := range outputs {
				totalBytes += len(o.Content)
			}
		}
	}
	var lines []string
	lines = append(lines, "**"+h.t("msg_stats_title")+"**")
	lines = append(lines, "")
	lines = append(lines, h.tf("msg_stats_total", total))
	if running > 0 {
		lines = append(lines, h.tf("msg_stats_running", running))
	}
	if idle > 0 {
		lines = append(lines, h.tf("msg_stats_idle", idle))
	}
	if active > 0 {
		lines = append(lines, h.tf("msg_stats_active", active))
	}
	if stopped > 0 {
		lines = append(lines, h.tf("msg_stats_stopped", stopped))
	}
	if interrupted > 0 {
		lines = append(lines, h.tf("msg_stats_interrupted", interrupted))
	}
	if waiting > 0 {
		lines = append(lines, h.tf("msg_stats_waiting", waiting))
	}
	if total > 0 {
		lines = append(lines, "")
		lines = append(lines, h.tf("msg_stats_total_cmd", totalCmds))
		lines = append(lines, h.tf("msg_stats_total_out", totalOuts))
		lines = append(lines, h.tf("msg_stats_total_storage", humanSize(int64(totalBytes))))
		lines = append(lines, "")
		lines = append(lines, h.tf("msg_stats_oldest", humanDuration(time.Since(oldest))))
		lines = append(lines, h.tf("msg_stats_newest", humanDuration(time.Since(newest))))
	}
	lines = append(lines, "", h.t("msg_stats_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleSummary(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := h.getActiveSession(userID)
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_summary_usage")}
	}
	sess, err := h.orch.GetSession(ctx, sessID)
	if err != nil {
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	cmds, err := h.orch.ListCommands(ctx, sessID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_history_failed", err)}
	}
	outputs, err := h.orch.GetSessionHistory(ctx, sessID, 0)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_preview_failed", err)}
	}
	var lastActivity string
	if len(outputs) > 0 {
		lastActivity = humanDuration(time.Since(outputs[0].CreatedAt)) + " " + h.t("msg_ago")
	} else if len(cmds) > 0 {
		lastActivity = humanDuration(time.Since(cmds[0].CreatedAt)) + " " + h.t("msg_ago")
	} else {
		lastActivity = "—"
	}
	duration := humanDuration(time.Since(sess.CreatedAt))
	lines := []string{
		"**" + h.tf("msg_summary_title", sess.Name, shortID(sess.ID, 8)) + "**",
		"",
		h.tf("msg_summary_state", h.stateName(sess.State)),
		h.tf("msg_summary_duration", duration),
		h.tf("msg_summary_commands", len(cmds)),
		h.tf("msg_summary_outputs", len(outputs)),
		h.tf("msg_summary_last_activity", lastActivity),
	}
	if sess.Protected {
		lines = append(lines, h.t("msg_summary_protected"))
	}
	lines = append(lines, "", h.t("msg_summary_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleSearch(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_search_usage")}
	}
	full := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_search_usage")}
	}
	keyword := strings.ToLower(args[0])

	// Determine search scope and limit
	targetSessID := ""
	searchAll := false
	limit := 50

	if len(args) == 1 {
		// /search <keyword> — current session only
		targetSessID = h.getActiveSession(userID)
		if targetSessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					targetSessID = s.ID
					break
				}
			}
		}
		if targetSessID == "" {
			return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
		}
	} else if len(args) == 2 {
		// Could be: --all / -a / <session> / <limit>
		arg := strings.ToLower(args[1])
		if arg == "--all" || arg == "-a" {
			searchAll = true
		} else if n, err := strconv.Atoi(args[1]); err == nil {
			if n < 1 {
				return &CommandResult{Type: ResultText, Content: h.tf("err_limit_invalid", n)}
			}
			limit = n
			if limit > 200 {
				limit = 200
			}
			targetSessID = h.getActiveSession(userID)
			if targetSessID == "" {
				sessions, _ := h.orch.ListSessions(ctx, userID)
				for _, s := range sessions {
					if s.State == models.StateRunning || s.State == models.StateIdle {
						targetSessID = s.ID
						break
					}
				}
			}
			if targetSessID == "" {
				return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
			}
		} else {
			resolved := h.resolveSessionID(ctx, userID, args[1])
			if _, err := h.orch.GetSession(ctx, resolved); err != nil {
				if resolved == args[1] {
					suggestions := h.suggestSessions(ctx, userID, args[1])
					if len(suggestions) > 0 {
						return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[1], strings.Join(suggestions, ", "))}
					}
				}
				return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
			}
			targetSessID = resolved
		}
	} else {
		// 3+ args: try first extra as session, second as limit
		resolved := h.resolveSessionID(ctx, userID, args[1])
		if _, err := h.orch.GetSession(ctx, resolved); err != nil {
			if resolved == args[1] {
				suggestions := h.suggestSessions(ctx, userID, args[1])
				if len(suggestions) > 0 {
					return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[1], strings.Join(suggestions, ", "))}
				}
			}
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
		}
		targetSessID = resolved
		if n, err := strconv.Atoi(args[2]); err == nil {
			if n < 1 {
				return &CommandResult{Type: ResultText, Content: h.tf("err_limit_invalid", n)}
			}
			limit = n
			if limit > 200 {
				limit = 200
			}
		}
	}

	if !searchAll && targetSessID == "" {
		targetSessID = h.getActiveSession(userID)
		if targetSessID == "" {
			return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
		}
	}

	var allOutputs []models.Output
	scannedOutputs := 0
	scannedSessions := 0
	if searchAll {
		sessions, err := h.orch.ListSessions(ctx, userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
		}
		for _, s := range sessions {
			outputs, err := h.orch.GetSessionHistory(ctx, s.ID, 0)
			if err != nil {
				continue
			}
			scannedSessions++
			scannedOutputs += len(outputs)
			for _, o := range outputs {
				o.Content = fmt.Sprintf("[%s] %s", s.Name, o.Content)
				allOutputs = append(allOutputs, o)
			}
		}
	} else {
		outputs, err := h.orch.GetSessionHistory(ctx, targetSessID, limit)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_preview_failed", err)}
		}
		scannedOutputs = len(outputs)
		allOutputs = outputs
	}

	var matches []string
	for _, o := range allOutputs {
		if strings.Contains(strings.ToLower(o.Content), keyword) {
			content := o.Content
			if !full && len([]rune(content)) > 300 {
				content = truncRunes(content, 300)
			}
			content = highlightKeyword(content, keyword)
			matches = append(matches, fmt.Sprintf("[%s] %s", o.CreatedAt.Format("15:04:05"), content))
		}
	}
	if len(matches) == 0 {
		return &CommandResult{Type: ResultText, Content: h.tf("msg_no_search_results", keyword)}
	}
	var lines []string
	if searchAll {
		lines = append(lines, h.tf("msg_search_all_results", len(matches), keyword))
	} else {
		lines = append(lines, h.tf("msg_search_results", len(matches), keyword))
	}
	lines = append(lines, "")
	for _, m := range matches {
		lines = append(lines, m)
	}
	if searchAll {
		lines = append(lines, h.tf("msg_search_scanned_all", scannedSessions, scannedOutputs, len(matches)))
	} else {
		lines = append(lines, h.tf("msg_search_scanned", scannedOutputs, len(matches)))
	}
	lines = append(lines, h.t("msg_search_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleBookmark(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := h.getActiveSession(userID)
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if len(args) > 0 && strings.ToLower(args[0]) == "clear" {
		h.bookmarkMu.Lock()
		delete(h.bookmarks, sessID)
		h.bookmarkMu.Unlock()
		return &CommandResult{Type: ResultText, Content: h.t("msg_bookmarks_cleared")}
	}
	outputs, err := h.orch.GetSessionHistory(ctx, sessID, 1)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_preview_failed", err)}
	}
	if len(outputs) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_preview")}
	}
	note := ""
	if len(args) > 0 {
		note = strings.Join(args, " ")
	}
	h.bookmarkMu.Lock()
	defer h.bookmarkMu.Unlock()
	h.bookmarks[sessID] = append(h.bookmarks[sessID], Bookmark{
		Content:   outputs[0].Content,
		Note:      note,
		CreatedAt: time.Now(),
	})
	count := len(h.bookmarks[sessID])
	return &CommandResult{Type: ResultText, Content: h.tf("msg_bookmarked", count) + "\n\n" + h.t("msg_bookmark_save_footer")}
}

func (h *CommandHandler) handleBookmarks(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
		}
	}

	sessID := h.getActiveSession(userID)
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	h.bookmarkMu.RLock()
	list := h.bookmarks[sessID]
	h.bookmarkMu.RUnlock()
	if len(list) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_bookmarks")}
	}
	var lines []string
	lines = append(lines, h.tf("msg_bookmarks_title", len(list)))
	lines = append(lines, "")
	for i, b := range list {
		content := b.Content
		if !full && len([]rune(content)) > 200 {
			content = truncRunes(content, 200)
		}
		num := i + 1
		if b.Note != "" {
			lines = append(lines, fmt.Sprintf("%d. [%s] **%s**\n%s", num, b.CreatedAt.Format("15:04:05"), b.Note, content))
		} else {
			lines = append(lines, fmt.Sprintf("%d. [%s] %s", num, b.CreatedAt.Format("15:04:05"), content))
		}
	}
	lines = append(lines, h.t("msg_bookmarks_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleLast(ctx context.Context, userID string) *CommandResult {
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}
	var candidates []models.Session
	for _, s := range sessions {
		if s.State == models.StateRunning || s.State == models.StateIdle || s.State == models.StateWaitingApproval {
			candidates = append(candidates, s)
		}
	}
	if len(candidates) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("err_last_no_session")}
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].UpdatedAt.After(candidates[j].UpdatedAt)
	})
	target := &candidates[0]
	h.setActiveSession(userID, target.ID)
	return &CommandResult{Type: ResultText, Content: h.tf("msg_last_switched", target.Name, shortID(target.ID, 8), h.stateName(target.State)) + "\n\n" + h.t("msg_last_footer")}
}

func (h *CommandHandler) handleWhoami(ctx context.Context, userID string) *CommandResult {
	role := "user"
	parts := strings.SplitN(userID, ":", 2)
	if len(parts) == 2 {
		role = h.orch.GetUserRole(ctx, parts[0], parts[1])
	}
	sessions, _ := h.orch.ListSessions(ctx, userID)
	var active int
	for _, s := range sessions {
		if s.State == models.StateRunning || s.State == models.StateIdle {
			active++
		}
	}
	limit := h.orch.GetMaxSessionsPerUser()
	quotaStr := fmt.Sprintf("%d/%d", len(sessions), limit)
	if limit == 0 {
		quotaStr = fmt.Sprintf("%d/%s", len(sessions), h.t("msg_unlimited"))
	}
	lines := []string{
		"**" + h.t("msg_whoami_title") + "**",
		"",
		h.tf("msg_whoami_id", userID),
		h.tf("msg_whoami_role", role),
		h.tf("msg_whoami_sessions", len(sessions), active),
		h.tf("msg_whoami_quota", quotaStr),
	}
	lines = append(lines, "", h.t("msg_whoami_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleUptime() *CommandResult {
	if h.startTime.IsZero() {
		return &CommandResult{Type: ResultText, Content: "—"}
	}
	elapsed := humanDuration(time.Since(h.startTime))
	started := h.startTime.Format("2006-01-02 15:04:05")
	content := h.tf("msg_uptime", elapsed, started)
	content += "\n\n" + h.t("msg_uptime_footer")
	return &CommandResult{Type: ResultText, Content: content}
}

func (h *CommandHandler) handleQuota(ctx context.Context, userID string) *CommandResult {
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}
	limit := h.orch.GetMaxSessionsPerUser()
	used := len(sessions)
	limitStr := fmt.Sprintf("%d", limit)
	if limit == 0 {
		limitStr = h.t("msg_quota_unlimited")
	}
	content := h.tf("msg_quota", used, limit, limitStr)
	content += "\n\n" + h.t("msg_quota_footer")
	return &CommandResult{Type: ResultText, Content: content}
}

func (h *CommandHandler) handleHint(ctx context.Context, userID string) *CommandResult {
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}

	if len(sessions) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_hint_no_sessions")}
	}

	var hints []string
	var active, waitingApproval, stopped, staleCount int
	var activeSess *models.Session
	var waitingSess *models.Session
	var stoppedSess []models.Session
	staleThreshold := 30 * time.Minute

	for i := range sessions {
		s := &sessions[i]
		switch s.State {
		case models.StateRunning, models.StateIdle:
			active++
			if activeSess == nil {
				activeSess = s
			}
		case models.StateWaitingApproval:
			waitingApproval++
			if waitingSess == nil {
				waitingSess = s
			}
		case models.StateStopped, models.StateInterrupted:
			stopped++
			stoppedSess = append(stoppedSess, *s)
		}
		if !s.LastSeen.IsZero() && time.Since(s.LastSeen) >= staleThreshold {
			staleCount++
		}
	}

	if waitingApproval > 0 {
		hints = append(hints, h.tf("msg_hint_waiting_approval", waitingApproval, waitingSess.Name))
	}

	if active > 0 && activeSess != nil {
		idleStr := ""
		if !activeSess.LastSeen.IsZero() {
			idle := time.Since(activeSess.LastSeen)
			if idle > 3*time.Minute {
				idleStr = h.tf("msg_hint_idle_warn", humanDuration(idle))
			}
		}
		hints = append(hints, h.tf("msg_hint_active", activeSess.Name, stateEmoji(activeSess.State), idleStr))
	}

	if stopped > 0 {
		names := make([]string, 0, min(3, len(stoppedSess)))
		for i := 0; i < min(3, len(stoppedSess)); i++ {
			names = append(names, stoppedSess[i].Name)
		}
		hints = append(hints, h.tf("msg_hint_stopped", stopped, strings.Join(names, ", ")))
	}

	// Check stale sessions
	if staleCount > 0 {
		hints = append(hints, h.tf("msg_hint_stale", staleCount))
	}

	// Check active session queue
	if activeSess != nil {
		if cmds, _, err := h.orch.GetQueue(activeSess.ID); err == nil && len(cmds) > 0 {
			hints = append(hints, h.tf("msg_hint_queue", len(cmds)))
		}
	}

	// Check quota
	limit := h.orch.GetMaxSessionsPerUser()
	if limit > 0 && len(sessions) >= limit-2 {
		hints = append(hints, h.tf("msg_hint_quota", len(sessions), limit))
	}

	if len(hints) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_hint_all_good")}
	}

	lines := append([]string{h.t("msg_hint_title")}, hints...)
	lines = append(lines, "", h.t("msg_hint_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleTime() *CommandResult {
	now := time.Now()
	content := h.tf("msg_time", now.Format("2006-01-02 15:04:05"), now.Location().String())
	content += "\n\n" + h.t("msg_time_footer")
	return &CommandResult{Type: ResultText, Content: content}
}

func (h *CommandHandler) handleConfig() *CommandResult {
	if h.cfg == nil {
		return &CommandResult{Type: ResultText, Content: h.t("err_config_unavailable")}
	}
	cfg := h.cfg
	idle := fmt.Sprintf("%d %s", cfg.IdleTimeoutMins, h.t("msg_min"))
	if cfg.IdleTimeoutMins == 0 {
		idle = h.t("msg_disabled")
	}
	maxSess := fmt.Sprintf("%d", cfg.MaxSessionsPerUser)
	if cfg.MaxSessionsPerUser == 0 {
		maxSess = h.t("msg_unlimited")
	}
	keepDays := fmt.Sprintf("%d %s", cfg.OutputKeepDays, h.t("msg_days"))
	if cfg.OutputKeepDays == 0 {
		keepDays = h.t("msg_disabled")
	}
	var lines []string
	lines = append(lines, h.t("msg_config_title"))
	lines = append(lines, fmt.Sprintf("• %s: `%s`", h.t("msg_config_platform"), cfg.Platform))
	lines = append(lines, fmt.Sprintf("• %s: `%s`", h.t("msg_config_workspace"), cfg.Server.WorkspaceDir))
	lines = append(lines, fmt.Sprintf("• %s: `%s`", h.t("msg_config_idle_timeout"), idle))
	lines = append(lines, fmt.Sprintf("• %s: `%s`", h.t("msg_config_max_sessions"), maxSess))
	lines = append(lines, fmt.Sprintf("• %s: `%d`", h.t("msg_config_queue_depth"), cfg.QueueDepth))
	lines = append(lines, fmt.Sprintf("• %s: %.1f / %d", h.t("msg_config_rate_limit"), cfg.RateLimitRPS, cfg.RateLimitBurst))
	lines = append(lines, fmt.Sprintf("• %s: `%s`", h.t("msg_config_keep_days"), keepDays))
	lines = append(lines, fmt.Sprintf("• %s: `%s`", h.t("msg_config_default_project"), h.orch.GetDefaultProject()))
	lines = append(lines, fmt.Sprintf("• %s: `%s`", h.t("msg_config_display_mode"), cfg.Display.Mode))
	lines = append(lines, fmt.Sprintf("• %s: `%v`", h.t("msg_config_attachment"), cfg.AttachmentSend))
	lines = append(lines, "", h.t("msg_config_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleRepeat(ctx context.Context, userID string) *CommandResult {
	sessID := h.getActiveSession(userID)
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	cmds, err := h.orch.ListCommands(ctx, sessID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_repeat_failed", err)}
	}
	var lastCmd string
	for _, c := range cmds {
		if c.Blocked || isMetaCommand(c.Content) {
			continue
		}
		lastCmd = c.Content
		break
	}
	if lastCmd == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_repeat_valid")}
	}
	if err := h.orch.SendCommand(sessID, lastCmd); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_send_command", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_repeated", lastCmd) + "\n\n" + h.t("msg_repeat_footer")}
}

func (h *CommandHandler) handleRedo(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := h.getActiveSession(userID)
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_redo_usage")}
	}
	cmds, err := h.orch.ListCommands(ctx, sessID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_history_failed", err)}
	}

	n, err := strconv.Atoi(args[0])
	if err == nil {
		if n < 1 {
			return &CommandResult{Type: ResultText, Content: h.tf("err_redo_invalid", n)}
		}
		if n > len(cmds) {
			return &CommandResult{Type: ResultText, Content: h.tf("msg_redo_out_of_range", n, len(cmds))}
		}
		// cmds[0] is newest, so /redo 1 maps to cmds[0]
		cmd := cmds[n-1]
		if cmd.Blocked {
			return &CommandResult{Type: ResultText, Content: h.tf("msg_redo_blocked", cmd.Content)}
		}
		text := stripMarkdownCodeBlock(cmd.Content)
		if err := h.orch.SendCommand(sessID, text); err != nil {
			return h.sendErrorResult(err)
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_redo_sent", n, cmd.Content) + "\n\n" + h.t("msg_redo_footer")}
	}

	// Keyword search mode: find most recent command containing the keyword
	keyword := strings.ToLower(args[0])
	for _, c := range cmds {
		if isMetaCommand(c.Content) {
			continue
		}
		if strings.Contains(strings.ToLower(c.Content), keyword) {
			if c.Blocked {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_redo_blocked", c.Content)}
			}
			text := stripMarkdownCodeBlock(c.Content)
			if err := h.orch.SendCommand(sessID, text); err != nil {
				return h.sendErrorResult(err)
			}
			return &CommandResult{Type: ResultText, Content: h.tf("msg_redo_keyword_sent", keyword, c.Content) + "\n\n" + h.t("msg_redo_footer")}
		}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_redo_no_match", keyword)}
}

func (h *CommandHandler) handleCopy(ctx context.Context, userID string, args []string) *CommandResult {
	sessID := h.getActiveSession(userID)
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_copy_usage")}
	}
	// Check if first arg is a session ID/name
	argIdx := 0
	token := args[0]
	resolved := h.resolveSessionID(ctx, userID, token)
	if resolved != token {
		sessID = resolved
		argIdx = 1
		if len(args) == 1 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_copy_usage")}
		}
	} else if _, err := strconv.Atoi(token); err != nil {
		// Not a number; may be a misspelled session name
		if _, err := h.orch.GetSession(ctx, token); err != nil {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	cmdStr := args[argIdx]
	cmds, err := h.orch.ListCommands(ctx, sessID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_history_failed", err)}
	}

	// Numeric mode: /copy 3
	if n, err := strconv.Atoi(cmdStr); err == nil {
		if n < 1 {
			return &CommandResult{Type: ResultText, Content: h.tf("err_copy_invalid", n)}
		}
		if n > len(cmds) {
			return &CommandResult{Type: ResultText, Content: h.tf("msg_redo_out_of_range", n, len(cmds))}
		}
		cmd := cmds[n-1]
		text := stripMarkdownCodeBlock(cmd.Content)
		content := h.tf("msg_copy_result", n, text)
		content += "\n\n" + h.t("msg_copy_footer")
		return &CommandResult{Type: ResultText, Content: content}
	}

	// Keyword search mode
	keyword := strings.ToLower(cmdStr)
	for _, c := range cmds {
		if strings.Contains(strings.ToLower(c.Content), keyword) {
			text := stripMarkdownCodeBlock(c.Content)
			content := h.tf("msg_copy_keyword_result", keyword, text)
			content += "\n\n" + h.t("msg_copy_footer")
			return &CommandResult{Type: ResultText, Content: content}
		}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_copy_no_match", keyword)}
}

func (h *CommandHandler) handleBlocked(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	showAll := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			continue
		}
		if low == "--all" || low == "-a" {
			showAll = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered

	if showAll {
		sessions, err := h.orch.ListSessions(ctx, userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
		}
		var lines []string
		lines = append(lines, "**"+h.t("msg_blocked_title")+"**")
		var totalBlocked, sessWithBlocked int
		for _, s := range sessions {
			cmds, err := h.orch.ListCommands(ctx, s.ID)
			if err != nil {
				continue
			}
			var sessBlocked []models.Command
			for _, c := range cmds {
				if c.Blocked {
					sessBlocked = append(sessBlocked, c)
				}
			}
			if len(sessBlocked) == 0 {
				continue
			}
			sessWithBlocked++
			totalBlocked += len(sessBlocked)
			lines = append(lines, "")
			lines = append(lines, h.tf("msg_blocked_session", s.Name, shortID(s.ID, 8)))
			for i := len(sessBlocked) - 1; i >= 0; i-- {
				c := sessBlocked[i]
				content := c.Content
				if !full && len([]rune(content)) > 60 {
					content = truncRunes(content, 60)
				}
				lines = append(lines, fmt.Sprintf("  [%s] `%s`\n  - %s", c.CreatedAt.Format("15:04:05"), content, c.Reason))
			}
		}
		if totalBlocked == 0 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_no_blocked")}
		}
		lines = append(lines, h.tf("msg_blocked_footer_all", sessWithBlocked))
		return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
	}

	sessID := h.getActiveSession(userID)
	token := ""
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		if token != "" {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", token)}
		}
		return &CommandResult{Type: ResultText, Content: h.t("msg_blocked_usage")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	cmds, err := h.orch.ListCommands(ctx, sessID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_commands", err)}
	}
	var blocked []models.Command
	for _, c := range cmds {
		if c.Blocked {
			blocked = append(blocked, c)
		}
	}
	if len(blocked) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_blocked")}
	}
	var lines []string
	lines = append(lines, "**"+h.t("msg_blocked_title")+"**")
	lines = append(lines, "")
	for i := len(blocked) - 1; i >= 0; i-- {
		c := blocked[i]
		content := c.Content
		if !full && len([]rune(content)) > 60 {
			content = truncRunes(content, 60)
		}
		lines = append(lines, fmt.Sprintf("[%s] `%s`\n- %s", c.CreatedAt.Format("15:04:05"), content, c.Reason))
	}
	lines = append(lines, h.tf("msg_blocked_footer", len(blocked)))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleLang(args []string) *CommandResult {
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.tf("msg_current_lang", h.t("lang_name"))}
	}
	lang := strings.ToLower(args[0])
	validLangs := map[string]bool{"zh": true, "en": true}
	if !validLangs[lang] {
		var suggestions []string
		for vl := range validLangs {
			if levenshtein(lang, vl) <= 2 {
				suggestions = append(suggestions, vl)
			}
		}
		if len(suggestions) > 0 {
			sort.Strings(suggestions)
			return &CommandResult{Type: ResultText, Content: h.tf("err_invalid_lang_suggest", lang, strings.Join(suggestions, ", "))}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_invalid_lang", lang)}
	}
	h.locale.SetLang(lang)
	content := h.tf("msg_lang_set", h.t("lang_name"))
	content += "\n\n" + h.t("msg_lang_footer")
	return &CommandResult{Type: ResultText, Content: content}
}

func (h *CommandHandler) doctorResultName(name string) string {
	switch name {
	case "Agent Binary":
		return h.t("msg_doctor_agent_binary")
	case "Workspace Directory":
		return h.t("msg_doctor_workspace")
	case "Log Directory":
		return h.t("msg_doctor_log_dir")
	case "Database":
		return h.t("msg_doctor_database")
	}
	return name
}

func (h *CommandHandler) doctorResultMessage(msg string) string {
	switch {
	case msg == "all agents found in PATH":
		return h.t("msg_doctor_agent_ok")
	case strings.HasPrefix(msg, "missing: "):
		return h.tf("msg_doctor_agent_missing", strings.TrimPrefix(msg, "missing: "))
	case msg == "workspace dir not configured":
		return h.t("msg_doctor_workspace_not_configured")
	case strings.HasPrefix(msg, "cannot create: "):
		return h.tf("msg_doctor_workspace_cannot_create", strings.TrimPrefix(msg, "cannot create: "))
	case msg == "not a directory":
		return h.t("msg_doctor_workspace_not_dir")
	case msg == "using default":
		return h.t("msg_doctor_log_default")
	case msg == "memory mode":
		return h.t("msg_doctor_db_memory")
	case strings.HasPrefix(msg, "cannot create dir: "):
		return h.tf("msg_doctor_db_cannot_create", strings.TrimPrefix(msg, "cannot create dir: "))
	}
	return msg
}

func (h *CommandHandler) handleDoctor(ctx context.Context) *CommandResult {
	if h.doc == nil {
		return &CommandResult{Type: ResultText, Content: h.t("err_doctor_disabled")}
	}
	results := h.doc.Run(ctx)
	var lines []string
	lines = append(lines, "**"+h.t("msg_doctor_title")+"**")
	allOK := true
	passed := 0
	for _, r := range results {
		status := "✅"
		if !r.Passed {
			status = "❌"
			allOK = false
		} else {
			passed++
		}
		lines = append(lines, fmt.Sprintf("%s **%s**: %s", status, h.doctorResultName(r.Name), h.doctorResultMessage(r.Message)))
	}
	if allOK {
		lines = append(lines, "", h.t("msg_doctor_all_ok"))
	}
	lines = append(lines, "", h.tf("msg_doctor_footer", passed, len(results)))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleStatus(ctx context.Context) *CommandResult {
	sessions, _ := h.orch.ListSessions(ctx, "")
	projects, _ := h.orch.ListProjects(ctx)

	stateCounts := map[models.SessionState]int{}
	var activeCount int
	for _, s := range sessions {
		stateCounts[s.State]++
		if s.State == models.StateRunning || s.State == models.StateIdle {
			activeCount++
		}
	}

	summary := fmt.Sprintf("%d %s, %d %s, %d %s, %d %s",
		stateCounts[models.StateRunning], h.t("msg_state_running"),
		stateCounts[models.StateIdle], h.t("msg_state_idle"),
		stateCounts[models.StateStopped], h.t("msg_state_stopped"),
		stateCounts[models.StateInterrupted], h.t("msg_state_interrupted"),
	)

	ver := h.version
	if ver == "" {
		ver = "dev"
	}
	commit := h.commit
	if commit == "" {
		commit = "unknown"
	}
	bt := h.buildTime
	if bt == "" {
		bt = "unknown"
	}
	goos := runtime.GOOS
	goarch := runtime.GOARCH
	goVersion := runtime.Version()

	content := h.tf("msg_status", len(sessions), summary, len(projects), ver, commit[:min(len(commit), 7)], bt, goos, goarch, goVersion)
	content += "\n\n" + h.t("msg_status_footer")
	return &CommandResult{Type: ResultText, Content: content}
}

func (h *CommandHandler) handleVersion() *CommandResult {
	ver := h.version
	if ver == "" {
		ver = "dev"
	}
	commit := h.commit
	if commit == "" {
		commit = "unknown"
	}
	bt := h.buildTime
	if bt == "" {
		bt = "unknown"
	}
	content := h.tf("msg_version", ver, commit[:min(len(commit), 7)], bt)
	content += "\n\n" + h.t("msg_version_footer")
	return &CommandResult{Type: ResultText, Content: content}
}

func (h *CommandHandler) handlePing() *CommandResult {
	start := time.Now()
	_ = h.t("help_ping")
	ms := time.Since(start).Microseconds()
	latency := fmt.Sprintf("%.3f ms", float64(ms)/1000)
	content := h.tf("msg_ping", latency)
	content += "\n\n" + h.t("msg_ping_footer")
	return &CommandResult{Type: ResultText, Content: content}
}

func (h *CommandHandler) handleApprovals(ctx context.Context, userID string, args []string) *CommandResult {
	showAll := false
	full := false
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			continue
		}
		if a == "all" {
			showAll = true
		}
	}

	var records []models.ApprovalRecord
	if showAll {
		recs, err := h.orch.ListApprovalRecords(ctx, "")
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_approvals", err)}
		}
		records = recs
	} else {
		// Default: show pending approvals for this user's sessions
		sessions, err := h.orch.ListSessions(ctx, userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
		}
		for _, s := range sessions {
			recs, err := h.orch.ListApprovalRecords(ctx, s.ID)
			if err != nil {
				continue
			}
			records = append(records, recs...)
		}
	}

	if len(records) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_approvals")}
	}

	var display []string
	for _, rec := range records {
		if !showAll && rec.Status != "pending" {
			continue
		}
		statusEmoji := "⏳"
		if rec.Status == "approved" {
			statusEmoji = "✅"
		} else if rec.Status == "rejected" {
			statusEmoji = "❌"
		}
		content := rec.Content
		if !full && len([]rune(content)) > 60 {
			content = truncRunes(content, 60)
		}
		display = append(display, fmt.Sprintf("%s `%s` | %s | %s",
			statusEmoji, shortID(rec.SessionID, 8), rec.Status, content))
	}
	if len(display) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_pending_approvals")}
	}
	var lines []string
	lines = append(lines, h.tf("msg_approvals_title", len(display)))
	lines = append(lines, display...)
	lines = append(lines, "", h.t("msg_approvals_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleApprove(ctx context.Context, userID string, args []string) *CommandResult {
	return h.resolveApproval(ctx, userID, args, "approved", "")
}

func (h *CommandHandler) handleReject(ctx context.Context, userID string, args []string) *CommandResult {
	reason := ""
	if len(args) > 0 {
		// First arg may be session-id, rest may be reason; try session match first
		sessions, _ := h.orch.ListSessions(ctx, userID)
		found := false
		for _, s := range sessions {
			if strings.HasPrefix(s.ID, args[0]) {
				found = true
				break
			}
		}
		if !found {
			// Treat all args as reason
			reason = strings.Join(args, " ")
		} else {
			// Session matched; remaining args are reason
			if len(args) > 1 {
				reason = strings.Join(args[1:], " ")
			}
		}
	}
	return h.resolveApproval(ctx, userID, args, "rejected", reason)
}

func (h *CommandHandler) resolveApproval(ctx context.Context, userID string, args []string, decision, reason string) *CommandResult {
	// Bulk resolve all pending approvals
	if len(args) > 0 && strings.ToLower(args[0]) == "all" {
		return h.resolveAllApprovals(ctx, userID, decision, reason)
	}

	sessID := h.getActiveSession(userID)
	// If explicit session-id arg provided, try to resolve it
	if len(args) > 0 {
		resolved := h.resolveSessionID(ctx, userID, args[0])
		if resolved != args[0] {
			sessID = resolved
		} else {
			// resolved == args[0] means either exact match or no match at all
			if _, err := h.orch.GetSession(ctx, args[0]); err == nil {
				sessID = args[0]
			} else {
				suggestions := h.suggestSessions(ctx, userID, args[0])
				if len(suggestions) > 0 {
					return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", args[0], strings.Join(suggestions, ", "))}
				}
			}
		}
	}

	var targetRec *models.ApprovalRecord
	if sessID != "" {
		recs, err := h.orch.ListApprovalRecords(ctx, sessID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_approvals", err)}
		}
		for _, r := range recs {
			if r.Status == "pending" {
				targetRec = &r
				break
			}
		}
	}

	// If no pending approval for active/resolved session, search all user's sessions
	if targetRec == nil {
		sessions, err := h.orch.ListSessions(ctx, userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
		}
		for _, s := range sessions {
			recs, err := h.orch.ListApprovalRecords(ctx, s.ID)
			if err != nil {
				continue
			}
			for _, r := range recs {
				if r.Status == "pending" {
					targetRec = &r
					break
				}
			}
			if targetRec != nil {
				break
			}
		}
	}

	if targetRec == nil {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_pending_approval")}
	}

	decisionLabel := h.t("msg_approved")
	statusEmoji := "✅"
	if decision == "rejected" {
		decisionLabel = h.t("msg_rejected")
		statusEmoji = "❌"
	}
	if err := h.orch.ResolveApproval(ctx, targetRec.SessionID, targetRec.ID, decision, userID, reason); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_resolve_approval", decisionLabel, err)}
	}

	return &CommandResult{Type: ResultText, Content: h.tf("msg_approval_resolved", statusEmoji, decisionLabel, shortID(targetRec.SessionID, 8), targetRec.Content, userID) + "\n\n" + h.t("msg_approval_footer")}
}

func (h *CommandHandler) resolveAllApprovals(ctx context.Context, userID, decision, reason string) *CommandResult {
	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}
	var pending []models.ApprovalRecord
	for _, s := range sessions {
		recs, err := h.orch.ListApprovalRecords(ctx, s.ID)
		if err != nil {
			continue
		}
		for _, r := range recs {
			if r.Status == "pending" {
				pending = append(pending, r)
			}
		}
	}
	if len(pending) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_pending_approval")}
	}

	var succeeded, failed []string
	for _, r := range pending {
		if err := h.orch.ResolveApproval(ctx, r.SessionID, r.ID, decision, userID, reason); err != nil {
			failed = append(failed, shortID(r.SessionID, 8))
		} else {
			succeeded = append(succeeded, shortID(r.SessionID, 8))
		}
	}

	decisionLabel := h.t("msg_approved")
	if decision == "rejected" {
		decisionLabel = h.t("msg_rejected")
	}
	var lines []string
	lines = append(lines, h.tf("msg_bulk_approval_done", decisionLabel, len(succeeded), len(pending)))
	if len(failed) > 0 {
		lines = append(lines, h.tf("msg_bulk_approval_failed", strings.Join(failed, ", ")))
	}
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n") + "\n\n" + h.t("msg_approval_footer")}
}

func (h *CommandHandler) handleProtect(ctx context.Context, userID string, args []string) *CommandResult {
	// Bulk protect: /protect all
	if len(args) > 0 && strings.ToLower(args[0]) == "all" {
		sessions, err := h.orch.ListSessions(ctx, userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
		}
		var protected []string
		var failed []string
		for _, s := range sessions {
			if s.State != models.StateRunning && s.State != models.StateIdle {
				continue
			}
			if err := h.orch.ProtectSession(ctx, s.ID); err != nil {
				failed = append(failed, s.Name)
			} else {
				protected = append(protected, s.Name)
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_bulk_protected", len(protected), len(failed)) + "\n\n" + h.t("msg_protect_footer")}
	}

	token := ""
	sessID := h.getActiveSession(userID)
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	} else {
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					sessID = s.ID
					break
				}
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_protect_usage")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if err := h.orch.ProtectSession(ctx, sessID); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_protect_failed", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_protected", shortID(sessID, 8)) + "\n\n" + h.t("msg_protect_footer")}
}

func (h *CommandHandler) handleUnprotect(ctx context.Context, userID string, args []string) *CommandResult {
	// Bulk unprotect: /unprotect all
	if len(args) > 0 && strings.ToLower(args[0]) == "all" {
		sessions, err := h.orch.ListSessions(ctx, userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
		}
		var unprotected []string
		var failed []string
		for _, s := range sessions {
			if err := h.orch.UnprotectSession(ctx, s.ID); err != nil {
				failed = append(failed, s.Name)
			} else {
				unprotected = append(unprotected, s.Name)
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_bulk_unprotected", len(unprotected), len(failed)) + "\n\n" + h.t("msg_unprotect_footer")}
	}

	token := ""
	sessID := h.getActiveSession(userID)
	if len(args) > 0 {
		token = args[0]
		sessID = h.resolveSessionID(ctx, userID, token)
	} else {
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					sessID = s.ID
					break
				}
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("msg_unprotect_usage")}
	}
	if _, err := h.orch.GetSession(ctx, sessID); err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	if err := h.orch.UnprotectSession(ctx, sessID); err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_unprotect_failed", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_unprotected", shortID(sessID, 8)) + "\n\n" + h.t("msg_unprotect_footer")}
}

func (h *CommandHandler) handleAdmin(ctx context.Context, userID string, args []string) *CommandResult {
	// Only global admin can manage roles
	if h.orch.GetUserRole(ctx, "feishu", userID) != "admin" {
		return &CommandResult{Type: ResultText, Content: h.t("err_admin_required")}
	}

	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_admin_usage")}
	}

	subCmd := strings.ToLower(args[0])
	switch subCmd {
	case "list":
		users, err := h.orch.ListUsers(ctx)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_admin_users", err)}
		}
		if len(users) == 0 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_admin_no_users")}
		}
		var lines []string
		lines = append(lines, h.t("msg_admin_list_title"))
		for _, u := range users {
			roleEmoji := "👤"
			if u.Role == "admin" {
				roleEmoji = "🔧"
			}
			lines = append(lines, fmt.Sprintf("%s `%s` | %s | %s", roleEmoji, u.SourceID, u.Role, u.Name))
		}
		lines = append(lines, "", h.t("msg_admin_footer"))
		return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
	case "promote":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_admin_usage")}
		}
		targetID := args[1]
		if err := h.orch.SetUserRole(ctx, "feishu", targetID, "admin"); err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_admin_role", err)}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_admin_promoted", targetID) + "\n\n" + h.t("msg_admin_footer")}
	case "demote":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_admin_usage")}
		}
		targetID := args[1]
		if err := h.orch.SetUserRole(ctx, "feishu", targetID, "user"); err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_admin_role", err)}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_admin_demoted", targetID) + "\n\n" + h.t("msg_admin_footer")}
	default:
		validAdmin := []string{"list", "promote", "demote"}
		var candidates []string
		for _, v := range validAdmin {
			if levenshtein(subCmd, v) <= 2 {
				candidates = append(candidates, v)
			}
		}
		if len(candidates) > 0 {
			sort.Strings(candidates)
			return &CommandResult{Type: ResultText, Content: h.tf("msg_admin_invalid_suggest", subCmd, strings.Join(candidates, ", "))}
		}
		return &CommandResult{Type: ResultText, Content: h.t("msg_admin_usage")}
	}
}

func (h *CommandHandler) handleDir(ctx context.Context, userID string, _ []string) *CommandResult {
	activeID := h.getActiveSession(userID)
	if activeID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				activeID = s.ID
				break
			}
		}
	}
	if activeID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	sess, err := h.orch.GetSession(ctx, activeID)
	if err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}

	entries, err := os.ReadDir(sess.Workspace)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_dir_failed", err)}
	}
	if len(entries) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_dir_title") + h.t("msg_dir_empty") + "\n\n" + h.t("msg_dir_footer")}
	}

	var sb strings.Builder
	sb.WriteString(h.t("msg_dir_title"))
	for _, e := range entries {
		mark := "📄"
		if e.IsDir() {
			mark = "📁"
		}
		info, _ := e.Info()
		sizeStr := "-"
		modStr := "-"
		if info != nil {
			if !e.IsDir() {
				sizeStr = humanBytes(info.Size())
			}
			modStr = info.ModTime().Format("2006-01-02 15:04")
		}
		sb.WriteString(fmt.Sprintf("%s %-30s %12s  %s\n", mark, e.Name(), sizeStr, modStr))
	}
	return &CommandResult{Type: ResultText, Content: "```\n" + sb.String() + "\n```" + "\n\n" + h.t("msg_dir_footer")}
}

func (h *CommandHandler) handleCd(ctx context.Context, userID string, args []string) *CommandResult {
	activeID := h.getActiveSession(userID)
	if activeID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				activeID = s.ID
				break
			}
		}
	}
	if activeID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	sess, err := h.orch.GetSession(ctx, activeID)
	if err != nil {
		h.clearActiveSession(userID)
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}
	var cmd string
	if len(args) == 0 {
		cmd = "cd " + sess.Workspace
	} else {
		cmd = "cd " + strings.Join(args, " ")
	}
	if err := h.orch.SendCommand(sess.ID, cmd); err != nil {
		if strings.Contains(err.Error(), "queue full") {
			return &CommandResult{Type: ResultText, Content: h.t("err_queue_full")}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_cd_failed", err)}
	}
	return &CommandResult{Type: ResultText, Content: h.tf("msg_cd_sent", cmd) + "\n\n" + h.t("msg_cd_footer")}
}

func (h *CommandHandler) handleMemory(ctx context.Context, userID string, args []string) *CommandResult {
	if len(args) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_memory_usage")}
	}
	sub := strings.ToLower(args[0])
	activeID := h.getActiveSession(userID)
	if activeID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				activeID = s.ID
				break
			}
		}
	}
	switch sub {
	case "save":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_memory_usage")}
		}
		if activeID == "" {
			return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
		}
		if _, err := h.orch.GetSession(ctx, activeID); err != nil {
			h.clearActiveSession(userID)
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
		}
		name := args[1]
		if err := h.orch.SaveMemory(ctx, activeID, name, userID); err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_memory_save", err)}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_memory_saved", name) + "\n\n" + h.tf("msg_memory_save_footer", name)}
	case "load":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_memory_usage")}
		}
		if activeID == "" {
			return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
		}
		if _, err := h.orch.GetSession(ctx, activeID); err != nil {
			h.clearActiveSession(userID)
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
		}
		name := args[1]
		if err := h.orch.LoadMemory(ctx, activeID, name, userID); err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_memory_load", err)}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_memory_loaded", name) + "\n\n" + h.t("msg_memory_load_footer")}
	case "list":
		if activeID != "" {
			if _, err := h.orch.GetSession(ctx, activeID); err != nil {
				h.clearActiveSession(userID)
				return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
			}
		}
		memories, err := h.orch.ListMemories(ctx, activeID, userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_memory_list", err)}
		}
		if len(memories) == 0 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_no_memories")}
		}
		var lines []string
		lines = append(lines, "**"+h.tf("msg_memory_list_title", len(memories))+"**")
		for _, m := range memories {
			lines = append(lines, fmt.Sprintf("• %s (`%s`)", m.Name, m.ID[:8]))
		}
		lines = append(lines, h.t("msg_memory_footer"))
		return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
	case "delete":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_memory_usage")}
		}
		name := args[1]
		m, err := h.orch.ListMemories(ctx, "", userID)
		if err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_memory_list", err)}
		}
		var target string
		for _, mm := range m {
			if mm.Name == name {
				target = mm.ID
				break
			}
		}
		if target == "" {
			return &CommandResult{Type: ResultText, Content: h.tf("err_memory_not_found", name)}
		}
		if err := h.orch.DeleteMemory(ctx, target); err != nil {
			return &CommandResult{Type: ResultText, Content: h.tf("err_memory_delete", err)}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_memory_deleted", name) + "\n\n" + h.t("msg_memory_delete_footer")}
	default:
		validMemory := []string{"save", "load", "list", "delete"}
		var candidates []string
		for _, v := range validMemory {
			if levenshtein(sub, v) <= 2 {
				candidates = append(candidates, v)
			}
		}
		if len(candidates) > 0 {
			sort.Strings(candidates)
			return &CommandResult{Type: ResultText, Content: h.tf("msg_memory_invalid_suggest", sub, strings.Join(candidates, ", "))}
		}
		return &CommandResult{Type: ResultText, Content: h.t("msg_memory_usage")}
	}
}

func (h *CommandHandler) handleTimeline(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered

	sessID := h.getActiveSession(userID)
	token := ""
	if len(args) > 0 {
		token = args[0]
		if resolved := h.resolveSessionID(ctx, userID, token); resolved != token {
			sessID = resolved
		} else {
			sessID = token
		}
	}
	if sessID == "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		for _, s := range sessions {
			if s.State == models.StateRunning || s.State == models.StateIdle {
				sessID = s.ID
				break
			}
		}
	}
	if sessID == "" {
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}
	sess, err := h.orch.GetSession(ctx, sessID)
	if err != nil {
		h.clearActiveSession(userID)
		if token != "" && sessID == token {
			suggestions := h.suggestSessions(ctx, userID, token)
			if len(suggestions) > 0 {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
	}

	cmds, _ := h.orch.ListCommands(ctx, sessID)
	outputs, _ := h.orch.GetSessionHistory(ctx, sessID, 50)
	approvals, _ := h.orch.ListApprovalRecords(ctx, sessID)

	type event struct {
		ts   time.Time
		icon string
		text string
	}
	var events []event

	// Session creation
	events = append(events, event{ts: sess.CreatedAt, icon: "🆕", text: h.tf("msg_timeline_created", sess.AgentType, sess.Mode)})

	// Commands
	for _, c := range cmds {
		icon := "💬"
		if c.Blocked {
			icon = "🚫"
		}
		text := c.Content
		if !full && len([]rune(text)) > 60 {
			text = truncRunes(text, 60)
		}
		if c.Blocked {
			text = text + h.tf("msg_timeline_blocked", c.Reason)
		}
		events = append(events, event{ts: c.CreatedAt, icon: icon, text: text})
	}

	// Outputs
	for _, o := range outputs {
		lines := strings.Split(strings.TrimSpace(o.Content), "\n")
		text := h.tf("msg_timeline_output_lines", len(lines))
		if full {
			if len(lines) <= 3 {
				text = o.Content
			} else {
				text = strings.Join(lines[:3], "\n") + h.tf("msg_timeline_output_more", len(lines)-3)
			}
		} else if len(lines) == 1 && len(o.Content) < 50 {
			text = o.Content
		}
		events = append(events, event{ts: o.CreatedAt, icon: "📝", text: text})
	}

	cmdCount := len(cmds)
	outCount := len(outputs)
	apprCount := len(approvals)

	// Approvals
	for _, a := range approvals {
		icon := "⏳"
		if a.Status == "approved" {
			icon = "✅"
		} else if a.Status == "rejected" {
			icon = "❌"
		}
		text := h.tf("msg_timeline_approval", a.Status, a.Content)
		if !full && len([]rune(text)) > 80 {
			text = truncRunes(text, 80)
		}
		resolvedAt := a.CreatedAt
		if a.ResolvedAt != nil {
			resolvedAt = *a.ResolvedAt
		}
		events = append(events, event{ts: resolvedAt, icon: icon, text: text})
	}

	// Sort by time ascending
	sort.Slice(events, func(i, j int) bool {
		return events[i].ts.Before(events[j].ts)
	})

	if len(events) == 0 {
		return &CommandResult{Type: ResultText, Content: h.t("msg_no_timeline")}
	}

	var lines []string
	lines = append(lines, "**"+h.tf("msg_timeline_title", sess.Name)+"**")
	lines = append(lines, "")
	for _, e := range events {
		lines = append(lines, fmt.Sprintf("%s `%s` %s", e.icon, e.ts.Format("15:04:05"), e.text))
	}
	lines = append(lines, h.tf("msg_timeline_footer", len(events), cmdCount, outCount, apprCount))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleEnv(ctx context.Context, userID string, args []string) *CommandResult {
	if h.cfg == nil {
		return &CommandResult{Type: ResultText, Content: h.t("err_config_unavailable")}
	}
	projName := ""
	if len(args) > 0 {
		token := args[0]
		resolved := h.resolveSessionID(ctx, userID, token)
		if resolved != token {
			if sess, _ := h.orch.GetSession(ctx, resolved); sess != nil {
				projName = sess.ProjectName
			}
		} else {
			if sess, err := h.orch.GetSession(ctx, token); err == nil && sess != nil {
				projName = sess.ProjectName
			} else {
				suggestions := h.suggestSessions(ctx, userID, token)
				if len(suggestions) > 0 {
					return &CommandResult{Type: ResultText, Content: h.tf("msg_session_not_found_suggest", token, strings.Join(suggestions, ", "))}
				}
				projName = token
			}
		}
	}
	if projName == "" {
		sessID := h.getActiveSession(userID)
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					sessID = s.ID
					break
				}
			}
		}
		if sessID != "" {
			if sess, _ := h.orch.GetSession(ctx, sessID); sess != nil {
				projName = sess.ProjectName
			}
		}
	}
	if projName == "" {
		projName = h.orch.GetDefaultProject()
	}
	var target *config.ProjectConfig
	for i := range h.cfg.Projects {
		if strings.EqualFold(h.cfg.Projects[i].Name, projName) {
			target = &h.cfg.Projects[i]
			break
		}
	}
	if target == nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_project_not_found", projName)}
	}
	var lines []string
	lines = append(lines, h.tf("msg_env_title", projName))
	if len(target.Env) == 0 {
		lines = append(lines, h.t("msg_env_empty"))
	} else {
		var keys []string
		for k := range target.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			lines = append(lines, fmt.Sprintf("• `%s` = `%s`", k, maskSensitive(k, target.Env[k])))
		}
		lines = append(lines, h.tf("msg_env_footer", len(keys)))
	}
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleWelcome(ctx context.Context, userID string) *CommandResult {
	lines := []string{
		"**" + h.t("msg_welcome_title") + "**",
		"",
		h.t("msg_welcome_desc"),
		"",
		h.t("msg_welcome_quick_start"),
		h.t("msg_welcome_new"),
		h.t("msg_welcome_list"),
		h.t("msg_welcome_switch"),
		h.t("msg_welcome_stop"),
		h.t("msg_welcome_attach"),
		"",
		h.t("msg_welcome_tips"),
		h.t("msg_welcome_help"),
	}

	// Append dynamic context based on user's current session state
	if ctx != nil && userID != "" {
		sessions, _ := h.orch.ListSessions(ctx, userID)
		var active []models.Session
		var waiting int
		for _, s := range sessions {
			switch s.State {
			case models.StateRunning, models.StateIdle:
				active = append(active, s)
			case models.StateWaitingApproval:
				waiting++
			}
		}
		if len(active) > 0 {
			names := make([]string, 0, min(3, len(active)))
			for i := 0; i < min(3, len(active)); i++ {
				names = append(names, fmt.Sprintf("%s (%s)", active[i].Name, h.stateName(active[i].State)))
			}
			extra := ""
			if len(active) > 3 {
				extra = h.tf("msg_welcome_and_more", len(active)-3)
			}
			lines = append(lines, "", h.tf("msg_welcome_active_sessions", len(active), strings.Join(names, ", ")+extra))
		}
		if waiting > 0 {
			lines = append(lines, h.tf("msg_welcome_waiting_approval", waiting))
		}
	}

	lines = append(lines, "", h.t("msg_welcome_footer"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleTemplate(ctx context.Context, userID string, args []string) *CommandResult {
	full := false
	var filtered []string
	for _, a := range args {
		low := strings.ToLower(a)
		if low == "--full" || low == "-f" {
			full = true
			continue
		}
		filtered = append(filtered, a)
	}
	args = filtered

	if len(args) == 0 {
		// List templates
		h.templateMu.RLock()
		if len(h.templates) == 0 {
			h.templateMu.RUnlock()
			return &CommandResult{Type: ResultText, Content: h.t("msg_no_templates")}
		}
		var lines []string
		lines = append(lines, "**"+h.t("msg_template_list_title")+"**")
		lines = append(lines, "")
		for name, cmd := range h.templates {
			preview := cmd
			if !full && len([]rune(preview)) > 40 {
				preview = truncRunes(preview, 40)
			}
			lines = append(lines, fmt.Sprintf("• `%s`: %s", name, preview))
		}
		h.templateMu.RUnlock()
		lines = append(lines, "", h.t("msg_template_list_footer"))
		return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
	}

	sub := strings.ToLower(args[0])
	switch sub {
	case "show":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_template_show_usage")}
		}
		name := args[1]
		h.templateMu.RLock()
		text, ok := h.templates[name]
		h.templateMu.RUnlock()
		if !ok {
			return &CommandResult{Type: ResultText, Content: h.tf("msg_template_not_found", name)}
		}
		return &CommandResult{Type: ResultText, Content: fmt.Sprintf("```\n%s\n```", text) + "\n\n" + h.t("msg_template_footer")}
	case "save":
		if len(args) < 3 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_template_save_usage")}
		}
		name := args[1]
		text := strings.Join(args[2:], " ")
		h.templateMu.Lock()
		h.templates[name] = text
		h.templateMu.Unlock()
		return &CommandResult{Type: ResultText, Content: h.tf("msg_template_saved", name) + "\n\n" + h.t("msg_template_footer")}
	case "delete":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_template_delete_usage")}
		}
		name := args[1]
		h.templateMu.Lock()
		if _, ok := h.templates[name]; !ok {
			h.templateMu.Unlock()
			return &CommandResult{Type: ResultText, Content: h.tf("msg_template_not_found", name)}
		}
		delete(h.templates, name)
		h.templateMu.Unlock()
		return &CommandResult{Type: ResultText, Content: h.tf("msg_template_deleted", name) + "\n\n" + h.t("msg_template_footer")}
	case "run":
		if len(args) < 2 {
			return &CommandResult{Type: ResultText, Content: h.t("msg_template_run_usage")}
		}
		name := args[1]
		h.templateMu.RLock()
		text, ok := h.templates[name]
		h.templateMu.RUnlock()
		if !ok {
			return &CommandResult{Type: ResultText, Content: h.tf("msg_template_not_found", name)}
		}
		sessID := h.getActiveSession(userID)
		if sessID == "" {
			sessions, _ := h.orch.ListSessions(ctx, userID)
			for _, s := range sessions {
				if s.State == models.StateRunning || s.State == models.StateIdle {
					sessID = s.ID
					break
				}
			}
		}
		if sessID == "" {
			return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
		}
		if _, err := h.orch.GetSession(ctx, sessID); err != nil {
			h.clearActiveSession(userID)
			return &CommandResult{Type: ResultText, Content: h.tf("err_session_not_found", err)}
		}
		text = stripMarkdownCodeBlock(text)
		if err := h.orch.SendCommand(sessID, text); err != nil {
			return h.sendErrorResult(err)
		}
		return &CommandResult{Type: ResultText, Content: h.tf("msg_template_running", name, shortID(sessID, 8)) + "\n\n" + h.t("msg_template_run_footer")}
	case "clear":
		h.templateMu.Lock()
		h.templates = make(map[string]string)
		h.templateMu.Unlock()
		return &CommandResult{Type: ResultText, Content: h.t("msg_templates_cleared")}
	default:
		validTemplate := []string{"show", "save", "run", "delete", "clear"}
		var candidates []string
		for _, v := range validTemplate {
			if levenshtein(sub, v) <= 2 {
				candidates = append(candidates, v)
			}
		}
		if len(candidates) > 0 {
			sort.Strings(candidates)
			return &CommandResult{Type: ResultText, Content: h.tf("msg_template_invalid_suggest", sub, strings.Join(candidates, ", "))}
		}
		return &CommandResult{Type: ResultText, Content: h.t("msg_template_usage")}
	}
}

func (h *CommandHandler) handleHelp(args []string) *CommandResult {
	// Focused help: /help /cmdname, /help cmdname, or /help alias
	if len(args) > 0 {
		cmd := args[0]
		if !strings.HasPrefix(cmd, "/") {
			if canonical, ok := cmdAliases["/"+cmd]; ok {
				cmd = canonical
			} else {
				cmd = "/" + cmd
			}
		}
		cmd = resolveAlias(cmd)
		helpKey := "help_" + strings.TrimPrefix(cmd, "/")
		if helpText := h.t(helpKey); helpText != helpKey {
			var aliasList []string
			for alias, canonical := range cmdAliases {
				if canonical == cmd {
					aliasList = append(aliasList, alias)
				}
			}
			var lines []string
			lines = append(lines, "**"+h.t("help_title")+"**")
			lines = append(lines, "")
			lines = append(lines, helpText)
			// Append inline usage message if available for this command
			usageKey := "msg_" + strings.TrimPrefix(cmd, "/") + "_usage"
			if usageText := h.t(usageKey); usageText != usageKey {
				lines = append(lines, "", usageText)
			}
			if len(aliasList) > 0 {
				sort.Strings(aliasList)
				lines = append(lines, "", h.tf("msg_help_aliases", strings.Join(aliasList, ", ")))
			}
			return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
		}
		// Exact match failed — suggest closest command(s) via typo correction
		suggestions := suggestCommands(cmd, allCommands, 2)
		if len(suggestions) > 0 {
			return &CommandResult{Type: ResultText, Content: h.tf("msg_help_suggest_cmd", cmd, strings.Join(suggestions, ", "))}
		}
	}

	lines := []string{
		"**" + h.t("help_title") + "**",
		"",
		h.t("help_category_session"),
		h.t("help_new"),
		h.t("help_list"),
		h.t("help_pin"),
		h.t("help_attach"),
		h.t("help_switch"),
		h.t("help_last"),
		h.t("help_rename"),
		h.t("help_stop"),
		h.t("help_delete"),
		h.t("help_cleanup"),
		h.t("help_restart"),
		h.t("help_cancel"),
		h.t("help_forget"),
		h.t("help_clear"),
		h.t("help_queue"),
		h.t("help_ps"),
		h.t("help_export"),
		"",
		h.t("help_category_info"),
		h.t("help_current"),
		h.t("help_session"),
		h.t("help_dir"),
		h.t("help_cd"),
		h.t("help_project"),
		h.t("help_provider"),
		h.t("help_model"),
		h.t("help_mode"),
		h.t("help_memory"),
		h.t("help_template"),
		h.t("help_preview"),
		h.t("help_page"),
		h.t("help_history"),
		h.t("help_timeline"),
		h.t("help_summary"),
		h.t("help_search"),
		h.t("help_bookmark"),
		h.t("help_whoami"),
		h.t("help_time"),
		h.t("help_config"),
		h.t("help_env"),
		h.t("help_repeat"),
		h.t("help_redo"),
		h.t("help_copy"),
		h.t("help_blocked"),
		h.t("help_lang"),
		"",
		h.t("help_category_system"),
		h.t("help_status"),
		h.t("help_top"),
		h.t("help_dashboard"),
		h.t("help_today"),
		h.t("help_stale"),
		h.t("help_compare"),
		h.t("help_count"),
		h.t("help_diff"),
		h.t("help_broadcast"),
		h.t("help_sendto"),
		h.t("help_tag"),
		h.t("help_tags"),
		h.t("help_stats"),
		h.t("help_version"),
		h.t("help_welcome"),
		h.t("help_ping"),
		h.t("help_uptime"),
		h.t("help_quota"),
		h.t("help_hint"),
		h.t("help_doctor"),
		h.t("help_approvals"),
		h.t("help_approve"),
		h.t("help_reject"),
		h.t("help_protect"),
		h.t("help_unprotect"),
		h.t("help_find"),
		h.t("help_clone"),
		h.t("help_running"),
		h.t("help_admin"),
		h.t("help_help"),
		h.t("help_shortcuts"),
		"",
		h.t("help_aliases"),
		"",
		h.t("help_raw"),
	}
	if len(args) > 0 {
		keyword := strings.ToLower(strings.Join(args, " "))
		var filtered []string
		for _, line := range lines {
			if strings.Contains(strings.ToLower(line), keyword) {
				filtered = append(filtered, line)
			}
		}
		if len(filtered) == 0 {
			return &CommandResult{Type: ResultText, Content: h.tf("msg_help_no_match", keyword)}
		}
		return &CommandResult{Type: ResultText, Content: strings.Join(filtered, "\n") + "\n\n" + h.t("msg_help_footer")}
	}
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n") + "\n\n" + h.t("msg_help_footer")}
}

func (h *CommandHandler) handleShortcuts() *CommandResult {
	// Build a map of canonical command -> []aliases
	groups := make(map[string][]string)
	for alias, canonical := range cmdAliases {
		groups[canonical] = append(groups[canonical], alias)
	}
	// Collect canonical keys and sort
	var keys []string
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var lines []string
	lines = append(lines, "**"+h.t("msg_shortcuts_title")+"**")
	lines = append(lines, "")
	for _, canonical := range keys {
		aliases := groups[canonical]
		sort.Strings(aliases)
		lines = append(lines, fmt.Sprintf("• `%s` → %s", strings.Join(aliases, ", "), canonical))
	}
	lines = append(lines, "")
	lines = append(lines, h.t("msg_shortcuts_tip"))
	return &CommandResult{Type: ResultText, Content: strings.Join(lines, "\n")}
}

func (h *CommandHandler) handleRawCommand(ctx context.Context, userID, text string) *CommandResult {
	text = stripMarkdownCodeBlock(text)
	activeID := h.getActiveSession(userID)
	if activeID != "" {
		sess, err := h.orch.GetSession(ctx, activeID)
		if err == nil && (sess.State == models.StateRunning || sess.State == models.StateIdle) {
			if err := h.orch.SendCommand(activeID, text); err != nil {
				return h.sendErrorResult(err)
			}
			content := h.tf("msg_raw_sent", sess.Name, shortID(activeID, 8))
			if cmds, depth, err := h.orch.GetQueue(activeID); err == nil && len(cmds) > 0 {
				content += "  " + h.tf("msg_raw_queue", len(cmds), depth)
			}
			return &CommandResult{Type: ResultStream, Content: content, SessionID: activeID}
		}
		// active session not valid anymore, fall back to auto-detection
		if err == nil && sess.State == models.StateWaitingApproval {
			return &CommandResult{Type: ResultText, Content: h.tf("msg_raw_waiting_approval", sess.Name, shortID(sess.ID, 8))}
		}
		h.clearActiveSession(userID)
	}

	sessions, err := h.orch.ListSessions(ctx, userID)
	if err != nil {
		return &CommandResult{Type: ResultText, Content: h.tf("err_list_sessions", err)}
	}

	var target *models.Session
	for _, s := range sessions {
		if s.State == models.StateRunning || s.State == models.StateIdle {
			target = &s
			break
		}
	}

	if target == nil {
		for _, s := range sessions {
			if s.State == models.StateStopped || s.State == models.StateInterrupted {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_raw_hint_restart", s.Name, shortID(s.ID, 8), shortID(s.ID, 8))}
			}
		}
		// First-time user: show welcome guide instead of plain error
		if len(sessions) == 0 {
			return h.handleWelcome(ctx, userID)
		}
		for _, s := range sessions {
			if s.State == models.StateWaitingApproval {
				return &CommandResult{Type: ResultText, Content: h.tf("msg_raw_hint_waiting", s.Name, shortID(s.ID, 8))}
			}
		}
		return &CommandResult{Type: ResultText, Content: h.t("err_no_active_session")}
	}

	if err := h.orch.SendCommand(target.ID, text); err != nil {
		return h.sendErrorResult(err)
	}
	content := h.tf("msg_raw_sent", target.Name, shortID(target.ID, 8))
	if cmds, depth, err := h.orch.GetQueue(target.ID); err == nil && len(cmds) > 0 {
		content += "  " + h.tf("msg_raw_queue", len(cmds), depth)
	}
	return &CommandResult{Type: ResultStream, Content: content, SessionID: target.ID}
}

func limitOutput(s string, max int, trailer string) string {
	runes := []rune(s)
	if len(runes) > max {
		return string(runes[:max]) + trailer
	}
	return s
}

func truncRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) > max {
		return string(runes[:max]) + "..."
	}
	return s
}

func shortID(id string, n int) string {
	if len(id) <= n {
		return id
	}
	return id[:n]
}

// CommandResult 命令执行结果
type ResultType string

const (
	ResultText   ResultType = "text"
	ResultCard   ResultType = "card"
	ResultStream ResultType = "stream"
	ResultAttach ResultType = "attach"
)

type CommandResult struct {
	Type      ResultType
	Content   string
	SessionID string
}
