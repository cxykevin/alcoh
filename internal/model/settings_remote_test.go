package model

import (
	"testing"

	"github.com/cxykevin/alcoh/internal/config"
)

// TestSettingsRowsIncludeRemote 验证设置页在客户端选项之后展示随行服务器参数；
// 未配置时端口显示默认 7433。
func TestSettingsRowsIncludeRemote(t *testing.T) {
	m := New()
	rows := m.SettingsRows()
	if len(rows) != SettingsRowCount {
		t.Fatalf("rows = %d, want %d", len(rows), SettingsRowCount)
	}
	if got := rows[7].Value; got != "7433" {
		t.Fatalf("default port row = %q, want 7433", got)
	}

	m.Settings.Remote = &config.RemoteConfig{
		ControlURL:     "https://ts.example.com",
		Hostname:       "alk-box",
		Port:           8443,
		TrustedDomains: []string{"a.example.com", "b.example.com"},
		LoginURL:       "https://login.example.com",
	}
	rows = m.SettingsRows()
	want := map[int]string{
		5: "https://ts.example.com",
		6: "alk-box",
		7: "8443",
		8: "a.example.com,b.example.com",
		9: "https://login.example.com",
	}
	for row, value := range want {
		if rows[row].Value != value {
			t.Errorf("row %d value = %q, want %q", row, rows[row].Value, value)
		}
	}
}

// TestSettingsRemoteEditCommit 验证设置页的文本编辑：输入/退格、提交写回、
// 端口校验、清空删除 remote 段。
func TestSettingsRemoteEditCommit(t *testing.T) {
	m := New()
	m.OpenSettings()
	if m.BeginSettingsEdit() {
		t.Fatal("row 0 (color mode) should not be editable")
	}

	m.SettingsSelected = 6 // 默认随行主机
	if !m.BeginSettingsEdit() {
		t.Fatal("hostname row should be editable")
	}
	if m.SettingsEditBuf != "" {
		t.Fatalf("initial buffer = %q, want empty", m.SettingsEditBuf)
	}
	for _, r := range "alk-box" {
		m.AppendSettingsRune(r)
	}
	m.BackspaceSettingsEdit()
	m.AppendSettingsRune('x')
	if !m.CommitSettingsEdit() {
		t.Fatal("commit should succeed")
	}
	if m.SettingsEditing {
		t.Fatal("editing should end after commit")
	}
	if m.Settings.Remote == nil || m.Settings.Remote.Hostname != "alk-box" {
		t.Fatalf("remote = %#v, want hostname alk-box", m.Settings.Remote)
	}

	// 端口非法：提示并保持编辑，不写回。
	m.SettingsSelected = 7
	m.BeginSettingsEdit()
	m.SettingsEditBuf = "70000"
	if m.CommitSettingsEdit() {
		t.Fatal("invalid port should not commit")
	}
	if !m.SettingsEditing {
		t.Fatal("editing should stay active on invalid port")
	}
	if m.Error == "" {
		t.Fatal("expected an error hint for invalid port")
	}
	m.CancelSettingsEdit()
	if m.SettingsEditing || m.SettingsEditBuf != "" {
		t.Fatal("cancel should clear editing state")
	}

	// 信任域按逗号/分号/空白拆分。
	m.SettingsSelected = 8
	m.BeginSettingsEdit()
	m.SettingsEditBuf = " a.example.com, b.example.com；c.example.com "
	if !m.CommitSettingsEdit() {
		t.Fatal("trusted domains commit should succeed")
	}
	got := m.Settings.Remote.TrustedDomains
	if len(got) != 3 || got[0] != "a.example.com" || got[1] != "b.example.com" || got[2] != "c.example.com" {
		t.Fatalf("trusted domains = %v, want 3 entries", got)
	}

	// 清空主机名后只剩默认端口等空值：删除 remote 段。
	m.Settings.Remote = &config.RemoteConfig{Hostname: "alk-box"}
	m.SettingsSelected = 6
	m.BeginSettingsEdit()
	m.SettingsEditBuf = ""
	if !m.CommitSettingsEdit() {
		t.Fatal("clearing hostname should commit")
	}
	if m.Settings.Remote != nil {
		t.Fatalf("remote = %#v, want nil after clearing the last field", m.Settings.Remote)
	}
}
