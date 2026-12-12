package i18n

import "strings"

// notificationZh 是服务端进程级通知（alk.cxykevin.top/notification，
// 见 alkaid0 docs/acp/extension.md §3.14）的中文词条。
//
// 键是服务端稳定的 messageId（<api>.<event>），值是中文文案；文案中可用
// {name} 引用该通知 args 里的同名字段。未收录的 id（服务端新增）回退到
// 服务端下发的英文兜底文案，不做猜测性翻译。messageId 的语义不随服务端
// 版本改变，文案调整只会新增 id 或改 args。
var notificationZh = map[string]string{
	// python.venv
	"python.venv.initializing": "正在初始化 Python 虚拟环境…",
	"python.venv.failed":       "Python 环境初始化失败",
	// companion（随行）
	"companion.not_compiled":       "配置启用了随行，但当前二进制未编入随行支持（需要 {tag} 构建标签）",
	"companion.server_key_missing": "服务端访问密钥为空，随行节点未启动",
	"companion.auth_required":      "请在浏览器打开 {loginURL} 完成 tailnet 登录（链接同时写入 {file}）",
	"companion.auth_failed":        "随行节点认证失败，请检查认证密钥或控制平面地址",
	"companion.retrying":           "随行节点无法连接 tailnet，将在 {backoff} 后重试",
}

// TNotificationText 按 messageId 返回通知文案的中文本地化结果。
// 第二返回值表示是否命中词条：未命中（或当前语言不是中文）时调用方应
// 回退到服务端下发的英文兜底文案。args 用于替换文案里的 {name} 占位符。
func TNotificationText(messageID string, args map[string]string) (string, bool) {
	if Current() != Zh {
		return "", false
	}
	text, ok := notificationZh[messageID]
	if !ok {
		return "", false
	}
	for k, v := range args {
		text = strings.ReplaceAll(text, "{"+k+"}", v)
	}
	return text, true
}
