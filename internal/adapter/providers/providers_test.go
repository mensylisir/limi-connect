package providers

import (
	"testing"

	"github.com/limi/limi-connect/internal/adapter"
	"github.com/limi/limi-connect/internal/config"
)

func TestClaudeProvider(t *testing.T) {
	p := &ClaudeProvider{patterns: config.AgentPattern{
		ApprovalPatterns: []string{"would you like me to", "shall i (proceed|continue)"},
		ErrorPatterns:    []string{"error:", "fatal:"},
	}}

	if !p.MatchApproval("Would you like me to push?", nil) {
		t.Error("expected approval match")
	}
	if p.MatchApproval("Running tests...", nil) {
		t.Error("expected no approval match")
	}
	if !p.MatchError("git push failed with error: permission denied", nil) {
		t.Error("expected error match")
	}
	if p.MatchError("Everything is fine", nil) {
		t.Error("expected no error match")
	}

	p.SetModel("sonnet")
	if p.GetModel() != "sonnet" {
		t.Errorf("unexpected model: %s", p.GetModel())
	}
	bin, args := p.GetExecConfig()
	if bin != "claude" {
		t.Errorf("unexpected bin: %s", bin)
	}
	if len(args) < 2 || args[0] != "--model" || args[1] != "sonnet" {
		t.Errorf("expected --model sonnet in args, got %v", args)
	}
}

func TestShellProvider_MatchApprovalAlwaysFalse(t *testing.T) {
	p := &ShellProvider{patterns: config.AgentPattern{}}
	if p.MatchApproval("anything", nil) {
		t.Error("shell should never match approval")
	}
}

func TestProviderRegistry(t *testing.T) {
	// Verify all providers are registered when this package is imported
	patterns := &config.PatternsConfig{
		Agents: map[string]config.AgentPattern{
			"claude": {Name: "Claude"},
			"gemini": {Name: "Gemini"},
			"shell":  {Name: "Shell"},
			"codex":  {Name: "Codex"},
			"cursor": {Name: "Cursor"},
		},
	}
	for _, typ := range []string{"claude", "gemini", "shell", "bash", "codex", "cursor"} {
		adapt, err := adapter.New(typ, patterns)
		if err != nil {
			t.Fatalf("expected no error for %q, got %v", typ, err)
		}
		if adapt == nil {
			t.Fatalf("expected adapter for %q", typ)
		}
	}
}

func TestCodexProvider(t *testing.T) {
	p := &CodexProvider{patterns: config.AgentPattern{
		ApprovalPatterns: []string{"shall i"},
		ErrorPatterns:    []string{"error:"},
	}}
	if !p.MatchApproval("Shall I proceed?", nil) {
		t.Error("expected approval match")
	}
	if p.MatchApproval("Running tests...", nil) {
		t.Error("expected no approval match")
	}
	p.SetModel("gpt-4o")
	bin, args := p.GetExecConfig()
	if bin != "codex" {
		t.Errorf("unexpected bin: %s", bin)
	}
	if len(args) < 2 || args[0] != "--model" || args[1] != "gpt-4o" {
		t.Errorf("expected --model gpt-4o in args, got %v", args)
	}
}

func TestCursorProvider(t *testing.T) {
	p := &CursorProvider{patterns: config.AgentPattern{
		ApprovalPatterns: []string{"do you want me to"},
		ErrorPatterns:    []string{"failed to"},
	}}
	if !p.MatchApproval("Do you want me to continue?", nil) {
		t.Error("expected approval match")
	}
	p.SetModel("claude-sonnet")
	bin, args := p.GetExecConfig()
	if bin != "cursor" {
		t.Errorf("unexpected bin: %s", bin)
	}
	if len(args) < 2 || args[0] != "--model" || args[1] != "claude-sonnet" {
		t.Errorf("expected --model claude-sonnet in args, got %v", args)
	}
}
