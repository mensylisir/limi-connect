package models

import (
	"time"
)

// SessionState 会话状态
type SessionState string

const (
	StateIdle            SessionState = "Idle"
	StateRunning         SessionState = "Running"
	StateWaitingApproval SessionState = "WaitingApproval"
	StateStopped         SessionState = "Stopped"
	StateInterrupted     SessionState = "Interrupted"
)

// Project 表示一个工作项目/空间
type Project struct {
	Name            string   `yaml:"name"`
	WorkspaceDir    string   `yaml:"workspace_dir"`
	AdminFrom       string   `yaml:"admin_from"`
	ResetOnIdleMins int      `yaml:"reset_on_idle_mins"`
	RunAsUser       string   `yaml:"run_as_user"`
}

// Session 表示一个 Agent 会话
type Session struct {
	ID          string       `db:"id"`
	Name        string       `db:"name"`
	ProjectName string       `db:"project_name"`
	State       SessionState `db:"state"`
	Workspace   string       `db:"workspace"`
	AgentType   string       `db:"agent_type"`
	CreatedBy   string       `db:"created_by"`
	CreatedAt   time.Time    `db:"created_at"`
	UpdatedAt   time.Time    `db:"updated_at"`
	LastSeen    time.Time    `db:"last_seen"` // 用于心跳检测
	PID         int          `db:"pid"`       // PTY 进程 PID
	Mode        string       `db:"mode"`      // 权限模式: default/yolo/edit/plan/auto/dontAsk
	Protected   bool         `db:"protected"` // 受保护会话不会被 heartbeat 自动停止
}

// Command 表示一次用户指令
type Command struct {
	ID        string    `db:"id"`
	SessionID string    `db:"session_id"`
	Content   string    `db:"content"`
	Blocked   bool      `db:"blocked"`
	Reason    string    `db:"reason"`
	CreatedAt time.Time `db:"created_at"`
}

// Output 表示 Agent 输出的一段内容
type Output struct {
	ID        int64     `db:"id"`
	SessionID string    `db:"session_id"`
	Content   string    `db:"content"`
	CreatedAt time.Time `db:"created_at"`
}

// ApprovalRecord 审批记录
type ApprovalRecord struct {
	ID              string     `db:"id"`
	SessionID       string     `db:"session_id"`
	CommandID       string     `db:"command_id"`
	Content         string     `db:"content"`
	Status          string     `db:"status"` // pending, approved, rejected
	RejectionReason string     `db:"rejection_reason"`
	RequestedBy     string     `db:"requested_by"`
	ResolvedBy      string     `db:"resolved_by"`
	CreatedAt       time.Time  `db:"created_at"`
	ResolvedAt      *time.Time `db:"resolved_at"`
}

// User 用户/管理员
type User struct {
	ID       string `db:"id"`
	Name     string `db:"name"`
	Role     string `db:"role"` // admin, user
	Source   string `db:"source"` // feishu
	SourceID string `db:"source_id"`
}

// SessionStateSnapshot persists runtime state so sessions survive restarts.
type SessionStateSnapshot struct {
	SessionID   string            `json:"session_id"`
	State       SessionState      `json:"state"`
	Busy        bool              `json:"busy"`
	PendingCmd  string            `json:"pending_cmd"`
	CmdQueue    []string          `json:"cmd_queue"`
	History     []HistorySnapshot `json:"history"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

// HistorySnapshot is a serializable history entry.
type HistorySnapshot struct {
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
}

// Memory is a named checkpoint of a session state.
type Memory struct {
	ID        string    `json:"id" db:"id"`
	Name      string    `json:"name" db:"name"`
	SessionID string    `json:"session_id" db:"session_id"`
	CreatedBy string    `json:"created_by" db:"created_by"`
	StateJSON string    `json:"state_json" db:"state_json"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}
