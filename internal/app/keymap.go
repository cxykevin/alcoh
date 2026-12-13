package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cxykevin/alcoh/internal/acp"
	"github.com/cxykevin/alcoh/internal/config"
	"github.com/cxykevin/alcoh/internal/i18n"
	"github.com/cxykevin/alcoh/internal/input"
	"github.com/cxykevin/alcoh/internal/model"
	"github.com/cxykevin/alcoh/internal/renderer"
	"github.com/cxykevin/alcoh/internal/view"
	"github.com/cxykevin/alcoh/internal/widget"
)

// escRewindWindow 是"输入框为空时连按两次 Esc 打开撤回选择器"的连按判定窗口。
const escRewindWindow = 500 * time.Millisecond

// dispatchKey 分发按键事件（插件按键拦截优先，再按模态/视图）。
func (a *App) dispatchKey(ke input.KeyEvent) {
	// 插件 key hooks：仅当命中插件声明的按键绑定时才发起 IPC；返回 handled
	// 时该键被插件消费，不再进入默认分发。
	if a.pluginKeyHook(ke) {
		return
	}
	m := a.model
	switch m.Modal {
	case model.ModalPermission:
		a.permissionKey(ke)
		return
	case model.ModalElicitation:
		a.elicitationKey(ke)
		return
	case model.ModalHelp:
		if ke.Type == input.KeyEsc || ke.Type == input.KeyRune && ke.Rune == '?' {
			m.SetModal(model.NoModal)
		}
		return
	case model.ModalExitConfirm:
		if ke.Type == input.KeyRune && ke.Rune == 'y' {
			m.Quitting = true
		} else if ke.Type == input.KeyRune && ke.Rune == 'n' || ke.Type == input.KeyEsc {
			m.SetModal(model.NoModal)
		}
		return
	case model.ModalSettings:
		a.settingsKey(ke)
		return
	case model.ModalEffort:
		a.effortKey(ke)
		return
	case model.ModalModel:
		a.modelKey(ke)
		return
	case model.ModalRewind:
		a.rewindKey(ke)
		return
	case model.ModalMsgQueue:
		a.queueKey(ke)
		return
	case model.ModalCron:
		a.cronKey(ke)
		return
	case model.ModalGoal:
		a.goalKey(ke)
		return
	case model.ModalTasks:
		a.tasksKey(ke)
		return
	case model.ModalDirPicker:
		a.dirPickerKey(ke)
		return
	case model.ModalServer:
		a.serverConfigKey(ke)
		return
	case model.ModalPlugins:
		a.pluginsConfigKey(ke)
		return
	case model.ModalOnboarding:
		a.onboardingKey(ke)
		return
	case model.ModalConnect:
		a.connectKey(ke)
		return
	}

	if ke.IsCtrl() && ke.Rune == 'q' {
		m.SetModal(model.ModalExitConfirm)
		return
	}
	if ke.IsCtrl() && ke.Rune == 'l' {
		a.render()
		return
	}
	if ke.IsCtrl() && ke.Rune == ',' {
		m.OpenSettings()
		return
	}
	if ke.IsCtrl() && ke.Rune == 'c' {
		a.handleCtrlC()
		return
	}
	if ke.IsCtrl() && (ke.Rune == 'o' || ke.Rune == 't') {
		a.cycleBodyDetail()
		return
	}
	// Ctrl+V 读取系统剪贴板：图片插入 [Image] 占位符，文本按普通粘贴插入。
	// 终端自身把 Ctrl+V 映射成括号粘贴时走 KeyPaste 分支，不会到这里。
	if ke.IsCtrl() && ke.Rune == 'v' {
		if m.View == model.ViewSession && !m.ShellPanel && !m.QueueFocused && a.queueEdit == nil {
			a.pasteClipboard()
			return
		}
	}
	// ? 帮助：仅当输入框为空时触发；输入框有内容时 "?" 按普通字符输入。
	if ke.Type == input.KeyRune && ke.Rune == '?' && m.InputEmpty() {
		m.SetModal(model.ModalHelp)
		return
	}

	switch m.View {
	case model.ViewHome:
		a.homeKey(ke)
	case model.ViewSession:
		a.sessionKey(ke)
	}
}

// swapInputStash 把主输入框当前内容与暂存区交换（Ctrl+D），并同步斜杠命令面板。
func (a *App) swapInputStash() {
	if a.model.Input == nil {
		return
	}
	a.model.Input.SwapStash()
	a.model.UpdateSlashState()
	a.refreshAtCompletion()
}

func (a *App) homeKey(ke input.KeyEvent) {
	m := a.model
	// 列表聚焦模式：上下移动选中，Enter 恢复，d 删除，Esc/右键返回输入框。
	if m.HomeListFocused {
		switch {
		case ke.Type == input.KeyUp && m.HomeSelected > 0:
			m.HomeSelected--
		case ke.Type == input.KeyDown && m.HomeSelected < len(m.Sessions)-1:
			m.HomeSelected++
			a.maybeLoadMoreSessions()
		case ke.Type == input.KeyEnter:
			m.HomeListFocused = false
			if len(m.Sessions) > 0 {
				sel := max(m.HomeSelected, 0)
				if sel < len(m.Sessions) {
					a.resumeSession(m.Sessions[sel].SessionID)
				}
			}
		case ke.Type == input.KeyRune && ke.Rune == 'r':
			a.refreshSessionsLocked()
		case ke.Type == input.KeyRune && ke.Rune == 'd':
			if m.HomeSelected >= 0 && m.HomeSelected < len(m.Sessions) {
				a.deleteSession(m.Sessions[m.HomeSelected].SessionID)
			}
		case ke.Type == input.KeyEsc || ke.Type == input.KeyRight:
			m.HomeListFocused = false
		}
		return
	}

	// 命令输入面板：输入 / 时弹出命令建议列表，Enter/Tab 补全并执行本地命令。
	if m.SlashOpen {
		switch ke.Type {
		case input.KeyUp:
			m.SlashMove(-1)
			return
		case input.KeyDown:
			m.SlashMove(1)
			return
		case input.KeyTab:
			a.completeSlash()
			return
		case input.KeyEnter:
			if a.slashTokenMatchesSelection() {
				m.CloseSlash()
				if a.tryLocalSlashCommand() {
					return
				}
				if text := m.SubmitHomeInput(); text != "" {
					if !a.usePreSession(text) {
						m.PendingInitialPrompt = text
						a.createSession()
					}
				}
				return
			}
			a.completeSlash()
			return
		case input.KeyEsc:
			m.CloseSlash()
			return
		}
	}

	// @ 文件引用补全（首页输入框同样可用）：↑↓ 移动、Tab/Enter 补全、Esc 关闭。
	// 选中项变化时同步换预览文件（refreshAtPreview 内部按路径去重）。
	if m.AtOpen {
		switch ke.Type {
		case input.KeyUp:
			m.AtMove(-1)
			a.refreshAtPreview()
			return
		case input.KeyDown:
			m.AtMove(1)
			a.refreshAtPreview()
			return
		case input.KeyTab:
			if m.CompleteAt() {
				a.refreshAtCompletion()
			}
			return
		case input.KeyEnter:
			if _, ok := m.AtSelectedEntry(); ok {
				m.CompleteAt()
				a.refreshAtCompletion()
				return
			}
			m.CloseAt()
		case input.KeyEsc:
			m.CloseAt()
			return
		}
	}

	// 输入框内按左键（光标在行首时）：显示并全屏聚焦会话列表。
	if !m.HomeListFocused && !m.SlashOpen && ke.Type == input.KeyLeft && !ke.IsAlt() && !ke.IsCtrl() && m.Input.CX == 0 && m.Input.CY == 0 {
		m.HomeListFocused = true
		if m.HomeSelected < 0 && len(m.Sessions) > 0 {
			m.HomeSelected = 0
		}
		a.maybeLoadMoreSessions()
		return
	}

	// Ctrl+D 在主输入框上交换当前内容与暂存区；必须在空输入 d 删除会话之前处理。
	if ke.IsCtrl() && ke.Rune == 'd' {
		a.swapInputStash()
		return
	}

	// 输入框为空时 d 为删除会话快捷键（选中项为当前列表选中，未选中时忽略）。
	// 必须在 InputBox.OnKey 之前处理：否则 d 会被当作普通字符插入输入框。
	if !m.SlashOpen && ke.Type == input.KeyRune && ke.Rune == 'd' && m.Input.Text() == "" {
		if m.HomeSelected >= 0 && m.HomeSelected < len(m.Sessions) {
			a.deleteSession(m.Sessions[m.HomeSelected].SessionID)
		}
		return
	}

	ib := &widget.InputBox{Buf: m.Input, Style: a.view.Theme.Style(a.view.Theme.Text)}
	if ib.OnKey(ke) {
		m.UpdateSlashState()
		a.refreshAtCompletion()
		return
	}
	switch {
	case ke.Type == input.KeyUp:
		if m.Input.Text() == "" && m.HomeSelected > 0 {
			m.HomeSelected--
		}
	case ke.Type == input.KeyDown:
		if m.Input.Text() == "" && m.HomeSelected < len(m.Sessions)-1 {
			m.HomeSelected++
			a.maybeLoadMoreSessions()
		}
	case ke.Type == input.KeyEnter:
		if a.tryLocalSlashCommand() {
			return
		}
		if text := m.SubmitHomeInput(); text != "" {
			// 正常输入 prompt：直接复用主页预创建会话，不删除也不新建。
			if !a.usePreSession(text) {
				m.PendingInitialPrompt = text
				a.createSession()
			}
			return
		}
		if len(m.Sessions) > 0 {
			sel := max(m.HomeSelected, 0)
			if sel < len(m.Sessions) {
				a.resumeSession(m.Sessions[sel].SessionID)
			}
		}
	case ke.Type == input.KeyEsc:
		m.Quitting = true
	}
}

func (a *App) killSelectedShell() {
	s := a.model.SelectedShell()
	if s == nil || a.sess == nil {
		return
	}
	if s.Finished() {
		// 历史段的 shell 已经结束，停止请求没有意义：只保留内容供查看。
		a.model.ShowInfo(i18n.T("该 shell 已结束，可查看内容但无法停止"))
		return
	}
	control, ok := a.sess.(acp.TerminalControl)
	if !ok {
		a.model.ShowError("alkaid0 v0.5 terminal control unavailable")
		return
	}
	id := s.ID
	a.startCommand(commandResult{kind: commandTerminalStop, sessionID: a.sess.ID(), terminalID: id}, func(ctx context.Context) (acp.Session, error) {
		return nil, control.StopTerminal(ctx, id)
	})
}

// refreshShellHistory 拉取已结束 shell 的内容（alkaid0 v0.6 terminal/history）。
// 服务端未声明 v0.6 时静默跳过：这种情况下历史段只包含本地已知的、
// 本次运行期间结束的 shell；结果经 TerminalHistoryEvent 应用到模型。
func (a *App) refreshShellHistory() {
	if a.sess == nil || !a.model.SupportsAlkaid0V06() {
		return
	}
	control, ok := a.sess.(acp.TerminalControl)
	if !ok {
		return
	}
	session := a.sess
	a.startCommand(commandResult{kind: commandTerminalHistory, sessionID: session.ID()}, func(ctx context.Context) (acp.Session, error) {
		_, err := control.TerminalHistory(ctx, "")
		return nil, err
	})
}

// maybeLoadEarlierHistory 在视口停在正文顶部时续取更早的一页。
// 滚轮、PgUp 与消息区按键共用这条路径：alkaid0 v0.6 的历史回放是"从最新往更早"
// 翻页，顶部就是当前已知历史的开端（见 docs/acp/extension.md §3.3），
// 所以"滚到头"本身就该触发加载，不要求用户先把焦点切到消息区。
func (a *App) maybeLoadEarlierHistory() {
	if a.model.AtScrollTop() {
		a.loadEarlierHistory()
	}
}

// loadEarlierHistory 取更早的一页对话历史（alkaid0 v0.6 历史回放分页，
// 见 docs/acp/extension.md §3.3）。回放的消息由服务端经 session/update 推送，
// 与首屏一致；这里只负责发起请求与维护加载中状态。服务端未声明 v0.6、
// 会话句柄未实现分页、或已经翻到活跃分支最早一条时不发请求。
func (a *App) loadEarlierHistory() {
	if a.sess == nil || !a.model.HasActive() {
		return
	}
	if a.model.Active.HistoryLoading {
		return
	}
	pager, ok := a.sess.(acp.HistoryPager)
	if !ok || !pager.MoreHistory() {
		return
	}
	// 回放的消息按服务端 messageId 归位：dbID 更小的旧消息插到已知消息之前，
	// 视口锚定才按"新增内容在正文前面"补偿（见 SessionState.sortMessagesByID）。
	// alkaid0 v0.4 会话在激活时已启用，这里保证其它实现分页的后端同样按 ID 定序。
	a.model.Active.SetAlkaid0MessageOrdering(true)
	a.model.SetHistoryLoading(true)
	session := a.sess
	a.startCommand(commandResult{kind: commandHistoryPage, sessionID: session.ID()}, func(ctx context.Context) (acp.Session, error) {
		_, err := pager.LoadEarlierHistory(ctx)
		return nil, err
	})
}

