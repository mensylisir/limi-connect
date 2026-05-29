// Package discord implements a Discord platform adapter using Gateway WebSocket.
package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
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

// Discord implements platform.Platform for Discord.
type Discord struct {
	token     string
	wsConn    *websocket.Conn
	handler   *app.CommandHandler
	orch      *orchestrator.Orchestrator
	hbMon     *heartbeat.Monitor
	hooks     *hooks.Hooks
	client    *http.Client
	cancel    context.CancelFunc
	msgDedup  *dedupCtx
	lastSeq   int64

	sessionChanMap map[string]string // sessionID -> channelID
	mapMu          sync.RWMutex
}

// dedupCtx is a simple in-memory dedup for Discord message IDs.
type dedupCtx struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func newDedup() *dedupCtx {
	d := &dedupCtx{seen: make(map[string]time.Time)}
	go d.cleanup()
	return d
}

func (d *dedupCtx) cleanup() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		d.mu.Lock()
		now := time.Now()
		for id, t := range d.seen {
			if now.Sub(t) > 5*time.Minute {
				delete(d.seen, id)
			}
		}
		d.mu.Unlock()
	}
}

func (d *dedupCtx) check(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.seen[id]; ok {
		return true
	}
	d.seen[id] = time.Now()
	return false
}

// New creates a Discord platform adapter.
func New(_ *config.Config, token string) *Discord {
	return &Discord{
		token:          token,
		client:         &http.Client{Timeout: 30 * time.Second},
		sessionChanMap: make(map[string]string),
		msgDedup:       newDedup(),
	}
}

func (d *Discord) Name() string { return "discord" }

func (d *Discord) SetCommandHandler(h *app.CommandHandler) { d.handler = h }
func (d *Discord) SetOrchestrator(o *orchestrator.Orchestrator) { d.orch = o }
func (d *Discord) SetHeartbeatMonitor(hb *heartbeat.Monitor) { d.hbMon = hb }
func (d *Discord) SetHooks(h *hooks.Hooks) { d.hooks = h }

func (d *Discord) Start(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	d.cancel = cancel

	gatewayURL, err := d.getGatewayURL()
	if err != nil {
		return fmt.Errorf("get gateway url: %w", err)
	}

	ws, _, err := websocket.DefaultDialer.Dial(gatewayURL+"?v=10&encoding=json", nil)
	if err != nil {
		return fmt.Errorf("dial gateway: %w", err)
	}
	d.wsConn = ws

	recover.GoNamed("discordRead", func() { d.readLoop(ctx) })
	return nil
}

func (d *Discord) Stop() error {
	if d.cancel != nil {
		d.cancel()
	}
	if d.wsConn != nil {
		_ = d.wsConn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		_ = d.wsConn.Close()
	}
	return nil
}

func (d *Discord) getGatewayURL() (string, error) {
	req, _ := http.NewRequest("GET", "https://discord.com/api/v10/gateway/bot", nil)
	req.Header.Set("Authorization", "Bot "+d.token)
	resp, err := d.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var result struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.URL == "" {
		return "wss://gateway.discord.gg", nil
	}
	return result.URL, nil
}

