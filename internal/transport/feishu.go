package transport

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"expvar"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/limi/limi-connect/internal/app"
	"github.com/limi/limi-connect/internal/config"
	"github.com/limi/limi-connect/internal/dedup"
	"github.com/limi/limi-connect/internal/heartbeat"
	"github.com/limi/limi-connect/internal/hooks"
	"github.com/limi/limi-connect/internal/metrics"
	"github.com/limi/limi-connect/internal/models"
	"github.com/limi/limi-connect/internal/orchestrator"
	"github.com/limi/limi-connect/internal/platform"
	"github.com/limi/limi-connect/internal/ratelimit"
	"github.com/limi/limi-connect/pkg/recover"
	"github.com/limi/limi-connect/pkg/trace"
)

var (
	thinkingRe = regexp.MustCompile(`(?s)<thinking>.*?</thinking>`)
	mentionRe  = regexp.MustCompile(`\@_user_[a-zA-Z0-9_-]+`)
)

// Transport 飞书传输层 飞书传输层
type Transport struct {
	cfg     *config.FeishuConfig
	port    string
	handler *app.CommandHandler
	orch    *orchestrator.Orchestrator

	client      *http.Client
	accessToken string
	tokenExpire time.Time
	tokenMu     sync.RWMutex

	// 流输出缓冲和 Throttling
	streamBuffers map[string]*streamBuffer
	streamMu      sync.RWMutex

	// sessionID -> chatID 映射，用于审批卡片推送到正确的群聊
	sessionChatMap map[string]string
	chatMu         sync.RWMutex

	approvalMsgMap map[string]string
	approvalMsgMu  sync.RWMutex

	hbMon          *heartbeat.Monitor
	server         *http.Server
	cancel         context.CancelFunc
	hooks          *hooks.Hooks
	wsCtx          context.Context
	wsCancel       context.CancelFunc
	attachmentSend bool
	msgDedup       *dedup.Dedup
	outLimiter     *ratelimit.Limiter
}

type streamBuffer struct {
	content   bytes.Buffer
	lastSend  time.Time
	mu        sync.Mutex
	sessionID string
	chatID    string
	msgID     string
	active    bool
}

// New 创建飞书传输层
func New(cfg *config.FeishuConfig, port string, handler *app.CommandHandler, orch *orchestrator.Orchestrator) *Transport {
	t := &Transport{
		cfg:            cfg,
		port:           port,
		handler:        handler,
		orch:           orch,
		client:         &http.Client{Timeout: 30 * time.Second},
		streamBuffers:  make(map[string]*streamBuffer),
		sessionChatMap: make(map[string]string),
		approvalMsgMap: make(map[string]string),
		msgDedup:       dedup.New(60 * time.Second),
		outLimiter:     ratelimit.New(10, 15), // outgoing: 10 rps, burst 15
	}
	if orch != nil {
		orch.SetForwarder(t)
	}
	return t
}

// SetHeartbeatMonitor 设置心跳监控器，用于状态持久化
func (t *Transport) SetHeartbeatMonitor(hb *heartbeat.Monitor) {
	t.hbMon = hb
}

// OnOutput 实现 orchestrator.OutputForwarder
func (t *Transport) OnOutput(sessionID string, data []byte) {
	t.AppendStreamContent(sessionID, data)
}

// OnApprovalRequired 实现 orchestrator.OutputForwarder
func (t *Transport) OnApprovalRequired(sessionID string, rec *models.ApprovalRecord) {
	// 发送交互式审批卡片到对应的群聊
	t.chatMu.RLock()
	chatID, ok := t.sessionChatMap[sessionID]
	t.chatMu.RUnlock()
	if !ok {
		chatID = rec.RequestedBy
	}
	msgID, err := t.sendApprovalCardInteractive(chatID, sessionID, rec.ID, rec.Content)
	if err == nil && msgID != "" {
		t.approvalMsgMu.Lock()
		t.approvalMsgMap[rec.ID] = msgID
		t.approvalMsgMu.Unlock()
	}
}