// refreshShellTerminals 查询当前活动终端（alkaid0 v0.5 terminal/list）。
// 前台 run（不带 background）不会推送 start/running，只有这次查询才能把正在运行的
// 终端列出来；结果经 TerminalListEvent 并入模型的活动段。
func (a *App) refreshShellTerminals() {
	if a.sess == nil || !a.model.SupportsAlkaid0V05() {
		return
	}
	control, ok := a.sess.(acp.TerminalControl)
	if !ok {
		return
	}
	session := a.sess
	a.startCommand(commandResult{kind: commandTerminalList, sessionID: session.ID()}, func(ctx context.Context) (acp.Session, error) {
		_, err := control.ListTerminals(ctx)
		return nil, err
	})
}

// refreshSelectedShell 取回选中活动终端的最新内容：terminal/status 成功后服务端会
// 立即推送一条 full 更新，面板预览随之刷新（历史段由 refreshShellHistory 负责）。
func (a *App) refreshSelectedShell() {
	s := a.model.SelectedShell()
	if s == nil || s.Finished() || a.sess == nil {
		return
	}
	control, ok := a.sess.(acp.TerminalControl)
	if !ok {
		return
	}
	session := a.sess
	id := s.ID
	a.startCommand(commandResult{kind: commandTerminalStatus, sessionID: session.ID()}, func(ctx context.Context) (acp.Session, error) {
		_, err := control.TerminalStatus(ctx, id)
		return nil, err
	})
}

// refreshSelectedWorkflow 查询选中 workflow 终端的完整快照（alkaid0 v0.5
// workflow/status）。图与节点状态平时靠推送累积，这里在进入面板 / 刷新 / 切换选中
// 时补一次全量快照：断线重连、或打开一个早已结束的 workflow 也能立刻看到完整的图、
// 节点状态与日志。结果经 WorkflowStatusEvent 应用到模型。
func (a *App) refreshSelectedWorkflow() {
	s := a.model.SelectedShell()
	if s == nil || a.sess == nil || !s.IsWorkflow() || !a.model.SupportsAlkaid0V05() {
		return
	}
	control, ok := a.sess.(acp.WorkflowControl)
	if !ok {
		return
	}
	session := a.sess
	runID := s.ID
	a.startCommand(commandResult{kind: commandTerminalWorkflowStatus, sessionID: session.ID(), terminalID: runID}, func(ctx context.Context) (acp.Session, error) {
		_, err := control.WorkflowStatus(ctx, runID)
		return nil, err
	})
}

// refreshShellOnEntry 进入会话时同步一次 shells 状态：活动终端 + 已结束终端。
func (a *App) refreshShellOnEntry() {
	a.refreshShellTerminals()
	a.refreshShellHistory()
}

// refreshShellPanel 刷新整个 shells 面板：活动终端列表 + 历史段 + 选中终端内容。
func (a *App) refreshShellPanel() {
	a.refreshShellTerminals()
	a.refreshShellHistory()
	a.refreshSelectedShell()
	a.refreshSelectedWorkflow()
}

func (a *App) sessionKey(ke input.KeyEvent) {
	m := a.model
	// 连按两次 Esc 只认相邻的两次 Esc：其它按键打断计数，避免隔很久的两次
	// Esc 被当成连按。
	if ke.Type != input.KeyEsc {
		a.escRewindAt = time.Time{}
	}
	if m.SlashOpen {
		switch ke.Type {
		case input.KeyUp:
			m.SlashMove(-1)
			return
		case input.KeyDown:
			m.SlashMove(1)
			return
		case input.KeyTab:
			a.completeSlash()
			return
		case input.KeyEnter:
			// Enter 与 Tab 一致做命令补全；若当前 token 已精确匹配选中命令，
			// 则直接执行本地命令 / 提交 prompt，避免要求用户再按一次 Enter。
			if a.slashTokenMatchesSelection() {
				m.CloseSlash()
				// 正在编辑排队项时，输入框内容属于该排队项，不当作斜杠命令执行。
				if a.queueEdit == nil && a.tryLocalSlashCommand() {
					return
				}
				a.submitPrompt()
				return
			}
			a.completeSlash()
			return
		case input.KeyEsc:
			m.CloseSlash()
			return
		}
	}
	// @ 文件引用补全：↑↓ 移动、Tab/Enter 补全、Esc 关闭。Enter 只在有选中项
	// 时拦截（补全而不是提交），无匹配时放行给普通提交，避免无法发送。
	// 选中项变化时同步换预览文件（refreshAtPreview 内部按路径去重）。
	if m.AtOpen {
		switch ke.Type {
		case input.KeyUp:
			m.AtMove(-1)
			a.refreshAtPreview()
			return
		case input.KeyDown:
			m.AtMove(1)
			a.refreshAtPreview()
			return
		case input.KeyTab:
			if m.CompleteAt() {
				a.refreshAtCompletion()
			}
			return
		case input.KeyEnter:
			if _, ok := m.AtSelectedEntry(); ok {
				m.CompleteAt()
				a.refreshAtCompletion()
				return
			}
			m.CloseAt()
		case input.KeyEsc:
			m.CloseAt()
			return
		}
	}
	// Shell panel owns Esc: fullscreen -> split panel -> session.
	if m.ShellPanel {
		switch ke.Type {
		case input.KeyEsc:
			if m.ShellFullscreen {
				m.ShellFullscreen = false
			} else {
				m.CloseShellPanel()
			}
			return
		case input.KeyEnter:
			m.ShellFullscreen = true
			return
		case input.KeyUp:
			if m.ShellSelected > 0 {
				m.ShellSelected--
				// 切到另一个终端：预览始终从最新输出（底部）开始。
				m.ResetShellPreviewScroll()
				a.refreshSelectedWorkflow()
			}
			return
		case input.KeyDown:
			if m.ShellSelected < len(m.Shells())-1 {
				m.ShellSelected++
				m.ResetShellPreviewScroll()
				a.refreshSelectedWorkflow()
			}
			return
		case input.KeyTab:
			// workflow 终端：Tab 换到下一个节点（Shift+Tab 回上一个），图下方
			// 那一栏跟随选中；其它终端忽略。
			delta := 1
			if ke.IsShift() {
				delta = -1
			}
			m.SelectWorkflowNode(delta)
			return
		case input.KeyLeft:
			// ←→ 切换图下方那一栏的页签：Agent 列表 ⇄ 节点日志（画布平移走 hjkl）。
			m.SwitchWorkflowPane(-1)
			return
		case input.KeyRight:
			m.SwitchWorkflowPane(1)
			return
		case input.KeyPageUp:
			// PgUp/PgDn 滚动预览内容（回看历史输出）：workflow 终端翻下栏当前页签
			// （一屏），其它终端滚动终端内容。
			if m.ScrollWorkflowPanePage(1) {
				return
			}
			m.ScrollShellPreview(m.ShellPreviewHeight())
			return
		case input.KeyPageDown:
			if m.ScrollWorkflowPanePage(-1) {
				return
			}
			m.ScrollShellPreview(-m.ShellPreviewHeight())
			return
		case input.KeyRune:
			if ke.IsCtrl() || ke.IsAlt() {
				return
			}
			switch ke.Rune {
			case 'x':
				a.killSelectedShell()
				return
			case 'r':
				a.refreshShellPanel()
				return
			case 'h':
				// hjkl 平移 workflow 图画布（一次半个分栏）；←→ 留给下栏页签切换。
				m.PanWorkflow(-1, 0)
				return
			case 'l':
				m.PanWorkflow(1, 0)
				return
			case 'j':
				m.PanWorkflow(0, 1)
				return
			case 'k':
				m.PanWorkflow(0, -1)
				return
			}
		}
		return
	}
	// 排队框焦点：↑↓ 选择、Tab/空格/i 编辑、Backspace/Delete 删除。
	// ↑ 在队列最顶上再按一次才交还输入框（浏览 history）。
	if m.QueueFocused {
		switch ke.Type {
		case input.KeyUp:
			if m.QueueFocusMove(-1) {
				return
			}
			m.BlurQueue()
			ib := &widget.InputBox{Buf: m.Input, Style: a.view.Theme.Style(a.view.Theme.Text)}
			if ib.OnKey(ke) {
				m.UpdateSlashState()
				a.refreshAtCompletion()
			}
			return
		case input.KeyDown:
			m.QueueFocusMove(1)
			return
		case input.KeyTab:
			a.startQueueEdit()
			return
		case input.KeyBackspace, input.KeyDelete:
			a.deleteFocusedQueueItem()
			return
		case input.KeyEsc:
			m.BlurQueue()
			return
		case input.KeyRune:
			if ke.IsCtrl() || ke.IsAlt() {
				return
			}
			if ke.Rune == ' ' || ke.Rune == 'i' {
				a.startQueueEdit()
			}
			return
		}
		return
	}
	// Esc 取消排队项编辑（输入框内容属于该排队项，不打断 agent 运行）。
	if ke.Type == input.KeyEsc && a.queueEdit != nil {
		a.cancelQueueEdit()
		return
	}
	// Esc 在会话视图的语义：
	//   1. 会话运行中（含等待确认）：打断本次运行，与输入框内容无关；
	//   2. 会话严格 idle 且输入框为空：连按两次（escRewindWindow 内）打开
	//      撤回选择器；其它状态不接受连按。
	if ke.Type == input.KeyEsc {
		if m.HasActive() && m.Active.Running() {
			a.escRewindAt = time.Time{}
			a.cancelCurrent()
			return
		}
		if !m.HasActive() || m.Active.State != acp.StateIdle || !m.InputEmpty() {
			a.escRewindAt = time.Time{}
			return
		}
		now := time.Now()
		if !a.escRewindAt.IsZero() && now.Sub(a.escRewindAt) <= escRewindWindow {
			a.escRewindAt = time.Time{}
			a.startRewind()
			return
		}
		a.escRewindAt = now
		return
	}
	if ke.Type == input.KeyTab {
		m.Focus = model.FocusMessage - m.Focus
		return
	}
	// PgUp/PgDn 始终滚动消息区，即便焦点在输入框；
	// 输入框内的 MoveBufferStart/End 由 Ctrl+Home/End 或滚轮补齐。
	if ke.Type == input.KeyPageUp || ke.Type == input.KeyPageDown {
		_, h := a.term.Size()
		page := max(h/2, 1)
		if ke.Type == input.KeyPageUp {
			m.ScrollUp(page)
			// 焦点在输入框时 PgUp 同样会滚到正文顶部：续取更早一页。
			a.maybeLoadEarlierHistory()
		} else {
			m.ScrollDown(page)
		}
		return
	}
	if ke.Type == input.KeyDown && m.Input.HistPos < 0 && m.CanOpenShellPanel() {
		m.OpenShellPanel()
		// 打开面板时顺带刷新：服务端 v0.6 可返回本次会话此前（含上一次运行）
		// 已结束 shell 的内容，terminal/status 可立即取回活动终端的最新内容。
		a.refreshShellPanel()
		return
	}
	if m.Focus == model.FocusMessage {
		a.messageKey(ke)
		return
	}
	// 存在排队项时 ↑ 先聚焦输入框上方的排队框；在排队框里到顶再按 ↑ 才回到
	// 输入历史（见上面的 QueueFocused 分支）。
	if ke.Type == input.KeyUp && a.queueEdit == nil && !m.SlashOpen && len(m.QueueItems()) > 0 {
		if m.FocusQueue() {
			return
		}
	}
	// Ctrl+D 在主输入框上交换当前内容与暂存区（输入为空时也一样，可召回暂存）。
	if ke.IsCtrl() && ke.Rune == 'd' {
		a.swapInputStash()
		return
	}
	ib := &widget.InputBox{Buf: m.Input, Style: a.view.Theme.Style(a.view.Theme.Text)}
	if ib.OnKey(ke) {
		m.UpdateSlashState()
		a.refreshAtCompletion()
		return
	}
	switch {
	case ke.Type == input.KeyEnter:
		// 编辑排队项：回车提交该条目的新内容（走 msgqueue/update），不发送 prompt。
		if a.queueEdit != nil {
			a.submitQueueEdit()
			return
		}
		if a.tryLocalSlashCommand() {
			return
		}
		a.submitPrompt()
	case ke.Type == input.KeyRune && ke.Rune == 'x' && m.Input.Text() == "":
		a.goHome()
	}
}

// slashTokenMatchesSelection 判断输入框首个 token 是否已与选中命令一致（含末尾空格情形）。
func (a *App) slashTokenMatchesSelection() bool {
	sel := a.model.SlashSelectedCommand()
	if sel == "" {
		return false
	}
	name, _ := splitFirstToken(a.model.Input.Text())
	return name == sel
}

// completeSlash 将当前选中命令写入输入框首个 token，保留后续参数。
func (a *App) completeSlash() {
	command := a.model.SlashSelectedCommand()
	if command == "" {
		return
	}
	a.model.Input.ReplaceFirstToken(command)
	a.model.UpdateSlashState()
}

