package view

import (
	"strings"
	"testing"

	"github.com/cxykevin/alcoh/internal/acp"
	"github.com/cxykevin/alcoh/internal/i18n"
	"github.com/cxykevin/alcoh/internal/model"
	"github.com/cxykevin/alcoh/internal/renderer"
)

// lineText 取出缓冲区一行从 x0 起 n 列的可见文本（跳过宽字符续列）。
func lineText(b *renderer.Buffer, x0, y, n int) string {
	var sb strings.Builder
	for x := x0; x < x0+n; x++ {
		c := b.Get(x, y)
		if c.R == 0 {
			continue
		}
		sb.WriteRune(c.R)
	}
	return sb.String()
}

// TestHomeNotificationsBanners 验证主页通知横幅：每条占一行、整行浅色底
// （pending 蓝 / warning 黄 / error 红），文案按 messageId 本地化并插入 args，
// 且横幅只占通知条数行。
func TestHomeNotificationsBanners(t *testing.T) {
	prev := i18n.Current()
	i18n.SetLang(i18n.Zh)
	defer i18n.SetLang(prev)

	const w, h = 100, 20
	const listW = 32
	m := model.New()
	m.Notifications = []acp.Notification{
		{API: "python.venv", Status: acp.NotificationPending, MessageID: "python.venv.initializing", Message: "Initializing…"},
		{API: "companion", Status: acp.NotificationWarning, MessageID: "companion.retrying", Args: map[string]string{"backoff": "8s"}, Message: "retrying"},
		{API: "python.venv", Status: acp.NotificationError, MessageID: "python.venv.failed", Message: "failed", Detail: "pip failed"},
	}
	b := renderer.NewBuffer(w, h)
	v := NewAppView(renderer.DefaultTheme())
	v.Draw(renderer.NewCanvas(b), renderer.NewRect(0, 0, w, h), m)

	wantBg := []renderer.Color{notificationPendingBg, notificationWarningBg, notificationErrorBg}
	for i, bg := range wantBg {
		if c := b.Get(listW, i); c.Style.Bg != bg {
			t.Errorf("banner row %d Bg = %v, want %v", i, c.Style.Bg, bg)
		}
	}
	// 整行铺底：横幅最右列也是浅色底。
	if c := b.Get(w-1, 0); c.Style.Bg != notificationPendingBg {
		t.Errorf("banner right edge Bg = %v, want %v", c.Style.Bg, notificationPendingBg)
	}
	// 本地化：pending 行中文文案，warning 行插入 args，error 行附带 detail。
	if got := lineText(b, listW, 0, 40); !strings.Contains(got, "正在初始化 Python 虚拟环境") {
		t.Errorf("pending banner = %q", got)
	}
	if got := lineText(b, listW, 1, 60); !strings.Contains(got, "8s") || !strings.Contains(got, "重试") {
		t.Errorf("warning banner = %q", got)
	}
	if got := lineText(b, listW, 2, 60); !strings.Contains(got, "Python 环境初始化失败") || !strings.Contains(got, "pip failed") {
		t.Errorf("error banner = %q", got)
	}
	// 横幅只占通知条数行：第 4 行不再有通知底色。
	if c := b.Get(listW, 3); c.Style.Bg == notificationPendingBg ||
		c.Style.Bg == notificationWarningBg || c.Style.Bg == notificationErrorBg {
		t.Errorf("row 3 unexpectedly painted as a banner: %v", c.Style.Bg)
	}

	// 会话视图不绘制主页通知横幅。
	m.View = model.ViewSession
	m.Active = &model.SessionState{ID: "s1"}
	b2 := renderer.NewBuffer(w, h)
	v.Draw(renderer.NewCanvas(b2), renderer.NewRect(0, 0, w, h), m)
	if c := b2.Get(listW, 0); c.Style.Bg == notificationPendingBg {
		t.Error("session view must not draw the home notification banner")
	}
}

// TestNotificationTextFallsBackToServerText 验证未收录的 messageId 回退服务端
// 英文兜底文案，并保留 detail。
func TestNotificationTextFallsBackToServerText(t *testing.T) {
	prev := i18n.Current()
	i18n.SetLang(i18n.Zh)
	defer i18n.SetLang(prev)

	n := acp.Notification{
		MessageID: "future.api.event",
		Title:     "Future",
		Message:   "Something happened",
		Detail:    "details",
	}
	if got := notificationText(n); got != "Something happened — details" {
		t.Fatalf("notificationText = %q", got)
	}
}
