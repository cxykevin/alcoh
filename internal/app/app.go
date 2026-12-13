// Package app 负责组装终端、后端、模型与视图，运行主事件循环。
package app

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"sync"
	"time"

	"github.com/cxykevin/alcoh/internal/acp"
	"github.com/cxykevin/alcoh/internal/config"
	"github.com/cxykevin/alcoh/internal/i18n"
	"github.com/cxykevin/alcoh/internal/model"
	"github.com/cxykevin/alcoh/internal/plugin"
	"github.com/cxykevin/alcoh/internal/provider"
	"github.com/cxykevin/alcoh/internal/renderer"
	"github.com/cxykevin/alcoh/internal/term"
	"github.com/cxykevin/alcoh/internal/view"
	"github.com/cxykevin/alcoh/internal/widget"
)

// App 是 TUI 应用主体。
type App struct {
	term    term.Terminal
	backend acp.Backend
	model   *model.AppModel
	view    *view.AppView

	front *renderer.Buffer // 已显示帧
	back  *renderer.Buffer // 绘制目标
	mode  renderer.ColorMode

	// modelMu 保护模型状态的并发访问。生产代码中模型由事件循环单 goroutine
	// 独占写入（Run 循环内在 modelMu.Lock 保护区内）；测试需要在应用运行期间
	// 轮询模型状态时，经 App.snapshot 并发读取，避免 data race。
	modelMu sync.RWMutex

	spinFrame int
	sess      acp.Session // 当前活动 backend 会话
	// preSession 是主页预创建会话的 backend 句柄。它只在主页存活：用户恢复旧
	// 会话、新建会话或程序退出时被删除（见 ensurePreSession / discardPreSession /
	// deletePreSessionAtExit）。主页时 sess 指向它，使 /effort 与 /model 可写。
	preSession acp.Session
	// discardPre 为 true 表示 discardPreSession 已在后台发起删除预创建会话。其
	// 删除响应不应触发重建（用户正在进入真实会话）；只有用户主动按 d 删除会话
	// 后仍停留在主页时才重建。
	discardPre bool
	workdir    string // 新建会话的工作目录（绝对路径；空表示未指定）
	// dirHistoryKey 是 /cd 常用目录的存储分桶（按连接 URL；默认 localhost）。
	dirHistoryKey string
	// localHome 是本机用户主目录：仅当连接指向本机时非空，/cd 逻辑根把它
	// 固定在第一项；远程连接为空（对端机器上没有这个目录）。
	localHome string
	// dirPicker 是当前打开的目录选择器控制器；nil 表示未打开。
	dirPicker *dirPickerController
	// startupDirPicker 表示启动后要先用目录选择器挑工作目录：远端位置参数
	// 只给了主机、没给对方路径时置 true（见 openStartupDirPicker）。
	startupDirPicker bool
	// startupSettings 表示启动后直接打开本地设置页（-s）：不连接任何 ACP
	// agent，跳过会话列表、新手引导与 One Shot。
	startupSettings bool
	initialRender   bool
	commands        chan commandResult
	runCtx          context.Context
	cancelRun       context.CancelFunc
	commandWG       sync.WaitGroup
	sessionOpID     uint64
	// Session list pagination state; accessed by the event loop and guarded by modelMu.
	sessionNextCursor string
	sessionLoading    bool
	sessionGeneration uint64

	// serverCfgFocus 是服务端配置编辑器新增项后的重定向目标路径：新增写回
	// （config/set）成功后据此触发整配置重载（config/get），重载完成后再经
	// SetServerConfig 重建的配置树 Focus 到该路径。非 nil 表示有待重载定位。
	serverCfgFocus []string

	// plugins 是前端插件宿主（本地子进程 + JSON-RPC + protobuf hooks）。
	// pluginEvents 是插件 → 宿主事件通道，由 Run 事件循环应用。
	plugins      *plugin.Host
	pluginEvents <-chan plugin.UIEvent

	// frames 是异步帧写出器（见 framewriter.go）。终端写出不再阻塞事件循环：
	// 终端停摆时只能跳过中间帧，不能连按键一起卡住。
	frames *frameWriter
	// frameDirty 表示有一帧需要重画但尚未提交（写入器忙时跳过，下一轮重试，
	// 最迟由 100ms ticker 兜底重画，保证最终画面一定是最新状态）。
	frameDirty bool

	// cfgGetSeq 是 config/get 请求序号（仅事件循环主 goroutine 访问）。
	// 每次发起 get 递增；结果带响应序号，晚回的旧序号结果被丢弃，避免覆盖
	// 更新的配置（如新增写回后触发的重载被打开时较早发出的 get 晚回覆盖）。
	cfgGetSeq uint64

	// cfgWriteBusy/cfgWriteQueue 串行化服务端配置写回（仅主循环访问）。
	// 编辑即自动保存会连续产生多个 config/set（如新增的完整对象 patch 之后
	// 紧接着字段编辑）；并发发送乱序到达时，旧的完整对象 patch 可能覆盖新
	// 编辑的值。因此写回按发出顺序逐个应用：仅当前一个完成后才发送队列中
	// 的下一个，全部完成后才触发新增后的整配置重载（确保 get 读到最终值）。
	cfgWriteBusy  bool
	cfgWriteQueue []json.RawMessage

	// onboardingEnabled 为 true 表示本次启动未指定 backend 参数（走默认 alkaid0
	// WebSocket 连接）：若服务端声明 alkaid0 能力且配置里没有任何模型，启动即
	// 进入新手引导（与 /connect 向导同义，见 maybeStartOnboarding）。
	onboardingEnabled bool
	// initialPrompt 是 One Shot 模式的启动消息：启动流程完成后自动复用预创建
	// 会话或新建会话并发送该消息，无需手动输入（见 sendInitialPrompt）。
	initialPrompt string
	// firstSessionOpID 是"用户第一个会话"的 create 请求序号：创建成功后把新手
	// 引导里选的 effort 应用到该会话（恢复旧会话不应用）。
	firstSessionOpID uint64

	lastCtrlCAt time.Time

	// pendingPrompt 是"运行中提交 → 先停止再发送"的待发送文本：agent loop
	// 执行期间用户回车提交时，先请求取消当前运行并把文本暂存在这里，会话
	// 停稳（回到 idle）后由事件循环发送。等待期间输入框保持原样，用户改过
	// 输入则不发送。
	pendingPrompt string
	// pendingPromptImages 是 pendingPrompt 提交时的图片附件快照：等待停止
	// 期间用户改了图片（删除/新增占位符）就放弃发送。
	pendingPromptImages []widget.Image
	// pendingPromptBlocks 是 pendingPrompt 经插件 hooks 裁决后构造的 ACP
	// 内容块；挂起期间不再二次触发 hooks（与发送前裁决一次的原语义一致）。
	pendingPromptBlocks []acp.ContentBlock
	// pendingPromptCh 是等待会话停稳的超时通道（cancelHandoffWait）；没有
	// 挂起文本时为 nil，主循环 select 中该分支被禁用。
	pendingPromptCh <-chan time.Time

	// pendingRewindOpen 表示 /rewind 已请求停止正在运行的 agent loop、等待
	// 会话停稳后打开对话选择器（见 startRewind / flushPendingRewind）。
	pendingRewindOpen bool
	// pendingRewindCh 是 /rewind 等待会话停稳的超时通道（cancelHandoffWait）；
	// 没有待打开的选择器时为 nil，主循环 select 中该分支被禁用。
	pendingRewindCh <-chan time.Time

	// escRewindAt 是输入框为空时最近一次按 Esc 的时刻：窗口（escRewindWindow）
	// 内再按一次 Esc 打开撤回选择器。输入框非空时 Esc 只负责清空输入，不参与
	// 连按判定；其它按键会打断连按计数。
	escRewindAt time.Time

	// queueEdit 表示正在编辑一条排队项：输入框回车提交时走 msgqueue/update，
	// 而不是发送新 prompt（见 startQueueEdit / submitQueueEdit）。
	queueEdit *msgQueueEdit

	// atInflight 记录正在请求中的 @ 文件引用目录（目录 → true）。输入框每个
	// 按键都会刷新补全状态并可能要求加载当前目录，没有这个去重会重复发送
	// fs/read 请求。
	atInflight map[string]bool
}

// msgQueueEdit 是 /queue 面板里正在编辑的排队项。
type msgQueueEdit struct {
	SessionID string
	ItemID    string
	Kind      string
	Command   string
}

type commandKind uint8

