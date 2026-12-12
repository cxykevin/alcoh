// Package acp 定义 ACP v2（Agent Client Protocol）客户端契约。
// 本轮只定义协议类型与接口（types/events/backend），收发逻辑在后续迭代实现。
// 字段命名与 ACP v2 schema 对齐（camelCase JSON）。
package acp

import (
	"context"
	"encoding/json"
)

// ---- 枚举/判别值 ----

// SessionState 是会话前台工作状态。
type SessionState string

const (
	StateRunning        SessionState = "running"
	StateIdle           SessionState = "idle"
	StateRequiresAction SessionState = "requires_action"
	StateOther          SessionState = "other"
)

// StopReason 描述前台工作结束原因。
type StopReason string

const (
	StopEndTurn         StopReason = "end_turn"
	StopMaxTokens       StopReason = "max_tokens"
	StopMaxTurnRequests StopReason = "max_turn_requests"
	StopRefusal         StopReason = "refusal"
	StopCancelled       StopReason = "cancelled"
	StopOther           StopReason = "other"
)

// ToolCallStatus 是工具调用状态。
type ToolCallStatus string

const (
	ToolPending    ToolCallStatus = "pending"
	ToolStreaming  ToolCallStatus = "streaming" // 模型正在流式生成工具调用参数（增量快照，patch 覆盖）
	ToolInProgress ToolCallStatus = "in_progress"
	ToolCompleted  ToolCallStatus = "completed"
	ToolFailed     ToolCallStatus = "failed"
	ToolCancelled  ToolCallStatus = "cancelled"
	ToolOther      ToolCallStatus = "other"
)

// ToolCallKind 是工具类型。
type ToolCallKind string

const (
	KindRead       ToolCallKind = "read"
	KindEdit       ToolCallKind = "edit"
	KindWrite      ToolCallKind = "write"
	KindDelete     ToolCallKind = "delete"
	KindMove       ToolCallKind = "move"
	KindSearch     ToolCallKind = "search"
	KindExecute    ToolCallKind = "execute"
	KindThink      ToolCallKind = "think"
	KindFetch      ToolCallKind = "fetch"
	KindSwitchMode ToolCallKind = "switch_mode"
	KindOther      ToolCallKind = "other"
	KindUnknown    ToolCallKind = "unknown"
)

// PlanEntryStatus 是计划条目状态。
type PlanEntryStatus string

const (
	PlanPending    PlanEntryStatus = "pending"
	PlanInProgress PlanEntryStatus = "in_progress"
	PlanCompleted  PlanEntryStatus = "completed"
	PlanCancelled  PlanEntryStatus = "cancelled"
	PlanOther      PlanEntryStatus = "other"
)

// PlanEntryPriority 是计划条目优先级。
type PlanEntryPriority string

const (
	PriorityHigh   PlanEntryPriority = "high"
	PriorityMedium PlanEntryPriority = "medium"
	PriorityLow    PlanEntryPriority = "low"
	PriorityOther  PlanEntryPriority = "other"
)

// PermissionOptionKind 是权限选项类型。
type PermissionOptionKind string

const (
	AllowOnce    PermissionOptionKind = "allow_once"
	AllowAlways  PermissionOptionKind = "allow_always"
	RejectOnce   PermissionOptionKind = "reject_once"
	RejectAlways PermissionOptionKind = "reject_always"
	OptionOther  PermissionOptionKind = "other"
)

// PermissionOutcome 是权限请求的客户端响应结果。
type PermissionOutcome string

const (
	OutcomeSelected  PermissionOutcome = "selected"
	OutcomeCancelled PermissionOutcome = "cancelled"
	OutcomeOther     PermissionOutcome = "other"
)

// ---- 消息内容块 ----

// ImagePlaceholder 是图片内容块在纯文本输入框/消息正文中的占位符。
// 输入框内部用它标识一张待发送图片；发送时占位符会转换成 ACP image 块。
const ImagePlaceholder = "[Image]"

// TextBlock 构造一个 text 内容块。
func TextBlock(text string) ContentBlock {
	return ContentBlock{Type: "text", Text: &text}
}

