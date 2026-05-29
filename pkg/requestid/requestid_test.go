package requestid

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFromContext_Missing(t *testing.T) {
	if FromContext(context.Background()) != "" {
		t.Error("expected empty string for missing request ID")
	}
}

func TestNewContext(t *testing.T) {
	ctx := NewContext(context.Background(), "abc-123")
	if FromContext(ctx) != "abc-123" {
		t.Error("expected request ID to be stored in context")
	}
}

func TestGenerate(t *testing.T) {
	id := Generate()
	if len(id) != 16 {
		t.Errorf("expected 16-char hex ID, got %d", len(id))
	}
	id2 := Generate()
	if id == id2 {
		t.Error("expected unique IDs")
	}
}

func TestMiddleware_Extract(t *testing.T) {
	var captured string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = FromContext(r.Context())
		w.WriteHeader(200)
	})
	mw := Middleware(next)

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set(HeaderName, "incoming-id")
	rr := httptest.NewRecorder()
	mw.ServeHTTP(rr, req)

	if captured != "incoming-id" {
		t.Errorf("expected 'incoming-id', got %q", captured)
	}
	if rr.Header().Get(HeaderName) != "incoming-id" {
		t.Errorf("expected response header echo")
	}
}

func TestMiddleware_Generate(t *testing.T) {
	var captured string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = FromContext(r.Context())
		w.WriteHeader(200)
	})
	mw := Middleware(next)

	req := httptest.NewRequest("GET", "/", nil)
	rr := httptest.NewRecorder()
	mw.ServeHTTP(rr, req)

	if captured == "" {
		t.Error("expected generated request ID")
	}
	if rr.Header().Get(HeaderName) == "" {
		t.Error("expected response header with generated ID")
	}
}
