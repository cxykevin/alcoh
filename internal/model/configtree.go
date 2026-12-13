package model

import (
	"encoding/json"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/cxykevin/alcoh/internal/exprcheck"
	"github.com/cxykevin/alcoh/internal/i18n"
	"github.com/cxykevin/alcoh/internal/widget"
)

// ConfigKind 是配置值的类型。类型完全由 config/get 返回的 JSON 推断，
// 客户端不内置服务端 schema，避免与服务器版本脱节。
type ConfigKind int

const (
	// ConfigObject 对象（结构体或 map）。
	ConfigObject ConfigKind = iota
	// ConfigArray 数组。
	ConfigArray
	// ConfigString 字符串。
	ConfigString
	// ConfigNumber 数字。
	ConfigNumber
	// ConfigBool 布尔。
	ConfigBool
	// ConfigNull null（如 map 中新增、尚未赋值的键）。
	ConfigNull
)

// configKeyLabels 是服务端配置字段名的中文显示名。键为 alkaid0 服务端 Go
// 结构体硬编码的 JSON 字段名（见 alkaid0 README 配置示例）。编辑器用它作为
// 显示键；翻译只做展示，写回的 patch 始终使用原始字段名（Key）。
var configKeyLabels = map[string]string{
	// Config 顶层。
	"Version":       "配置版本",
	"ThemeID":       "主题 ID",
	"Model":         "模型",
	"Agent":         "代理",
	"ignoreSignals": "忽略系统 Signal",
	"Context":       "上下文",
	"Server":        "服务端",
	"Feedback":      "反馈",
	"JSONSchema":    "JSON 模式",
	"DataMask":      "数据掩码",
	"Python":        "Python 环境",
	"Source":        "安装源",
	// 本地配置（/plugins 弹窗，见 config.Values）。
	"version":             "配置版本",
	"colorMode":           "颜色模式",
	"language":            "界面语言",
	"thinkingExpanded":    "思考默认展开",
	"toolsExpanded":       "工具默认展开",
	"terminalOutputLimit": "终端输出上限",
	"onboardingEffort":    "首个会话推理强度",
	"plugins":             "插件",
	"name":                "名称",
	"command":             "命令",
	"args":                "参数",
	"dir":                 "工作目录",
	"env":                 "环境变量",
	"disabled":            "禁用",
	// Model 与模型项。
	"ProviderURL":            "提供方 URL",
	"ProviderKey":            "提供方密钥",
	"DefaultModelID":         "默认模型 ID",
	"Models":                 "模型集合",
	"ModelName":              "模型名称",
	"ModelID":                "模型 ID",
	"ModelDescription":       "模型描述",
	"ModelAddPrompt":         "附加系统提示词",
	"ModelTopP":              "Top-P",
	"ModelTopK":              "Top-K",
	"ModelTemperature":       "温度",
	"TokenLimit":             "Token 上限",
	"EnableThinking":         "启用思考",
	"EnableToolCalling":      "启用工具调用",
	"CompressSize":           "压缩阈值",
	"Hide":                   "隐藏",
	"Type":                   "类型",
	"ProviderSpecificConfig": "提供方专属配置",
	// ProviderSpecificConfig。
	"EnableDeepseekThinking":       "Deepseek 思考",
	"EnableReasoningEffort":        "推理强度",
	"EnableTopP":                   "Top-P",
	"EnableTopK":                   "Top-K",
	"EnableTemperature":            "温度",
	"EnableUsage":                  "用量统计",
	"Dimension":                    "向量维度",
	"ToolPromptEnhance":            "工具提示词增强",
	"EnableToolCallingCompat":      "工具调用兼容",
	"EnableTrailingUserMessage":    "追加用户收尾消息",
	"EnablePromptCacheKey":         "显式缓存路由键",
	"EnablePromptCacheBreakpoints": "显式缓存断点",
	"EnablePhase":                  "回放携带阶段",
	"EnableOpencodeSession":        "OpenCode 会话标识",
	"VisionMaxImageDimension":      "图片长边缩放上限",
	"CachePriceMultiplier":         "缓存价格倍率",
	"CacheRetentionMinutes":        "缓存保留时间",
	"Fetch":                        "抓取配置",
	"RewriteHeaders":               "重写请求头",
	"dataMask":                     "数据掩码",
	"mask_api_key":                 "脱敏 API 密钥",
	"mask_phone":                   "脱敏手机号",
	"mask_ip":                      "脱敏公网 IP",
	"mask_ip_whitelist":            "公网 IP 白名单",
	"mask_session_cookie":          "脱敏会话 Cookie",
	"mask_jwt":                     "脱敏 JWT",
	"mask_client_messages":         "脱敏客户端消息",
	"key_mapping_evict_enable":     "自动淘汰映射",
	"key_mapping_idle_hours":       "映射空闲淘汰时间",
	"key_mapping_max_rows":         "映射行数上限",
	"key_mapping_evict_batch":      "淘汰批量行数",
	// Agent 与子代理。
	"Agents":                  "子代理",
	"IgnoreBuiltinAgents":     "忽略内置代理",
	"GlobalPrompt":            "全局提示词",
	"SummaryModel":            "摘要模型",
	"MaxCallCount":            "最大调用次数",
	"AutoApprove":             "自动审批",
	"AutoReject":              "自动拒绝",
	"IgnoreDefaultRules":      "忽略默认规则",
	"DisablePromptPreprocess": "禁用提示词预处理",
	"UseShell":                "使用的 Shell",
	"TerminalEnvs":            "终端环境变量",
	"DisableSandbox":          "禁用沙箱",
	"AgentName":               "代理名称",
	"AgentDescription":        "代理描述",
	"AgentShortDescription":   "代理简介",
	"AgentPrompt":             "代理提示词",
	"AgentModel":              "代理模型",
	"Internal":                "内部代理",
	"GoalCheckModel":          "目标校验模型",
	"User":                    "运行用户",
	"UserGroup":               "运行用户组",
	// Server（README 手写配置用大写，config/get 返回小写，同时收录）。
	"Key":                "访问密钥",
	"key":                "访问密钥",
	"Path":               "路径",
	"path":               "路径",
	"Host":               "主机",
	"host":               "主机",
	"Port":               "端口",
	"port":               "端口",
	"DisableStdioServer": "禁用 stdio 服务",
	"disableStdioServer": "禁用 stdio 服务",
	"SessionTimeout":     "会话超时",
	"sessionTimeout":     "会话超时",
	"protocol":           "协议",
	// Context。
	"LSP":                "语言服务器",
	"Enabled":            "启用",
	"IdleTimeout":        "空闲超时",
	"LanguageServers":    "语言服务器",
	"Command":            "命令",
	"Args":               "参数",
	"EmbeddingModelID":   "嵌入模型 ID",
	"SearchSummaryModel": "搜索摘要模型",
	"OnlineSearch":       "联网搜索",
	"Codebase":           "代码库索引",
	// OnlineSearch 供应商（小写字段）。
	"timeout":             "超时",
	"proxy_url":           "代理 URL",
	"retry_count":         "重试次数",
	"bing":                "Bing",
	"github":              "GitHub",
	"arxiv":               "arXiv",
	"tavily":              "Tavily",
	"deepseek":            "DeepSeek",
	"context7":            "Context7",
	"zread":               "Zread",
	"brave":               "Brave",
	"grepapp":             "grep.app",
	"sourcegraph":         "Sourcegraph",
	"stackoverflow":       "Stack Overflow",
	"hackernews":          "Hacker News",
	"devto":               "dev.to",
	"libraries_io":        "libraries.io",
	"test":                "测试",
	"enable":              "启用",
	"min_delay":           "最小延迟",
	"max_delay":           "最大延迟",
	"max_results":         "最大结果数",
	"token":               "令牌",
	"api_key":             "API 密钥",
	"search_depth":        "搜索深度",
	"include_answer":      "包含答案",
	"include_raw_content": "包含原始内容",
	"user_agent":          "User-Agent",
	"market":              "市场",
	"set_lang":            "界面语言",
	"country":             "国家",
	"safe_search":         "安全搜索",
	"safesearch":          "安全搜索",
	"freshness":           "时间筛选",
	"search_lang":         "搜索语言",
	"ui_lang":             "界面语言",
	"result_filter":       "结果类型过滤",
	"extra_snippets":      "附加摘要",
	"fast":                "跳过重排",
	"locale":              "语言区域",
	"tag":                 "标签",
	"need_content":        "返回正文",
	"localization":        "本地化 IP",
	// Codebase。
	"BM25Weight":          "BM25 权重",
	"VectorMinSimilarity": "向量最小相似度",
	"BM25RetentionScore":  "BM25 保留分数",
	// Feedback。
	"DisableAutoTelemetry": "禁用自动遥测",
	"URL":                  "URL",
	// Cloud（随行 / 云配置）。
	"Cloud":          "云与随行",
	"Companion":      "随行",
	"Hostname":       "主机名",
	"AuthKey":        "认证密钥",
	"ControlURL":     "控制平面地址",
	"TrustedDomains": "信任域名",
	"LoginURL":       "登录地址",
	"StateDir":       "状态目录",
	// Hooks（事件钩子：事件名 → 命令数组）。
	"Hooks":           "事件钩子",
	"OnCronjobWakeup": "定时任务唤醒时",
	"OnUserMessage":   "收到用户消息时",
	"OnTaskFinish":    "回合结束时",
	// 其他已知字段。
	"TitleModel":        "标题模型",
	"FetchProxy":        "抓取代理",
	"Color":             "颜色",
	"Red":               "红",
	"Green":             "绿",
	"Blue":              "蓝",
	"Phrase":            "短语",
	"Short":             "短键",
	"Text":              "内容",
	"Desc":              "描述",
	"Price":             "价格",
	"Timeout":           "超时",
	"Flags":             "标志",
	"Enable":            "启用",
	"Ratio":             "比例",
	"Temperature":       "温度",
	"System":            "系统提示",
	"AllowAutoCompact":  "自动压缩会话",
	"AllowSendFeedback": "允许反馈",
	"LocalCommands":     "本地命令",
	"Phrases":           "短语",
	"MaskIPWhitelist":   "IP 白名单",
	"ExitTimeout":       "退出超时",
	"UseFastMode":       "快速模式",
	"Deny":              "拒绝",
	"URLs":              "URL",
	"PerAgent":          "按代理",
	"Global":            "全局",
	"SystemPrompt":      "系统提示",
	"UserPrompt":        "用户提示",
	"Default":           "默认",
	"MergeSimilar":      "合并相似",
	"MinInterval":       "最小间隔",
	"MaxTimes":          "最大次数",
}

