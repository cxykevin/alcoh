package acp

import (
	"context"
	"errors"
	"testing"
)

// TestOfflineBackend 验证未连接 agent 时的占位 backend：初始化与列表正常，
// 会话与配置操作统一返回 ErrOffline，且事件流不会关闭。
func TestOfflineBackend(t *testing.T) {
	b := NewOfflineBackend()
	ctx := context.Background()
	if err := b.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if sessions, err := b.ListSessions(ctx); err != nil || len(sessions) != 0 {
		t.Fatalf("ListSessions = %v, %v; want empty, nil", sessions, err)
	}
	if page, err := b.ListSessionsPage(ctx, ""); err != nil || len(page.Sessions) != 0 || page.NextCursor != "" {
		t.Fatalf("ListSessionsPage = %#v, %v; want empty page", page, err)
	}
	if _, err := b.NewSession(ctx, "/"); !errors.Is(err, ErrOffline) {
		t.Fatalf("NewSession err = %v, want ErrOffline", err)
	}
	if _, err := b.ResumeSession(ctx, "s1"); !errors.Is(err, ErrOffline) {
		t.Fatalf("ResumeSession err = %v, want ErrOffline", err)
	}
	if err := b.DeleteSession(ctx, "s1"); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := b.GetConfig(ctx); !errors.Is(err, ErrOffline) {
		t.Fatalf("GetConfig err = %v, want ErrOffline", err)
	}
	if err := b.SetConfig(ctx, nil); !errors.Is(err, ErrOffline) {
		t.Fatalf("SetConfig err = %v, want ErrOffline", err)
	}
	if b.Events() == nil {
		t.Fatal("Events() = nil, want non-nil channel")
	}
	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
