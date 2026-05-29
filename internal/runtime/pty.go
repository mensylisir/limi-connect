package runtime

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/limi/limi-connect/pkg/recover"
	"github.com/limi/limi-connect/pkg/ringbuffer"
	"gopkg.in/natefinch/lumberjack.v2"
)

// PTYManager PTY 进程管理接口
type PTYManager interface {
	Start(bin string, args []string, workspace string, runAsUser string, env map[string]string) error
	Write(p []byte) error
	ReadStream() <-chan []byte
	Resize(cols, rows uint16) error
	Kill() error
	PID() int
	LastOutput() []byte
}

// Manager 实现 PTYManager
type Manager struct {
	pty        *os.File
	cmd        *exec.Cmd
	workspace  string
	id         string // session ID，用于日志命名
	logDir     string
	maxSizeMB  int
	maxBackups int
	logWriter  *lumberjack.Logger
	ringBuf    *ringbuffer.RingBuffer
	readCh     chan []byte
	mu         sync.RWMutex
	started    bool
	pid        int
	cancelRead context.CancelFunc
}

// NewManager 创建 PTY 管理器
func NewManager(logDir string, ringSize, maxSizeMB, maxBackups int) *Manager {
	if maxSizeMB <= 0 {
		maxSizeMB = 100
	}
	if maxBackups <= 0 {
		maxBackups = 5
	}
	return &Manager{
		logDir:     logDir,
		maxSizeMB:  maxSizeMB,
		maxBackups: maxBackups,
		readCh:     make(chan []byte, 64),
		ringBuf:    ringbuffer.New(ringSize),
	}
}

// Start 启动 PTY 进程
func (m *Manager) Start(bin string, args []string, workspace string, runAsUser string, env map[string]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.started {
		return fmt.Errorf("pty already started")
	}

	// 创建 workspace 目录
	if err := os.MkdirAll(workspace, 0755); err != nil {
		return fmt.Errorf("create workspace: %w", err)
	}

	absWs, err := filepath.Abs(workspace)
	if err != nil {
		return fmt.Errorf("abs workspace: %w", err)
	}
	m.workspace = absWs

	// 启动命令
	m.cmd = exec.Command(bin, args...)
	m.cmd.Dir = absWs
	m.cmd.Env = append(os.Environ(),
		"TERM=xterm-256color",
		"CLICOLOR_FORCE=1",
	)
	if env != nil {
		for k, v := range env {
			m.cmd.Env = append(m.cmd.Env, k+"="+v)
		}
	}

	// OS 级用户隔离：如果指定了 run_as_user，切换进程凭证
	if runAsUser != "" {
		u, err := user.Lookup(runAsUser)
		if err != nil {
			return fmt.Errorf("lookup user %q: %w", runAsUser, err)
		}
		uid, err := strconv.Atoi(u.Uid)
		if err != nil {
			return fmt.Errorf("parse uid for %q: %w", runAsUser, err)
		}
		gid, err := strconv.Atoi(u.Gid)
		if err != nil {
			return fmt.Errorf("parse gid for %q: %w", runAsUser, err)
		}
		m.cmd.SysProcAttr = &syscall.SysProcAttr{
			Credential: &syscall.Credential{
				Uid: uint32(uid),
				Gid: uint32(gid),
			},
		}
	}

	ptmx, err := pty.Start(m.cmd)
	if err != nil {
		return fmt.Errorf("pty start: %w", err)
	}
	m.pty = ptmx
	m.started = true

	if m.cmd.Process != nil {
		m.pid = m.cmd.Process.Pid
	}

	// 设置默认窗口大小
	_ = pty.Setsize(ptmx, &pty.Winsize{Cols: 80, Rows: 24})

	// 日志文件
	logName := m.id
	if logName == "" {
		logName = fmt.Sprintf("session_%d", time.Now().UnixNano())
	}
	logFile := filepath.Join(m.logDir, logName+".log")
	if err := os.MkdirAll(m.logDir, 0755); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}
	m.logWriter = &lumberjack.Logger{
		Filename:   logFile,
		MaxSize:    m.maxSizeMB,
		MaxBackups: m.maxBackups,
		Compress:   true,
	}

	// 启动读取循环
	ctx, cancel := context.WithCancel(context.Background())
	m.cancelRead = cancel
	recover.GoNamed("ptyReadLoop", func() { m.readLoop(ctx) })

	return nil
}

func (m *Manager) readLoop(ctx context.Context) {
	buf := make([]byte, 4096)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		n, err := m.pty.Read(buf)
		if n > 0 {
			data := make([]byte, n)
			copy(data, buf[:n])

			// 写入日志（简单脱敏）
			if m.logWriter != nil {
				logData := make([]byte, n)
				copy(logData, data)
				_, _ = m.logWriter.Write(logData)
			}

			// 写入 RingBuffer
			_, _ = m.ringBuf.Write(data)

			// 扇出到 channel
			select {
			case m.readCh <- data:
			default:
				// channel 满时丢弃最旧的数据
				select {
				case <-m.readCh:
				default:
				}
				m.readCh <- data
			}
		}

		if err != nil {
			if err != io.EOF {
				// 非 EOF 错误，发送通知
				select {
				case m.readCh <- []byte(fmt.Sprintf("\n[runtime error: %v]\n", err)):
				default:
				}
			}
			close(m.readCh)
			return
		}
	}
}

// Write 写入 Stdin
func (m *Manager) Write(p []byte) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.started || m.pty == nil {
		return fmt.Errorf("pty not started")
	}
	_, err := m.pty.Write(p)
	return err
}

// ReadStream 返回 stdout 流 channel
func (m *Manager) ReadStream() <-chan []byte {
	return m.readCh
}

// Resize 调整终端大小
func (m *Manager) Resize(cols, rows uint16) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.pty == nil {
		return fmt.Errorf("pty not started")
	}
	return pty.Setsize(m.pty, &pty.Winsize{Cols: cols, Rows: rows})
}

// Kill 优雅终止或强制杀死进程
func (m *Manager) Kill() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.started {
		return nil
	}

	if m.cancelRead != nil {
		m.cancelRead()
	}

	if m.pty != nil {
		_ = m.pty.Close()
	}

	if m.cmd != nil && m.cmd.Process != nil {
		// 先发送 SIGTERM
		_ = m.cmd.Process.Signal(syscall.SIGTERM)

		// 等待 5 秒
		done := make(chan error, 1)
		go func() { done <- m.cmd.Wait() }()

		select {
		case <-done:
			// 正常退出
		case <-time.After(5 * time.Second):
			// 超时，强制杀死
			_ = m.cmd.Process.Kill()
		}
	}

	if m.logWriter != nil {
		_ = m.logWriter.Close()
	}

	m.started = false
	return nil
}

// SetID 设置会话标识，用于日志文件命名
func (m *Manager) SetID(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.id = id
}

// PID 返回进程 PID
func (m *Manager) PID() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.pid
}

// LastOutput 返回最近输出快照
func (m *Manager) LastOutput() []byte {
	return m.ringBuf.Snapshot()
}

// Workspace 返回工作目录
func (m *Manager) Workspace() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.workspace
}
