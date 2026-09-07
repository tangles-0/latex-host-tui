package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/latex-gg/latex-host-tui/internal/api"
	"github.com/latex-gg/latex-host-tui/internal/crypto"
	"github.com/latex-gg/latex-host-tui/internal/ui/styles"
	zone "github.com/lrstanley/bubblezone"
)

type threadModel struct {
	session    *Session
	spinner    spinner.Model
	keys       ListKeys
	cursor     Cursor
	senderHash string
	messages   []api.MessageSummary
	muted      bool
	loading    bool
	err        string
	width      int
	height     int
	actions    ActionBar
}

func newThreadModel(s *Session, senderHash string) threadModel {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = styles.Accent
	return threadModel{
		session:    s,
		spinner:    sp,
		keys:       DefaultListKeys(),
		senderHash: senderHash,
		loading:    true,
		actions: ActionBar{Focus: -1, Items: []ActionItem{
			{ID: "thread-back", Label: "back", Hotkey: 'b', Style: styles.Muted},
			{ID: "thread-reply", Label: "reply", Hotkey: 'r', Style: styles.Muted},
			{ID: "thread-refresh", Label: "refresh", Hotkey: 'R', Style: styles.Muted},
		}},
	}
}

func (m *threadModel) SetSize(w, h int) { m.width, m.height = w, h }

func (m threadModel) listHeight() int {
	h := m.height - 10
	if h < 3 {
		h = 3
	}
	return h
}

func (m threadModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.fetch())
}

func (m threadModel) fetch() tea.Cmd {
	hash := m.senderHash
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		resp, err := m.session.Client.ListThreadMessages(ctx, hash)
		if err != nil {
			return errMsg{err}
		}
		return threadLoadedMsg{senderHash: hash, resp: resp}
	}
}

func (m threadModel) Update(msg tea.Msg) (threadModel, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case threadLoadedMsg:
		m.loading = false
		m.err = ""
		m.messages = msg.resp.Messages
		m.muted = msg.resp.IsMuted
		// newest at bottom feel — keep API order, jump to last unread or end
		idx := len(m.messages) - 1
		for i, msg := range m.messages {
			if msg.ReadAt == nil {
				idx = i
				break
			}
		}
		if idx < 0 {
			idx = 0
		}
		m.cursor.Jump(idx, len(m.messages), m.listHeight())
		return m, nil
	case errMsg:
		m.loading = false
		m.err = msg.err.Error()
		return m, nil
	case tea.KeyMsg:
		if handled, id := m.actions.HandleKey(msg); handled {
			if id == "thread-refresh" {
				m.loading = true
			}
			return m, m.activateAction(id)
		}
		switch msg.String() {
		case "r":
			return m, openReplyCmd(m.senderHash)
		case "b":
			return m, func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
		case "m":
			muted := !m.muted
			hash := m.senderHash
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				_, err := m.session.Client.Mute(ctx, hash, muted)
				if err != nil {
					return errMsg{err}
				}
				return muteDoneMsg{senderHash: hash, muted: muted}
			}
		case "R", "ctrl+r":
			m.loading = true
			return m, m.fetch()
		case "q":
			return m, func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
		case "ctrl+c":
			return m, tea.Quit
		}
		handled, activate, back := m.cursor.HandleKey(msg, m.keys, len(m.messages), m.listHeight())
		if back {
			return m, func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
		}
		if handled && activate && len(m.messages) > 0 {
			return m, openMessageCmd(m.messages[m.cursor.Index].ID, m.senderHash)
		}
		return m, nil
	case muteDoneMsg:
		m.muted = msg.muted
		return m, nil
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionRelease && msg.Button == tea.MouseButtonLeft {
			for i := range m.messages {
				if zone.Get(fmt.Sprintf("msg-%d", i)).InBounds(msg) {
					m.cursor.Jump(i, len(m.messages), m.listHeight())
					return m, openMessageCmd(m.messages[i].ID, m.senderHash)
				}
			}
			if zone.Get("thread-back").InBounds(msg) {
				return m, func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
			}
			if zone.Get("thread-reply").InBounds(msg) {
				return m, openReplyCmd(m.senderHash)
			}
			if zone.Get("thread-refresh").InBounds(msg) {
				m.loading = true
				return m, m.fetch()
			}
		}
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonWheelUp {
			m.cursor.Move(-1, len(m.messages), m.listHeight())
		}
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonWheelDown {
			m.cursor.Move(1, len(m.messages), m.listHeight())
		}
	}
	return m, nil
}

type openMessageMsg struct {
	id         string
	senderHash string
}

func openMessageCmd(id, senderHash string) tea.Cmd {
	return func() tea.Msg { return openMessageMsg{id: id, senderHash: senderHash} }
}

type openReplyMsg struct{ senderHash string }

func openReplyCmd(hash string) tea.Cmd {
	return func() tea.Msg { return openReplyMsg{senderHash: hash} }
}

func (m threadModel) View() string {
	title := styles.AppTitle.Render("LATEX") + styles.Subtitle.Render("  thread")
	hash := styles.Accent.Render(crypto.ShortHash(m.senderHash))
	muted := ""
	if m.muted {
		muted = styles.Muted.Render("  muted")
	}
	header := title + "  " + hash + muted

	panelW := styles.PanelOuterWidth(m.width)
	rowW := styles.PanelContentWidth(m.width)
	contentW := styles.ListRowContentWidth(m.width)

	var body string
	if m.loading {
		body = styles.Panel.Width(panelW).Render(m.spinner.View() + " loading…")
	} else if len(m.messages) == 0 {
		body = styles.Panel.Width(panelW).Render(styles.Muted.Render("No messages in this thread."))
	} else {
		h := m.listHeight()
		start := m.cursor.Offset
		end := min(start+h, len(m.messages))
		rows := make([]string, 0, end-start)
		for i := start; i < end; i++ {
			msg := m.messages[i]
			unread := styles.Muted.Render("read")
			if msg.ReadAt == nil {
				unread = styles.Unread.Render("unread")
			}
			prefix := "  "
			style := styles.NormalRow
			if i == m.cursor.Index {
				prefix = "▸ "
				style = styles.SelectedRow
			}
			text := fmt.Sprintf("%s  %s  %d B",
				msg.CreatedAt.Local().Format("Jan 2 15:04"),
				unread,
				msg.Size,
			)
			line := prefix + text
			if pad := contentW - lipgloss.Width(line); pad > 0 {
				line += strings.Repeat(" ", pad)
			}
			rows = append(rows, zone.Mark(fmt.Sprintf("msg-%d", i), style.Width(rowW).MaxWidth(rowW).Render(line)))
		}
		body = styles.Panel.Width(panelW).Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
	}

	var errBlock string
	if m.err != "" {
		errBlock = styles.ErrorBanner.Render(m.err)
	}

	help := styles.HelpBar.Render(
		styles.HelpPair("j/k", "move") +
			styles.HelpPair("tab", "actions") +
			styles.HelpPair("⏎", "decrypt") +
			styles.HelpPair("b/esc", "back") +
			styles.HelpPair("r", "reply") +
			styles.HelpPair("R", "refresh") +
			styles.HelpPair("m", "mute"),
	)

	return lipgloss.JoinVertical(lipgloss.Left,
		header, "", body, errBlock, "", m.actions.View(), help,
	)
}

func (m threadModel) activateAction(id string) tea.Cmd {
	switch id {
	case "thread-back":
		return func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
	case "thread-reply":
		return openReplyCmd(m.senderHash)
	case "thread-refresh":
		return m.fetch()
	default:
		return nil
	}
}