const (
	commandSession commandKind = iota
	commandSessionAction
	commandSessionDelete
	commandConfigGet
	commandConfigSet
	commandConnectFetch
	commandConnectSubmit
	commandTerminalStop
	commandTerminalHistory
	commandHistoryPage
	commandTerminalStatus
	commandTerminalList
	commandTerminalWorkflowStatus
	commandMsgQueueList
	commandMsgQueueCancel
	commandMsgQueueUpdate
	commandMsgQueueClear
	commandCronList
	commandCronDelete
	commandGoalSet
	commandBackgroundGet
	// commandAtList 是输入框 @ 文件引用补全的目录列举请求
	// （alk.cxykevin.top/fs/read）。
	commandAtList
	// commandAtPreview 是 @ 选择框选中文件的预览读取请求（只读前 1024 字节）。
	commandAtPreview
	// commandDirList 是目录选择器的一次目录列举（fs/read 绝对路径）。
	commandDirList
	// commandDirJump 是目录选择器的路径跳转校验（先列举目标确认是目录）。
	commandDirJump
	// commandDirMkdir 是新建文件夹请求：优先无会话 fs/mkdir 绝对路径创建，
	// 旧服务端回退到临时会话。
	commandDirMkdir
	// commandNotificationList 拉取服务端进程级通知快照
	// （alk.cxykevin.top/notification/list）。
	commandNotificationList
)

type commandResult struct {
	kind       commandKind
	session    acp.Session
	sessionID  string
	opID       uint64
	config     json.RawMessage
	page       *sessionPageResult
	cfgSeq     uint64 // config/get 请求序号，用于丢弃乱序晚回的旧结果
	models     []provider.Model
	terminalID string
	queue      *acp.MsgQueueSnapshot
	crons      []acp.CronJob
	cronID     uint32
	// background 是 get_background 的查询结果（commandBackgroundGet）。
	background bool
	// notifications 是 notification/list 的返回快照（commandNotificationList）。
	notifications *acp.NotificationSnapshot
	// atDir/atEntries 是 @ 文件引用补全的目录列举结果（commandAtList）。
	atDir     string
	atEntries []acp.FSDirEntry
	// atPreviewPath/atPreview 是选中文件的预览读取结果（commandAtPreview）。
	atPreviewPath string
	atPreview     string
	// dir* 是目录选择器请求/结果（commandDirList / commandDirJump /
	// commandDirMkdir）：dirSeq 用于丢弃切换目录后晚回的旧结果，
	// dirSide 区分左右栏，dirDirect 表示 /cd <path> 的直达校验。
	dirSeq        uint64
	dirSide       int
	dirPath       string
	dirPrefer     string
	dirDirect     bool
	dirEntries    []model.DirEntry
	tempSessionID string // fs/mkdir 回退到临时会话时产生，需忽略其事件
	err           error
}

type sessionPageResult struct {
	page       acp.SessionPage
	appendPage bool
}

// New 创建使用默认本地配置的 App。
func New(t term.Terminal, b acp.Backend) *App {
	return NewWithConfig(t, b, config.Defaults())
}

// NewWithConfig 创建带有已加载本地配置的 App。
func NewWithConfig(t term.Terminal, b acp.Backend, values config.Values) *App {
	m := model.New()
	m.Settings = values
	a := &App{
		term:     t,
		backend:  b,
		model:    m,
		view:     view.NewAppView(renderer.DefaultTheme()),
		mode:     colorMode(values.ColorMode),
		commands: make(chan commandResult, 32),
	}
	a.plugins = plugin.NewHost(values.Plugins)
	a.pluginEvents = a.plugins.Events()
	return a
}

// SetWorkdir 设置新建会话使用的默认工作目录（启动时解析后的绝对路径）。
// 未设置时回退到 "."，保持历史行为。
func (a *App) SetWorkdir(dir string) {
	a.workdir = dir
}

// SetDirHistoryKey 设置 /cd 常用目录的存储分桶（按连接 URL；空时用 localhost）。
func (a *App) SetDirHistoryKey(key string) {
	if key == "" {
		key = "localhost"
	}
	a.dirHistoryKey = key
}

// SetLocalHome 设置本机用户主目录：仅当连接指向本机时传入，/cd 逻辑根把它
// 固定为第一项；远程连接调用方传空串（对端机器上没有这个目录）。
func (a *App) SetLocalHome(dir string) {
	a.localHome = dir
}

// SetOnboardingEnabled 启停新手引导触发判断。main 在未指定 backend 参数
// （走默认 alkaid0 连接）时置 true。
func (a *App) SetOnboardingEnabled(v bool) { a.onboardingEnabled = v }

// SetStartupDirPicker 设置启动后是否先用目录选择器挑工作目录：远端位置参数
// 只给了主机、没给对方路径时由 main 置 true（见 openStartupDirPicker）。
func (a *App) SetStartupDirPicker(v bool) { a.startupDirPicker = v }

// SetStartupSettings 设置启动后是否直接打开本地设置页（-s，不连接 agent）。
func (a *App) SetStartupSettings(v bool) { a.startupSettings = v }

// SetInitialPrompt 设置 One Shot 模式的启动消息：启动完成后自动进入会话视图
// 并发送该消息。空串表示普通交互启动。
func (a *App) SetInitialPrompt(text string) { a.initialPrompt = text }

// applyFirstSessionEffort 把新手引导里选择的 effort 应用到"用户第一个会话"：
// 经 session/set_config_option 写 thought_level，随后清空本地字段——只对首个
// 会话生效一次，之后由 /effort 命令正常管理。不依赖该会话的 config_option_update
// 是否已应用（引导后首个会话可能刚创建，config 事件尚未到达）。
func (a *App) applyFirstSessionEffort(s acp.Session) {
	effort := a.model.Settings.OnboardingEffort
	if effort == "" || s == nil {
		return
	}
	a.model.Settings.OnboardingEffort = ""
	_ = config.Save(a.model.Settings)
	a.startCommand(commandResult{kind: commandSessionAction, sessionID: s.ID()}, func(ctx context.Context) (acp.Session, error) {
		return nil, s.SetConfigOption(ctx, "thought_level", "select", effort)
	})
}

// sessionCWD 返回新建会话的工作目录：优先使用启动时传入的绝对目录，
// 不因 session/list 失败而回滚到进程当前目录。
func (a *App) sessionCWD() string {
	if a.workdir != "" {
		return a.workdir
	}
	return "."
}

// ensurePreSession 加锁创建主页预创建会话（若尚不存在且服务端支持 session.delete）。
// 供启动流程（Run）调用；调用方未持有 modelMu。
func (a *App) ensurePreSession() {
	a.modelMu.Lock()
	defer a.modelMu.Unlock()
	a.ensurePreSessionLocked()
}

// ensurePreSessionLocked 在调用方已持有 modelMu 时创建主页预创建会话。同步创建
// （一次网络往返，带 3s 超时），因此主页 /effort 与 /model 的可用性在返回时确定。
// 创建失败不致命：仅主页这两个命令暂不可用。会话进入视图后（Active 非 nil）不
// 再预创建——preSession 只在主页存在。
func (a *App) ensurePreSessionLocked() {
	if a.preSession != nil || a.model.PreSession != nil {
		return
	}
	if a.model.Active != nil || !a.model.SupportsSessionDelete() {
		return
	}
	ctx, cancel := context.WithTimeout(a.runCtx, 3*time.Second)
	s, err := a.backend.NewSession(ctx, a.sessionCWD())
	cancel()
	if err != nil {
		return
	}
	a.preSession = s
	// 主页时 sess 指向预创建会话，使 /effort 与 /model 能经 session/set_config_option
	// 写入；进入真实会话后 applyCommandResult 会覆盖为活动会话句柄。
	a.sess = s
	a.model.SetPreSession(s.ID(), s.Title())
}

// discardPreSession 在进入真实会话（新建/恢复）时丢弃主页预创建的空会话：本地状态
// 立即清空（/effort 与 /model 随即从命令面板消失），删除在后台异步执行。调用方已
// 持有 modelMu。
func (a *App) discardPreSession() {
	var id string
	if a.preSession != nil {
		id = a.preSession.ID()
		a.preSession = nil
	} else if a.model.PreSession != nil {
		id = a.model.PreSession.ID
	}
	if id == "" {
		return
	}
	if a.sess != nil && a.sess.ID() == id {
		a.sess = nil
	}
	a.model.ClearPreSession()
	// 若服务端曾把预创建会话列入会话列表，一并移除。
	a.model.RemoveSession(id)
	if a.model.SupportsSessionDelete() {
		// 标记此次删除是进入真实会话前的清理：删除响应不得重建预创建会话。
		a.discardPre = true
		a.startCommand(commandResult{kind: commandSessionDelete, sessionID: id}, func(ctx context.Context) (acp.Session, error) {
			return nil, a.backend.DeleteSession(ctx, id)
		})
	}
}

