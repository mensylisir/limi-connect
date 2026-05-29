package dedup

import (
	"sync"
	"time"
)

const defaultTTL = 60 * time.Second

// Dedup 消息去重器，防止重复处理相同消息
type Dedup struct {
	mu      sync.RWMutex
	entries map[string]time.Time
	ttl     time.Duration
	stopCh  chan struct{}
}

// New 创建去重器
func New(ttl time.Duration) *Dedup {
	if ttl <= 0 {
		ttl = defaultTTL
	}
	d := &Dedup{
		entries: make(map[string]time.Time),
		ttl:     ttl,
		stopCh:  make(chan struct{}),
	}
	go d.cleanupLoop()
	return d
}

// Stop 停止去重器的清理循环
func (d *Dedup) Stop() {
	close(d.stopCh)
}

// IsDuplicate 检查是否为重复消息，如果不是则标记
func (d *Dedup) IsDuplicate(key string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, exists := d.entries[key]; exists {
		return true
	}
	d.entries[key] = time.Now()
	return false
}

// cleanupLoop 定期清理过期条目
func (d *Dedup) cleanupLoop() {
	ticker := time.NewTicker(d.ttl)
	defer ticker.Stop()
	for {
		select {
		case <-d.stopCh:
			return
		case <-ticker.C:
			d.mu.Lock()
			now := time.Now()
			for k, v := range d.entries {
				if now.Sub(v) > d.ttl {
					delete(d.entries, k)
				}
			}
			d.mu.Unlock()
		}
	}
}

// Size 返回当前去重表大小（用于监控）
func (d *Dedup) Size() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.entries)
}