// sensitiveConfigKeys 是服务端配置中的敏感字段名（密钥类）。这些名称是
// alkaid0 服务端 Go 结构体硬编码的：Server.Key 的 JSON key 为 "key"，
// 模型密钥字段名为 "ProviderKey"（Model 顶层与每个 Models.* 均有），
// 联网搜索的 "token"/"api_key" 为第三方服务密钥。敏感字符串在编辑器中脱敏展示。
var sensitiveConfigKeys = map[string]bool{
	"key":         true,
	"Key":         true, // Server.Key（README 大写形式）
	"ProviderKey": true,
	"token":       true, // OnlineSearch.github.token
	"api_key":     true, // OnlineSearch.tavily.api_key
}

// maskSecret 把密钥值脱敏为前若干字符 + "***"。短值全掩码。
func maskSecret(v string) string {
	if len(v) <= 4 {
		return "***"
	}
	return v[:4] + "***"
}

// ConfigNode 是配置树中的一个节点。Key 为 JSON 字段名（服务端硬编码名称）
// 或数组元素索引字符串；Path 为从根到本节点的字段路径片段（根节点 Path 为空、
// Key 为空）；Parent 指向父节点（根为 nil）。
type ConfigNode struct {
	Key       string
	Path      []string
	Kind      ConfigKind
	Sensitive bool
	Parent    *ConfigNode
	Children  []*ConfigNode
	Str       string
	Num       float64
	Bool      bool
	// Pending 表示本地配置（/plugins）中新增但尚未写回的插件条目：条目加入
	// 配置树（用于展示与编辑）但不参与持久化，直到其任一字段被编辑时清空
	// 该标记并随整体数组写回——避免仅按一次 Enter 就把空配置写入 config.json。
	Pending bool
}

// DisplayKey 返回该键在界面上的显示名：数组元素显示位置 "[i]"；其余键优先
// 取翻译表（configKeyLabels），未收录的显示原始字段名。中文标签按当前语言
// 翻译（渲染时调用，切换语言即时生效）。
func (n *ConfigNode) DisplayKey() string {
	if n.Parent != nil && n.Parent.Kind == ConfigArray {
		return "[" + n.Key + "]"
	}
	if label, ok := configKeyLabels[n.Key]; ok {
		return i18n.T(label)
	}
	return n.Key
}

// ModelPreview 返回该节点是否为 Model.Models 集合下的模型项，及其 ModelName
// 值（用于 Models 集合页行尾的灰色预览）。非模型项或 ModelName 为空时
// ok=false。ModelName 可能是字符串或 null（新增未赋值），只有非空字符串才算预览。
func (n *ConfigNode) ModelPreview() (name string, ok bool) {
	p := n.Parent
	if p == nil || p.Key != "Models" || p.Parent == nil || p.Parent.Key != "Model" {
		return "", false
	}
	for _, c := range n.Children {
		if c.Key == "ModelName" && c.Kind == ConfigString && c.Str != "" {
			return c.Str, true
		}
	}
	return "", false
}

// modelRefKeys 是配置中"选择模型"的字段名：其值指向 Model.Models 中的某个
// 模型（键为模型 ID，通常是整数字符串），如 Agent.SummaryModel、Agent.TitleModel、
// Agent.Agents.*.AgentModel、Model.DefaultModelID、Context.EmbeddingModelID 与
// Context.SearchSummaryModel。编辑器在这些键的行尾以灰字提示被引用模型的名称，
// 便于确认当前指向的是哪个模型（见 ConfigEditor.ModelRefPreview）。
var modelRefKeys = map[string]bool{
	"DefaultModelID":     true,
	"SummaryModel":       true,
	"TitleModel":         true,
	"AgentModel":         true,
	"EmbeddingModelID":   true,
	"SearchSummaryModel": true,
}

// modelEntries 返回配置中 Model.Models 的模型项；集合缺失（或类型不符）时返回 nil。
func (ed *ConfigEditor) modelEntries() []*ConfigNode {
	if ed.Root == nil {
		return nil
	}
	for _, c := range ed.Root.Children {
		if c.Key != "Model" || c.Kind != ConfigObject {
			continue
		}
		for _, m := range c.Children {
			if m.Key == "Models" && m.Kind == ConfigObject {
				return m.Children
			}
		}
	}
	return nil
}

// modelEntryNames 返回模型项的显示名（ModelName）与供应商处的模型 ID（ModelID）。
// 两项都可能是空串（新增未赋值）或非字符串（null），非字符串按空串处理。
func modelEntryNames(n *ConfigNode) (name, id string) {
	for _, c := range n.Children {
		if c.Kind != ConfigString {
			continue
		}
		switch c.Key {
		case "ModelName":
			name = c.Str
		case "ModelID":
			id = c.Str
		}
	}
	return name, id
}

// modelRefValue 返回"选择模型"的键节点当前的引用值文本：数字按整数文本
// （Models 的键是整数字符串，避免 1 显示成 "1.000000"）、字符串原样；值不是
// 标量或为空时 ok=false。
func (n *ConfigNode) modelRefValue() (string, bool) {
	switch n.Kind {
	case ConfigNumber:
		return strconv.FormatFloat(n.Num, 'f', -1, 64), true
	case ConfigString:
		if n.Str == "" {
			return "", false
		}
		return n.Str, true
	}
	return "", false
}

// ModelRefPreview 返回该节点是否为"选择模型"的键，以及其值指向的模型名称
// （用于行尾的灰色提示）。引用值先按 Models 的键（模型 ID）匹配，未命中再按
// 模型条目的 ModelID 匹配；值不是标量、引用不到模型、或模型没有名称也没有
// ModelID 时 ok=false（不显示提示）。
func (ed *ConfigEditor) ModelRefPreview(n *ConfigNode) (string, bool) {
	if n == nil || !modelRefKeys[n.Key] {
		return "", false
	}
	ref, ok := n.modelRefValue()
	if !ok {
		return "", false
	}
	entries := ed.modelEntries()
	for _, e := range entries {
		if e.Key == ref {
			// 键命中：名称缺失时不再退回按 ModelID 匹配，避免提示到别的模型。
			return modelEntryDisplayName(e)
		}
	}
	for _, e := range entries {
		if _, id := modelEntryNames(e); id == ref {
			return modelEntryDisplayName(e)
		}
	}
	return "", false
}

// modelEntryDisplayName 返回模型项用于行尾提示的名称：优先 ModelName，
// 为空时退回 ModelID；两者都为空时 ok=false。
func modelEntryDisplayName(n *ConfigNode) (string, bool) {
	name, id := modelEntryNames(n)
	if name != "" {
		return name, true
	}
	if id != "" {
		return id, true
	}
	return "", false
}

// ModelPickOption 是"选择模型"的键在选择框里的候选项，直接取自配置文档的
// Model.Models。与 /model 的候选列表不同：这里忽略 Hide（隐藏模型同样列出，
// 只加标注不隐藏），也不按 Type 过滤——所有类型的模型（LLM / embedding /
// rerank）都会出现。
type ModelPickOption struct {
	Key  string // Model.Models 的键，即写回配置的引用值
	Name string // 显示名：ModelName，为空退回 ModelID，再为空退回键
	ID   string // ModelID（供应商处的模型 ID）
	Type string // Type（""=LLM、embedding、rerank）
	Hide bool   // Hide：在 /model 等按 Hide 过滤的入口不出现
}

// modelEntryType 返回模型项的 Type（非字符串或缺失时为空串）。
func modelEntryType(n *ConfigNode) string {
	for _, c := range n.Children {
		if c.Key == "Type" && c.Kind == ConfigString {
			return c.Str
		}
	}
	return ""
}

// modelEntryHidden 返回模型项的 Hide 标记（缺失或非布尔时为 false）。
func modelEntryHidden(n *ConfigNode) bool {
	for _, c := range n.Children {
		if c.Key == "Hide" && c.Kind == ConfigBool {
			return c.Bool
		}
	}
	return false
}

