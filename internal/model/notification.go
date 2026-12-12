package model

import "github.com/cxykevin/alcoh/internal/acp"

// ApplyNotifications 应用服务端推送的进程级通知全量快照
// （alk.cxykevin.top/notification，见 ../alkaid0/docs/acp/extension.md §3.14）。
// 服务端 revision 单调递增：丢弃 revision 更小的乱序/过期快照，同 revision
// 的快照允许重复应用（幂等）。空列表表示一切正常。
func (m *AppModel) ApplyNotifications(snap acp.NotificationSnapshot) {
	if snap.Revision < m.NotificationRevision {
		return
	}
	m.NotificationRevision = snap.Revision
	if len(snap.Notifications) == 0 {
		m.Notifications = nil
		return
	}
	m.Notifications = append([]acp.Notification(nil), snap.Notifications...)
}

// ClearNotifications 丢弃本地通知快照。重连期间与断线后使用：服务端会在
// initialize 后补推最新快照，避免旧通知一直挂在主页上。
func (m *AppModel) ClearNotifications() {
	m.Notifications = nil
	m.NotificationRevision = 0
}
