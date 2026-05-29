// Package recover provides goroutine panic recovery utilities.
package recover

import (
	"fmt"
	"log/slog"
	"runtime/debug"
)

// Go starts fn in a new goroutine with panic recovery.
func Go(fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("goroutine panic recovered", "panic", r, "stack", string(debug.Stack()))
			}
		}()
		fn()
	}()
}

// GoNamed starts fn in a new goroutine with named panic recovery.
func GoNamed(name string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("goroutine panic recovered",
					"name", name,
					"panic", r,
					"stack", string(debug.Stack()),
				)
			}
		}()
		fn()
	}()
}

// RecoverFn returns a defer function that recovers from panics and logs them.
func RecoverFn(name string) func() {
	return func() {
		if r := recover(); r != nil {
			slog.Error("goroutine panic recovered",
				"name", name,
				"panic", r,
				"stack", string(debug.Stack()),
			)
		}
	}
}

// Must wraps a function that returns an error, logging any panic.
func Must(name string, fn func() error) error {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("panic recovered", "name", name, "panic", r, "stack", string(debug.Stack()))
		}
	}()
	return fn()
}

// Try executes fn and returns a formatted error if it panics.
func Try(fn func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	fn()
	return nil
}