// ModelPickOptions 返回配置中全部模型的候选列表（顺序与 Models 集合页一致：
// 数字键按数值升序）。列表为空表示配置里没有可用模型。
func (ed *ConfigEditor) ModelPickOptions() []ModelPickOption {
	entries := ed.modelEntries()
	out := make([]ModelPickOption, 0, len(entries))
	for _, e := range entries {
		name, id := modelEntryNames(e)
		opt := ModelPickOption{Key: e.Key, Name: name, ID: id, Type: modelEntryType(e), Hide: modelEntryHidden(e)}
		if opt.Name == "" {
			opt.Name = id
		}
		if opt.Name == "" {
			opt.Name = e.Key
		}
		out = append(out, opt)
	}
	return out
}

// CanPickModel 报告该节点是否可以用选择框改值：它是"选择模型"的键、当前值可
// 作为引用值（数字/字符串/null），且配置的 Model.Models 里至少有一个模型。
// 不满足时调用方退回手工输入（见 BeginEdit）。
func (ed *ConfigEditor) CanPickModel(n *ConfigNode) bool {
	if n == nil || !modelRefKeys[n.Key] {
		return false
	}
	switch n.Kind {
	case ConfigNumber, ConfigString, ConfigNull:
	default:
		return false
	}
	return len(ed.modelEntries()) > 0
}

// BeginModelPick 为当前选中行打开模型选择框，选中项初始化为该键当前引用的
// 模型（按键或 ModelID 匹配；引用不到时停在首行）。不可选择时返回 false。
func (ed *ConfigEditor) BeginModelPick() bool {
	n := ed.SelectedNode()
	if !ed.CanPickModel(n) {
		return false
	}
	opts := ed.ModelPickOptions()
	ed.PickNode = n
	ed.PickOptions = opts
	ed.PickSelected = 0
	if ref, ok := n.modelRefValue(); ok {
		for i, o := range opts {
			if o.Key == ref || o.ID == ref {
				ed.PickSelected = i
				break
			}
		}
	}
	ed.PickingModel = true
	return true
}

// PickMove 上下移动选择框（带环绕）。
func (ed *ConfigEditor) PickMove(delta int) {
	n := len(ed.PickOptions)
	if n == 0 {
		return
	}
	ed.PickSelected = (ed.PickSelected + delta + n) % n
}

// CancelModelPick 关闭选择框且不写回（被编辑的键保持原值）。
func (ed *ConfigEditor) CancelModelPick() {
	ed.PickingModel = false
	ed.PickNode = nil
	ed.PickOptions = nil
	ed.PickSelected = 0
}

// CommitModelPick 关闭选择框并把选中模型的键写入被编辑的键节点，返回写回
// patch。值的类型沿用该字段原有的类型（数字字段写数字、字符串字段写字符串）；
// 原值为 null（未赋值）时按键的形状推断，与 CommitEdit 对 null 的处理一致。
// 模型键不是数字时写字符串，避免写回非法数字。
func (ed *ConfigEditor) CommitModelPick() (json.RawMessage, bool) {
	if !ed.PickingModel || ed.PickNode == nil || len(ed.PickOptions) == 0 {
		return nil, false
	}
	idx := ed.PickSelected
	if idx < 0 || idx >= len(ed.PickOptions) {
		idx = 0
	}
	key := ed.PickOptions[idx].Key
	n := ed.PickNode
	num, err := strconv.Atoi(key)
	switch n.Kind {
	case ConfigString:
		n.Str = key
	case ConfigNumber:
		if err == nil {
			n.Num = float64(num)
		} else {
			n.Kind = ConfigString
			n.Str = key
		}
	default: // ConfigNull：未赋值，按键的形状推断
		if err == nil {
			n.Kind = ConfigNumber
			n.Num = float64(num)
		} else {
			n.Kind = ConfigString
			n.Str = key
		}
	}
	patch := ed.patchForNode(n, n.AsValue())
	ed.CancelModelPick()
	return patch, true
}

// buildConfigNode 从解码后的 JSON 值递归构建节点。根节点 key 为空、parent 为 nil。
func buildConfigNode(key string, path []string, parent *ConfigNode, v any) *ConfigNode {
	n := &ConfigNode{Key: key, Path: append([]string(nil), path...), Parent: parent}
	switch val := v.(type) {
	case map[string]any:
		n.Kind = ConfigObject
		for k := range val {
			if k == "$schema" {
				continue // $schema 是 schema 元数据，不参与配置编辑（隐藏）。
			}
			n.Children = append(n.Children, buildConfigNode(k, append(n.Path, k), n, val[k]))
		}
	case []any:
		n.Kind = ConfigArray
		for i, item := range val {
			ik := strconv.Itoa(i)
			n.Children = append(n.Children, buildConfigNode(ik, append(n.Path, ik), n, item))
		}
	case string:
		n.Kind = ConfigString
		n.Str = val
		n.Sensitive = sensitiveConfigKeys[key]
	case float64:
		n.Kind = ConfigNumber
		n.Num = val
	case int, int8, int16, int32, int64:
		// json.Unmarshal 产生 float64；但新增项（AddModelsItem/ConfirmAddKey）
		// 直接构造 map[string]any 时数字是 Go int，需一并识别为数字，
		// 否则会落入 default 变成 ConfigNull（表现为新建内容显示 null）。
		n.Kind = ConfigNumber
		n.Num = float64(reflect.ValueOf(val).Int())
	case uint, uint8, uint16, uint32, uint64:
		n.Kind = ConfigNumber
		n.Num = float64(reflect.ValueOf(val).Uint())
	case bool:
		n.Kind = ConfigBool
		n.Bool = val
	default:
		n.Kind = ConfigNull
	}
	return n
}

// configNodeLess 定义配置页面的展示顺序：
//  1. 有层叠菜单的容器（对象/数组，可进入子页）排在标量之前；
//  2. 组内按翻译后的显示名（DisplayKey）不区分大小写字典序；
//  3. 数字键（Models / Agents 的数字 ID）按数值升序并排在其它键之前，
//     避免 2 排到 10 后面。
func configNodeLess(a, b *ConfigNode) bool {
	aMenu := a.Kind == ConfigObject || a.Kind == ConfigArray
	bMenu := b.Kind == ConfigObject || b.Kind == ConfigArray
	if aMenu != bMenu {
		return aMenu
	}
	ai, aErr := strconv.Atoi(a.Key)
	bi, bErr := strconv.Atoi(b.Key)
	aNum, bNum := aErr == nil, bErr == nil
	if aNum && bNum {
		return ai < bi
	}
	if aNum != bNum {
		return aNum
	}
	an, bn := strings.ToLower(a.DisplayKey()), strings.ToLower(b.DisplayKey())
	if an != bn {
		return an < bn
	}
	return a.Key < b.Key
}

// sortNodeChildren 递归按展示顺序排序所有对象页的子项。数组保持元素原有
// 顺序（Phrases、Args、Hooks 命令与 plugins 都是有序列表），只递归处理元素
// 内部的字段。排序依赖翻译后的显示名，因此界面语言变化时需要重跑。
func sortNodeChildren(n *ConfigNode) {
	if n == nil {
		return
	}
	if n.Kind == ConfigObject {
		sort.SliceStable(n.Children, func(i, j int) bool {
			return configNodeLess(n.Children[i], n.Children[j])
		})
	}
	for _, c := range n.Children {
		sortNodeChildren(c)
	}
}

// applyOrder 立即按当前界面语言重排整棵配置树（只影响展示顺序，不影响写回）。
func (ed *ConfigEditor) applyOrder() {
	sortNodeChildren(ed.Root)
}

// ensureOrder 在界面语言变化后重新排序：字段顺序取决于翻译后的显示名，
// 切换语言后需要按新文案重排。
func (ed *ConfigEditor) ensureOrder() {
	l := i18n.Current()
	if ed.sortLang == l {
		return
	}
	ed.sortLang = l
	ed.applyOrder()
}

// IsLocalConfig 报告该编辑器编辑的是本地 config.json（/plugins）而非服务端
// 配置。本地配置的根页支持直接新增 plugins 段。
func (ed *ConfigEditor) IsLocalConfig() bool { return ed.isLocalConfig }

// HasPluginsArray 报告本地配置根下是否存在可编辑的 plugins 数组（缺失或为
// null 等非数组值时返回 false，此时根页提供「(新增)」入口来新建该段）。
func (ed *ConfigEditor) HasPluginsArray() bool {
	if ed.Root == nil {
		return false
	}
	for _, c := range ed.Root.Children {
		if c.Key == "plugins" && c.Kind == ConfigArray {
			return true
		}
	}
	return false
}

// AsValue 返回节点作为 JSON 值的表示（供序列化 patch）。
func (n *ConfigNode) AsValue() any {
	switch n.Kind {
	case ConfigObject:
		m := make(map[string]any, len(n.Children))
		for _, c := range n.Children {
			m[c.Key] = c.AsValue()
		}
		return m
	case ConfigArray:
		out := make([]any, 0, len(n.Children))
		for _, c := range n.Children {
			out = append(out, c.AsValue())
		}
		return out
	case ConfigString:
		return n.Str
	case ConfigNumber:
		return n.Num
	case ConfigBool:
		return n.Bool
	default:
		return nil
	}
}

