package redact

import (
	"reflect"
	"testing"
)

func TestEnv(t *testing.T) {
	input := []string{
		"PATH=/usr/bin",
		"API_KEY=sk-12345678",
		"DB_PASSWORD=secret123",
		"NORMAL=value",
	}
	got := Env(input)
	want := []string{
		"PATH=/usr/bin",
		"API_KEY=***REDACTED***",
		"DB_PASSWORD=***REDACTED***",
		"NORMAL=value",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestArgs(t *testing.T) {
	input := []string{"--token=abc123", "--secret=xyz", "--verbose"}
	got := Args(input)
	want := []string{"--token=***REDACTED***", "--secret=***REDACTED***", "--verbose"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestString(t *testing.T) {
	input := "https://api.example.com?token=abc123&key=xyz"
	got := String(input)
	want := "https://api.example.com?token=***REDACTED***&key=***REDACTED***"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
