package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"gopkg.in/yaml.v3"
)

// Config 全局配置
type Config struct {
	Server          ServerConfig    `yaml:"server"`
	Platform        string          `yaml:"platform"`
	Feishu          FeishuConfig    `yaml:"feishu"`
	Slack           SlackConfig     `yaml:"slack"`
	DingTalk        DingTalkConfig  `yaml:"dingtalk"`
	Discord         DiscordConfig   `yaml:"discord"`
	WeCom           WeComConfig     `yaml:"wecom"`
	Telegram        TelegramConfig  `yaml:"telegram"`
	Database        DatabaseConfig  `yaml:"database"`
	Policy          PolicyConfig    `yaml:"policy"`
	Patterns        PatternsConfig  `yaml:"patterns"`
	Log             LogConfig       `yaml:"log"`
	Webhook         WebhookConfig   `yaml:"webhook"`
	Mgmt            MgmtConfig      `yaml:"management"`
	Hooks           []HookConfig    `yaml:"hooks"`
	ResetOnIdleMins int             `yaml:"reset_on_idle_mins"`
	QueueDepth      int             `yaml:"queue_depth"` // 会话命令队列最大深度（默认5）
	Projects        []ProjectConfig `yaml:"projects"`
	AttachmentSend  bool            `yaml:"attachment_send"` // 自动发送会话生成的文件到 IM
	RateLimitRPS    float64         `yaml:"rate_limit_rps"`   // 每用户每秒请求限制（默认10）
	RateLimitBurst  int             `yaml:"rate_limit_burst"` // 每用户令牌桶容量（默认30）
	IdleTimeoutMins    int             `yaml:"idle_timeout_mins"`    // Agent空闲超时分钟数（默认120，0禁用）
	OutputKeepDays     int             `yaml:"output_keep_days"`     // 输出记录保留天数（默认30，0禁用）
	MaxSessionsPerUser int             `yaml:"max_sessions_per_user"` // 每用户最大会话数（默认50，0=无限制）
	Providers       []ProviderConfig `yaml:"providers"`
	Display         DisplayConfig    `yaml:"display"`
}

type ProjectConfig struct {
	Name            string            `yaml:"name"`
	WorkspaceDir    string            `yaml:"workspace_dir"`
	AdminFrom       string            `yaml:"admin_from"`
	ResetOnIdleMins int               `yaml:"reset_on_idle_mins"`
	RunAsUser       string            `yaml:"run_as_user"`
	Env             map[string]string `yaml:"env"` // 项目级环境变量
}

type WebhookConfig struct {
	Enabled bool   `yaml:"enabled"`
	Port    string `yaml:"port"`
	Token   string `yaml:"token"`
}

type MgmtConfig struct {
	Enabled bool   `yaml:"enabled"`
	Port    string `yaml:"port"`
	Token   string `yaml:"token"`
}

type ServerConfig struct {
	Port         string `yaml:"port"`
	WorkspaceDir string `yaml:"workspace_dir"`
	TLSCert      string `yaml:"tls_cert"`
	TLSKey       string `yaml:"tls_key"`
}

type FeishuConfig struct {
	AppID      string `yaml:"app_id"`
	AppSecret  string `yaml:"app_secret"`
	EncryptKey string `yaml:"encrypt_key"`
	WebhookURL string `yaml:"webhook_url"`
	WSURL      string `yaml:"ws_url"`
	Mode       string `yaml:"mode"` // webhook | websocket | auto (default websocket)
}

type SlackConfig struct {
	BotToken      string `yaml:"bot_token"`
	SigningSecret string `yaml:"signing_secret"`
}

type DingTalkConfig struct {
	AppKey    string `yaml:"app_key"`
	AppSecret string `yaml:"app_secret"`
	RobotCode string `yaml:"robot_code"` // 机器人编码（在开放平台查看）
}

type DiscordConfig struct {
	Token string `yaml:"token"`
}

type WeComConfig struct {
	CorpID         string `yaml:"corp_id"`
	CorpSecret     string `yaml:"corp_secret"`
	AgentID        string `yaml:"agent_id"`
	Token          string `yaml:"token"`
	EncodingAESKey string `yaml:"encoding_aes_key"`
}

type TelegramConfig struct {
	Token    string `yaml:"token"`
	Webhook  string `yaml:"webhook_url"` // optional: if empty, use polling
	TLSCert  string `yaml:"tls_cert"`    // optional: for webhook HTTPS
	TLSKey   string `yaml:"tls_key"`     // optional: for webhook HTTPS
}