// nodePatch 构造把 path 指向的字段设为 val 的部分更新 JSON。
// 例如 path=["Model","DefaultModelID"]、val=1 → {"Model":{"DefaultModelID":1}}。
func nodePatch(path []string, val any) json.RawMessage {
	if len(path) == 0 {
		b, _ := json.Marshal(val)
		return b
	}
	var build func(i int) any
	build = func(i int) any {
		if i == len(path)-1 {
			return map[string]any{path[i]: val}
		}
		return map[string]any{path[i]: build(i + 1)}
	}
	b, _ := json.Marshal(build(0))
	return b
}

// ConfigEditor 是配置树编辑器状态（/server 服务端配置弹窗与 /plugins 本地
// config.json 弹窗共用）。采用子页面导航：每次只展示一个集合（对象/数组）的
// 直接子项作为一页，Stack 记录从根到当前页面的路径，Enter 进入子页面、
// Back 返回上一页。编辑即自动保存：每次修改后调用方构造 patch 并写回。
type ConfigEditor struct {
	Root     *ConfigNode
	Stack    []*ConfigNode // 导航栈；Stack[0] 恒为根对象
	EntryIdx []int         // 与 Stack 平行：进入该层时父层选中行索引
	Selected int           // 当前页面内的选中行索引

	Editing   bool
	EditNode  *ConfigNode
	EditInput *widget.InputBuffer

	AddingKey bool
	AddInput  *widget.InputBuffer

	RenamingKey bool
	RenameInput *widget.InputBuffer
	RenameNode  *ConfigNode
	CopyingKey  bool
	CopyInput   *widget.InputBuffer
	CopyNode    *ConfigNode

	// FullscreenEdit 表示当前值编辑由全屏规则 IDE 承担（AutoApprove /
	// AutoReject 表达式）。Editing/EditNode/EditInput 与普通值编辑相同，
	// 只是视图与按键处理换成带行号、高亮和文档栏的编辑器。
	FullscreenEdit bool
	// EditDiag 是全屏规则编辑器当前的编译诊断（nil 表示语法与名称检查
	// 通过）。由 RefreshRuleDiag 在打开编辑器与每次按键后更新。
	EditDiag *exprcheck.Diagnostic
	// RuleSaveConfirm 表示规则有编译错误时用户按了 Ctrl+S，IDE 底栏提示
	// "Enter 仍要保存 / Esc 继续编辑"。Enter（或再次 Ctrl+S）确认写回，
	// Esc 返回编辑，其它按键取消确认后照常编辑。
	RuleSaveConfirm bool

	// RuleComplete* 是规则编辑器的下拉补全状态：是否展开、候选、选中项与
	// 接受时替换的起始位置（当前行的 rune 下标）。候选由 RefreshRuleComplete
	// 依据光标前的标识符 / 点号上下文重新计算。
	RuleCompleteOpen  bool
	RuleCompleteItems []RuleCompletion
	RuleCompleteSel   int
	RuleCompleteStart int

	// PickingModel 表示正在用选择框为"选择模型"的键挑模型（见 BeginModelPick）：
	// 候选项直接取自配置的 Model.Models，忽略 Hide 与 Type。PickNode 是被编辑
	// 的键节点，PickSelected 是选择框当前选中行。
	PickingModel bool
	PickNode     *ConfigNode
	PickOptions  []ModelPickOption
	PickSelected int

	// Saving 表示配置写回（config/set）与随后的全量重载（config/get）进行中。
	// 期间阻塞新的改动，界面底部显示"保存中…"，直到重载完成解除。
	Saving bool

	// isLocalConfig 表示编辑的是本地 config.json（/plugins）而非服务端配置。
	// 用于根页新增 plugins 段、plugins 数组整体替换写回与 pending 延迟写回等
	// 本地配置特有的语义。
	isLocalConfig bool

	// sortLang 是当前字段顺序所用的界面语言：展示顺序按翻译后的显示名排序，
	// 语言切换后由 ensureOrder 重新排序。
	sortLang i18n.Lang
}

// NewConfigEditor 从 config/get 的完整配置 JSON 构建配置编辑器。
func NewConfigEditor(raw json.RawMessage) *ConfigEditor {
	var root any
	if err := json.Unmarshal(raw, &root); err != nil || root == nil {
		root = map[string]any{}
	}
	ed := &ConfigEditor{Root: buildConfigNode("", nil, nil, root)}
	ed.Stack = []*ConfigNode{ed.Root}
	ed.applyOrder()
	ed.sortLang = i18n.Current()
	return ed
}

// Current 返回当前页面所属的集合节点（对象或数组）。
func (ed *ConfigEditor) Current() *ConfigNode {
	return ed.Stack[len(ed.Stack)-1]
}

// CurrentChildren 返回当前页面的行（当前集合节点的直接子项）。界面语言变化
// 后先按新的显示名重排，保证行序与展示文案一致。
func (ed *ConfigEditor) CurrentChildren() []*ConfigNode {
	ed.ensureOrder()
	return ed.Current().Children
}

// Crumb 返回从根到当前页面的面包屑片段（根显示 "Config"）。进入数组后
// 片段为位置 "[i]"。
func (ed *ConfigEditor) Crumb() []string {
	out := make([]string, 0, len(ed.Stack))
	out = append(out, "Config")
	for i := 1; i < len(ed.Stack); i++ {
		out = append(out, ed.Stack[i].DisplayKey())
	}
	return out
}

// SelectedNode 返回当前页面选中的行；页面为空时返回 nil。
func (ed *ConfigEditor) SelectedNode() *ConfigNode {
	children := ed.CurrentChildren()
	if ed.Selected < 0 || ed.Selected >= len(children) {
		return nil
	}
	return children[ed.Selected]
}

// Move 上下移动当前页面选中行（带环绕）。「(新增)」/「(删除该项)」都是普通
// 可选行，参与同一环绕。
func (ed *ConfigEditor) Move(delta int) {
	n := ed.RowCount()
	if n == 0 {
		return
	}
	ed.Selected = (ed.Selected + delta + n) % n
}

// CanAdd 报告当前页面（集合）是否允许新增条目。开放的集合：Model.Models
// （模型集合，键为数字字符串）、Agent.Agents（子代理集合，键为名称）与
// Context.LSP.LanguageServers（语言服务器集合，键为文件扩展名），以及
// Context.Phrase.Phrases（短语数组，直接追加元素）与本地配置的 plugins
// 数组（本地插件，/plugins 弹窗）。本地配置根页且尚无 plugins 段时也允许
// 新增——直接创建 plugins 数组并追加首条目（见 AddPluginsArray），使无插件
// 配置也能进入插件管理而不凭空生成空段。
func (ed *ConfigEditor) CanAdd() bool {
	n := ed.Current()
	if n == nil {
		return false
	}
	switch n.Kind {
	case ConfigObject:
		// 本地配置（/plugins）根页且尚无 plugins 数组（缺失或为 null 等非数组值）。
		if ed.isLocalConfig && n.Parent == nil && !ed.HasPluginsArray() {
			return true
		}
		switch n.Key {
		case "Models":
			return n.Parent != nil && n.Parent.Key == "Model"
		case "Agents":
			return n.Parent != nil && n.Parent.Key == "Agent"
		case "LanguageServers":
			return n.Parent != nil && n.Parent.Key == "LSP"
		case "TerminalEnvs":
			return n.Parent != nil && n.Parent.Key == "Agent"
		case "RewriteHeaders":
			return n.Parent != nil && n.Parent.Key == "Fetch"
		default:
			// URL patterns and their nested header maps are both editable maps.
			return n.Parent != nil && (n.Parent.Key == "RewriteHeaders" ||
				(n.Parent.Parent != nil && n.Parent.Parent.Key == "RewriteHeaders"))
		}
	case ConfigArray:
		return n.Key == "plugins" ||
			(n.Key == "Phrases" && n.Parent != nil && n.Parent.Key == "Phrase") ||
			isHooksEventArray(n)
	}
	return false
}

// IsModels 报告当前页面是否为 Model.Models（数字键的模型集合）。
func (ed *ConfigEditor) IsModels() bool {
	n := ed.Current()
	return n != nil && n.Key == "Models" && n.Parent != nil && n.Parent.Key == "Model"
}

// CanDelete 报告当前页面是否提供「(删除该项)」行：当前页面是单个模型项
// （Model.Models.*）、子代理项（Agent.Agents.*）、语言服务器项
// （Context.LSP.LanguageServers.*）、短语项（Context.Phrase.Phrases[*]）
// 或本地插件项（plugins[*]）的子页时，可删除该项本身。
func (ed *ConfigEditor) CanDelete() bool {
	n := ed.Current()
	if n == nil {
		return false
	}
	p := n.Parent
	if p == nil {
		return false
	}
	return (p.Key == "Models" && p.Parent != nil && p.Parent.Key == "Model") ||
		(p.Key == "Agents" && p.Parent != nil && p.Parent.Key == "Agent") ||
		(p.Key == "LanguageServers" && p.Parent != nil && p.Parent.Key == "LSP") ||
		(p.Key == "Phrases" && p.Kind == ConfigArray && p.Parent != nil && p.Parent.Key == "Phrase") ||
		(p.Key == "plugins" && p.Kind == ConfigArray) ||
		(p.Key == "RewriteHeaders") ||
		(p.Parent != nil && p.Parent.Key == "RewriteHeaders")
}

