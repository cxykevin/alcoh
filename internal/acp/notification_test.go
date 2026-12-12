package acp

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// TestNotificationCapabilityDeclared 验证 initialize capabilities 顶层声明
// alk.cxykevin.top/notification（值为 {} 对象）。
func TestNotificationCapabilityDeclared(t *testing.T) {
	data, err := json.Marshal(ClientCapabilities{Notification: true})
	if err != nil {
		t.Fatalf("marshal capabilities: %v", err)
	}
	var caps map[string]json.RawMessage
	if err := json.Unmarshal(data, &caps); err != nil {
		t.Fatalf("unmarshal capabilities: %v", err)
	}
	raw, ok := caps[Alkaid0CapabilityNotification]
	if !ok {
		t.Fatalf("notification capability missing: %s", data)
	}
	if string(raw) != "{}" {
		t.Fatalf("notification capability = %s, want {}", raw)
	}
}

// TestNotificationUpdateDecoded 验证服务端推送的进程级通知快照被解码为
// NotificationUpdateEvent（与会话事件分开的独立通道）。
func TestNotificationUpdateDecoded(t *testing.T) {
	ft := &fakeTransport{}
	b := probeClient(t, ft)
	b.handleIncoming(IncomingMessage{Notification: &RPCNotification{
		JSONRPC: "2.0",
		Method:  MethodNotificationUpdate,
		Params: json.RawMessage(`{
			"revision": 3,
			"notifications": [{
				"api": "python.venv",
				"status": "error",
				"messageId": "python.venv.failed",
				"title": "Python environment",
				"message": "Python environment initialization failed",
				"detail": "pip install failed",
				"args": {"file": "ts_url.txt"}
			}]
		}`),
	}})

	select {
	case ev := <-b.Events():
		ne, ok := ev.(*NotificationUpdateEvent)
		if !ok {
			t.Fatalf("event = %T, want *NotificationUpdateEvent", ev)
		}
		if ne.Snapshot.Revision != 3 || len(ne.Snapshot.Notifications) != 1 {
			t.Fatalf("snapshot = %#v", ne.Snapshot)
		}
		n := ne.Snapshot.Notifications[0]
		if n.API != "python.venv" || n.Status != NotificationError ||
			n.MessageID != "python.venv.failed" || n.Detail != "pip install failed" ||
			n.Args["file"] != "ts_url.txt" {
			t.Fatalf("notification = %#v", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for the notification event")
	}
}

// TestListNotifications 验证 notification/list 请求与快照响应解码。
func TestListNotifications(t *testing.T) {
	ft := &fakeTransport{}
	ft.set(MethodNotificationList, func(params, result any) error {
		r := result.(*NotificationSnapshot)
		r.Revision = 7
		r.Notifications = []Notification{{
			API:       "companion",
			Status:    NotificationWarning,
			MessageID: "companion.retrying",
		}}
		return nil
	})
	b := probeClient(t, ft)
	snap, err := b.ListNotifications(context.Background())
	if err != nil {
		t.Fatalf("ListNotifications: %v", err)
	}
	if snap.Revision != 7 || len(snap.Notifications) != 1 ||
		snap.Notifications[0].MessageID != "companion.retrying" {
		t.Fatalf("snapshot = %#v", snap)
	}
	if len(ft.requests) != 2 || ft.requests[1] != MethodNotificationList {
		t.Fatalf("requests = %v, want [initialize %s]", ft.requests, MethodNotificationList)
	}
}
