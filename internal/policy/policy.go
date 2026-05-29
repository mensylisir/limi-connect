package policy

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/limi/limi-connect/internal/config"
)

// Interceptor 策略拦截器
type Interceptor struct {
	cfg     *config.PolicyConfig
	cmdRules []compiledRule
}

type compiledRule struct {
	config.CommandRule
	re *regexp.Regexp
}

// Result 拦截结果
type Result struct {
	Allowed          bool
	RequiresApproval bool
	Action           string
	Reason           string
}

// NewInterceptor 创建拦截器
func NewInterceptor(cfg *config.PolicyConfig) (*Interceptor, error) {
	i := &Interceptor{cfg: cfg}
	for _, r := range cfg.Commands {
		re, err := regexp.Compile(r.Pattern)
		if err != nil {
			return nil, fmt.Errorf("invalid pattern %q: %w", r.Pattern, err)
		}
		i.cmdRules = append(i.cmdRules, compiledRule{CommandRule: r, re: re})
	}
	return i, nil
}

// Normalize 标准化命令：转小写 + 合并多空格
func Normalize(cmd string) string {
	cmd = strings.ToLower(cmd)
	return strings.Join(strings.Fields(cmd), " ")
}

// CheckCommand 检查命令是否需要拦截
func (i *Interceptor) CheckCommand(cmd string) Result {
	if !i.cfg.Enabled {
		return Result{Allowed: true}
	}

	normalized := Normalize(cmd)

	for _, rule := range i.cmdRules {
		if rule.re.MatchString(normalized) {
			return Result{
				Allowed:          rule.Action == "audit" || rule.Action == "allow",
				RequiresApproval: rule.RequiresApproval,
				Action:           rule.Action,
				Reason:           rule.Description,
			}
		}
	}

	return Result{Allowed: true}
}

// CheckPath 检查路径是否在沙箱内
func (i *Interceptor) CheckPath(wsRoot, target string) Result {
	if !i.cfg.PathSandbox.Enabled {
		return Result{Allowed: true}
	}

	cleanTarget := filepath.Clean(target)
	cleanRoot := filepath.Clean(wsRoot)

	// 检查是否以 Workspace 为前缀
	if !strings.HasPrefix(cleanTarget, cleanRoot) {
		// 允许绝对路径在 Workspace 内的情况
		absTarget, err := filepath.Abs(cleanTarget)
		if err != nil {
			return Result{Allowed: false, Reason: "无法解析路径"}
		}
		absRoot, _ := filepath.Abs(cleanRoot)
		if !strings.HasPrefix(absTarget, absRoot) {
			return Result{Allowed: false, Reason: "路径逃逸: " + cleanTarget}
		}
	}

	// 检查是否包含禁止前缀
	for _, prefix := range i.cfg.PathSandbox.ForbiddenPrefixes {
		if strings.Contains(cleanTarget, prefix) {
			return Result{Allowed: false, Reason: "禁止的路径前缀: " + prefix}
		}
	}

	return Result{Allowed: true}
}

// CheckOutputPatterns 检查 Agent 输出是否需要审批
func (i *Interceptor) CheckOutputPatterns(output string, patterns []string) Result {
	lower := strings.ToLower(output)
	for _, p := range patterns {
		re, err := regexp.Compile("(?i)" + p)
		if err != nil {
			continue
		}
		if re.MatchString(lower) {
			return Result{
				Allowed:          false,
				RequiresApproval: true,
				Action:           "block",
				Reason:           "Agent 输出触发审批模式: " + p,
			}
		}
	}
	return Result{Allowed: true}
}
