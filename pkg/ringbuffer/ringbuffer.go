package ringbuffer

import (
	"bytes"
	"sync"
)

// RingBuffer 线程安全的环形缓冲区，用于保存最近输出
type RingBuffer struct {
	mu     sync.RWMutex
	buf    []byte
	size   int
	offset int
	full   bool
}

// New 创建指定容量的 RingBuffer
func New(size int) *RingBuffer {
	return &RingBuffer{
		buf:  make([]byte, size),
		size: size,
	}
}

// Write 写入数据，覆盖旧数据
func (r *RingBuffer) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	n := len(p)
	if n >= r.size {
		// 数据超过容量，只保留最后 size 字节
		copy(r.buf, p[n-r.size:])
		r.offset = 0
		r.full = true
		return n, nil
	}

	for i := 0; i < n; i++ {
		r.buf[r.offset] = p[i]
		r.offset++
		if r.offset >= r.size {
			r.offset = 0
			r.full = true
		}
	}
	return n, nil
}

// Snapshot 返回当前缓冲内容的快照（最近写入的数据在前）
func (r *RingBuffer) Snapshot() []byte {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if !r.full {
		return bytes.Clone(r.buf[:r.offset])
	}

	result := make([]byte, r.size)
	copy(result, r.buf[r.offset:])
	copy(result[r.size-r.offset:], r.buf[:r.offset])
	return result
}

// LastLines 返回最后 N 行文本
func (r *RingBuffer) LastLines(n int) []string {
	data := r.Snapshot()
	lines := bytes.Split(data, []byte("\n"))
	if len(lines) == 0 {
		return nil
	}

	var result []string
	start := 0
	if len(lines) > n {
		start = len(lines) - n
	}
	for i := start; i < len(lines); i++ {
		result = append(result, string(lines[i]))
	}
	return result
}
