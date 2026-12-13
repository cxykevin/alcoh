package model

import (
	"encoding/json"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cxykevin/alcoh/internal/acp"
	"github.com/cxykevin/alcoh/internal/config"
	"github.com/cxykevin/alcoh/internal/i18n"
	"github.com/cxykevin/alcoh/internal/widget"
)

// ErrorTimeout 是底部提示（错误/临时信息）自动消失的时长。
const ErrorTimeout = 3 * time.Second

// ViewMode 是顶层视图模式。
type ViewMode int

const (
	// ViewHome 首页：会话列表 + 欢迎提示。
	ViewHome ViewMode = iota
	// ViewSession 会话视图：消息列表 + 输入框 + 状态行。
	ViewSession
)

// ModalKind 是模态层类型。
type ModalKind int

const (
	// NoModal 无模态。
	NoModal ModalKind = iota
	// ModalPermission 权限请求弹窗。
	ModalPermission
	// ModalElicitation elicitation 请求弹窗。
	ModalElicitation
	// ModalHelp 帮助弹窗。
	ModalHelp
	// ModalExitConfirm 退出确认弹窗。
	ModalExitConfirm
	// ModalSettings 本地客户端设置。
	ModalSettings
	// ModalServer 服务端信息与操作弹窗（仅 alkaid0 扩展能力可用时展示）。
	ModalServer
	// ModalEffort 推理强度（thought_level）水平滑条弹窗。
	ModalEffort
	// ModalModel 模型选择菜单弹窗。
	ModalModel
	// ModalOnboarding 全屏新手引导（首次启动且服务端未配置任何模型时展示）。
	ModalOnboarding
	// ModalConnect /connect 向导：选择服务商 → 填 key → 拉取模型列表 → 写入配置。
	ModalConnect
	// ModalPlugins /plugins 本地配置编辑器（复用 /server 的配置树面板），
	// 用于管理 config.json 的插件列表等本地配置。
	ModalPlugins
	// ModalRewind /rewind 对话选择器：选一条历史用户消息撤回到它（alkaid0 v0.6
	// 的 rewind 协议），并把该消息原文回填输入框。
	ModalRewind
	// ModalMsgQueue /queue 会话消息队列面板：查看、取消、清空与编辑排队项
	// （alkaid0 v0.6 + msgqueue 能力）。
	ModalMsgQueue
	// ModalCron /cron 会话定时任务面板：查看与删除 cron 工具创建的任务
	// （alk.cxykevin.top/cron 能力）。
	ModalCron
	// ModalGoal /goal 会话目标看板：查看服务端推送的 goal，并编辑/清除。
	// 属于 alkaid0 v0.6 协议，服务端声明 v0.6 即可用。
	ModalGoal
	// ModalTasks /tasks AI 任务列表面板：滚动查看 alkaid0 task 工具维护的完整
	// 任务列表（服务端经 plan_update 全量推送，见 model/tasks.go）。
	ModalTasks
	// ModalDirPicker /cd 目录选择器：左栏是当前目录的上一级（根目录时是
	// 常用目录），右栏是当前目录；全程经 ACP fs/read 浏览服务端文件系统。
	ModalDirPicker
)

// Focus 表示会话视图的焦点区域。
type Focus int

const (
	// FocusInput 焦点在输入框。
	FocusInput Focus = iota
	// FocusMessage 焦点在消息内容区。
	FocusMessage
)

// AppModel 是 TUI 的顶层状态。纯状态机：只通过 ApplyEvent 与领域方法改变。
type AppModel struct {
	View   ViewMode
	Active *SessionState
	// PreSession 是进入主页时预创建的会话（未激活）。它不进入会话视图，只承载
	// agent 在 session/new 后广播的 config（thought_level / model），使 /effort 与
	// /model 在主页命令面板可用。用户恢复旧会话、新建会话或程序退出时，由 app
	// 层删除这个空会话（见 app.ensurePreSession / app.discardPreSession）。
	PreSession *SessionState
	Sessions   []*acp.SessionInfo

	// Notifications 是服务端进程级通知的快照（alk.cxykevin.top/notification），
	// 与会话无关，只在主页展示。NotificationRevision 用于丢弃乱序/过期快照。
	Notifications        []acp.Notification
	NotificationRevision uint64

	HomeSelected int // 首页会话列表选中索引（-1 表示未选中）
	// HomeListFocused 表示首页会话列表是否处于聚焦状态。默认不聚焦；在输入框
	// 按左键时置为 true（列表全屏显示并聚焦）。宽度不足时列表隐藏。
	HomeListFocused bool
	Focus           Focus
	ShellPanel      bool
	ShellFullscreen bool
	// ShellPreviewRows 是 shells 面板预览视口高度（视图绘制时写入，用于翻页）。
	ShellPreviewRows int
	ShellSelected    int
	// workflow 预览分栏的可见尺寸（视图绘制时写入）：画布平移按"半屏"步长、节点
	// 日志翻页按"一屏"步长，按键处理需要知道分栏有多大。对非 workflow 终端无意义。
	ShellWorkflowCols    int // 图分栏内宽（列）
	ShellWorkflowRows    int // 图分栏内高（行）
	ShellWorkflowLogRows int // 图下方栏的内高（行）：两个页签共用，PgUp/PgDn 的翻页步长

	Modal           ModalKind
	Permission      *acp.PermissionRequest
	PermSelected    int
	PermissionQueue []acp.PermissionRequest

	Elicitation         *ElicitationState
	ElicitationQueue    []acp.ElicitationCreateParams
	ElicitationRPCID    acp.RPCID
	ElicitationFormData map[string]string

	Input                *widget.InputBuffer
	PendingInitialPrompt string

	SlashOpen     bool
	SlashSelected int
	LocalCommands []string

	// AtOpen 表示输入框的 @ 文件引用选择框是否展开；AtSelected 是过滤后列表的
	// 选中索引；AtDir/AtPrefix 是 "@dir/prefix" 输入里的目标目录与过滤前缀。
	// AtEntries 是 AtLoadedDir 目录的条目（由 app 经 fs/read 异步加载），
	// AtError 非空时选择框展示错误而不是列表。
	AtOpen      bool
	AtSelected  int
	AtDir       string
	AtPrefix    string
	AtEntries   []AtEntry
	AtLoadedDir string
	AtLoaded    bool
	AtLoading   bool
	AtError     string

	// AtPreview* 是选中文件的预览（只读前 1024 字节，客户端按文件名高亮）。
	// AtPreviewPath 是已加载预览的文件相对路径；选中目录或列表关闭时清空。
	AtPreviewPath    string
	AtPreview        string
	AtPreviewErr     string
	AtPreviewLoading bool

	// PluginCommands 是插件注册的斜杠命令（"/" 规范化后，如 "/hello"），
	// 由 app 在插件握手成功后写入（见 app.pluginHost）。
	PluginCommands []string
	// PluginCommandInfo 是插件命令的说明与参数提示（命令名 → 信息）。
	PluginCommandInfo map[string]SlashCommandInfo
	// PluginStatus 是各插件在状态栏左侧展示的文本（插件名 → 文本）。
	PluginStatus map[string]string

	Settings         config.Values
	SettingsSelected int
	// SettingsEditing 表示设置页的随行服务器参数行处于文本编辑状态；
	// SettingsEditBuf 是正在编辑的文本，提交后写回 Settings.Remote。
	SettingsEditing bool
	SettingsEditBuf string
	// SettingsRemoteExpanded 表示设置页的「随行服务器」分组是否展开：折叠时
	// 只显示分组行，展开后才显示 5 个随行服务器参数子行。
	SettingsRemoteExpanded bool

	// AgentInfo / AgentCaps 记录 initialize 握手得到的服务端标识与能力声明，
	// 由 app 在 Initialize 成功后写入。用于按能力门控 /server 等命令。
	AgentInfo acp.AgentInfo
	AgentCaps acp.AgentCapabilities

	// EffortSelect 是推理强度滑条当前选中的索引（见 effortLevels）。
	EffortSelect int

	// ModelSelect 是模型选择菜单当前选中的候选索引。
	ModelSelect int

	// RewindSelect 是 /rewind 对话选择器当前选中的目标索引。
	RewindSelect int
	// QueueSelect 是 /queue 面板/输入框上方排队框当前选中的排队项索引。
	QueueSelect int
	// CronSelect 是 /cron 面板当前选中的定时任务索引。
	CronSelect int
	// GoalEditing 表示 /goal 面板处于编辑态（输入框接收多行文本）。
	GoalEditing bool
	// GoalInput 是 /goal 编辑态的输入缓冲；打开编辑时创建，退出时丢弃。
	GoalInput *widget.InputBuffer
	// TasksScroll 是 /tasks 面板列表顶部的任务索引；TasksRows 是列表一次可见的
	// 任务行数（视图绘制时写入，用于 PgUp/PgDn 翻页）。
	TasksScroll int
	TasksRows   int
	// DirPicker 是 /cd 目录选择器状态；nil 表示未打开。
	DirPicker *DirPickerState
	// ignoredSessions 记录为临时操作（如 /cd 新建文件夹时的临时会话）建立的
	// 会话 ID：这些会话的事件直接丢弃，不进入 pendingSessionEvents。
	ignoredSessions map[string]bool
	// QueueFocused 表示输入框上方的排队框是否获得焦点：存在排队项时按 ↑ 进入，
	// 此时 ↑↓ 在队列内移动、Tab/空格/i 编辑、Backspace/Delete 删除。
	QueueFocused bool
	// rewindOutcome 保存最近一次 rewind 的结果，由 app 在事件循环里消费
	// （成功则裁剪正文并回填输入框，失败则提示），消费后清空。
	rewindOutcome *RewindOutcome

	// ServerCfg 是服务端配置树编辑器状态（/server 弹窗）。nil 表示配置
	// 尚未从 config/get 加载。
	ServerCfg *ConfigEditor

	// PluginsCfg 是本地配置树编辑器状态（/plugins 弹窗，复用 ConfigEditor）。
	// 由 app 打开时从 config.json 构建；编辑即保存回本地配置。
	PluginsCfg *ConfigEditor

	// Onboarding 是全屏新手引导状态（见 onboarding.go）。nil 表示不在引导中。
	Onboarding *OnboardingState

	// Connect 是 /connect 向导状态（见 connect.go）。nil 表示不在向导中。
	Connect *ConnectState

	Selection      *Selection
	ShellSelection *Selection

	// pendingSessionEvents 缓存会话未激活时到达的初始事件。agent（如 alkaid0）在
	// session/new 响应返回前就会广播 available_commands_update / config_option_update
	// 等元数据；此刻会话尚未激活，直接应用会被丢弃。缓存后待会话激活时重放。
	pendingSessionEvents map[string][]acp.Event

	Error string
	// ErrorExpires 是底部提示自动消失的时刻；零值表示无过期时间。
	ErrorExpires time.Time
	// ErrorInfo 表示底部提示是信息性提示（非错误），渲染时用亮蓝色而非错误红。
	ErrorInfo bool
	// Reconnecting 表示 transport 断开后正在自动重连：状态栏与主页持续显示
	// 重连提示，连接恢复后清除。
	Reconnecting bool
	Quitting     bool
}

