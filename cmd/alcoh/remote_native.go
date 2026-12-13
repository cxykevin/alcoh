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
	"github.com/cxykevin/alcoh/internal/config"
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

	// reused 是选择器/密钥输入用过的终端；惰性打开一次，最终交给主界面复用。
	var reused term.Terminal
	openTerm := func() (term.Terminal, error) {
		if reused != nil {
			return reused, nil
		}
		t, err := cfg.OpenTerminal()
		if err != nil {
			return nil, err
		}
		reused = t
		return t, nil
	}

	host := strings.TrimSpace(cfg.Instant)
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
		t, err := openTerm()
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

	urlStr, err := resolveRemoteAccessKey(proxy, host, cfg, openTerm)
	if err != nil {
		_ = proxy.Close()
		cleanupNode()
		return remoteSetup{}, err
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

// remoteKeyProbeTimeout 是访问密钥预检（本地转发 → tailnet → 对端握手）的超时。
const remoteKeyProbeTimeout = 10 * time.Second

// maxRemoteKeyTries 是 tailnet 直连时交互输入访问密钥的最多尝试次数。
const maxRemoteKeyTries = 3

// resolveRemoteAccessKey 决定转发到 alkaid0 时使用的访问密钥：
//   - --remote-key / -key 显式给出时直接使用（不落盘）；
//   - 否则读取该随行服务器的记忆（conn.keys）；
//   - 都没有则提示用户手动输入（不回显）；认证成功后询问是否记住。
//
// 记忆里的密钥失效（401/403）时先清除，再走交互输入；非认证错误不据此
// 索要密钥，交给主连接报错。
func resolveRemoteAccessKey(proxy *remote.Proxy, host string, cfg remoteSetupConfig, openTerm func() (term.Terminal, error)) (string, error) {
	keyID := remote.KeyID(cfg.ControlURL, host, cfg.Port)
	urlFor := func(key string) string { return proxy.WSURL(cfg.Endpoint, key) }
	key := strings.TrimSpace(cfg.Key)
	remembered := false
	if key == "" {
		key = config.LoadConnKey(keyID)
		remembered = key != ""
	}
	entered := false
	tries := 0
	for {
		status, perr := acp.ProbeWSAuth(context.Background(), urlFor(key), remoteKeyProbeTimeout)
		if perr == nil {
			// 认证通过：本次是用户手动输入的密钥时，在 TUI 里询问是否记入 conn.keys。
			if entered && key != "" {
				if t, err := openTerm(); err == nil {
					if remote.PromptConfirmTUI(t, i18n.T("记住 %s 的访问密钥？下次启动自动使用", host), false) {
						if err := config.SaveConnKey(keyID, key); err != nil {
							fmt.Fprintln(os.Stderr, i18n.T("记住访问密钥失败: %s", err))
						}
					}
				}
			}
			return urlFor(key), nil
		}
		if !acp.IsWSAuthFailure(status) {
			// 网络不可达 / 端点不是 WS 等：不当作密钥问题。
			return urlFor(key), nil
		}
		if remembered {
			_ = config.SaveConnKey(keyID, "")
			remembered = false
			key = ""
			fmt.Fprintln(os.Stderr, i18n.T("记住的访问密钥已失效，已清除"))
		}
		if tries >= maxRemoteKeyTries {
			return "", errors.New(i18n.T("访问密钥连续 %d 次认证失败", maxRemoteKeyTries))
		}
		tries++
		prompt := i18n.T("请输入 %s 的访问密钥（输入不回显）: ", host)
		if tries > 1 || key != "" {
			prompt = i18n.T("%s 的访问密钥认证失败（HTTP %d），请重新输入（输入不回显）: ", host, status)
		}
		t, err := openTerm()
		if err != nil {
			return "", err
		}
		line, err := remote.PromptSecretTUI(t, prompt)
		if err != nil && strings.TrimSpace(line) == "" {
			// Esc / Ctrl+C 取消或读取失败。
			return "", errors.New(i18n.T("已取消输入访问密钥"))
		}
		key = strings.TrimSpace(line)
		if key == "" {
			return "", errors.New(i18n.T("访问密钥为空，已取消连接"))
		}
		entered = true
	}
}
