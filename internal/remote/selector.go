//go:build !js && !wasip1

package remote

import (
	"errors"
	"strings"

	"github.com/cxykevin/alcoh/internal/input"
	"github.com/cxykevin/alcoh/internal/renderer"
	"github.com/cxykevin/alcoh/internal/term"
)

// ErrCancelled 表示用户取消了选择（Esc / q / 终端退出）。
var ErrCancelled = errors.New("已取消")

// PickPeer 用全屏 TUI 让用户选择一台 alkaid0 实例：↑/↓（或 k/j）移动、
// 回车确认、Esc/q 取消。调用方负责在之后继续使用该终端（进入主界面）。
func PickPeer(t term.Terminal, peers []Peer) (Peer, error) {
	if len(peers) == 0 {
		return Peer{}, errors.New("没有可选的 alkaid0 实例")
	}
	if err := t.EnterRaw(); err != nil {
		return Peer{}, err
	}
	defer func() { _ = t.ExitRaw() }()

	sel := 0
	for {
		w, h := t.Size()
		if w <= 0 {
			w = 80
		}
		if h <= 0 {
			h = 24
		}
		if err := t.Write(pickerFrame(w, h, peers, sel)); err != nil {
			return Peer{}, err
		}
		ev, ok := <-t.Events()
		if !ok {
			return Peer{}, ErrCancelled
		}
		switch ev.Kind {
		case term.EventQuit:
			return Peer{}, ErrCancelled
		case term.EventKey:
			switch ev.Key.Type {
			case input.KeyUp:
				sel = wrapIndex(sel-1, len(peers))
			case input.KeyDown:
				sel = wrapIndex(sel+1, len(peers))
			case input.KeyEnter:
				return peers[sel], nil
			case input.KeyEsc:
				return Peer{}, ErrCancelled
			case input.KeyRune:
				switch ev.Key.Rune {
				case 'k':
					sel = wrapIndex(sel-1, len(peers))
				case 'j':
					sel = wrapIndex(sel+1, len(peers))
				case 'q':
					return Peer{}, ErrCancelled
				}
			}
		}
	}
}

// pickerFrame 生成一帧整屏输出：标题 + 实例列表（滚动窗口）+ 操作提示。
func pickerFrame(w, h int, peers []Peer, sel int) []byte {
	var b strings.Builder
	// 清屏并把光标移到左上角。
	b.WriteString("\x1b[H\x1b[2J")
	b.WriteString("\x1b[1m")
	b.WriteString(renderer.Truncate("选择 alkaid0 实例（tailnet 主机名 alk- 前缀）", w))
	b.WriteString("\x1b[0m\r\n")

	rows := pickerRows(h)
	top := windowTop(len(peers), sel, rows)
	for i := top; i < len(peers) && i < top+rows; i++ {
		line := renderer.Truncate(peerLine(peers[i]), max(w-2, 1))
		if i == sel {
			b.WriteString("\x1b[7m> ")
			b.WriteString(line)
			b.WriteString("\x1b[0m\r\n")
		} else {
			b.WriteString("  ")
			b.WriteString(line)
			b.WriteString("\r\n")
		}
	}
	b.WriteString("\r\n")
	b.WriteString(renderer.Truncate("↑/↓ 选择   Enter 连接   Esc 取消", w))
	return []byte(b.String())
}

// pickerRows 返回列表可用行数：整屏减去标题、空行与底部提示。
func pickerRows(h int) int {
	rows := h - 3
	if rows < 1 {
		rows = 1
	}
	return rows
}

// windowTop 返回滚动窗口的起始下标：装得下就停在顶部，装不下时让选中项
// 尽量居中，并保证不越界。
func windowTop(count, sel, rows int) int {
	if rows <= 0 || count <= rows {
		return 0
	}
	top := sel - rows/2
	if top < 0 {
		top = 0
	}
	if top > count-rows {
		top = count - rows
	}
	return top
}

// wrapIndex 把下标在 [0,n) 内循环。
func wrapIndex(i, n int) int {
	if n <= 0 {
		return 0
	}
	return ((i % n) + n) % n
}

// peerLine 返回一台实例的展示文本：主机名、MagicDNS 名与首个 tailnet 地址。
func peerLine(p Peer) string {
	parts := []string{p.HostName}
	if p.DNSName != "" && p.DNSName != p.HostName {
		parts = append(parts, p.DNSName)
	}
	if len(p.IPs) > 0 {
		parts = append(parts, p.IPs[0])
	}
	return strings.Join(parts, "  ")
}