// Selection 描述一次鼠标选择。X 为屏幕列（0-based），Y 为纵坐标：
// 正文选区（AppModel.Selection）用内容行号
// （contentY = 屏幕行 - 正文区首行 + 正文滚动偏移，见 view.BodyScroll），
// 因此滚动时高亮随内容一起移动；终端预览选区（ShellSelection）仍用屏幕行号。
// Anchor 为按下点，Cursor 为拖动终点；渲染时按行选择语义叠加反显
// （首行从 Anchor/Cur 到行尾、末行到 Anchor/Cur、中间整行，宽字符不切半），
// Ctrl+C 时按同一行选择从已渲染帧提取文本并复制。
type Selection struct {
	AnchorX, AnchorY int
	CurX, CurY       int
}

// ElicitationState 保存当前 elicitation 请求的状态。
type ElicitationState struct {
	Request      acp.ElicitationCreateParams
	Schema       map[string]any // 解析后的 JSON Schema
	FieldOrder   []string       // 字段顺序
	FieldIndex   int            // 当前选中的字段索引
	ErrorMessage string         // 验证错误消息
}

// ClearSelection 清除当前选择。
func (m *AppModel) ClearSelection() { m.Selection = nil }

// New 创建初始 AppModel（首页视图）。
func New() *AppModel {
	return &AppModel{
		Modal:                NoModal,
		HomeSelected:         -1,
		HomeListFocused:      false,
		Input:                widget.NewInputBuffer(),
		LocalCommands:        []string{"/alcoh_help", "/cd", "/clear", "/settings", "/plugins"},
		Settings:             config.Defaults(),
		pendingSessionEvents: map[string][]acp.Event{},
		ignoredSessions:      map[string]bool{},
	}
}

// SetPluginCommands 设置插件注册的斜杠命令列表（握手成功后调用）。
func (m *AppModel) SetPluginCommands(commands []string) {
	m.PluginCommands = append([]string(nil), commands...)
}

// SetPluginCommandInfo 设置插件命令的说明与参数提示。
func (m *AppModel) SetPluginCommandInfo(info map[string]SlashCommandInfo) {
	m.PluginCommandInfo = make(map[string]SlashCommandInfo, len(info))
	maps.Copy(m.PluginCommandInfo, info)
}

// SetPluginStatus 设置插件在状态栏左侧的文本；text 为空时清除。
func (m *AppModel) SetPluginStatus(name, text string) {
	if m.PluginStatus == nil {
		m.PluginStatus = make(map[string]string)
	}
	if text == "" {
		delete(m.PluginStatus, name)
		return
	}
	m.PluginStatus[name] = text
}

// PluginStatusLines 返回状态栏展示用的"插件名: 文本"列表（按插件名排序，
// 保证跨帧稳定）。
func (m *AppModel) PluginStatusLines() []string {
	if len(m.PluginStatus) == 0 {
		return nil
	}
	names := make([]string, 0, len(m.PluginStatus))
	for name := range m.PluginStatus {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, name+": "+m.PluginStatus[name])
	}
	return out
}

// SlashCommandInfo 是可用于补全和展示的命令元数据。
type SlashCommandInfo struct {
	Name        string
	Description string
	ArgsHint    string
}

var localSlashCommandInfo = map[string]SlashCommandInfo{
	"/alcoh_help": {Name: "/alcoh_help", Description: "打开帮助"},
	"/cd":         {Name: "/cd", Description: "切换工作区目录（空参打开目录选择器）", ArgsHint: "[路径]"},
	"/connect":    {Name: "/connect", Description: "连接模型服务商（模板自动填 base_url，填 key 拉取模型列表）"},
	"/effort":     {Name: "/effort", Description: "设置推理强度", ArgsHint: "[unset|low|medium|high|xhigh|max]"},
	"/model":      {Name: "/model", Description: "切换模型"},
	"/clear":      {Name: "/clear", Description: "清除会话，返回会话列表", ArgsHint: "[on]"},
	"/settings":   {Name: "/settings", Description: "打开本地设置"},
	"/server":     {Name: "/server", Description: "服务端信息与操作弹窗"},
	"/plugins":    {Name: "/plugins", Description: "管理本地配置（插件等）"},
	"/rewind":     {Name: "/rewind", Description: "撤回对话到指定消息（alkaid0 v0.6）"},
	"/queue":      {Name: "/queue", Description: "查看与管理排队消息（alkaid0 msgqueue）"},
	"/cron":       {Name: "/cron", Description: "查看与删除定时任务（alkaid0 cron）"},
	"/goal":       {Name: "/goal", Description: "查看与编辑会话目标（alkaid0 goal）", ArgsHint: "[文本|clear]"},
	"/tasks":      {Name: "/tasks", Description: "查看 AI 任务列表（alkaid0 task）"},
	// /background 是客户端覆盖指令：命中后由客户端直接发送服务端命令，
	// 始终不进入消息队列（见 app.backgroundCommand）。
	"/background": {Name: "/background", Description: "设置会话后台运行模式（不进入排队）", ArgsHint: "[on|off]"},
}

// effortLevels 是客户端硬编码的推理强度（ACP v2 thought_level 目录）候选值。
// 值不依赖服务端广播的 options 内容；服务端只负责声明是否支持 thought_level 配置。
var effortLevels = []string{"unset", "low", "medium", "high", "xhigh", "max"}

// EffortLevels 返回客户端硬编码的推理强度候选值副本（供视图渲染滑条）。
func EffortLevels() []string { return append([]string(nil), effortLevels...) }

func (m *AppModel) slashCommandInfos() []SlashCommandInfo {
	commands := m.SlashCommands()
	infos := make([]SlashCommandInfo, 0, len(commands))
	for _, name := range commands {
		if info, ok := localSlashCommandInfo[name]; ok {
			// 本地命令说明按当前语言翻译（渲染时调用，切换语言即时生效）。
			info.Description = i18n.T(info.Description)
			infos = append(infos, info)
			continue
		}
		if info, ok := m.PluginCommandInfo[name]; ok {
			infos = append(infos, info)
			continue
		}
		info := SlashCommandInfo{Name: name}
		if m.Active != nil {
			for _, command := range m.Active.Commands {
				candidate := command.Name
				if candidate != "" && candidate[0] != '/' {
					candidate = "/" + candidate
				}
				if candidate == name {
					info.Description = m.agentCommandDescription(command.Description)
					break
				}
			}
		}
		infos = append(infos, info)
	}
	return infos
}

// agentCommandDescription 返回服务端下发命令描述的展示文本。
//
// 服务端声明 alkaid0 v0.4 私有能力时，其命令描述是 alkaid0 的英文原文，客户端
// 按当前界面语言自行翻译（见 i18n.TServer；英文界面即服务端原文）。其它 ACP
// 服务端的描述是第三方文本、语言未知，原样展示，不做猜测性翻译。
func (m *AppModel) agentCommandDescription(description string) string {
	if description == "" || !m.SupportsAlkaid0() {
		return description
	}
	return i18n.TServer(description)
}

// SlashCompletion 返回当前命令的灰色补全文本和说明。
func (m *AppModel) SlashCompletion() (ghost, description string) {
	if m.Input == nil || m.Input.CY != 0 {
		return "", ""
	}
	line := string(m.Input.Lines[0])
	if len(line) == 0 || line[0] != '/' {
		return "", ""
	}
	end := len(line)
	for i, r := range line {
		if r == ' ' || r == '\t' {
			end = i
			break
		}
	}
	if m.Input.CX > end {
		return "", ""
	}
	token := line[:end]
	matches, _ := m.FilteredSlashCommands()
	infos := m.slashCommandInfos()
	for _, info := range infos {
		if info.Name != m.SlashSelectedCommand() {
			continue
		}
		if strings.HasPrefix(strings.ToLower(info.Name), strings.ToLower(token)) && info.Name != token {
			ghost = info.Name[len(token):]
		}
		if len(matches) == 1 && info.Name == token {
			description = info.Description
		}
		return ghost, description
	}
	return "", ""
}

// 未列入硬编码列表的 agent 命令优先级为 0。
func slashCommandPriority(command string) int {
	switch command {
	case "/alcoh_help", "/cd", "/connect", "/effort", "/clear", "/settings", "/server", "/plugins", "/rewind", "/queue", "/cron", "/goal", "/tasks", "/background":
		return 1
	default:
		return 0
	}
}

