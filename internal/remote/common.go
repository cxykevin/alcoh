// Package remote 通过内嵌的 tslite 节点（与 alkaid0 随行同一实现）访问
// tailnet 上的 alkaid0 实例。
//
// 节点完全跑在用户态网络栈里：不创建 tun 设备、不改动系统路由，也不注册
// 虚拟网卡；对 alkaid0 的访问统一由本地 7 层反向代理（proxy.go）转发。
//
// tslite 依赖较大，默认构建不编入：只有带 `-tags tslite` 时才编译真实现
// （remote.go / proxy.go / selector.go）；其余情况使用 stub.go 的占位实现，
// 调用会被拒绝并提示需要带标签重新构建。
package remote

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/cxykevin/alcoh/internal/i18n"
)

// HostnamePrefix 是 alkaid0 随行节点的主机名前缀，客户端按它探测实例。
const HostnamePrefix = "alk-"

// DefaultTimeout 是等待 tailnet 节点上线（含交互登录完成）的默认上限。
const DefaultTimeout = 90 * time.Second

// DefaultPort 是 alkaid0 的 ACP（WebSocket）默认端口，与 alkaid0
// config/structs/rpc.go 的 Server.Port 默认值一致。
const DefaultPort = 7433

// ErrNotCompiled 表示当前二进制未编入 tslite（需要 -tags tslite 构建）。
var ErrNotCompiled = errors.New(i18n.T("当前二进制未编入 tailnet 直连支持（需要 -tags tslite 构建）"))

// ErrCancelled 表示用户取消了选择（Esc / q / 终端退出）。
var ErrCancelled = errors.New(i18n.T("已取消"))

// DialFunc 是 tailnet 拨号函数（Node.DialContext 满足它）。
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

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

// IsAlkaid0Hostname 报告主机名是否是 alkaid0 随行节点（alk- 前缀，大小写不敏感）。
func IsAlkaid0Hostname(name string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), HostnamePrefix)
}

// KeyID 返回随行服务器访问密钥在 conn.keys 里的分桶标识。同一主机在不同
// 控制平面下可能是两台机器，所以标识包含控制平面、主机名与端口；统一
// 小写并去掉控制平面尾部斜杠，使等价写法落到同一条记忆。
func KeyID(controlURL, host string, port uint16) string {
	if port == 0 {
		port = DefaultPort
	}
	ctl := strings.ToLower(strings.TrimRight(strings.TrimSpace(controlURL), "/"))
	h := strings.ToLower(strings.TrimSpace(host))
	return "remote:" + ctl + "/" + h + ":" + strconv.Itoa(int(port))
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

// TrustedDomainsFor 由控制平面地址推导需要信任的 DNS 后缀：自建 Headscale
// 的登录跳转与 DERP bootstrap 都在它自己的域名下。未配置控制平面时返回
// nil（沿用 tslite 默认的 tailscale.com / tailscale.io）。
func TrustedDomainsFor(controlURL string) []string {
	u, err := url.Parse(strings.TrimSpace(controlURL))
	if err != nil || u.Host == "" {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return nil
	}
	return []string{host}
}
