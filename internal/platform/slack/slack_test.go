package slack

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/limi/limi-connect/internal/config"
)

func TestSlack_Name(t *testing.T) {
	s := New(&config.SlackConfig{}, "8080")
	if s.Name() != "slack" {
		t.Errorf("unexpected name: %s", s.Name())
	}
}

func TestSlack_handleWebhook_URLVerification(t *testing.T) {
	s := New(&config.SlackConfig{BotToken: "test-token"}, "8080")
	body := map[string]string{
		"type":      "url_verification",
		"challenge": "abc123",
	}
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/slack/webhook", bytes.NewReader(b))
	w := httptest.NewRecorder()

	s.handleWebhook(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", w.Code)
	}
	var resp map[string]string
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["challenge"] != "abc123" {
		t.Errorf("unexpected challenge: %s", resp["challenge"])
	}
}

func TestSlack_handleWebhook_EventCallback(t *testing.T) {
	s := New(&config.SlackConfig{BotToken: "test-token"}, "8080")

	// Build a Slack event-callback payload
	payload := map[string]interface{}{
		"type":     "event_callback",
		"event_id": "ev-1",
		"event": map[string]interface{}{
			"type":    "message",
			"user":    "U123",
			"text":    "hello",
			"channel": "C456",
			"ts":      "1234567890.000000",
		},
	}
	b, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/slack/webhook", bytes.NewReader(b))
	w := httptest.NewRecorder()

	s.handleWebhook(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", w.Code)
	}

	// Second identical event should be deduplicated
	req2 := httptest.NewRequest(http.MethodPost, "/slack/webhook", bytes.NewReader(b))
	w2 := httptest.NewRecorder()
	s.handleWebhook(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("dedup status: %d", w2.Code)
	}
}

func TestSlack_handleWebhook_IgnoredSubType(t *testing.T) {
	s := New(&config.SlackConfig{BotToken: "test-token"}, "8080")
	payload := map[string]interface{}{
		"type":     "event_callback",
		"event_id": "ev-2",
		"event": map[string]interface{}{
			"type":     "message",
			"subtype":  "bot_message",
			"user":     "U123",
			"text":     "hello",
			"channel":  "C456",
			"ts":       "1234567890.000001",
		},
	}
	b, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/slack/webhook", bytes.NewReader(b))
	w := httptest.NewRecorder()

	s.handleWebhook(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", w.Code)
	}
}