// ContentBlock 是消息内容块（MCP 风格，type 判别）。
// text 块的文本字段名为 text（不是 content）。
type ContentBlock struct {
	Type     string          `json:"type"` // text|image|audio|resource|resource_link|other
	Text     *string         `json:"text,omitempty"`
	Data     *string         `json:"data,omitempty"` // image/audio base64
	MimeType *string         `json:"mimeType,omitempty"`
	Name     *string         `json:"name,omitempty"`
	URI      *string         `json:"uri,omitempty"`
	Title    *string         `json:"title,omitempty"`
	Raw      json.RawMessage `json:"-"`
}

// Message 是一条消息（user/agent/thought 三者的共同形状）。
// content 采用 upsert/patch 语义：nil 且未指定=不变；空数组=清空；数组=整体替换。
type Message struct {
	MessageID  string         `json:"messageId"`
	Content    []ContentBlock `json:"content,omitempty"`
	ContentSet bool           `json:"-"` // 区分"未指定"与"空/替换"
}

// ---- session/update 变体 ----

// StateUpdate 是 state_update 的载荷。
type StateUpdate struct {
	State      SessionState `json:"state"`
	StopReason *StopReason  `json:"stopReason,omitempty"`
	// ErrorMsg 携带 agent 私有错误扩展（alk.cxykevin.top/error_msg），
	// 供 TUI 以 system notice 呈现，而不是吞掉失败原因。
	ErrorMsg *string `json:"alk.cxykevin.top/error_msg,omitempty"`
}

// ToolCallUpdate 是 tool_call_update 的载荷。
type ToolCallUpdate struct {
	ToolCallID string             `json:"toolCallId"`
	Title      *string            `json:"title,omitempty"`
	Kind       *ToolCallKind      `json:"kind,omitempty"`
	Status     *ToolCallStatus    `json:"status,omitempty"`
	Content    []ToolCallContent  `json:"content,omitempty"`
	Locations  []ToolCallLocation `json:"locations,omitempty"`
	RawInput   json.RawMessage    `json:"rawInput,omitempty"`
	RawOutput  json.RawMessage    `json:"rawOutput,omitempty"`
}

// ToolCallContent 是工具输出内容项（type 判别）。
type ToolCallContent struct {
	Type    string        `json:"type"` // content|diff|terminal|other
	Content *ContentBlock `json:"content,omitempty"`
	Text    *string       `json:"text,omitempty"`
	// Name/Args 用于 alkaid0 私有 calling_info 块：alkaid0 不发送标准 rawInput，
	// 工具入参经该块完整给出（见 docs/acp/extension.md §4.1）。
	Name string          `json:"name,omitempty"`
	Args json.RawMessage `json:"args,omitempty"`
	Raw  json.RawMessage `json:"-"`
}

// ToolCallingInfoType 是 alkaid0 私有工具调用参数块（content 数组中的一项）。
const ToolCallingInfoType = "alk.cxykevin.top/calling_info"

// ToolCallLocation 是工具操作的文件位置（follow-along）。
type ToolCallLocation struct {
	Path string  `json:"path"`
	Line *uint32 `json:"line,omitempty"`
}

// Plan 是 plan_update 的载荷（PlanItems 完整替换）。
type Plan struct {
	Type    string      `json:"type"` // "items"
	PlanID  string      `json:"planId"`
	Entries []PlanEntry `json:"entries"`
}

// PlanEntry 是计划条目。
type PlanEntry struct {
	Content  string            `json:"content"`
	Priority PlanEntryPriority `json:"priority"`
	Status   PlanEntryStatus   `json:"status"`
}

// Usage 是 usage_update 的载荷。
type Usage struct {
	Used int   `json:"used"`
	Size int   `json:"size"`
	Cost *Cost `json:"cost,omitempty"`
}

// Cost 是 token 成本。
type Cost struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

// ---- 权限 ----

// PermissionSubject 是权限请求的对象（ACP v2：type + 可选 toolCall 嵌套）。
type PermissionSubject struct {
	Type     string          `json:"type"` // "tool_call"
	ToolCall *ToolCallInfo   `json:"toolCall,omitempty"`
	Raw      json.RawMessage `json:"-"`
}

// UnmarshalJSON 保留未知 subject 扩展字段的完整原始 JSON。
func (s *PermissionSubject) UnmarshalJSON(data []byte) error {
	type subjectAlias PermissionSubject
	var value subjectAlias
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*s = PermissionSubject(value)
	s.Raw = append(json.RawMessage(nil), data...)
	return nil
}

