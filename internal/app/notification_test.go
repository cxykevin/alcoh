package app

// 进程级通知（alk.cxykevin.top/notification）的接线测试：启动时主动拉取一次
// notification/list 作为兜底，服务端推送的快照经事件循环进入模型（供主页横幅）。

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/cxykevin/alcoh/internal/acp"
	"github.com/cxykevin/alcoh/internal/demo"
)

// notificationBackend 包装 demo backend，声明 notification 能力，并允许测试
// 推送通知事件、记录 notification/list 的拉取次数。
type notificationBackend struct {
	*demo.Backend
	mu     sync.Mutex
	snap   acp.NotificationSnapshot
	lists  int
	events chan acp.Event
}

func newNotificationBackend() *notificationBackend {
	return &notificationBackend{Backend: demo.New(true), events: make(chan acp.Event, 16)}
}

func (b *notificationBackend) AgentCapabilities() acp.AgentCapabilities {
	return acp.AgentCapabilities{Raw: json.RawMessage(`{"alk.cxykevin.top/notification":{}}`)}
}

// Events 返回测试专用通道，便于注入服务端推送。
func (b *notificationBackend) Events() <-chan acp.Event { return b.events }

func (b *notificationBackend) ListNotifications(context.Context) (acp.NotificationSnapshot, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lists++
	return b.snap, nil
}

func (b *notificationBackend) push(ev acp.Event) { b.events <- ev }

func (b *notificationBackend) listCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lists
}

// TestStartupLoadsNotifications 验证启动时主动拉取一次通知快照（服务端补推
// 之外的第二道保险），快照进入模型供主页横幅展示。
func TestStartupLoadsNotifications(t *testing.T) {
	setConfigDir(t)
	ft := newFakeTerm()
	b := newNotificationBackend()
	b.snap = acp.NotificationSnapshot{
		Revision: 1,
		Notifications: []acp.Notification{{
			API:       "python.venv",
			Status:    acp.NotificationPending,
			MessageID: "python.venv.initializing",
			Message:   "Initializing the Python virtual environment…",
		}},
	}
	a := New(ft, b)
	a.SetWorkdir("/start")
	done := runApp(t, a)

	waitSnapshot(t, a, func(s modelSnapshot) bool { return len(s.Notifications) == 1 })
	if got := b.listCount(); got == 0 {
		t.Fatal("startup should fetch notification/list")
	}
	if n := a.snapshot().Notifications[0]; n.MessageID != "python.venv.initializing" || n.Status != acp.NotificationPending {
		t.Fatalf("notification = %#v", n)
	}

	quitApp(ft)
	waitRun(t, done)
}

// TestNotificationPushUpdatesModel 验证推送的快照进入模型，且过期 revision
// 被丢弃（乱序晚到不覆盖新状态）。
func TestNotificationPushUpdatesModel(t *testing.T) {
	setConfigDir(t)
	ft := newFakeTerm()
	b := newNotificationBackend()
	a := New(ft, b)
	a.SetWorkdir("/start")
	done := runApp(t, a)

	b.push(&acp.NotificationUpdateEvent{Snapshot: acp.NotificationSnapshot{
		Revision: 5,
		Notifications: []acp.Notification{{
			API:       "companion",
			Status:    acp.NotificationWarning,
			MessageID: "companion.retrying",
			Args:      map[string]string{"backoff": "8s"},
		}},
	}})
	waitSnapshot(t, a, func(s modelSnapshot) bool {
		return len(s.Notifications) == 1 && s.Notifications[0].MessageID == "companion.retrying"
	})

	// 旧快照（revision 更小）不得覆盖。
	b.push(&acp.NotificationUpdateEvent{Snapshot: acp.NotificationSnapshot{
		Revision:      4,
		Notifications: []acp.Notification{{API: "companion", MessageID: "companion.auth_failed"}},
	}})
	time.Sleep(200 * time.Millisecond)
	if n := a.snapshot().Notifications; len(n) != 1 || n[0].MessageID != "companion.retrying" {
		t.Fatalf("stale snapshot applied: %#v", n)
	}

	// 空列表清除主页横幅。
	b.push(&acp.NotificationUpdateEvent{Snapshot: acp.NotificationSnapshot{Revision: 6}})
	waitSnapshot(t, a, func(s modelSnapshot) bool { return len(s.Notifications) == 0 })

	quitApp(ft)
	waitRun(t, done)
}