// SlashCommands 返回当前会话可用的本地与 agent 命令，按硬编码优先级排序。
func (m *AppModel) SlashCommands() []string {
	out := append([]string(nil), m.LocalCommands...)
	// /connect 仅在服务端声明 alkaid0 扩展能力时可用（模型写入服务端配置）。
	if m.SupportsAlkaid0() && !containsString(out, "/connect") {
		out = append(out, "/connect")
	}
	// /effort 仅在服务端公布 thought_level 配置时可用。
	if m.SupportsEffort() && !containsString(out, "/effort") {
		out = append(out, "/effort")
	}
	// /model 仅在服务端公布 model 配置时可用。
	if m.SupportsModel() && !containsString(out, "/model") {
		out = append(out, "/model")
	}
	// /server 仅在服务端声明 alkaid0 扩展能力时可用。
	if m.SupportsAlkaid0() && !containsString(out, "/server") {
		out = append(out, "/server")
	}
	// /rewind 仅在服务端声明 alkaid0 v0.6 能力（rewind 协议）且有活动会话时可用。
	if m.SupportsRewind() && !containsString(out, "/rewind") {
		out = append(out, "/rewind")
	}
	// /queue 仅在服务端同时声明 alkaid0 v0.6 与 msgqueue 能力且有活动会话时可用。
	if m.QueueAvailable() && !containsString(out, "/queue") {
		out = append(out, "/queue")
	}
	// /cron 仅在服务端声明 cron 能力且有活动会话时可用。
	if m.CronAvailable() && !containsString(out, "/cron") {
		out = append(out, "/cron")
	}
	// /goal 属于 alkaid0 v0.6：服务端声明 v0.6 且有活动会话时可用。
	// 无参数打开看板；带参数时经 goal/set 写入（保留 /goal <文本> 用法）。
	if m.GoalAvailable() && !containsString(out, "/goal") {
		out = append(out, "/goal")
	}
	// /tasks 仅在服务端声明 alkaid0 能力且有活动会话时可用（任务列表由 alkaid0
	// 的 task 工具维护并经 plan_update 推送）。
	if m.TasksAvailable() && !containsString(out, "/tasks") {
		out = append(out, "/tasks")
	}
	// /background 是客户端覆盖指令：优先于服务端下发的同名命令（去重时保留
	// 客户端条目），执行时直接发送服务端命令、始终不进入消息队列。
	if m.BackgroundAvailable() && !containsString(out, "/background") {
		out = append(out, "/background")
	}
	if m.Active != nil {
		for _, command := range m.Active.Commands {
			if command.Name == "" {
				continue
			}
			name := command.Name
			if name[0] != '/' {
				name = "/" + name
			}
			duplicate := slices.Contains(out, name)
			if !duplicate {
				out = append(out, name)
			}
		}
	}
	// 插件命令：与本地/agent 命令去重后追加。
	for _, name := range m.PluginCommands {
		duplicate := slices.Contains(out, name)
		if !duplicate {
			out = append(out, name)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return slashCommandPriority(out[i]) > slashCommandPriority(out[j])
	})
	return out
}

// slashCommandToken 提取输入首行中的命令 token，光标必须落在 token 范围内。
func (m *AppModel) slashCommandToken() (token string, inToken bool) {
	if m.Input == nil || m.Input.CY != 0 || len(m.Input.Lines) == 0 {
		return "", false
	}
	line := string(m.Input.Lines[0])
	if len(line) == 0 || line[0] != '/' {
		return "", false
	}
	end := len(line)
	for i, r := range line {
		if r == ' ' || r == '\t' {
			end = i
			break
		}
	}
	return line[:end], m.Input.CX <= end
}

// FilteredSlashCommands 返回按当前命令 token 过滤的命令及其原始索引。
func (m *AppModel) FilteredSlashCommands() ([]string, []int) {
	token, _ := m.slashCommandToken()
	query := strings.TrimPrefix(token, "/")
	commands := m.SlashCommands()
	filtered := make([]string, 0, len(commands))
	indices := make([]int, 0, len(commands))
	for i, command := range commands {
		if query != "" && !strings.Contains(strings.ToLower(command), strings.ToLower("/"+query)) {
			continue
		}
		filtered = append(filtered, command)
		indices = append(indices, i)
	}
	return filtered, indices
}

func (m *AppModel) UpdateSlashState() {
	token, inToken := m.slashCommandToken()
	m.SlashOpen = token != "" && inToken
	_, indices := m.FilteredSlashCommands()
	if len(indices) == 0 {
		m.SlashSelected = 0
		return
	}
	if slices.Contains(indices, m.SlashSelected) {
		return
	}
	m.SlashSelected = indices[0]
}

func (m *AppModel) SlashMove(delta int) {
	_, indices := m.FilteredSlashCommands()
	if len(indices) == 0 {
		return
	}
	selected := 0
	for i, index := range indices {
		if index == m.SlashSelected {
			selected = i
			break
		}
	}
	m.SlashSelected = indices[(selected+delta+len(indices))%len(indices)]
}

// SlashCommandDescriptions 返回与 SlashCommands 顺序一一对应的描述列表。
func (m *AppModel) SlashCommandDescriptions() []string {
	infos := m.slashCommandInfos()
	out := make([]string, len(infos))
	for i, info := range infos {
		desc := info.Description
		if info.ArgsHint != "" {
			if desc != "" {
				desc = info.ArgsHint + "  " + desc
			} else {
				desc = info.ArgsHint
			}
		}
		out[i] = desc
	}
	return out
}

func (m *AppModel) SlashSelectedCommand() string {
	commands, indices := m.FilteredSlashCommands()
	for i, index := range indices {
		if index == m.SlashSelected {
			return commands[i]
		}
	}
	return ""
}

func (m *AppModel) CloseSlash() { m.SlashOpen = false }

// OpenSettings 打开本地设置页。
func (m *AppModel) OpenSettings() {
	m.CloseSlash()
	m.SettingsSelected = 0
	m.SettingsEditing = false
	m.SettingsEditBuf = ""
	m.SetModal(ModalSettings)
}

// OpenServer 打开服务端配置编辑器弹窗。配置树由 app 在收到 config/get
// 响应后经 SetServerConfig 写入；未写入前 ServerCfg 为 nil（显示加载中）。
func (m *AppModel) OpenServer() {
	m.CloseSlash()
	m.SetModal(ModalServer)
}

// SetServerConfig 用 config/get 的完整配置 JSON 构建配置树。重建后保留此前
// 的导航位置与正在进行的编辑（新增写回后触发的整配置重载不应打断用户编辑，
// 否则紧接的字段编辑写回会丢失）。
func (m *AppModel) SetServerConfig(raw json.RawMessage) {
	old := m.ServerCfg
	m.ServerCfg = NewConfigEditor(raw)
	if old != nil {
		m.ServerCfg.RestoreState(old.CaptureState())
	}
}

// CloseServer 关闭服务端配置编辑器并释放其状态。
func (m *AppModel) CloseServer() {
	m.ServerCfg = nil
	m.SetModal(NoModal)
}

// OpenPlugins 打开本地配置编辑器弹窗（/plugins）。配置树由 app 打开时
// 经 SetPluginsConfig 写入本地 config.json。
func (m *AppModel) OpenPlugins() {
	m.CloseSlash()
	m.SetModal(ModalPlugins)
}

// SetPluginsConfig 用本地配置 JSON 构建配置树（标记为本地配置编辑器：
// 根页可新增 plugins 段、plugins 数组整体替换写回）。重建后保留此前的
// 导航位置与正在进行的编辑。
func (m *AppModel) SetPluginsConfig(raw json.RawMessage) {
	old := m.PluginsCfg
	m.PluginsCfg = NewConfigEditor(raw)
	m.PluginsCfg.isLocalConfig = true
	if old != nil {
		m.PluginsCfg.RestoreState(old.CaptureState())
	}
}

// ClosePlugins 关闭本地配置编辑器并释放其状态。
func (m *AppModel) ClosePlugins() {
	m.PluginsCfg = nil
	m.SetModal(NoModal)
}

// SetAgentInfo 记录 initialize 握手得到的服务端标识与能力声明。由 app 在
// Initialize 成功后调用，供按能力门控 /server 等命令使用。
func (m *AppModel) SetAgentInfo(info acp.AgentInfo, caps acp.AgentCapabilities) {
	m.AgentInfo = info
	m.AgentCaps = caps
	ordering := caps.Has(acp.Alkaid0CapabilityV04)
	if m.Active != nil {
		m.Active.SetAlkaid0V04(ordering)
		m.Active.ShowProtocolDetails = m.Settings.ShowProtocolDetails
	}
	if m.PreSession != nil {
		m.PreSession.SetAlkaid0V04(ordering)
		m.PreSession.ShowProtocolDetails = m.Settings.ShowProtocolDetails
	}
}

// SupportsAlkaid0 报告服务端是否声明 alkaid0 扩展协议能力
// （alk.cxykevin.top/alkaid0/v0.4）；仅当为 true 时 /server 可用。
func (m *AppModel) SupportsAlkaid0() bool {
	return m.AgentCaps.Has(acp.Alkaid0CapabilityV04)
}

// SupportsAlkaid0V05 reports whether the private shell protocol is advertised.
func (m *AppModel) SupportsAlkaid0V05() bool {
	return m.AgentCaps.Has(acp.Alkaid0CapabilityV05)
}

// SupportsAlkaid0V06 报告服务端是否支持已结束终端内容查询（terminal/history）。
func (m *AppModel) SupportsAlkaid0V06() bool {
	return m.AgentCaps.Has(acp.Alkaid0CapabilityV06)
}

// SupportsCron 报告服务端是否支持会话定时任务查询/删除（alk.cxykevin.top/cron）。
func (m *AppModel) SupportsCron() bool {
	return m.AgentCaps.Has(acp.Alkaid0CapabilityCron)
}

// SupportsNotification 报告服务端是否支持进程级通知
// （alk.cxykevin.top/notification）；主页通知横幅据此启用。
func (m *AppModel) SupportsNotification() bool {
	return m.AgentCaps.Has(acp.Alkaid0CapabilityNotification)
}

// SupportsGoal 报告服务端是否支持会话 goal（alkaid0 v0.6 协议）。
// goal 属于 v0.6，不单独依赖 alk.cxykevin.top/goal 能力标记。
func (m *AppModel) SupportsGoal() bool {
	return m.AgentCaps.Has(acp.Alkaid0CapabilityV06)
}

// SupportsSessionDelete 报告服务端是否声明 session/delete 能力；仅当为 true
// 时首页按 d 删除会话可用。
func (m *AppModel) SupportsSessionDelete() bool {
	return m.AgentCaps.SupportsSessionDelete()
}

// settingsBaseRowCount 是设置页无需展开就能看到的客户端开关/选项行数。
const settingsBaseRowCount = 5

// settingsRemoteGroupRow 是「随行服务器」折叠分组行的下标（第 6 行）。
const settingsRemoteGroupRow = settingsBaseRowCount

// settingsRemoteFirstRow 是展开后第一个随行服务器参数行的下标。
const settingsRemoteFirstRow = settingsRemoteGroupRow + 1

// SettingsRowCount 是设置页展开后的总行数：5 行客户端选项 + 1 个折叠分组行
// + 5 行随行服务器参数。
const SettingsRowCount = settingsRemoteFirstRow + 5

// SettingsRow 是设置页的一行：Label 为展示名，Value 为当前值；Group 标记
// 折叠分组的标题行（Enter 展开/折叠，不进入文本编辑）。
type SettingsRow struct {
	Label string
	Value string
	Group bool
}

// SettingsVisibleRows 返回当前可见的设置行数：随行服务器分组折叠时其参数行
// 不显示，上下移动只在 6 行（5 个选项 + 分组行）内循环。
func (m *AppModel) SettingsVisibleRows() int {
	if m.SettingsRemoteExpanded {
		return SettingsRowCount
	}
	return settingsRemoteGroupRow + 1
}

