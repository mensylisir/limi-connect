package mgmt

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/limi/limi-connect/internal/adapter"
	"github.com/limi/limi-connect/internal/config"
	"github.com/limi/limi-connect/internal/cron"
	"github.com/limi/limi-connect/internal/models"
	"github.com/limi/limi-connect/internal/orchestrator"
	"github.com/limi/limi-connect/internal/platform"
	"github.com/limi/limi-connect/internal/store"
	"github.com/limi/limi-connect/internal/webui"
	grecover "github.com/limi/limi-connect/pkg/recover"
	"github.com/limi/limi-connect/pkg/requestid"
)

// Server 管理 API 服务器
type Server struct {
	token     string
	port      string
	tlsCert   string
	tlsKey    string
	orch      *orchestrator.Orchestrator
	store     *store.Store
	cronSched *cron.Scheduler
	listener  net.Listener
	server    *http.Server
	startedAt time.Time
	cfg       *config.Config
}

// NewServer 创建管理服务器（cronSched 可为 nil）
func NewServer(port, token string, orch *orchestrator.Orchestrator, st *store.Store, cronSched *cron.Scheduler) *Server {
	return &Server{
		token:     token,
		port:      port,
		orch:      orch,
		store:     st,
		cronSched: cronSched,
		startedAt: time.Now(),
	}
}

// SetTLS configures TLS certificate and key paths for HTTPS.
func (s *Server) SetTLS(certFile, keyFile string) {
	s.tlsCert = certFile
	s.tlsKey = keyFile
}

// SetConfig attaches the currently loaded runtime config for management APIs.
func (s *Server) SetConfig(cfg *config.Config) {
	s.cfg = cfg
}

// Start 启动管理 API
func (s *Server) Start(ctx context.Context) error {
	if s.token == "" {
		slog.Warn("mgmt server started without authentication token — all admin endpoints are publicly accessible")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealthz)
	mux.HandleFunc("/readyz", s.handleReadyz)
	mux.HandleFunc("/api/v1/status", s.authMiddleware(s.handleStatus))
	mux.HandleFunc("/api/v1/config", s.authMiddleware(s.handleConfig))
	mux.HandleFunc("/api/v1/logs", s.authMiddleware(s.handleLogs))
	mux.HandleFunc("/api/v1/sessions", s.authMiddleware(s.handleSessions))
	mux.HandleFunc("/api/v1/sessions/", s.authMiddleware(s.handleSessionDetailOrHistory))
	mux.HandleFunc("/api/v1/approvals", s.authMiddleware(s.handleApprovals))
	mux.HandleFunc("/api/v1/approvals/resolve", s.authMiddleware(requireAdmin(s.handleApprovalResolve)))
	mux.HandleFunc("/api/v1/commands", s.authMiddleware(s.handleCommands))
	mux.HandleFunc("/api/v1/send", s.authMiddleware(requireAdmin(s.handleSend)))
	mux.HandleFunc("/api/v1/cron", s.authMiddleware(s.handleCron))
	mux.HandleFunc("/api/v1/cron/enable", s.authMiddleware(requireAdmin(s.handleCronEnable)))
	mux.HandleFunc("/api/v1/cron/disable", s.authMiddleware(requireAdmin(s.handleCronDisable)))
	mux.HandleFunc("/api/v1/users", s.authMiddleware(requireAdmin(s.handleUsers)))
	mux.HandleFunc("/api/v1/users/role", s.authMiddleware(requireAdmin(s.handleUserRole)))
	mux.Handle("/admin/", s.authMiddleware(http.StripPrefix("/admin", webui.Handler()).ServeHTTP))
	mux.HandleFunc("/api/v1/platforms", s.authMiddleware(s.handlePlatforms))
	mux.HandleFunc("/api/v1/agents", s.authMiddleware(s.handleAgents))
	mux.HandleFunc("/api/v1/providers", s.authMiddleware(s.handleProviders))
	mux.HandleFunc("/api/v1/projects", s.authMiddleware(requireAdmin(s.handleProjects)))
	mux.HandleFunc("/api/v1/projects/", s.authMiddleware(requireAdmin(s.handleProjectDetail)))
	mux.Handle("/metrics", promhttp.Handler())

	// pprof endpoints protected by auth token when configured
	mux.HandleFunc("/debug/pprof/", s.authMiddleware(pprof.Index))
	mux.HandleFunc("/debug/pprof/cmdline", s.authMiddleware(pprof.Cmdline))
	mux.HandleFunc("/debug/pprof/profile", s.authMiddleware(pprof.Profile))
	mux.HandleFunc("/debug/pprof/symbol", s.authMiddleware(pprof.Symbol))
	mux.HandleFunc("/debug/pprof/trace", s.authMiddleware(pprof.Trace))

	addr := ":" + s.port
	if s.port == "" {
		addr = ":9091"
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	s.listener = ln

	s.server = &http.Server{
		Handler:      corsMiddleware(requestid.Middleware(mux)),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	grecover.GoNamed("mgmtShutdown", func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.server.Shutdown(shutdownCtx)
	})

	grecover.GoNamed("mgmtServer", func() {
		var err error
		if s.tlsCert != "" && s.tlsKey != "" {
			err = s.server.ServeTLS(s.listener, s.tlsCert, s.tlsKey)
		} else {
			err = s.server.Serve(s.listener)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("mgmt server error", "error", err)
		}
	})

	return nil
}

// corsMiddleware is disabled for admin APIs. If cross-origin is needed, configure
// it at the reverse-proxy layer (nginx, traefik, etc.) where allowlists are safe.
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// OPTIONS preflight: respond without CORS headers for admin endpoints.
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Stop 停止管理服务器
func (s *Server) Stop() {
	if s.server != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.server.Shutdown(shutdownCtx)
	}
	if s.listener != nil {
		_ = s.listener.Close()
	}
}

