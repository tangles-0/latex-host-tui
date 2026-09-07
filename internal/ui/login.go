package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/latex-gg/latex-host-tui/internal/api"
	"github.com/latex-gg/latex-host-tui/internal/ui/styles"
	zone "github.com/lrstanley/bubblezone"
)

type loginModel struct {
	session  *Session
	spinner  spinner.Model
	width    int
	height   int
	userCode string
	url      string
	device   string
	interval int
	expires  time.Time
	err      string
	polling  bool
	started  bool
}

func newLoginModel(s *Session) loginModel {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	sp.Style = styles.Accent
	return loginModel{session: s, spinner: sp, interval: 5}
}

func (m loginModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.startLogin())
}

func (m *loginModel) SetSize(w, h int) {
	m.width, m.height = w, h
}

func (m loginModel) startLogin() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		resp, err := m.session.Client.StartDeviceCode(ctx, "latex-host-tui")
		if err != nil {
			return errMsg{err}
		}
		return loginStartedMsg{code: resp}
	}
}

func (m loginModel) poll() tea.Cmd {
	device := m.device
	interval := m.interval
	if interval < 1 {
		interval = 5
	}
	return tea.Tick(time.Duration(interval)*time.Second, func(t time.Time) tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resp, err := m.session.Client.PollDevice(ctx, device)
		if err != nil {
			var apiErr *api.APIError
			if as, ok := err.(*api.APIError); ok {
				apiErr = as
			}
			if apiErr != nil {
				switch apiErr.Message {
				case "authorization_pending":
					iv := apiErr.Interval
					if iv < 1 {
						iv = interval
					}
					return loginPendingMsg{interval: iv}
				case "slow_down":
					iv := apiErr.Interval
					if iv < 1 {
						iv = interval + 5
					}
					return loginPendingMsg{interval: iv}
				case "expired_token":
					return errMsg{fmt.Errorf("device code expired — press r to restart")}
				}
			}
			return errMsg{err}
		}
		if resp != nil && resp.AccessToken != "" {
			return loginApprovedMsg{tokens: resp}
		}
		return loginPendingMsg{interval: interval}
	})
}

func (m loginModel) Update(msg tea.Msg) (loginModel, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case loginStartedMsg:
		m.started = true
		m.polling = true
		m.err = ""
		m.userCode = msg.code.UserCode
		m.url = msg.code.VerificationURIComplete
		if m.url == "" {
			m.url = msg.code.VerificationURI
		}
		m.device = msg.code.DeviceCode
		m.interval = msg.code.Interval
		if m.interval < 1 {
			m.interval = 5
		}
		m.expires = time.Now().Add(time.Duration(msg.code.ExpiresIn) * time.Second)
		return m, m.poll()
	case loginPendingMsg:
		if msg.interval > 0 {
			m.interval = msg.interval
		}
		if time.Now().After(m.expires) {
			m.err = "device code expired — press r to restart"
			m.polling = false
			return m, nil
		}
		return m, m.poll()
	case loginApprovedMsg:
		m.polling = false
		tok := msg.tokens
		if err := m.session.OnTokens(tok.AccessToken, tok.RefreshToken, tok.ExpiresIn, tok.Scope); err != nil {
			return m, func() tea.Msg { return errMsg{err} }
		}
		return m, func() tea.Msg { return navigateMsg{screen: ScreenSplash} }
	case errMsg:
		m.err = msg.err.Error()
		m.polling = false
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "r", "R":
			m.err = ""
			m.started = false
			return m, m.startLogin()
		case "q", "ctrl+c":
			return m, tea.Quit
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionRelease && msg.Button == tea.MouseButtonLeft {
			if zone.Get("login-restart").InBounds(msg) {
				m.err = ""
				return m, m.startLogin()
			}
		}
	}
	return m, nil
}

func (m loginModel) View() string {
	w := m.width
	if w < 40 {
		w = 40
	}

	logo := styles.Logo(w)
	title := styles.Header.Render("Device login")
	body := styles.Muted.Render("Approve this device in your browser. Your password never enters the TUI.")

	var core string
	if !m.started && m.err == "" {
		core = m.spinner.View() + " " + styles.Muted.Render("requesting device code…")
	} else {
		code := styles.CodeBadge.Render(m.userCode)
		urlLine := styles.Accent.Render(styles.Truncate(m.url, w-8))
		wait := ""
		if m.polling {
			remain := time.Until(m.expires).Round(time.Second)
			wait = m.spinner.View() + " " + styles.Muted.Render(fmt.Sprintf("waiting for approval · expires in %s", remain))
		}
		core = lipgloss.JoinVertical(lipgloss.Center,
			styles.Muted.Render("enter this code"),
			code,
			"",
			styles.Muted.Render("open"),
			urlLine,
			"",
			wait,
		)
	}

	panel := styles.HeroPanel.Width(min(72, w-4)).Render(
		lipgloss.JoinVertical(lipgloss.Center, title, "", body, "", core),
	)

	help := styles.HelpBar.Render(
		styles.HelpPair("r", "restart") + styles.HelpPair("q", "quit"),
	)
	restart := zone.Mark("login-restart", HotkeyBracket("restart login", 'r', false, styles.Muted))

	var errBlock string
	if m.err != "" {
		errBlock = styles.ErrorBanner.Width(min(72, w-4)).Render(m.err)
	}

	content := lipgloss.JoinVertical(lipgloss.Center,
		logo, "", panel, "", errBlock, restart, "", help,
	)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