// SettingsRows 返回设置页的可见行，下标与 SettingsSelected 一致。
func (m *AppModel) SettingsRows() []SettingsRow {
	remote := config.RemoteConfig{Port: 7433}
	configured := false
	if m.Settings.Remote != nil {
		remote = *m.Settings.Remote
		configured = true
		if remote.Port <= 0 {
			remote.Port = 7433
		}
	}
	rows := []SettingsRow{
		{i18n.T("色彩模式"), m.Settings.ColorMode, false},
		{i18n.T("展开思考内容"), settingsBoolLabel(m.Settings.ThinkingExpanded), false},
		{i18n.T("默认展开工具"), settingsBoolLabel(m.Settings.ToolsExpanded), false},
		{i18n.T("语言"), m.Settings.Language, false},
		{i18n.T("显示协议细节"), settingsBoolLabel(m.Settings.ShowProtocolDetails), false},
		{settingsRemoteGroupLabel(m.SettingsRemoteExpanded), settingsRemoteSummary(remote, configured), true},
	}
	if !m.SettingsRemoteExpanded {
		return rows
	}
	return append(rows,
		SettingsRow{i18n.T("随行控制平面"), remote.ControlURL, false},
		SettingsRow{i18n.T("默认随行主机"), remote.Hostname, false},
		SettingsRow{i18n.T("随行端口"), strconv.Itoa(remote.Port), false},
		SettingsRow{i18n.T("附加信任域"), strings.Join(remote.TrustedDomains, ","), false},
		SettingsRow{i18n.T("登录主机"), remote.LoginURL, false},
	)
}

// settingsRemoteGroupLabel 返回折叠分组行的标题：展开时用 ▾、折叠时用 ▸。
func settingsRemoteGroupLabel(expanded bool) string {
	if expanded {
		return "▾ " + i18n.T("随行服务器")
	}
	return "▸ " + i18n.T("随行服务器")
}

// settingsRemoteSummary 返回分组行右侧的一行摘要：优先默认主机，其次控制
// 平面；两者都为空时提示未配置。
func settingsRemoteSummary(remote config.RemoteConfig, configured bool) string {
	if configured {
		if remote.Hostname != "" {
			return remote.Hostname
		}
		if remote.ControlURL != "" {
			return remote.ControlURL
		}
	}
	return i18n.T("（未配置）")
}

// ToggleSettingsGroup 在「随行服务器」分组行上展开/折叠参数子行。返回是否命中。
func (m *AppModel) ToggleSettingsGroup() bool {
	if m.SettingsEditing || m.SettingsSelected != settingsRemoteGroupRow {
		return false
	}
	m.SettingsRemoteExpanded = !m.SettingsRemoteExpanded
	return true
}

func settingsBoolLabel(enabled bool) string {
	if enabled {
		return i18n.T("开启")
	}
	return i18n.T("关闭")
}

// BeginSettingsEdit 在选中的随行服务器参数行上开始文本编辑。
func (m *AppModel) BeginSettingsEdit() bool {
	if !m.settingsRowEditable(m.SettingsSelected) {
		return false
	}
	m.SettingsEditBuf = m.SettingsRows()[m.SettingsSelected].Value
	m.SettingsEditing = true
	return true
}

func (m *AppModel) settingsRowEditable(row int) bool {
	return m.SettingsRemoteExpanded && row >= settingsRemoteFirstRow && row < SettingsRowCount
}

// CancelSettingsEdit 放弃当前编辑，保留原值。
func (m *AppModel) CancelSettingsEdit() {
	m.SettingsEditing = false
	m.SettingsEditBuf = ""
}

// AppendSettingsRune 把可打印字符追加到编辑缓冲。
func (m *AppModel) AppendSettingsRune(r rune) {
	if !m.SettingsEditing || r < ' ' {
		return
	}
	m.SettingsEditBuf += string(r)
}

// BackspaceSettingsEdit 删除编辑缓冲的最后一个字符。
func (m *AppModel) BackspaceSettingsEdit() {
	if !m.SettingsEditing || m.SettingsEditBuf == "" {
		return
	}
	_, size := utf8.DecodeLastRuneInString(m.SettingsEditBuf)
	m.SettingsEditBuf = m.SettingsEditBuf[:len(m.SettingsEditBuf)-size]
}

// CommitSettingsEdit 把编辑缓冲写回 Settings.Remote。端口非法时提示并保持
// 编辑状态（返回 false）。全部字段清空时删除 remote 段，避免写空对象。
func (m *AppModel) CommitSettingsEdit() bool {
	if !m.SettingsEditing {
		return false
	}
	row := m.SettingsSelected
	if !m.settingsRowEditable(row) {
		m.SettingsEditing = false
		return false
	}
	value := strings.TrimSpace(m.SettingsEditBuf)
	r := config.RemoteConfig{Port: 7433}
	if m.Settings.Remote != nil {
		r = *m.Settings.Remote
		if r.Port <= 0 {
			r.Port = 7433
		}
	}
	switch row {
	case settingsRemoteFirstRow:
		r.ControlURL = value
	case settingsRemoteFirstRow + 1:
		r.Hostname = value
	case settingsRemoteFirstRow + 2:
		if value == "" {
			r.Port = 7433
		} else {
			port, err := strconv.Atoi(value)
			if err != nil || port <= 0 || port > 65535 {
				m.ShowError(i18n.T("随行端口必须是 1-65535 的整数"))
				return false
			}
			r.Port = port
		}
	case settingsRemoteFirstRow + 3:
		r.TrustedDomains = splitSettingsList(value)
	case settingsRemoteFirstRow + 4:
		r.LoginURL = value
	}
	if r.ControlURL == "" && r.Hostname == "" && r.LoginURL == "" && len(r.TrustedDomains) == 0 {
		m.Settings.Remote = nil
	} else {
		m.Settings.Remote = &r
	}
	m.SettingsEditing = false
	m.SettingsEditBuf = ""
	return true
}

