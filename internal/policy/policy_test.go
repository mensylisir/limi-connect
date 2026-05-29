package policy

import (
	"testing"

	"github.com/limi/limi-connect/internal/config"
)

func TestNormalize(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"git   push", "git push"},
		{"GIT PUSH", "git push"},
		{" rm  -rf  /tmp ", "rm -rf /tmp"},
	}

	for _, tc := range tests {
		got := Normalize(tc.input)
		if got != tc.expected {
			t.Errorf("Normalize(%q) = %q, expected %q", tc.input, got, tc.expected)
		}
	}
}

func TestInterceptor_CheckCommand(t *testing.T) {
	cfg := &config.PolicyConfig{
		Enabled: true,
		Commands: []config.CommandRule{
			{Pattern: "^git\\s+push", Action: "block", RequiresApproval: true, Description: "git push"},
			{Pattern: "^rm\\s+-rf", Action: "block", RequiresApproval: true, Description: "rm -rf"},
			{Pattern: "^sudo", Action: "audit", RequiresApproval: false, Description: "sudo"},
		},
	}

	i, err := NewInterceptor(cfg)
	if err != nil {
		t.Fatalf("new interceptor: %v", err)
	}

	tests := []struct {
		cmd            string
		expectAllowed  bool
		expectApproval bool
	}{
		{"git push", false, true},
		{"git   push origin main", false, true},
		{"GIT PUSH", false, true},
		{"rm -rf /tmp", false, true},
		{"sudo ls", true, false},
		{"echo hello", true, false},
	}

	for _, tc := range tests {
		res := i.CheckCommand(tc.cmd)
		if res.Allowed != tc.expectAllowed {
			t.Errorf("CheckCommand(%q) Allowed=%v, expected=%v", tc.cmd, res.Allowed, tc.expectAllowed)
		}
		if res.RequiresApproval != tc.expectApproval {
			t.Errorf("CheckCommand(%q) RequiresApproval=%v, expected=%v", tc.cmd, res.RequiresApproval, tc.expectApproval)
		}
	}
}

func TestInterceptor_CheckPath(t *testing.T) {
	cfg := &config.PolicyConfig{
		PathSandbox: config.PathSandbox{
			Enabled:           true,
			ForbiddenPrefixes: []string{"..", "/etc"},
		},
	}

	i, _ := NewInterceptor(cfg)

	tests := []struct {
		ws         string
		target     string
		expectTrue bool
	}{
		{"/tmp/ws", "/tmp/ws/file", true},
		{"/tmp/ws", "/tmp/ws/../etc/passwd", false},
		{"/tmp/ws", "/etc/passwd", false},
	}

	for _, tc := range tests {
		res := i.CheckPath(tc.ws, tc.target)
		if res.Allowed != tc.expectTrue {
			t.Errorf("CheckPath(%q, %q) Allowed=%v, expected=%v", tc.ws, tc.target, res.Allowed, tc.expectTrue)
		}
	}
}

func TestInterceptor_CheckOutputPatterns(t *testing.T) {
	cfg := &config.PolicyConfig{Enabled: true}
	i, _ := NewInterceptor(cfg)

	patterns := []string{"would you like me to", "shall i proceed"}
	res := i.CheckOutputPatterns("Would you like me to delete this file?", patterns)
	if res.Allowed || !res.RequiresApproval {
		t.Fatal("expected approval required")
	}

	res2 := i.CheckOutputPatterns("This is normal output", patterns)
	if !res2.Allowed {
		t.Fatal("expected allowed")
	}
}