// refreshAtCompletion 在输入框内容/光标变化后刷新 @ 文件引用选择框，并在
// 当前目录尚未加载时异步请求 fs/read。同一目录的请求在飞行期间不重复发送
// （atInflight 去重），结果由 applyCommandResult 的 commandAtList 分支应用。
// 选中项变化时同时刷新文件预览（见 refreshAtPreview）。
func (a *App) refreshAtCompletion() {
	m := a.model
	m.UpdateAtState()
	if !m.AtOpen {
		m.ClearAtPreview()
		return
	}
	a.refreshAtPreview()
	if !m.AtLoading {
		return
	}
	dir := m.AtDir
	sessionID := ""
	if a.sess != nil {
		sessionID = a.sess.ID()
	}
	if a.atInflight[sessionID+"\x00"+dir] {
		return
	}
	a.loadAtEntries(dir)
}

// refreshAtPreview 加载 @ 选择框当前选中文件的预览（fs/read 前
// model.PreviewMaxBytes 字节）。目录或不支持文件系统的服务端不请求；同一文件
// 已加载/加载中时不重复发送（atInflight 去重，结果由 commandAtPreview 分支应用）。
func (a *App) refreshAtPreview() {
	m := a.model
	path, ok := m.AtSelectedPath()
	if !ok {
		m.ClearAtPreview()
		return
	}
	if path == m.AtPreviewPath {
		return
	}
	if a.sess == nil {
		return
	}
	control, ok := a.sess.(acp.FSControl)
	if !ok {
		return
	}
	sessionID := a.sess.ID()
	key := sessionID + "\x00preview\x00" + path
	if a.atInflight[key] {
		return
	}
	if a.atInflight == nil {
		a.atInflight = make(map[string]bool)
	}
	a.atInflight[key] = true
	m.BeginAtPreview(path)
	a.startCommandResult(commandResult{kind: commandAtPreview, sessionID: sessionID, atPreviewPath: path}, func(ctx context.Context, result *commandResult) error {
		content, err := control.ReadFile(ctx, path, model.PreviewMaxBytes)
		result.atPreview = content
		return err
	})
}

// loadAtEntries 发起一次目录列举请求。服务端不实现 FSControl（如 demo
// backend）时直接把错误交给模型，选择框显示提示而不是反复重试。
func (a *App) loadAtEntries(dir string) {
	if a.sess == nil {
		return
	}
	control, ok := a.sess.(acp.FSControl)
	if !ok {
		a.model.ApplyAtEntries(dir, nil, fmt.Errorf("%s", i18n.T("当前服务端不支持浏览文件")))
		return
	}
	if a.atInflight == nil {
		a.atInflight = make(map[string]bool)
	}
	sessionID := a.sess.ID()
	// 去重键与 applyCommandResult 的清除键一致（"会话 + 目录"），否则同一目录
	// 的请求在飞行期间不会被拦截，每个按键都会重复发送 fs/read。
	a.atInflight[sessionID+"\x00"+dir] = true
	a.startCommandResult(commandResult{kind: commandAtList, sessionID: sessionID, atDir: dir}, func(ctx context.Context, result *commandResult) error {
		entries, err := control.ListDir(ctx, dir)
		result.atEntries = entries
		return err
	})
}

// tryLocalSlashCommand 若首个 token 恰好匹配本地命令则执行，返回是否已处理。
// 命令提交（回车）后把暂存区内容回填到输入框，与普通 prompt 提交一致。
func (a *App) tryLocalSlashCommand() bool {
	handled := a.runLocalSlashCommand()
	if handled && a.model.Input != nil {
		a.model.Input.RestoreStash()
	}
	return handled
}

// runLocalSlashCommand 执行本地斜杠命令本体；返回是否命中并处理。
func (a *App) runLocalSlashCommand() bool {
	m := a.model
	text := m.Input.Text()
	if len(text) == 0 || text[0] != '/' {
		return false
	}
	name, rest := splitFirstToken(text)
	switch name {
	case "/alcoh_help":
		m.Input.Clear()
		m.CloseSlash()
		m.SetModal(model.ModalHelp)
	case "/cd":
		m.Input.Clear()
		m.CloseSlash()
		a.dirCommand(rest)
	case "/effort":
		m.Input.Clear()
		m.CloseSlash()
		if !m.SupportsEffort() {
			m.ShowError(i18n.T("服务端未公布 thought_level 配置，/effort 不可用"))
			return true
		}
		if rest == "" {
			// 无参数：打开水平滑条弹窗。
			m.OpenEffortModal()
			return true
		}
		// 带参数：校验后直接设置。
		if !m.ValidEffortValue(rest) {
			m.ShowError(i18n.T("无效的 effort 值: %s（可选: unset/low/medium/high/xhigh/max）", rest))
			return true
		}
		a.setEffort(rest)
	case "/model":
		m.Input.Clear()
		m.CloseSlash()
		if !m.SupportsModel() {
			m.ShowError(i18n.T("服务端未公布 model 配置，/model 不可用"))
			return true
		}
		if rest == "" {
			// 无参数：打开模型选择菜单。
			m.OpenModelModal()
			return true
		}
		// 带参数：校验后直接设置。
		if !m.ValidModelValue(rest) {
			m.ShowError(i18n.T("无效的 model 值: %s", rest))
			return true
		}
		a.setModel(rest)
	case "/clear":
		m.Input.Clear()
		m.CloseSlash()
		// /clear on 不取消正在运行的会话；默认先停掉再返回会话列表。
		if rest != "on" && m.Active != nil && m.Active.Running() {
			a.cancelCurrent()
		}
		a.goHome()
		// 返回主页后重新拉取会话列表：离开会话期间的变更（本会话的新消息、
		// 其它客户端新建的会话）立即反映在主页列表上，不必再按 r 手动刷新。
		a.refreshSessionsLocked()
	case "/settings":
		m.Input.Clear()
		m.CloseSlash()
		m.OpenSettings()
	case "/server":
		m.Input.Clear()
		m.CloseSlash()
		if !m.SupportsAlkaid0() {
			m.ShowError(i18n.T("服务端未声明 alkaid0 扩展能力，/server 不可用"))
			return true
		}
		a.openServerEditor()
	case "/connect":
		m.Input.Clear()
		m.CloseSlash()
		if !m.SupportsAlkaid0() {
			m.ShowError(i18n.T("服务端未声明 alkaid0 扩展能力，/connect 不可用"))
			return true
		}
		a.openConnect()
	case "/plugins":
		m.Input.Clear()
		m.CloseSlash()
		a.openPluginsEditor()
	case "/rewind":
		m.Input.Clear()
		m.CloseSlash()
		if !m.SupportsAlkaid0V06() {
			m.ShowError(i18n.T("服务端未声明 alkaid0 v0.6 能力，/rewind 不可用"))
			return true
		}
		a.startRewind()
	case "/queue":
		m.Input.Clear()
		m.CloseSlash()
		a.openMsgQueue()
	case "/cron":
		m.Input.Clear()
		m.CloseSlash()
		a.openCron()
	case "/goal":
		m.Input.Clear()
		m.CloseSlash()
		a.goalCommand(rest)
	case "/tasks":
		m.Input.Clear()
		m.CloseSlash()
		a.openTasks()
	case "/background":
		// 客户端覆盖指令：直接发送服务端 /background 命令，始终不进入消息
		// 队列、不打断当前运行、不走插件 prompt hooks（见 backgroundCommand）。
		m.Input.Clear()
		m.CloseSlash()
		a.backgroundCommand(rest)
	default:
		// 插件注册的斜杠命令（/xxx 开头的 token 未命中本地命令时尝试插件）。
		return a.runPluginCommand(name, rest)
	}
	return true
}

func splitFirstToken(text string) (name, rest string) {
	end := len(text)
	for i, r := range text {
		if r == ' ' || r == '\t' {
			end = i
			break
		}
	}
	name = text[:end]
	if end < len(text) {
		rest = text[end+1:]
	}
	return name, rest
}

func (a *App) settingsKey(ke input.KeyEvent) {
	m := a.model
	// 随行服务器参数行编辑态：文本输入、Enter 保存、Esc 取消、Backspace 删除。
	if m.SettingsEditing {
		switch ke.Type {
		case input.KeyEnter:
			if m.CommitSettingsEdit() {
				a.saveSettings()
			}
		case input.KeyEsc:
			m.CancelSettingsEdit()
		case input.KeyBackspace, input.KeyDelete:
			m.BackspaceSettingsEdit()
		case input.KeyPaste:
			for _, r := range ke.Text {
				m.AppendSettingsRune(r)
			}
		case input.KeyRune:
			m.AppendSettingsRune(ke.Rune)
		}
		return
	}
	switch ke.Type {
	case input.KeyUp:
		m.MoveSettings(-1, m.SettingsVisibleRows())
	case input.KeyDown:
		m.MoveSettings(1, m.SettingsVisibleRows())
	case input.KeyLeft:
		if m.CycleColorMode(-1) || m.CycleLanguage(-1) {
			a.saveSettings()
		}
	case input.KeyRight:
		if m.CycleColorMode(1) || m.CycleLanguage(1) {
			a.saveSettings()
		}
	case input.KeyEnter:
		// 随行服务器分组行：Enter 展开/折叠其参数子行。
		if m.ToggleSettingsGroup() {
			return
		}
		if m.ToggleSetting() {
			a.saveSettings()
			return
		}
		// 随行服务器参数行：Enter 进入文本编辑（提交时自动保存）。
		m.BeginSettingsEdit()
	case input.KeyEsc:
		m.SetModal(model.NoModal)
	}
}

// effortKey 处理推理强度滑条弹窗按键：左右移动、回车确认、Esc 取消。
func (a *App) effortKey(ke input.KeyEvent) {
	m := a.model
	switch ke.Type {
	case input.KeyLeft:
		m.EffortMove(-1)
	case input.KeyRight:
		m.EffortMove(1)
	case input.KeyEnter:
		a.setEffort(m.EffortSelectedValue())
	case input.KeyEsc:
		m.CancelEffort()
	}
}

// setEffort 通过 session/set_config_option 设置推理强度（thought_level）。
func (a *App) setEffort(value string) {
	if value == "" || a.sess == nil {
		return
	}
	session := a.sess
	a.startCommand(commandResult{kind: commandSessionAction, sessionID: session.ID()}, func(ctx context.Context) (acp.Session, error) {
		return nil, session.SetConfigOption(ctx, "thought_level", "select", value)
	})
}

// modelKey 处理模型选择菜单按键：上下移动、回车确认、Esc 取消。
func (a *App) modelKey(ke input.KeyEvent) {
	m := a.model
	switch ke.Type {
	case input.KeyUp:
		m.ModelMove(-1)
	case input.KeyDown:
		m.ModelMove(1)
	case input.KeyEnter:
		a.setModel(m.ModelSelectedValue())
	case input.KeyEsc:
		m.CancelModel()
	}
}

// setModel 通过 session/set_config_option 设置模型。configId 取服务端公布的
// model 配置项；ACP v2 中 select 类配置使用 type="id"。
func (a *App) setModel(value string) {
	if value == "" || a.sess == nil {
		return
	}
	opt := a.model.ActiveModelConfig()
	if opt == nil {
		return
	}
	session := a.sess
	configID := opt.ConfigID
	a.startCommand(commandResult{kind: commandSessionAction, sessionID: session.ID()}, func(ctx context.Context) (acp.Session, error) {
		return nil, session.SetConfigOption(ctx, configID, "id", value)
	})
}

// openServerEditor 打开服务端配置编辑器并异步拉取配置（config/get）。
func (a *App) openServerEditor() {
	m := a.model
	if !m.SupportsAlkaid0() {
		m.ShowError(i18n.T("服务端未声明 alkaid0 扩展能力"))
		return
	}
	m.OpenServer()
	a.serverCfgFocus = nil // 每次打开重置新增项重定向目标
	a.startConfigGet()
}

// startConfigGet 异步调用 alk.cxykevin.top/config/get，结果经 applyCommandResult
// 写入模型配置树（commandConfigGet）。每次发起递增 cfgGetSeq，结果携带该序号，
// 晚回的旧序号结果会被 applyCommandResult 丢弃。
func (a *App) startConfigGet() {
	if a.runCtx == nil {
		return
	}
	a.cfgGetSeq++
	seq := a.cfgGetSeq
	ctx := a.runCtx
	a.commandWG.Go(func() {
		cfg, err := a.backend.GetConfig(ctx)
		select {
		case a.commands <- commandResult{kind: commandConfigGet, cfgSeq: seq, config: cfg, err: err}:
		case <-ctx.Done():
		}
	})
}

// applyConfigSet 通过 alk.cxykevin.top/config/set 部分更新服务端配置并持久化。
// 写回按发出顺序串行：有 set 在途时 patch 排队，前一个完成后再发送下一个，
// 避免并发 config/set 乱序导致旧的完整对象 patch 覆盖紧接着的字段编辑。
// 写回开始即置 Saving，直到全部写回与随后的全量重载完成才解除（期间阻塞改动）。
func (a *App) applyConfigSet(patch json.RawMessage) {
	if len(patch) == 0 {
		return
	}
	if ed := a.model.ServerCfg; ed != nil {
		ed.Saving = true
	}
	if a.cfgWriteBusy {
		a.cfgWriteQueue = append(a.cfgWriteQueue, patch)
		return
	}
	a.sendConfigSet(patch)
}

// sendConfigSet 实际发送一个 config/set，并标记写回在途。
func (a *App) sendConfigSet(patch json.RawMessage) {
	a.cfgWriteBusy = true
	a.startCommand(commandResult{kind: commandConfigSet}, func(ctx context.Context) (acp.Session, error) {
		return nil, a.backend.SetConfig(ctx, patch)
	})
}

