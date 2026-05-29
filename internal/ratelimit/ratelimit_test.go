package ratelimit

import (
	"context"
	"testing"
	"time"
)

func TestLimiter_Allow(t *testing.T) {
	l := New(10, 5)

	// 前 5 个应该全部通过（桶容量=5）
	for i := 0; i < 5; i++ {
		ok, _, err := l.Allow("user-1")
		if !ok || err != nil {
			t.Fatalf("request %d should pass, got ok=%v err=%v", i, ok, err)
		}
	}

	// 第 6 个应该被限流
	ok, delay, err := l.Allow("user-1")
	if ok {
		t.Fatalf("request 6 should be rate-limited")
	}
	if delay <= 0 {
		t.Fatal("should return positive delay")
	}
	if err == nil {
		t.Fatal("should return error")
	}

	// 不同 key 不受影响
	ok2, _, err2 := l.Allow("user-2")
	if !ok2 || err2 != nil {
		t.Fatalf("different key should pass, got ok=%v err=%v", ok2, err2)
	}
}

func TestLimiter_Wait(t *testing.T) {
	l := New(1000, 1) // 每秒1000个，桶容量1

	// 第一个直接通过
	_ = l.Wait(context.Background(), "u1")

	// 第二个需要等待
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = l.Wait(ctx, "u1")
	elapsed := time.Since(start)
	if elapsed < 1*time.Millisecond {
		t.Fatal("wait should have taken some time")
	}
}