// AddRowIndex 返回「(新增)」行的行索引；当前页面不允许新增时返回 -1。
func (ed *ConfigEditor) AddRowIndex() int {
	if ed.CanAdd() {
		return len(ed.CurrentChildren())
	}
	return -1
}

// DelRowIndex 返回「(删除该项)」行的行索引；当前页面不可删除时返回 -1。
// 删除行排在所有普通行之后（「(新增)」行之后，若两者都存在）。
func (ed *ConfigEditor) DelRowIndex() int {
	if !ed.CanDelete() {
		return -1
	}
	idx := len(ed.CurrentChildren())
	if ed.CanAdd() {
		idx++
	}
	if ed.CanCopy() {
		idx++
	}
	if ed.CanRename() {
		idx++
	}
	return idx
}

// OnAddRow 报告选中行是否为末尾的「(新增)」行。
func (ed *ConfigEditor) OnAddRow() bool {
	return ed.Selected == ed.AddRowIndex()
}

// OnDeleteRow 报告选中行是否为末尾的「(删除该项)」行。
func (ed *ConfigEditor) OnDeleteRow() bool {
	return ed.Selected == ed.DelRowIndex()
}

// CanRename reports whether the current child entry supports key renaming.
func (ed *ConfigEditor) CanRename() bool {
	n := ed.Current()
	if n == nil || n.Parent == nil || n.Parent.Kind != ConfigObject {
		return false
	}
	p := n.Parent
	return (p.Key == "Models" && p.Parent != nil && p.Parent.Key == "Model") ||
		(p.Key == "Agents" && p.Parent != nil && p.Parent.Key == "Agent") ||
		p.Key == "TerminalEnvs" || p.Key == "RewriteHeaders" ||
		(p.Parent != nil && p.Parent.Key == "RewriteHeaders")
}

func (ed *ConfigEditor) RenameRowIndex() int {
	if !ed.CanRename() {
		return -1
	}
	idx := len(ed.CurrentChildren())
	if ed.CanAdd() {
		idx++
	}
	if ed.CanCopy() {
		idx++
	}
	return idx
}

func (ed *ConfigEditor) OnRenameRow() bool { return ed.Selected == ed.RenameRowIndex() }

// BeginRenameKey starts editing the selected map key.
func (ed *ConfigEditor) BeginRenameKey() bool {
	if !ed.CanRename() {
		return false
	}
	n := ed.Current()
	ed.RenameNode = n
	ed.RenamingKey = true
	ed.RenameInput = inputFromString(n.Key)
	return true
}

// CancelRenameKey cancels key editing.
func (ed *ConfigEditor) CancelRenameKey() {
	ed.RenamingKey = false
	ed.RenameNode = nil
}

// ConfirmRenameKey returns a delete-old/add-new patch.
func (ed *ConfigEditor) ConfirmRenameKey() (json.RawMessage, bool, string) {
	if !ed.RenamingKey || ed.RenameNode == nil {
		return nil, false, ""
	}
	key := ed.RenameInput.Text()
	if key == "" {
		return nil, false, i18n.T("键名不能为空")
	}
	n := ed.RenameNode
	if key == n.Key {
		ed.CancelRenameKey()
		return nil, false, ""
	}
	for _, c := range n.Parent.Children {
		if c != n && c.Key == key {
			return nil, false, i18n.T("键名已存在")
		}
	}
	value := n.AsValue()
	deleteValue := map[string]any{n.Key: nil}
	deleteValue[key] = value
	n.Key = key
	n.Path[len(n.Path)-1] = key
	ed.applyOrder()
	ed.CancelRenameKey()
	return nodePatch(n.Parent.Path, deleteValue), true, ""
}

func (ed *ConfigEditor) CanCopy() bool {
	n := ed.Current()
	if n == nil || n.Parent == nil || n.Parent.Kind != ConfigObject {
		return false
	}
	p := n.Parent
	return (p.Key == "Models" && p.Parent != nil && p.Parent.Key == "Model") ||
		(p.Key == "Agents" && p.Parent != nil && p.Parent.Key == "Agent") ||
		p.Key == "TerminalEnvs" || p.Key == "RewriteHeaders" ||
		(p.Parent != nil && p.Parent.Key == "RewriteHeaders")
}

// OnCopyRow reports whether the copy action row is selected.
func (ed *ConfigEditor) OnCopyRow() bool {
	return ed.Selected == ed.CopyRowIndex()
}

// CopyRowIndex 返回「(复制)」行索引。
func (ed *ConfigEditor) CopyRowIndex() int {
	if !ed.CanCopy() {
		return -1
	}
	idx := len(ed.CurrentChildren())
	if ed.CanAdd() {
		idx++
	}
	return idx
}

// RowCount 返回当前页面的总行数（含新增、复制、删除操作行）。
func (ed *ConfigEditor) RowCount() int {
	n := len(ed.CurrentChildren())
	if ed.AddRowIndex() >= 0 {
		n++
	}
	if ed.CopyRowIndex() >= 0 {
		n++
	}
	if ed.RenameRowIndex() >= 0 {
		n++
	}
	if ed.DelRowIndex() >= 0 {
		n++
	}
	return n
}

// BeginCopyKey starts copying the selected map entry and asks for its new key.
func (ed *ConfigEditor) BeginCopyKey() bool {
	if !ed.CanCopy() {
		return false
	}
	n := ed.Current()
	if n == nil || n.Parent == nil {
		return false
	}
	ed.CopyNode = n
	ed.CopyingKey = true
	ed.CopyInput = widget.NewInputBuffer()
	return true
}

func (ed *ConfigEditor) CancelCopyKey() {
	ed.CopyingKey = false
	ed.CopyNode = nil
}

// ConfirmCopyKey duplicates the selected entry under the user-provided key.
func (ed *ConfigEditor) ConfirmCopyKey() (json.RawMessage, bool, string) {
	if !ed.CopyingKey || ed.CopyNode == nil {
		return nil, false, ""
	}
	key := ed.CopyInput.Text()
	if key == "" {
		return nil, false, i18n.T("键名不能为空")
	}
	n := ed.CopyNode
	for _, c := range n.Parent.Children {
		if c.Key == key {
			return nil, false, i18n.T("键名已存在")
		}
	}
	value := n.AsValue()
	n.Parent.Children = append(n.Parent.Children, buildConfigNode(key, append(n.Parent.Path, key), n.Parent, value))
	ed.applyOrder()
	ed.CancelCopyKey()
	return nodePatch(n.Parent.Path, map[string]any{key: value}), true, ""
}

// Enter 进入当前选中行（对象/数组）的子页面，返回是否进入。标量行不动作。
func (ed *ConfigEditor) Enter() bool {
	n := ed.SelectedNode()
	if n == nil {
		return false
	}
	// Key actions live on the entry's own page. Scalar map entries need an
	// empty page too, so copy/rename/delete remain available for env/header keys.
	if n.Kind != ConfigObject && n.Kind != ConfigArray &&
		!ed.CanCopy() && !ed.CanRename() && !ed.CanDelete() {
		return false
	}
	ed.EntryIdx = append(ed.EntryIdx, ed.Selected)
	ed.Stack = append(ed.Stack, n)
	ed.Selected = 0
	return true
}

// Back 返回上一页，恢复进入时的选中行。已在根页面时返回 false。
func (ed *ConfigEditor) Back() bool {
	if len(ed.Stack) <= 1 {
		return false
	}
	ed.Stack = ed.Stack[:len(ed.Stack)-1]
	ed.Selected = ed.EntryIdx[len(ed.EntryIdx)-1]
	ed.EntryIdx = ed.EntryIdx[:len(ed.EntryIdx)-1]
	return true
}

// ValueText 返回节点的值显示文本。敏感字符串脱敏为前几字符 + "***"；
// 对象/数组由 view 用箭头指示可进入，返回空串（不展示子项数量）。
func (n *ConfigNode) ValueText() string {
	switch n.Kind {
	case ConfigObject, ConfigArray:
		return ""
	case ConfigString:
		if n.Sensitive {
			return maskSecret(n.Str)
		}
		return strconv.Quote(n.Str)
	case ConfigNumber:
		return strconv.FormatFloat(n.Num, 'f', -1, 64)
	case ConfigBool:
		return strconv.FormatBool(n.Bool)
	default:
		return "null"
	}
}

// ToggleBool 切换布尔叶子节点并返回写回 patch。
func (ed *ConfigEditor) ToggleBool() json.RawMessage {
	n := ed.SelectedNode()
	if n == nil || n.Kind != ConfigBool {
		return nil
	}
	n.Bool = !n.Bool
	return ed.patchForNode(n, n.Bool)
}

