package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/latex-gg/latex-host-tui/internal/crypto"
	"github.com/latex-gg/latex-host-tui/internal/ui/styles"
	zone "github.com/lrstanley/bubblezone"
)

type composeModel struct {
	session     *Session
	keyInput    textarea.Model
	body        textarea.Model
	focus       int // 0 = public key, 1 = body
	width       int
	height      int
	err         string
	status      string
	busy        bool
	replyMode   bool
	senderHash  string
	fingerprint string
	pubKeyArmor string
	readyToSend bool
	actions     ActionBar
}

func newComposeModel(s *Session, replyHash string) composeModel {
	keyTA := textarea.New()
	keyTA.Placeholder = "Paste -----BEGIN PGP PUBLIC KEY BLOCK----- …"
	keyTA.CharLimit = crypto.MaxPublicKeyBytes
	keyTA.SetWidth(60)
	keyTA.SetHeight(6)
	keyTA.ShowLineNumbers = false
	keyTA.FocusedStyle.CursorLine = lipgloss.NewStyle()
	keyTA.BlurredStyle.Base = styles.Muted
	keyTA.FocusedStyle.Base = styles.Bright

	ta := textarea.New()
	ta.Placeholder = "Write markdown… plaintext never leaves this machine unencrypted."
	ta.CharLimit = crypto.MaxPlaintextBytes
	ta.SetWidth(60)
	ta.SetHeight(10)
	ta.ShowLineNumbers = false
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle()
	ta.BlurredStyle.Base = styles.Muted
	ta.FocusedStyle.Base = styles.Bright

	m := composeModel{
		session:    s,
		keyInput:   keyTA,
		body:       ta,
		replyMode:  replyHash != "",
		senderHash: replyHash,
		actions: ActionBar{Focus: -1, Items: []ActionItem{
			{ID: "compose-send", Label: "send", Hotkey: 0, Style: styles.Muted},
			{ID: "compose-cancel", Label: "cancel", Hotkey: 0, Style: styles.Muted},
		}},
	}
	if replyHash != "" {
		m.focus = 1
		m.body.Focus()
		m.status = "loading reply key…"
	} else {
		m.keyInput.Focus()
	}
	return m
}

func (m *composeModel) SetSize(w, h int) {
	m.width, m.height = w, h
	innerW := max(30, w-8)
	keyH := 6
	if h < 24 {
		keyH = 4
	}
	m.keyInput.SetWidth(innerW)
	m.keyInput.SetHeight(keyH)
	m.body.SetWidth(innerW)
	overhead := 18
	if m.replyMode {
		overhead = 14
	} else {
		overhead += keyH
	}
	m.body.SetHeight(max(4, h-overhead))
}

func (m composeModel) Init() tea.Cmd {
	if m.replyMode {
		return m.loadReplyKey()
	}
	return textarea.Blink
}

func (m composeModel) loadReplyKey() tea.Cmd {
	hash := m.senderHash
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		key, err := m.session.Client.ReplyKey(ctx, hash)
		if err != nil {
			return errMsg{err}
		}
		return replyKeyLoadedMsg{key: key}
	}
}

func (m *composeModel) applyPastedKey() error {
	fp, armor, err := crypto.ParseArmoredPublicKey(m.keyInput.Value())
	if err != nil {
		m.readyToSend = false
		m.fingerprint = ""
		m.pubKeyArmor = ""
		return err
	}
	m.fingerprint = fp
	m.pubKeyArmor = armor
	m.readyToSend = true
	m.status = "public key loaded · " + crypto.ShortFingerprint(fp)
	m.err = ""
	return nil
}

func (m *composeModel) syncPastedKey() {
	if m.replyMode {
		return
	}
	raw := m.keyInput.Value()
	if !strings.Contains(raw, "BEGIN PGP PUBLIC KEY") || !strings.Contains(raw, "END PGP PUBLIC KEY") {
		if m.readyToSend {
			m.readyToSend = false
			m.fingerprint = ""
			m.pubKeyArmor = ""
			m.status = ""
		}
		return
	}
	_ = m.applyPastedKey()
}