// Addr 返回实际监听地址
func (s *Server) Addr() string {
	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return ""
}

type contextKey int

const roleKey contextKey = iota

type apiResponse struct {
	OK    bool        `json:"ok"`
	Data  interface{} `json:"data,omitempty"`
	Error string      `json:"error,omitempty"`
}

func (s *Server) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("mgmt handler panic", "panic", rec)
				writeAPIError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		if s.token != "" {
			auth := r.Header.Get("Authorization")
			queryToken := r.URL.Query().Get("token")
			bearerOK := strings.HasPrefix(auth, "Bearer ") && strings.TrimPrefix(auth, "Bearer ") == s.token
			queryOK := queryToken != "" && queryToken == s.token
			if !bearerOK && !queryOK {
				writeAPIError(w, http.StatusUnauthorized, "unauthorized: missing or invalid token")
				return
			}
		}
		// RBAC: attach user role from store only when X-User-ID is provided.
		// When absent, admin endpoints fall back to bearer-token-only system access.
		userID := r.Header.Get("X-User-ID")
		if userID != "" {
			if s.store != nil {
				role := "user"
				ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
				if u, err := s.store.GetUserByAnySource(ctx, userID); err == nil && u != nil {
					role = u.Role
				}
				cancel()
				next(w, r.WithContext(context.WithValue(r.Context(), roleKey, role)))
			} else {
				// Store unavailable but user ID provided: deny admin access safely.
				next(w, r.WithContext(context.WithValue(r.Context(), roleKey, "user")))
			}
			return
		}
		next(w, r)
	}
}

func requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		role, hasRole := r.Context().Value(roleKey).(string)
		// If X-User-ID was not provided and we used bearer token auth alone,
		// treat as system-level access (backward compat for limictl CLI).
		if !hasRole {
			next(w, r)
			return
		}
		if role != "admin" {
			writeAPIError(w, http.StatusForbidden, "admin access required")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	safeJSON(w, map[string]interface{}{
		"status": "healthy",
		"time":   time.Now().Format(time.RFC3339),
	})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ready := true
	if s.store != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		_, err := s.store.GetSession(ctx, "")
		if err != nil {
			slog.Warn("readiness check failed", "error", err)
			ready = false
		}
	}
	if !ready {
		w.WriteHeader(http.StatusServiceUnavailable)
		safeJSON(w, map[string]interface{}{"status": "not ready"})
		return
	}
	safeJSON(w, map[string]interface{}{
		"status": "ready",
		"time":   time.Now().Format(time.RFC3339),
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	projectsCount := 0
	if s.orch != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		if projects, err := s.orch.ListProjects(ctx); err == nil {
			projectsCount = len(projects)
		} else {
			slog.Warn("mgmt status project count failed", "error", err)
		}
		cancel()
	}

	startedAt := s.startedAt
	if startedAt.IsZero() {
		startedAt = time.Now()
	}
	writeAPIData(w, map[string]interface{}{
		"version":             "dev",
		"uptime_seconds":      int64(time.Since(startedAt).Seconds()),
		"connected_platforms": platform.Names(),
		"projects_count":      projectsCount,
		"bridge_adapters":     []interface{}{},
		"agents":              adapter.Names(),
	})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.cfg == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "config not initialized")
		return
	}

	redacted := *s.cfg
	redactConfigSecrets(&redacted)
	writeAPIData(w, redacted)
}

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.cfg == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "config not initialized")
		return
	}

	providers := redactedProviders(s.cfg.Providers)
	writeAPIData(w, map[string]interface{}{
		"providers": providers,
		"count":     len(providers),
	})
}