// nextConfigSet 在当前 config/set 完成后调用：发送队列中的下一个 patch，
// 全部写回完成后触发整配置重载（config/get 重建，展示以服务端为准）。
// 重载完成（applyCommandResult 应用）后解除 Saving 阻塞。
func (a *App) nextConfigSet() {
	if len(a.cfgWriteQueue) > 0 {
		next := a.cfgWriteQueue[0]
		a.cfgWriteQueue = a.cfgWriteQueue[1:]
		a.sendConfigSet(next)
		return
	}
	a.cfgWriteBusy = false
	a.startConfigGet()
}

// serverConfigKey 处理服务端配置编辑器（ModalServer）按键。
// 编辑即自动保存：修改标量、增删集合项后立即构造部分更新 patch 写回。
func (a *App) serverConfigKey(ke input.KeyEvent) {
	m := a.model
	ed := m.ServerCfg
	if ed == nil {
		// 配置尚未加载：仅 Esc 可关闭。
		if ke.Type == input.KeyEsc {
			a.closeServerEditor()
		}
		return
	}
	if ed.Saving {
		// 写回/全量重载进行中：阻塞新改动，仅 Esc 可关闭（在途写回仍在后台完成，
		// 其余排队写回放弃，重载结果因编辑器已关闭而被丢弃）。
		if ke.Type == input.KeyEsc {
			a.closeServerEditor()
			a.serverCfgFocus = nil
			a.cfgWriteQueue = nil
			a.cfgWriteBusy = false
		}
		return
	}
	if a.configEditorKey(ke, ed, func() {
		a.startConfigGet() // 重新拉取，丢弃本地未写回状态
	}) {
		return
	}
	if ke.Type == input.KeyEsc {
		a.closeServerEditor()
	}
}

// pluginsConfigKey 处理本地配置编辑器（ModalPlugins）按键，与 serverConfigKey
// 共用同一套导航/编辑逻辑（configEditorKey），仅写回目标为本地 config.json。
func (a *App) pluginsConfigKey(ke input.KeyEvent) {
	m := a.model
	ed := m.PluginsCfg
	if ed == nil {
		// 配置尚未加载：仅 Esc 可关闭。
		if ke.Type == input.KeyEsc {
			m.ClosePlugins()
		}
		return
	}
	if a.configEditorKey(ke, ed, func() {
		a.reloadPluginsConfig() // 重新读取本地配置，丢弃未保存改动
	}) {
		return
	}
	if ke.Type == input.KeyEsc {
		m.ClosePlugins()
	}
}

// configEditorKey 处理配置树编辑器的公共按键（导航/编辑/新增键输入）。
// onRefresh 是 "r" 重新加载的钩子（服务端重新 config/get，本地重新读盘）。
// 返回 true 表示按键已处理；Esc 关闭由调用方决定。
func (a *App) configEditorKey(ke input.KeyEvent, ed *model.ConfigEditor, onRefresh func()) bool {
	if ed.FullscreenEdit {
		a.ruleEditorKey(ke, ed)
		return true
	}
	if ed.PickingModel {
		// 模型选择框：↑↓ 移动、Enter 写回选中模型的键、Esc 放弃；e 退回手工
		// 输入值（需要写入不在 Model.Models 里的引用值时使用）。
		switch {
		case ke.Type == input.KeyUp:
			ed.PickMove(-1)
		case ke.Type == input.KeyDown:
			ed.PickMove(1)
		case ke.Type == input.KeyEnter:
			a.commitConfigModelPick(ed)
		case ke.Type == input.KeyEsc:
			ed.CancelModelPick()
		case ke.Type == input.KeyRune && ke.Rune == 'e':
			ed.CancelModelPick()
			ed.BeginEdit()
		}
		return true
	}
	if ed.CopyingKey {
		switch {
		case ke.Type == input.KeyEsc:
			ed.CancelCopyKey()
		case ke.Type == input.KeyEnter:
			a.confirmConfigCopyKey(ed)
		default:
			(&widget.InputBox{Buf: ed.CopyInput, Style: a.view.Theme.Style(a.view.Theme.Text)}).OnKey(ke)
		}
		return true
	}
	if ed.RenamingKey {
		switch {
		case ke.Type == input.KeyEsc:
			ed.CancelRenameKey()
		case ke.Type == input.KeyEnter:
			a.confirmConfigRenameKey(ed)
		default:
			(&widget.InputBox{Buf: ed.RenameInput, Style: a.view.Theme.Style(a.view.Theme.Text)}).OnKey(ke)
		}
		return true
	}
	if ed.Editing {
		switch {
		case ke.Type == input.KeyEsc:
			ed.CancelEdit()
		case ke.Type == input.KeyEnter:
			a.commitConfigEdit(ed)
		default:
			(&widget.InputBox{Buf: ed.EditInput, Style: a.view.Theme.Style(a.view.Theme.Text)}).OnKey(ke)
		}
		return true
	}
	if ed.AddingKey {
		switch {
		case ke.Type == input.KeyEsc:
			ed.CancelAddKey()
		case ke.Type == input.KeyEnter:
			a.confirmConfigAddKey(ed)
		default:
			(&widget.InputBox{Buf: ed.AddInput, Style: a.view.Theme.Style(a.view.Theme.Text)}).OnKey(ke)
		}
		return true
	}
	switch {
	case ke.Type == input.KeyUp:
		ed.Move(-1)
	case ke.Type == input.KeyDown:
		ed.Move(1)
	case ke.Type == input.KeyLeft:
		ed.Back() // 返回上一页
	case ke.Type == input.KeyRight:
		a.activateConfigRow(ed)
	case ke.Type == input.KeyEnter:
		a.activateConfigRow(ed)
	case ke.Type == input.KeyRune && ke.Rune == 'd' && !ke.IsCtrl() && !ke.IsAlt():
		// Hooks 事件数组页：删除选中的命令（数组整体替换写回）。
		patch, ok := ed.DeleteSelectedHook()
		if !ok {
			return false
		}
		a.applyEditorPatch(ed, patch)
	case ke.Type == input.KeyRune && ke.Rune == 'r':
		onRefresh()
	default:
		return false
	}
	return true
}

// ruleEditorKey 处理规则全屏 IDE 的按键。Enter 插入换行、Tab 缩进、
// Ctrl+S 保存、Esc 取消；其余移动/删除/撤销/粘贴按键复用输入缓冲的默认映射。
func (a *App) ruleEditorKey(ke input.KeyEvent, ed *model.ConfigEditor) {
	if ed.EditInput == nil {
		ed.CancelEdit()
		return
	}
	if ed.RuleSaveConfirm {
		switch {
		case ke.Type == input.KeyEnter,
			ke.IsCtrl() && (ke.Rune == 's' || ke.Rune == 'S'):
			// 已确认：带着编译错误保存。
			ed.RuleSaveConfirm = false
			a.commitConfigEdit(ed)
			return
		case ke.Type == input.KeyEsc && !ke.IsCtrl():
			// 退回继续编辑，诊断与缓冲保持不变。
			ed.RuleSaveConfirm = false
			return
		default:
			// 继续输入即视为放弃本次保存，按键照常处理。
			ed.RuleSaveConfirm = false
		}
	}
	// 补全下拉框打开时优先消费导航/接受按键；Esc 只关闭下拉框，不退出编辑器。
	if ed.RuleCompleteOpen {
		switch {
		case ke.Type == input.KeyEsc && !ke.IsCtrl():
			ed.CloseRuleComplete()
			return
		case ke.Type == input.KeyUp:
			ed.MoveRuleComplete(-1)
			return
		case ke.Type == input.KeyDown:
			ed.MoveRuleComplete(1)
			return
		case ke.Type == input.KeyEnter, ke.Type == input.KeyTab:
			if ed.AcceptRuleComplete() {
				ed.RefreshRuleDiag()
			}
			return
		}
	}
	switch {
	case ke.Type == input.KeyEsc && !ke.IsCtrl():
		ed.CancelEdit()
	case ke.IsCtrl() && (ke.Rune == 's' || ke.Rune == 'S'):
		// 规则有编译错误时先确认：Enter（或再次 Ctrl+S）仍保存，Esc 继续编辑。
		if ed.EditDiag != nil {
			ed.CloseRuleComplete()
			ed.RuleSaveConfirm = true
			return
		}
		a.commitConfigEdit(ed)
	case ke.Type == input.KeyEnter:
		ed.EditInput.InsertNewline()
	case ke.Type == input.KeyTab:
		ed.EditInput.InsertText(strings.Repeat(" ", 4))
	case ke.Type == input.KeyBackspace && ke.IsCtrl():
		// 默认映射里 Ctrl+Backspace 无操作；IDE 中按词删除更符合习惯。
		ed.EditInput.DeleteWord()
		ed.RefreshRuleComplete()
	default:
		before := ed.EditInput.Text()
		(&widget.InputBox{Buf: ed.EditInput, Style: a.view.Theme.Style(a.view.Theme.Text)}).OnKey(ke)
		// 内容变化（输入/删除）后刷新补全；纯移动光标则收起下拉框。
		if ed.EditInput.Text() != before {
			ed.RefreshRuleComplete()
		} else {
			ed.CloseRuleComplete()
		}
	}
	// 每次按键后重新编译，编辑器底栏实时显示语法/未知名称错误。
	ed.RefreshRuleDiag()
}

// onboardingKey 处理新手引导剩余步骤按键（模型配置由 /connect 向导完成）。
// Esc 在任何步骤都视为"跳过"（直接结束引导）。
func (a *App) onboardingKey(ke input.KeyEvent) {
	m := a.model
	ob := m.Onboarding
	if ob == nil {
		return
	}
	// 引导中也允许 Ctrl+q 退出（走退出确认弹窗）。
	if ke.IsCtrl() && ke.Rune == 'q' {
		m.SetModal(model.ModalExitConfirm)
		return
	}
	switch ob.Step {
	case model.OnboardStepEffort:
		n := len(model.OnboardEffortCandidates)
		switch {
		case ke.Type == input.KeyUp && ob.EffortSel > 0:
			ob.EffortSel--
		case ke.Type == input.KeyDown && ob.EffortSel < n-1:
			ob.EffortSel++
		case ke.Type == input.KeyEnter:
			a.applyOnboardingEffort(model.OnboardEffortCandidates[ob.EffortSel])
			ob.Step = model.OnboardStepTeaching
		case ke.Type == input.KeyEsc:
			a.finishOnboarding()
		}
	case model.OnboardStepTeaching:
		switch ke.Type {
		case input.KeyEnter, input.KeyEsc:
			a.finishOnboarding()
		}
	}
}

// finishOnboarding 结束新手引导进入主页：清除引导与 /connect 向导状态并返回
// 主页（goHome 会创建主页预创建会话，使 /effort 与 /model 在命令面板可用）。
func (a *App) finishOnboarding() {
	a.model.CloseConnect()
	a.model.CloseOnboarding()
	a.goHome()
}

// applyOnboardingEffort 保存用户第一个会话的推理强度到本地配置。首个会话激活
// 时经 applyFirstSessionEffort 应用并清除。
func (a *App) applyOnboardingEffort(value string) {
	if a.model.Settings.OnboardingEffort == value {
		return
	}
	a.model.Settings.OnboardingEffort = value
	if err := config.Save(a.model.Settings); err != nil {
		a.model.ShowError(i18n.T("保存本地配置失败: %s", err.Error()))
	}
}

// activateConfigRow 处理选中行的 Enter/→：「(新增)」行触发新增、「(删除该项)」
// 行删除其指向的集合项，对象/数组进入其子页面，布尔切换，其余标量进入值编辑。
func (a *App) activateConfigRow(ed *model.ConfigEditor) {
	if ed.OnAddRow() {
		a.activateAddRow(ed)
		return
	}
	if ed.OnRenameRow() {
		ed.BeginRenameKey()
		return
	}
	if ed.OnDeleteRow() {
		a.deleteConfigItem(ed)
		return
	}
	if ed.OnCopyRow() {
		ed.BeginCopyKey()
		return
	}
	n := ed.SelectedNode()
	if n == nil {
		return
	}
	switch n.Kind {
	case model.ConfigObject, model.ConfigArray:
		ed.Enter()
	case model.ConfigBool:
		a.applyEditorPatch(ed, ed.ToggleBool())
	default:
		// 自动审批/拒绝规则（AutoApprove / AutoReject）是多行 expr 表达式：
		// 打开带行号、语法高亮与文档栏的全屏 IDE，而不是单行输入框。
		if ed.BeginRuleEdit() {
			return
		}
		// "选择模型"的键（SummaryModel / AgentModel / DefaultModelID …）弹出
		// 模型选择框：候选直接取自配置的 Model.Models（忽略 Hide 与 Type）。
		// 配置里没有模型等不可选择的情况退回手工输入值。
		if ed.BeginModelPick() {
			return
		}
		ed.BeginEdit()
	}
}

