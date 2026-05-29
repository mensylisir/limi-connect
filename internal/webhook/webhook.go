package webhook

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/limi/limi-connect/pkg/recover"
	"github.com/limi/limi-connect/pkg/requestid"
)

// Server HTTP Webhook 服务端
type Server struct {
	token     string
	port      string
	handler   TriggerHandler
	server    *http.Server
	listener  net.Listener
}

// TriggerHandler 触发回调
type TriggerHandler interface {
	OnTrigger(ctx context.Context, req TriggerRequest) (TriggerResponse, error)
}

// TriggerRequest Webhook 请求
type TriggerRequest struct {
	SessionID string            `json:"session_id"`
	Content   string            `json:"content"`
	Type      string            `json:"type"` // command / prompt
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// TriggerResponse Webhook 响应
type TriggerResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
}

// NewServer 创建 Webhook 服务端
func NewServer(port, token string, handler TriggerHandler) *Server {
	if port == "" {
		port = "9090"
	}
	return &Server{
		token:   token,
		port:    port,
		handler: handler,
	}
}

// Stop 停止 HTTP 服务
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

// Start 启动 HTTP 服务
func (s *Server) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/webhook/trigger", s.authMiddleware(s.handleTrigger))
	mux.HandleFunc("/webhook/health", s.handleHealth)

	addr := ":" + s.port
	if s.port == "" {
		addr = ":9090"
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	s.listener = ln

	s.server = &http.Server{
		Handler:      requestid.Middleware(mux),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	recover.GoNamed("webhookShutdown", func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.server.Shutdown(shutdownCtx)
	})

	recover.GoNamed("webhookServer", func() {
		if err := s.server.Serve(s.listener); err != nil && err != http.ErrServerClosed {
			slog.Error("webhook server error", "error", err)
		}
	})

	return nil
}

// Addr 返回实际监听地址
func (s *Server) Addr() string {
	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return ""
}

func (s *Server) authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.token != "" {
			auth := r.Header.Get("Authorization")
			if !strings.HasPrefix(auth, "Bearer ") || strings.TrimPrefix(auth, "Bearer ") != s.token {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) handleTrigger(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, `{"error":"request too large"}`, http.StatusRequestEntityTooLarge)
		return
	}
	var req TriggerRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"bad request: %v"}`, err), http.StatusBadRequest)
		return
	}

	if req.Content == "" {
		http.Error(w, `{"error":"content required"}`, http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	resp, err := s.handler.OnTrigger(ctx, req)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(TriggerResponse{Success: false, Message: err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "time": time.Now().Format(time.RFC3339)})
}
