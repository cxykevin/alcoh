//go:build js || wasip1

package main

import (
	"errors"
	"time"

	"github.com/cxykevin/alcoh/internal/acp"
	"github.com/cxykevin/alcoh/internal/i18n"
	"github.com/cxykevin/alcoh/internal/term"
)

// remoteSetupConfig 是 --remote-* 模式的启动参数（wasm 上不支持）。
type remoteSetupConfig struct {
	Instant      string
	List         bool
	ControlURL   string
	AuthKey      string
	Timeout      time.Duration
	Port         uint16
	Key          string
	Endpoint     string
	CWD          string
	ConfigPath   string
	OpenTerminal func() (term.Terminal, error)
}

// remoteSetup 是 --remote-* 模式的产物（wasm 上不会返回）。
type remoteSetup struct {
	Backend       acp.Backend
	DirHistoryKey string
	Terminal      term.Terminal
	Cleanup       func()
}

// setupRemote 在 wasm 目标上直接报错：没有系统网络栈，无法内嵌 tailnet 节点。
func setupRemote(remoteSetupConfig) (remoteSetup, error) {
	return remoteSetup{}, errors.New(i18n.T("当前平台不支持 tailnet 直连"))
}
