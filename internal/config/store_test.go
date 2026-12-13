package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoadMissingFallsBackToDefaults(t *testing.T) {
	if runtime.GOOS == "js" || runtime.GOOS == "wasip1" {
		t.Skip("filesystem unavailable")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if runtime.GOOS == "windows" {
		t.Setenv("AppData", dir)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != currentVersion || got.ColorMode != "auto" {
		t.Fatalf("defaults = %#v", got)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	if runtime.GOOS == "js" || runtime.GOOS == "wasip1" {
		t.Skip("filesystem unavailable")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if runtime.GOOS == "windows" {
		t.Setenv("AppData", dir)
	}
	want := Defaults()
	want.ColorMode = "256"
	want.ToolsExpanded = true
	if err := Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.ColorMode != want.ColorMode || !got.ToolsExpanded {
		t.Fatalf("loaded = %#v", got)
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
}

// TestRemoteConfigRoundTrip 验证随行服务器默认参数写入配置文件后能完整读回，
// 且未配置端口时回落到默认 7433。
func TestRemoteConfigRoundTrip(t *testing.T) {
	if runtime.GOOS == "js" || runtime.GOOS == "wasip1" {
		t.Skip("filesystem unavailable")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if runtime.GOOS == "windows" {
		t.Setenv("AppData", dir)
	}
	want := Defaults()
	want.Remote = &RemoteConfig{
		ControlURL:     "https://ts.example.com",
		Hostname:       "alk-box",
		TrustedDomains: []string{"ts.example.com"},
		LoginURL:       "https://login.example.com",
		Port:           8443,
	}
	if err := Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Remote == nil {
		t.Fatal("remote = nil, want configured remote")
	}
	if got.Remote.ControlURL != want.Remote.ControlURL ||
		got.Remote.Hostname != want.Remote.Hostname ||
		got.Remote.LoginURL != want.Remote.LoginURL ||
		got.Remote.Port != want.Remote.Port ||
		len(got.Remote.TrustedDomains) != 1 || got.Remote.TrustedDomains[0] != "ts.example.com" {
		t.Fatalf("remote = %#v, want %#v", got.Remote, want.Remote)
	}

	// 文件里没有 remote 段：Load 不凭空生成它（/plugins 配置树不会被污染）。
	if err := Save(Values{Version: currentVersion, ColorMode: "auto"}); err != nil {
		t.Fatal(err)
	}
	got, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Remote != nil {
		t.Fatalf("remote = %#v, want nil for config without remote section", got.Remote)
	}

	// 已有 remote 段但没写端口：加载后补默认 7433。
	if err := Save(Values{Version: currentVersion, ColorMode: "auto", Remote: &RemoteConfig{Hostname: "alk-box"}}); err != nil {
		t.Fatal(err)
	}
	got, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Remote == nil || got.Remote.Port != 7433 {
		t.Fatalf("remote = %#v, want default port 7433", got.Remote)
	}
}