// activateAddRow 处理「(新增)」行：Model.Models 直接分配数字键新增空模型；
// Context.Phrase.Phrases 与 Hooks 事件数组（OnCronjobWakeup / OnUserMessage /
// OnTaskFinish）直接追加元素，本地配置 plugins 数组追加插件条目（仅入内存，
// 编辑该条目字段时才写回，见 AddPluginsItem）；本地配置根页无 plugins 段时
// 直接新建该段并追加首条目（AddPluginsArray）；名称键 map（Agent.Agents、
// Context.LSP.LanguageServers）进入新增键名输入。
func (a *App) activateAddRow(ed *model.ConfigEditor) {
	if ed.IsModels() {
		patch, ok := ed.AddModelsItem()
		if ok {
			// 新增后本地已进入新项子页；记录其路径，写回成功即整配置重载并
			// 重定向回该页（展示以服务端真实返回为准，避免本地硬编码偏差）。
			a.serverCfgFocus = append([]string(nil), ed.Current().Path...)
			a.applyEditorPatch(ed, patch)
		}
		return
	}
	if cur := ed.Current(); cur != nil {
		if cur.Kind == model.ConfigArray {
			if cur.Key == "plugins" {
				// 本地插件数组：仅在内存中追加条目并进入其子页，编辑该条目
				// 任一字段时才随整体数组写回（避免把空条目凭空持久化）。
				ed.AddPluginsItem()
				return
			}
			// Hooks 事件数组（Hooks.OnCronjobWakeup / OnUserMessage /
			// OnTaskFinish）：追加一条空命令并选中该行，用户按 Enter 进入
			// 值编辑。元素是字符串、没有子页面，重载后的选中行由配置导航
			// 状态恢复（故不设置 serverCfgFocus）。
			if patch, ok := ed.AddHooksItem(); ok {
				a.serverCfgFocus = nil
				a.applyEditorPatch(ed, patch)
				return
			}
			patch, ok := ed.AddPhrasesItem()
			if ok {
				a.serverCfgFocus = append([]string(nil), ed.Current().Path...)
				a.applyEditorPatch(ed, patch)
			}
			return
		}
		if cur.Parent == nil && ed.IsLocalConfig() && !ed.HasPluginsArray() {
			// 本地配置根页且尚无 plugins 段：直接新建插件数组 + 首条目
			// （同样延迟写回，编辑条目字段时才保存）。
			ed.AddPluginsArray()
			return
		}
	}
	ed.BeginAddKey()
}

// commitConfigEdit 解析编辑输入并按活动编辑器写回（服务端 config/set 或
// 本地 config.json）。
func (a *App) commitConfigEdit(ed *model.ConfigEditor) {
	patch, ok, errMsg := ed.CommitEdit()
	if !ok {
		a.model.ShowError(i18n.T("编辑失败: %s", errMsg))
		return
	}
	a.applyEditorPatch(ed, patch)
}

// commitConfigModelPick 提交模型选择框：把选中模型的键写入被编辑的键节点并按
// 活动编辑器写回 patch。
func (a *App) commitConfigModelPick(ed *model.ConfigEditor) {
	patch, ok := ed.CommitModelPick()
	if !ok {
		ed.CancelModelPick()
		return
	}
	a.applyEditorPatch(ed, patch)
}

// confirmConfigCopyKey confirms a copied key and writes the new entry.
func (a *App) confirmConfigCopyKey(ed *model.ConfigEditor) {
	patch, ok, errMsg := ed.ConfirmCopyKey()
	if !ok {
		if errMsg != "" {
			a.model.ShowError(i18n.T("复制失败: %s", errMsg))
		}
		return
	}
	a.applyEditorPatch(ed, patch)
}

// confirmConfigRenameKey confirms a key rename and writes the replacement patch.
func (a *App) confirmConfigRenameKey(ed *model.ConfigEditor) {
	patch, ok, errMsg := ed.ConfirmRenameKey()
	if !ok {
		if errMsg != "" {
			a.model.ShowError(i18n.T("重命名失败: %s", errMsg))
		}
		return
	}
	a.applyEditorPatch(ed, patch)
}

// confirmConfigAddKey 确认新增 Agent.Agents 键并写回（该键置空对象）。
func (a *App) confirmConfigAddKey(ed *model.ConfigEditor) {
	patch, ok, errMsg := ed.ConfirmAddKey()
	if !ok {
		a.model.ShowError(i18n.T("添加失败: %s", errMsg))
		return
	}
	// 记录新项路径：写回成功后整配置重载并重定向到新项子页。
	a.serverCfgFocus = append([]string(nil), ed.Current().Path...)
	a.applyEditorPatch(ed, patch)
}

// deleteConfigItem 删除当前页面本身（模型项或子代理项），并返回其父页面。
// 对象键以 null 键写回，服务端 config/set 对 map 字段的 null 键真正删除；
// 数组（本地 plugins）整体替换写回。
func (a *App) deleteConfigItem(ed *model.ConfigEditor) {
	patch, ok := ed.DeleteItem()
	if !ok {
		return
	}
	a.applyEditorPatch(ed, patch)
}

func (a *App) saveSettings() {
	if err := config.Save(a.model.Settings); err != nil {
		a.model.ShowError(i18n.T("保存本地配置失败: %s", err.Error()))
		return
	}
	// 语言变更立即生效：之后所有渲染文本按新语言输出。
	i18n.SetLang(i18n.Detect(a.model.Settings.Language))
	a.mode = colorMode(a.model.Settings.ColorMode)
	a.model.ClearError()
}

func (a *App) messageKey(ke input.KeyEvent) {
	m := a.model
	_, h := a.term.Size()
	page := max(h/2, 1)
	switch {
	case ke.Type == input.KeyUp:
		m.ScrollUp(1)
	case ke.Type == input.KeyDown:
		m.ScrollDown(1)
	case ke.Type == input.KeyPageUp:
		m.ScrollUp(page)
	case ke.Type == input.KeyPageDown:
		m.ScrollDown(page)
	case ke.Type == input.KeyHome:
		m.ScrollTop()
	case ke.Type == input.KeyEnd:
		m.ScrollBottom()
	case ke.Type == input.KeyEnter:
		m.ToggleFocusItem()
	}
	// 已滚到正文顶部（且正文确实超出一屏）时继续取更早的一页：alkaid0 v0.6
	// 的历史回放是"从最新往更早"翻页，顶部就是当前已知历史的开端
	// （见 docs/acp/extension.md §3.3）。
	a.maybeLoadEarlierHistory()
}

// dispatchMouse 处理鼠标事件：
//   - 左键：按下/拖拽/释放，维护框选（非模态时），Ctrl+C 复制；
//   - 滚轮：会话视图滚动消息区，首页滚动会话列表，权限/设置模态切换选项。
func (a *App) dispatchMouse(me input.MouseEvent) {
	// Shell preview uses the same drag-selection and Ctrl+C clipboard path as
	// the message body, but stores its own selection and screen coordinates.
	if me.Button == input.MouseLeft && a.model.ShellPanel && a.model.Modal == model.NoModal && a.view.ShellPreviewRect.W > 0 {
		a.handleShellSelect(me)
		return
	}
	// 滚轮位于预览框内时滚动终端内容（回看历史输出）。
	if me.IsWheel() && me.Action == input.MousePress && a.model.ShellPanel && a.model.Modal == model.NoModal {
		if r := a.view.ShellPreviewRect; r.W > 0 && me.X >= r.X && me.X < r.X+r.W && me.Y >= r.Y && me.Y < r.Y+r.H {
			// workflow 终端：滚轮按行滚动下栏当前页签的内容（画布平移交给 hjkl）。
			if me.Button == input.MouseWheelUp {
				if !a.model.ScrollWorkflowPane(3) {
					a.model.ScrollShellPreview(3)
				}
			} else if me.Button == input.MouseWheelDown {
				if !a.model.ScrollWorkflowPane(-3) {
					a.model.ScrollShellPreview(-3)
				}
			}
			return
		}
	}
	// 左键用于文本选择；选择不依赖鼠标位置（所见即所得整屏框选）。
	if me.Button == input.MouseLeft {
		a.handleSelect(me)
		return
	}
	if !me.IsWheel() {
		return
	}
	if me.Action != input.MousePress {
		return
	}
	m := a.model
	step := 3
	if me.Mod&input.ModShift != 0 {
		// Shift+wheel 大步滚动（近似 PgUp/PgDn 的一页）。
		_, h := a.term.Size()
		step = max(h/2, 1)
	}
	switch m.Modal {
	case model.ModalPermission:
		if m.Permission == nil {
			return
		}
		if me.Button == input.MouseWheelUp {
			m.PrevPermissionOption()
		} else if me.Button == input.MouseWheelDown {
			m.NextPermissionOption()
		}
		return
	case model.ModalElicitation:
		if m.Elicitation == nil {
			return
		}
		// 只有 Form 模式才处理滚轮
		if m.Elicitation.Request.Mode == acp.ElicitationModeForm {
			if me.Button == input.MouseWheelUp && m.Elicitation.FieldIndex > 0 {
				m.Elicitation.FieldIndex--
			} else if me.Button == input.MouseWheelDown && m.Elicitation.FieldIndex < len(m.Elicitation.FieldOrder)-1 {
				m.Elicitation.FieldIndex++
			}
		}
		return
	case model.ModalSettings:
		// 设置页：滚轮只在当前可见行（折叠时不含随行服务器参数子行）内移动。
		if me.Button == input.MouseWheelUp {
			m.MoveSettings(-1, m.SettingsVisibleRows())
		} else if me.Button == input.MouseWheelDown {
			m.MoveSettings(1, m.SettingsVisibleRows())
		}
		return
	case model.ModalModel:
		if me.Button == input.MouseWheelUp {
			m.ModelMove(-1)
		} else if me.Button == input.MouseWheelDown {
			m.ModelMove(1)
		}
		return
	case model.ModalRewind:
		// 滚轮移动对话选择器的选中行（与模型选择菜单一致）。
		if me.Button == input.MouseWheelUp {
			m.RewindMove(-1)
		} else if me.Button == input.MouseWheelDown {
			m.RewindMove(1)
		}
		return
	case model.ModalCron:
		// 滚轮移动定时任务面板的选中行。
		if me.Button == input.MouseWheelUp {
			m.CronMove(-1)
		} else if me.Button == input.MouseWheelDown {
			m.CronMove(1)
		}
		return
	case model.ModalGoal:
		// goal 看板没有可滚动列表：滚轮不穿透到正文。
		return
	case model.ModalTasks:
		// 滚轮滚动任务列表。
		if me.Button == input.MouseWheelUp {
			m.TasksScrollBy(-1)
		} else if me.Button == input.MouseWheelDown {
			m.TasksScrollBy(1)
		}
		return
	case model.ModalDirPicker:
		// 滚轮移动目录选择器当前聚焦栏的选中项。
		if me.Button == input.MouseWheelUp {
			m.DirPickerMove(-1)
		} else if me.Button == input.MouseWheelDown {
			m.DirPickerMove(1)
		}
		return
	case model.ModalServer:
		ed := m.ServerCfg
		if ed == nil || ed.Editing || ed.AddingKey {
			return
		}
		if ed.PickingModel {
			// 模型选择框打开时滚轮移动框内选中行。
			if me.Button == input.MouseWheelUp {
				ed.PickMove(-1)
			} else if me.Button == input.MouseWheelDown {
				ed.PickMove(1)
			}
			return
		}
		if me.Button == input.MouseWheelUp {
			ed.Move(-1)
		} else if me.Button == input.MouseWheelDown {
			ed.Move(1)
		}
		return
	case model.ModalPlugins:
		ed := m.PluginsCfg
		if ed == nil || ed.Editing || ed.AddingKey {
			return
		}
		if ed.PickingModel {
			if me.Button == input.MouseWheelUp {
				ed.PickMove(-1)
			} else if me.Button == input.MouseWheelDown {
				ed.PickMove(1)
			}
			return
		}
		if me.Button == input.MouseWheelUp {
			ed.Move(-1)
		} else if me.Button == input.MouseWheelDown {
			ed.Move(1)
		}
		return
	case model.ModalHelp, model.ModalExitConfirm, model.ModalEffort:
		return
	}
	switch m.View {
	case model.ViewHome:
		if m.HomeListFocused {
			if me.Button == input.MouseWheelUp && m.HomeSelected > 0 {
				m.HomeSelected--
			} else if me.Button == input.MouseWheelDown && m.HomeSelected < len(m.Sessions)-1 {
				m.HomeSelected++
			}
		}
	case model.ViewSession:
		if me.Button == input.MouseWheelUp {
			m.ScrollUp(step)
			// 滚轮滚到正文顶部时续取更早一页（与 PgUp / 消息区按键一致）。
			a.maybeLoadEarlierHistory()
		} else if me.Button == input.MouseWheelDown {
			m.ScrollDown(step)
		}
	}
}

// bodyScroll 返回正文当前的滚动偏移（内容行号）：渲染后模型里的 Scroll 就是
// 屏幕首行对应的内容行（见 view/message_list.go），刚发生的滚动也立即计入，
// 用于在鼠标屏幕行与内容行号之间换算。
func (a *App) bodyScroll() int {
	if a.model.Active == nil {
		return a.view.BodyScroll
	}
	return a.model.Active.Scroll
}