func redactedProviders(in []config.ProviderConfig) []config.ProviderConfig {
	providers := append([]config.ProviderConfig(nil), in...)
	for i := range providers {
		providers[i].APIKey = redactValue(providers[i].APIKey)
	}
	if providers == nil {
		return []config.ProviderConfig{}
	}
	return providers
}

func redactConfigSecrets(cfg *config.Config) {
	cfg.Feishu.AppSecret = redactValue(cfg.Feishu.AppSecret)
	cfg.Feishu.EncryptKey = redactValue(cfg.Feishu.EncryptKey)
	cfg.Slack.BotToken = redactValue(cfg.Slack.BotToken)
	cfg.Slack.SigningSecret = redactValue(cfg.Slack.SigningSecret)
	cfg.DingTalk.AppSecret = redactValue(cfg.DingTalk.AppSecret)
	cfg.Discord.Token = redactValue(cfg.Discord.Token)
	cfg.WeCom.CorpSecret = redactValue(cfg.WeCom.CorpSecret)
	cfg.WeCom.Token = redactValue(cfg.WeCom.Token)
	cfg.WeCom.EncodingAESKey = redactValue(cfg.WeCom.EncodingAESKey)
	cfg.Telegram.Token = redactValue(cfg.Telegram.Token)
	cfg.Webhook.Token = redactValue(cfg.Webhook.Token)
	cfg.Mgmt.Token = redactValue(cfg.Mgmt.Token)

	cfg.Providers = redactedProviders(cfg.Providers)

	cfg.Projects = append([]config.ProjectConfig(nil), cfg.Projects...)
	for i := range cfg.Projects {
		cfg.Projects[i].Env = redactStringMap(cfg.Projects[i].Env)
	}
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.cfg == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "config not initialized")
		return
	}
	if strings.TrimSpace(s.cfg.Log.Dir) == "" {
		writeAPIError(w, http.StatusServiceUnavailable, "log directory not configured")
		return
	}

	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeAPIError(w, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		if n < limit {
			limit = n
		}
	}
	level := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("level")))
	logPath := filepath.Join(s.cfg.Log.Dir, "limi-connect.log")

	lines, err := readLogTail(logPath, limit, level)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeAPIError(w, http.StatusNotFound, "log file not found")
			return
		}
		slog.Error("mgmt: read logs", "error", err)
		writeAPIError(w, http.StatusInternalServerError, "read logs failed")
		return
	}
	writeAPIData(w, map[string]interface{}{
		"path":  logPath,
		"count": len(lines),
		"logs":  lines,
	})
}