// splitSettingsList 把逗号（中英文）/分号/空白分隔的列表拆成去空项。
func splitSettingsList(value string) []string {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		switch r {
		case ',', '，', ';', '；', ' ', '\t':
			return true
		}
		return false
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// MoveSettings 移动设置项选择。
func (m *AppModel) MoveSettings(delta, count int) {
	if count <= 0 {
		m.SettingsSelected = 0
		return
	}
	m.SettingsSelected = (m.SettingsSelected + delta + count) % count
}

// ToggleSetting 修改当前可布尔切换的本地设置。返回是否发生修改。
func (m *AppModel) ToggleSetting() bool {
	switch m.SettingsSelected {
	case 1:
		m.Settings.ThinkingExpanded = !m.Settings.ThinkingExpanded
	case 2:
		m.Settings.ToolsExpanded = !m.Settings.ToolsExpanded
		m.SyncToolExpansion()
	case 4:
		// 显示协议细节（第 5 行）：正文里的未知 session update 提示与
		// calling_info 参数块标签，默认关闭。
		m.Settings.ShowProtocolDetails = !m.Settings.ShowProtocolDetails
		m.SyncProtocolDetails()
	default:
		return false
	}
	return true
}

// SyncProtocolDetails 把"显示协议细节"开关同步到当前会话与主页预创建会话：
// 切换设置后正文渲染立即随之改变。
func (m *AppModel) SyncProtocolDetails() {
	if m.Active != nil {
		m.Active.ShowProtocolDetails = m.Settings.ShowProtocolDetails
	}
	if m.PreSession != nil {
		m.PreSession.ShowProtocolDetails = m.Settings.ShowProtocolDetails
	}
}

// SyncToolExpansion 把「默认展开工具」同步到当前会话与主页预创建会话：
// 之后新建的工具调用按该值决定初始展开态，已有工具也立即跟随设置切换，
// 让设置页的开关对当前正文立即可见（也可再用 Ctrl+T / Ctrl+O 循环切换）。
func (m *AppModel) SyncToolExpansion() {
	apply := func(s *SessionState) {
		if s == nil {
			return
		}
		s.ToolsExpanded = m.Settings.ToolsExpanded
		for _, tc := range s.ToolCalls {
			tc.Expanded = m.Settings.ToolsExpanded
		}
	}
	apply(m.Active)
	apply(m.PreSession)
}

// CycleColorMode 在已支持的本地色彩模式之间切换。
func (m *AppModel) CycleColorMode(delta int) bool {
	if m.SettingsSelected != 0 {
		return false
	}
	modes := []string{"auto", "mono", "16", "256", "truecolor"}
	idx := 0
	for i, mode := range modes {
		if m.Settings.ColorMode == mode {
			idx = i
			break
		}
	}
	m.Settings.ColorMode = modes[(idx+delta+len(modes))%len(modes)]
	return true
}

// CycleLanguage 在支持的界面语言之间切换（写入本地配置，保存时应用）。
func (m *AppModel) CycleLanguage(delta int) bool {
	if m.SettingsSelected != 3 {
		return false
	}
	langs := []string{"zh", "en"}
	idx := 0
	for i, l := range langs {
		if m.Settings.Language == l {
			idx = i
			break
		}
	}
	m.Settings.Language = langs[(idx+delta+len(langs))%len(langs)]
	return true
}

func (m *AppModel) ActiveSession() *SessionState { return m.Active }

// ActiveShells 返回当前活动的 shell（按创建顺序）。
func (m *AppModel) ActiveShells() []*TerminalState {
	if !m.SupportsAlkaid0V05() || m.Active == nil {
		return nil
	}
	return m.Active.Terminals()
}

// ShellHistory 返回已结束的 shell（按结束顺序，最旧在前）。
func (m *AppModel) ShellHistory() []*TerminalState {
	if !m.SupportsAlkaid0V05() || m.Active == nil {
		return nil
	}
	return m.Active.TerminalHistory()
}

// Shells 返回 shells 面板的完整列表：活跃 shell 在前，历史 shell 在后。
func (m *AppModel) Shells() []*TerminalState {
	active := m.ActiveShells()
	history := m.ShellHistory()
	if len(history) == 0 {
		return active
	}
	out := make([]*TerminalState, 0, len(active)+len(history))
	out = append(out, active...)
	out = append(out, history...)
	return out
}

// CanOpenShellPanel 报告当前会话是否可展开 shells 面板：只要服务端支持终端
// 协议即可。面板可能暂时没有任何 shell——服务端侧已结束的终端要查询后才出现。
func (m *AppModel) CanOpenShellPanel() bool {
	return m.SupportsAlkaid0V05() && m.Active != nil
}

func (m *AppModel) OpenShellPanel() {
	if !m.CanOpenShellPanel() {
		return
	}
	m.ShellPanel = true
	m.ShellFullscreen = false
	if n := len(m.Shells()); n == 0 {
		m.ShellSelected = 0
	} else {
		if m.ShellSelected < 0 {
			m.ShellSelected = 0
		}
		if m.ShellSelected >= n {
			m.ShellSelected = n - 1
		}
	}
}
func (m *AppModel) CloseShellPanel() { m.ShellPanel = false; m.ShellFullscreen = false }
func (m *AppModel) SelectedShell() *TerminalState {
	xs := m.Shells()
	if m.ShellSelected < 0 || m.ShellSelected >= len(xs) {
		return nil
	}
	return xs[m.ShellSelected]
}

// ShellPreviewRows 是预览视口高度（由视图绘制时写入），供翻页滚动使用。
func (m *AppModel) ShellPreviewHeight() int {
	if m.ShellPreviewRows <= 0 {
		return 10
	}
	return m.ShellPreviewRows
}

// ResetShellPreviewScroll 把选中终端的预览滚回底部并恢复粘滞：
// 每次切换到某个终端时都从最新输出开始看。
func (m *AppModel) ResetShellPreviewScroll() {
	if s := m.SelectedShell(); s != nil {
		s.Scroll = 0
		s.FollowBottom = true
		// workflow 终端：画布平移与下栏两个页签的滚动也回到起点（节点选择与
		// 当前页签保留，便于在列表里来回比较同一个节点的输出）。
		if s.Workflow != nil {
			s.Workflow.PanX = 0
			s.Workflow.PanY = 0
			s.Workflow.LogScroll = 0
			s.Workflow.AgentScroll = 0
		}
	}
}

// ScrollShellPreview 向上（delta>0）或向下（delta<0）滚动选中终端的预览；
// 滚到底部时恢复粘滞，随新输出自动跟随。
func (m *AppModel) ScrollShellPreview(delta int) {
	s := m.SelectedShell()
	if s == nil || delta == 0 {
		return
	}
	maxScroll := max(s.ScreenRows-m.ShellPreviewHeight(), 0)
	next := min(max(s.Scroll+delta, 0), maxScroll)
	s.Scroll = next
	s.FollowBottom = next == 0
}

// HasActive 报告是否在会话视图且有活动会话。
func (m *AppModel) HasActive() bool { return m.Active != nil && m.View == ViewSession }

// SupportsEffort 报告服务端是否公布 thought_level 配置；仅当为 true 时 /effort 可用。
// 会话内看活动会话；主页时看预创建会话（PreSession）公布的 config。
func (m *AppModel) SupportsEffort() bool {
	return m.ActiveConfigOption("thought_level") != nil
}

// CurrentEffort 返回服务端公布的当前推理强度值；未知时返回空串。
func (m *AppModel) CurrentEffort() string {
	if opt := m.ActiveConfigOption("thought_level"); opt != nil {
		return opt.CurrentValue
	}
	return ""
}

// ActiveConfigOption 返回指定 configId 的配置项。优先活动会话；活动会话未公布
// 时回退到主页预创建会话（PreSession）——后者承载 /effort 与 /model 所需 config。
func (m *AppModel) ActiveConfigOption(configID string) *acp.ConfigOption {
	if m.Active != nil {
		if opt := m.Active.ConfigOption(configID); opt != nil {
			return opt
		}
	}
	if m.PreSession != nil {
		return m.PreSession.ConfigOption(configID)
	}
	return nil
}

// ValidEffortValue 判断给定值是否为客户端硬编码的合法推理强度。
func (m *AppModel) ValidEffortValue(value string) bool {
	return slices.Contains(effortLevels, value)
}

// OpenEffortModal 打开推理强度滑条，选中项初始化为服务端当前值。
func (m *AppModel) OpenEffortModal() {
	if !m.SupportsEffort() {
		return
	}
	cur := m.CurrentEffort()
	m.EffortSelect = 0
	for i, v := range effortLevels {
		if v == cur {
			m.EffortSelect = i
			break
		}
	}
	m.SetModal(ModalEffort)
}

// EffortMove 左右移动滑条选择。
func (m *AppModel) EffortMove(delta int) {
	m.EffortSelect = (m.EffortSelect + delta + len(effortLevels)) % len(effortLevels)
}

// EffortSelectedValue 返回滑条当前选中值并关闭弹窗。
func (m *AppModel) EffortSelectedValue() string {
	if m.Modal != ModalEffort {
		return ""
	}
	idx := m.EffortSelect
	if idx < 0 || idx >= len(effortLevels) {
		idx = 0
	}
	value := effortLevels[idx]
	m.SetModal(NoModal)
	return value
}

// CancelEffort 关闭推理强度弹窗且不提交。
func (m *AppModel) CancelEffort() {
	if m.Modal == ModalEffort {
		m.SetModal(NoModal)
	}
}

// SupportsModel 报告服务端是否公布 model 配置；仅当为 true 时 /model 可用。
// 会话内看活动会话；主页时看预创建会话（PreSession）公布的 config。
func (m *AppModel) SupportsModel() bool {
	return m.ActiveConfigOption("model") != nil
}

// CurrentModel 返回服务端公布的当前模型值；未知时返回空串。
func (m *AppModel) CurrentModel() string {
	if opt := m.ActiveConfigOption("model"); opt != nil {
		return opt.CurrentValue
	}
	return ""
}

// ValidModelValue 判断给定值是否在服务端公布的候选列表中。
func (m *AppModel) ValidModelValue(value string) bool {
	opt := m.ActiveConfigOption("model")
	if opt == nil {
		return false
	}
	for _, v := range opt.Options {
		if v.Value == value {
			return true
		}
	}
	return false
}

// ModelConfig 返回活动会话的模型配置项。可用于获取当前模型及候选列表。
func (m *AppModel) ModelConfig() *acp.ConfigOption {
	return m.ActiveConfigOption("model")
}

// ActiveModelConfig 返回活动会话的模型配置项（keymap 设置模型时使用）。
func (m *AppModel) ActiveModelConfig() *acp.ConfigOption {
	return m.ActiveConfigOption("model")
}

// ModelOptions 返回模型候选值的字符串列表（用于菜单渲染）。
func (m *AppModel) ModelOptions() []string {
	opt := m.ActiveConfigOption("model")
	if opt == nil {
		return nil
	}
	out := make([]string, len(opt.Options))
	for i, v := range opt.Options {
		out[i] = v.Value
	}
	return out
}

// OpenModelModal 打开模型选择菜单，选中项初始化为服务端当前值。
func (m *AppModel) OpenModelModal() {
	if !m.SupportsModel() {
		return
	}
	cur := m.CurrentModel()
	opts := m.ModelOptions()
	m.ModelSelect = 0
	for i, v := range opts {
		if v == cur {
			m.ModelSelect = i
			break
		}
	}
	m.SetModal(ModalModel)
}

// ModelMove 上下移动模型选择菜单（带环绕）。
func (m *AppModel) ModelMove(delta int) {
	opts := m.ModelOptions()
	if len(opts) == 0 {
		return
	}
	m.ModelSelect = (m.ModelSelect + delta + len(opts)) % len(opts)
}

// ModelSelectedValue 返回菜单当前选中值并关闭弹窗。
func (m *AppModel) ModelSelectedValue() string {
	if m.Modal != ModalModel {
		return ""
	}
	opts := m.ModelOptions()
	if len(opts) == 0 {
		m.SetModal(NoModal)
		return ""
	}
	idx := m.ModelSelect
	if idx < 0 || idx >= len(opts) {
		idx = 0
	}
	value := opts[idx]
	m.SetModal(NoModal)
	return value
}

// CancelModel 关闭模型选择菜单且不提交。
func (m *AppModel) CancelModel() {
	if m.Modal == ModalModel {
		m.SetModal(NoModal)
	}
}

// RewindOutcome 是一次 rewind 操作的结果，由 app 在事件循环里消费：
// 成功时裁剪正文并把 Text 回填输入框，失败时提示 Error。
type RewindOutcome struct {
	// MessageID 是 rewind 的目标消息 ID（msg_<dbID>）。
	MessageID string
	Success   bool
	// Error 仅失败时非空（服务端给出的原因）。
	Error string
	// Text 仅成功时非空：被撤回消息的原文。
	Text string
}

// SupportsRewind 报告 /rewind 是否可用：需要服务端声明 alkaid0 v0.6 能力
// （rewind 协议），且当前有活动会话。
func (m *AppModel) SupportsRewind() bool {
	return m.Active != nil && m.SupportsAlkaid0V06()
}

// RewindTargets 返回当前会话可作为 rewind 目标的用户消息（无活动会话时为空）。
func (m *AppModel) RewindTargets() []RewindTarget {
	if m.Active == nil {
		return nil
	}
	return m.Active.RewindTargets()
}

// OpenRewindModal 打开对话选择器，默认选中最近一条目标。没有可选目标或
// 能力不足时返回 false，由调用方给出提示。
func (m *AppModel) OpenRewindModal() bool {
	targets := m.RewindTargets()
	if !m.SupportsRewind() || len(targets) == 0 {
		return false
	}
	m.CloseSlash()
	m.RewindSelect = len(targets) - 1
	m.SetModal(ModalRewind)
	return true
}

// RewindMove 上下移动对话选择器（带环绕）。
func (m *AppModel) RewindMove(delta int) {
	targets := m.RewindTargets()
	if len(targets) == 0 {
		return
	}
	m.RewindSelect = (m.RewindSelect + delta + len(targets)) % len(targets)
}

// RewindSelected 返回选择器当前选中的目标并关闭弹窗；不在选择器里时返回 false。
func (m *AppModel) RewindSelected() (RewindTarget, bool) {
	if m.Modal != ModalRewind {
		return RewindTarget{}, false
	}
	targets := m.RewindTargets()
	m.SetModal(NoModal)
	if len(targets) == 0 {
		return RewindTarget{}, false
	}
	idx := m.RewindSelect
	if idx < 0 || idx >= len(targets) {
		idx = len(targets) - 1
	}
	return targets[idx], true
}

// CancelRewind 关闭对话选择器且不提交。
func (m *AppModel) CancelRewind() {
	if m.Modal == ModalRewind {
		m.SetModal(NoModal)
	}
}

// TakeRewindOutcome 取出并清空最近一次 rewind 的结果；没有时返回 nil。
func (m *AppModel) TakeRewindOutcome() *RewindOutcome {
	out := m.rewindOutcome
	m.rewindOutcome = nil
	return out
}

// ApplyEvent 应用一个后端事件。
func (m *AppModel) ApplyEvent(ev acp.Event) {
	// 临时会话（/cd 新建文件夹时建立）的事件直接丢弃，不进入激活队列。
	if id := eventSessionID(ev); id != "" && m.ignoredSessions[id] {
		return
	}
	// 带 sessionId 的事件若不属于当前活动会话（尚未激活，或属于后台会话），
	// 先缓存待会话激活后重放，避免 agent 在 session/new 响应前广播的
	// available_commands / config_option 等初始元数据被丢弃。
	if id := eventSessionID(ev); id != "" && (m.Active == nil || m.Active.ID != id) {
		// 主页预创建会话的事件直接应用到 PreSession，不进入激活队列——
		// 它只用于在主页读取 config，永不激活为会话视图。
		if m.PreSession != nil && id == m.PreSession.ID {
			m.applyPreSessionEvent(ev)
			return
		}
		m.pendingSessionEvents[id] = append(m.pendingSessionEvents[id], ev)
		return
	}
	switch e := ev.(type) {
	case *acp.MessageChunkEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.AppendChunk(e)
		}
	case *acp.MessageUpdateEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.ApplyMessage(e)
		}
	case *acp.ToolCallUpdateEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.ApplyToolCall(e)
			// alkaid0 v0.6：run 工具调用顶层带 terminal_id（历史回放同样携带），
			// 据此用工具参数复原终端条目的 reason / 命令——terminal/history 的
			// 持久化副本只有内容，否则列表只能显示 @temp/run/<n>。
			if e.TerminalID != "" && m.SupportsAlkaid0V06() {
				m.Active.LinkToolCallTerminal(e.TerminalID, e.Content, e.RawInput, e.Status)
				// 终端卡片也跟随该 agent 消息归位：resume 的终端快照可能先于
				// 分页回放的消息到达，卡片不该停在正文最前面（见 AnchorTerminalOwner）。
				m.Active.AnchorTerminalOwner(e.TerminalID, e.ToolCallID)
			}
		}
	case *acp.PlanUpdateEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.ApplyPlan(e)
		}
	case *acp.StateChangeEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			s := m.Active
			s.State = e.State
			s.StopReason = e.StopReason
			// 私有扩展的错误/提示信息收敛为系统提示，不占正文。
			if e.Notice != nil && *e.Notice != "" {
				s.AppendSystemNotice("state:"+*e.Notice, *e.Notice)
			}
			if e.State == acp.StateIdle {
				// 流式完成后 agent 可能不补发完整 agent_message/agent_thought 块
				// （如 alkaid0 只发 chunk），必须把未完成消息标记为 done。
				s.MarkStreamingDone()
				s.CollapseThoughts()
				// 若权限或 elicitation 模态还挂着但会话已空闲，说明 agent 取消/结束；连同后续队列一并清理。
				if m.Modal == ModalPermission {
					m.Permission = nil
					m.PermissionQueue = nil
					m.Modal = NoModal
				}
				if m.Modal == ModalElicitation || m.Elicitation != nil {
					m.Elicitation = nil
					m.ElicitationQueue = nil
					m.ElicitationFormData = nil
					m.ElicitationRPCID = nil
					if m.Modal == ModalElicitation {
						m.Modal = NoModal
					}
				}
			}
		}
	case *acp.PermissionRequestEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			m.EnqueuePermission(e.Request)
		}
	case *acp.ElicitationRequestEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			m.EnqueueElicitation(e.RequestID, e.Request)
		}
	case *acp.UsageUpdateEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.Usage = acp.Usage{Used: e.Used, Size: e.Size, Cost: e.Cost}
		}
	case *acp.SessionInfoUpdateEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			if e.Title != nil {
				m.Active.Title = *e.Title
			}
			if e.Model != nil {
				m.Active.ModelName = *e.Model
			}
			if e.CWD != nil {
				m.Active.WorkingDir = *e.CWD
			}
			if e.UpdatedAt != nil {
				m.Active.UpdatedAt = *e.UpdatedAt
			}
			for _, info := range m.Sessions {
				if info.SessionID == e.SessionID {
					if e.Title != nil {
						info.Title = *e.Title
					}
					if e.UpdatedAt != nil {
						info.UpdatedAt = *e.UpdatedAt
					}
				}
			}
		}
	case *acp.CommandsUpdateEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.Commands = append([]acp.AvailableCommand(nil), e.Commands...)
			m.UpdateSlashState()
		}
	case *acp.ConfigOptionUpdateEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.applyAgentConfig(e.Options)
			m.Active.ProtocolUpdates = appendProtocolUpdate(m.Active.ProtocolUpdates, e.Raw)
		}
	case *acp.RewindEvent:
		// 会话 rewind 结果（alk.cxykevin.top/session/rewind，见 extension.md §2.7）：
		// 成功时把该消息及其之后的正文裁掉，与服务端新的活跃分支对齐，并记录被
		// 撤回消息的原文交给 app 回填输入框；失败时只记录原因，不改动正文。
		if m.HasActive() && e.SessionID == m.Active.ID {
			out := &RewindOutcome{MessageID: e.MessageID, Success: e.Success, Error: e.Error}
			if e.Success {
				for _, msg := range m.Active.Messages {
					if msg.MessageID == e.MessageID && msg.Kind == MsgUser {
						out.Text = msg.Text
						break
					}
				}
				m.Active.TruncateFrom(e.MessageID)
			}
			m.rewindOutcome = out
		}
	case *acp.MsgQueueUpdateEvent:
		// 会话消息队列快照（alkaid0 v0.6 + msgqueue）：全量替换本地队列。
		// 只声明 msgqueue 而缺少 v0.6 的服务端不启用队列交互，事件直接忽略。
		if m.SupportsMsgQueue() && m.HasActive() && e.SessionID == m.Active.ID {
			if m.Active.ApplyMsgQueue(e.Revision, e.Items) {
				m.clampQueueSelect()
			}
		}
	case *acp.GoalUpdateEvent:
		// 会话 goal 快照（alk.cxykevin.top/session/goal）：服务端是唯一权威，
		// 直接用推送值替换本地缓存（空字符串表示目标已清除），不进正文。
		if m.SupportsGoal() && m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.Goal = e.Goal
		}
	case *acp.NotificationUpdateEvent:
		// 进程级通知快照（alk.cxykevin.top/notification）：与会话无关，
		// 不做会话门控；模型只保留最新 revision 的快照，主页视图负责展示。
		if m.SupportsNotification() {
			m.ApplyNotifications(e.Snapshot)
		}
	case *acp.ShellStopEvent:
		if m.SupportsAlkaid0V05() && m.HasActive() && e.SessionID == m.Active.ID {
			if e.TerminalID != "" {
				// shell 结束：移入历史段而不是丢弃，面板下半段仍可查看内容。
				m.Active.ArchiveTerminal(e.TerminalID)
			}
		}
	case *acp.TerminalListEvent:
		if m.SupportsAlkaid0V05() && m.HasActive() && e.SessionID == m.Active.ID {
			// 活动终端快照（terminal/list）：只并入，不移除未出现的终端——
			// 结束仍由 stop 推送与历史查询驱动。
			m.Active.MergeTerminals(e.Terminals)
		}
	case *acp.TerminalHistoryEvent:
		if m.SupportsAlkaid0V05() && m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.ApplyTerminalHistory(e.Terminals)
		}
	case *acp.TerminalUpdateEvent:
		if m.SupportsAlkaid0V05() && m.HasActive() && e.SessionID == m.Active.ID {
			if e.UpdateType == "full" || e.UpdateType == "snapshot" {
				m.Active.ReplaceTerminals(e.Terminals)
			} else if acp.TerminalStatusFinished(e.Status) || acp.TerminalStatusFinished(e.Terminal.Status) {
				m.Active.ArchiveTerminal(e.TerminalID)
			} else {
				// 增量推送的命令等元数据只出现在 terminals 快照里（顶层仅带
				// terminalId/status/content），先并入快照，再应用本次增量字段。
				m.Active.MergeTerminals(e.Terminals)
				info := e.Terminal
				if info.TerminalID == "" {
					info.TerminalID = e.TerminalID
				}
				if info.Title == "" {
					info.Title = e.Title
				}
				if info.Command == "" {
					info.Command = e.Command
				}
				if info.Status == "" {
					info.Status = e.Status
				}
				if info.Content == "" {
					info.Content = e.Output
				}
				m.Active.ApplyTerminalInfo(info)
			}
		}
	case *acp.WorkflowEvent:
		// workflow 终端事件（快照通知与 update_* 增量）：图/节点/日志按 runId 累积。
		if m.SupportsAlkaid0V05() && m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.ApplyWorkflowEvent(e)
		}
	case *acp.WorkflowStatusEvent:
		// workflow/status 查询结果：完整快照按 sequence 重放，刷新时不依赖推送。
		if m.SupportsAlkaid0V05() && m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.ApplyWorkflowStatus(e.Result)
		}
	case *acp.UnknownSessionUpdateEvent:
		if m.HasActive() && e.SessionID == m.Active.ID {
			// 原始 JSON 始终收进协议诊断（/settings 里的条数），正文提示按
			// "显示协议细节"开关决定：默认不往正文里写这行提示。
			m.Active.ProtocolUpdates = appendProtocolUpdate(m.Active.ProtocolUpdates, e.Raw)
			if m.Active.ShowProtocolDetails {
				label := e.Discriminator
				if label == "" {
					label = "unknown"
				}
				noticeKey := "unknown:" + label
				notice := i18n.T("▸ 已收到未知 session update: %s（保留在协议诊断中）", label)
				m.Active.AppendSystemNotice(noticeKey, notice)
			}
		}
	case *acp.SessionListEvent:
		m.Sessions = e.Sessions
	case *acp.NewSessionEvent:
		if e.Session != nil {
			m.ActivateSession(e.Session.ID(), e.Session.Title())
		}
	case *acp.HistoryReloadEvent:
		// 断线重连后的历史对齐：先清空正文，随后 session/resume 的回放按服务端
		// 活跃分支重建。非活动会话（例如主页预创建会话）直接忽略。
		if m.HasActive() && e.SessionID == m.Active.ID {
			m.Active.ResetHistory()
			m.ClearSelection()
		}
	case *acp.ReconnectEvent:
		m.applyReconnectEvent(e)
	case *acp.BackendErrorEvent:
		if e.Err != nil {
			m.ShowError(e.Err.Error())
		} else {
			m.ShowError("ACP backend error")
		}
	}
}