// handleSelect 处理左键按下/拖拽/释放，维护行选择状态。
// 选择只在会话正文区域（BodyRect）内生效；拖出正文时被裁剪到正文边界。
// 选区记内容行号，滚轮/翻页滚动后高亮与复制内容都跟着正文走。
func (a *App) handleSelect(me input.MouseEvent) {
	m := a.model
	if m.Modal != model.NoModal || m.View != model.ViewSession {
		return
	}
	// 终端坐标 1-based → buffer 0-based，并 clamp 到屏幕范围（X/Y 分别处理）。
	x, y := me.X-1, me.Y-1
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	w, h := a.term.Size()
	if w > 0 && x >= w {
		x = w - 1
	}
	if h > 0 && y >= h {
		y = h - 1
	}
	rect := a.view.BodyRect
	switch me.Action {
	case input.MousePress:
		// 只在正文区域内建立选择。
		if rect.H <= 0 || y < rect.Y || y >= rect.Y+rect.H {
			m.Selection = nil
			return
		}
		// 左键点击思考/工具标题行：切换该单项展开/折叠，不进入框选。
		if a.clickBodyToggle(x, y, rect) {
			return
		}
		// 选区记内容行号（不是屏幕行）：之后滚动时高亮随内容一起移动。
		cy := y - rect.Y + a.bodyScroll()
		m.Selection = &model.Selection{AnchorX: x, AnchorY: cy, CurX: x, CurY: cy}
	case input.MouseMove:
		if m.Selection != nil {
			// 拖出正文上/下边界时自动滚动：每来一次移动事件贴边滚一行，
			// 继续拖就能继续滚（拖动本身持续产生移动事件）；滚到两端即停。
			switch {
			case y < rect.Y:
				if a.view.BodyScroll > 0 {
					m.ScrollUp(1)
				}
			case y >= rect.Y+rect.H:
				if a.view.BodyScroll+rect.H < a.view.BodyRows {
					m.ScrollDown(1)
				}
			}
			// 选区终点停在边界行上：滚动后同一屏幕行指向更远的内容，选区随之延长。
			cy := max(y, rect.Y)
			if cy >= rect.Y+rect.H {
				cy = rect.Y + rect.H - 1
			}
			m.Selection.CurX, m.Selection.CurY = x, cy-rect.Y+a.bodyScroll()
		}
	case input.MouseRelease:
		if m.Selection != nil {
			// 无实际范围视为误点，清掉。
			if m.Selection.AnchorX == m.Selection.CurX && m.Selection.AnchorY == m.Selection.CurY {
				m.Selection = nil
			}
		}
	}
}

// clickBodyToggle 处理鼠标左键点击正文中思考/工具标题行：命中时切换该单项的
// 展开/折叠状态并返回 true（不进入框选）。坐标 x/y 为 0-based buffer 坐标。
func (a *App) clickBodyToggle(x, y int, rect renderer.Rect) bool {
	m := a.model
	if !m.HasActive() {
		return false
	}
	row := y - rect.Y + a.view.BodyScroll
	ref, ok := a.view.BodyToggles[row]
	if !ok {
		return false
	}
	s := m.Active
	switch ref.Kind {
	case view.ToggleThought:
		s.ToggleMessage(ref.ID)
	case view.ToggleTool:
		s.ToggleToolCall(ref.ID)
	case view.ToggleSubagent:
		s.ToggleSubagentGroup(ref.ID)
	default:
		return false
	}
	a.render()
	// 折叠单项同样会减少正文行数：视口可能因此落到已加载内容的最顶部，
	// 这里与 Ctrl+T/Ctrl+O 一样主动检查是否需要续取更早的历史。
	a.maybeLoadEarlierHistory()
	return true
}

// copySelection 提取当前选择区域的正文原始文本并复制到剪贴板。复制成功后清除选择。
// 无选择或提取为空时返回空串（调用方继续其它 Ctrl+C 语义）。
func (a *App) copySelection() string {
	m := a.model
	if m.ShellSelection != nil {
		text := a.shellSelectionText(m.ShellSelection)
		m.ShellSelection = nil
		if text != "" {
			if err := a.term.CopyToClipboard(text); err != nil {
				m.ShowError(i18n.T("复制失败: %s", err.Error()))
			} else {
				m.ShowInfo(i18n.T("已复制 %d 个字符", len([]rune(text))))
			}
		}
		return text
	}
	if m.Selection == nil {
		return ""
	}
	sel := m.Selection
	m.Selection = nil
	text := a.bodyText(sel)
	if text == "" {
		return ""
	}
	if err := a.term.CopyToClipboard(text); err != nil {
		m.ShowError(i18n.T("复制失败: %s", err.Error()))
		return text
	}
	m.ShowInfo(i18n.T("已复制 %d 个字符", len([]rune(text))))
	return text
}

func (a *App) handleShellSelect(me input.MouseEvent) {
	m := a.model
	r := a.view.ShellPreviewRect
	if me.Action == input.MousePress {
		if me.X >= r.X && me.X < r.X+r.W && me.Y >= r.Y && me.Y < r.Y+r.H {
			m.ShellSelection = &model.Selection{AnchorX: me.X, AnchorY: me.Y, CurX: me.X, CurY: me.Y}
		} else {
			m.ShellSelection = nil
		}
	} else if me.Action == input.MouseMove && m.ShellSelection != nil {
		m.ShellSelection.CurX, m.ShellSelection.CurY = me.X, me.Y
	} else if me.Action == input.MouseRelease && m.ShellSelection != nil && m.ShellSelection.AnchorX == m.ShellSelection.CurX && m.ShellSelection.AnchorY == m.ShellSelection.CurY {
		m.ShellSelection = nil
	}
}

func (a *App) shellSelectionText(sel *model.Selection) string {
	s := a.model.SelectedShell()
	if s == nil {
		return ""
	}
	lines := []string{s.Transcript}
	if s.Screen != nil {
		lines = s.Screen.Lines()
	}
	r := a.view.ShellPreviewRect
	y1, y2 := sel.AnchorY, sel.CurY
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	var out strings.Builder
	for y := y1; y <= y2; y++ {
		idx := y - r.Y - 1
		if idx < 0 || idx >= len(lines) {
			continue
		}
		line := lines[idx]
		if y == sel.AnchorY && y == sel.CurY {
			lo, hi := sel.AnchorX-r.X-1, sel.CurX-r.X-1
			if lo > hi {
				lo, hi = hi, lo
			}
			runes := []rune(line)
			if lo < 0 {
				lo = 0
			}
			if hi >= len(runes) {
				hi = len(runes) - 1
			}
			if lo <= hi {
				line = string(runes[lo : hi+1])
			}
		}
		if out.Len() > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(strings.TrimRight(line, " "))
	}
	return out.String()
}

// lineSelectionBounds 计算行选择下内容行 contentY 覆盖的列区间 [lo, hi]
// （sel 的 Y 是内容行号，与滚动位置无关，调用方负责把屏幕行换算成内容行）；
// screenY 是同一行在屏幕上的行号，仅用于宽字符对齐 buffer。
// 行选择语义：首行从起点（宽字符对齐后）到行尾，末行从行首到终点，
// 中间行整行；单行从 min 列到 max 列。宽字符不切半：lo 若落在续列则回退
// 到该字符首列，hi 若落在宽字符首列则前进到续列。无区间时返回 hi=-1。
func lineSelectionBounds(buf *renderer.Buffer, sel *model.Selection, contentY, screenY int) (int, int) {
	var lo, hi int
	switch {
	case sel.AnchorY == sel.CurY:
		lo, hi = min(sel.AnchorX, sel.CurX), max(sel.AnchorX, sel.CurX)
	case contentY == sel.AnchorY:
		if sel.AnchorY < sel.CurY { // 正向：anchor 行在上方，从 anchor 到行尾
			lo, hi = sel.AnchorX, buf.W-1
		} else { // 反向：anchor 行在下方，从行首到 anchor
			lo, hi = 0, sel.AnchorX
		}
	case contentY == sel.CurY:
		if sel.AnchorY < sel.CurY { // 正向：cur 行在下方，从行首到 cur
			lo, hi = 0, sel.CurX
		} else { // 反向：cur 行在上方，从 cur 到行尾
			lo, hi = sel.CurX, buf.W-1
		}
	default:
		lo, hi = 0, buf.W-1
	}
	if lo < 0 {
		lo = 0
	}
	if hi >= buf.W {
		hi = buf.W - 1
	}
	return wideCharBounds(buf, screenY, lo, hi)
}

// wideCharBounds 把行区间 [lo,hi] 补齐成完整宽字符：lo 落在续列时回退到首列，
// hi 落在宽字符首列时前进到续列。两半必须一起变样式——只改续列会让 diff 的
// 写入 run 从续列开始，光标推进丢失，后续字符整体左移一格（行尾残留）。
// 返回 hi=-1 表示空区间。
func wideCharBounds(buf *renderer.Buffer, y, lo, hi int) (int, int) {
	if hi < 0 || lo > hi {
		return 0, -1
	}
	for lo > 0 {
		i := buf.Index(lo, y)
		if i < 0 || buf.Cells[i].Width != 0 {
			break
		}
		lo--
	}
	if hi < buf.W-1 {
		if i := buf.Index(hi, y); i >= 0 && buf.Cells[i].Width == 2 {
			hi++
		}
	}
	return lo, hi
}

// bodyText 返回选择覆盖的正文原始文本。选择只作用于正文区域（BodyRect）；
// 选区 Y 是内容行号，这里按当前滚动偏移裁剪到可见的内容行范围后直接使用，
// 因此滚动前后复制到的都是同一段内容。
// 消息块走行级插针：按选中的列从原始 markdown 里取字（见 bodyLineText），
// 未渲染的标记符只要不在选区内就被丢掉；其余块整块输出。
func (a *App) bodyText(sel *model.Selection) string {
	body := a.view.Body
	if len(body) == 0 {
		return ""
	}
	rect := a.view.BodyRect
	if rect.H <= 0 {
		return ""
	}
	// 选区（内容行号）裁剪到当前可见的内容行范围。
	c1, c2 := min(sel.AnchorY, sel.CurY), max(sel.AnchorY, sel.CurY)
	top := a.view.BodyScroll
	bottom := a.view.BodyScroll + rect.H - 1
	if c2 < top || c1 > bottom {
		return ""
	}
	if c1 < top {
		c1 = top
	}
	if c2 > bottom {
		c2 = bottom
	}
	var sb strings.Builder
	for _, blk := range body {
		if blk.End < c1 || blk.Start > c2 {
			continue
		}
		if len(blk.Src) == 0 {
			// 块级（工具/终端/思考等）：整块输出一次。
			if sb.Len() > 0 {
				sb.WriteString("\n\n")
			}
			sb.WriteString(blk.Raw)
			continue
		}
		// 行级插针：一次处理一个逻辑行（首行 + 它的 wrap 续行），续行不重复输出。
		for i := 0; i < len(blk.Src); {
			j := i
			for j+1 < len(blk.Src) && !blk.Src[j+1].First {
				j++
			}
			text, ok := bodyLineText(blk.Src[i:j+1], blk.Start+i, sel, rect, c1, c2)
			if ok {
				if sb.Len() > 0 {
					sb.WriteString("\n")
				}
				sb.WriteString(text)
			}
			i = j + 1
		}
	}
	return sb.String()
}

// bodyLineText 返回一个逻辑行在选区内的原始文本，第二返回值表示与选区有无交集。
// rows 是该逻辑行的渲染行（首行 First=true，之后是长行 wrap 出来的续行），
// rowStart 是它的首个 contentY。
//
// 整个逻辑行都在选区内、且每行的渲染内容都被整列覆盖时返回原文（`**`、`# `
// 等标记原样保留）；否则逐行按选中的列取原文里对应的字符——落在选区两端的
// 标记符随之被丢掉，夹在选中字符中间的标记保留。
func bodyLineText(rows []view.SrcLine, rowStart int, sel *model.Selection, rect renderer.Rect, c1, c2 int) (string, bool) {
	rowEnd := rowStart + len(rows) - 1
	if len(rows) == 0 || rowEnd < c1 || rowStart > c2 {
		return "", false
	}
	if rows[0].Map == nil {
		// 没有列映射（整行插针）：整行输出一次，wrap 续行不重复。
		return rows[0].Text, rows[0].Text != ""
	}
	whole := rowStart >= c1 && rowEnd <= c2
	for i, s := range rows {
		lo, hi := bodyLineBounds(sel, rect, rowStart+i)
		if !coversRow(s, rect, lo, hi) {
			whole = false
			break
		}
	}
	if whole {
		return rows[0].Text, rows[0].Text != ""
	}
	var sb strings.Builder
	for i, s := range rows {
		y := rowStart + i
		if y < c1 || y > c2 {
			continue
		}
		lo, hi := bodyLineBounds(sel, rect, y)
		sb.WriteString(rowFragment(s, rect, lo, hi))
	}
	if sb.Len() == 0 {
		return "", false
	}
	return sb.String(), true
}

// bodyLineBounds 返回正文内容行 contentY 的选中列区间（含端点，列范围为
// rect 整行），语义与高亮一致：单行从 Anchor 到 Cur，首行从起点到行尾、
// 末行从行首到终点，中间整行。
func bodyLineBounds(sel *model.Selection, rect renderer.Rect, contentY int) (int, int) {
	lo, hi := rect.X, rect.X+rect.W-1
	switch {
	case sel.AnchorY == sel.CurY:
		lo, hi = min(sel.AnchorX, sel.CurX), max(sel.AnchorX, sel.CurX)
	case contentY == sel.AnchorY:
		if sel.AnchorY < sel.CurY {
			lo = sel.AnchorX
		} else {
			hi = sel.AnchorX
		}
	case contentY == sel.CurY:
		if sel.AnchorY < sel.CurY {
			hi = sel.CurX
		} else {
			lo = sel.CurX
		}
	}
	return lo, hi
}