func readLogTail(path string, limit int, level string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if level != "" && !strings.Contains(strings.ToLower(line), "level="+level) {
			continue
		}
		lines = append(lines, line)
		if len(lines) > limit {
			copy(lines, lines[len(lines)-limit:])
			lines = lines[:limit]
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func redactStringMap(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	out := make(map[string]string, len(values))
	for k, v := range values {
		if isSensitiveKey(k) {
			out[k] = redactValue(v)
		} else {
			out[k] = v
		}
	}
	return out
}

func redactValue(value string) string {
	if value == "" {
		return ""
	}
	return "***REDACTED***"
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, part := range []string{"password", "secret", "token", "api_key", "apikey", "auth", "credential", "private_key", "access_key"} {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if s.store == nil {
			writeAPIError(w, http.StatusServiceUnavailable, "store not initialized")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		sessions, err := s.store.ListSessions(ctx, "")
		if err != nil {
			slog.Error("mgmt: list sessions", "error", err)
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if sessions == nil {
			sessions = []models.Session{}
		}

		writeAPIData(w, map[string]interface{}{
			"sessions": sessions,
			"count":    len(sessions),
		})
	case http.MethodPost:
		s.handleSessionCreate(w, r)
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleSessionCreate(w http.ResponseWriter, r *http.Request) {
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	var req struct {
		Name      string `json:"name"`
		AgentType string `json:"agent_type"`
		CreatedBy string `json:"created_by"`
		Start     bool   `json:"start"`
	}
	if !readJSONMax(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.AgentType = strings.TrimSpace(req.AgentType)
	req.CreatedBy = strings.TrimSpace(req.CreatedBy)
	if req.Name == "" || req.AgentType == "" {
		writeAPIError(w, http.StatusBadRequest, "name and agent_type required")
		return
	}
	if req.CreatedBy == "" {
		req.CreatedBy = "web-admin"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	sess, err := s.orch.CreateSession(ctx, req.Name, req.AgentType, req.CreatedBy)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	status := "created"
	if req.Start {
		if err := s.orch.StartSession(ctx, sess.ID); err != nil {
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if fresh, err := s.orch.GetSession(ctx, sess.ID); err == nil {
			sess = fresh
		}
		status = "started"
	}
	writeAPIData(w, map[string]interface{}{"status": status, "session": sess})
}

func (s *Server) handleSessionDetailOrHistory(w http.ResponseWriter, r *http.Request) {
	suffix := strings.TrimPrefix(r.URL.Path, "/api/v1/sessions/")
	if suffix == "" {
		writeAPIError(w, http.StatusBadRequest, "missing session id")
		return
	}
	parts := strings.SplitN(suffix, "/", 2)
	if len(parts) == 2 {
		switch parts[1] {
		case "history":
			s.handleSessionHistory(w, r, parts[0])
			return
		case "chat":
			s.handleSessionChatHistory(w, r, parts[0])
			return
		case "send":
			s.handleSessionSend(w, r, parts[0])
			return
		case "events":
			s.handleSessionEvents(w, r, parts[0])
			return
		case "start":
			s.handleSessionStart(w, r, parts[0])
			return
		case "rename":
			s.handleSessionRename(w, r, parts[0])
			return
		case "clone":
			s.handleSessionClone(w, r, parts[0])
			return
		case "protect":
			s.handleSessionProtect(w, r, parts[0], true)
			return
		case "unprotect":
			s.handleSessionProtect(w, r, parts[0], false)
			return
		}
	}
	if r.Method == http.MethodDelete {
		s.handleSessionDelete(w, r, suffix)
		return
	}
	s.handleSessionDetail(w, r, suffix)
}

func (s *Server) handleSessionStart(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	if id == "" {
		writeAPIError(w, http.StatusBadRequest, "missing session id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.orch.StartSession(ctx, id); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sess, err := s.orch.GetSession(ctx, id)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeAPIData(w, map[string]interface{}{"status": "started", "session": sess})
}

func (s *Server) handleSessionRename(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if !readJSONMax(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeAPIError(w, http.StatusBadRequest, "name required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := s.orch.RenameSession(ctx, id, req.Name); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sess, err := s.orch.GetSession(ctx, id)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeAPIData(w, map[string]interface{}{"status": "renamed", "session": sess})
}

func (s *Server) handleSessionClone(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	var req struct {
		Name      string `json:"name"`
		CreatedBy string `json:"created_by"`
	}
	if !readJSONMax(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.CreatedBy = strings.TrimSpace(req.CreatedBy)
	if req.Name == "" {
		req.Name = "Clone of " + id
	}
	if req.CreatedBy == "" {
		req.CreatedBy = "web-admin"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	sess, err := s.orch.CloneSession(ctx, id, req.Name, req.CreatedBy)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeAPIData(w, map[string]interface{}{"status": "cloned", "session": sess})
}

func (s *Server) handleSessionProtect(w http.ResponseWriter, r *http.Request, id string, protect bool) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var err error
	status := "protected"
	if protect {
		err = s.orch.ProtectSession(ctx, id)
	} else {
		err = s.orch.UnprotectSession(ctx, id)
		status = "unprotected"
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sess, err := s.orch.GetSession(ctx, id)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeAPIData(w, map[string]interface{}{"status": status, "session": sess})
}

func (s *Server) handleSessionDelete(w http.ResponseWriter, r *http.Request, id string) {
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	if id == "" {
		writeAPIError(w, http.StatusBadRequest, "missing session id")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.orch.DeleteSession(ctx, id); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeAPIData(w, map[string]string{"status": "deleted", "id": id})
}

func (s *Server) handleSessionDetail(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if id == "" {
		writeAPIError(w, http.StatusBadRequest, "missing session id")
		return
	}
	if s.store == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "store not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	sess, err := s.store.GetSession(ctx, id)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, err.Error())
		return
	}

	writeAPIData(w, map[string]interface{}{"session": sess})
}

func (s *Server) handleSessionHistory(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.store == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "store not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	cmds, err := s.store.ListCommands(ctx, id)
	if err != nil {
		slog.Error("mgmt: list commands", "error", err)
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if cmds == nil {
		cmds = []models.Command{}
	}

	writeAPIData(w, map[string]interface{}{
		"session_id": id,
		"commands":   cmds,
		"count":      len(cmds),
	})
}

func (s *Server) handleCommands(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.store == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "store not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	sessionID := r.URL.Query().Get("session_id")
	cmds, err := s.store.ListCommands(ctx, sessionID)
	if err != nil {
		slog.Error("mgmt: list commands", "error", err)
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if cmds == nil {
		cmds = []models.Command{}
	}

	writeAPIData(w, map[string]interface{}{
		"commands": cmds,
		"count":    len(cmds),
	})
}

func (s *Server) handleSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		SessionID string `json:"session_id"`
		Content   string `json:"content"`
	}
	if !readJSONMax(w, r, &req) {
		return
	}
	if req.SessionID == "" || req.Content == "" {
		writeAPIError(w, http.StatusBadRequest, "session_id and content required")
		return
	}
	if s.orch != nil {
		if err := s.orch.SendCommand(req.SessionID, req.Content); err != nil {
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeAPIData(w, map[string]string{"status": "sent"})
}

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.store == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "store not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	sessionID := r.URL.Query().Get("session_id")
	records, err := s.store.ListApprovalRecords(ctx, sessionID)
	if err != nil {
		slog.Error("mgmt: list approvals", "error", err)
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if records == nil {
		records = []models.ApprovalRecord{}
	}

	writeAPIData(w, map[string]interface{}{
		"approvals": records,
		"count":     len(records),
	})
}

func (s *Server) handleSessionChatHistory(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	history, err := s.orch.GetSessionChatHistory(id)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if history == nil {
		history = []models.HistorySnapshot{}
	}
	writeAPIData(w, map[string]interface{}{
		"session_id": id,
		"history":    history,
	})
}

func (s *Server) handleSessionSend(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Content string `json:"content"`
	}
	if !readJSONMax(w, r, &req) {
		return
	}
	if req.Content == "" {
		writeAPIError(w, http.StatusBadRequest, "content required")
		return
	}
	if s.orch != nil {
		if err := s.orch.SendCommand(id, req.Content); err != nil {
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	writeAPIData(w, map[string]string{"status": "sent"})
}

func (s *Server) handleSessionEvents(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	_, err := s.store.GetSession(ctx, id)
	cancel()
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "session not found")
		return
	}

	ch, err := s.orch.SubscribeOutput(id)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() {
		_ = s.orch.UnsubscribeOutput(id, ch)
	}()

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeAPIError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	flusher.Flush()

	// Ping every 15s to keep connection alive
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	clientGone := r.Context().Done()

	for {
		select {
		case data, ok := <-ch:
			if !ok {
				return
			}
			text := string(data)
			fmt.Fprintf(w, "event: output\ndata: %s\n\n", text)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprintf(w, ":ping\n\n")
			flusher.Flush()
		case <-clientGone:
			return
		}
	}
}

func (s *Server) handleApprovalResolve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		ApprovalID string `json:"approval_id"`
		SessionID  string `json:"session_id"`
		Decision   string `json:"decision"`
		UserID     string `json:"user_id"`
		Reason     string `json:"reason"`
	}
	if !readJSONMax(w, r, &req) {
		return
	}
	if req.ApprovalID == "" || req.SessionID == "" || req.Decision == "" {
		writeAPIError(w, http.StatusBadRequest, "approval_id, session_id and decision required")
		return
	}
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := s.orch.ResolveApproval(ctx, req.SessionID, req.ApprovalID, req.Decision, req.UserID, req.Reason); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeAPIData(w, map[string]string{"status": "resolved"})
}

func (s *Server) handleCron(w http.ResponseWriter, r *http.Request) {
	if s.cronSched == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "cron not initialized")
		return
	}
	switch r.Method {
	case http.MethodGet:
		jobs := s.cronSched.List()
		if jobs == nil {
			jobs = []cron.Job{}
		}
		writeAPIData(w, map[string]interface{}{"jobs": jobs})
	case http.MethodPost:
		var req struct {
			Name      string `json:"name"`
			Cron      string `json:"cron"`
			Content   string `json:"content"`
			Type      string `json:"type"`
			SessionID string `json:"session_id"`
			Muted     bool   `json:"muted"`
		}
		if !readJSONMax(w, r, &req) {
			return
		}
		if req.Cron == "" || req.Content == "" || req.SessionID == "" {
			writeAPIError(w, http.StatusBadRequest, "cron, content and session_id required")
			return
		}
		job := cron.Job{
			Name:      req.Name,
			Cron:      req.Cron,
			Content:   req.Content,
			Type:      req.Type,
			SessionID: req.SessionID,
			Muted:     req.Muted,
		}
		if err := s.cronSched.Add(job); err != nil {
			slog.Error("mgmt: add cron job", "error", err)
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeAPIData(w, map[string]string{"status": "created"})
	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if id == "" {
			writeAPIError(w, http.StatusBadRequest, "id query param required")
			return
		}
		if err := s.cronSched.Remove(id); err != nil {
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeAPIData(w, map[string]string{"status": "deleted"})
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleCronEnable(w http.ResponseWriter, r *http.Request) {
	if s.cronSched == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "cron not initialized")
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeAPIError(w, http.StatusBadRequest, "id required")
		return
	}
	if err := s.cronSched.Enable(id); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeAPIData(w, map[string]string{"status": "enabled", "id": id})
}

func (s *Server) handleCronDisable(w http.ResponseWriter, r *http.Request) {
	if s.cronSched == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "cron not initialized")
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeAPIError(w, http.StatusBadRequest, "id required")
		return
	}
	if err := s.cronSched.Disable(id); err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeAPIData(w, map[string]string{"status": "disabled", "id": id})
}

func (s *Server) handlePlatforms(w http.ResponseWriter, r *http.Request) {
	writeAPIData(w, map[string]interface{}{
		"platforms": platform.Names(),
		"current":   "", // orchestrator doesn't track current platform name; mgmt could be extended
	})
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	writeAPIData(w, map[string]interface{}{
		"agents": adapter.Names(),
	})
}

func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request) {
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	switch r.Method {
	case http.MethodGet:
		projects, err := s.orch.ListProjects(ctx)
		if err != nil {
			slog.Error("mgmt: list projects", "error", err)
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if projects == nil {
			projects = []models.Project{}
		}
		writeAPIData(w, map[string]interface{}{"projects": projects, "count": len(projects)})
	case http.MethodPost:
		var req models.Project
		if !readJSONMax(w, r, &req) {
			return
		}
		if req.Name == "" {
			writeAPIError(w, http.StatusBadRequest, "name required")
			return
		}
		if err := s.orch.CreateProject(ctx, &req); err != nil {
			slog.Error("mgmt: create project", "error", err)
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeAPIData(w, map[string]string{"status": "created"})
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleProjectDetail(w http.ResponseWriter, r *http.Request) {
	suffix := strings.TrimPrefix(r.URL.Path, "/api/v1/projects/")
	if suffix == "" {
		writeAPIError(w, http.StatusBadRequest, "missing project name")
		return
	}
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	projectName := suffix
	if strings.HasSuffix(suffix, "/providers") {
		projectName = strings.TrimSuffix(strings.TrimSuffix(suffix, "/providers"), "/")
		if projectName == "" {
			writeAPIError(w, http.StatusBadRequest, "missing project name")
			return
		}
		if r.Method != http.MethodGet {
			writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		s.handleProjectProviders(w, ctx, projectName)
		return
	}
	if strings.HasSuffix(suffix, "/sessions") {
		projectName = strings.TrimSuffix(strings.TrimSuffix(suffix, "/sessions"), "/")
		if projectName == "" {
			writeAPIError(w, http.StatusBadRequest, "missing project name")
			return
		}
		if r.Method != http.MethodGet {
			writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		sessions, err := s.orch.ListSessionsByProject(ctx, projectName)
		if err != nil {
			slog.Error("mgmt: list project sessions", "project", projectName, "error", err)
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeAPIData(w, map[string]interface{}{
			"project":  projectName,
			"sessions": sessions,
			"count":    len(sessions),
		})
		return
	}
	if projectName, sessionID, ok := parseProjectSessionDetailPath(suffix); ok {
		if projectName == "" || sessionID == "" {
			writeAPIError(w, http.StatusBadRequest, "missing project name or session id")
			return
		}
		if r.Method != http.MethodGet {
			writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		s.handleProjectSessionDetail(w, r, ctx, projectName, sessionID)
		return
	}

	switch r.Method {
	case http.MethodGet:
		p, err := s.orch.GetProject(ctx, projectName)
		if err != nil {
			writeAPIError(w, http.StatusNotFound, err.Error())
			return
		}
		writeAPIData(w, map[string]interface{}{"project": p})
	case http.MethodPut:
		var req models.Project
		if !readJSONMax(w, r, &req) {
			return
		}
		req.Name = projectName
		if err := s.orch.UpdateProject(ctx, &req); err != nil {
			slog.Error("mgmt: update project", "error", err)
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeAPIData(w, map[string]string{"status": "updated"})
	case http.MethodDelete:
		if err := s.orch.DeleteProject(ctx, projectName); err != nil {
			slog.Error("mgmt: delete project", "error", err)
			writeAPIError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeAPIData(w, map[string]string{"status": "deleted"})
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func parseProjectSessionDetailPath(suffix string) (string, string, bool) {
	parts := strings.Split(suffix, "/")
	if len(parts) == 3 && parts[1] == "sessions" {
		return parts[0], parts[2], true
	}
	return "", "", false
}

func (s *Server) handleProjectSessionDetail(w http.ResponseWriter, r *http.Request, ctx context.Context, projectName, sessionID string) {
	sess, err := s.orch.GetSession(ctx, sessionID)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "session not found in project")
		return
	}
	if sess.ProjectName != projectName {
		writeAPIError(w, http.StatusNotFound, "session not found in project")
		return
	}

	limit := 100
	if raw := r.URL.Query().Get("history_limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			writeAPIError(w, http.StatusBadRequest, "history_limit must be a non-negative integer")
			return
		}
		limit = n
	}
	history, err := s.orch.GetSessionHistory(ctx, sessionID, limit)
	if err != nil {
		slog.Error("mgmt: get project session history", "project", projectName, "session", sessionID, "error", err)
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if history == nil {
		history = []models.Output{}
	}

	writeAPIData(w, map[string]interface{}{
		"project": projectName,
		"session": sess,
		"history": history,
	})
}

func (s *Server) handleProjectProviders(w http.ResponseWriter, ctx context.Context, projectName string) {
	if _, err := s.orch.GetProject(ctx, projectName); err != nil {
		writeAPIError(w, http.StatusNotFound, err.Error())
		return
	}
	if s.cfg == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "config not initialized")
		return
	}

	providers := redactedProviders(s.cfg.Providers)
	writeAPIData(w, map[string]interface{}{
		"project":   projectName,
		"providers": providers,
		"count":     len(providers),
	})
}

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	users, err := s.orch.ListUsers(ctx)
	if err != nil {
		slog.Error("mgmt: list users", "error", err)
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if users == nil {
		users = []models.User{}
	}
	writeAPIData(w, map[string]interface{}{
		"users": users,
		"count": len(users),
	})
}

func (s *Server) handleUserRole(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Source   string `json:"source"`
		SourceID string `json:"source_id"`
		Role     string `json:"role"`
	}
	if !readJSONMax(w, r, &req) {
		return
	}
	if req.Source == "" || req.SourceID == "" || req.Role == "" {
		writeAPIError(w, http.StatusBadRequest, "source, source_id and role required")
		return
	}
	if req.Role != "admin" && req.Role != "user" {
		writeAPIError(w, http.StatusBadRequest, "role must be admin or user")
		return
	}
	if s.orch == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "orchestrator not initialized")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := s.orch.SetUserRole(ctx, req.Source, req.SourceID, req.Role); err != nil {
		slog.Error("mgmt: set user role", "error", err)
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeAPIData(w, map[string]string{"status": "updated"})
}

func safeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeAPIData(w http.ResponseWriter, data interface{}) {
	safeJSON(w, apiResponse{OK: true, Data: data})
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(apiResponse{OK: false, Error: message})
}

// readJSONMax decodes a JSON request body with a maximum size limit (1 MB).
func readJSONMax(w http.ResponseWriter, r *http.Request, v interface{}) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeAPIError(w, http.StatusBadRequest, "bad request")
		return false
	}
	return true
}