// OnSessionStopped 实现 orchestrator.OutputForwarder
func (t *Transport) OnSessionStopped(sessionID string) {
	t.chatMu.Lock()
	delete(t.sessionChatMap, sessionID)
	t.chatMu.Unlock()

	t.streamMu.Lock()
	if buf, ok := t.streamBuffers[sessionID]; ok {
		buf.mu.Lock()
		buf.active = false
		buf.mu.Unlock()
		delete(t.streamBuffers, sessionID)
	}
	t.streamMu.Unlock()
}

// SetAttachmentSend enables or disables auto file sending.
func (t *Transport) SetAttachmentSend(v bool) {
	t.attachmentSend = v
}

// OnFileGenerated implements orchestrator.OutputForwarder.
// Automatically sends newly generated files back to the chat.
func (t *Transport) OnFileGenerated(sessionID string, filePaths []string) {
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
		data, err := os.ReadFile(fp)
		if err != nil {
			slog.Warn("auto-attachment read failed", "path", fp, "error", err)
			continue
		}
		name := filepath.Base(fp)
		if isImageFile(name) {
			if err := t.SendImage(chatID, data); err != nil {
				slog.Warn("auto-attachment image send failed", "path", fp, "error", err)
			} else {
				slog.Info("auto-attachment sent image", "path", fp)
			}
		} else {
			if err := t.SendFile(chatID, name, data); err != nil {
				slog.Warn("auto-attachment file send failed", "path", fp, "error", err)
			} else {
				slog.Info("auto-attachment sent file", "path", fp)
			}
		}
	}
}

func isImageFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	}
	return false
}

// Name returns the platform identifier.
func (t *Transport) Name() string { return "feishu" }

// Start 根据 feishu.mode 启动连接：
//   websocket — 纯 WSClient（无需公网 IP，cc-connect 默认）
//   webhook   — 纯 HTTP webhook server
//   auto      — 优先 WSClient，否则 HTTP
func (t *Transport) Start(ctx context.Context) error {
	ctx, t.cancel = context.WithCancel(ctx)
	mode := t.cfg.Mode
	if mode == "" {
		mode = "websocket" // default: no public IP required
	}

	switch mode {
	case "webhook":
		if err := t.startHTTPServer(ctx); err != nil {
			return err
		}
	case "websocket":
		t.wsCtx, t.wsCancel = context.WithCancel(ctx)
		c := NewWSClient(t.cfg.AppID, t.cfg.AppSecret, t.cfg.WSURL, t.handleWSMessage, func(err error) {
			slog.Error("websocket error", "error", err)
		})
		recover.GoNamed("wsClient", func() { _ = c.Start(t.wsCtx) })
	case "auto":
		if t.cfg.AppID != "" && t.cfg.AppSecret != "" {
			t.wsCtx, t.wsCancel = context.WithCancel(ctx)
			c := NewWSClient(t.cfg.AppID, t.cfg.AppSecret, t.cfg.WSURL, t.handleWSMessage, func(err error) {
				slog.Error("websocket error", "error", err)
			})
			recover.GoNamed("wsClient", func() { _ = c.Start(t.wsCtx) })
		} else {
			if err := t.startHTTPServer(ctx); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unknown feishu mode: %q", mode)
	}

	slog.Info("feishu transport started", "mode", mode)
	return nil
}

// Stop shuts down the HTTP server and cancels background goroutines.
func (t *Transport) Stop() error {
	if t.msgDedup != nil {
		t.msgDedup.Stop()
	}
	if t.wsCancel != nil {
		t.wsCancel()
	}
	if t.cancel != nil {
		t.cancel()
	}
	if t.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return t.server.Shutdown(ctx)
	}
	return nil
}

// SetCommandHandler injects the command handler after factory creation.
func (t *Transport) SetCommandHandler(h *app.CommandHandler) { t.handler = h }

// SetHooks injects the lifecycle-hooks dispatcher.
func (t *Transport) SetHooks(h *hooks.Hooks) { t.hooks = h }

// SetOrchestrator injects the orchestrator and wires the output forwarder.
func (t *Transport) SetOrchestrator(o *orchestrator.Orchestrator) {
	t.orch = o
	if o != nil {
		o.SetForwarder(t)
	}
}

