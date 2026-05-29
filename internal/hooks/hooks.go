package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os/exec"
	"sync"
	"time"

	"github.com/limi/limi-connect/internal/metrics"
)

// Event represents a lifecycle event that can trigger hooks.
type Event string

const (
	EventMessage    Event = "message"
	EventSession    Event = "session"
	EventCron       Event = "cron"
	EventPermission Event = "permission"
	EventError      Event = "error"
)

// Action represents the type of action a hook performs.
type Action string

const (
	ActionShell   Action = "shell"
	ActionWebhook Action = "webhook"
)

// Hook defines a single hook rule.
type Hook struct {
	On      Event
	Action  Action
	Command string
}

// Hooks manages registered lifecycle hooks and dispatches events.
// Hooks execute asynchronously and are fail-open — panics or errors in
// a hook do not affect the core message flow.
type Hooks struct {
	hooks map[Event][]Hook
	mu    sync.RWMutex
}

// New creates a Hooks dispatcher from a slice of hook rules.
func New(hooks []Hook) *Hooks {
	h := &Hooks{hooks: make(map[Event][]Hook)}
	for _, hook := range hooks {
		h.hooks[hook.On] = append(h.hooks[hook.On], hook)
	}
	return h
}

// Fire triggers all hooks registered for the given event.
// Each hook runs in its own goroutine with panic recovery.
func (h *Hooks) Fire(ctx context.Context, event Event, payload map[string]string) {
	if h == nil {
		return
	}
	h.mu.RLock()
	list := h.hooks[event]
	h.mu.RUnlock()

	for _, hook := range list {
		metrics.HookFires.Inc()
		go h.run(ctx, hook, payload)
	}
}

func (h *Hooks) run(ctx context.Context, hook Hook, payload map[string]string) {
	defer func() {
		if r := recover(); r != nil {
			metrics.HookErrors.Inc()
			slog.Error("hook panic recovered", "event", hook.On, "panic", r)
		}
	}()

	switch hook.Action {
	case ActionShell:
		h.runShell(ctx, hook, payload)
	case ActionWebhook:
		h.runWebhook(ctx, hook, payload)
	default:
		slog.Warn("unknown hook action", "action", hook.Action)
	}
}

func (h *Hooks) runShell(ctx context.Context, hook Hook, payload map[string]string) {
	cmd := exec.CommandContext(ctx, "sh", "-c", hook.Command)
	for k, v := range payload {
		cmd.Env = append(cmd.Environ(), fmt.Sprintf("HOOK_%s=%s", k, v))
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		metrics.HookErrors.Inc()
		slog.Error("hook shell failed", "event", hook.On, "error", err, "output", string(out))
	}
}

func (h *Hooks) runWebhook(_ context.Context, hook Hook, payload map[string]string) {
	data, err := json.Marshal(payload)
	if err != nil {
		slog.Error("hook webhook marshal failed", "event", hook.On, "error", err)
		return
	}

	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest("POST", hook.Command, bytes.NewReader(data))
	if err != nil {
		slog.Error("hook webhook request failed", "event", hook.On, "error", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		slog.Error("hook webhook post failed", "event", hook.On, "error", err)
		return
	}
	defer resp.Body.Close()
}
