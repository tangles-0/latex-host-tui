package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/latex-gg/latex-host-tui/internal/api"
	"github.com/latex-gg/latex-host-tui/internal/config"
	"github.com/latex-gg/latex-host-tui/internal/crypto"
	"github.com/latex-gg/latex-host-tui/internal/ui/styles"
	zone "github.com/lrstanley/bubblezone"
)

type Model struct {
	session *Session
	screen  Screen
	width   int
	height  int
	err     string

	splash   splashModel
	login    loginModel
	unlock   unlockModel
	inbox    inboxModel
	thread   threadModel
	message  messageModel
	compose  composeModel
	settings settingsModel
	decrypt  decryptModel

	gpgModal          gpgMissingModal
	showGPGModal      bool
	gpgModalDismissed bool
	claimStatus       string
}

func NewModel(session *Session) Model {
	return Model{session: session, screen: ScreenBoot}
}

func (m Model) Init() tea.Cmd {
	return func() tea.Msg {
		// Always validate with the server when a refresh token exists.
		// Otherwise a revoked device still looks "logged in" until the access JWT expires.
		if m.session.Tokens != nil && m.session.Tokens.HasRefresh() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if _, err := m.session.Client.Refresh(ctx); err != nil {
				_ = m.session.Logout()
				return navigateMsg{screen: ScreenLogin}
			}
			return navigateMsg{screen: ScreenSplash}
		}
		if m.session.LoggedIn() {
			return navigateMsg{screen: ScreenSplash}
		}
		return navigateMsg{screen: ScreenLogin}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.propagateSize()
		m.gpgModal.SetSize(m.width, m.height)
		return m, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	case dismissGPGMissingMsg:
		m.showGPGModal = false
		m.gpgModalDismissed = true
		return m, nil
	case gpgKeyGeneratedMsg:
		_ = m.session.UpdateConfig(func(c *config.Config) {
			c.KeySource = "gpg"
			c.GPGFingerprint = msg.key.Fingerprint
		})
		m.showGPGModal = false
		next, cmd := m.goTo(ScreenUnlock, "", "")
		next.claimStatus = "claiming"
		next.unlock.generating = true
		next.unlock.info = "Key created — claiming & verifying with latex-host…"
		return next, tea.Batch(cmd, claimAndVerifyPgpCmd(m.session, msg.key.Fingerprint))
	case pgpVerifiedMsg:
		m.session.Account = msg.key
		m.claimStatus = ""
		m.unlock.generating = false
		m.settings.generating = false
		if msg.already {
			m.unlock.info = "Key already claimed on this account."
			m.settings.status = "key already claimed"
		} else {
			m.unlock.info = "Key claimed and verified."
			m.settings.status = "key claimed and verified"
		}
		if err := m.session.Keys.Unlock(""); err != nil {
			m.unlock.err = ""
			m.unlock.info += " Enter passphrase to unlock."
			return m, nil
		}
		return m.goTo(ScreenInbox, "", "")
	case navigateMsg:
		return m.goTo(msg.screen, "", "")
	case openThreadMsg:
		return m.goTo(ScreenThread, msg.senderHash, "")
	case openMessageMsg:
		return m.goTo(ScreenMessage, msg.senderHash, msg.id)
	case openReplyMsg:
		return m.goTo(ScreenCompose, msg.senderHash, "")
	}

	if m.showGPGModal {
		var cmd tea.Cmd
		m.gpgModal, cmd = m.gpgModal.Update(msg)
		return m, cmd
	}

	var cmd tea.Cmd
	switch m.screen {
	case ScreenSplash:
		m.splash, cmd = m.splash.Update(msg)
	case ScreenLogin:
		m.login, cmd = m.login.Update(msg)
	case ScreenUnlock:
		m.unlock, cmd = m.unlock.Update(msg)
	case ScreenInbox:
		m.inbox, cmd = m.inbox.Update(msg)
	case ScreenThread:
		m.thread, cmd = m.thread.Update(msg)
	case ScreenMessage:
		m.message, cmd = m.message.Update(msg)
	case ScreenCompose:
		m.compose, cmd = m.compose.Update(msg)
	case ScreenSettings:
		m.settings, cmd = m.settings.Update(msg)
	case ScreenDecrypt:
		m.decrypt, cmd = m.decrypt.Update(msg)
	}

	// Surface claim/verify errors on unlock/settings while generating.
	if err, ok := msg.(errMsg); ok && m.claimStatus != "" {
		m.claimStatus = ""
		m.unlock.generating = false
		m.unlock.err = crypto.FriendlyUnlockError(err.err)
		m.settings.generating = false
		m.settings.err = crypto.FriendlyUnlockError(err.err)
	}

	// Revoked/expired session: API cleared local tokens — bounce to login.
	if err, ok := msg.(errMsg); ok {
		var apiErr *api.APIError
		if errors.As(err.err, &apiErr) && apiErr.IsAuthFailed() {
			_ = m.session.Logout()
			return m.goTo(ScreenLogin, "", "")
		}
	}
	if !m.session.LoggedIn() && m.screenRequiresAuth() {
		return m.goTo(ScreenLogin, "", "")
	}
	return m, cmd
}

