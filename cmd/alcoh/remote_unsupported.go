//go:build !tslite || js || wasip1

package main

import (
	"time"

	"github.com/cxykevin/alcoh/internal/acp"
	"github.com/cxykevin/alcoh/internal/remote"
	"github.com/cxykevin/alcoh/internal/term"
)

// remoteSetupConfig 是 --remote-* 模式的启动参数（未编入 tslite / wasm 上不支持）。
type remoteSetupConfig struct {
	Instant        string
	List           bool
	ControlURL     string
	AuthKey        string
	TrustedDomains []string
	LoginURL       string
	Timeout        time.Duration
	Port           uint16
	Key            string
	Endpoint       string
	CWD            string
	ConfigPath     string
	OpenTerminal   func() (term.Terminal, error)
}

// remoteSetup 是 --remote-* 模式的产物（占位构建下不会返回）。
type remoteSetup struct {
	Backend       acp.Backend
	DirHistoryKey string
	Terminal      term.Terminal
	Cleanup       func()
}

// setupRemote 在未编入 tslite（或 wasm）时直接返回占位错误，提示需要带
// `-tags tslite` 重新构建。
func setupRemote(remoteSetupConfig) (remoteSetup, error) {
	return remoteSetup{}, remote.ErrNotCompiled
}