func (d *Discord) readLoop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		_, data, err := d.wsConn.ReadMessage()
		if err != nil {
			slog.Warn("discord read error", "error", err)
			return
		}

		var payload struct {
			Op int             `json:"op"`
			D  json.RawMessage `json:"d"`
			S  int64           `json:"s"`
			T  string          `json:"t"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			continue
		}
		if payload.S > 0 {
			d.lastSeq = payload.S
		}

		switch payload.Op {
		case 10: // Hello
			d.identify()
			go d.heartbeatLoop(ctx)
		case 11: // Heartbeat ACK
		case 0: // Dispatch
			if payload.T == "MESSAGE_CREATE" {
				d.handleMessage(payload.D)
			}
		}
	}
}

func (d *Discord) identify() {
	msg := map[string]interface{}{
		"op": 2,
		"d": map[string]interface{}{
			"token":   d.token,
			"intents": 512, // GUILD_MESSAGES only
			"properties": map[string]string{
				"os":      "linux",
				"browser": "limi-connect",
				"device":  "limi-connect",
			},
		},
	}
	_ = d.wsConn.WriteJSON(msg)
}

func (d *Discord) heartbeatLoop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			msg := map[string]interface{}{"op": 1, "d": d.lastSeq}
			_ = d.wsConn.WriteJSON(msg)
		}
	}
}

func (d *Discord) handleMessage(data []byte) {
	var msg struct {
		ID        string `json:"id"`
		ChannelID string `json:"channel_id"`
		Content   string `json:"content"`
		Author    struct {
			ID       string `json:"id"`
			Username string `json:"username"`
			Bot      bool   `json:"bot"`
		} `json:"author"`
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		return
	}
	if msg.Author.Bot {
		return
	}
	if d.msgDedup.check(msg.ID) {
		return
	}

	userID := msg.Author.ID
	text := strings.TrimSpace(msg.Content)
	if text == "" {
		return
	}

	if d.hbMon != nil {
		d.hbMon.SetPlatformConnected(true)
	}

	ctx := trace.WithID(context.Background(), trace.NewID())

	if userID != "" && d.orch != nil {
		_, _ = d.orch.EnsureUser(ctx, "discord", userID, msg.Author.Username)
	}

	if d.hooks != nil {
		d.hooks.Fire(ctx, hooks.EventMessage, map[string]string{
			"user_id":    userID,
			"text":       text,
			"channel_id": msg.ChannelID,
			"message_id": msg.ID,
		})
	}

	if d.handler == nil {
		return
	}
	result := d.handler.ParseAndExecute(ctx, userID, text)
	metrics.CommandsExecuted.WithLabelValues("discord").Inc()

	if result.SessionID != "" {
		d.mapMu.Lock()
		d.sessionChanMap[result.SessionID] = msg.ChannelID
		d.mapMu.Unlock()
	}

	switch result.Type {
	case app.ResultText, app.ResultCard:
		_ = d.sendMessage(msg.ChannelID, result.Content)
	case app.ResultStream:
		_ = d.sendMessage(msg.ChannelID, "Processing...")
	case app.ResultAttach:
		_ = d.sendMessage(msg.ChannelID, result.Content)
	}

	metrics.MessagesReceived.WithLabelValues("discord").Inc()
}

func (d *Discord) sendMessage(channelID, text string) error {
	if len(text) > 2000 {
		text = text[:2000]
	}
	url := fmt.Sprintf("https://discord.com/api/v10/channels/%s/messages", channelID)
	payload := map[string]string{"content": text}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bot "+d.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("discord api %d: %s", resp.StatusCode, string(b))
	}
	return nil
}

func (d *Discord) channelFor(sessionID string) string {
	d.mapMu.RLock()
	defer d.mapMu.RUnlock()
	return d.sessionChanMap[sessionID]
}

// OnOutput implements orchestrator.OutputForwarder.
func (d *Discord) OnOutput(sessionID string, data []byte) {
	channelID := d.channelFor(sessionID)
	if channelID == "" {
		return
	}
	text := string(data)
	if len(text) > 2000 {
		text = text[:2000]
	}
	if err := d.sendMessage(channelID, text); err != nil {
		slog.Error("discord OnOutput failed", "error", err, "session_id", sessionID)
	}
}

// OnApprovalRequired implements orchestrator.OutputForwarder.
func (d *Discord) OnApprovalRequired(sessionID string, rec *models.ApprovalRecord) {
	channelID := d.channelFor(sessionID)
	if channelID == "" {
		return
	}
	text := fmt.Sprintf("Approval Required\nSession: `%s`\n%s", sessionID, rec.Content)
	_ = d.sendMessage(channelID, text)
}

// OnSessionStopped implements orchestrator.OutputForwarder.
func (d *Discord) OnSessionStopped(sessionID string) {
	channelID := d.channelFor(sessionID)
	if channelID == "" {
		return
	}
	_ = d.sendMessage(channelID, fmt.Sprintf("Session `%s` stopped.", sessionID))
}

// OnFileGenerated implements orchestrator.OutputForwarder.
func (d *Discord) OnFileGenerated(sessionID string, filePaths []string) {}

func init() {
	platform.Register("discord", func(opts map[string]string) platform.Platform {
		token := opts["token"]
		if token == "" {
			token = opts["discord_token"]
		}
		return New(nil, token)
	})
}
