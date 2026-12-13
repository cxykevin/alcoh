package remote

import (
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

// TestTrustedDomainsFor 验证从控制平面地址推导域名白名单：只有自建地址才
// 产生白名单，官方/空地址沿用 tslite 默认。
func TestTrustedDomainsFor(t *testing.T) {
	cases := map[string][]string{
		"https://headscale.example.com": {"headscale.example.com"},
		"http://hs.local:8080":          {"hs.local"},
		"":                              nil,
		"not a url":                     nil,
	}
	for in, want := range cases {
		got := TrustedDomainsFor(in)
		if len(got) != len(want) {
			t.Errorf("TrustedDomainsFor(%q) = %v, want %v", in, got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("TrustedDomainsFor(%q) = %v, want %v", in, got, want)
			}
		}
	}
}

// TestKeyIDNormalizesServerIdentity 验证访问密钥记忆的分桶标识：控制平面与
// 主机名大小写/尾部斜杠归一，端口 0 回落到默认端口。
func TestKeyIDNormalizesServerIdentity(t *testing.T) {
	cases := []struct {
		controlURL string
		host       string
		port       uint16
		want       string
	}{
		{"https://ts.example.com", "alk-box", 7433, "remote:https://ts.example.com/alk-box:7433"},
		{"https://ts.example.com/", "ALK-Box", 0, "remote:https://ts.example.com/alk-box:7433"},
		{"", "alk-box", 1234, "remote:/alk-box:1234"},
		{"  HTTPS://Ts.Example.COM//  ", " alk-box ", 7433, "remote:https://ts.example.com/alk-box:7433"},
	}
	for _, c := range cases {
		if got := KeyID(c.controlURL, c.host, c.port); got != c.want {
			t.Errorf("KeyID(%q, %q, %d) = %q, want %q", c.controlURL, c.host, c.port, got, c.want)
		}
	}
}
