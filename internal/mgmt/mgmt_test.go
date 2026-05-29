package mgmt

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/limi/limi-connect/internal/config"
	"github.com/limi/limi-connect/internal/cron"
	"github.com/limi/limi-connect/internal/models"
	"github.com/limi/limi-connect/internal/orchestrator"
	"github.com/limi/limi-connect/internal/policy"
	"github.com/limi/limi-connect/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	tmpFile, err := os.CreateTemp("", "limi-test-*.db")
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

func newTestOrchestrator(t *testing.T, st *store.Store) *orchestrator.Orchestrator {
	cfg := &config.Config{
		Server:          config.ServerConfig{Port: "0", WorkspaceDir: t.TempDir()},
		Platform:        "feishu",
		ResetOnIdleMins: 30,
		QueueDepth:      5,
		Log:             config.LogConfig{Dir: t.TempDir(), MaxSize: 10, MaxBackups: 1},
	}
	interceptor, _ := policy.NewInterceptor(&config.PolicyConfig{Enabled: false})
	patterns := &config.PatternsConfig{
		Agents: map[string]config.AgentPattern{
			"bash": {Name: "bash", ExecBin: "bash", ExecArgs: []string{"-c"}},
		},
	}
	return orchestrator.New(st, cfg, interceptor, patterns)
}

func testServerURL(t *testing.T, srv *Server) string {
	t.Helper()
	_, port, err := net.SplitHostPort(srv.Addr())
	if err != nil {
		t.Fatalf("parse server addr %q: %v", srv.Addr(), err)
	}
	return "http://127.0.0.1:" + port
}

func TestServer_Healthz(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	addr := testServerURL(t, srv)
	resp, err := http.Get(addr + "/healthz")
	if err != nil {
		t.Fatalf("get healthz: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
}

func TestServer_Readyz(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	addr := testServerURL(t, srv)
	resp, err := http.Get(addr + "/readyz")
	if err != nil {
		t.Fatalf("get readyz: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
}

func TestServer_AuthMiddleware(t *testing.T) {
	srv := NewServer("0", "secret", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	addr := testServerURL(t, srv)
	resp, err := http.Get(addr + "/api/v1/sessions")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}
	var unauthorized map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&unauthorized); err != nil {
		t.Fatalf("decode unauthorized response: %v", err)
	}
	if unauthorized["ok"] != false || unauthorized["error"] != "unauthorized: missing or invalid token" {
		t.Fatalf("expected cc-connect error envelope, got %#v", unauthorized)
	}

	req, _ := http.NewRequest("GET", addr+"/api/v1/sessions", nil)
	req.Header.Set("Authorization", "Bearer secret")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get with auth: %v", err)
	}
	// 没有 store 会返回 503 Service Unavailable
	if resp.StatusCode != http.StatusServiceUnavailable {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 503 (no store), got %d: %s", resp.StatusCode, body)
	}
	var unavailable map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&unavailable); err != nil {
		t.Fatalf("decode store unavailable response: %v", err)
	}
	if unavailable["ok"] != false || unavailable["error"] != "store not initialized" {
		t.Fatalf("expected cc-connect error envelope, got %#v", unavailable)
	}
}

func TestServer_AuthMiddleware_QueryToken(t *testing.T) {
	srv := NewServer("0", "secret", nil, nil, nil)
	called := false
	handler := srv.authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/status?token=secret", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 with query token auth, got %d: %s", rec.Code, rec.Body.String())
	}
	if !called {
		t.Fatal("expected handler to be called")
	}
}