// deletePreSessionAtExit 在程序退出时删除主页预创建的空会话，避免服务端残留，
// 并清空本地 PreSession 状态。带独立超时，不依赖 Run 的 runCtx（它已在退出时被取消）。
func (a *App) deletePreSessionAtExit() {
	var id string
	var support bool
	a.withModel(func() {
		if a.preSession != nil {
			id = a.preSession.ID()
			a.preSession = nil
		} else if a.model.PreSession != nil {
			id = a.model.PreSession.ID
		}
		support = a.model.SupportsSessionDelete()
		if id != "" {
			// 退出即丢弃预创建会话：清空本地状态；若服务端曾把它列入会话列表一并移除。
			a.model.ClearPreSession()
			a.model.RemoveSession(id)
		}
	})
	if id == "" || !support {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = a.backend.DeleteSession(ctx, id)
}

// goHome 返回主页并确保主页预创建会话存在（/effort 与 /model 在主页命令面板
// 继续可用）。调用方必须已持有 modelMu（homeKey / tryLocalSlashCommand）。
func (a *App) goHome() {
	// 回到主页时先前的 discardPreSession 清理标记已过时（即将创建新的预创建
	// 会话），复位以免残留的删除回调误判而跳过重建。
	a.discardPre = false
	a.model.GoHome()
	a.ensurePreSessionLocked()
}

// maybeStartOnboarding 在满足触发条件时进入新手引导，否则按正常主页流程
// 创建主页预创建会话。触发条件：启动未指定 backend 参数（默认连接 alkaid0）、
// 服务端声明 alkaid0 能力、且 config/get 返回的配置里没有任何模型。config/get
// 失败或服务端已有模型时回退正常主页（拉取失败仅提示，不阻塞启动）。
//
// 引导与 /connect 向导同义：直接打开 ConnectState（FromOnboarding=true）走
// 服务商模板 → 填 key → 拉取模型 → 写入配置；完成后继续引导剩余步骤（选推理
// 强度 → 操作教学）。引导期间不创建主页预创建会话；引导结束（完成/跳过）后
// 经 goHome 创建。
func (a *App) maybeStartOnboarding() {
	onboarding := false
	a.withModelRead(func() {
		onboarding = a.onboardingEnabled && a.model.SupportsAlkaid0()
	})
	if !onboarding {
		a.ensurePreSession()
		return
	}
	ctx, cancel := context.WithTimeout(a.runCtx, 3*time.Second)
	cfg, err := a.backend.GetConfig(ctx)
	cancel()
	a.modelMu.Lock()
	defer a.modelMu.Unlock()
	if err != nil {
		a.model.ShowError(i18n.T("获取服务端配置失败: %s", err.Error()))
		a.ensurePreSessionLocked()
		return
	}
	if model.HasConfiguredModels(cfg) {
		a.ensurePreSessionLocked()
		return
	}
	// 服务端尚无模型：进入 /connect 向导（新手引导与其同义）。
	a.model.OpenConnect()
	if a.model.Connect != nil {
		a.model.Connect.FromOnboarding = true
	}
}

// sendInitialPrompt 在启动流程完成后发送 One Shot 模式的启动消息：优先复用主页
// 预创建会话（不删除、不新建，与主页输入 prompt 回车同一条路径），否则新建会话
// 并把消息记为 PendingInitialPrompt——会话建立后由 applyCommandResult 自动发送
// （见 applyCommandResult 中 PendingInitialPrompt 分支）。新手引导进行中时不发送。
func (a *App) sendInitialPrompt() {
	if a.initialPrompt == "" {
		return
	}
	a.modelMu.Lock()
	defer a.modelMu.Unlock()
	if a.model.Onboarding != nil || a.model.Connect != nil {
		return
	}
	if a.usePreSession(a.initialPrompt) {
		return
	}
	a.model.PendingInitialPrompt = a.initialPrompt
	a.createSession()
}

// closeServerEditor 关闭 /server 配置编辑器。
func (a *App) closeServerEditor() {
	a.model.CloseServer()
}

// modelSnapshot 是测试在应用运行期间轮询模型状态所需的字段快照。事件循环在
// modelMu 写锁保护下独占写入模型；测试经 App.snapshot 在读锁内拷贝所需标量，
// 避免与事件循环并发读写的 data race。模型断言优先放在 Run 退出后直接读 a.model。
type modelSnapshot struct {
	Quitting      bool
	Modal         model.ModalKind
	HasActive     bool
	ActiveState   acp.SessionState
	ActiveRunning bool
	ActiveScroll  int
	FollowBottom  bool
	// Background 是活动会话的服务端后台运行模式（get_background）。
	Background    bool
	ServerCfg     bool     // 服务端配置树已加载（ServerCfg != nil）
	ServerSaving  bool     // 服务端配置写回/全量重载进行中（编辑被阻塞）
	ServerCurKey  string   // 服务端配置编辑器当前页 Key（根为空串）
	ServerSelKey  string   // 当前页选中行节点 Key（无选中行或非对象键时为空串）
	ServerPicking bool     // 模型选择框是否打开（"选择模型"的键）
	ServerPickSel int      // 模型选择框当前选中行
	BodyScroll    int      // 最近一帧正文滚动偏移
	ThoughtRow    int      // 最近一帧首个思考标题行（contentY），无则 -1
	ShellPanel    bool     // shells 面板是否展开
	ShellSelected int      // shells 面板选中项下标
	ShellCount    int      // shells 面板列表长度（活跃 + 历史）
	ShellIDs      []string // shells 面板列表顺序（活跃在前、历史在后）
	HistoryIDs    []string // 历史段终端 ID
	HistoryTexts  []string // 历史段终端内容

	// 选中 workflow 终端时的工作流状态（见 model/workflow.go）。
	WorkflowNodes       []string // 节点 ID（按画布顺序）
	WorkflowSelected    string   // 选中节点 ID
	WorkflowPanX        int      // 图画布左上角的列偏移（h/l 平移）
	WorkflowPanY        int      // 图画布左上角的行偏移（j/k 平移）
	WorkflowLogScroll   int      // 节点日志分栏向上回看的行数（PgUp/PgDn）
	WorkflowPane        int      // 下栏当前页签（0 = Agent 列表，1 = 节点日志）
	WorkflowAgentScroll int      // Agent 列表向上回看的行数
	WorkflowAgents      []string // 选中节点各 agent 的状态（waiting / running / success / failure）
	WorkflowLogs        []string // 选中节点的输出行（终值结果 + 日志）

	// 会话消息队列（/queue 面板/输入框上方排队框）快照，供测试轮询。
	QueueItems   []acp.MsgQueueItem
	QueueSel     int
	QueueFocused bool

	// 会话定时任务（/cron 面板）快照，供测试轮询。
	CronJobs []acp.CronJob
	CronSel  int

	// 会话目标（/goal 看板）快照，供测试轮询。
	Goal        string
	GoalEditing bool

	// AI 任务列表（/tasks 面板）快照，供测试轮询。
	TaskEntries int
	TasksScroll int
	TasksRows   int

	// 输入框 @ 文件引用补全（见 model/at_complete.go）与当前输入文本，
	// 供测试轮询加载与补全结果。
	InputText string
	AtOpen    bool
	AtDir     string
	AtPrefix  string
	AtLoading bool
	AtEntries []model.AtEntry
	// 选中文件的预览状态（commandAtPreview）。
	AtPreviewPath    string
	AtPreview        string
	AtPreviewErr     string
	AtPreviewLoading bool

	// 进程级通知快照（主页横幅），供测试轮询。
	Notifications []acp.Notification

	// 目录选择器（/cd）与工作区快照，供测试轮询列表、焦点与输入态。
	Workdir           string
	DirPickerOpen     bool
	DirPickerDir      string
	DirPickerRoot     string
	DirPickerFocus    model.DirPickerFocus
	DirPickerLeft     []model.DirEntry
	DirPickerRight    []model.DirEntry
	DirPickerSel      int
	DirPickerLeftSel  int
	DirPickerRightSel int
	DirPickerEdit     model.DirPickerEdit
	DirPickerErr      string
	DirPickerLoading  bool

	// Error 是底部提示（错误/信息）文本，供 /cd 失败提示断言。
	Error string
}

// snapshot 返回当前模型状态快照，供测试在应用运行期间安全轮询。
func (a *App) snapshot() modelSnapshot {
	a.modelMu.RLock()
	defer a.modelMu.RUnlock()
	s := modelSnapshot{
		Quitting:      a.model.Quitting,
		Modal:         a.model.Modal,
		ShellPanel:    a.model.ShellPanel,
		ShellSelected: a.model.ShellSelected,
		ShellCount:    len(a.model.Shells()),
		BodyScroll:    a.view.BodyScroll,
		ThoughtRow:    firstThoughtRow(a.view.BodyToggles),
	}
	if a.model.ServerCfg != nil {
		s.ServerCfg = true
		s.ServerSaving = a.model.ServerCfg.Saving
		if c := a.model.ServerCfg.Current(); c != nil {
			s.ServerCurKey = c.Key
		}
		if n := a.model.ServerCfg.SelectedNode(); n != nil {
			s.ServerSelKey = n.Key
		}
		s.ServerPicking = a.model.ServerCfg.PickingModel
		s.ServerPickSel = a.model.ServerCfg.PickSelected
	}
	for _, t := range a.model.Shells() {
		s.ShellIDs = append(s.ShellIDs, t.ID)
	}
	for _, t := range a.model.ShellHistory() {
		s.HistoryIDs = append(s.HistoryIDs, t.ID)
		s.HistoryTexts = append(s.HistoryTexts, t.Transcript)
	}
	if w := a.model.SelectedWorkflow(); w != nil {
		s.WorkflowSelected = w.Selected
		s.WorkflowPanX, s.WorkflowPanY = w.PanX, w.PanY
		s.WorkflowLogScroll = w.LogScroll
		s.WorkflowPane = int(w.Pane)
		s.WorkflowAgentScroll = w.AgentScroll
		for _, n := range w.OrderedNodes() {
			s.WorkflowNodes = append(s.WorkflowNodes, n.ID)
		}
		if n := w.SelectedNode(); n != nil {
			s.WorkflowLogs = append(s.WorkflowLogs, n.Logs...)
			for _, agent := range n.Agents {
				s.WorkflowAgents = append(s.WorkflowAgents, agent.State)
			}
		}
	}
	if a.model.Active != nil {
		s.HasActive = true
		s.ActiveState = a.model.Active.State
		s.ActiveRunning = a.model.Active.Running()
		s.ActiveScroll = a.model.Active.Scroll
		s.FollowBottom = a.model.Active.FollowBottom
		s.Background = a.model.Active.Background
		s.QueueItems = append([]acp.MsgQueueItem(nil), a.model.Active.MsgQueue...)
		s.QueueSel = a.model.QueueSelect
		s.QueueFocused = a.model.QueueFocused
		s.CronJobs = append([]acp.CronJob(nil), a.model.Active.Crons...)
		s.CronSel = a.model.CronSelect
		s.Goal = a.model.Active.Goal
		s.GoalEditing = a.model.GoalEditing
		s.TaskEntries = len(a.model.TaskEntries())
		s.TasksScroll = a.model.TasksScroll
		s.TasksRows = a.model.TasksRows
	}
	if a.model.Input != nil {
		s.InputText = a.model.Input.Text()
	}
	s.AtOpen = a.model.AtOpen
	s.AtDir = a.model.AtDir
	s.AtPrefix = a.model.AtPrefix
	s.AtLoading = a.model.AtLoading
	s.AtEntries = append([]model.AtEntry(nil), a.model.AtEntries...)
	s.AtPreviewPath = a.model.AtPreviewPath
	s.AtPreview = a.model.AtPreview
	s.AtPreviewErr = a.model.AtPreviewErr
	s.AtPreviewLoading = a.model.AtPreviewLoading
	s.Error = a.model.Error
	s.Notifications = append([]acp.Notification(nil), a.model.Notifications...)
	s.Workdir = a.workdir
	if p := a.model.DirPicker; p != nil {
		s.DirPickerOpen = true
		s.DirPickerDir = p.Dir
		s.DirPickerRoot = p.Root
		s.DirPickerFocus = p.Focus
		s.DirPickerLeft = append([]model.DirEntry(nil), p.Left...)
		s.DirPickerRight = append([]model.DirEntry(nil), p.Right...)
		s.DirPickerSel = *p.FocusedSelected()
		s.DirPickerLeftSel = p.LeftSel
		s.DirPickerRightSel = p.RightSel
		s.DirPickerEdit = p.Editing
		s.DirPickerErr = p.Err
		s.DirPickerLoading = p.Loading
	}
	return s
}

// firstThoughtRow 返回 Toggles 中第一个思考标题行的 contentY；无则 -1。
func firstThoughtRow(toggles map[int]view.ToggleRef) int {
	row := -1
	for r, ref := range toggles {
		if ref.Kind == view.ToggleThought && (row < 0 || r < row) {
			row = r
		}
	}
	return row
}

func colorMode(value string) renderer.ColorMode {
	switch value {
	case "mono":
		return renderer.ColorModeMono
	case "16":
		return renderer.ColorMode16
	case "256":
		return renderer.ColorMode256
	case "truecolor":
		return renderer.ColorModeTrueColor
	default:
		return renderer.DetectColorMode()
	}
}

// withModel 在持有模型锁的前提下执行 fn，并以 defer 解锁。
// 主循环里模型/视图的任何 panic 都不会把锁留在锁定状态：旧写法（手工
// Lock/Unlock）下 panic 展开会跳过 Unlock，Run 的退出清理随即死锁在
// modelMu.Lock 上——进程永远卡在 panic 展开中，终端留在 raw + alternate
// screen，用户只能关窗口。
func (a *App) withModel(fn func()) {
	a.modelMu.Lock()
	defer a.modelMu.Unlock()
	fn()
}

// withModelRead 与 withModel 相同，但只取读锁。
func (a *App) withModelRead(fn func()) {
	a.modelMu.RLock()
	defer a.modelMu.RUnlock()
	fn()
}

// shutdownCleanupTimeout 是退出清理（删除预创建会话/插件/后端关闭/命令回收）
// 的总超时。这些步骤可能阻塞在 Windows 上没有超时的 I/O 上，超时后直接退出，
// 不把进程永远留在退出路径里。
const shutdownCleanupTimeout = 3 * time.Second

// cancelHandoffWait 是"运行中提交 → 先停止再发送"允许等待会话停稳的最长时间。
// agent loop 执行期间用户提交输入时先请求取消；会话在这个窗口内回到 idle 就把
// 输入发出去，超过它仍未停止（服务端未响应取消等）就放弃发送，输入框保持原样。
const cancelHandoffWait = 200 * time.Millisecond

// Run 启动事件循环，直到用户退出。结束时恢复终端。
func (a *App) Run() error {
	if err := a.term.EnterRaw(); err != nil {
		return err
	}
	a.runCtx, a.cancelRun = context.WithCancel(context.Background())
	defer func() {
		a.cancelRun()
		// 先写出在途帧（终端停摆时最多等 frameFlushTimeout），然后立刻恢复终端：
		// 这两步都不依赖任何可能阻塞的清理逻辑，保证 panic / 后端卡死 / 插件卡死
		// 等异常退出时终端一定被还原，而不是留在 raw + alternate screen 里。
		if a.frames != nil {
			a.frames.Close(frameFlushTimeout)
		}
		_ = a.term.ExitRaw()
		// 其余清理是 best-effort：它们可能阻塞在无超时的后端/插件 I/O 上，因此
		// 放进独立 goroutine 并设总超时；超时就让 Run 返回、进程退出（老代码里
		// 这一步卡住会让退出永不完成，用户只能杀进程）。
		done := make(chan struct{})
		go func() {
			defer close(done)
			// 删除主页预创建的空会话，避免服务端残留。必须在 backend.Close()
			// 之前执行（删除需要活动 transport），且不依赖任何 in-flight 命令。
			a.deletePreSessionAtExit()
			// 通知并回收全部插件进程（shutdown notification + 超时强杀）。
			a.plugins.Close()
			_ = a.backend.Close()
			a.commandWG.Wait()
		}()
		select {
		case <-done:
		case <-time.After(shutdownCleanupTimeout):
		}
	}()

	// 先启动插件（握手带 3s 超时），再初始化后端：插件命令随即进入命令面板。
	a.startPlugins()

	if err := a.backend.Initialize(a.runCtx); err != nil {
		return err
	}
	// 记录握手得到的服务端标识与能力声明，供按能力门控 /server 等命令使用。
	// refreshSessions 内部自行加锁。
	a.withModel(func() {
		a.model.SetAgentInfo(a.backend.AgentInfo(), a.backend.AgentCapabilities())
	})
	if a.startupSettings {
		// -s：只编辑本地设置，不连接任何 agent。会话列表、新手引导、目录
		// 选择器与 One Shot 全部跳过；Esc 关闭设置页后回到空主页。
		a.withModel(func() { a.model.OpenSettings() })
	} else {
		// 进程级通知：服务端在 initialize 后会主动补推一次，这里再主动拉取一次
		// 作为兜底（与推送共用 revision 去重，重复应用无副作用）。
		a.withModel(a.refreshNotifications)
		// Initial refresh is asynchronous; the event loop applies its page result.
		a.refreshSessions()
		// 判断是否进入新手引导；否则按正常主页流程预创建一个会话（仅当服务端支持
		// session.delete）。预创建会话承载 agent 广播的 config，使 /effort 与 /model
		// 在主页命令面板可用；用户新建/恢复会话或程序退出时该空会话被删除。
		a.maybeStartOnboarding()
		// 远端位置参数只给了主机、没给对方路径：先让用户挑工作目录，再进入后续流程。
		a.withModel(a.openStartupDirPicker)
		// One Shot 模式：自动进入会话视图并发送启动消息。
		a.sendInitialPrompt()
	}

	// 帧写出放到独立 goroutine：Windows 控制台写没有超时，终端停止消费输出时
	// 同步写会把按键处理一起拖死（见 framewriter.go）。
	a.frames = newFrameWriter(a.term.Write)

	w, h := a.term.Size()
	a.resetBuffers(w, h)
	a.frameDirty = !a.render()

	eventsCh := a.backend.Events()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		// hasAnimation 自己取模型读锁：主循环之外（测试注入事件、插件回调）
		// 也可能在持写锁的情况下修改模型，不能假设这里独占访问。
		needsRender := false
		anim := a.hasAnimation()

		select {
		case ev, ok := <-a.term.Events():
			if !ok {
				return nil
			}
			a.withModel(func() { a.handleTermEvent(ev) })
			needsRender = true
		case ev, ok := <-eventsCh:
			if !ok {
				eventsCh = nil
				a.withModel(func() {
					if a.model.Error == "" {
						a.model.ShowError(i18n.T("ACP backend 已关闭"))
					}
				})
				needsRender = true
			} else {
				a.withModel(func() { a.applyEvent(ev) })
				// 事件观察 hook：异步广播给订阅的插件（不等待响应）。
				a.plugins.NotifyUpdate(ev)
				needsRender = true
			}
		case ev, ok := <-a.pluginEvents:
			if !ok {
				a.pluginEvents = nil
			} else {
				a.withModel(func() { a.applyPluginEvent(ev) })
				needsRender = true
			}
		case result := <-a.commands:
			a.withModel(func() { a.applyCommandResult(result) })
			needsRender = true
		case <-ticker.C:
			if anim {
				a.spinFrame++
				needsRender = true
			}
		case <-a.pendingPromptCh:
			// "运行中提交 → 先停止再发送"等待超时：会话在 cancelHandoffWait
			// 内没有停稳，放弃发送，输入框内容保持原样。
			a.withModel(a.dropPendingPrompt)
			needsRender = true
		case <-a.pendingRewindCh:
			// "/rewind 先停止再打开选择器"等待超时：会话在 cancelHandoffWait
			// 内没有停稳，放弃本次 /rewind。
			a.withModel(a.dropPendingRewind)
			needsRender = true
		}
		// drain 积压后端事件，合并到一帧。
		quitting := false
		a.withModel(func() {
			if a.drain(eventsCh) {
				needsRender = true
			}
			// 清理已过期的底部提示（错误/临时信息）：3 秒后自动消失，不再一直残留。
			if a.model.ExpireError(time.Now()) {
				needsRender = true
			}
			// 会话停稳后发送"运行中提交"挂起的 prompt（先停止再发送）。
			a.flushPendingPrompt()
			// 会话停稳后打开 /rewind 挂起的对话选择器（先停止再打开）。
			a.flushPendingRewind()
			// rewind 结果到达：正文已裁剪，回填输入框或提示失败。
			a.applyRewindOutcome()
			// render 会同步部分模型字段（如 Scroll/FollowBottom，见 view/message_list.go），
			// 必须在锁内执行，避免与测试的 snapshot 并发读产生 data race。
			if needsRender {
				a.frameDirty = true
			}
			if a.frameDirty {
				// render 返回 false 表示上一帧还在写：保留 dirty，稍后重画。
				a.frameDirty = !a.render()
			}
			quitting = a.model.Quitting
		})

		if quitting {
			break
		}
	}
	return nil
}

