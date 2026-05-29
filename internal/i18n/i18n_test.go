package i18n

import (
	"testing"
)

func TestI18n_T_ZH(t *testing.T) {
	i := New("zh")
	if i.T("help_title") != "Limi Connect 指令帮助" {
		t.Errorf("unexpected zh translation: %s", i.T("help_title"))
	}
}

func TestI18n_T_EN(t *testing.T) {
	i := New("en")
	if i.T("help_title") != "Limi Connect Command Help" {
		t.Errorf("unexpected en translation: %s", i.T("help_title"))
	}
}

func TestI18n_Tf(t *testing.T) {
	i := New("zh")
	s := i.Tf("msg_session_created", "test", "id123", "claude")
	if s == "" {
		t.Error("expected non-empty formatted string")
	}
	if s != "会话 **test** 已创建并启动\nID: `id123`\nAgent: claude\n状态: Running" {
		t.Errorf("unexpected formatted string: %s", s)
	}
}

func TestI18n_UnknownKey(t *testing.T) {
	i := New("zh")
	if i.T("no_such_key") != "no_such_key" {
		t.Error("expected key fallback for missing translation")
	}
}

func TestI18n_DefaultLang(t *testing.T) {
	i := New("")
	if i.lang != "zh" {
		t.Errorf("expected default lang zh, got %s", i.lang)
	}
}