func (m Model) screenRequiresAuth() bool {
	switch m.screen {
	case ScreenBoot, ScreenLogin:
		return false
	default:
		return true
	}
}

func (m Model) goTo(screen Screen, senderHash, messageID string) (Model, tea.Cmd) {
	m.screen = screen
	var cmd tea.Cmd
	switch screen {
	case ScreenSplash:
		next := ScreenSettings
		if m.session.Keys.HasKeyConfigured() {
			next = ScreenUnlock
		}
		m.splash = newSplashModel(m.session, next)
		m.splash.SetSize(m.width, m.height)
		cmd = m.splash.Init()
	case ScreenLogin:
		m.login = newLoginModel(m.session)
		m.login.SetSize(m.width, m.height)
		cmd = m.login.Init()
	case ScreenUnlock:
		m.unlock = newUnlockModel(m.session)
		m.unlock.SetSize(m.width, m.height)
		cmd = m.unlock.Init()
	case ScreenInbox:
		m.inbox = newInboxModel(m.session)
		m.inbox.SetSize(m.width, m.height)
		cmd = tea.Batch(m.inbox.Init(), tea.EnableMouseCellMotion)
	case ScreenThread:
		m.thread = newThreadModel(m.session, senderHash)
		m.thread.SetSize(m.width, m.height)
		cmd = tea.Batch(m.thread.Init(), tea.EnableMouseCellMotion)
	case ScreenMessage:
		m.message = newMessageModel(m.session, messageID, senderHash)
		m.message.SetSize(m.width, m.height)
		cmd = m.message.Init()
	case ScreenCompose:
		m.compose = newComposeModel(m.session, senderHash)
		m.compose.SetSize(m.width, m.height)
		cmd = tea.Batch(m.compose.Init(), tea.EnableMouseCellMotion)
	case ScreenSettings:
		m.showGPGModal = false
		m.settings = newSettingsModel(m.session)
		m.settings.SetSize(m.width, m.height)
		cmd = tea.Batch(m.settings.Init(), tea.EnableMouseCellMotion)
	case ScreenDecrypt:
		m.decrypt = newDecryptModel(m.session)
		m.decrypt.SetSize(m.width, m.height)
		cmd = tea.Batch(m.decrypt.Init(), tea.EnableMouseCellMotion)
	}

	// Show missing-gpg modal when landing on a main screen without a key path.
	if screen == ScreenInbox || screen == ScreenUnlock {
		if !m.gpgModalDismissed && needsGPGInstallPrompt(m.session) {
			m.showGPGModal = true
			m.gpgModal = gpgMissingModal{}
			m.gpgModal.SetSize(m.width, m.height)
		}
	}
	return m, cmd
}

func (m *Model) propagateSize() {
	switch m.screen {
	case ScreenSplash:
		m.splash.SetSize(m.width, m.height)
	case ScreenLogin:
		m.login.SetSize(m.width, m.height)
	case ScreenUnlock:
		m.unlock.SetSize(m.width, m.height)
	case ScreenInbox:
		m.inbox.SetSize(m.width, m.height)
	case ScreenThread:
		m.thread.SetSize(m.width, m.height)
	case ScreenMessage:
		m.message.SetSize(m.width, m.height)
	case ScreenCompose:
		m.compose.SetSize(m.width, m.height)
	case ScreenSettings:
		m.settings.SetSize(m.width, m.height)
	case ScreenDecrypt:
		m.decrypt.SetSize(m.width, m.height)
	}
	m.gpgModal.SetSize(m.width, m.height)
}

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return styles.Muted.Render("starting…")
	}

	var body string
	switch m.screen {
	case ScreenBoot:
		body = styles.Muted.Render("booting…")
	case ScreenSplash:
		body = m.splash.View()
	case ScreenLogin:
		body = m.login.View()
	case ScreenUnlock:
		body = m.unlock.View()
	case ScreenInbox:
		body = m.inbox.View()
	case ScreenThread:
		body = m.thread.View()
	case ScreenMessage:
		body = m.message.View()
	case ScreenCompose:
		body = m.compose.View()
	case ScreenSettings:
		body = m.settings.View()
	case ScreenDecrypt:
		body = m.decrypt.View()
	default:
		body = fmt.Sprintf("unknown screen %d", m.screen)
	}

	if m.showGPGModal {
		body = m.gpgModal.View()
	}

	return zone.Scan(body)
}