// handleTermEvent 处理终端事件。
func (a *App) handleTermEvent(ev term.Event) {
	switch ev.Kind {
	case term.EventKey:
		a.dispatchKey(ev.Key)
	case term.EventMouse:
		a.dispatchMouse(ev.Mouse)
	case term.EventResize:
		a.resize(ev.W, ev.H)
	case term.EventQuit:
		a.model.Quitting = true
	}
}

// applyEvent 应用一个后端事件。重连事件除更新模型提示外，还要在成功时把当前
// 会话重新绑定到新连接（见 acp.SessionReattacher）。调用方必须已持有 modelMu。
func (a *App) applyEvent(ev acp.Event) {
	a.model.ApplyEvent(ev)
	if se, ok := ev.(*acp.StateChangeEvent); ok {
		// /background on|off 是服务端命令：执行时状态先切到 running、命令返回后
		// 回到 idle，但后台模式本身没有推送。借状态切换补一次查询，工作指示器
		// 才能在下一次运行时用对颜色（也覆盖其它客户端修改的模式）。
		if a.model.HasActive() && se.SessionID == a.model.Active.ID {
			a.refreshBackgroundMode()
		}
	}
	if re, ok := ev.(*acp.ReconnectEvent); ok {
		a.applyReconnectEvent(re)
	}
}

