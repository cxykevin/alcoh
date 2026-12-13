//go:build !tslite || js || wasip1

package remote

import (
	"context"
	"errors"
	"testing"
)

// TestStubRejectsNetwork 验证未编入 tslite 时占位实现拒绝所有联网操作，
// 并返回可识别的 ErrNotCompiled。
func TestStubRejectsNetwork(t *testing.T) {
	node := Open(Options{})
	if err := node.Up(context.Background()); !errors.Is(err, ErrNotCompiled) {
		t.Fatalf("Up err = %v, want ErrNotCompiled", err)
	}
	if _, err := node.Peers(context.Background()); !errors.Is(err, ErrNotCompiled) {
		t.Fatalf("Peers err = %v, want ErrNotCompiled", err)
	}
	if _, err := node.DialContext(context.Background(), "tcp", "alk-x:7433"); !errors.Is(err, ErrNotCompiled) {
		t.Fatalf("DialContext err = %v, want ErrNotCompiled", err)
	}
	if _, err := StartProxy(nil, "alk-x", 7433); !errors.Is(err, ErrNotCompiled) {
		t.Fatalf("StartProxy err = %v, want ErrNotCompiled", err)
	}
	if _, err := PickPeer(nil, []Peer{{HostName: "alk-x"}}); !errors.Is(err, ErrNotCompiled) {
		t.Fatalf("PickPeer err = %v, want ErrNotCompiled", err)
	}
}
