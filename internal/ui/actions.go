package ui

import (
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/latex-gg/latex-host-tui/internal/ui/styles"
	zone "github.com/lrstanley/bubblezone"
)

// ActionItem is a footer/toolbar control with an in-label hotkey highlight.
type ActionItem struct {
	ID     string
	Label  string // e.g. "compose" (rendered as [ compose ])
	Hotkey rune   // letter to emphasize inside Label (case-insensitive match)
	Style  lipgloss.Style
}

// ActionBar tracks keyboard focus across a horizontal action row.
type ActionBar struct {
	Items  []ActionItem
	Focus  int // -1 = not on bar (list has focus)
	active bool
}

func (a *ActionBar) Active() bool { return a != nil && a.active && len(a.Items) > 0 }

func (a *ActionBar) Blur() {
	if a == nil {
		return
	}
	a.active = false
	a.Focus = -1
}

func (a *ActionBar) FocusFirst() {
	if a == nil || len(a.Items) == 0 {
		return
	}
	a.active = true
	a.Focus = 0
}

func (a *ActionBar) FocusLast() {
	if a == nil || len(a.Items) == 0 {
		return
	}
	a.active = true
	a.Focus = len(a.Items) - 1
}

func (a *ActionBar) HandleKey(msg tea.KeyMsg) (handled bool, activateID string) {
	if a == nil || len(a.Items) == 0 {
		return false, ""
	}
	switch msg.String() {
	case "tab":
		if !a.active {
			a.FocusFirst()
			return true, ""
		}
		if a.Focus+1 >= len(a.Items) {
			a.Blur()
			return true, ""
		}
		a.Focus++
		return true, ""
	case "shift+tab":
		if !a.active {
			a.active = true
			a.Focus = len(a.Items) - 1
			return true, ""
		}
		if a.Focus <= 0 {
			a.Blur()
			return true, ""
		}
		a.Focus--
		return true, ""
	}

	if !a.active {
		return false, ""
	}

	switch msg.String() {
	case "left", "h":
		if a.Focus > 0 {
			a.Focus--
		}
		return true, ""
	case "right", "l":
		if a.Focus+1 < len(a.Items) {
			a.Focus++
		}
		return true, ""
	case "enter", " ":
		if a.Focus >= 0 && a.Focus < len(a.Items) {
			return true, a.Items[a.Focus].ID
		}
		return true, ""
	case "esc":
		a.Blur()
		return true, ""
	case "up", "down", "k", "j":
		// Leave the bar; caller can apply list movement.
		a.Blur()
		return false, ""
	}
	return false, ""
}

func (a ActionBar) View() string {
	if len(a.Items) == 0 {
		return ""
	}
	parts := make([]string, 0, len(a.Items)*2)
	for i, item := range a.Items {
		focused := a.active && a.Focus == i
		parts = append(parts, zone.Mark(item.ID, HotkeyBracket(item.Label, item.Hotkey, focused, item.Style)))
		if i+1 < len(a.Items) {
			parts = append(parts, " ")
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

// HotkeyBracket renders "[ label ]" with the hotkey letter emphasized.
func HotkeyBracket(label string, hotkey rune, focused bool, base lipgloss.Style) string {
	bodyStyle := base
	hotStyle := styles.HelpKey
	bracketStyle := base
	if focused {
		bodyStyle = styles.Bright
		hotStyle = styles.Amber
		bracketStyle = styles.Amber
	}

	var body string
	if hotkey == 0 {
		body = bodyStyle.Render(label)
	} else {
		body = highlightHotkey(label, hotkey, bodyStyle, hotStyle)
	}
	prefix := "[ "
	suffix := " ]"
	if focused {
		prefix = "▸ "
		suffix = "  "
	}
	return bracketStyle.Render(prefix) + body + bracketStyle.Render(suffix)
}

func highlightHotkey(label string, hotkey rune, base, hot lipgloss.Style) string {
	want := unicode.ToLower(hotkey)
	idx := -1
	runes := []rune(label)
	for i, r := range runes {
		if unicode.ToLower(r) == want {
			idx = i
			break
		}
	}
	if idx < 0 {
		return base.Render(label)
	}
	var b strings.Builder
	if idx > 0 {
		b.WriteString(base.Render(string(runes[:idx])))
	}
	b.WriteString(hot.Render(string(runes[idx])))
	if idx+1 < len(runes) {
		b.WriteString(base.Render(string(runes[idx+1:])))
	}
	return b.String()
}
