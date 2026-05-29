package terminal

import (
	"testing"
)

func TestCleaner_Process(t *testing.T) {
	c := NewCleaner()

	tests := []struct {
		input    string
		expected string
	}{
		{"hello", "hello"},
		{"\x1b[32mgreen\x1b[0m", "green"},
		{"abc\r\ndef", "abc\ndef"},
		{"test\x1b[1m bold \x1b[0m end", "test bold  end"},
		{"\x1b[\n", ""},           // 无效 CSI 序列，丢弃
		{"\x1b[32", ""},          // 截断的 CSI，保留 pending 待后续处理
	}

	for _, tc := range tests {
		got := c.Process([]byte(tc.input))
		if string(got) != tc.expected {
			t.Errorf("input=%q expected=%q got=%q", tc.input, tc.expected, string(got))
		}
	}
}

func TestCleaner_TruncatedSequence(t *testing.T) {
	c := NewCleaner()

	// 分两次发送截断的 ANSI 序列
	p1 := c.Process([]byte("hello \x1b[3"))
	if string(p1) != "hello " {
		t.Fatalf("expected 'hello ', got %q", string(p1))
	}

	p2 := c.Process([]byte("2mworld"))
	if string(p2) != "world" {
		t.Fatalf("expected 'world', got %q", string(p2))
	}
}

func TestStripANSI(t *testing.T) {
	input := []byte("\x1b[32mgreen\x1b[0m \x1b[1mbold\x1b[0m")
	got := StripANSI(input)
	if string(got) != "green bold" {
		t.Fatalf("expected 'green bold', got %q", string(got))
	}
}

func TestIsValidUTF8(t *testing.T) {
	if !IsValidUTF8([]byte("hello")) {
		t.Fatal("expected valid utf8")
	}
	if IsValidUTF8([]byte{0xff, 0xfe}) {
		t.Fatal("expected invalid utf8")
	}
}

func TestTruncateToValidUTF8(t *testing.T) {
	input := []byte("hello\xc3")
	got := TruncateToValidUTF8(input)
	if string(got) != "hello" {
		t.Fatalf("expected 'hello', got %q", string(got))
	}
}
