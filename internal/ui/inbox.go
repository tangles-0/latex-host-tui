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

type inboxModel struct {
	session  *Session
	spinner  spinner.Model
	keys     ListKeys
	cursor   Cursor
	threads  []api.ThreadSummary
	claimed  bool
	loading  bool
	err      string
	status   string
	width    int
	height   int
	showHelp bool
	fpShort  string
	actions  ActionBar
}

func newInboxModel(s *Session) inboxModel {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = styles.Accent
	return inboxModel{
		session: s,
		spinner: sp,
		keys:    DefaultListKeys(),
		loading: true,
		actions: ActionBar{Focus: -1, Items: []ActionItem{
			{ID: "inbox-compose", Label: "compose", Hotkey: 'c', Style: styles.Muted},
			{ID: "inbox-decrypt", Label: "decrypt", Hotkey: 'd', Style: styles.Muted},
			{ID: "inbox-refresh", Label: "refresh", Hotkey: 'r', Style: styles.Muted},
			{ID: "inbox-settings", Label: "settings", Hotkey: 's', Style: styles.Muted},
		}},
	}
}

func (m *inboxModel) SetSize(w, h int) {
	m.width, m.height = w, h
}

func (m inboxModel) listHeight() int {
	// header + status + help ≈ 8 rows
	h := m.height - 10
	if h < 3 {
		h = 3
	}
	return h
}

func (m inboxModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.fetch(), m.fetchAccount())
}

func (m inboxModel) fetch() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		resp, err := m.session.Client.ListThreads(ctx)
		if err != nil {
			return errMsg{err}
		}
		return threadsLoadedMsg{resp: resp}
	}
}

func (m inboxModel) fetchAccount() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resp, err := m.session.Client.AccountPgpKey(ctx)
		if err != nil {
			return statusMsg("") // non-fatal
		}
		if resp.Key != nil {
			return accountLoadedMsg{key: resp.Key}
		}
		return accountLoadedMsg{key: nil}
	}
}

func (m inboxModel) muteSelected() tea.Cmd {
	if m.cursor.Index < 0 || m.cursor.Index >= len(m.threads) {
		return nil
	}
	t := m.threads[m.cursor.Index]
	muted := !t.IsMuted
	hash := t.SenderHash
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := m.session.Client.Mute(ctx, hash, muted)
		if err != nil {
			return errMsg{err}
		}
		return muteDoneMsg{senderHash: hash, muted: muted}
	}
}