// ToolCallInfo 是权限 subject 中的工具调用摘要（ToolCallUpdate 子集）。
type ToolCallInfo struct {
	ToolCallID string            `json:"toolCallId"`
	Title      string            `json:"title,omitempty"`
	Kind       ToolCallKind      `json:"kind,omitempty"`
	Status     ToolCallStatus    `json:"status,omitempty"`
	Content    []ToolCallContent `json:"content,omitempty"`
}

// PermissionRequest 是 session/request_permission 的请求载荷。
type PermissionRequest struct {
	RequestID   string             `json:"-"`
	SessionID   string             `json:"sessionId"`
	Title       string             `json:"title"`
	Description *string            `json:"description,omitempty"`
	Options     []PermissionOption `json:"options"`
	Subject     *PermissionSubject `json:"subject,omitempty"`
}

// PermissionOption 是权限选项。
type PermissionOption struct {
	OptionID string               `json:"optionId"`
	Name     string               `json:"name"`
	Kind     PermissionOptionKind `json:"kind"`
}

// PermissionResponse 是权限请求的客户端响应。
type PermissionResponse struct {
	Outcome  PermissionOutcome `json:"outcome"`
	OptionID *string           `json:"optionId,omitempty"`
}

// TerminalInfo is a private alkaid0 terminal snapshot (v0.5 列表/增量，v0.6 历史)。
type TerminalInfo struct {
	TerminalID string `json:"terminalId"`
	SessionID  string `json:"sessionId"`
	Kind       string `json:"kind"`
	Title      string `json:"title,omitempty"`
	Status     string `json:"status"`
	Command    string `json:"command"`
	Reason     string `json:"reason"`
	AgentID    string `json:"agentId"`
	ToolID     string `json:"toolId"`
	Content    string `json:"content"`
	CreatedAt  string `json:"createdAt"`
	// Restored 标记该条目来自持久化副本（服务端重启后内存中已无该终端）。
	// 此时只有 TerminalID / SessionID / Content 可信，Status 固定为 finished。
	Restored bool `json:"restored,omitempty"`
	// Workflow 为 true 表示该终端是 dynworkflow 工作流（kind 同样为 workflow）。
	// 列表/历史查询里的 workflow 终端还会各自附带一条 workflow 快照通知。
	Workflow bool `json:"workflow,omitempty"`
}

// TerminalStatusFinished 报告终端状态是否已结束：结束的终端会从活动列表
// 移除，只能经 terminal/history 取回内容（见 docs，§2.2 / §3.1）。
func TerminalStatusFinished(status string) bool {
	switch status {
	case "stop", "stopped", "exited", "finished", "killed", "cancelled", "completed":
		return true
	default:
		return false
	}
}

// TerminalControl exposes the private alkaid0 terminal RPCs.
type TerminalControl interface {
	ListTerminals(context.Context) ([]TerminalInfo, error)
	TerminalStatus(context.Context, string) (TerminalInfo, error)
	StopTerminal(context.Context, string) error
	// TerminalHistory 返回已结束终端（含持久化副本）。terminalID 为空时
	// 返回该会话全部已结束终端。仅 v0.6 服务端支持。
	TerminalHistory(context.Context, string) ([]TerminalInfo, error)
}

// MsgQueueControl 暴露 alkaid0 会话消息队列的查询与管理方法
// （alk.cxykevin.top/msgqueue，见 ../alkaid0/docs/acp/extension.md §3.10）。
// 与 TerminalControl 一样是可选能力，调用方用类型断言按需取用。服务端需同时
// 声明 alkaid0 v0.6 与 msgqueue 能力，客户端才启用队列交互。
type MsgQueueControl interface {
	// ListMsgQueue 拉取当前会话的完整队列快照。
	ListMsgQueue(ctx context.Context) (MsgQueueSnapshot, error)
	// CancelMsgQueueItem 取消（删除）一条排队项。
	CancelMsgQueueItem(ctx context.Context, itemID string) error
	// UpdateMsgQueueItem 修改排队项：prompt 项改 text，command 项改 args
	// （服务端据此重建 text）。text/args 为 nil 表示不修改。
	UpdateMsgQueueItem(ctx context.Context, itemID string, text, args *string) error
	// ClearMsgQueue 清空当前会话的全部排队项。
	ClearMsgQueue(ctx context.Context) error
}

