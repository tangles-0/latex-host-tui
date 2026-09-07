package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/latex-gg/latex-host-tui/internal/ui/styles"
	zone "github.com/lrstanley/bubblezone"
)

type messageModel struct {
	session    *Session
	spinner    spinner.Model
	viewport   viewport.Model
	keys       ListKeys
	id         string
	senderHash string
	plaintext  string
	loading    bool
	err        string
	width      int
	height     int
	ready      bool
	actions    ActionBar
}

func newMessageModel(s *Session, id, senderHash string) messageModel {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = styles.Accent
	vp := viewport.New(80, 20)
	vp.Style = lipgloss.NewStyle()
	return messageModel{
		session:    s,
		spinner:    sp,
		viewport:   vp,
		keys:       DefaultListKeys(),
		id:         id,
		senderHash: senderHash,
		actions: ActionBar{Focus: -1, Items: []ActionItem{
			{ID: "msg-copy", Label: "copy", Hotkey: 'y', Style: styles.Muted},
			{ID: "msg-back", Label: "back", Hotkey: 'b', Style: styles.Muted},
			{ID: "msg-reply", Label: "reply", Hotkey: 'r', Style: styles.Muted},
		}},
		loading: true,
	}
}

func (m *messageModel) SetSize(w, h int) {
	m.width, m.height = w, h
	m.viewport.Width = max(20, w-4)
	m.viewport.Height = max(5, h-9)
	if m.plaintext != "" {
		m.viewport.SetContent(m.renderMarkdown(m.plaintext))
	}
}

func (m messageModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.load())
}

func (m messageModel) load() tea.Cmd {
	id := m.id
	return func() tea.Msg {
		if !m.session.Keys.IsUnlocked() {
			return errMsg{fmt.Errorf("secret key is locked — press u to unlock")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		detail, err := m.session.Client.GetMessage(ctx, id)
		if err != nil {
			return errMsg{err}
		}
		plain, err := m.session.Keys.Decrypt(detail.Ciphertext)
		if err != nil {
			return errMsg{err}
		}
		return messageLoadedMsg{detail: detail, plaintext: plain}
	}
}

func (m messageModel) renderMarkdown(src string) string {
	width := max(40, m.viewport.Width-2)
	r, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return src
	}
	out, err := r.Render(src)
	if err != nil {
		return src
	}
	return strings.TrimRight(out, "\n")
}

func (m messageModel) Update(msg tea.Msg) (messageModel, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case messageLoadedMsg:
		m.loading = false
		m.err = ""
		m.plaintext = msg.plaintext
		m.ready = true
		m.viewport.SetContent(m.renderMarkdown(m.plaintext))
		// Mouse tracking blocks terminal text selection while reading.
		return m, tea.DisableMouse
	case clipboardCopiedMsg:
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.err = ""
		return m, nil
	case errMsg:
		m.loading = false
		m.err = msg.err.Error()
		return m, nil
	case tea.KeyMsg:
		if handled, id := m.actions.HandleKey(msg); handled {
			switch id {
			case "msg-copy":
				return m, copyToClipboardCmd(m.plaintext)
			case "msg-back":
				return m, tea.Batch(tea.EnableMouseCellMotion, openThreadCmd(m.senderHash))
			case "msg-reply":
				return m, tea.Batch(tea.EnableMouseCellMotion, openReplyCmd(m.senderHash))
			default:
				return m, nil
			}
		}
		switch msg.String() {
		case "y", "ctrl+y":
			if m.plaintext != "" {
				return m, copyToClipboardCmd(m.plaintext)
			}
		case "r":
			return m, tea.Batch(tea.EnableMouseCellMotion, openReplyCmd(m.senderHash))
		case "b":
			return m, tea.Batch(tea.EnableMouseCellMotion, openThreadCmd(m.senderHash))
		case "u":
			return m, tea.Batch(tea.EnableMouseCellMotion, func() tea.Msg { return navigateMsg{screen: ScreenUnlock} })
		case "q", "esc", "h", "left", "backspace":
			return m, tea.Batch(tea.EnableMouseCellMotion, openThreadCmd(m.senderHash))
		case "ctrl+c":
			return m, tea.Batch(tea.EnableMouseCellMotion, tea.Quit)
		case "g", "home":
			m.viewport.GotoTop()
			return m, nil
		case "G", "end":
			m.viewport.GotoBottom()
			return m, nil
		case "ctrl+u", "pgup":
			m.viewport.HalfViewUp()
			return m, nil
		case "ctrl+d", "pgdown":
			m.viewport.HalfViewDown()
			return m, nil
		case "j", "down":
			m.viewport.LineDown(1)
			return m, nil
		case "k", "up":
			m.viewport.LineUp(1)
			return m, nil
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionRelease && msg.Button == tea.MouseButtonLeft {
			if zone.Get("msg-copy").InBounds(msg) {
				return m, copyToClipboardCmd(m.plaintext)
			}
			if zone.Get("msg-back").InBounds(msg) {
				return m, tea.Batch(tea.EnableMouseCellMotion, openThreadCmd(m.senderHash))
			}
			if zone.Get("msg-reply").InBounds(msg) {
				return m, tea.Batch(tea.EnableMouseCellMotion, openReplyCmd(m.senderHash))
			}
		}
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd
	}

	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

func (m messageModel) View() string {
	header := styles.AppTitle.Render("LATEX") + styles.Subtitle.Render("  message")
	if m.loading {
		return lipgloss.JoinVertical(lipgloss.Left,
			header, "",
			styles.Panel.Width(m.width-2).Render(m.spinner.View()+" fetching & decrypting…"),
		)
	}

	var body string
	if m.err != "" {
		body = styles.ErrorBanner.Width(m.width - 2).Render(m.err)
		if strings.Contains(m.err, "locked") {
			body += "\n" + styles.Muted.Render("Press u to unlock your secret key, then reopen the message.")
		}
	} else {
		body = styles.Panel.Width(m.width - 2).Render(m.viewport.View())
	}

	help := styles.HelpBar.Render(
		styles.HelpPair("j/k", "scroll") +
			styles.HelpPair("y", "copy") +
			styles.HelpPair("tab", "actions") +
			styles.HelpPair("b/esc", "back") +
			styles.HelpPair("r", "reply") +
			styles.HelpPair("u", "unlock"),
	)

	return lipgloss.JoinVertical(lipgloss.Left, header, "", body, "", m.actions.View(), help)
}