// throttleOutgoing blocks briefly if the outgoing rate limit is exceeded.
func (t *Transport) throttleOutgoing() {
	if t.outLimiter == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := t.outLimiter.Wait(ctx, "feishu"); err != nil {
		slog.Warn("outgoing rate limit exceeded, proceeding anyway", "error", err)
	}
}

// 启动 HTTP 回调服务器（接收飞书事件）
func (t *Transport) startHTTPServer(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/webhook", t.handleWebhook)
	mux.HandleFunc("/approval/callback", t.handleApprovalCallback)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("/metrics", expvar.Handler())

	t.server = &http.Server{Addr: ":" + t.port, Handler: mux}
	recover.GoNamed("httpShutdown", func() {
		<-ctx.Done()
		_ = t.server.Shutdown(context.Background())
	})

	recover.GoNamed("httpServer", func() {
		if err := t.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
		}
	})

	return nil
}

// handleWSMessage 处理 WebSocket 收到的原始消息
func (t *Transport) handleWSMessage(data []byte) {
	var event FeishuEvent
	if err := json.Unmarshal(data, &event); err != nil {
		slog.Error("ws message unmarshal failed", "error", err)
		return
	}
	t.processEvent(&event)
}

func (t *Transport) processEvent(event *FeishuEvent) {
	// 处理卡片按钮事件（飞书 WebSocket 统一推送）
	if event.Header.EventType == "card.action.trigger" || event.Header.EventType == "interactive" {
		t.processCardAction(event)
		return
	}

	if event.Event.Message == nil {
		return
	}

	msg := event.Event.Message

	// 更新平台连接活跃状态
	if t.hbMon != nil {
		t.hbMon.SetPlatformConnected(true)
		if msg.MessageID != "" {
			t.hbMon.SetLastEvent(msg.MessageID)
		}
	}

	userID := event.Event.Sender.SenderID.UserID
	if userID == "" && msg.Sender.SenderID.UserID != "" {
		userID = msg.Sender.SenderID.UserID
	}

	traceID := trace.NewID()
	ctx := trace.WithID(context.Background(), traceID)

	// Auto-create user record on first interaction
	if userID != "" && t.orch != nil {
		_, _ = t.orch.EnsureUser(ctx, "feishu", userID, userID)
	}

	text := extractText(msg.Content)

	if t.hooks != nil {
		t.hooks.Fire(ctx, hooks.EventMessage, map[string]string{
			"user_id":    userID,
			"text":       text,
			"chat_id":    msg.ChatID,
			"message_id": msg.MessageID,
		})
	}

	// 先发送即时回复，避免用户感知延迟
	instantMsgID, _ := t.sendReply(msg.ChatID, msg.MessageID, "⏳ 处理中...")

	result := t.handler.ParseAndExecute(ctx, userID, text)

	if result.SessionID != "" {
		t.chatMu.Lock()
		t.sessionChatMap[result.SessionID] = msg.ChatID
		t.chatMu.Unlock()
	}

	switch result.Type {
	case app.ResultText, app.ResultCard:
		if _, err := t.sendReply(msg.ChatID, msg.MessageID, result.Content); err != nil {
			slog.Error("send reply failed", "error", err, "chat_id", msg.ChatID)
		}
	case app.ResultStream:
		recover.GoNamed("streamUpdate", func() { t.startStreamUpdate(result.SessionID, msg.ChatID, instantMsgID) })
	case app.ResultAttach:
		attachMsgID, err := t.sendReply(msg.ChatID, msg.MessageID, result.Content)
		if err != nil {
			slog.Error("send attach reply failed", "error", err, "chat_id", msg.ChatID)
		}
		recover.GoNamed("streamUpdateAttach", func() { t.startStreamUpdate(result.SessionID, msg.ChatID, attachMsgID) })
	}

	metrics.MessagesReceived.WithLabelValues("feishu").Inc()
	metrics.CommandsExecuted.WithLabelValues("feishu").Inc()
}

