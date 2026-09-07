package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/key"
)

// ListKeys covers arrows, vim, and paging for selectable lists.
type ListKeys struct {
	Up       key.Binding
	Down     key.Binding
	Left     key.Binding
	Right    key.Binding
	Top      key.Binding
	Bottom   key.Binding
	PageUp   key.Binding
	PageDown key.Binding
	Enter    key.Binding
	Back     key.Binding
	Quit     key.Binding
	Refresh  key.Binding
	Help     key.Binding
}

func DefaultListKeys() ListKeys {
	return ListKeys{
		Up: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		Left: key.NewBinding(
			key.WithKeys("left", "h", "esc", "backspace"),
			key.WithHelp("←/h", "back"),
		),
		Right: key.NewBinding(
			key.WithKeys("right", "l"),
			key.WithHelp("→/l", "open"),
		),
		Top: key.NewBinding(
			key.WithKeys("g", "home"),
			key.WithHelp("g", "top"),
		),
		Bottom: key.NewBinding(
			key.WithKeys("G", "end"),
			key.WithHelp("G", "bottom"),
		),
		PageUp: key.NewBinding(
			key.WithKeys("ctrl+u", "pgup"),
			key.WithHelp("^u", "page up"),
		),
		PageDown: key.NewBinding(
			key.WithKeys("ctrl+d", "pgdown"),
			key.WithHelp("^d", "page down"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("⏎", "open"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "back"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c", "q"),
			key.WithHelp("q", "quit"),
		),
		Refresh: key.NewBinding(
			key.WithKeys("R", "ctrl+r"),
			key.WithHelp("R", "refresh"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
	}
}

type Cursor struct {
	Index  int
	Offset int // scroll offset
}

func (c *Cursor) Move(delta, count, viewH int) {
	if count <= 0 {
		c.Index = 0
		c.Offset = 0
		return
	}
	c.Index += delta
	if c.Index < 0 {
		c.Index = 0
	}
	if c.Index >= count {
		c.Index = count - 1
	}
	c.ensureVisible(count, viewH)
}

func (c *Cursor) Jump(index, count, viewH int) {
	if count <= 0 {
		c.Index = 0
		c.Offset = 0
		return
	}
	if index < 0 {
		index = 0
	}
	if index >= count {
		index = count - 1
	}
	c.Index = index
	c.ensureVisible(count, viewH)
}

func (c *Cursor) ensureVisible(count, viewH int) {
	if viewH <= 0 {
		viewH = 1
	}
	if c.Index < c.Offset {
		c.Offset = c.Index
	}
	if c.Index >= c.Offset+viewH {
		c.Offset = c.Index - viewH + 1
	}
	maxOff := count - viewH
	if maxOff < 0 {
		maxOff = 0
	}
	if c.Offset > maxOff {
		c.Offset = maxOff
	}
	if c.Offset < 0 {
		c.Offset = 0
	}
}

func (c *Cursor) HandleKey(msg tea.KeyMsg, keys ListKeys, count, viewH int) (handled bool, activate bool, back bool) {
	switch {
	case key.Matches(msg, keys.Up):
		c.Move(-1, count, viewH)
		return true, false, false
	case key.Matches(msg, keys.Down):
		c.Move(1, count, viewH)
		return true, false, false
	case key.Matches(msg, keys.Top):
		c.Jump(0, count, viewH)
		return true, false, false
	case key.Matches(msg, keys.Bottom):
		c.Jump(count-1, count, viewH)
		return true, false, false
	case key.Matches(msg, keys.PageUp):
		c.Move(-viewH, count, viewH)
		return true, false, false
	case key.Matches(msg, keys.PageDown):
		c.Move(viewH, count, viewH)
		return true, false, false
	case key.Matches(msg, keys.Enter), key.Matches(msg, keys.Right):
		return true, true, false
	case key.Matches(msg, keys.Left), key.Matches(msg, keys.Back):
		return true, false, true
	}
	return false, false, false
}