type DatabaseConfig struct {
	DSN string `yaml:"dsn"`
}

type PolicyConfig struct {
	Enabled        bool             `yaml:"enabled"`
	Commands       []CommandRule    `yaml:"commands"`
	PathSandbox    PathSandbox      `yaml:"path_sandbox"`
}

type CommandRule struct {
	Pattern          string `yaml:"pattern"`
	Description      string `yaml:"description"`
	Action           string `yaml:"action"` // block, audit, allow
	RequiresApproval bool   `yaml:"requires_approval"`
}

type PathSandbox struct {
	Enabled           bool     `yaml:"enabled"`
	ForbiddenPrefixes []string `yaml:"forbidden_prefixes"`
}

type PatternsConfig struct {
	Agents map[string]AgentPattern `yaml:"agents"`
}

type AgentPattern struct {
	Name             string   `yaml:"name"`
	ExecBin          string   `yaml:"exec_bin"`
	ExecArgs         []string `yaml:"exec_args"`
	ApprovalPatterns []string `yaml:"approval_patterns"`
	ErrorPatterns    []string `yaml:"error_patterns"`
	PromptPatterns   []string `yaml:"prompt_patterns"`
}

type LogConfig struct {
	Dir        string `yaml:"dir"`
	MaxSize    int    `yaml:"max_size_mb"` // 单个文件最大大小 MB
	MaxBackups int    `yaml:"max_backups"` // 保留文件数
	Format     string `yaml:"format"`      // text 或 json，默认 text
	Level      string `yaml:"level"`       // debug, info, warn, error；默认 info
}

type HookConfig struct {
	On      string `yaml:"on"`
	Action  string `yaml:"action"`
	Command string `yaml:"command"`
}

type ProviderConfig struct {
	Name       string   `yaml:"name"`
	APIKey     string   `yaml:"api_key"`
	BaseURL    string   `yaml:"base_url"`
	Model      string   `yaml:"model"`
	AgentTypes []string `yaml:"agent_types"`
}

type DisplayConfig struct {
	Mode           string `yaml:"mode"`            // full | compact | quiet
	ThinkingMsgs   bool   `yaml:"thinking_messages"`
	ThinkingMaxLen int    `yaml:"thinking_max_len"`
	ToolMsgs       bool   `yaml:"tool_messages"`
	ToolMaxLen     int    `yaml:"tool_max_len"`
}

// defaultConfigYAML 内嵌默认配置
const defaultConfigYAML = `server:
  port: "8080"
  workspace_dir: "./workspaces"
database:
  dsn: "file:./limi.db?_journal=WAL&_busy_timeout=5000"
feishu:
  app_id: ""
  app_secret: ""
  encrypt_key: ""
  webhook_url: ""
  ws_url: ""
slack:
  bot_token: ""
  signing_secret: ""
queue_depth: 5
attachment_send: true
log:
  dir: "./logs"
  max_size_mb: 100
  max_backups: 5
  format: "text"  # text 或 json
  level: "info"   # debug, info, warn, error
`

// LoadConfig 从文件加载配置，文件不存在时写入默认配置
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				return nil, fmt.Errorf("create config dir: %w", err)
			}
			if err := os.WriteFile(path, []byte(defaultConfigYAML), 0644); err != nil {
				return nil, fmt.Errorf("write default config: %w", err)
			}
			data = []byte(defaultConfigYAML)
		} else {
			return nil, fmt.Errorf("read config file: %w", err)
		}
	}
	data = interpolateEnvVars(data)
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	setDefaults(&cfg)
	return &cfg, nil
}

// LoadPolicy 从文件加载策略
func LoadPolicy(path string) (*PolicyConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read policy file: %w", err)
	}
	data = interpolateEnvVars(data)
	var p PolicyConfig
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("unmarshal policy: %w", err)
	}
	return &p, nil
}

// LoadPatterns 从文件加载特征库
func LoadPatterns(path string) (*PatternsConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read patterns file: %w", err)
	}
	data = interpolateEnvVars(data)
	var p PatternsConfig
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("unmarshal patterns: %w", err)
	}
	return &p, nil
}

