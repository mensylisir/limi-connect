package transport

import (
	"encoding/json"
	"testing"
)

func TestExtractText_PlainString(t *testing.T) {
	input := "hello world"
	got := extractText(input)
	if got != input {
		t.Errorf("expected %q, got %q", input, got)
	}
}

func TestExtractText_JSONText(t *testing.T) {
	input := `{"text": "hello world"}`
	got := extractText(input)
	if got != "hello world" {
		t.Errorf("expected 'hello world', got %q", got)
	}
}

func TestExtractText_JSONTextWithUnderscorePrefix(t *testing.T) {
	input := `{"text": "_user hello world"}`
	got := extractText(input)
	if got != "hello world" {
		t.Errorf("expected 'hello world' after stripping prefix, got %q", got)
	}
}

func TestExtractText_URLDecoded(t *testing.T) {
	input := `{"text": "hello%20world"}`
	got := extractText(input)
	if got != "hello world" {
		t.Errorf("expected URL decoded 'hello world', got %q", got)
	}
}

func TestExtractText_InvalidJSON(t *testing.T) {
	input := "not json at all"
	got := extractText(input)
	if got != input {
		t.Errorf("expected fallback to input, got %q", got)
	}
}

func TestExtractText_EmptyJSON(t *testing.T) {
	input := `{}`
	got := extractText(input)
	if got != input {
		t.Errorf("expected fallback to input, got %q", got)
	}
}

func TestBuildTextContent(t *testing.T) {
	text := "hello world"
	got := buildTextContent(text)

	var m map[string]string
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if m["text"] != text {
		t.Errorf("expected text %q, got %q", text, m["text"])
	}
}
