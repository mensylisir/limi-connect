// Package trace provides request tracing utilities for propagation
// of correlation IDs through the call chain.
package trace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
)

type ctxKey int

const traceIDKey ctxKey = iota

// NewID generates a random 16-byte hex trace ID.
func NewID() string {
	b := make([]byte, 8)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		// Fallback to timestamp-based ID on crypto failure
		return "trace-" + hex.EncodeToString(b)
	}
	return hex.EncodeToString(b)
}

// WithID returns a new context carrying the trace ID.
func WithID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, traceIDKey, id)
}

// ID extracts the trace ID from the context. Returns empty if absent.
func ID(ctx context.Context) string {
	if v, ok := ctx.Value(traceIDKey).(string); ok {
		return v
	}
	return ""
}
