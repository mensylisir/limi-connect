package dingtalk

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/limi/limi-connect/internal/config"
)

func TestDingTalk_Name(t *testing.T) {
	d := New(&config.DingTalkConfig{}, "8080")
	if d.Name() != "dingtalk" {
		t.Errorf("unexpected name: %s", d.Name())
	}
}

func TestDingTalk_handleWebhook(t *testing.T) {
	d := New(&config.DingTalkConfig{}, "8080")
	payload := map[string]interface{}{
		"conversationId": "conv-1",
		"senderStaffId":  "U123",
		"senderNick":     "Alice",
		"msgtype":        "text",
		"text": map[string]string{
			"content": "hello",
		},
	}
	b, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(b))
	w := httptest.NewRecorder()

	d.handleWebhook(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", w.Code)
	}
	// When handler is nil, body is empty; test with handler present.
}

func TestDingTalk_handleStreamMessage(t *testing.T) {
	d := New(&config.DingTalkConfig{}, "8080")
	msg := map[string]interface{}{
		"specVersion": "1.0",
		"type":        "EVENT",
		"header": map[string]interface{}{
			"appId":     "app-1",
			"messageId": "msg-1",
			"content":   "EVENT",
		},
		"data": map[string]interface{}{
			"senderStaffId":  "U456",
			"senderNick":     "Bob",
			"conversationId": "conv-2",
			"msgtype":        "text",
			"text": map[string]string{
				"content": "test msg",
			},
		},
	}
	b, _ := json.Marshal(msg)
	// Should not panic
	d.handleStreamMessage(b)
}

func TestDingTalk_handleStreamMessage_Markdown(t *testing.T) {
	d := New(&config.DingTalkConfig{}, "8080")
	msg := map[string]interface{}{
		"specVersion": "1.0",
		"type":        "EVENT",
		"header": map[string]interface{}{
			"appId":     "app-1",
			"messageId": "msg-2",
			"content":   "EVENT",
		},
		"data": map[string]interface{}{
			"senderStaffId":  "U789",
			"senderNick":     "Carol",
			"conversationId": "conv-3",
			"msgtype":        "markdown",
			"markdown": map[string]string{
				"title": "hello",
				"text":  "markdown body",
			},
		},
	}
	b, _ := json.Marshal(msg)
	// Should not panic
	d.handleStreamMessage(b)
}
