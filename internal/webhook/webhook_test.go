package webhook

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type mockHandler struct {
	lastReq TriggerRequest
}

func (m *mockHandler) OnTrigger(_ context.Context, req TriggerRequest) (TriggerResponse, error) {
	m.lastReq = req
	return TriggerResponse{Success: true, Message: "ok"}, nil
}

func TestServer_Trigger(t *testing.T) {
	mh := &mockHandler{}
	srv := NewServer("0", "test-token", mh)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start server: %v", err)
	}
	addr := "http://" + srv.Addr()

	// 无 auth 应该失败
	resp, err := http.Post(addr+"/webhook/trigger", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}

	// 正确 auth
	req, _ := http.NewRequest("POST", addr+"/webhook/trigger", strings.NewReader(`{"session_id":"s1","content":"echo hi"}`))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")

	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post with auth: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, body)
	}

	if mh.lastReq.SessionID != "s1" {
		t.Fatalf("expected session s1, got %s", mh.lastReq.SessionID)
	}
}

func TestServer_Health(t *testing.T) {
	srv := NewServer("0", "", &mockHandler{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start server: %v", err)
	}
	addr := "http://" + srv.Addr()

	resp, err := http.Get(addr + "/webhook/health")
	if err != nil {
		t.Fatalf("get health: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}
