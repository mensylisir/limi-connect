package ringbuffer

import (
	"reflect"
	"testing"
)

func TestRingBuffer_WriteAndSnapshot(t *testing.T) {
	rb := New(100)

	data := []byte("hello world")
	n, err := rb.Write(data)
	if err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if n != len(data) {
		t.Fatalf("expected %d bytes written, got %d", len(data), n)
	}

	snap := rb.Snapshot()
	if string(snap) != "hello world" {
		t.Fatalf("expected 'hello world', got %q", string(snap))
	}
}

func TestRingBuffer_Overflow(t *testing.T) {
	rb := New(10)

	// 写入超过容量的数据
	data := []byte("0123456789abcdef")
	n, err := rb.Write(data)
	if err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if n != len(data) {
		t.Fatalf("expected %d bytes written, got %d", len(data), n)
	}

	snap := rb.Snapshot()
	// 最后10字节是 "6789abcdef"
	if string(snap) != "6789abcdef" {
		t.Fatalf("expected '6789abcdef', got %q", string(snap))
	}
}

func TestRingBuffer_LastLines(t *testing.T) {
	rb := New(100)
	_, _ = rb.Write([]byte("line1\nline2\nline3\nline4"))

	lines := rb.LastLines(2)
	expected := []string{"line3", "line4"}
	if !reflect.DeepEqual(lines, expected) {
		t.Fatalf("expected %v, got %v", expected, lines)
	}
}

func TestRingBuffer_ThreadSafety(t *testing.T) {
	rb := New(1000)
	done := make(chan bool, 2)

	go func() {
		for i := 0; i < 1000; i++ {
			_, _ = rb.Write([]byte("abc"))
		}
		done <- true
	}()

	go func() {
		for i := 0; i < 1000; i++ {
			_ = rb.Snapshot()
		}
		done <- true
	}()

	<-done
	<-done
}
