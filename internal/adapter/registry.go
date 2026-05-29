package adapter

import (
	"fmt"

	"github.com/limi/limi-connect/internal/config"
)

// Factory creates an AgentAdapter from pattern configuration.
type Factory func(patterns config.AgentPattern) AgentAdapter

var registry = make(map[string]Factory)

// Register adds a provider factory. Panics on duplicate name.
func Register(name string, f Factory) {
	if _, ok := registry[name]; ok {
		panic("adapter: duplicate registration: " + name)
	}
	registry[name] = f
}

// Names returns all registered provider names.
func Names() []string {
	out := make([]string, 0, len(registry))
	for n := range registry {
		out = append(out, n)
	}
	return out
}

// New creates an adapter by looking up the provider registry.
// Falls back to patterns.Agents key if exact match not found.
func New(agentType string, patterns *config.PatternsConfig) (AgentAdapter, error) {
	if patterns == nil {
		return nil, fmt.Errorf("patterns config is nil")
	}
	f, ok := registry[agentType]
	if !ok {
		return nil, fmt.Errorf("unsupported agent type: %s", agentType)
	}
	pat := patterns.Agents[agentType]
	return f(pat), nil
}
