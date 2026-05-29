// Package telegram implements a Telegram platform adapter using Bot API polling.
package telegram

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/limi/limi-connect/internal/app"
	"github.com/limi/limi-connect/internal/config"
	"github.com/limi/limi-connect/internal/heartbeat"
	"github.com/limi/limi-connect/internal/hooks"
	"github.com/limi/limi-connect/internal/metrics"
	"github.com/limi/limi-connect/internal/models"
	"github.com/limi/limi-connect/internal/orchestrator"
	"github.com/limi/limi-connect/internal/platform"
	"github.com/limi/limi-connect/pkg/recover"
	"github.com/limi/limi-connect/pkg/trace"
)

func init() {
	platform.Register("telegram", func(opts map[string]string) platform.Platform {
		return New(&config.TelegramConfig{
			Token:   opts["token"],
			Webhook: opts["telegram_webhook_url"],
			TLSCert: opts["telegram_tls_cert"],
			TLSKey:  opts["telegram_tls_key"],
		})
	})
}

// Telegram implements platform.Platform for Telegram Bot API.
type Telegram struct {
	token      string
	webhookURL string
	tlsCert    string
	tlsKey     string
	handler    *app.CommandHandler
	orch       *orchestrator.Orchestrator
	hbMon      *heartbeat.Monitor
	hooks      *hooks.Hooks
	client     *http.Client
	cancel     context.CancelFunc

	// dedup via last update offset
	offset  int64
	offMu   sync.Mutex

	sessionChatMap map[string]int64 // sessionID -> chatID
	chatMu         sync.RWMutex

	attachmentSend bool
}

// New creates a Telegram platform adapter.
func New(cfg *config.TelegramConfig) *Telegram {
	return &Telegram{
		token:          cfg.Token,
		webhookURL:     cfg.Webhook,
		tlsCert:        cfg.TLSCert,
		tlsKey:         cfg.TLSKey,
		client:         &http.Client{Timeout: 30 * time.Second},
		sessionChatMap: make(map[string]int64),
	}
}

// Name returns the platform identifier.
func (t *Telegram) Name() string { return "telegram" }

func (t *Telegram) SetCommandHandler(h *app.CommandHandler) { t.handler = h }
func (t *Telegram) SetOrchestrator(o *orchestrator.Orchestrator) {
	t.orch = o
	if o != nil {
		o.SetForwarder(t)
	}
}
func (t *Telegram) SetHeartbeatMonitor(hb *heartbeat.Monitor) { t.hbMon = hb }
func (t *Telegram) SetHooks(h *hooks.Hooks)                     { t.hooks = h }
func (t *Telegram) SetAttachmentSend(v bool)                  { t.attachmentSend = v }

func (t *Telegram) apiURL(method string) string {
	return fmt.Sprintf("https://api.telegram.org/bot%s/%s", t.token, method)
}

// Start begins polling for updates.
func (t *Telegram) Start(ctx context.Context) error {
	if t.webhookURL != "" {
		return t.startWebhook(ctx)
	}
	return t.startPolling(ctx)
}

func (t *Telegram) startPolling(ctx context.Context) error {
	ctx, t.cancel = context.WithCancel(ctx)
	recover.GoNamed("telegramPoll", func() {
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			if err := t.poll(ctx); err != nil {
				if ctx.Err() != nil {
					return
				}
				slog.Error("telegram poll error", "error", err)
				time.Sleep(5 * time.Second)
			}
		}
	})
	slog.Info("telegram polling started")
	return nil
}