// patchForNode 返回把节点 n 的修改写回所需的 patch。
//
// 若 n 位于某数组祖先内（如 Context.Phrase.Phrases[*].Short 或字符串数组
// Args[*]），服务端对数组字段是整体替换语义，按字段路径构造的局部 patch
// （{"Phrases":{"0":{...}}}）会把数组段变成 map，服务端 applyPatch 类型不匹配
// 保存失败。因此必须整体替换最近的数组祖先（内含 n 的全部兄弟元素）。
// 否则按字段路径局部 patch（map 集合与 struct 字段均可局部更新）。
//
// 本地配置（/plugins）的 plugins 数组同理：其子树内（含条目内的 args/env
// 数组）任何编辑都写回整个 plugins 数组，且过滤尚未写回的 pending 空条目，
// 避免按字段路径的局部 patch 被 mergeJSON 误判为 map、以及把空配置持久化。
func (ed *ConfigEditor) patchForNode(n *ConfigNode, val any) json.RawMessage {
	for a := n.Parent; a != nil; a = a.Parent {
		if a.Kind == ConfigArray && ed.isLocalConfig && a.Key == "plugins" {
			ed.clearPendingEntry(n)
			return nodePatch(a.Path, ed.pluginsArrayValue(a))
		}
	}
	for a := n.Parent; a != nil; a = a.Parent {
		if a.Kind == ConfigArray {
			return nodePatch(a.Path, a.AsValue())
		}
	}
	return nodePatch(n.Path, val)
}

// pluginsArrayValue 返回 plugins 数组的 JSON 值，排除尚未写回的 pending 条目
// （新增后未编辑任何字段的空条目），避免把空配置持久化到 config.json。
func (ed *ConfigEditor) pluginsArrayValue(a *ConfigNode) any {
	out := make([]any, 0, len(a.Children))
	for _, c := range a.Children {
		if c.Pending {
			continue
		}
		out = append(out, c.AsValue())
	}
	return out
}

// clearPendingEntry 清除包含 n 的 plugins 数组条目的 pending 标记：编辑该条目
// 任一字段即视为提交，此后随整体数组写回。非 plugins 子树内调用为无操作。
func (ed *ConfigEditor) clearPendingEntry(n *ConfigNode) {
	for a := n; a != nil; a = a.Parent {
		if a.Parent != nil && a.Parent.Kind == ConfigArray && a.Parent.Key == "plugins" {
			a.Pending = false
			return
		}
	}
}

// BeginEdit 进入当前标量节点的值编辑模式。敏感字段输入框初始为空
// （展示已脱敏，编辑需重新输入完整值）。
func (ed *ConfigEditor) BeginEdit() {
	n := ed.SelectedNode()
	if n == nil {
		return
	}
	switch n.Kind {
	case ConfigString, ConfigNumber, ConfigNull:
		// 支持编辑
	default:
		return
	}
	ed.EditNode = n
	ed.Editing = true
	if ed.EditInput == nil {
		ed.EditInput = widget.NewInputBuffer()
	}
	ed.EditInput.Clear()
	if n.Kind != ConfigNull && !n.Sensitive {
		if n.Kind == ConfigString {
			ed.EditInput = inputFromString(n.Str)
		} else {
			ed.EditInput = inputFromString(strconv.FormatFloat(n.Num, 'f', -1, 64))
		}
	}
}

// inputFromString 构造预填文本的输入缓冲。
func inputFromString(s string) *widget.InputBuffer {
	b := widget.NewInputBuffer()
	b.Lines = widget.SplitLines(s)
	b.CY = len(b.Lines) - 1
	b.CX = len(b.Lines[b.CY])
	return b
}

// IsRuleExprNode 报告节点是否是自动审批/拒绝规则表达式。规则是多行的
// expr-lang 表达式，用全屏 IDE 编辑比单行输入框更合适；alkaid0 的全局
// 规则（Agent.AutoApprove/AutoReject）与子代理规则（Agents.*.Auto*）同名。
func IsRuleExprNode(n *ConfigNode) bool {
	if n == nil || n.Kind != ConfigString {
		return false
	}
	return n.Key == "AutoApprove" || n.Key == "AutoReject"
}

// BeginRuleEdit 为当前规则节点打开全屏 IDE；不是规则节点时返回 false。
// 普通字段仍走 BeginEdit 的单行输入框。
func (ed *ConfigEditor) BeginRuleEdit() bool {
	n := ed.SelectedNode()
	if !IsRuleExprNode(n) {
		return false
	}
	ed.BeginEdit()
	ed.FullscreenEdit = true
	ed.RuleSaveConfirm = false
	ed.CloseRuleComplete()
	// 全屏编辑器从文件开头编辑，而不是像单行输入框那样把光标停在末尾。
	if ed.EditInput != nil {
		ed.EditInput.CY = 0
		ed.EditInput.CX = 0
	}
	ed.RefreshRuleDiag()
	return true
}

// RefreshRuleDiag 重新编译规则编辑缓冲并更新 EditDiag（nil 表示通过）。
// 只在全屏规则编辑期间生效；app 在打开编辑器与每次按键后调用。
func (ed *ConfigEditor) RefreshRuleDiag() {
	if !ed.FullscreenEdit || ed.EditInput == nil {
		ed.EditDiag = nil
		return
	}
	ed.EditDiag = exprcheck.Compile(ed.EditInput.Text())
}

// CancelEdit 取消值编辑。
func (ed *ConfigEditor) CancelEdit() {
	ed.Editing = false
	ed.EditNode = nil
	ed.FullscreenEdit = false
	ed.EditDiag = nil
	ed.RuleSaveConfirm = false
	ed.CloseRuleComplete()
}

// isStringMapEntry reports whether an editable string is a value in a map.
// Empty values in these maps are deletion requests, not persisted empty strings.
func (ed *ConfigEditor) isStringMapEntry(n *ConfigNode) bool {
	if n == nil || n.Parent == nil || n.Parent.Kind != ConfigObject {
		return false
	}
	return n.Parent.Key == "TerminalEnvs" ||
		(n.Parent.Parent != nil && n.Parent.Parent.Key == "RewriteHeaders")
}

// deleteMapEntry removes a string-valued map entry through the normal patch path.
func (ed *ConfigEditor) deleteMapEntry(n *ConfigNode) (json.RawMessage, bool, string) {
	parent := n.Parent
	for i, child := range parent.Children {
		if child == n {
			parent.Children = append(parent.Children[:i], parent.Children[i+1:]...)
			break
		}
	}
	ed.Editing = false
	ed.EditNode = nil
	return nodePatch(parent.Path, map[string]any{n.Key: nil}), true, ""
}

// CommitEdit 解析编辑输入为对应类型的值并更新节点，返回写回 patch。
// 成功时 ok=true；解析失败返回 errMsg（节点与树不变）。
func (ed *ConfigEditor) CommitEdit() (patch json.RawMessage, ok bool, errMsg string) {
	if !ed.Editing || ed.EditNode == nil {
		return nil, false, ""
	}
	text := ed.EditInput.Text()
	n := ed.EditNode
	switch n.Kind {
	case ConfigNumber:
		f, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return nil, false, i18n.T("无效数字: %s", text)
		}
		n.Num = f
	case ConfigNull:
		// null 字段没有类型信息：按输入内容推断。数字→ConfigNumber、
		// true/false→ConfigBool、否则字符串——避免把数字/布尔字段发成字符串，
		// 否则服务端 unmarshal 类型不匹配会报错（"保存失败无法写入"）。
		if f, err := strconv.ParseFloat(text, 64); err == nil {
			n.Kind = ConfigNumber
			n.Num = f
		} else if b, err := strconv.ParseBool(text); err == nil {
			n.Kind = ConfigBool
			n.Bool = b
		} else {
			n.Kind = ConfigString
			n.Str = text
		}
	default:
		// 字符串：按字符串处理。地图中的空字符串表示删除该键。
		if text == "" && ed.isStringMapEntry(n) {
			return ed.deleteMapEntry(n)
		}
		n.Kind = ConfigString
		n.Str = text
	}
	patch = ed.patchForNode(n, n.AsValue())
	ed.Editing = false
	ed.EditNode = nil
	ed.FullscreenEdit = false
	ed.EditDiag = nil
	ed.RuleSaveConfirm = false
	ed.CloseRuleComplete()
	return patch, true, ""
}

// AddModelsItem 在 Model.Models 集合页的「(新增)」行上新增一个模型。
// 键为下一个数字（现有最大数字键 + 1，首个为 "0"），加载 alkaid0 README
// 中的完整模型配置项（含默认值，-1 表示未设置），写回 patch 仅含新键。
// 新增后自动进入该模型的子页面并选中首行，便于立即编辑。
func (ed *ConfigEditor) AddModelsItem() (json.RawMessage, bool) {
	n := ed.Current()
	if n == nil || n.Key != "Models" {
		return nil, false
	}
	next := 0
	for _, c := range n.Children {
		if idx, err := strconv.Atoi(c.Key); err == nil && idx >= next {
			next = idx + 1
		}
	}
	key := strconv.Itoa(next)
	val := map[string]any{
		"ModelName":         "",
		"ModelID":           "",
		"ModelDescription":  "",
		"ModelAddPrompt":    "",
		"ModelTopP":         -1,
		"ModelTopK":         -1,
		"ModelTemperature":  -1,
		"TokenLimit":        8192,
		"ProviderURL":       "",
		"ProviderKey":       "",
		"EnableThinking":    true,
		"EnableToolCalling": false,
		"CompressSize":      128000,
		"Hide":              false,
		"Type":              "",
		"ProviderSpecificConfig": map[string]any{
			"EnableDeepseekThinking": false,
			"EnableReasoningEffort":  true,
			"EnableTopP":             false,
			"EnableTopK":             false,
			"EnableTemperature":      false,
			"EnableUsage":            true,
			"Dimension":              0,
			"ToolPromptEnhance":      "auto",
		},
	}
	child := buildConfigNode(key, append(n.Path, key), n, val)
	n.Children = append(n.Children, child)
	ed.applyOrder()
	// 自动进入新模型子页面并选中首行，便于立即编辑。
	ed.EntryIdx = append(ed.EntryIdx, ed.Selected)
	ed.Stack = append(ed.Stack, child)
	ed.Selected = 0
	patch := nodePatch(n.Path, map[string]any{key: val})
	return patch, true
}

