// Package wecom implements a WeChat Work (WeCom) platform adapter.
package wecom

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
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
	"github.com/limi/limi-connect/pkg/recover"
	"github.com/limi/limi-connect/pkg/trace"
)

// WeCom implements platform.Platform for WeChat Work.
type WeCom struct {
	cfg    *config.WeComConfig
	port   string
	handler *app.CommandHandler
	orch    *orchestrator.Orchestrator
	hbMon   *heartbeat.Monitor
	hooks   *hooks.Hooks
	client  *http.Client

	server  *http.Server
	cancel  context.CancelFunc

	msgDedup       *dedup.Dedup

	// sessionID -> userID mapping for sending messages back
	sessionUserMap map[string]string
	mapMu          sync.RWMutex

	// access token cache
	tokenMu      sync.RWMutex
	accessToken  string
	tokenExpire  time.Time
}

// New creates a WeCom platform adapter.
func New(cfg *config.WeComConfig, port string) *WeCom {
	return &WeCom{
		cfg:            cfg,
		port:           port,
		client:         &http.Client{Timeout: 30 * time.Second},
		sessionUserMap: make(map[string]string),
		msgDedup:       dedup.New(60 * time.Second),
	}
}

func (w *WeCom) Name() string { return "wecom" }

func (w *WeCom) SetCommandHandler(h *app.CommandHandler) { w.handler = h }
func (w *WeCom) SetOrchestrator(o *orchestrator.Orchestrator) {
	w.orch = o
	if o != nil {
		o.SetForwarder(w)
	}
}
func (w *WeCom) SetHeartbeatMonitor(hb *heartbeat.Monitor) { w.hbMon = hb }
func (w *WeCom) SetHooks(h *hooks.Hooks)                   { w.hooks = h }

func (w *WeCom) Start(ctx context.Context) error {
	ctx, w.cancel = context.WithCancel(ctx)
	mux := http.NewServeMux()
	mux.HandleFunc("/wecom/webhook", w.handleWebhook)
	mux.HandleFunc("/wecom/health", func(wr http.ResponseWriter, r *http.Request) {
		wr.WriteHeader(http.StatusOK)
		_, _ = wr.Write([]byte("ok"))
	})

	w.server = &http.Server{
		Addr:         ":" + w.port,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}
	recover.GoNamed("wecomShutdown", func() {
		<-ctx.Done()
		_ = w.server.Shutdown(context.Background())
	})
	recover.GoNamed("wecomServer", func() {
		if err := w.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("wecom server error", "error", err)
		}
	})
	return nil
}

func (w *WeCom) Stop() error {
	if w.msgDedup != nil {
		w.msgDedup.Stop()
	}
	if w.cancel != nil {
		w.cancel()
	}
	if w.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return w.server.Shutdown(ctx)
	}
	return nil
}

func (w *WeCom) userFor(sessionID string) string {
	w.mapMu.RLock()
	defer w.mapMu.RUnlock()
	return w.sessionUserMap[sessionID]
}

// OnOutput implements orchestrator.OutputForwarder.
func (w *WeCom) OnOutput(sessionID string, data []byte) {
	userID := w.userFor(sessionID)
	if userID == "" {
		return
	}
	text := string(data)
	if len(text) > 2048 {
		text = text[:2048]
	}
	_ = w.sendText(userID, text)
}

// OnApprovalRequired implements orchestrator.OutputForwarder.
func (w *WeCom) OnApprovalRequired(sessionID string, rec *models.ApprovalRecord) {
	userID := w.userFor(sessionID)
	if userID == "" {
		return
	}
	text := fmt.Sprintf("Approval Required\nSession: %s\n%s", sessionID, rec.Content)
	_ = w.sendText(userID, text)
}

// OnSessionStopped implements orchestrator.OutputForwarder.
func (w *WeCom) OnSessionStopped(sessionID string) {
	userID := w.userFor(sessionID)
	if userID == "" {
		return
	}
	_ = w.sendText(userID, fmt.Sprintf("Session %s stopped.", sessionID))
}

// OnFileGenerated implements orchestrator.OutputForwarder.
func (w *WeCom) OnFileGenerated(sessionID string, filePaths []string) {}

