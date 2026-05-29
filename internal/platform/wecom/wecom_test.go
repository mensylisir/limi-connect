package wecom

import (
	"bytes"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/limi/limi-connect/internal/config"
)

func TestWeCom_Name(t *testing.T) {
	w := New(&config.WeComConfig{}, "8080")
	if w.Name() != "wecom" {
		t.Errorf("unexpected name: %s", w.Name())
	}
}

func TestWeCom_verifyURL(t *testing.T) {
	w := New(&config.WeComConfig{Token: "test-token"}, "8080")
	// GET request should be handled
	req := httptest.NewRequest(http.MethodGet, "/wecom/webhook", nil)
	rec := httptest.NewRecorder()
	w.handleWebhook(rec, req)
	// Without valid signature it returns 401
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rec.Code)
	}
}

func TestWeCom_verifySignature(t *testing.T) {
	// Empty token: skip verification
	w := New(&config.WeComConfig{Token: ""}, "8080")
	if !w.verifySignature("", "", "") {
		t.Error("empty token should skip verification")
	}

	// Non-empty token with invalid signature
	w2 := New(&config.WeComConfig{Token: "test123"}, "8080")
	if w2.verifySignature("", "", "") {
		t.Error("empty signature with non-empty token should fail")
	}

	// Invalid signature should fail
	sig := "invalid"
	if w2.verifySignature(sig, "1690000000", "abc") {
		t.Error("invalid signature should fail")
	}
}

func TestWeCom_handleWebhook_XMLMessage(t *testing.T) {
	w := New(&config.WeComConfig{}, "8080")
	msg := wecomXMLMessage{
		ToUserName:   "corp",
		FromUserName: "user-1",
		CreateTime:   1690000000,
		MsgType:      "text",
		Content:      "hello",
		MsgID:        "msg-1",
		AgentID:      100001,
	}
	b, _ := xml.Marshal(msg)
	req := httptest.NewRequest(http.MethodPost, "/wecom/webhook", bytes.NewReader(b))
	rec := httptest.NewRecorder()
	w.handleWebhook(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("unexpected status: %d", rec.Code)
	}
}

func TestWeCom_handleWebhook_IgnoredTypes(t *testing.T) {
	w := New(&config.WeComConfig{}, "8080")
	msg := wecomXMLMessage{
		ToUserName:   "corp",
		FromUserName: "user-1",
		CreateTime:   1690000000,
		MsgType:      "image",
		MsgID:        "msg-2",
	}
	b, _ := xml.Marshal(msg)
	req := httptest.NewRequest(http.MethodPost, "/wecom/webhook", bytes.NewReader(b))
	rec := httptest.NewRecorder()
	w.handleWebhook(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("unexpected status for non-text: %d", rec.Code)
	}
}