func TestServer_Status(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	if err := orch.CreateProject(context.Background(), &models.Project{Name: "backend", WorkspaceDir: t.TempDir()}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	srv := NewServer("0", "", orch, st, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", nil)
	rec := httptest.NewRecorder()
	srv.handleStatus(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode status response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected status data object, got %#v", body["data"])
	}
	for _, key := range []string{"version", "uptime_seconds", "connected_platforms", "projects_count", "bridge_adapters", "agents"} {
		if _, ok := data[key]; !ok {
			t.Fatalf("expected status field %q in %#v", key, data)
		}
	}
	if data["projects_count"] != float64(1) {
		t.Fatalf("expected projects_count 1, got %#v", data["projects_count"])
	}
}

func TestServer_ConfigUnavailable(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
	rec := httptest.NewRecorder()
	srv.handleConfig(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without config, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode config error response: %v", err)
	}
	if body["ok"] != false || body["error"] != "config not initialized" {
		t.Fatalf("expected cc-connect error envelope, got %#v", body)
	}
}

func TestServer_ConfigRedactsSecrets(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	srv.SetConfig(&config.Config{
		Platform: "feishu",
		Server:   config.ServerConfig{Port: "8080", WorkspaceDir: "/tmp/workspaces"},
		Feishu:   config.FeishuConfig{AppID: "cli_app", AppSecret: "feishu-secret", EncryptKey: "encrypt-key"},
		Slack:    config.SlackConfig{BotToken: "xoxb-secret", SigningSecret: "slack-secret"},
		Telegram: config.TelegramConfig{
			Token:   "telegram-secret",
			Webhook: "https://example.test/hook",
		},
		Database: config.DatabaseConfig{DSN: "file:/tmp/limi.db"},
		Webhook:  config.WebhookConfig{Enabled: true, Token: "webhook-secret"},
		Mgmt:     config.MgmtConfig{Enabled: true, Port: "9091", Token: "mgmt-secret"},
		Providers: []config.ProviderConfig{{
			Name:    "anthropic",
			APIKey:  "provider-secret",
			BaseURL: "https://api.example.test",
			Model:   "claude-sonnet",
		}},
		Projects: []config.ProjectConfig{{
			Name:         "backend",
			WorkspaceDir: "/tmp/backend",
			Env: map[string]string{
				"OPENAI_API_KEY": "project-secret",
				"LOG_LEVEL":      "debug",
			},
		}},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
	rec := httptest.NewRecorder()
	srv.handleConfig(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	var envelope map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode config response: %v", err)
	}
	if envelope["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", envelope)
	}
	for _, secret := range []string{"feishu-secret", "encrypt-key", "xoxb-secret", "slack-secret", "telegram-secret", "webhook-secret", "mgmt-secret", "provider-secret", "project-secret"} {
		if strings.Contains(body, secret) {
			t.Fatalf("config response leaked secret %q: %s", secret, body)
		}
	}
	for _, expected := range []string{`"data":{"Server"`, `"Platform":"feishu"`, `"WorkspaceDir":"/tmp/workspaces"`, `"Name":"backend"`, `"LOG_LEVEL":"debug"`, `"APIKey":"***REDACTED***"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("config response missing %s: %s", expected, body)
		}
	}
}

func TestServer_ProvidersUnavailable(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/providers", nil)
	rec := httptest.NewRecorder()
	srv.handleProviders(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without config, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode providers error response: %v", err)
	}
	if body["ok"] != false || body["error"] != "config not initialized" {
		t.Fatalf("expected config error envelope, got %#v", body)
	}
}

func TestServer_ProvidersReturnsRedactedConfig(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	srv.SetConfig(&config.Config{
		Providers: []config.ProviderConfig{{
			Name:       "anthropic",
			APIKey:     "provider-secret",
			BaseURL:    "https://api.example.test",
			Model:      "claude-sonnet",
			AgentTypes: []string{"claude", "codex"},
		}},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/providers", nil)
	rec := httptest.NewRecorder()
	srv.handleProviders(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	if strings.Contains(raw, "provider-secret") {
		t.Fatalf("providers response leaked secret: %s", raw)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode providers response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["count"] != float64(1) {
		t.Fatalf("unexpected providers data: %#v", body["data"])
	}
	providers, ok := data["providers"].([]any)
	if !ok || len(providers) != 1 {
		t.Fatalf("expected one provider, got %#v", data["providers"])
	}
	provider, ok := providers[0].(map[string]any)
	if !ok {
		t.Fatalf("expected provider object, got %#v", providers[0])
	}
	if provider["Name"] != "anthropic" || provider["APIKey"] != "***REDACTED***" {
		t.Fatalf("unexpected provider data: %#v", provider)
	}
}

func TestServer_ProvidersRouteRequiresAuth(t *testing.T) {
	srv := NewServer("0", "secret", nil, nil, nil)
	srv.SetConfig(&config.Config{Providers: []config.ProviderConfig{{
		Name:   "openai",
		APIKey: "provider-secret",
		Model:  "gpt-5",
	}}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	resp, err := http.Get(testServerURL(t, srv) + "/api/v1/providers?token=secret")
	if err != nil {
		t.Fatalf("get providers: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode providers route response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["count"] != float64(1) {
		t.Fatalf("unexpected providers route data: %#v", body["data"])
	}
	providers, ok := data["providers"].([]any)
	if !ok || len(providers) != 1 {
		t.Fatalf("expected one route provider, got %#v", data["providers"])
	}
	provider, ok := providers[0].(map[string]any)
	if !ok || provider["APIKey"] != "***REDACTED***" {
		t.Fatalf("unexpected route provider data: %#v", providers[0])
	}
}

func TestServer_LogsReturnsRecentEntriesWithLevelFilter(t *testing.T) {
	logDir := t.TempDir()
	logPath := filepath.Join(logDir, "limi-connect.log")
	contents := strings.Join([]string{
		`time=2026-05-29T10:00:00Z level=INFO msg="started"`,
		`time=2026-05-29T10:01:00Z level=WARN msg="slow request"`,
		`time=2026-05-29T10:02:00Z level=ERROR msg="failed command"`,
		`time=2026-05-29T10:03:00Z level=INFO msg="recovered"`,
	}, "\n") + "\n"
	if err := os.WriteFile(logPath, []byte(contents), 0644); err != nil {
		t.Fatalf("write log file: %v", err)
	}

	srv := NewServer("0", "", nil, nil, nil)
	srv.SetConfig(&config.Config{Log: config.LogConfig{Dir: logDir}})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/logs?limit=2&level=error", nil)
	rec := httptest.NewRecorder()
	srv.handleLogs(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode logs response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected logs data object, got %#v", body["data"])
	}
	if data["count"] != float64(1) || data["path"] != logPath {
		t.Fatalf("unexpected logs metadata: %#v", data)
	}
	logs, ok := data["logs"].([]any)
	if !ok || len(logs) != 1 {
		t.Fatalf("expected one filtered log entry, got %#v", data["logs"])
	}
	if logs[0] != `time=2026-05-29T10:02:00Z level=ERROR msg="failed command"` {
		t.Fatalf("unexpected log entry: %#v", logs[0])
	}
}

func TestServer_LogsRequiresConfiguredLogDir(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	srv.SetConfig(&config.Config{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/logs", nil)
	rec := httptest.NewRecorder()
	srv.handleLogs(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode logs error response: %v", err)
	}
	if body["ok"] != false || body["error"] != "log directory not configured" {
		t.Fatalf("expected log dir error envelope, got %#v", body)
	}
}

func TestServer_LogsRouteRequiresAuthAndReturnsEnvelope(t *testing.T) {
	logDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(logDir, "limi-connect.log"), []byte("level=INFO msg=ok\n"), 0644); err != nil {
		t.Fatalf("write log file: %v", err)
	}
	srv := NewServer("0", "secret", nil, nil, nil)
	srv.SetConfig(&config.Config{Log: config.LogConfig{Dir: logDir}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	resp, err := http.Get(testServerURL(t, srv) + "/api/v1/logs?token=secret")
	if err != nil {
		t.Fatalf("get logs: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode logs route response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["count"] != float64(1) {
		t.Fatalf("unexpected logs route data: %#v", body["data"])
	}
}

func TestServer_Metrics(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	addr := testServerURL(t, srv)
	resp, err := http.Get(addr + "/metrics")
	if err != nil {
		t.Fatalf("get metrics: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	// Prometheus default metrics always include go_goroutines
	if !strings.Contains(string(body), "go_goroutines") {
		t.Errorf("expected prometheus metrics to contain go_goroutines, got %s", string(body))
	}
}

func TestServer_Approvals(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	addr := testServerURL(t, srv)
	resp, err := http.Get(addr + "/api/v1/approvals")
	if err != nil {
		t.Fatalf("get approvals: %v", err)
	}
	// 没有 store 会返回 503
	if resp.StatusCode != http.StatusServiceUnavailable {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 503 (no store), got %d: %s", resp.StatusCode, body)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode approvals error response: %v", err)
	}
	if body["ok"] != false || body["error"] != "store not initialized" {
		t.Fatalf("expected error envelope, got %#v", body)
	}
}

func TestServer_ApprovalsReturnsEnvelope(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	now := time.Now()
	if err := st.CreateSession(ctx, &models.Session{
		ID:        "sess-001",
		Name:      "approval-session",
		State:     models.StateWaitingApproval,
		Workspace: t.TempDir(),
		AgentType: "bash",
		CreatedBy: "u1",
		CreatedAt: now,
		UpdatedAt: now,
		LastSeen:  now,
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	rec := &models.ApprovalRecord{
		ID:          "app-001",
		SessionID:   "sess-001",
		CommandID:   "cmd-001",
		Content:     "deploy prod",
		Status:      "pending",
		RequestedBy: "u1",
		CreatedAt:   now,
	}
	if err := st.CreateApprovalRecord(ctx, rec); err != nil {
		t.Fatalf("create approval record: %v", err)
	}

	srv := NewServer("0", "", nil, st, nil)
	serverCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(serverCtx); err != nil {
		t.Fatalf("start: %v", err)
	}

	addr := testServerURL(t, srv)
	resp, err := http.Get(addr + "/api/v1/approvals?session_id=sess-001")
	if err != nil {
		t.Fatalf("get approvals: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode approvals response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["count"] != float64(1) {
		t.Fatalf("unexpected approvals data: %#v", body["data"])
	}
	approvals, ok := data["approvals"].([]any)
	if !ok || len(approvals) != 1 {
		t.Fatalf("expected one approval, got %#v", data["approvals"])
	}
}

func TestServer_ApprovalsReturnsEmptyArray(t *testing.T) {
	st := newTestStore(t)
	srv := NewServer("0", "", nil, st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	addr := testServerURL(t, srv)
	resp, err := http.Get(addr + "/api/v1/approvals?session_id=missing")
	if err != nil {
		t.Fatalf("get approvals: %v", err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode approvals response: %v", err)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["count"] != float64(0) {
		t.Fatalf("unexpected approvals data: %#v", body["data"])
	}
	approvals, ok := data["approvals"].([]any)
	if !ok || len(approvals) != 0 {
		t.Fatalf("expected empty approvals array, got %#v", data["approvals"])
	}
}

func TestServer_ApprovalResolveBadRequestReturnsEnvelope(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	addr := testServerURL(t, srv)
	resp, err := http.Post(addr+"/api/v1/approvals/resolve", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("resolve approval: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 400, got %d: %s", resp.StatusCode, body)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode approval resolve response: %v", err)
	}
	if body["ok"] != false || body["error"] != "approval_id, session_id and decision required" {
		t.Fatalf("expected error envelope, got %#v", body)
	}
}

func TestServer_RBAC_NoUserID(t *testing.T) {
	srv := NewServer("0", "secret", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	addr := testServerURL(t, srv)
	req, _ := http.NewRequest("POST", addr+"/api/v1/send", nil)
	req.Header.Set("Authorization", "Bearer secret")
	// no X-User-ID → system-level access (backward compat)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	if resp.StatusCode == http.StatusForbidden {
		t.Fatal("expected access without X-User-ID when using bearer token")
	}
}

func TestServer_RBAC_UserRole(t *testing.T) {
	// user without admin role should be forbidden from send
	srv := NewServer("0", "secret", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	addr := testServerURL(t, srv)
	req, _ := http.NewRequest("POST", addr+"/api/v1/send", nil)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("X-User-ID", "user123")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin user, got %d", resp.StatusCode)
	}
}

func TestServer_CommandsWithStore(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	srv := NewServer("0", "", nil, st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	addr := testServerURL(t, srv)
	resp, err := http.Get(addr + "/api/v1/commands")
	if err != nil {
		t.Fatalf("get commands: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode commands response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected commands data object, got %#v", body["data"])
	}
	if data["count"] != float64(0) {
		t.Fatalf("expected empty commands count, got %#v", data["count"])
	}
	if _, ok := data["commands"].([]any); !ok {
		t.Fatalf("expected commands array, got %#v", data["commands"])
	}
}

func TestServer_Stop(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	srv.Stop()
	time.Sleep(10 * time.Millisecond)
	// after stop, listener should be closed
}

func TestServer_Platforms(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	resp, err := http.Get(testServerURL(t, srv) + "/api/v1/platforms")
	if err != nil {
		t.Fatalf("get platforms: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "platforms") {
		t.Errorf("expected platforms list, got %s", string(body))
	}
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode platforms response: %v", err)
	}
	if envelope["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", envelope)
	}
	data, ok := envelope["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected platforms data object, got %#v", envelope["data"])
	}
	if _, ok := data["platforms"].([]any); !ok {
		t.Fatalf("expected platforms array, got %#v", data["platforms"])
	}
}

func TestServer_Agents(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	resp, err := http.Get(testServerURL(t, srv) + "/api/v1/agents")
	if err != nil {
		t.Fatalf("get agents: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "agents") {
		t.Errorf("expected agents list, got %s", string(body))
	}
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode agents response: %v", err)
	}
	if envelope["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", envelope)
	}
	data, ok := envelope["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected agents data object, got %#v", envelope["data"])
	}
	if _, ok := data["agents"].([]any); !ok {
		t.Fatalf("expected agents array, got %#v", data["agents"])
	}
}

func TestServer_SessionsWithStore(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	srv := NewServer("0", "", nil, st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	resp, err := http.Get(testServerURL(t, srv) + "/api/v1/sessions")
	if err != nil {
		t.Fatalf("get sessions: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
}

func TestServer_CreateAndStartSession(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	srv := NewServer("0", "secret", orch, st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	req, _ := http.NewRequest("POST", testServerURL(t, srv)+"/api/v1/sessions", strings.NewReader(`{"name":"web created","agent_type":"bash","created_by":"web-admin"}`))
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected create 200, got %d: %s", resp.StatusCode, body)
	}
	assertSessionCreateEnvelope(t, resp, "created", "web created", "Idle")

	req, _ = http.NewRequest("POST", testServerURL(t, srv)+"/api/v1/sessions", strings.NewReader(`{"name":"web started","agent_type":"bash","created_by":"web-admin","start":true}`))
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("create and start session: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected create+start 200, got %d: %s", resp.StatusCode, body)
	}
	assertSessionCreateEnvelope(t, resp, "started", "web started", "Running")
}

func assertSessionCreateEnvelope(t *testing.T, resp *http.Response, wantStatus, wantName, wantState string) {
	t.Helper()
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(resp.Body)
	var body map[string]any
	if err := json.Unmarshal(bodyBytes, &body); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["status"] != wantStatus {
		t.Fatalf("expected create status %q, got %#v", wantStatus, body["data"])
	}
	session, ok := data["session"].(map[string]any)
	if !ok || session["Name"] != wantName || session["State"] != wantState {
		t.Fatalf("expected session %q state %q, got %#v", wantName, wantState, data["session"])
	}
}

func TestServer_SessionLifecycleActions(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	sess, err := orch.CreateSession(context.Background(), "original", "bash", "web-admin")
	if err != nil {
		t.Fatalf("seed session: %v", err)
	}
	srv := NewServer("0", "secret", orch, st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}
	base := testServerURL(t, srv) + "/api/v1/sessions/" + sess.ID

	req, _ := http.NewRequest("POST", base+"/rename", strings.NewReader(`{"name":"renamed"}`))
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("rename session: %v", err)
	}
	assertSessionStatusEnvelope(t, resp, "renamed", "renamed")

	req, _ = http.NewRequest("POST", base+"/protect", nil)
	req.Header.Set("Authorization", "Bearer secret")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("protect session: %v", err)
	}
	assertSessionStatusEnvelope(t, resp, "protected", "renamed")

	req, _ = http.NewRequest("POST", base+"/clone", strings.NewReader(`{"name":"copy","created_by":"web-admin"}`))
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("clone session: %v", err)
	}
	assertSessionStatusEnvelope(t, resp, "cloned", "copy")

	req, _ = http.NewRequest("POST", base+"/unprotect", nil)
	req.Header.Set("Authorization", "Bearer secret")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("unprotect session: %v", err)
	}
	assertSessionStatusEnvelope(t, resp, "unprotected", "renamed")

	req, _ = http.NewRequest("DELETE", base, nil)
	req.Header.Set("Authorization", "Bearer secret")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("delete session: %v", err)
	}
	assertSessionDeleteEnvelope(t, resp, "deleted", sess.ID)
	if _, err := st.GetSession(context.Background(), sess.ID); err == nil {
		t.Fatal("expected deleted session to be absent")
	}
}

func assertSessionStatusEnvelope(t *testing.T, resp *http.Response, wantStatus, wantName string) {
	t.Helper()
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected %s response %d: %s", wantStatus, resp.StatusCode, bodyBytes)
	}
	var body map[string]any
	if err := json.Unmarshal(bodyBytes, &body); err != nil {
		t.Fatalf("decode %s response: %v", wantStatus, err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["status"] != wantStatus {
		t.Fatalf("expected status %q data, got %#v", wantStatus, body["data"])
	}
	session, ok := data["session"].(map[string]any)
	if !ok || session["Name"] != wantName {
		t.Fatalf("expected session name %q, got %#v", wantName, data["session"])
	}
}

func assertSessionDeleteEnvelope(t *testing.T, resp *http.Response, wantStatus, wantID string) {
	t.Helper()
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected delete response %d: %s", resp.StatusCode, bodyBytes)
	}
	var body map[string]any
	if err := json.Unmarshal(bodyBytes, &body); err != nil {
		t.Fatalf("decode delete response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["status"] != wantStatus || data["id"] != wantID {
		t.Fatalf("expected delete status %q id %q, got %#v", wantStatus, wantID, body["data"])
	}
}

func TestServer_SessionDetailReturnsEnvelope(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	now := time.Now()
	if err := st.CreateSession(context.Background(), &models.Session{
		ID:          "detail-1",
		Name:        "detail",
		ProjectName: "default",
		State:       models.StateIdle,
		Workspace:   "/tmp/detail",
		AgentType:   "bash",
		CreatedBy:   "user-1",
		CreatedAt:   now,
		UpdatedAt:   now,
		LastSeen:    now,
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	srv := NewServer("0", "", nil, st, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/detail-1", nil)
	rec := httptest.NewRecorder()
	srv.handleSessionDetail(rec, req, "detail-1")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode session detail response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %#v", body["data"])
	}
	session, ok := data["session"].(map[string]any)
	if !ok || session["ID"] != "detail-1" {
		t.Fatalf("unexpected session detail data: %#v", data["session"])
	}
}

func TestServer_SessionHistoryReturnsEnvelope(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	srv := NewServer("0", "", nil, st, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/missing/history", nil)
	rec := httptest.NewRecorder()
	srv.handleSessionHistory(rec, req, "missing")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode session history response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %#v", body["data"])
	}
	if data["session_id"] != "missing" || data["count"] != float64(0) {
		t.Fatalf("unexpected history metadata: %#v", data)
	}
	if _, ok := data["commands"].([]any); !ok {
		t.Fatalf("expected commands array, got %#v", data["commands"])
	}
}

func TestServer_SessionDetailMissingIDReturnsEnvelope(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/", nil)
	rec := httptest.NewRecorder()
	srv.handleSessionDetailOrHistory(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode missing session response: %v", err)
	}
	if body["ok"] != false || body["error"] != "missing session id" {
		t.Fatalf("expected missing session envelope, got %#v", body)
	}
}

func TestServer_SessionChatHistoryReturnsEnvelope(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/sess-1/chat", nil)
	rec := httptest.NewRecorder()
	srv.handleSessionChatHistory(rec, req, "sess-1")

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode chat history response: %v", err)
	}
	if body["ok"] != false || body["error"] != "orchestrator not initialized" {
		t.Fatalf("expected chat history error envelope, got %#v", body)
	}
}

func TestServer_SessionEventsRequiresGetEnvelope(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/sessions/sess-1/events", nil)
	rec := httptest.NewRecorder()
	srv.handleSessionEvents(rec, req, "sess-1")

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode session events method response: %v", err)
	}
	if body["ok"] != false || body["error"] != "method not allowed" {
		t.Fatalf("expected method error envelope, got %#v", body)
	}
}

func TestServer_SessionEventsNoOrchReturnsEnvelope(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/sess-1/events", nil)
	rec := httptest.NewRecorder()
	srv.handleSessionEvents(rec, req, "sess-1")

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode session events no orch response: %v", err)
	}
	if body["ok"] != false || body["error"] != "orchestrator not initialized" {
		t.Fatalf("expected no orch envelope, got %#v", body)
	}
}

func TestServer_SessionEventsMissingSessionReturnsEnvelope(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	srv := NewServer("0", "", orch, st, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/missing/events", nil)
	rec := httptest.NewRecorder()
	srv.handleSessionEvents(rec, req, "missing")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode session events missing response: %v", err)
	}
	if body["ok"] != false || body["error"] != "session not found" {
		t.Fatalf("expected missing session envelope, got %#v", body)
	}
}

func TestServer_SendRequiresMethodPost(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	srv := NewServer("0", "secret", nil, st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	// GET should be method not allowed (no X-User-ID = system-level access)
	req, _ := http.NewRequest("GET", testServerURL(t, srv)+"/api/v1/send", nil)
	req.Header.Set("Authorization", "Bearer secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get send: %v", err)
	}
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", resp.StatusCode)
	}
	assertErrorEnvelope(t, resp, "method not allowed")
}

func TestServer_SendBadRequest(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	srv := NewServer("0", "secret", nil, st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	// No X-User-ID = system-level access; missing session_id/content = 400
	req, _ := http.NewRequest("POST", testServerURL(t, srv)+"/api/v1/send", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post send: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
	assertErrorEnvelope(t, resp, "session_id and content required")
}

func TestServer_SessionSendReturnsEnvelope(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sessions/sess-1/send", strings.NewReader(`{"content":"hello"}`))
	rec := httptest.NewRecorder()
	srv.handleSessionSend(rec, req, "sess-1")

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode session send response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["status"] != "sent" {
		t.Fatalf("expected sent status envelope, got %#v", body["data"])
	}
}

func assertErrorEnvelope(t *testing.T, resp *http.Response, wantError string) {
	t.Helper()
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if body["ok"] != false || body["error"] != wantError {
		t.Fatalf("expected error envelope %q, got %#v", wantError, body)
	}
}

func TestServer_CronGetNoStore(t *testing.T) {
	srv := NewServer("0", "secret", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	req, _ := http.NewRequest("GET", testServerURL(t, srv)+"/api/v1/cron", nil)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("X-User-ID", "admin")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get cron: %v", err)
	}
	// no store returns 503
	if resp.StatusCode != http.StatusServiceUnavailable {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 503, got %d: %s", resp.StatusCode, body)
	}
	assertErrorEnvelope(t, resp, "cron not initialized")
}

func TestServer_CronReturnsEnvelope(t *testing.T) {
	sched := cron.NewScheduler(t.TempDir())
	srv := NewServer("0", "", nil, nil, sched)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/cron", nil)
	rec := httptest.NewRecorder()
	srv.handleCron(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode cron list response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %#v", body["data"])
	}
	jobs, ok := data["jobs"].([]any)
	if !ok || len(jobs) != 0 {
		t.Fatalf("expected empty jobs array, got %#v", data["jobs"])
	}
}

func TestServer_CronCreateReturnsEnvelope(t *testing.T) {
	sched := cron.NewScheduler(t.TempDir())
	srv := NewServer("0", "", nil, nil, sched)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/cron", strings.NewReader(`{"cron":"@daily","content":"status","session_id":"sess-1"}`))
	rec := httptest.NewRecorder()
	srv.handleCron(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode cron create response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["status"] != "created" {
		t.Fatalf("expected created status envelope, got %#v", body["data"])
	}
}

func TestServer_CronDeleteBadRequestReturnsEnvelope(t *testing.T) {
	sched := cron.NewScheduler(t.TempDir())
	srv := NewServer("0", "", nil, nil, sched)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/cron", nil)
	rec := httptest.NewRecorder()
	srv.handleCron(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode cron delete response: %v", err)
	}
	if body["ok"] != false || body["error"] != "id query param required" {
		t.Fatalf("expected error envelope, got %#v", body)
	}
}

func TestServer_CronEnableReturnsEnvelope(t *testing.T) {
	sched := cron.NewScheduler(t.TempDir())
	if err := sched.Add(cron.Job{ID: "job-1", Cron: "@daily", Content: "status", SessionID: "sess-1"}); err != nil {
		t.Fatalf("add cron job: %v", err)
	}
	if err := sched.Disable("job-1"); err != nil {
		t.Fatalf("disable cron job: %v", err)
	}
	srv := NewServer("0", "", nil, nil, sched)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/cron/enable?id=job-1", nil)
	rec := httptest.NewRecorder()
	srv.handleCronEnable(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode cron enable response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["status"] != "enabled" || data["id"] != "job-1" {
		t.Fatalf("expected enabled status envelope, got %#v", body["data"])
	}
}

func TestServer_CronDisableBadRequestReturnsEnvelope(t *testing.T) {
	sched := cron.NewScheduler(t.TempDir())
	srv := NewServer("0", "", nil, nil, sched)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/cron/disable", nil)
	rec := httptest.NewRecorder()
	srv.handleCronDisable(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode cron disable response: %v", err)
	}
	if body["ok"] != false || body["error"] != "id required" {
		t.Fatalf("expected error envelope, got %#v", body)
	}
}

func TestServer_UsersReturnsEnvelope(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	if err := st.CreateUser(context.Background(), &models.User{
		ID:       "user-001",
		Name:     "Admin",
		Role:     "admin",
		Source:   "feishu",
		SourceID: "ou_admin",
	}); err != nil {
		t.Fatalf("create user: %v", err)
	}
	srv := NewServer("0", "", orch, st, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	rec := httptest.NewRecorder()
	srv.handleUsers(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode users response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["count"] != float64(1) {
		t.Fatalf("unexpected users data: %#v", body["data"])
	}
	users, ok := data["users"].([]any)
	if !ok || len(users) != 1 {
		t.Fatalf("expected one user, got %#v", data["users"])
	}
}

func TestServer_UsersNoOrchReturnsEnvelope(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	rec := httptest.NewRecorder()
	srv.handleUsers(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode users error response: %v", err)
	}
	if body["ok"] != false || body["error"] != "orchestrator not initialized" {
		t.Fatalf("expected error envelope, got %#v", body)
	}
}

func TestServer_UserRoleReturnsEnvelope(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	if err := st.CreateUser(context.Background(), &models.User{
		ID:       "user-001",
		Name:     "Admin",
		Role:     "admin",
		Source:   "feishu",
		SourceID: "ou_admin",
	}); err != nil {
		t.Fatalf("create user: %v", err)
	}
	srv := NewServer("0", "", orch, st, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/role", strings.NewReader(`{"source":"feishu","source_id":"ou_admin","role":"user"}`))
	rec := httptest.NewRecorder()
	srv.handleUserRole(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode user role response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["status"] != "updated" {
		t.Fatalf("expected updated status envelope, got %#v", body["data"])
	}
}

func TestServer_UserRoleBadJSONReturnsEnvelope(t *testing.T) {
	srv := NewServer("0", "", nil, nil, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/role", strings.NewReader(`{`))
	rec := httptest.NewRecorder()
	srv.handleUserRole(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode bad json response: %v", err)
	}
	if body["ok"] != false || body["error"] != "bad request" {
		t.Fatalf("expected bad request envelope, got %#v", body)
	}
}

func TestServer_ProjectsNoOrch(t *testing.T) {
	srv := NewServer("0", "secret", nil, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	// No X-User-ID = system-level access bypasses admin check, reaches handler 503
	req, _ := http.NewRequest("GET", testServerURL(t, srv)+"/api/v1/projects", nil)
	req.Header.Set("Authorization", "Bearer secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get projects: %v", err)
	}
	if resp.StatusCode != http.StatusServiceUnavailable {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 503, got %d: %s", resp.StatusCode, body)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode projects no orch response: %v", err)
	}
	if body["ok"] != false || body["error"] != "orchestrator not initialized" {
		t.Fatalf("expected orchestrator error envelope, got %#v", body)
	}
}

func TestServer_ProjectsListReturnsEnvelope(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	if err := orch.CreateProject(context.Background(), &models.Project{Name: "alpha", WorkspaceDir: t.TempDir()}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	srv := NewServer("0", "", orch, st, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)
	rec := httptest.NewRecorder()
	srv.handleProjects(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode projects response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %#v", body["data"])
	}
	if data["count"] != float64(1) {
		t.Fatalf("expected project count 1, got %#v", data["count"])
	}
	projects, ok := data["projects"].([]any)
	if !ok || len(projects) != 1 {
		t.Fatalf("expected project array, got %#v", data["projects"])
	}
}

func TestServer_ProjectDetailReturnsEnvelope(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	if err := orch.CreateProject(context.Background(), &models.Project{Name: "alpha", WorkspaceDir: "/tmp/alpha"}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	srv := NewServer("0", "", orch, st, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/alpha", nil)
	rec := httptest.NewRecorder()
	srv.handleProjectDetail(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode project detail response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %#v", body["data"])
	}
	project, ok := data["project"].(map[string]any)
	if !ok || project["Name"] != "alpha" || project["WorkspaceDir"] != "/tmp/alpha" {
		t.Fatalf("unexpected project detail data: %#v", data["project"])
	}
}

func TestServer_ProjectProvidersReturnsEnvelope(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	if err := orch.CreateProject(context.Background(), &models.Project{Name: "alpha", WorkspaceDir: "/tmp/alpha"}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	srv := NewServer("0", "", orch, st, nil)
	srv.SetConfig(&config.Config{Providers: []config.ProviderConfig{{
		Name:       "anthropic",
		APIKey:     "provider-secret",
		BaseURL:    "https://api.example.test",
		Model:      "claude-sonnet",
		AgentTypes: []string{"claude", "codex"},
	}}})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/alpha/providers", nil)
	rec := httptest.NewRecorder()
	srv.handleProjectDetail(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	if strings.Contains(raw, "provider-secret") {
		t.Fatalf("project providers response leaked secret: %s", raw)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode project providers response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["project"] != "alpha" || data["count"] != float64(1) {
		t.Fatalf("unexpected project providers data: %#v", body["data"])
	}
	providers, ok := data["providers"].([]any)
	if !ok || len(providers) != 1 {
		t.Fatalf("expected one provider, got %#v", data["providers"])
	}
	provider, ok := providers[0].(map[string]any)
	if !ok || provider["Name"] != "anthropic" || provider["APIKey"] != "***REDACTED***" {
		t.Fatalf("unexpected provider data: %#v", providers[0])
	}
}

func TestServer_ProjectProvidersMissingConfigReturnsEnvelope(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	if err := orch.CreateProject(context.Background(), &models.Project{Name: "alpha", WorkspaceDir: "/tmp/alpha"}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	srv := NewServer("0", "", orch, st, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/alpha/providers", nil)
	rec := httptest.NewRecorder()
	srv.handleProjectDetail(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode project providers missing config response: %v", err)
	}
	if body["ok"] != false || body["error"] != "config not initialized" {
		t.Fatalf("expected config error envelope, got %#v", body)
	}
}

func TestServer_ProjectProvidersRejectsUnknownProject(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	srv := NewServer("0", "", orch, st, nil)
	srv.SetConfig(&config.Config{})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/missing/providers", nil)
	rec := httptest.NewRecorder()
	srv.handleProjectDetail(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode project providers unknown project response: %v", err)
	}
	if body["ok"] != false {
		t.Fatalf("expected error envelope, got %#v", body)
	}
}

func TestServer_ProjectProvidersRouteRequiresAuth(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	if err := orch.CreateProject(context.Background(), &models.Project{Name: "alpha", WorkspaceDir: t.TempDir()}); err != nil {
		t.Fatalf("create project: %v", err)
	}
	srv := NewServer("0", "secret", orch, st, nil)
	srv.SetConfig(&config.Config{Providers: []config.ProviderConfig{{
		Name:   "openai",
		APIKey: "provider-secret",
		Model:  "gpt-5",
	}}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	resp, err := http.Get(testServerURL(t, srv) + "/api/v1/projects/alpha/providers?token=secret")
	if err != nil {
		t.Fatalf("get project providers: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode project providers route response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["project"] != "alpha" || data["count"] != float64(1) {
		t.Fatalf("unexpected project providers route data: %#v", body["data"])
	}
	providers, ok := data["providers"].([]any)
	if !ok || len(providers) != 1 {
		t.Fatalf("expected one route provider, got %#v", data["providers"])
	}
	provider, ok := providers[0].(map[string]any)
	if !ok || provider["APIKey"] != "***REDACTED***" {
		t.Fatalf("unexpected route provider data: %#v", providers[0])
	}
}

func TestServer_ProjectWriteActionsReturnEnvelope(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	srv := NewServer("0", "", orch, st, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects", strings.NewReader(`{"Name":"alpha","WorkspaceDir":"/tmp/alpha"}`))
	rec := httptest.NewRecorder()
	srv.handleProjects(rec, req)
	assertProjectStatusEnvelope(t, rec, http.StatusOK, "created")

	req = httptest.NewRequest(http.MethodPut, "/api/v1/projects/alpha", strings.NewReader(`{"WorkspaceDir":"/tmp/alpha2"}`))
	rec = httptest.NewRecorder()
	srv.handleProjectDetail(rec, req)
	assertProjectStatusEnvelope(t, rec, http.StatusOK, "updated")

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/projects/alpha", nil)
	rec = httptest.NewRecorder()
	srv.handleProjectDetail(rec, req)
	assertProjectStatusEnvelope(t, rec, http.StatusOK, "deleted")
}

func assertProjectStatusEnvelope(t *testing.T, rec *httptest.ResponseRecorder, wantCode int, wantStatus string) {
	t.Helper()
	if rec.Code != wantCode {
		t.Fatalf("expected %d, got %d: %s", wantCode, rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode project status response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["status"] != wantStatus {
		t.Fatalf("expected status %q envelope, got %#v", wantStatus, body)
	}
}

func TestServer_ProjectSessionsReturnsEnvelope(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	ctx := context.Background()
	if err := orch.CreateProject(ctx, &models.Project{Name: "alpha", WorkspaceDir: t.TempDir()}); err != nil {
		t.Fatalf("create project alpha: %v", err)
	}
	now := time.Now()
	for _, sess := range []models.Session{
		{ID: "alpha-1", Name: "alpha old", ProjectName: "alpha", State: models.StateIdle, Workspace: "/tmp/a1", AgentType: "bash", CreatedBy: "user-1", CreatedAt: now.Add(-time.Minute), UpdatedAt: now.Add(-time.Minute), LastSeen: now},
		{ID: "beta-1", Name: "beta", ProjectName: "beta", State: models.StateIdle, Workspace: "/tmp/b1", AgentType: "bash", CreatedBy: "user-1", CreatedAt: now, UpdatedAt: now, LastSeen: now},
		{ID: "alpha-2", Name: "alpha new", ProjectName: "alpha", State: models.StateRunning, Workspace: "/tmp/a2", AgentType: "codex", CreatedBy: "user-2", CreatedAt: now, UpdatedAt: now, LastSeen: now},
	} {
		s := sess
		if err := st.CreateSession(ctx, &s); err != nil {
			t.Fatalf("create session %s: %v", sess.ID, err)
		}
	}

	srv := NewServer("0", "", orch, st, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/alpha/sessions", nil)
	rec := httptest.NewRecorder()
	srv.handleProjectDetail(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode project sessions response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %#v", body["data"])
	}
	if data["project"] != "alpha" || data["count"] != float64(2) {
		t.Fatalf("unexpected project session metadata: %#v", data)
	}
	sessions, ok := data["sessions"].([]any)
	if !ok || len(sessions) != 2 {
		t.Fatalf("expected 2 alpha sessions, got %#v", data["sessions"])
	}
	first, ok := sessions[0].(map[string]any)
	if !ok {
		t.Fatalf("expected first session object, got %#v", sessions[0])
	}
	second, ok := sessions[1].(map[string]any)
	if !ok {
		t.Fatalf("expected second session object, got %#v", sessions[1])
	}
	if first["ID"] != "alpha-2" || second["ID"] != "alpha-1" {
		t.Fatalf("expected only alpha sessions ordered by updated_at desc, got %#v", sessions)
	}
}

func TestServer_ProjectSessionsRouteRequiresAuth(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	ctx := context.Background()
	now := time.Now()
	if err := st.CreateSession(ctx, &models.Session{
		ID:          "alpha-route-1",
		Name:        "route",
		ProjectName: "alpha",
		State:       models.StateIdle,
		Workspace:   "/tmp/route",
		AgentType:   "bash",
		CreatedBy:   "user-1",
		CreatedAt:   now,
		UpdatedAt:   now,
		LastSeen:    now,
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	srv := NewServer("0", "secret", orch, st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	resp, err := http.Get(testServerURL(t, srv) + "/api/v1/projects/alpha/sessions?token=secret")
	if err != nil {
		t.Fatalf("get project sessions: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode project sessions route response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["project"] != "alpha" || data["count"] != float64(1) {
		t.Fatalf("unexpected project sessions route data: %#v", body["data"])
	}
}

func TestServer_ProjectSessionDetailReturnsSessionAndHistory(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	ctx := context.Background()
	now := time.Now()
	if err := st.CreateSession(ctx, &models.Session{
		ID:          "alpha-detail-1",
		Name:        "detail",
		ProjectName: "alpha",
		State:       models.StateIdle,
		Workspace:   "/tmp/detail",
		AgentType:   "bash",
		CreatedBy:   "user-1",
		CreatedAt:   now,
		UpdatedAt:   now,
		LastSeen:    now,
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	if err := st.CreateOutput(ctx, "alpha-detail-1", "first output"); err != nil {
		t.Fatalf("create first output: %v", err)
	}
	if err := st.CreateOutput(ctx, "alpha-detail-1", "second output"); err != nil {
		t.Fatalf("create second output: %v", err)
	}

	srv := NewServer("0", "", orch, st, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/alpha/sessions/alpha-detail-1?history_limit=1", nil)
	rec := httptest.NewRecorder()
	srv.handleProjectDetail(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode project session detail response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %#v", body["data"])
	}
	session, ok := data["session"].(map[string]any)
	if !ok || session["ID"] != "alpha-detail-1" || session["ProjectName"] != "alpha" {
		t.Fatalf("unexpected session data: %#v", data["session"])
	}
	history, ok := data["history"].([]any)
	if !ok || len(history) != 1 {
		t.Fatalf("expected one history item, got %#v", data["history"])
	}
	item, ok := history[0].(map[string]any)
	if !ok || item["Content"] != "second output" {
		t.Fatalf("expected latest history output, got %#v", history[0])
	}
}

func TestServer_ProjectSessionDetailRejectsWrongProject(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	ctx := context.Background()
	now := time.Now()
	if err := st.CreateSession(ctx, &models.Session{
		ID:          "beta-detail-1",
		Name:        "wrong project",
		ProjectName: "beta",
		State:       models.StateIdle,
		Workspace:   "/tmp/beta",
		AgentType:   "bash",
		CreatedBy:   "user-1",
		CreatedAt:   now,
		UpdatedAt:   now,
		LastSeen:    now,
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}

	srv := NewServer("0", "", orch, st, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/alpha/sessions/beta-detail-1", nil)
	rec := httptest.NewRecorder()
	srv.handleProjectDetail(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode wrong project response: %v", err)
	}
	if body["ok"] != false || body["error"] != "session not found in project" {
		t.Fatalf("expected project mismatch error envelope, got %#v", body)
	}
}

func TestServer_ProjectSessionDetailRouteRequiresAuth(t *testing.T) {
	st := newTestStore(t)
	defer st.Close()
	orch := newTestOrchestrator(t, st)
	ctx := context.Background()
	now := time.Now()
	if err := st.CreateSession(ctx, &models.Session{
		ID:          "alpha-route-detail-1",
		Name:        "route detail",
		ProjectName: "alpha",
		State:       models.StateIdle,
		Workspace:   "/tmp/route-detail",
		AgentType:   "bash",
		CreatedBy:   "user-1",
		CreatedAt:   now,
		UpdatedAt:   now,
		LastSeen:    now,
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	srv := NewServer("0", "secret", orch, st, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}

	resp, err := http.Get(testServerURL(t, srv) + "/api/v1/projects/alpha/sessions/alpha-route-detail-1?token=secret")
	if err != nil {
		t.Fatalf("get project session detail: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode project session detail route response: %v", err)
	}
	if body["ok"] != true {
		t.Fatalf("expected ok=true envelope, got %#v", body)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data["project"] != "alpha" {
		t.Fatalf("unexpected project session detail route data: %#v", body["data"])
	}
	session, ok := data["session"].(map[string]any)
	if !ok || session["ID"] != "alpha-route-detail-1" {
		t.Fatalf("unexpected route session data: %#v", data["session"])
	}
}
