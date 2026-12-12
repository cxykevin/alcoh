package view

import (
	"strings"

	"github.com/cxykevin/alcoh/internal/acp"
	"github.com/cxykevin/alcoh/internal/i18n"
	"github.com/cxykevin/alcoh/internal/model"
	"github.com/cxykevin/alcoh/internal/renderer"
)

// 通知卡片使用浅色整行底 + 深色前景，按状态区分颜色：
// pending 蓝、warning 黄、error 红。浅色底让通知在深色背景的主页上更醒目，
// 同时深色前景保证文字对比度。
var (
	notificationPendingFg = renderer.RGB(0x10, 0x3A, 0x66)
	notificationPendingBg = renderer.RGB(0xD9, 0xEA, 0xFF)
	notificationWarningFg = renderer.RGB(0x5A, 0x45, 0x00)
	notificationWarningBg = renderer.RGB(0xFF, 0xF3, 0xC4)
	notificationErrorFg   = renderer.RGB(0x7A, 0x1B, 0x14)
	notificationErrorBg   = renderer.RGB(0xFF, 0xD8, 0xD4)
)

// notificationPalette 返回通知卡片的前景与浅色底色。
func notificationPalette(status acp.NotificationStatus) (fg, bg renderer.Color) {
	switch status {
	case acp.NotificationWarning:
		return notificationWarningFg, notificationWarningBg
	case acp.NotificationError:
		return notificationErrorFg, notificationErrorBg
	default: // pending；未知状态按进行中处理
		return notificationPendingFg, notificationPendingBg
	}
}

// notificationIcon 返回状态前缀。三个图标都是单列宽字符，避免宽字符错位。
func notificationIcon(status acp.NotificationStatus) string {
	switch status {
	case acp.NotificationWarning:
		return "! "
	case acp.NotificationError:
		return "× "
	default:
		return "… "
	}
}

// notificationText 返回一条通知的展示文本：优先按 messageId 本地化，未收录
// 时回退服务端英文兜底文案；detail（错误原因等）附在末尾。
func notificationText(n acp.Notification) string {
	text, ok := i18n.TNotificationText(n.MessageID, n.Args)
	if !ok {
		text = n.Message
	}
	if strings.TrimSpace(text) == "" {
		text = n.Title
	}
	if detail := strings.TrimSpace(n.Detail); detail != "" {
		text = strings.TrimSpace(text + " — " + detail)
	}
	return text
}

// drawHomeNotifications 在主页右侧面板顶部绘制通知横幅，返回占用的行数。
// 每条通知占一行：整行铺浅色底（蓝/黄/红），文字按 messageId 本地化。
// 通知与会话无关，只在主页调用；最多占可用高度的 1/3，避免矮终端下挤掉
// logo 与输入框。
func (v *AppView) drawHomeNotifications(c *renderer.Canvas, r renderer.Rect, m *model.AppModel) int {
	if r.W < 8 || r.H < 1 || len(m.Notifications) == 0 {
		return 0
	}
	rows := min(len(m.Notifications), max(r.H/3, 1))
	for i := range rows {
		n := m.Notifications[i]
		fg, bg := notificationPalette(n.Status)
		style := renderer.Style{Fg: fg, Bg: bg}
		// 先整行铺底色：消息之后的空白列也保持浅色横幅。
		for x := r.X; x < r.X+r.W; x++ {
			c.Put(x, r.Y+i, renderer.CellRune(' ', style))
		}
		text := renderer.Truncate(notificationIcon(n.Status)+notificationText(n), r.W)
		c.PutText(r.X, r.Y+i, text, style)
	}
	return rows
}
