package model

import (
	"strings"
	"testing"

	"github.com/cxykevin/alcoh/internal/config"
)

// TestSettingsRowsCollapsedByDefault 验证设置页默认只显示 5 个客户端选项和
// 1 个「随行服务器」折叠分组行，随行服务器参数子行不出现。
func TestSettingsRowsCollapsedByDefault(t *testing.T) {
	m := New()
	rows := m.SettingsRows()
	if len(rows) != 6 {
		t.Fatalf("collapsed rows = %d, want 6", len(rows))
	}
	if got := rows[5]; !got.Group || !strings.Contains(got.Label, "▸ 随行服务器") {
		t.Fatalf("group row = %#v, want collapsed group label", got)
	}
	if got := m.SettingsVisibleRows(); got != 6 {
		t.Fatalf("visible rows = %d, want 6", got)
	}
	// 折叠时分组行不是可编辑的文本行。
	m.SettingsSelected = 5
	if m.BeginSettingsEdit() {
		t.Fatal("collapsed group row should not be editable")
	}

	// Enter 在分组行上展开，再按一次折叠回去。
	if !m.ToggleSettingsGroup() {
		t.Fatal("toggle on the group row should succeed")
	}
	if !m.SettingsRemoteExpanded || m.SettingsVisibleRows() != SettingsRowCount {
		t.Fatalf("expanded = %v, visible = %d, want true/%d", m.SettingsRemoteExpanded, m.SettingsVisibleRows(), SettingsRowCount)
	}
	if got := m.SettingsRows()[5].Label; !strings.Contains(got, "▾ 随行服务器") {
		t.Fatalf("expanded group label = %q", got)
	}
	if !m.ToggleSettingsGroup() || m.SettingsRemoteExpanded {
		t.Fatal("second toggle should collapse the group")
	}
}

// TestSettingsRowsIncludeRemote 验证展开后随行服务器参数子行的下标与值；
// 未配置时端口显示默认 7433。
func TestSettingsRowsIncludeRemote(t *testing.T) {
	m := New()
	m.SettingsRemoteExpanded = true
	rows := m.SettingsRows()
	if len(rows) != SettingsRowCount {
		t.Fatalf("rows = %d, want %d", len(rows), SettingsRowCount)
	}
	if got := rows[8].Value; got != "7433" {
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
		6:  "https://ts.example.com",
		7:  "alk-box",
		8:  "8443",
		9:  "a.example.com,b.example.com",
		10: "https://login.example.com",
	}
	for row, value := range want {
		if rows[row].Value != value {
			t.Errorf("row %d value = %q, want %q", row, rows[row].Value, value)
		}
	}
	// 分组行摘要优先展示默认随行主机。
	if got := rows[5].Value; got != "alk-box" {
		t.Errorf("group summary = %q, want alk-box", got)
	}
}

// TestSettingsRemoteEditCommit 验证设置页的文本编辑：输入/退格、提交写回、
// 端口校验、清空删除 remote 段。
func TestSettingsRemoteEditCommit(t *testing.T) {
	m := New()
	m.OpenSettings()
	m.SettingsRemoteExpanded = true
	if m.BeginSettingsEdit() {
		t.Fatal("row 0 (color mode) should not be editable")
	}

	m.SettingsSelected = 7 // 默认随行主机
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
	m.SettingsSelected = 8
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
	m.SettingsSelected = 9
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
	m.SettingsSelected = 7
	m.BeginSettingsEdit()
	m.SettingsEditBuf = ""
	if !m.CommitSettingsEdit() {
		t.Fatal("clearing hostname should commit")
	}
	if m.Settings.Remote != nil {
		t.Fatalf("remote = %#v, want nil after clearing the last field", m.Settings.Remote)
	}
}
