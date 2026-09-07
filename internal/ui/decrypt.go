package ui

import (
	"fmt"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/latex-gg/latex-host-tui/internal/ui/styles"
	zone "github.com/lrstanley/bubblezone"
)

type decryptModel struct {
	session   *Session
	input     textarea.Model
	viewport  viewport.Model
	width     int
	height    int
	err       string
	status    string
	busy      bool
	plaintext string
	showPlain bool
	actions   ActionBar
}

func newDecryptModel(s *Session) decryptModel {
	ta := textarea.New()
	ta.Placeholder = "Paste an armored PGP MESSAGE block…"
	ta.CharLimit = 256 * 1024
	ta.ShowLineNumbers = false
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle()
	ta.BlurredStyle.Base = styles.Muted
	ta.FocusedStyle.Base = styles.Bright
	ta.Focus()

	vp := viewport.New(80, 8)
	vp.Style = lipgloss.NewStyle()

	status := "Paste ciphertext, then decrypt. Nothing is sent to the server."
	if !s.Keys.IsUnlocked() {
		status = "Secret key is locked — unlock from inbox (u) before decrypting."
	}
	return decryptModel{
		session:  s,
		input:    ta,
		viewport: vp,
		status:   status,
		actions: ActionBar{Focus: -1, Items: []ActionItem{
			{ID: "decrypt-run", Label: "decrypt", Hotkey: 'd', Style: styles.Accent},
			{ID: "decrypt-clear", Label: "clear", Hotkey: 'x', Style: styles.Muted},
			{ID: "decrypt-back", Label: "back", Hotkey: 'b', Style: styles.Muted},
		}},
	}
}

func (m *decryptModel) SetSize(w, h int) {
	m.width, m.height = w, h
	m.input.SetWidth(max(30, w-8))
	inputH := max(6, (h-14)/2)
	m.input.SetHeight(inputH)
	m.viewport.Width = max(20, w-4)
	m.viewport.Height = max(4, h-inputH-12)
	if m.plaintext != "" {
		m.viewport.SetContent(m.plaintext)
	}
}

func (m decryptModel) Init() tea.Cmd {
	return textarea.Blink
}

func (m decryptModel) runDecrypt() tea.Cmd {
	cipher := m.input.Value()
	return func() tea.Msg {
		if !m.session.Keys.IsUnlocked() {
			return errMsg{fmt.Errorf("secret key is locked — unlock it first (u from inbox)")}
		}
		plain, err := m.session.Keys.Decrypt(cipher)
		if err != nil {
			return errMsg{err}
		}
		return decryptDoneMsg{plaintext: plain}
	}
}

func (m *decryptModel) setPasteActions() {
	m.actions = ActionBar{Focus: -1, Items: []ActionItem{
		{ID: "decrypt-run", Label: "decrypt", Hotkey: 'd', Style: styles.Accent},
		{ID: "decrypt-clear", Label: "clear", Hotkey: 'x', Style: styles.Muted},
		{ID: "decrypt-back", Label: "back", Hotkey: 'b', Style: styles.Muted},
	}}
}

func (m *decryptModel) setPlainActions() {
	m.actions = ActionBar{Focus: -1, Items: []ActionItem{
		{ID: "decrypt-copy", Label: "copy", Hotkey: 'y', Style: styles.Accent},
		{ID: "decrypt-clear", Label: "clear", Hotkey: 'x', Style: styles.Muted},
		{ID: "decrypt-back", Label: "back", Hotkey: 'b', Style: styles.Muted},
	}}
}

func (m decryptModel) clear() (decryptModel, tea.Cmd) {
	m.input.SetValue("")
	m.plaintext = ""
	m.showPlain = false
	m.err = ""
	m.status = "cleared"
	m.viewport.SetContent("")
	m.input.Focus()
	m.setPasteActions()
	// Re-enable mouse for clickable actions after plaintext selection mode.
	return m, tea.EnableMouseCellMotion
}

