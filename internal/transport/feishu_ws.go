package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/limi/limi-connect/internal/dedup"
	"github.com/limi/limi-connect/internal/ratelimit"
	"github.com/limi/limi-connect/pkg/recover"
)

// WSClient 飞书 WebSocket 客户端
type WSClient struct {
	cfg        *configLocal
	dialer     *websocket.Dialer
	conn       *websocket.Conn
	mu         sync.RWMutex
	running    bool
	heartbeat  time.Duration
	dedup      *dedup.Dedup
	limiter    *ratelimit.Limiter
	onMessage  func([]byte) // 收到消息回调
	onError    func(error) // 错误回调
	reconnect  chan struct{}
	stopCh     chan struct{}
}

type configLocal struct {
	appID       string
	appSecret   string
	domain      string // larksuite.com / feishu.cn
	wsURL       string // 固定 WS URL（若为空则通过 API 获取）
}

// NewWSClient 创建 WebSocket 客户端。若 wsURL 为空，则通过 find_out API 获取；
// 若配置了 WSURL，则跳过 API 直接连接（跨国或自建网关时用于固定 endpoint）。
func NewWSClient(appID, appSecret, wsURL string, onMsg func([]byte), onErr func(error)) *WSClient {
	return &WSClient{
		cfg: &configLocal{
			appID:     appID,
			appSecret: appSecret,
			domain:    "open.feishu.cn",
			wsURL:     wsURL,
		},
		dialer: &websocket.Dialer{
			HandshakeTimeout: 10 * time.Second,
		},
		heartbeat: 30 * time.Second,
		dedup:     dedup.New(60 * time.Second),
		limiter:   ratelimit.New(20, 30), // 每秒20条，突发30条
		onMessage: onMsg,
		onError:   onErr,
		reconnect: make(chan struct{}, 1),
		stopCh:    make(chan struct{}),
	}
}

// Start 启动 WebSocket 连接
func (c *WSClient) Start(ctx context.Context) error {
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return nil
	}
	c.running = true
	c.mu.Unlock()

	recover.GoNamed("wsConnectLoop", func() { c.connectLoop(ctx) })
	return nil
}

// Stop 停止连接
func (c *WSClient) Stop() {
	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return
	}
	c.running = false
	c.mu.Unlock()

	close(c.stopCh)
	c.closeConn()
}

func (c *WSClient) closeConn() {
	c.mu.Lock()
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	c.mu.Unlock()
}

// connectLoop 连接循环，处理重连（指数退避 + 抖动）
func (c *WSClient) connectLoop(ctx context.Context) {
	backoff := time.Second
	const maxBackoff = 60 * time.Second

	for {
		select {
		case <-ctx.Done():
			return
		case <-c.stopCh:
			return
		default:
		}

		err := c.connect(ctx)
		if err != nil {
			if c.onError != nil {
				c.onError(fmt.Errorf("websocket connect: %w", err))
			}
			delay := jitterBackoff(backoff)
			time.Sleep(delay)
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			continue
		}

		backoff = time.Second // reset on success
		if err := c.readLoop(); err != nil {
			if c.onError != nil {
				c.onError(fmt.Errorf("websocket read: %w", err))
			}
		}

		c.closeConn()
	}
}

// jitterBackoff adds ±30% random jitter to the base delay.
func jitterBackoff(base time.Duration) time.Duration {
	jitter := time.Duration(float64(base) * (0.7 + 0.6*rand.Float64()))
	return jitter
}

// connect 建立 WebSocket 连接
func (c *WSClient) connect(ctx context.Context) error {
	var endpoint string
	var token string
	var err error

	if c.cfg.wsURL != "" {
		endpoint = c.cfg.wsURL
	} else {
		token, err = c.getAccessToken()
		if err != nil {
			return fmt.Errorf("access token: %w", err)
		}
		endpoint, err = c.findWSEndpoint(token)
		if err != nil {
			return fmt.Errorf("find ws endpoint: %w", err)
		}
	}

	headers := http.Header{}
	if token != "" {
		headers.Set("Authorization", "Bearer "+token)
	}
	_ = ctx

	conn, _, err := c.dialer.Dial(endpoint, headers)
	if err != nil {
		return fmt.Errorf("dial %s: %w", endpoint, err)
	}

	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()
	slog.Info("websocket connected", "endpoint", endpoint)
	return nil
}

// findWSEndpoint 调用飞书 API 获取 WebSocket 地址
func (c *WSClient) findWSEndpoint(token string) (string, error) {
	reqBody := map[string]interface{}{
		"app_id":  c.cfg.appID,
		"uuid":    "limi-connect",
		"token":   token,
	}
	data, _ := json.Marshal(reqBody)

	req, _ := http.NewRequest("POST",
		fmt.Sprintf("https://%s/open-apis/bot/v2/event/find_out", c.cfg.domain),
		bytes.NewReader(data))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		Code int `json:"code"`
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.Code != 0 {
		return "", fmt.Errorf("api error code=%d", result.Code)
	}
	if result.Data.URL == "" {
		// fallback: 使用标准 websocket 地址
		return fmt.Sprintf("wss://%s/websocket", c.cfg.domain), nil
	}
	return result.Data.URL, nil
}

// getAccessToken 获取 tenant_access_token（简化复用已有逻辑）
func (c *WSClient) getAccessToken() (string, error) {
	payload := map[string]string{
		"app_id":     c.cfg.appID,
		"app_secret": c.cfg.appSecret,
	}
	data, _ := json.Marshal(payload)
	resp, err := http.Post(
		fmt.Sprintf("https://%s/open-apis/auth/v3/tenant_access_token/internal", c.cfg.domain),
		"application/json", bytes.NewReader(data))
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
		return "", fmt.Errorf("auth error code=%d", result.Code)
	}
	return result.TenantAccessToken, nil
}

// readLoop 读取 WebSocket 消息
func (c *WSClient) readLoop() error {
	c.mu.RLock()
	conn := c.conn
	c.mu.RUnlock()
	if conn == nil {
		return fmt.Errorf("no connection")
	}

	conn.SetReadDeadline(time.Now().Add(2 * c.heartbeat))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(2 * c.heartbeat))
		return nil
	})

	// 启动 heartbeat
	stopHeartbeat := make(chan struct{})
	recover.GoNamed("wsHeartbeatLoop", func() { c.heartbeatLoop(conn, stopHeartbeat) })
	defer close(stopHeartbeat)

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				return fmt.Errorf("unexpected close: %w", err)
			}
			return err
		}
		conn.SetReadDeadline(time.Now().Add(2 * c.heartbeat))

		// 解析消息
		var event map[string]interface{}
		if err := json.Unmarshal(message, &event); err != nil {
			continue
		}

		// 去重检查
		v1, ok1 := event["header"].(map[string]interface{})
		if ok1 {
			if msgID, ok := v1["event_id"].(string); ok && msgID != "" {
				if c.dedup.IsDuplicate(msgID) {
					continue
				}
			}
		}

		// 速率限制检查（传入消息）
		if c.limiter != nil {
			if ok, _, _ := c.limiter.Allow("ws"); !ok {
				continue
			}
		}

		// 回调处理
		if c.onMessage != nil {
			c.onMessage(message)
		}
	}
}

// heartbeatLoop 发送 ping
func (c *WSClient) heartbeatLoop(conn *websocket.Conn, stop <-chan struct{}) {
	ticker := time.NewTicker(c.heartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-c.stopCh:
			return
		case <-ticker.C:
			if err := conn.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(5*time.Second)); err != nil {
				return
			}
		}
	}
}
