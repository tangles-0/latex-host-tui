package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/latex-gg/latex-host-tui/internal/crypto"
	"github.com/latex-gg/latex-host-tui/internal/ui/styles"
	zone "github.com/lrstanley/bubblezone"
)

type unlockModel struct {
	session    *Session
	input      textinput.Model
	width      int
	height     int
	err        string
	info       string
	busy       bool
	generating bool
	source     crypto.KeySource
	gpgOK      bool
	gpgKeys    []crypto.SecretKeyInfo
}

func newUnlockModel(s *Session) unlockModel {
	ti := textinput.New()
	ti.Placeholder = "passphrase (optional with gpg-agent / pinentry)"
	ti.EchoMode = textinput.EchoPassword
	ti.EchoCharacter = '•'
	ti.Focus()
	ti.CharLimit = 512
	ti.Width = 48
	ti.PromptStyle = styles.Accent
	ti.TextStyle = styles.Bright
	ti.PlaceholderStyle = styles.Muted

	src := s.Keys.Source()
	info := ""
	switch src {
	case crypto.KeySourceGPG:
		info = "Using your GnuPG keyring. Leave passphrase empty to unlock via pinentry / agent."
	default:
		if s.Cfg.SecretKeyFile == "" {
			if !crypto.GPGAvailable() {
				info = "gpg not installed. Set a secret key file in Settings, or install GnuPG."
			} else {
				info = "No key configured. Open Settings to pick a GnuPG key or a key file."
			}
		}
	}

	return unlockModel{session: s, input: ti, info: info, source: src}
}

func (m *unlockModel) SetSize(w, h int) {
	m.width, m.height = w, h
	m.input.Width = min(56, max(20, w-16))
}

func (m unlockModel) Init() tea.Cmd {
	return func() tea.Msg {
		src := m.session.Keys.Source()
		if src == crypto.KeySourceGPG {
			keys, err := crypto.ListGPGSecretKeys()
			if err != nil {
				return errMsg{err}
			}
			return gpgKeysMsg{keys: keys}
		}
		if !m.session.Keys.HasKeyConfigured() {
			return statusMsg("No key configured — open Settings")
		}
		need, err := m.session.Keys.NeedsPassphrase()
		if err != nil {
			return errMsg{err}
		}
		if !need {
			if err := m.session.Keys.Unlock(""); err != nil {
				return errMsg{err}
			}
			return keyUnlockedMsg{}
		}
		return statusMsg("passphrase required")
	}
}

type gpgKeysMsg struct{ keys []crypto.SecretKeyInfo }

func (m unlockModel) tryUnlock() tea.Cmd {
	pass := m.input.Value()
	return func() tea.Msg {
		if err := m.session.Keys.Unlock(pass); err != nil {
			return errMsg{err}
		}
		return keyUnlockedMsg{}
	}
}

