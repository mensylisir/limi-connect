package telegram

import (
	"testing"

	"github.com/limi/limi-connect/internal/config"
)

func TestTelegram_Name(t *testing.T) {
	tg := New(&config.TelegramConfig{})
	if tg.Name() != "telegram" {
		t.Errorf("unexpected name: %s", tg.Name())
	}
}

func TestTelegram_handleMessage(t *testing.T) {
	tg := New(&config.TelegramConfig{Token: "test-token"})
	msg := &struct {
		MessageID int64 `json:"message_id"`
		Chat      struct {
			ID int64 `json:"id"`
		} `json:"chat"`
		From struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
			IsBot    bool   `json:"is_bot"`
		} `json:"from"`
		Text string `json:"text"`
	}{
		MessageID: 1,
		Text:      "hello",
	}
	msg.Chat.ID = 12345
	msg.From.ID = 67890
	msg.From.Username = "Alice"
	// Should not panic with nil handler
	tg.handleMessage(msg)
}

func TestTelegram_sanitize(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"hello", "hello"},
		{"<script>alert(1)</script>", ""},
		{"<b>bold</b>", "<b>bold</b>"},
	}
	for _, c := range cases {
		got := sanitize(c.input)
		if got != c.expected {
			t.Errorf("sanitize(%q) = %q, want %q", c.input, got, c.expected)
		}
	}
}

func TestTelegram_chatFor(t *testing.T) {
	tg := New(&config.TelegramConfig{})
	tg.chatMu.Lock()
	tg.sessionChatMap["sess-1"] = 12345
	tg.chatMu.Unlock()

	if id := tg.sessionChatMap["sess-1"]; id != 12345 {
		t.Errorf("chat id = %d, want 12345", id)
	}
}
