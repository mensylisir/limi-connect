package cron

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/limi/limi-connect/pkg/atomicwrite"
	"github.com/robfig/cron/v3"
)

// Job 定时任务
type Job struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Cron      string     `json:"cron"`       // cron 表达式
	Content   string     `json:"content"`    // 执行内容（命令或提示）
	Type      string     `json:"type"`       // command / prompt
	SessionID string     `json:"session_id"` // 关联会话
	Muted     bool       `json:"muted"`      // 静默执行
	Enabled   bool       `json:"enabled"`
	CreatedAt time.Time  `json:"created_at"`
	LastRun   *time.Time `json:"last_run,omitempty"`
}

// Scheduler 定时任务调度器
type Scheduler struct {
	mu        sync.RWMutex
	jobs      map[string]*Job
	storePath string
	cron      *cron.Cron
	entryIDs  map[string]cron.EntryID // job.ID -> cron.EntryID
	onTrigger func(job Job)
}

// NewScheduler 创建调度器
func NewScheduler(dataDir string) *Scheduler {
	return &Scheduler{
		jobs:      make(map[string]*Job),
		storePath: filepath.Join(dataDir, "cron_jobs.json"),
		cron:      cron.New(),
		entryIDs:  make(map[string]cron.EntryID),
	}
}

// Get retrieves a single job by ID.
func (s *Scheduler) Get(id string) (Job, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	j, ok := s.jobs[id]
	if !ok {
		return Job{}, false
	}
	return *j, true
}

// Enable marks a job as enabled and starts it.
func (s *Scheduler) Enable(id string) error {
	s.mu.Lock()
	job, ok := s.jobs[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("job not found: %s", id)
	}
	if job.Enabled {
		s.mu.Unlock()
		return nil
	}
	job.Enabled = true
	err := s.saveLocked()
	s.mu.Unlock()
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.startJobLocked(*job)
	s.mu.Unlock()
	return nil
}

// Disable marks a job as disabled and stops its ticker.
func (s *Scheduler) Disable(id string) error {
	s.mu.Lock()
	job, ok := s.jobs[id]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("job not found: %s", id)
	}
	if !job.Enabled {
		s.mu.Unlock()
		return nil
	}
	job.Enabled = false
	s.stopJobLocked(id)
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

// Load 从文件加载任务
func (s *Scheduler) Load() error {
	data, err := os.ReadFile(s.storePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	var jobs []Job
	if err := json.Unmarshal(data, &jobs); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range jobs {
		j := j
		s.jobs[j.ID] = &j
	}
	return nil
}

// Save 持久化任务到文件
func (s *Scheduler) Save() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.saveLocked()
}

func (s *Scheduler) saveLocked() error {
	var jobs []Job
	for _, j := range s.jobs {
		jobs = append(jobs, *j)
	}

	data, err := json.MarshalIndent(jobs, "", "  ")
	if err != nil {
		return err
	}

	_ = os.MkdirAll(filepath.Dir(s.storePath), 0755)
	return atomicwrite.WriteFile(s.storePath, data, 0644)
}

// Add 添加任务并启动
func (s *Scheduler) Add(job Job) error {
	if job.ID == "" {
		job.ID = uuid.New().String()
	}
	job.CreatedAt = time.Now()
	job.Enabled = true

	// Convert natural-language cron descriptions to standard cron expressions.
	job.Cron = ParseNL(job.Cron)

	s.mu.Lock()
	s.jobs[job.ID] = &job
	err := s.saveLocked()
	s.mu.Unlock()
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.startJobLocked(job)
	s.mu.Unlock()
	return nil
}

// Remove 删除任务
func (s *Scheduler) Remove(id string) error {
	s.mu.Lock()
	s.stopJobLocked(id)
	delete(s.jobs, id)
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

// List 列出所有任务
func (s *Scheduler) List() []Job {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var jobs []Job
	for _, j := range s.jobs {
		jobs = append(jobs, *j)
	}
	return jobs
}

// SetTrigger 设置触发回调
func (s *Scheduler) SetTrigger(fn func(job Job)) {
	s.onTrigger = fn
}

// StartAll 启动所有已启用任务（且启动 cron 引擎）
func (s *Scheduler) StartAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.Enabled {
			s.startJobLocked(*j)
		}
	}
	s.cron.Start()
}

// StopAll 停止所有任务并停止 cron 引擎
func (s *Scheduler) StopAll() {
	s.mu.Lock()
	for id := range s.entryIDs {
		if eid, ok := s.entryIDs[id]; ok {
			s.cron.Remove(eid)
		}
	}
	s.entryIDs = make(map[string]cron.EntryID)
	s.mu.Unlock()
	ctx := s.cron.Stop()
	<-ctx.Done() // wait until running jobs complete
}

// startJobLocked 启动单个任务的调度（调用者必须持有写锁）
func (s *Scheduler) startJobLocked(job Job) {
	if !job.Enabled {
		return
	}
	// 如果已有相同 job 的运行中 entry，先移除
	if eid, ok := s.entryIDs[job.ID]; ok {
		s.cron.Remove(eid)
		delete(s.entryIDs, job.ID)
	}

	eid, err := s.cron.AddFunc(job.Cron, func() {
		if s.onTrigger != nil {
			s.onTrigger(job)
		}
		s.updateLastRun(job.ID)
	})
	if err != nil {
		// 无效的 cron 表达式，静默跳过
		return
	}
	s.entryIDs[job.ID] = eid
}

// stopJobLocked 停止单个任务（调用者必须持有写锁）
func (s *Scheduler) stopJobLocked(id string) {
	if eid, ok := s.entryIDs[id]; ok {
		s.cron.Remove(eid)
		delete(s.entryIDs, id)
	}
}

func (s *Scheduler) updateLastRun(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job, ok := s.jobs[id]; ok {
		now := time.Now()
		job.LastRun = &now
		_ = s.saveLocked()
	}
}