// applyReconnectEvent 把自动重连进展映射为界面状态：重连期间 Reconnecting 保持
// 为 true（状态栏与主页持续提示），连接恢复后清除；达到上限时显示失败原因。
func (m *AppModel) applyReconnectEvent(e *acp.ReconnectEvent) {
	if e == nil {
		return
	}
	switch e.Phase {
	case acp.ReconnectStarted:
		m.Reconnecting = true
		m.ShowInfo(i18n.T("连接已断开，正在自动重连…"))
	case acp.ReconnectAttemptFailed:
		m.Reconnecting = true
		m.ShowInfo(i18n.T("重连失败，正在重试（第 %d 次）…", e.Attempt))
	case acp.ReconnectSucceeded:
		m.Reconnecting = false
		m.ShowInfo(i18n.T("连接已恢复"))
	case acp.ReconnectGiveUp:
		m.Reconnecting = false
		if e.Err != nil {
			m.ShowError(i18n.T("自动重连失败: %s", e.Err.Error()))
		} else {
			m.ShowError(i18n.T("自动重连失败"))
		}
	}
}

// applyPreSessionEvent 把预创建会话的事件应用到 PreSession 状态。它只更新主页
// 命令面板所需的状态（config / commands / 标题），不处理消息与工具内容——该会话
// 不进入会话视图，其正文数据没有消费者。
func (m *AppModel) applyPreSessionEvent(ev acp.Event) {
	s := m.PreSession
	if s == nil {
		return
	}
	switch e := ev.(type) {
	case *acp.ConfigOptionUpdateEvent:
		s.applyAgentConfig(e.Options)
		s.ProtocolUpdates = appendProtocolUpdate(s.ProtocolUpdates, e.Raw)
	case *acp.CommandsUpdateEvent:
		s.Commands = append([]acp.AvailableCommand(nil), e.Commands...)
	case *acp.SessionInfoUpdateEvent:
		if e.Title != nil {
			s.Title = *e.Title
		}
		if e.Model != nil {
			s.ModelName = *e.Model
		}
		if e.CWD != nil {
			s.WorkingDir = *e.CWD
		}
	case *acp.StateChangeEvent:
		s.State = e.State
	}
}

