package providers

import (
	"github.com/limi/limi-connect/internal/adapter"
	"github.com/limi/limi-connect/internal/config"
)

func init() {
	adapter.Register("codex", func(pat config.AgentPattern) adapter.AgentAdapter {
		return &CodexProvider{patterns: pat}
	})
}

// CodexProvider adapts the OpenAI Codex CLI.
type CodexProvider struct {
	patterns config.AgentPattern
	model    string
	mode     string
}

func (p *CodexProvider) Name() string { return p.patterns.Name }
func (p *CodexProvider) Probe() error   { return nil }
func (p *CodexProvider) SetModel(model string) { p.model = model }
func (p *CodexProvider) GetModel() string      { return p.model }
func (p *CodexProvider) SetMode(mode string)   { p.mode = mode }
func (p *CodexProvider) GetMode() string        { return p.mode }
func (p *CodexProvider) GetExecConfig() (string, []string) {
	bin := p.patterns.ExecBin
	if bin == "" {
		bin = "codex"
	}
	args := append([]string(nil), p.patterns.ExecArgs...)
	if p.model != "" {
		args = append([]string{"--model", p.model}, args...)
	}
	return bin, args
}
func (p *CodexProvider) MatchApproval(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.ApprovalPatterns))
}
func (p *CodexProvider) MatchError(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.ErrorPatterns))
}
func (p *CodexProvider) IsPrompt(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.PromptPatterns))
}
