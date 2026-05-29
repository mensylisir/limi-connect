// Package dingtalk implements a DingTalk platform adapter for limi-connect.
// It supports Stream mode (outbound WebSocket, no public IP required)
// and classic webhook mode as fallback.
package dingtalk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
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

// DingTalk implements platform.Platform for DingTalk.
type DingTalk struct {
	appKey    string
	appSecret string
	robotCode string
	mode      string // stream | webhook
	port      string

	handler        *app.CommandHandler
	orch           *orchestrator.Orchestrator
	client         *http.Client
	server         *http.Server
	cancel         context.CancelFunc

	// token cache
	accessToken string
	tokenExpire time.Time
	tokenMu     sync.RWMutex

	// stream
	wsConn  *websocket.Conn
	wsMu    sync.Mutex
	stopCh  chan struct{}
	wsCtx   context.Context
	wsCancel context.CancelFunc

	// session -> chat mapping
	sessionConvMap map[string]string // sessionID -> conversationId
	sessionUserMap map[string]string // sessionID -> userId (for 1:1 reply)
	mapMu          sync.RWMutex

	hbMon          *heartbeat.Monitor
	hooks          *hooks.Hooks
	attachmentSend bool
}

// New creates a DingTalk platform adapter.
func New(cfg *config.DingTalkConfig, port string) *DingTalk {
	mode := "stream"
	if cfg.AppKey == "" || cfg.AppSecret == "" {
		mode = "webhook"
	}
	return &DingTalk{
		appKey:         cfg.AppKey,
		appSecret:      cfg.AppSecret,
		robotCode:      cfg.RobotCode,
		mode:           mode,
		port:           port,
		client:         &http.Client{Timeout: 30 * time.Second},
		sessionConvMap: make(map[string]string),
		sessionUserMap: make(map[string]string),
		stopCh:         make(chan struct{}),
	}
}

// Name returns the platform identifier.
func (d *DingTalk) Name() string { return "dingtalk" }

// SetCommandHandler injects the command handler.
func (d *DingTalk) SetCommandHandler(h *app.CommandHandler) { d.handler = h }

// SetOrchestrator injects the orchestrator and wires output forwarder.
func (d *DingTalk) SetOrchestrator(o *orchestrator.Orchestrator) {
	d.orch = o
	if o != nil {
		o.SetForwarder(d)
	}
}

// SetAttachmentSend enables/disables auto file sending.
func (d *DingTalk) SetAttachmentSend(v bool) { d.attachmentSend = v }

// SetHeartbeatMonitor sets the heartbeat monitor.
func (d *DingTalk) SetHeartbeatMonitor(hb *heartbeat.Monitor) { d.hbMon = hb }

// SetHooks injects lifecycle hooks.
func (d *DingTalk) SetHooks(h *hooks.Hooks) { d.hooks = h }

// Start begins receiving messages.
func (d *DingTalk) Start(ctx context.Context) error {
	ctx, d.cancel = context.WithCancel(ctx)
	switch d.mode {
	case "stream":
		d.wsCtx, d.wsCancel = context.WithCancel(ctx)
		recover.GoNamed("dingtalkStream", func() { d.streamLoop() })
	case "webhook":
		if err := d.startWebhookServer(ctx); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown dingtalk mode: %q", d.mode)
	}
	slog.Info("dingtalk transport started", "mode", d.mode)
	return nil
}

// Stop shuts the platform down.
func (d *DingTalk) Stop() error {
	if d.wsCancel != nil {
		d.wsCancel()
	}
	if d.cancel != nil {
		d.cancel()
	}
	close(d.stopCh)
	if d.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return d.server.Shutdown(ctx)
	}
	return nil
}

// -------------------- OutputForwarder --------------------

