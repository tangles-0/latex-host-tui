package ui

import (
	"fmt"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
)

type clipboardCopiedMsg struct {
	n   int
	err error
}

func copyToClipboardCmd(text string) tea.Cmd {
	return func() tea.Msg {
		if text == "" {
			return clipboardCopiedMsg{err: fmt.Errorf("nothing to copy")}
		}
		if err := clipboard.WriteAll(text); err != nil {
			return clipboardCopiedMsg{err: fmt.Errorf("clipboard: %w", err)}
		}
		return clipboardCopiedMsg{n: len(text)}
	}
}
