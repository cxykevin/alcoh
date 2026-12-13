//go:build !tslite || js || wasip1

// tslite 未编入（或平台不支持）时的占位实现：API 与真实现一致，但所有
// 联网操作都返回 ErrNotCompiled，保证默认构建不引入 tslite 依赖也能编译，
// 运行时给出清晰提示。
package remote

import (
	"context"
	"net"
	"time"

	"github.com/cxykevin/alcoh/internal/term"
)

// Options 是占位参数（字段与真实现一致，便于调用方无差别传参）。
type Options struct {
	StateDir       string
	Hostname       string
	ControlURL     string
	AuthKey        string
	TrustedDomains []string
	LoginURL       string
	AuthURL        func(url string)
	Logf           func(format string, args ...any)
	Timeout        time.Duration
}

// Node 是占位节点：任何联网操作都返回 ErrNotCompiled。
type Node struct{}

// Open 返回一个占位节点。
func Open(Options) *Node { return &Node{} }

// Hostname 返回空串。
func (*Node) Hostname() string { return "" }

// Up 返回 ErrNotCompiled。
func (*Node) Up(context.Context) error { return ErrNotCompiled }

// Peers 返回 ErrNotCompiled。
func (*Node) Peers(context.Context) ([]Peer, error) { return nil, ErrNotCompiled }

// DialContext 返回 ErrNotCompiled。
func (*Node) DialContext(context.Context, string, string) (net.Conn, error) {
	return nil, ErrNotCompiled
}

// Close 是空操作。
func (*Node) Close() error { return nil }

// Proxy 是占位转发器。
type Proxy struct{}

// StartProxy 返回 ErrNotCompiled。
func StartProxy(DialFunc, string, uint16) (*Proxy, error) { return nil, ErrNotCompiled }

// Target 返回空串。
func (*Proxy) Target() string { return "" }

// Addr 返回空串。
func (*Proxy) Addr() string { return "" }

// WSURL 返回空串。
func (*Proxy) WSURL(string, string) string { return "" }

// Close 是空操作。
func (*Proxy) Close() error { return nil }

// PickPeer 在未编入 tslite 时直接返回 ErrNotCompiled。
func PickPeer(term.Terminal, []Peer) (Peer, error) { return Peer{}, ErrNotCompiled }
