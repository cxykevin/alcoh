//go:build !js && !wasip1 && tslite

package remote

import (
	"bytes"
	"errors"
	"testing"

	"github.com/cxykevin/alcoh/internal/input"
	"github.com/cxykevin/alcoh/internal/term"
)

// fakeTerm 是一个只用于测试的 Terminal：事件从预置通道读取，输出收集到缓冲区。
type fakeTerm struct {
	events chan term.Event
	out    bytes.Buffer
}

func newFakeTerm(events ...term.Event) *fakeTerm {
	ch := make(chan term.Event, len(events))
	for _, ev := range events {
		ch <- ev
	}
	return &fakeTerm{events: ch}
}

func (f *fakeTerm) EnterRaw() error              { return nil }
func (f *fakeTerm) ExitRaw() error               { return nil }
func (f *fakeTerm) Size() (int, int)             { return 80, 24 }
func (f *fakeTerm) Events() <-chan term.Event    { return f.events }
func (f *fakeTerm) Write(p []byte) error         { f.out.Write(p); return nil }
func (f *fakeTerm) CopyToClipboard(string) error { return nil }

func keyEvents(keys ...input.KeyEvent) []term.Event {
	out := make([]term.Event, len(keys))
	for i, k := range keys {
		out[i] = term.Event{Kind: term.EventKey, Key: k}
	}
	return out
}

// TestPromptSecretTUI 校验掩码输入：字符累积、退格删除、回车确认、Esc 取消。
func TestPromptSecretTUI(t *testing.T) {
	ft := newFakeTerm(keyEvents(
		input.RuneKey('a', input.ModNone),
		input.RuneKey('b', input.ModNone),
		input.SimpleKey(input.KeyBackspace),
		input.RuneKey('c', input.ModNone),
		input.SimpleKey(input.KeyEnter),
	)...)
	got, err := PromptSecretTUI(ft, "输入密钥")
	if err != nil {
		t.Fatalf("PromptSecretTUI error: %v", err)
	}
	if got != "ac" {
		t.Fatalf("PromptSecretTUI = %q, want %q", got, "ac")
	}
}

// TestPromptSecretTUICancel 校验 Esc 取消返回 ErrCancelled。
func TestPromptSecretTUICancel(t *testing.T) {
	ft := newFakeTerm(keyEvents(input.SimpleKey(input.KeyEsc))...)
	_, err := PromptSecretTUI(ft, "输入密钥")
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("PromptSecretTUI cancel err = %v, want ErrCancelled", err)
	}
}

// TestPromptConfirmTUI 校验 y/n/Enter 的确认结果。
func TestPromptConfirmTUI(t *testing.T) {
	cases := []struct {
		name string
		key  input.KeyEvent
		def  bool
		want bool
	}{
		{"y", input.RuneKey('y', input.ModNone), false, true},
		{"n", input.RuneKey('n', input.ModNone), true, false},
		{"enter 取默认 true", input.SimpleKey(input.KeyEnter), true, true},
		{"enter 取默认 false", input.SimpleKey(input.KeyEnter), false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ft := newFakeTerm(keyEvents(tc.key)...)
			if got := PromptConfirmTUI(ft, "记住？", tc.def); got != tc.want {
				t.Fatalf("PromptConfirmTUI = %v, want %v", got, tc.want)
			}
		})
	}
}
