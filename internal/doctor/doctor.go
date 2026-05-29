package doctor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CheckResult 检查结果
type CheckResult struct {
	Name    string
	Passed  bool
	Message string
}

// Checker 诊断检查器
type Checker interface {
	Name() string
	Check(ctx context.Context) CheckResult
}

// Doctor 诊断运行器
type Doctor struct {
	checks []Checker
}

// NewDoctor 创建诊断器
func NewDoctor() *Doctor {
	return &Doctor{}
}

// Register 注册检查器
func (d *Doctor) Register(c Checker) {
	d.checks = append(d.checks, c)
}

// AddDefaults 注册默认检查器
func (d *Doctor) AddDefaults(cfg *Config) {
	d.Register(&AgentBinaryCheck{Agents: cfg.AgentBinaries})
	d.Register(&WorkspaceCheck{Dir: cfg.WorkspaceDir})
	d.Register(&LogDirCheck{Dir: cfg.LogDir})
	d.Register(&DatabaseCheck{DSN: cfg.DatabaseDSN})
}

// Run 运行所有检查
func (d *Doctor) Run(ctx context.Context) []CheckResult {
	var results []CheckResult
	for _, c := range d.checks {
		results = append(results, c.Check(ctx))
	}
	return results
}

// AllPassed 检查是否全部通过
func AllPassed(results []CheckResult) bool {
	for _, r := range results {
		if !r.Passed {
			return false
		}
	}
	return true
}

// Config 诊断配置
type Config struct {
	AgentBinaries []string
	WorkspaceDir  string
	LogDir        string
	DatabaseDSN   string
}

// AgentBinaryCheck 检查 Agent 可执行文件
type AgentBinaryCheck struct {
	Agents []string
}

func (c *AgentBinaryCheck) Name() string { return "Agent Binary" }

func (c *AgentBinaryCheck) Check(_ context.Context) CheckResult {
	var missing []string
	for _, agent := range c.Agents {
		if _, err := exec.LookPath(agent); err != nil {
			missing = append(missing, agent)
		}
	}
	if len(missing) > 0 {
		return CheckResult{
			Name:    c.Name(),
			Passed:  false,
			Message: fmt.Sprintf("missing: %s", strings.Join(missing, ", ")),
		}
	}
	return CheckResult{Name: c.Name(), Passed: true, Message: "all agents found in PATH"}
}

// WorkspaceCheck 检查工作目录
type WorkspaceCheck struct {
	Dir string
}

func (c *WorkspaceCheck) Name() string { return "Workspace Directory" }

func (c *WorkspaceCheck) Check(_ context.Context) CheckResult {
	if c.Dir == "" {
		return CheckResult{Name: c.Name(), Passed: false, Message: "workspace dir not configured"}
	}
	if err := os.MkdirAll(c.Dir, 0755); err != nil {
		return CheckResult{Name: c.Name(), Passed: false, Message: fmt.Sprintf("cannot create: %v", err)}
	}
	info, err := os.Stat(c.Dir)
	if err != nil {
		return CheckResult{Name: c.Name(), Passed: false, Message: err.Error()}
	}
	if !info.IsDir() {
		return CheckResult{Name: c.Name(), Passed: false, Message: "not a directory"}
	}
	return CheckResult{Name: c.Name(), Passed: true, Message: c.Dir}
}

// LogDirCheck 检查日志目录
type LogDirCheck struct {
	Dir string
}

func (c *LogDirCheck) Name() string { return "Log Directory" }

func (c *LogDirCheck) Check(_ context.Context) CheckResult {
	if c.Dir == "" {
		return CheckResult{Name: c.Name(), Passed: true, Message: "using default"}
	}
	if err := os.MkdirAll(c.Dir, 0755); err != nil {
		return CheckResult{Name: c.Name(), Passed: false, Message: fmt.Sprintf("cannot create: %v", err)}
	}
	return CheckResult{Name: c.Name(), Passed: true, Message: c.Dir}
}

// DatabaseCheck 检查数据库
type DatabaseCheck struct {
	DSN string
}

func (c *DatabaseCheck) Name() string { return "Database" }

func (c *DatabaseCheck) Check(_ context.Context) CheckResult {
	if c.DSN == "" {
		return CheckResult{Name: c.Name(), Passed: true, Message: "memory mode"}
	}
	// 解析文件路径检查目录可写
	dir := filepath.Dir(c.DSN)
	if strings.HasPrefix(c.DSN, "file:") {
		dir = filepath.Dir(strings.TrimPrefix(c.DSN, "file:"))
	}
	if dir != "." && dir != "/" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return CheckResult{Name: c.Name(), Passed: false, Message: fmt.Sprintf("cannot create dir: %v", err)}
		}
	}
	return CheckResult{Name: c.Name(), Passed: true, Message: dir}
}
