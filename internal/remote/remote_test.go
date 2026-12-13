//go:build !js && !wasip1

package remote

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// TestIsAlkaid0Hostname 验证 alk- 前缀探测（大小写、空白不敏感）。
func TestIsAlkaid0Hostname(t *testing.T) {
	cases := map[string]bool{
		"alk-myhost":     true,
		"ALK-MyHost":     true,
		"  alk-box  ":    true,
		"myhost":         false,
		"alkaid0":        false,
		"":               false,
		"alk-other-box":  true, // 前缀匹配，不做更强的语义校验
		"not-alk-host":   false,
		"alk-":           true,
		"xalk-myhost":    false,
		"alk-myhost.lan": true,
	}
	for in, want := range cases {
		if got := IsAlkaid0Hostname(in); got != want {
			t.Errorf("IsAlkaid0Hostname(%q) = %v, want %v", in, got, want)
		}
	}
}

// TestStateAndLoginPathsNearConfig 验证登录状态与链接都放在配置文件同目录。
func TestStateAndLoginPathsNearConfig(t *testing.T) {
	cfg := filepath.Join("/home/u/.config", "alcoh", "config.json")
	if got, want := StateDirNear(cfg), filepath.Join("/home/u/.config", "alcoh", "remote"); got != want {
		t.Errorf("StateDirNear = %q, want %q", got, want)
	}
	if got, want := LoginURLPathNear(cfg), filepath.Join("/home/u/.config", "alcoh", "ts_url.txt"); got != want {
		t.Errorf("LoginURLPathNear = %q, want %q", got, want)
	}
	// 空配置路径退化为当前目录下的相对路径。
	if got := StateDirNear(""); got != "remote" {
		t.Errorf("StateDirNear(\"\") = %q", got)
	}
}

// TestDefaultHostnameSanitized 验证本机节点名只含 DNS 标签字符且有 alcoh 前缀。
func TestDefaultHostnameSanitized(t *testing.T) {
	name := DefaultHostname()
	if name == "" {
		t.Fatal("DefaultHostname returned empty")
	}
	if name != "alcoh" && !strings.HasPrefix(name, "alcoh-") {
		t.Fatalf("DefaultHostname = %q, want alcoh-<host>", name)
	}
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.'
		if !ok {
			t.Fatalf("DefaultHostname %q contains invalid rune %q", name, r)
		}
	}
}

// TestSortPeers 验证选择器列表按主机名稳定排序。
func TestSortPeers(t *testing.T) {
	peers := []Peer{{HostName: "alk-c"}, {HostName: "alk-a"}, {HostName: "alk-b"}}
	sortPeers(peers)
	got := []string{peers[0].HostName, peers[1].HostName, peers[2].HostName}
	want := []string{"alk-a", "alk-b", "alk-c"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sortPeers = %v, want %v", got, want)
		}
	}
}

// TestStartProxyForwards 验证本地 7 层转发：请求原样到达目标、响应回传，
// 且拨号走注入的 dial（这里是直连拨号器，等价于 tslite 的用户态拨号）。
func TestStartProxyForwards(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Got-Path", r.URL.Path)
		w.Header().Set("X-Got-Auth", r.URL.Query().Get("key"))
		_, _ = io.WriteString(w, "hello-from-alkaid0")
	}))
	defer upstream.Close()

	dial := func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, upstream.Listener.Addr().String())
	}
	host, port := splitHostPort(t, upstream.Listener.Addr().String())
	p, err := StartProxy(dial, host, port)
	if err != nil {
		t.Fatalf("StartProxy: %v", err)
	}
	defer p.Close()

	// WSURL 给出的是 ws:// 地址（给 WebSocket 客户端用）；这里改用 http://
	// 访问同一转发端口验证普通 HTTP 请求的透传，query 参数保持原样。
	httpURL := "http://" + p.Addr() + "/acp?key=sekret"
	resp, err := http.Get(httpURL)
	if err != nil {
		t.Fatalf("GET via proxy: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "hello-from-alkaid0" {
		t.Fatalf("body = %q", body)
	}
	if got := resp.Header.Get("X-Got-Path"); got != "/acp" {
		t.Fatalf("upstream path = %q", got)
	}
	if got := resp.Header.Get("X-Got-Auth"); got != "sekret" {
		t.Fatalf("upstream key = %q", got)
	}
}

// TestWSURL 验证 WebSocket 地址构造：默认端点、密钥作为 query 参数。
func TestWSURL(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	p := &Proxy{ln: ln}
	base := "ws://" + ln.Addr().String()
	if got := p.WSURL("", ""); got != base+"/acp" {
		t.Fatalf("WSURL plain = %q, want %q", got, base+"/acp")
	}
	if got := p.WSURL("/acp", "k ey"); got != base+"/acp?key=k+ey" {
		t.Fatalf("WSURL with key = %q", got)
	}
}

// splitHostPort 把 host:port 拆成主机名与端口。
func splitHostPort(t *testing.T, addr string) (string, uint16) {
	t.Helper()
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("bad addr %q: %v", addr, err)
	}
	port := 0
	for _, r := range portStr {
		port = port*10 + int(r-'0')
	}
	return host, uint16(port)
}