// CronControl 暴露 alkaid0 会话定时任务的查询与删除方法
// （alk.cxykevin.top/cron，见 ../alkaid0/docs/acp/extension.md §3.11）。
// 与 TerminalControl / MsgQueueControl 一样是可选能力，调用方用类型断言按需取用。
// 新增/修改任务仍由 AI 的 cron 工具负责，这里只支持查看与删除。
type CronControl interface {
	// ListCrons 列出当前会话的定时任务（按 id 升序）。
	ListCrons(ctx context.Context) ([]CronJob, error)
	// DeleteCron 删除当前会话下的一条定时任务；id 必须属于该会话。
	DeleteCron(ctx context.Context, id uint32) error
}

// GoalControl 暴露 alkaid0 会话 goal 的读写方法
// （alkaid0 v0.6 协议，见 ../alkaid0/docs/acp/extension.md §3.12）。
// 与 TerminalControl / CronControl 一样是可选能力，调用方用类型断言按需取用。
// 写入只改会话元数据，不产生消息、不触发模型回合；服务端随后广播快照。
type GoalControl interface {
	// GetGoal 返回当前会话的 goal；空字符串表示未设置。
	GetGoal(ctx context.Context) (string, error)
	// SetGoal 设置/覆盖当前会话的 goal；goal 为空字符串表示清除。
	SetGoal(ctx context.Context, goal string) error
}

// BackgroundControl 暴露 alkaid0 会话后台运行模式的查询方法
// （alk.cxykevin.top/session/get_background，见 ../alkaid0/docs/acp/extension.md
// §3.7）。模式由服务端命令 /background on|off 修改，客户端只做查询与展示。
// 与 TerminalControl / CronControl 一样是可选能力，调用方用类型断言按需取用。
type BackgroundControl interface {
	// GetBackground 报告会话在全部客户端断开后是否保持运行。
	GetBackground(ctx context.Context) (bool, error)
}

// FSControl 暴露 alkaid0 文件系统扩展的目录列举方法
// （alk.cxykevin.top/fs/read，见 ../alkaid0/docs/acp/fs.md）。
// 与 TerminalControl 一样是可选能力，调用方用类型断言按需取用：
// 输入框 @ 文件引用靠它列出会话工作目录下的条目。
type FSControl interface {
	// ListDir 列出会话工作目录内 path 指向的目录；path 为空表示工作目录本身。
	// 返回条目按“目录优先、名称升序”排序，方便直接把列表展示给用户。
	ListDir(ctx context.Context, path string) ([]FSDirEntry, error)
	// ReadFile 读取工作目录内 path 指向文件的前 length 字节；length <= 0
	// 表示不限制。返回内容按 UTF-8 字符串处理，二进制文件由调用方自行识别。
	ReadFile(ctx context.Context, path string, length int) (string, error)
}

// FSAbsControl 暴露无会话的只读文件系统访问：fs/read 不带 sessionId，
// path 必须是绝对路径（见 ../alkaid0/docs/acp/fs.md）。目录选择器靠它在
// 任意目录浏览，无需先建立会话；本地与远程连接行为一致。
type FSAbsControl interface {
	// ListDirAbs 用绝对路径列出目录条目；path 不是目录时返回错误。
	ListDirAbs(ctx context.Context, dir string) ([]FSDirEntry, error)
}

// FSAbsMkdirControl 暴露无会话的目录创建：fs/mkdir 不带 sessionId，
// path 必须是绝对路径（见 ../alkaid0/docs/acp/fs.md）。新版本服务端允许
// 在任意目录（系统敏感路径除外）创建，目录选择器据此跳过临时会话。
// 旧版本服务端仍要求 sessionId，调用方可用 MkdirRequiresSession 判断并回退。
type FSAbsMkdirControl interface {
	// MkdirAbs 用绝对路径递归创建目录（等价 mkdir -p）。
	MkdirAbs(ctx context.Context, dir string) error
}