// OnOutput implements orchestrator.OutputForwarder.
func (d *DingTalk) OnOutput(sessionID string, data []byte) {
	d.mapMu.RLock()
	convID := d.sessionConvMap[sessionID]
	userID := d.sessionUserMap[sessionID]
	d.mapMu.RUnlock()
	if convID == "" {
		return
	}
	content := string(data)
	// suppress thinking blocks
	content = strings.ReplaceAll(content, "<thinking>", "")
	content = strings.ReplaceAll(content, "</thinking>", "")
	if strings.TrimSpace(content) == "" {
		return
	}
	_ = d.sendText(convID, userID, content)
}

// OnApprovalRequired implements orchestrator.OutputForwarder.
func (d *DingTalk) OnApprovalRequired(sessionID string, rec *models.ApprovalRecord) {
	d.mapMu.RLock()
	convID := d.sessionConvMap[sessionID]
	userID := d.sessionUserMap[sessionID]
	d.mapMu.RUnlock()
	if convID == "" {
		return
	}
	_ = d.sendApprovalCard(convID, userID, rec)
}

// OnSessionStopped implements orchestrator.OutputForwarder.
func (d *DingTalk) OnSessionStopped(sessionID string) {
	d.mapMu.Lock()
	delete(d.sessionConvMap, sessionID)
	delete(d.sessionUserMap, sessionID)
	d.mapMu.Unlock()
}

// OnFileGenerated implements orchestrator.OutputForwarder.
func (d *DingTalk) OnFileGenerated(sessionID string, filePaths []string) {
	if !d.attachmentSend {
		return
	}
	d.mapMu.RLock()
	convID := d.sessionConvMap[sessionID]
	userID := d.sessionUserMap[sessionID]
	d.mapMu.RUnlock()
	if convID == "" {
		return
	}
	for _, fp := range filePaths {
		data, err := os.ReadFile(fp)
		if err != nil {
			slog.Warn("dingtalk attachment read failed", "path", fp, "error", err)
			continue
		}
		name := filepath.Base(fp)
		mediaID, err := d.uploadMedia(name, data, "file")
		if err != nil {
			slog.Warn("dingtalk attachment upload failed", "path", fp, "error", err)
			continue
		}
		_ = d.sendMedia(convID, userID, mediaID, "sampleFile")
	}
}

// -------------------- Internal --------------------

func (d *DingTalk) getAccessToken() (string, error) {
	d.tokenMu.RLock()
	if d.accessToken != "" && time.Now().Before(d.tokenExpire) {
		t := d.accessToken
		d.tokenMu.RUnlock()
		return t, nil
	}
	d.tokenMu.RUnlock()

	d.tokenMu.Lock()
	defer d.tokenMu.Unlock()
	if d.accessToken != "" && time.Now().Before(d.tokenExpire) {
		return d.accessToken, nil
	}

	url := fmt.Sprintf("https://oapi.dingtalk.com/gettoken?appkey=%s&appsecret=%s", d.appKey, d.appSecret)
	resp, err := d.client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode token: %w", err)
	}
	if result.ErrCode != 0 {
		return "", fmt.Errorf("dingtalk token error: %d %s", result.ErrCode, result.ErrMsg)
	}
	d.accessToken = result.AccessToken
	d.tokenExpire = time.Now().Add(time.Duration(result.ExpiresIn-60) * time.Second)
	return d.accessToken, nil
}

