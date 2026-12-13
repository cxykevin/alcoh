package view

import (
	"strings"
	"testing"

	"github.com/cxykevin/alcoh/internal/config"
	"github.com/cxykevin/alcoh/internal/model"
	"github.com/cxykevin/alcoh/internal/renderer"
)

// TestSettingsContentCollapsedGroup 验证折叠态只画出「随行服务器」分组行，
// 参数子行不渲染、操作提示提及展开。
func TestSettingsContentCollapsedGroup(t *testing.T) {
	theme := renderer.DefaultTheme()
	m := &model.AppModel{}
	m.Settings.Remote = &config.RemoteConfig{
		ControlURL: "https://ts.example.com",
		Hostname:   "alk-box",
		Port:       7433,
	}

	const w, h = 60, 10
	b := renderer.NewBuffer(w, h)
	settingsContent(theme, m).Draw(renderer.NewCanvas(b), renderer.NewRect(0, 0, w, h))

	if got := effortRowText(b, 5, w); !strings.Contains(got, "▸ 随行服务器") || !strings.Contains(got, "alk-box") {
		t.Errorf("collapsed group row = %q", got)
	}
	if got := effortRowText(b, 6, w); strings.Contains(got, "随行控制平面") {
		t.Errorf("child row should be hidden when collapsed, got %q", got)
	}
	if got := effortRowText(b, 7, w); !strings.Contains(got, "Enter 开关/展开/编辑") {
		t.Errorf("hint row = %q", got)
	}
	if got := settingsModalHeight(m); got != 11 {
		t.Errorf("collapsed modal height = %d, want 11", got)
	}
}

// TestSettingsContentDrawsRemoteRows 验证展开后绘制随行服务器参数行、编辑态
// 光标与更新后的操作提示，弹窗高度随可见行数增长。
func TestSettingsContentDrawsRemoteRows(t *testing.T) {
	theme := renderer.DefaultTheme()
	m := &model.AppModel{}
	m.Settings.Remote = &config.RemoteConfig{
		ControlURL: "https://ts.example.com",
		Hostname:   "alk-box",
		Port:       7433,
	}
	m.SettingsRemoteExpanded = true
	m.SettingsSelected = 7

	const w, h = 60, 15
	b := renderer.NewBuffer(w, h)
	settingsContent(theme, m).Draw(renderer.NewCanvas(b), renderer.NewRect(0, 0, w, h))

	if got := effortRowText(b, 5, w); !strings.Contains(got, "▾ 随行服务器") {
		t.Errorf("expanded group row = %q", got)
	}
	if got := effortRowText(b, 6, w); !strings.Contains(got, "随行控制平面") || !strings.Contains(got, "https://ts.example.com") {
		t.Errorf("control plane row = %q", got)
	}
	if got := effortRowText(b, 7, w); !strings.Contains(got, "alk-box") {
		t.Errorf("hostname row = %q", got)
	}
	if got := effortRowText(b, 8, w); !strings.Contains(got, "7433") {
		t.Errorf("port row = %q", got)
	}
	hintRow := model.SettingsRowCount + 1
	if got := effortRowText(b, hintRow, w); !strings.Contains(got, "Enter 开关/展开/编辑") {
		t.Errorf("hint row = %q", got)
	}
	if got := settingsModalHeight(m); got != model.SettingsRowCount+5 {
		t.Errorf("expanded modal height = %d, want %d", got, model.SettingsRowCount+5)
	}

	// 编辑态：显示输入缓冲与光标标记，提示切换为保存/取消。
	m.SettingsEditing = true
	m.SettingsEditBuf = "alk-new"
	b2 := renderer.NewBuffer(w, h)
	settingsContent(theme, m).Draw(renderer.NewCanvas(b2), renderer.NewRect(0, 0, w, h))
	if got := effortRowText(b2, 7, w); !strings.Contains(got, "alk-new|") {
		t.Errorf("editing row = %q, want buffer with cursor", got)
	}
	if got := effortRowText(b2, hintRow, w); !strings.Contains(got, "Enter 保存") {
		t.Errorf("editing hint = %q", got)
	}
}
