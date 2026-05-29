// Package reloader provides simple file-change polling for hot-reload.
package reloader

import (
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/limi/limi-connect/pkg/recover"
)

// Reloader polls files and calls Reload when any change.
type Reloader struct {
	paths    []string
	interval time.Duration
	onChange func()
	mu       sync.Mutex
	mtimes   map[string]time.Time
	stopCh   chan struct{}
}

// New creates a Reloader.
func New(paths []string, interval time.Duration, onChange func()) *Reloader {
	return &Reloader{
		paths:    paths,
		interval: interval,
		onChange: onChange,
		mtimes:   make(map[string]time.Time),
		stopCh:   make(chan struct{}),
	}
}

// Start begins polling in a background goroutine.
func (r *Reloader) Start() {
	// initial snapshot
	for _, p := range r.paths {
		r.mtimes[p] = r.mtime(p)
	}
	recover.GoNamed("reloader", r.loop)
}

// Stop stops polling.
func (r *Reloader) Stop() {
	close(r.stopCh)
}

func (r *Reloader) loop() {
	if r.interval <= 0 {
		r.interval = 10 * time.Second
	}
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-r.stopCh:
			return
		case <-ticker.C:
			r.check()
		}
	}
}

func (r *Reloader) check() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.paths {
		mt := r.mtime(p)
		if prev, ok := r.mtimes[p]; ok && mt.After(prev) {
			slog.Info("config file changed, triggering reload", "path", p)
			r.mtimes[p] = mt
			if r.onChange != nil {
				r.onChange()
			}
		} else if !ok {
			r.mtimes[p] = mt
		}
	}
}

func (r *Reloader) mtime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