// rowCellRange 把屏幕列区间换算成渲染行内的格区间（0-based，含端点）。
func rowCellRange(rect renderer.Rect, lo, hi, n int) (int, int) {
	i0, i1 := lo-rect.X, hi-rect.X
	if i0 < 0 {
		i0 = 0
	}
	if i1 > n-1 {
		i1 = n - 1
	}
	return i0, i1
}

// coversRow 报告整行的渲染内容（两端渲染前缀不算）是否都被选中列区间覆盖。
func coversRow(s view.SrcLine, rect renderer.Rect, lo, hi int) bool {
	first, last := -1, -1
	for i, id := range s.Map {
		if id < 0 {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
	}
	if first < 0 {
		return false
	}
	i0, i1 := rowCellRange(rect, lo, hi, len(s.Map))
	return i0 <= first && i1 >= last
}

// rowFragment 返回渲染行在选中列区间内对应的原文片段：取选中格里源下标的最小
// 到最大范围，再按格式的完整性决定标记去留——开启标记落在选区内时这段格式算
// 完整，闭合标记即使被选区右端挡在外面也补上（`abc`def 取 b..f 得 bcdef，
// abc`def` 取 b..f 得 bc`def`）；开启标记在选区外时这段格式被左侧切断，选区
// 里的那半个标记按不完整处理，一并剔除。
// 没有选中任何来自原文的格时返回空串（该行只贡献一个换行）。
func rowFragment(s view.SrcLine, rect renderer.Rect, lo, hi int) string {
	i0, i1 := rowCellRange(rect, lo, hi, len(s.Map))
	if i0 > i1 {
		return ""
	}
	minID, maxID := -1, -1
	for i := i0; i <= i1; i++ {
		id := s.Map[i]
		if id < 0 {
			continue
		}
		if minID < 0 || id < minID {
			minID = id
		}
		if id > maxID {
			maxID = id
		}
	}
	rs := []rune(s.Text)
	if minID < 0 || minID >= len(rs) {
		return ""
	}
	if maxID >= len(rs) {
		maxID = len(rs) - 1
	}
	visible := make(map[int]bool, len(s.Map))
	for _, id := range s.Map {
		if id >= 0 {
			visible[id] = true
		}
	}
	spans := formatMarkSpans(rs, visible)
	role := make(map[int]markRole)
	for pi, sp := range spans {
		for _, p := range sp.open {
			role[p] = markRole{pair: pi, open: true}
		}
		for _, p := range sp.close {
			role[p] = markRole{pair: pi}
		}
	}
	var sb strings.Builder
	var tail []int // 开标记在选区内、闭标记在选区外：末尾补上闭标记，格式才完整
	tailed := make(map[int]bool, len(spans))
	for i := minID; i <= maxID; i++ {
		if !isFormatMark(rs[i]) || visible[i] {
			sb.WriteRune(rs[i])
			continue
		}
		mr, ok := role[i]
		if !ok {
			continue // 落单的标记：本身就不完整，剔除
		}
		sp := spans[mr.pair]
		if !mr.open {
			// 闭标记：开标记也被选中才保留；开标记被选区左侧切断时剔除。
			if groupCovered(sp.open, minID, maxID) {
				sb.WriteRune(rs[i])
			}
			continue
		}
		sb.WriteRune(rs[i])
		if !groupCovered(sp.close, minID, maxID) && !tailed[mr.pair] {
			tailed[mr.pair] = true
			tail = append(tail, sp.close...)
		}
	}
	for _, p := range tail {
		sb.WriteRune(rs[p])
	}
	return sb.String()
}

// isFormatMark 报告 r 是否可能充当行内格式的标记字符：本渲染器只把 '`' 与 '*'
// 当标记吃掉（'_'、'~' 等保持普通字符），因此只看这两个。
func isFormatMark(r rune) bool { return r == '`' || r == '*' }

// markSpan 是一段行内格式的两处标记：open 是开启标记的源下标，close 是闭合
// 标记的源下标（`**` 各占两个位置，单独的 '*' 与 '`' 各占一个）。
type markSpan struct {
	open  []int
	close []int
}

// markRole 描述某个标记位置在一段格式里的角色。
type markRole struct {
	pair int  // 在 formatMarkSpans 结果里的下标
	open bool // 是否属于开启标记
}

// formatMarkSpans 把渲染行里"被 markdown 吃掉、屏幕上看不见"的标记字符按格式
// 配对：连续的两个 '*' 是一组 `**`，单独的 '*' 与 '`' 各成一组；同种标记的组
// 按出现顺序 0-1、2-3… 配对（第 1 组开启、第 2 组闭合）。落单的组不返回。
func formatMarkSpans(rs []rune, visible map[int]bool) []markSpan {
	var groups [][]int
	var keys []string
	for i := 0; i < len(rs); {
		if isFormatMark(rs[i]) && !visible[i] {
			if rs[i] == '*' && i+1 < len(rs) && rs[i+1] == '*' && !visible[i+1] {
				groups = append(groups, []int{i, i + 1})
				keys = append(keys, "**")
				i += 2
				continue
			}
			groups = append(groups, []int{i})
			keys = append(keys, string(rs[i]))
		}
		i++
	}
	// 同种标记按出现顺序两两成对：队列里已有开启组就配上闭合组。
	pending := make(map[string][]int)
	var spans []markSpan
	for gi, k := range keys {
		if len(pending[k]) > 0 {
			open := pending[k][0]
			pending[k] = pending[k][1:]
			spans = append(spans, markSpan{open: groups[open], close: groups[gi]})
			continue
		}
		pending[k] = append(pending[k], gi)
	}
	return spans
}

// groupCovered 报告标记组的源位置是否都落在选区 [minID, maxID] 内。
func groupCovered(group []int, minID, maxID int) bool {
	if len(group) == 0 {
		return false
	}
	for _, p := range group {
		if p < minID || p > maxID {
			return false
		}
	}
	return true
}

// cycleBodyDetail 循环正文详情档位（Ctrl+T / Ctrl+O）：正常 → 全部展开 → 隐藏。
//   - 隐藏：思考（含 thinking 标题与预览）与工具调用整块不显示，正文只剩消息；
//   - 正常：思考折叠、工具调用按各自状态折叠（默认）；
//   - 展开：思考与工具调用全部展开。
func (a *App) cycleBodyDetail() {
	m := a.model
	if !m.HasActive() {
		return
	}
	switch s := m.Active; s.CycleBodyDetail() {
	case model.DetailExpanded:
		m.ShowInfo(i18n.T("已展开全部思考与工具调用"))
	case model.DetailHidden:
		m.ShowInfo(i18n.T("已隐藏思考与工具调用"))
	default:
		m.ShowInfo(i18n.T("已折叠全部思考与工具调用"))
	}
	a.render()
	// 折叠会减少正文行数，视口往往因此落到已加载内容的最顶部（极端情况下
	// 整段正文不再需要滚动）。此时用户没有新的滚动事件可用，必须在这里主动
	// 检查一次，否则更早的历史不会自动续取。
	a.maybeLoadEarlierHistory()
}

// handleCtrlC 处理 Ctrl+C：
//   - 存在选择 → 复制选区文本到剪贴板并清除；
//   - 输入框非空 → 清空输入；
//   - 输入框为空 → 首次提示"再次按
//
// Ctrl+C 退出"，2 秒内再次按下才真正退出。
// 不再承担取消运行任务职责（取消统一由 Esc 承担）。
func (a *App) handleCtrlC() {
	m := a.model
	if a.copySelection() != "" {
		return
	}
	if m.Input != nil && m.Input.Text() != "" {
		m.Input.Clear()
		m.UpdateSlashState()
		a.refreshAtCompletion()
		a.lastCtrlCAt = time.Time{}
		m.ClearError()
		return
	}
	now := time.Now()
	if !a.lastCtrlCAt.IsZero() && now.Sub(a.lastCtrlCAt) <= 2*time.Second {
		m.Quitting = true
		return
	}
	a.lastCtrlCAt = now
	m.ShowInfo(i18n.T("再次按 Ctrl+C 退出"))
}

func (a *App) permissionKey(ke input.KeyEvent) {
	m := a.model
	reqID := ""
	if m.Permission != nil {
		reqID = m.Permission.RequestID
	}
	switch {
	case ke.Type == input.KeyUp:
		m.PrevPermissionOption()
	case ke.Type == input.KeyDown:
		m.NextPermissionOption()
	case ke.Type == input.KeyEnter:
		outcome, optID := m.ApproveSelection()
		a.respondPermission(reqID, outcome, &optID)
	case ke.Type == input.KeyRune && ke.Rune == 'a':
		if m.SelectPermissionByKind(acp.AllowOnce) || m.SelectPermissionByKind(acp.AllowAlways) {
			outcome, optID := m.ApproveSelection()
			a.respondPermission(reqID, outcome, &optID)
		}
	case ke.Type == input.KeyRune && ke.Rune == 'r':
		if m.SelectPermissionByKind(acp.RejectOnce) || m.SelectPermissionByKind(acp.RejectAlways) {
			outcome, optID := m.ApproveSelection()
			a.respondPermission(reqID, outcome, &optID)
		}
	case ke.Type == input.KeyEsc:
		a.cancelPermission()
	}
}

func (a *App) respondPermission(reqID string, outcome acp.PermissionOutcome, optID *string) {
	if a.sess == nil {
		return
	}
	session := a.sess
	a.startCommand(commandResult{kind: commandSessionAction, sessionID: session.ID()}, func(ctx context.Context) (acp.Session, error) {
		return nil, session.ApprovePermission(ctx, reqID, outcome, optID)
	})
}

func (a *App) cancelPermission() {
	reqID := ""
	if a.model.Permission != nil {
		reqID = a.model.Permission.RequestID
	}
	a.model.CancelPermission()
	if a.sess == nil {
		return
	}
	session := a.sess
	a.startCommand(commandResult{kind: commandSessionAction, sessionID: session.ID()}, func(ctx context.Context) (acp.Session, error) {
		return nil, session.ApprovePermission(ctx, reqID, acp.OutcomeCancelled, nil)
	})
}

func (a *App) submitPrompt() {
	if a.sess == nil || a.model.Input == nil {
		return
	}
	// 排队项编辑中：回车保存该条目，不发送新 prompt（见 submitQueueEdit）。
	if a.queueEdit != nil {
		a.submitQueueEdit()
		return
	}
	text := a.model.Input.Text()
	if text == "" {
		return
	}
	// 图片附件在清空输入框前抓取：发送时按 [Image] 占位符出现顺序配对。
	images := a.model.Input.Images()
	// 先经插件 hooks 裁决（可改写/拦截），通过后才消费输入框；拦截时输入
	// 框保留原文，便于用户修改后重试。
	out, blocked := a.promptHook(a.sess.ID(), text)
	if blocked {
		return
	}
	blocks := buildPromptBlocks(out, images)
	if len(blocks) == 0 {
		return
	}
	// agent loop 正在执行：不允许再往里发新输入（后端会静默丢弃，或与服务端
	// 当前 turn 冲突）。先请求停止当前运行，停稳后再把裁决后的内容发出去；
	// 窗口内没停下来就放弃发送，输入框内容保持原样。
	if a.sessionExecuting() {
		// 服务端支持会话消息队列时：运行中提交直接交给服务端排队（服务端广播
		// msgqueue_update），不取消当前运行。停止再发送只在没有队列能力时兜底。
		if a.model.SupportsMsgQueue() {
			if a.model.SubmitInput() == "" {
				return
			}
			a.sendPromptRawBlocks(a.sess, blocks)
			a.model.ShowInfo(i18n.T("已加入排队消息（/queue 管理）"))
			return
		}
		a.holdPromptUntilStopped(text, images, blocks)
		return
	}
	if a.model.SubmitInput() == "" {
		return
	}
	// 已裁决的内容直接发送，不再二次触发 hooks（见 sendPromptRawBlocks）。
	a.sendPromptRawBlocks(a.sess, blocks)
}

// sessionExecuting 报告当前会话是否有一个 agent loop 正在执行：状态为
// running（回复进行中）或 requires_action（等待用户处理权限等）都算执行中。
func (a *App) sessionExecuting() bool {
	return a.model.HasActive() && a.model.Active.Running()
}

// holdPromptUntilStopped 处理"运行中提交"：请求取消当前运行，并把待发送内容
// 挂起，等事件循环观察到会话停稳（回到 idle）后发送（见 flushPendingPrompt）。
// 输入框在等待期间保持原样：用户改动过输入则以用户当前输入为准；cancelHandoffWait
// 内没停下来同样放弃发送。
func (a *App) holdPromptUntilStopped(text string, images []widget.Image, blocks []acp.ContentBlock) {
	a.pendingPrompt = text
	a.pendingPromptImages = images
	a.pendingPromptBlocks = blocks
	a.pendingPromptCh = time.After(cancelHandoffWait)
	a.cancelCurrent()
}

// flushPendingPrompt 在会话停稳后发送挂起的 prompt（先停止再发送）。输入框已
// 被用户改动（文本或图片附件）、或已经离开该会话视图时放弃本次发送。
func (a *App) flushPendingPrompt() {
	if a.pendingPrompt == "" || a.sessionExecuting() {
		return
	}
	text := a.pendingPrompt
	images := a.pendingPromptImages
	blocks := a.pendingPromptBlocks
	a.clearPendingPrompt()
	if !a.model.HasActive() || a.sess == nil || a.model.Input == nil || a.model.Input.Text() != text {
		return
	}
	if !samePromptImages(a.model.Input.Images(), images) {
		return
	}
	if a.model.SubmitInput() == "" {
		return
	}
	// 裁决在挂起前已完成，这里直接发送，不再二次触发 hooks（见 sendPromptRawBlocks）。
	a.sendPromptRawBlocks(a.sess, blocks)
}

// dropPendingPrompt 在等待停止超时后放弃挂起的 prompt（输入框保持原样）。
func (a *App) dropPendingPrompt() {
	if a.pendingPrompt == "" {
		return
	}
	a.clearPendingPrompt()
	a.model.ShowInfo(i18n.T("当前运行未在 %dms 内停止，未发送", int(cancelHandoffWait/time.Millisecond)))
}

// clearPendingPrompt 清空挂起状态与等待通道（nil 通道在主循环 select 中禁用）。
func (a *App) clearPendingPrompt() {
	a.pendingPrompt = ""
	a.pendingPromptImages = nil
	a.pendingPromptBlocks = nil
	a.pendingPromptCh = nil
}

// startRewind 处理 /rewind：agent loop 正在执行时先请求停止当前运行，等会话停稳
// （见 flushPendingRewind）后再打开对话选择器，避免在运行中发送命令轮；会话空闲
// 时立即打开。调用方已持有 modelMu（tryLocalSlashCommand）。
func (a *App) startRewind() {
	if !a.model.SupportsRewind() {
		a.model.ShowError(i18n.T("当前没有可撤回的对话"))
		return
	}
	if a.sessionExecuting() {
		a.pendingRewindOpen = true
		a.pendingRewindCh = time.After(cancelHandoffWait)
		a.cancelCurrent()
		return
	}
	a.openRewind()
}

// openRewind 打开 /rewind 对话选择器；没有可选目标（会话里没有可撤回的 DB 消息）
// 时提示，不留下空选择器。
func (a *App) openRewind() {
	if !a.model.OpenRewindModal() {
		a.model.ShowError(i18n.T("没有可撤回的对话消息"))
	}
}

// flushPendingRewind 在会话停稳后打开 /rewind 挂起的对话选择器（先停止再打开）。
// 用户在这期间已离开该会话（目标不再存在）时静默放弃。
func (a *App) flushPendingRewind() {
	if !a.pendingRewindOpen || a.sessionExecuting() {
		return
	}
	a.clearPendingRewind()
	if !a.model.SupportsRewind() {
		return
	}
	a.openRewind()
}

// dropPendingRewind 在等待停止超时后放弃本次 /rewind。
func (a *App) dropPendingRewind() {
	if !a.pendingRewindOpen {
		return
	}
	a.clearPendingRewind()
	a.model.ShowInfo(i18n.T("当前运行未在 %dms 内停止，已取消撤回", int(cancelHandoffWait/time.Millisecond)))
}

// clearPendingRewind 清空 /rewind 挂起状态与等待通道（nil 通道在主循环 select 中禁用）。
func (a *App) clearPendingRewind() {
	a.pendingRewindOpen = false
	a.pendingRewindCh = nil
}

// rewindKey 处理对话选择器按键：上下选择、回车确认、Esc 取消。
func (a *App) rewindKey(ke input.KeyEvent) {
	m := a.model
	switch ke.Type {
	case input.KeyUp:
		m.RewindMove(-1)
	case input.KeyDown:
		m.RewindMove(1)
	case input.KeyEnter:
		a.confirmRewind()
	case input.KeyEsc:
		m.CancelRewind()
	}
}

// confirmRewind 确认选择器当前目标：向服务端发送隐藏命令 /__alk_rewind <messageId>
// （alkaid0 v0.6，见 extension.md §2.7）。实际撤回由服务端处理，结果经
// alk.cxykevin.top/session/rewind 广播回来后再裁剪正文并回填输入框
// （见 applyRewindOutcome）。
func (a *App) confirmRewind() {
	target, ok := a.model.RewindSelected()
	if !ok {
		return
	}
	if a.sess == nil || !a.model.HasActive() {
		a.model.ShowError(i18n.T("当前没有活动会话"))
		return
	}
	if a.sessionExecuting() {
		// rewind 是一次命令轮，必须在会话空闲时发送；选择器打开期间会话又重新
		// 执行时放弃本次撤回，让用户稍后重试（不对运行中的命令轮强行插入）。
		a.model.ShowError(i18n.T("当前运行尚未停止，请稍后重试"))
		return
	}
	// 隐藏命令不走插件 prompt hooks（见 sendPromptRaw），也不会本地回显。
	a.sendPromptRaw(a.sess, "/__alk_rewind "+target.MessageID)
}

// applyRewindOutcome 消费最近一次 rewind 的结果：成功时正文已由模型层裁剪
// （见 AppModel.ApplyEvent），这里把被撤回消息的原文回填输入框，用户改完即可
// 直接重发；失败时显示服务端给出的原因。
func (a *App) applyRewindOutcome() {
	out := a.model.TakeRewindOutcome()
	if out == nil {
		return
	}
	if !out.Success {
		reason := out.Error
		if reason == "" {
			reason = i18n.T("未知原因")
		}
		a.model.ShowError(i18n.T("撤回对话失败: %s", reason))
		return
	}
	if in := a.model.Input; in != nil && out.Text != "" {
		in.Lines = widget.SplitLines(out.Text)
		in.CY = len(in.Lines) - 1
		in.CX = len(in.Lines[in.CY])
	}
	a.model.ShowInfo(i18n.T("已撤回对话，原消息已填回输入框"))
}

func (a *App) cancelCurrent() {
	if a.sess == nil {
		return
	}
	session := a.sess
	a.startCommand(commandResult{kind: commandSessionAction, sessionID: session.ID()}, func(ctx context.Context) (acp.Session, error) {
		return nil, session.Cancel(ctx)
	})
}

func (a *App) createSession() {
	// 用户新建真实会话，主页预创建的空会话已无用，先丢弃（异步删除）。
	a.discardPreSession()
	a.sessionOpID++
	opID := a.sessionOpID
	// 记录本次新建的请求序号：创建成功后若引导里选了 effort 则应用到该会话
	//（恢复旧会话不设置 firstSessionOpID，故不应用）。
	a.firstSessionOpID = opID
	a.startCommand(commandResult{kind: commandSession, opID: opID}, func(ctx context.Context) (acp.Session, error) {
		return a.backend.NewSession(ctx, a.sessionCWD())
	})
}

// usePreSession 复用主页预创建会话作为用户的新会话：不删除、不新建，直接把
// prompt（可空）发送到预创建会话并进入会话视图。返回是否成功复用；无预创建
// 会话时返回 false，调用方应走正常新建流程。
func (a *App) usePreSession(prompt string) bool {
	if a.preSession == nil || a.model.PreSession == nil {
		return false
	}
	s := a.preSession
	a.preSession = nil
	// 提升为活动会话：保留已应用的 config/commands；a.sess 仍指向该会话句柄。
	a.model.ActivateSession(s.ID(), s.Title())
	// 预创建会话可能已被上一次运行写入过终端与终端历史，进入会话时一并取回。
	a.refreshShellOnEntry()
	// 引导里选的 effort 应用到用户第一个会话（仅一次，此后由 /effort 管理）。
	a.applyFirstSessionEffort(s)
	if prompt != "" {
		// 经插件 prompt hooks（可改写/拦截）后发送。
		a.sendPrompt(s, prompt)
	}
	return true
}

func (a *App) resumeSession(id string) {
	// 用户恢复旧会话，主页预创建的空会话已无用，先丢弃（异步删除）。
	a.discardPreSession()
	a.sessionOpID++
	opID := a.sessionOpID
	a.startCommand(commandResult{kind: commandSession, opID: opID}, func(ctx context.Context) (acp.Session, error) {
		return a.backend.ResumeSession(ctx, id)
	})
}

// deleteSession 删除指定会话（首页按 d 触发）。删除在后台执行，成功回调
// applyCommandResult 移除本地列表项并提示。失败保留列表，仅提示错误。
func (a *App) deleteSession(id string) {
	if id == "" {
		return
	}
	if !a.model.SupportsSessionDelete() {
		a.model.ShowError(i18n.T("服务端未声明 session.delete 能力，无法删除会话"))
		return
	}
	a.startCommand(commandResult{kind: commandSessionDelete, sessionID: id}, func(ctx context.Context) (acp.Session, error) {
		return nil, a.backend.DeleteSession(ctx, id)
	})
}

func (a *App) elicitationKey(ke input.KeyEvent) {
	m := a.model
	if m.Elicitation == nil {
		return
	}

	// URL 模式只需要处理确认/取消
	if m.Elicitation.Request.Mode == acp.ElicitationModeURL {
		switch {
		case ke.Type == input.KeyEnter:
			a.respondElicitation(acp.ElicitationActionAccept, nil)
		case ke.Type == input.KeyEsc:
			a.respondElicitation(acp.ElicitationActionCancel, nil)
		case ke.Type == input.KeyRune && ke.Rune == 'd':
			a.respondElicitation(acp.ElicitationActionDecline, nil)
		}
		return
	}

	// Form 模式处理
	switch {
	case ke.Type == input.KeyUp:
		if m.Elicitation.FieldIndex > 0 {
			m.Elicitation.FieldIndex--
		}
	case ke.Type == input.KeyDown:
		if m.Elicitation.FieldIndex < len(m.Elicitation.FieldOrder)-1 {
			m.Elicitation.FieldIndex++
		}
	case ke.Type == input.KeyTab:
		// Tab 切换到下一个字段
		if m.Elicitation.FieldIndex < len(m.Elicitation.FieldOrder)-1 {
			m.Elicitation.FieldIndex++
		} else {
			m.Elicitation.FieldIndex = 0
		}
	case ke.Type == input.KeyEnter && ke.IsCtrl():
		// Ctrl+Enter 提交表单
		if err := a.validateAndSubmitElicitation(); err != nil {
			m.Elicitation.ErrorMessage = err.Error()
		}
	case ke.Type == input.KeyEsc:
		a.respondElicitation(acp.ElicitationActionCancel, nil)
	case ke.Type == input.KeyRune:
		// 输入字符到当前字段
		if m.Elicitation.FieldIndex < len(m.Elicitation.FieldOrder) {
			field := m.Elicitation.FieldOrder[m.Elicitation.FieldIndex]
			if m.ElicitationFormData == nil {
				m.ElicitationFormData = make(map[string]string)
			}
			m.ElicitationFormData[field] += string(ke.Rune)
			m.Elicitation.ErrorMessage = ""
		}
	case ke.Type == input.KeyBackspace:
		// 删除字符
		if m.Elicitation.FieldIndex < len(m.Elicitation.FieldOrder) {
			field := m.Elicitation.FieldOrder[m.Elicitation.FieldIndex]
			if val, ok := m.ElicitationFormData[field]; ok && len(val) > 0 {
				m.ElicitationFormData[field] = val[:len(val)-1]
			}
			m.Elicitation.ErrorMessage = ""
		}
	}
}

func (a *App) validateAndSubmitElicitation() error {
	m := a.model
	if m.Elicitation == nil || m.Elicitation.Request.Mode != acp.ElicitationModeForm {
		return nil
	}

	// 简单验证：检查必需字段
	if required, ok := m.Elicitation.Schema["required"].([]any); ok {
		for _, r := range required {
			if fieldName, ok := r.(string); ok {
				if val, exists := m.ElicitationFormData[fieldName]; !exists || val == "" {
					return fmt.Errorf(i18n.T("字段 %s 是必需的"), fieldName)
				}
			}
		}
	}

	// 验证枚举值
	if props, ok := m.Elicitation.Schema["properties"].(map[string]any); ok {
		for field, value := range m.ElicitationFormData {
			if propSchema, ok := props[field].(map[string]any); ok {
				if enum, ok := propSchema["enum"].([]any); ok && len(enum) > 0 {
					valid := false
					for _, e := range enum {
						if str, ok := e.(string); ok && str == value {
							valid = true
							break
						}
					}
					if !valid {
						return fmt.Errorf(i18n.T("字段 %s 的值必须是枚举值之一"), field)
					}
				}
			}
		}
	}

	// 序列化表单数据
	content, err := json.Marshal(m.ElicitationFormData)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T("序列化表单数据失败"), err)
	}

	a.respondElicitation(acp.ElicitationActionAccept, content)
	return nil
}

func (a *App) respondElicitation(action acp.ElicitationAction, content json.RawMessage) {
	if a.sess == nil || a.model.Elicitation == nil {
		return
	}

	rpcID := a.model.ElicitationRPCID
	session := a.sess

	a.model.AdvanceElicitationQueue()

	if rpcID != nil {
		a.startCommand(commandResult{kind: commandSessionAction, sessionID: session.ID()}, func(ctx context.Context) (acp.Session, error) {
			return nil, session.RespondElicitation(ctx, rpcID, action, content)
		})
	}
}