func (m composeModel) send() tea.Cmd {
	plain := m.body.Value()
	fp := m.fingerprint
	pub := m.pubKeyArmor
	return func() tea.Msg {
		if strings.TrimSpace(plain) == "" {
			return errMsg{fmt.Errorf("message body is empty")}
		}
		if pub == "" || fp == "" {
			return errMsg{fmt.Errorf("recipient public key not loaded")}
		}
		ct, err := crypto.EncryptToArmored(pub, plain)
		if err != nil {
			return errMsg{err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		id, err := m.session.Client.SendMessage(ctx, fp, ct)
		if err != nil {
			return errMsg{err}
		}
		return sendDoneMsg{id: id}
	}
}

func (m composeModel) trySend() (composeModel, tea.Cmd) {
	if m.busy {
		return m, nil
	}
	if m.replyMode && !m.readyToSend {
		m.err = "reply key not loaded yet"
		return m, nil
	}
	if !m.replyMode {
		if err := m.applyPastedKey(); err != nil {
			m.err = err.Error()
			return m, nil
		}
	}
	m.busy = true
	m.err = ""
	m.status = "encrypting & sending…"
	return m, m.send()
}

func (m composeModel) Update(msg tea.Msg) (composeModel, tea.Cmd) {
	switch msg := msg.(type) {
	case replyKeyLoadedMsg:
		m.fingerprint = msg.key.Fingerprint
		m.pubKeyArmor = msg.key.PublicKeyArmored
		m.readyToSend = true
		m.status = "reply key ready · " + crypto.ShortFingerprint(msg.key.Fingerprint)
		m.err = ""
		return m, nil
	case sendDoneMsg:
		m.busy = false
		m.status = "sent · " + msg.id
		if m.replyMode {
			return m, openThreadCmd(m.senderHash)
		}
		return m, func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
	case errMsg:
		m.busy = false
		m.err = msg.err.Error()
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "ctrl+s":
			return m.trySend()
		case "tab", "shift+tab":
			return m.cycleFocus(msg.String() == "shift+tab")
		}
		wasActions := m.actions.Active()
		if handled, id := m.actions.HandleKey(msg); handled {
			next, cmd := m.runComposeAction(id)
			if !next.actions.Active() {
				next.focusText()
			}
			return next, cmd
		}
		if wasActions && !m.actions.Active() {
			m.focusText()
			return m, nil
		}
		if m.actions.Active() {
			return m, nil
		}
		if msg.String() == "esc" {
			return m.cancel()
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionRelease && msg.Button == tea.MouseButtonLeft {
			if zone.Get("compose-send").InBounds(msg) {
				return m.trySend()
			}
			if zone.Get("compose-cancel").InBounds(msg) {
				return m.cancel()
			}
		}
	}

	if m.actions.Active() {
		return m, nil
	}
	var cmds []tea.Cmd
	if m.focus == 0 && !m.replyMode {
		var cmd tea.Cmd
		m.keyInput, cmd = m.keyInput.Update(msg)
		m.syncPastedKey()
		cmds = append(cmds, cmd)
	} else {
		var cmd tea.Cmd
		m.body, cmd = m.body.Update(msg)
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

func (m composeModel) cycleFocus(back bool) (composeModel, tea.Cmd) {
	if back {
		return m.cycleFocusBack()
	}
	if m.actions.Active() {
		if m.actions.Focus+1 < len(m.actions.Items) {
			m.actions.Focus++
			return m, nil
		}
		m.actions.Blur()
		if m.replyMode {
			m.focus = 1
			m.body.Focus()
			return m, nil
		}
		m.focus = 0
		m.body.Blur()
		m.keyInput.Focus()
		return m, nil
	}
	if !m.replyMode && m.focus == 0 {
		m.syncPastedKey()
		m.focus = 1
		m.keyInput.Blur()
		m.body.Focus()
		return m, nil
	}
	m.keyInput.Blur()
	m.body.Blur()
	m.actions.FocusFirst()
	return m, nil
}

func (m composeModel) cycleFocusBack() (composeModel, tea.Cmd) {
	if m.actions.Active() {
		if m.actions.Focus > 0 {
			m.actions.Focus--
			return m, nil
		}
		m.actions.Blur()
		m.focus = 1
		m.body.Focus()
		return m, nil
	}
	if !m.replyMode && m.focus == 1 {
		m.focus = 0
		m.body.Blur()
		m.keyInput.Focus()
		return m, nil
	}
	m.keyInput.Blur()
	m.body.Blur()
	m.actions.FocusLast()
	return m, nil
}

func (m *composeModel) focusText() {
	m.actions.Blur()
	if m.replyMode || m.focus == 1 {
		m.focus = 1
		m.keyInput.Blur()
		m.body.Focus()
		return
	}
	m.focus = 0
	m.body.Blur()
	m.keyInput.Focus()
}

func (m composeModel) runComposeAction(id string) (composeModel, tea.Cmd) {
	switch id {
	case "compose-send":
		return m.trySend()
	case "compose-cancel":
		return m.cancel()
	default:
		return m, nil
	}
}

func (m composeModel) cancel() (composeModel, tea.Cmd) {
	if m.replyMode {
		return m, openThreadCmd(m.senderHash)
	}
	return m, func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
}

func (m composeModel) View() string {
	mode := "compose"
	if m.replyMode {
		mode = "reply"
	}
	header := styles.AppTitle.Render("LATEX") + styles.Subtitle.Render("  "+mode)

	var parts []string
	parts = append(parts, header, "")
	if !m.replyMode {
		parts = append(parts,
			styles.DimBorder.Width(m.width-4).Render(
				styles.Muted.Render("recipient public key")+"\n"+m.keyInput.View(),
			),
			"",
		)
	}
	parts = append(parts, styles.DimBorder.Width(m.width-4).Render(
		styles.Muted.Render("plaintext (encrypted locally before send)")+"\n"+m.body.View(),
	))

	ready := styles.Danger.Render("key○ not loaded")
	if m.readyToSend {
		ready = styles.Accent.Render("key● " + crypto.ShortFingerprint(m.fingerprint))
	}

	var errBlock string
	if m.err != "" {
		errBlock = styles.ErrorBanner.Width(m.width - 2).Render(m.err)
	}

	actions := lipgloss.JoinHorizontal(lipgloss.Top,
		m.actions.View(),
		"  ",
		ready,
	)
	help := styles.HelpBar.Render(
		styles.HelpPair("tab", "focus") +
			styles.HelpPair("⏎", "activate") +
			styles.HelpPair("^s", "send") +
			styles.HelpPair("esc", "back") +
			styles.HelpPair("^c", "quit"),
	)
	status := styles.Muted.Render(m.status)

	if errBlock != "" {
		parts = append(parts, "", errBlock)
	}
	parts = append(parts, "", actions, help, status)
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}
