package app

// -s 启动模式的用例：不连接任何 agent，启动即打开本地设置页，不拉取会话列表。

import (
	"testing"

	"github.com/cxykevin/alcoh/internal/acp"
	"github.com/cxykevin/alcoh/internal/config"
	"github.com/cxykevin/alcoh/internal/input"
	"github.com/cxykevin/alcoh/internal/model"
)

// TestStartupSettingsOpensSettingsWithoutBackend 验证离线 backend + -s 时启动
// 直接进入设置页；会话列表与预创建会话都不发生（离线 backend 会拒绝会话）。
func TestStartupSettingsOpensSettingsWithoutBackend(t *testing.T) {
	ft := newFakeTerm()
	a := New(ft, acp.NewOfflineBackend())
	a.SetStartupSettings(true)
	done := runApp(t, a)

	// 用 waitCondition + 锁内读模型：snapshot() 会读 view 的渲染状态，而
	// 主循环在渲染时写它，-race 下会误报 data race。
	waitCondition(t, "settings modal opened", func() bool {
		a.modelMu.RLock()
		defer a.modelMu.RUnlock()
		return a.model.Modal == model.ModalSettings
	})
	// 设置页自身不消费 Ctrl+Q：先 Esc 关闭回主页，再按退出键。
	ft.sendKey(input.SimpleKey(input.KeyEsc))
	waitCondition(t, "settings modal closed", func() bool {
		a.modelMu.RLock()
		defer a.modelMu.RUnlock()
		return a.model.Modal == model.NoModal
	})

	quitApp(ft)
	waitRun(t, done)
	a.modelMu.RLock()
	sessions, preSession := len(a.model.Sessions), a.model.PreSession
	a.modelMu.RUnlock()
	if sessions != 0 {
		t.Fatalf("sessions = %d, want none in -s mode", sessions)
	}
	if preSession != nil {
		t.Fatalf("pre-session = %#v, want nil in -s mode", preSession)
	}
}

// TestStartupSettingsEditsRemote 验证 -s 设置页可直接编辑随行服务器参数并
// 写回 config.json（无任何 agent 连接）。
func TestStartupSettingsEditsRemote(t *testing.T) {
	setConfigDir(t)
	ft := newFakeTerm()
	a := New(ft, acp.NewOfflineBackend())
	a.SetStartupSettings(true)
	done := runApp(t, a)

	waitCondition(t, "settings modal opened", func() bool {
		a.modelMu.RLock()
		defer a.modelMu.RUnlock()
		return a.model.Modal == model.ModalSettings
	})
	// 下移到「随行服务器」分组行（第 6 行），Enter 展开后再下移到
	// 「默认随行主机」并输入主机名。
	for range 5 {
		ft.sendKey(input.SimpleKey(input.KeyDown))
	}
	ft.sendKey(input.SimpleKey(input.KeyEnter))
	waitCondition(t, "companion group expanded", func() bool {
		a.modelMu.RLock()
		defer a.modelMu.RUnlock()
		return a.model.SettingsRemoteExpanded
	})
	// 第 7 行是随行控制平面，再下移一行到「默认随行主机」。
	ft.sendKey(input.SimpleKey(input.KeyDown))
	ft.sendKey(input.SimpleKey(input.KeyDown))
	ft.sendKey(input.SimpleKey(input.KeyEnter))
	for _, r := range "alk-box" {
		ft.sendKey(input.RuneKey(r, input.ModNone))
	}
	ft.sendKey(input.SimpleKey(input.KeyEnter))

	waitCondition(t, "remote hostname saved", func() bool {
		values, err := config.Load()
		return err == nil && values.Remote != nil && values.Remote.Hostname == "alk-box"
	})

	ft.sendKey(input.SimpleKey(input.KeyEsc))
	waitCondition(t, "settings modal closed", func() bool {
		a.modelMu.RLock()
		defer a.modelMu.RUnlock()
		return a.model.Modal == model.NoModal
	})
	quitApp(ft)
	waitRun(t, done)
}
