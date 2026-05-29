// Package slack implements a Slack platform adapter for limi-connect.
package slack

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/limi/limi-connect/internal/models"

	"github.com/limi/limi-connect/internal/app"
	"github.com/limi/limi-connect/internal/config"
	"github.com/limi/limi-connect/internal/dedup"
	"github.com/limi/limi-connect/internal/heartbeat"
	"github.com/limi/limi-connect/internal/hooks"
	"github.com/limi/limi-connect/internal/metrics"
	"github.com/limi/limi-connect/internal/orchestrator"
	"github.com/limi/limi-connect/internal/platform"
	"github.com/limi/limi-connect/pkg/recover"
	"github.com/limi/limi-connect/pkg/trace"
)

// Slack implements platform.Platform for Slack Event Subscriptions.
type Slack struct {
	botToken      string
	port          string
	signingSecret string
	handler       *app.CommandHandler
	orch          *orchestrator.Orchestrator
	hbMon         *heartbeat.Monitor
	hooks         *hooks.Hooks
	client        *http.Client
	server        *http.Server
	cancel        context.CancelFunc
	msgDedup      *dedup.Dedup

	sessionChannelMap map[string]string // sessionID -> channel
	sessionMu         sync.RWMutex
	lastOutputAt      map[string]time.Time
	lastOutputMu      sync.Mutex
}

// New creates a Slack platform adapter.
func New(cfg *config.SlackConfig, port string) *Slack {
	return &Slack{
		botToken:          cfg.BotToken,
		signingSecret:     cfg.SigningSecret,
		port:              port,
		client:            &http.Client{Timeout: 30 * time.Second},
		sessionChannelMap: make(map[string]string),
		lastOutputAt:      make(map[string]time.Time),
		msgDedup:          dedup.New(60 * time.Second),
	}
}

// Name returns the platform identifier.
func (s *Slack) Name() string { return "slack" }

// SetCommandHandler injects the command handler.
func (s *Slack) SetCommandHandler(h *app.CommandHandler) { s.handler = h }

// SetOrchestrator injects the orchestrator.
func (s *Slack) SetOrchestrator(o *orchestrator.Orchestrator) {
	s.orch = o
	if o != nil {
		o.SetForwarder(s)
	}
}

// SetHeartbeatMonitor sets the heartbeat monitor.
func (s *Slack) SetHeartbeatMonitor(hb *heartbeat.Monitor) { s.hbMon = hb }

// SetHooks injects the lifecycle-hooks dispatcher.
func (s *Slack) SetHooks(h *hooks.Hooks) { s.hooks = h }

// Start starts the HTTP webhook server.
func (s *Slack) Start(ctx context.Context) error {
	ctx, s.cancel = context.WithCancel(ctx)
	mux := http.NewServeMux()
	mux.HandleFunc("/slack/webhook", s.handleWebhook)
	mux.HandleFunc("/slack/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	s.server = &http.Server{
		Addr:         ":" + s.port,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}
	recover.GoNamed("slackShutdown", func() {
		<-ctx.Done()
		_ = s.server.Shutdown(context.Background())
	})
	recover.GoNamed("slackServer", func() {
		if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("slack server error", "error", err)
		}
	})
	return nil
}

// Stop shuts down the server.
func (s *Slack) Stop() error {
	if s.msgDedup != nil {
		s.msgDedup.Stop()
	}
	if s.cancel != nil {
		s.cancel()
	}
	if s.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.server.Shutdown(ctx)
	}
	return nil
}

func (s *Slack) channelFor(sessionID string) string {
	s.sessionMu.RLock()
	ch := s.sessionChannelMap[sessionID]
	s.sessionMu.RUnlock()
	return ch
}

// OnOutput implements orchestrator.OutputForwarder.
func (s *Slack) OnOutput(sessionID string, data []byte) {
	channel := s.channelFor(sessionID)
	if channel == "" {
		return
	}

	s.lastOutputMu.Lock()
	if last, ok := s.lastOutputAt[sessionID]; ok && time.Since(last) < time.Second {
		s.lastOutputMu.Unlock()
		return
	}
	s.lastOutputAt[sessionID] = time.Now()
	s.lastOutputMu.Unlock()

	text := string(data)
	if len(text) > 2000 {
		text = text[:2000] + "..."
	}
	if err := s.sendMessage(channel, text); err != nil {
		slog.Error("slack OnOutput failed", "error", err, "session_id", sessionID)
	}
}

// OnApprovalRequired implements orchestrator.OutputForwarder.
func (s *Slack) OnApprovalRequired(sessionID string, rec *models.ApprovalRecord) {
	channel := s.channelFor(sessionID)
	if channel == "" {
		return
	}

	text := fmt.Sprintf(":warning: *Approval Required*\nSession: `%s`\n%s", sessionID, rec.Content)
	if err := s.sendMessage(channel, text); err != nil {
		slog.Error("slack OnApprovalRequired failed", "error", err, "session_id", sessionID)
	}
}

// OnSessionStopped implements orchestrator.OutputForwarder.
func (s *Slack) OnSessionStopped(sessionID string) {
	channel := s.channelFor(sessionID)
	if channel == "" {
		return
	}
	_ = s.sendMessage(channel, fmt.Sprintf("Session `%s` stopped.", sessionID))
}