func (t *Telegram) poll(ctx context.Context) error {
	t.offMu.Lock()
	offset := t.offset
	t.offMu.Unlock()

	reqBody, _ := json.Marshal(map[string]interface{}{
		"offset":  offset + 1,
		"limit":   100,
		"timeout": 30,
	})
	req, err := http.NewRequestWithContext(ctx, "POST", t.apiURL("getUpdates"), bytes.NewReader(reqBody))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := t.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var result struct {
		OK      bool `json:"ok"`
		Result  []struct {
			UpdateID int64 `json:"update_id"`
			Message  *struct {
				MessageID int64  `json:"message_id"`
				Chat      struct {
					ID int64 `json:"id"`
				} `json:"chat"`
				From struct {
					ID       int64  `json:"id"`
					Username string `json:"username"`
					IsBot    bool   `json:"is_bot"`
				} `json:"from"`
				Text string `json:"text"`
			} `json:"message"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return err
	}
	if !result.OK {
		metrics.TransportErrors.WithLabelValues("telegram").Inc()
		return fmt.Errorf("telegram api error: %s", string(body))
	}

	for _, upd := range result.Result {
		if upd.UpdateID > offset {
			offset = upd.UpdateID
		}
		if upd.Message != nil && !upd.Message.From.IsBot {
			metrics.MessagesReceived.WithLabelValues("telegram").Inc()
			t.handleMessage(upd.Message)
		}
	}

	t.offMu.Lock()
	if offset > t.offset {
		t.offset = offset
	}
	t.offMu.Unlock()
	return nil
}

func (t *Telegram) handleMessage(msg *struct {
	MessageID int64 `json:"message_id"`
	Chat      struct {
		ID int64 `json:"id"`
	} `json:"chat"`
	From struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		IsBot    bool   `json:"is_bot"`
	} `json:"from"`
	Text string `json:"text"`
}) {
	if t.handler == nil {
		return
	}
	userID := strconv.FormatInt(msg.From.ID, 10)
	text := strings.TrimSpace(msg.Text)
	chatID := msg.Chat.ID

	ctx := trace.WithID(context.Background(), trace.NewID())

	if userID != "" && t.orch != nil {
		_, _ = t.orch.EnsureUser(ctx, "telegram", userID, msg.From.Username)
	}

	if t.hooks != nil {
		t.hooks.Fire(ctx, hooks.EventMessage, map[string]string{
			"user_id": userID,
			"text":    text,
			"chat_id": strconv.FormatInt(chatID, 10),
		})
	}

	result := t.handler.ParseAndExecute(ctx, userID, text)
	metrics.CommandsExecuted.WithLabelValues("telegram").Inc()

	if result.SessionID != "" {
		t.chatMu.Lock()
		t.sessionChatMap[result.SessionID] = chatID
		t.chatMu.Unlock()
	}

	switch result.Type {
	case app.ResultText, app.ResultCard:
		_ = t.sendText(chatID, result.Content)
	case app.ResultStream:
		_ = t.sendText(chatID, "⏳ Processing...")
	case app.ResultAttach:
		_ = t.sendText(chatID, result.Content)
	}
}

func sanitize(text string) string {
	// Strip common script/object tags to prevent injection into IM clients.
	re := regexp.MustCompile(`(?i)<(script|iframe|object|embed|form)[^>]*>.*?</(script|iframe|object|embed|form)>|<(script|iframe|object|embed|form)[^/]*/?>`)
	for {
		s := re.ReplaceAllString(text, "")
		if s == text {
			break
		}
		text = s
	}
	return text
}

func (t *Telegram) sendText(chatID int64, text string) error {
	body, _ := json.Marshal(map[string]interface{}{
		"chat_id": chatID,
		"text":    sanitize(text),
	})
	resp, err := t.client.Post(t.apiURL("sendMessage"), "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		metrics.TransportErrors.WithLabelValues("telegram").Inc()
		return fmt.Errorf("sendMessage %d: %s", resp.StatusCode, string(b))
	}
	metrics.MessagesSent.WithLabelValues("telegram").Inc()
	return nil
}

func (t *Telegram) sendDocument(chatID int64, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("chat_id", strconv.FormatInt(chatID, 10))
	part, _ := w.CreateFormFile("document", path)
	_, _ = io.Copy(part, f)
	w.Close()

	resp, err := t.client.Post(t.apiURL("sendDocument"), w.FormDataContentType(), &body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

// OnOutput implements orchestrator.OutputForwarder.
func (t *Telegram) OnOutput(sessionID string, data []byte) {
	t.chatMu.RLock()
	chatID, ok := t.sessionChatMap[sessionID]
	t.chatMu.RUnlock()
	if !ok {
		return
	}
	text := string(data)
	if len(text) > 4000 {
		text = text[:4000] + "..."
	}
	_ = t.sendText(chatID, text)
}

func (t *Telegram) OnApprovalRequired(sessionID string, rec *models.ApprovalRecord) {
	t.chatMu.RLock()
	chatID, ok := t.sessionChatMap[sessionID]
	t.chatMu.RUnlock()
	if !ok {
		return
	}
	text := fmt.Sprintf("⚠️ *Approval Required*\nSession: `%s`\n%s", sessionID, rec.Content)
	_ = t.sendText(chatID, text)
}

func (t *Telegram) OnSessionStopped(sessionID string) {
	t.chatMu.RLock()
	chatID, ok := t.sessionChatMap[sessionID]
	t.chatMu.RUnlock()
	if !ok {
		return
	}
	_ = t.sendText(chatID, fmt.Sprintf("Session `%s` stopped.", sessionID))
}

func (t *Telegram) OnFileGenerated(sessionID string, filePaths []string) {
	if !t.attachmentSend {
		return
	}
	t.chatMu.RLock()
	chatID, ok := t.sessionChatMap[sessionID]
	t.chatMu.RUnlock()
	if !ok {
		return
	}
	for _, fp := range filePaths {
		if err := t.sendDocument(chatID, fp); err != nil {
			slog.Warn("telegram sendDocument failed", "path", fp, "error", err)
		}
	}
}

func (t *Telegram) startWebhook(ctx context.Context) error {
	// Use SHA-256 of token as secret webhook path
	h := sha256.Sum256([]byte(t.token))
	secretPath := "/webhook/" + hex.EncodeToString(h[:16])

	mux := http.NewServeMux()
	mux.HandleFunc(secretPath, t.handleWebhook)

	port := os.Getenv("TELEGRAM_WEBHOOK_PORT")
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	recover.GoNamed("telegramWebhook", func() {
		slog.Info("telegram webhook server starting", "addr", srv.Addr, "path", secretPath, "tls", t.tlsCert != "")
		var err error
		if t.tlsCert != "" && t.tlsKey != "" {
			err = srv.ListenAndServeTLS(t.tlsCert, t.tlsKey)
		} else {
			err = srv.ListenAndServe()
		}
		if err != nil && err != http.ErrServerClosed {
			slog.Error("telegram webhook server error", "error", err)
		}
	})

	return nil
}

func (t *Telegram) handleWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		slog.Warn("telegram webhook read body failed", "error", err)
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	var upd struct {
		UpdateID int64 `json:"update_id"`
		Message  *struct {
			MessageID int64  `json:"message_id"`
			Chat      struct {
				ID int64 `json:"id"`
			} `json:"chat"`
			From struct {
				ID       int64  `json:"id"`
				Username string `json:"username"`
				IsBot    bool   `json:"is_bot"`
			} `json:"from"`
			Text string `json:"text"`
		} `json:"message"`
	}
	if err := json.Unmarshal(body, &upd); err != nil {
		slog.Warn("telegram webhook unmarshal failed", "error", err)
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	if upd.Message != nil && !upd.Message.From.IsBot {
		metrics.MessagesReceived.WithLabelValues("telegram").Inc()
		go t.handleMessage(upd.Message) // process async to not block webhook
	}
	w.WriteHeader(http.StatusOK)
}

// Stop shuts down the poller.
func (t *Telegram) Stop() error {
	if t.cancel != nil {
		t.cancel()
	}
	return nil
}