func (m inboxModel) Update(msg tea.Msg) (inboxModel, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case threadsLoadedMsg:
		m.loading = false
		m.err = ""
		m.claimed = msg.resp.HasClaimedKey
		m.threads = msg.resp.Threads
		m.status = fmt.Sprintf("%d threads", len(m.threads))
		m.cursor.Jump(m.cursor.Index, len(m.threads), m.listHeight())
		return m, nil
	case accountLoadedMsg:
		m.session.Account = msg.key
		if msg.key != nil {
			m.fpShort = crypto.ShortFingerprint(msg.key.Fingerprint)
		}
		return m, nil
	case muteDoneMsg:
		for i := range m.threads {
			if m.threads[i].SenderHash == msg.senderHash {
				m.threads[i].IsMuted = msg.muted
				break
			}
		}
		if msg.muted {
			m.status = "muted thread"
		} else {
			m.status = "unmuted thread"
		}
		return m, nil
	case errMsg:
		m.loading = false
		m.err = msg.err.Error()
		return m, nil
	case tea.KeyMsg:
		if msg.String() == "?" {
			m.showHelp = !m.showHelp
			return m, nil
		}
		if handled, id := m.actions.HandleKey(msg); handled {
			if id == "inbox-refresh" {
				m.loading = true
				m.err = ""
			}
			return m, m.activateAction(id)
		}
		if msg.String() == "c" {
			return m, func() tea.Msg { return navigateMsg{screen: ScreenCompose} }
		}
		if msg.String() == "d" {
			return m, func() tea.Msg { return navigateMsg{screen: ScreenDecrypt} }
		}
		if msg.String() == "s" {
			return m, func() tea.Msg { return navigateMsg{screen: ScreenSettings} }
		}
		if msg.String() == "u" {
			return m, func() tea.Msg { return navigateMsg{screen: ScreenUnlock} }
		}
		if msg.String() == "m" {
			return m, m.muteSelected()
		}
		if msg.String() == "R" || msg.String() == "ctrl+r" || msg.String() == "r" {
			// lowercase r also refreshes when not in a reply context (inbox)
			m.loading = true
			m.err = ""
			return m, m.fetch()
		}
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		handled, activate, _ := m.cursor.HandleKey(msg, m.keys, len(m.threads), m.listHeight())
		if handled && activate && len(m.threads) > 0 {
			return m, openThreadCmd(m.threads[m.cursor.Index].SenderHash)
		}
		return m, nil
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionRelease && msg.Button == tea.MouseButtonLeft {
			for i := range m.threads {
				id := fmt.Sprintf("thread-%d", i)
				if zone.Get(id).InBounds(msg) {
					m.cursor.Jump(i, len(m.threads), m.listHeight())
					return m, openThreadCmd(m.threads[i].SenderHash)
				}
			}
			if zone.Get("inbox-compose").InBounds(msg) {
				return m, func() tea.Msg { return navigateMsg{screen: ScreenCompose} }
			}
			if zone.Get("inbox-decrypt").InBounds(msg) {
				return m, func() tea.Msg { return navigateMsg{screen: ScreenDecrypt} }
			}
			if zone.Get("inbox-settings").InBounds(msg) {
				return m, func() tea.Msg { return navigateMsg{screen: ScreenSettings} }
			}
			if zone.Get("inbox-refresh").InBounds(msg) {
				m.loading = true
				return m, m.fetch()
			}
		}
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonWheelUp {
			m.cursor.Move(-1, len(m.threads), m.listHeight())
			return m, nil
		}
		if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonWheelDown {
			m.cursor.Move(1, len(m.threads), m.listHeight())
			return m, nil
		}
	}
	return m, nil
}

type openThreadMsg struct{ senderHash string }

func openThreadCmd(hash string) tea.Cmd {
	return func() tea.Msg { return openThreadMsg{senderHash: hash} }
}

func (m inboxModel) View() string {
	header := m.renderHeader()
	body := m.renderList()
	footer := m.renderFooter()

	var errBlock string
	if m.err != "" {
		errBlock = styles.ErrorBanner.Width(m.width - 2).Render(m.err)
	}

	parts := []string{header, "", body}
	if errBlock != "" {
		parts = append(parts, "", errBlock)
	}
	parts = append(parts, "", footer)
	if m.showHelp {
		parts = append(parts, "", m.helpView())
	}
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m inboxModel) renderHeader() string {
	left := styles.AppTitle.Render("LATEX") + styles.Subtitle.Render("  inbox")
	rightBits := []string{}
	if m.fpShort != "" {
		rightBits = append(rightBits, styles.StatusKey.Render("fp")+" "+styles.StatusVal.Render(m.fpShort))
	}
	if m.session.Keys.IsUnlocked() {
		if m.session.Keys.UsesAgent() {
			rightBits = append(rightBits, styles.Accent.Render("gpg●"))
		} else {
			rightBits = append(rightBits, styles.Accent.Render("key●"))
		}
	} else {
		rightBits = append(rightBits, styles.Danger.Render("key○"))
	}
	if m.loading {
		rightBits = append(rightBits, m.spinner.View())
	}
	right := lipgloss.JoinHorizontal(lipgloss.Top, joinStatus(rightBits)...)
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 2
	if gap < 1 {
		gap = 1
	}
	return left + lipgloss.NewStyle().Width(gap).Render(" ") + right
}

func joinStatus(parts []string) []string {
	out := make([]string, 0, len(parts)*2)
	for i, p := range parts {
		if i > 0 {
			out = append(out, styles.StatusVal.Render(" · "))
		}
		out = append(out, p)
	}
	return out
}