// applyReconnectEvent 处理自动重连的结果：连接恢复后重新绑定活动会话，让服务端
// 把状态/消息队列/终端快照与断线期间错过的消息补发到当前视图；在主页时顺带刷新
// 会话列表。调用方必须已持有 modelMu。
func (a *App) applyReconnectEvent(ev *acp.ReconnectEvent) {
	if ev == nil || ev.Phase != acp.ReconnectSucceeded {
		return
	}
	// 重连时重新握手可能带回新的能力声明（例如服务端升级），同步给模型，
	// 让 /server、/queue 等按能力门控的命令保持正确。
	a.model.SetAgentInfo(a.backend.AgentInfo(), a.backend.AgentCapabilities())
	// 服务端重启后通知 revision 会从 1 重新计数，先丢弃旧快照再拉取，
	// 否则旧 revision 会把新快照当过期丢掉、旧通知一直挂在主页。
	a.model.ClearNotifications()
	a.refreshNotifications()
	a.reattachSession()
	if a.model.View == model.ViewHome {
		a.refreshSessionsLocked()
	}
}

// reattachSession 把当前会话重新绑定到重连后的 transport。会话句柄保持不变，
// 历史分页游标也不受影响；重放的消息经既有事件通道 upsert。调用方已持有 modelMu。
func (a *App) reattachSession() {
	s := a.sess
	if s == nil {
		return
	}
	// 只重新绑定界面真正显示着的会话：主页时是预创建会话（服务端不支持
	// session.delete 时 a.sess 可能残留上一个会话的句柄，不能为它重建绑定，
	// 否则服务端会重放一个看不见的会话）；会话视图时必须是当前活动会话。
	if a.model.View == model.ViewHome {
		if a.model.PreSession == nil || a.model.PreSession.ID != s.ID() {
			return
		}
	} else if a.model.Active == nil || a.model.Active.ID != s.ID() {
		return
	}
	reattacher, ok := s.(acp.SessionReattacher)
	if !ok {
		return
	}
	a.startCommand(commandResult{kind: commandSessionAction, sessionID: s.ID()}, func(ctx context.Context) (acp.Session, error) {
		return nil, reattacher.Reattach(ctx)
	})
}