func (d *DingTalk) openStreamEndpoint() (string, error) {
	token, err := d.getAccessToken()
	if err != nil {
		return "", err
	}
	payload := map[string]interface{}{
		"clientId":     d.appKey,
		"clientSecret": d.appSecret,
		"subscriptions": []map[string]string{
			{"type": "CALLBACK", "topic": "/v1.0/im/bot/messages/get"},
		},
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", "https://api.dingtalk.com/v1.0/gateway/connections/open", bytes.NewReader(body))
	req.Header.Set("x-acs-dingtalk-access-token", token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		Endpoint string `json:"endpoint"`
		Ticket   string `json:"ticket"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode stream open: %w", err)
	}
	if result.Endpoint == "" {
		return "", fmt.Errorf("no stream endpoint returned")
	}
	_ = result.Ticket // reserved for future auth on WS
	return result.Endpoint, nil
}

func (d *DingTalk) streamLoop() {
	backoff := 5 * time.Second
	for {
		select {
		case <-d.wsCtx.Done():
			return
		case <-d.stopCh:
			return
		default:
		}

		endpoint, err := d.openStreamEndpoint()
		if err != nil {
			slog.Error("dingtalk stream open failed", "error", err)
			select {
			case <-d.wsCtx.Done():
				return
			case <-time.After(backoff):
				if backoff < 60*time.Second {
					backoff *= 2
				}
				continue
			}
		}
		backoff = 5 * time.Second

		dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
		conn, _, err := dialer.Dial(endpoint, nil)
		if err != nil {
			slog.Error("dingtalk stream dial failed", "error", err)
			select {
			case <-d.wsCtx.Done():
				return
			case <-time.After(backoff):
				continue
			}
		}

		d.wsMu.Lock()
		d.wsConn = conn
		d.wsMu.Unlock()
		slog.Info("dingtalk stream connected")
		if d.hbMon != nil {
			d.hbMon.SetPlatformConnected(true)
		}

		d.readStream(conn)

		conn.Close()
		d.wsMu.Lock()
		d.wsConn = nil
		d.wsMu.Unlock()
		slog.Warn("dingtalk stream disconnected, reconnecting...")
		if d.hbMon != nil {
			d.hbMon.SetPlatformConnected(false)
		}
	}
}

func (d *DingTalk) readStream(conn *websocket.Conn) {
	for {
		select {
		case <-d.wsCtx.Done():
			return
		case <-d.stopCh:
			return
		default:
		}

		_, data, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				slog.Error("dingtalk stream read error", "error", err)
			}
			return
		}
		d.handleStreamMessage(data)
	}
}

func (d *DingTalk) handleStreamMessage(data []byte) {
	var msg struct {
		SpecVersion string `json:"specVersion"`
		Type        string `json:"type"`
		Header      struct {
			AppID     string `json:"appId"`
			MessageID string `json:"messageId"`
			Content   string `json:"content"`
		} `json:"header"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		slog.Warn("dingtalk stream unmarshal failed", "error", err)
		return
	}

	if msg.Header.MessageID != "" {
		_ = d.ackMessage(msg.Header.MessageID)
	}

	if msg.Type == "SYSTEM" {
		return
	}

	var botMsg struct {
		SenderStaffId    string `json:"senderStaffId"`
		SenderNick       string `json:"senderNick"`
		ConversationId   string `json:"conversationId"`
		ConversationType string `json:"conversationType"` // 1=single 2=group
		MsgType          string `json:"msgtype"`
		Text             struct {
			Content string `json:"content"`
		} `json:"text"`
		Markdown struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		} `json:"markdown"`
	}
	// DingTalk may send data as a JSON string; try both raw object and string.
	if err := json.Unmarshal(msg.Data, &botMsg); err != nil {
		var dataStr string
		if err := json.Unmarshal(msg.Data, &dataStr); err == nil {
			_ = json.Unmarshal([]byte(dataStr), &botMsg)
		}
	}

	if botMsg.SenderStaffId == "" {
		return
	}

	if d.hbMon != nil {
		d.hbMon.SetPlatformConnected(true)
		if msg.Header.MessageID != "" {
			d.hbMon.SetLastEvent(msg.Header.MessageID)
		}
	}

	// Ensure user exists
	ctx := trace.WithID(context.Background(), trace.NewID())
	if d.orch != nil {
		_, _ = d.orch.EnsureUser(ctx, "dingtalk", botMsg.SenderStaffId, botMsg.SenderNick)
	}

	var text string
	switch botMsg.MsgType {
	case "text":
		text = botMsg.Text.Content
	case "markdown":
		text = botMsg.Markdown.Text
	default:
		return
	}

	if d.hooks != nil {
		d.hooks.Fire(ctx, hooks.EventMessage, map[string]string{
			"user_id":         botMsg.SenderStaffId,
			"text":            text,
			"conversation_id": botMsg.ConversationId,
		})
	}

	if d.handler == nil {
		return
	}
	result := d.handler.ParseAndExecute(ctx, botMsg.SenderStaffId, text)
	if result.SessionID != "" {
		d.mapMu.Lock()
		d.sessionConvMap[result.SessionID] = botMsg.ConversationId
		d.sessionUserMap[result.SessionID] = botMsg.SenderStaffId
		d.mapMu.Unlock()
	}

	// DingTalk does not support inline stream cards like Feishu; send text replies.
	switch result.Type {
	case app.ResultText, app.ResultCard:
		_ = d.sendText(botMsg.ConversationId, botMsg.SenderStaffId, result.Content)
	case app.ResultStream:
		_ = d.sendText(botMsg.ConversationId, botMsg.SenderStaffId, "已发送，等待 Agent 输出...")
	case app.ResultAttach:
		_ = d.sendText(botMsg.ConversationId, botMsg.SenderStaffId, result.Content)
	}

	metrics.MessagesReceived.WithLabelValues("dingtalk").Inc()
	metrics.CommandsExecuted.WithLabelValues("dingtalk").Inc()
}

