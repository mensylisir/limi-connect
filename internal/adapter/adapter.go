// Package adapter defines the agent-provider abstraction.
//
// Following cc-connect rule #1: no hardcoded agent names in core packages.
// Providers register themselves via init() and are created by name from patterns.
//
// To ensure provider registration, import the providers package from application entry:
//   import _ "github.com/limi/limi-connect/internal/adapter/providers"
package adapter

// AgentAdapter is the interface that all agent providers must implement.
type AgentAdapter interface {
	Name() string
	Probe() error
	GetExecConfig() (bin string, args []string)
	SetModel(model string)
	GetModel() string
	SetMode(mode string)
	GetMode() string
	MatchApproval(output string, patterns []string) bool
	MatchError(output string, patterns []string) bool
	IsPrompt(output string, patterns []string) bool
}