// AddPhrasesItem 在 Context.Phrase.Phrases 数组页的「(新增)」行上追加一个短语
// 元素（{Short:"", Text:"", Desc:""}），并自动进入其子页面选中首行。数组字段
// 服务端 config/set 整体替换，返回的 patch 为整个数组（含新元素与全部兄弟元素，
// 未修改的元素按当前树序列化）。数组新增不需要键名，交互与 map 集合不同。
func (ed *ConfigEditor) AddPhrasesItem() (json.RawMessage, bool) {
	n := ed.Current()
	if n == nil || n.Kind != ConfigArray || n.Key != "Phrases" {
		return nil, false
	}
	key := strconv.Itoa(len(n.Children))
	val := map[string]any{
		"Short": "",
		"Text":  "",
		"Desc":  "",
	}
	child := buildConfigNode(key, append(n.Path, key), n, val)
	n.Children = append(n.Children, child)
	ed.applyOrder()
	// 自动进入新元素子页面并选中首行，便于立即编辑。
	ed.EntryIdx = append(ed.EntryIdx, ed.Selected)
	ed.Stack = append(ed.Stack, child)
	ed.Selected = 0
	return nodePatch(n.Path, n.AsValue()), true
}

// isHooksEventArray 报告 n 是否为服务端 Hooks 配置下的事件数组
// （Hooks.OnCronjobWakeup / OnUserMessage / OnTaskFinish，值为命令字符串）。
// 这些数组在编辑器里可直接追加命令（元素是字符串，不需要键名），与
// Context.Phrase.Phrases、本地 plugins 一样由「(新增)」行进入新增流程。
func isHooksEventArray(n *ConfigNode) bool {
	if n == nil || n.Kind != ConfigArray || n.Parent == nil || n.Parent.Key != "Hooks" {
		return false
	}
	switch n.Key {
	case "OnCronjobWakeup", "OnUserMessage", "OnTaskFinish":
		return true
	}
	return false
}

// AddHooksItem 在 Hooks 事件数组页（如 Hooks.OnUserMessage）的「(新增)」行上
// 追加一条空命令，并把选中行移到该元素上。元素是字符串、没有子页面，用户按
// Enter 即进入值编辑；新增写回后整配置重载按导航状态恢复选中行（不设
// serverCfgFocus，Focus 只会进入容器节点、对字符串元素无效）。
// 数组字段服务端 config/set 整体替换，返回的 patch 为整个数组（含新元素与
// 全部兄弟元素）。
func (ed *ConfigEditor) AddHooksItem() (json.RawMessage, bool) {
	n := ed.Current()
	if !isHooksEventArray(n) {
		return nil, false
	}
	key := strconv.Itoa(len(n.Children))
	child := buildConfigNode(key, append(n.Path, key), n, "")
	n.Children = append(n.Children, child)
	ed.Selected = len(n.Children) - 1
	return nodePatch(n.Path, n.AsValue()), true
}

// CanDeleteHook 报告当前页面是否选中了一条 Hooks 事件命令：/server 的
// Hooks.OnCronjobWakeup / OnUserMessage / OnTaskFinish 都是字符串数组，
// 元素没有子页面，删除入口放在数组页的 d 键上（见 app.configEditorKey）。
func (ed *ConfigEditor) CanDeleteHook() bool {
	if !isHooksEventArray(ed.Current()) {
		return false
	}
	n := ed.SelectedNode()
	return n != nil && n.Kind == ConfigString
}

// DeleteSelectedHook 删除当前 Hooks 事件数组页选中的命令，返回整数组写回
// patch。数组字段由服务端 config/set 整体替换；删除后重排剩余元素的 Key
// 与 Path，并把选中行收敛到相邻命令（删空时落到「(新增)」行）。
func (ed *ConfigEditor) DeleteSelectedHook() (json.RawMessage, bool) {
	n := ed.Current()
	if !isHooksEventArray(n) {
		return nil, false
	}
	idx := ed.Selected
	if idx < 0 || idx >= len(n.Children) {
		return nil, false
	}
	n.Children = append(n.Children[:idx], n.Children[idx+1:]...)
	for i, c := range n.Children {
		ik := strconv.Itoa(i)
		c.Key = ik
		setPath(c, append(append([]string(nil), n.Path...), ik))
	}
	if ed.Selected >= len(n.Children) {
		ed.Selected = len(n.Children) - 1
	}
	if ed.Selected < 0 {
		ed.Selected = 0
	}
	return nodePatch(n.Path, n.AsValue()), true
}

// AddPluginsItem 在本地配置 plugins 数组页的「(新增)」行上追加一个插件条目
// （{Name:"", Command:"", Disabled:false}），并自动进入其子页面选中首行。
// 新条目标记为 pending（尚未写回）：不立即保存，直到该条目任一字段被编辑时
// 才随整体数组写回（见 patchForNode/pluginsArrayValue）——避免仅按一次 Enter
// 就把空配置持久化到 config.json。插件改动在重启 alcoh 后生效。
func (ed *ConfigEditor) AddPluginsItem() bool {
	n := ed.Current()
	if n == nil || n.Kind != ConfigArray || n.Key != "plugins" {
		return false
	}
	key := strconv.Itoa(len(n.Children))
	val := map[string]any{
		"Name":     "",
		"Command":  "",
		"Disabled": false,
	}
	child := buildConfigNode(key, append(n.Path, key), n, val)
	child.Pending = true
	n.Children = append(n.Children, child)
	ed.applyOrder()
	// 自动进入新条目子页面并选中首行，便于立即编辑。
	ed.EntryIdx = append(ed.EntryIdx, ed.Selected)
	ed.Stack = append(ed.Stack, child)
	ed.Selected = 0
	return true
}

// AddPluginsArray 在本地配置根页「(新增)」行上新增 plugins 数组并追加首个
// 插件条目（配置中还没有 plugins 段时）。根下 plugins 键若存在但非数组
// （如 null）则替换为数组；排序保持。新条目同样标记 pending 延迟写回。
// 成功进入新条目子页面时返回 true。
func (ed *ConfigEditor) AddPluginsArray() bool {
	if ed.Root == nil || ed.Root.Kind != ConfigObject || !ed.isLocalConfig {
		return false
	}
	for i, c := range ed.Root.Children {
		if c.Key != "plugins" {
			continue
		}
		if c.Kind == ConfigArray {
			return false // 已是数组，应走 AddPluginsItem。
		}
		ed.Root.Children = append(ed.Root.Children[:i], ed.Root.Children[i+1:]...)
		break
	}
	child := buildConfigNode("plugins", []string{"plugins"}, ed.Root, []any{})
	ed.Root.Children = append(ed.Root.Children, child)
	ed.applyOrder()
	// 进入 plugins 页并追加首条目（AddPluginsItem 会继续进入该条目子页）。
	ed.Focus([]string{"plugins"})
	return ed.AddPluginsItem()
}

// BeginAddKey 进入当前集合页的新增键输入模式（「(新增)」行）。仅在 CanAdd
// 时由 app 调用；支持 Agents、LanguageServers、TerminalEnvs、RewriteHeaders
// 以及 RewriteHeaders 下的请求头 map。
func (ed *ConfigEditor) BeginAddKey() bool {
	n := ed.Current()
	if n == nil || n.Kind != ConfigObject {
		return false
	}
	ed.AddingKey = true
	if ed.AddInput == nil {
		ed.AddInput = widget.NewInputBuffer()
	}
	ed.AddInput.Clear()
	return true
}

// CancelAddKey 取消新增键输入。
func (ed *ConfigEditor) CancelAddKey() {
	ed.AddingKey = false
}