func (d *DingTalk) ackMessage(msgID string) error {
	d.wsMu.Lock()
	conn := d.wsConn
	d.wsMu.Unlock()
	if conn == nil {
		return nil
	}
	ack := map[string]interface{}{
		"specVersion": "1.0",
		"type":        "SYSTEM",
		"header": map[string]string{
			"content":   "ACK",
			"messageId": msgID,
		},
	}
	data, _ := json.Marshal(ack)
	return conn.WriteMessage(websocket.TextMessage, data)
}

// -------------------- Send APIs --------------------

func (d *DingTalk) sendText(conversationID, userID, content string) error {
	if d.robotCode == "" {
		return fmt.Errorf("robotCode not configured")
	}
	return d.sendRobotMsg(conversationID, userID, "sampleText", map[string]string{"content": content})
}

func (d *DingTalk) sendApprovalCard(conversationID, userID string, rec *models.ApprovalRecord) error {
	if d.robotCode == "" {
		return fmt.Errorf("robotCode not configured")
	}
	// DingTalk action card (single button)
	return d.sendRobotMsg(conversationID, userID, "sampleActionCard", map[string]interface{}{
		"title":       "需要审批",
		"markdown":    fmt.Sprintf("会话: %s\n内容: %s", rec.SessionID, rec.Content),
		"singleTitle": "查看详情",
		"singleURL":   "https://open.dingtalk.com",
	})
}

func (d *DingTalk) sendRobotMsg(conversationID, userID, msgKey string, msgParam interface{}) error {
	token, err := d.getAccessToken()
	if err != nil {
		return err
	}
	paramJSON, _ := json.Marshal(msgParam)

	var url string
	var body map[string]interface{}

	// Heuristic: conversationId starting with "c" is usually a group openConversationId.
	if strings.HasPrefix(conversationID, "c") {
		url = "https://api.dingtalk.com/v1.0/robot/groupMessages/send"
		body = map[string]interface{}{
			"robotCode":          d.robotCode,
			"openConversationId": conversationID,
			"msgKey":             msgKey,
			"msgParam":           string(paramJSON),
		}
	} else {
		url = "https://api.dingtalk.com/v1.0/robot/oToMessages/batchSend"
		body = map[string]interface{}{
			"robotCode": d.robotCode,
			"userIds":   []string{userID},
			"msgKey":    msgKey,
			"msgParam":  string(paramJSON),
		}
	}

	data, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(data))
	req.Header.Set("x-acs-dingtalk-access-token", token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	var result struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(respBody, &result)
	if result.Code != "" && result.Code != "0" {
		return fmt.Errorf("dingtalk send error: %s %s", result.Code, result.Message)
	}
	metrics.MessagesSent.WithLabelValues("dingtalk").Inc()
	return nil
}

