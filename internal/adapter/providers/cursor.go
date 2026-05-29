package providers

import (
	"github.com/limi/limi-connect/internal/adapter"
	"github.com/limi/limi-connect/internal/config"
)

func init() {
	adapter.Register("cursor", func(pat config.AgentPattern) adapter.AgentAdapter {
		return &CursorProvider{patterns: pat}
	})
}

// CursorProvider adapts the Cursor Agent CLI.
type CursorProvider struct {
	patterns config.AgentPattern
	model    string
	mode     string
}

func (p *CursorProvider) Name() string { return p.patterns.Name }
func (p *CursorProvider) Probe() error   { return nil }
func (p *CursorProvider) SetModel(model string) { p.model = model }
func (p *CursorProvider) GetModel() string      { return p.model }
func (p *CursorProvider) SetMode(mode string)   { p.mode = mode }
func (p *CursorProvider) GetMode() string        { return p.mode }
func (p *CursorProvider) GetExecConfig() (string, []string) {
	bin := p.patterns.ExecBin
	if bin == "" {
		bin = "cursor"
	}
	args := append([]string(nil), p.patterns.ExecArgs...)
	if p.model != "" {
		args = append([]string{"--model", p.model}, args...)
	}
	return bin, args
}
func (p *CursorProvider) MatchApproval(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.ApprovalPatterns))
}
func (p *CursorProvider) MatchError(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.ErrorPatterns))
}
func (p *CursorProvider) IsPrompt(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.PromptPatterns))
}
