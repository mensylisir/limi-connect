package providers

import (
	"github.com/limi/limi-connect/internal/adapter"
	"github.com/limi/limi-connect/internal/config"
)

func init() {
	adapter.Register("shell", func(pat config.AgentPattern) adapter.AgentAdapter {
		return &ShellProvider{patterns: pat}
	})
	adapter.Register("bash", func(pat config.AgentPattern) adapter.AgentAdapter {
		return &ShellProvider{patterns: pat}
	})
}

// ShellProvider adapts raw shell execution.
type ShellProvider struct {
	patterns config.AgentPattern
	model    string
	mode     string
}

func (p *ShellProvider) Name() string { return p.patterns.Name }
func (p *ShellProvider) Probe() error { return nil }
func (p *ShellProvider) SetModel(model string) { p.model = model }
func (p *ShellProvider) GetModel() string      { return p.model }
func (p *ShellProvider) SetMode(mode string)   { p.mode = mode }
func (p *ShellProvider) GetMode() string        { return p.mode }
func (p *ShellProvider) GetExecConfig() (string, []string) {
	return p.patterns.ExecBin, p.patterns.ExecArgs
}
func (p *ShellProvider) MatchApproval(output string, patterns []string) bool {
	return false // Shell never requests approval
}
func (p *ShellProvider) MatchError(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.ErrorPatterns))
}
func (p *ShellProvider) IsPrompt(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.PromptPatterns))
}