func (d *DingTalk) uploadMedia(fileName string, data []byte, fileType string) (string, error) {
	token, err := d.getAccessToken()
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	_ = w.WriteField("fileType", fileType)
	fw, _ := w.CreateFormFile("media", fileName)
	_, _ = fw.Write(data)
	w.Close()

	req, _ := http.NewRequest("POST", "https://oapi.dingtalk.com/media/upload?access_token="+token, bytes.NewReader(b.Bytes()))
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := d.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		ErrCode   int    `json:"errcode"`
		ErrMsg    string `json:"errmsg"`
		MediaID   string `json:"media_id"`
		Type      string `json:"type"`
		CreatedAt string `json:"created_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.ErrCode != 0 {
		return "", fmt.Errorf("dingtalk upload error: %d %s", result.ErrCode, result.ErrMsg)
	}
	return result.MediaID, nil
}

func (d *DingTalk) sendMedia(conversationID, userID, mediaID, msgKey string) error {
	if d.robotCode == "" {
		return fmt.Errorf("robotCode not configured")
	}
	var param interface{}
	switch msgKey {
	case "sampleImage":
		param = map[string]string{"photoURL": "", "mediaId": mediaID}
	case "sampleFile":
		param = map[string]string{"mediaId": mediaID}
	default:
		param = map[string]string{"mediaId": mediaID}
	}
	return d.sendRobotMsg(conversationID, userID, msgKey, param)
}

// -------------------- Webhook fallback --------------------

func (d *DingTalk) startWebhookServer(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/webhook", d.handleWebhook)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	d.server = &http.Server{Addr: ":" + d.port, Handler: mux}
	recover.GoNamed("dingtalkHttpShutdown", func() {
		<-ctx.Done()
		_ = d.server.Shutdown(context.Background())
	})
	recover.GoNamed("dingtalkHttpServer", func() {
		if err := d.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("dingtalk http server error", "error", err)
		}
	})
	return nil
}

func (d *DingTalk) handleWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var payload struct {
		ConversationID string `json:"conversationId"`
		SenderStaffID  string `json:"senderStaffId"`
		SenderNick     string `json:"senderNick"`
		MsgType        string `json:"msgtype"`
		Text           struct {
			Content string `json:"content"`
		} `json:"text"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if payload.SenderStaffID == "" {
		w.WriteHeader(http.StatusOK)
		return
	}
	ctx := trace.WithID(context.Background(), trace.NewID())
	if d.orch != nil {
		_, _ = d.orch.EnsureUser(ctx, "dingtalk", payload.SenderStaffID, payload.SenderNick)
	}
	if d.handler == nil {
		w.WriteHeader(http.StatusOK)
		return
	}
	result := d.handler.ParseAndExecute(ctx, payload.SenderStaffID, payload.Text.Content)
	if result.SessionID != "" {
		d.mapMu.Lock()
		d.sessionConvMap[result.SessionID] = payload.ConversationID
		d.sessionUserMap[result.SessionID] = payload.SenderStaffID
		d.mapMu.Unlock()
	}
	// Webhook mode for DingTalk usually requires immediate response; send via API if needed.
	if result.Type == app.ResultText || result.Type == app.ResultCard {
		_ = d.sendText(payload.ConversationID, payload.SenderStaffID, result.Content)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"success":true}`))
}

func init() {
	platform.Register("dingtalk", func(opts map[string]string) platform.Platform {
		cfg := &config.DingTalkConfig{
			AppKey:    opts["dingtalk_app_key"],
			AppSecret: opts["dingtalk_app_secret"],
			RobotCode: opts["dingtalk_robot_code"],
		}
		port := opts["port"]
		if port == "" {
			port = "8080"
		}
		return New(cfg, port)
	})
}