// Validate performs basic validation on required fields.
func (cfg Config) Validate() error {
	if cfg.Server.Port == "" {
		return fmt.Errorf("server.port is required")
	}
	if cfg.Database.DSN == "" {
		return fmt.Errorf("database.dsn is required")
	}
	if cfg.Log.Dir == "" {
		return fmt.Errorf("log.dir is required")
	}
	if cfg.Feishu.Mode != "" {
		validModes := []string{"webhook", "websocket", "auto"}
		if !slices.Contains(validModes, cfg.Feishu.Mode) {
			return fmt.Errorf("feishu.mode must be one of %v", validModes)
		}
	}
	// Platform-specific required fields
	switch cfg.Platform {
	case "feishu":
		if cfg.Feishu.AppID == "" || cfg.Feishu.AppSecret == "" {
			return fmt.Errorf("feishu.app_id and feishu.app_secret are required when platform=feishu")
		}
	case "slack":
		if cfg.Slack.BotToken == "" {
			return fmt.Errorf("slack.bot_token is required when platform=slack")
		}
	case "dingtalk":
		if cfg.DingTalk.AppKey == "" || cfg.DingTalk.AppSecret == "" {
			return fmt.Errorf("dingtalk.app_key and dingtalk.app_secret are required when platform=dingtalk")
		}
	case "telegram":
		if cfg.Telegram.Token == "" {
			return fmt.Errorf("telegram.token is required when platform=telegram")
		}
	case "discord":
		if cfg.Discord.Token == "" {
			return fmt.Errorf("discord.token is required when platform=discord")
		}
	case "wecom":
		if cfg.WeCom.CorpID == "" || cfg.WeCom.CorpSecret == "" || cfg.WeCom.AgentID == "" {
			return fmt.Errorf("wecom.corp_id, wecom.corp_secret and wecom.agent_id are required when platform=wecom")
		}
	}
	if len(cfg.Patterns.Agents) == 0 {
		return fmt.Errorf("patterns.agents is empty; at least fallback agent (e.g. shell) should be defined")
	}
	return nil
}

func setDefaults(cfg *Config) {
	if cfg.Server.Port == "" {
		cfg.Server.Port = "8080"
	}
	if cfg.Platform == "" {
		cfg.Platform = "feishu"
	}
	if cfg.ResetOnIdleMins == 0 {
		cfg.ResetOnIdleMins = 30
	}
	if cfg.Server.WorkspaceDir == "" {
		cfg.Server.WorkspaceDir = "/var/lib/limi/workspaces"
	}
	if cfg.Database.DSN == "" {
		cfg.Database.DSN = "file:/var/lib/limi/limi.db?_journal=WAL&_busy_timeout=5000"
	}
	if cfg.Log.Dir == "" {
		cfg.Log.Dir = "/var/log/limi"
	}
	if cfg.Log.MaxSize == 0 {
		cfg.Log.MaxSize = 100
	}
	if cfg.Log.MaxBackups == 0 {
		cfg.Log.MaxBackups = 5
	}
	if cfg.Log.Level == "" {
		cfg.Log.Level = "info"
	}
	if cfg.QueueDepth <= 0 {
		cfg.QueueDepth = 5
	}
	if cfg.RateLimitRPS <= 0 {
		cfg.RateLimitRPS = 10
	}
	if cfg.RateLimitBurst <= 0 {
		cfg.RateLimitBurst = 30
	}
	if cfg.IdleTimeoutMins < 0 {
		cfg.IdleTimeoutMins = 120
	}
	if cfg.OutputKeepDays < 0 {
		cfg.OutputKeepDays = 30
	}
	if cfg.MaxSessionsPerUser < 0 {
		cfg.MaxSessionsPerUser = 50
	}
	if cfg.Display.Mode == "" {
		cfg.Display.Mode = "full"
	}
	if cfg.Display.ThinkingMaxLen == 0 {
		cfg.Display.ThinkingMaxLen = 300
	}
	if cfg.Display.ToolMaxLen == 0 {
		cfg.Display.ToolMaxLen = 500
	}
}

var envVarPattern = regexp.MustCompile(`\$\{([^}:]+)(?::([^}]*))?\}`)

// interpolateEnvVars replaces ${VAR} and ${VAR:default} placeholders in config bytes with
// corresponding environment variable values, falling back to the optional default when set.
func interpolateEnvVars(data []byte) []byte {
	return envVarPattern.ReplaceAllFunc(data, func(match []byte) []byte {
		matches := envVarPattern.FindSubmatch(match)
		if len(matches) < 2 {
			return match
		}
		key := string(matches[1])
		value := os.Getenv(key)
		if value == "" && len(matches) >= 3 {
			value = string(matches[2])
		}
		return []byte(value)
	})
}
