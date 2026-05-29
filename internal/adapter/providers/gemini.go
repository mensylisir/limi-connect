package providers

import (
	"github.com/limi/limi-connect/internal/adapter"
	"github.com/limi/limi-connect/internal/config"
)

func init() {
	adapter.Register("gemini", func(pat config.AgentPattern) adapter.AgentAdapter {
		return &GeminiProvider{patterns: pat}
	})
}

// GeminiProvider adapts the Gemini CLI.
type GeminiProvider struct {
	patterns config.AgentPattern
	model    string
	mode     string
}

func (p *GeminiProvider) Name() string { return p.patterns.Name }
func (p *GeminiProvider) Probe() error { return nil }
func (p *GeminiProvider) SetModel(model string) { p.model = model }
func (p *GeminiProvider) GetModel() string      { return p.model }
func (p *GeminiProvider) SetMode(mode string)   { p.mode = mode }
func (p *GeminiProvider) GetMode() string        { return p.mode }
func (p *GeminiProvider) GetExecConfig() (string, []string) {
	return p.patterns.ExecBin, p.patterns.ExecArgs
}
func (p *GeminiProvider) MatchApproval(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.ApprovalPatterns))
}
func (p *GeminiProvider) MatchError(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.ErrorPatterns))
}
func (p *GeminiProvider) IsPrompt(output string, patterns []string) bool {
	return matchAny(output, defaultPatterns(patterns, p.patterns.PromptPatterns))
}
