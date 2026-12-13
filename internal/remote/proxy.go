//go:build !js && !wasip1

package remote

import (
	"context"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
)

// DialFunc 是 tailnet 拨号函数（Node.DialContext 满足它）。
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// Proxy 是本地 7 层转发：在 127.0.0.1 的随机端口上接收 HTTP 请求，原样
// 转发给 tailnet 上的目标主机（含 WebSocket Upgrade）。底层连接由 tslite
// 的用户态网络栈建立，因此不创建虚拟网卡。
type Proxy struct {
	ln     net.Listener
	srv    *http.Server
	target string
}

// StartProxy 在回环地址上启动转发，把请求全部发给 targetHost:targetPort。
// dial 通常传 Node.DialContext；测试可注入直连拨号器。
func StartProxy(dial DialFunc, targetHost string, targetPort uint16) (*Proxy, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	target := net.JoinHostPort(targetHost, strconv.Itoa(int(targetPort)))

	tr := &http.Transport{
		// 只用传进来的拨号器：目标主机名是 tailnet 名字，系统 DNS 解析不到。
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dial(ctx, network, target)
		},
		// 不要协商 HTTP/2：ACP 走 HTTP/1.1 的 WebSocket Upgrade。
		ForceAttemptHTTP2: false,
	}
	rp := &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.URL.Scheme = "http"
			req.URL.Host = target
			req.Host = target
		},
		Transport: tr,
	}
	srv := &http.Server{Handler: rp}
	p := &Proxy{ln: ln, srv: srv, target: target}
	go func() { _ = srv.Serve(ln) }()
	return p, nil
}

// Target 返回转发的目标（host:port）。
func (p *Proxy) Target() string { return p.target }

// Addr 返回本地监听地址（127.0.0.1:port）。
func (p *Proxy) Addr() string { return p.ln.Addr().String() }

// WSURL 构造本地 WebSocket 地址：path 是 ACP 端点（默认 /acp），key 非空时
// 作为 query 参数附加（与 alkaid0 的 Server.Key 鉴权方式一致）。
func (p *Proxy) WSURL(path, key string) string {
	if path == "" {
		path = "/acp"
	}
	u := url.URL{Scheme: "ws", Host: p.ln.Addr().String(), Path: path}
	if key != "" {
		u.RawQuery = url.Values{"key": {key}}.Encode()
	}
	return u.String()
}

// Close 停止转发。可重复调用。
func (p *Proxy) Close() error {
	err := p.srv.Close()
	if cerr := p.ln.Close(); err == nil {
		err = cerr
	}
	return err
}