// ConfirmAddKey 用输入框文本作为新键名，在当前集合下新增条目（加载该集合的
// 默认配置项），并自动进入其子页面选中首行，返回写回 patch（该键为完整对象；
// 服务端 config/set 对 map 字段新增键）。支持 Agent.Agents（子代理，加载 README
// 完整代理配置）与 Context.LSP.LanguageServers（语言服务器，Command+Args）。
// 键名为空时返回错误。
func (ed *ConfigEditor) ConfirmAddKey() (json.RawMessage, bool, string) {
	if !ed.AddingKey {
		return nil, false, ""
	}
	n := ed.Current()
	if n == nil || n.Kind != ConfigObject {
		return nil, false, ""
	}
	key := ed.AddInput.Text()
	if key == "" {
		return nil, false, i18n.T("键名不能为空")
	}
	var val any
	// Reuse the same key-entry flow for nested maps while preserving the
	// schema's value type: environment/header entries are strings, URL patterns
	// contain header maps, and the collection itself is an object.
	switch {
	case n.Key == "TerminalEnvs":
		val = ""
	case n.Key == "RewriteHeaders":
		val = map[string]any{}
	case n.Parent != nil && n.Parent.Key == "RewriteHeaders":
		// A header name under a URL pattern maps to a string value.
		val = ""
	}
	switch n.Key {
	case "Agents":
		val = map[string]any{
			"AgentName":             "",
			"AgentDescription":      "",
			"AgentShortDescription": "",
			"AgentPrompt":           "",
			"AgentModel":            0,
			"AutoApprove":           "",
			"AutoReject":            "",
			"Color":                 map[string]any{"Red": 128, "Green": 128, "Blue": 128},
			"DisableSandbox":        false,
		}
	case "LanguageServers":
		val = map[string]any{
			"Command": "",
			"Args":    []any{},
		}
	}
	if val == nil {
		return nil, false, i18n.T("该集合不支持新增")
	}
	child := buildConfigNode(key, append(n.Path, key), n, val)
	n.Children = append(n.Children, child)
	ed.applyOrder()
	ed.AddingKey = false
	// 自动进入新代理子页面并选中首行，便于立即编辑。
	ed.EntryIdx = append(ed.EntryIdx, ed.Selected)
	ed.Stack = append(ed.Stack, child)
	ed.Selected = 0
	patch := nodePatch(n.Path, map[string]any{key: val})
	return patch, true, ""
}

// DeleteItem 删除当前页面本身（模型项、子代理项、语言服务器项或短语项），并从
// 导航栈返回其父页面。父为数组（Context.Phrase.Phrases）时整体替换写回（真删除）；
// 父为对象（Model.Models / Agent.Agents / Context.LSP.LanguageServers 均为 map）时
// 以 null 键写回——服务端 config/set 对 map 字段的 null 键会真正删除（返回的
// patch 为 {key: null}）。删除后父页面选中相邻项（被删项位置越界时 clamp 到末尾），
// 便于继续操作。
func (ed *ConfigEditor) DeleteItem() (json.RawMessage, bool) {
	n := ed.Current()
	if n == nil || n == ed.Root || n.Parent == nil {
		return nil, false
	}
	parent := n.Parent
	// 进入当前页时父页的选中行（EntryIdx 栈顶）。
	entry := 0
	if len(ed.EntryIdx) > 0 {
		entry = ed.EntryIdx[len(ed.EntryIdx)-1]
	}
	for i, c := range parent.Children {
		if c == n {
			parent.Children = append(parent.Children[:i], parent.Children[i+1:]...)
			break
		}
	}
	// 返回父页面，选中相邻项。
	ed.Stack = ed.Stack[:len(ed.Stack)-1]
	ed.EntryIdx = ed.EntryIdx[:len(ed.EntryIdx)-1]
	if entry >= len(parent.Children) {
		entry = len(parent.Children) - 1
	}
	if entry < 0 {
		entry = 0
	}
	ed.Selected = entry
	if parent.Kind == ConfigArray {
		// 数组：删除后整体替换写回。数组元素键是索引字符串，删除后重排剩余
		// 元素的 Key 与整棵子树的 Path，保证索引连续（避免显示 "[1]" 等空洞）。
		for i, c := range parent.Children {
			ik := strconv.Itoa(i)
			c.Key = ik
			setPath(c, append(append([]string(nil), parent.Path...), ik))
		}
		// 本地 plugins 数组：过滤尚未写回的 pending 条目，避免把空条目一并落盘。
		if ed.isLocalConfig && parent.Key == "plugins" {
			return nodePatch(parent.Path, ed.pluginsArrayValue(parent)), true
		}
		return nodePatch(parent.Path, parent.AsValue()), true
	}
	// 对象：删除 map 键，以 null 写回服务端。
	return nodePatch(parent.Path, map[string]any{n.Key: nil}), true
}

// setPath 把 node 及其整个子树的 Path 更新为 path（数组元素删除重排索引后，
// 键改变需要同步，否则后续编辑会基于旧的 Path 生成错误 patch）。
func setPath(n *ConfigNode, path []string) {
	n.Path = append([]string(nil), path...)
	for _, c := range n.Children {
		setPath(c, append(append([]string(nil), path...), c.Key))
	}
}

// Focus 从根重建导航栈，沿 path 逐层展开，最终把 path 末段对应的节点作为
// 当前页面（若末段是对象/数组则为该节点的子页）。用于新增项写回服务端后
// 触发整配置重载，并把视图重定向到新项页面。path 中任一段在当前树中缺失时
// 停在最近可达的页面；path 为空或 nil 时回到根页。
func (ed *ConfigEditor) Focus(path []string) {
	ed.ensureOrder()
	ed.Stack = []*ConfigNode{ed.Root}
	ed.EntryIdx = []int{}
	ed.Selected = 0
	cur := ed.Root
	for _, seg := range path {
		idx := -1
		for i, c := range cur.Children {
			if c.Key == seg {
				idx = i
				break
			}
		}
		if idx < 0 {
			return // 段不存在（键已变化/被删），停留在最近可达页面。
		}
		// 只进入可展开的容器（对象/数组）；标量/null 停留在父页，避免聚焦进
		// 无内容的子页（如本地配置的 plugins:null，其修复入口在根页「(新增)」）。
		if k := cur.Children[idx].Kind; k != ConfigObject && k != ConfigArray {
			return
		}
		ed.EntryIdx = append(ed.EntryIdx, idx)
		ed.Stack = append(ed.Stack, cur.Children[idx])
		ed.Selected = 0
		cur = cur.Children[idx]
	}
}

// configState 是整配置重载前捕获的导航与编辑状态，用于重建后恢复。
// 新增写回成功后触发的重载不应打断用户正在进行的字段编辑。
type configState struct {
	path       []string // 当前导航栈各层 Key（Stack[i].Key）
	selected   int      // 当前页面内的选中行索引（重载后恢复，避免停在行首）
	editPath   []string // 正在编辑的节点 Path；nil 表示未在编辑
	editText   string   // 编辑输入框当前文本
	fullscreen bool     // 是否在全屏规则 IDE 中编辑
	adding     bool     // 是否在新增键输入模式
	addText    string   // 新增键输入框文本
}

// CaptureState 捕获当前导航与编辑状态，供整配置重载（SetServerConfig 重建）
// 后经 RestoreState 恢复。
func (ed *ConfigEditor) CaptureState() configState {
	s := configState{selected: ed.Selected}
	for _, n := range ed.Stack {
		if n.Key == "" {
			continue // 根节点（Key 为空）不参与 Focus 路径定位。
		}
		s.path = append(s.path, n.Key)
	}
	if ed.Editing && ed.EditNode != nil {
		s.editPath = append([]string(nil), ed.EditNode.Path...)
		s.editText = ed.EditInput.Text()
		s.fullscreen = ed.FullscreenEdit
	}
	if ed.AddingKey {
		s.adding = true
		s.addText = ed.AddInput.Text()
	}
	return s
}

// RestoreState 在整配置重载重建后的新树上恢复捕获的导航与编辑状态。
// 导航按 Key 重新定位；正在编辑的节点若仍存在则重新进入编辑并恢复输入文本。
func (ed *ConfigEditor) RestoreState(s configState) {
	if len(s.path) > 0 {
		ed.Focus(s.path)
	}
	if s.editPath != nil {
		ed.focusNode(s.editPath)
		if s.fullscreen {
			ed.BeginRuleEdit()
		} else {
			ed.BeginEdit()
		}
		if s.editText != "" {
			ed.EditInput = inputFromString(s.editText)
			if s.fullscreen {
				// 重建后同样从文件开头开始编辑。
				ed.EditInput.CY = 0
				ed.EditInput.CX = 0
			}
		}
		// 恢复的是新树上的节点，重新编译一次当前缓冲。
		ed.RefreshRuleDiag()
		return
	}
	// 恢复当前页选中行（Focus 默认停在行首）。重载后行数可能变化（增删项），
	// clamp 到有效范围；editPath 分支已由 focusNode 定位，不再覆盖。
	if s.selected > 0 {
		if n := ed.RowCount(); s.selected >= n {
			s.selected = n - 1
		}
		if s.selected < 0 {
			s.selected = 0
		}
		ed.Selected = s.selected
	}
	if s.adding {
		ed.AddingKey = true
		ed.AddInput = inputFromString(s.addText)
	}
}

// focusNode 把指定路径的节点作为当前选中行（导航到其所在页并选中它）。
func (ed *ConfigEditor) focusNode(path []string) {
	if len(path) == 0 {
		return
	}
	ed.Focus(path[:len(path)-1])
	last := path[len(path)-1]
	for i, c := range ed.CurrentChildren() {
		if c.Key == last {
			ed.Selected = i
			return
		}
	}
}

// IsEditing 报告当前是否处于值编辑、新增/重命名键或模型选择框模式
// （重载重建后不应被覆盖）。
func (ed *ConfigEditor) IsEditing() bool {
	return ed.Editing || ed.AddingKey || ed.RenamingKey || ed.CopyingKey || ed.PickingModel
}
