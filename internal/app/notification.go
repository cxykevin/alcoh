package app

import (
	"context"

	"github.com/cxykevin/alcoh/internal/acp"
)

// refreshNotifications 拉取服务端进程级通知快照（notification/list）。
// 服务端在 initialize 后也会主动补推一次；主动拉取作为重连、服务端重启
// 或推送丢失时的兜底。未声明 notification 能力的服务端不发请求。
// 调用方必须已持有 modelMu。
func (a *App) refreshNotifications() {
	if !a.model.SupportsNotification() {
		return
	}
	control, ok := a.backend.(acp.NotificationControl)
	if !ok {
		return
	}
	a.startCommandResult(commandResult{kind: commandNotificationList}, func(ctx context.Context, result *commandResult) error {
		snap, err := control.ListNotifications(ctx)
		if err == nil {
			result.notifications = &snap
		}
		return err
	})
}

// applyNotificationResult 应用 notification/list 的结果。通知只影响主页横幅：
// 查询失败保持现状，不打扰用户（服务端仍会经推送补发最新快照）。
func (a *App) applyNotificationResult(result commandResult) {
	if result.err != nil || result.notifications == nil {
		return
	}
	a.model.ApplyNotifications(*result.notifications)
}
