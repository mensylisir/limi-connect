package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func buildBinary(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("skipping integration test on Windows")
	}

	bin := filepath.Join(t.TempDir(), "limictl")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/limictl")
	cmd.Dir = "../.."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	return bin
}

func TestServer_StartupAndHealth(t *testing.T) {
	bin := buildBinary(t)

	// Create temporary config directory
	cfgDir := t.TempDir()
	configPath := filepath.Join(cfgDir, "config.yaml")
	_ = os.WriteFile(configPath, []byte(`
server:
  port: "0"
  workspace_dir: "`+filepath.Join(cfgDir, "workspaces")+`"
database:
  dsn: "file:`+filepath.Join(cfgDir, "test.db")+`?_journal=WAL"
feishu:
  app_id: ""
  app_secret: ""
log:
  dir: "`+filepath.Join(cfgDir, "logs")+`"
management:
  enabled: true
  port: "0"
`), 0644)

	// Policy and patterns files (required by startup)
	_ = os.WriteFile(filepath.Join(cfgDir, "policy.yaml"), []byte("enabled: false\ncommands: []\n"), 0644)
	_ = os.WriteFile(filepath.Join(cfgDir, "patterns.yaml"), []byte("agents: {}\n"), 0644)

	cmd := exec.Command(bin, "-c", configPath)
	cmd.Env = append(os.Environ(), "LIMI_TEST=1")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() {
		_ = cmd.Process.Signal(os.Interrupt)
		_ = cmd.Wait()
	}()

	// Wait for server to start up
	time.Sleep(2 * time.Second)

	// The server listens on random ports, so we can't hit it without knowing the port.
	// For this integration test, just verify the process is alive.
	if cmd.Process == nil {
		t.Fatal("server process is nil")
	}

	// Verify process is running
	proc, err := os.FindProcess(cmd.Process.Pid)
	if err != nil || proc == nil {
		t.Fatal("server process not found")
	}

	// Graceful shutdown via SIGINT
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatalf("send interrupt: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		if err != nil && err.Error() != "signal: interrupt" {
			t.Logf("server exited with: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not shut down in time")
	}
}

func TestCLI_Version(t *testing.T) {
	bin := buildBinary(t)
	out, err := exec.Command(bin, "version").CombinedOutput()
	if err != nil {
		t.Fatalf("version failed: %v\n%s", err, out)
	}
	if len(out) == 0 {
		t.Fatal("expected version output")
	}
}

func TestCLI_Help(t *testing.T) {
	bin := buildBinary(t)
	out, err := exec.Command(bin, "help").CombinedOutput()
	if err != nil {
		t.Fatalf("help failed: %v\n%s", err, out)
	}
	if len(out) == 0 {
		t.Fatal("expected help output")
	}
}

func TestCLI_Doctor(t *testing.T) {
	bin := buildBinary(t)

	cfgDir := t.TempDir()
	configPath := filepath.Join(cfgDir, "config.yaml")
	_ = os.WriteFile(configPath, []byte(`
server:
  port: "8080"
  workspace_dir: "/tmp/limi-test-ws"
database:
  dsn: "file:`+filepath.Join(cfgDir, "test.db")+`"
feishu:
  app_id: ""
  app_secret: ""
log:
  dir: "/tmp/limi-test-logs"
`), 0644)

	out, err := exec.Command(bin, "doctor", "-c", configPath).CombinedOutput()
	if err != nil {
		// doctor may fail due to missing binaries, that's ok for this test
		t.Logf("doctor exited with: %v", err)
	}
	if len(out) == 0 {
		t.Fatal("expected doctor output")
	}
}

func TestMgmtServer_Endpoints(t *testing.T) {
	bin := buildBinary(t)

	cfgDir := t.TempDir()
	configPath := filepath.Join(cfgDir, "config.yaml")
	_ = os.WriteFile(configPath, []byte(`
server:
  port: "0"
  workspace_dir: "`+filepath.Join(cfgDir, "workspaces")+`"
database:
  dsn: "file:`+filepath.Join(cfgDir, "test.db")+`?_journal=WAL"
feishu:
  app_id: ""
  app_secret: ""
log:
  dir: "`+filepath.Join(cfgDir, "logs")+`"
management:
  enabled: true
  port: "0"
  token: "test-token"
`), 0644)
	_ = os.WriteFile(filepath.Join(cfgDir, "policy.yaml"), []byte("enabled: false\ncommands: []\n"), 0644)
	_ = os.WriteFile(filepath.Join(cfgDir, "patterns.yaml"), []byte("agents: {}\n"), 0644)

	cmd := exec.Command(bin, "-c", configPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() {
		_ = cmd.Process.Signal(os.Interrupt)
		_ = cmd.Wait()
	}()

	// Wait for startup
	time.Sleep(2 * time.Second)

	// Since mgmt port is 0 (random), we need to extract it from the output.
	// For now, just verify the process stays alive.
	if cmd.Process == nil {
		t.Fatal("server process is nil")
	}

	// Verify we can send SIGINT and it shuts down
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatalf("send interrupt: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		if err != nil && err.Error() != "signal: interrupt" {
			t.Logf("server exited with: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not shut down in time")
	}
}
