//go:build !js && !wasip1 && tslite

package remote

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
