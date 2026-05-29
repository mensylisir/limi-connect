package providers

import (
	"github.com/limi/limi-connect/internal/adapter"
	"github.com/limi/limi-connect/internal/config"
)

func init() {
	adapter.Register("claude", func(pat config.AgentPattern) adapter.AgentAdapter {
		return &ClaudeProvider{patterns: pat}
	})
}

// ClaudeProvider adapts the Claude Code CLI.
type ClaudeProvider struct {
	patterns config.AgentPattern
	model    string
	mode     string
}

func (p *ClaudeProvider) Name() string { return p.patterns.Name }
func (p *ClaudeProvider) Probe() error { return nil }
func (p *ClaudeProvider) SetModel(model string) { p.model = model }
func (p *ClaudeProvider) GetModel() string      { return p.model }
func (p *ClaudeProvider) SetMode(mode string)   { p.mode = mode }
func (p *ClaudeProvider) GetMode() string        { return p.mode }
func (p *ClaudeProvider) GetExecConfig() (string, []string) {
	bin := p.patterns.ExecBin
	if bin == "" {
		bin = "claude"
	}
	args := append([]string(nil), p.patterns.ExecArgs...)
	if p.model != "" {
		args = append([]string{"--model", p.model}, args...)
	}
	if p.mode != "" && p.mode != "default" {
		// Placeholder: Claude Code runtime mode switching is done via PTY command.
		// If the CLI grows a --mode flag, inject it here.
		_ = p.mode
	}
	return bin, args
}
func (p *ClaudeProvider) MatchApproval(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.ApprovalPatterns))
}
func (p *ClaudeProvider) MatchError(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.ErrorPatterns))
}
func (p *ClaudeProvider) IsPrompt(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.PromptPatterns))
}
