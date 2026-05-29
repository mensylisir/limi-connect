package doctor

import (
	"context"
	"path/filepath"
	"testing"
)

func TestWorkspaceCheck(t *testing.T) {
	dir := t.TempDir()
	c := &WorkspaceCheck{Dir: dir}
	res := c.Check(context.Background())
	if !res.Passed {
		t.Fatalf("expected pass for valid dir, got: %s", res.Message)
	}

	c2 := &WorkspaceCheck{Dir: ""}
	res2 := c2.Check(context.Background())
	if res2.Passed {
		t.Fatal("expected fail for empty dir")
	}
}

func TestLogDirCheck(t *testing.T) {
	dir := t.TempDir()
	c := &LogDirCheck{Dir: dir}
	res := c.Check(context.Background())
	if !res.Passed {
		t.Fatalf("expected pass, got: %s", res.Message)
	}

	c2 := &LogDirCheck{Dir: ""}
	res2 := c2.Check(context.Background())
	if !res2.Passed || res2.Message != "using default" {
		t.Fatalf("expected pass with default, got: %+v", res2)
	}
}

func TestDatabaseCheck(t *testing.T) {
	dir := t.TempDir()
	c := &DatabaseCheck{DSN: "file:" + filepath.Join(dir, "test.db")}
	res := c.Check(context.Background())
	if !res.Passed {
		t.Fatalf("expected pass, got: %s", res.Message)
	}

	c2 := &DatabaseCheck{DSN: ""}
	res2 := c2.Check(context.Background())
	if !res2.Passed || res2.Message != "memory mode" {
		t.Fatalf("expected pass for memory, got: %+v", res2)
	}
}

func TestAgentBinaryCheck(t *testing.T) {
	c := &AgentBinaryCheck{Agents: []string{"go"}}
	res := c.Check(context.Background())
	if !res.Passed {
		t.Fatalf("expected go to be found, got: %s", res.Message)
	}

	c2 := &AgentBinaryCheck{Agents: []string{"nonexistent-binary-12345"}}
	res2 := c2.Check(context.Background())
	if res2.Passed {
		t.Fatal("expected fail for missing binary")
	}
}

func TestDoctor_Run(t *testing.T) {
	dir := t.TempDir()
	d := NewDoctor()
	d.AddDefaults(&Config{
		AgentBinaries: []string{"go"},
		WorkspaceDir:  dir,
		LogDir:        dir,
		DatabaseDSN:   "",
	})

	results := d.Run(context.Background())
	if len(results) != 4 {
		t.Fatalf("expected 4 results, got %d", len(results))
	}

	if !AllPassed(results) {
		for _, r := range results {
			if !r.Passed {
				t.Logf("FAIL: %s - %s", r.Name, r.Message)
			}
		}
		t.Fatal("not all checks passed")
	}
}

func TestAllPassed(t *testing.T) {
	if !AllPassed([]CheckResult{{Passed: true}, {Passed: true}}) {
		t.Fatal("expected all passed")
	}
	if AllPassed([]CheckResult{{Passed: true}, {Passed: false}}) {
		t.Fatal("expected not all passed")
	}
}

func TestDoctor_Register(t *testing.T) {
	d := NewDoctor()
	d.Register(&WorkspaceCheck{Dir: "/tmp"})
	if len(d.checks) != 1 {
		t.Fatalf("expected 1 check, got %d", len(d.checks))
	}
}
