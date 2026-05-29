package adapter

import (
	"testing"

	"github.com/limi/limi-connect/internal/config"
)

func init() {
	// Register a test provider for coverage without importing providers package
	Register("test-agent", func(pat config.AgentPattern) AgentAdapter {
		return &testProvider{name: pat.Name}
	})
}

type testProvider struct {
	name  string
	model string
	mode  string
}

func (p *testProvider) Name() string { return p.name }
func (p *testProvider) Probe() error   { return nil }
func (p *testProvider) GetExecConfig() (string, []string) {
	return "echo", []string{"hello"}
}
func (p *testProvider) SetModel(model string) { p.model = model }
func (p *testProvider) GetModel() string       { return p.model }
func (p *testProvider) SetMode(mode string)   { p.mode = mode }
func (p *testProvider) GetMode() string        { return p.mode }
func (p *testProvider) MatchApproval(output string, patterns []string) bool {
	return output == "approval"
}
func (p *testProvider) MatchError(output string, patterns []string) bool {
	return output == "error"
}
func (p *testProvider) IsPrompt(output string, patterns []string) bool {
	return output == "prompt"
}

func TestRegistry_RegisterAndNew(t *testing.T) {
	patterns := &config.PatternsConfig{
		Agents: map[string]config.AgentPattern{
			"test-agent": {Name: "TestAgent"},
		},
	}

	adapt, err := New("test-agent", patterns)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if adapt.Name() != "TestAgent" {
		t.Errorf("unexpected name: %s", adapt.Name())
	}
}

func TestRegistry_UnsupportedType(t *testing.T) {
	patterns := &config.PatternsConfig{Agents: map[string]config.AgentPattern{}}
	_, err := New("unknown", patterns)
	if err == nil {
		t.Fatal("expected error for unsupported agent type")
	}
}

func TestRegistry_NilPatterns(t *testing.T) {
	_, err := New("test-agent", nil)
	if err == nil {
		t.Fatal("expected error for nil patterns")
	}
}

func TestTestProvider_Matching(t *testing.T) {
	p := &testProvider{}
	if !p.MatchApproval("approval", nil) {
		t.Error("expected approval match")
	}
	if p.MatchApproval("other", nil) {
		t.Error("expected no approval match")
	}
	if !p.MatchError("error", nil) {
		t.Error("expected error match")
	}
	if !p.IsPrompt("prompt", nil) {
		t.Error("expected prompt match")
	}
}