func (m unlockModel) Update(msg tea.Msg) (unlockModel, tea.Cmd) {
	switch msg := msg.(type) {
	case gpgKeysMsg:
		m.gpgKeys = msg.keys
		m.gpgOK = len(msg.keys) > 0
		m.source = crypto.KeySourceGPG
		if len(msg.keys) == 0 {
			m.info = "No secret keys in GnuPG. Press n to generate one, or open Settings."
		} else if m.session.Cfg.GPGFingerprint == "" && len(msg.keys) > 1 {
			m.info = fmt.Sprintf("Found %d GnuPG keys — pick one in Settings, or Enter to use agent if only one is selected.", len(msg.keys))
		} else {
			fp := m.session.Keys.GPGFingerprint()
			if fp == "" && len(msg.keys) == 1 {
				fp = msg.keys[0].Fingerprint
			}
			m.info = fmt.Sprintf("GnuPG key %s — Enter to continue (pinentry if needed)", crypto.ShortFingerprint(fp))
		}
		return m, nil
	case errMsg:
		m.busy = false
		m.generating = false
		m.err = crypto.FriendlyUnlockError(msg.err)
		return m, nil
	case statusMsg:
		m.info = string(msg)
		return m, nil
	case keyUnlockedMsg:
		m.busy = false
		return m, func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
	case tea.KeyMsg:
		if m.generating {
			return m, nil
		}
		typing := m.passphraseFieldActive()
		if typing {
			switch msg.String() {
			case "enter":
				if !m.session.Keys.HasKeyConfigured() {
					return m, func() tea.Msg { return navigateMsg{screen: ScreenSettings} }
				}
				m.busy = true
				m.err = ""
				return m, m.tryUnlock()
			case "esc":
				return m, func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
			case "ctrl+c":
				return m, tea.Quit
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}
		switch msg.String() {
		case "enter", "n", "g":
			if crypto.GPGAvailable() && len(m.gpgKeys) == 0 {
				m.generating = true
				m.err = ""
				m.info = "generating OpenPGP key…"
				return m, generateGPGKeyCmd()
			}
			if !m.session.Keys.HasKeyConfigured() {
				return m, func() tea.Msg { return navigateMsg{screen: ScreenSettings} }
			}
		case "s":
			return m, func() tea.Msg { return navigateMsg{screen: ScreenSettings} }
		case "ctrl+c", "q":
			return m, tea.Quit
		case "esc":
			return m, func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionRelease && msg.Button == tea.MouseButtonLeft {
			if zone.Get("unlock-generate").InBounds(msg) && len(m.gpgKeys) == 0 && !m.generating {
				m.generating = true
				m.err = ""
				m.info = "generating OpenPGP key…"
				return m, generateGPGKeyCmd()
			}
			if zone.Get("unlock-settings").InBounds(msg) {
				return m, func() tea.Msg { return navigateMsg{screen: ScreenSettings} }
			}
			if zone.Get("unlock-skip").InBounds(msg) {
				return m, func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
			}
		}
	}

	if m.passphraseFieldActive() {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m unlockModel) passphraseFieldActive() bool {
	if m.generating || m.busy {
		return false
	}
	if !m.session.Keys.HasKeyConfigured() {
		return false
	}
	if m.source == crypto.KeySourceGPG && len(m.gpgKeys) == 0 {
		return false
	}
	return m.input.Focused()
}

func (m unlockModel) View() string {
	title := styles.Header.Render("Unlock secret key")

	panelW := min(72, max(42, m.width-6))
	lines := []string{title, ""}
	if m.source == crypto.KeySourceGPG {
		lines = append(lines, styles.Muted.Render("source  ")+styles.Accent.Render("GnuPG keyring (gpg-agent)"))
		fp := m.session.Keys.GPGFingerprint()
		if fp == "" && len(m.gpgKeys) == 1 {
			fp = m.gpgKeys[0].Fingerprint
		}
		if fp != "" {
			lines = append(lines, styles.Muted.Render("key     ")+styles.Bright.Render(fp))
		}
		if len(m.gpgKeys) == 1 && len(m.gpgKeys[0].UserIDs) > 0 {
			lines = append(lines, styles.Muted.Render("uid     ")+styles.Muted.Render(styles.Truncate(m.gpgKeys[0].UserIDs[0], max(20, m.width-24))))
		}
	} else {
		path := m.session.Cfg.SecretKeyFile
		if path == "" {
			path = "(not set)"
		}
		lines = append(lines,
			styles.Muted.Render("source  ")+styles.Accent.Render("key file"),
			styles.Muted.Render("path    ")+styles.Bright.Render(styles.Truncate(path, max(20, m.width-20))),
		)
	}
	lines = append(lines, "")
	if m.generating {
		lines = append(lines, styles.Muted.Render("generating OpenPGP key…"))
	} else if m.busy {
		lines = append(lines, styles.Muted.Render("unlocking…"))
	} else if !m.session.Keys.HasKeyConfigured() {
		lines = append(lines,
			styles.Muted.Render("No private key selected."),
			styles.Muted.Render("Open Settings to pick a GnuPG key or a key file."),
		)
	} else if m.source == crypto.KeySourceGPG && len(m.gpgKeys) == 0 {
		lines = append(lines,
			styles.Muted.Render("No keys yet — generate an anonymous placeholder identity,"),
			styles.Muted.Render("or open Settings to use a .asc file."),
			"",
			zone.Mark("unlock-generate", HotkeyBracket("generate new key", 'n', false, styles.Muted)),
		)
	} else {
		lines = append(lines,
			styles.Muted.Render("Passphrase stays local. Empty + Enter → pinentry/gpg-agent."),
			"",
			styles.Input.Render(m.input.View()),
		)
	}
	panel := styles.PanelBlock(panelW, lines...)

	var errBlock string
	if m.err != "" {
		wrapped := strings.Join(styles.WrapPlain(m.err, max(24, panelW-4)), "\n")
		errBlock = styles.ErrorBanner.Width(panelW).Render(wrapped)
	}
	var infoBlock string
	if m.info != "" {
		infoBlock = styles.Amber.Render(m.info)
	}

	settingsHot := rune('s')
	if m.passphraseFieldActive() {
		settingsHot = 0
	}
	actions := lipgloss.JoinHorizontal(lipgloss.Top,
		zone.Mark("unlock-settings", HotkeyBracket("settings", settingsHot, false, styles.Muted)),
		"  ",
		zone.Mark("unlock-skip", HotkeyBracket("skip for now", 0, false, styles.Muted)),
	)

	helpBits := styles.HelpPair("⏎", "unlock") + styles.HelpPair("s", "settings") + styles.HelpPair("esc", "skip") + styles.HelpPair("q", "quit")
	if m.passphraseFieldActive() {
		helpBits = styles.HelpPair("⏎", "unlock") + styles.HelpPair("esc", "skip") + styles.HelpPair("^c", "quit")
	} else if !m.session.Keys.HasKeyConfigured() {
		helpBits = styles.HelpPair("s/⏎", "settings") + styles.HelpPair("esc", "skip") + styles.HelpPair("q", "quit")
	} else if m.source == crypto.KeySourceGPG && len(m.gpgKeys) == 0 {
		helpBits = styles.HelpPair("n/⏎", "generate") + styles.HelpPair("s", "settings") + styles.HelpPair("esc", "skip") + styles.HelpPair("q", "quit")
	}
	help := styles.HelpBar.Render(helpBits)

	content := lipgloss.JoinVertical(lipgloss.Center,
		styles.Logo(m.width), "", panel, "", infoBlock, errBlock, "", actions, "", help,
	)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