func (a *App) applyCommandResult(result commandResult) {
	if result.kind == commandConfigGet {
		if result.cfgSeq != a.cfgGetSeq {
			// 过时结果：较早发出的 get 晚回，丢弃以免覆盖最新配置
			// （例如新增写回后触发的重载被打开时的首次 get 晚回覆盖）。
			return
		}
		if result.err != nil {
			a.model.ShowError(i18n.T("获取服务端配置失败: %s", result.err.Error()))
			a.closeServerEditor()
		} else if a.model.Modal != model.ModalServer {
			// 用户在拉取/重载期间已按 Esc 关闭编辑器：丢弃结果，避免复活编辑器。
			a.serverCfgFocus = nil
		} else {
			// 重建配置树。重建后的 Saving 归零（写回与全量重载完成，解除阻塞），
			// 编辑状态经 SetServerConfig 保留，可继续编辑。
			a.model.SetServerConfig(result.config)
			// 新增项写回后触发的整配置重载：完成后重定向到新项所在页面。
			// 若用户正在编辑（重载重建已保留其编辑状态），不强制覆盖导航，
			// 避免打断紧接的字段编辑（编辑写回会丢失）。
			if a.serverCfgFocus != nil {
				if ed := a.model.ServerCfg; ed != nil && !ed.IsEditing() {
					ed.Focus(a.serverCfgFocus)
				}
				a.serverCfgFocus = nil
			}
		}
		return
	}
	if result.kind == commandConfigSet {
		if result.err != nil {
			a.model.ShowError(i18n.T("保存配置失败: %s", result.err.Error()))
			// 写回失败：放弃重定向与队列中的后续写回（它们基于同一失败基态，
			// 继续应用只会加剧不一致）。队列清空、busy 复位，并解除 Saving
			// 阻塞（后续不会有重载 get 来解除它，避免界面永久卡在"保存中"）。
			a.serverCfgFocus = nil
			a.cfgWriteQueue = nil
			a.cfgWriteBusy = false
			if ed := a.model.ServerCfg; ed != nil {
				ed.Saving = false
			}
		} else {
			a.model.ShowInfo(i18n.T("配置已保存"))
			// 发送队列中下一个写回；全部完成后才触发新增后的整配置重载，
			// 保证 get 读到最终值（含新增对象与随后的字段编辑）。
			a.nextConfigSet()
		}
		return
	}
	if result.kind == commandConnectFetch {
		// /connect 拉取模型列表结果：成功进入模型选择步骤；失败回到表单页
		// 显示错误（保留已填内容，可修改后重试）。
		if cs := a.model.Connect; cs != nil && cs.Fetching {
			if result.err != nil {
				cs.ConnectFetchError(result.err)
			} else if len(result.models) > 0 {
				cs.ConnectApplyModels(result.models)
			} else {
				cs.ConnectFetchError(errors.New(i18n.T("服务商未返回任何模型")))
			}
		}
		return
	}
	if result.kind == commandConnectSubmit {
		// /connect 写入服务端配置结果：成功进入完成步骤；失败按当前步骤
		// 回填错误（自动路径回模型选择、手动路径留在输入页）。
		if cs := a.model.Connect; cs != nil {
			if result.err != nil {
				if cs.Step == model.ConnectStepManual {
					cs.ManualError = i18n.T("保存模型配置失败: %s", result.err.Error())
				} else {
					cs.FormError = i18n.T("保存模型配置失败: %s", result.err.Error())
				}
			} else {
				cs.ConnectMarkResult(i18n.T("模型已添加并设为默认模型"))
			}
		}
		return
	}
	if result.kind == commandSession && result.page != nil {
		p := *result.page
		if result.opID != a.sessionGeneration {
			return
		}
		if result.err != nil {
			a.sessionLoading = false
			a.model.ShowError(result.err.Error())
			return
		}
		if p.appendPage {
			a.model.Sessions = append(a.model.Sessions, p.page.Sessions...)
		} else {
			a.model.Sessions = p.page.Sessions
			if len(a.model.Sessions) == 0 {
				a.model.HomeSelected = -1
			} else if a.model.HomeSelected < 0 {
				a.model.HomeSelected = 0
			}
		}
		requestedCursor := result.sessionID
		a.sessionNextCursor = p.page.NextCursor
		if p.appendPage && requestedCursor == p.page.NextCursor {
			a.sessionNextCursor = ""
		}
		a.sessionLoading = false
		if p.appendPage {
			a.maybeLoadMoreSessions()
		}
		return
	}
	if result.kind == commandTerminalStop {
		if result.err != nil {
			a.model.ShowError(i18n.T("终端停止失败: %s", result.err.Error()))
			return
		}
		a.model.ShowInfo("终端停止请求已发送")
		// 停止是异步的：立刻补一次历史查询，尽量取到服务端落库的最终内容。
		a.refreshShellHistory()
		return
	}
	if result.kind == commandTerminalHistory {
		if result.err != nil {
			// 能力探测通过后仍失败（旧服务端 / 会话已释放）：只提示，不影响面板。
			a.model.ShowError(i18n.T("获取 shell 历史失败: %s", result.err.Error()))
		}
		return
	}
	if result.kind == commandHistoryPage {
		// 更早的一页消息由服务端经 session/update 推送（与首屏同一路径），
		// 这里只解除加载中状态：下一帧渲染据新增行数补偿滚动偏移，视口停在
		// 用户原本看到的位置（见 SessionState.AdjustScrollForHistoryAnchor）。
		// 期间用户已换会话时不再触碰新会话的状态。
		if result.sessionID == "" || a.sess == nil || a.sess.ID() != result.sessionID {
			return
		}
		a.model.SetHistoryLoading(false)
		if result.err != nil {
			a.model.ShowError(i18n.T("加载更早的历史失败: %s", result.err.Error()))
		}
		return
	}
	if result.kind == commandTerminalStatus {
		// 状态查询只为触发服务端推送最新内容（full 更新）；终端刚好结束等失败
		// 无需打扰用户，面板保留已有内容。
		return
	}
	if result.kind == commandTerminalList {
		// 活动终端列表经 TerminalListEvent 并入模型，这里只需吞掉结果/错误。
		return
	}
	if result.kind == commandTerminalWorkflowStatus {
		// workflow 快照经 WorkflowStatusEvent 应用到模型（图/节点/日志重建）；
		// 终端不是 workflow（run 已过期或类型不符）时失败无需打扰用户。
		return
	}
	if result.kind == commandAtList {
		// @ 文件引用补全：目录条目只对当前会话的当前目录有意义。飞行标记按
		// “会话 + 目录”区分，先清掉再判断会话，避免旧会话的同名目录请求残留
		// 阻塞新会话的加载；旧目录（打字过快、导航到别的目录）的结果由模型
		// 按 dir 忽略。
		delete(a.atInflight, result.sessionID+"\x00"+result.atDir)
		if result.sessionID != "" && (a.sess == nil || a.sess.ID() != result.sessionID) {
			return
		}
		entries := make([]model.AtEntry, 0, len(result.atEntries))
		for _, entry := range result.atEntries {
			entries = append(entries, model.AtEntry{Name: entry.Name, IsDir: entry.Type == "directory"})
		}
		a.model.ApplyAtEntries(result.atDir, entries, result.err)
		// 目录结果刷新后选中项可能变成文件：补一次预览加载（目录第一条会
		// 被自动选中，等用户按 ↓ 才看到预览的话右侧分栏会一直空着）。
		a.refreshAtPreview()
		return
	}
	if result.kind == commandAtPreview {
		// 预览只对当前选中的文件有意义：飞行标记按“会话 + 预览 + 路径”清掉，
		// 旧会话或旧文件的结果由模型按当前选中项忽略（见 ApplyAtPreview）。
		delete(a.atInflight, result.sessionID+"\x00preview\x00"+result.atPreviewPath)
		if result.sessionID != "" && (a.sess == nil || a.sess.ID() != result.sessionID) {
			return
		}
		a.model.ApplyAtPreview(result.atPreviewPath, result.atPreview, result.err)
		return
	}
	if result.kind == commandDirList {
		a.applyDirListResult(result)
		return
	}
	if result.kind == commandDirJump {
		if result.dirDirect {
			// /cd <path>：经 fs/read 确认是目录后直接切换工作区。
			if result.err != nil {
				a.model.ShowError(i18n.T("无法切换到该目录: %s", result.err.Error()))
				return
			}
			if a.model.View != model.ViewHome {
				a.model.ShowError(i18n.T("会话中不能切换工作目录，请先返回主页"))
				return
			}
			config.RecordDirHistory(a.dirHistoryKey, result.dirPath)
			a.applyWorkspace(result.dirPath)
			return
		}
		a.applyDirJumpResult(result)
		return
	}
	if result.kind == commandDirMkdir {
		a.applyDirMkdirResult(result)
		return
	}
	if result.kind == commandNotificationList {
		a.applyNotificationResult(result)
		return
	}
	if result.kind == commandMsgQueueList {
		// 全量快照只在仍是同一会话时应用；revision 由模型判新旧，丢弃乱序晚回
		// 的旧快照。会话已切换时旧队列内容不应污染当前面板。
		if a.sess == nil || a.sess.ID() != result.sessionID {
			return
		}
		if result.err != nil {
			a.model.ShowError(i18n.T("获取排队消息失败: %s", result.err.Error()))
			return
		}
		if result.queue != nil && a.model.HasActive() {
			a.model.Active.ApplyMsgQueue(result.queue.Revision, result.queue.Items)
		}
		return
	}
	if result.kind == commandMsgQueueCancel || result.kind == commandMsgQueueUpdate || result.kind == commandMsgQueueClear {
		if result.sessionID != "" && (a.sess == nil || a.sess.ID() != result.sessionID) {
			return
		}
		if result.err != nil {
			a.model.ShowError(i18n.T("消息队列操作失败: %s", result.err.Error()))
			// 取消项在本地已被移出排队框；服务端失败时重新拉取快照恢复。
			if result.kind == commandMsgQueueCancel {
				a.refreshMsgQueue()
			}
			return
		}
		switch result.kind {
		case commandMsgQueueCancel:
			a.model.ShowInfo(i18n.T("已取消排队消息"))
		case commandMsgQueueUpdate:
			a.model.ShowInfo(i18n.T("排队消息已更新"))
		default:
			a.model.ShowInfo(i18n.T("已清空排队消息"))
		}
		return
	}
	if result.kind == commandCronList {
		// 任务列表归属当前会话：会话已切换时旧结果不应污染新面板。
		if a.sess == nil || a.sess.ID() != result.sessionID {
			return
		}
		if result.err != nil {
			a.model.ShowError(i18n.T("获取定时任务失败: %s", result.err.Error()))
			return
		}
		a.model.ApplyCrons(result.crons)
		return
	}
	if result.kind == commandBackgroundGet {
		// 后台运行模式只影响状态栏指示器颜色：会话已切换或查询失败时保持现状。
		a.applyBackgroundResult(result)
		return
	}
	if result.kind == commandCronDelete {
		if result.sessionID != "" && (a.sess == nil || a.sess.ID() != result.sessionID) {
			return
		}
		if result.err != nil {
			a.model.ShowError(i18n.T("删除定时任务失败: %s", result.err.Error()))
			// 本地已先移出该任务；失败时重新拉取列表恢复。
			a.refreshCron()
			return
		}
		// 列表查询可能在删除前发出、删除后才返回：按 id 再移除一次，避免
		// 已被删除的任务短暂回到面板。
		a.model.RemoveCron(result.cronID)
		a.model.ShowInfo(i18n.T("已删除定时任务"))
		// 删除后重新查询，以服务端（含调度器重载）的结果为准。
		a.refreshCron()
		return
	}
	if result.kind == commandGoalSet {
		// goal 写入只改会话元数据；服务端随后会推送快照。会话已切换时丢弃结果。
		if result.sessionID != "" && (a.sess == nil || a.sess.ID() != result.sessionID) {
			return
		}
		if result.err != nil {
			a.model.ShowError(i18n.T("设置会话目标失败: %s", result.err.Error()))
			return
		}
		a.model.ShowInfo(i18n.T("已更新会话目标"))
		return
	}
	if result.kind == commandSessionDelete {
		if result.err != nil {
			a.model.ShowError(i18n.T("删除会话失败: %s", result.err.Error()))
			a.discardPre = false
			return
		}
		cleanup := a.discardPre
		a.discardPre = false
		a.model.DropPendingEvents(result.sessionID)
		a.model.RemoveSession(result.sessionID)
		// discardPreSession 的删除是进入真实会话/切换工作区时的内部清理，
		// 不是用户主动删除：不提示"会话已删除"（否则会盖掉"已切换工作目录"
		// 等真正给用户看的提示），也不重建预创建会话。
		if cleanup {
			return
		}
		a.model.ShowInfo(i18n.T("会话已删除"))
		// 删除的是当前活动会话时 RemoveSession 已回主页；回到主页需重建预创建
		// 会话，使 /effort 与 /model 在命令面板继续可用。
		if a.model.View == model.ViewHome {
			a.ensurePreSessionLocked()
		}
		return
	}
	if result.kind == commandSession && result.opID != a.sessionOpID {
		return // 较晚返回的 create/resume 不能覆盖最后一次用户选择。
	}
	if result.kind == commandSessionAction && result.sessionID != "" && (a.sess == nil || a.sess.ID() != result.sessionID) {
		return // 已切换会话后的旧操作错误不污染当前 UI。
	}
	if result.err != nil {
		if result.kind == commandSession && a.model.PendingInitialPrompt != "" {
			a.model.Input.Lines = widget.SplitLines(a.model.PendingInitialPrompt)
			a.model.Input.CY = len(a.model.Input.Lines) - 1
			a.model.Input.CX = len(a.model.Input.Lines[a.model.Input.CY])
			a.model.PendingInitialPrompt = ""
		}
		a.model.ApplyEvent(&acp.BackendErrorEvent{Err: result.err})
		return
	}
	if result.kind == commandSessionAction && result.sessionID != "" {
		// 重连重绑完成：后台运行模式可能已在服务端变化（/background），补查一次。
		a.refreshBackgroundMode()
	}
	if result.session != nil {
		a.sess = result.session
		a.model.ClearSelection()
		a.model.ApplyEvent(&acp.NewSessionEvent{Session: result.session})
		// 进入会话即同步一次 shells 状态（活动终端 + 已结束终端）：面板据此
		// 在没有活跃 shell 时也能打开，直接看到上一次运行留下的终端内容。
		a.refreshShellOnEntry()
		// 后台运行模式没有推送：进入会话（新建/恢复）时查询一次，
		// 状态栏工作指示器据此决定用默认蓝色还是橙色。
		a.refreshBackgroundMode()
		if result.opID == a.firstSessionOpID {
			// 新手引导后的第一个新会话：应用引导里选的 effort。
			a.firstSessionOpID = 0
			a.applyFirstSessionEffort(result.session)
		}
		if prompt := a.model.PendingInitialPrompt; prompt != "" {
			a.model.PendingInitialPrompt = ""
			// 不本地回显：agent 会反射 user_message，避免重复显示。经插件
			// prompt hooks（可改写/拦截）后发送。
			a.sendPrompt(result.session, prompt)
		}
	}
}

