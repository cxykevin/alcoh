//go:build !js && !wasip1 && tslite

package remote

import (
	"strings"

	"github.com/cxykevin/alcoh/internal/input"
	"github.com/cxykevin/alcoh/internal/renderer"
	"github.com/cxykevin/alcoh/internal/term"
)

// PromptSecretTUI 在全屏 TUI 里读取一行敏感输入：不回显，逐字显示为 *。
// Enter 确认、Esc / Ctrl+C 取消（返回 ErrCancelled），Ctrl+U 清空。复用调用方
// 传入的终端，进入 raw 模式渲染对话框，返回前恢复终端，调用方可继续把该终端
// 交给主界面。
func PromptSecretTUI(t term.Terminal, prompt string) (string, error) {
	if err := t.EnterRaw(); err != nil {
		return "", err
	}
	defer func() { _ = t.ExitRaw() }()

	var buf []rune
	for {
		w, _ := t.Size()
		if w <= 0 {
			w = 80
		}
		if err := t.Write(promptFrame(w, i18nTitleSecret, prompt, string(buf))); err != nil {
			return "", err
		}
		ev, ok := <-t.Events()
		if !ok {
			return "", ErrCancelled
		}
		switch ev.Kind {
		case term.EventQuit:
			return "", ErrCancelled
		case term.EventKey:
			k := ev.Key
			switch k.Type {
			case input.KeyEnter:
				return string(buf), nil
			case input.KeyEsc:
				return "", ErrCancelled
			case input.KeyBackspace, input.KeyDelete:
				if len(buf) > 0 {
					buf = buf[:len(buf)-1]
				}
			case input.KeyPaste:
				for _, r := range k.Text {
					if r >= ' ' {
						buf = append(buf, r)
					}
				}
			case input.KeyRune:
				if k.IsCtrl() {
					switch k.Rune {
					case 'c', 'C':
						return "", ErrCancelled
					case 'u', 'U':
						buf = nil
					}
					continue
				}
				if k.Rune >= ' ' {
					buf = append(buf, k.Rune)
				}
			}
		}
	}
}

// PromptConfirmTUI 在全屏 TUI 里做一次 y/n 确认：y 返回 true、n 返回 false；
// Enter 取默认值，Esc / Ctrl+C 取消（返回默认值）。
func PromptConfirmTUI(t term.Terminal, prompt string, def bool) bool {
	if err := t.EnterRaw(); err != nil {
		return def
	}
	defer func() { _ = t.ExitRaw() }()

	for {
		w, _ := t.Size()
		if w <= 0 {
			w = 80
		}
		if err := t.Write(confirmFrame(w, prompt)); err != nil {
			return def
		}
		ev, ok := <-t.Events()
		if !ok {
			return def
		}
		switch ev.Kind {
		case term.EventQuit:
			return def
		case term.EventKey:
			k := ev.Key
			switch k.Type {
			case input.KeyEnter:
				return def
			case input.KeyEsc:
				return def
			case input.KeyRune:
				if k.IsCtrl() {
					return def
				}
				switch k.Rune {
				case 'y', 'Y':
					return true
				case 'n', 'N':
					return false
				}
			}
		}
	}
}

// i18nTitleSecret 是密钥输入对话框的标题。
const i18nTitleSecret = "连接需要访问密钥"

// promptFrame 生成一帧整屏密钥对话框：标题、提示、掩码输入行与操作说明。
func promptFrame(w int, title, prompt, value string) []byte {
	var b strings.Builder
	b.WriteString("\x1b[H\x1b[2J")
	b.WriteString("\x1b[1m")
	b.WriteString(renderer.Truncate(title, w))
	b.WriteString("\x1b[0m\r\n\r\n")
	b.WriteString(renderer.Truncate(prompt, max(w-1, 1)))
	b.WriteString("\r\n")
	b.WriteString("\x1b[1m> \x1b[0m")
	b.WriteString(renderer.Truncate(strings.Repeat("*", len([]rune(value))), max(w-2, 1)))
	b.WriteString("\x1b[7m \x1b[0m")
	b.WriteString("\r\n\r\n")
	b.WriteString(renderer.Truncate("Enter 确认   Esc 取消", w))
	return []byte(b.String())
}

// confirmFrame 生成一帧整屏确认对话框。
func confirmFrame(w int, prompt string) []byte {
	var b strings.Builder
	b.WriteString("\x1b[H\x1b[2J")
	b.WriteString("\x1b[1m")
	b.WriteString(renderer.Truncate("确认", w))
	b.WriteString("\x1b[0m\r\n\r\n")
	b.WriteString(renderer.Truncate(prompt, max(w-1, 1)))
	b.WriteString("\r\n\r\n")
	b.WriteString(renderer.Truncate("y 是    n 否    Enter 默认", w))
	return []byte(b.String())
}