// NotificationControl 暴露进程级通知快照的拉取方法
// （alk.cxykevin.top/notification/list，见 ../alkaid0/docs/acp/extension.md §3.14）。
// 服务端声明 notification 能力后会主动推送快照；主动拉取用于重连或推送
// 丢失时兜底。与 TerminalControl 一样是可选能力，调用方用类型断言按需取用。
type NotificationControl interface {
	// ListNotifications 拉取当前通知全量快照（空列表表示一切正常）。
	ListNotifications(ctx context.Context) (NotificationSnapshot, error)
}

// FSWriter 暴露会话工作区内的写操作（fs/mkdir）：path 必须是相对会话
// 工作目录的路径，等价 mkdir -p（递归、幂等）。
type FSWriter interface {
	Mkdir(ctx context.Context, path string) error
}

// CWDSetter 由支持运行期切换默认工作目录的 backend 实现（/cd）。
// 切换后 session/list 与 session/resume 使用新的 cwd。
type CWDSetter interface {
	SetCWD(cwd string)
}

// HistoryPager 暴露 alkaid0 v0.6 的历史回放分页（见 extension.md §3.3）。
// session/resume 每次最多回放 200 条消息，从活跃分支末端往更早的方向翻页：
// 首屏拿到的是最近一页，响应携带游标时表示还有更早的消息。
// 与 TerminalControl / WorkflowControl 一样是可选能力，调用方用类型断言按需取用，
// 未实现该接口的 backend（如 demo 的分页实现之外的替身）不受影响。
type HistoryPager interface {
	// MoreHistory 报告是否还有更早的消息未回放（游标非空）。
	MoreHistory() bool
	// LoadEarlierHistory 用上一次响应携带的游标再发一次 session/resume，
	// 取更早的一页；消息经既有的 session/update 事件流送达（与首屏一致）。
	// 没有更多历史时不发请求。返回是否仍有更早的一页。
	LoadEarlierHistory(ctx context.Context) (bool, error)
}

// SessionReattacher 由支持断线自动重连的后端会话实现（见 ClientConfig.Reconnect）。
// transport 重连并重新握手成功后，调用方用它把既有会话重新绑定到新连接，
// 不更换客户端句柄；与后端一样是可选能力，调用方按类型断言取用。
type SessionReattacher interface {
	// Reattach 在新连接上重新加载会话历史：先广播 HistoryReloadEvent 让 UI
	// 清空本地正文，再执行 session/resume（replayFrom: start）。服务端把会话
	// 绑定到新连接，补发当前状态、消息队列、终端与 plan 快照，并按活跃分支
	// 重放最近的消息；断线期间错过的内容会补齐，被 rewind 掉的分支不会残留。
	// 重建后的分页游标取本次响应的游标，可继续向前翻页。
	//
	// 断线时间不受服务端 Server.SessionTimeout 限制：即使会话已被释放，
	// session/resume 也会按 sessionId 从数据库冷加载并重新注册（见 alkaid0
	// SessionResume 的冷还原分支），因此超过保留窗口后重连同样能恢复会话。
	Reattach(ctx context.Context) error
}

// WorkflowControl 暴露 alkaid0 v0.5 的 workflow 查询方法（见 extension.md §3.2）。
// 与 TerminalControl 分开声明：workflow 是可选能力，实现方（含测试替身）可以只实现
// 终端部分，调用方用类型断言按需取用。
type WorkflowControl interface {
	// WorkflowStatus 返回 workflow 的完整持久化快照（图、agent 状态与事件日志）。
	// workflow 已结束或不在内存中时同样可查询；runID 不是 workflow 时返回错误。
	WorkflowStatus(context.Context, string) (WorkflowStatusResult, error)
}

// ---- 会话 ----

// SessionInfo 描述一个会话（session/list 结果项）。
type SessionInfo struct {
	SessionID string `json:"sessionId"`
	CWD       string `json:"cwd,omitempty"`
	Title     string `json:"title,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// ---- JSON-RPC 2.0 ----

// RPCRequest 是 JSON-RPC 请求。
type RPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      RPCID           `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// RPCResponse 是 JSON-RPC 响应。
type RPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      RPCID           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError 是 JSON-RPC 错误。
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// RPCNotification 是 JSON-RPC 通知（无 id）。
type RPCNotification struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// SessionUpdateEnvelope 是 session/update 通知的 params。
type SessionUpdateEnvelope struct {
	SessionID string          `json:"sessionId"`
	Update    json.RawMessage `json:"update"`
}
