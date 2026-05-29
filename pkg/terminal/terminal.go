package terminal

import (
	"bytes"
	"regexp"
	"unicode/utf8"
)

// ansiState 跟踪不完整的 ANSI 序列状态
type ansiState int

const (
	stateNormal ansiState = iota
	stateESC
	stateCSI
	stateOSC
)

// Cleaner 清洗终端输出，处理截断的 ANSI 序列
type Cleaner struct {
	state   ansiState
	pending []byte
}

// NewCleaner 创建新的清洗器
func NewCleaner() *Cleaner {
	return &Cleaner{}
}

// Process 处理一个数据块，返回清洗后的文本
func (c *Cleaner) Process(data []byte) []byte {
	var out bytes.Buffer

	for _, b := range data {
		switch c.state {
		case stateNormal:
			if b == 0x1b {
				c.state = stateESC
				c.pending = append(c.pending, b)
			} else if b != '\r' {
				out.WriteByte(b)
			}

		case stateESC:
			c.pending = append(c.pending, b)
			if b == '[' {
				c.state = stateCSI
			} else if b == ']' {
				c.state = stateOSC
			} else {
				// ESC 后跟非 CSI/OSC 字符，输出整个 ESC 序列
				for _, pb := range c.pending {
					out.WriteByte(pb)
				}
				c.pending = nil
				c.state = stateNormal
			}

		case stateCSI:
			c.pending = append(c.pending, b)
			if (b >= 0x30 && b <= 0x3F) || (b >= 0x20 && b <= 0x2F) {
				continue
			}
			if b >= 0x40 && b <= 0x7E {
				// 正常终止的 CSI 序列，丢弃
				c.state = stateNormal
				c.pending = nil
				continue
			}
			// 异常终止
			c.state = stateNormal
			c.pending = nil

		case stateOSC:
			c.pending = append(c.pending, b)
			if b == 0x07 || b == 0x9c {
				c.state = stateNormal
				c.pending = nil
			} else if len(c.pending) >= 2 && c.pending[len(c.pending)-2] == 0x1b && b == '\\' {
				c.state = stateNormal
				c.pending = nil
			}
		}
	}

	return out.Bytes()
}

// Flush 刷新并返回残留的 pending 内容
func (c *Cleaner) Flush() []byte {
	if len(c.pending) > 0 {
		result := bytes.Clone(c.pending)
		c.pending = nil
		c.state = stateNormal
		return result
	}
	return nil
}

// StripANSI 一次性去除 ANSI 转义序列（用于无需流式处理的场景）
func StripANSI(data []byte) []byte {
	var re = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")
	return re.ReplaceAll(data, nil)
}

// IsValidUTF8 检查数据是否包含完整的 UTF-8 字符
func IsValidUTF8(data []byte) bool {
	return utf8.Valid(data)
}

// TruncateToValidUTF8 截断到最后的完整 UTF-8 字符
func TruncateToValidUTF8(data []byte) []byte {
	for len(data) > 0 && !utf8.Valid(data) {
		data = data[:len(data)-1]
	}
	return data
}
