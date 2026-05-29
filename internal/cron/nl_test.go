package cron

import (
	"testing"
)

func TestParseNL(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"* * * * *", "* * * * *"},
		{"every minute", "* * * * *"},
		{"every 5 minutes", "*/5 * * * *"},
		{"every hour", "0 * * * *"},
		{"daily", "0 0 * * *"},
		{"every day", "0 0 * * *"},
		{"every day at 9am", "0 9 * * *"},
		{"every monday", "0 0 * * 1"},
		{"every week", "0 0 * * 0"},
		{"every month", "0 0 1 * *"},
		{"at 14:30", "30 14 * * *"},
		{"at 2:30pm", "30 14 * * *"},
		{"at 12:00am", "0 0 * * *"},
	}

	for _, c := range cases {
		got := ParseNL(c.input)
		if got != c.expected {
			t.Errorf("ParseNL(%q) = %q, want %q", c.input, got, c.expected)
		}
	}
}

func TestParseNLWithNow(t *testing.T) {
	expr, err := ParseNLWithNow("every day at 9am")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if expr != "0 9 * * *" {
		t.Errorf("unexpected expression: %s", expr)
	}

	_, err = ParseNLWithNow("not a valid cron or phrase")
	if err == nil {
		t.Error("expected error for invalid input")
	}
}
