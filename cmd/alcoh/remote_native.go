//go:build !js && !wasip1 && tslite

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cxykevin/alcoh/internal/acp"
	"github.com/cxykevin/alcoh/internal/i18n"
	"github.com/cxykevin/alcoh/internal/remote"
	"github.com/cxykevin/alcoh/internal/term"
)

// remoteSetupConfig 是 --remote-* 模式的启动参数。
type remoteSetupConfig struct {
	// Instant 是直接连接的 tailnet 主机名；为空时用 -c 的列表选择器。
	Instant string
	// List 表示启动时检索并让用户从 alk- 实例中挑一台。
	List bool
	// ControlURL 是控制平面地址（自建 Headscale 等）；为空用官方 Tailscale。
	ControlURL string
	// AuthKey 是预认证密钥；为空走交互登录。
	AuthKey string
	// TrustedDomains 是控制平面域名白名单；为空时按 ControlURL 自动推导。
	TrustedDomains []string
	// LoginURL 是额外信任的登录主机（Headscale 风格）；为空时按 ControlURL 推导。
	LoginURL string
	// Timeout 是等待节点上线的上限。
	Timeout time.Duration
	// Port 是目标 alkaid0 的 ACP 端口。
	Port uint16
	// Key 是目标 alkaid0 的访问密钥（Server.Key）。
	Key string
	// Endpoint 是 ACP 的 WebSocket 端点路径（默认 /acp）。
	Endpoint string
	// CWD 是对方会话工作目录。
	CWD string
	// ConfigPath 是 alcoh 配置文件路径：登录状态与登录链接都放在同目录。
	ConfigPath string
	// OpenTerminal 只在需要选择器时调用；返回的终端可继续交给主界面复用。
	OpenTerminal func() (term.Terminal, error)
}

// remoteSetup 是 --remote-* 模式的产物。
type remoteSetup struct {
	Backend       acp.Backend
	DirHistoryKey string
	// Terminal 是选择器用过的终端；nil 表示主界面自己打开。
	Terminal term.Terminal
	// Cleanup 关闭本地转发与 tailnet 节点。
	Cleanup func()
}

// setupRemote 建立内嵌 tailnet 节点，检索/选择目标实例，并起本地 7 层转发。
// 全程不创建虚拟网卡：连接由 tslite 的用户态网络栈建立。
func setupRemote(cfg remoteSetupConfig) (remoteSetup, error) {
	loginURLPath := remote.LoginURLPathNear(cfg.ConfigPath)
	node := remote.Open(remote.Options{
		StateDir:       remote.StateDirNear(cfg.ConfigPath),
		ControlURL:     cfg.ControlURL,
		AuthKey:        cfg.AuthKey,
		TrustedDomains: cfg.TrustedDomains,
		LoginURL:       cfg.LoginURL,
		Timeout:        cfg.Timeout,
		AuthURL: func(u string) {
			fmt.Fprintf(os.Stderr, i18n.T("请在浏览器打开以下链接完成 tailnet 登录：\n%s\n"), u)
			fmt.Fprintf(os.Stderr, i18n.T("链接已写入 %s\n"), loginURLPath)
			if err := os.WriteFile(loginURLPath, []byte(u+"\n"), 0o600); err != nil {
				fmt.Fprintln(os.Stderr, i18n.T("写入登录链接失败: %s", err))
			}
		},
	})
	cleanupNode := func() { _ = node.Close() }

	fmt.Fprintf(os.Stderr, i18n.T("正在连接 tailnet（节点 %s）…\n"), node.Hostname())
	if err := node.Up(context.Background()); err != nil {
		cleanupNode()
		return remoteSetup{}, err
	}

	host := strings.TrimSpace(cfg.Instant)
	var reused term.Terminal
	if host == "" {
		peers, err := node.Peers(context.Background())
		if err != nil {
			cleanupNode()
			return remoteSetup{}, err
		}
		if len(peers) == 0 {
			cleanupNode()
			return remoteSetup{}, errors.New(i18n.T("tailnet 上没有在线的 alkaid0 实例（主机名以 alk- 开头）"))
		}
		t, err := cfg.OpenTerminal()
		if err != nil {
			cleanupNode()
			return remoteSetup{}, err
		}
		picked, err := remote.PickPeer(t, peers)
		if err != nil {
			cleanupNode()
			return remoteSetup{}, err
		}
		host = picked.HostName
		reused = t
	} else if !remote.IsAlkaid0Hostname(host) {
		// 允许 --remote-instant 指定任意 tailnet 主机名，但提示一下约定。
		fmt.Fprintln(os.Stderr, i18n.T("注意：%s 不是 alk- 前缀，仍按指定名称连接", host))
	}

	proxy, err := remote.StartProxy(node.DialContext, host, cfg.Port)
	if err != nil {
		cleanupNode()
		return remoteSetup{}, err
	}
	fmt.Fprintf(os.Stderr, i18n.T("已通过 tailnet 连接 %s，本地转发 %s → %s\n"),
		host, proxy.Addr(), proxy.Target())

	urlStr := proxy.WSURL(cfg.Endpoint, cfg.Key)
	// 本地转发就绪后先做一次 WS 握手预检：只有认证失败（401/403）才提前
	// 报出可操作的提示，避免用户拿到裸的 "websocket: bad handshake"。
	if status, perr := acp.ProbeWSAuth(context.Background(), urlStr, 5*time.Second); perr != nil && acp.IsWSAuthFailure(status) {
		_ = proxy.Close()
		cleanupNode()
		if cfg.Key == "" {
			return remoteSetup{}, errors.New(i18n.T("目标 %s 拒绝了未携带访问密钥的连接（HTTP %d）：请用 --remote-key 或 -key 指定 alkaid0 的 Server.Key", host, status))
		}
		return remoteSetup{}, errors.New(i18n.T("目标 %s 拒绝了访问密钥（HTTP %d）：--remote-key / -key 与 alkaid0 的 Server.Key 不一致", host, status))
	}
	return remoteSetup{
		Backend:       newWSBackend(urlStr, cfg.CWD),
		DirHistoryKey: "remote:" + strings.ToLower(host),
		Terminal:      reused,
		Cleanup: func() {
			_ = proxy.Close()
			cleanupNode()
		},
	}, nil
}