func (m inboxModel) renderList() string {
	w := m.width
	h := m.listHeight()
	panelW := styles.PanelOuterWidth(w)
	rowW := styles.PanelContentWidth(w)
	contentW := styles.ListRowContentWidth(w)

	if m.loading && len(m.threads) == 0 {
		return styles.Panel.Width(panelW).Height(h).Render(m.spinner.View() + " loading threads…")
	}
	if !m.claimed {
		return styles.Panel.Width(panelW).Height(h).Render(
			styles.Amber.Render("No claimed PGP key on this account.") + "\n" +
				styles.Muted.Render("Claim a key on the website Account page before reading messages."),
		)
	}
	if len(m.threads) == 0 {
		return styles.Panel.Width(panelW).Height(h).Render(
			styles.Muted.Render("Inbox empty. Compose with ") + styles.HelpKey.Render("c") + styles.Muted.Render("."),
		)
	}

	start := m.cursor.Offset
	end := start + h
	if end > len(m.threads) {
		end = len(m.threads)
	}

	rows := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		t := m.threads[i]
		hash := crypto.ShortHash(t.SenderHash)
		when := relativeTime(t.LastMessageAt)
		left := fmt.Sprintf("Sender  %s", hash)
		if t.UnreadCount > 0 {
			left += fmt.Sprintf("  ●%d", t.UnreadCount)
		}
		if t.IsMuted {
			left += "  muted"
		}
		right := fmt.Sprintf("%s  ·  %d msgs", when, t.MessageCount)
		prefix := "  "
		style := styles.NormalRow
		if i == m.cursor.Index {
			prefix = "▸ "
			style = styles.SelectedRow
			if t.UnreadCount > 0 {
				style = style.Foreground(styles.ColorUnread)
			}
		} else if t.UnreadCount > 0 {
			style = style.Foreground(styles.ColorUnread)
		}
		avail := contentW - lipgloss.Width(prefix)
		gap := avail - lipgloss.Width(left) - lipgloss.Width(right)
		if gap < 1 {
			gap = 1
			// Keep right visible; truncate left if needed.
			maxLeft := avail - lipgloss.Width(right) - 1
			if maxLeft < 4 {
				maxLeft = 4
			}
			left = styles.Truncate(left, maxLeft)
			gap = avail - lipgloss.Width(left) - lipgloss.Width(right)
			if gap < 1 {
				gap = 1
			}
		}
		line := prefix + left + strings.Repeat(" ", gap) + right
		rows = append(rows, zone.Mark(fmt.Sprintf("thread-%d", i), style.Width(rowW).MaxWidth(rowW).Render(line)))
	}
	list := lipgloss.JoinVertical(lipgloss.Left, rows...)
	return styles.Panel.Width(panelW).Render(list)
}

func (m inboxModel) activateAction(id string) tea.Cmd {
	switch id {
	case "inbox-compose":
		return func() tea.Msg { return navigateMsg{screen: ScreenCompose} }
	case "inbox-decrypt":
		return func() tea.Msg { return navigateMsg{screen: ScreenDecrypt} }
	case "inbox-refresh":
		return m.fetch()
	case "inbox-settings":
		return func() tea.Msg { return navigateMsg{screen: ScreenSettings} }
	default:
		return nil
	}
}

func (m inboxModel) renderFooter() string {
	help := styles.HelpBar.Render(
		styles.HelpPair("j/k", "move") +
			styles.HelpPair("tab", "actions") +
			styles.HelpPair("⏎", "open") +
			styles.HelpPair("c", "compose") +
			styles.HelpPair("d", "decrypt") +
			styles.HelpPair("r", "refresh") +
			styles.HelpPair("m", "mute") +
			styles.HelpPair("s", "settings") +
			styles.HelpPair("q", "quit") +
			styles.HelpPair("?", "help"),
	)
	status := styles.Muted.Render(m.status)
	return lipgloss.JoinVertical(lipgloss.Left, m.actions.View(), help, status)
}

func (m inboxModel) helpView() string {
	return styles.Panel.Width(m.width - 2).Render(
		styles.Bright.Render("Navigation") + "\n" +
			styles.Muted.Render("  arrows / hjkl · g/G top/bottom · ^u/^d page · tab actions · ←/→ when focused · mouse") + "\n" +
			styles.Bright.Render("Actions") + "\n" +
			styles.Muted.Render("  c compose · d decrypt paste · r refresh · m mute · s settings · u unlock key · q quit"),
	)
}

func relativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return t.Local().Format("Jan 2")
	}
}
