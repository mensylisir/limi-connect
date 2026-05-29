package heartbeat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/limi/limi-connect/pkg/atomicwrite"
	"github.com/limi/limi-connect/pkg/recover"
)

// Status 心跳状态
type Status struct {
	Healthy           bool      `json:"healthy"`
	LastBeat          time.Time `json:"last_beat"`
	RunCount          int       `json:"run_count"`
	ErrorCount        int       `json:"error_count"`
	PlatformConnected bool      `json:"platform_connected"`
	ActiveSessions    int       `json:"active_sessions"`
	LastEventID       string    `json:"last_event_id"`
	LastEventTime     time.Time `json:"last_event_time"`
}

// Monitor 心跳监控器
type Monitor struct {
	mu        sync.Mutex
	status    Status
	interval  time.Duration
	ticker    *time.Ticker
	stopCh    chan struct{}
	onBeat    func() // 心跳回调
	stateFile string
}

// NewMonitor 创建心跳监控器
func NewMonitor(dataDir string, interval time.Duration) *Monitor {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	m := &Monitor{
		interval:  interval,
		stopCh:    make(chan struct{}),
		status:    Status{Healthy: true},
		stateFile: filepath.Join(dataDir, "heartbeat_state.json"),
	}
	_ = m.load()
	return m
}

// Start 启动心跳
func (m *Monitor) Start() {
	m.ticker = time.NewTicker(m.interval)
	recover.GoNamed("heartbeatLoop", func() { m.loop() })
}

// Stop 停止心跳
func (m *Monitor) Stop() {
	if m.ticker != nil {
		m.ticker.Stop()
	}
	close(m.stopCh)
}

// SetCallback 设置心跳回调
func (m *Monitor) SetCallback(fn func()) {
	m.onBeat = fn
}

// SetPlatformConnected 标记平台连接状态
func (m *Monitor) SetPlatformConnected(v bool) {
	m.mu.Lock()
	m.status.PlatformConnected = v
	m.mu.Unlock()
	_ = m.save()
}

// SetActiveSessions 更新活跃会话数
func (m *Monitor) SetActiveSessions(n int) {
	m.mu.Lock()
	m.status.ActiveSessions = n
	m.mu.Unlock()
	_ = m.save()
}

// SetLastEvent 更新最后事件信息
func (m *Monitor) SetLastEvent(eventID string) {
	m.mu.Lock()
	m.status.LastEventID = eventID
	m.status.LastEventTime = time.Now()
	m.mu.Unlock()
	_ = m.save()
}

func (m *Monitor) loop() {
	for {
		select {
		case <-m.stopCh:
			return
		case <-m.ticker.C:
			m.mu.Lock()
			m.status.LastBeat = time.Now()
			m.status.RunCount++
			m.mu.Unlock()
			if m.onBeat != nil {
				m.onBeat()
			}
			_ = m.save()
		}
	}
}

// MarkError 标记一次错误
func (m *Monitor) MarkError() {
	m.mu.Lock()
	m.status.ErrorCount++
	m.mu.Unlock()
	_ = m.save()
}

// GetStatus 获取状态
func (m *Monitor) GetStatus() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	// 深拷贝
	return m.status
}

func (m *Monitor) save() error {
	m.mu.Lock()
	data, _ := json.MarshalIndent(m.status, "", "  ")
	m.mu.Unlock()
	_ = os.MkdirAll(filepath.Dir(m.stateFile), 0755)
	return atomicwrite.WriteFile(m.stateFile, data, 0644)
}

func (m *Monitor) load() error {
	data, err := os.ReadFile(m.stateFile)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, &m.status)
}
