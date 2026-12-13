//go:build !js && !wasip1

// Package remote 通过内嵌的 tslite 节点（与 alkaid0 随行同一实现）访问
// tailnet 上的 alkaid0 实例。
//
// 节点完全跑在用户态网络栈里：不创建 tun 设备、不改动系统路由，也不注册
// 虚拟网卡；对 alkaid0 的访问统一由本地 7 层反向代理（proxy.go）转发。
package remote

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/cxykevin/tslite"

	"github.com/cxykevin/alcoh/product"
)

// HostnamePrefix 是 alkaid0 随行节点的主机名前缀，客户端按它探测实例。
const HostnamePrefix = "alk-"

// DefaultTimeout 是等待 tailnet 节点上线（含交互登录完成）的默认上限。
const DefaultTimeout = 90 * time.Second

// DefaultPort 是 alkaid0 的 ACP（WebSocket）默认端口，与 alkaid0
// config/structs/rpc.go 的 Server.Port 默认值一致。
const DefaultPort = 7433

// Peer 是 tailnet 上一台可达的 alkaid0 实例。
type Peer struct {
	// HostName 是节点主机名（alk- 开头），也是连接时使用的地址。
	HostName string
	// DNSName 是 MagicDNS 全名（已去掉结尾的点）；未开启 MagicDNS 时为空。
	DNSName string
	// Online 是控制平面报告的在线状态。
	Online bool
	// IPs 是节点的 tailnet 地址（IPv4 在前）。
	IPs []string
}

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
			UserAgent: "alcoh/" + product.Version,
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

// IsAlkaid0Hostname 报告主机名是否是 alkaid0 随行节点（alk- 前缀，大小写不敏感）。
func IsAlkaid0Hostname(name string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), HostnamePrefix)
}

// sortPeers 按主机名排序，保证选择器与输出稳定。
func sortPeers(peers []Peer) {
	sort.Slice(peers, func(i, j int) bool { return peers[i].HostName < peers[j].HostName })
}

// DefaultHostname 返回本机节点名：alcoh-<本机主机名>，只保留 DNS 标签
// 允许的字符；主机名不可用时退回 "alcoh"。
func DefaultHostname() string {
	name, err := os.Hostname()
	if err != nil || strings.TrimSpace(name) == "" {
		return "alcoh"
	}
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '.':
			return r
		default:
			return '-'
		}
	}, name)
	name = strings.Trim(name, "-.")
	if name == "" {
		return "alcoh"
	}
	return "alcoh-" + name
}

// StateDirNear 返回登录状态目录：配置文件同目录下的 remote/。参数是
// alcoh 配置文件的完整路径（见 config.Path）。
func StateDirNear(configPath string) string {
	dir := filepath.Dir(strings.TrimSpace(configPath))
	if dir == "" || dir == "." {
		return "remote"
	}
	return filepath.Join(dir, "remote")
}

// LoginURLPathNear 返回交互登录链接文件路径（与配置文件同目录的
// ts_url.txt，和 alkaid0 随行使用的文件名一致）。
func LoginURLPathNear(configPath string) string {
	dir := filepath.Dir(strings.TrimSpace(configPath))
	if dir == "" || dir == "." {
		return "ts_url.txt"
	}
	return filepath.Join(dir, "ts_url.txt")
}