// OnFileGenerated implements orchestrator.OutputForwarder.
func (s *Slack) OnFileGenerated(sessionID string, filePaths []string) {
	channel := s.channelFor(sessionID)
	if channel == "" || len(filePaths) == 0 {
		return
	}
	for _, fp := range filePaths {
		if err := s.uploadFile(channel, fp); err != nil {
			slog.Error("slack upload file failed", "error", err, "path", fp, "session_id", sessionID)
		}
	}
}

func (s *Slack) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		slog.Error("slack webhook read body failed", "error", err)
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// Slack request signing verification
	if s.signingSecret != "" {
		timestamp := r.Header.Get("X-Slack-Request-Timestamp")
		signature := r.Header.Get("X-Slack-Signature")
		if timestamp == "" || signature == "" {
			slog.Warn("slack signature missing")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ts, err := strconv.ParseInt(timestamp, 10, 64)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if time.Since(time.Unix(ts, 0)) > 5*time.Minute {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		mac := hmac.New(sha256.New, []byte(s.signingSecret))
		mac.Write([]byte("v0:" + timestamp + ":"))
		mac.Write(body)
		expected := "v0=" + hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(expected), []byte(signature)) {
			slog.Warn("slack signature invalid")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	}

	var payload genericPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// URL verification challenge
	if payload.Type == "url_verification" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"challenge": payload.Challenge})
		return
	}

	if payload.Type != "event_callback" || payload.Event == nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Deduplicate by event_id at payload level
	if payload.EventID != "" && s.dedup(payload.EventID) {
		w.WriteHeader(http.StatusOK)
		return
	}

	ev := payload.Event
	if ev.Type != "message" || ev.SubType != "" {
		w.WriteHeader(http.StatusOK)
		return
	}

	userID := ev.User
	text := ev.Text
	channel := ev.Channel

	ctx := trace.WithID(r.Context(), trace.NewID())

	if s.hbMon != nil {
		s.hbMon.SetPlatformConnected(true)
	}

	if s.hooks != nil {
		s.hooks.Fire(ctx, hooks.EventMessage, map[string]string{
			"user_id":    userID,
			"text":       text,
			"channel_id": channel,
			"message_id": ev.TS,
		})
	}

	// Auto-create user
	if userID != "" && s.orch != nil {
		_, _ = s.orch.EnsureUser(ctx, "slack", userID, userID)
	}

	if s.handler == nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	result := s.handler.ParseAndExecute(ctx, userID, text)

	if result.SessionID != "" {
		s.sessionMu.Lock()
		s.sessionChannelMap[result.SessionID] = channel
		s.sessionMu.Unlock()
	}

	reply := result.Content
	if reply == "" && result.Type == app.ResultStream {
		reply = "已发送，等待 Agent 输出..."
	}
	if err := s.sendMessage(channel, reply); err != nil {
		slog.Error("slack send message failed", "error", err, "channel", channel)
	}

	metrics.MessagesReceived.WithLabelValues("slack").Inc()
	metrics.CommandsExecuted.WithLabelValues("slack").Inc()
	w.WriteHeader(http.StatusOK)
}

func (s *Slack) uploadFile(channel, filePath string) error {
	if s.botToken == "" || channel == "" {
		return fmt.Errorf("missing bot_token or channel")
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("channels", channel)
	_ = w.WriteField("initial_comment", filepath.Base(filePath))
	fw, err := w.CreateFormFile("file", filepath.Base(filePath))
	if err != nil {
		return err
	}
	_, _ = io.Copy(fw, f)
	_ = w.Close()

	req, _ := http.NewRequest("POST", "https://slack.com/api/files.upload", &body)
	req.Header.Set("Authorization", "Bearer "+s.botToken)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var result struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(b, &result)
	if !result.OK {
		return fmt.Errorf("slack upload error: %s", result.Error)
	}
	return nil
}

func (s *Slack) sendMessage(channel, text string) error {
	if s.botToken == "" || channel == "" {
		return fmt.Errorf("missing bot_token or channel")
	}
	payload := map[string]interface{}{
		"channel": channel,
		"text":    text,
	}
	data, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", "https://slack.com/api/chat.postMessage", bytes.NewReader(data))
	req.Header.Set("Authorization", "Bearer "+s.botToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var result struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &result)
	if !result.OK {
		return fmt.Errorf("slack api error: %s", result.Error)
	}
	metrics.MessagesSent.WithLabelValues("slack").Inc()
	return nil
}

func (s *Slack) dedup(id string) bool {
	return s.msgDedup.IsDuplicate(id)
}

type genericPayload struct {
	Type      string     `json:"type"`
	Token     string     `json:"token"`
	Challenge string     `json:"challenge"`
	EventID   string     `json:"event_id"`
	Event     *slackEvent `json:"event"`
}

type slackEvent struct {
	Type    string `json:"type"`
	User    string `json:"user"`
	Text    string `json:"text"`
	Channel string `json:"channel"`
	TS      string `json:"ts"`
	SubType string `json:"subtype"`
}

func init() {
	platform.Register("slack", func(opts map[string]string) platform.Platform {
		cfg := &config.SlackConfig{
			BotToken:      opts["bot_token"],
			SigningSecret: opts["signing_secret"],
		}
		port := opts["port"]
		if port == "" {
			port = "8080"
		}
		return New(cfg, port)
	})
}
