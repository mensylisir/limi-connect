package cron

import (
	"testing"
	"time"
)

func TestScheduler_AddAndTrigger(t *testing.T) {
	dir := t.TempDir()
	s := NewScheduler(dir)

	triggered := make(chan string, 1)
	s.SetTrigger(func(job Job) {
		triggered <- job.Name
	})

	job := Job{
		Name:    "test-job",
		Cron:    "@every 100ms",
		Content: "echo hello",
		Type:    "command",
	}
	if err := s.Add(job); err != nil {
		t.Fatalf("add job: %v", err)
	}

	// 启动 cron 引擎
	s.StartAll()

	select {
	case name := <-triggered:
		if name != "test-job" {
			t.Fatalf("expected test-job, got %s", name)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("expected job to trigger")
	}

	s.StopAll()

	// 验证持久化
	s2 := NewScheduler(dir)
	if err := s2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}
	jobs := s2.List()
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
	if jobs[0].Name != "test-job" {
		t.Fatalf("expected test-job, got %s", jobs[0].Name)
	}
}

func TestScheduler_EnableDisable(t *testing.T) {
	dir := t.TempDir()
	s := NewScheduler(dir)

	triggered := make(chan string, 1)
	s.SetTrigger(func(job Job) {
		triggered <- job.Name
	})

	job := Job{
		Name:    "toggle-job",
		Cron:    "@every 1h",
		Content: "echo hello",
		Type:    "command",
	}
	if err := s.Add(job); err != nil {
		t.Fatalf("add job: %v", err)
	}

	jobs := s.List()
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
	jobID := jobs[0].ID

	if err := s.Disable(jobID); err != nil {
		t.Fatalf("disable: %v", err)
	}
	j, _ := s.Get(jobID)
	if j.Enabled {
		t.Error("expected job disabled")
	}

	if err := s.Enable(jobID); err != nil {
		t.Fatalf("enable: %v", err)
	}
	j, _ = s.Get(jobID)
	if !j.Enabled {
		t.Error("expected job enabled")
	}
}

func TestScheduler_Remove(t *testing.T) {
	dir := t.TempDir()
	s := NewScheduler(dir)

	job := Job{
		Name:    "remove-job",
		Cron:    "@every 1h",
		Content: "echo hello",
	}
	if err := s.Add(job); err != nil {
		t.Fatalf("add job: %v", err)
	}

	jobs := s.List()
	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}

	if err := s.Remove(jobs[0].ID); err != nil {
		t.Fatalf("remove: %v", err)
	}

	if len(s.List()) != 0 {
		t.Fatalf("expected 0 jobs, got %d", len(s.List()))
	}
}

func TestScheduler_LastRun(t *testing.T) {
	dir := t.TempDir()
	s := NewScheduler(dir)

	triggered := make(chan Job, 1)
	s.SetTrigger(func(job Job) {
		triggered <- job
	})

	job := Job{
		Name:    "lastrun-job",
		Cron:    "@every 100ms",
		Content: "echo hello",
	}
	if err := s.Add(job); err != nil {
		t.Fatalf("add job: %v", err)
	}

	s.StartAll()
	defer s.StopAll()

	select {
	case <-triggered:
		// ok
	case <-time.After(2 * time.Second):
		t.Fatal("expected job to trigger")
	}

	jobs := s.List()
	if len(jobs) != 1 {
		t.Fatal("expected 1 job")
	}
	if jobs[0].LastRun == nil {
		t.Fatal("expected LastRun to be set")
	}
}
