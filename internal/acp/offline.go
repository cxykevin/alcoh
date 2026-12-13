package acp

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/cxykevin/alcoh/internal/i18n"
)

// ErrOffline 表示当前没有连接任何 ACP agent（例如只打开本地设置页）。
var ErrOffline = errors.New(i18n.T("当前未连接 ACP agent"))

// OfflineBackend 是未连接 agent 时的占位 backend：主页与本地设置页可用，
// 会话相关操作统一返回 ErrOffline。不使用任何网络连接。
type OfflineBackend struct {
	events chan Event
}

// NewOfflineBackend 创建离线 backend。事件流永不产生事件，Close 是空操作。
func NewOfflineBackend() *OfflineBackend {
	return &OfflineBackend{events: make(chan Event)}
}

func (b *OfflineBackend) Initialize(context.Context) error { return nil }

func (b *OfflineBackend) ListSessions(context.Context) ([]*SessionInfo, error) {
	return nil, nil
}

func (b *OfflineBackend) ListSessionsPage(context.Context, string) (SessionPage, error) {
	return SessionPage{}, nil
}

func (b *OfflineBackend) NewSession(context.Context, string) (Session, error) {
	return nil, ErrOffline
}

func (b *OfflineBackend) ResumeSession(context.Context, string) (Session, error) {
	return nil, ErrOffline
}

func (b *OfflineBackend) DeleteSession(context.Context, string) error { return nil }

func (b *OfflineBackend) AgentInfo() AgentInfo { return AgentInfo{Name: "alcoh (offline)"} }

func (b *OfflineBackend) AgentCapabilities() AgentCapabilities {
	return AgentCapabilities{}
}

func (b *OfflineBackend) GetConfig(context.Context) (json.RawMessage, error) {
	return nil, ErrOffline
}

func (b *OfflineBackend) SetConfig(context.Context, json.RawMessage) error {
	return ErrOffline
}

func (b *OfflineBackend) Events() <-chan Event { return b.events }

func (b *OfflineBackend) Close() error { return nil }