func (t *Transport) processCardAction(event *FeishuEvent) {
	if t.orch == nil {
		return
	}
	vals := event.Event.Action.Value
	if vals.Decision == "" || vals.SessionID == "" || vals.ApprovalID == "" {
		slog.Warn("card action missing required fields", "value", vals)
		return
	}
	ctx := context.Background()
	userID := event.Event.Operator.UserID
	if userID == "" {
		userID = event.Event.Sender.SenderID.UserID
	}
	if err := t.orch.ResolveApproval(ctx, vals.SessionID, vals.ApprovalID, vals.Decision, userID, vals.Reason); err != nil {
		slog.Error("resolve approval failed", "error", err)
		return
	}
	slog.Info("approval resolved via card action", "session_id", vals.SessionID, "decision", vals.Decision, "user", userID)

	t.approvalMsgMu.RLock()
	msgID := t.approvalMsgMap[vals.ApprovalID]
	t.approvalMsgMu.RUnlock()
	if msgID != "" {
		reason := vals.Reason
		if vals.Decision == "approved" {
			reason = ""
		}
		_ = t.updateApprovalCard(msgID, vals.Decision, reason)
	}
}

// handleWebhook 处理飞书 HTTP 回调（内容与 WebSocket 共用 processEvent 逻辑）
func (t *Transport) handleWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20)) // 限制 1MB
	if err != nil {
		slog.Error("webhook read body failed", "error", err)
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	var raw FeishuEvent
	if err := json.Unmarshal(body, &raw); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// Decrypt encrypted events using encrypt_key
	if raw.Encrypt != "" && t.cfg.EncryptKey != "" {
		plaintext, err := feishuDecrypt(t.cfg.EncryptKey, raw.Encrypt)
		if err != nil {
			slog.Warn("feishu decrypt failed", "error", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		body = plaintext
		if err := json.Unmarshal(body, &raw); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
	}

	event := raw

	// URL verification challenge
	if event.Challenge != "" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"challenge": event.Challenge})
		return
	}

	if event.Header.EventID != "" && t.msgDedup.IsDuplicate(event.Header.EventID) {
		slog.Debug("webhook dedup: duplicate event ignored", "event_id", event.Header.EventID)
		w.WriteHeader(http.StatusOK)
		return
	}

	t.processEvent(&event)
	w.WriteHeader(http.StatusOK)
}

