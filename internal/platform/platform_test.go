package platform

import (
	"context"
	"testing"
)

type stubPlatform struct{ name string }

func (s *stubPlatform) Name() string                      { return s.name }
func (s *stubPlatform) Start(ctx context.Context) error   { return nil }
func (s *stubPlatform) Stop() error                       { return nil }

func TestRegistry(t *testing.T) {
	Register("stub", func(opts map[string]string) Platform {
		return &stubPlatform{name: "stub"}
	})

	p := Create("stub", nil)
	if p == nil {
		t.Fatal("expected non-nil platform")
	}
	if p.Name() != "stub" {
		t.Errorf("unexpected name: %s", p.Name())
	}

	names := Names()
	found := false
	for _, n := range names {
		if n == "stub" {
			found = true
		}
	}
	if !found {
		t.Error("expected 'stub' in Names()")
	}
}

func TestCreate_Unknown(t *testing.T) {
	if Create("nosuch", nil) != nil {
		t.Error("expected nil for unknown platform")
	}
}
