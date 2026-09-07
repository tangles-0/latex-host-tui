package ui

import (
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/latex-gg/latex-host-tui/internal/crypto"
	"github.com/latex-gg/latex-host-tui/internal/ui/styles"
	zone "github.com/lrstanley/bubblezone"
)

func needsGPGInstallPrompt(s *Session) bool {
	if s == nil {
		return false
	}
	if crypto.GPGAvailable() {
		return false
	}
	if strings.TrimSpace(s.Cfg.SecretKeyFile) != "" {
		return false
	}
	for _, p := range s.Cfg.SecretKeyFiles {
		if strings.TrimSpace(p) != "" {
			return false
		}
	}
	return true
}

func gpgDownloadHint() (title, url string) {
	switch runtime.GOOS {
	case "windows":
		return "Windows", "https://www.gpg4win.org/"
	case "darwin":
		return "macOS", "https://gpgtools.org/  or  brew install gnupg"
	default:
		return "Linux", "https://gnupg.org/download/  or your package manager (e.g. apt install gnupg)"
	}
}

type gpgMissingModal struct {
	width  int
	height int
	focus  int // 0 settings, 1 dismiss
}

func (m *gpgMissingModal) SetSize(w, h int) {
	m.width, m.height = w, h
}

func (m gpgMissingModal) Update(msg tea.Msg) (gpgMissingModal, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "tab", "right", "l", "left", "h":
			m.focus = 1 - m.focus
			return m, nil
		case "s":
			return m, func() tea.Msg { return navigateMsg{screen: ScreenSettings} }
		case "enter":
			if m.focus == 1 {
				return m, func() tea.Msg { return dismissGPGMissingMsg{} }
			}
			return m, func() tea.Msg { return navigateMsg{screen: ScreenSettings} }
		case "esc":
			return m, func() tea.Msg { return dismissGPGMissingMsg{} }
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionRelease && msg.Button == tea.MouseButtonLeft {
			if zone.Get("gpg-modal-settings").InBounds(msg) {
				return m, func() tea.Msg { return navigateMsg{screen: ScreenSettings} }
			}
			if zone.Get("gpg-modal-dismiss").InBounds(msg) {
				return m, func() tea.Msg { return dismissGPGMissingMsg{} }
			}
		}
	}
	return m, nil
}

func (m gpgMissingModal) View() string {
	w := min(72, max(48, m.width-8))
	plat, url := gpgDownloadHint()

	lines := []string{
		styles.Bright.Render("GnuPG required"),
		"",
		styles.Muted.Render("This app decrypts messages with your local OpenPGP secret key."),
		styles.Muted.Render("It integrates with GnuPG (gpg) on your machine — keys stay in"),
		styles.Muted.Render("your system keyring and are never uploaded."),
		"",
		styles.Amber.Render("gpg was not found on your PATH."),
		"",
		styles.Muted.Render("Download / install for " + plat + ":"),
		styles.Accent.Render(url),
		"",
		styles.Muted.Render("Prefer not to install GnuPG? Export an armored secret key"),
		styles.Muted.Render("(.asc) and set its path in Settings instead."),
	}

	settingsLabel := "[ open settings ]"
	dismissLabel := "[ dismiss ]"
	if m.focus == 0 {
		settingsLabel = "▸ open settings"
	} else {
		dismissLabel = "▸ dismiss"
	}
	actions := lipgloss.JoinHorizontal(lipgloss.Top,
		zone.Mark("gpg-modal-settings", styles.Amber.Render(settingsLabel)),
		"   ",
		zone.Mark("gpg-modal-dismiss", styles.Muted.Render(dismissLabel)),
	)
	lines = append(lines, "", actions, "",
		styles.HelpBar.Render(styles.HelpPair("⏎/s", "settings")+styles.HelpPair("esc", "dismiss")),
	)

	card := styles.HeroPanel.Width(w).Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
}

type dismissGPGMissingMsg struct{}

type gpgKeyGeneratedMsg struct {
	key crypto.SecretKeyInfo
}