func (a *App) startCommand(result commandResult, fn func(context.Context) (acp.Session, error)) {
	if a.runCtx == nil {
		return
	}
	ctx := a.runCtx
	a.commandWG.Go(func() {
		session, err := fn(ctx)
		result.session = session
		result.err = err
		select {
		case a.commands <- result:
		case <-ctx.Done():
		}
	})
}

// startCommandResult 与 startCommand 相同，但允许后台函数直接填充结果字段
// （如目录条目列表），适用于一次请求返回多个数据字段的场景。
func (a *App) startCommandResult(result commandResult, fn func(context.Context, *commandResult) error) {
	if a.runCtx == nil {
		return
	}
	ctx := a.runCtx
	a.commandWG.Go(func() {
		result.err = fn(ctx, &result)
		select {
		case a.commands <- result:
		case <-ctx.Done():
		}
	})
}

// drain 非阻塞清空事件通道。
func (a *App) drain(eventsCh <-chan acp.Event) bool {
	changed := false
	for {
		select {
		case ev, ok := <-eventsCh:
			if !ok {
				return changed
			}
			a.applyEvent(ev)
			a.plugins.NotifyUpdate(ev)
			changed = true
		default:
			return changed
		}
	}
}

// resize 处理终端尺寸变化。
func (a *App) resize(w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	a.resetBuffers(w, h)
	// resize 后 front 是 sentinel，render 会从左上角开始重写整屏，
	// 同时清掉旧尺寸下所有不可达行列的残留。
	a.frameDirty = !a.render()
}

// resetBuffers 重新分配前后帧。首帧用"空哨兵"作为旧帧，
// 使 diff 时整屏（含全屏空格）都被视为变化而全量输出——实现"启动/resize 后先全屏填充一遍空格"。
func (a *App) resetBuffers(w, h int) {
	a.front = renderer.NewBuffer(w, h)
	a.back = renderer.NewBuffer(w, h)
	// 哨兵：R=0 的无效 cell，与任何真实内容都不相等 → 强制整屏输出
	sentinel := renderer.Cell{R: 0, Style: renderer.DefaultStyle(), Width: 0}
	for i := range a.front.Cells {
		a.front.Cells[i] = sentinel
	}
	a.initialRender = false
}