func (m decryptModel) Update(msg tea.Msg) (decryptModel, tea.Cmd) {
	switch msg := msg.(type) {
	case decryptDoneMsg:
		m.busy = false
		m.err = ""
		m.plaintext = msg.plaintext
		m.showPlain = true
		m.status = fmt.Sprintf("decrypted %d bytes — y copy · mouse select also works now", len(msg.plaintext))
		m.viewport.SetContent(msg.plaintext)
		m.viewport.GotoTop()
		m.setPlainActions()
		// Mouse tracking blocks terminal text selection; turn it off while viewing plaintext.
		return m, tea.DisableMouse
	case clipboardCopiedMsg:
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.err = ""
		m.status = fmt.Sprintf("copied %d bytes to clipboard", msg.n)
		return m, nil
	case errMsg:
		m.busy = false
		m.err = msg.err.Error()
		return m, nil
	case tea.KeyMsg:
		if handled, id := m.actions.HandleKey(msg); handled {
			switch id {
			case "decrypt-run":
				m.busy = true
				m.err = ""
				m.status = "decrypting…"
				return m, m.runDecrypt()
			case "decrypt-copy":
				return m, copyToClipboardCmd(m.plaintext)
			case "decrypt-clear":
				return m.clear()
			case "decrypt-back":
				return m, tea.Batch(tea.EnableMouseCellMotion, func() tea.Msg { return navigateMsg{screen: ScreenInbox} })
			}
			return m, nil
		}
		switch msg.String() {
		case "esc":
			if m.showPlain {
				m.showPlain = false
				m.status = "back to paste area"
				m.input.Focus()
				m.setPasteActions()
				return m, tea.EnableMouseCellMotion
			}
			return m, tea.Batch(tea.EnableMouseCellMotion, func() tea.Msg { return navigateMsg{screen: ScreenInbox} })
		case "y", "ctrl+y":
			if m.showPlain && m.plaintext != "" {
				return m, copyToClipboardCmd(m.plaintext)
			}
		case "ctrl+d", "ctrl+s":
			if !m.showPlain {
				m.busy = true
				m.err = ""
				m.status = "decrypting…"
				return m, m.runDecrypt()
			}
		case "ctrl+c":
			return m, tea.Batch(tea.EnableMouseCellMotion, tea.Quit)
		case "q":
			if m.showPlain || m.actions.Active() {
				return m, tea.Batch(tea.EnableMouseCellMotion, tea.Quit)
			}
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionRelease && msg.Button == tea.MouseButtonLeft {
			if zone.Get("decrypt-run").InBounds(msg) {
				m.busy = true
				m.err = ""
				m.status = "decrypting…"
				return m, m.runDecrypt()
			}
			if zone.Get("decrypt-copy").InBounds(msg) {
				return m, copyToClipboardCmd(m.plaintext)
			}
			if zone.Get("decrypt-clear").InBounds(msg) {
				return m.clear()
			}
			if zone.Get("decrypt-back").InBounds(msg) {
				return m, tea.Batch(tea.EnableMouseCellMotion, func() tea.Msg { return navigateMsg{screen: ScreenInbox} })
			}
		}
	}

	var cmd tea.Cmd
	if m.showPlain {
		m.viewport, cmd = m.viewport.Update(msg)
	} else {
		m.input, cmd = m.input.Update(msg)
	}
	return m, cmd
}

func (m decryptModel) View() string {
	header := styles.AppTitle.Render("LATEX") + styles.Subtitle.Render("  decrypt")
	hint := styles.Muted.Render("Local-only: paste -----BEGIN PGP MESSAGE----- … then Tab → decrypt (or Ctrl+D).")
	if m.showPlain {
		hint = styles.Muted.Render("Press y to copy plaintext, or select with the mouse (selection mode on).")
	}

	var body string
	if m.showPlain {
		title := styles.Accent.Render("plaintext")
		body = styles.Panel.Width(styles.PanelOuterWidth(m.width)).Render(
			title + "\n\n" + m.viewport.View(),
		)
	} else {
		body = styles.Panel.Width(styles.PanelOuterWidth(m.width)).Render(m.input.View())
	}

	var errBlock string
	if m.err != "" {
		errBlock = styles.ErrorBanner.Width(m.width - 2).Render(m.err)
	}

	var help string
	if m.showPlain {
		help = styles.HelpBar.Render(
			styles.HelpPair("y", "copy") +
				styles.HelpPair("tab", "actions") +
				styles.HelpPair("esc", "back") +
				styles.HelpPair("q", "quit"),
		)
	} else {
		help = styles.HelpBar.Render(
			styles.HelpPair("tab", "actions") +
				styles.HelpPair("^d", "decrypt") +
				styles.HelpPair("esc", "back") +
				styles.HelpPair("^c", "quit"),
		)
	}
	status := styles.Muted.Render(m.status)
	if m.busy {
		status = styles.Amber.Render("decrypting…")
	}

	parts := []string{header, "", hint, "", body}
	if errBlock != "" {
		parts = append(parts, "", errBlock)
	}
	parts = append(parts, "", m.actions.View(), help, status)
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}
