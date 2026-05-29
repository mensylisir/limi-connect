package ratelimit

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limiter 按 key 分组的令牌桶限速器
type Limiter struct {
	mu          sync.RWMutex
	limiters    map[string]*rate.Limiter
	r           rate.Limit
	b           int
}

// New 创建限速器，r 为每秒生成令牌数，b 为桶容量
func New(rps float64, burst int) *Limiter {
	if rps <= 0 {
		rps = 10
	}
	if burst <= 0 {
		burst = 20
	}
	return &Limiter{
		limiters: make(map[string]*rate.Limiter),
		r:        rate.Limit(rps),
		b:        burst,
	}
}

// Allow 检查 key 是否允许通过，不允许时返回等待时间和错误
func (l *Limiter) Allow(key string) (bool, time.Duration, error) {
	lim := l.getLimiter(key)
	res := lim.Reserve()
	if !res.OK() {
		return false, 0, fmt.Errorf("rate limit exceeded for key %s", key)
	}
	delay := res.Delay()
	if delay > 0 {
		res.Cancel()
		return false, delay, fmt.Errorf("rate limit hit for key %s, retry after %v", key, delay)
	}
	return true, 0, nil
}

// Wait 阻塞等待直到 key 允许通过或 context 超时
func (l *Limiter) Wait(ctx context.Context, key string) error {
	lim := l.getLimiter(key)
	return lim.Wait(ctx)
}

func (l *Limiter) getLimiter(key string) *rate.Limiter {
	l.mu.RLock()
	lim, ok := l.limiters[key]
	l.mu.RUnlock()
	if ok {
		return lim
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	// double-check
	if lim, ok := l.limiters[key]; ok {
		return lim
	}
	lim = rate.NewLimiter(l.r, l.b)
	l.limiters[key] = lim
	return lim
}

// Size returns the number of tracked keys (approximate, for monitoring).
func (l *Limiter) Size() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.limiters)
}
