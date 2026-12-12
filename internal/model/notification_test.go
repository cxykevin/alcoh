package model

import (
	"encoding/json"
	"testing"

	"github.com/cxykevin/alcoh/internal/acp"
)

// TestApplyNotificationsRevisionWins 验证通知快照按 revision 去重：过期快照
// 被丢弃，同 revision 可重复应用，空列表清除通知。
func TestApplyNotificationsRevisionWins(t *testing.T) {
	m := New()
	m.ApplyNotifications(acp.NotificationSnapshot{
		Revision:      2,
		Notifications: []acp.Notification{{MessageID: "new"}},
	})
	if len(m.Notifications) != 1 || m.Notifications[0].MessageID != "new" {
		t.Fatalf("notifications = %#v", m.Notifications)
	}

	// 乱序晚到的旧快照不得覆盖新快照。
	m.ApplyNotifications(acp.NotificationSnapshot{
		Revision:      1,
		Notifications: []acp.Notification{{MessageID: "stale"}},
	})
	if len(m.Notifications) != 1 || m.Notifications[0].MessageID != "new" {
		t.Fatalf("stale snapshot applied: %#v", m.Notifications)
	}

	// 空列表表示一切正常。
	m.ApplyNotifications(acp.NotificationSnapshot{Revision: 3})
	if len(m.Notifications) != 0 {
		t.Fatalf("notifications should be cleared: %#v", m.Notifications)
	}

	// 服务端重启后 revision 从小数重新计数：Clear 之后可以重新应用。
	m.ClearNotifications()
	m.ApplyNotifications(acp.NotificationSnapshot{
		Revision:      1,
		Notifications: []acp.Notification{{MessageID: "restarted"}},
	})
	if len(m.Notifications) != 1 || m.Notifications[0].MessageID != "restarted" {
		t.Fatalf("post-restart snapshot dropped: %#v", m.Notifications)
	}
}

// TestNotificationEventRequiresCapability 验证只在服务端声明 notification
// 能力时应用推送事件。
func TestNotificationEventRequiresCapability(t *testing.T) {
	m := New()
	snap := acp.NotificationSnapshot{
		Revision:      1,
		Notifications: []acp.Notification{{MessageID: "python.venv.failed"}},
	}
	m.ApplyEvent(&acp.NotificationUpdateEvent{Snapshot: snap})
	if len(m.Notifications) != 0 {
		t.Fatal("notification event should be ignored without the capability")
	}

	m.SetAgentInfo(acp.AgentInfo{}, acp.AgentCapabilities{
		Raw: json.RawMessage(`{"alk.cxykevin.top/notification":{}}`),
	})
	m.ApplyEvent(&acp.NotificationUpdateEvent{Snapshot: snap})
	if len(m.Notifications) != 1 || m.Notifications[0].MessageID != "python.venv.failed" {
		t.Fatalf("notifications = %#v", m.Notifications)
	}
}