func (w *WeCom) handleWebhook(wr http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.verifyURL(wr, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(wr, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(wr, r.Body, 1<<20))
	if err != nil {
		slog.Warn("wecom webhook read body failed", "error", err)
		http.Error(wr, "bad request", http.StatusBadRequest)
		return
	}

	var msg wecomXMLMessage
	if err := xml.Unmarshal(body, &msg); err != nil {
		slog.Warn("wecom xml unmarshal failed", "error", err)
		http.Error(wr, "bad request", http.StatusBadRequest)
		return
	}

	if msg.MsgType != "text" {
		wr.WriteHeader(http.StatusOK)
		return
	}

	if msg.MsgID != "" && w.msgDedup.IsDuplicate(msg.MsgID) {
		wr.WriteHeader(http.StatusOK)
		return
	}

	userID := msg.FromUserName
	text := strings.TrimSpace(msg.Content)
	if text == "" || userID == "" {
		wr.WriteHeader(http.StatusOK)
		return
	}

	ctx := trace.WithID(context.Background(), trace.NewID())

	if w.hbMon != nil {
		w.hbMon.SetPlatformConnected(true)
	}

	if w.hooks != nil {
		w.hooks.Fire(ctx, hooks.EventMessage, map[string]string{
			"user_id": userID,
			"text":    text,
		})
	}

	if userID != "" && w.orch != nil {
		_, _ = w.orch.EnsureUser(ctx, "wecom", userID, userID)
	}

	if w.handler == nil {
		wr.WriteHeader(http.StatusOK)
		return
	}

	result := w.handler.ParseAndExecute(ctx, userID, text)
	metrics.CommandsExecuted.WithLabelValues("wecom").Inc()

	if result.SessionID != "" {
		w.mapMu.Lock()
		w.sessionUserMap[result.SessionID] = userID
		w.mapMu.Unlock()
	}

	reply := result.Content
	if reply == "" && result.Type == app.ResultStream {
		reply = "Processing..."
	}
	if reply != "" {
		_ = w.sendText(userID, reply)
	}

	metrics.MessagesReceived.WithLabelValues("wecom").Inc()
	wr.WriteHeader(http.StatusOK)
}

func (w *WeCom) verifyURL(wr http.ResponseWriter, r *http.Request) {
	signature := r.URL.Query().Get("signature")
	timestamp := r.URL.Query().Get("timestamp")
	nonce := r.URL.Query().Get("nonce")
	echostr := r.URL.Query().Get("echostr")

	if !w.verifySignature(signature, timestamp, nonce) {
		http.Error(wr, "unauthorized", http.StatusUnauthorized)
		return
	}
	_, _ = wr.Write([]byte(echostr))
}

func (w *WeCom) verifySignature(signature, timestamp, nonce string) bool {
	if w.cfg.Token == "" {
		return true
	}
	arr := []string{w.cfg.Token, timestamp, nonce}
	sort.Strings(arr)
	s := strings.Join(arr, "")
	h := sha1.New()
	_, _ = h.Write([]byte(s))
	expected := hex.EncodeToString(h.Sum(nil))
	return signature == expected
}

func (w *WeCom) sendText(userID, text string) error {
	token, err := w.getAccessToken()
	if err != nil {
		return err
	}
	agentID := w.cfg.AgentID
	if agentID == "" {
		return fmt.Errorf("wecom agent_id not configured")
	}
	payload := map[string]interface{}{
		"touser":  userID,
		"msgtype": "text",
		"agentid": agentID,
		"text": map[string]string{
			"content": text,
		},
	}
	data, _ := json.Marshal(payload)
	url := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/message/send?access_token=%s", token)
	req, _ := http.NewRequest("POST", url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var result struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	_ = json.Unmarshal(body, &result)
	if result.ErrCode != 0 {
		return fmt.Errorf("wecom send error %d: %s", result.ErrCode, result.ErrMsg)
	}
	metrics.MessagesSent.WithLabelValues("wecom").Inc()
	return nil
}

func (w *WeCom) getAccessToken() (string, error) {
	w.tokenMu.RLock()
	token := w.accessToken
	expire := w.tokenExpire
	w.tokenMu.RUnlock()

	if token != "" && time.Now().Before(expire) {
		return token, nil
	}

	w.tokenMu.Lock()
	defer w.tokenMu.Unlock()

	// double-check
	if w.accessToken != "" && time.Now().Before(w.tokenExpire) {
		return w.accessToken, nil
	}

	if w.cfg.CorpID == "" || w.cfg.CorpSecret == "" {
		return "", fmt.Errorf("wecom corp_id or corp_secret not configured")
	}

	url := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/gettoken?corpid=%s&corpsecret=%s",
		w.cfg.CorpID, w.cfg.CorpSecret)
	resp, err := w.client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var result struct {
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", err
	}
	if result.ErrCode != 0 {
		return "", fmt.Errorf("wecom gettoken error %d: %s", result.ErrCode, result.ErrMsg)
	}
	w.accessToken = result.AccessToken
	w.tokenExpire = time.Now().Add(time.Duration(result.ExpiresIn) * time.Second).Add(-5 * time.Minute)
	return w.accessToken, nil
}

type wecomXMLMessage struct {
	ToUserName   string `xml:"ToUserName"`
	FromUserName string `xml:"FromUserName"`
	CreateTime   int64  `xml:"CreateTime"`
	MsgType      string `xml:"MsgType"`
	Content      string `xml:"Content"`
	MsgID        string `xml:"MsgId"`
	AgentID      int    `xml:"AgentID"`
}

func init() {
	platform.Register("wecom", func(opts map[string]string) platform.Platform {
		cfg := &config.WeComConfig{
			CorpID:         opts["corp_id"],
			CorpSecret:     opts["corp_secret"],
			AgentID:        opts["agent_id"],
			Token:          opts["wecom_token"],
			EncodingAESKey: opts["encoding_aes_key"],
		}
		port := opts["port"]
		if port == "" {
			port = "8080"
		}
		return New(cfg, port)
	})
}