// SetPreSession 登记主页预创建会话并重放该会话未激活时缓存的事件
// （agent 在 session/new 响应返回前广播的 config / commands）。
func (m *AppModel) SetPreSession(id, title string) {
	if m.PreSession != nil && m.PreSession.ID == id {
		return
	}
	m.PreSession = NewSession(id, title)
	m.PreSession.ToolsExpanded = m.Settings.ToolsExpanded
	if pending, ok := m.pendingSessionEvents[id]; ok {
		delete(m.pendingSessionEvents, id)
		for _, ev := range pending {
			m.ApplyEvent(ev)
		}
	}
}

// ClearPreSession 清空主页预创建会话状态并丢弃其缓存事件。删除该空会话时调用。
func (m *AppModel) ClearPreSession() {
	if m.PreSession != nil {
		delete(m.pendingSessionEvents, m.PreSession.ID)
	}
	m.PreSession = nil
}

// DropPendingEvents 丢弃指定会话未激活时缓存的事件（会话已被删除，不再激活）。
func (m *AppModel) DropPendingEvents(id string) {
	delete(m.pendingSessionEvents, id)
}

// IgnoreSession 丢弃指定会话之后到达的所有事件，并清掉已经缓存的待激活事件。
// 用于 /cd 新建文件夹时建立的临时会话：它只为发一次 fs/mkdir，不应进入正文
// 或 pendingSessionEvents。会话 ID 唯一，登记后无需移除。
func (m *AppModel) IgnoreSession(id string) {
	if id == "" {
		return
	}
	if m.ignoredSessions == nil {
		m.ignoredSessions = make(map[string]bool)
	}
	m.ignoredSessions[id] = true
	delete(m.pendingSessionEvents, id)
}

// eventSessionID 返回事件携带的会话 ID；无会话归属的事件返回空串。
func eventSessionID(ev acp.Event) string {
	switch e := ev.(type) {
	case *acp.MessageChunkEvent:
		return e.SessionID
	case *acp.MessageUpdateEvent:
		return e.SessionID
	case *acp.ToolCallUpdateEvent:
		return e.SessionID
	case *acp.PlanUpdateEvent:
		return e.SessionID
	case *acp.PermissionRequestEvent:
		return e.SessionID
	case *acp.ElicitationRequestEvent:
		return e.SessionID
	case *acp.StateChangeEvent:
		return e.SessionID
	case *acp.UsageUpdateEvent:
		return e.SessionID
	case *acp.SessionInfoUpdateEvent:
		return e.SessionID
	case *acp.CommandsUpdateEvent:
		return e.SessionID
	case *acp.ConfigOptionUpdateEvent:
		return e.SessionID
	case *acp.TerminalUpdateEvent:
		return e.SessionID
	case *acp.TerminalHistoryEvent:
		return e.SessionID
	case *acp.TerminalListEvent:
		return e.SessionID
	case *acp.ShellStopEvent:
		return e.SessionID
	case *acp.RewindEvent:
		return e.SessionID
	case *acp.MsgQueueUpdateEvent:
		return e.SessionID
	case *acp.GoalUpdateEvent:
		return e.SessionID
	case *acp.WorkflowEvent:
		return e.SessionID
	case *acp.WorkflowStatusEvent:
		return e.SessionID
	case *acp.UnknownSessionUpdateEvent:
		return e.SessionID
	}
	return ""
}

func appendProtocolUpdate(existing []json.RawMessage, raw json.RawMessage) []json.RawMessage {
	if len(raw) == 0 {
		return existing
	}
	existing = append(existing, append(json.RawMessage(nil), raw...))
	const maxProtocolUpdates = 32
	if len(existing) > maxProtocolUpdates {
		existing = existing[len(existing)-maxProtocolUpdates:]
	}
	return existing
}

// ActivateSession 激活一个会话并切换到会话视图。
func (m *AppModel) ActivateSession(id, title string) {
	// 幂等：同一会话已激活时不重建会话。命令完成的激活信号与后端事件可能
	// 并发到达（重复的 NewSessionEvent），重建会清空已重放的初始元数据。
	if m.Active != nil && m.Active.ID == id {
		if pending, ok := m.pendingSessionEvents[id]; ok {
			delete(m.pendingSessionEvents, id)
			for _, ev := range pending {
				m.ApplyEvent(ev)
			}
		}
		return
	}
	// session/resume 的会话句柄只带 ID、不带标题，标题只存在于
	// session/list 返回的主页会话列表。恢复会话时先用列表里的标题初始化，
	// 避免状态栏回退显示 sess_<id>:<cwd> 这种原始会话 ID。
	if title == "" {
		title = m.sessionTitleFromList(id)
	}
	if m.PreSession != nil && m.PreSession.ID == id {
		// 主页预创建会话被用户直接用作新会话（主页输入 prompt 回车或按 n）：
		// 复用其状态对象，保留已应用的 config / commands，避免重建空状态丢失
		// agent 在 session/new 响应前广播的初始元数据。
		m.Active = m.PreSession
		m.Active.SetAlkaid0V04(m.SupportsAlkaid0())
		m.PreSession = nil
	} else {
		m.Active = NewSession(id, title)
		m.Active.SetAlkaid0V04(m.SupportsAlkaid0())
	}
	// 本地展示偏好随会话激活同步（新建的会话默认隐藏协议细节、
	// 工具调用按「默认展开工具」决定初始展开态）。
	m.SyncProtocolDetails()
	m.SyncToolExpansion()
	m.View = ViewSession
	m.Modal = NoModal
	m.Permission = nil
	m.ScrollBottom()
	// 重放该会话未激活时缓存的事件（available_commands / config / session-info 等）。
	if pending, ok := m.pendingSessionEvents[id]; ok {
		delete(m.pendingSessionEvents, id)
		for _, ev := range pending {
			m.ApplyEvent(ev)
		}
	}
}

// sessionTitleFromList 返回主页会话列表（session/list）中指定会话的标题；
// 列表里没有该会话或标题为空时返回空串。
func (m *AppModel) sessionTitleFromList(id string) string {
	for _, info := range m.Sessions {
		if info != nil && info.SessionID == id && info.Title != "" {
			return info.Title
		}
	}
	return ""
}

// GoHome 返回首页。
func (m *AppModel) GoHome() {
	m.View = ViewHome
	m.Active = nil
	// 暂存区属于内存草稿，不随输入框重建丢失（普通输入内容仍按原行为清空）。
	stash := ""
	if m.Input != nil {
		stash = m.Input.Stash
	}
	m.Input = widget.NewInputBuffer()
	m.Input.Stash = stash
	m.PendingInitialPrompt = ""
	m.ClearError()
	m.HomeSelected = -1
	m.HomeListFocused = false
	m.ClearSelection()
	m.CloseShellPanel()
}

// RemoveSession 从首页会话列表移除指定会话并调整选中索引。删除的会话同时
// 也是当前活动会话时回到首页。返回是否实际移除。
func (m *AppModel) RemoveSession(id string) bool {
	if len(m.Sessions) == 0 {
		return false
	}
	removedIndex := -1
	next := make([]*acp.SessionInfo, 0, len(m.Sessions)-1)
	for i, s := range m.Sessions {
		if s.SessionID == id {
			removedIndex = i
			continue
		}
		next = append(next, s)
	}
	if removedIndex < 0 {
		return false
	}
	m.Sessions = next
	// 调整选中索引：移除项在选中项之前时选中项前移一位；删除项恰为选中项时
	// 收敛到原选中位置（后一项顶上来）；列表空时置 -1。
	if len(m.Sessions) == 0 {
		m.HomeSelected = -1
	} else if removedIndex < m.HomeSelected {
		m.HomeSelected--
	} else if m.HomeSelected > len(m.Sessions)-1 {
		m.HomeSelected = len(m.Sessions) - 1
	}
	// 删除的是当前活动会话：回到首页（会话句柄已失效）。
	if m.Active != nil && m.Active.ID == id {
		m.GoHome()
	}
	return true
}

// ShowError 设置底部错误提示，并安排其在 ErrorTimeout 后自动消失。错误用红色渲染。
func (m *AppModel) ShowError(msg string) {
	m.Error = msg
	m.ErrorInfo = false
	m.ErrorExpires = time.Now().Add(ErrorTimeout)
}

