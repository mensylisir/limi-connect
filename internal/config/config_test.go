package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig_CreatesDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.Server.Port != "8080" {
		t.Errorf("expected default port 8080, got %s", cfg.Server.Port)
	}
	if cfg.Server.WorkspaceDir != "./workspaces" {
		t.Errorf("expected default workspace dir from embedded YAML, got %s", cfg.Server.WorkspaceDir)
	}
	if cfg.Log.MaxSize != 100 {
		t.Errorf("expected default max_size 100, got %d", cfg.Log.MaxSize)
	}
	if cfg.Log.MaxBackups != 5 {
		t.Errorf("expected default max_backups 5, got %d", cfg.Log.MaxBackups)
	}
}

func TestLoadConfig_ExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := []byte(`
server:
  port: "9090"
  workspace_dir: "/tmp/ws"
database:
  dsn: "file:/tmp/test.db"
`)
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.Server.Port != "9090" {
		t.Errorf("expected port 9090, got %s", cfg.Server.Port)
	}
	if cfg.Server.WorkspaceDir != "/tmp/ws" {
		t.Errorf("expected workspace /tmp/ws, got %s", cfg.Server.WorkspaceDir)
	}
}

func TestLoadPolicy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "policy.yaml")
	content := []byte(`
enabled: true
commands:
  - pattern: "rm -rf /"
    action: block
    requires_approval: true
path_sandbox:
  enabled: true
  forbidden_prefixes:
    - /etc
`)
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatal(err)
	}

	p, err := LoadPolicy(path)
	if err != nil {
		t.Fatalf("LoadPolicy failed: %v", err)
	}
	if !p.Enabled {
		t.Error("expected policy enabled")
	}
	if len(p.Commands) != 1 {
		t.Fatalf("expected 1 command rule, got %d", len(p.Commands))
	}
	if p.Commands[0].Pattern != "rm -rf /" {
		t.Errorf("unexpected pattern: %s", p.Commands[0].Pattern)
	}
	if !p.PathSandbox.Enabled || len(p.PathSandbox.ForbiddenPrefixes) != 1 {
		t.Error("unexpected path sandbox config")
	}
}

func TestLoadPatterns(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "patterns.yaml")
	content := []byte(`
agents:
  claude:
    name: "Claude"
    exec_bin: "claude"
    exec_args: ["--dangerously-skip-permissions"]
    approval_patterns: ["requires_permission"]
`)
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatal(err)
	}

	p, err := LoadPatterns(path)
	if err != nil {
		t.Fatalf("LoadPatterns failed: %v", err)
	}
	if len(p.Agents) != 1 {
		t.Fatalf("expected 1 agent pattern, got %d", len(p.Agents))
	}
	claude, ok := p.Agents["claude"]
	if !ok {
		t.Fatal("expected 'claude' agent pattern")
	}
	if claude.ExecBin != "claude" {
		t.Errorf("unexpected exec_bin: %s", claude.ExecBin)
	}
	if len(claude.ExecArgs) != 1 {
		t.Errorf("unexpected exec_args: %v", claude.ExecArgs)
	}
}

func TestLoadConfig_InvalidYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("not: valid: yaml: ["), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadConfig(path)
	if err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestLoadPolicy_MissingFile(t *testing.T) {
	_, err := LoadPolicy("/nonexistent/path/policy.yaml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadPatterns_MissingFile(t *testing.T) {
	_, err := LoadPatterns("/nonexistent/path/patterns.yaml")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{
			name: "valid config",
			cfg: Config{
				Server:   ServerConfig{Port: "8080", WorkspaceDir: "/tmp/ws"},
				Database: DatabaseConfig{DSN: "file:/tmp/db"},
				Log:      LogConfig{Dir: "/tmp/log", MaxSize: 100, MaxBackups: 5},
				Patterns: PatternsConfig{Agents: map[string]AgentPattern{"shell": {Name: "shell"}}},
			},
			wantErr: false,
		},
		{
			name: "missing port",
			cfg: Config{
				Server:   ServerConfig{Port: ""},
				Database: DatabaseConfig{DSN: "file:/tmp/db"},
			},
			wantErr: true,
		},
		{
			name: "missing database DSN",
			cfg: Config{
				Server: ServerConfig{Port: "8080"},
				Log:    LogConfig{Dir: "/tmp/log"},
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestInterpolateEnvVars(t *testing.T) {
	os.Setenv("LIMI_TEST_PORT", "9999")
	os.Setenv("LIMI_TEST_SECRET", "mysecret")
	defer os.Unsetenv("LIMI_TEST_PORT")
	defer os.Unsetenv("LIMI_TEST_SECRET")

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "simple placeholder",
			input:    "port: ${LIMI_TEST_PORT}",
			expected: "port: 9999",
		},
		{
			name:     "placeholder with default used",
			input:    "host: ${LIMI_UNSET_HOST:localhost}",
			expected: "host: localhost",
		},
		{
			name:     "placeholder with default overridden by env",
			input:    "secret: ${LIMI_TEST_SECRET:defaultvalue}",
			expected: "secret: mysecret",
		},
		{
			name:     "multiple placeholders",
			input:    "server: ${LIMI_TEST_HOST:0.0.0.0}:${LIMI_TEST_PORT}",
			expected: "server: 0.0.0.0:9999",
		},
		{
			name:     "empty default",
			input:    "token: ${LIMI_UNSET:}",
			expected: "token: ",
		},
		{
			name:     "no placeholder passthrough",
			input:    "plain: value",
			expected: "plain: value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(interpolateEnvVars([]byte(tt.input)))
			if got != tt.expected {
				t.Errorf("interpolateEnvVars() = %q, want %q", got, tt.expected)
			}
		})
	}
}

func TestLoadConfig_EnvironmentVariables(t *testing.T) {
	os.Setenv("LIMI_CFG_PORT", "7777")
	os.Setenv("LIMI_CFG_DB", "file:/tmp/env.db")
	defer os.Unsetenv("LIMI_CFG_PORT")
	defer os.Unsetenv("LIMI_CFG_DB")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := []byte(`
server:
  port: "${LIMI_CFG_PORT}"
  workspace_dir: "/tmp/ws"
database:
  dsn: "${LIMI_CFG_DB}"
`)
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.Server.Port != "7777" {
		t.Errorf("expected port 7777, got %s", cfg.Server.Port)
	}
	if cfg.Database.DSN != "file:/tmp/env.db" {
		t.Errorf("expected dsn file:/tmp/env.db, got %s", cfg.Database.DSN)
	}
}

func TestLoadPolicy_EnvironmentVariables(t *testing.T) {
	os.Setenv("LIMI_POLICY_PATTERN", "rm -rf /")
	defer os.Unsetenv("LIMI_POLICY_PATTERN")

	dir := t.TempDir()
	path := filepath.Join(dir, "policy.yaml")
	content := []byte(`
enabled: true
commands:
  - pattern: "${LIMI_POLICY_PATTERN}"
    action: block
`)
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatal(err)
	}

	p, err := LoadPolicy(path)
	if err != nil {
		t.Fatalf("LoadPolicy failed: %v", err)
	}
	if len(p.Commands) != 1 || p.Commands[0].Pattern != "rm -rf /" {
		t.Errorf("unexpected pattern: %v", p.Commands)
	}
}
