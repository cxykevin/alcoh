package view

import (
	"strings"

	"github.com/cxykevin/alcoh/internal/acp"
	"github.com/cxykevin/alcoh/internal/i18n"
	"github.com/cxykevin/alcoh/internal/model"
	"github.com/cxykevin/alcoh/internal/renderer"
)

// 通知卡片：浅色底 + 深色前景（pending 蓝、warning 黄、error 红）。卡片宽度
// 最多占可用宽度的一半，正文按终端显示宽度自动换行；每条卡片上下各留 1 行、
// 左右各留 2 字符的内边距，且都铺同色背景。
const (
	notificationPadX = 2 // 左右内边距（字符）
	notificationPadY = 1 // 上下内边距（行）
)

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

// drawHomeNotifications 在主页右侧面板顶部绘制通知卡片，返回占用的行数。
// 每条通知是一张浅色卡片：上下各 1 行空白、左右各 2 字符内边距（都计入背景），
// 正文按卡片宽度自动换行。卡片宽度最多占可用宽度的一半并靠右对齐；高度最多占
// 可用高度的一半，避免矮终端下把 logo 与输入框挤掉。通知只在主页调用。
func (v *AppView) drawHomeNotifications(c *renderer.Canvas, r renderer.Rect, m *model.AppModel) int {
	if r.W < 8 || r.H < 3 || len(m.Notifications) == 0 {
		return 0
	}
	bw := notificationBannerWidth(r.W)
	innerW := bw - notificationPadX*2
	if innerW < 1 {
		innerW = 1
	}
	maxRows := r.H / 2
	if maxRows < 1 {
		maxRows = 1
	}
	// 卡片宽度只有一半，靠右对齐（贴右边缘）。
	x0 := r.X + r.W - bw
	if x0 < r.X {
		x0 = r.X
	}
	used := 0
	for _, n := range m.Notifications {
		lines := wrapDisplay(notificationIcon(n.Status)+notificationText(n), innerW)
		h := len(lines) + notificationPadY*2
		if used+h > maxRows {
			break
		}
		fg, bg := notificationPalette(n.Status)
		style := renderer.Style{Fg: fg, Bg: bg}
		// 顶部内边距（整宽铺底）。
		fillRect(c, renderer.NewRect(x0, r.Y+used, bw, notificationPadY), style)
		used += notificationPadY
		// 正文行：左右内边距也铺底，右侧补到整宽，保证整张卡片是完整浅色块。
		for _, ln := range lines {
			fillRect(c, renderer.NewRect(x0, r.Y+used, notificationPadX, 1), style)
			c.PutText(x0+notificationPadX, r.Y+used, renderer.Truncate(ln, innerW), style)
			textW := notificationPadX + renderer.StringWidth(ln)
			if textW < bw {
				fillRect(c, renderer.NewRect(x0+textW, r.Y+used, bw-textW, 1), style)
			}
			used++
		}
		// 底部内边距（整宽铺底）。
		fillRect(c, renderer.NewRect(x0, r.Y+used, bw, notificationPadY), style)
		used += notificationPadY
	}
	return used
}

// notificationBannerWidth 返回横幅宽度：最多占可用宽度的一半；可用宽度太窄
// 放不下左右内边距时退回整行，保证条目仍能显示。
func notificationBannerWidth(areaW int) int {
	w := areaW / 2
	if w < notificationPadX*2+4 {
		return areaW
	}
	if w > areaW {
		w = areaW
	}
	return w
}

// fillRect 用给定样式铺满矩形（只用于铺背景空格）。
func fillRect(c *renderer.Canvas, r renderer.Rect, style renderer.Style) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			c.Put(x, y, renderer.CellRune(' ', style))
		}
	}
}

// wrapDisplay 按终端显示宽度把文本折成多行（CJK 宽字符按 2 列计），保留原文
// 中的换行。width <= 0 时原样返回。
func wrapDisplay(text string, width int) []string {
	if width <= 0 {
		return []string{text}
	}
	var out []string
	for _, para := range strings.Split(text, "\n") {
		var cur strings.Builder
		curW := 0
		for _, r := range para {
			rw := renderer.RuneWidth(r)
			if rw <= 0 {
				rw = 1
			}
			if curW+rw > width && curW > 0 {
				out = append(out, cur.String())
				cur.Reset()
				curW = 0
			}
			cur.WriteRune(r)
			curW += rw
		}
		out = append(out, cur.String())
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}