// handleApprovalCallback 处理审批按钮回调（支持 GET query params 和 POST JSON）
func (t *Transport) handleApprovalCallback(w http.ResponseWriter, r *http.Request) {
	var cb ApprovalCallback

	switch r.Method {
	case http.MethodGet:
		cb.SessionID = r.URL.Query().Get("session_id")
		cb.ApprovalID = r.URL.Query().Get("approval_id")
		cb.Decision = r.URL.Query().Get("decision")
		cb.UserID = r.URL.Query().Get("user_id")
	case http.MethodPost:
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			slog.Error("approval callback read body failed", "error", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := json.Unmarshal(body, &cb); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if cb.SessionID == "" || cb.ApprovalID == "" || cb.Decision == "" {
		http.Error(w, "missing params", http.StatusBadRequest)
		return
	}

	if t.orch != nil {
		ctx := context.Background()
		if err := t.orch.ResolveApproval(ctx, cb.SessionID, cb.ApprovalID, cb.Decision, cb.UserID, cb.Reason); err != nil {
			slog.Error("resolve approval failed", "error", err)
			http.Error(w, fmt.Sprintf(`{"error":"%v"}`, err), http.StatusInternalServerError)
			return
		}
	}

	t.approvalMsgMu.RLock()
	msgID := t.approvalMsgMap[cb.ApprovalID]
	t.approvalMsgMu.RUnlock()
	if msgID != "" {
		reason := cb.Reason
		if cb.Decision == "approved" {
			reason = ""
		}
		_ = t.updateApprovalCard(msgID, cb.Decision, reason)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "decision": cb.Decision})
}

// sendReply 发送回复消息，引用原消息，返回新消息 ID
func (t *Transport) sendReply(chatID, parentMsgID, content string) (string, error) {
	t.throttleOutgoing()
	token, err := t.getAccessToken()
	if err != nil {
		return "", err
	}

	payload := map[string]interface{}{
		"receive_id": chatID,
		"content":    buildTextContent(content),
		"msg_type":   "text",
	}
	if parentMsgID != "" {
		payload["root_id"] = parentMsgID
	}

	data, _ := json.Marshal(payload)
	url := "https://open.feishu.cn/open-apis/im/v1/messages"
	resp, err := withRetry(func() (*http.Response, error) {
		req, _ := http.NewRequest("POST", url, bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		q := req.URL.Query()
		q.Add("receive_id_type", "chat_id")
		req.URL.RawQuery = q.Encode()
		return t.client.Do(req)
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		metrics.TransportErrors.WithLabelValues("feishu").Inc()
		return "", fmt.Errorf("read reply response: %w", err)
	}
	var result struct {
		Code int `json:"code"`
		Data struct {
			MessageID string `json:"message_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		metrics.TransportErrors.WithLabelValues("feishu").Inc()
		return "", fmt.Errorf("unmarshal reply response: %w", err)
	}
	if result.Code != 0 {
		metrics.TransportErrors.WithLabelValues("feishu").Inc()
		return "", fmt.Errorf("feishu api error: code=%d body=%s", result.Code, string(body))
	}
	metrics.MessagesSent.WithLabelValues("feishu").Inc()
	return result.Data.MessageID, nil
}

// sendApprovalCard 发送审批卡片到对应群聊
func (t *Transport) sendApprovalCard(sessionID string, rec *models.ApprovalRecord) error {
	t.throttleOutgoing()
	token, err := t.getAccessToken()
	if err != nil {
		return err
	}

	t.chatMu.RLock()
	chatID, ok := t.sessionChatMap[sessionID]
	t.chatMu.RUnlock()
	if !ok {
		chatID = rec.RequestedBy
	}

	content := fmt.Sprintf(
		"**需要审批**\n\n会话: `%s`\n内容: `%s`\n\n[允许](%s/approval/callback?session_id=%s&approval_id=%s&decision=approved) | [拒绝](%s/approval/callback?session_id=%s&approval_id=%s&decision=rejected)",
		sessionID, rec.Content,
		t.cfg.WebhookURL, sessionID, rec.ID,
		t.cfg.WebhookURL, sessionID, rec.ID,
	)

	payload := map[string]interface{}{
		"receive_id": chatID,
		"content":    buildTextContent(content),
		"msg_type":   "text",
	}

	data, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", "https://open.feishu.cn/open-apis/im/v1/messages", bytes.NewReader(data))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	q := req.URL.Query()
	q.Add("receive_id_type", "chat_id")
	req.URL.RawQuery = q.Encode()

	resp, err := t.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read approval card response: %w", err)
	}
	var result struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("unmarshal approval card response: %w", err)
	}
	if result.Code != 0 {
		return fmt.Errorf("send approval card failed: code=%d", result.Code)
	}
	return nil
}

// startStreamUpdate 启动流式更新，带 Throttling
func (t *Transport) startStreamUpdate(sessionID, chatID, msgID string) {
	buf := &streamBuffer{
		sessionID: sessionID,
		chatID:    chatID,
		msgID:     msgID,
		lastSend:  time.Now(),
		active:    true,
	}
	t.streamMu.Lock()
	t.streamBuffers[sessionID] = buf
	t.streamMu.Unlock()

	defer func() {
		buf.mu.Lock()
		buf.active = false
		buf.mu.Unlock()
		t.streamMu.Lock()
		delete(t.streamBuffers, sessionID)
		t.streamMu.Unlock()
	}()

	// 500ms Throttling 循环
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		buf.mu.Lock()
		if !buf.active {
			buf.mu.Unlock()
			return
		}
		if buf.content.Len() > 0 && time.Since(buf.lastSend) >= 500*time.Millisecond {
			content := buf.content.String()
			// 限制长度避免卡片过大（按 rune 截断，防止 UTF-8 切分）
			const maxStreamBytes = 3800 // 留余量给 markdown 包装
			runes := []rune(content)
			if len(runes) > maxStreamBytes {
				content = string(runes[len(runes)-maxStreamBytes:])
				buf.content.Reset()
				buf.content.WriteString(content)
			}
			buf.content.Reset()
			buf.lastSend = time.Now()
			buf.mu.Unlock()

			// 折叠 thinking 标签输出，避免长思考块刷屏
			content = thinkingRe.ReplaceAllString(content, "")
			_ = t.updateCard(chatID, msgID, "```\n"+content+"\n```")
		} else {
			buf.mu.Unlock()
		}

		// 检查会话是否已停止
		if t.orch != nil {
			state, err := t.orch.GetSessionState(sessionID)
			if err != nil || state == models.StateStopped || state == models.StateInterrupted {
				return
			}
		}
	}
}

func (t *Transport) updateCard(chatID, msgID, content string) error {
	t.throttleOutgoing()
	token, err := t.getAccessToken()
	if err != nil {
		return err
	}

	payload := map[string]interface{}{
		"content": map[string]interface{}{
			"config": map[string]bool{"wide_screen_mode": true},
			"elements": []map[string]interface{}{
				{
					"tag":     "div",
					"text":    map[string]interface{}{"tag": "plain_text", "content": content},
					"preview": true,
				},
			},
		},
	}

	data, _ := json.Marshal(payload)
	url := fmt.Sprintf("https://open.feishu.cn/open-apis/im/v1/messages/%s", msgID)
	resp, err := withRetry(func() (*http.Response, error) {
		req, _ := http.NewRequest("PATCH", url, bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		return t.client.Do(req)
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read update card response: %w", err)
	}
	var result struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("unmarshal update card response: %w", err)
	}
	if result.Code != 0 {
		return fmt.Errorf("update card failed: code=%d", result.Code)
	}
	return nil
}

// AppendStreamContent 追加流输出内容
func (t *Transport) AppendStreamContent(sessionID string, data []byte) {
	// NO_REPLY 抑制：agent 输出此标记时不发送任何消息到 IM
	if strings.TrimSpace(string(data)) == "NO_REPLY" {
		return
	}

	t.streamMu.RLock()
	buf, ok := t.streamBuffers[sessionID]
	t.streamMu.RUnlock()
	if !ok {
		return
	}

	buf.mu.Lock()
	if buf.active {
		buf.content.Write(data)
	}
	buf.mu.Unlock()
}

// getAccessToken 获取飞书 access token
// withRetry wraps a closure that performs an HTTP request with exponential backoff.
func withRetry(fn func() (*http.Response, error)) (*http.Response, error) {
	var resp *http.Response
	var err error
	backoff := 500 * time.Millisecond
	for i := 0; i < 3; i++ {
		resp, err = fn()
		if err == nil {
			if resp.StatusCode < 500 {
				return resp, nil
			}
			_ = resp.Body.Close()
		}
		if i < 2 {
			time.Sleep(backoff)
			backoff *= 2
		}
	}
	return resp, err
}

func (t *Transport) getAccessToken() (string, error) {
	t.tokenMu.RLock()
	if t.accessToken != "" && time.Now().Before(t.tokenExpire) {
		token := t.accessToken
		t.tokenMu.RUnlock()
		return token, nil
	}
	t.tokenMu.RUnlock()

	t.tokenMu.Lock()
	defer t.tokenMu.Unlock()

	if t.accessToken != "" && time.Now().Before(t.tokenExpire) {
		return t.accessToken, nil
	}

	payload := map[string]string{
		"app_id":     t.cfg.AppID,
		"app_secret": t.cfg.AppSecret,
	}
	data, _ := json.Marshal(payload)
	url := "https://open.feishu.cn/open-apis/auth/v3/tenant_access_token/internal"
	resp, err := withRetry(func() (*http.Response, error) {
		req, _ := http.NewRequest("POST", url, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		return t.client.Do(req)
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		Code              int    `json:"code"`
		TenantAccessToken string `json:"tenant_access_token"`
		Expire            int    `json:"expire"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.Code != 0 {
		return "", fmt.Errorf("feishu auth error: code=%d", result.Code)
	}

	t.accessToken = result.TenantAccessToken
	t.tokenExpire = time.Now().Add(time.Duration(result.Expire-60) * time.Second)
	return t.accessToken, nil
}

// FeishuEvent 飞书事件结构（同时支持消息事件和卡片 action 事件）
type FeishuEvent struct {
	Challenge string  `json:"challenge"`
	Token     string  `json:"token"`
	Type      string  `json:"type"`
	Header    Header  `json:"header"`
	Event     WSEvent `json:"event"`
	Encrypt   string  `json:"encrypt"`
}

// feishuDecrypt decrypts AES-GCM ciphertext using SHA256(encryptKey) as key.
func feishuDecrypt(encryptKey, cipherText string) ([]byte, error) {
	if encryptKey == "" || cipherText == "" {
		return nil, fmt.Errorf("missing key or ciphertext")
	}
	keyHash := sha256.Sum256([]byte(encryptKey))
	key := keyHash[:]
	data, err := base64.StdEncoding.DecodeString(cipherText)
	if err != nil {
		return nil, fmt.Errorf("base64 decode: %w", err)
	}
	if len(data) < 12 {
		return nil, fmt.Errorf("ciphertext too short")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("new cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("new GCM: %w", err)
	}
	nonce, ciphertext := data[:12], data[12:]
	return aead.Open(nil, nonce, ciphertext, nil)
}

type Header struct {
	EventType string `json:"event_type"`
	EventID   string `json:"event_id"`
}

type WSEvent struct {
	Message  *MessageEvent      `json:"message"`
	Action   *CardAction        `json:"action"`
	Operator struct {
		UserID string `json:"user_id"`
	} `json:"operator"`
	Sender struct {
		SenderID struct {
			UserID string `json:"user_id"`
		} `json:"sender_id"`
	} `json:"sender"`
}

type CardAction struct {
	Value ApprovalCallback `json:"value"`
}

type MessageEvent struct {
	MessageID  string `json:"message_id"`
	ChatID     string `json:"chat_id"`
	Content    string `json:"content"`
	MsgType    string `json:"msg_type"`
	CreateTime string `json:"create_time"`
	Sender     struct {
		SenderID struct {
			UserID string `json:"user_id"`
		} `json:"sender_id"`
	} `json:"sender"`
}

type ApprovalCallback struct {
	SessionID  string `json:"session_id"`
	ApprovalID string `json:"approval_id"`
	Decision   string `json:"decision"` // approved / rejected
	UserID     string `json:"user_id"`
	Reason     string `json:"reason"`
}

func extractText(content string) string {
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(content), &m); err != nil {
		return content
	}
	if text, ok := m["text"].(string); ok {
		text = strings.TrimSpace(text)
		// Strip Feishu @mentions
		text = mentionRe.ReplaceAllString(text, "")
		text = strings.TrimSpace(text)
		idx := strings.Index(text, " ")
		if idx > 0 && strings.HasPrefix(text, "_") {
			text = strings.TrimSpace(text[idx:])
		}
		decoded, _ := url.QueryUnescape(text)
		if decoded != "" {
			return decoded
		}
		return text
	}
	return content
}

func buildTextContent(text string) string {
	m := map[string]string{"text": text}
	b, _ := json.Marshal(m)
	return string(b)
}

// SendImage uploads an image to Feishu and sends it to the given chat.
func (t *Transport) SendImage(chatID string, imageData []byte) error {
	t.throttleOutgoing()
	token, err := t.getAccessToken()
	if err != nil {
		return err
	}

	// 1. 上传图片
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	_ = w.WriteField("image_type", "message")
	fw, _ := w.CreateFormFile("image", "image.png")
	_, _ = fw.Write(imageData)
	w.Close()

	uploadBody := b.Bytes()
	uploadContentType := w.FormDataContentType()
	resp, err := withRetry(func() (*http.Response, error) {
		req, _ := http.NewRequest("POST", "https://open.feishu.cn/open-apis/im/v1/images", bytes.NewReader(uploadBody))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", uploadContentType)
		return t.client.Do(req)
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read image upload response: %w", err)
	}
	var up struct {
		Code int `json:"code"`
		Data struct {
			ImageKey string `json:"image_key"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &up); err != nil {
		return fmt.Errorf("unmarshal image upload response: %w", err)
	}
	if up.Code != 0 {
		return fmt.Errorf("upload image failed: code=%d", up.Code)
	}

	// 2. 发送图片消息
	payload := map[string]interface{}{
		"receive_id": chatID,
		"content":    fmt.Sprintf(`{"image_key":"%s"}`, up.Data.ImageKey),
		"msg_type":   "image",
	}
	data, _ := json.Marshal(payload)
	url := "https://open.feishu.cn/open-apis/im/v1/messages"
	resp2, err := withRetry(func() (*http.Response, error) {
		req2, _ := http.NewRequest("POST", url, bytes.NewReader(data))
		req2.Header.Set("Authorization", "Bearer "+token)
		req2.Header.Set("Content-Type", "application/json")
		q := req2.URL.Query()
		q.Add("receive_id_type", "chat_id")
		req2.URL.RawQuery = q.Encode()
		return t.client.Do(req2)
	})
	if err != nil {
		return err
	}
	defer resp2.Body.Close()
	metrics.MessagesSent.WithLabelValues("feishu").Inc()
	return nil
}

// SendFile uploads a file to Feishu and sends it to the given chat.
func (t *Transport) SendFile(chatID string, fileName string, fileData []byte) error {
	t.throttleOutgoing()
	token, err := t.getAccessToken()
	if err != nil {
		return err
	}

	// 1. 上传文件
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	_ = w.WriteField("file_type", "stream")
	_ = w.WriteField("file_name", fileName)
	fw, _ := w.CreateFormFile("file", fileName)
	_, _ = fw.Write(fileData)
	w.Close()

	uploadBody := b.Bytes()
	uploadContentType := w.FormDataContentType()
	resp, err := withRetry(func() (*http.Response, error) {
		req, _ := http.NewRequest("POST", "https://open.feishu.cn/open-apis/im/v1/files", bytes.NewReader(uploadBody))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", uploadContentType)
		return t.client.Do(req)
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read file upload response: %w", err)
	}
	var up struct {
		Code int `json:"code"`
		Data struct {
			FileKey string `json:"file_key"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &up); err != nil {
		return fmt.Errorf("unmarshal file upload response: %w", err)
	}
	if up.Code != 0 {
		return fmt.Errorf("upload file failed: code=%d", up.Code)
	}

	// 2. 发送文件消息
	payload := map[string]interface{}{
		"receive_id": chatID,
		"content":    fmt.Sprintf(`{"file_key":"%s"}`, up.Data.FileKey),
		"msg_type":   "file",
	}
	data, _ := json.Marshal(payload)
	url := "https://open.feishu.cn/open-apis/im/v1/messages"
	resp2, err := withRetry(func() (*http.Response, error) {
		req2, _ := http.NewRequest("POST", url, bytes.NewReader(data))
		req2.Header.Set("Authorization", "Bearer "+token)
		req2.Header.Set("Content-Type", "application/json")
		q := req2.URL.Query()
		q.Add("receive_id_type", "chat_id")
		req2.URL.RawQuery = q.Encode()
		return t.client.Do(req2)
	})
	if err != nil {
		return err
	}
	defer resp2.Body.Close()
	metrics.MessagesSent.WithLabelValues("feishu").Inc()
	return nil
}

func init() {
	platform.Register("feishu", func(opts map[string]string) platform.Platform {
		cfg := &config.FeishuConfig{
			AppID:      opts["app_id"],
			AppSecret:  opts["app_secret"],
			EncryptKey: opts["encrypt_key"],
			WebhookURL: opts["webhook_url"],
			WSURL:      opts["ws_url"],
		}
		port := opts["port"]
		if port == "" {
			port = "8080"
		}
		return New(cfg, port, nil, nil)
	})
}
