//go:build !js && !wasip1 && tslite

package remote

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/cxykevin/tslite"

	"github.com/cxykevin/alcoh/product"
)

// Options 是内嵌 tslite 节点的参数。
type Options struct {
	// StateDir 是登录状态目录（alcoh 放在配置文件同目录下）。
	StateDir string
	// Hostname 是本机节点名；为空时用 alcoh-<本机主机名>。
	Hostname string
	// ControlURL 是控制平面地址（自建 Headscale 等）；为空时用官方 Tailscale。
	ControlURL string
	// AuthKey 是预认证密钥；为空时走交互登录（AuthURL 回调）。
	AuthKey string
	// TrustedDomains 是控制平面域名白名单；为空时按 ControlURL 自动推导。
	TrustedDomains []string
	// LoginURL 是额外信任的登录主机（Headscale 风格）；为空时按 ControlURL 推导。
	LoginURL string
	// AuthURL 在需要交互登录时被调用，可能拿到多个不同的链接。
	AuthURL func(url string)
	// Logf 是调试日志；nil 时丢弃。
	Logf func(format string, args ...any)
	// Timeout 是等待节点上线的上限；<=0 时用 DefaultTimeout。
	Timeout time.Duration
}

// Node 是一个内嵌的 tailnet 节点。
type Node struct {
	srv      *tslite.Server
	hostname string
	timeout  time.Duration
}

// Open 构造节点（不联网）。登录状态保存在 opts.StateDir 下，重启后自动复用。
func Open(opts Options) *Node {
	hostname := strings.TrimSpace(opts.Hostname)
	if hostname == "" {
		hostname = DefaultHostname()
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}

	// 自建控制平面时，登录跳转与 DERP bootstrap 都在它自己的域名下；未显式
	// 配置白名单时按 ControlURL 推导，避免交互登录因为默认只信任
	// tailscale.com / tailscale.io 而拿不到链接。
	trusted := opts.TrustedDomains
	if len(trusted) == 0 {
		trusted = TrustedDomainsFor(opts.ControlURL)
	}
	loginURL := strings.TrimSpace(opts.LoginURL)
	if loginURL == "" && len(trusted) > 0 {
		loginURL = "https://" + trusted[0]
	}

	srv := &tslite.Server{
		Dir:        opts.StateDir,
		Hostname:   hostname,
		AuthKey:    strings.TrimSpace(opts.AuthKey),
		ControlURL: strings.TrimSpace(opts.ControlURL),
		// 显式使用系统拨号器：tslite 默认的 netns 拨号器会按探测到的默认
		// 网卡绑定 SO_BINDTODEVICE，在 Clash TUN / VPN 这类策略路由环境里
		// 会绕过路由表，控制面请求可能永久挂起。
		SystemDial: (&net.Dialer{Timeout: 30 * time.Second}).DialContext,
		AuthURL:    opts.AuthURL,
		Logf:       logf,
		UserLogf:   logf,
		TSLite: tslite.TSLiteConfig{
			UserAgent:      "alcoh/" + product.Version,
			TrustedDomains: trusted,
			LoginURL:       loginURL,
		},
	}
	return &Node{srv: srv, hostname: hostname, timeout: timeout}
}

// Hostname 返回本机节点名。
func (n *Node) Hostname() string { return n.hostname }

// Up 连接 tailnet 并等待节点就绪。需要交互登录时会一直等到登录完成或超时
// （默认 90s）；超时后 tslite 仍在后台轮询登录，重新运行即可继续。
func (n *Node) Up(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, n.timeout)
	defer cancel()
	if _, err := n.srv.Up(ctx); err != nil {
		return fmt.Errorf("tailnet 节点上线失败: %w", err)
	}
	return nil
}

// Peers 通过 tslite 的 local API 列出 tailnet 上在线、主机名为 alk-<x> 的
// 设备（即开启了随行的 alkaid0 实例），按主机名排序。
func (n *Node) Peers(ctx context.Context) ([]Peer, error) {
	lc, err := n.srv.LocalClient()
	if err != nil {
		return nil, fmt.Errorf("读取 tailnet 状态失败: %w", err)
	}
	st, err := lc.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取 tailnet 状态失败: %w", err)
	}
	out := make([]Peer, 0, len(st.Peer))
	for _, p := range st.Peer {
		if p == nil || !IsAlkaid0Hostname(p.HostName) || !p.Online {
			continue
		}
		ips := make([]string, 0, len(p.TailscaleIPs))
		for _, ip := range p.TailscaleIPs {
			if ip.IsValid() {
				ips = append(ips, ip.String())
			}
		}
		out = append(out, Peer{
			HostName: p.HostName,
			DNSName:  strings.TrimSuffix(p.DNSName, "."),
			Online:   p.Online,
			IPs:      ips,
		})
	}
	sortPeers(out)
	return out, nil
}

// DialContext 在 tailnet 上拨号（用户态，不经过系统网卡）。
func (n *Node) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return n.srv.Dial(ctx, network, addr)
}

// Close 关闭节点。可重复调用。
func (n *Node) Close() error {
	if err := n.srv.Close(); err != nil && !strings.Contains(err.Error(), "closed") {
		return err
	}
	return nil
}
