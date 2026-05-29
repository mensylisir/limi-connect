package discord

import (
	"encoding/json"
	"testing"

	"github.com/limi/limi-connect/internal/config"
)

func TestDiscord_Name(t *testing.T) {
	d := New(&config.Config{}, "test-token")
	if d.Name() != "discord" {
		t.Errorf("unexpected name: %s", d.Name())
	}
}

func TestDiscord_handleMessage(t *testing.T) {
	d := New(&config.Config{}, "test-token")
	msg := map[string]interface{}{
		"id":   "msg-1",
		"channel_id": "chan-1",
		"content":    "hello bot",
		"author": map[string]interface{}{
			"id":       "user-1",
			"username": "Alice",
			"bot":      false,
		},
	}
	b, _ := json.Marshal(msg)
	// Should not panic
	d.handleMessage(b)
}

func TestDiscord_handleMessage_BotIgnored(t *testing.T) {
	d := New(&config.Config{}, "test-token")
	msg := map[string]interface{}{
		"id":         "msg-2",
		"channel_id": "chan-1",
		"content":    "hello",
		"author": map[string]interface{}{
			"id":       "user-2",
			"username": "Bot",
			"bot":      true,
		},
	}
	b, _ := json.Marshal(msg)
	// Bot messages should be silently ignored; no panic
	d.handleMessage(b)
}

func TestDiscord_channelFor(t *testing.T) {
	d := New(&config.Config{}, "test-token")
	d.mapMu.Lock()
	d.sessionChanMap["sess-1"] = "chan-99"
	d.mapMu.Unlock()

	if ch := d.channelFor("sess-1"); ch != "chan-99" {
		t.Errorf("channelFor = %q, want chan-99", ch)
	}
	if ch := d.channelFor("sess-2"); ch != "" {
		t.Errorf("channelFor missing = %q, want empty", ch)
	}
}