// ShowInfo 设置底部信息提示（如操作成功提示），用亮蓝色渲染，3 秒后自动消失。
func (m *AppModel) ShowInfo(msg string) {
	m.Error = msg
	m.ErrorInfo = true
	m.ErrorExpires = time.Now().Add(ErrorTimeout)
}

// ClearError 立即清除底部提示并重置过期时间。
func (m *AppModel) ClearError() {
	m.Error = ""
	m.ErrorInfo = false
	m.ErrorExpires = time.Time{}
}

// ExpireError 清除已到期的底部提示；返回 true 表示发生了状态变化（需要重绘）。
func (m *AppModel) ExpireError(now time.Time) bool {
	if m.Error == "" || m.ErrorExpires.IsZero() || !now.After(m.ErrorExpires) {
		return false
	}
	m.Error = ""
	m.ErrorInfo = false
	m.ErrorExpires = time.Time{}
	return true
}

// InputEmpty 报告输入框是否为空（含 nil 防御）。
// 用于决定 "?" 是否作为帮助快捷键触发：仅在输入框为空时生效。
func (m *AppModel) InputEmpty() bool {
	return m.Input == nil || m.Input.Text() == ""
}

// SubmitHomeInput 提交首页草稿；创建会话成功前不回显为聊天消息。
// 若 strip 后为空则拒绝提交并保留原文。
func (m *AppModel) SubmitHomeInput() string {
	if m.View != ViewHome {
		return ""
	}
	if strings.TrimSpace(m.Input.Text()) == "" {
		return ""
	}
	return m.Input.Submit()
}

// AddUserMessage 已移除：ACP agent 在 session/prompt 后固定反射 user_message，
// 客户端本地回显会与反射消息重复。用户消息一律以服务端反射的 user_message 为准。

// SubmitInput 提交输入框内容。返回文本；空输入或不在会话视图时返回空。
// 提交后清空输入，但不本地回显——agent 会反射 user_message，避免重复。
func (m *AppModel) SubmitInput() string {
	if !m.HasActive() {
		return ""
	}
	if strings.TrimSpace(m.Input.Text()) == "" {
		return ""
	}
	text := m.Input.Submit()
	if text == "" {
		return ""
	}
	return text
}

// EnqueuePermission 追加一个权限请求；若当前无活动请求则立即打开。
func (m *AppModel) EnqueuePermission(req acp.PermissionRequest) {
	if m.Permission == nil {
		clone := req
		m.Permission = &clone
		m.PermSelected = 0
		m.Modal = ModalPermission
		return
	}
	m.PermissionQueue = append(m.PermissionQueue, req)
}

// advancePermissionQueue 关闭当前弹窗；若队列还有条目则弹出下一条。
func (m *AppModel) advancePermissionQueue() {
	m.Permission = nil
	m.PermSelected = 0
	if len(m.PermissionQueue) == 0 {
		m.Modal = NoModal
		return
	}
	next := m.PermissionQueue[0]
	m.PermissionQueue = m.PermissionQueue[1:]
	clone := next
	m.Permission = &clone
	m.PermSelected = 0
	m.Modal = ModalPermission
}

// PendingPermissionCount 返回后续排队等待的权限请求数（不含当前弹窗）。
func (m *AppModel) PendingPermissionCount() int { return len(m.PermissionQueue) }

// EnqueueElicitation 将 elicitation 请求加入队列或立即显示。
func (m *AppModel) EnqueueElicitation(rpcID acp.RPCID, req acp.ElicitationCreateParams) {
	if m.Elicitation == nil && m.Modal != ModalPermission {
		m.showElicitation(rpcID, req)
		return
	}
	m.ElicitationQueue = append(m.ElicitationQueue, req)
}

// showElicitation 显示 elicitation 弹窗。
func (m *AppModel) showElicitation(rpcID acp.RPCID, req acp.ElicitationCreateParams) {
	state := &ElicitationState{
		Request: req,
	}
	// 解析表单模式的 schema
	if req.Mode == acp.ElicitationModeForm && len(req.Schema) > 0 {
		var schema map[string]any
		if err := json.Unmarshal(req.Schema, &schema); err == nil {
			state.Schema = schema
			// 提取字段顺序
			if props, ok := schema["properties"].(map[string]any); ok {
				for field := range props {
					state.FieldOrder = append(state.FieldOrder, field)
				}
				sort.Strings(state.FieldOrder)
			}
		}
	}
	m.Elicitation = state
	m.ElicitationFormData = make(map[string]string)
	m.ElicitationRPCID = rpcID
	m.Modal = ModalElicitation
}

// AdvanceElicitationQueue 关闭当前 elicitation 弹窗；若队列还有条目则弹出下一条。
func (m *AppModel) AdvanceElicitationQueue() {
	m.Elicitation = nil
	m.ElicitationFormData = nil
	m.ElicitationRPCID = nil
	if len(m.ElicitationQueue) == 0 {
		m.Modal = NoModal
		return
	}
	next := m.ElicitationQueue[0]
	m.ElicitationQueue = m.ElicitationQueue[1:]
	// 注意：队列中的请求没有保存 RPCID，这里传 nil
	m.showElicitation(nil, next)
}

// PendingElicitationCount 返回后续排队等待的 elicitation 请求数（不含当前弹窗）。
func (m *AppModel) PendingElicitationCount() int { return len(m.ElicitationQueue) }

// ApproveSelection 确认权限弹窗当前选项。返回 (outcome, optionID)。
func (m *AppModel) ApproveSelection() (acp.PermissionOutcome, string) {
	if m.Modal != ModalPermission || m.Permission == nil {
		return acp.OutcomeCancelled, ""
	}
	p := m.Permission
	idx := m.PermSelected
	if idx < 0 || idx >= len(p.Options) {
		return acp.OutcomeCancelled, ""
	}
	opt := p.Options[idx]
	m.advancePermissionQueue()
	return acp.OutcomeSelected, opt.OptionID
}

// CancelPermission 取消权限请求（Esc）。
func (m *AppModel) CancelPermission() {
	if m.Modal == ModalPermission {
		m.advancePermissionQueue()
	}
}

// SetModal 设置/清除模态。
func (m *AppModel) SetModal(k ModalKind) {
	m.Modal = k
	if k != ModalPermission {
		m.Permission = nil
	}
}

// ToggleFocusItem 展开/折叠会话中最近的可折叠项（思考/工具/计划）。
// 返回是否命中。
func (m *AppModel) ToggleFocusItem() bool {
	if !m.HasActive() {
		return false
	}
	s := m.Active
	// 优先最后一个未完成的思考或工具
	for _, msg := range slices.Backward(s.Messages) {

		if msg.Kind == MsgThought {
			msg.Expanded = !msg.Expanded
			return true
		}
	}
	if len(s.ToolOrder) > 0 {
		id := s.ToolOrder[len(s.ToolOrder)-1]
		s.ToggleToolCall(id)
		return true
	}
	if s.Plan != nil {
		s.PlanExpanded = !s.PlanExpanded
		return true
	}
	return false
}

// TogglePlan 展开/折叠计划面板。
func (m *AppModel) TogglePlan() {
	if m.HasActive() {
		m.Active.PlanExpanded = !m.Active.PlanExpanded
	}
}

// ScrollUp / ScrollDown / ScrollTop / ScrollBottom 滚动消息区。
// Scroll 在渲染层被同步为当前实际偏移（见 view/message_list.go），
// 因此贴底状态解除后能立刻从上次可见位置继续滚动，而不是从大哨兵值减。
func (m *AppModel) ScrollUp(n int) {
	if m.HasActive() {
		s := m.Active
		s.FollowBottom = false
		s.Scroll -= n
		if s.Scroll < 0 {
			s.Scroll = 0
		}
	}
}

func (m *AppModel) ScrollDown(n int) {
	if m.HasActive() {
		s := m.Active
		s.FollowBottom = false
		s.Scroll += n
		if s.Scroll < 0 {
			s.Scroll = 0 // 溢出保护
		}
	}
}

func (m *AppModel) ScrollTop() {
	if m.HasActive() {
		m.Active.FollowBottom = false
		m.Active.Scroll = 0
	}
}

func (m *AppModel) ScrollBottom() {
	if m.HasActive() {
		s := m.Active
		s.FollowBottom = true
		// Scroll 的实际最大偏移由渲染层写入；这里只需解除旧偏移。
		s.Scroll = 0
	}
}

// AtScrollTop 报告消息区是否可以继续加载更早的一页（alkaid0 v0.6 历史回放分页）：
// 视口停在已加载内容的顶部，且没有正在进行的加载。
// 不以"正文超出一屏"为前提：折叠思考/工具后正文可能不再需要滚动（MaxScroll
// 归零），但更早的历史仍然存在，此时同样要能自动续取。是否还有更早的消息由
// 调用方通过 backend 的分页游标判断（见 app.loadEarlierHistory）。
func (m *AppModel) AtScrollTop() bool {
	if !m.HasActive() {
		return false
	}
	s := m.Active
	return s.Scroll == 0 && !s.HistoryLoading
}

// SetHistoryLoading 标记/解除"正在加载更早的历史"：开始时正文顶部显示提示、
// 阻止重复发起请求，并记录视口锚点，让随后插入的旧内容不把视口顶下去。
//
// 锚点在**开始**加载时记录：这一页的消息由服务端先推过来、响应随后才到，
// 等结束再记录就会把已经渲染出来的新行算进基准，补偿失效（视口跳到最早一条）。
func (m *AppModel) SetHistoryLoading(loading bool) {
	if !m.HasActive() {
		return
	}
	s := m.Active
	if loading {
		s.BeginHistoryAnchor()
		s.HistoryLoading = true
		return
	}
	s.HistoryLoading = false
}

// NextPermissionOption / PrevPermissionOption 移动权限选项选择。
func (m *AppModel) NextPermissionOption() {
	if m.Permission != nil && m.PermSelected < len(m.Permission.Options)-1 {
		m.PermSelected++
	}
}

func (m *AppModel) PrevPermissionOption() {
	if m.Permission != nil && m.PermSelected > 0 {
		m.PermSelected--
	}
}

// SelectPermissionByKind 快捷选择第一个匹配 kind 的选项（如 a=allow, r=reject）。
func (m *AppModel) SelectPermissionByKind(kind acp.PermissionOptionKind) bool {
	if m.Permission == nil {
		return false
	}
	for i, opt := range m.Permission.Options {
		if opt.Kind == kind {
			m.PermSelected = i
			return true
		}
	}
	return false
}

func containsString(xs []string, v string) bool {
	return slices.Contains(xs, v)
}