// render 绘制一帧并输出差异。返回 false 表示终端还在写上一帧，本帧被跳过
// （front 未交换、也没有提交）：调用方保留 dirty 状态，等写入器空闲后重画。
func (a *App) render() bool {
	if a.frames != nil && !a.frames.Ready() {
		return false
	}
	w, h := a.front.W, a.front.H
	a.back.Clear()
	canvas := renderer.NewCanvas(a.back)
	a.view.SpinFrame = a.spinFrame
	a.view.Draw(canvas, renderer.NewRect(0, 0, w, h), a.model)
	a.applySelection(a.back)
	a.applyShellSelection(a.back)

	// 统一 diff：首帧时 front 是哨兵，等价于"从全空屏幕"开始 → 整屏输出；
	// 之后 front 是上一帧，增量输出。
	aw := renderer.NewAnsiWriter(a.mode)
	// Windows conhost 覆盖宽字符时可能只擦掉半个字，滚动后会残留中文：
	// 写含宽字符的 run 前先铺一遍空格再写正文（Windows Terminal 上同样安全）。
	aw.SetWideClear(runtime.GOOS == "windows")
	renderer.Diff(a.front, a.back, aw)
	if aw.Len() > 0 {
		// 每帧结束把硬件光标移到输入框的文本光标处：终端会停在最后一次
		// 写入的单元格，某些终端（尤其 conhost）会因此滚动或让光标随输出
		// 漂移；同时 IME 候选框需要跟随输入位置。输入框不可见（弹窗、
		// 首页列表聚焦、shell 面板）时退回左上角固定位置。
		if a.view.InputCursorVisible {
			aw.MoveTo(a.view.InputCursorY, a.view.InputCursorX)
		} else {
			aw.HomeCursor()
		}
		if a.frames != nil {
			if !a.frames.TryFrame(aw.Bytes()) {
				return false
			}
		} else {
			// 无异步写出器（dump 模式/测试）：同步写。
			_ = a.term.Write(aw.Bytes())
		}
	}
	a.initialRender = true
	a.front, a.back = a.back, a.front
	return true
}

// applySelection 给行选择区域叠加反显样式，实现"所见即所得"的高亮。
// 选区只作用于正文区域（BodyRect），计划/输入框/状态栏不高亮；
// 选区 Y 存的是内容行号，这里按当前滚动偏移换算成屏幕行再裁剪，
// 因此滚动时高亮随内容一起移动；宽字符整字反显，不会只反半格导致花屏。
func (a *App) applySelection(buf *renderer.Buffer) {
	sel := a.model.Selection
	if sel == nil {
		return
	}
	rect := a.view.BodyRect
	if rect.H <= 0 {
		return
	}
	// 内容行号 → 屏幕行（滚动偏移取自本帧渲染后的实际值）。
	y1, y2 := min(sel.AnchorY, sel.CurY), max(sel.AnchorY, sel.CurY)
	y1 = y1 - a.view.BodyScroll + rect.Y
	y2 = y2 - a.view.BodyScroll + rect.Y
	if y1 < 0 {
		y1 = 0
	}
	if y2 >= buf.H {
		y2 = buf.H - 1
	}
	if y2 < rect.Y || y1 >= rect.Y+rect.H {
		return
	}
	if y1 < rect.Y {
		y1 = rect.Y
	}
	if y2 >= rect.Y+rect.H {
		y2 = rect.Y + rect.H - 1
	}
	for y := y1; y <= y2; y++ {
		lo, hi := lineSelectionBounds(buf, sel, y-rect.Y+a.view.BodyScroll, y)
		if lo > hi {
			continue
		}
		for x := lo; x <= hi; x++ {
			if i := buf.Index(x, y); i >= 0 {
				buf.Cells[i].Style = buf.Cells[i].Style.WithReverse(true)
			}
		}
	}
}

// applyShellSelection highlights the VT preview selection independently from message selection.
func (a *App) applyShellSelection(buf *renderer.Buffer) {
	sel := a.model.ShellSelection
	if sel == nil {
		return
	}
	r := a.view.ShellPreviewRect
	y1, y2 := sel.AnchorY, sel.CurY
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	for y := y1; y <= y2; y++ {
		lo, hi := 0, buf.W-1
		if y == sel.AnchorY && y == sel.CurY {
			lo, hi = sel.AnchorX, sel.CurX
			if lo > hi {
				lo, hi = hi, lo
			}
		}
		if y == y1 && y1 != y2 {
			lo = sel.AnchorX
			if sel.AnchorY > sel.CurY {
				lo = 0
			}
		}
		if y == y2 && y1 != y2 {
			hi = sel.CurX
			if sel.AnchorY > sel.CurY {
				hi = buf.W - 1
			}
		}
		if lo < r.X {
			lo = r.X
		}
		if hi >= r.X+r.W {
			hi = r.X + r.W - 1
		}
		// 宽字符整字反显：与正文选择一致，只反半格会让 diff 的 run 从续列开始，
		// 光标推进丢失、后续字符左移一格（滚动时行尾残留旧字符）。
		lo, hi = wideCharBounds(buf, y, lo, hi)
		if hi < 0 || lo > hi {
			continue
		}
		for x := lo; x <= hi; x++ {
			if i := buf.Index(x, y); i >= 0 {
				buf.Cells[i].Style = buf.Cells[i].Style.WithReverse(true)
			}
		}
	}
}

// hasAnimation 报告当前是否需要持续重绘（spinner 动画）。
// 必须取模型读锁：主循环之外（测试注入事件、插件回调）也可能在持写锁的情况下
// 修改模型状态，未加锁读取会被 -race 判定为 data race。
func (a *App) hasAnimation() bool {
	anim := false
	a.withModelRead(func() {
		m := a.model
		if !m.HasActive() {
			return
		}
		s := m.Active
		if s.Running() {
			anim = true
			return
		}
		for _, tc := range s.ToolCalls {
			if tc.Running() {
				anim = true
				return
			}
		}
	})
	return anim
}

// refreshSessions 从头拉取会话列表；调用方通常在事件循环中持有 modelMu。
func (a *App) refreshSessions() {
	a.withModel(a.refreshSessionsLocked)
}

// refreshSessionsLocked starts a first-page request while modelMu is held.
func (a *App) refreshSessionsLocked() {
	a.sessionGeneration++
	generation := a.sessionGeneration
	a.sessionNextCursor = ""
	a.sessionLoading = true
	a.startSessionPage(generation, "", false)
}

func (a *App) startSessionPage(generation uint64, cursor string, appendPage bool) {
	a.commandWG.Go(func() {
		page, err := a.backend.ListSessionsPage(a.runCtx, cursor)
		select {
		case a.commands <- commandResult{kind: commandSession, opID: generation, sessionID: cursor, page: &sessionPageResult{page: page, appendPage: appendPage}, err: err}:
		case <-a.runCtx.Done():
		}
	})
}

// loadMoreSessions fetches the next page when selection nears the list bottom.
func (a *App) loadMoreSessions() {
	if a.sessionLoading || a.sessionNextCursor == "" {
		return
	}
	cursor := a.sessionNextCursor
	generation := a.sessionGeneration
	a.sessionLoading = true
	a.startSessionPage(generation, cursor, true)
}

func (a *App) maybeLoadMoreSessions() {
	if len(a.model.Sessions) > 0 && a.model.HomeSelected >= len(a.model.Sessions)-5 {
		a.loadMoreSessions()
	}
}

// RunDump 在无 TTY 模式下渲染 frames 帧 ANSI 输出（冒烟测试）。
// 自动创建会话并发送 prompt，由 backend 驱动事件流。
func (a *App) RunDump(prompt string, frames int) error {
	_ = a.term.EnterRaw() // dump 终端为空操作
	defer a.term.ExitRaw()
	defer a.backend.Close()

	ctx, cancel := context.WithCancel(context.Background())
	var promptDone chan struct{}
	defer func() {
		cancel()
		if promptDone != nil {
			<-promptDone
		}
	}()
	if err := a.backend.Initialize(ctx); err != nil {
		return err
	}
	a.refreshSessions()

	s, err := a.backend.NewSession(ctx, a.sessionCWD())
	if err != nil {
		return err
	}
	a.sess = s
	a.model.ApplyEvent(&acp.NewSessionEvent{Session: s})
	promptDone = make(chan struct{})
	go func() {
		defer close(promptDone)
		_ = s.SendPrompt(ctx, []acp.ContentBlock{acp.TextBlock(prompt)})
	}()

	w, h := a.term.Size()
	a.resetBuffers(w, h)

	eventsCh := a.backend.Events()
	for i := range frames {
		// drain 全部积压事件
		a.drain(eventsCh)
		a.spinFrame = i
		a.render()
		time.Sleep(40 * time.Millisecond)
	}
	// 恢复终端（输出结束序列）
	a.term.ExitRaw()
	return nil
}
