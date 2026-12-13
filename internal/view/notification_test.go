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

// TestNotificationBannerWidth 验证横幅宽度最多占可用宽度的一半，极窄时退回整行。
func TestNotificationBannerWidth(t *testing.T) {
	cases := map[int]int{
		88:  44,
		100: 50,
		9:   9, // 4 < padX*2+4=8 → 退回整行
		8:   8, // 4 < 8 → 退回整行
	}
	for in, want := range cases {
		if got := notificationBannerWidth(in); got != want {
			t.Errorf("notificationBannerWidth(%d) = %d, want %d", in, got, want)
		}
	}
}

// TestWrapDisplay 验证按终端显示宽度折行（CJK 记 2 列）并保留原文换行。
func TestWrapDisplay(t *testing.T) {
	if got := wrapDisplay("abcdef", 3); strings.Join(got, "|") != "abc|def" {
		t.Errorf("wrapDisplay ascii = %v", got)
	}
	if got := wrapDisplay("中文中文", 4); strings.Join(got, "|") != "中文|中文" {
		t.Errorf("wrapDisplay cjk = %v", got)
	}
	if got := wrapDisplay("a\nb", 5); strings.Join(got, "|") != "a|b" {
		t.Errorf("wrapDisplay newline = %v", got)
	}
	if got := wrapDisplay("", 5); len(got) != 1 || got[0] != "" {
		t.Errorf("wrapDisplay empty = %v", got)
	}
}

// TestHomeNotificationsBanners 验证主页通知卡片：宽度一半且右对齐、上下各 1 行
// 与左右各 2 字符的内边距都铺背景色、文案按状态着色；会话视图不绘制。
func TestHomeNotificationsBanners(t *testing.T) {
	prev := i18n.Current()
	i18n.SetLang(i18n.Zh)
	defer i18n.SetLang(prev)

	const w, h = 120, 30
	const listW = 32
	bw := notificationBannerWidth(w - listW) // 88/2 = 44
	innerW := bw - 4                         // 40
	x0 := w - bw                             // 右对齐：贴右边缘

	m := model.New()
	notes := []acp.Notification{
		{Status: acp.NotificationPending, MessageID: "python.venv.initializing", Message: "x"},
		{Status: acp.NotificationWarning, MessageID: "companion.retrying", Args: map[string]string{"backoff": "8s"}, Message: "x"},
		{Status: acp.NotificationError, MessageID: "python.venv.failed", Message: "x", Detail: "pip failed"},
	}
	m.Notifications = notes
	b := renderer.NewBuffer(w, h)
	v := NewAppView(renderer.DefaultTheme())
	v.Draw(renderer.NewCanvas(b), renderer.NewRect(0, 0, w, h), m)

	// 第一条（pending）：row0 顶部 padding，整张卡片铺 pending 底色；右对齐到右边缘，
	// 其左侧半宽的空白区不是通知色。
	if c := b.Get(x0, 0); c.Style.Bg != notificationPendingBg {
		t.Fatalf("top padding Bg = %v, want pending", c.Style.Bg)
	}
	if c := b.Get(x0+bw-1, 0); c.Style.Bg != notificationPendingBg {
		t.Errorf("banner right edge Bg = %v, want pending", c.Style.Bg)
	}
	if x0 > listW {
		if c := b.Get(x0-1, 0); c.Style.Bg == notificationPendingBg {
			t.Errorf("banner should be right-aligned within the half-width area (x=%d)", x0-1)
		}
	}
	// 顶部 padding 行没有文字；正文行左右各 2 字符留白，文字从 x0+2 开始。
	if got := lineText(b, x0, 0, bw); strings.TrimSpace(got) != "" {
		t.Errorf("top padding row has text: %q", got)
	}
	if got := lineText(b, x0, 1, 2); strings.TrimSpace(got) != "" {
		t.Errorf("left padding has text: %q", got)
	}
	if got := lineText(b, x0+2, 1, innerW); !strings.Contains(got, "正在初始化") {
		t.Errorf("body row = %q", got)
	}

	// 第一条结束行（含底部 padding）后是第二条的顶部 padding，颜色切换为 warning。
	lines0 := len(wrapDisplay(notificationIcon(notes[0].Status)+notificationText(notes[0]), innerW))
	firstEnd := lines0 + 2
	if c := b.Get(x0, firstEnd-1); c.Style.Bg != notificationPendingBg {
		t.Errorf("bottom padding Bg = %v, want pending", c.Style.Bg)
	}
	if c := b.Get(x0, firstEnd); c.Style.Bg != notificationWarningBg {
		t.Errorf("second card top Bg = %v, want warning", c.Style.Bg)
	}

	// 所有通知行数总和之后不再是通知底色。
	total := 0
	for _, n := range notes {
		total += len(wrapDisplay(notificationIcon(n.Status)+notificationText(n), innerW)) + 2
	}
	if total < h/2 {
		if c := b.Get(x0, total); c.Style.Bg == notificationPendingBg ||
			c.Style.Bg == notificationWarningBg || c.Style.Bg == notificationErrorBg {
			t.Errorf("row %d unexpectedly painted as a banner: %v", total, c.Style.Bg)
		}
	}

	// 会话视图不绘制主页通知卡片。
	m.View = model.ViewSession
	m.Active = &model.SessionState{ID: "s1"}
	b2 := renderer.NewBuffer(w, h)
	v.Draw(renderer.NewCanvas(b2), renderer.NewRect(0, 0, w, h), m)
	if c := b2.Get(x0, 0); c.Style.Bg == notificationPendingBg {
		t.Error("session view must not draw the home notification card")
	}
}

// TestHomeNotificationWraps 验证长文本在卡片内自动折行（占多行正文）。
func TestHomeNotificationWraps(t *testing.T) {
	const w, h = 120, 30
	const listW = 32
	bw := notificationBannerWidth(w - listW)
	innerW := bw - 4
	x0 := w - bw

	m := model.New()
	m.Notifications = []acp.Notification{{
		Status:  acp.NotificationPending,
		Message: strings.Repeat("word ", 40),
	}}
	b := renderer.NewBuffer(w, h)
	v := NewAppView(renderer.DefaultTheme())
	v.Draw(renderer.NewCanvas(b), renderer.NewRect(0, 0, w, h), m)

	// 正文第一行与第二行都应有文字（说明发生了折行）。
	if got := lineText(b, x0+2, 1, innerW); strings.TrimSpace(got) == "" {
		t.Fatalf("first body row empty")
	}
	if got := lineText(b, x0+2, 2, innerW); strings.TrimSpace(got) == "" {
		t.Fatalf("second body row empty; text was not wrapped")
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
