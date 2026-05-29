// Package platform defines the messaging-platform abstraction.
//
// Following cc-connect rule #1: no hardcoded platform names in core packages.
// Platforms register themselves via init() and are created by name from config.
package platform

import "context"

// Platform is a messaging-platform adapter (e.g. Feishu/Lark, Telegram, Discord).
type Platform interface {
	// Name returns the platform identifier.
	Name() string
	// Start begins receiving messages.
	Start(ctx context.Context) error
	// Stop shuts the platform down.
	Stop() error
}

// Registry holds platform factories.
var registry = make(map[string]Factory)

// Factory creates a Platform instance from an opaque options map.
type Factory func(opts map[string]string) Platform

// Register adds a platform factory. Panics on duplicate name.
func Register(name string, f Factory) {
	if _, ok := registry[name]; ok {
		panic("platform: duplicate registration: " + name)
	}
	registry[name] = f
}

// Create instantiates a platform by name. Returns nil if unknown.
func Create(name string, opts map[string]string) Platform {
	if f, ok := registry[name]; ok {
		return f(opts)
	}
	return nil
}

// Names returns all registered platform names.
func Names() []string {
	out := make([]string, 0, len(registry))
	for n := range registry {
		out = append(out, n)
	}
	return out
}
